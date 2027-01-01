package engine

import "testing"

// Task 138 — the turn-complete side channel: a commit turn (events
// and a §5.5 arrival block) marks its sink during the drain and
// fires TurnDone after the commit's last enqueue; an inline turn
// (look) does neither. The item order on C() stays exactly as the
// movement/glass pins already assert — this pins the signal beside
// it.
func TestTurnDoneFiresAfterCommitDelivery(t *testing.T) {
	e := newTestEngine(46)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// A movement turn: two events then the block (order pinned by
	// TestRoomBlockOnNonExchangeArrival) — and, after that delivery,
	// the mark cleared and the signal fired.
	runLine(t, e, sink, "go north")
	if items := collect(sink); len(items) != 3 {
		t.Fatalf("items = %+v, want room.left, room.entered, block", items)
	}
	if sink.CommitPending() {
		t.Fatal("commit mark still standing after Step")
	}
	select {
	case <-sink.TurnDone():
	default:
		t.Fatal("no turn-complete signal after a commit turn")
	}

	// An inline turn: response lines only — never marked, never
	// signalled (the previous signal was consumed above, so the
	// buffer is empty again).
	runLine(t, e, sink, "look")
	if items := collect(sink); len(items) == 0 {
		t.Fatal("look produced no items")
	}
	select {
	case <-sink.TurnDone():
		t.Fatal("turn-complete signal on an inline turn")
	default:
	}
}
