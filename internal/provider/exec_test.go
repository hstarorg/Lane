package provider

import (
	"context"
	"encoding/base64"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/hstarorg/lane/internal/db"
)

func TestValidateExecRequest(t *testing.T) {
	valid, err := ValidateExecRequest(ExecRequest{
		ProjectName: "prj-abc12345",
		TargetType:  db.TargetTypeDockerCompose,
		Service:     "api",
		Shell:       "",
		Cols:        0,
		Rows:        0,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if valid.Cols != defaultExecCols || valid.Rows != defaultExecRows {
		t.Fatalf("expected default size %dx%d, got %dx%d", defaultExecCols, defaultExecRows, valid.Cols, valid.Rows)
	}

	clamped, err := ValidateExecRequest(ExecRequest{
		ProjectName:  "prj-abc12345",
		TargetType:   db.TargetTypeKubernetes,
		K8sNamespace: "prod",
		Service:      "api-0",
		Shell:        "bash",
		Cols:         999,
		Rows:         2,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if clamped.Cols != maxExecCols || clamped.Rows != minExecRows {
		t.Fatalf("expected clamped size %dx%d, got %dx%d", maxExecCols, minExecRows, clamped.Cols, clamped.Rows)
	}

	badCases := []ExecRequest{
		{ProjectName: "../escape", TargetType: db.TargetTypeDockerCompose, Service: "api"},
		{ProjectName: "prj-abc", TargetType: db.TargetTypeDockerCompose, Service: ""},
		{ProjectName: "prj-abc", TargetType: db.TargetTypeDockerCompose, Service: "--exec"},
		{ProjectName: "prj-abc", TargetType: db.TargetTypeDockerCompose, Service: "api", Shell: "bash -c id"},
		{ProjectName: "prj-abc", TargetType: db.TargetTypeDockerCompose, Service: "api", Shell: "/usr/bin/python"},
		{ProjectName: "prj-abc", TargetType: db.TargetTypeKubernetes, K8sNamespace: "bad ns", Service: "pod-1"},
	}
	for _, bad := range badCases {
		if _, err := ValidateExecRequest(bad); err == nil {
			t.Errorf("expected ValidateExecRequest(%+v) to fail", bad)
		}
	}
}

func TestStartPTYSessionInteractiveIO(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sess, err := startPTYSession(ctx, "", nil, 80, 24, "sh", "-c", "printf 'READY\\n'; IFS= read -r line; printf 'ECHO:%s\\n' \"$line\"")
	if err != nil {
		t.Fatalf("startPTYSession: %v", err)
	}
	defer func() { _ = sess.Close() }()

	if err := sess.Resize(100, 30); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	if _, err := sess.Write([]byte("hello-lane\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	out, _ := io.ReadAll(sess)
	if !strings.Contains(string(out), "ECHO:hello-lane") {
		t.Fatalf("unexpected PTY output: %q", string(out))
	}
	_ = sess.Wait()
}

func TestStartPTYSessionReapsChildOnCloseWithoutWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sess, err := startPTYSession(ctx, "", nil, 80, 24, "sh", "-c", "sleep 30")
	if err != nil {
		t.Fatalf("startPTYSession: %v", err)
	}
	ptySess := sess.(*ptyExecSession)

	if err := sess.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case <-ptySess.done:
	case <-time.After(3 * time.Second):
		t.Fatal("child process was not reaped after Close() without calling Wait()")
	}
	if ptySess.cmd.ProcessState == nil {
		t.Fatal("expected non-nil ProcessState after reaping")
	}
}

func TestAgentHubSendControlCoalescesExecInput(t *testing.T) {
	hub := NewAgentHub()
	hub.SetAgentMeta(7, "", AgentProtocolVersion, SupportedAgentCommands())

	// Seed active session lease so SendControl accepts commands.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = hub.Poll(ctx, 7, "", time.Millisecond)

	for _, chunk := range []string{"ls ", "-la\n"} {
		err := hub.SendControl(7, AgentCommand{
			ID:   "in-" + chunk,
			Kind: "exec_input",
			Payload: ExecInputPayload{
				CommandID: "exec-1",
				DataB64:   base64.StdEncoding.EncodeToString([]byte(chunk)),
			},
		})
		if err != nil {
			t.Fatalf("SendControl(%q): %v", chunk, err)
		}
	}

	cmd, disconnected := hub.Poll(context.Background(), 7, "", time.Second)
	if disconnected || cmd == nil {
		t.Fatalf("expected coalesced command, got cmd=%v disconnected=%v", cmd, disconnected)
	}
	payload := cmd.Payload.(ExecInputPayload)
	decoded, err := base64.StdEncoding.DecodeString(payload.DataB64)
	if err != nil {
		t.Fatalf("decode coalesced data: %v", err)
	}
	if string(decoded) != "ls -la\n" {
		t.Fatalf("coalesced = %q, want %q", string(decoded), "ls -la\n")
	}
}

func TestRemoteExecSessionCoalescesRapidWritesAndResizes(t *testing.T) {
	hub := NewAgentHub()
	hub.SetAgentMeta(9, "", AgentProtocolVersion, SupportedAgentCommands())

	// Seed active session lease.
	seedCtx, cancelSeed := context.WithCancel(context.Background())
	cancelSeed()
	_, _ = hub.Poll(seedCtx, 9, "", time.Millisecond)

	sess, err := OpenRemoteExec(context.Background(), hub, 9, "exec-coal-1", ExecRequest{
		ProjectName: "prj-demo",
		TargetType:  db.TargetTypeDockerCompose,
		Service:     "app",
		Cols:        80,
		Rows:        24,
	})
	if err != nil {
		t.Fatalf("OpenRemoteExec: %v", err)
	}
	defer func() { _ = sess.Close() }()

	// Consume the initial "exec" command so the queue is empty.
	openCmd, disconnected := hub.Poll(context.Background(), 9, "", time.Second)
	if disconnected || openCmd == nil || openCmd.Kind != "exec" {
		t.Fatalf("expected initial exec cmd, got %+v disconnected=%v", openCmd, disconnected)
	}

	// Rapid burst of single-byte writes + multiple resizes should coalesce into a single exec_input.
	for _, ch := range []string{"e", "c", "h", "o", " ", "o", "k", "\n"} {
		if _, err := sess.Write([]byte(ch)); err != nil {
			t.Fatalf("Write(%q): %v", ch, err)
		}
	}
	if err := sess.Resize(100, 30); err != nil {
		t.Fatalf("Resize 1: %v", err)
	}
	if err := sess.Resize(120, 40); err != nil {
		t.Fatalf("Resize 2: %v", err)
	}

	cmd, disconnected := hub.Poll(context.Background(), 9, "", time.Second)
	if disconnected || cmd == nil || cmd.Kind != "exec_input" {
		t.Fatalf("expected coalesced exec_input cmd, got %+v disconnected=%v", cmd, disconnected)
	}
	payload := cmd.Payload.(ExecInputPayload)
	raw, err := base64.StdEncoding.DecodeString(payload.DataB64)
	if err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if string(raw) != "echo ok\n" || payload.Cols != 120 || payload.Rows != 40 {
		t.Fatalf("unexpected coalesced payload: data=%q cols=%d rows=%d", string(raw), payload.Cols, payload.Rows)
	}

	// Ensure no extra trailing commands were queued from the burst.
	checkCtx, cancelCheck := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancelCheck()
	if extra, _ := hub.Poll(checkCtx, 9, "", 50*time.Millisecond); extra != nil {
		t.Fatalf("expected no extra queued commands, got %+v", extra)
	}
}

type blockingWriteExecSession struct {
	closed chan struct{}
}

func (b *blockingWriteExecSession) Read([]byte) (int, error) {
	<-b.closed
	return 0, context.Canceled
}

func (b *blockingWriteExecSession) Write([]byte) (int, error) {
	<-b.closed
	return 0, context.Canceled
}

func (b *blockingWriteExecSession) Resize(uint16, uint16) error { return nil }
func (b *blockingWriteExecSession) Wait() error                 { return nil }
func (b *blockingWriteExecSession) Close() error {
	select {
	case <-b.closed:
	default:
		close(b.closed)
	}
	return nil
}

func TestActiveExecSessionDoesNotBlockOnStalledPTY(t *testing.T) {
	stalled := &blockingWriteExecSession{closed: make(chan struct{})}
	canceled := make(chan struct{}, 1)
	active := newActiveExecSession(stalled, func() {
		select {
		case canceled <- struct{}{}:
		default:
		}
	})
	defer active.Close()

	// Enqueue more items than the 64-slot buffer while Write is permanently blocked;
	// Enqueue MUST return immediately without deadlocking and close the stalled session.
	done := make(chan struct{})
	go func() {
		for range 80 {
			active.Enqueue(execInputItem{data: []byte("x")})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Enqueue blocked on stalled PTY Write")
	}
	select {
	case <-stalled.closed:
	case <-time.After(time.Second):
		t.Fatal("expected stalled PTY session to be closed on overflow")
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("expected exec cancel callback to fire on overflow")
	}
}

func TestReadStreamingLinesDrainsOversizedLine(t *testing.T) {
	big := strings.Repeat("A", maxStreamingLogLineBytes+128*1024)
	input := big + "\nafter-big-line\n"
	var lines []string
	readStreamingLines(strings.NewReader(input), func(line string) {
		lines = append(lines, line)
	})
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if !strings.HasSuffix(lines[0], " ...[truncated]") || len(lines[0]) > maxStreamingLogLineBytes+32 {
		t.Fatalf("unexpected truncated oversized line len=%d", len(lines[0]))
	}
	if lines[1] != "after-big-line" {
		t.Fatalf("line after oversized line = %q, want after-big-line", lines[1])
	}
}

func TestRedactSecretsLongestFirstAndMultiLine(t *testing.T) {
	pem := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcw\nSecondSecretLineOfPrivateKeyData1234\n-----END PRIVATE KEY-----"
	secrets := map[string]string{
		"SHORT": "ab",
		"LONG":  "ab-super-secret-value",
		"PEM":   pem,
	}

	got := RedactSecrets("token=ab-super-secret-value", secrets)
	if got != "token=***" {
		t.Fatalf("longest-first redaction failed: got %q, want %q", got, "token=***")
	}

	lineGot := RedactSecrets("leaked line: MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcw and SecondSecretLineOfPrivateKeyData1234", secrets)
	if strings.Contains(lineGot, "MIIEvQIBADAN") || strings.Contains(lineGot, "SecondSecretLine") {
		t.Fatalf("multi-line PEM secret leaked on line-by-line log: %q", lineGot)
	}
}
