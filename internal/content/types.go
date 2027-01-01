// Package content holds the authored, versioned world vocabulary of the
// lattice: realms, rooms, exits, itemtype and chartype templates,
// channels, and quests (design master-design.md §1.2, §9.2). Character
// and item instances are state-layer and never appear here.
//
// The JSON tags on these types match the builder schema of §7.2–§7.4
// and §9.2 exactly; the six file names are fixed by §7.1. Decode rules
// (unknown keys, trailing data, exit-state default) live in Load.
// Validation of decoded worlds is the §7.5 rule set, run by Load.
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

// Flags are room flags. Safe marks a pest-free room (owner rule
// 2027-01-01: no hostile chart home or schedule there; §1.4 — no
// combat starts in a safe room). Any kind may carry it; the shipped
// safe/pest split is pinned in slice_test. The flags object is
// optional in JSON; Safe is a plain bool, so an omitted object
// decodes to the zero value.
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
	// Text is the optional per-exit description `look <direction>`
	// prints (D4 §3.11, §7.2). Absent = the derived "The way …"
	// line. Per-room, NOT symmetric — each side of a link carries
	// its own text or none.
	Text string `json:"text,omitempty"`
	// Door is the D7a §7.2 exit door — the display name only; no
	// lock or key state here (D7b). Announced exits only and
	// symmetric across the link (§7.5 rule 11). Absent = no door.
	Door *Door `json:"door,omitempty"`
}

// Door is one exit's door (D7a §7.2, §4.15.7): its display name,
// e.g. "oak door", plus the optional D7b `key` itemtype slug that
// unlocks it (absent = not lockable). Runtime open/closed/locked
// state lives in state.json's `doors` map, not here.
type Door struct {
	Name string `json:"name"`
	// Key is the D7b §7.2 key: an itemtype slug, symmetric across
	// the link (same key both sides), absent = no lock.
	Key string `json:"key,omitempty"`
}

// Room is a single place a character can be in (§1.2). Realm is a
// slug and may be absent — route and wild rooms are realm-less
// (§1.7, §7.2).
type Room struct {
	ID    string `json:"id"` // slug
	Name  string `json:"name"`
	Realm string `json:"realm,omitempty"`
	Kind  Kind   `json:"kind"`
	// X and Y are the room's grid cell — required integers (§7.2,
	// browser-hud GATE 1 A): x east +, y north + (expansion-plan §1
	// rule 4). Pointers so Validate can tell an absent coordinate
	// from the legal value 0 — the Exchange sits at (0,0).
	X           *int   `json:"x"`
	Y           *int   `json:"y"`
	Description string `json:"description"`
	Exits       []Exit `json:"exits"`
	Flags       Flags  `json:"flags"`
	// Extra is the optional keyword → text map `look <keyword>`
	// reads (D4 §3.11, §7.2): keyword single word (direction words
	// refused by §7.5 rule 8), non-empty text. Absent = none.
	Extra map[string]string `json:"extra,omitempty"`
	// Items is the M6 static room-item placement (M5 Item 0 extended
	// 2026-12-31): entries seed idempotently at engine start beside
	// seedNPCs (seedRoomItems). Each entry is {type, in?} — type is
	// an itemtype id placed on this room's ground; in, when present,
	// names a container itemtype placed by the same room's list and
	// seeds inside that container's minted instance instead (the M6
	// Item 0 container-contents shape). Absent = no placement. Every
	// type must name an existing itemtype (§7.5 rule 3 reference
	// check); an in target must be a ground placement in the same
	// room's list whose itemtype is a container.
	Items []RoomItem `json:"items,omitempty"`
}

// RoomItem is one static room-item placement entry (M6 Item 0): Type
// is the itemtype id seeded onto the room's ground; In, when set,
// names a container itemtype placed by the same room's list — the
// entry seeds inside that container's minted instance with Holder set
// to the container's instance id (store.Item.Holder's item-id form).
type RoomItem struct {
	Type string `json:"type"`
	In   string `json:"in,omitempty"`
}

// Itemtype is the portable-thing template: on a room's ground or in a
// character's pack (§1.2). Value is in marks (§7.4).
type Itemtype struct {
	ID          string `json:"id"` // slug
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       int    `json:"value"`
	// Price is the Q1b §7.4 broker price (2026-12-28): optional, and
	// when present an int ≥ 1 and ≥ Value — the arbitrage guard (a
	// below-value price would mint marks buy-low/sell-high). Absent
	// = the broker sells at Value; offer rule §9.1. Content-authored
	// (R0): no engine markup constant. Plain int like the other
	// optional numerics: 0 reads as absent.
	Price int `json:"price,omitempty"`
	// Behaviour is the D6a §7.4 item behaviour — plain (default
	// when absent) | consumable | container | charged. Effect and
	// Amount ride a consumable only (§7.5 rule 10); container and
	// charged are exercised by later cards.
	Behaviour string `json:"behaviour,omitempty"`
	Effect    string `json:"effect,omitempty"` // hunger | thirst | hp
	Amount    int    `json:"amount,omitempty"`
	// Capacity is the D6b §7.4 container limit: the most item
	// instances the container holds. Present only when behaviour is
	// container and required there (≥ 1, §7.5 rule 10).
	Capacity int `json:"capacity,omitempty"`
	// Charges is the D6c §7.4 starting uses of a charged item.
	// Present only when behaviour is charged and required there
	// (≥ 1, §7.5 rule 10); the per-instance count lives in state.
	Charges int `json:"charges,omitempty"`
	// Stackable is the D13a §7.4 stacking flag (2026-12-29):
	// optional, absent = false — the itemtype never stacks. true
	// makes same-itemtype pack copies merge into one record with
	// qty (§4.2 D13); stacked `use` consumes one unit. Hard-barred
	// true on behaviour container or charged (§7.5 rule 10);
	// equipment is authored without the flag (default false).
	Stackable bool `json:"stackable,omitempty"`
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
	// Ambient is the D5 §4.15.3 NPC voice: an optional cadence
	// block {every, lines} spoken in rotation; absent = no ambient
	// line. Content only — nothing per-NPC is persisted.
	Ambient *Ambient `json:"ambient,omitempty"`
	// Dialogue is the D5 §4.15.3 keyword → response list; absent =
	// answers nothing. Content only.
	Dialogue []DialogueEntry `json:"dialogue,omitempty"`
}

// Ambient is a chartype's timed voice block (D5 §4.15.3, §7.3):
// Every ticks between lines (100..14400), Lines the rotation
// (1..8 entries, each non-empty single-line ≤ 480 bytes — the
// caps are §7.5 rule 9).
type Ambient struct {
	Every int      `json:"every"`
	Lines []string `json:"lines"`
}

// DialogueEntry maps one keyword set to one response (D5 §4.15.3,
// §7.3): Keywords 1..8 lower-case single words, unique across the
// chartype; Response non-empty single-line ≤ 480 bytes.
type DialogueEntry struct {
	Keywords []string `json:"keywords"`
	Response string   `json:"response"`
}

// StepKind is a quest step's closed vocabulary (§9.2): goto, kill,
// acquire, talk. Adding a kind is a design amendment to §9.2, not a
// content edit.
type StepKind string

const (
	StepGoto    StepKind = "goto"    // target: room id
	StepKill    StepKind = "kill"    // target: chartype id; count allowed
	StepAcquire StepKind = "acquire" // target: itemtype id; count allowed
	StepTalk    StepKind = "talk"    // target: chartype id
)

// Quest is a §9.2 commission record — content-authored (R0), loaded
// from `content/quests.json` (sixth fixed file, §7.1) and exposed on
// World for the quest engine. The slice may ship an empty array.
type Quest struct {
	ID   string `json:"id"`   // slug; unique among quests (§7.5 rule 12)
	Name string `json:"name"` // the commission title shown in-world; not a key
	// Giver is the offering chartype id — must exist in content
	// (§7.5 rule 12 reference check).
	Giver string `json:"giver"`
	// Steps is the non-empty ordered step list (§9.2): step N+1 is
	// active only after N completes.
	Steps []QuestStep `json:"steps"`
	// Reward is the optional completion payout {marks ≥ 1} (§9.2);
	// absent = no marks on completion. Pointer so a present but
	// malformed reward is distinguishable from none.
	Reward *QuestReward `json:"reward,omitempty"`
	// Repeatable is the per-quest content choice (§9.2, default
	// false when absent). Plain bool: a non-bool JSON value fails
	// decode (§7.1 strict).
	Repeatable bool `json:"repeatable,omitempty"`
}

// QuestStep is one ordered quest step: `{kind, target, count?}` with
// kind from the closed StepKind set (§9.2). Target validates against
// the kind (§7.5 rule 12); Count, when present, is an int ≥ 1 and is
// permitted only on kill and acquire.
type QuestStep struct {
	Kind   StepKind `json:"kind"`
	Target string   `json:"target"` // room / chartype / itemtype id per kind
	// Count is a pointer so a present 0 is an error (rule 12:
	// "when present … ≥ 1") while an absent count reads as the §9.2
	// default of 1.
	Count *int `json:"count,omitempty"`
}

// QuestReward is a quest's optional completion reward (§9.2): marks
// paid to the character on completion, int ≥ 1. v1 = marks only —
// item or non-marks rewards are parked.
type QuestReward struct {
	Marks int `json:"marks"`
}

// Channel is a world-authored membership topic (D10a, D10c, §7.4): an
// id slug (unique), a non-empty display name, and the optional
// `locked` flag (bool, default false — absent = open; D10c: join
// refuses when true, existing members unaffected). The
// per-membership title is runtime state, §4.2 `channels`. Runtime
// join/leave is state, never content. Lock toggle is content-only
// (builder edits the file; no runtime verb — R0). No permission or
// ban fields. The slice may ship an empty array.
type Channel struct {
	ID     string `json:"id"`               // slug
	Name   string `json:"name"`             // display name; not a key
	Locked bool   `json:"locked,omitempty"` // D10c: join refuses when true
}
