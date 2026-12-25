package verbs

import (
	"reflect"
	"testing"
)

// wantTable pins the §3.2 slice table — names, aliases, shapes,
// targets, guilds and summaries are the contract.
var wantTable = []Verb{
	{Name: "look", Aliases: []string{"l"}, ArgShape: ArgNone, Guild: GuildMovement, Summary: "look around the room"},
	{Name: "go", Aliases: []string{"n", "s", "e", "w"}, ArgShape: ArgWord, Targets: []TargetKind{TargetExit}, Guild: GuildMovement, Summary: "walk through an exit"},
	{Name: "say", ArgShape: ArgText, Guild: GuildTalk, Summary: "speak to the room"},
	{Name: "emote", ArgShape: ArgText, Guild: GuildTalk, Summary: "perform an action"},
	{Name: "notice", ArgShape: ArgText, Guild: GuildTalk, Summary: "post a notice on the looking glass"},
	{Name: "inventory", Aliases: []string{"i"}, ArgShape: ArgNone, Guild: GuildItems, Summary: "list what you carry"},
	{Name: "get", Aliases: []string{"take"}, ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "pick up an item"},
	{Name: "drop", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "put an item on the ground"},
	{Name: "attack", Aliases: []string{"kill"}, ArgShape: ArgTarget, Targets: []TargetKind{TargetCharacter}, Guild: GuildCombat, Summary: "fight a character in the room"},
	{Name: "flee", ArgShape: ArgNone, Guild: GuildCombat, Summary: "leave a fight"},
	{Name: "status", Aliases: []string{"hp"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "show your condition"},
	{Name: "help", Aliases: []string{"?"}, ArgShape: ArgWord, Guild: GuildSelf, Summary: "list verbs, or one verb's usage"},
	{Name: "sell", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildTrade, Summary: "sell an item to the broker"},
	{Name: "list", ArgShape: ArgNone, Guild: GuildTrade, Summary: "see what the broker buys"},
	{Name: "who", ArgShape: ArgNone, Guild: GuildSocial, Summary: "list attached characters"},
	{Name: "quit", ArgShape: ArgNone, Guild: GuildSelf, Summary: "end the session"},
}

func TestSliceTableMatchesDoc(t *testing.T) {
	if len(wantTable) != 16 {
		t.Fatalf("wantTable has %d entries, §3.2 defines 16", len(wantTable))
	}
	got := Default.Verbs()
	if len(got) != 16 {
		t.Fatalf("Default has %d verbs, want 16", len(got))
	}
	for i, w := range wantTable {
		g := got[i]
		if g.Name != w.Name {
			t.Errorf("verb[%d] name = %q, want %q", i, g.Name, w.Name)
		}
		if !reflect.DeepEqual(g.Aliases, w.Aliases) && !(len(g.Aliases) == 0 && len(w.Aliases) == 0) {
			t.Errorf("%s: aliases = %v, want %v", w.Name, g.Aliases, w.Aliases)
		}
		if g.ArgShape != w.ArgShape {
			t.Errorf("%s: ArgShape = %q, want %q", w.Name, g.ArgShape, w.ArgShape)
		}
		if !reflect.DeepEqual(g.Targets, w.Targets) && !(len(g.Targets) == 0 && len(w.Targets) == 0) {
			t.Errorf("%s: Targets = %v, want %v", w.Name, g.Targets, w.Targets)
		}
		if g.Guild != w.Guild {
			t.Errorf("%s: Guild = %q, want %q", w.Name, g.Guild, w.Guild)
		}
		if g.Summary != w.Summary {
			t.Errorf("%s: Summary = %q, want %q", w.Name, g.Summary, w.Summary)
		}
	}
}

func TestEveryVerbHasSummaryAndGuild(t *testing.T) {
	for _, v := range Default.Verbs() {
		if v.Summary == "" {
			t.Errorf("%s: empty Summary", v.Name)
		}
		if v.Guild == "" {
			t.Errorf("%s: empty Guild", v.Name)
		}
	}
}

func TestNoneShapeHasEmptyTargets(t *testing.T) {
	for _, v := range Default.Verbs() {
		if v.ArgShape == ArgNone && len(v.Targets) != 0 {
			t.Errorf("%s: ArgShape none but Targets = %v", v.Name, v.Targets)
		}
	}
}

func TestLookupNameAndAliasCaseInsensitive(t *testing.T) {
	cases := map[string]string{
		"look": "look", "l": "look", "LOOK": "look", "L": "look",
		"go": "go", "n": "go", "N": "go", "s": "go", "e": "go", "w": "go",
		"inventory": "inventory", "i": "inventory", "I": "inventory",
		"get": "get", "take": "get", "TAKE": "get",
		"attack": "attack", "kill": "attack",
		"status": "status", "hp": "status",
		"help": "help", "?": "help",
	}
	for in, want := range cases {
		v, ok := Default.Lookup(in)
		if !ok {
			t.Errorf("Lookup(%q): not found", in)
			continue
		}
		if v.Name != want {
			t.Errorf("Lookup(%q) = %q, want %q", in, v.Name, want)
		}
	}
	if _, ok := Default.Lookup("north"); ok {
		t.Error("Lookup(north): full directions are not verbs or aliases")
	}
	if _, ok := Default.Lookup("bogus"); ok {
		t.Error("Lookup(bogus): unknown word must not resolve")
	}
}

func TestDuplicateNameFails(t *testing.T) {
	dup := append([]Verb{}, wantTable...)
	dup = append(dup, Verb{Name: "look", ArgShape: ArgNone, Guild: GuildSelf, Summary: "dup"})
	if _, err := New(dup); err == nil {
		t.Fatal("New with duplicate name: want error, got nil (no last-wins)")
	}
}

func TestDuplicateAliasFails(t *testing.T) {
	// Alias colliding with another verb's name.
	collideName := []Verb{
		{Name: "go", Aliases: []string{"look"}, ArgShape: ArgWord, Guild: GuildMovement, Summary: "x"},
		{Name: "look", ArgShape: ArgNone, Guild: GuildMovement, Summary: "y"},
	}
	if _, err := New(collideName); err == nil {
		t.Fatal("alias colliding with a name: want error, got nil")
	}

	// Alias colliding with another verb's alias.
	collideAlias := []Verb{
		{Name: "go", Aliases: []string{"x"}, ArgShape: ArgWord, Guild: GuildMovement, Summary: "x"},
		{Name: "say", Aliases: []string{"X"}, ArgShape: ArgText, Guild: GuildTalk, Summary: "y"},
	}
	if _, err := New(collideAlias); err == nil {
		t.Fatal("alias colliding with an alias: want error, got nil")
	}

	// Alias duplicating its own name.
	selfDup := []Verb{
		{Name: "go", Aliases: []string{"go"}, ArgShape: ArgWord, Guild: GuildMovement, Summary: "x"},
	}
	if _, err := New(selfDup); err == nil {
		t.Fatal("alias duplicating own name: want error, got nil")
	}
}

func TestDefaultIsIndexedAndUnchanged(t *testing.T) {
	if Default == nil {
		t.Fatal("Default is nil")
	}
	// Lookup returns a copy of the entry, not a shared mutable alias slice.
	v, _ := Default.Lookup("go")
	v.Aliases[0] = "mutated"
	again, _ := Default.Lookup("go")
	if again.Aliases[0] != "n" {
		t.Error("Lookup exposes the registry's internal alias slice")
	}
}
