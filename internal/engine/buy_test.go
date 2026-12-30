package engine

// Q1b broker buy side (§9.1, card settled 2026-12-28): the offer
// rule (price-else-value), the purchase transaction (marks out, a
// fresh instance into the hold), infinite stock, and the §4.13 sell
// and `list` pins holding while a `price` is authored. The mechanics
// are called directly here — the `buy` verb wrapper (handleBuy),
// grammar, lines and events are Q3b's (counts 40 verbs / 30 event
// types).

import (
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// The §9.1 offer rule: authored price when present, else value, and
// only for itemtypes with value > 0.
func TestOfferPriceRule(t *testing.T) {
	cases := []struct {
		name string
		it   *content.Itemtype
		want int
	}{
		{"price present", &content.Itemtype{ID: "x", Value: 5, Price: 10}, 10},
		{"price absent falls back to value", &content.Itemtype{ID: "x", Value: 5}, 5},
		{"price equal to value", &content.Itemtype{ID: "x", Value: 5, Price: 5}, 5},
		{"value 0 not offered", &content.Itemtype{ID: "x", Value: 0}, 0},
		{"price on value 0 still not offered", &content.Itemtype{ID: "x", Value: 0, Price: 4}, 0},
		{"nil", nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := offerPrice(tc.it); got != tc.want {
				t.Errorf("offerPrice = %d, want %d", got, tc.want)
			}
		})
	}
}

// A purchase at the authored price: marks leave the character, a
// fresh instance enters their hold, and the outcome is bare state —
// no lines, no events (Q3a/Q3b composes those). Content is never
// consumed (infinite stock) and the journal stays empty.
func TestBuyPaysAuthoredPriceIntoHold(t *testing.T) {
	e := newTestEngine(71)
	e.world.Itemtypes[0].Price = 10 // brass-token: value 5, price 10 (convention B shape)
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 25

	out := e.buyFromBroker("ch_aaa", "brass-token")
	if out.Refusal != "" || len(out.Lines) != 0 || len(out.Events) != 0 {
		t.Fatalf("outcome = %+v, want bare success (lines/events are Q3's)", out)
	}
	if alice.Marks != 15 {
		t.Errorf("marks = %d, want 15 (25 − price 10)", alice.Marks)
	}
	if len(e.st.Items) != 2 { // fixture i_1 + the purchase
		t.Fatalf("items = %d, want 2", len(e.st.Items))
	}
	got := e.st.Items[1]
	if got.Holder != "ch_aaa" || got.Itemtype != "brass-token" || got.Room != "" {
		t.Errorf("purchased = %+v, want a fresh instance held by ch_aaa", got)
	}
	if got.ID == e.st.Items[0].ID {
		t.Error("purchased id must be freshly minted")
	}
	if e.world.Itemtypes[0].Price != 10 || e.world.Itemtypes[0].Value != 5 {
		t.Errorf("content mutated: %+v", e.world.Itemtypes[0])
	}
	if e.log.Len() != 0 {
		t.Errorf("journal = %d events, want 0 (mechanics emit none)", e.log.Len())
	}
}

// No `price` authored (the slice ships none): the offer is value —
// the price-else-value fallback the owner's pick (B) rides on.
func TestBuyFallsBackToValueWithoutPrice(t *testing.T) {
	e := newTestEngine(72)
	alice := e.st.Characters["ch_aaa"] // marks 7, brass-token value 5

	out := e.buyFromBroker("ch_aaa", "brass-token")
	if out.Refusal != "" {
		t.Fatalf("refusal = %q, want a purchase at value", out.Refusal)
	}
	if alice.Marks != 2 {
		t.Errorf("marks = %d, want 2 (7 − value 5)", alice.Marks)
	}
	if len(e.st.Items) != 2 || e.st.Items[1].Holder != "ch_aaa" {
		t.Errorf("items = %+v, want the purchase held by ch_aaa", e.st.Items)
	}
}

// Every refusal path leaves marks, items and the journal untouched —
// including the §3.2 merchant-absent check running before the ware
// resolves (the sell side's order).
func TestBuyRefusalsLeaveStateUntouched(t *testing.T) {
	e := newTestEngine(73)
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "dud", Name: "a dud", Description: "d", Value: 0})
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 3 // less than brass-token's offer (value 5)

	cases := []struct {
		name, room, slug, want string
	}{
		{"broker absent", "gate", "brass-token", refusalBrokerAbsent},
		{"unknown ware", "exchange", "no-such-thing", refusalNotOffered},
		{"zero-value ware", "exchange", "dud", refusalNotOffered},
		{"short purse", "exchange", "brass-token", refusalNoMarks},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			alice.Room = tc.room
			marks, items := alice.Marks, len(e.st.Items)
			out := e.buyFromBroker("ch_aaa", tc.slug)
			if out.Refusal != tc.want {
				t.Errorf("refusal = %q, want %q", out.Refusal, tc.want)
			}
			if len(out.Lines) != 0 || len(out.Events) != 0 {
				t.Errorf("outcome = %+v, want refusal only", out)
			}
			if alice.Marks != marks || len(e.st.Items) != items {
				t.Errorf("refused buy mutated state: marks %d→%d items %d→%d",
					marks, alice.Marks, items, len(e.st.Items))
			}
		})
	}
	alice.Room = "exchange"
	if e.log.Len() != 0 {
		t.Errorf("journal = %d events, want 0", e.log.Len())
	}
}

// Infinite stock (§9.1): the same ware can be bought repeatedly —
// no counts, no restock, no stock state anywhere; each purchase is
// an independent transaction.
func TestBuyInfiniteStock(t *testing.T) {
	e := newTestEngine(74)
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 30

	for i := 0; i < 3; i++ {
		if out := e.buyFromBroker("ch_aaa", "brass-token"); out.Refusal != "" {
			t.Fatalf("buy %d refused: %q (stock must be infinite)", i+1, out.Refusal)
		}
	}
	if alice.Marks != 15 { // 3 × value 5
		t.Errorf("marks = %d, want 15 (30 − 3×5)", alice.Marks)
	}
	held := 0
	for _, it := range e.st.Items {
		if it.Itemtype == "brass-token" && it.Holder == "ch_aaa" {
			held++
		}
	}
	if held != 3 {
		t.Errorf("held instances = %d, want 3", held)
	}
	if len(e.world.Itemtypes) != 1 {
		t.Errorf("content itemtypes = %d, want 1 (nothing consumed)", len(e.world.Itemtypes))
	}
}

// The v1 sink arithmetic (§9.1): one buy-then-resell cycle destroys
// price − value marks — and the sell side still pays value with a
// price authored (§4.13 pins untouched).
func TestBuyThenResellDestroysMarkup(t *testing.T) {
	e := newTestEngine(75)
	e.world.Itemtypes[0].Price = 10
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 20

	if out := e.buyFromBroker("ch_aaa", "brass-token"); out.Refusal != "" {
		t.Fatalf("buy refused: %q", out.Refusal)
	}
	if alice.Marks != 10 {
		t.Fatalf("marks after buy = %d, want 10", alice.Marks)
	}

	inst := e.st.Items[len(e.st.Items)-1]
	out := e.handleSell("ch_aaa", verbs.Parsed{
		Item: &verbs.ItemRef{ID: inst.ID, Itemtype: inst.Itemtype},
	})
	if out.Refusal != "" {
		t.Fatalf("sell refused: %q", out.Refusal)
	}
	if len(out.Events) != 1 {
		t.Fatalf("sell events = %d, want the one shop.transaction", len(out.Events))
	}
	ev := out.Events[0]
	if ev.Data["direction"] != "sell" || ev.Data["price"] != 5 {
		t.Errorf("sell data = %v, want direction sell at value 5 (not price 10)", ev.Data)
	}
	// 20 − 10 (buy) + 5 (sell) = 15: the cycle destroyed 10 − 5.
	if alice.Marks != 15 {
		t.Errorf("marks after cycle = %d, want 15 (price − value destroyed)", alice.Marks)
	}
}

// `list` keeps showing what the broker BUYS — value, never the
// authored price (§4.13 list pin).
func TestListStillShowsValueWithPriceAuthored(t *testing.T) {
	e := newTestEngine(76)
	e.world.Itemtypes[0].Price = 10

	out := e.handleList("ch_aaa", verbs.Parsed{})
	if out.Refusal != "" || len(out.Lines) != 1 ||
		out.Lines[0] != "The broker buys: a brass token (5 marks)." {
		t.Errorf("list = %+v, want the value-priced pin line", out)
	}
}

// --- `buy` verb (Q3a §9.3, Q3b §5.6) ----------------------------------------

// Bare `buy` prints the buy-side listing: offered itemtypes (value >
// 0) in content order at price-else-value, session-only Lines, no
// event. Nothing offered → the pinned empty line; away from the
// Exchange → the §4.13 absence refusal, for bare and phrase alike.
func TestBuyVerbBareListsBrokerStock(t *testing.T) {
	e := newTestEngine(77)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "buy")
	if got := <-sink.C(); got.Refusal != "" || got.Event != nil ||
		len(got.Lines) != 1 || got.Lines[0] != "The broker sells: a brass token (5 marks)." {
		t.Fatalf("bare buy = %+v, want the value-priced listing line", got)
	}

	// price-else-value: the authored price rides the listing too.
	e.world.Itemtypes[0].Price = 10
	runLine(t, e, sink, "buy")
	if got := <-sink.C(); len(got.Lines) != 1 ||
		got.Lines[0] != "The broker sells: a brass token (10 marks)." {
		t.Errorf("listing with a price = %+v, want the authored price", got)
	}
	e.world.Itemtypes[0].Price = 0

	// value ≤ 0 wares are never offered.
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "dud", Name: "a dud", Description: "d", Value: 0})
	runLine(t, e, sink, "buy")
	if got := <-sink.C(); len(got.Lines) != 1 ||
		got.Lines[0] != "The broker sells: a brass token (5 marks)." {
		t.Errorf("listing with a value-0 ware = %+v, want it excluded", got)
	}

	// Nothing offered: the pinned empty line.
	e.world.Itemtypes[0].Value = 0
	runLine(t, e, sink, "buy")
	if got := <-sink.C(); len(got.Lines) != 1 ||
		got.Lines[0] != "The broker sells nothing." {
		t.Errorf("empty listing = %+v, want %q", got, "The broker sells nothing.")
	}

	// Broker absent (§4.13 reuse) — bare and phrase, before anything
	// else runs.
	e.world.Itemtypes[0].Value = 5
	e.st.Characters["ch_aaa"].Room = "gate"
	runLine(t, e, sink, "buy")
	if got := <-sink.C(); got.Refusal != refusalBrokerAbsent {
		t.Errorf("bare buy at the gate = %+v, want %q", got, refusalBrokerAbsent)
	}
	runLine(t, e, sink, "buy brass")
	if got := <-sink.C(); got.Refusal != refusalBrokerAbsent {
		t.Errorf("phrased buy at the gate = %+v, want %q", got, refusalBrokerAbsent)
	}
	if e.log.Len() != 0 {
		t.Errorf("journal = %d events, want 0 (listing and refusals emit none)", e.log.Len())
	}
}

// Phrase resolution: unique case-insensitive prefix of display name
// or itemtype slug against the offered stock — instances are never
// consulted (never reach), ambiguity names the matches in content
// order, and no match or a not-offered ware is the §5.6 refusal.
// Refusals leave marks and items untouched.
func TestBuyVerbPhraseResolvesAgainstStock(t *testing.T) {
	cases := []struct {
		name, line, wantRefusal string
		wantMarks               int
	}{
		{"display-name prefix", "buy a brass toke", "", 45}, // 50 − value 5
		{"slug prefix", "buy brass-tok", "", 45},
		{"case-insensitive", "buy A BRASS TAG", "", 47}, // 50 − value 3
		{"ambiguous", "buy bra", "Which one: a brass token, a brass tag?", 50},
		{"no match", "buy copper", refusalNotOffered, 50},
		{"not offered", "buy dud", refusalNotOffered, 50},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEngine(78)
			e.world.Itemtypes = append(e.world.Itemtypes,
				content.Itemtype{ID: "brass-tag", Name: "a brass tag", Description: "d", Value: 3},
				content.Itemtype{ID: "dud", Name: "a dud", Description: "d", Value: 0})
			// Instances in and out of reach never shape resolution:
			// one on the ground at the cut, one in the pack — the
			// phrase still resolves against stock alone.
			e.st.Items = append(e.st.Items, store.Item{ID: "i_2", Itemtype: "brass-token", Holder: "ch_aaa"})
			sink := NewSink(8)
			e.Subscribe("ch_aaa", sink)
			defer func() {
				e.Unsubscribe(sink)
				sink.Close()
			}()
			alice := e.st.Characters["ch_aaa"]
			alice.Marks = 50
			items := len(e.st.Items)

			runLine(t, e, sink, tc.line)
			got := <-sink.C()
			if tc.wantRefusal != "" {
				if got.Refusal != tc.wantRefusal {
					t.Fatalf("%q = %+v, want refusal %q", tc.line, got, tc.wantRefusal)
				}
				if alice.Marks != 50 || len(e.st.Items) != items {
					t.Errorf("refused buy mutated state: marks %d items %d", alice.Marks, len(e.st.Items))
				}
				return
			}
			if got.Refusal != "" || got.Event == nil ||
				got.Event.Type != event.TypeShopTransaction {
				t.Fatalf("%q = %+v, want the shop.transaction first", tc.line, got)
			}
			if alice.Marks != tc.wantMarks {
				t.Errorf("marks = %d, want %d", alice.Marks, tc.wantMarks)
			}
			if len(e.st.Items) != items+1 {
				t.Errorf("items = %d, want %d (one instance per command)", len(e.st.Items), items+1)
			}
		})
	}
}

// Success through the verb: price-else-value marks leave, exactly one
// fresh instance lands in the hold, and the two existing §2.4 rows
// emit in order with §5.6's data — no new event type, no separate
// session line.
func TestBuyVerbSuccessEmitsTransactionAndAcquired(t *testing.T) {
	e := newTestEngine(80)
	e.world.Itemtypes[0].Price = 10 // convention B shape: price 10, value 5
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 25

	runLine(t, e, sink, "buy brass")
	if alice.Marks != 15 {
		t.Fatalf("marks = %d, want 15 (25 − price 10)", alice.Marks)
	}
	if len(e.st.Items) != 2 { // fixture i_1 + the purchase
		t.Fatalf("items = %d, want 2", len(e.st.Items))
	}
	purchased := e.st.Items[1]
	if purchased.Holder != "ch_aaa" || purchased.Itemtype != "brass-token" {
		t.Errorf("purchased = %+v, want a fresh instance held by ch_aaa", purchased)
	}

	ev1 := firstEvent(t, sink)
	if ev1.Type != event.TypeShopTransaction || ev1.Room != "exchange" ||
		ev1.Actor.ID != "ch_aaa" {
		t.Fatalf("first event = %+v, want shop.transaction in the exchange", ev1)
	}
	if ev1.Data["itemtype"] != "brass-token" || ev1.Data["quantity"] != 1 ||
		ev1.Data["price"] != 10 || ev1.Data["direction"] != "buy" {
		t.Errorf("shop.transaction data = %v", ev1.Data)
	}

	ev2 := firstEvent(t, sink)
	if ev2.Type != event.TypeItemAcquired || ev2.Actor.ID != "ch_aaa" {
		t.Fatalf("second event = %+v, want item.acquired", ev2)
	}
	if ev2.Data["itemtype"] != "brass-token" || ev2.Data["cause"] != "bought" {
		t.Errorf("item.acquired data = %v", ev2.Data)
	}
	if ev2.Subject.ID != purchased.ID || ev2.Subject.Name != "a brass token" {
		t.Errorf("acquired subject = %+v, want the purchased instance", ev2.Subject)
	}
	if e.log.Len() != 2 {
		t.Errorf("journal = %d events, want 2 (the two existing rows only)", e.log.Len())
	}
	// No separate session line: both sink items were the events.
	if got := collect(sink); len(got) != 0 {
		t.Errorf("extra sink items = %+v, want none", got)
	}
}

// One instance per command (§9.3): repeat the phrase to buy more;
// each purchase is its own transaction and a short purse refuses the
// next one.
func TestBuyVerbOneInstancePerCommand(t *testing.T) {
	e := newTestEngine(81)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 12

	for i := 0; i < 2; i++ {
		runLine(t, e, sink, "buy brass-token")
		got := <-sink.C()
		if got.Event == nil || got.Event.Type != event.TypeShopTransaction {
			t.Fatalf("buy %d = %+v, want the purchase", i+1, got)
		}
		firstEvent(t, sink) // drop item.acquired — same shape each time
	}
	if alice.Marks != 2 { // 12 − 2×5
		t.Errorf("marks = %d, want 2", alice.Marks)
	}
	held := 0
	for _, it := range e.st.Items {
		if it.Itemtype == "brass-token" && it.Holder == "ch_aaa" {
			held++
		}
	}
	if held != 2 {
		t.Errorf("held instances = %d, want 2 (one per command)", held)
	}

	runLine(t, e, sink, "buy brass-token")
	if got := <-sink.C(); got.Refusal != refusalNoMarks {
		t.Errorf("third buy = %+v, want %q", got, refusalNoMarks)
	}
	if alice.Marks != 2 || held != 2 {
		t.Errorf("refused buy mutated state: marks %d held %d", alice.Marks, held)
	}
}

// heal-path 085: the SHIPPED keepalive rides the Q1b offer rule —
// value > 0, authored price 10 — so bare `buy` lists it at 10 marks
// and a purchase charges 10. Content + offer machinery only; no new
// buy code.
func TestShippedKeepaliveOfferedAtPrice(t *testing.T) {
	world := shippedWorld(t)
	var ka *content.Itemtype
	for i := range world.Itemtypes {
		if world.Itemtypes[i].ID == "keepalive" {
			ka = &world.Itemtypes[i]
		}
	}
	if ka == nil {
		t.Fatal("keepalive missing from shipped content")
	}
	if got := offerPrice(ka); got != 10 {
		t.Fatalf("offerPrice(keepalive) = %d, want 10 (authored price)", got)
	}

	e := newTestEngine(86)
	e.world = world
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 25

	// Bare `buy` lists every offered ware at price-else-value;
	// keepalive appears at its authored price 10.
	runLine(t, e, sink, "buy")
	got := <-sink.C()
	if got.Refusal != "" || len(got.Lines) != 1 {
		t.Fatalf("bare buy = %+v, want the listing line", got)
	}
	if !strings.Contains(got.Lines[0], "a keepalive (10 marks)") {
		t.Errorf("listing = %q, want a keepalive (10 marks)", got.Lines[0])
	}

	// Purchase: 10 marks leave, one instance lands in the hold.
	runLine(t, e, sink, "buy keepalive")
	ev1 := firstEvent(t, sink)
	if ev1.Type != event.TypeShopTransaction ||
		ev1.Data["itemtype"] != "keepalive" || ev1.Data["price"] != 10 ||
		ev1.Data["direction"] != "buy" {
		t.Fatalf("shop.transaction = %+v, want keepalive at price 10", ev1)
	}
	firstEvent(t, sink) // item.acquired
	if alice.Marks != 15 {
		t.Errorf("marks = %d, want 15 (25 − 10)", alice.Marks)
	}
	held := 0
	for _, it := range e.st.Items {
		if it.Itemtype == "keepalive" && it.Holder == "ch_aaa" {
			held++
		}
	}
	if held != 1 {
		t.Errorf("held keepalives = %d, want 1", held)
	}
}
