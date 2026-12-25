// Package content holds the authored, versioned world vocabulary of the
// lattice: realms, rooms, exits, itemtype and chartype templates (design
// master-design.md §1.2). Character and item instances are state-layer and
// never appear here.
//
// The JSON tags on these types match the builder schema of §7.2–§7.4
// exactly; the four file names are fixed by §7.1. Decode rules (unknown
// keys, trailing data, exit-state default) live in Load. Validation of
// decoded worlds is the §7.5 rule set, run by Load.
package content

// Direction is the direction of an exit. Full words in data; the short
// forms n/s/e/w exist in text output only (§1.3). The slice uses
// north, south, east, west.
type Direction string

const (
	North Direction = "north"
	South Direction = "south"
	East  Direction = "east"
	West  Direction = "west"
)

// LinkState is the runtime peering state of an exit: announce opens a
// link, withdraw closes it (§1.1, §1.2). The slice ships every link
// announced. An omitted JSON state decodes as "" and Load normalises
// it to Announced (§7.2 default).
type LinkState string

const (
	Announced LinkState = "announced"
	Withdrawn LinkState = "withdrawn"
)

// Kind classifies a room: exchange, gate, route, wild (§1.4).
type Kind string

const (
	KindExchange Kind = "exchange"
	KindGate     Kind = "gate"
	KindRoute    Kind = "route"
	KindWild     Kind = "wild"
)

// Flags are room flags. Only exchange and gate rooms carry Safe (§1.4).
// The flags object is optional in JSON; Safe is a plain bool, so an
// omitted object decodes to the zero value.
type Flags struct {
	Safe bool `json:"safe"`
}

// Realm is an autonomous division of the lattice (§1.2).
type Realm struct {
	ID    string `json:"id"`   // slug
	Name  string `json:"name"` // display name; not a key
	Blurb string `json:"blurb"`
}

// Exit is a link declared on a room: direction, target room id (slug),
// and live peering state (§1.2). State may be omitted in JSON
// (§7.2 default announced).
type Exit struct {
	Direction Direction `json:"direction"`
	Target    string    `json:"target"` // room slug
	State     LinkState `json:"state"`
}

// Room is a single place a character can be in (§1.2). Realm is a
// slug and may be absent — route and wild rooms are realm-less
// (§1.7, §7.2).
type Room struct {
	ID          string `json:"id"` // slug
	Name        string `json:"name"`
	Realm       string `json:"realm,omitempty"`
	Kind        Kind   `json:"kind"`
	Description string `json:"description"`
	Exits       []Exit `json:"exits"`
	Flags       Flags  `json:"flags"`
}

// Itemtype is the portable-thing template: on a room's ground or in a
// character's pack (§1.2). Value is in marks (§7.4).
type Itemtype struct {
	ID          string `json:"id"` // slug
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       int    `json:"value"`
}

// Chartype is the template for an NPC or mob (§1.2, §7.3). Drops are
// itemtype slugs. Room is where the chart spawns (absent = not
// placed); Respawn is seconds after death before re-spawn (0/absent =
// no respawn). Schedule is a list of room slugs in patrol order —
// absent or [] in JSON means stationary (§1.7, §7.3); the field is
// always present in Go.
type Chartype struct {
	ID          string   `json:"id"` // slug
	Name        string   `json:"name"`
	Description string   `json:"description"`
	HP          int      `json:"hp"`
	Damage      int      `json:"damage"`
	XP          int      `json:"xp"`
	Drops       []string `json:"drops,omitempty"` // itemtype slugs
	Aggressive  bool     `json:"aggressive"`
	Room        string   `json:"room,omitempty"`    // spawn room slug; absent = not placed
	Respawn     int      `json:"respawn,omitempty"` // seconds; 0/absent = no respawn
	Schedule    []string `json:"schedule,omitempty"`
}
