package engine

// Inspect verb (broker-inspect card §2, task 090): three-pool
// handler-side resolution (carried → ground → broker stock while the
// broker is present), the §5.7 three-line / one-line output, all
// refusals existing strings, session-only Lines — no event, no dirty,
// no state change. Counts ride the registry pins (41 verbs / 30 event
// types).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// brassTokenLines is §5.7's three-line shape for the fixture's
// brass-token (value 5, no authored price → equal numbers).
var brassTokenLines = []string{
	"d",
	"The broker buys it for 5 marks.",
	"The broker sells it for 5 marks.",
}

func wantInspectLines(t *testing.T, out Outcome, want []string) {
	t.Helper()
	if out.Refusal != "" {
		t.Fatalf("Refusal = %q, want lines %q", out.Refusal, want)
	}
	if len(out.Lines) != len(want) {
		t.Fatalf("Lines = %q, want %q", out.Lines, want)
	}
	for i, l := range want {
		if out.Lines[i] != l {
			t.Errorf("Lines[%d] = %q, want %q", i, out.Lines[i], l)
		}
	}
	if len(out.Events) != 0 {
		t.Errorf("Events = %d, want 0 (session-only)", len(out.Events))
	}
	if out.Dirty {
		t.Error("Dirty = true, want false (no state write)")
	}
}

// Held instance: description + buys 5 + sells 5 (manual gate 1), and
// the handler touches no state.
func TestInspectHeldInstance(t *testing.T) {
	e := newTestEngine(901)
	e.st.Items = append(e.st.Items, store.Item{ID: "i_held", Itemtype: "brass-token", Holder: "ch_aaa"})
	before := len(e.st.Items)
	marks := e.st.Characters["ch_aaa"].Marks

	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	wantInspectLines(t, out, brassTokenLines)

	if len(e.st.Items) != before || e.st.Characters["ch_aaa"].Marks != marks {
		t.Error("inspect mutated state (items or marks)")
	}
}

// Ground instance in the actor's room resolves before stock.
func TestInspectGroundInstance(t *testing.T) {
	e := newTestEngine(902)
	e.st.Items = append(e.st.Items, store.Item{ID: "i_floor", Itemtype: "brass-token", Room: "exchange"})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	wantInspectLines(t, out, brassTokenLines)
}

// No instance anywhere: broker present → the offered stock pool
// resolves (handleBuy's rule); broker absent → not-found.
func TestInspectBrokerStockPool(t *testing.T) {
	e := newTestEngine(903)
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	wantInspectLines(t, out, brassTokenLines)

	e.st.Characters["ch_aaa"].Room = "gate" // no broker
	out = e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	if out.Refusal != verbs.RefusalNoItem {
		t.Errorf("stock-only phrase away from broker: Refusal = %q, want %q", out.Refusal, verbs.RefusalNoItem)
	}
}

// keepalive proves the price-else-value sells line (buys 5 / sells 10,
// manual gate 2) via the stock pool.
func TestInspectStockPriceElseValue(t *testing.T) {
	e := newTestEngine(904)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "keepalive", Name: "a keepalive",
		Description: "A kit that keeps you alive.", Value: 5, Price: 10,
	})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "keepalive"})
	wantInspectLines(t, out, []string{
		"A kit that keeps you alive.",
		"The broker buys it for 5 marks.",
		"The broker sells it for 10 marks.",
	})
}

// Card not-gate ruling: away from the broker, a resolved instance
// still shows the trade lines — they are static itemtype facts.
func TestInspectBrokerAbsentStillShowsTradeLines(t *testing.T) {
	e := newTestEngine(905)
	e.st.Items = append(e.st.Items, store.Item{ID: "i_held", Itemtype: "brass-token", Holder: "ch_aaa"})
	e.st.Characters["ch_aaa"].Room = "gate"
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	wantInspectLines(t, out, brassTokenLines)
}

// Non-offered ware (value ≤ 0): the description line alone, no trade
// lines — broker present or not.
func TestInspectNonOfferedDescriptionOnly(t *testing.T) {
	e := newTestEngine(906)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "dud", Name: "a dud", Description: "Nothing useful.", Value: 0,
	})
	e.st.Items = append(e.st.Items, store.Item{ID: "i_dud", Itemtype: "dud", Holder: "ch_aaa"})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "dud"})
	wantInspectLines(t, out, []string{"Nothing useful."})

	e.st.Characters["ch_aaa"].Room = "gate"
	out = e.handleInspect("ch_aaa", verbs.Parsed{Text: "dud"})
	wantInspectLines(t, out, []string{"Nothing useful."})
}

// All-existing refusals: unknown → not-found; bare → no-words;
// several offered matches in the stock pool → Which one (names in
// content order).
func TestInspectRefusals(t *testing.T) {
	e := newTestEngine(907)
	if out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "zzz"}); out.Refusal != verbs.RefusalNoItem {
		t.Errorf("unknown: Refusal = %q, want %q", out.Refusal, verbs.RefusalNoItem)
	}
	if out := e.handleInspect("ch_aaa", verbs.Parsed{}); out.Refusal != verbs.RefusalNoText {
		t.Errorf("bare: Refusal = %q, want %q", out.Refusal, verbs.RefusalNoText)
	}

	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "brass-tag", Name: "a brass tag", Description: "d2", Value: 8,
	})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "brass"})
	want := "Which one: a brass token, a brass tag?"
	if out.Refusal != want {
		t.Errorf("ambiguous: Refusal = %q, want %q", out.Refusal, want)
	}
}

// An instance beats stock at the same phrase: the pack copy resolves
// first even though the stock pool — which would be ambiguous between
// the token and the tag — is never consulted.
func TestInspectInstanceBeatsStock(t *testing.T) {
	e := newTestEngine(908)
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "brass-tag", Name: "a brass tag", Description: "d2", Value: 8,
	})
	e.st.Items = append(e.st.Items, store.Item{ID: "i_held", Itemtype: "brass-token", Holder: "ch_aaa"})
	out := e.handleInspect("ch_aaa", verbs.Parsed{Text: "a brass"})
	wantInspectLines(t, out, brassTokenLines)
}
