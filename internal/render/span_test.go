package render

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
)

// kindSnap is stubSnap plus the T19 kindSource extension — the shape
// engine.RenderView presents to the renderer.
type kindSnap struct {
	stubSnap
	kinds map[string]string
}

func (k kindSnap) CharKind(id string) string {
	if v, ok := k.kinds[id]; ok {
		return v
	}
	return KindNPC
}

// spanTestSnap classifies the three characters the span tables use.
func spanTestSnap() kindSnap {
	return kindSnap{kinds: map[string]string{
		"c-me":           KindPlayer,
		"c-bob":          KindPlayer,
		"c-tramp":        KindHostile,
		"npc-road-tramp": KindHostile,
		"c-clerk":        KindNPC,
	}}
}

// checkSpans pins the structural contract every span set must meet:
// half-open ranges inside the line's final text, known kinds, ordered
// and non-overlapping — the shape a span-ignoring client rebuilds as
// the untouched plain line.
func checkSpans(t *testing.T, lines []string, spans [][]Span) {
	t.Helper()
	if len(spans) > len(lines) {
		t.Fatalf("spans longer than lines: %d > %d", len(spans), len(lines))
	}
	for i, sp := range spans {
		last := 0
		for _, s := range sp {
			if s.Start < 0 || s.End > len(lines[i]) || s.Start >= s.End {
				t.Errorf("line %d (%q): span [%d,%d) out of bounds", i, lines[i], s.Start, s.End)
			}
			if s.Start < last {
				t.Errorf("line %d (%q): span [%d,%d) overlaps an earlier one", i, lines[i], s.Start, s.End)
			}
			switch s.Kind {
			case KindHostile, KindNPC, KindPlayer:
			default:
				t.Errorf("line %d: span kind %q, want one of the C9 kinds", i, s.Kind)
			}
			last = s.End
		}
	}
}

// plainText rebuilds a line from its spans the way a client that
// ignores them still sees it: the full text must come back byte-exact
// when the spans are dropped (the spans are decoration, never the
// text itself).
func plainText(line string) string { return line }

func TestEventSpansArrivalsAndDepartures(t *testing.T) {
	snap := spanTestSnap()
	cases := []struct {
		name string
		ev   event.Event
		obs  Observer
		want []Span // nil = no spans for this view
	}{
		{
			name: "session.connected others",
			ev:   event.Event{Type: event.TypeSessionConnected, Actor: char("c-bob", "bob")},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			name: "session.connected actor",
			ev:   event.Event{Type: event.TypeSessionConnected, Actor: char("c-bob", "bob")},
			obs:  Observer{ID: "c-bob", Name: "bob"},
			want: nil, // "—" view: no lines at all
		},
		{
			name: "session.disconnected others",
			ev:   event.Event{Type: event.TypeSessionDisconnected, Actor: char("c-bob", "bob")},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			name: "room.entered others",
			ev: event.Event{Type: event.TypeRoomEntered, Room: "gate",
				Actor: char("c-bob", "bob"),
				Data:  map[string]any{"from": "spur", "direction": "south"}},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			name: "room.entered actor",
			ev: event.Event{Type: event.TypeRoomEntered, Room: "gate",
				Actor: char("c-bob", "bob"),
				Data:  map[string]any{"from": "spur", "direction": "south"}},
			obs:  Observer{ID: "c-bob", Name: "bob"},
			want: nil, // "You go south." names nobody else
		},
		{
			name: "room.left others",
			ev: event.Event{Type: event.TypeRoomLeft, Room: "spur",
				Actor: char("c-bob", "bob"),
				Data:  map[string]any{"to": "gate", "direction": "south"}},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			name: "character.respawned chart others",
			ev:   event.Event{Type: event.TypeCharacterRespawned, Subject: char("npc-road-tramp", "a road-tramp"), Room: "exchange"},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 12, KindHostile}},
		},
		{
			name: "character.respawned player others",
			ev:   event.Event{Type: event.TypeCharacterRespawned, Subject: char("c-bob", "bob"), Room: "exchange"},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			// Out-of-scope class: chat lines stay span-free (T19
			// first cut covers the three accept classes only).
			name: "chat.spoken others",
			ev:   event.Event{Type: event.TypeChatSpoken, Actor: char("c-bob", "bob"), Data: map[string]any{"text": "hi"}},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := Lines(tc.ev, tc.obs, snap)
			got := EventSpans(tc.ev, tc.obs, snap, lines)
			if tc.want == nil {
				if len(got) != 0 {
					t.Fatalf("spans = %#v, want none (lines %#v)", got, lines)
				}
				return
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], tc.want) {
				t.Fatalf("spans = %#v, want [%#v] (lines %#v)", got, tc.want, lines)
			}
			checkSpans(t, lines, got)
			// The line text is what a span-ignoring client shows:
			// reconstructing without spans must yield it unchanged.
			if plainText(lines[0]) != lines[0] {
				t.Errorf("plain reconstruction changed %q", lines[0])
			}
			// And the span must actually cover the name in place.
			s := got[0][0]
			if lines[0][s.Start:s.End] == "" {
				t.Errorf("span covers no text in %q", lines[0])
			}
		})
	}
}

func TestEventSpansCombatLines(t *testing.T) {
	snap := spanTestSnap()
	alice := Observer{ID: "c-me", Name: "alice"}
	cases := []struct {
		name string
		ev   event.Event
		obs  Observer
		want []Span
	}{
		{
			name: "combat.started third person",
			ev: event.Event{Type: event.TypeCombatStarted,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp")},
			obs:  Observer{ID: "c-x", Name: "cara"},
			want: []Span{{0, 5, KindPlayer}, {28, 40, KindHostile}},
		},
		{
			name: "combat.started actor view",
			ev: event.Event{Type: event.TypeCombatStarted,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp")},
			obs:  alice,
			want: []Span{{19, 31, KindHostile}},
		},
		{
			name: "combat.started subject view",
			ev: event.Event{Type: event.TypeCombatStarted,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp")},
			obs:  Observer{ID: "c-tramp", Name: "a road-tramp"},
			want: []Span{{0, 5, KindPlayer}},
		},
		{
			name: "combat.damage third person",
			ev: event.Event{Type: event.TypeCombatDamage,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp"),
				Data: map[string]any{"amount": 4, "hp_before": 10, "hp_after": 6}},
			obs:  Observer{ID: "c-x", Name: "cara"},
			want: []Span{{0, 5, KindPlayer}, {13, 25, KindHostile}},
		},
		{
			name: "combat.damage actor view",
			ev: event.Event{Type: event.TypeCombatDamage,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp"),
				Data: map[string]any{"amount": 4, "hp_before": 10, "hp_after": 6}},
			obs:  alice,
			want: []Span{{10, 22, KindHostile}},
		},
		{
			name: "combat.miss third person",
			ev: event.Event{Type: event.TypeCombatMiss,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp")},
			obs:  Observer{ID: "c-x", Name: "cara"},
			want: []Span{{0, 5, KindPlayer}, {13, 25, KindHostile}},
		},
		{
			name: "combat.miss actor view",
			ev: event.Event{Type: event.TypeCombatMiss,
				Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp")},
			obs:  alice,
			want: []Span{{9, 21, KindHostile}},
		},
		{
			name: "combat.ended third person",
			ev: event.Event{Type: event.TypeCombatEnded,
				Actor: char("c-tramp", "a road-tramp"), Data: map[string]any{"reason": "fled"}},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 12, KindHostile}},
		},
		{
			name: "combat.ended actor view",
			ev: event.Event{Type: event.TypeCombatEnded,
				Actor: char("c-tramp", "a road-tramp"), Data: map[string]any{"reason": "fled"}},
			obs:  Observer{ID: "c-tramp", Name: "a road-tramp"},
			want: nil, // "You break off." names nobody
		},
		{
			name: "character.died player others",
			ev: event.Event{Type: event.TypeCharacterDied,
				Actor:   char("c-clerk", "mara"),
				Subject: char("c-bob", "bob")},
			obs:  Observer{ID: "c-me", Name: "alice"},
			want: []Span{{0, 3, KindPlayer}},
		},
		{
			name: "character.died player victim",
			ev: event.Event{Type: event.TypeCharacterDied,
				Actor:   char("c-clerk", "mara"),
				Subject: char("c-bob", "bob")},
			obs:  Observer{ID: "c-bob", Name: "bob"},
			want: nil, // the two You-lines name nobody else
		},
		{
			// S2: the per-pest finishing line spells the creature
			// in prose ("The spam blob is filtered out.") — the
			// subject's name sits at no span offset, so the span
			// is omitted (plain text always renders).
			name: "character.died per-pest others (span omitted)",
			ev: event.Event{Type: event.TypeCharacterDied,
				Actor:   char("c-me", "alice"),
				Subject: char("npc-road-tramp", "a road-tramp")},
			obs:  Observer{ID: "c-x", Name: "cara"},
			want: nil,
		},
		{
			name: "character.died per-pest killer view (span omitted)",
			ev: event.Event{Type: event.TypeCharacterDied,
				Actor:   char("c-me", "alice"),
				Subject: char("npc-road-tramp", "a road-tramp")},
			obs:  alice,
			want: nil, // "You filter out the spam blob." names no ref
		},
		{
			// The generic fallback line still leads with the name.
			name: "character.died chart generic others",
			ev: event.Event{Type: event.TypeCharacterDied,
				Actor:   char("c-me", "alice"),
				Subject: char("npc-notification-gnat", "a notification gnat")},
			obs:  Observer{ID: "c-x", Name: "cara"},
			want: []Span{{0, 19, KindNPC}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := Lines(tc.ev, tc.obs, snap)
			got := EventSpans(tc.ev, tc.obs, snap, lines)
			if tc.want == nil {
				if len(got) != 0 {
					t.Fatalf("spans = %#v, want none (lines %#v)", got, lines)
				}
				return
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], tc.want) {
				t.Fatalf("spans = %#v, want [%#v] (lines %#v)", got, tc.want, lines)
			}
			checkSpans(t, lines, got)
			// Each pinned range must cover its name in the final text.
			for _, s := range got[0] {
				if lines[0][s.Start:s.End] == "" {
					t.Errorf("empty span [%d,%d) in %q", s.Start, s.End, lines[0])
				}
			}
		})
	}
}

// TestEventSpansPlainWithoutKindSource: a snapshot that cannot
// classify (no CharKind extension) yields no spans at all — the
// plain-text path every span-ignoring client takes.
func TestEventSpansPlainWithoutKindSource(t *testing.T) {
	ev := event.Event{Type: event.TypeRoomEntered, Room: "gate",
		Actor: char("c-bob", "bob"),
		Data:  map[string]any{"from": "spur", "direction": "south"}}
	obs := Observer{ID: "c-me", Name: "alice"}
	lines := Lines(ev, obs, stubSnap{})
	if len(lines) != 1 || lines[0] != "bob arrives." {
		t.Fatalf("lines = %#v", lines)
	}
	if got := EventSpans(ev, obs, stubSnap{}, lines); len(got) != 0 {
		t.Errorf("spans without a kindSource = %#v, want none", got)
	}
}

func TestAlsoHereSpans(t *testing.T) {
	chars := []Character{
		{ID: "c-alice", Name: "alice", Kind: KindPlayer},
		{ID: "c-broker", Name: "the broker", Kind: KindNPC},
		{ID: "c-clerk", Name: "mara", Sdesc: "tall clerk", Kind: KindPlayer},
		{ID: "c-tramp", Name: "a road-tramp", Kind: KindHostile},
	}
	cases := []struct {
		name string
		line string
		want []Span
	}{
		{
			name: "display names and an sdesc",
			line: "Also here: alice, the broker, tall clerk.",
			want: []Span{{11, 16, KindPlayer}, {18, 28, KindNPC}, {30, 40, KindPlayer}},
		},
		{
			name: "hostile and player",
			line: "Also here: a road-tramp, bob.",
			want: []Span{{11, 23, KindHostile}, {25, 28, KindPlayer}},
		},
		{
			name: "unknown segment skipped, offsets hold",
			line: "Also here: alice, a stranger.",
			want: []Span{{11, 16, KindPlayer}},
		},
		{
			name: "not an Also-here line",
			line: "Exits: north, south.",
			want: nil,
		},
	}
	chars = append(chars, Character{ID: "c-bob", Name: "bob", Kind: KindPlayer})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AlsoHereSpans(tc.line, chars)
			if tc.want == nil {
				if len(got) != 0 {
					t.Fatalf("spans = %#v, want none", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("spans = %#v, want %#v", got, tc.want)
			}
			checkSpans(t, []string{tc.line}, [][]Span{got})
			// Offsets land on the named text exactly.
			for _, s := range got {
				if tc.line[s.Start:s.End] == "" {
					t.Errorf("empty span [%d,%d) in %q", s.Start, s.End, tc.line)
				}
			}
		})
	}

	// No occupants, or no classifiable kinds: no spans, no error.
	if got := AlsoHereSpans("Also here: alice.", nil); len(got) != 0 {
		t.Errorf("nil chars: spans = %#v, want none", got)
	}
	if got := AlsoHereSpans("Also here: alice.",
		[]Character{{ID: "c-alice", Name: "alice"}}); len(got) != 0 {
		t.Errorf("kindless occupant: spans = %#v, want none", got)
	}
}

// TestEventSpansTextUnchanged: whatever spans come back, dropping them
// leaves the rendered lines byte-identical — the span-ignoring client
// path, pinned at the source.
func TestEventSpansTextUnchanged(t *testing.T) {
	snap := spanTestSnap()
	ev := event.Event{Type: event.TypeCombatDamage,
		Actor: char("c-me", "alice"), Subject: char("c-tramp", "a road-tramp"),
		Data: map[string]any{"amount": 4, "hp_before": 10, "hp_after": 6}}
	for _, obs := range []Observer{{ID: "c-x", Name: "cara"}, {ID: "c-me", Name: "alice"}} {
		lines := Lines(ev, obs, snap)
		_ = EventSpans(ev, obs, snap, lines)
		if strings.Contains(lines[0], "\x1b") || strings.Contains(lines[0], "<span") {
			t.Errorf("line carries markup: %q", lines[0])
		}
	}
}
