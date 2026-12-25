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
		{"look around", RefusalNoArg},        // none + extra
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

	// Carried first, then ground; display name or slug prefix; case-insensitive.
	cases := map[string]string{
		"get a brass":   "i-1", // name prefix, carried
		"get BRASS":     "i-1", // slug prefix, case-insensitive
		"get rusty":     "i-3", // ground only after carried misses
		"take a bronze": "i-2",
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

	// Carried wins over ground: "a rusty key" also exists on the ground
	// but a carried match is resolved first — ambiguity is judged per
	// pool, carried pool first.
	wantRefusal(t, "get a", res, "Which one: a brass token, a bronze coin?")
	wantRefusal(t, "get sword", res, RefusalNoItem)
	wantRefusal(t, "get", res, RefusalNoItem)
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
	for _, line := range []string{"LOOK", "LoOk", "INVENTORY", "Take a brass", "HP", "QUIT"} {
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
