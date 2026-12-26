package provider

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/errs"
)

const (
	DefaultPollTimeout = 25 * time.Second
	DefaultLeaseTTL    = 45 * time.Second
)

type AgentCommand struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // "release_step" | "action"
	Payload any    `json:"payload"`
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
	instanceID  string
	expiresAt   time.Time
	queue       []AgentCommand
	waiterCh    chan AgentCommand
	waiterAbort context.CancelFunc
}

type commandWatch struct {
	canceled bool
	onEvent  func(AgentEvent)
}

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
	if instanceID != "" && s.instanceID != "" && s.instanceID != instanceID && s.waiterCh != nil {
		return errs.Conflict("another agent instance is already connected with this token")
	}
	if instanceID != "" {
		s.instanceID = instanceID
	}
	return nil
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
	ch := make(chan AgentCommand, 1)
	s.waiterCh = ch
	s.waiterAbort = cancel
	h.mu.Unlock()

	defer func() {
		cancel()
		h.mu.Lock()
		if cur, ok := h.sessions[targetID]; ok && cur.waiterCh == ch {
			cur.waiterCh = nil
			cur.waiterAbort = nil
			cur.expiresAt = time.Now().Add(h.leaseTTL)
		}
		h.mu.Unlock()
	}()

	select {
	case cmd, ok := <-ch:
		if !ok {
			return nil, true
		}
		return &cmd, false
	case <-pollCtx.Done():
		// Distinguish Disconnect() cancellation from normal timeout.
		h.mu.Lock()
		_, stillPresent := h.sessions[targetID]
		h.mu.Unlock()
		return nil, !stillPresent
	}
}

// Disconnect immediately aborts any waiting long-poll and marks the target offline.
func (h *AgentHub) Disconnect(targetID int64) {
	h.mu.Lock()
	s, ok := h.sessions[targetID]
	if ok {
		delete(h.sessions, targetID)
		if s.waiterAbort != nil {
			s.waiterAbort()
		}
	}
	h.mu.Unlock()
}

func (h *AgentHub) Enqueue(targetID int64, cmd AgentCommand, onEvent func(AgentEvent)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[targetID]
	if !ok || (time.Now().After(s.expiresAt) && s.waiterCh == nil) {
		return errs.Conflict("target agent is offline")
	}
	if onEvent != nil {
		h.watches[cmd.ID] = &commandWatch{onEvent: onEvent}
	}
	if s.waiterCh != nil {
		select {
		case s.waiterCh <- cmd:
			return nil
		default:
		}
	}
	s.queue = append(s.queue, cmd)
	return nil
}

func (h *AgentHub) ReportEvent(ev AgentEvent) bool {
	h.mu.Lock()
	w := h.watches[ev.CommandID]
	if w == nil {
		h.mu.Unlock()
		return false
	}
	canceled := w.canceled
	cb := w.onEvent
	if ev.Done {
		delete(h.watches, ev.CommandID)
	}
	h.mu.Unlock()

	if cb != nil {
		cb(ev)
	}
	return canceled
}

func (h *AgentHub) CancelCommand(commandID string) {
	h.mu.Lock()
	if w, ok := h.watches[commandID]; ok {
		w.canceled = true
	}
	h.mu.Unlock()
}
