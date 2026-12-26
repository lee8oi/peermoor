// Package render turns events and world state into the plain-text
// lines of the text protocol (design master-design.md §5). It is the
// only place prose is produced (§5.4): no markup, no colour, no ANSI.
//
// Lines is a pure function of (event, observer, snapshot). Audience
// filtering (§2.3) runs before this package sees an event — the
// renderer renders only what the observer receives. Refusal lines are
// appended by the verb layer, never here (§5.6).
package render

import (
	"fmt"

	"github.com/lee8oi/peermoor/internal/event"
)

// Observer is the receiving session's view: the character instance id
// used to match the event's recipient, and the display name used to
// keep the observer out of their own "Also here" list. The engine
// supplies the instance id; until the store lands it may be "" (then
// no event renders in second person — respec with §4).
type Observer struct {
	ID   string
	Name string
}

// recipient is the character whose session gets the second-person
// view: the actor, except where §5.6's table addresses the subject —
// the dead, the returned, the one who gained xp or levelled. The
// Actor.ID-else-Subject.ID rule holds everywhere else (confirmed
// §3.6). System/room actors never match a character observer, so
// world events always render in third person.
func recipient(ev event.Event) string {
	switch ev.Type {
	case event.TypeCharacterDied,
		event.TypeCharacterRespawned,
		event.TypeCharacterXPGained,
		event.TypeCharacterLevelUp:
		return ev.Subject.ID
	}
	if ev.Actor.ID != "" {
		return ev.Actor.ID
	}
	return ev.Subject.ID
}

// Lines renders one event for one observer as §5.6 specifies: the
// second-person line when the observer is the recipient, otherwise the
// third-person line. A visible event yields one or more lines, except
// where the table gives "—" (session.connected actor view, room.left
// actor view, combat.ended died, actor-only events seen by others).
// Unknown types are outside the §2.4 contract and yield no lines.
func Lines(ev event.Event, obs Observer, snap Snapshot) []string {
	second := obs.ID != "" && obs.ID == recipient(ev)

	switch ev.Type {
	case event.TypeSessionConnected:
		if second {
			return nil // the room description follows (§5.6)
		}
		return []string{ev.Actor.Name + " appears."}

	case event.TypeSessionDisconnected:
		if second {
			return nil
		}
		return []string{ev.Actor.Name + " leaves."}

	case event.TypeRoomEntered:
		if second {
			if str(ev, "from") == "" {
				return []string{"You arrive in " + roomName(snap, ev.Room) + "."}
			}
			return []string{"You go " + direction(ev) + "."}
		}
		return []string{ev.Actor.Name + " arrives."}

	case event.TypeRoomLeft:
		if second {
			return nil // the entered line covers the actor (§5.6)
		}
		return []string{ev.Actor.Name + " leaves " + direction(ev) + "."}

	case event.TypeChatSpoken:
		if second {
			return []string{`You say, "` + str(ev, "text") + `"`}
		}
		return []string{ev.Actor.Name + ` says, "` + str(ev, "text") + `"`}

	case event.TypeEmotePerformed:
		if second {
			return []string{str(ev, "text")}
		}
		return []string{ev.Actor.Name + " " + str(ev, "text")}

	case event.TypeNoticePosted:
		if second {
			return []string{"You post a notice: " + str(ev, "text")}
		}
		return []string{"A new notice is on the looking glass: " + str(ev, "text")}

	case event.TypeLinkAnnounced:
		return []string{roomName(snap, ev.Room) + " announces " + direction(ev) + "."}

	case event.TypeLinkWithdrawn:
		return []string{roomName(snap, ev.Room) + " withdraws " + direction(ev) + "."}

	case event.TypeCombatStarted:
		if second {
			return []string{"You attack " + ev.Subject.Name + "."}
		}
		if obs.ID != "" && obs.ID == ev.Subject.ID {
			// §4.15: the subject of an NPC-opened fight gets the
			// defender line (the actor's session does not exist).
			return []string{ev.Actor.Name + " attacks you."}
		}
		return []string{ev.Actor.Name + " attacks " + ev.Subject.Name + "."}

	case event.TypeCombatDamage:
		amount := num(ev, "amount")
		if second {
			return []string{fmt.Sprintf("You hit %s for %d. (HP %d→%d)",
				ev.Subject.Name, amount, num(ev, "hp_before"), num(ev, "hp_after"))}
		}
		return []string{fmt.Sprintf("%s hits %s for %d.", ev.Actor.Name, ev.Subject.Name, amount)}

	case event.TypeCombatMiss:
		if second {
			return []string{"You miss " + ev.Subject.Name + "."}
		}
		return []string{ev.Actor.Name + " misses " + ev.Subject.Name + "."}

	case event.TypeCombatEnded:
		if str(ev, "reason") == "died" {
			return nil // the death line follows (§5.6)
		}
		if second {
			return []string{"You break off."}
		}
		return []string{ev.Actor.Name + " breaks off."}

	case event.TypeCharacterDied:
		if second {
			return []string{"You are dead."}
		}
		return []string{ev.Subject.Name + " is dead."}

	case event.TypeCharacterRespawned:
		room := ev.Room
		if room == "" {
			room = str(ev, "room")
		}
		if second {
			return []string{"You return to the lattice at " + roomName(snap, room) + "."}
		}
		return []string{ev.Subject.Name + " appears."}

	case event.TypeCharacterXPGained:
		if second {
			return []string{fmt.Sprintf("You gain %d XP. (total %d)",
				num(ev, "amount"), num(ev, "total"))}
		}
		return nil // actor only (§5.6)

	case event.TypeCharacterLevelUp:
		if second {
			return []string{fmt.Sprintf("You reach level %d.", num(ev, "level"))}
		}
		return []string{fmt.Sprintf("%s reaches level %d.", ev.Subject.Name, num(ev, "level"))}

	case event.TypeItemDropped:
		if second {
			return []string{"You drop " + ev.Subject.Name + "."}
		}
		return []string{ev.Actor.Name + " drops " + ev.Subject.Name + "."}

	case event.TypeItemAcquired:
		if !second {
			return nil // actor only (§5.6)
		}
		switch str(ev, "cause") {
		case "bought":
			return []string{"You buy " + ev.Subject.Name + "."}
		case "looted":
			return []string{"You loot " + ev.Subject.Name + "."} // provisional wording
		default: // picked_up
			return []string{"You pick up " + ev.Subject.Name + "."}
		}

	case event.TypeShopTransaction:
		name := itemName(snap, str(ev, "itemtype"))
		price := num(ev, "price")
		if str(ev, "direction") == "buy" {
			// The slice never emits buy (§1.7); wording provisional.
			if second {
				return []string{fmt.Sprintf("You buy %s for %d marks.", name, price)}
			}
			return []string{fmt.Sprintf("%s buys %s from the broker.", ev.Actor.Name, name)}
		}
		if second {
			return []string{fmt.Sprintf("You sell %s for %d marks.", name, price)}
		}
		return []string{fmt.Sprintf("%s sells %s to the broker.", ev.Actor.Name, name)}
	}
	return nil
}

// roomName resolves a room slug to its display name; a slug the
// snapshot does not know renders as itself.
func roomName(snap Snapshot, slug string) string {
	if snap == nil || slug == "" {
		return slug
	}
	name, _, _, ok := snap.Room(slug)
	if !ok || name == "" {
		return slug
	}
	return name
}

// itemName resolves an itemtype slug to its display name; unknown
// slugs render as themselves.
func itemName(snap Snapshot, slug string) string {
	if snap == nil || slug == "" {
		return slug
	}
	if name, ok := snap.ItemtypeName(slug); ok && name != "" {
		return name
	}
	return slug
}

// direction reads the event's direction, expanding the short text
// forms (§1.3: short forms exist in text only — data carries the full
// word; expansion is defensive).
func direction(ev event.Event) string {
	d := str(ev, "direction")
	switch d {
	case "n":
		return "north"
	case "s":
		return "south"
	case "e":
		return "east"
	case "w":
		return "west"
	}
	return d
}

// str reads a string field from event data.
func str(ev event.Event, key string) string {
	if ev.Data == nil {
		return ""
	}
	s, _ := ev.Data[key].(string)
	return s
}

// num reads an integer field from event data (in-process events may
// carry int; decoded ones float64).
func num(ev event.Event, key string) int {
	if ev.Data == nil {
		return 0
	}
	switch v := ev.Data[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case uint64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}
