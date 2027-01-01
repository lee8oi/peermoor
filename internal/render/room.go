package render

import (
	"sort"
	"strings"
)

// Character is a character present in a room as the snapshot reports
// it: instance id, display name, D12 sdesc ("" = none) and the T19
// C9 kind (hostile|npc|player, "" = the snapshot could not classify),
// in the snapshot's order (the engine excludes the dead and orders by
// name; the Also here line re-sorts by listed form, §5.5).
type Character struct {
	ID    string
	Name  string
	Sdesc string // D12 §3.12: short description, "" = none
	Kind  string // T19 C9 kind, "" = unclassified (no span)
}

// alsoHerePrefix opens the §5.5 occupancy line — one literal for the
// builder and T19's AlsoHereSpans matcher.
const alsoHerePrefix = "Also here: "

// Snapshot is the minimal read-only world view the renderer needs
// (§5.4). Its shape is provisional — the engine / AUDITOR §4 owns the
// real snapshot (§5.8); respec this interface when it lands.
//
// Contracts: Room reports announced exits only, in any order (the
// renderer sorts them N,S,E,W); Ground is the room's ground in ground
// order; Characters is the room's inhabitants in the snapshot's order
// (the engine sorts by name and excludes the dead; the Also here line
// sorts the listed forms CI, §5.5).
type Snapshot interface {
	// Room returns the display name, authored description and the
	// announced exit directions of a room.
	Room(slug string) (name, description string, exits []string, ok bool)
	// Ground returns the display names of items on the room's ground.
	Ground(slug string) []string
	// Characters returns the characters in the room, in the snapshot's
	// order (name order, §5.5).
	Characters(slug string) []Character
	// ItemtypeName resolves an itemtype slug to its display name.
	ItemtypeName(slug string) (string, bool)
	// ChannelName resolves a content channel id to its display name
	// (D10b channel.spoken lines).
	ChannelName(id string) (string, bool)
}

// RoomBlock renders the §5.5 description block: room name,
// description, then — only when present — a blank line and the Exits,
// You see and Also here lines. Exits are listed in the fixed order
// north, south, east, west; sections with no content are omitted,
// including the blank line when no section follows. Also here lists
// each character by listed form (sdesc when set, else display name)
// in listed-form order — sorted case-insensitively by that string
// (D12 §3.12).
func RoomBlock(snap Snapshot, roomSlug string, obs Observer) []string {
	name, desc, exits, ok := snap.Room(roomSlug)
	if !ok {
		return []string{roomSlug}
	}
	lines := []string{name, desc}

	var body []string
	if dirs := SortDirections(exits); len(dirs) > 0 {
		body = append(body, "Exits: "+join(dirs)+".")
	}
	if ground := snap.Ground(roomSlug); len(ground) > 0 {
		body = append(body, "You see "+join(ground)+".")
	}
	var others []string
	for _, c := range snap.Characters(roomSlug) {
		if sameObserver(c, obs) {
			continue
		}
		// D12 §5.5 listed form: sdesc when set, else display name.
		if c.Sdesc != "" {
			others = append(others, c.Sdesc)
		} else {
			others = append(others, c.Name)
		}
	}
	// §5.5 listed-form order: case-insensitive on the listed form;
	// the raw-string tiebreak keeps equal-CI entries deterministic.
	sort.Slice(others, func(i, j int) bool {
		li, lj := strings.ToLower(others[i]), strings.ToLower(others[j])
		if li != lj {
			return li < lj
		}
		return others[i] < others[j]
	})
	if len(others) > 0 {
		body = append(body, alsoHerePrefix+join(others)+".")
	}

	if len(body) > 0 {
		lines = append(lines, "")
		lines = append(lines, body...)
	}
	return lines
}

// sameObserver reports whether a room character is the observer —
// matched on instance id when both sides have one, else on the
// display name (unique among live characters, §1.3).
func sameObserver(c Character, obs Observer) bool {
	if obs.ID != "" && c.ID != "" {
		return c.ID == obs.ID
	}
	return obs.Name != "" && c.Name == obs.Name
}

// SortDirections orders exit directions in the fixed §5.5 order
// north, south, east, west (also used by the server-side affordance
// list, §6.9); any unexpected direction follows, alphabetically.
func SortDirections(dirs []string) []string {
	fixed := []string{"north", "south", "east", "west"}
	seen := map[string]bool{}
	out := make([]string, 0, len(dirs))
	for _, d := range fixed {
		for _, in := range dirs {
			if in == d {
				out = append(out, d)
				seen[d] = true
			}
		}
	}
	var extra []string
	for _, d := range dirs {
		if !seen[d] {
			extra = append(extra, d)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
