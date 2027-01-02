package release

import (
	"sync"

	"github.com/hstarorg/lane/internal/db"
)

type StreamEvent struct {
	Type         string           `json:"type"` // "step" | "log" | "done"
	ReleaseID    int64            `json:"release_id"`
	Status       db.ReleaseStatus `json:"status,omitempty"`
	StepOrder    int64            `json:"step_order,omitempty"`
	StepKey      string           `json:"step_key,omitempty"`
	StepStatus   db.StepStatus    `json:"step_status,omitempty"`
	LogLine      string           `json:"log_line,omitempty"`
	ErrorMessage string           `json:"error_message,omitempty"`
}

type subscriber struct {
	sessionID int64
	ch        chan StreamEvent
	closed    bool
}

// LiveLogStream broadcasts in-flight release step transitions and log lines over SSE,
// and terminates subscriptions immediately when their session is kicked.
type LiveLogStream struct {
	mu   sync.Mutex
	subs map[int64]map[*subscriber]struct{}
}

func NewLiveLogStream() *LiveLogStream {
	return &LiveLogStream{
		subs: make(map[int64]map[*subscriber]struct{}),
	}
}

func (s *LiveLogStream) Subscribe(releaseID, sessionID int64) (<-chan StreamEvent, func()) {
	sub := &subscriber{
		sessionID: sessionID,
		ch:        make(chan StreamEvent, 64),
	}
	s.mu.Lock()
	if s.subs[releaseID] == nil {
		s.subs[releaseID] = make(map[*subscriber]struct{})
	}
	s.subs[releaseID][sub] = struct{}{}
	s.mu.Unlock()

	cancel := func() {
		s.mu.Lock()
		if group, ok := s.subs[releaseID]; ok {
			delete(group, sub)
			if len(group) == 0 {
				delete(s.subs, releaseID)
			}
		}
		if !sub.closed {
			sub.closed = true
			close(sub.ch)
		}
		s.mu.Unlock()
	}
	return sub.ch, cancel
}

func (s *LiveLogStream) Publish(releaseID int64, ev StreamEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs[releaseID] {
		if sub.closed {
			continue
		}
		// Reserve the last slot for the terminal event even during a log burst.
		if ev.Type != "done" && len(sub.ch) >= cap(sub.ch)-1 {
			continue
		}
		select {
		case sub.ch <- ev:
		default:
		}
	}
}

func (s *LiveLogStream) CloseRelease(releaseID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs[releaseID] {
		if !sub.closed {
			sub.closed = true
			close(sub.ch)
		}
	}
	delete(s.subs, releaseID)
}

func (s *LiveLogStream) KickSession(sessionID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for releaseID, group := range s.subs {
		for sub := range group {
			if sub.sessionID == sessionID {
				delete(group, sub)
				if !sub.closed {
					sub.closed = true
					close(sub.ch)
				}
			}
		}
		if len(group) == 0 {
			delete(s.subs, releaseID)
		}
	}
}
