package content

import (
	"fmt"
	"strings"
	"unicode"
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

// Validate checks w against the thirteen §7.5 rules and returns every
// error it finds, in rule order — never stopping at the first. It is
// pure over *World: no I/O, so both Load and the builder command can
// call it. An empty result means the world is valid; a world with any
// error is refused (§7.5).
func Validate(w *World) []error {
	if w == nil {
		return []error{fmt.Errorf("world is nil")}
	}
	var errs []error
	errs = append(errs, ruleGrammar(w)...)       // 1
	errs = append(errs, ruleUniqueness(w)...)    // 2
	errs = append(errs, ruleReferences(w)...)    // 3
	errs = append(errs, ruleSymmetry(w)...)      // 4
	errs = append(errs, ruleFlags(w)...)         // 5
	errs = append(errs, ruleReachability(w)...)  // 6
	errs = append(errs, ruleNumbers(w)...)       // 7
	errs = append(errs, ruleTexture(w)...)       // 8
	errs = append(errs, ruleVoice(w)...)         // 9
	errs = append(errs, ruleItemBehaviour(w)...) // 10
	errs = append(errs, ruleDoor(w)...)          // 11
	errs = append(errs, ruleQuests(w)...)        // 12
	errs = append(errs, ruleGrid(w)...)          // 13
	return errs
}

// ruleGrid: §7.5 rule 13 (browser-hud GATE 1 A, expansion-plan §1
// rule 4) — every room carries integer x and y (a missing coordinate
// is an error; 0 is a legal cell — the Exchange sits at (0,0) — so
// absence must be visible to Validate), no two rooms share a cell,
// and every exit's target sits on the adjacent cell (north y+1,
// south y−1, east x+1, west x−1). Exits to unknown targets are left
// to rule 3; exits with an invalid direction are left to rule 1; a
// room missing either coordinate is reported by the presence pass
// and skips the adjacency pass.
func ruleGrid(w *World) []error {
	var errs []error

	// (a) presence: x and y on every room.
	for i := range w.Rooms {
		r := &w.Rooms[i]
		if r.X == nil {
			errs = append(errs, fmt.Errorf("room %q: missing x", r.ID))
		}
		if r.Y == nil {
			errs = append(errs, fmt.Errorf("room %q: missing y", r.ID))
		}
	}

	// (b) one room per cell.
	seen := map[[2]int]string{}
	for i := range w.Rooms {
		r := &w.Rooms[i]
		if r.X == nil || r.Y == nil {
			continue
		}
		cell := [2]int{*r.X, *r.Y}
		if first, ok := seen[cell]; ok {
			errs = append(errs, fmt.Errorf("rooms %q and %q: duplicate cell (%d,%d)",
				first, r.ID, *r.X, *r.Y))
			continue
		}
		seen[cell] = r.ID
	}

	// (c) every exit's target sits on the adjacent cell.
	byID := map[string]*Room{}
	for i := range w.Rooms {
		byID[w.Rooms[i].ID] = &w.Rooms[i]
	}
	for i := range w.Rooms {
		r := &w.Rooms[i]
		if r.X == nil || r.Y == nil {
			continue
		}
		for _, e := range r.Exits {
			t, ok := byID[e.Target]
			if !ok || t.X == nil || t.Y == nil {
				continue // rule 3 (unknown target) / presence (missing coords)
			}
			var dx, dy int
			switch e.Direction {
			case North:
				dx, dy = 0, 1
			case South:
				dx, dy = 0, -1
			case East:
				dx, dy = 1, 0
			case West:
				dx, dy = -1, 0
			default:
				continue // rule 1 reports the invalid direction
			}
			if *t.X != *r.X+dx || *t.Y != *r.Y+dy {
				errs = append(errs, fmt.Errorf("room %q: exit %q to %q: target not adjacent",
					r.ID, e.Direction, e.Target))
			}
		}
	}
	return errs
}

// ruleQuests: §7.5 rule 12 (Q3b) — a quests.json element: the giver
// is a chartype id that exists; steps form a non-empty ordered array;
// each step's kind is from the closed set goto|kill|acquire|talk and
// its target validates against that kind (goto → room, kill/talk →
// chartype, acquire → itemtype); count, when present, is an int ≥ 1
// and rides only kill/acquire; reward, when present, carries marks ≥
// 1. Id slug, id uniqueness and non-empty name are rules 1 and 2
// (they cover every list); repeatable's bool type and unknown keys
// are decode-time (§7.1 strict). A violation refuses the world like
// any other rule.
func ruleQuests(w *World) []error {
	var errs []error
	rooms := map[string]bool{}
	for _, rm := range w.Rooms {
		rooms[rm.ID] = true
	}
	chartypes := map[string]bool{}
	for _, c := range w.Chartypes {
		chartypes[c.ID] = true
	}
	items := map[string]bool{}
	for _, it := range w.Itemtypes {
		items[it.ID] = true
	}
	for _, q := range w.Quests {
		if !chartypes[q.Giver] {
			errs = append(errs, fmt.Errorf("quest %q: giver %q is not a chartype", q.ID, q.Giver))
		}
		if len(q.Steps) == 0 {
			errs = append(errs, fmt.Errorf("quest %q: steps must be a non-empty array", q.ID))
		}
		for i, s := range q.Steps {
			switch s.Kind {
			case StepGoto:
				if !rooms[s.Target] {
					errs = append(errs, fmt.Errorf("quest %q: step %d: target %q is not a room", q.ID, i, s.Target))
				}
			case StepKill, StepTalk:
				if !chartypes[s.Target] {
					errs = append(errs, fmt.Errorf("quest %q: step %d: target %q is not a chartype", q.ID, i, s.Target))
				}
			case StepAcquire:
				if !items[s.Target] {
					errs = append(errs, fmt.Errorf("quest %q: step %d: target %q is not an itemtype", q.ID, i, s.Target))
				}
			default:
				errs = append(errs, fmt.Errorf("quest %q: step %d: invalid kind %q", q.ID, i, s.Kind))
				continue // the target/count checks need a known kind
			}
			if s.Count != nil {
				if s.Kind == StepGoto || s.Kind == StepTalk {
					errs = append(errs, fmt.Errorf("quest %q: step %d: count only on kill or acquire", q.ID, i))
				}
				if *s.Count < 1 {
					errs = append(errs, fmt.Errorf("quest %q: step %d: count %d must be >= 1", q.ID, i, *s.Count))
				}
			}
		}
		if q.Reward != nil && q.Reward.Marks < 1 {
			errs = append(errs, fmt.Errorf("quest %q: reward marks %d must be >= 1", q.ID, q.Reward.Marks))
		}
	}
	return errs
}

// ruleDoor: §7.5 rule 11 (D7a) — an exit door, when present, has a
// non-empty single-line name ≤ 480 bytes; a door exists only on an
// announced exit; doors are symmetric: if one side of a link carries
// a door the reverse exit must too (each side with its own name).
func ruleDoor(w *World) []error {
	var errs []error
	byID := map[string]*Room{}
	for i := range w.Rooms {
		byID[w.Rooms[i].ID] = &w.Rooms[i]
	}
	itemtypes := map[string]bool{}
	for _, it := range w.Itemtypes {
		itemtypes[it.ID] = true
	}
	for i := range w.Rooms {
		rm := &w.Rooms[i]
		for _, x := range rm.Exits {
			if x.Door == nil {
				continue
			}
			if x.State != Announced {
				errs = append(errs, fmt.Errorf("room %q: exit %q: door on a withheld exit", rm.ID, x.Direction))
			}
			if err := voiceText(fmt.Sprintf("room %q: exit %q door name", rm.ID, x.Direction), x.Door.Name); err != nil {
				errs = append(errs, err)
			}
			// D7b: the key, when present, must name an existing
			// itemtype (reference check).
			if x.Door.Key != "" && !itemtypes[x.Door.Key] {
				errs = append(errs, fmt.Errorf("room %q: exit %q: door key %q is not an itemtype", rm.ID, x.Direction, x.Door.Key))
			}
			back := opposite(x.Direction)
			if back == "" {
				continue // invalid direction — rule 1 reported it
			}
			target, ok := byID[x.Target]
			if !ok {
				continue // rule 3 reported it
			}
			if !hasDoorExit(target, back, rm.ID) {
				errs = append(errs, fmt.Errorf(
					"room %q: exit %q: reverse exit has no door (doors must be symmetric)",
					rm.ID, x.Direction))
				continue // no reverse door to compare a key against
			}
			// D7b: the key is symmetric — both sides carry the same
			// key (one lock per link; a key on one side only or two
			// different keys is an error).
			if rev := doorAt(target, back, rm.ID); rev != nil && rev.Key != x.Door.Key {
				errs = append(errs, fmt.Errorf(
					"room %q: exit %q: reverse door key %q does not match %q (keys must be symmetric)",
					rm.ID, x.Direction, rev.Key, x.Door.Key))
			}
		}
	}
	return errs
}

// hasDoorExit reports whether r carries the exit dir→target WITH a
// door (the rule 11 symmetry probe).
func hasDoorExit(r *Room, dir Direction, target string) bool {
	for _, e := range r.Exits {
		if e.Direction == dir && e.Target == target && e.Door != nil {
			return true
		}
	}
	return false
}

// doorAt returns the door on r's exit dir→target, or nil (the rule 11
// key-symmetry probe — same pairing as hasDoorExit).
func doorAt(r *Room, dir Direction, target string) *Door {
	for _, e := range r.Exits {
		if e.Direction == dir && e.Target == target {
			return e.Door
		}
	}
	return nil
}

// ruleItemBehaviour: §7.5 rule 10 — behaviour, when present, is from
// the closed set plain|consumable|container|charged; effect and
// amount appear only on a consumable (which requires effect ∈
// {hunger, thirst, hp} and amount ≥ 1); D6b adds capacity: only a
// container may carry it, and a container must (≥ 1).
func ruleItemBehaviour(w *World) []error {
	var errs []error
	for _, it := range w.Itemtypes {
		switch it.Behaviour {
		case "", "plain", "consumable", "container", "charged":
		default:
			errs = append(errs, fmt.Errorf("itemtype %q: invalid behaviour %q", it.ID, it.Behaviour))
			continue // the rest of the checks need a known behaviour
		}
		if it.Behaviour == "container" {
			if it.Capacity < 1 {
				errs = append(errs, fmt.Errorf("itemtype %q: container needs capacity ≥ 1, got %d", it.ID, it.Capacity))
			}
		} else if it.Capacity != 0 {
			errs = append(errs, fmt.Errorf("itemtype %q: capacity only on a container", it.ID))
		}
		if it.Behaviour == "charged" {
			if it.Charges < 1 {
				errs = append(errs, fmt.Errorf("itemtype %q: charged needs charges ≥ 1, got %d", it.ID, it.Charges))
			}
		} else if it.Charges != 0 {
			errs = append(errs, fmt.Errorf("itemtype %q: charges only on a charged item", it.ID))
		}
		// Stacking (D13a §7.5 rule 10): stackable, when present, is
		// a bool (Go: the field is always typed; JSON absent =
		// false). stackable: true on a container or charged itemtype
		// is an error — per-instance identity/charges must never
		// merge (hard-bar, designer call, owner-gated D2). Absent or
		// false on any behaviour is valid.
		if it.Stackable && (it.Behaviour == "container" || it.Behaviour == "charged") {
			errs = append(errs, fmt.Errorf("itemtype %q: stackable not allowed on a %s itemtype", it.ID, it.Behaviour))
		}
		// effect/amount ride a consumable or a charged item (D6c
		// reuses the D6a pair — no new effect names).
		if it.Behaviour != "consumable" && it.Behaviour != "charged" {
			if it.Effect != "" {
				errs = append(errs, fmt.Errorf("itemtype %q: effect only on a consumable or charged", it.ID))
			}
			if it.Amount != 0 {
				errs = append(errs, fmt.Errorf("itemtype %q: amount only on a consumable or charged", it.ID))
			}
			continue
		}
		switch it.Effect {
		case "hunger", "thirst", "hp":
		default:
			errs = append(errs, fmt.Errorf("itemtype %q: %s needs effect hunger|thirst|hp, got %q", it.ID, it.Behaviour, it.Effect))
		}
		if it.Amount < 1 {
			errs = append(errs, fmt.Errorf("itemtype %q: %s needs amount ≥ 1, got %d", it.ID, it.Behaviour, it.Amount))
		}
	}
	return errs
}

// ruleVoice: NPC voice caps (§7.5 rule 9, D5 §4.15.3): ambient —
// 100 ≤ every ≤ 14400, 1..8 non-empty single-line lines ≤ 480
// bytes; dialogue — 1..16 entries, 1..8 keywords each (non-empty,
// no whitespace, lower-case, unique across the chartype), response
// non-empty single-line ≤ 480 bytes. Absent fields are silent and
// valid; the shipped slice carries neither.
func ruleVoice(w *World) []error {
	var errs []error
	for _, c := range w.Chartypes {
		if a := c.Ambient; a != nil {
			if a.Every < 100 || a.Every > 14400 {
				errs = append(errs, fmt.Errorf("chartype %q: ambient every %d out of range 100..14400", c.ID, a.Every))
			}
			if len(a.Lines) < 1 || len(a.Lines) > 8 {
				errs = append(errs, fmt.Errorf("chartype %q: ambient has %d lines, want 1..8", c.ID, len(a.Lines)))
			}
			for i, ln := range a.Lines {
				if err := voiceText(fmt.Sprintf("chartype %q: ambient line %d", c.ID, i), ln); err != nil {
					errs = append(errs, err)
				}
			}
		}
		if c.Dialogue != nil {
			if len(c.Dialogue) < 1 || len(c.Dialogue) > 16 {
				errs = append(errs, fmt.Errorf("chartype %q: dialogue has %d entries, want 1..16", c.ID, len(c.Dialogue)))
			}
			seen := map[string]bool{}
			for i, d := range c.Dialogue {
				if len(d.Keywords) < 1 || len(d.Keywords) > 8 {
					errs = append(errs, fmt.Errorf("chartype %q: dialogue entry %d has %d keywords, want 1..8", c.ID, i, len(d.Keywords)))
				}
				for _, kw := range d.Keywords {
					switch {
					case kw == "":
						errs = append(errs, fmt.Errorf("chartype %q: dialogue entry %d: empty keyword", c.ID, i))
					case strings.IndexFunc(kw, unicode.IsSpace) >= 0:
						errs = append(errs, fmt.Errorf("chartype %q: dialogue keyword %q has whitespace", c.ID, kw))
					case kw != strings.ToLower(kw):
						errs = append(errs, fmt.Errorf("chartype %q: dialogue keyword %q is not lower-case", c.ID, kw))
					}
					if seen[kw] {
						errs = append(errs, fmt.Errorf("chartype %q: duplicate dialogue keyword %q", c.ID, kw))
					}
					seen[kw] = true
				}
				if err := voiceText(fmt.Sprintf("chartype %q: dialogue response %d", c.ID, i), d.Response); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errs
}

// voiceText checks a D5 voice text field (§7.5 rule 9): non-empty,
// single-line (no CR or LF), at most 480 bytes.
func voiceText(what, s string) error {
	switch {
	case s == "":
		return fmt.Errorf("%s: empty", what)
	case strings.ContainsAny(s, "\r\n"):
		return fmt.Errorf("%s: not a single line", what)
	case len(s) > 480:
		return fmt.Errorf("%s: %d bytes, want ≤480", what, len(s))
	}
	return nil
}

// ruleTexture: room `extra` keys are non-empty single words (no
// whitespace) and never direction words; extra values are non-empty
// (§7.5 rule 8, D4 §3.11). An exit `text`, when present, is
// non-empty — that half is a schema contract: "" decodes
// identically to an absent field under omitempty, so there is no
// violating state for the validator to see.
func ruleTexture(w *World) []error {
	var errs []error
	for _, rm := range w.Rooms {
		for k, v := range rm.Extra {
			switch {
			case k == "":
				errs = append(errs, fmt.Errorf("room %q: empty extra key", rm.ID))
			case strings.IndexFunc(k, unicode.IsSpace) >= 0:
				errs = append(errs, fmt.Errorf("room %q: extra key %q is not a single word", rm.ID, k))
			case k == "north" || k == "south" || k == "east" || k == "west":
				errs = append(errs, fmt.Errorf("room %q: extra key %q is a direction word", rm.ID, k))
			}
			if v == "" {
				errs = append(errs, fmt.Errorf("room %q: extra %q has empty text", rm.ID, k))
			}
		}
	}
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
	for _, ch := range w.Channels {
		if !ValidSlug(ch.ID) {
			errs = append(errs, fmt.Errorf("channel %q: id is not a valid slug", ch.ID))
		}
		if ch.Name == "" {
			errs = append(errs, fmt.Errorf("channel %q: empty name", ch.ID))
		}
	}
	for _, q := range w.Quests {
		if !ValidSlug(q.ID) {
			errs = append(errs, fmt.Errorf("quest %q: id is not a valid slug", q.ID))
		}
		if q.Name == "" {
			errs = append(errs, fmt.Errorf("quest %q: empty name", q.ID))
		}
	}
	return errs
}

// ruleUniqueness: ids unique within each of the six lists (§7.5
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
	seen = map[string]bool{}
	for _, ch := range w.Channels {
		if seen[ch.ID] {
			errs = append(errs, fmt.Errorf("duplicate channel id %q", ch.ID))
		}
		seen[ch.ID] = true
	}
	seen = map[string]bool{}
	for _, q := range w.Quests {
		if seen[q.ID] {
			errs = append(errs, fmt.Errorf("duplicate quest id %q", q.ID))
		}
		seen[q.ID] = true
	}
	return errs
}

// ruleReferences: exit targets are rooms, room realms are realms,
// room `items` are itemtypes (M5 Item 0; M6 adds the `in` holder
// rules), chartype drops are itemtypes, chartype room and schedule
// entries are rooms; schedule steps are announced-connected (incl. the
// wrap) and the spawn starts the loop (§7.5 rule 3, §4.15.3).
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
	isContainer := map[string]bool{}
	for _, it := range w.Itemtypes {
		items[it.ID] = true
		isContainer[it.ID] = it.Behaviour == "container"
	}

	for _, rm := range w.Rooms {
		if rm.Realm != "" && !realms[rm.Realm] {
			errs = append(errs, fmt.Errorf("room %q: realm %q is not a realm", rm.ID, rm.Realm))
		}
		// M5 Item 0: a room's static placement names existing
		// itemtypes only (an unknown id would seed-refuse at boot
		// otherwise — the error belongs at the Load gate). M6 Item 0:
		// an `in` target must be a ground placement (in entry) of the
		// same room's list whose itemtype is a container — the seed
		// attaches contents to that room's minted ground instance.
		for _, entry := range rm.Items {
			if !items[entry.Type] {
				errs = append(errs, fmt.Errorf("room %q: item %q is not an itemtype", rm.ID, entry.Type))
				continue
			}
			if entry.In == "" {
				continue
			}
			foundType, foundGround := false, false
			for _, other := range rm.Items {
				if other.Type != entry.In {
					continue
				}
				foundType = true
				if other.In == "" {
					foundGround = true
					break
				}
			}
			switch {
			case !foundType:
				errs = append(errs, fmt.Errorf("room %q: item %q: in target %q is not placed in this room",
					rm.ID, entry.Type, entry.In))
			case !foundGround:
				errs = append(errs, fmt.Errorf("room %q: item %q: in target %q is not a ground placement",
					rm.ID, entry.Type, entry.In))
			case !isContainer[entry.In]:
				errs = append(errs, fmt.Errorf("room %q: item %q: in target %q is not a container",
					rm.ID, entry.Type, entry.In))
			}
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
// (§7.5 rule 7, §7.3 hp rule — the broker (chartype id factor));
// itemtype price ≥ 1 and ≥ value when present (Q1b §7.4); and — C8 —
// a quest giver's chart never fights: hp > 0 or damage > 0 on a
// giver is refused (absent hp reads as 0, so the shipped givers pass;
// the giver id set comes from w.Quests, and a giver that is not a
// chartype at all is rule 12's report).
func ruleNumbers(w *World) []error {
	var errs []error
	for _, it := range w.Itemtypes {
		if it.Value < 0 {
			errs = append(errs, fmt.Errorf("itemtype %q: value %d must be >= 0", it.ID, it.Value))
		}
		// Q1b §7.4 price rules: a present price is ≥ 1 and ≥ value
		// (arbitrage guard). Plain-int optional — 0 reads as absent.
		switch {
		case it.Price < 0:
			errs = append(errs, fmt.Errorf("itemtype %q: price %d must be >= 1", it.ID, it.Price))
		case it.Price > 0 && it.Price < it.Value:
			errs = append(errs, fmt.Errorf("itemtype %q: price %d must be >= value %d", it.ID, it.Price, it.Value))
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
	// C8: a quest giver never fights — hp > 0 or damage > 0 on the
	// giver's chart is refused (rule 7's numbers home; rule 7's own
	// hp-0 clause above stays as is).
	if givers := giverSet(w); len(givers) > 0 {
		for _, c := range w.Chartypes {
			if givers[c.ID] && (c.HP > 0 || c.Damage > 0) {
				errs = append(errs, fmt.Errorf(
					"chartype %q: quest giver must have hp 0 and damage 0", c.ID))
			}
		}
	}
	return errs
}

// giverSet is every chartype id declared as a quest's giver in
// content order (C8's ruleNumbers input).
func giverSet(w *World) map[string]bool {
	givers := make(map[string]bool, len(w.Quests))
	for _, q := range w.Quests {
		givers[q.Giver] = true
	}
	return givers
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
