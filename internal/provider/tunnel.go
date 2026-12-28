package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/errs"
)

const (
	AgentProtocolVersion = 1
	DefaultPollTimeout   = 25 * time.Second
	DefaultLeaseTTL      = 45 * time.Second
)

type AgentCommand struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"` // "release_step" | "action" | "inspect" | "logs" | "cancel" | ...
	TimeoutSec int    `json:"timeout_sec,omitempty"`
	Payload    any    `json:"payload"`
}

type CancelCommandPayload struct {
	CommandID string `json:"command_id"`
}

type AgentEvent struct {
	CommandID string          `json:"command_id"`
	StepKey   string          `json:"step_key,omitempty"`
	Status    string          `json:"status,omitempty"`
	LogLine   string          `json:"log_line,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     string          `json:"error,omitempty"`
	Done      bool            `json:"done,omitempty"`
}

type agentSession struct {
	instanceID        string
	protocolVersion   int
	supportedCommands map[string]struct{}
	expiresAt         time.Time
	queue             []AgentCommand
	waiterCh          chan struct{}
	waiterAbort       context.CancelFunc
}

type commandWatch struct {
	targetID int64
	onEvent  func(AgentEvent)
}

const (
	abruptDisconnectGrace  = 5 * time.Second
	maxQueuedAgentCommands = 64
)

// AgentHub coordinates outbound HTTP long-polling agents in memory.
type AgentHub struct {
	mu       sync.Mutex
	sessions map[int64]*agentSession
	watches  map[string]*commandWatch
	leaseTTL time.Duration
}

func NewAgentHub() *AgentHub {
	return &AgentHub{
		sessions: make(map[int64]*agentSession),
		watches:  make(map[string]*commandWatch),
		leaseTTL: DefaultLeaseTTL,
	}
}

func (h *AgentHub) IsOnline(targetID int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[targetID]
	if !ok {
		return false
	}
	return time.Now().Before(s.expiresAt) || s.waiterCh != nil
}

// Claim verifies that another live agent instance is not actively polling with the same token.
func (h *AgentHub) Claim(targetID int64, instanceID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[targetID]
	if s == nil {
		s = &agentSession{instanceID: instanceID}
		h.sessions[targetID] = s
		return nil
	}
	if s.instanceID != "" && s.instanceID != instanceID && (s.waiterCh != nil || time.Now().Before(s.expiresAt)) {
		return errs.Conflict("another agent instance is already connected with this token")
	}
	if instanceID != "" {
		s.instanceID = instanceID
	}
	return nil
}

// SetAgentMeta records the agent's advertised protocol version and supported command kinds.
func (h *AgentHub) SetAgentMeta(targetID int64, protocolVersion int, supportedCommands []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[targetID]
	if s == nil {
		s = &agentSession{}
		h.sessions[targetID] = s
	}
	if protocolVersion > 0 {
		s.protocolVersion = protocolVersion
	}
	if len(supportedCommands) > 0 {
		const maxCmds = 64
		const maxCmdLen = 64
		set := make(map[string]struct{}, min(len(supportedCommands), maxCmds))
		for _, kind := range supportedCommands {
			if kind == "" || len(kind) > maxCmdLen {
				continue
			}
			set[kind] = struct{}{}
			if len(set) >= maxCmds {
				break
			}
		}
		s.supportedCommands = set
	}
}

// ProtocolVersion returns the connected agent's advertised protocol version (0 for legacy agents).
func (h *AgentHub) ProtocolVersion(targetID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sessions[targetID]; s != nil {
		return s.protocolVersion
	}
	return 0
}

// SupportsCommand reports whether the connected agent supports a given command kind.
func (h *AgentHub) SupportsCommand(targetID int64, kind string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[targetID]
	if s == nil {
		return false
	}
	return sessionSupportsCommand(s, kind)
}

func sessionSupportsCommand(s *agentSession, kind string) bool {
	if len(s.supportedCommands) > 0 {
		_, ok := s.supportedCommands[kind]
		return ok
	}
	// Backward compatibility for legacy agents that do not advertise supported_commands.
	switch kind {
	case "release_step", "action", "inspect", "logs":
		return true
	default:
		return false
	}
}

// TouchLease extends the active session lease while an agent streams step events.
func (h *AgentHub) TouchLease(targetID int64) {
	h.mu.Lock()
	if s, ok := h.sessions[targetID]; ok {
		s.expiresAt = time.Now().Add(h.leaseTTL)
	}
	h.mu.Unlock()
}

// Poll refreshes the target's lease and blocks until a command arrives, Disconnect is called, or timeout expires.
func (h *AgentHub) Poll(ctx context.Context, targetID int64, timeout time.Duration) (*AgentCommand, bool) {
	if timeout <= 0 {
		timeout = DefaultPollTimeout
	}

	h.mu.Lock()
	s := h.sessions[targetID]
	if s == nil {
		s = &agentSession{}
		h.sessions[targetID] = s
	}
	s.expiresAt = time.Now().Add(h.leaseTTL)

	if len(s.queue) > 0 {
		cmd := s.queue[0]
		s.queue = s.queue[1:]
		h.mu.Unlock()
		return &cmd, false
	}

	// Cancel any stale overlapping waiter for the same target.
	if s.waiterAbort != nil {
		s.waiterAbort()
	}
	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	ch := make(chan struct{}, 1)
	s.waiterCh = ch
	s.waiterAbort = cancel
	h.mu.Unlock()

	defer func() {
		cancel()
		h.mu.Lock()
		if cur, ok := h.sessions[targetID]; ok && cur == s && cur.waiterCh == ch {
			cur.waiterCh = nil
			cur.waiterAbort = nil
			if ctx.Err() == nil {
				cur.expiresAt = time.Now().Add(h.leaseTTL)
			} else if grace := time.Now().Add(abruptDisconnectGrace); cur.expiresAt.After(grace) {
				// Cap lease after abrupt TCP disconnect so crashed agents go offline promptly.
				cur.expiresAt = grace
			}
		}
		h.mu.Unlock()
	}()

	select {
	case <-ch:
		h.mu.Lock()
		defer h.mu.Unlock()
		cur, stillPresent := h.sessions[targetID]
		if !stillPresent || cur != s {
			return nil, true
		}
		if cur.waiterCh == ch {
			cur.waiterCh = nil
			cur.waiterAbort = nil
			cur.expiresAt = time.Now().Add(h.leaseTTL)
		}
		if len(cur.queue) == 0 {
			return nil, false
		}
		cmd := cur.queue[0]
		cur.queue = cur.queue[1:]
		return &cmd, false
	case <-pollCtx.Done():
		// Distinguish Disconnect() cancellation from normal timeout or client disconnect.
		h.mu.Lock()
		cur, stillPresent := h.sessions[targetID]
		h.mu.Unlock()
		return nil, !stillPresent || cur != s
	}
}

// Disconnect immediately aborts any waiting long-poll, marks the target offline, and fails in-flight commands.
func (h *AgentHub) Disconnect(targetID int64) {
	h.disconnect(targetID, "", "target agent disconnected")
}

// DisconnectInstance gracefully disconnects only when the active session matches instanceID.
func (h *AgentHub) DisconnectInstance(targetID int64, instanceID string) {
	h.disconnect(targetID, instanceID, "target agent disconnected")
}

func (h *AgentHub) disconnect(targetID int64, instanceID, reason string) {
	type failedWatch struct {
		cmdID   string
		onEvent func(AgentEvent)
	}

	h.mu.Lock()
	s, ok := h.sessions[targetID]
	if instanceID != "" {
		if !ok || (s.instanceID != "" && s.instanceID != instanceID) {
			h.mu.Unlock()
			return
		}
	}
	if ok {
		delete(h.sessions, targetID)
		if s.waiterAbort != nil {
			s.waiterAbort()
		}
	}
	var failed []failedWatch
	for cmdID, w := range h.watches {
		if w.targetID == targetID {
			delete(h.watches, cmdID)
			if w.onEvent != nil {
				failed = append(failed, failedWatch{cmdID: cmdID, onEvent: w.onEvent})
			}
		}
	}
	h.mu.Unlock()

	for _, fw := range failed {
		fw.onEvent(AgentEvent{
			CommandID: fw.cmdID,
			Error:     reason,
			Done:      true,
		})
	}
}

func (h *AgentHub) Enqueue(targetID int64, cmd AgentCommand, onEvent func(AgentEvent)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[targetID]
	if !ok || (time.Now().After(s.expiresAt) && s.waiterCh == nil) {
		return errs.Conflict("target agent is offline")
	}
	if !sessionSupportsCommand(s, cmd.Kind) {
		return errs.BadRequest("target agent does not support command \"" + cmd.Kind + "\" (please upgrade agent)")
	}
	if len(s.queue) >= maxQueuedAgentCommands {
		return errs.Conflict("target agent command queue is full")
	}
	h.watches[cmd.ID] = &commandWatch{
		targetID: targetID,
		onEvent:  onEvent,
	}
	s.queue = append(s.queue, cmd)
	wakeWaiter(s)
	return nil
}

// SendControl queues a fire-and-forget control command (such as exec_input) without creating a watch.
// Consecutive exec_input data chunks for the same terminal session are coalesced to keep typing responsive.
func (h *AgentHub) SendControl(targetID int64, cmd AgentCommand) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[targetID]
	if !ok || (time.Now().After(s.expiresAt) && s.waiterCh == nil) {
		return errs.Conflict("target agent is offline")
	}
	if !sessionSupportsCommand(s, cmd.Kind) {
		return errs.BadRequest("target agent does not support command \"" + cmd.Kind + "\" (please upgrade agent)")
	}
	if cmd.Kind == "exec_input" && len(s.queue) > 0 {
		if incoming, ok := cmd.Payload.(ExecInputPayload); ok {
			last := &s.queue[len(s.queue)-1]
			if last.Kind == "exec_input" {
				if prev, ok := last.Payload.(ExecInputPayload); ok && prev.CommandID == incoming.CommandID {
					merged := prev
					canMerge := true
					if incoming.DataB64 != "" {
						var a []byte
						if prev.DataB64 != "" {
							var errA error
							a, errA = base64.StdEncoding.DecodeString(prev.DataB64)
							if errA != nil {
								canMerge = false
							}
						}
						b, errB := base64.StdEncoding.DecodeString(incoming.DataB64)
						if errB != nil || len(a)+len(b) > maxExecInputChunk {
							canMerge = false
						} else if canMerge {
							merged.DataB64 = base64.StdEncoding.EncodeToString(append(a, b...))
						}
					}
					if canMerge {
						if incoming.Cols > 0 && incoming.Rows > 0 {
							merged.Cols = incoming.Cols
							merged.Rows = incoming.Rows
						}
						last.Payload = merged
						wakeWaiter(s)
						return nil
					}
				}
			}
		}
	}
	if len(s.queue) >= maxQueuedAgentCommands {
		return errs.Conflict("target agent command queue is full")
	}
	s.queue = append(s.queue, cmd)
	wakeWaiter(s)
	return nil
}

// Unwatch removes a command watch so timed-out or finished callers do not leak memory.
func (h *AgentHub) Unwatch(commandID string) {
	if commandID == "" {
		return
	}
	h.mu.Lock()
	delete(h.watches, commandID)
	h.mu.Unlock()
}

// ReportEvent delivers an agent event after verifying target ownership.
// Returns true when the command is no longer active on the server so the agent cancels promptly.
func (h *AgentHub) ReportEvent(targetID int64, ev AgentEvent) bool {
	if ev.CommandID == "" {
		return false
	}
	h.mu.Lock()
	w := h.watches[ev.CommandID]
	if w == nil {
		h.mu.Unlock()
		return !ev.Done
	}
	if w.targetID != targetID {
		h.mu.Unlock()
		return false
	}
	cb := w.onEvent
	if ev.Done {
		delete(h.watches, ev.CommandID)
	}
	h.mu.Unlock()

	if cb != nil {
		cb(ev)
	}
	return false
}

// CancelCommand detaches the caller watch and immediately signals the agent to abort the command.
func (h *AgentHub) CancelCommand(commandID string) {
	if commandID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.watches[commandID]
	if w == nil {
		return
	}
	targetID := w.targetID
	delete(h.watches, commandID)

	s := h.sessions[targetID]
	if s == nil {
		return
	}
	// If the command has not been pulled by the agent yet, drop it from the queue directly.
	for i, queued := range s.queue {
		if queued.ID == commandID {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			return
		}
	}
	cancelCmd := AgentCommand{
		ID:      "cancel-" + commandID,
		Kind:    "cancel",
		Payload: CancelCommandPayload{CommandID: commandID},
	}
	// Prioritize cancellation ahead of queued work so in-flight commands stop immediately.
	s.queue = append([]AgentCommand{cancelCmd}, s.queue...)
	wakeWaiter(s)
}

func wakeWaiter(s *agentSession) {
	if s.waiterCh == nil {
		return
	}
	select {
	case s.waiterCh <- struct{}{}:
	default:
	}
}
