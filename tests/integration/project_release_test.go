package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

type stubExecutor struct {
	failStep         string
	servicesOverride *[]provider.ServiceRuntime
}

func (e *stubExecutor) RunStep(_ context.Context, req provider.ReleaseRequest, stepKey string, onLog func(string)) error {
	onLog(provider.RedactSecrets("running "+stepKey+" with secret "+req.Secrets["API_SECRET"], req.Secrets))
	if e.failStep == stepKey {
		return fmt.Errorf("simulated failure on %s", stepKey)
	}
	return nil
}

func (e *stubExecutor) RunAction(_ context.Context, _ provider.ActionRequest) error {
	return nil
}

func (e *stubExecutor) InspectServices(_ context.Context, req provider.ActionRequest) ([]provider.ServiceRuntime, error) {
	if e.servicesOverride != nil {
		return *e.servicesOverride, nil
	}
	return []provider.ServiceRuntime{
		{
			Name:          "app",
			ContainerName: req.ProjectName + "-app-1",
			Image:         "nginx:1.0.0",
			State:         "running",
			Health:        "healthy",
			StatusText:    "Up 5 minutes (healthy)",
			Ports: []provider.PortMapping{
				{HostIP: "0.0.0.0", PublishedPort: 8080, TargetPort: 80, Protocol: "tcp"},
			},
		},
	}, nil
}

func (e *stubExecutor) StreamLogs(_ context.Context, req provider.LogRequest, onLine func(string)) error {
	onLine(provider.RedactSecrets("app-1 | ready with secret "+req.Secrets["API_SECRET"], req.Secrets))
	return nil
}

func TestProjectSecretsReleaseAndRuntimeActions(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("integration-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	execStub := &stubExecutor{}
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-full")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	authSvc.SetSessionKickHook(logStream.KickSession)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, execStub, execStub)
	releaseSvc := release.NewService(database, secretKey, locker, hub, execStub, execStub, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	// Setup owner.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Seed a built-in local-docker target directly so releases run locally through stubExecutor.
	now := time.Now().UTC()
	localTarget := &db.Target{
		Name:       "local-docker",
		TargetType: db.TargetTypeDockerCompose,
		Mode:       db.TargetModeLocal,
		LastSeenAt: &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if _, err := database.NewInsert().Model(localTarget).Exec(ctx); err != nil {
		t.Fatalf("insert local target: %v", err)
	}

	// Create a project without explicit identifier -> auto-generates prj-xxxxxxxx.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "博客 API",
		"description":   "Demo service",
		"target_type":   "docker_compose",
		"target_id":     localTarget.ID,
		"manifest_yaml": "services:\n  app:\n    image: nginx:${VERSION}\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}
	var createdProjResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &createdProjResp)
	projectID := createdProjResp.Project.Name
	if !strings.HasPrefix(projectID, "prj-") || len(projectID) != 12 {
		t.Fatalf("expected auto-generated prj-<8chars>, got %q", projectID)
	}
	if createdProjResp.Project.DisplayName != "博客 API" {
		t.Fatalf("expected display_name 博客 API, got %q", createdProjResp.Project.DisplayName)
	}

	// Update env vars and write-only secrets -> response exposes keys only, never values.
	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projectID, map[string]any{
		"env_vars":    map[string]string{"LOG_LEVEL": "info"},
		"secrets_set": map[string]string{"API_SECRET": "super-secret-value-999"},
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /projects/%s = %d %s", projectID, rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "super-secret-value-999") {
		t.Fatalf("secret plaintext leaked in PATCH response: %s", rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)
	if len(projResp.Project.SecretKeys) != 1 || projResp.Project.SecretKeys[0] != "API_SECRET" {
		t.Fatalf("expected secret_keys=[API_SECRET], got %+v", projResp.Project.SecretKeys)
	}

	// Dedicated reveal endpoint requires auth and returns decrypted secrets with Cache-Control: no-store.
	if rec := doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/secrets", nil, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /secrets = %d, want 401", rec.Code)
	}
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/secrets", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /secrets = %d %s", rec.Code, rec.Body.String())
	}
	if gotCC := rec.Header().Get("Cache-Control"); gotCC != "no-store" {
		t.Fatalf("GET /secrets Cache-Control = %q, want no-store", gotCC)
	}
	var secretsResp struct {
		Secrets map[string]string `json:"secrets"`
	}
	decodeJSON(t, rec, &secretsResp)
	if secretsResp.Secrets["API_SECRET"] != "super-secret-value-999" {
		t.Fatalf("unexpected revealed secrets: %+v", secretsResp.Secrets)
	}

	// Trigger a release and wait briefly for background 5-step runner to complete.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/releases", map[string]string{
		"version": "1.0.0",
		"note":    "initial deploy",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	var finalRel release.ReleaseView
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", relResp.Release.ID), nil, cookie, nil)
		decodeJSON(t, rec, &relResp)
		finalRel = relResp.Release
		if finalRel.Status == db.ReleaseStatusSucceeded {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalRel.Status != db.ReleaseStatusSucceeded || len(finalRel.Steps) != 5 {
		t.Fatalf("expected succeeded 5-step release, got %+v", finalRel)
	}
	for _, st := range finalRel.Steps {
		if strings.Contains(st.LogText, "super-secret-value-999") {
			t.Fatalf("secret leaked in step %s log: %s", st.StepKey, st.LogText)
		}
		if !strings.Contains(st.LogText, "***") {
			t.Fatalf("expected redacted *** in step %s log: %s", st.StepKey, st.LogText)
		}
	}

	// Project is now running -> inspect runtime services/ports & live SSE logs (with secret redaction).
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime = %d %s", rec.Code, rec.Body.String())
	}
	var runtimeResp struct {
		Services []provider.ServiceRuntime `json:"services"`
	}
	decodeJSON(t, rec, &runtimeResp)
	if len(runtimeResp.Services) != 1 || runtimeResp.Services[0].Name != "app" || len(runtimeResp.Services[0].Ports) != 1 || runtimeResp.Services[0].Ports[0].PublishedPort != 8080 {
		t.Fatalf("unexpected runtime inspection: %+v", runtimeResp.Services)
	}

	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/logs/stream?service=app&tail=50", nil, cookie, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "event: log") {
		t.Fatalf("GET /logs/stream = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "super-secret-value-999") || !strings.Contains(rec.Body.String(), "***") {
		t.Fatalf("expected redacted runtime logs, got %s", rec.Body.String())
	}

	// Project is now running -> delete must fail with 409.
	if rec := doJSON(srv, http.MethodDelete, "/api/v1/projects/"+projectID, nil, cookie, nil); rec.Code != http.StatusConflict {
		t.Fatalf("DELETE running project = %d, want 409", rec.Code)
	}

	// Runtime actions: restart -> stop -> start -> down (none of them add releases).
	for _, tc := range []struct {
		action string
		want   db.ProjectState
	}{
		{"restart", db.ProjectStateRunning},
		{"stop", db.ProjectStateStopped},
		{"start", db.ProjectStateRunning},
		{"down", db.ProjectStateInactive},
	} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/actions/"+tc.action, nil, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("action %s = %d %s", tc.action, rec.Code, rec.Body.String())
		}
		decodeJSON(t, rec, &projResp)
		if projResp.Project.State != tc.want {
			t.Fatalf("after %s state = %s, want %s", tc.action, projResp.Project.State, tc.want)
		}
	}
	if projResp.Project.CurrentReleaseID != nil {
		t.Fatalf("expected current_release_id nil after down")
	}

	// Verify release history still has exactly 1 release (runtime actions did not pollute releases).
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/releases", nil, cookie, nil)
	var listRelResp struct {
		Releases []release.ReleaseView `json:"releases"`
	}
	decodeJSON(t, rec, &listRelResp)
	if len(listRelResp.Releases) != 1 {
		t.Fatalf("expected 1 release, got %d", len(listRelResp.Releases))
	}

	// Verify SSE stream serves snapshot for completed release cleanly.
	rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d/stream", relResp.Release.ID), nil, cookie, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "event: snapshot") {
		t.Fatalf("SSE stream = %d %s", rec.Code, rec.Body.String())
	}

	// Delete now succeeds because project is inactive.
	if rec := doJSON(srv, http.MethodDelete, "/api/v1/projects/"+projectID, nil, cookie, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE inactive project = %d, want 204", rec.Code)
	}
}

func TestCreateProjectWithoutTarget(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("integration-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	execStub := &stubExecutor{}
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-no-target")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, execStub, execStub)
	releaseSvc := release.NewService(database, secretKey, locker, hub, execStub, execStub, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Create a Kubernetes project with no target assigned (target_id omitted / null).
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "Pending K8s App",
		"target_type":   "kubernetes",
		"k8s_namespace": "prod",
		"manifest_yaml": "apiVersion: v1\nkind: ConfigMap\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects without target = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)
	if projResp.Project.TargetID != nil {
		t.Fatalf("expected target_id nil, got %v", *projResp.Project.TargetID)
	}
	projectID := projResp.Project.Name

	// Updating manifest while unassigned succeeds and keeps target_id nil.
	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projectID, map[string]any{
		"manifest_yaml": "apiVersion: v1\nkind: Namespace\n",
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH unassigned project = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &projResp)
	if projResp.Project.TargetID != nil {
		t.Fatalf("expected target_id still nil after patch, got %v", *projResp.Project.TargetID)
	}

	// Triggering a release without a target must return 409 Conflict.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/releases", map[string]string{
		"version": "1.0.0",
	}, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST /releases without target = %d %s, want 409", rec.Code, rec.Body.String())
	}

	// Add a matching target later, assign it, and verify target_id is saved.
	now := time.Now().UTC()
	k8sTarget := &db.Target{
		Name:       "local-k8s",
		TargetType: db.TargetTypeKubernetes,
		Mode:       db.TargetModeLocal,
		LastSeenAt: &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if _, err := database.NewInsert().Model(k8sTarget).Exec(ctx); err != nil {
		t.Fatalf("insert k8s target: %v", err)
	}

	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projectID, map[string]any{
		"target_id": k8sTarget.ID,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH assign target = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &projResp)
	if projResp.Project.TargetID == nil || *projResp.Project.TargetID != k8sTarget.ID {
		t.Fatalf("expected target_id=%d, got %v", k8sTarget.ID, projResp.Project.TargetID)
	}
}

func TestRuntimeTargetResolutionAndStateReconciliation(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("reconcile-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	execStub := &stubExecutor{}
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-reconcile")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, execStub, execStub)
	releaseSvc := release.NewService(database, secretKey, locker, hub, execStub, execStub, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	now := time.Now().UTC()
	localTarget := &db.Target{
		Name:       "local-docker",
		TargetType: db.TargetTypeDockerCompose,
		Mode:       db.TargetModeLocal,
		LastSeenAt: &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	remoteTarget := &db.Target{
		Name:       "remote-offline",
		TargetType: db.TargetTypeDockerCompose,
		Mode:       db.TargetModeAgent,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if _, err := database.NewInsert().Model(localTarget).Exec(ctx); err != nil {
		t.Fatalf("insert local target: %v", err)
	}
	if _, err := database.NewInsert().Model(remoteTarget).Exec(ctx); err != nil {
		t.Fatalf("insert remote target: %v", err)
	}

	// Create and deploy project on local-docker.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "Wiki",
		"target_type":   "docker_compose",
		"target_id":     localTarget.ID,
		"manifest_yaml": "services:\n  app:\n    image: nginx:latest\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)
	projectID := projResp.Project.Name

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/releases", map[string]string{}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", relResp.Release.ID), nil, cookie, nil)
		decodeJSON(t, rec, &relResp)
		if relResp.Release.Status == db.ReleaseStatusSucceeded {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if relResp.Release.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("release did not succeed: %+v", relResp.Release)
	}

	// Reassign configured target to offline remote agent without redeploying.
	// InspectRuntime must still inspect the active release's local-docker target!
	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projectID, map[string]any{
		"target_id": remoteTarget.ID,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH target = %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime after target change = %d %s", rec.Code, rec.Body.String())
	}
	var snap project.RuntimeSnapshot
	decodeJSON(t, rec, &snap)
	if snap.TargetName != "local-docker" || snap.State != db.ProjectStateRunning || len(snap.Services) != 1 {
		t.Fatalf("expected active release target local-docker running, got %+v", snap)
	}

	// Simulate crash-looping restarting container -> reconciles to unhealthy (not green running) and allows stop.
	restarting := []provider.ServiceRuntime{{
		Name:          "app",
		ContainerName: projectID + "-app-1",
		State:         "restarting",
		StatusText:    "Restarting (0) 5 seconds ago",
	}}
	execStub.servicesOverride = &restarting
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime restarting = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &snap)
	if snap.State != db.ProjectStateUnhealthy || snap.CurrentReleaseID == nil {
		t.Fatalf("expected reconciled unhealthy state for restarting container, got %+v", snap)
	}

	// Unhealthy container with healthcheck failing or partial stack exit also reconciles to unhealthy.
	partial := []provider.ServiceRuntime{
		{Name: "app", ContainerName: projectID + "-app-1", State: "running", StatusText: "Up 2 minutes"},
		{Name: "worker", ContainerName: projectID + "-worker-1", State: "exited", StatusText: "Exited (1) 5 seconds ago"},
	}
	execStub.servicesOverride = &partial
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime partial = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &snap)
	if snap.State != db.ProjectStateUnhealthy {
		t.Fatalf("expected unhealthy state for partial stack failure, got %+v", snap)
	}

	// Stop action must be permitted when project is unhealthy (to break restart loops).
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/actions/stop", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /actions/stop on unhealthy = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &projResp)
	if projResp.Project.State != db.ProjectStateStopped {
		t.Fatalf("expected stopped after stopping unhealthy project, got %+v", projResp.Project)
	}

	// Simulate external stop (all containers exited) -> state reconciles to stopped while keeping current_release_id.
	exited := []provider.ServiceRuntime{{Name: "app", ContainerName: projectID + "-app-1", State: "exited"}}
	execStub.servicesOverride = &exited
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime exited = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &snap)
	if snap.State != db.ProjectStateStopped || snap.CurrentReleaseID == nil {
		t.Fatalf("expected reconciled stopped state with release preserved, got %+v", snap)
	}

	// Simulate external container removal (0 containers) -> state reconciles to inactive and clears current_release_id.
	empty := []provider.ServiceRuntime{}
	execStub.servicesOverride = &empty
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime empty = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &snap)
	if snap.State != db.ProjectStateInactive || snap.CurrentReleaseID != nil {
		t.Fatalf("expected reconciled inactive state with nil release, got %+v", snap)
	}

	// Persisted project row matches reconciled inactive state.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projectID, nil, cookie, nil)
	decodeJSON(t, rec, &projResp)
	if projResp.Project.State != db.ProjectStateInactive || projResp.Project.CurrentReleaseID != nil {
		t.Fatalf("expected persisted inactive project, got %+v", projResp.Project)
	}
}
