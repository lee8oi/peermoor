package verbs

import (
	"strings"
	"testing"
)

// wantHelpListing pins the exact no-argument help output for the
// slice table: guild order movement, talk, items, combat, self, trade,
// social; names sorted inside each guild.
const wantHelpListing = `movement:
  close - close a door in the room
  go (n, s, e, w) - walk through an exit
  lock - lock a keyed door
  look (l) - look around the room, or at a keyword or exit
  open - open a door in the room
  pick - pick a lock — always refused
  unlock - unlock a keyed door with its key
talk:
  emote - perform an action
  notice - post a notice on the looking glass
  say - speak to the room
  whisper - whisper to a character in the room
items:
  drop - put an item on the ground
  get (take) - pick up an item
  inspect - examine an item — description and value
  inventory (i, inv) - list what you carry
  put - put <item> in <container>
  use - consume a consumable in your pack
combat:
  attack (kill, a) - fight a character in the room
  flee - leave a fight
self:
  abandon - abandon an accepted commission
  attr - set, show or list your attributes
  describe - set or show your description
  help (?) - list verbs, or one verb's usage
  profile - show a character's profile sheet
  quit - end the session
  roll - roll dice
  sdesc - set or show your short description
  status (hp) - show your condition
  time - show the world clock
trade:
  buy - buy an item from the broker
  list - see what the broker buys and sells
  sell - sell an item to the broker
social:
  away - set or clear your away message
  block - stop taking pages
  channel - join, leave, or list channels
  ignore - ignore a character's speech
  mail - list, read, or send player mail
  page - page a character anywhere
  unblock - start taking pages again
  unignore - stop ignoring a character
  who - list attached characters`

func TestHelpListsAllGrouped(t *testing.T) {
	out, ok := Default.Help("")
	if !ok {
		t.Fatal("Help(\"\"): not ok")
	}
	if out != wantHelpListing {
		t.Errorf("listing mismatch:\ngot:\n%s\nwant:\n%s", out, wantHelpListing)
	}

	// All 41 verbs appear exactly once as a listed entry.
	listed := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  ") {
			listed++
		}
	}
	if listed != 41 {
		t.Errorf("listed %d verbs, want 41", listed)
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
		{"look", "look around the room, or at a keyword or exit\nusage: look <word>"},
		{"time", "show the world clock\nusage: time"},
		{"use", "consume a consumable in your pack\nusage: use <item>"},
		{"put", "put <item> in <container>\nusage: put <text>"},
		{"open", "open a door in the room\nusage: open <word>"},
		{"close", "close a door in the room\nusage: close <word>"},
		{"lock", "lock a keyed door\nusage: lock <word>"},
		{"unlock", "unlock a keyed door with its key\nusage: unlock <word>"},
		{"pick", "pick a lock — always refused\nusage: pick <word>"},
		{"l", "look around the room, or at a keyword or exit\nusage: look <word>"},
		{"say", "speak to the room\nusage: say <text>"},
		{"buy", "buy an item from the broker\nusage: buy <text>"},
		{"inspect", "examine an item — description and value\nusage: inspect <text>"},
		{"get", "pick up an item\nusage: get <item>"},
		{"take", "pick up an item\nusage: get <item>"},
		{"attack", "fight a character in the room\nusage: attack <target>"},
		{"help", "list verbs, or one verb's usage\nusage: help <word>"},
		{"?", "list verbs, or one verb's usage\nusage: help <word>"},
		{"status", "show your condition\nusage: status"},
		{"quit", "end the session\nusage: quit"},
		{"roll", "roll dice\nusage: roll <word>"},
		{"away", "set or clear your away message\nusage: away <text>"},
		{"channel", "join, leave, or list channels\nusage: channel <text>"},
		{"mail", "list, read, or send player mail\nusage: mail <text>"},
		{"sdesc", "set or show your short description\nusage: sdesc <text>"},
		{"ignore", "ignore a character's speech\nusage: ignore <word>"},
		{"unignore", "stop ignoring a character\nusage: unignore <word>"},
		{"describe", "set or show your description\nusage: describe <text>"},
		{"attr", "set, show or list your attributes\nusage: attr <text>"},
		{"profile", "show a character's profile sheet\nusage: profile <word>"},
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
