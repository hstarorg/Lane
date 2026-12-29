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
