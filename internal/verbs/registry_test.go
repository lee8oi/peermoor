package verbs

import (
	"reflect"
	"testing"
)

// wantTable pins the §3.2 slice table — names, aliases, shapes,
// targets, guilds and summaries are the contract.
var wantTable = []Verb{
	{Name: "look", Aliases: []string{"l", "examine"}, ArgShape: ArgWord, Guild: GuildMovement, Summary: "look around the room, or at a keyword or exit"},
	{Name: "go", Aliases: []string{"n", "s", "e", "w"}, ArgShape: ArgWord, Targets: []TargetKind{TargetExit}, Guild: GuildMovement, Summary: "walk through an exit"},
	{Name: "say", ArgShape: ArgText, Guild: GuildTalk, Summary: "speak to the room"},
	{Name: "emote", ArgShape: ArgText, Guild: GuildTalk, Summary: "perform an action"},
	{Name: "notice", ArgShape: ArgText, Guild: GuildTalk, Summary: "post a notice on the looking glass"},
	{Name: "whisper", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildTalk, Summary: "whisper to a character in the room"},
	{Name: "page", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildSocial, Summary: "page a character anywhere"},
	{Name: "block", ArgShape: ArgNone, Guild: GuildSocial, Summary: "stop taking pages"},
	{Name: "unblock", ArgShape: ArgNone, Guild: GuildSocial, Summary: "start taking pages again"},
	{Name: "channel", ArgShape: ArgText, Guild: GuildSocial, Summary: "join, leave, or list channels"},
	{Name: "mail", ArgShape: ArgText, Guild: GuildSocial, Summary: "list, read, or send player mail"},
	{Name: "sdesc", ArgShape: ArgText, Guild: GuildSelf, Summary: "set or show your short description"},
	{Name: "inventory", Aliases: []string{"i", "inv"}, ArgShape: ArgNone, Guild: GuildItems, Summary: "list what you carry"},
	{Name: "get", Aliases: []string{"take"}, ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "pick up an item"},
	{Name: "drop", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "put an item on the ground"},
	{Name: "clear", HiddenAliases: []string{"attack", "kill", "a", "k"}, ArgShape: ArgTarget, Targets: []TargetKind{TargetCharacter}, Guild: GuildCombat, Summary: "clear a pest in the room"},
	{Name: "flee", ArgShape: ArgNone, Guild: GuildCombat, Summary: "leave a fight"},
	{Name: "status", Aliases: []string{"hp"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "show your condition"},
	{Name: "help", Aliases: []string{"?"}, ArgShape: ArgWord, Guild: GuildSelf, Summary: "list verbs, or one verb's usage"},
	{Name: "sell", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildTrade, Summary: "sell an item to the broker"},
	{Name: "list", ArgShape: ArgNone, Guild: GuildTrade, Summary: "see what the broker buys and sells"},
	{Name: "buy", ArgShape: ArgText, Guild: GuildTrade, Summary: "buy an item from the broker"},
	{Name: "who", ArgShape: ArgNone, Guild: GuildSocial, Summary: "list attached characters"},
	{Name: "quit", ArgShape: ArgNone, Guild: GuildSelf, Summary: "end the session"},
	{Name: "roll", ArgShape: ArgWord, Guild: GuildSelf, Summary: "roll dice"},
	{Name: "away", ArgShape: ArgText, Guild: GuildSocial, Summary: "set or clear your away message"},
	{Name: "ignore", ArgShape: ArgWord, Guild: GuildSocial, Summary: "ignore a character's speech"},
	{Name: "unignore", ArgShape: ArgWord, Guild: GuildSocial, Summary: "stop ignoring a character"},
	{Name: "describe", ArgShape: ArgText, Guild: GuildSelf, Summary: "set or show your description"},
	{Name: "attr", ArgShape: ArgText, Guild: GuildSelf, Summary: "set, show or list your attributes"},
	{Name: "profile", ArgShape: ArgWord, Guild: GuildSelf, Summary: "show a character's profile sheet"},
	{Name: "time", ArgShape: ArgNone, Guild: GuildSelf, Summary: "show the world clock"},
	{Name: "use", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "consume a consumable in your pack"},
	{Name: "put", ArgShape: ArgText, Guild: GuildItems, Summary: "put <item> in <container>"},
	{Name: "open", ArgShape: ArgWord, Guild: GuildMovement, Summary: "open a door in the room"},
	{Name: "close", ArgShape: ArgWord, Guild: GuildMovement, Summary: "close a door in the room"},
	{Name: "lock", ArgShape: ArgWord, Guild: GuildMovement, Summary: "lock a keyed door"},
	{Name: "unlock", ArgShape: ArgWord, Guild: GuildMovement, Summary: "unlock a keyed door with its key"},
	{Name: "pick", ArgShape: ArgWord, Guild: GuildMovement, Summary: "pick a lock — always refused"},
	{Name: "abandon", ArgShape: ArgText, Guild: GuildSelf, Summary: "abandon an accepted commission"},
	{Name: "inspect", ArgShape: ArgText, Guild: GuildItems, Summary: "examine an item — description and value"},
	{Name: "talk", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildTalk, Summary: "talk to a character, or ask about a topic"},
	{Name: "quests", Aliases: []string{"commissions"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "list accepted commissions and each one's next step"},
}

func TestSliceTableMatchesDoc(t *testing.T) {
	if len(wantTable) != 43 {
		t.Fatalf("wantTable has %d entries, §3.2 defines 43", len(wantTable))
	}
	got := Default.Verbs()
	if len(got) != 43 {
		t.Fatalf("Default has %d verbs, want 43", len(got))
	}
	for i, w := range wantTable {
		g := got[i]
		if g.Name != w.Name {
			t.Errorf("verb[%d] name = %q, want %q", i, g.Name, w.Name)
		}
		if !reflect.DeepEqual(g.Aliases, w.Aliases) && !(len(g.Aliases) == 0 && len(w.Aliases) == 0) {
			t.Errorf("%s: aliases = %v, want %v", w.Name, g.Aliases, w.Aliases)
		}
		if !reflect.DeepEqual(g.HiddenAliases, w.HiddenAliases) && !(len(g.HiddenAliases) == 0 && len(w.HiddenAliases) == 0) {
			t.Errorf("%s: hidden aliases = %v, want %v", w.Name, g.HiddenAliases, w.HiddenAliases)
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
		"inv": "inventory", "INV": "inventory",
		"get": "get", "take": "get", "TAKE": "get",
		"attack": "clear", "kill": "clear",
		"a": "clear", "A": "clear", "k": "clear", "K": "clear",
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

// TestLookupUniqueNamePrefix is the C5 registry-level contract: exact
// name/alias first, then a unique verb-name prefix; two-or-more name
// hits fail; aliases are never prefix-matched.
func TestLookupUniqueNamePrefix(t *testing.T) {
	ok := map[string]string{
		"stat":   "status",
		"sta":    "status",
		"invent": "inventory",
		"tim":    "time",
		"fle":    "flee",
		"at":     "attr", // attack renamed to clear: "at" now uniquely prefixes attr
	}
	for in, want := range ok {
		v, found := Default.Lookup(in)
		if !found {
			t.Errorf("Lookup(%q): not found (want unique prefix %q)", in, want)
			continue
		}
		if v.Name != want {
			t.Errorf("Lookup(%q) = %q, want %q", in, v.Name, want)
		}
	}

	// Exact wins: alias hit before any prefix reading.
	exact := map[string]string{"inv": "inventory", "i": "inventory", "a": "clear", "l": "look"}
	for in, want := range exact {
		v, found := Default.Lookup(in)
		if !found || v.Name != want {
			t.Errorf("Lookup(%q) = %q,%v; want exact %q", in, v.Name, found, want)
		}
	}

	// Ambiguous prefixes fail (not guessed). Real collisions:
	// in=inventory+inspect, lo=look+lock, c=clear+close+channel,
	// d=drop+describe, b=block+buy, p=page+…, … ("at" now uniquely
	// prefixes attr — attack renamed to clear).
	for _, in := range []string{"in", "lo", "cl", "un", "d", "c", "b", "p"} {
		if v, ok := Default.Lookup(in); ok {
			t.Errorf("Lookup(%q) = %q, want fail (ambiguous verb-name prefix)", in, v.Name)
		}
	}

	// Not verb-name prefixes: full directions and junk stay unknown.
	for _, in := range []string{"north", "bogus", "xyzzy"} {
		if _, ok := Default.Lookup(in); ok {
			t.Errorf("Lookup(%q): must not resolve", in)
		}
	}
}

// TestSuggestEditDistance pins the C4 Suggest helper: Damerau
// (OSA) distance ≤2 over names, aliases and full directions;
// threshold edges at 2 (hit) and 3 (miss); deterministic ties.
func TestSuggestEditDistance(t *testing.T) {
	hits := map[string]string{
		"norht":     "north",     // transposition, Damerau 1
		"inventroy": "inventory", // transposition, Damerau 1
		"LOOKS":     "look",      // case-insensitive, distance 1
		"inventr":   "inventory", // distance 2
		"norhtx":    "north",     // distance 2
	}
	for in, want := range hits {
		got, ok := Default.Suggest(in)
		if !ok {
			t.Errorf("Suggest(%q): no hit, want %q", in, want)
			continue
		}
		if got != want {
			t.Errorf("Suggest(%q) = %q, want %q", in, got, want)
		}
	}

	misses := []string{"xyzzy", "dance", "bogus", "qqqq", "abcd"}
	for _, in := range misses {
		if got, ok := Default.Suggest(in); ok {
			t.Errorf("Suggest(%q) = %q, want no hit (distance ≥3)", in, got)
		}
	}

	// UnknownRefusal formats both C4 message shapes.
	if g := Default.UnknownRefusal("xyzzy"); g != RefusalUnknown {
		t.Errorf("UnknownRefusal(xyzzy) = %q, want base %q", g, RefusalUnknown)
	}
	want := "You don't know how to do that. Did you mean 'north'? Try 'help'."
	if g := Default.UnknownRefusal("norht"); g != want {
		t.Errorf("UnknownRefusal(norht) = %q, want %q", g, want)
	}
}

// S1: the `clear` verb's hidden aliases (attack, kill, a, k). Lookup
// accepts them exactly like visible aliases (resolving to the
// canonical name); Suggest's candidate set is names + VISIBLE aliases
// only — a hidden alias is never returned as a suggestion. (Suggest
// input "attack" returns no suggestion; "kill"/"k" land on visible
// candidates within distance 2 — "sell"/"l" — which requirement 5's
// candidate rule keeps; what must never happen is the hidden spelling
// itself coming back.)
func TestHiddenAliasesLookupAndSuggest(t *testing.T) {
	// Lookup: every hidden alias resolves to the canonical verb.
	for _, in := range []string{"attack", "kill", "a", "k", "ATTACK", "KILL", "A", "K"} {
		v, ok := Default.Lookup(in)
		if !ok {
			t.Errorf("Lookup(%q): not found (hidden alias must resolve)", in)
			continue
		}
		if v.Name != "clear" {
			t.Errorf("Lookup(%q) = %q, want clear", in, v.Name)
		}
	}
	if v, ok := Default.Lookup("clear"); !ok || v.Name != "clear" {
		t.Errorf("Lookup(clear) = %q,%v; want clear", v.Name, ok)
	}

	// Suggest: a hidden alias is never the result — for the old
	// spellings themselves and for their near-misses.
	hidden := map[string]bool{"attack": true, "kill": true, "a": true, "k": true}
	for _, in := range []string{"attack", "kill", "a", "k", "atk", "kil", "killl", "atack"} {
		got, ok := Default.Suggest(in)
		if ok && hidden[got] {
			t.Errorf("Suggest(%q) = %q, hidden alias offered as a suggestion", in, got)
		}
	}
	// Pinned DONE inputs:
	if _, ok := Default.Suggest("attack"); ok {
		t.Error(`Suggest("attack"): want no suggestion (distance ≥3 to every visible candidate)`)
	}
	// Suggest("clear") works: the canonical name is a candidate
	// (distance 0). Near-misses to close/channel unchanged.
	if got, ok := Default.Suggest("clear"); !ok || got != "clear" {
		t.Errorf(`Suggest("clear") = %q,%v; want "clear",true`, got, ok)
	}
	if got, ok := Default.Suggest("clos"); !ok || got != "close" {
		t.Errorf(`Suggest("clos") = %q,%v; want "close",true`, got, ok)
	}
	if got, ok := Default.Suggest("chanel"); !ok || got != "channel" {
		t.Errorf(`Suggest("chanel") = %q,%v; want "channel",true`, got, ok)
	}
}
