package engine

import (
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
)

// waitForSessionEvent reads from sink until an event of type ty
// arrives (the queued intent's commit pushes it within a tick or
// two); any other item is skipped, a closed sink or a 2 s wait fails
// the test.
func waitForSessionEvent(t *testing.T, sink *Sink, ty string) event.Event {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case it, ok := <-sink.C():
			if !ok {
				t.Fatalf("sink closed while waiting for %s", ty)
			}
			if it.Event != nil && it.Event.Type == ty {
				return *it.Event
			}
		case <-deadline:
			t.Fatalf("no %s delivered within 2s", ty)
		}
	}
}

// assertQuiet fails if the sink produces anything within a short
// window — several 1 ms ticks, enough for a wrong-room delivery to
// arrive.
func assertQuiet(t *testing.T, sink *Sink) {
	t.Helper()
	select {
	case it := <-sink.C():
		t.Fatalf("unexpected sink item: %+v", it)
	case <-time.After(150 * time.Millisecond):
	}
}

// TestSessionEventsReachTheRoom pins §4.14.3 end to end through the
// queued intent and the tick commit: a room-mate receives the event
// and renders "<name> appears." / "<name> leaves.", the actor's own
// view renders nothing (§5.6's "—"), and a character in another room
// gets neither event. The delivery itself proves the emit rides the
// commit — push only runs there.
func TestSessionEventsReachTheRoom(t *testing.T) {
	e := newTestEngine(11)
	e.tickEvery = time.Millisecond
	// A third character in another room for the negative direction.
	e.st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "gate",
		HP: 30, MaxHP: 30, Level: 1,
	}

	alice := NewSink(16) // the connecting actor
	mate := NewSink(16)  // ch_vic — same room (exchange)
	gate := NewSink(16)  // ch_bob — the other room
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", mate)
	e.Subscribe("ch_bob", gate)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(mate)
		e.Unsubscribe(gate)
		alice.Close()
		mate.Close()
		gate.Close()
	}()

	go e.Run()
	defer func() { _ = e.Shutdown(2 * time.Second) }()
	deadline := time.Now().Add(2 * time.Second)
	for !e.started.Load() {
		if time.Now().After(deadline) {
			t.Fatal("Run never started")
		}
		time.Sleep(time.Millisecond)
	}

	// Connect (queued → stamped in a tick commit → pushed).
	if room, _, ok := e.Connect("ch_aaa"); !ok || room != "exchange" {
		t.Fatalf("Connect = %q,%v, want exchange,true", room, ok)
	}

	view := RenderView(e.Published())
	connEv := waitForSessionEvent(t, mate, event.TypeSessionConnected)
	if connEv.Actor.ID != "ch_aaa" || connEv.Actor.Name != "alice" || connEv.Room != "exchange" {
		t.Errorf("session.connected = %+v, want alice in exchange", connEv)
	}
	if got := render.Lines(connEv, render.Observer{ID: "ch_vic", Name: "victim"}, view); len(got) != 1 || got[0] != "alice appears." {
		t.Errorf("room-mate lines = %q, want [alice appears.]", got)
	}
	// The actor receives it too (room audience, self view) but the
	// renderer's actor view is "—" (§5.6).
	selfConn := waitForSessionEvent(t, alice, event.TypeSessionConnected)
	if got := render.Lines(selfConn, render.Observer{ID: "ch_aaa", Name: "alice"}, view); len(got) != 0 {
		t.Errorf("actor lines on connect = %q, want none (§5.6)", got)
	}
	// Another room gets nothing.
	assertQuiet(t, gate)

	// Disconnect: room where they stood, same rendering rules.
	e.Disconnect("ch_aaa")
	discEv := waitForSessionEvent(t, mate, event.TypeSessionDisconnected)
	if discEv.Actor.ID != "ch_aaa" || discEv.Room != "exchange" {
		t.Errorf("session.disconnected = %+v, want alice from exchange", discEv)
	}
	if got := render.Lines(discEv, render.Observer{ID: "ch_vic", Name: "victim"}, view); len(got) != 1 || got[0] != "alice leaves." {
		t.Errorf("room-mate lines = %q, want [alice leaves.]", got)
	}
	selfDisc := waitForSessionEvent(t, alice, event.TypeSessionDisconnected)
	if got := render.Lines(selfDisc, render.Observer{ID: "ch_aaa", Name: "alice"}, view); len(got) != 0 {
		t.Errorf("actor lines on disconnect = %q, want none (§5.6)", got)
	}
	assertQuiet(t, gate)
}

// TestSessionEventAudienceDirections pins the §2.3 Sees filter for
// the corrected session.connected entry (§4.14.3: audience room):
// a room-mate sees it, the actor's observer sees it (self view — the
// renderer then gives "—"), a room away does not.
func TestSessionEventAudienceDirections(t *testing.T) {
	ev := event.Event{
		Type:  event.TypeSessionConnected,
		Actor: event.Ref{Kind: event.KindCharacter, ID: "ch_aaa", Name: "alice"},
		Room:  "exchange",
	}
	mate := event.Observer{ID: "ch_vic", Room: "exchange"}
	self := event.Observer{ID: "ch_aaa", Room: "exchange"}
	away := event.Observer{ID: "ch_bob", Room: "gate"}

	if !event.Sees(ev, mate) {
		t.Error("room-mate must see session.connected")
	}
	if !event.Sees(ev, self) {
		t.Error("the actor's observer must see it (self view; renders \"—\")")
	}
	if event.Sees(ev, away) {
		t.Error("another room must not see session.connected")
	}

	ev.Type = event.TypeSessionDisconnected
	if !event.Sees(ev, mate) || !event.Sees(ev, self) || event.Sees(ev, away) {
		t.Error("session.disconnected must follow the same room directions")
	}
}
