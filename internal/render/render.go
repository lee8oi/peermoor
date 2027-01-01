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
	"strings"

	"github.com/lee8oi/peermoor/internal/event"
)

// diedWords is the S2 per-pest finishing table (display only): a
// chart's npc-<chartype-slug> id keys the slug directly. The killer
// (the event's actor) reads the "you" line; everyone else in the
// room reads the third-person line. A chart outside the table — and
// a player subject, which takes the knocked-offline set below —
// never consults it.
var diedWords = map[string]struct{ you, others string }{
	"road-tramp":        {"You filter out the spam blob.", "The spam blob is filtered out."},
	"toll-taker":        {"You mute the reply troll.", "The reply troll is muted and wanders off."},
	"flapper":           {"You smooth out the glitch gremlin.", "The glitch gremlin smooths out and fades away."},
	"hot-aisle-crawler": {"You speed up the lag slug, and it zooms off.", "The lag slug speeds up and zooms off."},
	"stray-ping":        {"You close the pop-up pest.", "The pop-up pest is closed."},
	"loose-patch":       {"You untangle the cable and coil it up neatly.", "The tangled cable is untangled and neatly coiled."},
}

// isChartID reports whether a character ref id is a chart instance
// (npc-<chartype-slug>); players carry ch_<hex> ids instead.
func isChartID(id string) bool { return strings.HasPrefix(id, "npc-") }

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

	case event.TypeChatWhispered:
		// D8 three views: whisperer (second), subject, others (no text).
		if second {
			return []string{"You whisper to " + ev.Subject.Name + ": " + str(ev, "text")}
		}
		if obs.ID != "" && obs.ID == ev.Subject.ID {
			return []string{ev.Actor.Name + " whispers to you: " + str(ev, "text")}
		}
		return []string{ev.Actor.Name + " whispers to " + ev.Subject.Name + "."}

	case event.TypePageSent:
		// D9a: audience subject — only the recipient's session Sees
		// this event. The actor's `You page …` is a session-only
		// Outcome.Lines from the handler (never rendered here in
		// delivery); the second branch is defensive for the table test.
		if second {
			return []string{"You page " + ev.Subject.Name + ": " + str(ev, "text")}
		}
		if obs.ID != "" && obs.ID == ev.Subject.ID {
			return []string{ev.Actor.Name + " pages you: " + str(ev, "text")}
		}
		return nil // no room/world view

	case event.TypeChannelSpoken:
		// D10b §5.6: audience channel — the speaker (when
		// subscribed) gets the actor line, every other subscriber
		// the third-person line, prefixed with the speaker's title
		// when the optional data `title` is present (baked in at
		// emit; absent = no prefix).
		name := channelName(snap, str(ev, "channel"))
		if second {
			return []string{"You channel " + name + ": " + str(ev, "text")}
		}
		line := ev.Actor.Name + " channels " + name + ": " + str(ev, "text")
		if title := str(ev, "title"); title != "" {
			line = "[" + title + "] " + line
		}
		return []string{line}

	case event.TypeMailSent:
		// D11a: audience subject — only the recipient's session Sees
		// this event. The actor's `You mail …` is a session-only
		// Outcome.Lines from the handler (never rendered here in
		// delivery); the second branch is defensive for the table
		// test. The body is never in the event (data {subject}).
		if second {
			return []string{"You mail " + ev.Subject.Name + ": " + str(ev, "subject") + "."}
		}
		if obs.ID != "" && obs.ID == ev.Subject.ID {
			return []string{ev.Actor.Name + " sends you mail: " + str(ev, "subject") + "."}
		}
		return nil // no room/world view

	case event.TypeEmotePerformed:
		if second {
			return []string{str(ev, "text")}
		}
		// D1 §3.8: a semipose (`posed: true`) joins name and text
		// with no space; absent/false keeps the space (§5.6).
		if flag(ev, "posed") {
			return []string{ev.Actor.Name + str(ev, "text")}
		}
		return []string{ev.Actor.Name + " " + str(ev, "text")}

	case event.TypeNoticePosted:
		if second {
			return []string{"You post a notice: " + str(ev, "text")}
		}
		return []string{"A new notice is on the looking glass: " + str(ev, "text")}

	case event.TypeItemUsed:
		if second {
			return []string{"You use " + ev.Subject.Name + "."}
		}
		return []string{ev.Actor.Name + " uses " + ev.Subject.Name + "."}

	case event.TypeDoorChanged:
		name := str(ev, "door")
		// state open | locked | closed. NOTE (D7b flag): unlock
		// emits state "closed" exactly like close, so §5.6's
		// "You unlock the <door>." line is unreachable from the
		// pinned data — unlock renders as close until door.changed
		// gains a discriminator.
		switch str(ev, "state") {
		case "open":
			if second {
				return []string{"You open the " + name + "."}
			}
			return []string{ev.Actor.Name + " opens the " + name + "."}
		case "locked":
			if second {
				return []string{"You lock the " + name + "."}
			}
			return []string{ev.Actor.Name + " locks the " + name + "."}
		default: // closed
			if second {
				return []string{"You close the " + name + "."}
			}
			return []string{ev.Actor.Name + " closes the " + name + "."}
		}

	case event.TypeLinkAnnounced:
		return []string{roomName(snap, ev.Room) + " announces " + direction(ev) + "."}

	case event.TypeLinkWithdrawn:
		return []string{roomName(snap, ev.Room) + " withdraws " + direction(ev) + "."}

	case event.TypeCombatStarted:
		if second {
			return []string{"You start clearing " + ev.Subject.Name + "."}
		}
		if obs.ID != "" && obs.ID == ev.Subject.ID {
			// §4.15: the subject of an NPC-opened fight gets the
			// defender line (the actor's session does not exist).
			return []string{ev.Actor.Name + " starts a scuffle with you."}
		}
		return []string{ev.Actor.Name + " starts a scuffle with " + ev.Subject.Name + "."}

	case event.TypeCombatDamage:
		amount := num(ev, "amount")
		if second {
			return []string{fmt.Sprintf("You nudge %s for %d. (HP %d→%d)",
				ev.Subject.Name, amount, num(ev, "hp_before"), num(ev, "hp_after"))}
		}
		return []string{fmt.Sprintf("%s nudges %s for %d.", ev.Actor.Name, ev.Subject.Name, amount)}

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
		// S2: a chart subject takes the per-pest finishing line —
		// the killer (the actor) reads the "you" form, everyone
		// else the third-person form (a slug outside the table is
		// cleared for both audiences). A player subject takes the
		// knocked-offline set: the victim's own two-line notice
		// (one-shot at the knock-out; no countdown ticks) and the
		// one-line room view.
		if isChartID(ev.Subject.ID) {
			if w, ok := diedWords[strings.TrimPrefix(ev.Subject.ID, "npc-")]; ok {
				if ev.Actor.ID != "" && obs.ID == ev.Actor.ID {
					return []string{w.you}
				}
				return []string{w.others}
			}
			return []string{ev.Subject.Name + " is cleared."}
		}
		if second {
			return []string{
				"You've been knocked offline for a moment.",
				"You'll be back online at The Exchange in 10 seconds.",
			}
		}
		return []string{ev.Subject.Name + " is knocked offline for a moment."}

	case event.TypeCharacterRespawned:
		room := ev.Room
		if room == "" {
			room = str(ev, "room")
		}
		if second {
			return []string{"You're back online at " + roomName(snap, room) + "."}
		}
		// S2: the respawn site's room view branches on the subject
		// — a chart pops back up, a player is back online. The
		// session.connect "appears." line (above) is a different
		// event and stays.
		if isChartID(ev.Subject.ID) {
			return []string{ev.Subject.Name + " pops back up, like things always do on the internet."}
		}
		return []string{ev.Subject.Name + " is back online."}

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
			return []string{"You collect " + ev.Subject.Name + "."} // cause value stays "looted"
		default: // picked_up
			return []string{"You pick up " + ev.Subject.Name + "."}
		}

	case event.TypeShopTransaction:
		name := itemName(snap, str(ev, "itemtype"))
		price := num(ev, "price")
		if str(ev, "direction") == "buy" {
			// Q3b §5.6 pins both buy rows (the `buy` verb emits
			// them); §1 quantity suffix mirrors the sell rule —
			// quantity > 1 rides an (xN) suffix, 1 and absent
			// (num → 0) keep the plain rows byte-identical.
			if q := num(ev, "quantity"); q > 1 {
				if second {
					return []string{fmt.Sprintf("You buy %s (x%d) for %d marks.", name, q, price)}
				}
				return []string{fmt.Sprintf("%s buys %s (x%d) from the broker.", ev.Actor.Name, name, q)}
			}
			if second {
				return []string{fmt.Sprintf("You buy %s for %d marks.", name, price)}
			}
			return []string{fmt.Sprintf("%s buys %s from the broker.", ev.Actor.Name, name)}
		}
		// §5.6 sell quantity suffix: quantity > 1 rides an (xN)
		// suffix; 1 and absent (num → 0) keep the plain rows.
		if q := num(ev, "quantity"); q > 1 {
			if second {
				return []string{fmt.Sprintf("You sell %s (x%d) for %d marks.", name, q, price)}
			}
			return []string{fmt.Sprintf("%s sells %s (x%d) to the broker.", ev.Actor.Name, name, q)}
		}
		if second {
			return []string{fmt.Sprintf("You sell %s for %d marks.", name, price)}
		}
		return []string{fmt.Sprintf("%s sells %s to the broker.", ev.Actor.Name, name)}

	case event.TypeQuestAccepted:
		// Q3b §5.6: all four quest events are audience actor —
		// the room never hears them; `<name>` is the content name
		// baked into data at emit.
		if !second {
			return nil // actor only (§5.6)
		}
		return []string{"You accept the commission: " + str(ev, "name") + "."}

	case event.TypeQuestStepAdvanced:
		if !second {
			return nil // actor only (§5.6)
		}
		// N is the new step shown 1-based (data.step + 1).
		return []string{fmt.Sprintf("You advance %s to step %d.",
			str(ev, "name"), num(ev, "step")+1)}

	case event.TypeQuestCompleted:
		if !second {
			return nil // actor only (§5.6)
		}
		// `(+N marks)` renders only when data.marks is present
		// (reward paid); without a reward the short form stands.
		if _, ok := ev.Data["marks"]; ok {
			return []string{fmt.Sprintf("You complete %s. (+%d marks)",
				str(ev, "name"), num(ev, "marks"))}
		}
		return []string{"You complete " + str(ev, "name") + "."}

	case event.TypeQuestAbandoned:
		if !second {
			return nil // actor only (§5.6)
		}
		return []string{"You abandon the commission: " + str(ev, "name") + "."}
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

// channelName resolves a content channel id to its display name
// (D10b); unknown ids render as themselves.
func channelName(snap Snapshot, id string) string {
	if snap == nil || id == "" {
		return id
	}
	if name, ok := snap.ChannelName(id); ok && name != "" {
		return name
	}
	return id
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

// flag reads a boolean field from event data (optional fields:
// absent = false, §2.4).
func flag(ev event.Event, key string) bool {
	if ev.Data == nil {
		return false
	}
	b, _ := ev.Data[key].(bool)
	return b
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
