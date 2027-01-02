package provider

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/db"
)

const (
	maxConcurrentAgentCommands   = 16
	maxConcurrentAgentLogStreams = 8
	maxConcurrentAgentExecs      = 4
	maxEventBatchCount           = 32
	maxEventBatchBytes           = 256 << 10 // 256 KiB per POST /agent/events (below server's 4 MiB BodyLimit)
	maxEventLineBytes            = 64 << 10  // 64 KiB cap per log line
	maxCommandPayloadBytes       = 8 << 20   // 8 MiB cap on decoded command response from server
	eventBufferSize              = 512
	agentDialTimeout             = 8 * time.Second
	eventPostTimeout             = 10 * time.Second
	shutdownDrainTimeout         = 5 * time.Second
	disconnectTimeout            = 3 * time.Second
	maxConflictRetries           = 2
	conflictRetryDelay           = 250 * time.Millisecond
	probeStartupMaxRetries       = 5
	probeStartupRetryInterval    = 2 * time.Second
)

type AgentConfig struct {
	Token              string
	ServerURL          string
	WorkDir            string
	Hostname           string
	Version            string
	InstanceID         string
	PollTimeout        time.Duration
	CACertPath         string
	InsecureSkipVerify bool
	HTTPClient         *http.Client
	Capabilities       []db.TargetType
	AgentInfo          *db.TargetAgentInfo
	ComposeExec        Executor
	K8sExec            Executor
}

type wireCommand struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	TimeoutSec int             `json:"timeout_sec,omitempty"`
	Payload    json.RawMessage `json:"payload"`
}

// SupportedAgentCommands returns the command kinds implemented by this agent binary.
func SupportedAgentCommands() []string {
	return []string{
		"release_step",
		"action",
		"inspect",
		"logs",
		"cancel",
		"registry_test",
		"system_info",
		"exec",
		"exec_input",
	}
}

func DecodeAgentToken(raw string) (serverURL string, secret string, err error) {
	clean := strings.TrimRight(strings.TrimSpace(raw), "=")
	if clean == "" {
		return "", "", errors.New("agent token is required")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(clean)
	if err != nil {
		return "", "", fmt.Errorf("invalid agent token encoding: %w", err)
	}
	var payload struct {
		ServerURL string `json:"server_url"`
		Secret    string `json:"secret"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return "", "", fmt.Errorf("invalid agent token payload: %w", err)
	}
	if strings.TrimSpace(payload.Secret) == "" {
		return "", "", errors.New("agent token is missing secret")
	}
	return strings.TrimRight(strings.TrimSpace(payload.ServerURL), "/"), strings.TrimSpace(payload.Secret), nil
}

func RunAgent(ctx context.Context, cfg AgentConfig) error {
	runCtx, stopRun := context.WithCancel(ctx)
	defer stopRun()

	a, closeClient, err := newAgentRunner(runCtx, cfg, stopRun, true)
	if err != nil {
		return err
	}
	defer closeClient()

	slog.Info("lane agent started",
		"server", a.serverURL,
		"hostname", a.info.Hostname,
		"capabilities", a.caps,
		"work_dir", a.info.WorkDir,
		"instance_id", a.instanceID,
	)

	backoff := 500 * time.Millisecond
	conflictAttempts := 0
	everConnected := false
	connected := false
	var exitErr error

pollLoop:
	for {
		if runCtx.Err() != nil {
			exitErr = a.getAuthErr()
			break
		}
		cmd, status, err := a.pollOnce(runCtx)
		if err != nil {
			connected = false
			if runCtx.Err() != nil {
				exitErr = a.getAuthErr()
				break
			}
			if status == http.StatusConflict && conflictAttempts < maxConflictRetries {
				// Allow a brief handover window when replacing a previous container/pod.
				conflictAttempts++
				slog.Warn("agent token busy; retrying handover", "attempt", conflictAttempts, "err", err)
				select {
				case <-runCtx.Done():
					exitErr = a.getAuthErr()
					break pollLoop
				case <-time.After(conflictRetryDelay):
					continue
				}
			}
			if isPermanentPollStatus(status) {
				slog.Error("agent stopped on permanent server rejection", "err", err)
				exitErr = err
				break
			}
			slog.Warn("agent poll failed; retrying", "err", err, "backoff", backoff)
			select {
			case <-runCtx.Done():
				exitErr = a.getAuthErr()
				break pollLoop
			case <-time.After(backoff):
			}
			if backoff < 15*time.Second {
				backoff = min(backoff*2, 15*time.Second)
			}
			continue
		}

		backoff = 500 * time.Millisecond
		conflictAttempts = 0
		if !connected {
			if !everConnected {
				slog.Info("lane agent connected",
					"server", a.serverURL,
					"hostname", a.info.Hostname,
					"protocol", a.info.ProtocolVersion,
				)
				everConnected = true
			} else {
				slog.Info("lane agent reconnected",
					"server", a.serverURL,
					"hostname", a.info.Hostname,
				)
			}
			connected = true
		}
		if cmd != nil {
			switch cmd.Kind {
			case "cancel":
				a.handleCancelCommand(*cmd)
			case "exec_input":
				a.handleExecInputCommand(*cmd)
			default:
				a.dispatchCommand(runCtx, *cmd)
			}
		}
	}

	a.shutdown(exitErr == nil)
	return exitErr
}

// CheckAgent validates token decoding, TLS settings, local runtime capabilities, and server handshake once.
func CheckAgent(ctx context.Context, cfg AgentConfig) error {
	if cfg.PollTimeout <= 0 || cfg.PollTimeout > 500*time.Millisecond {
		cfg.PollTimeout = 100 * time.Millisecond
	}
	if strings.TrimSpace(cfg.InstanceID) == "" {
		buf := make([]byte, 8)
		_, _ = rand.Read(buf)
		cfg.InstanceID = "check-" + hex.EncodeToString(buf)
	}

	a, closeClient, err := newAgentRunner(ctx, cfg, nil, false)
	if err != nil {
		return err
	}
	defer closeClient()

	slog.Info("checking agent connectivity",
		"server", a.serverURL,
		"hostname", a.info.Hostname,
		"capabilities", a.caps,
		"runtime", a.info.RuntimeVersion,
	)

	_, _, err = a.pollOnce(ctx)
	if err != nil {
		return err
	}
	// Disconnect immediately so the one-shot probe does not leave a 45s online ghost session.
	a.sendDisconnect()
	slog.Info("agent check passed",
		"server", a.serverURL,
		"hostname", a.info.Hostname,
		"capabilities", a.caps,
		"protocol", a.info.ProtocolVersion,
	)
	return nil
}

func newAgentRunner(ctx context.Context, cfg AgentConfig, stopRun context.CancelFunc, retryProbe bool) (*agentRunner, func(), error) {
	tokServer, secret, err := DecodeAgentToken(cfg.Token)
	if err != nil {
		return nil, nil, err
	}
	serverURL := strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	if serverURL == "" {
		serverURL = tokServer
	}
	if serverURL == "" {
		return nil, nil, errors.New("server URL is missing (pass -server or use a self-contained token)")
	}

	workDir := strings.TrimSpace(cfg.WorkDir)
	if workDir == "" {
		if st, err := os.Stat("/var/lib/lane"); err == nil && st.IsDir() {
			workDir = "/var/lib/lane/projects"
		} else {
			workDir = "data/projects"
		}
	}

	instanceID := strings.TrimSpace(cfg.InstanceID)
	if instanceID == "" {
		buf := make([]byte, 12)
		_, _ = rand.Read(buf)
		instanceID = hex.EncodeToString(buf)
	}

	ver := cfg.Version
	if ver == "" {
		ver = "dev"
	}

	var info db.TargetAgentInfo
	var caps []db.TargetType
	if cfg.AgentInfo != nil && cfg.Capabilities != nil {
		info = *cfg.AgentInfo
		caps = cfg.Capabilities
	} else {
		probedInfo, probedCaps := probeAgentWithRetry(ctx, ver, workDir, cfg.Hostname, retryProbe && cfg.Capabilities == nil)
		info = probedInfo
		if cfg.AgentInfo != nil {
			info = *cfg.AgentInfo
		}
		if cfg.Capabilities != nil {
			caps = cfg.Capabilities
		} else {
			caps = probedCaps
		}
	}

	if info.ProtocolVersion == 0 {
		info.ProtocolVersion = AgentProtocolVersion
	}
	if len(info.SupportedCommands) == 0 {
		info.SupportedCommands = SupportedAgentCommands()
	}

	pollTimeout := cfg.PollTimeout
	if pollTimeout <= 0 || pollTimeout > DefaultPollTimeout {
		pollTimeout = DefaultPollTimeout
	}
	closeClient := func() {}
	client := cfg.HTTPClient
	if client == nil {
		client, closeClient, err = newAgentHTTPClient(cfg.CACertPath, cfg.InsecureSkipVerify)
		if err != nil {
			return nil, nil, err
		}
	}
	if cfg.InsecureSkipVerify {
		slog.Warn("agent TLS certificate verification disabled via -insecure-skip-verify")
	}

	composeExec := cfg.ComposeExec
	if composeExec == nil {
		composeExec = NewComposeExecutor(workDir)
	}
	k8sExec := cfg.K8sExec
	if k8sExec == nil {
		k8sExec = NewK8sExecutor()
	}

	return &agentRunner{
		serverURL:   serverURL,
		secret:      secret,
		instanceID:  instanceID,
		pollTimeout: pollTimeout,
		info:        info,
		caps:        caps,
		client:      client,
		composeExec: composeExec,
		k8sExec:     k8sExec,
		cmdSem:      make(chan struct{}, maxConcurrentAgentCommands),
		logSem:      make(chan struct{}, maxConcurrentAgentLogStreams),
		execSem:     make(chan struct{}, maxConcurrentAgentExecs),
		activeCmds:  make(map[string]context.CancelFunc),
		activeExecs: make(map[string]*activeExecSession),
		stopRun:     stopRun,
	}, closeClient, nil
}

func isPermanentPollStatus(status int) bool {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict:
		return true
	default:
		return false
	}
}

type agentRunner struct {
	serverURL   string
	secret      string
	instanceID  string
	pollTimeout time.Duration
	info        db.TargetAgentInfo
	caps        []db.TargetType
	client      *http.Client
	composeExec Executor
	k8sExec     Executor

	cmdSem      chan struct{}
	logSem      chan struct{}
	execSem     chan struct{}
	wg          sync.WaitGroup
	mu          sync.Mutex
	activeCmds  map[string]context.CancelFunc
	activeExecs map[string]*activeExecSession
	authErr     error
	stopRun     context.CancelFunc
}

func (a *agentRunner) failAuth(err error) {
	a.mu.Lock()
	if a.authErr == nil {
		a.authErr = err
	}
	cancel := a.stopRun
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *agentRunner) getAuthErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.authErr
}

func (a *agentRunner) shutdown(graceful bool) {
	a.mu.Lock()
	cancel := a.stopRun
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(shutdownDrainTimeout):
		slog.Warn("agent shutdown timed out waiting for active commands")
	}

	if graceful && a.getAuthErr() == nil {
		a.sendDisconnect()
	}
}

func (a *agentRunner) sendDisconnect() {
	reqCtx, cancel := context.WithTimeout(context.Background(), disconnectTimeout)
	defer cancel()

	body, err := json.Marshal(map[string]string{"instance_id": a.instanceID})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.serverURL+"/api/v1/agent/disconnect", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	_ = resp.Body.Close()
}

func (a *agentRunner) pollOnce(ctx context.Context) (*wireCommand, int, error) {
	body, err := json.Marshal(map[string]any{
		"instance_id":        a.instanceID,
		"protocol_version":   a.info.ProtocolVersion,
		"supported_commands": a.info.SupportedCommands,
		"capabilities":       a.caps,
		"agent_info":         a.info,
		"timeout_ms":         int(a.pollTimeout.Milliseconds()),
	})
	if err != nil {
		return nil, http.StatusBadRequest, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, a.pollTimeout+10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.serverURL+"/api/v1/agent/poll", bytes.NewReader(body))
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, http.StatusNoContent, nil
	case http.StatusOK:
		var cmd wireCommand
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxCommandPayloadBytes)).Decode(&cmd); err != nil {
			return nil, 0, fmt.Errorf("decode command: %w", err)
		}
		return &cmd, http.StatusOK, nil
	default:
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
	}
}

type execInputItem struct {
	cols uint16
	rows uint16
	data []byte
}

type activeExecSession struct {
	sess    ExecSession
	cancel  context.CancelFunc
	inCh    chan execInputItem
	closeMu sync.Mutex
	closed  bool
}

func newActiveExecSession(sess ExecSession, cancel context.CancelFunc) *activeExecSession {
	e := &activeExecSession{
		sess:   sess,
		cancel: cancel,
		inCh:   make(chan execInputItem, 64),
	}
	go func() {
		for item := range e.inCh {
			if item.cols > 0 && item.rows > 0 {
				_ = e.sess.Resize(item.cols, item.rows)
			}
			if len(item.data) > 0 {
				if _, err := e.sess.Write(item.data); err != nil {
					e.Close()
					return
				}
			}
		}
	}()
	return e
}

func (e *activeExecSession) Enqueue(item execInputItem) {
	e.closeMu.Lock()
	if e.closed {
		e.closeMu.Unlock()
		return
	}
	select {
	case e.inCh <- item:
		e.closeMu.Unlock()
	default:
		// Stalled PTY consumer filled the bounded queue; terminate only this exec session
		// so the main agent poll loop is never blocked.
		e.closed = true
		close(e.inCh)
		e.closeMu.Unlock()
		if e.cancel != nil {
			e.cancel()
		}
		_ = e.sess.Close()
	}
}

func (e *activeExecSession) Close() {
	e.closeMu.Lock()
	if !e.closed {
		e.closed = true
		close(e.inCh)
	}
	e.closeMu.Unlock()
	_ = e.sess.Close()
}

func (a *agentRunner) handleCancelCommand(cmd wireCommand) {
	var payload CancelCommandPayload
	if err := json.Unmarshal(cmd.Payload, &payload); err != nil || payload.CommandID == "" {
		return
	}
	a.mu.Lock()
	cancel := a.activeCmds[payload.CommandID]
	execSess := a.activeExecs[payload.CommandID]
	a.mu.Unlock()
	if execSess != nil {
		execSess.Close()
	}
	if cancel != nil {
		cancel()
	}
}

func (a *agentRunner) handleExecInputCommand(cmd wireCommand) {
	var payload ExecInputPayload
	if err := json.Unmarshal(cmd.Payload, &payload); err != nil || payload.CommandID == "" {
		return
	}
	a.mu.Lock()
	active := a.activeExecs[payload.CommandID]
	a.mu.Unlock()
	if active == nil {
		return
	}
	var raw []byte
	if payload.DataB64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(payload.DataB64)
		if err == nil && len(decoded) > 0 {
			raw = decoded
		}
	}
	if len(raw) == 0 && (payload.Cols == 0 || payload.Rows == 0) {
		return
	}
	active.Enqueue(execInputItem{
		cols: payload.Cols,
		rows: payload.Rows,
		data: raw,
	})
}

func (a *agentRunner) dispatchCommand(runCtx context.Context, cmd wireCommand) {
	sem := a.cmdSem
	switch cmd.Kind {
	case "logs":
		sem = a.logSem
	case "exec":
		sem = a.execSem
	}
	select {
	case sem <- struct{}{}:
	default:
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.reportFinal(runCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "agent busy: too many concurrent commands",
				Done:      true,
			})
		}()
		return
	}

	var (
		cmdCtx    context.Context
		cancelCmd context.CancelFunc
	)
	if cmd.TimeoutSec > 0 {
		cmdCtx, cancelCmd = context.WithTimeout(runCtx, time.Duration(cmd.TimeoutSec)*time.Second)
	} else {
		cmdCtx, cancelCmd = context.WithCancel(runCtx)
	}
	a.mu.Lock()
	a.activeCmds[cmd.ID] = cancelCmd
	a.mu.Unlock()

	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer func() { <-sem }()
		defer func() {
			cancelCmd()
			a.mu.Lock()
			delete(a.activeCmds, cmd.ID)
			a.mu.Unlock()
		}()
		a.executeCommand(runCtx, cmdCtx, cancelCmd, cmd)
	}()
}

func (a *agentRunner) executeCommand(parentCtx, cmdCtx context.Context, cancelCmd context.CancelFunc, cmd wireCommand) {
	switch cmd.Kind {
	case "release_step":
		var payload ReleaseStepPayload
		if err := json.Unmarshal(cmd.Payload, &payload); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid release_step payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		execImpl := a.executorFor(payload.Request.TargetType)
		stream := a.newEventStream(parentCtx, cancelCmd, cmd.ID, payload.StepKey, 120*time.Millisecond, 1*time.Second, false)

		err := execImpl.RunStep(cmdCtx, payload.Request, payload.StepKey, stream.Send)
		stream.Close()

		finalEv := AgentEvent{
			CommandID: cmd.ID,
			StepKey:   payload.StepKey,
			Done:      true,
		}
		if err != nil {
			redact := MergeRedactSecrets(payload.Request.Secrets, payload.Request.Registries)
			finalEv.Error = RedactSecrets(err.Error(), redact)
		}
		a.reportFinal(parentCtx, finalEv)

	case "action":
		var req ActionRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid action payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		err := a.executorFor(req.TargetType).RunAction(cmdCtx, req)
		finalEv := AgentEvent{
			CommandID: cmd.ID,
			Done:      true,
		}
		if err != nil {
			finalEv.Error = err.Error()
		}
		a.reportFinal(parentCtx, finalEv)

	case "inspect":
		var req ActionRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid inspect payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		services, err := a.executorFor(req.TargetType).InspectServices(cmdCtx, req)
		finalEv := AgentEvent{
			CommandID: cmd.ID,
			Done:      true,
		}
		if err != nil {
			finalEv.Error = err.Error()
		} else {
			raw, _ := json.Marshal(services)
			finalEv.Data = raw
		}
		a.reportFinal(parentCtx, finalEv)

	case "logs":
		var req LogRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid logs payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		stream := a.newEventStream(parentCtx, cancelCmd, cmd.ID, "", 250*time.Millisecond, 1*time.Second, true)

		err := a.executorFor(req.TargetType).StreamLogs(cmdCtx, req, stream.Send)
		stream.Close()

		finalEv := AgentEvent{CommandID: cmd.ID, Done: true}
		if err != nil && cmdCtx.Err() == nil {
			finalEv.Error = err.Error()
		}
		a.reportFinal(parentCtx, finalEv)

	case "registry_test":
		var auth RegistryAuth
		if err := json.Unmarshal(cmd.Payload, &auth); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid registry_test payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		normalized, normErr := NormalizeRegistryServer(auth.Server)
		if normErr != nil {
			normalized = strings.TrimSpace(auth.Server)
		}
		res := RegistryTestResult{
			OK:     true,
			Server: normalized,
		}
		if err := TestRegistryAuth(cmdCtx, auth); err != nil {
			redact := MergeRedactSecrets(nil, []RegistryAuth{auth})
			res.OK = false
			res.Error = RedactSecrets(err.Error(), redact)
		}
		raw, _ := json.Marshal(res)
		a.reportFinal(parentCtx, AgentEvent{
			CommandID: cmd.ID,
			Data:      raw,
			Done:      true,
		})

	case "system_info":
		sysInfo := CollectSystemInfo(a.info.WorkDir, a.info.RuntimeVersion)
		raw, _ := json.Marshal(sysInfo)
		a.reportFinal(parentCtx, AgentEvent{
			CommandID: cmd.ID,
			Data:      raw,
			Done:      true,
		})

	case "exec":
		var req ExecRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "invalid exec payload: " + err.Error(),
				Done:      true,
			})
			return
		}
		opener, ok := a.executorFor(req.TargetType).(ExecOpener)
		if !ok {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     "executor does not support interactive shell",
				Done:      true,
			})
			return
		}
		sess, err := opener.OpenExec(cmdCtx, req)
		if err != nil {
			a.reportFinal(parentCtx, AgentEvent{
				CommandID: cmd.ID,
				Error:     err.Error(),
				Done:      true,
			})
			return
		}
		activeExec := newActiveExecSession(sess, cancelCmd)
		a.mu.Lock()
		a.activeExecs[cmd.ID] = activeExec
		a.mu.Unlock()
		defer func() {
			activeExec.Close()
			a.mu.Lock()
			delete(a.activeExecs, cmd.ID)
			a.mu.Unlock()
		}()

		stream := a.newEventStream(parentCtx, cancelCmd, cmd.ID, "", 25*time.Millisecond, 2*time.Second, false)
		buf := make([]byte, 8192)
		for {
			n, rErr := sess.Read(buf)
			if n > 0 {
				stream.SendRaw(buf[:n])
			}
			if rErr != nil {
				break
			}
		}
		waitErr := sess.Wait()
		stream.Close()

		finalEv := AgentEvent{CommandID: cmd.ID, Done: true}
		if waitErr != nil && cmdCtx.Err() == nil {
			finalEv.Error = waitErr.Error()
		}
		a.reportFinal(parentCtx, finalEv)

	default:
		a.reportFinal(parentCtx, AgentEvent{
			CommandID: cmd.ID,
			Error:     fmt.Sprintf("unsupported command kind %q", cmd.Kind),
			Done:      true,
		})
	}
}

// eventStream serializes all event POSTs for a single command so log lines arrive strictly
// in FIFO order, bounded in payload size, and fully flushed before Done is sent.
type eventStream struct {
	agent      *agentRunner
	parentCtx  context.Context
	cancelCmd  context.CancelFunc
	cmdID      string
	stepKey    string
	flushInt   time.Duration
	hbInt      time.Duration
	dropOnFull bool

	ch   chan AgentEvent
	done chan struct{}
}

func (a *agentRunner) newEventStream(
	parentCtx context.Context,
	cancelCmd context.CancelFunc,
	cmdID, stepKey string,
	flushInt, hbInt time.Duration,
	dropOnFull bool,
) *eventStream {
	s := &eventStream{
		agent:      a,
		parentCtx:  parentCtx,
		cancelCmd:  cancelCmd,
		cmdID:      cmdID,
		stepKey:    stepKey,
		flushInt:   flushInt,
		hbInt:      hbInt,
		dropOnFull: dropOnFull,
		ch:         make(chan AgentEvent, eventBufferSize),
		done:       make(chan struct{}),
	}
	go s.loop()
	return s
}

func (s *eventStream) Send(line string) {
	if len(line) > maxEventLineBytes {
		line = line[:maxEventLineBytes] + "... [truncated]"
	}
	ev := AgentEvent{
		CommandID: s.cmdID,
		StepKey:   s.stepKey,
		LogLine:   line,
	}
	if s.dropOnFull {
		select {
		case s.ch <- ev:
		default:
		}
		return
	}
	select {
	case s.ch <- ev:
	case <-s.parentCtx.Done():
	}
}

func (s *eventStream) SendRaw(raw []byte) {
	if len(raw) == 0 {
		return
	}
	encoded, err := json.Marshal(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		return
	}
	ev := AgentEvent{
		CommandID: s.cmdID,
		StepKey:   s.stepKey,
		Data:      encoded,
	}
	select {
	case s.ch <- ev:
	case <-s.parentCtx.Done():
	}
}

func (s *eventStream) Close() {
	close(s.ch)
	<-s.done
}

func (s *eventStream) loop() {
	defer close(s.done)

	flushTick := time.NewTicker(s.flushInt)
	hbTick := time.NewTicker(s.hbInt)
	defer flushTick.Stop()
	defer hbTick.Stop()

	var batch []AgentEvent
	batchBytes := 0

	flush := func(forceHeartbeat bool) {
		if len(batch) == 0 {
			if !forceHeartbeat {
				return
			}
			batch = []AgentEvent{{CommandID: s.cmdID, StepKey: s.stepKey}}
		}
		canceled, authErr, err := s.agent.postEvents(s.parentCtx, batch)
		batch = batch[:0]
		batchBytes = 0
		if authErr != nil {
			s.agent.failAuth(authErr)
			s.cancelCmd()
			return
		}
		if err == nil && canceled {
			s.cancelCmd()
		}
	}

	for {
		select {
		case ev, ok := <-s.ch:
			if !ok {
				flush(false)
				return
			}
			evBytes := len(ev.LogLine) + len(ev.Data) + 128
			if len(batch) > 0 && (len(batch) >= maxEventBatchCount || batchBytes+evBytes > maxEventBatchBytes) {
				flush(false)
			}
			batch = append(batch, ev)
			batchBytes += evBytes
			if len(batch) >= maxEventBatchCount || batchBytes >= maxEventBatchBytes {
				flush(false)
			}
		case <-flushTick.C:
			flush(false)
		case <-hbTick.C:
			flush(true)
		}
	}
}

func (a *agentRunner) executorFor(targetType db.TargetType) Executor {
	if targetType == db.TargetTypeKubernetes {
		return a.k8sExec
	}
	return a.composeExec
}

func (a *agentRunner) reportFinal(ctx context.Context, ev AgentEvent) {
	if a.getAuthErr() != nil {
		return
	}
	// Use a short independent context if parent is shutting down so server does not hang waiting for Done.
	reqCtx := ctx
	if reqCtx.Err() != nil {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
	}
	for attempt := range 3 {
		_, authErr, err := a.postEvents(reqCtx, []AgentEvent{ev})
		if authErr != nil {
			a.failAuth(authErr)
			return
		}
		if err == nil {
			return
		}
		if attempt < 2 {
			select {
			case <-reqCtx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
}

func (a *agentRunner) postEvents(ctx context.Context, events []AgentEvent) (canceled bool, authErr error, err error) {
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		return false, nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, eventPostTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.serverURL+"/api/v1/agent/events", bytes.NewReader(body))
	if err != nil {
		return false, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return false, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		authE := fmt.Errorf("HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
		return false, authE, authE
	}
	if resp.StatusCode != http.StatusOK {
		return false, nil, fmt.Errorf("events HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
	}
	var out struct {
		Cancel bool `json:"cancel"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out)
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return out.Cancel, nil, nil
}

func readServerError(r io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(r, 4096))
	var parsed struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &parsed) == nil && parsed.Message != "" {
		return parsed.Message
	}
	msg := strings.TrimSpace(string(raw))
	if msg == "" {
		return "request rejected"
	}
	return msg
}

func probeAgentWithRetry(ctx context.Context, agentVersion, workDir, hostnameOverride string, retryIfEmpty bool) (db.TargetAgentInfo, []db.TargetType) {
	info, caps := ProbeAgentEnvironment(ctx, agentVersion, workDir, hostnameOverride)
	if !retryIfEmpty || len(caps) > 0 {
		return info, caps
	}
	for attempt := 1; attempt <= probeStartupMaxRetries; attempt++ {
		slog.Warn("no container runtime detected yet; retrying startup probe", "attempt", attempt, "max_attempts", probeStartupMaxRetries)
		select {
		case <-ctx.Done():
			return info, caps
		case <-time.After(probeStartupRetryInterval):
		}
		info, caps = ProbeAgentEnvironment(ctx, agentVersion, workDir, hostnameOverride)
		if len(caps) > 0 {
			return info, caps
		}
	}
	return info, caps
}

func newAgentHTTPClient(caCertPath string, insecureSkipVerify bool) (*http.Client, func(), error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{
		Timeout:   agentDialTimeout,
		KeepAlive: 30 * time.Second,
	}).DialContext
	tr.TLSHandshakeTimeout = agentDialTimeout
	if caCertPath != "" || insecureSkipVerify {
		tlsCfg := &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // explicit opt-in via -insecure-skip-verify
		}
		if caCertPath != "" {
			pemBytes, err := os.ReadFile(caCertPath)
			if err != nil {
				return nil, nil, fmt.Errorf("read ca cert %q: %w", caCertPath, err)
			}
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pemBytes) {
				return nil, nil, fmt.Errorf("parse ca cert %q: no valid PEM certificates found", caCertPath)
			}
			tlsCfg.RootCAs = pool
		}
		tr.TLSClientConfig = tlsCfg
	}
	// Timeouts are enforced per-request via context so long-polls and short event POSTs do not share one limit.
	// Never follow redirects automatically so Authorization Bearer tokens cannot leak on downgrade or subdomain hops.
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, tr.CloseIdleConnections, nil
}
