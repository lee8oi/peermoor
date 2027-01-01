package engine

// §3.2 `get all` sweep + §3.3 same-itemtype collapse (live-test
// 2026-12-30, task 096): the bare floor sweep and the ground-supply
// form with the ATOMIC stack-cap pre-check and one quest re-check
// after the batch; the owner's same-itemtype dead-end retired for
// single-item get (first copy, then the next); cross-itemtype ties,
// the container form, and inspect's distinct-itemtype refusal
// unchanged. Counts ride the pins (43 verbs / 30 event types).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// addCoin appends a second non-stackable itemtype (a bronze coin) to
// the test world for distinct-itemtype fixtures.
func addCoin(e *Engine) {
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "bronze-coin", Name: "a bronze coin", Description: "d", Value: 2})
}

// addJumper appends the owner's live-test itemtype (a jumper) for the
// two-identical-records fixture.
func addJumper(e *Engine) {
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "jumper", Name: "a jumper", Description: "d", Value: 3})
}

// Bare `get all` sweeps every ground record of the room in ground pool
// order — one item.acquired (cause picked_up) per record moved, no
// quantity field on the event (§2.4 shape unchanged) — and records in
// other rooms are left alone.
func TestGetAllBareSweep(t *testing.T) {
	e := newTestEngine(140)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	addCoin(e)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_a", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_b", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_c", Itemtype: "bronze-coin", Room: "exchange"},
	)

	runLine(t, e, sink, "get all")
	got := collect(sink)
	if len(got) != 3 {
		t.Fatalf("sweep items = %d (%+v), want 3 events", len(got), got)
	}
	wantOrder := []string{"i_a", "i_b", "i_c"}
	for i, it := range got {
		if it.Event == nil {
			t.Fatalf("item %d = %+v, want an event", i, it)
		}
		ev := *it.Event
		if ev.Type != event.TypeItemAcquired || ev.Data["cause"] != "picked_up" {
			t.Errorf("event %d = %+v, want item.acquired picked_up", i, ev)
		}
		if len(ev.Data) != 2 {
			t.Errorf("event %d data = %+v, want exactly {itemtype, cause} (no quantity)", i, ev.Data)
		}
		if ev.Subject.ID != wantOrder[i] {
			t.Errorf("event %d subject = %q, want %q (ground pool order)",
				i, ev.Subject.ID, wantOrder[i])
		}
	}
	for _, id := range wantOrder {
		it := e.itemByID(id)
		if it == nil || it.Holder != "ch_aaa" || it.Room != "" {
			t.Errorf("record %s = %+v, want held by ch_aaa", id, it)
		}
	}
	// The fixture's record in another room is not swept.
	if g := e.itemByID("i_1"); g == nil || g.Room != "cut" {
		t.Errorf("i_1 = %+v, want left in cut (other room)", g)
	}
}

// `get all <item>` takes that itemtype's whole ground supply — other
// itemtypes on the floor stay put.
func TestGetAllSupplyForm(t *testing.T) {
	e := newTestEngine(141)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	addCoin(e)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_a", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_b", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_c", Itemtype: "bronze-coin", Room: "exchange"},
	)

	runLine(t, e, sink, "get all brass")
	got := collect(sink)
	if len(got) != 2 {
		t.Fatalf("supply sweep items = %d (%+v), want 2 brass events", len(got), got)
	}
	for i, it := range got {
		ev := it.Event
		if ev == nil || ev.Type != event.TypeItemAcquired ||
			ev.Data["itemtype"] != "brass-token" || ev.Data["cause"] != "picked_up" {
			t.Errorf("item %d = %+v, want brass item.acquired picked_up", i, it)
		}
	}
	for _, id := range []string{"i_a", "i_b"} {
		if it := e.itemByID(id); it == nil || it.Holder != "ch_aaa" {
			t.Errorf("record %s = %+v, want held", id, it)
		}
	}
	if c := e.itemByID("i_c"); c == nil || c.Room != "exchange" {
		t.Errorf("i_c = %+v, want left on the ground", c)
	}
}

// Empty ground: the bare sweep refuses the existing no-target text,
// no event, no seq.
func TestGetAllEmptyGroundRefusal(t *testing.T) {
	e := newTestEngine(142) // alice's exchange ground starts empty
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "get all")
	if got := <-sink.C(); got.Refusal != verbs.RefusalNoItem || got.Event != nil {
		t.Errorf("empty sweep = %+v, want %q, no event", got, verbs.RefusalNoItem)
	}
	if e.log.NextSeq() != 1 {
		t.Errorf("next_seq = %d, want 1 (refusal emits nothing)", e.log.NextSeq())
	}
}

// ATOMIC stack-cap pre-check: any merge that would exceed the §4.2
// cap of 100 refuses the whole sweep before anything moves — held
// stack and both floor records untouched, nothing emitted. The bare
// sweep and the supply form share the pre-check.
func TestGetAllAtomicCapRefusal(t *testing.T) {
	e, sink := stackFixture(t, 143)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 60},
		store.Item{ID: "i_g1", Itemtype: "brass-token", Room: "exchange", Qty: 30},
		store.Item{ID: "i_g2", Itemtype: "brass-token", Room: "exchange", Qty: 30},
	)

	runLine(t, e, sink, "get all")
	if got := <-sink.C(); got.Refusal != refusalStackCap || got.Event != nil {
		t.Fatalf("cap sweep = %+v, want %q, nothing moved", got, refusalStackCap)
	}
	if h := heldStack(e); h == nil || h.Qty != 60 {
		t.Errorf("held stack = %+v, want qty 60 untouched", h)
	}
	for _, id := range []string{"i_g1", "i_g2"} {
		g := e.itemByID(id)
		if g == nil || g.Room != "exchange" || g.Holder != "" {
			t.Errorf("ground record %s = %+v, want kept on the ground", id, g)
		}
	}
	if e.log.NextSeq() != 1 {
		t.Errorf("next_seq = %d, want 1 (refusal emits nothing)", e.log.NextSeq())
	}

	// Supply form shares the same pre-check.
	runLine(t, e, sink, "get all brass")
	if got := <-sink.C(); got.Refusal != refusalStackCap || got.Event != nil {
		t.Errorf("cap supply sweep = %+v, want %q", got, refusalStackCap)
	}
}

// Distinct ground itemtypes under one phrase: the sweep refuses the
// §3.3 ambiguity (one representative per itemtype), nothing moves.
func TestGetAllDistinctItemtypeAmbiguity(t *testing.T) {
	e := newTestEngine(144)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	addCoin(e)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_a", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_c", Itemtype: "bronze-coin", Room: "exchange"},
	)

	runLine(t, e, sink, "get all a")
	if got := <-sink.C(); got.Refusal != "Which one: a brass token, a bronze coin?" ||
		got.Event != nil {
		t.Errorf("distinct supply = %+v, want the Which one refusal", got)
	}
	if it := e.itemByID("i_a"); it == nil || it.Room != "exchange" {
		t.Errorf("i_a = %+v, want left on the ground", it)
	}
}

// Stackable positive path: each floor record merges into the held
// stack exactly as a single get would — one item.acquired per record
// moved (subject = the held stack), ground records consumed.
func TestGetAllStackableMergesIntoHeld(t *testing.T) {
	e, sink := stackFixture(t, 145)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 5},
		store.Item{ID: "i_g1", Itemtype: "brass-token", Room: "exchange", Qty: 3},
		store.Item{ID: "i_g2", Itemtype: "brass-token", Room: "exchange", Qty: 4},
	)

	runLine(t, e, sink, "get all brass")
	got := collect(sink)
	if len(got) != 2 {
		t.Fatalf("merge sweep items = %d (%+v), want 2 acquired events", len(got), got)
	}
	for i, it := range got {
		ev := it.Event
		if ev == nil || ev.Type != event.TypeItemAcquired ||
			ev.Data["cause"] != "picked_up" || ev.Subject.ID != "i_hold" {
			t.Errorf("item %d = %+v, want item.acquired of the held stack", i, it)
		}
	}
	if h := heldStack(e); h == nil || h.Qty != 12 {
		t.Errorf("held stack = %+v, want qty 12 (5+3+4)", h)
	}
	for _, id := range []string{"i_g1", "i_g2"} {
		if e.itemByID(id) != nil {
			t.Errorf("ground record %s still present after merge", id)
		}
	}
}

// The owner's live-test dead-end retired: two identical ground
// jumpers — the first `get a jumper` takes the first record in pool
// order, the second command takes the next copy. No
// `Which one: a jumper, a jumper?`.
func TestGetSameItemtypeTakesFirstThenNext(t *testing.T) {
	e := newTestEngine(146)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	addJumper(e)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_j1", Itemtype: "jumper", Room: "exchange"},
		store.Item{ID: "i_j2", Itemtype: "jumper", Room: "exchange"},
	)

	runLine(t, e, sink, "get a jumper")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemAcquired || ev.Subject.ID != "i_j1" {
		t.Fatalf("first get = %+v, want item.acquired of i_j1 (first in pool order)", ev)
	}

	runLine(t, e, sink, "get a jumper")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeItemAcquired || ev.Subject.ID != "i_j2" {
		t.Fatalf("second get = %+v, want item.acquired of i_j2 (the next copy)", ev)
	}

	// Non-stackable copies: two separate pack records.
	held := 0
	for _, it := range e.st.Items {
		if it.Holder == "ch_aaa" && it.Itemtype == "jumper" {
			held++
		}
	}
	if held != 2 {
		t.Errorf("held jumpers = %d, want 2 separate records", held)
	}
}

// A real cross-itemtype tie still refuses — one representative per
// itemtype, nothing moved.
func TestGetCrossItemtypeTieStillRefuses(t *testing.T) {
	e := newTestEngine(147)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	addJumper(e)
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "belt", Name: "a belt", Description: "d", Value: 1})
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_j1", Itemtype: "jumper", Room: "exchange"},
		store.Item{ID: "i_j2", Itemtype: "jumper", Room: "exchange"},
		store.Item{ID: "i_belt", Itemtype: "belt", Room: "exchange"},
	)

	runLine(t, e, sink, "get a")
	if got := <-sink.C(); got.Refusal != "Which one: a jumper, a belt?" || got.Event != nil {
		t.Errorf("cross-itemtype tie = %+v, want the Which one refusal (one rep each)", got)
	}
	if it := e.itemByID("i_j1"); it == nil || it.Room != "exchange" {
		t.Errorf("i_j1 = %+v, want left on the ground", it)
	}
}

// Q2b: the quest re-check runs ONCE after the batch — the quest
// completes between the two acquired events and the transition, not
// after each record (a per-record fire would emit completed as the
// second item).
func TestGetAllQuestFireOnceAfterBatch(t *testing.T) {
	q := content.Quest{
		ID: "q-sweep", Name: "Sweep Fetch", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepAcquire, Target: "brass-token", Count: countPtr(1)}},
	}
	e, sink := questFixture(t, 148, commissionDialogue(), q)
	seedAccepted(e.st.Characters["ch_aaa"], "q-sweep")
	groundBrass(e, "i_g1")
	groundBrass(e, "i_g2")

	runLine(t, e, sink, "get all")
	got := collect(sink)
	if len(got) != 3 {
		t.Fatalf("sweep items = %d (%+v), want 2 acquired + 1 quest event", len(got), got)
	}
	for i := 0; i < 2; i++ {
		ev := got[i].Event
		if ev == nil || ev.Type != event.TypeItemAcquired {
			t.Errorf("item %d = %+v, want item.acquired", i, got[i])
		}
	}
	if ev := got[2].Event; ev == nil || ev.Type != event.TypeQuestCompleted {
		t.Errorf("item 3 = %+v, want quest.completed after the batch", got[2])
	}
	if qs := e.st.Characters["ch_aaa"].Quests["q-sweep"]; qs == nil ||
		qs.Status != store.QuestCompleted {
		t.Errorf("quest = %+v, want completed", qs)
	}
}

// The container form is untouched: a literal `all` inside
// `get … from <container>` resolves as a phrase (the existing
// container-miss refusal), nothing moves — a container sweep is out
// of scope (the owner's intent was the floor).
func TestGetAllContainerFormUntouched(t *testing.T) {
	e := newTestEngine(149)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "satchel", Name: "a satchel", Description: "d", Value: 5,
			Behaviour: "container", Capacity: 4},
		content.Itemtype{ID: "bread", Name: "a bread", Description: "d", Value: 1},
	)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_sat", Itemtype: "satchel", Holder: "ch_aaa"},
		store.Item{ID: "i_br", Itemtype: "bread", Holder: "i_sat"},
	)

	runLine(t, e, sink, "get all from satchel")
	if got := <-sink.C(); got.Refusal != "You don't see that in the satchel." ||
		got.Event != nil {
		t.Fatalf("container all = %+v, want the container miss refusal", got)
	}
	if b := e.itemByID("i_br"); b == nil || b.Holder != "i_sat" {
		t.Errorf("bread = %+v, want left inside the satchel", b)
	}
}

// §3.3 collapse on inspect's handler-side pools: two identical
// carried (or ground) copies resolve to the first instead of the
// `Which one: a …, a …?` dead-end; distinct itemtypes in the same
// pool still refuse with one representative per itemtype.
func TestInspectSameItemtypeCollapse(t *testing.T) {
	// Carried pair → first copy's itemtype resolves.
	e := newTestEngine(150)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_h1", Itemtype: "brass-token", Holder: "ch_aaa"},
		store.Item{ID: "i_h2", Itemtype: "brass-token", Holder: "ch_aaa"},
	)
	wantInspectLines(t, e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"}), brassTokenLines)

	// Ground pair collapses identically (carried pool empty).
	e2 := newTestEngine(151)
	e2.st.Items = append(e2.st.Items,
		store.Item{ID: "i_g1", Itemtype: "brass-token", Room: "exchange"},
		store.Item{ID: "i_g2", Itemtype: "brass-token", Room: "exchange"},
	)
	wantInspectLines(t, e2.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"}), brassTokenLines)

	// Distinct itemtypes in the same pool still refuse, one rep each.
	e3 := newTestEngine(152)
	e3.world.Itemtypes = append(e3.world.Itemtypes, content.Itemtype{
		ID: "brass-tag", Name: "a brass tag", Description: "d2", Value: 8,
	})
	e3.st.Items = append(e3.st.Items,
		store.Item{ID: "i_h1", Itemtype: "brass-token", Holder: "ch_aaa"},
		store.Item{ID: "i_h2", Itemtype: "brass-tag", Holder: "ch_aaa"},
	)
	out := e3.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	if out.Refusal != "Which one: a brass token, a brass tag?" {
		t.Errorf("inspect distinct = %+v, want the Which one refusal", out)
	}
}
