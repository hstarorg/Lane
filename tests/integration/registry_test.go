package integration_test

import (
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
	"github.com/hstarorg/lane/internal/feature/registry"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

type captureRegistryExecutor struct {
	mu       sync.Mutex
	captured []provider.RegistryAuth
	failPull bool
}

func (f *captureRegistryExecutor) RunStep(_ context.Context, req provider.ReleaseRequest, stepKey string, onLog func(string)) error {
	if stepKey == "pull" {
		f.mu.Lock()
		f.captured = append([]provider.RegistryAuth(nil), req.Registries...)
		fail := f.failPull
		f.mu.Unlock()
		if fail && len(req.Registries) > 0 {
			return fmt.Errorf("registry login failed for %s with password %s", req.Registries[0].Server, req.Registries[0].Password)
		}
		if onLog != nil {
			redact := provider.MergeRedactSecrets(req.Secrets, req.Registries)
			for _, r := range req.Registries {
				onLog(provider.RedactSecrets("pulling "+r.Server+" with "+r.Password, redact))
			}
		}
	}
	return nil
}

func (f *captureRegistryExecutor) RunAction(_ context.Context, _ provider.ActionRequest) error {
	return nil
}

func (f *captureRegistryExecutor) InspectServices(_ context.Context, _ provider.ActionRequest) ([]provider.ServiceRuntime, error) {
	return nil, nil
}

func (f *captureRegistryExecutor) StreamLogs(_ context.Context, _ provider.LogRequest, _ func(string)) error {
	return nil
}

func TestRegistriesCRUDAndReleaseInjection(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("registry-test-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	srv := server.New(database, nil, "test-registry")
	authSvc := auth.NewService(database)
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	logStream := release.NewLiveLogStream()
	fakeExec := &captureRegistryExecutor{}

	targetSvc := target.NewService(database, secretKey, hub)
	registrySvc := registry.NewService(database, secretKey)
	projectSvc := project.NewService(database, secretKey, locker, hub, fakeExec, fakeExec)
	releaseSvc := release.NewService(database, secretKey, locker, hub, fakeExec, fakeExec, logStream)

	api := srv.Group("/api/v1")
	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	// Setup owner.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "password-123",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Unauthenticated requests rejected.
	if rec := doJSON(srv, http.MethodGet, "/api/v1/registries", nil, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /registries unauth = %d, want 401", rec.Code)
	}
	if rec := doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]string{
		"server":   "ghcr.io",
		"username": "u",
		"password": "p",
	}, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /registries/test unauth = %d, want 401", rec.Code)
	}
	if rec := doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]string{
		"server":   "ghcr.io/bad/path",
		"username": "u",
		"password": "p",
	}, cookie, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /registries/test invalid server = %d, want 400", rec.Code)
	}

	// Create scr.abcde.sh and docker.io credentials.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":      "https://SCR.abcde.sh/",
		"username":    "deploy-bot",
		"password":    "scr-secret-token-xyz",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /registries scr = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "scr-secret-token-xyz") {
		t.Fatalf("response leaked plaintext password")
	}
	var scrResp struct {
		Registry registry.RegistryView `json:"registry"`
	}
	decodeJSON(t, rec, &scrResp)
	if scrResp.Registry.Server != "scr.abcde.sh" || !scrResp.Registry.HasPassword || !scrResp.Registry.IsInsecure {
		t.Fatalf("unexpected scr registry view: %+v", scrResp.Registry)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]string{
		"server":   "docker.io",
		"username": "dh-user",
		"password": "dh-token-123",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /registries docker.io = %d %s", rec.Code, rec.Body.String())
	}
	var dhResp struct {
		Registry registry.RegistryView `json:"registry"`
	}
	decodeJSON(t, rec, &dhResp)
	if dhResp.Registry.Server != provider.DockerHubRegistryServer {
		t.Fatalf("docker.io not canonicalized: %+v", dhResp.Registry)
	}

	// Duplicate alias rejected with 409.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]string{
		"server":   "registry-1.docker.io",
		"username": "other",
		"password": "other-password",
	}, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate docker.io alias = %d, want 409", rec.Code)
	}

	// Update username while leaving password blank preserves encrypted password.
	rec = doJSON(srv, http.MethodPatch, fmt.Sprintf("/api/v1/registries/%d", scrResp.Registry.ID), map[string]string{
		"username": "deploy-bot-v2",
		"password": "",
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /registries = %d %s", rec.Code, rec.Body.String())
	}

	// Changing server or escalating is_insecure without re-entering password MUST be rejected with 400
	// so stored credentials cannot be redirected to a different host or downgraded to plaintext HTTP.
	rec = doJSON(srv, http.MethodPatch, fmt.Sprintf("/api/v1/registries/%d", dhResp.Registry.ID), map[string]any{
		"server":   "evil.registry.example",
		"password": "",
	}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PATCH server without password = %d, want 400", rec.Code)
	}
	rec = doJSON(srv, http.MethodPatch, fmt.Sprintf("/api/v1/registries/%d", dhResp.Registry.ID), map[string]any{
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PATCH escalate is_insecure without password = %d, want 400", rec.Code)
	}
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"id":     dhResp.Registry.ID,
		"server": "evil.registry.example",
	}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /registries/test redirected server without password = %d, want 400", rec.Code)
	}
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"id":          dhResp.Registry.ID,
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /registries/test escalated is_insecure without password = %d, want 400", rec.Code)
	}

	// Verify GET /api/v1/registries lists both created credentials without exposing passwords.
	rec = doJSON(srv, http.MethodGet, "/api/v1/registries", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /registries = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "scr-secret-token-xyz") || strings.Contains(rec.Body.String(), "dh-token-123") {
		t.Fatalf("GET /registries leaked plaintext password")
	}
	var listResp struct {
		Registries []registry.RegistryView `json:"registries"`
	}
	decodeJSON(t, rec, &listResp)
	if len(listResp.Registries) != 2 {
		t.Fatalf("GET /registries count = %d, want 2", len(listResp.Registries))
	}

	// Verify POST /api/v1/registries/test against a local mock OCI v2 registry (inline + stored ID).
	mockReg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if ok && u == "tester" && p == "valid-secret" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="mock"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer mockReg.Close()

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"server":      mockReg.URL,
		"username":    "tester",
		"password":    "valid-secret",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /registries/test ok = %d %s", rec.Code, rec.Body.String())
	}
	var testRes registry.TestResult
	decodeJSON(t, rec, &testRes)
	if !testRes.OK {
		t.Fatalf("expected registry test OK, got %+v", testRes)
	}

	// Save mock registry and test by stored ID without resending password.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":      mockReg.URL,
		"username":    "tester",
		"password":    "valid-secret",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /registries mock = %d %s", rec.Code, rec.Body.String())
	}
	var mockRegResp struct {
		Registry registry.RegistryView `json:"registry"`
	}
	decodeJSON(t, rec, &mockRegResp)

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"id": mockRegResp.Registry.ID,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /registries/test by id = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &testRes)
	if !testRes.OK {
		t.Fatalf("expected stored registry test OK, got %+v", testRes)
	}
	_ = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/registries/%d", mockRegResp.Registry.ID), nil, cookie, nil)

	// Verify OCI v2 Bearer token challenge flow (401 Bearer realm -> /token exchange -> /v2/ Bearer auth)
	// and invalid credential rejection via POST /api/v1/registries/test.
	var bearerRegURL string
	bearerReg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			u, p, ok := r.BasicAuth()
			if ok && u == "bearer-user" && p == "bearer-pass" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"token":"mock-jwt-token"}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case "/v2/":
			if r.Header.Get("Authorization") == "Bearer mock-jwt-token" {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="registry.mock",scope="registry:catalog:*"`, bearerRegURL))
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	bearerRegURL = bearerReg.URL
	defer bearerReg.Close()

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"server":      bearerReg.URL,
		"username":    "bearer-user",
		"password":    "bearer-pass",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /registries/test bearer = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &testRes)
	if !testRes.OK {
		t.Fatalf("expected Bearer OCI v2 test OK, got %+v", testRes)
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/registries/test", map[string]any{
		"server":      bearerReg.URL,
		"username":    "bearer-user",
		"password":    "wrong-pass",
		"is_insecure": true,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /registries/test bad bearer = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &testRes)
	if testRes.OK || testRes.Error == "" {
		t.Fatalf("expected Bearer OCI v2 bad password to fail cleanly, got %+v", testRes)
	}

	// Delete docker.io entry, and add an unrelated global registry that MUST NOT be dispatched
	// to a project whose manifest only references scr.abcde.sh.
	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/registries/%d", dhResp.Registry.ID), nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /registries = %d", rec.Code)
	}
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]string{
		"server":   "unused.private.example",
		"username": "unused-user",
		"password": "unused-super-secret",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /registries unused = %d %s", rec.Code, rec.Body.String())
	}

	// Create local target & project, trigger release, and verify decrypted registry injection + log redaction.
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
		"display_name":  "Private App",
		"target_type":   "docker_compose",
		"target_id":     localTarget.ID,
		"manifest_yaml": "services:\n  app:\n    image: scr.abcde.sh/demo/app:latest\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.Name+"/releases", map[string]string{
		"version": "1.0.0",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	// Wait for async release to finish.
	deadline := time.Now().Add(3 * time.Second)
	var finalRel release.ReleaseView
	for time.Now().Before(deadline) {
		r := doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", relResp.Release.ID), nil, cookie, nil)
		var resp struct {
			Release release.ReleaseView `json:"release"`
		}
		decodeJSON(t, r, &resp)
		finalRel = resp.Release
		if finalRel.Status == db.ReleaseStatusSucceeded || finalRel.Status == db.ReleaseStatusFailed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalRel.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("release status = %s (%s), want succeeded", finalRel.Status, finalRel.ErrorMessage)
	}

	fakeExec.mu.Lock()
	captured := fakeExec.captured
	fakeExec.mu.Unlock()
	if len(captured) != 1 {
		t.Fatalf("captured registries = %d, want 1", len(captured))
	}
	if captured[0].Server != "scr.abcde.sh" || captured[0].Username != "deploy-bot-v2" || captured[0].Password != "scr-secret-token-xyz" {
		t.Fatalf("unexpected injected registry: %+v", captured[0])
	}

	// Verify log redaction masked the registry password.
	for _, st := range finalRel.Steps {
		if strings.Contains(st.LogText, "scr-secret-token-xyz") {
			t.Fatalf("step %s leaked registry password in logs: %s", st.StepKey, st.LogText)
		}
	}

	// Trigger a failing pull step whose raw error contains the registry password; release & step errors must redact it.
	fakeExec.mu.Lock()
	fakeExec.failPull = true
	fakeExec.mu.Unlock()

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.Name+"/releases", map[string]string{
		"version": "1.0.1",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases (fail) = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &relResp)

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r := doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", relResp.Release.ID), nil, cookie, nil)
		var resp struct {
			Release release.ReleaseView `json:"release"`
		}
		decodeJSON(t, r, &resp)
		finalRel = resp.Release
		if finalRel.Status == db.ReleaseStatusSucceeded || finalRel.Status == db.ReleaseStatusFailed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalRel.Status != db.ReleaseStatusFailed {
		t.Fatalf("failed release status = %s, want failed", finalRel.Status)
	}
	if strings.Contains(finalRel.ErrorMessage, "scr-secret-token-xyz") || !strings.Contains(finalRel.ErrorMessage, "***") {
		t.Fatalf("release error_message did not redact registry password: %q", finalRel.ErrorMessage)
	}
	for _, st := range finalRel.Steps {
		if st.StepKey == "pull" {
			if strings.Contains(st.ErrorMessage, "scr-secret-token-xyz") || !strings.Contains(st.ErrorMessage, "***") {
				t.Fatalf("pull step error_message did not redact registry password: %q", st.ErrorMessage)
			}
		}
	}
}
