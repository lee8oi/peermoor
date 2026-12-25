package render

import (
	"fmt"
	"strings"
)

// Status is the input to the §5.7 status line. The engine computes
// the numbers (levelling rules live there, §1.7); this package only
// shapes the line.
type Status struct {
	Name   string
	Level  int
	HP     int
	MaxHP  int
	XP     int
	NextXP int // XP needed for the next level (the x/N denominator)
	Marks  int
}

// StatusLine renders the §5.7 status shape:
// "<name> — level N, HP h/max, XP x/N — N marks".
func StatusLine(s Status) string {
	return fmt.Sprintf("%s — level %d, HP %d/%d, XP %d/%d — %d marks",
		s.Name, s.Level, s.HP, s.MaxHP, s.XP, s.NextXP, s.Marks)
}

// Stack is one kind of item in the pack, with its count.
type Stack struct {
	Name  string
	Count int
}

// InventoryLine renders the §5.7 inventory shape: "You carry: a brass
// token (x1)." or "You carry nothing."
func InventoryLine(stacks []Stack) string {
	if len(stacks) == 0 {
		return "You carry nothing."
	}
	parts := make([]string, len(stacks))
	for i, s := range stacks {
		parts[i] = fmt.Sprintf("%s (x%d)", s.Name, s.Count)
	}
	return "You carry: " + strings.Join(parts, ", ") + "."
}

// WhoLine renders the §5.7 who shape: "Attached: name, name, ..." in
// connection order. An empty list renders "Attached: nobody."
// (provisional wording — §5.7 does not pin the empty case).
func WhoLine(names []string) string {
	if len(names) == 0 {
		return "Attached: nobody."
	}
	return "Attached: " + strings.Join(names, ", ") + "."
}
