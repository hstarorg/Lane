package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

type fakeExecSession struct {
	pr *io.PipeReader
	pw *io.PipeWriter

	mu      sync.Mutex
	resized [][2]uint16
	doneCh  chan struct{}
	once    sync.Once
}

func newFakeExecSession() *fakeExecSession {
	pr, pw := io.Pipe()
	s := &fakeExecSession{
		pr:     pr,
		pw:     pw,
		doneCh: make(chan struct{}),
	}
	go func() {
		_, _ = pw.Write([]byte("PROMPT$ "))
	}()
	return s
}

func (s *fakeExecSession) Read(p []byte) (int, error) {
	return s.pr.Read(p)
}

func (s *fakeExecSession) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("exit")) {
		_, _ = s.pw.Write([]byte("bye\r\n"))
		_ = s.Close()
		return len(p), nil
	}
	_, _ = s.pw.Write(append([]byte("OUT:"), p...))
	return len(p), nil
}

func (s *fakeExecSession) Resize(cols, rows uint16) error {
	s.mu.Lock()
	s.resized = append(s.resized, [2]uint16{cols, rows})
	s.mu.Unlock()
	return nil
}

func (s *fakeExecSession) Close() error {
	s.once.Do(func() {
		_ = s.pw.Close()
		_ = s.pr.Close()
		close(s.doneCh)
	})
	return nil
}

func (s *fakeExecSession) Wait() error {
	<-s.doneCh
	return nil
}

type fakeExecExecutor struct {
	mu       sync.Mutex
	lastReq  provider.ExecRequest
	lastSess *fakeExecSession
}

func (f *fakeExecExecutor) RunStep(_ context.Context, _ provider.ReleaseRequest, _ string, _ func(string)) error {
	return nil
}

func (f *fakeExecExecutor) RunAction(_ context.Context, _ provider.ActionRequest) error {
	return nil
}

func (f *fakeExecExecutor) InspectServices(_ context.Context, _ provider.ActionRequest) ([]provider.ServiceRuntime, error) {
	return nil, nil
}

func (f *fakeExecExecutor) StreamLogs(_ context.Context, _ provider.LogRequest, _ func(string)) error {
	return nil
}

func (f *fakeExecExecutor) OpenExec(_ context.Context, req provider.ExecRequest) (provider.ExecSession, error) {
	sess := newFakeExecSession()
	f.mu.Lock()
	f.lastReq = req
	f.lastSess = sess
	f.mu.Unlock()
	return sess, nil
}

func TestContainerWebSocketExecLocalAndRemoteAgent(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	defer func() { _ = database.Close() }()

	secretKey, err := crypto.LoadOrCreateSecretKey("exec-test-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	localExec := &fakeExecExecutor{}
	remoteExec := &fakeExecExecutor{}

	srv := server.New(database, nil, "test-exec")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	projectSvc := project.NewService(database, secretKey, locker, hub, localExec, localExec)
	authSvc.SetSessionKickHook(projectSvc.KickSession)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)

	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")

	// Setup owner.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "password-123",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	// Insert local target and local project.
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
		"display_name": "Local App",
		"target_type":  "docker_compose",
		"target_id":    localTarget.ID,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create local project = %d %s", rec.Code, rec.Body.String())
	}
	var localProj struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &localProj)

	// Unauthenticated exec request returns 401.
	resp, err := http.Get(ts.URL + "/api/v1/projects/" + localProj.Project.Name + "/exec?service=app")
	if err != nil {
		t.Fatalf("unauth GET exec: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth exec status = %d, want 401", resp.StatusCode)
	}

	// Unknown project returns 404 before WS upgrade.
	reqMissing, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/projects/no-such-project/exec?service=app&shell=sh", nil)
	reqMissing.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(reqMissing)
	if err != nil {
		t.Fatalf("missing project GET exec: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing project exec status = %d, want 404", resp.StatusCode)
	}

	// Disallowed shell returns 400 before WS upgrade.
	reqBad, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/projects/"+localProj.Project.Name+"/exec?service=app&shell=python", nil)
	reqBad.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("bad shell GET exec: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad shell status = %d, want 400", resp.StatusCode)
	}

	// Cross-origin WebSocket upgrade MUST be rejected with 403.
	dialCtx, dialCancel := context.WithTimeout(ctx, 5*time.Second)
	defer dialCancel()
	_, crossResp, crossErr := websocket.Dial(dialCtx, wsBase+"/api/v1/projects/"+localProj.Project.Name+"/exec?service=app&shell=bash", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": []string{cookie.String()},
			"Origin": []string{"https://evil.example"},
		},
	})
	if crossErr == nil {
		t.Fatalf("expected cross-origin WebSocket handshake to fail")
	}
	if crossResp != nil && crossResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin WS status = %d, want 403", crossResp.StatusCode)
	}

	// Local WebSocket exec works end-to-end (output, input, resize, exit).
	conn, _, err := websocket.Dial(dialCtx, wsBase+"/api/v1/projects/"+localProj.Project.Name+"/exec?service=app&shell=bash&cols=90&rows=28", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": []string{cookie.String()},
			"Origin": []string{ts.URL},
		},
	})
	if err != nil {
		t.Fatalf("dial local exec ws: %v", err)
	}
	msgType, raw, err := conn.Read(dialCtx)
	if err != nil || msgType != websocket.MessageBinary || !strings.Contains(string(raw), "PROMPT$") {
		t.Fatalf("initial prompt = (%v, %q, %v)", msgType, string(raw), err)
	}
	resizeMsg, _ := json.Marshal(map[string]any{"type": "resize", "cols": 120, "rows": 40})
	if err := conn.Write(dialCtx, websocket.MessageText, resizeMsg); err != nil {
		t.Fatalf("write resize: %v", err)
	}
	inputMsg, _ := json.Marshal(map[string]any{"type": "input", "data": "whoami\n"})
	if err := conn.Write(dialCtx, websocket.MessageText, inputMsg); err != nil {
		t.Fatalf("write input: %v", err)
	}
	_, raw, err = conn.Read(dialCtx)
	if err != nil || !strings.Contains(string(raw), "OUT:whoami") {
		t.Fatalf("echo output = (%q, %v)", string(raw), err)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "done")

	localExec.mu.Lock()
	lastSess := localExec.lastSess
	localExec.mu.Unlock()
	lastSess.mu.Lock()
	resized := append([][2]uint16(nil), lastSess.resized...)
	lastSess.mu.Unlock()
	if len(resized) == 0 || resized[0] != [2]uint16{120, 40} {
		t.Fatalf("expected resize [120,40], got %v", resized)
	}

	// Remote Agent WebSocket exec end-to-end + session kick instant disconnect.
	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "edge-exec",
		"target_type": "docker_compose",
		"server_url":  ts.URL,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create remote target = %d %s", rec.Code, rec.Body.String())
	}
	var targetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &targetResp)

	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name": "Remote App",
		"target_type":  "docker_compose",
		"target_id":    targetResp.Target.ID,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create remote project = %d %s", rec.Code, rec.Body.String())
	}
	var remoteProj struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &remoteProj)

	// Offline/un-upgraded remote agent returns a readable WS error frame instead of an opaque handshake failure.
	offConn, _, err := websocket.Dial(dialCtx, wsBase+"/api/v1/projects/"+remoteProj.Project.Name+"/exec?service=web&shell=sh", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": []string{cookie.String()},
			"Origin": []string{ts.URL},
		},
	})
	if err != nil {
		t.Fatalf("dial offline remote exec ws: %v", err)
	}
	msgType, raw, err = offConn.Read(dialCtx)
	_ = offConn.CloseNow()
	if err != nil || msgType != websocket.MessageText || !strings.Contains(string(raw), `"type":"error"`) {
		t.Fatalf("expected readable WS error frame for offline agent, got (%v, %q, %v)", msgType, string(raw), err)
	}

	agentCtx, stopAgent := context.WithCancel(ctx)
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- provider.RunAgent(agentCtx, provider.AgentConfig{
			Token:        targetResp.Token,
			InstanceID:   "exec-agent-1",
			PollTimeout:  300 * time.Millisecond,
			Capabilities: []db.TargetType{db.TargetTypeDockerCompose},
			AgentInfo: &db.TargetAgentInfo{
				Hostname:       "edge-exec",
				OS:             "linux",
				Arch:           "amd64",
				AgentVersion:   "test",
				RuntimeVersion: "Docker 29",
				WorkDir:        "/var/lib/lane/projects",
			},
			ComposeExec: remoteExec,
			K8sExec:     remoteExec,
		})
	}()
	defer func() {
		stopAgent()
		<-agentDone
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !hub.IsOnline(targetResp.Target.ID) {
		time.Sleep(20 * time.Millisecond)
	}
	if !hub.IsOnline(targetResp.Target.ID) {
		t.Fatalf("remote agent did not come online")
	}

	remoteCtx, remoteCancel := context.WithTimeout(ctx, 5*time.Second)
	defer remoteCancel()
	rConn, _, err := websocket.Dial(remoteCtx, wsBase+"/api/v1/projects/"+remoteProj.Project.Name+"/exec?service=web&shell=sh", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": []string{cookie.String()},
			"Origin": []string{ts.URL},
		},
	})
	if err != nil {
		t.Fatalf("dial remote exec ws: %v", err)
	}
	defer func() { _ = rConn.CloseNow() }()

	_, raw, err = rConn.Read(remoteCtx)
	if err != nil || !strings.Contains(string(raw), "PROMPT$") {
		t.Fatalf("remote initial prompt = (%q, %v)", string(raw), err)
	}
	rIn, _ := json.Marshal(map[string]any{"type": "input", "data": "uname\n"})
	if err := rConn.Write(remoteCtx, websocket.MessageText, rIn); err != nil {
		t.Fatalf("write remote input: %v", err)
	}
	_, raw, err = rConn.Read(remoteCtx)
	if err != nil || !strings.Contains(string(raw), "OUT:uname") {
		t.Fatalf("remote echo = (%q, %v)", string(raw), err)
	}

	// Revoking owner session MUST immediately terminate the active exec WebSocket.
	rec = doJSON(srv, http.MethodPost, "/api/v1/auth/logout", nil, cookie, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", rec.Code)
	}
	readAfterKickCtx, cancelKick := context.WithTimeout(ctx, 2*time.Second)
	defer cancelKick()
	if _, _, err := rConn.Read(readAfterKickCtx); err == nil {
		t.Fatalf("expected remote exec WebSocket to close immediately after session logout")
	}

	// Session natural expiration (ExpiresAt deadline) MUST also terminate an active exec WebSocket.
	loginRec := doJSON(srv, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "owner",
		"password": "password-123",
	}, nil, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("re-login = %d", loginRec.Code)
	}
	shortCookie := findCookie(loginRec.Result().Cookies(), auth.SessionCookieName)
	if _, err := database.NewUpdate().
		Model((*db.Session)(nil)).
		Set("expires_at = ?", time.Now().UTC().Add(200*time.Millisecond)).
		Where("1 = 1").
		Exec(ctx); err != nil {
		t.Fatalf("shorten session expires_at: %v", err)
	}
	expCtx, expCancel := context.WithTimeout(ctx, 3*time.Second)
	defer expCancel()
	expConn, _, err := websocket.Dial(expCtx, wsBase+"/api/v1/projects/"+localProj.Project.Name+"/exec?service=app&shell=sh", &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Cookie": []string{shortCookie.String()},
			"Origin": []string{ts.URL},
		},
	})
	if err != nil {
		t.Fatalf("dial short-lived exec ws: %v", err)
	}
	defer func() { _ = expConn.CloseNow() }()
	if _, raw, err := expConn.Read(expCtx); err != nil || !strings.Contains(string(raw), "PROMPT$") {
		t.Fatalf("short-lived initial prompt = (%q, %v)", string(raw), err)
	}
	if _, _, err := expConn.Read(expCtx); err == nil {
		t.Fatalf("expected active exec WebSocket to close automatically when session expires")
	}
}
