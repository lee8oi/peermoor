package engine

import (
	"sync"

	"github.com/lee8oi/peermoor/internal/event"
)

// Item is one thing pushed to a session's Sink (§4.8): an event for
// the transport to render with its observer view, a refusal line
// (actor only, no seq — §4.6), or read-side response lines — a look
// block, status line, help listing — for the actor only, also with no
// seq (rendered by the handler via internal/render, never events).
// Exactly one of the three is set.
type Item struct {
	Event   *event.Event
	Refusal string
	Lines   []string
}

// Sink is the per-session FIFO out-channel (§4.5, §4.8). One Sink
// serves both transports. Enqueue never blocks the tick: a full
// buffer closes the sink instead (one signal — Closed — which the
// transport's reader loop uses to end the session).
type Sink struct {
	mu     sync.Mutex
	ch     chan Item
	closed chan struct{}
	once   sync.Once
}

// NewSink returns a Sink with room for buf items.
func NewSink(buf int) *Sink {
	if buf < 1 {
		buf = 1
	}
	return &Sink{
		ch:     make(chan Item, buf),
		closed: make(chan struct{}),
	}
}

// Enqueue offers it to the sink without blocking. It returns false if
// the sink was already closed or this offer overflowed the buffer —
// in the overflow case the sink is closed (never blocks the tick).
func (s *Sink) Enqueue(it Item) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.closed:
		return false
	default:
	}
	select {
	case s.ch <- it:
		return true
	default:
		s.closeLocked()
		return false
	}
}

// C is the receive side: the transport drains items from it until the
// channel closes.
func (s *Sink) C() <-chan Item { return s.ch }

// Closed is the one-shot signal that the sink is finished — overflow
// or shutdown. The transport's reader loop ends the session on it.
func (s *Sink) Closed() <-chan struct{} { return s.closed }

// Close shuts the sink (idempotent): the channel is closed after any
// buffered items, Closed fires, further Enqueues fail.
func (s *Sink) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (s *Sink) closeLocked() {
	s.once.Do(func() {
		close(s.closed)
		close(s.ch)
	})
}
