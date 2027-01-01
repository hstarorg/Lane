package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

	// Editing the next destination must not detach the active deployment.
	next, _, err := targetSvc.Create(ctx, "next-docker", db.TargetTypeDockerCompose, ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projectSvc.Update(ctx, "remote-wiki", project.UpdateInput{TargetID: &next.ID}); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/targets/%d", dockerTargetResp.Target.ID), nil, cookie, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete deployed target = %d %s, want 409", rec.Code, rec.Body.String())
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

type blockingAgentExecutor struct {
	stubExecutor
	logsStarted  chan struct{}
	logsCanceled chan struct{}
	orderedLines int
}

func (e *blockingAgentExecutor) RunStep(_ context.Context, req provider.ReleaseRequest, stepKey string, onLog func(string)) error {
	if stepKey == "apply" && e.orderedLines > 0 {
		for i := range e.orderedLines {
			onLog(fmt.Sprintf("line-%03d", i))
		}
		return nil
	}
	return e.stubExecutor.RunStep(context.Background(), req, stepKey, onLog)
}

func (e *blockingAgentExecutor) StreamLogs(ctx context.Context, _ provider.LogRequest, onLine func(string)) error {
	onLine("stream-ready")
	select {
	case e.logsStarted <- struct{}{}:
	default:
	}
	<-ctx.Done()
	select {
	case e.logsCanceled <- struct{}{}:
	default:
	}
	return nil
}

func TestRemoteAgentConcurrencyOrderingCancelAndDisconnect(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("agent-p0-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-agent-p0")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	authSvc.SetSessionKickHook(logStream.KickSession)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, nil, nil)
	authSvc.SetSessionKickHook(projectSvc.KickSession)
	releaseSvc := release.NewService(database, secretKey, locker, hub, nil, nil, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Create two remote targets: targetA (primary) and targetB (for cross-target event isolation check).
	createTarget := func(name string) (target.TargetView, string) {
		rec := doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
			"name":        name,
			"target_type": "docker_compose",
			"server_url":  ts.URL,
		}, cookie, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /targets %s = %d %s", name, rec.Code, rec.Body.String())
		}
		var out struct {
			Target target.TargetView `json:"target"`
			Token  string            `json:"token"`
		}
		decodeJSON(t, rec, &out)
		return out.Target, out.Token
	}

	targetA, tokenA := createTarget("edge-a")
	_, tokenB := createTarget("edge-b")

	startAgent := func(parent context.Context, token, instanceID string, execImpl provider.Executor) (context.CancelFunc, <-chan error) {
		aCtx, cancel := context.WithCancel(parent)
		errCh := make(chan error, 1)
		go func() {
			errCh <- provider.RunAgent(aCtx, provider.AgentConfig{
				Token:        token,
				InstanceID:   instanceID,
				PollTimeout:  300 * time.Millisecond,
				Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
				AgentInfo: &db.TargetAgentInfo{
					Hostname: "edge-host",
					OS:       "linux",
					Arch:     "amd64",
				},
				ComposeExec: execImpl,
			})
		}()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if hub.IsOnline(targetA.ID) {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		if !hub.IsOnline(targetA.ID) {
			t.Fatalf("agent %s did not come online", instanceID)
		}
		return cancel, errCh
	}

	execA := &blockingAgentExecutor{
		logsStarted:  make(chan struct{}, 1),
		logsCanceled: make(chan struct{}, 1),
		orderedLines: 120,
	}
	stopA, errChA := startAgent(ctx, tokenA, "inst-a1", execA)
	defer stopA()

	// Create a project assigned to targetA.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"name":          "conc-app",
		"display_name":  "Concurrent App",
		"target_type":   "docker_compose",
		"target_id":     targetA.ID,
		"manifest_yaml": "services:\n  app:\n    image: nginx:alpine\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /projects = %d %s", rec.Code, rec.Body.String())
	}

	// 1. Start a long-lived StreamLogs command; keep it running while executing inspect, release, and action concurrently.
	logCtx, cancelLogs := context.WithCancel(ctx)
	var logMu sync.Mutex
	var receivedLogLines []string
	logDone := make(chan error, 1)
	go func() {
		logDone <- projectSvc.StreamLogs(logCtx, 1, "conc-app", "", 100, func(line string) {
			logMu.Lock()
			receivedLogLines = append(receivedLogLines, line)
			logMu.Unlock()
		})
	}()

	select {
	case <-execA.logsStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for remote StreamLogs to start")
	}

	// 2. While logs are streaming, inspect MUST succeed immediately without deadlocking.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/conc-app/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("concurrent GET /runtime while streaming logs = %d %s", rec.Code, rec.Body.String())
	}

	// 3. While logs are streaming, a full 5-step release with 120 log lines MUST succeed and preserve strict FIFO order.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/conc-app/releases", map[string]string{
		"version": "1.0.0",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("concurrent POST /releases = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	var finalRel release.ReleaseView
	deadline := time.Now().Add(4 * time.Second)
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
		t.Fatalf("concurrent release status = %s, want succeeded (%+v)", finalRel.Status, finalRel)
	}
	var applyLog string
	for _, st := range finalRel.Steps {
		if st.StepKey == "apply" {
			applyLog = st.LogText
		}
	}
	gotLines := strings.Split(applyLog, "\n")
	if len(gotLines) != execA.orderedLines {
		t.Fatalf("apply step got %d log lines, want %d", len(gotLines), execA.orderedLines)
	}
	for i, line := range gotLines {
		want := fmt.Sprintf("line-%03d", i)
		if line != want {
			t.Fatalf("apply log line[%d] = %q, want %q (out of order)", i, line, want)
		}
	}

	// 4. While logs are streaming, runtime action MUST also succeed.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/conc-app/actions/restart", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("concurrent POST /actions/restart = %d %s", rec.Code, rec.Body.String())
	}

	// 5. Cross-target spoofing check: targetB posting Done for targetA's command must be ignored.
	_, secretB := decodeTokenForTest(t, tokenB)
	spoofCmdID := "spoof-watch-test"
	spoofDone := make(chan provider.AgentEvent, 1)
	if err := hub.Enqueue(targetA.ID, provider.AgentCommand{ID: spoofCmdID, Kind: "inspect", Payload: provider.ActionRequest{ProjectName: "conc-app"}}, func(ev provider.AgentEvent) {
		if ev.Done {
			spoofDone <- ev
		}
	}); err != nil {
		t.Fatalf("enqueue spoof watch: %v", err)
	}
	rec = doJSON(srv, http.MethodPost, "/api/v1/agent/events", map[string]any{
		"events": []provider.AgentEvent{{CommandID: spoofCmdID, Error: "forged-by-b", Done: true}},
	}, nil, map[string]string{"Authorization": "Bearer " + secretB})
	if rec.Code != http.StatusOK {
		t.Fatalf("spoof POST /agent/events = %d", rec.Code)
	}
	select {
	case ev := <-spoofDone:
		if ev.Error == "forged-by-b" {
			t.Fatalf("targetB successfully spoofed event for targetA command")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("expected targetA to complete inspect command normally")
	}

	// 6. Canceling StreamLogs delivers cancel immediately to the remote executor.
	cancelLogs()
	select {
	case <-execA.logsCanceled:
	case <-time.After(1500 * time.Millisecond):
		t.Fatalf("timed out waiting for remote StreamLogs cancellation")
	}
	if err := <-logDone; err != nil {
		t.Fatalf("StreamLogs after cancel returned error: %v", err)
	}

	// 7. Graceful shutdown calls /api/v1/agent/disconnect and marks target offline immediately (0ms, no 45s lease ghost).
	stopA()
	select {
	case err := <-errChA:
		if err != nil {
			t.Fatalf("graceful agent shutdown returned err: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for graceful agent shutdown")
	}
	if hub.IsOnline(targetA.ID) {
		t.Fatalf("expected targetA offline immediately after graceful shutdown")
	}

	// 8. Replacement agent with a new instance ID connects immediately without 409 conflict.
	execA2 := &blockingAgentExecutor{
		logsStarted:  make(chan struct{}, 1),
		logsCanceled: make(chan struct{}, 1),
	}
	stopA2, errChA2 := startAgent(ctx, tokenA, "inst-a2", execA2)
	defer stopA2()

	// 9. Resetting token while StreamLogs is in-flight immediately fails the stream and kicks the agent with 401.
	logErrCh := make(chan error, 1)
	go func() {
		logErrCh <- projectSvc.StreamLogs(ctx, 2, "conc-app", "", 50, func(string) {})
	}()
	select {
	case <-execA2.logsStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for second StreamLogs to start")
	}

	rec = doJSON(srv, http.MethodPost, fmt.Sprintf("/api/v1/targets/%d/reset-token", targetA.ID), map[string]string{}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset-token = %d %s", rec.Code, rec.Body.String())
	}

	select {
	case err := <-logErrCh:
		if err == nil || !strings.Contains(err.Error(), "disconnected") {
			t.Fatalf("expected StreamLogs to abort with disconnected error, got %v", err)
		}
	case <-time.After(1500 * time.Millisecond):
		t.Fatalf("StreamLogs hung after target token reset")
	}
	select {
	case err := <-errChA2:
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("expected agent kicked with HTTP 401 during active logs, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for agent exit after token reset")
	}
}

func decodeTokenForTest(t *testing.T, tok string) (string, string) {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	var p struct {
		ServerURL string `json:"server_url"`
		Secret    string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("unmarshal token: %v", err)
	}
	return p.ServerURL, p.Secret
}

type slowInspectExecutor struct {
	stubExecutor
	canceled chan struct{}
}

func (e *slowInspectExecutor) InspectServices(ctx context.Context, _ provider.ActionRequest) ([]provider.ServiceRuntime, error) {
	<-ctx.Done()
	select {
	case e.canceled <- struct{}{}:
	default:
	}
	return nil, ctx.Err()
}

func TestRemoteAgentP2ProtocolCapabilitiesTLSAndCommands(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("agent-p2-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	srv := server.New(database, nil, "test-agent-p2")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)

	// Self-signed HTTPS server to verify custom CA cert & InsecureSkipVerify paths.
	tlsSrv := httptest.NewTLSServer(srv)
	defer tlsSrv.Close()

	caPath := filepath.Join(t.TempDir(), "lane-ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: tlsSrv.Certificate().Raw,
	})
	if err := os.WriteFile(caPath, caPEM, 0o600); err != nil {
		t.Fatalf("write ca pem: %v", err)
	}

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "tls-edge",
		"target_type": "docker_compose",
		"server_url":  tlsSrv.URL,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /targets = %d %s", rec.Code, rec.Body.String())
	}
	var targetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &targetResp)

	slowExec := &slowInspectExecutor{canceled: make(chan struct{}, 1)}
	aCtx, stopAgent := context.WithCancel(ctx)
	defer stopAgent()
	agentErrCh := make(chan error, 1)
	go func() {
		agentErrCh <- provider.RunAgent(aCtx, provider.AgentConfig{
			Token:        targetResp.Token,
			InstanceID:   "tls-node-1",
			PollTimeout:  300 * time.Millisecond,
			CACertPath:   caPath,
			Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo: &db.TargetAgentInfo{
				Hostname:       "tls-host",
				OS:             "linux",
				Arch:           "amd64",
				AgentVersion:   "v0.2.0",
				RuntimeVersion: "Docker 28.0",
				WorkDir:        t.TempDir(),
			},
			ComposeExec: slowExec,
		})
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hub.IsOnline(targetResp.Target.ID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !hub.IsOnline(targetResp.Target.ID) {
		t.Fatalf("agent failed to connect over HTTPS with custom CA cert")
	}

	// 1. Verify protocol_version and supported_commands negotiation (prune is NOT supported).
	if got := hub.ProtocolVersion(targetResp.Target.ID); got != provider.AgentProtocolVersion {
		t.Fatalf("ProtocolVersion = %d, want %d", got, provider.AgentProtocolVersion)
	}
	if !hub.SupportsCommand(targetResp.Target.ID, "system_info") || !hub.SupportsCommand(targetResp.Target.ID, "registry_test") {
		t.Fatalf("expected system_info and registry_test to be supported")
	}
	if hub.SupportsCommand(targetResp.Target.ID, "prune") {
		t.Fatalf("prune should NOT be advertised or supported")
	}
	if err := hub.Enqueue(targetResp.Target.ID, provider.AgentCommand{ID: "bad-prune", Kind: "prune"}, nil); err == nil {
		t.Fatalf("expected Enqueue to reject unsupported command kind 'prune'")
	}

	// 2. Execute system_info remotely.
	sysDone := make(chan provider.AgentEvent, 1)
	if err := hub.Enqueue(targetResp.Target.ID, provider.AgentCommand{
		ID:         "sysinfo-1",
		Kind:       "system_info",
		TimeoutSec: 5,
	}, func(ev provider.AgentEvent) {
		if ev.Done {
			sysDone <- ev
		}
	}); err != nil {
		t.Fatalf("enqueue system_info: %v", err)
	}
	select {
	case ev := <-sysDone:
		if ev.Error != "" {
			t.Fatalf("system_info failed: %s", ev.Error)
		}
		var sys provider.SystemInfo
		if err := json.Unmarshal(ev.Data, &sys); err != nil {
			t.Fatalf("decode system_info: %v", err)
		}
		if sys.CPUs <= 0 || sys.DiskTotalBytes == 0 {
			t.Fatalf("unexpected remote system_info: %+v", sys)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for system_info")
	}

	// 3. Execute registry_test remotely against a mock OCI v2 Basic-auth registry.
	regSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "alice" || p != "super-secret-pw" {
			w.Header().Set("WWW-Authenticate", `Basic realm="mock"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer regSrv.Close()

	runRegistryTest := func(cmdID, pw string) provider.RegistryTestResult {
		done := make(chan provider.AgentEvent, 1)
		if err := hub.Enqueue(targetResp.Target.ID, provider.AgentCommand{
			ID:         cmdID,
			Kind:       "registry_test",
			TimeoutSec: 10,
			Payload: provider.RegistryAuth{
				Server:     regSrv.URL,
				Username:   "alice",
				Password:   pw,
				IsInsecure: true,
			},
		}, func(ev provider.AgentEvent) {
			if ev.Done {
				done <- ev
			}
		}); err != nil {
			t.Fatalf("enqueue registry_test: %v", err)
		}
		select {
		case ev := <-done:
			if ev.Error != "" {
				t.Fatalf("registry_test transport error: %s", ev.Error)
			}
			var res provider.RegistryTestResult
			if err := json.Unmarshal(ev.Data, &res); err != nil {
				t.Fatalf("decode registry_test result: %v", err)
			}
			return res
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for registry_test %s", cmdID)
			return provider.RegistryTestResult{}
		}
	}

	if res := runRegistryTest("reg-ok", "super-secret-pw"); !res.OK {
		t.Fatalf("expected registry_test OK, got %+v", res)
	}
	if res := runRegistryTest("reg-fail", "wrong-pw-999"); res.OK || strings.Contains(res.Error, "wrong-pw-999") {
		t.Fatalf("expected registry_test failure without leaking secret, got %+v", res)
	}

	// 4. Verify TimeoutSec enforces agent-side command timeout.
	toDone := make(chan provider.AgentEvent, 1)
	if err := hub.Enqueue(targetResp.Target.ID, provider.AgentCommand{
		ID:         "timeout-inspect",
		Kind:       "inspect",
		TimeoutSec: 1,
		Payload:    provider.ActionRequest{ProjectName: "demo", TargetType: db.TargetTypeDockerCompose},
	}, func(ev provider.AgentEvent) {
		if ev.Done {
			toDone <- ev
		}
	}); err != nil {
		t.Fatalf("enqueue slow inspect: %v", err)
	}
	select {
	case <-slowExec.canceled:
	case <-time.After(3 * time.Second):
		t.Fatalf("expected TimeoutSec=1 to cancel slow inspect on agent")
	}
	select {
	case ev := <-toDone:
		if ev.Error == "" {
			t.Fatalf("expected timeout error from slow inspect")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for timed-out inspect Done event")
	}

	// Graceful stop + verify InsecureSkipVerify also connects to self-signed HTTPS without CA file.
	stopAgent()
	if err := <-agentErrCh; err != nil {
		t.Fatalf("graceful stop returned err: %v", err)
	}

	aCtx2, stopAgent2 := context.WithCancel(ctx)
	defer stopAgent2()
	go func() {
		_ = provider.RunAgent(aCtx2, provider.AgentConfig{
			Token:              targetResp.Token,
			InstanceID:         "tls-node-insecure",
			PollTimeout:        300 * time.Millisecond,
			InsecureSkipVerify: true,
			Capabilities:       []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo:          &db.TargetAgentInfo{Hostname: "tls-host-2"},
		})
	}()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.IsOnline(targetResp.Target.ID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !hub.IsOnline(targetResp.Target.ID) {
		t.Fatalf("agent failed to connect over self-signed HTTPS with InsecureSkipVerify=true")
	}

	// 5. Server-side agent endpoint bounds: reject oversized poll (>32 KiB) and event batches (>256).
	_, targetSecret := decodeTokenForTest(t, targetResp.Token)
	bigPoll := doJSON(srv, http.MethodPost, "/api/v1/agent/poll", map[string]any{
		"instance_id": "tls-node-insecure",
		"agent_info":  map[string]string{"hostname": strings.Repeat("a", 40<<10)},
	}, nil, map[string]string{"Authorization": "Bearer " + targetSecret})
	if bigPoll.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized /agent/poll = %d, want 413", bigPoll.Code)
	}

	tooManyEvents := make([]provider.AgentEvent, 300)
	for i := range tooManyEvents {
		tooManyEvents[i] = provider.AgentEvent{CommandID: "c1", LogLine: "x"}
	}
	bigEvents := doJSON(srv, http.MethodPost, "/api/v1/agent/events", map[string]any{
		"events": tooManyEvents,
	}, nil, map[string]string{"Authorization": "Bearer " + targetSecret})
	if bigEvents.Code != http.StatusBadRequest {
		t.Fatalf("oversized /agent/events batch = %d, want 400", bigEvents.Code)
	}

	// 6. Empty instance_id cannot bypass Claim conflict guard while an identified agent is online.
	emptyIDPoll := doJSON(srv, http.MethodPost, "/api/v1/agent/poll", map[string]any{
		"instance_id": "",
		"timeout_ms":  50,
	}, nil, map[string]string{"Authorization": "Bearer " + targetSecret})
	if emptyIDPoll.Code != http.StatusConflict {
		t.Fatalf("empty instance_id /agent/poll while active = %d, want 409", emptyIDPoll.Code)
	}

	// 7. Handover retry: replacement agent receives 409 while old agent is still online,
	// then seamlessly claims the session once the old agent disconnects gracefully.
	handoverCtx, stopHandover := context.WithCancel(ctx)
	handoverErrCh := make(chan error, 1)
	go func() {
		handoverErrCh <- provider.RunAgent(handoverCtx, provider.AgentConfig{
			Token:        targetResp.Token,
			InstanceID:   "handover-next",
			PollTimeout:  200 * time.Millisecond,
			CACertPath:   caPath,
			Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo:    &db.TargetAgentInfo{Hostname: "handover-host"},
		})
	}()
	time.Sleep(150 * time.Millisecond) // let handover-next hit initial 409
	stopAgent2()                       // old agent disconnects cleanly
	deadline = time.Now().Add(5 * time.Second)
	handoverOK := false
	for time.Now().Before(deadline) {
		r := doJSON(srv, http.MethodGet, "/api/v1/targets", nil, cookie, nil)
		var list struct {
			Targets []target.TargetView `json:"targets"`
		}
		decodeJSON(t, r, &list)
		for _, tg := range list.Targets {
			if tg.ID == targetResp.Target.ID && tg.Status == "online" && tg.AgentInfo.Hostname == "handover-host" {
				handoverOK = true
				break
			}
		}
		if handoverOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !handoverOK {
		t.Fatalf("expected handover-next to take over after 409 retry")
	}
	stopHandover()
	<-handoverErrCh

	// 8. CheckAgent verifies one-shot handshake & cleans up session immediately (no 45s ghost lease).
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !hub.IsOnline(targetResp.Target.ID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := provider.CheckAgent(ctx, provider.AgentConfig{
		Token:        targetResp.Token,
		CACertPath:   caPath,
		Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
		AgentInfo:    &db.TargetAgentInfo{Hostname: "check-host"},
	}); err != nil {
		t.Fatalf("CheckAgent failed: %v", err)
	}
	if hub.IsOnline(targetResp.Target.ID) {
		t.Fatalf("CheckAgent should disconnect immediately after probe")
	}
	if err := provider.CheckAgent(ctx, provider.AgentConfig{
		Token:        targetResp.Token,
		CACertPath:   caPath,
		Capabilities: []db.TargetType{db.TargetTypeKubernetes},
		AgentInfo:    &db.TargetAgentInfo{Hostname: "check-mismatch"},
	}); err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("expected CheckAgent capability mismatch 400, got %v", err)
	}
}

func TestAgentRevocationSlowBodyAndEmptyDisconnectGuards(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("agent-revocation-key", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	srv := server.New(database, nil, "test-agent-sec")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()

	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "sec-edge-01",
		"target_type": "docker_compose",
		"server_url":  ts.URL,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create target = %d %s", rec.Code, rec.Body.String())
	}
	var targetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &targetResp)
	_, oldSecret, err := provider.DecodeAgentToken(targetResp.Token)
	if err != nil {
		t.Fatalf("DecodeAgentToken: %v", err)
	}

	// Start a legitimate named agent.
	agentCtx, stopAgent := context.WithCancel(ctx)
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- provider.RunAgent(agentCtx, provider.AgentConfig{
			Token:        targetResp.Token,
			InstanceID:   "host-legit",
			PollTimeout:  200 * time.Millisecond,
			Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo:    &db.TargetAgentInfo{Hostname: "legit-box"},
		})
	}()
	var stopOnce sync.Once
	shutdownAgent := func() {
		stopOnce.Do(func() {
			stopAgent()
			<-agentDone
		})
	}
	defer shutdownAgent()

	deadline := time.Now().Add(3 * time.Second)
	for !hub.IsOnline(targetResp.Target.ID) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !hub.IsOnline(targetResp.Target.ID) {
		t.Fatal("legit agent did not come online")
	}

	// 1. Empty instance_id on /api/v1/agent/disconnect must NOT kick an active named agent.
	discRec := doJSON(srv, http.MethodPost, "/api/v1/agent/disconnect", map[string]string{
		"instance_id": "",
	}, nil, map[string]string{"Authorization": "Bearer " + oldSecret})
	if discRec.Code != http.StatusNoContent {
		t.Fatalf("empty instance_id disconnect = %d, want 204", discRec.Code)
	}
	if !hub.IsOnline(targetResp.Target.ID) {
		t.Fatal("empty instance_id disconnect kicked active named agent")
	}

	// 2. Slow-body /api/v1/agent/poll initiated BEFORE ResetToken must fail with 401
	// and must not re-claim the target once body finishes after ResetToken.
	shutdownAgent()

	pr, pw := io.Pipe()
	slowReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1/agent/poll", pr)
	if err != nil {
		t.Fatalf("new slow poll req: %v", err)
	}
	slowReq.Header.Set("Authorization", "Bearer "+oldSecret)
	slowReq.Header.Set("Content-Type", "application/json")

	slowStatusCh := make(chan int, 1)
	go func() {
		resp, err := http.DefaultClient.Do(slowReq)
		if err != nil {
			slowStatusCh <- -1
			return
		}
		_ = resp.Body.Close()
		slowStatusCh <- resp.StatusCode
	}()

	// Write partial JSON so the server enters bindLimitedJSON and blocks waiting for body completion.
	_, _ = pw.Write([]byte(`{"instance_id":"rogue-slow",`))
	time.Sleep(50 * time.Millisecond)

	// Rotate agent token while the slow request is parked reading its body.
	resetRec := doJSON(srv, http.MethodPost, fmt.Sprintf("/api/v1/targets/%d/reset-token", targetResp.Target.ID), nil, cookie, nil)
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset-token = %d %s", resetRec.Code, resetRec.Body.String())
	}

	// Finish sending the slow body.
	_, _ = pw.Write([]byte(`"timeout_ms":200}`))
	_ = pw.Close()

	if status := <-slowStatusCh; status != http.StatusUnauthorized {
		t.Fatalf("slow-body poll after ResetToken = %d, want 401", status)
	}
	if hub.IsOnline(targetResp.Target.ID) {
		t.Fatal("revoked slow-body poll re-claimed target online")
	}

	// 3. Hub-level token-hash check rejects stale tokens even after Delete (RevokeTarget).
	if err := hub.Claim(targetResp.Target.ID, "stale", "wrong-hash"); err == nil {
		t.Fatal("expected hub.Claim to reject stale token hash after rotation")
	}
	if hub.TouchLease(targetResp.Target.ID, "wrong-hash") {
		t.Fatal("expected hub.TouchLease to reject stale token hash after rotation")
	}
	if _, ok := hub.ReportEvent(targetResp.Target.ID, "wrong-hash", provider.AgentEvent{CommandID: "c1"}); ok {
		t.Fatal("expected hub.ReportEvent to reject stale token hash after rotation")
	}

	delRec := doJSON(srv, http.MethodDelete, fmt.Sprintf("/api/v1/targets/%d", targetResp.Target.ID), nil, cookie, nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete target = %d %s", delRec.Code, delRec.Body.String())
	}
	if err := hub.Claim(targetResp.Target.ID, "after-delete", "any-hash"); err == nil {
		t.Fatal("expected hub.Claim to reject deleted target")
	}
}
