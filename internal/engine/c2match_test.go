package engine

// C2 (owner-notes T02, locked decision C2): the four-shape item match
// across the handler-side verbs — put and `get … from` (reachPool),
// buy and inspect (broker stock) — plus engine-level get/drop/sell/
// use and the `all` forms, run through the full parse→handle path.
// The fixture's world itemtype is renamed to the shipped pairing
// (content/itemtypes.json: id "brass-token", name "a brass tag") so
// the acceptance forms run verbatim. The §3.3 same-itemtype collapse
// and the cross-itemtype `Which one: …?` refusal are re-checked under
// four-way matching; the T-buy numeric head (task 099) keeps
// precedence over the widened phrase.

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// c2Forms are the acceptance shapes for "a brass tag" (slug
// brass-token): full name, name-minus-article, any word, slug, plus
// the arg-side article form (`a tag` ≡ `tag`).
var c2Forms = []string{"brass tag", "tag", "brass", "a brass tag", "brass-token", "a tag"}

// c2Engine returns the fixture engine with the shipped name/slug
// pairing and a fresh sink bound to alice.
func c2Engine(t *testing.T, seed uint64) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Itemtypes[0].Name = "a brass tag"
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

// putSatchel appends the satchel container to the world.
func putSatchel(e *Engine) {
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "satchel", Name: "a satchel", Description: "d", Value: 5,
		Behaviour: "container", Capacity: 2,
	})
}

// get: with "a brass tag" on the ground, every acceptance form picks
// it up (parser-side resolveItemFrom, ground pool only).
func TestC2GetFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 401)
		e.st.Items[0].Holder = ""
		e.st.Items[0].Room = "exchange"
		runLine(t, e, sink, "get "+form)
		if it := e.st.Items[0]; it.Holder != "ch_aaa" || it.Room != "" {
			t.Errorf("get %q = %+v, want held by ch_aaa", form, it)
			continue
		}
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeItemAcquired || ev.Data["itemtype"] != "brass-token" {
			t.Errorf("get %q event = %+v, want item.acquired brass-token", form, ev)
		}
	}
}

// drop / sell / use: the carried pool resolves under every form —
// drop and sell emit their transaction, use reaches the item and
// refuses with the behaviour refusal (never "no such thing").
func TestC2DropSellUseFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 402)
		e.st.Items = []store.Item{{ID: "i_tag", Itemtype: "brass-token", Holder: "ch_aaa"}}
		runLine(t, e, sink, "drop "+form)
		ev := firstEvent(t, sink)
		if ev.Type != event.TypeItemDropped || e.st.Items[0].Room != "exchange" {
			t.Errorf("drop %q = %+v item %+v, want item.dropped to ground", form, ev, e.st.Items[0])
		}
	}
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 403)
		e.st.Items = []store.Item{{ID: "i_tag", Itemtype: "brass-token", Holder: "ch_aaa"}}
		alice := e.st.Characters["ch_aaa"]
		runLine(t, e, sink, "sell "+form)
		got := <-sink.C()
		if got.Event == nil || got.Event.Type != event.TypeShopTransaction ||
			got.Event.Data["direction"] != "sell" || got.Event.Data["price"] != 5 {
			t.Errorf("sell %q = %+v, want the 5-mark shop.transaction", form, got)
		}
		if alice.Marks != 12 { // fixture 7 + value 5
			t.Errorf("sell %q marks = %d, want 12", form, alice.Marks)
		}
	}
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 404)
		e.st.Items = []store.Item{{ID: "i_tag", Itemtype: "brass-token", Holder: "ch_aaa"}}
		runLine(t, e, sink, "use "+form)
		got := <-sink.C()
		if got.Refusal != refusalNotConsumable {
			t.Errorf("use %q = %+v, want the behaviour refusal %q", form, got, refusalNotConsumable)
		}
	}
}

// get all / sell all / drop all: the whole-supply qualifier runs the
// same four-shape rule; N copies of one itemtype collapse to the
// sweep, a cross-itemtype tie still refuses one representative each.
func TestC2AllFormsFourShapes(t *testing.T) {
	e, sink := c2Engine(t, 405)
	e.st.Items = []store.Item{
		{ID: "i_g1", Itemtype: "brass-token", Room: "exchange"},
		{ID: "i_g2", Itemtype: "brass-token", Room: "exchange"},
	}
	runLine(t, e, sink, "get all tag")
	got := collect(sink)
	acquired := 0
	for _, it := range got {
		if it.Event != nil && it.Event.Type == event.TypeItemAcquired {
			acquired++
		}
	}
	if acquired != 2 || e.itemByID("i_g1").Holder != "ch_aaa" ||
		e.itemByID("i_g2").Holder != "ch_aaa" {
		t.Errorf("get all tag = %+v (%d acquired), want both copies held", got, acquired)
	}

	e2, sink2 := c2Engine(t, 406)
	e2.world.Itemtypes = append(e2.world.Itemtypes, content.Itemtype{
		ID: "paper-tag", Name: "a paper tag", Description: "d", Value: 2,
	})
	e2.st.Items = []store.Item{
		{ID: "i_g1", Itemtype: "brass-token", Room: "exchange"},
		{ID: "i_p1", Itemtype: "paper-tag", Room: "exchange"},
	}
	runLine(t, e2, sink2, "get all tag")
	if got := <-sink2.C(); got.Refusal != "Which one: a brass tag, a paper tag?" ||
		got.Event != nil {
		t.Errorf("cross-itemtype get all tag = %+v, want the Which one refusal", got)
	}
	if h := e2.itemByID("i_g1").Holder; h != "" {
		t.Errorf("refused sweep moved the tag: holder %q", h)
	}
}

// put: the pack-side item resolves under every form (reachPool).
func TestC2PutFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 407)
		putSatchel(e)
		e.st.Items = []store.Item{
			{ID: "i_sat", Itemtype: "satchel", Holder: "ch_aaa"},
			{ID: "i_tag", Itemtype: "brass-token", Holder: "ch_aaa"},
		}
		runLine(t, e, sink, "put "+form+" in satchel")
		if got := collect(sink); len(got) != 0 {
			t.Errorf("put %q = %+v, want silence (§5.7)", form, got)
			continue
		}
		if h := holderOf(e, "i_tag"); h != "i_sat" {
			t.Errorf("put %q holder = %q, want i_sat", form, h)
		}
	}
}

// get … from: the in-container pool resolves under every form
// (resolveInContainer → reachPool), silent success, container named
// on a miss.
func TestC2GetFromContainerFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 408)
		putSatchel(e)
		e.st.Items = []store.Item{
			{ID: "i_sat", Itemtype: "satchel", Holder: "ch_aaa"},
			{ID: "i_tag", Itemtype: "brass-token", Holder: "i_sat"},
		}
		runLine(t, e, sink, "get "+form+" from satchel")
		if got := collect(sink); len(got) != 0 {
			t.Errorf("get-from %q = %+v, want silent success", form, got)
			continue
		}
		if h := holderOf(e, "i_tag"); h != "ch_aaa" {
			t.Errorf("get-from %q holder = %q, want ch_aaa", form, h)
		}
	}
}

// buy: the broker's stock resolves under every form — purchase, or
// the honest short-purse refusal with state untouched; the T-buy
// numeric head keeps precedence (`buy 2 tag` = two units); a
// cross-itemtype stock tie still refuses one name each.
func TestC2BuyFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, sink := c2Engine(t, 409)
		alice := e.st.Characters["ch_aaa"]
		alice.Marks = 50
		runLine(t, e, sink, "buy "+form)
		got := <-sink.C()
		if got.Refusal != "" {
			t.Errorf("buy %q = %+v, want a purchase", form, got)
			continue
		}
		if got.Event == nil || got.Event.Type != event.TypeShopTransaction ||
			got.Event.Data["quantity"] != 1 || got.Event.Data["price"] != 5 {
			t.Errorf("buy %q = %+v, want the 5-mark shop.transaction", form, got)
			continue
		}
		if alice.Marks != 45 {
			t.Errorf("buy %q marks = %d, want 45", form, alice.Marks)
		}
	}

	// Short purse: the honest refusal, state untouched.
	e, sink := c2Engine(t, 410)
	alice := e.st.Characters["ch_aaa"]
	alice.Marks = 3
	items := len(e.st.Items)
	runLine(t, e, sink, "buy tag")
	if got := <-sink.C(); got.Refusal != refusalNoMarks {
		t.Errorf("short purse = %+v, want %q", got, refusalNoMarks)
	}
	if alice.Marks != 3 || len(e.st.Items) != items {
		t.Errorf("refused buy mutated state: marks %d items %d", alice.Marks, len(e.st.Items))
	}

	// T-buy numeric head (task 099) keeps precedence over the
	// four-shape phrase: `buy 2 tag` buys two units.
	e, sink = c2Engine(t, 411)
	alice = e.st.Characters["ch_aaa"]
	alice.Marks = 50
	runLine(t, e, sink, "buy 2 tag")
	got := <-sink.C()
	if got.Event == nil || got.Event.Type != event.TypeShopTransaction ||
		got.Event.Data["quantity"] != 2 || got.Event.Data["price"] != 10 {
		t.Errorf("buy 2 tag = %+v, want quantity 2 / price 10", got)
	}
	if alice.Marks != 40 {
		t.Errorf("buy 2 tag marks = %d, want 40", alice.Marks)
	}

	// Cross-itemtype stock tie: one representative name each.
	e, sink = c2Engine(t, 412)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "paper-tag", Name: "a paper tag", Description: "d", Value: 2,
	})
	runLine(t, e, sink, "buy tag")
	if got := <-sink.C(); got.Refusal != "Which one: a brass tag, a paper tag?" {
		t.Errorf("ambiguous buy tag = %+v, want the Which one refusal", got)
	}
}

// inspect: the stock pool resolves under every form to the §5.7
// three-line output; a cross-itemtype stock tie still refuses; a
// matching instance beats stock even when the stock side is tied.
func TestC2InspectFourShapes(t *testing.T) {
	for _, form := range c2Forms {
		e, _ := c2Engine(t, 413)
		out := e.handleInspect("ch_aaa", verbs.Parsed{Text: form})
		wantInspectLines(t, out, brassTokenLines)
	}

	e, _ := c2Engine(t, 414)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "paper-tag", Name: "a paper tag", Description: "d2", Value: 2,
	})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "tag"})
	if out.Refusal != "Which one: a brass tag, a paper tag?" {
		t.Errorf("ambiguous inspect tag = %+v, want the Which one refusal", out)
	}

	e, _ = c2Engine(t, 415)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "paper-tag", Name: "a paper tag", Description: "d2", Value: 2,
	})
	e.st.Items = []store.Item{{ID: "i_held", Itemtype: "brass-token", Holder: "ch_aaa"}}
	out = e.handleInspect("ch_aaa", verbs.Parsed{Text: "tag"})
	wantInspectLines(t, out, brassTokenLines) // pack instance first
}
