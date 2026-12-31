package engine

import (
	"slices"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
)

// TestKnownRoomsRuntimeOnly pins browser-hud GAP 2 / GATE 3: the
// known set is per character, initialised to the placement room on
// Connect, grown on first entry into an unvisited room, unchanged by
// a known-room re-entry, surviving a disconnect within the process —
// and runtime-only: a fresh engine over the same state (a restart)
// carries none of it.
func TestKnownRoomsRuntimeOnly(t *testing.T) {
	e := newTestEngine(1)

	// Nothing before Connect: the set starts at the placement room.
	if got := e.KnownRooms("ch_aaa"); len(got) != 0 {
		t.Fatalf("pre-connect known rooms = %v, want none", got)
	}
	room, _, ok := e.Connect("ch_aaa")
	if !ok || room != "exchange" {
		t.Fatalf("Connect = %q,%v; want exchange,true", room, ok)
	}
	if got, want := e.KnownRooms("ch_aaa"), []string{"exchange"}; !slices.Equal(got, want) {
		t.Errorf("known rooms after connect = %v, want %v", got, want)
	}

	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// First entry into an unvisited room grows the set.
	runLine(t, e, sink, "go north") // exchange → gate
	if got, want := e.KnownRooms("ch_aaa"), []string{"exchange", "gate"}; !slices.Equal(got, want) {
		t.Errorf("known rooms after move = %v, want %v", got, want)
	}

	// Re-entry into a known room does not grow it (set semantics).
	runLine(t, e, sink, "go south") // gate → exchange
	if got, want := e.KnownRooms("ch_aaa"), []string{"exchange", "gate"}; !slices.Equal(got, want) {
		t.Errorf("known rooms after re-entry = %v, want %v", got, want)
	}

	// Survives a disconnect — reconnect/attach within the same
	// process rebuilds the map from this runtime set.
	e.Disconnect("ch_aaa")
	if got, want := e.KnownRooms("ch_aaa"), []string{"exchange", "gate"}; !slices.Equal(got, want) {
		t.Errorf("known rooms after disconnect = %v, want %v", got, want)
	}

	// Restart wipe (GATE 3): a fresh engine over the same state has
	// no trace — runtime-only, nothing was persisted anywhere.
	restarted := New(e.st, testWorld(), event.New(), nil, 2)
	if got := restarted.KnownRooms("ch_aaa"); len(got) != 0 {
		t.Errorf("known rooms after restart = %v, want none", got)
	}
}
