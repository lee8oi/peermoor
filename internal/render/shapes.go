package render

import (
	"fmt"
	"sort"
	"strings"
	"time"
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

// HungerLine renders the D6a §5.7 second status line:
// "Hunger: N/100 · Thirst: N/100".
func HungerLine(hunger, thirst int) string {
	return fmt.Sprintf("Hunger: %d/100 · Thirst: %d/100", hunger, thirst)
}

// ProfileLines renders the D3 §3.10 profile sheet: the §5.7 status
// line, then the description verbatim when set, then one `key: value`
// line per attribute in key alphabetical order. A character with
// neither shows the status line alone. No blank lines, no heading.
func ProfileLines(s Status, description string, attrs map[string]string) []string {
	lines := []string{StatusLine(s)}
	if description != "" {
		lines = append(lines, description)
	}
	if len(attrs) > 0 {
		keys := make([]string, 0, len(attrs))
		for k := range attrs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, k+": "+attrs[k])
		}
	}
	return lines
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

// WhoEntry is one attached character for the §5.7 who line (D2
// §3.9): the display name plus the optional annotations, rendered in
// fixed order idle then away inside one parenthetical.
type WhoEntry struct {
	Name string
	Idle string // "idle 2m"; "" = not annotated
	Away string // away message; "" = not away
}

// IdleAnnotation renders D2 §3.9 idle: "" below a minute (a fresh
// session is never annotated), "idle 2m" under an hour, "idle 1h 5m"
// from an hour on — minutes truncated, no seconds.
func IdleAnnotation(since time.Duration) string {
	if since < time.Minute {
		return ""
	}
	mins := int(since.Minutes())
	h, m := mins/60, mins%60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("idle %dh %dm", h, m)
		}
		return fmt.Sprintf("idle %dh", h)
	}
	return fmt.Sprintf("idle %dm", m)
}

// WhoLine renders the §5.7 who shape: "Attached: name, name, ..." in
// connection order, each name carrying its D2 annotations in fixed
// order (idle first, then away). An empty list renders
// "Attached: nobody."
func WhoLine(entries []WhoEntry) string {
	if len(entries) == 0 {
		return "Attached: nobody."
	}
	names := make([]string, len(entries))
	for i, en := range entries {
		s := en.Name
		var ann []string
		if en.Idle != "" {
			ann = append(ann, en.Idle)
		}
		if en.Away != "" {
			ann = append(ann, "away: "+en.Away)
		}
		if len(ann) > 0 {
			s += " (" + strings.Join(ann, ", ") + ")"
		}
		names[i] = s
	}
	return "Attached: " + strings.Join(names, ", ") + "."
}
