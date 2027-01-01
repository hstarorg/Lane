package integration_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

	execStub.servicesOverride = &[]provider.ServiceRuntime{}
	rel, err := releaseSvc.Create(ctx, projectID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := waitForReleaseTerminal(t, srv, cookie, rel.ID); got.Status != db.ReleaseStatusSucceeded {
		t.Fatal(got.Status)
	}
	snap, err := projectSvc.InspectRuntime(ctx, projectID)
	if err != nil || snap.State != db.ProjectStateRunning || snap.CurrentReleaseID == nil || *snap.CurrentReleaseID != rel.ID {
		t.Fatalf("zero pods lost the active deployment: %+v, %v", snap, err)
	}
	if _, err := projectSvc.RunAction(ctx, projectID, provider.ActionDown); err != nil {
		t.Fatal(err)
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

	// A missing deployment target must not redirect actions to the configured target.
	if _, err := database.ExecContext(ctx, "UPDATE projects SET current_release_id = ?, state = 'running' WHERE name = ?", relResp.Release.ID, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, "UPDATE targets SET deleted_at = ? WHERE id = ?", now, localTarget.ID); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(srv, http.MethodPost, "/api/v1/projects/"+projectID+"/actions/down", nil, cookie, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing deployed target = %d %s, want 404", rec.Code, rec.Body.String())
	}

}

type snapshotRecorder struct {
	*httptest.ResponseRecorder
	onSnapshot func()
}

func (r *snapshotRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.onSnapshot()
}

type controllableReleaseExecutor struct {
	stubExecutor
	mu           sync.Mutex
	applyEntered chan struct{}
	applyGate    chan struct{}
	logsEntered  chan struct{}
}

func (e *controllableReleaseExecutor) resetApply() {
	e.mu.Lock()
	e.applyEntered = make(chan struct{}, 1)
	e.applyGate = make(chan struct{})
	e.mu.Unlock()
}

func (e *controllableReleaseExecutor) RunStep(ctx context.Context, req provider.ReleaseRequest, stepKey string, onLog func(string)) error {
	if stepKey == "apply" {
		onLog("apply-started")
		e.mu.Lock()
		entered := e.applyEntered
		gate := e.applyGate
		e.mu.Unlock()
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-gate:
			onLog("apply-done")
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return e.stubExecutor.RunStep(ctx, req, stepKey, onLog)
}

func (e *controllableReleaseExecutor) StreamLogs(ctx context.Context, _ provider.LogRequest, onLine func(string)) error {
	onLine("live-container-log")
	select {
	case e.logsEntered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil
}

func TestLiveReleaseSSECancelKickAndRecovery(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("live-sse-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	execCtrl := &controllableReleaseExecutor{
		logsEntered: make(chan struct{}, 2),
	}
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-live-sse")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	authSvc.SetSessionKickHook(logStream.KickSession)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, execCtrl, execCtrl)
	authSvc.SetSessionKickHook(projectSvc.KickSession)
	releaseSvc := release.NewService(database, secretKey, locker, hub, execCtrl, execCtrl, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Setup primary session (session 1).
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	cookie1 := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Login helper for secondary sessions (used to test instant kick closing live SSE).
	loginSession := func() (*http.Cookie, int64) {
		r := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "owner",
			"password": "password-123",
		}, nil, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("login = %d %s", r.Code, r.Body.String())
		}
		c := findCookie(r.Result().Cookies(), auth.SessionCookieName)
		meRec := doJSON(srv, http.MethodGet, "/api/v1/auth/me", nil, c, nil)
		var me struct {
			SessionID int64 `json:"session_id"`
		}
		decodeJSON(t, meRec, &me)
		return c, me.SessionID
	}

	// Seed local-docker target and create project.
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

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":          "stream-app",
		"display_name":  "Stream App",
		"target_type":   "docker_compose",
		"target_id":     localTarget.ID,
		"manifest_yaml": "services:\n  app:\n    image: nginx:alpine\n",
	}, cookie1, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}

	// Verify GET /api/v1/projects list endpoint.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects", nil, cookie1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /projects = %d %s", rec.Code, rec.Body.String())
	}
	var projList struct {
		Projects []project.ProjectView `json:"projects"`
	}
	decodeJSON(t, rec, &projList)
	if len(projList.Projects) != 1 || projList.Projects[0].Name != "stream-app" {
		t.Fatalf("GET /projects = %+v", projList.Projects)
	}

	// 1. Start Release #1 paused in apply step; verify Session 2 live SSE is severed immediately on kick,
	//    then Session 1 cancels the release and observes live SSE done(canceled).
	execCtrl.resetApply()
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/stream-app/releases", map[string]string{
		"version": "1.0.0",
	}, cookie1, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases #1 = %d %s", rec.Code, rec.Body.String())
	}
	var rel1Resp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &rel1Resp)

	select {
	case <-execCtrl.applyEntered:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for release #1 to enter apply step")
	}

	if rec := doJSON(srv, http.MethodDelete, "/api/v1/projects/STREAM-APP", nil, cookie1, nil); rec.Code != http.StatusConflict {
		t.Fatalf("delete during first deploy = %d, want 409", rec.Code)
	}

	cookie2, session2ID := loginSession()
	sse2Ctx, cancelSSE2 := context.WithTimeout(ctx, 4*time.Second)
	defer cancelSSE2()
	req2, _ := http.NewRequestWithContext(sse2Ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/releases/%d/stream", ts.URL, rel1Resp.Release.ID), nil)
	req2.AddCookie(cookie2)
	resp2, err := ts.Client().Do(req2)
	if err != nil {
		t.Fatalf("open release SSE on session 2: %v", err)
	}
	defer func() { _ = resp2.Body.Close() }()

	sse2GotSnapshot := make(chan struct{}, 1)
	sse2Closed := make(chan struct{})
	go func() {
		defer close(sse2Closed)
		sc := bufio.NewScanner(resp2.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "event: snapshot") {
				select {
				case sse2GotSnapshot <- struct{}{}:
				default:
				}
			}
		}
	}()
	select {
	case <-sse2GotSnapshot:
	case <-time.After(2 * time.Second):
		t.Fatalf("session 2 release SSE did not receive initial snapshot")
	}
	// Give Subscribe a brief moment to register after snapshot flush, then kick session 2.
	time.Sleep(30 * time.Millisecond)
	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/auth/sessions/%d", session2ID), nil, cookie1, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("kick session 2 = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-sse2Closed:
	case <-time.After(2 * time.Second):
		t.Fatalf("session 2 release SSE was not closed promptly after kick")
	}

	// Open live release SSE on Session 1, then cancel Release #1 via POST /releases/:id/cancel.
	sse1Ctx, cancelSSE1 := context.WithTimeout(ctx, 4*time.Second)
	defer cancelSSE1()
	req1, _ := http.NewRequestWithContext(sse1Ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/releases/%d/stream", ts.URL, rel1Resp.Release.ID), nil)
	req1.AddCookie(cookie1)
	resp1, err := ts.Client().Do(req1)
	if err != nil {
		t.Fatalf("open release SSE on session 1: %v", err)
	}
	defer func() { _ = resp1.Body.Close() }()

	sse1GotSnapshot := make(chan struct{}, 1)
	sse1BodyCh := make(chan string, 1)
	go func() {
		var sb strings.Builder
		sc := bufio.NewScanner(resp1.Body)
		for sc.Scan() {
			line := sc.Text()
			sb.WriteString(line)
			sb.WriteByte('\n')
			if strings.HasPrefix(line, "event: snapshot") {
				select {
				case sse1GotSnapshot <- struct{}{}:
				default:
				}
			}
		}
		sse1BodyCh <- sb.String()
	}()
	select {
	case <-sse1GotSnapshot:
	case <-time.After(2 * time.Second):
		t.Fatalf("session 1 release SSE did not receive initial snapshot")
	}
	time.Sleep(30 * time.Millisecond)

	rec = doJSON(srv, http.MethodPost, fmt.Sprintf("/api/v1/releases/%d/cancel", rel1Resp.Release.ID), nil, cookie1, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST /releases/:id/cancel = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case sseOut := <-sse1BodyCh:
		if !strings.Contains(sseOut, "event: done") || !strings.Contains(sseOut, `"status":"canceled"`) {
			t.Fatalf("expected canceled done event on SSE, got:\n%s", sseOut)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("session 1 release SSE did not close after cancel")
	}

	// Verify DB persisted canceled status and skipped trailing verify step.
	rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", rel1Resp.Release.ID), nil, cookie1, nil)
	decodeJSON(t, rec, &rel1Resp)
	if rel1Resp.Release.Status != db.ReleaseStatusCanceled {
		t.Fatalf("release #1 status = %s, want canceled", rel1Resp.Release.Status)
	}
	if len(rel1Resp.Release.Steps) != 5 || rel1Resp.Release.Steps[4].Status != db.StepStatusSkipped {
		t.Fatalf("expected verify step skipped after cancel, got %+v", rel1Resp.Release.Steps)
	}

	// 2. Start Release #2 and verify live SSE delivers live log line + step transitions + done(succeeded).
	execCtrl.resetApply()
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/stream-app/releases", map[string]string{
		"version": "1.0.1",
	}, cookie1, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases #2 = %d %s", rec.Code, rec.Body.String())
	}
	var rel2Resp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &rel2Resp)

	select {
	case <-execCtrl.applyEntered:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for release #2 to enter apply step")
	}

	sseLiveCtx, cancelLive := context.WithTimeout(ctx, 4*time.Second)
	defer cancelLive()
	reqLive, _ := http.NewRequestWithContext(sseLiveCtx, http.MethodGet, fmt.Sprintf("%s/api/v1/releases/%d/stream", ts.URL, rel2Resp.Release.ID), nil)
	reqLive.AddCookie(cookie1)
	respLive, err := ts.Client().Do(reqLive)
	if err != nil {
		t.Fatalf("open live release #2 SSE: %v", err)
	}
	defer func() { _ = respLive.Body.Close() }()

	liveGotSnap := make(chan struct{}, 1)
	liveBodyCh := make(chan string, 1)
	go func() {
		var sb strings.Builder
		sc := bufio.NewScanner(respLive.Body)
		for sc.Scan() {
			line := sc.Text()
			sb.WriteString(line)
			sb.WriteByte('\n')
			if strings.HasPrefix(line, "event: snapshot") {
				select {
				case liveGotSnap <- struct{}{}:
				default:
				}
			}
		}
		liveBodyCh <- sb.String()
	}()
	select {
	case <-liveGotSnap:
	case <-time.After(2 * time.Second):
		t.Fatalf("live SSE #2 did not receive snapshot")
	}
	close(execCtrl.applyGate)

	select {
	case out := <-liveBodyCh:
		if !strings.Contains(out, "apply-done") || !strings.Contains(out, `"status":"succeeded"`) {
			t.Fatalf("expected live apply-done and succeeded on SSE, got:\n%s", out)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("live SSE #2 did not close on completion")
	}

	// 3. Verify GET /api/v1/releases (recent across projects) and keyset pagination on project releases.
	rec = doJSON(srv, http.MethodGet, "/api/v1/releases?limit=10", nil, cookie1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /releases = %d %s", rec.Code, rec.Body.String())
	}
	var recentResp struct {
		Releases []release.ReleaseView `json:"releases"`
	}
	decodeJSON(t, rec, &recentResp)
	if len(recentResp.Releases) != 2 || recentResp.Releases[0].Seq != 2 || recentResp.Releases[1].Seq != 1 {
		t.Fatalf("GET /releases unexpected order: %+v", recentResp.Releases)
	}

	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/stream-app/releases?before_seq=2&limit=1", nil, cookie1, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /projects/stream-app/releases?before_seq=2 = %d", rec.Code)
	}
	decodeJSON(t, rec, &recentResp)
	if len(recentResp.Releases) != 1 || recentResp.Releases[0].Seq != 1 {
		t.Fatalf("expected keyset pagination to return seq 1, got %+v", recentResp.Releases)
	}

	for _, path := range []string{"/api/v1/releases", "/api/v1/projects/stream-app/releases"} {
		rec = doJSON(srv, http.MethodGet, path+"?summary=1", nil, cookie1, nil)
		decodeJSON(t, rec, &recentResp)
		items := recentResp.Releases
		if len(items) != 2 || len(items[0].Steps) != 0 || items[0].SnapshotManifest == "" || items[1].SnapshotManifest != "" {
			t.Fatalf("unexpected summary for %s: %s", path, rec.Body.String())
		}
	}

	// Force a final transaction rollback after the executor has completed.
	if _, err := database.ExecContext(ctx, "CREATE TRIGGER reject_state BEFORE UPDATE ON projects BEGIN SELECT RAISE(ABORT, 'write failed'); END"); err != nil {
		t.Fatal(err)
	}
	execCtrl.resetApply()
	failed, err := releaseSvc.Create(ctx, "stream-app", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Finish while the first snapshot is flushing, before the handler starts reading events.
	events, stop := logStream.Subscribe(failed.ID, 1)
	defer stop()
	streamCtx, cancelStream := context.WithTimeout(ctx, 3*time.Second)
	defer cancelStream()
	req := httptest.NewRequestWithContext(streamCtx, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d/stream", failed.ID), nil)
	req.AddCookie(cookie1)
	writer := &snapshotRecorder{httptest.NewRecorder(), sync.OnceFunc(func() {
		for range 100 {
			logStream.Publish(failed.ID, release.StreamEvent{Type: "log", ReleaseID: failed.ID, LogLine: "burst"})
		}
		close(execCtrl.applyGate)
		for range events {
		}
	})}
	srv.ServeHTTP(writer, req)
	stored, err := releaseSvc.GetByID(ctx, failed.ID)
	body := writer.Body.String()
	if err != nil || stored.Status != db.ReleaseStatusFailed || !strings.Contains(body, "event: done") ||
		!strings.Contains(body, `"status":"failed"`) {
		t.Fatalf("rollback: SSE=%s, stored=%s, err=%v", body, stored.Status, err)
	}
	if _, err := database.ExecContext(ctx, "DROP TRIGGER reject_state"); err != nil {
		t.Fatal(err)
	}

	// 4. Project HTTP SSE /logs/stream delivers ready + log and terminates immediately on session kick.
	cookie3, session3ID := loginSession()
	logCtx, cancelLog := context.WithTimeout(ctx, 4*time.Second)
	defer cancelLog()
	reqLog, _ := http.NewRequestWithContext(logCtx, http.MethodGet, ts.URL+"/api/v1/projects/stream-app/logs/stream?tail=50", nil)
	reqLog.AddCookie(cookie3)
	respLog, err := ts.Client().Do(reqLog)
	if err != nil {
		t.Fatalf("open project logs SSE: %v", err)
	}
	defer func() { _ = respLog.Body.Close() }()

	logGotLine := make(chan struct{}, 1)
	logClosed := make(chan string, 1)
	go func() {
		var sb strings.Builder
		sc := bufio.NewScanner(respLog.Body)
		for sc.Scan() {
			line := sc.Text()
			sb.WriteString(line)
			sb.WriteByte('\n')
			if strings.Contains(line, "live-container-log") {
				select {
				case logGotLine <- struct{}{}:
				default:
				}
			}
		}
		logClosed <- sb.String()
	}()
	select {
	case <-logGotLine:
	case <-time.After(2 * time.Second):
		t.Fatalf("project logs SSE did not receive live-container-log")
	}

	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/auth/sessions/%d", session3ID), nil, cookie1, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("kick session 3 = %d", rec.Code)
	}
	select {
	case out := <-logClosed:
		if !strings.Contains(out, "event: ready") || !strings.Contains(out, "live-container-log") {
			t.Fatalf("unexpected project logs SSE output: %s", out)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("project logs SSE was not severed immediately after session kick")
	}

	// Invalid option-like ?service= query emits SSE error without invoking executor.
	badLogReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/projects/stream-app/logs/stream?service=--namespace=kube-system", nil)
	badLogReq.AddCookie(cookie1)
	badLogResp, err := ts.Client().Do(badLogReq)
	if err != nil {
		t.Fatalf("bad service logs SSE request: %v", err)
	}
	var badLogBuf strings.Builder
	sc := bufio.NewScanner(badLogResp.Body)
	for sc.Scan() {
		badLogBuf.WriteString(sc.Text())
		badLogBuf.WriteByte('\n')
	}
	_ = badLogResp.Body.Close()
	if !strings.Contains(badLogBuf.String(), "event: error") {
		t.Fatalf("expected event: error for flag-like service param, got:\n%s", badLogBuf.String())
	}

	// 5. RecoverOrphaned marks interrupted pending/running releases and steps as failed on startup.
	orphanRel := &db.Release{
		ProjectID:        projList.Projects[0].ID,
		TargetID:         localTarget.ID,
		Seq:              99,
		Version:          "9.9.9",
		Status:           db.ReleaseStatusRunning,
		SnapshotManifest: "services:\n  app:\n    image: nginx\n",
		SnapshotEnvVars:  map[string]string{},
		CreatedAt:        now,
	}
	if _, err := database.NewInsert().Model(orphanRel).Exec(ctx); err != nil {
		t.Fatalf("insert orphan release: %v", err)
	}
	orphanSteps := []db.ReleaseStep{
		{ReleaseID: orphanRel.ID, StepOrder: 1, StepKey: "preflight", StepName: "Preflight", Status: db.StepStatusSucceeded, CreatedAt: now},
		{ReleaseID: orphanRel.ID, StepOrder: 2, StepKey: "prepare", StepName: "Prepare", Status: db.StepStatusRunning, CreatedAt: now},
		{ReleaseID: orphanRel.ID, StepOrder: 3, StepKey: "pull", StepName: "Pull", Status: db.StepStatusPending, CreatedAt: now},
	}
	if _, err := database.NewInsert().Model(&orphanSteps).Exec(ctx); err != nil {
		t.Fatalf("insert orphan steps: %v", err)
	}

	if err := releaseSvc.RecoverOrphaned(ctx); err != nil {
		t.Fatalf("RecoverOrphaned: %v", err)
	}
	rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", orphanRel.ID), nil, cookie1, nil)
	var recovResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &recovResp)
	if recovResp.Release.Status != db.ReleaseStatusFailed || !strings.Contains(recovResp.Release.ErrorMessage, "restarted") {
		t.Fatalf("expected orphaned release recovered as failed, got %+v", recovResp.Release)
	}
	if recovResp.Release.Steps[0].Status != db.StepStatusSucceeded ||
		recovResp.Release.Steps[1].Status != db.StepStatusFailed ||
		recovResp.Release.Steps[2].Status != db.StepStatusFailed {
		t.Fatalf("unexpected recovered step statuses: %+v", recovResp.Release.Steps)
	}
}

type concurrentCallbackExecutor struct {
	lateCh chan func(string)
}

func (e *concurrentCallbackExecutor) RunStep(_ context.Context, _ provider.ReleaseRequest, stepKey string, onLog func(string)) error {
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 20 {
				onLog(fmt.Sprintf("%s-g%d-line-%d", stepKey, id, i))
			}
		}(g)
	}
	wg.Wait()
	if e.lateCh != nil {
		// Fire a straggler callback right as RunStep returns to verify logClosed guard.
		go func(cb func(string)) {
			time.Sleep(5 * time.Millisecond)
			cb("late-straggler-line")
		}(onLog)
	}
	return nil
}

func (e *concurrentCallbackExecutor) RunAction(_ context.Context, _ provider.ActionRequest) error {
	return nil
}

func (e *concurrentCallbackExecutor) InspectServices(_ context.Context, _ provider.ActionRequest) ([]provider.ServiceRuntime, error) {
	return nil, nil
}

func (e *concurrentCallbackExecutor) StreamLogs(_ context.Context, _ provider.LogRequest, onLine func(string)) error {
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 20 {
				onLine(fmt.Sprintf("stream-g%d-line-%d", id, i))
			}
		}(g)
	}
	wg.Wait()
	// Fire a post-return callback to verify writeSSE closed guard never writes to recycled ResponseWriter.
	go func(cb func(string)) {
		time.Sleep(5 * time.Millisecond)
		cb("post-return-straggler")
	}(onLine)
	return nil
}

// TestConcurrentReleaseLogAndSSECallbacksAreRaceFree verifies that concurrent stdout/stderr
// or remote event callbacks cannot race on release logBuf or SSE ResponseWriter, including after return.
func TestConcurrentReleaseLogAndSSECallbacksAreRaceFree(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("race-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	logStream := release.NewLiveLogStream()
	execImpl := &concurrentCallbackExecutor{lateCh: make(chan func(string), 1)}

	srv := server.New(database, nil, "test-race")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, execImpl, execImpl)
	releaseSvc := release.NewService(database, secretKey, locker, hub, execImpl, execImpl, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "race-password-1",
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
	if _, err := database.NewInsert().Model(localTarget).Exec(ctx); err != nil {
		t.Fatalf("insert local target: %v", err)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "Concurrent Logs App",
		"target_type":   "docker_compose",
		"target_id":     localTarget.ID,
		"manifest_yaml": "services:\n  app:\n    image: nginx:alpine\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)

	// 1. Concurrent callbacks into release appendLog + straggler after RunStep returns.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.Name+"/releases", map[string]string{
		"version": "1.0.0",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create release = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	done := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if done.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("expected succeeded release, got %s (%s)", done.Status, done.ErrorMessage)
	}

	// 2. Concurrent callbacks into project SSE writeSSE + straggler after handler returns.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projResp.Project.Name+"/logs/stream?tail=50", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /logs/stream = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "stream-g0-line-0") {
		t.Fatalf("expected streamed log events in SSE body")
	}
	// Allow straggler goroutines to execute after handler return under -race.
	time.Sleep(25 * time.Millisecond)
}
