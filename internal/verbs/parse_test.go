package verbs

import (
	"strings"
	"testing"
)

// fakeResolver is the engine-shaped lookup the parser reads through.
type fakeResolver struct {
	carried []ItemRef
	ground  []ItemRef
	chars   []CharacterRef
	exits   map[string]string
}

func (f fakeResolver) Carried() []ItemRef         { return f.carried }
func (f fakeResolver) Ground() []ItemRef          { return f.ground }
func (f fakeResolver) Characters() []CharacterRef { return f.chars }
func (f fakeResolver) Exits() map[string]string   { return f.exits }

// sliceResolver mirrors the §1.4 slice room for parser tests.
func sliceResolver() fakeResolver {
	return fakeResolver{
		carried: []ItemRef{
			{ID: "i-1", Name: "a brass token", Itemtype: "brass-token"},
			{ID: "i-2", Name: "a bronze coin", Itemtype: "bronze-coin"},
		},
		ground: []ItemRef{
			{ID: "i-3", Name: "a rusty key", Itemtype: "rusty-key"},
		},
		chars: []CharacterRef{
			{ID: "c-1", Name: "a road-tramp"},
			{ID: "c-2", Name: "a toll-taker"},
			{ID: "c-3", Name: "Mara"},
		},
		exits: map[string]string{
			"north": "gate",
			"south": "exchange",
			"east":  "loop",
			"west":  "spur",
		},
	}
}

func mustParse(t *testing.T, line string, res Resolver) (Parsed, *Refusal) {
	t.Helper()
	p, ref := Default.Parse(line, res)
	return p, ref
}

func wantRefusal(t *testing.T, line string, res Resolver, want string) {
	t.Helper()
	_, ref := mustParse(t, line, res)
	if ref == nil {
		t.Fatalf("Parse(%q): no refusal, want %q", line, want)
	}
	if ref.Text != want {
		t.Errorf("Parse(%q) refusal = %q, want %q", line, ref.Text, want)
	}
}

func TestParseEmptyLineIsLook(t *testing.T) {
	for _, line := range []string{"", "   ", "\t"} {
		p, ref := mustParse(t, line, nil)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
		}
		if p.Verb.Name != "look" {
			t.Errorf("Parse(%q) verb = %q, want look", line, p.Verb.Name)
		}
	}
}

func TestParseUnknownWord(t *testing.T) {
	wantRefusal(t, "dance", nil, RefusalUnknown)
	wantRefusal(t, "north", nil, RefusalUnknown) // full directions are not verbs
	wantRefusal(t, "LOOKS", nil, RefusalUnknown)
}

func TestParseArityRefusals(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{"inventory now", RefusalNoArg},      // none + extra
		{"go", RefusalWord},                  // word missing
		{"go north south", RefusalExtraWord}, // word extra
		{"help look extra", RefusalExtraWord},
		{"say", RefusalNoText}, // text empty
		{"emote   ", RefusalNoText},
		{"get", RefusalNoItem},      // item empty
		{"attack", RefusalNoTarget}, // target empty
	}
	for _, tc := range cases {
		wantRefusal(t, tc.line, sliceResolver(), tc.want)
	}
}

func TestParseTextKeepsRestVerbatim(t *testing.T) {
	p, ref := mustParse(t, "say hello   there  friend", nil)
	if ref != nil {
		t.Fatalf("unexpected refusal %q", ref.Text)
	}
	if p.Verb.Name != "say" {
		t.Fatalf("verb = %q, want say", p.Verb.Name)
	}
	if p.Text != "hello   there  friend" {
		t.Errorf("text = %q, want verbatim remainder", p.Text)
	}

	p, ref = mustParse(t, "notice posted at six", nil)
	if ref != nil || p.Text != "posted at six" {
		t.Errorf("notice parse = %+v, refusal %v", p, ref)
	}
}

// D1 §3.8: leading-character shorthands bind after trim, before the
// first-word lookup; remainder verbatim, no closing quote stripped.
func TestParseLeadingShorthands(t *testing.T) {
	cases := []struct {
		line  string
		verb  string
		text  string
		posed bool
	}{
		{`"hello there`, "say", "hello there", false},
		{`:waves slowly`, "emote", "waves slowly", false},
		{`;s hat`, "emote", "s hat", true},
		// The remainder is verbatim: interior spaces and quotes
		// survive, nothing is stripped from either end beyond the
		// separator space after the character.
		{`"say "hi" now`, "say", `say "hi" now`, false},
		{`:  two spaces`, "emote", "two spaces", false},
		{`;s hat   today`, "emote", "s hat   today", true},
		// The shorthand wins over the first-word lookup: the line's
		// first word is never looked up, so the text may carry any
		// characters, including a verb name or a quote.
		{`":quoted`, "say", `:quoted`, false},
		{`"say this`, "say", "say this", false},
	}
	for _, tc := range cases {
		p, ref := mustParse(t, tc.line, nil)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", tc.line, ref.Text)
			continue
		}
		if p.Verb.Name != tc.verb {
			t.Errorf("Parse(%q) verb = %q, want %q", tc.line, p.Verb.Name, tc.verb)
		}
		if p.Text != tc.text {
			t.Errorf("Parse(%q) text = %q, want %q", tc.line, p.Text, tc.text)
		}
		if p.Posed != tc.posed {
			t.Errorf("Parse(%q) posed = %v, want %v", tc.line, p.Posed, tc.posed)
		}
	}
}

// A bare shorthand character, or whitespace only after it, is the
// existing text refusal — no new wording (D1 §3.8).
func TestParseShorthandEmptyRemainder(t *testing.T) {
	for _, line := range []string{`"`, `:`, `;`, `"   `, ":\t", "; \n", `"` + "\r\n"} {
		wantRefusal(t, line, nil, RefusalNoText)
	}
}

// D1 §3.8: `roll` is a word verb with empty Targets, so the word is
// optional by the §3.6 arity rule; extra words stay the parse-level
// word refusal.
func TestParseRollWordOptional(t *testing.T) {
	p, ref := mustParse(t, "roll", nil)
	if ref != nil {
		t.Fatalf("Parse(roll): unexpected refusal %q", ref.Text)
	}
	if p.Verb.Name != "roll" || p.Word != "" {
		t.Errorf("Parse(roll) = verb %q word %q, want roll/empty", p.Verb.Name, p.Word)
	}

	p, ref = mustParse(t, "roll 2d6", nil)
	if ref != nil {
		t.Fatalf("Parse(roll 2d6): unexpected refusal %q", ref.Text)
	}
	if p.Verb.Name != "roll" || p.Word != "2d6" {
		t.Errorf("Parse(roll 2d6) = verb %q word %q, want roll/2d6", p.Verb.Name, p.Word)
	}

	wantRefusal(t, "roll 2d6 extra", nil, RefusalExtraWord)
}

// D6b §4.15.5: get's from-form and look's in-form pass their raw
// text through for the handler; put (text) parses as usual and keeps
// the ordinary empty-remainder refusal — put is not in the
// empty-remainder carve-out.
func TestParseD6bPassThroughs(t *testing.T) {
	p, ref := mustParse(t, "get bread from satchel", nil)
	if ref != nil || p.Verb.Name != "get" || p.Text != "bread from satchel" || p.Item != nil {
		t.Errorf("get-from parse = %+v, refusal %v; want raw text pass-through", p, ref)
	}
	p, ref = mustParse(t, "take bread from satchel", nil)
	if ref != nil || p.Verb.Name != "get" || p.Text != "bread from satchel" {
		t.Errorf("take-from parse = %+v, refusal %v; want the get pass-through", p, ref)
	}
	p, ref = mustParse(t, "look in satchel", nil)
	if ref != nil || p.Verb.Name != "look" || p.Text != "in satchel" || p.Word != "" {
		t.Errorf("look-in parse = %+v, refusal %v; want raw text pass-through", p, ref)
	}

	// put: ordinary text verb — words parse, empty refuses.
	p, ref = mustParse(t, "put bread in satchel", nil)
	if ref != nil || p.Verb.Name != "put" || p.Text != "bread in satchel" {
		t.Errorf("put parse = %+v, refusal %v", p, ref)
	}
	wantRefusal(t, "put", nil, RefusalNoText)

	// `look in` with no container stays the ordinary word path.
	p, ref = mustParse(t, "look in", nil)
	if ref != nil || p.Word != "in" || p.Text != "" {
		t.Errorf("look in (bare) = %+v, refusal %v; want the word path", p, ref)
	}
}

// D4 §3.11: look is a word verb with an OPTIONAL word — bare look
// and `look <word>` parse (the handler resolves the word); extra
// words stay the word-shape refusal. The parser does not
// canonicalize look's word (no exit target): `look n` keeps "n".
func TestParseLookWordShape(t *testing.T) {
	p, ref := mustParse(t, "look", nil)
	if ref != nil || p.Verb.Name != "look" || p.Word != "" {
		t.Errorf("Parse(look) = %+v, refusal %v; want look with empty word", p, ref)
	}
	p, ref = mustParse(t, "look around", nil)
	if ref != nil || p.Word != "around" {
		t.Errorf("Parse(look around) = %+v, refusal %v; want word around", p, ref)
	}
	p, ref = mustParse(t, "look n", nil)
	if ref != nil || p.Word != "n" {
		t.Errorf("Parse(look n) = %+v, refusal %v; want word n", p, ref)
	}
	wantRefusal(t, "look a b", nil, RefusalExtraWord)
}

// D3 §3.10: describe and attr join away in the empty-remainder
// carve-out; profile is a word verb with an optional word (§3.6).
// The refusal stays for every other text verb.
func TestParseD3EmptyRemainderAndProfile(t *testing.T) {
	for _, line := range []string{"describe", "attr"} {
		p, ref := mustParse(t, line, nil)
		if ref != nil || p.Verb.Name != line || p.Text != "" {
			t.Errorf("Parse(%q) = %+v, refusal %v; want %s with empty text", line, p, ref, line)
		}
	}
	wantRefusal(t, "say", nil, RefusalNoText)
	wantRefusal(t, "emote   ", nil, RefusalNoText)
	wantRefusal(t, "notice", nil, RefusalNoText)

	p, ref := mustParse(t, "profile", nil)
	if ref != nil || p.Verb.Name != "profile" || p.Word != "" {
		t.Errorf("Parse(profile) = %+v, refusal %v; want profile with empty word", p, ref)
	}
	p, ref = mustParse(t, "profile bob", nil)
	if ref != nil || p.Word != "bob" {
		t.Errorf("Parse(profile bob) = %+v, refusal %v; want word bob", p, ref)
	}
	wantRefusal(t, "profile bob extra", nil, RefusalExtraWord)
}

// Q3a §9.3: `buy` joins the empty-remainder carve-out — bare `buy`
// parses with empty text (the handler lists broker stock); a phrase
// arrives verbatim as Text. Every other text verb keeps the refusal.
func TestParseBuyEmptyRemainder(t *testing.T) {
	p, ref := mustParse(t, "buy", nil)
	if ref != nil || p.Verb.Name != "buy" || p.Text != "" {
		t.Errorf("Parse(buy) = %+v, refusal %v; want buy with empty text", p, ref)
	}
	p, ref = mustParse(t, "buy brass token", nil)
	if ref != nil || p.Verb.Name != "buy" || p.Text != "brass token" {
		t.Errorf("Parse(buy brass token) = %+v, refusal %v; want text %q", p, ref, "brass token")
	}
	wantRefusal(t, "say", nil, RefusalNoText)
}

// broker-inspect card §2 (task 090): `inspect` is an ordinary text
// verb — a phrase reaches the handler verbatim (handler-side
// resolution; broker stock is in no parse-time pool), and bare
// `inspect` is NOT on the empty-remainder carve-out: the existing
// text-empty refusal stands.
func TestParseInspectTextShape(t *testing.T) {
	p, ref := mustParse(t, "inspect brass token", nil)
	if ref != nil || p.Verb.Name != "inspect" || p.Text != "brass token" {
		t.Errorf("Parse(inspect brass token) = %+v, refusal %v; want text %q", p, ref, "brass token")
	}
	wantRefusal(t, "inspect", nil, RefusalNoText)
	wantRefusal(t, "inspect   ", nil, RefusalNoText)
}

// D2 §3.9: `away` is the one text verb whose empty remainder parses
// (bare = clear); the text-empty refusal stays for say, emote and
// notice. ignore/unignore are word verbs with empty Targets — the
// word is optional at parse time (bare `ignore` lists).
func TestParseAwayEmptyAndWordOptional(t *testing.T) {
	p, ref := mustParse(t, "away", nil)
	if ref != nil || p.Verb.Name != "away" || p.Text != "" {
		t.Errorf("Parse(away) = %+v, refusal %v; want away with empty text", p, ref)
	}
	p, ref = mustParse(t, "away   ", nil)
	if ref != nil || p.Text != "" {
		t.Errorf("Parse(away   ) = %+v, refusal %v; want empty text", p, ref)
	}
	p, ref = mustParse(t, "away back later", nil)
	if ref != nil || p.Text != "back later" {
		t.Errorf("Parse(away back later) = %+v, refusal %v; want text %q", p, ref, "back later")
	}

	// The refusal rule is untouched for every other text verb.
	wantRefusal(t, "notice", nil, RefusalNoText)
	wantRefusal(t, "say", nil, RefusalNoText)
	wantRefusal(t, "emote   ", nil, RefusalNoText)

	// ignore / unignore: word optional, one word max.
	for _, line := range []string{"ignore", "unignore"} {
		p, ref := mustParse(t, line, nil)
		if ref != nil || p.Word != "" {
			t.Errorf("Parse(%q) = %+v, refusal %v; want empty word", line, p, ref)
		}
	}
	p, ref = mustParse(t, "ignore bob", nil)
	if ref != nil || p.Word != "bob" {
		t.Errorf("Parse(ignore bob) = %+v, refusal %v; want word bob", p, ref)
	}
	wantRefusal(t, "ignore bob cara", nil, RefusalExtraWord)
}

func TestParseGoDirections(t *testing.T) {
	res := sliceResolver()
	cases := map[string]string{
		"go north": "north",
		"go s":     "south",
		"n":        "north", // alias carries the direction
		"S":        "south",
		"go EAST":  "east",
		"go w":     "west",
		"e":        "east",
		"w":        "west",
	}
	for line, want := range cases {
		p, ref := mustParse(t, line, res)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Verb.Name != "go" {
			t.Errorf("Parse(%q) verb = %q, want go", line, p.Verb.Name)
		}
		if p.Word != want {
			t.Errorf("Parse(%q) direction = %q, want %q", line, p.Word, want)
		}
	}
}

func TestParseGoAnnouncedExitsOnly(t *testing.T) {
	res := sliceResolver()
	// Withdrawn or missing: the resolver only exposes announced exits,
	// so both arrive as a missing direction.
	wantRefusal(t, "go up", res, RefusalWord) // not a direction
	wantRefusal(t, "go", res, RefusalWord)    // direction missing
	delete(res.exits, "west")
	wantRefusal(t, "go west", res, RefusalNoExit)
	wantRefusal(t, "w", res, RefusalNoExit) // alias direction, no exit
	wantRefusal(t, "go north", nil, RefusalNoExit)
	wantRefusal(t, "n foo", res, RefusalExtraWord) // alias + extra words
}

func TestParseItemResolution(t *testing.T) {
	res := sliceResolver()

	// D4b: `get` resolves the ground pool only — a held copy never
	// blocks resolution (carried-first stays for drop/sell/use).
	cases := map[string]string{
		"get rusty":    "i-3", // ground, name prefix
		"get RUSTY":    "i-3", // slug prefix, case-insensitive
		"take rusty":   "i-3", // alias
		"take a rusty": "i-3",
	}
	for line, wantID := range cases {
		p, ref := mustParse(t, line, res)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Item == nil || p.Item.ID != wantID {
			t.Errorf("Parse(%q) item = %+v, want id %s", line, p.Item, wantID)
		}
	}

	// Held copies are not in reach for plain `get` (D4b): the
	// no-target refusal when nothing is in reach is unchanged.
	wantRefusal(t, "get a brass", res, RefusalNoItem)
	wantRefusal(t, "get BRASS", res, RefusalNoItem)
	wantRefusal(t, "take a bronze", res, RefusalNoItem)
	wantRefusal(t, "get sword", res, RefusalNoItem)
	wantRefusal(t, "get", res, RefusalNoItem)

	// drop/sell keep carried-first (unit grain is handler-side).
	p, ref := mustParse(t, "drop a brass", res)
	if ref != nil || p.Item == nil || p.Item.ID != "i-1" {
		t.Errorf("drop a brass = %+v, %v; want carried i-1", p.Item, ref)
	}
	p, ref = mustParse(t, "sell a bronze", res)
	if ref != nil || p.Item == nil || p.Item.ID != "i-2" {
		t.Errorf("sell a bronze = %+v, %v; want carried i-2", p.Item, ref)
	}

	// D4c: `all` after sell/drop sets the whole-supply qualifier and
	// resolves the remainder as the item (carried-first).
	p, ref = mustParse(t, "sell all brass", res)
	if ref != nil || !p.All || p.Item == nil || p.Item.ID != "i-1" {
		t.Errorf("sell all brass = %+v all=%v, %v; want carried i-1 with All", p.Item, p.All, ref)
	}
	p, ref = mustParse(t, "drop all bronze", res)
	if ref != nil || !p.All || p.Item == nil || p.Item.ID != "i-2" {
		t.Errorf("drop all bronze = %+v all=%v, %v; want carried i-2 with All", p.Item, p.All, ref)
	}
	// Same-itemtype matches collapse for `all` — N copies of one
	// itemtype are one answer, not an ambiguity.
	multi := fakeResolver{
		carried: []ItemRef{
			{ID: "i-1", Name: "a brass token", Itemtype: "brass-token"},
			{ID: "i-2", Name: "a brass token", Itemtype: "brass-token"},
			{ID: "i-9", Name: "a brass token", Itemtype: "brass-token"},
		},
		ground: []ItemRef{
			{ID: "i-3", Name: "a brass token", Itemtype: "brass-token"},
		},
	}
	p, ref = mustParse(t, "sell all brass", multi)
	if ref != nil || !p.All || p.Item == nil || p.Item.ID != "i-1" {
		t.Errorf("sell all multi = %+v all=%v, %v; want i-1, no ambiguity", p.Item, p.All, ref)
	}
	// Distinct itemtypes still refuse as ambiguous.
	two := fakeResolver{
		carried: []ItemRef{
			{ID: "i-1", Name: "a brass token", Itemtype: "brass-token"},
			{ID: "i-2", Name: "a bronze coin", Itemtype: "bronze-coin"},
		},
	}
	wantRefusal(t, "sell all a", two, "Which one: a brass token, a bronze coin?")
	// `all` is only a qualifier with an item after it (sell/drop
	// keep their no-target refusal; the floor-sweep form is get-only
	// and lives in TestParseGetAllGrammar below).
	wantRefusal(t, "sell all", res, RefusalNoItem)
	wantRefusal(t, "drop all", res, RefusalNoItem)
}

// §3.2 `get all` (live-test 2026-12-30): the `all` qualifier extends
// to get — bare sweep, ground-supply form, parsed AFTER the
// from-container check (the container form passes the phrase through,
// untouched); empty ground / no match / pack-only lookups refuse with
// the no-target refusal; `all` as a later word is not the qualifier.
func TestParseGetAllGrammar(t *testing.T) {
	floor := fakeResolver{
		ground: []ItemRef{
			{ID: "i-j1", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-j2", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-b1", Name: "a ball", Itemtype: "ball"},
		},
		carried: []ItemRef{
			{ID: "i-h1", Name: "a brass token", Itemtype: "brass-token"},
		},
	}

	// Bare sweep: All set, no Item — exactly that first word,
	// case-insensitive, and via the take alias.
	for _, line := range []string{"get all", "GET ALL", "take all"} {
		p, ref := mustParse(t, line, floor)
		if ref != nil || !p.All || p.Item != nil {
			t.Errorf("Parse(%q) = %+v all=%v, %v; want bare sweep (All, no item)",
				line, p.Item, p.All, ref)
		}
	}

	// Supply form: the itemtype's whole ground supply — first ground
	// copy resolved for identification (collapse), All set.
	p, ref := mustParse(t, "get all jumper", floor)
	if ref != nil || !p.All || p.Item == nil || p.Item.ID != "i-j1" {
		t.Errorf("get all jumper = %+v all=%v, %v; want i-j1 with All", p.Item, p.All, ref)
	}

	// Ground only (D4b): a held copy never feeds get's supply.
	wantRefusal(t, "get all brass", floor, RefusalNoItem)

	// Distinct itemtypes on the ground → the ambiguity refusal, one
	// representative per itemtype.
	wantRefusal(t, "get all a", floor, "Which one: a wool jumper, a ball?")

	// No match anywhere / empty ground → the no-target refusal.
	wantRefusal(t, "get all zzz", floor, RefusalNoItem)
	wantRefusal(t, "get all", fakeResolver{}, RefusalNoItem)
	wantRefusal(t, "get all brass", fakeResolver{}, RefusalNoItem)

	// Parsed AFTER the from-container check: `all … from
	// <container>` keeps the pass-through phrase (no All, no item
	// resolution at parse — the handler resolves it inside).
	p, ref = mustParse(t, "get all from bag", floor)
	if ref != nil || p.All || p.Item != nil || p.Text != "all from bag" {
		t.Errorf("get all from bag = %+v all=%v text=%q, %v; want the pass-through phrase",
			p.Item, p.All, p.Text, ref)
	}

	// `all` not the first word keeps the current resolution (plain
	// phrase match — no qualifier).
	p, ref = mustParse(t, "get ball", floor)
	if ref != nil || p.All || p.Item == nil || p.Item.ID != "i-b1" {
		t.Errorf("get ball = %+v all=%v, %v; want i-b1 plain resolution", p.Item, p.All, ref)
	}
}

// §3.3 same-itemtype collapse (live-test 2026-12-30): within the
// first pool that matches, several matches sharing ONE itemtype are
// not an ambiguity for a one-item command — first in pool order;
// distinct itemtypes still refuse `Which one: %s?` with one
// representative per itemtype. Applies to the shared get/drop/sell/
// use resolution path.
func TestParseSameItemtypeCollapse(t *testing.T) {
	res := fakeResolver{
		carried: []ItemRef{
			{ID: "i-h1", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-h2", Name: "a wool jumper", Itemtype: "jumper"},
		},
		ground: []ItemRef{
			{ID: "i-g1", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-g2", Name: "a wool jumper", Itemtype: "jumper"},
		},
	}
	// drop/sell/use: carried pool first → the first carried copy.
	for _, line := range []string{"drop a wool", "sell a wool", "use a wool"} {
		p, ref := mustParse(t, line, res)
		if ref != nil || p.Item == nil || p.Item.ID != "i-h1" {
			t.Errorf("Parse(%q) = %+v, %v; want the first carried copy i-h1", line, p.Item, ref)
		}
	}
	// get: ground pool only (D4b) → the first ground copy.
	p, ref := mustParse(t, "get a wool", res)
	if ref != nil || p.Item == nil || p.Item.ID != "i-g1" {
		t.Errorf("get a wool = %+v, %v; want the first ground copy i-g1", p.Item, ref)
	}

	// Distinct itemtypes in the matching pool still refuse — one
	// representative per itemtype, pool order (the refusal text is
	// unchanged for real cross-itemtype ties).
	tie := fakeResolver{
		ground: []ItemRef{
			{ID: "i-j1", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-j2", Name: "a wool jumper", Itemtype: "jumper"},
			{ID: "i-belt", Name: "a leather belt", Itemtype: "belt"},
		},
	}
	wantRefusal(t, "get a", tie, "Which one: a wool jumper, a leather belt?")
}

func TestParseTargetResolution(t *testing.T) {
	res := sliceResolver()

	p, ref := mustParse(t, "attack a road", res)
	if ref != nil {
		t.Fatalf("unexpected refusal %q", ref.Text)
	}
	if p.Target == nil || p.Target.Self || p.Target.Character.ID != "c-1" {
		t.Errorf("target = %+v, want c-1", p.Target)
	}

	p, ref = mustParse(t, "kill mara", res)
	if ref != nil || p.Target == nil || p.Target.Character.Name != "Mara" {
		t.Errorf("kill mara = %+v, %v", p.Target, ref)
	}

	wantRefusal(t, "attack a", res, "Which one: a road-tramp, a toll-taker?")
	wantRefusal(t, "attack nobody", res, RefusalNoTarget)
	// "self"/"me" is not allowed: attack Targets is character only.
	wantRefusal(t, "attack me", res, RefusalNoTarget)
	wantRefusal(t, "attack self", res, RefusalNoTarget)
}

// §3.3 article-strip (live-test 2026-12-30): pass 1 accepts the raw
// CI prefix OR the article-normalized prefix — leading "a "/"an "/"the "
// stripped from BOTH sides, never emptying — so `attack cage` resolves
// "a cage hand" while bare `attack a` keeps exactly today's
// every-`a…` ambiguity. Only the display-name pass moves: sdesc pass 2,
// self/me and every listed form stay byte-identical.
func TestParseTargetArticleStrip(t *testing.T) {
	res := fakeResolver{
		chars: []CharacterRef{
			{ID: "c-1", Name: "a cage hand"},
			{ID: "c-2", Name: "the boss"},
			{ID: "c-3", Name: "boss jones"},
			{ID: "c-4", Name: "a toll-taker"},
			{ID: "c-5", Name: "clara", Sdesc: "Tall Clerk"},
		},
	}

	// Unique hits: normalized (article-less arg), raw (article arg,
	// kept verbatim), and the arg's own article normalizing away.
	for line, wantID := range map[string]string{
		"attack cage":          "c-1", // the owner's ask
		"attack CAGE":          "c-1", // CI either way
		"attack a cage":        "c-1", // raw branch, unchanged
		"attack the cage hand": "c-1", // arg article strips too
	} {
		p, ref := mustParse(t, line, res)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Target == nil || p.Target.Self || p.Target.Character.ID != wantID {
			t.Errorf("Parse(%q) target = %+v, want %s", line, p.Target, wantID)
		}
	}

	// Normalized widening is deliberate ambiguity: `boss` legitimately
	// hits "the boss" and "boss jones"; the refusal lists the listed
	// forms (resolver order).
	wantRefusal(t, "attack boss", res, "Which one: the boss, boss jones?")

	// Bare `attack a`: the raw branch still matches every `a …` name
	// (the arg never normalizes to empty) and the normalized branch
	// adds nothing — the ambiguity list is exactly today's.
	wantRefusal(t, "attack a", res, "Which one: a cage hand, a toll-taker?")

	// Pass 2 (sdesc) untouched: no name hit, raw or normalized, so
	// the D12 word-prefix pass still resolves uniquely.
	p, ref := mustParse(t, "attack tall", res)
	if ref != nil {
		t.Fatalf("attack tall: unexpected refusal %q", ref.Text)
	}
	if p.Target == nil || p.Target.Character.ID != "c-5" {
		t.Errorf("attack tall = %+v, want c-5 (sdesc pass unchanged)", p.Target)
	}

	// The strip never empties (§3.3): a bare article stays put, so
	// the normalized branch can never collapse into an empty prefix.
	for in, want := range map[string]string{
		"a": "a", "an": "an", "the": "the",
		"a cage hand": "cage hand", "The Boss": "Boss",
		"Mara": "Mara", "anvil": "anvil",
	} {
		if got := stripArticle(in); got != want {
			t.Errorf("stripArticle(%q) = %q, want %q", in, got, want)
		}
	}
}

// Task 102 (owner direction 2026-12-30): `a` is an attack alias —
// `a <mob>` resolves through Lookup on the first word, then the
// unchanged whole-rest target path; bare `a` keeps the existing
// no-target refusal. `kill`/`attack` are untouched.
func TestParseAttackAliasA(t *testing.T) {
	res := fakeResolver{
		chars: []CharacterRef{
			{ID: "c-1", Name: "a cage hand"},
			{ID: "c-2", Name: "Mara"},
		},
	}

	// The owner's ask, end to end: `a cage` parses as attack and
	// resolves the target (article-strip pass 1 on the rest).
	p, ref := mustParse(t, "a cage", res)
	if ref != nil {
		t.Fatalf("a cage: unexpected refusal %q", ref.Text)
	}
	if p.Verb.Name != "attack" {
		t.Errorf("a cage verb = %q, want attack", p.Verb.Name)
	}
	if p.Target == nil || p.Target.Self || p.Target.Character.ID != "c-1" {
		t.Errorf("a cage target = %+v, want c-1 (a cage hand)", p.Target)
	}

	// Case-insensitive through the alias, like every other lookup.
	p, ref = mustParse(t, "A MARA", res)
	if ref != nil || p.Verb.Name != "attack" ||
		p.Target == nil || p.Target.Character.Name != "Mara" {
		t.Errorf("A MARA = %+v verb %q, %v; want attack on Mara", p.Target, p.Verb.Name, ref)
	}

	// Bare `a`: attack with no argument — the existing usage refusal.
	wantRefusal(t, "a", res, RefusalNoTarget)

	// The old spellings parse exactly as before.
	p, ref = mustParse(t, "kill cage", res)
	if ref != nil || p.Verb.Name != "attack" ||
		p.Target == nil || p.Target.Character.ID != "c-1" {
		t.Errorf("kill cage = %+v verb %q, %v; want attack on c-1", p.Target, p.Verb.Name, ref)
	}
	p, ref = mustParse(t, "attack cage", res)
	if ref != nil || p.Verb.Name != "attack" ||
		p.Target == nil || p.Target.Character.ID != "c-1" {
		t.Errorf("attack cage = %+v verb %q, %v; want attack on c-1", p.Target, p.Verb.Name, ref)
	}
}

// D12 §3.3: two-pass target matching — pass 1 is the CI display-name
// prefix and any name hit wins (sdesc not consulted); zero name hits
// runs pass 2, a CI word-prefix on sdesc. Ambiguity lists each match's
// listed form; characters without an sdesc never match pass 2.
func TestParseTargetSdescTwoPass(t *testing.T) {
	res := fakeResolver{
		chars: []CharacterRef{
			{ID: "c-1", Name: "talia"},
			{ID: "c-2", Name: "clara", Sdesc: "Tall Clerk"},
			{ID: "c-3", Name: "edith", Sdesc: "tall dwarf"},
			{ID: "c-4", Name: "gail", Sdesc: "night watch"},
			{ID: "c-5", Name: "bob"}, // no sdesc
		},
	}

	// Pass 1 beats pass 2: "tal" prefixes the name talia even though
	// two sdescs also carry a "tall" word.
	p, ref := mustParse(t, "attack tal", res)
	if ref != nil {
		t.Fatalf("attack tal: unexpected refusal %q", ref.Text)
	}
	if p.Target == nil || p.Target.Character.ID != "c-1" {
		t.Errorf("attack tal = %+v, want c-1 (name wins over sdesc)", p.Target)
	}

	// Zero name hits → sdesc word-prefix, unique: first word, second
	// word, and case-insensitively either way.
	for line, wantID := range map[string]string{
		"attack clerk": "c-2",
		"attack CLERK": "c-2",
		"attack dwarf": "c-3",
		"attack watch": "c-4", // word-prefix, not whole-sdesc
		"kill night":   "c-4",
	} {
		p, ref := mustParse(t, line, res)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Target == nil || p.Target.Character.ID != wantID {
			t.Errorf("Parse(%q) target = %+v, want %s", line, p.Target, wantID)
		}
	}

	// Ambiguity on pass 2 lists listed forms (sdesc, original case).
	wantRefusal(t, "attack tall", res, "Which one: Tall Clerk, tall dwarf?")

	// Pass 2 is word-start only: a mid-word fragment matches neither
	// a name nor an sdesc word, and a character without an sdesc is
	// never matched by pass 2.
	wantRefusal(t, "attack al", res, RefusalNoTarget)   // mid-word in "tall"
	wantRefusal(t, "attack ight", res, RefusalNoTarget) // mid-word in "night"
	wantRefusal(t, "attack ob", res, RefusalNoTarget)   // bob has no sdesc
	wantRefusal(t, "attack zzz", res, RefusalNoTarget)
}

// D12 §3.12: the sdesc verb's empty remainder is the show path (the
// §3.3 text-empty refusal stays for the other text verbs).
func TestParseSdescEmptyRemainder(t *testing.T) {
	p, ref := mustParse(t, "sdesc", nil)
	if ref != nil || p.Verb.Name != "sdesc" || p.Text != "" {
		t.Errorf("bare sdesc = %+v, refusal %v; want sdesc with empty text", p, ref)
	}
	p, ref = mustParse(t, "sdesc -", nil)
	if ref != nil || p.Text != "-" {
		t.Errorf("sdesc - = %+v, refusal %v; want text %q", p, ref, "-")
	}
	p, ref = mustParse(t, "sdesc   ", nil)
	if ref != nil || p.Text != "" {
		t.Errorf("sdesc(spaces) = %+v, refusal %v; want empty text", p, ref)
	}
	p, ref = mustParse(t, "sdesc tall clerk", nil)
	if ref != nil || p.Text != "tall clerk" {
		t.Errorf("sdesc set = %+v, refusal %v; want verbatim text", p, ref)
	}
	wantRefusal(t, "say", nil, RefusalNoText)
	wantRefusal(t, "notice", nil, RefusalNoText)
}

func TestParseSelfWhereAllowed(t *testing.T) {
	reg, err := New([]Verb{
		{Name: "consider", ArgShape: ArgTarget, Targets: []TargetKind{TargetCharacter, TargetSelf}, Guild: GuildSelf, Summary: "consider a character"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res := sliceResolver()

	for _, line := range []string{"consider me", "consider self", "consider SELF"} {
		p, ref := reg.Parse(line, res)
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Target == nil || !p.Target.Self {
			t.Errorf("Parse(%q) target = %+v, want self", line, p.Target)
		}
	}

	p, ref := reg.Parse("consider mara", res)
	if ref != nil || p.Target == nil || p.Target.Self || p.Target.Character.ID != "c-3" {
		t.Errorf("consider mara = %+v, %v", p.Target, ref)
	}
}

func TestParseHelpTopics(t *testing.T) {
	// Bare help: §3.2 no-argument listing, no refusal.
	p, ref := mustParse(t, "help", nil)
	if ref != nil || p.Verb.Name != "help" || p.Word != "" {
		t.Errorf("bare help = %+v, %v", p, ref)
	}
	p, ref = mustParse(t, "?", nil)
	if ref != nil || p.Verb.Name != "help" {
		t.Errorf("? = %+v, %v", p, ref)
	}
	p, ref = mustParse(t, "help go", nil)
	if ref != nil || p.Word != "go" {
		t.Errorf("help go = %+v, %v", p, ref)
	}
	p, ref = mustParse(t, "help L", nil)
	if ref != nil || p.Word != "L" {
		t.Errorf("help L = %+v, %v", p, ref)
	}
}

func TestParseLookupCaseInsensitive(t *testing.T) {
	for _, line := range []string{"LOOK", "LoOk", "INVENTORY", "Take rusty", "HP", "QUIT"} {
		p, ref := mustParse(t, line, sliceResolver())
		if ref != nil {
			t.Errorf("Parse(%q): unexpected refusal %q", line, ref.Text)
			continue
		}
		if p.Verb.Name == "" {
			t.Errorf("Parse(%q): empty verb", line)
		}
	}
}

func TestParseRefusalsAreReturnedValues(t *testing.T) {
	// A refusal comes back as *Refusal — a value for the actor's
	// session, not an event and not a panic.
	_, ref := mustParse(t, "bogus", nil)
	if ref == nil {
		t.Fatal("want refusal")
	}
	if _, isErr := any(ref).(error); !isErr {
		t.Error("refusal should interoperate with error")
	}
	if !strings.Contains(ref.Error(), "don't know") {
		t.Errorf("Error() = %q", ref.Error())
	}
}

func TestParseNoMutation(t *testing.T) {
	res := sliceResolver()
	before := len(res.chars) + len(res.carried) + len(res.ground) + len(res.exits)
	Default.Parse("get a brass", res)
	Default.Parse("attack a road", res)
	Default.Parse("n", res)
	after := len(res.chars) + len(res.carried) + len(res.ground) + len(res.exits)
	if before != after {
		t.Errorf("resolver state changed: %d -> %d", before, after)
	}
}
