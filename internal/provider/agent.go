package provider

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/db"
)

type AgentConfig struct {
	Token        string
	ServerURL    string
	WorkDir      string
	Version      string
	InstanceID   string
	PollTimeout  time.Duration
	HTTPClient   *http.Client
	Capabilities []db.TargetType
	AgentInfo    *db.TargetAgentInfo
	ComposeExec  Executor
	K8sExec      Executor
}

type wireCommand struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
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
	tokServer, secret, err := DecodeAgentToken(cfg.Token)
	if err != nil {
		return err
	}
	serverURL := strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	if serverURL == "" {
		serverURL = tokServer
	}
	if serverURL == "" {
		return errors.New("server URL is missing (pass -server or use a self-contained token)")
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
		probedInfo, probedCaps := ProbeAgentEnvironment(ctx, ver, workDir)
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

	pollTimeout := cfg.PollTimeout
	if pollTimeout <= 0 || pollTimeout > DefaultPollTimeout {
		pollTimeout = DefaultPollTimeout
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: pollTimeout + 10*time.Second}
	}

	composeExec := cfg.ComposeExec
	if composeExec == nil {
		composeExec = NewComposeExecutor(workDir)
	}
	k8sExec := cfg.K8sExec
	if k8sExec == nil {
		k8sExec = NewK8sExecutor()
	}

	a := &agentRunner{
		serverURL:   serverURL,
		secret:      secret,
		instanceID:  instanceID,
		pollTimeout: pollTimeout,
		info:        info,
		caps:        caps,
		client:      client,
		composeExec: composeExec,
		k8sExec:     k8sExec,
	}

	slog.Info("lane agent started",
		"server", serverURL,
		"hostname", info.Hostname,
		"capabilities", caps,
		"work_dir", info.WorkDir,
		"instance_id", instanceID,
	)

	backoff := 500 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return nil
		}
		cmd, fatal, err := a.pollOnce(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if fatal {
				slog.Error("agent stopped on permanent server rejection", "err", err)
				return err
			}
			slog.Warn("agent poll failed; retrying", "err", err, "backoff", backoff)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
			if backoff < 15*time.Second {
				backoff = min(backoff*2, 15*time.Second)
			}
			continue
		}

		backoff = 500 * time.Millisecond
		if cmd != nil {
			a.executeCommand(ctx, *cmd)
		}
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
}

func (a *agentRunner) pollOnce(ctx context.Context) (*wireCommand, bool, error) {
	body, err := json.Marshal(map[string]any{
		"instance_id":  a.instanceID,
		"capabilities": a.caps,
		"agent_info":   a.info,
		"timeout_ms":   int(a.pollTimeout.Milliseconds()),
	})
	if err != nil {
		return nil, true, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.serverURL+"/api/v1/agent/poll", bytes.NewReader(body))
	if err != nil {
		return nil, true, err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, false, nil
	case http.StatusOK:
		var cmd wireCommand
		if err := json.NewDecoder(resp.Body).Decode(&cmd); err != nil {
			return nil, false, fmt.Errorf("decode command: %w", err)
		}
		return &cmd, false, nil
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict:
		return nil, true, fmt.Errorf("HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
	default:
		return nil, false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
	}
}

func (a *agentRunner) executeCommand(parentCtx context.Context, cmd wireCommand) {
	cmdCtx, cancelCmd := context.WithCancel(parentCtx)
	defer cancelCmd()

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

		var mu sync.Mutex
		var pending []AgentEvent
		stopLoop := make(chan struct{})
		loopDone := make(chan struct{})

		flushBatch := func(forceHeartbeat bool) {
			mu.Lock()
			batch := pending
			pending = nil
			mu.Unlock()
			if len(batch) == 0 && forceHeartbeat {
				batch = []AgentEvent{{CommandID: cmd.ID, StepKey: payload.StepKey}}
			}
			if len(batch) == 0 {
				return
			}
			if canceled, _ := a.postEvents(parentCtx, batch); canceled {
				cancelCmd()
			}
		}

		go func() {
			defer close(loopDone)
			flushTick := time.NewTicker(120 * time.Millisecond)
			hbTick := time.NewTicker(1 * time.Second)
			defer flushTick.Stop()
			defer hbTick.Stop()
			for {
				select {
				case <-stopLoop:
					flushBatch(false)
					return
				case <-flushTick.C:
					flushBatch(false)
				case <-hbTick.C:
					flushBatch(true)
				}
			}
		}()

		err := execImpl.RunStep(cmdCtx, payload.Request, payload.StepKey, func(line string) {
			mu.Lock()
			pending = append(pending, AgentEvent{
				CommandID: cmd.ID,
				StepKey:   payload.StepKey,
				LogLine:   line,
			})
			shouldFlush := len(pending) >= 32
			mu.Unlock()
			if shouldFlush {
				flushBatch(false)
			}
		})

		close(stopLoop)
		<-loopDone

		finalEv := AgentEvent{
			CommandID: cmd.ID,
			StepKey:   payload.StepKey,
			Done:      true,
		}
		if err != nil {
			finalEv.Error = RedactSecrets(err.Error(), payload.Request.Secrets)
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
		var (
			mu      sync.Mutex
			pending []AgentEvent
		)
		flushBatch := func() {
			mu.Lock()
			batch := pending
			pending = nil
			mu.Unlock()
			if len(batch) == 0 {
				// Heartbeat empty batch to detect browser cancel promptly.
				batch = []AgentEvent{{CommandID: cmd.ID}}
			}
			if canceled, err := a.postEvents(parentCtx, batch); err == nil && canceled {
				cancelCmd()
			}
		}
		stopLoop := make(chan struct{})
		loopDone := make(chan struct{})
		go func() {
			defer close(loopDone)
			ticker := time.NewTicker(400 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stopLoop:
					flushBatch()
					return
				case <-ticker.C:
					flushBatch()
				}
			}
		}()

		err := a.executorFor(req.TargetType).StreamLogs(cmdCtx, req, func(line string) {
			mu.Lock()
			pending = append(pending, AgentEvent{
				CommandID: cmd.ID,
				LogLine:   line,
			})
			shouldFlush := len(pending) >= 32
			mu.Unlock()
			if shouldFlush {
				flushBatch()
			}
		})
		close(stopLoop)
		<-loopDone

		finalEv := AgentEvent{CommandID: cmd.ID, Done: true}
		if err != nil && cmdCtx.Err() == nil {
			finalEv.Error = err.Error()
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

func (a *agentRunner) executorFor(targetType db.TargetType) Executor {
	if targetType == db.TargetTypeKubernetes {
		return a.k8sExec
	}
	return a.composeExec
}

func (a *agentRunner) reportFinal(ctx context.Context, ev AgentEvent) {
	// Use a short independent context if parent is shutting down so server does not hang waiting for Done.
	reqCtx := ctx
	if reqCtx.Err() != nil {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	for attempt := range 3 {
		if _, err := a.postEvents(reqCtx, []AgentEvent{ev}); err == nil {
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

func (a *agentRunner) postEvents(ctx context.Context, events []AgentEvent) (bool, error) {
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.serverURL+"/api/v1/agent/events", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("events HTTP %d: %s", resp.StatusCode, readServerError(resp.Body))
	}
	var out struct {
		Cancel bool `json:"cancel"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Cancel, nil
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
