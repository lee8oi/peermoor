package verbs

import (
	"strings"
	"testing"
)

// wantHelpListing pins the exact no-argument help output for the
// slice table: guild order movement, talk, items, combat, self, trade,
// social; names sorted inside each guild.
const wantHelpListing = `movement:
  go (n, s, e, w) - walk through an exit
  look (l) - look around the room
talk:
  emote - perform an action
  notice - post a notice on the looking glass
  say - speak to the room
items:
  drop - put an item on the ground
  get (take) - pick up an item
  inventory (i) - list what you carry
combat:
  attack (kill) - fight a character in the room
  flee - leave a fight
self:
  help (?) - list verbs, or one verb's usage
  quit - end the session
  status (hp) - show your condition
trade:
  list - see what the broker buys
  sell - sell an item to the broker
social:
  who - list attached characters`

func TestHelpListsAllGrouped(t *testing.T) {
	out, ok := Default.Help("")
	if !ok {
		t.Fatal("Help(\"\"): not ok")
	}
	if out != wantHelpListing {
		t.Errorf("listing mismatch:\ngot:\n%s\nwant:\n%s", out, wantHelpListing)
	}

	// All 16 verbs appear exactly once as a listed entry.
	listed := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  ") {
			listed++
		}
	}
	if listed != 16 {
		t.Errorf("listed %d verbs, want 16", listed)
	}
}

func TestHelpGuildOrderAndNameOrder(t *testing.T) {
	out, _ := Default.Help("")
	guilds := []string{"movement:", "talk:", "items:", "combat:", "self:", "trade:", "social:"}
	last := -1
	for _, g := range guilds {
		idx := strings.Index(out, g)
		if idx < 0 {
			t.Errorf("guild header %q missing", g)
			continue
		}
		if idx <= last {
			t.Errorf("guild %q out of order (index %d, previous %d)", g, idx, last)
		}
		last = idx
	}

	// Names sorted inside a guild: go before look, attack before flee.
	if strings.Index(out, "  go ") > strings.Index(out, "  look ") {
		t.Error("movement: go must sort before look")
	}
	if strings.Index(out, "  attack ") > strings.Index(out, "  flee ") {
		t.Error("combat: attack must sort before flee")
	}
	if strings.Index(out, "  help ") > strings.Index(out, "  quit ") {
		t.Error("self: help must sort before quit")
	}
}

func TestHelpSingleVerb(t *testing.T) {
	cases := []struct {
		topic string
		want  string
	}{
		{"go", "walk through an exit\nusage: go <direction>"},
		{"n", "walk through an exit\nusage: go <direction>"},  // alias resolves
		{"GO", "walk through an exit\nusage: go <direction>"}, // case-insensitive
		{"look", "look around the room\nusage: look"},
		{"l", "look around the room\nusage: look"},
		{"say", "speak to the room\nusage: say <text>"},
		{"get", "pick up an item\nusage: get <item>"},
		{"take", "pick up an item\nusage: get <item>"},
		{"attack", "fight a character in the room\nusage: attack <target>"},
		{"help", "list verbs, or one verb's usage\nusage: help <word>"},
		{"?", "list verbs, or one verb's usage\nusage: help <word>"},
		{"status", "show your condition\nusage: status"},
		{"quit", "end the session\nusage: quit"},
	}
	for _, tc := range cases {
		out, ok := Default.Help(tc.topic)
		if !ok {
			t.Errorf("Help(%q): not ok", tc.topic)
			continue
		}
		if out != tc.want {
			t.Errorf("Help(%q) =\n%q\nwant\n%q", tc.topic, out, tc.want)
		}
	}
}

func TestHelpUnknownTopic(t *testing.T) {
	out, ok := Default.Help("bogus")
	if ok || out != "" {
		t.Errorf("Help(bogus) = %q, %v; want \"\", false", out, ok)
	}
}

func TestHelpDeterministic(t *testing.T) {
	a, _ := Default.Help("")
	b, _ := Default.Help("")
	if a != b {
		t.Error("listing is not deterministic across calls")
	}
}

func TestHelpUnknownGuildOrdering(t *testing.T) {
	reg, err := New([]Verb{
		{Name: "zebra", ArgShape: ArgNone, Guild: "zzz", Summary: "z"},
		{Name: "alpha", ArgShape: ArgNone, Guild: GuildMovement, Summary: "a"},
		{Name: "beta", ArgShape: ArgNone, Guild: "aaa", Summary: "b"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	out, ok := reg.Help("")
	if !ok {
		t.Fatal("Help: not ok")
	}
	want := "movement:\n  alpha - a\naaa:\n  beta - b\nzzz:\n  zebra - z"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}
