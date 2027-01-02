package engine

// C3 + C10 (owner-notes T08, locked decisions C3/C10): `look <x>` /
// `look at <x>` / `look at the <x>` / `examine <x>` describe a
// character, NPC, item or exit in the room. Characters match by the
// C10 three-way rule (CI prefix of the full name / name minus a
// leading a/an/the / any word in the name — commas ignored; two
// matches → `Which one: …?`); items by the C2 four-way match, the
// itemtype description alone (no `inspect` trade lines); direction
// and the D6b `in`-form keep their precedence; `examine` is the
// count-neutral look alias. Session-only: no event, no block. C10
// runs against the CURRENT shipped display names (renames not yet
// applied).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// c3Engine returns the fixture engine with the broker's chartype
// line appended (the fixture world ships no factor chartype — the
// append is local to the test engine, so seedNPCs and the create
// tests never see it) and alice's sink bound.
func c3Engine(t *testing.T, seed uint64) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Chartypes = append(e.world.Chartypes, content.Chartype{
		ID: "factor", Name: "the broker",
		Description: "The Exchange's broker. Buys brass tags. Does not fight.",
	})
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

// brokerLine is the shipped factor description (content/chartypes.json).
const brokerLine = "The Exchange's broker. Buys brass tags. Does not fight."

// TestC10CharNameHit tables the C10 three-way character match: the
// any-word branch (unreachable via the name prefixes), the article
// forms on both sides, comma ignoring on both sides (the full
// display-name arg, T146), case-insensitivity, and the non-hits
// (mid-word, wrong name, empty after the comma strip).
func TestC10CharNameHit(t *testing.T) {
	cases := []struct {
		arg, name string
		want      bool
	}{
		// Branch 3 — any word of the name, not a prefix of the
		// name or the name-minus-article.
		{"crawler", "a hot-aisle crawler", true},
		{"hand", "a cage hand", true},
		{"hot", "a hot-aisle crawler", true},
		// Branches 1+2 — raw and name-minus-leading-article.
		{"broker", "the broker", true},
		{"the broker", "the broker", true},
		{"cage", "a cage hand", true},
		{"cage hand", "a cage hand", true},
		{"the cage hand", "a cage hand", true}, // arg article optional too
		{"a", "a cage hand", true},             // raw prefix: every-a… as before
		// CI + commas ignored (C10) — the NAME side comma-strips on
		// the same rule (T146): the identical full-name arg (the
		// chip payload) resolves; short forms and word hits ride
		// unchanged.
		{"BROKER", "the broker", true},
		{"vic,", "victim", true},
		{"broker,", "the broker", true},
		{"Dex, the creator", "Dex, the creator", true},
		{"dex", "Dex, the creator", true},
		{"DEX, THE", "Dex, the creator", true},
		{"creator", "Dex, the creator", true},
		// Non-hits.
		{"aisle", "a hot-aisle crawler", false}, // mid-word, not word-start
		{"handy", "a cage hand", false},
		{"alice", "a road-tramp", false},
		{"De x", "Dex, the creator", false}, // shares no word/prefix
		{"dexter", "Dex, the creator", false},
		{"", "victim", false},
		{",,", "victim", false},
	}
	for _, tc := range cases {
		if got := charNameHit(tc.arg, tc.name); got != tc.want {
			t.Errorf("charNameHit(%q, %q) = %v, want %v", tc.arg, tc.name, got, tc.want)
		}
	}
}

// TestLookC3FormsExchange is the T08 acceptance in The Exchange: the
// four C3 forms all print the broker's chartype description; an
// any-word character hit and the two-match ambiguity follow C10;
// direction, bare look and the no-event rule hold.
func TestLookC3FormsExchange(t *testing.T) {
	e, sink := c3Engine(t, 113)

	for _, line := range []string{"look broker", "look at broker", "look at the broker", "examine broker"} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
			len(it.Lines) != 1 || it.Lines[0] != brokerLine {
			t.Errorf("%q = %+v, want the broker line alone", line, it)
		}
	}

	// C10 any-word: "hand" is not a prefix of "a cage hand" or of
	// "cage hand" — only the word branch reaches it. No description
	// is set on the character, so the listed form shows.
	e.st.Characters["ch_cage"] = &store.Character{ID: "ch_cage", Name: "a cage hand", Room: "exchange"}
	runLine(t, e, sink, "look hand")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != "a cage hand" {
		t.Errorf("look hand = %+v, want the listed form", it)
	}

	// Two matches → Which one: …? with the listed forms in CI order.
	e.st.Characters["ch_vic2"] = &store.Character{ID: "ch_vic2", Name: "victim two", Room: "exchange"}
	runLine(t, e, sink, "look vic")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "Which one: victim, victim two?" {
		t.Errorf("look vic (ambiguous) = %+v", it)
	}

	// Direction and bare look unchanged (D4 §3.11 / §5.5).
	runLine(t, e, sink, "look north")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "The way north leads to The Gate." {
		t.Errorf("look north = %+v", it)
	}
	runLine(t, e, sink, "look")
	if it := <-sink.C(); it.Refusal != "" || len(it.Lines) == 0 {
		t.Errorf("bare look = %+v, want the room block", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (look emits no event)", got)
	}
}

// TestLookC3ItemAndGlass covers the item branch (the description
// alone — no inspect trade lines — under the C2 shapes and the at
// strip) and the glass line: the exchange read-back where the
// looking glass exists, a refusal anywhere else (no scenery
// invented).
func TestLookC3ItemAndGlass(t *testing.T) {
	e, sink := c3Engine(t, 114)

	// Fixture token on the exchange ground under the shipped pairing.
	e.world.Itemtypes[0].Name = "a brass tag"
	e.world.Itemtypes[0].Description = "A stamped brass tag."
	e.st.Items[0].Holder = ""
	e.st.Items[0].Room = "exchange"
	for _, form := range []string{"look tag", "look brass tag", "look at the tag"} {
		runLine(t, e, sink, form)
		if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
			len(it.Lines) != 1 || it.Lines[0] != "A stamped brass tag." {
			t.Errorf("%q = %+v, want the item description alone", form, it)
		}
	}

	// The room's glass line: the §4.14.4 exchange read-back (the
	// fixture posts one notice).
	runLine(t, e, sink, "look glass")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != `On the looking glass: "post at six" — alice.` {
		t.Errorf("look glass (exchange) = %+v", it)
	}

	// No glass outside the exchange: fall through to the refusal.
	e.st.Characters["ch_aaa"].Room = "gate"
	runLine(t, e, sink, "look glass")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoItem {
		t.Errorf("look glass (gate) = %+v, want %q", it, verbs.RefusalNoItem)
	}
}
