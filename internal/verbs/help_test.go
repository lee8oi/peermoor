package verbs

import (
	"strings"
	"testing"
)

// wantHelpListing pins the exact no-argument help output for the
// slice table: guild order movement, talk, items, pests (guild id
// combat), self, trade, social; names sorted inside each guild; no
// hidden alias anywhere (clear lists with no parentheses).
const wantHelpListing = `movement:
  close - close a door in the room
  go (n, s, e, w) - walk through an exit
  lock - lock a keyed door
  look (l, examine) - look around the room, or at a keyword or exit
  open - open a door in the room
  unlock - unlock a keyed door with its key
talk:
  emote - perform an action
  notice - post a notice on the looking glass
  say - speak to the room
  talk - talk to a character, or ask about a topic
  whisper - whisper to a character in the room
items:
  drop - put an item on the ground
  get (take) - pick up an item
  inspect - examine an item — description and value
  inventory (i, inv) - list what you carry
  put - put <item> in <container>
  use - consume a consumable in your pack
pests:
  clear - clear a pest in the room
  flee - leave a fight
self:
  abandon - abandon an accepted commission
  attr - set, show or list your attributes
  describe - set or show your description
  help (?) - list verbs, or one verb's usage
  profile - show a character's profile sheet
  quests (commissions) - list accepted commissions and each one's next step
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

	// 42 of the 43 verbs appear exactly once as a listed entry —
	// pick stays a verb (count pin in TestSliceTableMatchesDoc) but
	// is Hidden, so the grouped listing drops it.
	listed := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  ") {
			listed++
		}
	}
	if listed != 42 {
		t.Errorf("listed %d verbs, want 42 (43 minus hidden pick)", listed)
	}

	// S1: no hidden alias (attack, kill, a, k) appears anywhere in
	// the grouped listing — not as an entry, not inside parentheses.
	for _, bad := range []string{"attack", "kill", "(a)", "(a,", ", a)", "(k)", "(k,", ", k)"} {
		if strings.Contains(out, bad) {
			t.Errorf("grouped listing contains hidden alias fragment %q:\n%s", bad, out)
		}
	}
}

// T16 item 4: pick is hidden from the grouped listing but stays a
// verb — lookup, explicit help topic and the count pin all hold.
func TestHelpHidesPickButKeepsVerb(t *testing.T) {
	if got := len(Default.Verbs()); got != 43 {
		t.Fatalf("Default has %d verbs, want 43 (hidden ≠ removed)", got)
	}
	out, ok := Default.Help("")
	if !ok {
		t.Fatal("Help(\"\"): not ok")
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  pick ") {
			t.Errorf("pick listed in the grouped help:\n%s", out)
		}
	}
	v, ok := Default.Lookup("pick")
	if !ok || v.Name != "pick" {
		t.Errorf("Lookup(pick) = %+v, %v; want the pick verb", v, ok)
	}
	// Explicit topic still answers (hiding only the grouped listing).
	topic, ok := Default.Help("pick")
	if !ok || !strings.HasPrefix(topic, "pick a lock — always refused") {
		t.Errorf("Help(pick) = %q, %v; want the summary + usage", topic, ok)
	}
}

func TestHelpGuildOrderAndNameOrder(t *testing.T) {
	out, _ := Default.Help("")
	guilds := []string{"movement:", "talk:", "items:", "pests:", "self:", "trade:", "social:"}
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

	// Names sorted inside a guild: go before look, clear before flee.
	if strings.Index(out, "  go ") > strings.Index(out, "  look ") {
		t.Error("movement: go must sort before look")
	}
	if strings.Index(out, "  clear ") > strings.Index(out, "  flee ") {
		t.Error("pests: clear must sort before flee")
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
		{"look", "look around the room, or at a keyword or exit\nusage: look [thing or direction]"},
		{"time", "show the world clock\nusage: time"},
		{"use", "consume a consumable in your pack\nusage: use <item>"},
		{"put", "put <item> in <container>\nusage: put <text>"},
		{"open", "open a door in the room\nusage: open <word>"},
		{"close", "close a door in the room\nusage: close <word>"},
		{"lock", "lock a keyed door\nusage: lock <word>"},
		{"unlock", "unlock a keyed door with its key\nusage: unlock <word>"},
		{"pick", "pick a lock — always refused\nusage: pick <word>"},
		{"l", "look around the room, or at a keyword or exit\nusage: look [thing or direction]"},
		{"say", "speak to the room\nusage: say <text>"},
		{"buy", "buy an item from the broker\nusage: buy <item>  e.g. buy brass tag"},
		{"inspect", "examine an item — description and value\nusage: inspect <text>"},
		{"get", "pick up an item\nusage: get <item>"},
		{"take", "pick up an item\nusage: get <item>"},
		{"clear", "clear a pest in the room\nusage: clear <target>"},
		// Hidden-alias topics resolve and print the SAME canonical
		// summary + usage line (S1) — never their own spelling.
		{"attack", "clear a pest in the room\nusage: clear <target>"},
		{"kill", "clear a pest in the room\nusage: clear <target>"},
		{"a", "clear a pest in the room\nusage: clear <target>"},
		{"k", "clear a pest in the room\nusage: clear <target>"},
		{"flee", "leave a fight\nusage: flee — the room's first announced exit (north, south, east, west order)"},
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
		{"talk", "talk to a character, or ask about a topic\nusage: talk <text>"},
		{"quests", "list accepted commissions and each one's next step\nusage: quests"},
		{"commissions", "list accepted commissions and each one's next step\nusage: quests"}, // alias resolves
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

// C7 (§3.2, locked 2026-12-31): the two pinned usage strings, full
// output byte-exact — note the TWO spaces before e.g. in the buy line.
func TestHelpC7UsageStrings(t *testing.T) {
	cases := map[string]string{
		"buy":  "buy an item from the broker\nusage: buy <item>  e.g. buy brass tag",
		"look": "look around the room, or at a keyword or exit\nusage: look [thing or direction]",
	}
	for topic, want := range cases {
		out, ok := Default.Help(topic)
		if !ok {
			t.Errorf("Help(%q): not ok", topic)
			continue
		}
		if out != want {
			t.Errorf("Help(%q) =\n%q\nwant\n%q", topic, out, want)
		}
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
