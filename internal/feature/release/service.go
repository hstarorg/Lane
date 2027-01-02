package release

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/uptrace/bun"
)

const maxStepLogBytes = 2 << 20 // 2 MiB per step

type stepSpec struct {
	Order int64
	Key   string
	Name  string
}

var defaultSteps = []stepSpec{
	{Order: 1, Key: "preflight", Name: "Preflight check"},
	{Order: 2, Key: "prepare", Name: "Render & validate config"},
	{Order: 3, Key: "pull", Name: "Pull images"},
	{Order: 4, Key: "apply", Name: "Apply changes"},
	{Order: 5, Key: "verify", Name: "Verify readiness"},
}

type StepView struct {
	ID           int64         `json:"id"`
	StepOrder    int64         `json:"step_order"`
	StepKey      string        `json:"step_key"`
	StepName     string        `json:"step_name"`
	Status       db.StepStatus `json:"status"`
	ErrorMessage string        `json:"error_message"`
	LogText      string        `json:"log_text"`
	DurationMS   int64         `json:"duration_ms"`
}

type ReleaseView struct {
	ID                   int64             `json:"id"`
	ProjectID            int64             `json:"project_id"`
	TargetID             int64             `json:"target_id"`
	TargetName           string            `json:"target_name"`
	Seq                  int64             `json:"seq"`
	Version              string            `json:"version"`
	Note                 string            `json:"note"`
	Status               db.ReleaseStatus  `json:"status"`
	SnapshotManifest     string            `json:"snapshot_manifest"`
	SnapshotK8sNamespace string            `json:"snapshot_k8s_namespace"`
	SnapshotEnvVars      map[string]string `json:"snapshot_env_vars"`
	ErrorMessage         string            `json:"error_message"`
	CreatedAt            time.Time         `json:"created_at"`
	FinishedAt           *time.Time        `json:"finished_at"`
	Steps                []StepView        `json:"steps"`
}

type Service struct {
	db          *bun.DB
	secretKey   []byte
	locker      *provider.ProjectLocker
	hub         *provider.AgentHub
	composeExec provider.Executor
	k8sExec     provider.Executor
	stream      *LiveLogStream

	mu      sync.Mutex
	cancels map[int64]context.CancelFunc
	cmdIDs  map[int64]string
}

func NewService(
	database *bun.DB,
	secretKey []byte,
	locker *provider.ProjectLocker,
	hub *provider.AgentHub,
	composeExec provider.Executor,
	k8sExec provider.Executor,
	stream *LiveLogStream,
) *Service {
	return &Service{
		db:          database,
		secretKey:   secretKey,
		locker:      locker,
		hub:         hub,
		composeExec: composeExec,
		k8sExec:     k8sExec,
		stream:      stream,
		cancels:     make(map[int64]context.CancelFunc),
		cmdIDs:      make(map[int64]string),
	}
}

func (s *Service) Stream() *LiveLogStream {
	return s.stream
}

func (s *Service) RecoverOrphaned(ctx context.Context) error {
	now := time.Now().UTC()
	const msg = "server restarted during execution"

	return s.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		var ids []int64
		if err := tx.NewSelect().
			Model((*db.Release)(nil)).
			Column("id").
			Where("status IN (?)", bun.In([]db.ReleaseStatus{db.ReleaseStatusPending, db.ReleaseStatusRunning})).
			Scan(ctx, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if _, err := tx.NewUpdate().
			Model((*db.Release)(nil)).
			Set("status = ?, error_message = ?, finished_at = ?", db.ReleaseStatusFailed, msg, now).
			Where("id IN (?)", bun.In(ids)).
			Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewUpdate().
			Model((*db.ReleaseStep)(nil)).
			Set("status = ?, error_message = ?, finished_at = ?", db.StepStatusFailed, msg, now).
			Where("release_id IN (?) AND status IN (?)", bun.In(ids), bun.In([]db.StepStatus{db.StepStatusPending, db.StepStatusRunning})).
			Exec(ctx)
		return err
	})
}

func (s *Service) listQuery(summary bool) *bun.SelectQuery {
	q := s.db.NewSelect().Model((*db.Release)(nil)).
		Join("JOIN projects AS p ON p.id = r.project_id").
		Where("p.deleted_at IS NULL")
	if summary {
		// The workspace compares saved changes with the active deployment only.
		q.ExcludeColumn("snapshot_manifest", "snapshot_env_vars").
			ColumnExpr("CASE WHEN r.id = p.current_release_id THEN r.snapshot_manifest ELSE '' END AS snapshot_manifest").
			ColumnExpr("CASE WHEN r.id = p.current_release_id THEN r.snapshot_env_vars ELSE '{}' END AS snapshot_env_vars")
	}
	return q
}

func (s *Service) ListRecent(ctx context.Context, limit int, summary bool) ([]ReleaseView, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows []db.Release
	err := s.listQuery(summary).
		OrderExpr("r.created_at DESC, r.id DESC").
		Limit(int64(limit)).
		Scan(ctx, &rows)
	if err != nil {
		return nil, fmt.Errorf("list recent releases: %w", err)
	}
	return s.hydrateViews(ctx, rows, summary)
}

func (s *Service) ListByProject(ctx context.Context, projectName string, beforeSeq int64, limit int, summary bool) ([]ReleaseView, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	projectRow := new(db.Project)
	if err := s.db.NewSelect().
		Model(projectRow).
		Where("name = ? AND deleted_at IS NULL", strings.ToLower(strings.TrimSpace(projectName))).
		Scan(ctx); err != nil {
		return nil, db.WrapErr(err)
	}

	q := s.listQuery(summary).
		Where("r.project_id = ?", projectRow.ID).
		OrderExpr("seq DESC").
		Limit(int64(limit))
	if beforeSeq > 0 {
		q = q.Where("seq < ?", beforeSeq)
	}
	var rows []db.Release
	if err := q.Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("list project releases: %w", err)
	}
	return s.hydrateViews(ctx, rows, summary)
}

func (s *Service) GetByID(ctx context.Context, id int64) (ReleaseView, error) {
	row := new(db.Release)
	if err := s.db.NewSelect().Model(row).Where("id = ?", id).Scan(ctx); err != nil {
		return ReleaseView{}, db.WrapErr(err)
	}
	views, err := s.hydrateViews(ctx, []db.Release{*row}, false)
	if err != nil {
		return ReleaseView{}, err
	}
	return views[0], nil
}

func (s *Service) Create(ctx context.Context, projectName, version, note string) (ReleaseView, error) {
	unlock, ok := s.locker.TryLock(projectName)
	if !ok {
		return ReleaseView{}, errs.Conflict("another release or runtime action is already in progress for this project")
	}

	handedOff := false
	defer func() {
		if !handedOff {
			unlock()
		}
	}()

	projectRow := new(db.Project)
	if err := s.db.NewSelect().
		Model(projectRow).
		Where("name = ? AND deleted_at IS NULL", strings.ToLower(strings.TrimSpace(projectName))).
		Scan(ctx); err != nil {
		return ReleaseView{}, db.WrapErr(err)
	}

	if projectRow.TargetID == nil {
		return ReleaseView{}, errs.Conflict("select a delivery target before deploying this project")
	}
	targetRow := new(db.Target)
	if err := s.db.NewSelect().
		Model(targetRow).
		Where("id = ? AND deleted_at IS NULL", *projectRow.TargetID).
		Scan(ctx); err != nil {
		return ReleaseView{}, db.WrapErr(err)
	}
	if targetRow.Mode == db.TargetModeAgent && !s.hub.IsOnline(targetRow.ID) {
		return ReleaseView{}, errs.Conflict("target " + targetRow.Name + " is offline")
	}

	secrets, err := crypto.DecryptSecrets(s.secretKey, projectRow.SecretsEncrypted)
	if err != nil {
		return ReleaseView{}, fmt.Errorf("decrypt project secrets: %w", err)
	}
	registries, err := s.loadRegistryAuths(ctx)
	if err != nil {
		return ReleaseView{}, err
	}

	now := time.Now().UTC()
	var rel *db.Release
	var steps []db.ReleaseStep

	err = s.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		var maxSeq int64
		if err := tx.NewSelect().
			Model((*db.Release)(nil)).
			ColumnExpr("COALESCE(MAX(seq), 0)").
			Where("project_id = ?", projectRow.ID).
			Scan(ctx, &maxSeq); err != nil {
			return err
		}
		nextSeq := maxSeq + 1
		ver := strings.TrimSpace(version)
		if ver == "" {
			ver = fmt.Sprintf("r%d", nextSeq)
		}
		envSnapshot := projectRow.EnvVars
		if envSnapshot == nil {
			envSnapshot = map[string]string{}
		}
		rel = &db.Release{
			ProjectID:            projectRow.ID,
			TargetID:             targetRow.ID,
			Seq:                  nextSeq,
			Version:              ver,
			Note:                 strings.TrimSpace(note),
			Status:               db.ReleaseStatusPending,
			SnapshotManifest:     projectRow.ManifestYAML,
			SnapshotK8sNamespace: projectRow.K8sNamespace,
			SnapshotEnvVars:      envSnapshot,
			CreatedAt:            now,
		}
		if _, err := tx.NewInsert().Model(rel).Exec(ctx); err != nil {
			return db.WrapErr(err)
		}

		steps = make([]db.ReleaseStep, 0, len(defaultSteps))
		for _, spec := range defaultSteps {
			steps = append(steps, db.ReleaseStep{
				ReleaseID: rel.ID,
				StepOrder: spec.Order,
				StepKey:   spec.Key,
				StepName:  spec.Name,
				Status:    db.StepStatusPending,
				CreatedAt: now,
			})
		}
		if _, err := tx.NewInsert().Model(&steps).Exec(ctx); err != nil {
			return db.WrapErr(err)
		}
		return nil
	})
	if err != nil {
		return ReleaseView{}, err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancels[rel.ID] = cancel
	s.mu.Unlock()

	handedOff = true
	go s.runRelease(runCtx, unlock, projectRow, targetRow, rel, steps, secrets, registries)

	return toReleaseView(rel, targetRow.Name, steps), nil
}

func (s *Service) Cancel(ctx context.Context, releaseID int64) error {
	row := new(db.Release)
	if err := s.db.NewSelect().Model(row).Where("id = ?", releaseID).Scan(ctx); err != nil {
		return db.WrapErr(err)
	}
	if row.Status != db.ReleaseStatusPending && row.Status != db.ReleaseStatusRunning {
		return errs.Conflict("release is already finished")
	}

	s.mu.Lock()
	cancel := s.cancels[releaseID]
	cmdID := s.cmdIDs[releaseID]
	s.mu.Unlock()

	if cmdID != "" {
		s.hub.CancelCommand(cmdID)
	}
	if cancel != nil {
		cancel()
	}
	return nil
}

func (s *Service) loadRegistryAuths(ctx context.Context) ([]provider.RegistryAuth, error) {
	var rows []db.Registry
	if err := s.db.NewSelect().
		Model(&rows).
		OrderExpr("server ASC, id ASC").
		Scan(ctx); err != nil {
		return nil, fmt.Errorf("load registries: %w", err)
	}
	out := make([]provider.RegistryAuth, 0, len(rows))
	for _, r := range rows {
		dec, err := crypto.DecryptSecrets(s.secretKey, r.PasswordEncrypted)
		if err != nil {
			return nil, fmt.Errorf("decrypt registry %s credentials: %w", r.Server, err)
		}
		out = append(out, provider.RegistryAuth{
			Server:   r.Server,
			Username: r.Username,
			Password: dec["password"],
		})
	}
	return out, nil
}

// K8sCleanupKinds includes partial applies since the last successful prune at this destination.
func K8sCleanupKinds(ctx context.Context, database *bun.DB, projectID, targetID int64, namespace string) ([]string, error) {
	applied := database.NewSelect().Model((*db.Release)(nil)).
		Join("JOIN release_steps rs ON rs.release_id = r.id").
		Where("r.project_id = ? AND r.target_id = ? AND r.snapshot_k8s_namespace = ?", projectID, targetID, namespace).
		Where("rs.step_key = 'apply' AND rs.started_at IS NOT NULL")
	lastSuccess := applied.Clone().ColumnExpr("r.seq").Where("rs.status = ?", db.StepStatusSucceeded).
		OrderExpr("r.seq DESC").Limit(1)
	var snapshots []db.Release
	if err := applied.Column("snapshot_manifest", "snapshot_env_vars").
		Where("r.seq >= COALESCE((?), 0)", lastSuccess).Scan(ctx, &snapshots); err != nil {
		return nil, err
	}
	kinds := make(map[string]struct{})
	for _, snapshot := range snapshots {
		if err := provider.CollectK8sCleanupKinds(snapshot.SnapshotManifest, snapshot.SnapshotEnvVars, kinds); err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(kinds)), nil
}

func (s *Service) runRelease(
	ctx context.Context,
	unlock func(),
	projectRow *db.Project,
	targetRow *db.Target,
	rel *db.Release,
	steps []db.ReleaseStep,
	secrets map[string]string,
	registries []provider.RegistryAuth,
) {
	defer func() {
		s.mu.Lock()
		if cancel, ok := s.cancels[rel.ID]; ok {
			cancel()
			delete(s.cancels, rel.ID)
		}
		delete(s.cmdIDs, rel.ID)
		s.mu.Unlock()
		s.stream.CloseRelease(rel.ID)
		unlock()
	}()

	dbCtx := context.Background()
	stop := func(ev StreamEvent, logText string) {
		ev.Type, ev.ReleaseID = "done", rel.ID
		if err := s.finishStopped(dbCtx, ev, logText); err != nil {
			slog.Error("could not persist release outcome", "release_id", rel.ID, "err", err)
			return
		}
		s.stream.Publish(rel.ID, ev)
	}
	writeFailed := func(err error) {
		slog.Error("release state write failed", "release_id", rel.ID, "err", err)
		stop(StreamEvent{Status: db.ReleaseStatusFailed, StepStatus: db.StepStatusFailed,
			ErrorMessage: "could not save release state; check the deployment before retrying"}, "")
	}
	if _, err := s.db.NewUpdate().
		Model((*db.Release)(nil)).
		Set("status = ?, started_at = ?", db.ReleaseStatusRunning, time.Now().UTC()).
		Where("id = ?", rel.ID).
		Exec(dbCtx); err != nil {
		writeFailed(err)
		return
	}

	req := provider.ReleaseRequest{
		ProjectName:  projectRow.Name,
		TargetType:   projectRow.TargetType,
		ReleaseID:    rel.ID,
		Seq:          rel.Seq,
		Version:      rel.Version,
		ManifestYAML: rel.SnapshotManifest,
		K8sNamespace: rel.SnapshotK8sNamespace,
		EnvVars:      rel.SnapshotEnvVars,
		Secrets:      secrets,
	}
	// Only dispatch registry credentials whose host is actually referenced by this release's manifest.
	req.Registries = provider.FilterRegistriesForRelease(req, registries)
	if req.TargetType == db.TargetTypeKubernetes {
		kinds, err := K8sCleanupKinds(dbCtx, s.db, rel.ProjectID, rel.TargetID, req.K8sNamespace)
		if err != nil {
			slog.Error("load Kubernetes cleanup kinds", "release_id", rel.ID, "err", err)
			stop(StreamEvent{Status: db.ReleaseStatusFailed, ErrorMessage: "could not load Kubernetes cleanup history"}, "")
			return
		}
		req.CleanupKinds = kinds
	}

	var execImpl provider.Executor
	if targetRow.Mode == db.TargetModeLocal {
		if projectRow.TargetType == db.TargetTypeKubernetes {
			execImpl = s.k8sExec
		} else {
			execImpl = s.composeExec
		}
	}

	for idx := range steps {
		step := &steps[idx]
		if ctx.Err() != nil {
			stop(StreamEvent{Status: db.ReleaseStatusCanceled, StepStatus: db.StepStatusCanceled, ErrorMessage: "canceled by user"}, "")
			return
		}

		stepStart := time.Now().UTC()
		if _, err := s.db.NewUpdate().
			Model((*db.ReleaseStep)(nil)).
			Set("status = ?, started_at = ?", db.StepStatusRunning, stepStart).
			Where("id = ?", step.ID).
			Exec(dbCtx); err != nil {
			writeFailed(err)
			return
		}
		s.stream.Publish(rel.ID, StreamEvent{
			Type:       "step",
			ReleaseID:  rel.ID,
			Status:     db.ReleaseStatusRunning,
			StepOrder:  step.StepOrder,
			StepKey:    step.StepKey,
			StepStatus: db.StepStatusRunning,
		})

		var logMu sync.Mutex
		var logBuf strings.Builder
		logClosed := false
		appendLog := func(line string) {
			logMu.Lock()
			if logClosed {
				logMu.Unlock()
				return
			}
			if logBuf.Len()+len(line)+1 <= maxStepLogBytes {
				if logBuf.Len() > 0 {
					logBuf.WriteByte('\n')
				}
				logBuf.WriteString(line)
			}
			logMu.Unlock()
			s.stream.Publish(rel.ID, StreamEvent{
				Type:      "log",
				ReleaseID: rel.ID,
				StepOrder: step.StepOrder,
				StepKey:   step.StepKey,
				LogLine:   line,
			})
		}
		snapshotLog := func() string {
			logMu.Lock()
			logClosed = true
			text := logBuf.String()
			logMu.Unlock()
			return text
		}

		var stepErr error
		if targetRow.Mode == db.TargetModeLocal {
			if execImpl == nil {
				stepErr = errors.New("no local executor available")
			} else {
				stepErr = execImpl.RunStep(ctx, req, step.StepKey, appendLog)
			}
		} else {
			stepErr = s.runRemoteStep(ctx, targetRow.ID, rel.ID, req, step.StepKey, appendLog)
		}

		stepEnd := time.Now().UTC()
		stepLogText := snapshotLog()
		if stepErr != nil || ctx.Err() != nil {
			ev := StreamEvent{StepOrder: step.StepOrder, StepKey: step.StepKey}
			if ctx.Err() != nil {
				ev.Status, ev.StepStatus, ev.ErrorMessage = db.ReleaseStatusCanceled, db.StepStatusCanceled, "canceled by user"
			} else {
				ev.Status, ev.StepStatus = db.ReleaseStatusFailed, db.StepStatusFailed
				ev.ErrorMessage = provider.RedactSecrets(stepErr.Error(), provider.MergeRedactSecrets(secrets, registries))
				slog.Warn("release failed", "release_id", rel.ID, "project", projectRow.Name, "step", step.StepKey, "err", ev.ErrorMessage)
			}
			stop(ev, stepLogText)
			return
		}

		if _, err := s.db.NewUpdate().
			Model((*db.ReleaseStep)(nil)).
			Set("status = ?, log_text = ?, finished_at = ?", db.StepStatusSucceeded, stepLogText, stepEnd).
			Where("id = ?", step.ID).
			Exec(dbCtx); err != nil {
			writeFailed(err)
			return
		}
		s.stream.Publish(rel.ID, StreamEvent{
			Type:       "step",
			ReleaseID:  rel.ID,
			Status:     db.ReleaseStatusRunning,
			StepOrder:  step.StepOrder,
			StepKey:    step.StepKey,
			StepStatus: db.StepStatusSucceeded,
		})
	}

	finished := time.Now().UTC()
	if err := s.db.RunInTx(dbCtx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().
			Model((*db.Release)(nil)).
			Set("status = ?, finished_at = ?", db.ReleaseStatusSucceeded, finished).
			Where("id = ?", rel.ID).
			Exec(ctx); err != nil {
			return err
		}
		res, err := tx.NewUpdate().
			Model((*db.Project)(nil)).
			Set("state = ?, current_release_id = ?, updated_at = ?", db.ProjectStateRunning, rel.ID, finished).
			Where("id = ? AND deleted_at IS NULL", projectRow.ID).
			Exec(ctx)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return errors.New("project no longer active")
		}
		return nil
	}); err != nil {
		writeFailed(err)
		return
	}
	s.stream.Publish(rel.ID, StreamEvent{
		Type:      "done",
		ReleaseID: rel.ID,
		Status:    db.ReleaseStatusSucceeded,
	})
	slog.Info("release succeeded", "release_id", rel.ID, "project", projectRow.Name, "seq", rel.Seq)
}

func (s *Service) runRemoteStep(
	ctx context.Context,
	targetID, releaseID int64,
	req provider.ReleaseRequest,
	stepKey string,
	onLog func(string),
) error {
	cmdID := fmt.Sprintf("rel-%d-%s-%d", releaseID, stepKey, time.Now().UnixNano())
	s.mu.Lock()
	s.cmdIDs[releaseID] = cmdID
	s.mu.Unlock()

	doneCh := make(chan provider.AgentEvent, 1)
	cmd := provider.AgentCommand{
		ID:         cmdID,
		Kind:       "release_step",
		TimeoutSec: 300,
		Payload: provider.ReleaseStepPayload{
			StepKey: stepKey,
			Request: req,
		},
	}
	if err := s.hub.Enqueue(targetID, cmd, func(ev provider.AgentEvent) {
		if ev.LogLine != "" {
			onLog(ev.LogLine)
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

	stepTimeout := time.NewTimer(5 * time.Minute)
	defer stepTimeout.Stop()
	liveness := time.NewTicker(15 * time.Second)
	defer liveness.Stop()

	for {
		select {
		case ev := <-doneCh:
			if ev.Error != "" {
				return errors.New(ev.Error)
			}
			return nil
		case <-ctx.Done():
			s.hub.CancelCommand(cmdID)
			return ctx.Err()
		case <-stepTimeout.C:
			s.hub.CancelCommand(cmdID)
			return errors.New("remote agent timed out during step " + stepKey)
		case <-liveness.C:
			if !s.hub.IsOnline(targetID) {
				s.hub.CancelCommand(cmdID)
				return errors.New("target agent went offline during step " + stepKey)
			}
		}
	}
}

func (s *Service) finishStopped(ctx context.Context, ev StreamEvent, logText string) error {
	now := time.Now().UTC()
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().Model((*db.ReleaseStep)(nil)).
			Set("status = ?, error_message = ?, log_text = ?, finished_at = ?", ev.StepStatus, ev.ErrorMessage, logText, now).
			Where("release_id = ? AND status = ?", ev.ReleaseID, db.StepStatusRunning).
			Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model((*db.ReleaseStep)(nil)).
			Set("status = ?", db.StepStatusSkipped).
			Where("release_id = ? AND status = ?", ev.ReleaseID, db.StepStatusPending).
			Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewUpdate().Model((*db.Release)(nil)).
			Set("status = ?, error_message = ?, finished_at = ?", ev.Status, ev.ErrorMessage, now).
			Where("id = ? AND status IN (?, ?)", ev.ReleaseID, db.ReleaseStatusPending, db.ReleaseStatusRunning).
			Exec(ctx)
		return err
	})
}

func (s *Service) hydrateViews(ctx context.Context, rows []db.Release, summary bool) ([]ReleaseView, error) {
	if len(rows) == 0 {
		return []ReleaseView{}, nil
	}
	releaseIDs := make([]int64, 0, len(rows))
	targetIDSet := make(map[int64]struct{}, len(rows))
	for _, r := range rows {
		releaseIDs = append(releaseIDs, r.ID)
		targetIDSet[r.TargetID] = struct{}{}
	}
	targetIDs := make([]int64, 0, len(targetIDSet))
	for id := range targetIDSet {
		targetIDs = append(targetIDs, id)
	}

	var targets []db.Target
	if err := s.db.NewSelect().
		Model(&targets).
		Column("id", "name").
		Where("id IN (?)", bun.In(targetIDs)).
		Scan(ctx); err != nil {
		return nil, fmt.Errorf("load release target names: %w", err)
	}
	targetNames := make(map[int64]string, len(targets))
	for _, t := range targets {
		targetNames[t.ID] = t.Name
	}

	stepsByRel := make(map[int64][]db.ReleaseStep, len(rows))
	if !summary {
		var allSteps []db.ReleaseStep
		if err := s.db.NewSelect().
			Model(&allSteps).
			Where("release_id IN (?)", bun.In(releaseIDs)).
			OrderExpr("release_id ASC, step_order ASC").
			Scan(ctx); err != nil {
			return nil, fmt.Errorf("load release steps: %w", err)
		}
		for _, st := range allSteps {
			stepsByRel[st.ReleaseID] = append(stepsByRel[st.ReleaseID], st)
		}
	}

	out := make([]ReleaseView, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		tName := targetNames[r.TargetID]
		if tName == "" {
			tName = fmt.Sprintf("target-%d", r.TargetID)
		}
		out = append(out, toReleaseView(r, tName, stepsByRel[r.ID]))
	}
	return out, nil
}

func toReleaseView(r *db.Release, targetName string, steps []db.ReleaseStep) ReleaseView {
	stepViews := make([]StepView, 0, len(steps))
	for _, st := range steps {
		var dur int64
		if st.StartedAt != nil && st.FinishedAt != nil {
			dur = max(0, st.FinishedAt.Sub(*st.StartedAt).Milliseconds())
		}
		stepViews = append(stepViews, StepView{
			ID:           st.ID,
			StepOrder:    st.StepOrder,
			StepKey:      st.StepKey,
			StepName:     st.StepName,
			Status:       st.Status,
			ErrorMessage: st.ErrorMessage,
			LogText:      st.LogText,
			DurationMS:   dur,
		})
	}
	env := r.SnapshotEnvVars
	if env == nil {
		env = map[string]string{}
	}
	return ReleaseView{
		ID:                   r.ID,
		ProjectID:            r.ProjectID,
		TargetID:             r.TargetID,
		TargetName:           targetName,
		Seq:                  r.Seq,
		Version:              r.Version,
		Note:                 r.Note,
		Status:               r.Status,
		SnapshotManifest:     r.SnapshotManifest,
		SnapshotK8sNamespace: r.SnapshotK8sNamespace,
		SnapshotEnvVars:      env,
		ErrorMessage:         r.ErrorMessage,
		CreatedAt:            r.CreatedAt,
		FinishedAt:           r.FinishedAt,
		Steps:                stepViews,
	}
}
