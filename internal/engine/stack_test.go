package engine

// D13 brass-stack-flag-qty (2026-12-29): stackable flag, qty field,
// get merge / multi-copy, unit grain, sell all / drop all, use-one-unit,
// cap 100, inventory (xN), qty persistence. Every DONE assertion in
// tasks/pending/087.md gets a test here (counts ride the existing
// 43-verb / 30-event pins).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// stackFixture gives alice a stackable brass-token itemtype (the test
// world's name is "a brass token"; shipped content is "a brass tag" —
// the (xN) format is what §5.7 pins), optional held stack, and a sink.
func stackFixture(t *testing.T, seed uint64) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Itemtypes[0].Stackable = true // brass-token stacks
	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

// heldStack finds alice's first held brass-token record (nil when
// none) — a fixture lookup, deliberately independent of the
// production first-with-room rule: a full stack is still her held
// stack (TestStackCapMergeRefused asserts it stays untouched).
func heldStack(e *Engine) *store.Item {
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == "ch_aaa" && it.Itemtype == "brass-token" {
			return it
		}
	}
	return nil
}

// groundBrass puts a fresh brass-token on the exchange ground.
func groundBrass(e *Engine, id string) {
	e.st.Items = append(e.st.Items, store.Item{ID: id, Itemtype: "brass-token", Room: "exchange"})
}

// DONE: held stack + ground tag → `get brass` merges (qty +1, ground
// record removed, one item.acquired).
func TestStackGetMergesIntoHeldStack(t *testing.T) {
	e, sink := stackFixture(t, 101)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 3},
	)
	groundBrass(e, "i_ground")

	runLine(t, e, sink, "get brass")
	it := heldStack(e)
	if it == nil || it.Qty != 4 {
		t.Fatalf("held stack = %+v, want qty 4", it)
	}
	if e.itemByID("i_ground") != nil {
		t.Errorf("ground record still present after merge")
	}
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemAcquired || ev.Data["cause"] != "picked_up" ||
		ev.Data["itemtype"] != "brass-token" {
		t.Errorf("event = %+v, want item.acquired picked_up", ev)
	}
}

// DONE: held non-stackable copy + ground copy → `get` adds a second
// pack record (multi-copy packs legal; refusalCarrying retired).
func TestStackGetNonStackableAddsSecondRecord(t *testing.T) {
	e, sink := stackFixture(t, 102)
	e.world.Itemtypes[0].Stackable = false // non-stackable brass
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa"},
	)
	groundBrass(e, "i_ground")

	runLine(t, e, sink, "get brass")
	held := 0
	for _, it := range e.st.Items {
		if it.Holder == "ch_aaa" && it.Itemtype == "brass-token" {
			held++
		}
	}
	if held != 2 {
		t.Fatalf("held brass records = %d, want 2 (copies addable)", held)
	}
	if g := e.itemByID("i_ground"); g == nil || g.Holder != "ch_aaa" {
		t.Errorf("i_ground = %+v, want moved to the pack as the second record", g)
	}
	firstEvent(t, sink) // item.acquired
}

// DONE: qty 100 merge refused with §5.6 wording, both copies kept.
func TestStackCapMergeRefused(t *testing.T) {
	e, sink := stackFixture(t, 103)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 100},
	)
	groundBrass(e, "i_ground")

	runLine(t, e, sink, "get brass")
	got := <-sink.C()
	if got.Refusal != "You can't carry any more of those." {
		t.Fatalf("cap refusal = %+v, want §5.6 wording", got)
	}
	it := heldStack(e)
	if it == nil || it.Qty != 100 {
		t.Errorf("held stack = %+v, want qty 100 untouched", it)
	}
	if g := e.itemByID("i_ground"); g == nil || g.Room != "exchange" {
		t.Errorf("ground copy = %+v, want kept on the ground", g)
	}
}

// DONE: inventory shows `a brass tag (xN)` — the §5.7 (xN) format for
// a stack; a singleton renders (x1).
func TestStackInventoryRendersQty(t *testing.T) {
	e, sink := stackFixture(t, 104)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 7},
	)
	runLine(t, e, sink, "inventory")
	if got := <-sink.C(); len(got.Lines) != 1 ||
		got.Lines[0] != "You carry: a brass token (x7)." {
		t.Errorf("inventory = %+v, want (x7)", got)
	}

	// Singleton (qty absent) still renders (x1).
	h := heldStack(e)
	if h == nil {
		t.Fatal("held stack missing")
	}
	h.Qty = 0
	runLine(t, e, sink, "inventory")
	if got := <-sink.C(); len(got.Lines) != 1 ||
		got.Lines[0] != "You carry: a brass token (x1)." {
		t.Errorf("singleton inventory = %+v, want (x1)", got)
	}
}

// §5.7 landmine (D13 parked verify): NON-stackable duplicate records
// list UNAGGREGATED — one (x1) entry each, not a merged (x2).
func TestStackInventoryNonStackableDuplicatesUnaggregated(t *testing.T) {
	e, sink := stackFixture(t, 105)
	e.world.Itemtypes[0].Stackable = false
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_a", Itemtype: "brass-token", Holder: "ch_aaa"},
		store.Item{ID: "i_b", Itemtype: "brass-token", Holder: "ch_aaa"},
	)
	runLine(t, e, sink, "inventory")
	want := "You carry: a brass token (x1), a brass token (x1)."
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != want {
		t.Errorf("inventory = %+v, want unaggregated %q", got, want)
	}
}

// DONE: drop/sell/put single commands move one unit (qty ± 1; qty 1 →
// record removed/moved as today).
func TestStackUnitGrainDropSellPut(t *testing.T) {
	t.Run("drop one unit", func(t *testing.T) {
		e, sink := stackFixture(t, 106)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 5},
		)
		runLine(t, e, sink, "drop brass")
		it := heldStack(e)
		if it == nil || it.Qty != 4 {
			t.Fatalf("held after drop = %+v, want qty 4", it)
		}
		// one ground unit (qty absent = 1)
		ground := 0
		for _, x := range e.st.Items {
			if x.Holder == "" && x.Room == "exchange" && x.Itemtype == "brass-token" {
				ground++
				if x.Qty != 0 {
					t.Errorf("ground unit qty = %d, want absent (1)", x.Qty)
				}
			}
		}
		if ground != 1 {
			t.Errorf("ground brass records = %d, want 1", ground)
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeItemDropped {
			t.Errorf("event = %+v, want item.dropped", ev)
		}
	})

	t.Run("sell one unit", func(t *testing.T) {
		e, sink := stackFixture(t, 107)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 5},
		)
		marks := e.st.Characters["ch_aaa"].Marks // 7
		runLine(t, e, sink, "sell brass")
		it := heldStack(e)
		if it == nil || it.Qty != 4 {
			t.Fatalf("held after sell = %+v, want qty 4", it)
		}
		if got := e.st.Characters["ch_aaa"].Marks; got != marks+5 {
			t.Errorf("marks = %d, want %d (one unit at value 5)", got, marks+5)
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeShopTransaction || ev.Data["quantity"] != 1 ||
			ev.Data["price"] != 5 || ev.Data["direction"] != "sell" {
			t.Errorf("transaction = %+v, want quantity 1 price 5 sell", ev)
		}
	})

	t.Run("put one unit", func(t *testing.T) {
		e, sink := stackFixture(t, 108)
		e.world.Itemtypes = append(e.world.Itemtypes,
			content.Itemtype{ID: "satchel", Name: "a satchel", Description: "d", Value: 5,
				Behaviour: "container", Capacity: 4},
		)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_satchel", Itemtype: "satchel", Holder: "ch_aaa"},
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 5},
		)
		runLine(t, e, sink, "put brass in satchel")
		if got := collect(sink); len(got) != 0 {
			t.Errorf("put success = %+v, want silence", got)
		}
		it := heldStack(e)
		if it == nil || it.Qty != 4 {
			t.Fatalf("held after put = %+v, want qty 4", it)
		}
		inCont := 0
		for _, x := range e.st.Items {
			if x.Holder == "i_satchel" && x.Itemtype == "brass-token" {
				inCont++
				if x.Qty != 0 {
					t.Errorf("container unit qty = %d, want absent (1)", x.Qty)
				}
			}
		}
		if inCont != 1 {
			t.Errorf("container brass records = %d, want 1", inCont)
		}
	})
}

// DONE: `drop all brass` → one ground record qty N (stack) / N
// records (non-stackable).
func TestStackDropAll(t *testing.T) {
	t.Run("stack drops as one record qty N", func(t *testing.T) {
		e, sink := stackFixture(t, 109)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 6},
		)
		runLine(t, e, sink, "drop all brass")
		if heldStack(e) != nil {
			t.Errorf("held stack still present after drop all")
		}
		ground := 0
		for _, x := range e.st.Items {
			if x.Holder == "" && x.Room == "exchange" && x.Itemtype == "brass-token" {
				ground++
				if x.Qty != 6 {
					t.Errorf("ground qty = %d, want 6 (moved as-is)", x.Qty)
				}
			}
		}
		if ground != 1 {
			t.Errorf("ground records = %d, want 1", ground)
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeItemDropped {
			t.Errorf("event = %+v, want item.dropped", ev)
		}
	})

	t.Run("non-stackable drops as N records", func(t *testing.T) {
		e, sink := stackFixture(t, 110)
		e.world.Itemtypes[0].Stackable = false
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_a", Itemtype: "brass-token", Holder: "ch_aaa"},
			store.Item{ID: "i_b", Itemtype: "brass-token", Holder: "ch_aaa"},
			store.Item{ID: "i_c", Itemtype: "brass-token", Holder: "ch_aaa"},
		)
		runLine(t, e, sink, "drop all brass")
		ground := 0
		for _, x := range e.st.Items {
			if x.Holder == "" && x.Room == "exchange" && x.Itemtype == "brass-token" {
				ground++
			}
		}
		if ground != 3 {
			t.Fatalf("ground records = %d, want 3", ground)
		}
		// one item.dropped per record moved
		n := 0
		for _, it := range collect(sink) {
			if it.Event == nil || it.Event.Type != event.TypeItemDropped {
				t.Fatalf("event = %+v, want item.dropped", it.Event)
			}
			n++
		}
		if n != 3 {
			t.Errorf("item.dropped events = %d, want 3", n)
		}
	})

	t.Run("zero held → not-held refusal", func(t *testing.T) {
		e, sink := stackFixture(t, 111)
		groundBrass(e, "i_ground") // ground only
		runLine(t, e, sink, "drop all brass")
		if got := <-sink.C(); got.Refusal != refusalNotCarrying {
			t.Errorf("drop all with nothing held = %+v, want %q", got, refusalNotCarrying)
		}
	})
}

// DONE: `sell all brass` → one transaction quantity = total units
// (stack = full qty; multiple non-stackable records = all of them).
func TestStackSellAll(t *testing.T) {
	t.Run("stack sells full qty in one transaction", func(t *testing.T) {
		e, sink := stackFixture(t, 112)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 4},
		)
		marks := e.st.Characters["ch_aaa"].Marks // 7
		runLine(t, e, sink, "sell all brass")
		if heldStack(e) != nil {
			t.Errorf("held stack still present after sell all")
		}
		if got := e.st.Characters["ch_aaa"].Marks; got != marks+20 {
			t.Errorf("marks = %d, want %d (4 × value 5)", got, marks+20)
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeShopTransaction || ev.Data["quantity"] != 4 ||
			ev.Data["price"] != 20 || ev.Data["direction"] != "sell" {
			t.Errorf("transaction = %+v, want quantity 4 price 20", ev)
		}
		// only one transaction event (quest events may follow)
		if n := len(sink.C()); n != 0 {
			// drain any quest events — none expected here (no quest)
			t.Errorf("extra sink items = %d, want none", n)
		}
	})

	t.Run("non-stackable records sum to one transaction", func(t *testing.T) {
		e, sink := stackFixture(t, 113)
		e.world.Itemtypes[0].Stackable = false
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_a", Itemtype: "brass-token", Holder: "ch_aaa"},
			store.Item{ID: "i_b", Itemtype: "brass-token", Holder: "ch_aaa"},
		)
		marks := e.st.Characters["ch_aaa"].Marks
		runLine(t, e, sink, "sell all brass")
		if got := e.st.Characters["ch_aaa"].Marks; got != marks+10 {
			t.Errorf("marks = %d, want %d (2 × 5)", got, marks+10)
		}
		for _, x := range e.st.Items {
			if x.Holder == "ch_aaa" && x.Itemtype == "brass-token" {
				t.Errorf("held record remains: %+v", x)
			}
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeShopTransaction || ev.Data["quantity"] != 2 ||
			ev.Data["price"] != 10 {
			t.Errorf("transaction = %+v, want quantity 2 price 10", ev)
		}
	})

	t.Run("zero held → not-held refusal", func(t *testing.T) {
		e, sink := stackFixture(t, 114)
		groundBrass(e, "i_ground") // resolvable, but none held
		runLine(t, e, sink, "sell all brass")
		if got := <-sink.C(); got.Refusal != refusalNotCarrying {
			t.Errorf("sell all with nothing held = %+v, want %q", got, refusalNotCarrying)
		}
	})
}

// DONE: `use` on stack qty N → qty N−1, effect once; qty 1 → record
// removed. (D4a one-unit grain inside the D6a use shape.)
func TestStackUseOneUnit(t *testing.T) {
	addStackableConsumable := func(e *Engine) {
		e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
			ID: "ration", Name: "a ration", Description: "d", Value: 2,
			Behaviour: "consumable", Effect: "hunger", Amount: 25,
			Stackable: true,
		})
	}

	t.Run("qty N → N-1, effect once", func(t *testing.T) {
		e, sink := stackFixture(t, 115)
		addStackableConsumable(e)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_ration", Itemtype: "ration", Holder: "ch_aaa", Qty: 3},
		)
		alice := e.st.Characters["ch_aaa"]
		alice.Hunger = 50
		runLine(t, e, sink, "use ration")
		if alice.Hunger != 75 {
			t.Errorf("hunger = %d, want 75 (effect once, +25)", alice.Hunger)
		}
		it := e.itemByID("i_ration")
		if it == nil || it.Qty != 2 {
			t.Fatalf("stack after use = %+v, want qty 2", it)
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeItemUsed {
			t.Errorf("event = %+v, want item.used", ev)
		}
	})

	t.Run("qty 1 → record removed", func(t *testing.T) {
		e, sink := stackFixture(t, 116)
		addStackableConsumable(e)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_ration", Itemtype: "ration", Holder: "ch_aaa", Qty: 1},
		)
		alice := e.st.Characters["ch_aaa"]
		alice.Hunger = 50
		runLine(t, e, sink, "use ration")
		if alice.Hunger != 75 {
			t.Errorf("hunger = %d, want 75", alice.Hunger)
		}
		if e.itemByID("i_ration") != nil {
			t.Errorf("record still present after using the last unit")
		}
		firstEvent(t, sink) // item.used
	})

	t.Run("absent qty behaves as 1 → removed", func(t *testing.T) {
		e, sink := stackFixture(t, 117)
		addStackableConsumable(e)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_ration", Itemtype: "ration", Holder: "ch_aaa"}, // qty absent
		)
		alice := e.st.Characters["ch_aaa"]
		alice.Hunger = 50
		runLine(t, e, sink, "use ration")
		if e.itemByID("i_ration") != nil {
			t.Errorf("record still present after singleton use")
		}
		firstEvent(t, sink)
	})
}

// DONE: the §1 quantity form's plain case (N = 1) still ships one
// receiving record and quantity 1 — the old Q3a pin survives as the
// quantity-1 case — and a bought stackable copy merges into a held
// stack with room (fill-and-spill, §4.2 buy clause).
func TestStackBuyQ3aPinAndMerge(t *testing.T) {
	t.Run("buy one instance quantity 1", func(t *testing.T) {
		e, sink := stackFixture(t, 118)
		e.st.Characters["ch_aaa"].Marks = 100
		runLine(t, e, sink, "buy brass")
		ev1 := firstEvent(t, sink) // shop.transaction
		ev2 := firstEvent(t, sink) // item.acquired
		if ev1.Type != event.TypeShopTransaction || ev1.Data["quantity"] != 1 ||
			ev1.Data["direction"] != "buy" {
			t.Errorf("transaction = %+v, want quantity 1 buy", ev1)
		}
		if ev2.Type != event.TypeItemAcquired {
			t.Errorf("second event = %+v, want item.acquired", ev2)
		}
		// exactly one new record (no held stack to merge into)
		brass := 0
		for _, x := range e.st.Items {
			if x.Holder == "ch_aaa" && x.Itemtype == "brass-token" {
				brass++
			}
		}
		if brass != 1 {
			t.Errorf("held brass records = %d, want 1", brass)
		}
	})

	t.Run("bought copy merges into held stack", func(t *testing.T) {
		e, sink := stackFixture(t, 119)
		e.st.Characters["ch_aaa"].Marks = 100
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 2},
		)
		runLine(t, e, sink, "buy brass")
		firstEvent(t, sink) // shop.transaction quantity 1
		firstEvent(t, sink) // item.acquired
		it := heldStack(e)
		if it == nil || it.Qty != 3 {
			t.Fatalf("held stack after buy = %+v, want qty 3 (merged)", it)
		}
		n := 0
		for _, x := range e.st.Items {
			if x.Holder == "ch_aaa" && x.Itemtype == "brass-token" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("held brass records = %d, want 1 (merged)", n)
		}
	})
}

// DONE: state.json without qty decodes as qty 1 — old-shape item
// records load and read as a singleton (store-level: JSON without the
// key; engine-level: qtyOf normalisation).
func TestStackQtyAbsentReadsAsOne(t *testing.T) {
	// store decode: an item record with no qty key → Qty 0 → qtyOf 1.
	// (The full old-state decode lives in store's own tests; here the
	// engine read path is what DONE pins for behaviour.)
	e, _ := stackFixture(t, 120)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_old", Itemtype: "brass-token", Holder: "ch_aaa"}, // no qty
	)
	it := e.itemByID("i_old")
	if got := qtyOf(it); got != 1 {
		t.Errorf("qtyOf(absent) = %d, want 1", got)
	}
	// inventory renders (x1)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	runLine(t, e, sink, "inventory")
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "You carry: a brass token (x1)." {
		t.Errorf("inventory = %+v, want (x1)", got)
	}
}

// §9.2 acquire reads a stack as its quantity (no §9 change — read
// path only): a stack of 5 satisfies count 5.
func TestStackQuestAcquireSumsQuantity(t *testing.T) {
	q := content.Quest{
		ID: "q-stack", Name: "Stack Fetch", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepAcquire, Target: "brass-token", Count: countPtr(5)}},
	}
	e, sink := questFixture(t, 121, commissionDialogue(), q)
	e.world.Itemtypes[0].Stackable = true
	alice := e.st.Characters["ch_aaa"]
	// one stack of 5 in the pack — accept should complete immediately
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_stack", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 5},
	)
	runLine(t, e, sink, "say commission")
	if qs := alice.Quests["q-stack"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("quest = %+v, want completed (stack of 5 satisfies count 5)", qs)
	}
}

// refusalCarrying's get-line is retired: the constant still pins the
// §4.13 text, but handleGet never returns it (covered by
// TestGetAndDrop's second-get refusal and the no-ground path here).
func TestStackRefusalCarryingRetiredForGet(t *testing.T) {
	e, sink := stackFixture(t, 122)
	// held only, nothing on ground: no-target refusal, not carrying.
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa"},
	)
	runLine(t, e, sink, "get brass")
	if got := <-sink.C(); got.Refusal != verbs.RefusalNoItem {
		t.Errorf("get with only a held copy = %+v, want %q (not %q)",
			got, verbs.RefusalNoItem, refusalCarrying)
	}
}

// D13 merge on entry also covers `get … from <container>`: an
// eligible copy entering a held stack increments qty and removes the
// incoming record (§4.2).
func TestStackGetFromContainerMerges(t *testing.T) {
	e, sink := stackFixture(t, 123)
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "satchel", Name: "a satchel", Description: "d", Value: 5,
			Behaviour: "container", Capacity: 4},
	)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_satchel", Itemtype: "satchel", Holder: "ch_aaa"},
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 2},
		store.Item{ID: "i_in", Itemtype: "brass-token", Holder: "i_satchel"},
	)
	runLine(t, e, sink, "get brass from satchel")
	if got := collect(sink); len(got) != 0 && got[0].Refusal != "" {
		t.Fatalf("get from container = %+v, want silent merge", got)
	}
	it := heldStack(e)
	if it == nil || it.Qty != 3 {
		t.Fatalf("held stack after container merge = %+v, want qty 3", it)
	}
	if e.itemByID("i_in") != nil {
		t.Errorf("container record still present after merge")
	}
}

// First-held-stack-with-room (the §1 helper fix): a full first stack
// never blocks a merge into a second stack with room — `get` fills
// the second — while every stack full still refuses at the §4.2 cap
// (both copies kept).
func TestStackFirstWithRoomAndGetCap(t *testing.T) {
	t.Run("get merges into second stack with room", func(t *testing.T) {
		e, sink := stackFixture(t, 140)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_full", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 100},
			store.Item{ID: "i_room", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 3},
		)
		groundBrass(e, "i_ground")

		runLine(t, e, sink, "get brass")
		ev := firstEvent(t, sink) // item.acquired
		if ev.Type != event.TypeItemAcquired || ev.Subject.ID != "i_room" {
			t.Errorf("acquired = %+v, want subject i_room (first stack with room)", ev)
		}
		if it := e.itemByID("i_full"); it == nil || qtyOf(it) != 100 {
			t.Errorf("full stack = %+v, want untouched qty 100", it)
		}
		if it := e.itemByID("i_room"); it == nil || qtyOf(it) != 4 {
			t.Errorf("second stack = %+v, want qty 4 (3 + 1)", it)
		}
		if g := e.itemByID("i_ground"); g != nil {
			t.Errorf("ground copy = %+v, want merged away", g)
		}
	})

	t.Run("get refuses when every stack is full", func(t *testing.T) {
		e, sink := stackFixture(t, 141)
		e.st.Items = append(e.st.Items,
			store.Item{ID: "i_full1", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 100},
			store.Item{ID: "i_full2", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 100},
		)
		groundBrass(e, "i_ground")

		runLine(t, e, sink, "get brass")
		if got := <-sink.C(); got.Refusal != refusalStackCap {
			t.Fatalf("cap refusal = %+v, want %q", got, refusalStackCap)
		}
		if g := e.itemByID("i_ground"); g == nil || g.Room != "exchange" {
			t.Errorf("ground copy = %+v, want kept on the ground", g)
		}
	})
}

func countPtr(n int) *int { return &n }
