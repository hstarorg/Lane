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
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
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
}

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

func (s *Service) List(ctx context.Context) ([]ProjectView, error) {
	var rows []db.Project
	err := s.db.NewSelect().
		Model(&rows).
		Where("deleted_at IS NULL").
		OrderExpr("updated_at DESC, id DESC").
		Scan(ctx)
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
		if row.State != db.ProjectStateRunning {
			return ProjectView{}, errs.Conflict("project must be running to " + string(action))
		}
	case provider.ActionDown:
		if row.State == db.ProjectStateInactive {
			return ProjectView{}, errs.Conflict("project is already inactive")
		}
	}

	unlock, ok := s.locker.TryLock(row.ID)
	if !ok {
		return ProjectView{}, errs.Conflict("another release or runtime action is already in progress for this project")
	}
	defer unlock()

	if row.TargetID == nil {
		return ProjectView{}, errs.Conflict("project has no delivery target assigned")
	}
	targetRow, err := s.findActiveTarget(ctx, *row.TargetID)
	if err != nil {
		return ProjectView{}, err
	}
	req := provider.ActionRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: row.K8sNamespace,
		Action:       action,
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
			ID:      fmt.Sprintf("action-%d-%d", row.ID, time.Now().UnixNano()),
			Kind:    "action",
			Payload: req,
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
		select {
		case ev := <-doneCh:
			if ev.Error != "" {
				return ProjectView{}, errs.BadRequest(ev.Error)
			}
		case <-ctx.Done():
			return ProjectView{}, ctx.Err()
		case <-time.After(30 * time.Second):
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

func (s *Service) InspectRuntime(ctx context.Context, name string) ([]provider.ServiceRuntime, error) {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if row.TargetID == nil {
		return []provider.ServiceRuntime{}, nil
	}
	targetRow, err := s.findActiveTarget(ctx, *row.TargetID)
	if err != nil {
		return nil, err
	}
	req := provider.ActionRequest{
		ProjectName:  row.Name,
		TargetType:   row.TargetType,
		K8sNamespace: row.K8sNamespace,
	}

	if targetRow.Mode == db.TargetModeLocal {
		execImpl := s.executorFor(row.TargetType)
		if execImpl == nil {
			return []provider.ServiceRuntime{}, nil
		}
		services, err := execImpl.InspectServices(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("inspect runtime: %w", err)
		}
		if services == nil {
			return []provider.ServiceRuntime{}, nil
		}
		return services, nil
	}

	doneCh := make(chan provider.AgentEvent, 1)
	cmd := provider.AgentCommand{
		ID:      fmt.Sprintf("inspect-%d-%d", row.ID, time.Now().UnixNano()),
		Kind:    "inspect",
		Payload: req,
	}
	if err := s.hub.Enqueue(targetRow.ID, cmd, func(ev provider.AgentEvent) {
		if ev.Done {
			select {
			case doneCh <- ev:
			default:
			}
		}
	}); err != nil {
		return nil, err
	}
	select {
	case ev := <-doneCh:
		if ev.Error != "" {
			return nil, errs.BadRequest(ev.Error)
		}
		var services []provider.ServiceRuntime
		if len(ev.Data) > 0 {
			if err := json.Unmarshal(ev.Data, &services); err != nil {
				return nil, fmt.Errorf("decode remote services: %w", err)
			}
		}
		if services == nil {
			services = []provider.ServiceRuntime{}
		}
		return services, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(15 * time.Second):
		return nil, errs.Conflict("timed out waiting for remote agent inspection")
	}
}

func (s *Service) StreamLogs(
	ctx context.Context,
	sessionID int64,
	name string,
	serviceName string,
	tail int,
	onLine func(line string),
) error {
	row, err := s.findActiveByName(ctx, name)
	if err != nil {
		return err
	}
	if row.TargetID == nil {
		return errs.Conflict("project has no delivery target assigned")
	}
	targetRow, err := s.findActiveTarget(ctx, *row.TargetID)
	if err != nil {
		return err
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
		K8sNamespace: row.K8sNamespace,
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

	select {
	case ev := <-doneCh:
		if ev.Error != "" {
			return errs.BadRequest(ev.Error)
		}
		return nil
	case <-streamCtx.Done():
		s.hub.CancelCommand(cmdID)
		return nil
	}
}

func (s *Service) executorFor(t db.TargetType) provider.Executor {
	if t == db.TargetTypeKubernetes {
		return s.k8sExec
	}
	return s.composeExec
}

func (s *Service) findActiveByName(ctx context.Context, name string) (*db.Project, error) {
	row := new(db.Project)
	err := s.db.NewSelect().
		Model(row).
		Where("name = ? AND deleted_at IS NULL", strings.ToLower(strings.TrimSpace(name))).
		Scan(ctx)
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
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}, nil
}
