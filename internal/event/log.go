package event

import (
	"sync"
	"time"
)

// DefaultCap is the in-memory ring's capacity (§4.10 F7): the log
// keeps the newest DefaultCap events and drops the oldest. The
// durable journal of §4.1 (events.jsonl) is a separate, bounded
// file; this cap only bounds what the in-memory Since/View scan ever
// walks.
const DefaultCap = 1000

// Log is the in-memory, append-only event log (§2.1): events are
// facts — appended once, never edited, never removed from the middle.
// Append assigns a strictly increasing seq in emission order; seqs
// are never reused, including across ring drops (a dropped seq stays
// dropped — gaps are legal, §4.1).
//
// seq persistence (§4.1): next_seq in state.json is the seq the next
// event gets; the log continues across restarts (never restarts at 1
// unless the world is reset), 0 is never used as a seq, and gaps are
// legal — never renumber.
type Log struct {
	mu     sync.Mutex
	events []Event // the retained window: at most DefaultCap, oldest first
	next   uint64  // next seq to assign; starts at 1
}

// New returns an empty log whose first appended event gets seq 1 —
// the fresh-world case (state.json next_seq = 0).
func New() *Log {
	return NewWithNext(1)
}

// NewWithNext returns an empty log whose first appended event gets
// seq next (§4.1): pass state.json's next_seq to continue across a
// restart. next < 1 clamps to 1 — 0 is never a seq.
func NewWithNext(next uint64) *Log {
	if next < 1 {
		next = 1
	}
	return &Log{next: next}
}

// NextSeq reports the seq the next Append will assign — what the
// engine persists as next_seq (§4.1).
func (l *Log) NextSeq() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.next
}

// Append assigns the next seq to ev and appends it; any Seq already on
// ev is overwritten. A zero At is stamped with the current UTC time.
// It returns the stored event. Past DefaultCap the oldest event is
// dropped (§4.10 F7): next has already advanced past it, so the
// dropped seq is never reused.
func (l *Log) Append(ev Event) Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	ev.Seq = l.next
	l.next++
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	l.events = append(l.events, ev)
	if len(l.events) > DefaultCap {
		l.events = l.events[1:] // drop the oldest; the window stays ordered
	}
	return ev
}

// Len returns how many events the log holds.
func (l *Log) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.events)
}

// Events returns a copy of every event in seq order.
func (l *Log) Events() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Event, len(l.events))
	copy(out, l.events)
	return out
}

// Since returns the events with seq greater than after, in seq order —
// catch-up for a subscriber that has already seen up to after. The
// scan walks only the retained ring window (≤ DefaultCap), never the
// dropped history; an after cursor older than the ring simply sees a
// gap (§4.1: gaps are legal, never renumbered).
func (l *Log) Since(after uint64) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	for _, ev := range l.events {
		if ev.Seq > after {
			out = append(out, ev)
		}
	}
	return out
}

// Observer is a read-side viewer: a session bound to a character id
// and currently standing in a room. The zero Observer (no character,
// no room) is a bare attached session. Channels (D10b) is the
// subscriber's channel membership — channel id → title, engine-filled
// from Character.channels; a nil map means the viewer belongs to no
// channel, so the `channel` audience delivers nothing to it.
type Observer struct {
	ID       string            // character instance id; "" if none
	Room     string            // room the observer is currently in
	Channels map[string]string // D10b: channel id → membership title
}

// Sees applies the §2.3 audience rule for ev's type to obs. Audience
// comes from the fixed per-type table, never from the event, and the
// answer does not depend on how obs is implemented — only on ids and
// rooms (and, for `channel`, the observer's channel set). Unknown
// types are outside the contract and are not delivered.
//
//   - world: every attached session sees it;
//   - actor: only the session of the event's recipient — the actor
//     when set, otherwise the subject (character.xp_gained has no
//     actor; its subject is the character who gained the xp);
//   - subject (D9a): only the subject's session — never the actor's
//     and never the room's (page.sent, mail.sent);
//   - channel (D10b): only a session whose character is subscribed
//     to data `channel` (channel.spoken) — membership, not room; the
//     actor is included exactly when subscribed (they must be, to
//     speak), and a non-subscriber never sees it;
//   - room: every session currently in ev.Room, and always the actor
//     (who gets the self view, whatever room they are in).
func Sees(ev Event, obs Observer) bool {
	a, ok := AudienceOf(ev.Type)
	if !ok {
		return false
	}
	switch a {
	case AudienceWorld:
		return true
	case AudienceActor:
		id := ev.Actor.ID
		if id == "" {
			id = ev.Subject.ID
		}
		return obs.ID != "" && obs.ID == id
	case AudienceSubject:
		return obs.ID != "" && obs.ID == ev.Subject.ID
	case AudienceChannel:
		if obs.ID == "" {
			return false
		}
		ch, _ := ev.Data["channel"].(string)
		if ch == "" {
			return false
		}
		_, member := obs.Channels[ch]
		return member
	case AudienceRoom:
		if obs.ID != "" && obs.ID == ev.Actor.ID {
			return true // self view for the actor
		}
		return ev.Room != "" && obs.Room == ev.Room
	}
	return false
}

// View is the read-side subscribe helper: the events since after that
// obs should receive, in seq order. It filters over a copy and never
// mutates stored events.
func (l *Log) View(obs Observer, after uint64) []Event {
	var out []Event
	for _, ev := range l.Since(after) {
		if Sees(ev, obs) {
			out = append(out, ev)
		}
	}
	return out
}
