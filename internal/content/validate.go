package content

import (
	"fmt"
	"strings"
)

// ValidationError carries every §7.5 violation found in a world, one
// per line — task 017's command prints it without re-decoding.
type ValidationError struct {
	Errs []error
}

func (e ValidationError) Error() string {
	lines := make([]string, len(e.Errs))
	for i, err := range e.Errs {
		lines[i] = err.Error()
	}
	return strings.Join(lines, "\n")
}

// Validate checks w against the seven §7.5 rules and returns every
// error it finds, in rule order — never stopping at the first. It is
// pure over *World: no I/O, so both Load and the builder command can
// call it. An empty result means the world is valid; a world with any
// error is refused (§7.5).
func Validate(w *World) []error {
	if w == nil {
		return []error{fmt.Errorf("world is nil")}
	}
	var errs []error
	errs = append(errs, ruleGrammar(w)...)      // 1
	errs = append(errs, ruleUniqueness(w)...)   // 2
	errs = append(errs, ruleReferences(w)...)   // 3
	errs = append(errs, ruleSymmetry(w)...)     // 4
	errs = append(errs, ruleFlags(w)...)        // 5
	errs = append(errs, ruleReachability(w)...) // 6
	errs = append(errs, ruleNumbers(w)...)      // 7
	return errs
}

// ruleGrammar: every id is a slug; names and descriptions non-empty
// (realm blurb exempt); kind, direction and state from their closed
// sets; no duplicate direction on one room (§7.5 rule 1).
func ruleGrammar(w *World) []error {
	var errs []error
	for _, r := range w.Realms {
		if !ValidSlug(r.ID) {
			errs = append(errs, fmt.Errorf("realm %q: id is not a valid slug", r.ID))
		}
		if r.Name == "" {
			errs = append(errs, fmt.Errorf("realm %q: empty name", r.ID))
		}
	}
	for _, rm := range w.Rooms {
		if !ValidSlug(rm.ID) {
			errs = append(errs, fmt.Errorf("room %q: id is not a valid slug", rm.ID))
		}
		if rm.Name == "" {
			errs = append(errs, fmt.Errorf("room %q: empty name", rm.ID))
		}
		if rm.Description == "" {
			errs = append(errs, fmt.Errorf("room %q: empty description", rm.ID))
		}
		switch rm.Kind {
		case KindExchange, KindGate, KindRoute, KindWild:
		default:
			errs = append(errs, fmt.Errorf("room %q: invalid kind %q", rm.ID, rm.Kind))
		}
		seen := map[Direction]bool{}
		for _, e := range rm.Exits {
			switch e.Direction {
			case North, South, East, West:
			default:
				errs = append(errs, fmt.Errorf("room %q: exit with invalid direction %q", rm.ID, e.Direction))
			}
			if e.State != Announced && e.State != Withdrawn {
				errs = append(errs, fmt.Errorf("room %q: exit %q: invalid state %q", rm.ID, e.Direction, e.State))
			}
			if seen[e.Direction] {
				errs = append(errs, fmt.Errorf("room %q: duplicate exit direction %q", rm.ID, e.Direction))
			}
			seen[e.Direction] = true
		}
	}
	for _, c := range w.Chartypes {
		if !ValidSlug(c.ID) {
			errs = append(errs, fmt.Errorf("chartype %q: id is not a valid slug", c.ID))
		}
		if c.Name == "" {
			errs = append(errs, fmt.Errorf("chartype %q: empty name", c.ID))
		}
		if c.Description == "" {
			errs = append(errs, fmt.Errorf("chartype %q: empty description", c.ID))
		}
	}
	for _, it := range w.Itemtypes {
		if !ValidSlug(it.ID) {
			errs = append(errs, fmt.Errorf("itemtype %q: id is not a valid slug", it.ID))
		}
		if it.Name == "" {
			errs = append(errs, fmt.Errorf("itemtype %q: empty name", it.ID))
		}
		if it.Description == "" {
			errs = append(errs, fmt.Errorf("itemtype %q: empty description", it.ID))
		}
	}
	return errs
}

// ruleUniqueness: ids unique within each of the four lists (§7.5
// rule 2).
func ruleUniqueness(w *World) []error {
	var errs []error
	seen := map[string]bool{}
	for _, r := range w.Realms {
		if seen[r.ID] {
			errs = append(errs, fmt.Errorf("duplicate realm id %q", r.ID))
		}
		seen[r.ID] = true
	}
	seen = map[string]bool{}
	for _, rm := range w.Rooms {
		if seen[rm.ID] {
			errs = append(errs, fmt.Errorf("duplicate room id %q", rm.ID))
		}
		seen[rm.ID] = true
	}
	seen = map[string]bool{}
	for _, c := range w.Chartypes {
		if seen[c.ID] {
			errs = append(errs, fmt.Errorf("duplicate chartype id %q", c.ID))
		}
		seen[c.ID] = true
	}
	seen = map[string]bool{}
	for _, it := range w.Itemtypes {
		if seen[it.ID] {
			errs = append(errs, fmt.Errorf("duplicate itemtype id %q", it.ID))
		}
		seen[it.ID] = true
	}
	return errs
}

// ruleReferences: exit targets are rooms, room realms are realms,
// chartype drops are itemtypes, chartype room and schedule entries
// are rooms; schedule steps are announced-connected (incl. the wrap)
// and the spawn starts the loop (§7.5 rule 3, §4.15.3).
func ruleReferences(w *World) []error {
	var errs []error
	rooms := map[string]bool{}
	for _, rm := range w.Rooms {
		rooms[rm.ID] = true
	}
	realms := map[string]bool{}
	for _, r := range w.Realms {
		realms[r.ID] = true
	}
	items := map[string]bool{}
	for _, it := range w.Itemtypes {
		items[it.ID] = true
	}

	for _, rm := range w.Rooms {
		if rm.Realm != "" && !realms[rm.Realm] {
			errs = append(errs, fmt.Errorf("room %q: realm %q is not a realm", rm.ID, rm.Realm))
		}
		for _, e := range rm.Exits {
			if !rooms[e.Target] {
				errs = append(errs, fmt.Errorf("room %q: exit %q: target %q is not a room", rm.ID, e.Direction, e.Target))
			}
		}
	}
	for _, c := range w.Chartypes {
		for _, d := range c.Drops {
			if !items[d] {
				errs = append(errs, fmt.Errorf("chartype %q: drop %q is not an itemtype", c.ID, d))
			}
		}
		if c.Room != "" && !rooms[c.Room] {
			errs = append(errs, fmt.Errorf("chartype %q: room %q is not a room", c.ID, c.Room))
		}
		for _, s := range c.Schedule {
			if !rooms[s] {
				errs = append(errs, fmt.Errorf("chartype %q: schedule entry %q is not a room", c.ID, s))
			}
		}
		// §4.15.3 schedule additions: every consecutive pair,
		// including the wrap from last to first, is joined by an
		// announced exit (rule 4's symmetry covers the reverse
		// direction); a single-entry schedule has no pair to walk.
		for i := 0; i < len(c.Schedule); i++ {
			from, to := c.Schedule[i], c.Schedule[(i+1)%len(c.Schedule)]
			if from == to || announcedExit(w, from, to) {
				continue
			}
			errs = append(errs, fmt.Errorf("chartype %q: schedule step %q → %q has no announced exit", c.ID, from, to))
		}
		// and the spawn is the start of the loop.
		if c.Room != "" && len(c.Schedule) > 0 && c.Room != c.Schedule[0] {
			errs = append(errs, fmt.Errorf("chartype %q: room %q must be schedule[0] %q", c.ID, c.Room, c.Schedule[0]))
		}
	}
	return errs
}

// announcedExit reports whether from has an announced exit to to.
func announcedExit(w *World, from, to string) bool {
	for i := range w.Rooms {
		if w.Rooms[i].ID != from {
			continue
		}
		for _, e := range w.Rooms[i].Exits {
			if e.Target == to && e.State == Announced {
				return true
			}
		}
		return false
	}
	return false
}

// ruleSymmetry: every exit has a reverse exit on its target in the
// opposite direction, pointing back, with the same state (§7.5 rule
// 4). Exits whose target does not exist are skipped — rule 3 already
// reported them.
func ruleSymmetry(w *World) []error {
	var errs []error
	byID := map[string]*Room{}
	for i := range w.Rooms {
		byID[w.Rooms[i].ID] = &w.Rooms[i]
	}
	for i := range w.Rooms {
		rm := &w.Rooms[i]
		for _, e := range rm.Exits {
			back := opposite(e.Direction)
			if back == "" {
				continue // invalid direction — rule 1 reported it
			}
			target, ok := byID[e.Target]
			if !ok {
				continue
			}
			if !hasExitState(target, back, rm.ID, e.State) {
				errs = append(errs, fmt.Errorf(
					"room %q: exit %q to %q: no reverse exit %q back to %q with state %q",
					rm.ID, e.Direction, e.Target, back, rm.ID, e.State))
			}
		}
	}
	return errs
}

// ruleFlags: safe only on exchange/gate (§7.5 rule 5).
func ruleFlags(w *World) []error {
	var errs []error
	for _, rm := range w.Rooms {
		if rm.Flags.Safe && rm.Kind != KindExchange && rm.Kind != KindGate {
			errs = append(errs, fmt.Errorf("room %q: safe flag on kind %q", rm.ID, rm.Kind))
		}
	}
	return errs
}

// ruleReachability: every room reachable from the room id "exchange"
// over announced exits only (§7.5 rule 6). A world without an
// exchange room is itself an error. Withdrawn links are not walked.
func ruleReachability(w *World) []error {
	byID := map[string]*Room{}
	for i := range w.Rooms {
		byID[w.Rooms[i].ID] = &w.Rooms[i]
	}
	if _, ok := byID["exchange"]; !ok {
		return []error{fmt.Errorf(`no room with id "exchange"`)}
	}

	seen := map[string]bool{"exchange": true}
	queue := []string{"exchange"}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, e := range byID[id].Exits {
			if e.State != Announced || seen[e.Target] {
				continue
			}
			if _, ok := byID[e.Target]; !ok {
				continue // rule 3 reported it
			}
			seen[e.Target] = true
			queue = append(queue, e.Target)
		}
	}

	var errs []error
	for _, rm := range w.Rooms {
		if !seen[rm.ID] {
			errs = append(errs, fmt.Errorf("room %q is not reachable from %q over announced exits", rm.ID, "exchange"))
		}
	}
	return errs
}

// ruleNumbers: non-negative value/xp/damage/respawn; hp >= 0, and
// hp == 0 only when the chart is not aggressive and deals no damage
// (§7.5 rule 7, §7.3 hp rule — the broker (chartype id factor)).
func ruleNumbers(w *World) []error {
	var errs []error
	for _, it := range w.Itemtypes {
		if it.Value < 0 {
			errs = append(errs, fmt.Errorf("itemtype %q: value %d must be >= 0", it.ID, it.Value))
		}
	}
	for _, c := range w.Chartypes {
		switch {
		case c.HP < 0:
			errs = append(errs, fmt.Errorf("chartype %q: hp %d must be >= 0", c.ID, c.HP))
		case c.HP == 0 && (c.Aggressive || c.Damage != 0):
			errs = append(errs, fmt.Errorf(
				"chartype %q: hp 0 is only allowed when aggressive is false and damage is 0", c.ID))
		}
		if c.Damage < 0 {
			errs = append(errs, fmt.Errorf("chartype %q: damage %d must be >= 0", c.ID, c.Damage))
		}
		if c.XP < 0 {
			errs = append(errs, fmt.Errorf("chartype %q: xp %d must be >= 0", c.ID, c.XP))
		}
		if c.Respawn < 0 {
			errs = append(errs, fmt.Errorf("chartype %q: respawn %d must be >= 0", c.ID, c.Respawn))
		}
	}
	return errs
}

func opposite(d Direction) Direction {
	switch d {
	case North:
		return South
	case South:
		return North
	case East:
		return West
	case West:
		return East
	}
	return ""
}

func hasExitState(r *Room, dir Direction, target string, state LinkState) bool {
	for _, e := range r.Exits {
		if e.Direction == dir && e.Target == target && e.State == state {
			return true
		}
	}
	return false
}
