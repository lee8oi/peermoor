package render

import (
	"testing"
	"time"
)

func TestStatusLine(t *testing.T) {
	got := StatusLine(Status{
		Name: "mara", Level: 2, HP: 25, MaxHP: 35, XP: 5, NextXP: 40, Marks: 12,
	})
	want := "mara — level 2, HP 25/35, XP 5/40 — 12 marks"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInventoryLine(t *testing.T) {
	if got := InventoryLine(nil); got != "You carry nothing." {
		t.Errorf("empty = %q", got)
	}
	got := InventoryLine([]Stack{{Name: "a brass token", Count: 1}})
	if got != "You carry: a brass token (x1)." {
		t.Errorf("single = %q", got)
	}
	got = InventoryLine([]Stack{
		{Name: "a brass token", Count: 1},
		{Name: "a rusty key", Count: 2},
	})
	want := "You carry: a brass token (x1), a rusty key (x2)."
	if got != want {
		t.Errorf("multi = %q, want %q", got, want)
	}
}

func TestWhoLine(t *testing.T) {
	got := WhoLine([]WhoEntry{{Name: "mara"}, {Name: "bob"}})
	if got != "Attached: mara, bob." {
		t.Errorf("got %q", got)
	}
	if got := WhoLine(nil); got != "Attached: nobody." {
		t.Errorf("empty = %q", got)
	}

	// D2 §3.9 worked examples: annotations in fixed order idle then
	// away, one parenthetical per name; plain names carry none.
	got = WhoLine([]WhoEntry{
		{Name: "alice", Idle: "idle 2m"},
		{Name: "bob", Idle: "idle 1h 5m", Away: "back later"},
		{Name: "cara"},
	})
	want := "Attached: alice (idle 2m), bob (idle 1h 5m, away: back later), cara."
	if got != want {
		t.Errorf("annotated = %q, want %q", got, want)
	}
	got = WhoLine([]WhoEntry{{Name: "bob", Away: "back later"}})
	if got != "Attached: bob (away: back later)." {
		t.Errorf("away only = %q", got)
	}
}

// D6a §5.7: the second status line.
func TestHungerLine(t *testing.T) {
	if got := HungerLine(100, 100); got != "Hunger: 100/100 · Thirst: 100/100" {
		t.Errorf("full = %q", got)
	}
	if got := HungerLine(0, 57); got != "Hunger: 0/100 · Thirst: 57/100" {
		t.Errorf("mixed = %q", got)
	}
}

// D3 §3.10 sheet: status line, then description when set, then
// `key: value` in key order; status line alone when both are empty.
func TestProfileLines(t *testing.T) {
	st := Status{Name: "alice", Level: 2, HP: 25, MaxHP: 30, XP: 25, NextXP: 40, Marks: 7}
	status := "alice — level 2, HP 25/30, XP 25/40 — 7 marks"

	got := ProfileLines(st, "", nil)
	if len(got) != 1 || got[0] != status {
		t.Errorf("empty sheet = %#v, want the status line alone", got)
	}

	got = ProfileLines(st, "quiet and watchful", map[string]string{
		"zeta": "last", "alpha": "first",
	})
	want := []string{status, "quiet and watchful", "alpha: first", "zeta: last"}
	if len(got) != len(want) {
		t.Fatalf("sheet = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// D2 §3.9 idle: nothing below a minute; minutes truncated; hours and
// minutes from an hour on.
func TestIdleAnnotation(t *testing.T) {
	cases := []struct {
		since time.Duration
		want  string
	}{
		{0, ""},
		{59 * time.Second, ""},
		{time.Minute, "idle 1m"},
		{119 * time.Second, "idle 1m"}, // truncated
		{2 * time.Minute, "idle 2m"},
		{59 * time.Minute, "idle 59m"},
		{time.Hour, "idle 1h"},
		{65 * time.Minute, "idle 1h 5m"},
		{2 * time.Hour, "idle 2h"},
	}
	for _, tc := range cases {
		if got := IdleAnnotation(tc.since); got != tc.want {
			t.Errorf("IdleAnnotation(%v) = %q, want %q", tc.since, got, tc.want)
		}
	}
}
