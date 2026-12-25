package render

import (
	"testing"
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
	got := WhoLine([]string{"mara", "bob"})
	if got != "Attached: mara, bob." {
		t.Errorf("got %q", got)
	}
	if got := WhoLine(nil); got != "Attached: nobody." {
		t.Errorf("empty = %q", got)
	}
}
