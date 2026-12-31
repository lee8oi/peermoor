package engine

// Q1b broker buy side (§9.1, card settled 2026-12-28): the offer
// rule (price-else-value), the purchase transaction (marks out, a
// fresh instance into the hold), infinite stock, and the §4.13 sell
// and `list` pins holding while a `price` is authored. The mechanics
// are called directly here — the `buy` verb wrapper (handleBuy),
// grammar, lines and events are Q3b's (counts 41 verbs / 30 event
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

// `list` line 1 keeps showing what the broker BUYS — value, never
// the authored price (§4.13 list pin); line 2 is the bare-`buy`
// sells line at price-else-value (broker-inspect §1).
func TestListStillShowsValueWithPriceAuthored(t *testing.T) {
	e := newTestEngine(76)
	e.world.Itemtypes[0].Price = 10

	out := e.handleList("ch_aaa", verbs.Parsed{})
	if out.Refusal != "" || len(out.Lines) != 2 ||
		out.Lines[0] != "The broker buys: a brass token (5 marks)." ||
		out.Lines[1] != "The broker sells: a brass token (10 marks)." {
		t.Errorf("list = %+v, want value pin on line 1, price-else-value on line 2", out)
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

	// Owner direction 2026-12-30: keepalive is stackable — a second
	// purchase merges into the held stack (one record, qty 2).
	runLine(t, e, sink, "buy keepalive")
	firstEvent(t, sink) // shop.transaction
	firstEvent(t, sink) // item.acquired
	if alice.Marks != 5 {
		t.Errorf("marks = %d, want 5 (15 − 10)", alice.Marks)
	}
	var qty int
	records := 0
	for _, it := range e.st.Items {
		if it.Itemtype == "keepalive" && it.Holder == "ch_aaa" {
			records++
			qty += it.Qty
			if it.Qty == 0 {
				qty++ // absent qty = one unit
			}
		}
	}
	if records != 1 || qty != 2 {
		t.Errorf("held keepalive records = %d qty total %d, want 1 record qty 2 (merged stack)", records, qty)
	}
}

// --- `buy [N] <phrase>` quantity form (§1, live-test 2026-12-30) --------

// The handler-side quantity head: an all-ASCII-digit first token
// parsing as N ≥ 1 with a non-empty trimmed phrase after it engages;
// every other shape reports no-match so handleBuy resolves whole-text
// byte-identically (parse.go untouched — the channel/mail subcommand
// precedent).
func TestBuyQuantityHead(t *testing.T) {
	cases := []struct {
		name, text string
		wantN      int
		wantRest   string
		wantOK     bool
	}{
		{"quantity form", "2 keepalive", 2, "keepalive", true},
		{"multi-word phrase", "3 a brass toke", 3, "a brass toke", true},
		{"inner spaces trimmed", "2  keepalive ", 2, "keepalive", true},
		{"digits no phrase", "2", 0, "", false},
		{"digits trailing space only", "2 ", 0, "", false},
		{"zero head", "0 keepalive", 0, "", false},
		{"negative head", "-2 keepalive", 0, "", false},
		{"non-numeric head", "copper", 0, "", false},
		{"mixed head", "2x keepalive", 0, "", false},
		{"overflow head", "99999999999999999999 keepalive", 0, "", false},
		{"empty", "", 0, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, rest, ok := buyQuantityHead(tc.text)
			if n != tc.wantN || rest != tc.wantRest || ok != tc.wantOK {
				t.Errorf("buyQuantityHead(%q) = (%d, %q, %v), want (%d, %q, %v)",
					tc.text, n, rest, ok, tc.wantN, tc.wantRest, tc.wantOK)
			}
		})
	}
}

// `buy 2 <phrase>` charges 2 × price and delivers 2 units: ONE
// shop.transaction with quantity 2 / price total, one item.acquired
// whose subject names the receiving record (fresh stack — no held
// stack yet), the two §2.4 rows only.
func TestBuyQuantityChargesTotalAndDelivers(t *testing.T) {
	e := newTestEngine(130)
	e.world.Itemtypes[0].Stackable = true
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 25

	runLine(t, e, sink, "buy 2 brass-token")
	got := collect(sink)
	if len(got) != 2 {
		t.Fatalf("items = %d (%+v), want the two §2.4 rows", len(got), got)
	}
	if alice.Marks != 15 { // 25 − 2 × value 5
		t.Errorf("marks = %d, want 15 (2 × value 5)", alice.Marks)
	}
	ev1 := got[0].Event
	if ev1 == nil || ev1.Type != event.TypeShopTransaction ||
		ev1.Data["itemtype"] != "brass-token" || ev1.Data["quantity"] != 2 ||
		ev1.Data["price"] != 10 || ev1.Data["direction"] != "buy" {
		t.Fatalf("shop.transaction = %+v, want quantity 2 price 10 buy", ev1)
	}
	ev2 := got[1].Event
	if ev2 == nil || ev2.Type != event.TypeItemAcquired {
		t.Fatalf("second = %+v, want item.acquired", got[1])
	}
	if ev2.Subject.ID == "" || ev2.Subject.Name == "" {
		t.Errorf("acquired subject = %+v, want the receiving record (never empty)", ev2.Subject)
	}
	// 2 units: one fresh stack record qty 2.
	brass, qty := 0, 0
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == "ch_aaa" && it.Itemtype == "brass-token" {
			brass++
			qty = qtyOf(it)
		}
	}
	if brass != 1 || qty != 2 {
		t.Errorf("held = %d records qty %d, want 1 record qty 2", brass, qty)
	}
}

// A short purse refuses the WHOLE quantity command before any state
// moves: marks < price × N → §5.6 refusal, marks and items
// untouched (atomic — a 1-mark shortfall buys nothing).
func TestBuyQuantityShortPurseRefusesWhole(t *testing.T) {
	e := newTestEngine(131)
	e.world.Itemtypes[0].Stackable = true
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 9 // one short of 2 × value 5
	items := len(e.st.Items)

	runLine(t, e, sink, "buy 2 brass-token")
	got := <-sink.C()
	if got.Refusal != refusalNoMarks {
		t.Fatalf("short purse = %+v, want %q", got, refusalNoMarks)
	}
	if alice.Marks != 9 || len(e.st.Items) != items {
		t.Errorf("refused buy mutated state: marks %d items %d", alice.Marks, len(e.st.Items))
	}
}

// N > 100 refuses `You can't buy that many.` BEFORE phrase resolution
// — the shape refusal fires even on an unresolvable phrase, state
// untouched. N = 100 (the flat cap) engages and delivers.
func TestBuyQuantityOverCapRefusedBeforePhrase(t *testing.T) {
	e := newTestEngine(132)
	e.world.Itemtypes[0].Stackable = true
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 1000
	items := len(e.st.Items)

	runLine(t, e, sink, "buy 101 brass-token")
	if got := <-sink.C(); got.Refusal != refusalBuyTooMany {
		t.Fatalf("over cap = %+v, want %q", got, refusalBuyTooMany)
	}
	// Before phrase resolution: an unresolvable phrase under the same
	// shape still answers the shape refusal, not the not-offered one.
	runLine(t, e, sink, "buy 101 no-such-ware")
	if got := <-sink.C(); got.Refusal != refusalBuyTooMany {
		t.Errorf("over cap unknown ware = %+v, want %q", got, refusalBuyTooMany)
	}
	if alice.Marks != 1000 || len(e.st.Items) != items {
		t.Errorf("refused buy mutated state: marks %d items %d", alice.Marks, len(e.st.Items))
	}

	// N = 100 engages: the flat-cap boundary, one stack qty 100.
	runLine(t, e, sink, "buy 100 brass-token")
	got := collect(sink)
	if len(got) != 2 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeShopTransaction ||
		got[0].Event.Data["quantity"] != 100 || got[0].Event.Data["price"] != 500 {
		t.Fatalf("cap boundary = %+v, want quantity 100 price 500", got)
	}
	if alice.Marks != 500 {
		t.Errorf("marks = %d, want 500 (1000 − 100×5)", alice.Marks)
	}
}

// Every non-quantity shape falls through to whole-text resolution
// byte-identically: `buy 2` (digits, empty remainder → phrase "2"),
// `buy 0 <phrase>` (N < 1), mixed and non-numeric heads — all the
// §5.6 not-offered refusal, state untouched.
func TestBuyQuantityFallthroughShapes(t *testing.T) {
	cases := []struct{ name, line string }{
		{"digits no phrase", "buy 2"},
		{"zero head", "buy 0 brass-token"},
		{"mixed head", "buy 2x brass-token"},
		{"non-numeric head", "buy copper"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEngine(133)
			sink := NewSink(4)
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
			if got.Refusal != refusalNotOffered {
				t.Fatalf("%q = %+v, want %q (whole-text resolution)", tc.line, got, refusalNotOffered)
			}
			if alice.Marks != 50 || len(e.st.Items) != items {
				t.Errorf("refused buy mutated state: marks %d items %d", alice.Marks, len(e.st.Items))
			}
		})
	}
}

// SPILL (§1 / §4.2 buy clause): a quantity purchase never refuses
// for space — the first held stack with room fills to the cap 100
// and any remainder spills as ONE new stack record. The acquired
// subject names the filled held stack (the `You buy .` fix).
func TestBuyQuantityFillAndSpill(t *testing.T) {
	e := newTestEngine(134)
	e.world.Itemtypes[0].Stackable = true
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 100
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_hold", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 98},
	)

	runLine(t, e, sink, "buy 5 brass-token")
	got := collect(sink)
	if len(got) != 2 {
		t.Fatalf("items = %d (%+v), want the two §2.4 rows", len(got), got)
	}
	if alice.Marks != 75 { // 100 − 5 × value 5
		t.Errorf("marks = %d, want 75", alice.Marks)
	}
	// Fill the held stack to the cap, spill the rest as ONE record.
	qty100, qty3 := 0, 0
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == "ch_aaa" && it.Itemtype == "brass-token" {
			switch qtyOf(it) {
			case 100:
				qty100++
			case 3:
				qty3++
			default:
				t.Errorf("unexpected held record qty %d", qtyOf(it))
			}
		}
	}
	if qty100 != 1 || qty3 != 1 {
		t.Errorf("held = %d×100 + %d×3, want one filled stack + one spill record", qty100, qty3)
	}
	ev1 := got[0].Event
	if ev1 == nil || ev1.Data["quantity"] != 5 || ev1.Data["price"] != 25 {
		t.Errorf("shop.transaction = %+v, want quantity 5 price 25", got[0])
	}
	ev2 := got[1].Event
	if ev2 == nil || ev2.Type != event.TypeItemAcquired ||
		ev2.Subject.ID != "i_hold" {
		t.Errorf("acquired = %+v, want subject i_hold (the filled stack)", got[1])
	}
}

// First-held-stack-with-room (the §1 fix): a full first stack never
// blocks a second stack with room — the purchase fills the second,
// no spill record is created while it fits, and the full stack stays
// untouched.
func TestBuyQuantityFillsSecondStackWithRoom(t *testing.T) {
	e := newTestEngine(135)
	e.world.Itemtypes[0].Stackable = true
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 100
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_full", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 100},
		store.Item{ID: "i_room", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 3},
	)

	runLine(t, e, sink, "buy 5 brass-token")
	firstEvent(t, sink) // shop.transaction
	ev2 := firstEvent(t, sink)
	if ev2.Type != event.TypeItemAcquired || ev2.Subject.ID != "i_room" {
		t.Errorf("acquired = %+v, want subject i_room (first stack with room)", ev2)
	}
	if it := e.itemByID("i_full"); it == nil || qtyOf(it) != 100 {
		t.Errorf("full stack = %+v, want untouched qty 100", it)
	}
	if it := e.itemByID("i_room"); it == nil || qtyOf(it) != 8 {
		t.Errorf("second stack = %+v, want qty 8 (3 + 5)", it)
	}
	n := 0
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == "ch_aaa" && it.Itemtype == "brass-token" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("held records = %d, want 2 (filled, no spill)", n)
	}
}

// Non-stackable → N separate pack records (D4b multi-copy): ONE
// shop.transaction quantity N price total, one item.acquired per
// created record with a distinct named subject each.
func TestBuyQuantityNonStackableNRecords(t *testing.T) {
	e := newTestEngine(136)
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "knife", Name: "a knife", Description: "d", Value: 4})
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 50

	runLine(t, e, sink, "buy 3 knife")
	got := collect(sink)
	if len(got) != 4 {
		t.Fatalf("items = %d (%+v), want 1 transaction + 3 acquired", len(got), got)
	}
	if alice.Marks != 38 { // 50 − 3 × value 4
		t.Errorf("marks = %d, want 38", alice.Marks)
	}
	ev1 := got[0].Event
	if ev1 == nil || ev1.Type != event.TypeShopTransaction ||
		ev1.Data["itemtype"] != "knife" || ev1.Data["quantity"] != 3 ||
		ev1.Data["price"] != 12 || ev1.Data["direction"] != "buy" {
		t.Fatalf("shop.transaction = %+v, want quantity 3 price 12 buy", ev1)
	}
	ids := map[string]bool{}
	for i := 1; i < 4; i++ {
		ev := got[i].Event
		if ev == nil || ev.Type != event.TypeItemAcquired {
			t.Fatalf("item %d = %+v, want item.acquired", i, got[i])
		}
		if ev.Subject.ID == "" {
			t.Errorf("item %d subject = empty, want the created record", i)
		}
		ids[ev.Subject.ID] = true
	}
	if len(ids) != 3 {
		t.Errorf("distinct acquired subjects = %d, want 3 (one per record)", len(ids))
	}
	knives := 0
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == "ch_aaa" && it.Itemtype == "knife" {
			knives++
		}
	}
	if knives != 3 {
		t.Errorf("held knife records = %d, want 3", knives)
	}
}

// The quest re-check runs ONCE after the batch — the acquire step
// completes after both §2.4 rows, not per unit (get-all precedent).
func TestBuyQuantityQuestFireOnceAfterBatch(t *testing.T) {
	q := content.Quest{
		ID: "q-hoard", Name: "Hoard", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepAcquire, Target: "brass-token", Count: countPtr(1)}},
	}
	e, sink := questFixture(t, 137, commissionDialogue(), q)
	e.world.Itemtypes[0].Stackable = true
	seedAccepted(e.st.Characters["ch_aaa"], "q-hoard")
	e.st.Characters["ch_aaa"].Marks = 50

	runLine(t, e, sink, "buy 2 brass-token")
	got := collect(sink)
	if len(got) != 3 {
		t.Fatalf("items = %d (%+v), want transaction + acquired + quest", len(got), got)
	}
	if ev := got[0].Event; ev == nil || ev.Type != event.TypeShopTransaction {
		t.Errorf("first = %+v, want shop.transaction", got[0])
	}
	if ev := got[1].Event; ev == nil || ev.Type != event.TypeItemAcquired {
		t.Errorf("second = %+v, want item.acquired", got[1])
	}
	if ev := got[2].Event; ev == nil || ev.Type != event.TypeQuestCompleted {
		t.Errorf("third = %+v, want quest.completed after the batch", got[2])
	}
}
