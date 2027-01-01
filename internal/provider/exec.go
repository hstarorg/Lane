package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
)

const (
	defaultExecCols         uint16 = 80
	defaultExecRows         uint16 = 24
	minExecCols             uint16 = 20
	maxExecCols             uint16 = 400
	minExecRows             uint16 = 5
	maxExecRows             uint16 = 150
	maxExecInputChunk              = 32 << 10
	remoteExecBufLimit             = 256
	execInputCoalesceWindow        = 20 * time.Millisecond
)

type ExecRequest struct {
	ProjectName  string        `json:"project_name"`
	TargetType   db.TargetType `json:"target_type"`
	K8sNamespace string        `json:"k8s_namespace"`
	Service      string        `json:"service"`
	Container    string        `json:"container,omitempty"`
	Shell        string        `json:"shell,omitempty"`
	Cols         uint16        `json:"cols"`
	Rows         uint16        `json:"rows"`
}

type ExecInputPayload struct {
	CommandID string `json:"command_id"`
	DataB64   string `json:"data_b64,omitempty"`
	Cols      uint16 `json:"cols,omitempty"`
	Rows      uint16 `json:"rows,omitempty"`
}

type ExecSession interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Resize(cols, rows uint16) error
	Close() error
	Wait() error
}

// ExecOpener is implemented by executors that support interactive container PTY shells.
type ExecOpener interface {
	OpenExec(ctx context.Context, req ExecRequest) (ExecSession, error)
}

func ClampExecSize(cols, rows uint16) (uint16, uint16) {
	if cols == 0 {
		cols = defaultExecCols
	} else if cols < minExecCols {
		cols = minExecCols
	} else if cols > maxExecCols {
		cols = maxExecCols
	}
	if rows == 0 {
		rows = defaultExecRows
	} else if rows < minExecRows {
		rows = minExecRows
	} else if rows > maxExecRows {
		rows = maxExecRows
	}
	return cols, rows
}

func ValidateExecRequest(req ExecRequest) (ExecRequest, error) {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return ExecRequest{}, err
	}
	req.Service = strings.TrimSpace(req.Service)
	if req.Service == "" {
		return ExecRequest{}, errors.New("service or pod name is required")
	}
	if err := ValidateLogService(req.Service); err != nil {
		return ExecRequest{}, err
	}
	req.Container = strings.TrimSpace(req.Container)
	if req.Container != "" {
		if err := ValidateLogService(req.Container); err != nil {
			return ExecRequest{}, fmt.Errorf("invalid container name: %w", err)
		}
	}
	if req.TargetType == db.TargetTypeKubernetes {
		if err := ValidateK8sNamespace(req.K8sNamespace); err != nil {
			return ExecRequest{}, err
		}
	}
	req.Shell = strings.TrimSpace(req.Shell)
	switch req.Shell {
	case "", "bash", "sh", "/bin/bash", "/bin/sh":
	default:
		return ExecRequest{}, fmt.Errorf("unsupported shell %q (allowed: auto, bash, sh)", req.Shell)
	}
	req.Cols, req.Rows = ClampExecSize(req.Cols, req.Rows)
	return req, nil
}

func execShellArgs(shell string) []string {
	switch shell {
	case "bash", "/bin/bash":
		return []string{"bash"}
	case "sh", "/bin/sh":
		return []string{"sh"}
	default:
		return []string{"sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}
	}
}

type ptyExecSession struct {
	cmd       *exec.Cmd
	ptmx      *os.File
	closeOnce sync.Once
	done      chan struct{}
	waitErr   error
}

func startPTYSession(
	ctx context.Context,
	dir string,
	extraEnv []string,
	cols, rows uint16,
	name string,
	args ...string,
) (ExecSession, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	envExtra := append([]string{"TERM=xterm-256color"}, extraEnv...)
	cmd.Env = sanitizedChildEnv(os.Environ(), envExtra)

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, fmt.Errorf("start pty %s: %w", name, err)
	}

	s := &ptyExecSession{
		cmd:  cmd,
		ptmx: ptmx,
		done: make(chan struct{}),
	}
	// Always reap the child process so callers that only call Close() never leave <defunct> zombies.
	go func() {
		s.waitErr = cmd.Wait()
		close(s.done)
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-s.done:
		}
	}()
	return s, nil
}

func (s *ptyExecSession) Read(p []byte) (int, error) {
	return s.ptmx.Read(p)
}

func (s *ptyExecSession) Write(p []byte) (int, error) {
	return s.ptmx.Write(p)
}

func (s *ptyExecSession) Resize(cols, rows uint16) error {
	cols, rows = ClampExecSize(cols, rows)
	return pty.Setsize(s.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}

func (s *ptyExecSession) Close() error {
	var err error
	s.closeOnce.Do(func() {
		err = s.ptmx.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})
	return err
}

func (s *ptyExecSession) Wait() error {
	<-s.done
	return s.waitErr
}

type remoteExecSession struct {
	hub      *AgentHub
	targetID int64
	cmdID    string
	ctx      context.Context

	outCh   chan []byte
	pending []byte

	inMu       sync.Mutex
	inBuf      []byte
	inTimer    *time.Timer
	resizeCols uint16
	resizeRows uint16

	doneOnce  sync.Once
	doneCh    chan struct{}
	doneErr   error
	closeOnce sync.Once
}

// OpenRemoteExec opens an interactive PTY shell over the existing HTTP long-polling tunnel.
func OpenRemoteExec(ctx context.Context, hub *AgentHub, targetID int64, cmdID string, req ExecRequest) (ExecSession, error) {
	if !hub.SupportsCommand(targetID, "exec") {
		return nil, errs.BadRequest("target agent does not support interactive shell (please upgrade agent)")
	}
	s := &remoteExecSession{
		hub:      hub,
		targetID: targetID,
		cmdID:    cmdID,
		ctx:      ctx,
		outCh:    make(chan []byte, remoteExecBufLimit),
		doneCh:   make(chan struct{}),
	}

	cmd := AgentCommand{
		ID:      cmdID,
		Kind:    "exec",
		Payload: req,
	}
	if err := hub.Enqueue(targetID, cmd, s.handleEvent); err != nil {
		return nil, err
	}

	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.doneCh:
				return
			case <-ctx.Done():
				_ = s.Close()
				return
			case <-ticker.C:
				if !hub.IsOnline(targetID) {
					s.finish(errs.Conflict("target agent went offline"))
					hub.Unwatch(cmdID)
					return
				}
			}
		}
	}()

	return s, nil
}

func (s *remoteExecSession) handleEvent(ev AgentEvent) {
	if len(ev.Data) > 0 {
		var b64 string
		if json.Unmarshal(ev.Data, &b64) == nil && b64 != "" {
			if raw, err := base64.StdEncoding.DecodeString(b64); err == nil && len(raw) > 0 {
				select {
				case s.outCh <- raw:
				case <-s.doneCh:
				default:
				}
			}
		}
	}
	if ev.Done {
		var err error
		if ev.Error != "" {
			err = errors.New(ev.Error)
		}
		s.finish(err)
	}
}

func (s *remoteExecSession) finish(err error) {
	s.doneOnce.Do(func() {
		s.inMu.Lock()
		if s.inTimer != nil {
			s.inTimer.Stop()
			s.inTimer = nil
		}
		s.inBuf = nil
		s.resizeCols = 0
		s.resizeRows = 0
		s.inMu.Unlock()

		s.doneErr = err
		close(s.doneCh)
	})
}

func (s *remoteExecSession) isDone() bool {
	select {
	case <-s.doneCh:
		return true
	default:
		return false
	}
}

func (s *remoteExecSession) Read(p []byte) (int, error) {
	if len(s.pending) > 0 {
		n := copy(p, s.pending)
		s.pending = s.pending[n:]
		return n, nil
	}
	select {
	case chunk := <-s.outCh:
		n := copy(p, chunk)
		if n < len(chunk) {
			s.pending = chunk[n:]
		}
		return n, nil
	case <-s.doneCh:
		// Drain any buffered output before reporting EOF.
		select {
		case chunk := <-s.outCh:
			n := copy(p, chunk)
			if n < len(chunk) {
				s.pending = chunk[n:]
			}
			return n, nil
		default:
			if s.doneErr != nil {
				return 0, s.doneErr
			}
			return 0, io.EOF
		}
	}
}

func (s *remoteExecSession) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if s.isDone() {
		return 0, io.ErrClosedPipe
	}
	s.inMu.Lock()
	defer s.inMu.Unlock()
	if s.isDone() {
		return 0, io.ErrClosedPipe
	}

	s.inBuf = append(s.inBuf, p...)
	// Flush full chunks immediately so large pastes do not stall waiting on the coalesce timer.
	for len(s.inBuf) >= maxExecInputChunk {
		chunk := s.inBuf[:maxExecInputChunk]
		if err := s.sendControlLocked(chunk, s.resizeCols, s.resizeRows); err != nil {
			s.inBuf = nil
			return 0, err
		}
		s.resizeCols, s.resizeRows = 0, 0
		s.inBuf = append(s.inBuf[:0], s.inBuf[maxExecInputChunk:]...)
	}
	if len(s.inBuf) > 0 && s.inTimer == nil {
		s.inTimer = time.AfterFunc(execInputCoalesceWindow, s.flushInput)
	}
	return len(p), nil
}

func (s *remoteExecSession) Resize(cols, rows uint16) error {
	cols, rows = ClampExecSize(cols, rows)
	if s.isDone() {
		return io.ErrClosedPipe
	}
	s.inMu.Lock()
	defer s.inMu.Unlock()
	if s.isDone() {
		return io.ErrClosedPipe
	}
	s.resizeCols, s.resizeRows = cols, rows
	if s.inTimer == nil {
		s.inTimer = time.AfterFunc(execInputCoalesceWindow, s.flushInput)
	}
	return nil
}

func (s *remoteExecSession) flushInput() {
	s.inMu.Lock()
	s.inTimer = nil
	if s.isDone() || (len(s.inBuf) == 0 && s.resizeCols == 0) {
		s.inBuf = nil
		s.resizeCols, s.resizeRows = 0, 0
		s.inMu.Unlock()
		return
	}
	data := s.inBuf
	s.inBuf = nil
	cols, rows := s.resizeCols, s.resizeRows
	s.resizeCols, s.resizeRows = 0, 0
	err := s.sendControlLocked(data, cols, rows)
	s.inMu.Unlock()

	if err != nil {
		s.finish(err)
	}
}

func (s *remoteExecSession) sendControlLocked(data []byte, cols, rows uint16) error {
	payload := ExecInputPayload{
		CommandID: s.cmdID,
		Cols:      cols,
		Rows:      rows,
	}
	if len(data) > 0 {
		payload.DataB64 = base64.StdEncoding.EncodeToString(data)
	}
	return s.hub.SendControl(s.targetID, AgentCommand{
		ID:      fmt.Sprintf("xin-%s-%d", s.cmdID, time.Now().UnixNano()),
		Kind:    "exec_input",
		Payload: payload,
	})
}

func (s *remoteExecSession) Close() error {
	s.closeOnce.Do(func() {
		s.hub.CancelCommand(s.cmdID)
		s.finish(nil)
	})
	return nil
}

func (s *remoteExecSession) Wait() error {
	<-s.doneCh
	return s.doneErr
}
