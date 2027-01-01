package engine

import (
	"sync"

	"github.com/lee8oi/peermoor/internal/event"
)

// Item is one thing pushed to a session's Sink (§4.8): an event for
// the transport to render with its observer view, a refusal line
// (actor only, no seq — §4.6), read-side response lines — a look
// block, status line, help listing — for the actor only, also with no
// seq (rendered by the handler via internal/render, never events) —
// or the silent state-wake (StateOnly). Exactly one form is set.
type Item struct {
	Event   *event.Event
	Refusal string
	Lines   []string
	// StateOnly is the silent §6.2 state-wake (task 142): no event,
	// no refusal, no lines — nothing is written for it by either
	// transport. It exists so a transport rechecks the observer's
	// state frame after an HP-only change (passive regen emits no
	// event to ride); it must never consume an input's prompt.
	StateOnly bool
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

	// Turn-complete side channel (the prompt/afterPush race): a turn
	// whose delivery spans the commit — inline Lines at drain, then
	// events and the §5.5 arrival block at the commit — marks the
	// sink before its first enqueue and fires TurnDone after the
	// commit's last one, so a text transport never prompts between
	// the echo and the block. turnDone is buffered(1) and never
	// closed — closing would spin the transport's select; Closed()
	// and C() remain the end-of-session signals and turnDone is
	// abandoned with the sink.
	turnDone      chan struct{}
	commitPending bool
}

// NewSink returns a Sink with room for buf items.
func NewSink(buf int) *Sink {
	if buf < 1 {
		buf = 1
	}
	return &Sink{
		ch:       make(chan Item, buf),
		closed:   make(chan struct{}),
		turnDone: make(chan struct{}, 1),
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

// MarkCommitPending records that this turn's wire delivery is not
// complete: events and/or a §5.5 arrival block will be enqueued at
// the coming commit, after the drain's inline items. Engine-side —
// call it BEFORE enqueueing the turn's first item, so a transport
// that has seen an item is guaranteed to see the mark too (channel
// order carries the visibility).
func (s *Sink) MarkCommitPending() {
	s.mu.Lock()
	s.commitPending = true
	s.mu.Unlock()
}

// CommitPending reports whether a marked turn's commit delivery has
// not landed yet. Transport-side: while true the prompt must wait
// for TurnDone instead of prompting on an empty drain.
func (s *Sink) CommitPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commitPending
}

// TurnDone is the turn-complete signal: it fires once the commit
// that marked this sink has enqueued every remaining item (events
// first, the §5.5 block last) — the channel now holds the full
// delivery, so drain it before prompting. Transport-side receive.
func (s *Sink) TurnDone() <-chan struct{} { return s.turnDone }

// FireTurnDone clears the mark and signals TurnDone — engine-side,
// called after the commit's last enqueue (and on the no-commit path
// that drops a stash, so a mark can never strand the transport).
// The flag clear and the signal happen under the mutex: any reader
// that observes commitPending == false is guaranteed the signal is
// already in the buffer. A signal left unconsumed (buffered 1) is
// fine — the receiver re-checks the mark after every wake, and the
// transport drops stale signals when it takes a new input line.
func (s *Sink) FireTurnDone() {
	s.mu.Lock()
	if !s.commitPending {
		s.mu.Unlock()
		return
	}
	s.commitPending = false
	select {
	case s.turnDone <- struct{}{}:
	default: // an unconsumed signal already waits — one wake is enough
	}
	s.mu.Unlock()
}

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
