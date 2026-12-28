package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func TestRemoteAgentEndToEndReleaseActionsAndGuards(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("agent-e2e-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-agent")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	authSvc.SetSessionKickHook(logStream.KickSession)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, nil, nil)
	releaseSvc := release.NewService(database, secretKey, locker, hub, nil, nil, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Setup owner.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// 1. Capability mismatch guard: kubernetes target rejects docker-only agent with 400.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "prod-k8s",
		"target_type": "kubernetes",
		"server_url":  ts.URL,
	}, cookie, nil)
	var k8sTargetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &k8sTargetResp)

	mismatchErr := provider.RunAgent(ctx, provider.AgentConfig{
		Token:        k8sTargetResp.Token,
		InstanceID:   "mismatch-node",
		PollTimeout:  200 * time.Millisecond,
		Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
		AgentInfo:    &db.TargetAgentInfo{Hostname: "docker-only-host"},
	})
	if mismatchErr == nil || !strings.Contains(mismatchErr.Error(), "HTTP 400") {
		t.Fatalf("expected HTTP 400 capability mismatch, got %v", mismatchErr)
	}

	// 2. Create remote docker_compose target and connect real RunAgent loop.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "remote-docker",
		"target_type": "docker_compose",
		"server_url":  ts.URL,
	}, cookie, nil)
	var dockerTargetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &dockerTargetResp)

	agentCtx, stopAgent := context.WithCancel(ctx)
	defer stopAgent()
	agentErrCh := make(chan error, 1)
	remoteStub := &stubExecutor{}
	go func() {
		agentErrCh <- provider.RunAgent(agentCtx, provider.AgentConfig{
			Token:        dockerTargetResp.Token,
			InstanceID:   "host-primary",
			PollTimeout:  300 * time.Millisecond,
			Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo: &db.TargetAgentInfo{
				Hostname:       "remote-box",
				OS:             "linux",
				Arch:           "amd64",
				AgentVersion:   "test-v1",
				RuntimeVersion: "Docker 28.0 · Compose 5.0",
				WorkDir:        "/var/lib/lane/projects",
			},
			ComposeExec: remoteStub,
		})
	}()

	// Wait until remote-docker becomes online and actively parked.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.IsOnline(dockerTargetResp.Target.ID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !hub.IsOnline(dockerTargetResp.Target.ID) {
		t.Fatalf("remote-docker did not come online")
	}

	// 3. Duplicate token conflict guard: second host using same token gets HTTP 409 immediately.
	time.Sleep(30 * time.Millisecond) // ensure primary is parked in long-poll waiter
	dupErr := provider.RunAgent(ctx, provider.AgentConfig{
		Token:        dockerTargetResp.Token,
		InstanceID:   "host-duplicate",
		PollTimeout:  200 * time.Millisecond,
		Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
		AgentInfo:    &db.TargetAgentInfo{Hostname: "rogue-box"},
	})
	if dupErr == nil || !strings.Contains(dupErr.Error(), "HTTP 409") {
		t.Fatalf("expected HTTP 409 duplicate instance conflict, got %v", dupErr)
	}

	// 4. Create project assigned to remote-docker, configure secret, and run 5-step release over Agent.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":          "remote-wiki",
		"display_name":  "Remote Wiki",
		"target_type":   "docker_compose",
		"target_id":     dockerTargetResp.Target.ID,
		"manifest_yaml": "services:\n  wiki:\n    image: nginx:${VERSION}\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/remote-wiki", map[string]any{
		"secrets_set": map[string]string{"API_SECRET": "remote-top-secret-777"},
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH secrets = %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/remote-wiki/releases", map[string]string{
		"version": "2.1.0",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /releases = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	var finalRel release.ReleaseView
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		rec = doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", relResp.Release.ID), nil, cookie, nil)
		decodeJSON(t, rec, &relResp)
		finalRel = relResp.Release
		if finalRel.Status == db.ReleaseStatusSucceeded || finalRel.Status == db.ReleaseStatusFailed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalRel.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("expected remote release succeeded, got %+v", finalRel)
	}
	for _, st := range finalRel.Steps {
		if strings.Contains(st.LogText, "remote-top-secret-777") || !strings.Contains(st.LogText, "***") {
			t.Fatalf("expected redacted remote log on step %s, got %q", st.StepKey, st.LogText)
		}
	}

	// 5. Execute runtime actions (restart -> stop -> down) over remote agent.
	for _, tc := range []struct {
		action string
		want   db.ProjectState
	}{
		{"restart", db.ProjectStateRunning},
		{"stop", db.ProjectStateStopped},
		{"down", db.ProjectStateInactive},
	} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/projects/remote-wiki/actions/"+tc.action, nil, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("remote action %s = %d %s", tc.action, rec.Code, rec.Body.String())
		}
		var pResp struct {
			Project project.ProjectView `json:"project"`
		}
		decodeJSON(t, rec, &pResp)
		if pResp.Project.State != tc.want {
			t.Fatalf("after remote %s state = %s, want %s", tc.action, pResp.Project.State, tc.want)
		}
	}

	// 6. Token rotation immediately kicks the parked remote agent with HTTP 401.
	rec = doJSON(srv, http.MethodPost, fmt.Sprintf("/api/v1/targets/%d/reset-token", dockerTargetResp.Target.ID), map[string]string{}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset-token = %d %s", rec.Code, rec.Body.String())
	}

	select {
	case err := <-agentErrCh:
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("expected parked agent kicked with HTTP 401 on reset-token, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for parked agent to exit after reset-token")
	}
}
