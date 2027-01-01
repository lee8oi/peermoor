package engine

// §4.13 wording and rule pins (master-design §4.13): each sentence of
// the pin list gets a test asserting the exact text or rule. The
// handler-refusal behaviour itself is exercised in handlers_test.go;
// these tests lock the literals against drift.

import (
	"regexp"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// The five handler refusal texts and the empty list line, exactly as
// §4.13 pins them.
func TestSection413RefusalTexts(t *testing.T) {
	pins := []struct{ got, want string }{
		{refusalSafeRoom, "You can't start a fight here."},
		{refusalNotFighting, "You're not in a fight."},
		{refusalCarrying, "You already carry that."},
		{refusalNotCarrying, "You're not carrying that."},
		{refusalBrokerAbsent, "The broker is not here."},
		{noBuysLine, "The broker buys nothing."},
	}
	for _, p := range pins {
		if p.got != p.want {
			t.Errorf("text = %q, want %q", p.got, p.want)
		}
	}
}

// `list` is the two-line shop board (§4.13, 2026-12-30 re-pin):
// line 1 itemtypes with value > 0 in content order at value,
// `The broker buys: <name> (<n> marks), … .` byte-identical to the
// historic pin; line 2 the bare-`buy` listing at price-else-value.
// With nothing worth marks, the single `The broker buys nothing.`
func TestSection413ListOutput(t *testing.T) {
	e := newTestEngine(61)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Content order matters: brass before copper regardless of value;
	// the value-0 itemtypes never appear.
	e.world.Itemtypes = []content.Itemtype{
		{ID: "free-flyer", Name: "a free flyer", Description: "d", Value: 0},
		{ID: "brass-token", Name: "a brass token", Description: "d", Value: 5},
		{ID: "copper-slug", Name: "a copper slug", Description: "d", Value: 2},
		{ID: "dud", Name: "a dud", Description: "d", Value: 0},
	}

	runLine(t, e, sink, "list")
	if got := <-sink.C(); len(got.Lines) != 2 ||
		got.Lines[0] != "The broker buys: a brass token (5 marks), a copper slug (2 marks)." ||
		got.Lines[1] != "The broker sells: a brass token (5 marks), a copper slug (2 marks)." {
		t.Errorf("list = %+v, want the two-line board, value>0 only, content order", got)
	}

	// Nothing worth marks: the pinned empty line.
	e.world.Itemtypes = []content.Itemtype{
		{ID: "dud", Name: "a dud", Description: "d", Value: 0},
	}
	runLine(t, e, sink, "list")
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "The broker buys nothing." {
		t.Errorf("list of value-0 wares = %+v, want %q", got, "The broker buys nothing.")
	}
}

// Broker presence = the room's kind is `exchange` — the kind, not the
// slug: a second exchange-kind room under another slug trades too.
func TestSection413BrokerPresenceIsRoomKind(t *testing.T) {
	e := newTestEngine(62)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	for _, r := range e.world.Rooms {
		want := r.Kind == content.KindExchange
		if got := e.brokerHere(r.ID); got != want {
			t.Errorf("brokerHere(%q) = %v, want %v (kind %q)", r.ID, got, want, r.Kind)
		}
	}

	e.world.Rooms = append(e.world.Rooms, content.Room{
		ID: "bazaar", Name: "The Bazaar", Kind: content.KindExchange, Description: "d",
		X: intPtr(9), Y: intPtr(9),
	})
	if !e.brokerHere("bazaar") {
		t.Fatal("brokerHere(bazaar) = false, want true: presence keys on room kind, not the slug")
	}
	e.st.Characters["ch_aaa"].Room = "bazaar"
	runLine(t, e, sink, "list")
	if got := <-sink.C(); got.Refusal != "" || len(got.Lines) != 2 {
		t.Errorf("list in a second exchange-kind room = %+v, want the two-line board", got)
	}
}

// Notice ids are n_<16 hex> (crypto/rand), §4.13 "Ids".
func TestSection413NoticeIDShape(t *testing.T) {
	e := newTestEngine(63)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	before := len(e.st.Notices)
	runLine(t, e, sink, "notice pinned at six")
	firstEvent(t, sink) // notice.posted
	if len(e.st.Notices) != before+1 {
		t.Fatalf("notices = %d, want %d", len(e.st.Notices), before+1)
	}
	id := e.st.Notices[len(e.st.Notices)-1].ID
	if !regexp.MustCompile(`^n_[0-9a-f]{16}$`).MatchString(id) {
		t.Errorf("notice id = %q, want n_<16 hex>", id)
	}
}

// §3.3 / §4.13 item argument example: `get brass` resolves the brass
// token (slug prefix). C2 (owner-notes T02, four-shape match) has
// superseded the old not-a-prefix refusal: `get brass token` is now
// the name-minus-article phrase and picks the item up too.
func TestSection413GetBrassExample(t *testing.T) {
	e := newTestEngine(64)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	e.st.Items[0].Holder = ""
	e.st.Items[0].Room = "exchange"

	runLine(t, e, sink, "get brass") // the §3.3 example
	if it := e.st.Items[0]; it.Holder != "ch_aaa" {
		t.Fatalf("item after `get brass` = %+v, want held by ch_aaa", it)
	}
	firstEvent(t, sink) // item.acquired

	// Back to the ground: the full name-minus-article phrase resolves
	// under C2 where it once refused.
	runLine(t, e, sink, "drop brass")
	firstEvent(t, sink)                    // item.dropped
	runLine(t, e, sink, "get brass token") // C2 shape (b)
	if it := e.st.Items[0]; it.Holder != "ch_aaa" {
		t.Errorf("item after `get brass token` = %+v, want held by ch_aaa", it)
	}
	firstEvent(t, sink) // item.acquired
}

// §5.5 amended §4.13: renderView.Characters excludes the dead and
// sorts by display name (state carries no arrival order).
func TestSection413RenderViewNameOrderExcludesDead(t *testing.T) {
	st := testState()
	// Out-of-order arrival plus a dead character whose name would sort
	// first — neither may shape the listing. T13: the arrival-order
	// players model logged-in sessions (Online), like testState's.
	st.Characters["ch_zzz"] = &store.Character{ID: "ch_zzz", Name: "zoe", Room: "exchange", Online: true}
	st.Characters["ch_bbb"] = &store.Character{ID: "ch_bbb", Name: "bob", Room: "exchange", Online: true}
	st.Characters["ch_ded"] = &store.Character{ID: "ch_ded", Name: "aardvark", Room: "exchange", Dead: true, Online: true}

	view := RenderView(BuildSnapshot(st, testWorld()))
	got := view.Characters("exchange")
	want := []string{"a road-tramp", "alice", "bob", "the broker", "victim", "zoe"}
	if len(got) != len(want) {
		t.Fatalf("characters = %+v, want %v", got, want)
	}
	for i := range want {
		if got[i].Name != want[i] {
			t.Errorf("character[%d] = %q, want %q", i, got[i].Name, want[i])
		}
	}
}

// Q3b §5.6 buy pins: the four `buy` refusals word-for-word (the
// absence pin is §4.13's, reused here) and the success rows as
// rendered for the actor and the room — both shop.transaction views
// plus the item.acquired actor view.
func TestQ3bBuyRefusalsAndSuccessLines(t *testing.T) {
	pins := []struct{ got, want string }{
		{refusalBrokerAbsent, "The broker is not here."},
		{verbs.RefusalAmbiguousFmt, "Which one: %s?"},
		{refusalNotOffered, "The broker doesn't sell that."},
		{refusalNoMarks, "You don't have that many marks."},
		{refusalBuyTooMany, "You can't buy that many."},
	}
	for _, p := range pins {
		if p.got != p.want {
			t.Errorf("text = %q, want %q", p.got, p.want)
		}
	}

	// Success rows through the full verb path (value 5, no price
	// authored in the fixture).
	e := newTestEngine(65)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "buy brass")
	ev1 := firstEvent(t, sink) // shop.transaction
	ev2 := firstEvent(t, sink) // item.acquired
	snap := RenderView(e.Published())
	actor := render.Observer{ID: "ch_aaa", Name: "alice"}
	other := render.Observer{ID: "ch_vic", Name: "victim"}

	if got := render.Lines(ev1, actor, snap); len(got) != 1 ||
		got[0] != "You buy a brass token for 5 marks." {
		t.Errorf("transaction actor view = %q", got)
	}
	if got := render.Lines(ev1, other, snap); len(got) != 1 ||
		got[0] != "alice buys a brass token from the broker." {
		t.Errorf("transaction room view = %q", got)
	}
	if got := render.Lines(ev2, actor, snap); len(got) != 1 ||
		got[0] != "You buy a brass token." {
		t.Errorf("acquired actor view = %q", got)
	}
	if got := render.Lines(ev2, other, snap); got != nil {
		t.Errorf("acquired room view = %q, want nothing (actor only)", got)
	}
}
