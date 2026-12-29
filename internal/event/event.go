// Package event defines the engine's typed event interface (design
// master-design.md §2): the envelope, Ref, the closed set of slice
// event-type names, and the per-type audience table.
//
// Events are facts: never edited, never withdrawn. Event names are
// permanent — never renamed or reused. Audience is fixed per type and
// is never stored on an event. Refusals are not events. There is no
// persistence here: seq assignment across restarts is the AUDITOR's
// question (§2.6 / §4).
package event

import "time"

// Event is the §2.2 envelope. seq is the only order; at is for display
// only. Type is "subject.verb" from the closed set in §2.4. Data holds
// the per-type fields of §2.4; fields not listed for a type are absent.
type Event struct {
	Seq     uint64         `json:"seq"`
	At      time.Time      `json:"at"`
	Type    string         `json:"type"`
	Actor   Ref            `json:"actor"`
	Subject Ref            `json:"subject"`
	Room    string         `json:"room"` // "" = world scope
	Data    map[string]any `json:"data"`
}

// Ref is {kind, id, name} (§2.2). The zero Ref marks world-caused
// events (actor) or "none" (subject).
type Ref struct {
	Kind RefKind `json:"kind"`
	ID   string  `json:"id"`
	Name string  `json:"name"`
}

// RefKind selects what a Ref's id and name mean (§2.2).
type RefKind string

const (
	KindCharacter RefKind = "character" // instance id; display name
	KindItem      RefKind = "item"      // instance id; display name
	KindRoom      RefKind = "room"      // room slug; room name
	KindRealm     RefKind = "realm"     // realm slug; realm name
	KindSystem    RefKind = "system"    // id "", name ""
)

// RefKinds lists the five §2.2 ref kinds in doc order.
func RefKinds() []RefKind {
	return []RefKind{KindCharacter, KindItem, KindRoom, KindRealm, KindSystem}
}

// Audience is the read-side delivery class of an event type (§2.3).
// It is applied by views, never stored on an event.
type Audience string

const (
	// AudienceRoom delivers to every character in the event's room
	// except the actor, who gets the self view.
	AudienceRoom Audience = "room"
	// AudienceActor delivers only to the actor's own session.
	AudienceActor Audience = "actor"
	// AudienceSubject (D9a) delivers only to the subject's session
	// (the recipient); the actor never receives the event through
	// this audience.
	AudienceSubject Audience = "subject"
	// AudienceChannel (D10b) delivers to every attached session whose
	// character is subscribed to the event's channel (data
	// `channel`); the actor is included when subscribed (they must
	// be, to speak). Non-subscribers never see it — Sees checks
	// membership, not room (§2.3).
	AudienceChannel Audience = "channel"
	// AudienceWorld delivers to every attached session and the
	// notice board.
	AudienceWorld Audience = "world"
)
