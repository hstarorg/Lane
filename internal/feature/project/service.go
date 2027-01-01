package project

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/uptrace/bun"
)

var (
	projectNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$|^[a-z0-9]$`)
	envKeyRe      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type ProjectView struct {
	ID               int64             `json:"id"`
	Name             string            `json:"name"`
	DisplayName      string            `json:"display_name"`
	Description      string            `json:"description"`
	TargetType       db.TargetType     `json:"target_type"`
	TargetID         *int64            `json:"target_id"`
	State            db.ProjectState   `json:"state"`
	ManifestYAML     string            `json:"manifest_yaml"`
	K8sNamespace     string            `json:"k8s_namespace"`
	EnvVars          map[string]string `json:"env_vars"`
	SecretKeys       []string          `json:"secret_keys"`
	CurrentReleaseID *int64            `json:"current_release_id"`
	CurrentTargetID  *int64            `json:"current_target_id"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type RuntimeSnapshot struct {
	Services         []provider.ServiceRuntime `json:"services"`
	State            db.ProjectState           `json:"state"`
	TargetName       string                    `json:"target_name,omitempty"`
	CurrentReleaseID *int64                    `json:"current_release_id"`
}

type CreateInput struct {
	Name         string        `json:"name"`
	DisplayName  string        `json:"display_name"`
	Description  string        `json:"description"`
	TargetType   db.TargetType `json:"target_type"`
	TargetID     *int64        `json:"target_id"`
	K8sNamespace string        `json:"k8s_namespace"`
	ManifestYAML string        `json:"manifest_yaml"`
}

type UpdateInput struct {
	DisplayName   *string            `json:"display_name"`
	Description   *string            `json:"description"`
	TargetID      *int64             `json:"target_id"`
	K8sNamespace  *string            `json:"k8s_namespace"`
	ManifestYAML  *string            `json:"manifest_yaml"`
	EnvVars       *map[string]string `json:"env_vars"`
	SecretsSet    map[string]string  `json:"secrets_set"`
	SecretsRemove []string           `json:"secrets_remove"`
}

type Service struct {
	db          *bun.DB
	secretKey   []byte
	locker      *provider.ProjectLocker
	hub         *provider.AgentHub
	composeExec provider.Executor
	k8sExec     provider.Executor

	streamMu      sync.Mutex
	nextStreamID  uint64
	activeStreams map[int64]map[uint64]context.CancelFunc
	execSem       chan struct{}
}

const maxConcurrentServerExecs = 8

func NewService(
	database *bun.DB,
	secretKey []byte,
	locker *provider.ProjectLocker,
	hub *provider.AgentHub,
	composeExec provider.Executor,
	k8sExec provider.Executor,
) *Service {
	return &Service{
		db:            database,
		secretKey:     secretKey,
		locker:        locker,
		hub:           hub,
		composeExec:   composeExec,
		k8sExec:       k8sExec,
		activeStreams: make(map[int64]map[uint64]context.CancelFunc),
		execSem:       make(chan struct{}, maxConcurrentServerExecs),
	}
}

func (s *Service) KickSession(sessionID int64) {
	s.streamMu.Lock()
	cancels := s.activeStreams[sessionID]
	delete(s.activeStreams, sessionID)
	s.streamMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (s *Service) registerLogStream(sessionID int64, cancel context.CancelFunc) func() {
	s.streamMu.Lock()
	s.nextStreamID++
	id := s.nextStreamID
	if s.activeStreams[sessionID] == nil {
		s.activeStreams[sessionID] = make(map[uint64]context.CancelFunc)
	}
	s.activeStreams[sessionID][id] = cancel
	s.streamMu.Unlock()

	return func() {
		s.streamMu.Lock()
		if group, ok := s.activeStreams[sessionID]; ok {
			delete(group, id)
			if len(group) == 0 {
				delete(s.activeStreams, sessionID)
			}
		}
		s.streamMu.Unlock()
	}
}

func (s *Service) activeProjects() *bun.SelectQuery {
	return s.db.NewSelect().Model((*db.Project)(nil)).
		ColumnExpr("p.*, r.target_id AS current_target_id, r.snapshot_k8s_namespace AS current_namespace").
		Join("LEFT JOIN releases r ON r.id = p.current_release_id AND r.project_id = p.id").
		Where("p.deleted_at IS NULL")
}

func (s *Service) List(ctx context.Context) ([]ProjectView, error) {
	var rows []db.Project
	err := s.activeProjects().OrderExpr("p.created_at DESC, p.id DESC").Scan(ctx, &rows)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	out := make([]ProjectView, 0, len(rows))
	for i := range rows {
		view, err := s.toView(&rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) GetByName(ctx context.Context, name string) (ProjectView, error) {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return ProjectView{}, err
	}
	return s.toView(row)
}

func (s *Service) GetSecrets(ctx context.Context, name string) (map[string]string, error) {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return nil, err
	}
	secrets, err := crypto.DecryptSecrets(s.secretKey, row.SecretsEncrypted)
	if err != nil {
		return nil, fmt.Errorf("decrypt project secrets: %w", err)
	}
	return secrets, nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (ProjectView, error) {
	display := strings.TrimSpace(in.DisplayName)
	rawName := strings.ToLower(strings.TrimSpace(in.Name))
	if display == "" {
		display = rawName
	}
	if display == "" {
		return ProjectView{}, errs.BadRequest("project name is required")
	}
	if len([]rune(display)) > 80 {
		return ProjectView{}, errs.BadRequest("project name must be at most 80 characters")
	}
	if rawName != "" && !projectNameRe.MatchString(rawName) {
		return ProjectView{}, errs.BadRequest("project identifier must use lowercase letters, numbers, and hyphens")
	}
	if in.TargetType != db.TargetTypeDockerCompose && in.TargetType != db.TargetTypeKubernetes {
		return ProjectView{}, errs.BadRequest("target_type must be docker_compose or kubernetes")
	}

	var targetID *int64
	if in.TargetID != nil && *in.TargetID != 0 {
		if *in.TargetID < 0 {
			return ProjectView{}, errs.BadRequest("invalid target_id")
		}
		targetRow, err := s.findActiveTarget(ctx, *in.TargetID)
		if err != nil {
			return ProjectView{}, err
		}
		if targetRow.TargetType != in.TargetType {
			return ProjectView{}, errs.BadRequest("selected target does not match project target_type")
		}
		tid := targetRow.ID
		targetID = &tid
	}

	ns := "default"
	if in.TargetType == db.TargetTypeKubernetes && strings.TrimSpace(in.K8sNamespace) != "" {
		ns = strings.TrimSpace(in.K8sNamespace)
		if err := provider.ValidateK8sNamespace(ns); err != nil {
			return ProjectView{}, errs.BadRequest(err.Error())
		}
	}

	now := time.Now().UTC()
	attempts := 1
	if rawName == "" {
		attempts = 5
	}

	var row *db.Project
	for i := 0; i < attempts; i++ {
		slug := rawName
		if slug == "" {
			slug = generateProjectID()
		}
		row = &db.Project{
			Name:         slug,
			DisplayName:  display,
			Description:  strings.TrimSpace(in.Description),
			TargetType:   in.TargetType,
			TargetID:     targetID,
			State:        db.ProjectStateInactive,
			ManifestYAML: in.ManifestYAML,
			K8sNamespace: ns,
			EnvVars:      map[string]string{},
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if _, err := s.db.NewInsert().Model(row).Exec(ctx); err != nil {
			wrapped := db.WrapErr(err)
			if rawName == "" && errors.Is(wrapped, errs.ErrConflict) && i+1 < attempts {
				continue
			}
			return ProjectView{}, wrapped
		}
		return s.toView(row)
	}
	return ProjectView{}, errs.Conflict("could not allocate unique project identifier")
}

func generateProjectID() string {
	return "prj-" + strings.ToLower(rand.Text()[:8])
}

func (s *Service) Update(ctx context.Context, name string, in UpdateInput) (ProjectView, error) {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return ProjectView{}, err
	}

	if in.DisplayName != nil {
		display := strings.TrimSpace(*in.DisplayName)
		if display == "" {
			display = row.Name
		}
		row.DisplayName = display
	}
	if in.Description != nil {
		row.Description = strings.TrimSpace(*in.Description)
	}
	if in.TargetID != nil {
		if *in.TargetID <= 0 {
			return ProjectView{}, errs.BadRequest("invalid target_id")
		}
		if row.TargetID == nil || *in.TargetID != *row.TargetID {
			targetRow, err := s.findActiveTarget(ctx, *in.TargetID)
			if err != nil {
				return ProjectView{}, err
			}
			if targetRow.TargetType != row.TargetType {
				return ProjectView{}, errs.BadRequest("target must have the same orchestration type as the project")
			}
			tid := targetRow.ID
			row.TargetID = &tid
		}
	}
	if in.K8sNamespace != nil && row.TargetType == db.TargetTypeKubernetes {
		ns := strings.TrimSpace(*in.K8sNamespace)
		if ns == "" {
			ns = "default"
		} else if err := provider.ValidateK8sNamespace(ns); err != nil {
			return ProjectView{}, errs.BadRequest(err.Error())
		}
		row.K8sNamespace = ns
	}
	if in.ManifestYAML != nil {
		row.ManifestYAML = *in.ManifestYAML
	}
	if in.EnvVars != nil {
		cleaned := make(map[string]string, len(*in.EnvVars))
		for k, v := range *in.EnvVars {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			cleaned[key] = v
		}
		row.EnvVars = cleaned
	}

	if len(in.SecretsSet) > 0 || len(in.SecretsRemove) > 0 {
		secrets, err := crypto.DecryptSecrets(s.secretKey, row.SecretsEncrypted)
		if err != nil {
			return ProjectView{}, fmt.Errorf("decrypt project secrets: %w", err)
		}
		for _, k := range in.SecretsRemove {
			delete(secrets, k)
		}
		for k, v := range in.SecretsSet {
			key := strings.TrimSpace(k)
			if !envKeyRe.MatchString(key) {
				return ProjectView{}, errs.BadRequest("secret key must contain only letters, numbers, and underscores")
			}
			if v == "" {
				return ProjectView{}, errs.BadRequest("secret value cannot be empty")
			}
			secrets[key] = v
		}
		enc, err := crypto.EncryptSecrets(s.secretKey, secrets)
		if err != nil {
			return ProjectView{}, fmt.Errorf("encrypt project secrets: %w", err)
		}
		row.SecretsEncrypted = enc
	}

	row.UpdatedAt = time.Now().UTC()
	if _, err := s.db.NewUpdate().
		Model(row).
		Column("display_name", "description", "target_id", "k8s_namespace", "manifest_yaml", "env_vars", "secrets_encrypted", "updated_at").
		WherePK().
		Exec(ctx); err != nil {
		return ProjectView{}, db.WrapErr(err)
	}
	return s.toView(row)
}

func (s *Service) RunAction(ctx context.Context, name string, action provider.RuntimeAction) (ProjectView, error) {
	if action != provider.ActionStart && action != provider.ActionRestart && action != provider.ActionStop && action != provider.ActionDown {
		return ProjectView{}, errs.BadRequest("action must be start, restart, stop, or down")
	}

	unlock, ok := s.locker.TryLock(name)
	if !ok {
		return ProjectView{}, errs.Conflict("another release or runtime action is already in progress for this project")
	}
	defer unlock()

	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return ProjectView{}, err
	}
	switch action {
	case provider.ActionStart:
		if row.TargetType != db.TargetTypeDockerCompose {
			return ProjectView{}, errs.BadRequest("start action is only supported for docker_compose; deploy to restore kubernetes replicas")
		}
		if row.State != db.ProjectStateStopped {
			return ProjectView{}, errs.Conflict("project must be stopped to start")
		}
	case provider.ActionRestart, provider.ActionStop:
		if row.State != db.ProjectStateRunning && row.State != db.ProjectStateUnhealthy {
			return ProjectView{}, errs.Conflict("project must be running or unhealthy to " + string(action))
		}
	case provider.ActionDown:
		if row.State == db.ProjectStateInactive {
			return ProjectView{}, errs.Conflict("project is already inactive")
		}
	}

	targetRow, namespace, err := s.resolveRuntimeTarget(ctx, row)
	if err != nil {
		return ProjectView{}, err
	}
	if targetRow == nil {
		return ProjectView{}, errs.Conflict("project has no delivery target assigned")
	}
	req := provider.ActionRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: namespace,
		Action:       action,
	}
	if action == provider.ActionDown && row.TargetType == db.TargetTypeKubernetes {
		req.CleanupKinds, err = release.K8sCleanupKinds(ctx, s.db, row.ID, targetRow.ID, namespace)
		if err != nil {
			return ProjectView{}, fmt.Errorf("load Kubernetes cleanup kinds: %w", err)
		}
	}

	if targetRow.Mode == db.TargetModeLocal {
		execImpl := s.executorFor(row.TargetType)
		if execImpl == nil {
			return ProjectView{}, errs.BadRequest("no local executor configured for " + string(row.TargetType))
		}
		if err := execImpl.RunAction(ctx, req); err != nil {
			return ProjectView{}, fmt.Errorf("execute %s: %w", action, err)
		}
	} else {
		doneCh := make(chan provider.AgentEvent, 1)
		cmd := provider.AgentCommand{
			ID:         fmt.Sprintf("action-%d-%d", row.ID, time.Now().UnixNano()),
			Kind:       "action",
			TimeoutSec: 30,
			Payload:    req,
		}
		if err := s.hub.Enqueue(targetRow.ID, cmd, func(ev provider.AgentEvent) {
			if ev.Done {
				select {
				case doneCh <- ev:
				default:
				}
			}
		}); err != nil {
			return ProjectView{}, err
		}
		defer s.hub.Unwatch(cmd.ID)
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		select {
		case ev := <-doneCh:
			if ev.Error != "" {
				return ProjectView{}, errs.BadRequest(ev.Error)
			}
		case <-ctx.Done():
			s.hub.CancelCommand(cmd.ID)
			return ProjectView{}, ctx.Err()
		case <-timer.C:
			s.hub.CancelCommand(cmd.ID)
			return ProjectView{}, errs.Conflict("timed out waiting for remote agent action")
		}
	}

	now := time.Now().UTC()
	switch action {
	case provider.ActionStart, provider.ActionRestart:
		row.State = db.ProjectStateRunning
	case provider.ActionStop:
		row.State = db.ProjectStateStopped
	case provider.ActionDown:
		row.State = db.ProjectStateInactive
		row.CurrentReleaseID = nil
		row.CurrentTargetID = nil
	}
	row.UpdatedAt = now
	if _, err := s.db.NewUpdate().
		Model(row).
		Column("state", "current_release_id", "updated_at").
		WherePK().
		Exec(ctx); err != nil {
		return ProjectView{}, fmt.Errorf("update project state: %w", err)
	}
	return s.toView(row)
}

func (s *Service) Delete(ctx context.Context, name string) error {
	unlock, ok := s.locker.TryLock(name)
	if !ok {
		return errs.Conflict("another release or runtime action is already in progress for this project")
	}
	defer unlock()

	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return err
	}
	if row.State != db.ProjectStateInactive {
		return errs.Conflict("project must be inactive (run Down first) before deleting")
	}
	now := time.Now().UTC()
	_, err = s.db.NewUpdate().
		Model((*db.Project)(nil)).
		Set("deleted_at = ?, updated_at = ?", now, now).
		Where("id = ? AND deleted_at IS NULL", row.ID).
		Exec(ctx)
	return err
}

func (s *Service) InspectRuntime(ctx context.Context, name string) (RuntimeSnapshot, error) {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	targetRow, namespace, err := s.resolveRuntimeTarget(ctx, row)
	if err != nil {
		return RuntimeSnapshot{}, err
	}
	if targetRow == nil {
		return RuntimeSnapshot{
			Services:         []provider.ServiceRuntime{},
			State:            row.State,
			CurrentReleaseID: row.CurrentReleaseID,
		}, nil
	}
	req := provider.ActionRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: namespace,
	}

	var services []provider.ServiceRuntime
	if targetRow.Mode == db.TargetModeLocal {
		execImpl := s.executorFor(row.TargetType)
		if execImpl == nil {
			return RuntimeSnapshot{
				Services:         []provider.ServiceRuntime{},
				State:            row.State,
				TargetName:       targetRow.Name,
				CurrentReleaseID: row.CurrentReleaseID,
			}, nil
		}
		services, err = execImpl.InspectServices(ctx, req)
		if err != nil {
			return RuntimeSnapshot{}, fmt.Errorf("inspect runtime: %w", err)
		}
	} else {
		doneCh := make(chan provider.AgentEvent, 1)
		cmd := provider.AgentCommand{
			ID:         fmt.Sprintf("inspect-%d-%d", row.ID, time.Now().UnixNano()),
			Kind:       "inspect",
			TimeoutSec: 15,
			Payload:    req,
		}
		if err := s.hub.Enqueue(targetRow.ID, cmd, func(ev provider.AgentEvent) {
			if ev.Done {
				select {
				case doneCh <- ev:
				default:
				}
			}
		}); err != nil {
			return RuntimeSnapshot{}, err
		}
		defer s.hub.Unwatch(cmd.ID)
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		select {
		case ev := <-doneCh:
			if ev.Error != "" {
				return RuntimeSnapshot{}, errs.BadRequest(ev.Error)
			}
			if len(ev.Data) > 0 {
				if err := json.Unmarshal(ev.Data, &services); err != nil {
					return RuntimeSnapshot{}, fmt.Errorf("decode remote services: %w", err)
				}
			}
		case <-ctx.Done():
			s.hub.CancelCommand(cmd.ID)
			return RuntimeSnapshot{}, ctx.Err()
		case <-timer.C:
			s.hub.CancelCommand(cmd.ID)
			return RuntimeSnapshot{}, errs.Conflict("timed out waiting for remote agent inspection")
		}
	}

	if services == nil {
		services = []provider.ServiceRuntime{}
	}
	state, currentReleaseID := s.reconcileProjectState(ctx, row, services)
	return RuntimeSnapshot{
		Services:         services,
		State:            state,
		TargetName:       targetRow.Name,
		CurrentReleaseID: currentReleaseID,
	}, nil
}

func (s *Service) StreamLogs(
	ctx context.Context,
	sessionID int64,
	name string,
	serviceName string,
	tail int,
	onLine func(line string),
) error {
	if err := provider.ValidateLogService(serviceName); err != nil {
		return errs.BadRequest(err.Error())
	}
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return err
	}
	targetRow, namespace, err := s.resolveRuntimeTarget(ctx, row)
	if err != nil {
		return err
	}
	if targetRow == nil {
		return errs.Conflict("project has no delivery target assigned")
	}
	secrets, err := crypto.DecryptSecrets(s.secretKey, row.SecretsEncrypted)
	if err != nil {
		return fmt.Errorf("decrypt project secrets: %w", err)
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	unreg := s.registerLogStream(sessionID, cancel)
	defer unreg()

	req := provider.LogRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: namespace,
		Service:      strings.TrimSpace(serviceName),
		Tail:         tail,
		Secrets:      secrets,
	}

	if targetRow.Mode == db.TargetModeLocal {
		execImpl := s.executorFor(row.TargetType)
		if execImpl == nil {
			return errs.BadRequest("no local executor configured for " + string(row.TargetType))
		}
		return execImpl.StreamLogs(streamCtx, req, onLine)
	}

	cmdID := fmt.Sprintf("logs-%d-%d", row.ID, time.Now().UnixNano())
	doneCh := make(chan provider.AgentEvent, 1)
	cmd := provider.AgentCommand{
		ID:      cmdID,
		Kind:    "logs",
		Payload: req,
	}
	if err := s.hub.Enqueue(targetRow.ID, cmd, func(ev provider.AgentEvent) {
		if ev.LogLine != "" && onLine != nil {
			onLine(provider.RedactSecrets(ev.LogLine, secrets))
		}
		if ev.Done {
			select {
			case doneCh <- ev:
			default:
			}
		}
	}); err != nil {
		return err
	}
	defer s.hub.Unwatch(cmdID)

	liveness := time.NewTicker(15 * time.Second)
	defer liveness.Stop()
	for {
		select {
		case ev := <-doneCh:
			if ev.Error != "" {
				return errs.BadRequest(ev.Error)
			}
			return nil
		case <-streamCtx.Done():
			s.hub.CancelCommand(cmdID)
			return nil
		case <-liveness.C:
			if !s.hub.IsOnline(targetRow.ID) {
				s.hub.CancelCommand(cmdID)
				return errs.Conflict("target agent went offline")
			}
		}
	}
}

type ExecOpenInput struct {
	Service   string
	Container string
	Shell     string
	Cols      uint16
	Rows      uint16
}

// OpenExec validates project/service ownership, enforces concurrency limits, binds cancellation
// to the owner's session (for instant kick), and opens an interactive PTY shell locally or on a remote agent.
func (s *Service) OpenExec(
	ctx context.Context,
	sessionID int64,
	projectName string,
	in ExecOpenInput,
) (provider.ExecSession, context.Context, func(), error) {
	row, err := s.findActiveByName(ctx, projectName)
	if err != nil {
		return nil, nil, nil, err
	}
	targetRow, namespace, err := s.resolveRuntimeTarget(ctx, row)
	if err != nil {
		return nil, nil, nil, err
	}
	if targetRow == nil {
		return nil, nil, nil, errs.Conflict("project has no delivery target assigned")
	}

	req, err := provider.ValidateExecRequest(provider.ExecRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: namespace,
		Service:      in.Service,
		Container:    in.Container,
		Shell:        in.Shell,
		Cols:         in.Cols,
		Rows:         in.Rows,
	})
	if err != nil {
		return nil, nil, nil, errs.BadRequest(err.Error())
	}

	select {
	case s.execSem <- struct{}{}:
	default:
		return nil, nil, nil, errs.Conflict("too many active terminal sessions")
	}

	execCtx, cancel := context.WithCancel(ctx)
	unreg := s.registerLogStream(sessionID, cancel)
	var cleanOnce sync.Once
	cleanup := func() {
		cleanOnce.Do(func() {
			cancel()
			unreg()
			<-s.execSem
		})
	}

	var sess provider.ExecSession
	if targetRow.Mode == db.TargetModeLocal {
		opener, ok := s.executorFor(row.TargetType).(provider.ExecOpener)
		if !ok {
			cleanup()
			return nil, nil, nil, errs.BadRequest("local executor does not support interactive shell")
		}
		sess, err = opener.OpenExec(execCtx, req)
	} else {
		cmdID := fmt.Sprintf("exec-%d-%d", row.ID, time.Now().UnixNano())
		sess, err = provider.OpenRemoteExec(execCtx, s.hub, targetRow.ID, cmdID, req)
	}
	if err != nil {
		cleanup()
		var appErr *errs.Error
		if errors.As(err, &appErr) {
			return nil, nil, nil, err
		}
		return nil, nil, nil, errs.BadRequest(err.Error())
	}

	return sess, execCtx, cleanup, nil
}

// Never redirect an active deployment's operations to a newly configured destination.
func (s *Service) resolveRuntimeTarget(ctx context.Context, row *db.Project) (*db.Target, string, error) {
	id, namespace := row.TargetID, row.K8sNamespace
	if row.CurrentReleaseID != nil {
		id, namespace = row.CurrentTargetID, row.CurrentNamespace
		if id == nil {
			return nil, "", errs.NotFound("active release unavailable")
		}
	}
	if id == nil {
		return nil, namespace, nil
	}
	target, err := s.findActiveTarget(ctx, *id)
	return target, namespace, err
}

func deriveProjectState(targetType db.TargetType, current db.ProjectState, services []provider.ServiceRuntime) db.ProjectState {
	if len(services) == 0 {
		// Zero pods says nothing about remaining Kubernetes resources or scheduled jobs.
		if targetType == db.TargetTypeKubernetes {
			return current
		}
		return db.ProjectStateInactive
	}
	runningCount := 0
	for _, svc := range services {
		state := strings.ToLower(strings.TrimSpace(svc.State))
		health := strings.ToLower(strings.TrimSpace(svc.Health))
		status := strings.ToLower(strings.TrimSpace(svc.StatusText))

		if state == "restarting" || state == "dead" || state == "failed" ||
			health == "unhealthy" ||
			strings.HasPrefix(status, "restarting") {
			return db.ProjectStateUnhealthy
		}
		if state == "running" || state == "pending" || state == "starting" || strings.HasPrefix(status, "up ") {
			runningCount++
		}
	}
	if runningCount == 0 {
		return db.ProjectStateStopped
	}
	if runningCount < len(services) {
		return db.ProjectStateUnhealthy
	}
	return db.ProjectStateRunning
}

// reconcileProjectState aligns stored project state with observed containers when no deploy/action is active.
func (s *Service) reconcileProjectState(
	ctx context.Context,
	row *db.Project,
	services []provider.ServiceRuntime,
) (db.ProjectState, *int64) {
	derived := deriveProjectState(row.TargetType, row.State, services)
	nextReleaseID := row.CurrentReleaseID
	if derived == db.ProjectStateInactive {
		nextReleaseID = nil
	}
	if derived == row.State && nextReleaseID == row.CurrentReleaseID {
		return row.State, row.CurrentReleaseID
	}

	unlock, ok := s.locker.TryLock(row.Name)
	if !ok {
		return row.State, row.CurrentReleaseID
	}
	defer unlock()

	now := time.Now().UTC()
	q := s.db.NewUpdate().
		Model((*db.Project)(nil)).
		Set("state = ?, updated_at = ?", derived, now)
	if derived == db.ProjectStateInactive {
		q = q.Set("current_release_id = NULL")
	}
	// CAS on updated_at ensures a concurrent deploy/action that completed while inspecting always wins.
	res, err := q.Where("id = ? AND updated_at = ? AND deleted_at IS NULL", row.ID, row.UpdatedAt).Exec(ctx)
	if err != nil {
		return row.State, row.CurrentReleaseID
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if latest, lErr := s.findActiveByName(ctx, row.Name); lErr == nil {
			return latest.State, latest.CurrentReleaseID
		}
		return row.State, row.CurrentReleaseID
	}
	return derived, nextReleaseID
}

func (s *Service) executorFor(t db.TargetType) provider.Executor {
	if t == db.TargetTypeKubernetes {
		return s.k8sExec
	}
	return s.composeExec
}

func (s *Service) findActiveByName(ctx context.Context, name string) (*db.Project, error) {
	row := new(db.Project)
	err := s.activeProjects().
		Where("p.name = ?", strings.ToLower(strings.TrimSpace(name))).
		Scan(ctx, row)
	if err != nil {
		return nil, db.WrapErr(err)
	}
	return row, nil
}

func (s *Service) findActiveTarget(ctx context.Context, id int64) (*db.Target, error) {
	row := new(db.Target)
	err := s.db.NewSelect().
		Model(row).
		Where("id = ? AND deleted_at IS NULL", id).
		Scan(ctx)
	if err != nil {
		return nil, db.WrapErr(err)
	}
	return row, nil
}

func (s *Service) toView(p *db.Project) (ProjectView, error) {
	secrets, err := crypto.DecryptSecrets(s.secretKey, p.SecretsEncrypted)
	if err != nil {
		return ProjectView{}, fmt.Errorf("read secret keys: %w", err)
	}
	keys := make([]string, 0, len(secrets))
	for k := range secrets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	env := p.EnvVars
	if env == nil {
		env = map[string]string{}
	}
	return ProjectView{
		ID:               p.ID,
		Name:             p.Name,
		DisplayName:      p.DisplayName,
		Description:      p.Description,
		TargetType:       p.TargetType,
		TargetID:         p.TargetID,
		State:            p.State,
		ManifestYAML:     p.ManifestYAML,
		K8sNamespace:     p.K8sNamespace,
		EnvVars:          env,
		SecretKeys:       keys,
		CurrentReleaseID: p.CurrentReleaseID,
		CurrentTargetID:  p.CurrentTargetID,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}, nil
}
