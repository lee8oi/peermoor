package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// Handler-side refusal texts. The parse refusals are the §3.6
// constants in internal/verbs; these are the handler refusals.
const (
	// refusalSafeRoom: §3.2 requires attack refused in a safe room
	// before anything is emitted; §3.6 pins no wording — provisional.
	refusalSafeRoom = "You can't start a fight here."
	// refusalNotFighting: §3.2 — flee succeeds only from a fight;
	// wording provisional.
	refusalNotFighting = "You're not in a fight."
	// refusalCarrying: `get` resolved an item already in the pack;
	// wording provisional.
	refusalCarrying = "You already carry that."
	// refusalNotCarrying: `drop`/`sell` resolved an item the actor
	// does not hold; wording provisional.
	refusalNotCarrying = "You're not carrying that."
	// refusalBrokerAbsent: the merchant-absent refusal (§3.2); the
	// spoken merchant name follows the display name per §4.13
	// "Spoken merchant name (re-pinned 2026-12-25)".
	refusalBrokerAbsent = "The broker is not here."
	// noBuysLine answers `list` where the broker trades but buys
	// nothing; wording provisional (§5.7 does not pin list output).
	noBuysLine = "The broker buys nothing."
	// quitLine is §5.3's pinned quit line.
	quitLine = "You step out of the lattice."
)

// DefaultHandlers returns the shipped handler for every slice verb
// (§3.2, §4.6): a map keyed by verb name, complete for verbs.Default.
// The engine installs it in New; tests may copy it, override an entry
// and hand the map back to SetHandlers (which refuses a map missing
// any verb).
func DefaultHandlers(e *Engine) map[string]HandlerFunc {
	return map[string]HandlerFunc{
		"look":      e.handleLook,
		"go":        e.handleGo,
		"say":       e.handleSay,
		"emote":     e.handleEmote,
		"notice":    e.handleNotice,
		"inventory": e.handleInventory,
		"get":       e.handleGet,
		"drop":      e.handleDrop,
		"attack":    e.handleAttack,
		"flee":      e.handleFlee,
		"status":    e.handleStatus,
		"help":      e.handleHelp,
		"sell":      e.handleSell,
		"list":      e.handleList,
		"who":       e.handleWho,
		"quit":      e.handleQuit,
	}
}

// requireActor resolves the acting character; on a missing id it
// returns a refusal outcome so the caller can return early.
func (e *Engine) requireActor(charID string) (*store.Character, Outcome) {
	c, ok := e.st.Characters[charID]
	if !ok {
		return nil, Outcome{Refusal: verbs.RefusalUnknown}
	}
	return c, Outcome{}
}

// --- read-side verbs (render via internal/render, never events) -------------

// handleLook re-renders the §5.5 room block. It reads a fresh
// snapshot of live state rather than the published one: the published
// snapshot lags this drain's earlier submits, so `go` then `look` in
// one tick must show the room the actor now stands in. In the
// Exchange the block is followed by the looking-glass read-back
// (§4.14.4).
func (e *Engine) handleLook(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	return Outcome{Lines: e.roomBlockLines(charID, c.Room, false)}
}

// roomBlockLines is the §5.5 delivery package: the render.RoomBlock
// description block for room, then — in an exchange-kind room — the
// §4.14.4 looking-glass lines. Session-only lines: never events, no
// seq. afterEvent puts the §5.4 blank line first, separating the
// block from the arrival line the commit's push delivers ahead of it
// (go, flee, respawn return); placement and look pass false — no
// event-shaped line precedes them.
func (e *Engine) roomBlockLines(charID, room string, afterEvent bool) []string {
	var lines []string
	if afterEvent {
		lines = append(lines, "")
	}
	snap := BuildSnapshot(e.st, e.world)
	obs := render.Observer{ID: charID}
	if c, ok := e.st.Characters[charID]; ok {
		obs.Name = c.Name
	}
	lines = append(lines, render.RoomBlock(RenderView(snap), room, obs)...)
	if e.exchangeRoom(room) {
		lines = append(lines, glassLines(snap)...)
	}
	return lines
}

// glassLines renders the §4.14.4 looking-glass read-back: the newest
// 5 notices in posting order — the tail of the append-ordered list,
// oldest first, so the newest is the last line — one line each:
// `On the looking glass: "<text>" — <author display name>.` The
// author resolves through the snapshot's character record; a missing
// record (a disconnected guest, an unknown id) renders `unknown`. An
// empty board yields no lines at all.
func glassLines(snap *Snapshot) []string {
	if snap == nil || len(snap.Notices) == 0 {
		return nil
	}
	notices := snap.Notices
	if len(notices) > 5 {
		notices = notices[len(notices)-5:]
	}
	lines := make([]string, 0, len(notices))
	for _, n := range notices {
		author := "unknown"
		if c, ok := snap.Characters[n.Author]; ok {
			author = c.Name
		}
		lines = append(lines, fmt.Sprintf(`On the looking glass: "%s" — %s.`, n.Text, author))
	}
	return lines
}

// handleStatus renders the §5.7 status line from the live character.
func (e *Engine) handleStatus(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	return Outcome{Lines: []string{render.StatusLine(render.Status{
		Name:   c.Name,
		Level:  c.Level,
		HP:     c.HP,
		MaxHP:  c.MaxHP,
		XP:     c.XP,
		NextXP: c.Level * xpPerLevel,
		Marks:  c.Marks,
	})}}
}

// handleInventory renders the §5.7 inventory line: the actor's pack
// grouped by itemtype, in pack (state) order.
func (e *Engine) handleInventory(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	var stacks []render.Stack
	index := map[string]int{}
	for _, it := range e.st.Items {
		if it.Holder != charID {
			continue
		}
		if i, ok := index[it.Itemtype]; ok {
			stacks[i].Count++
			continue
		}
		index[it.Itemtype] = len(stacks)
		stacks = append(stacks, render.Stack{Name: e.itemName(it.Itemtype), Count: 1})
	}
	return Outcome{Lines: []string{render.InventoryLine(stacks)}}
}

// handleWho renders the §5.7 who line: attached characters in
// connection order.
func (e *Engine) handleWho(charID string, p verbs.Parsed) Outcome {
	names := make([]string, 0, len(e.online))
	for _, id := range e.online {
		if c, ok := e.st.Characters[id]; ok {
			names = append(names, c.Name)
		}
	}
	return Outcome{Lines: []string{render.WhoLine(names)}}
}

// handleHelp lists the registry's verbs grouped by Guild, or one
// verb's summary and usage line (§3.6 format). An unknown topic is
// the §3.6 unknown-word refusal.
func (e *Engine) handleHelp(charID string, p verbs.Parsed) Outcome {
	text, ok := e.reg.Help(p.Word)
	if !ok {
		return Outcome{Refusal: verbs.RefusalUnknown}
	}
	return Outcome{Lines: strings.Split(text, "\n")}
}

// handleQuit delivers §5.3's one line and ends the session: the
// character is left where it stands (§3.2). The drain closes the sink
// after the line — the transport's signal to drop the connection.
func (e *Engine) handleQuit(charID string, p verbs.Parsed) Outcome {
	return Outcome{Lines: []string{quitLine}, Quit: true}
}

// --- talk verbs -------------------------------------------------------------

// handleSay emits chat.spoken with the rest of the line verbatim
// (§3.2 text verbs keep interior spaces).
func (e *Engine) handleSay(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeChatSpoken,
		Actor: refOf(c),
		Room:  c.Room,
		Data:  map[string]any{"text": p.Text},
	}}}
}

// handleEmote emits emote.performed with the rest of the line
// verbatim.
func (e *Engine) handleEmote(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeEmotePerformed,
		Actor: refOf(c),
		Room:  c.Room,
		Data:  map[string]any{"text": p.Text},
	}}}
}

// handleNotice posts to the looking glass: the notice persists in
// state (§4.2, §7.7) and notice.posted goes out world-audience. The
// event's room is the Exchange — that is where the board hangs
// (§1.4, §2.4).
func (e *Engine) handleNotice(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	e.st.Notices = append(e.st.Notices, store.Notice{
		ID:     newNoticeID(),
		At:     time.Now().UTC(),
		Author: charID,
		Text:   p.Text,
	})
	return Outcome{Events: []event.Event{{
		Type:  event.TypeNoticePosted,
		Actor: refOf(c),
		Room:  "exchange",
		Data:  map[string]any{"text": p.Text},
	}}}
}

// --- movement ---------------------------------------------------------------

// handleGo walks through the exit the parser already resolved against
// the room's announced links (§3.2): room.left at the origin, then
// room.entered at the destination (§5.6 order). The §5.5 block (and
// the §4.14.4 read-back in an exchange-kind room) rides AfterLines —
// session-only lines the commit delivers right after the pushed
// arrival line: "You go north.", one blank (§5.4), the block.
func (e *Engine) handleGo(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	target, ok := e.exitTarget(c.Room, p.Word)
	if !ok {
		return Outcome{Refusal: verbs.RefusalNoExit}
	}
	from := c.Room
	c.Room = target
	return Outcome{
		AfterLines: e.roomBlockLines(charID, target, true),
		Events: []event.Event{
			{
				Type:  event.TypeRoomLeft,
				Actor: refOf(c),
				Room:  from,
				Data:  map[string]any{"to": target, "direction": p.Word},
			},
			{
				Type:  event.TypeRoomEntered,
				Actor: refOf(c),
				Room:  target,
				Data:  map[string]any{"from": from, "direction": p.Word},
			},
		},
	}
}

// --- items ------------------------------------------------------------------

// handleGet picks the resolved item off the ground into the pack and
// emits item.acquired (actor audience, §2.4).
func (e *Engine) handleGet(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Item == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	it := e.itemByID(p.Item.ID)
	if it == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if it.Holder == charID {
		return Outcome{Refusal: refusalCarrying}
	}
	if it.Holder != "" {
		return Outcome{Refusal: refusalNotCarrying}
	}
	it.Holder = charID
	it.Room = ""
	return Outcome{Events: []event.Event{{
		Type:    event.TypeItemAcquired,
		Actor:   refOf(c),
		Subject: e.itemRef(*it),
		Room:    c.Room,
		Data:    map[string]any{"itemtype": it.Itemtype, "cause": "picked_up"},
	}}}
}

// handleDrop puts a carried item on the room's ground and emits
// item.dropped (room audience, §2.4).
func (e *Engine) handleDrop(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Item == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	it := e.itemByID(p.Item.ID)
	if it == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if it.Holder != charID {
		return Outcome{Refusal: refusalNotCarrying}
	}
	it.Holder = ""
	it.Room = c.Room
	return Outcome{Events: []event.Event{{
		Type:    event.TypeItemDropped,
		Actor:   refOf(c),
		Subject: e.itemRef(*it),
		Room:    c.Room,
		Data:    map[string]any{"itemtype": it.Itemtype},
	}}}
}

// --- combat -----------------------------------------------------------------

// handleAttack refuses in a safe room before anything is emitted
// (§3.2), then opens the engagement (§4.9.2 strikes from there). A
// target already fighting or a dead starter yields startCombat's nil:
// no event, no refusal (nothing happened).
func (e *Engine) handleAttack(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if e.safeRoom(c.Room) {
		return Outcome{Refusal: refusalSafeRoom}
	}
	if p.Target == nil || p.Target.Self {
		return Outcome{Refusal: verbs.RefusalNoTarget}
	}
	return Outcome{Events: e.startCombat(charID, p.Target.Character.ID)}
}

// handleFlee succeeds only from a fight (§3.2): it ends the
// engagement with combat.ended (fled) and moves the actor through the
// room's first exit in north, south, east, west order. No exit refuses
// and the fight stands.
func (e *Engine) handleFlee(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	idx, other := -1, ""
	for i, eng := range e.combat {
		switch charID {
		case eng.attacker:
			idx, other = i, eng.defender
		case eng.defender:
			idx, other = i, eng.attacker
		}
		if idx >= 0 {
			break
		}
	}
	if idx < 0 {
		return Outcome{Refusal: refusalNotFighting}
	}
	dir, target, ok := e.firstExit(c.Room)
	if !ok {
		return Outcome{Refusal: verbs.RefusalNoExit}
	}
	e.combat = append(e.combat[:idx], e.combat[idx+1:]...)
	from := c.Room
	c.Room = target

	evs := []event.Event{{
		Type:  event.TypeCombatEnded,
		Actor: refOf(c),
		Room:  from,
		Data:  map[string]any{"reason": "fled"},
	}}
	if foe, ok := e.st.Characters[other]; ok {
		evs[0].Subject = refOf(foe)
	}
	return Outcome{
		// §5.5: the block follows the break-off/arrival lines, same
		// shape as a go arrival (session-only, no seq).
		AfterLines: e.roomBlockLines(charID, target, true),
		Events: append(evs,
			event.Event{
				Type:  event.TypeRoomLeft,
				Actor: refOf(c),
				Room:  from,
				Data:  map[string]any{"to": target, "direction": dir},
			},
			event.Event{
				Type:  event.TypeRoomEntered,
				Actor: refOf(c),
				Room:  target,
				Data:  map[string]any{"from": from, "direction": dir},
			},
		),
	}
}

// --- trade ------------------------------------------------------------------

// handleSell sells one carried item to the broker at the itemtype's
// value (§1.7): the broker buys only where it trades — the Exchange
// in the slice (§3.2) — otherwise the §3.2 refusal, before the item
// is touched. Marks move, the instance leaves the world, and
// shop.transaction goes to the room (§2.4).
func (e *Engine) handleSell(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !e.brokerHere(c.Room) {
		return Outcome{Refusal: refusalBrokerAbsent}
	}
	if p.Item == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	idx := e.itemIndex(p.Item.ID)
	if idx < 0 {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	it := e.st.Items[idx]
	if it.Holder != charID {
		return Outcome{Refusal: refusalNotCarrying}
	}
	price := e.itemValue(it.Itemtype)
	e.st.Items = append(e.st.Items[:idx], e.st.Items[idx+1:]...)
	c.Marks += price
	return Outcome{Events: []event.Event{{
		Type:  event.TypeShopTransaction,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"itemtype":  it.Itemtype,
			"quantity":  1,
			"price":     price,
			"direction": "sell",
		},
	}}}
}

// handleList shows what the broker buys: every itemtype worth marks,
// at its value. Refused where the broker is not (§3.2). The line
// shape is provisional — §5.7 pins no list output.
func (e *Engine) handleList(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !e.brokerHere(c.Room) {
		return Outcome{Refusal: refusalBrokerAbsent}
	}
	var parts []string
	if e.world != nil {
		for _, it := range e.world.Itemtypes {
			if it.Value > 0 {
				parts = append(parts, it.Name+" ("+strconv.Itoa(it.Value)+" marks)")
			}
		}
	}
	if len(parts) == 0 {
		return Outcome{Lines: []string{noBuysLine}}
	}
	return Outcome{Lines: []string{"The broker buys: " + strings.Join(parts, ", ") + "."}}
}

// --- world lookups (tick-goroutine only) ------------------------------------

// exitTarget resolves dir against the room's announced exits (§3.2:
// withdrawn and missing links are not traversable).
func (e *Engine) exitTarget(room, dir string) (string, bool) {
	if e.world == nil {
		return "", false
	}
	for i := range e.world.Rooms {
		rm := &e.world.Rooms[i]
		if rm.ID != room {
			continue
		}
		for _, x := range rm.Exits {
			if x.State == content.Announced && string(x.Direction) == dir {
				return x.Target, true
			}
		}
		return "", false
	}
	return "", false
}

// firstExit is the flee order (§3.2): the room's first announced exit
// in north, south, east, west order.
func (e *Engine) firstExit(room string) (dir, target string, ok bool) {
	if e.world == nil {
		return "", "", false
	}
	var rm *content.Room
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == room {
			rm = &e.world.Rooms[i]
			break
		}
	}
	if rm == nil {
		return "", "", false
	}
	for _, d := range []content.Direction{content.North, content.South, content.East, content.West} {
		for _, x := range rm.Exits {
			if x.Direction == d && x.State == content.Announced {
				return string(d), x.Target, true
			}
		}
	}
	return "", "", false
}

// safeRoom reports the room's safe flag (§1.4): no combat there.
func (e *Engine) safeRoom(room string) bool {
	if e.world == nil {
		return false
	}
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == room {
			return e.world.Rooms[i].Flags.Safe
		}
	}
	return false
}

// exchangeRoom reports whether the room is the Exchange (§1.4: the
// slice's one room of kind exchange). The broker's presence and the
// looking-glass read-back both key on that kind (§3.2, §4.14.4).
func (e *Engine) exchangeRoom(room string) bool {
	if e.world == nil {
		return false
	}
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == room {
			return e.world.Rooms[i].Kind == content.KindExchange
		}
	}
	return false
}

// brokerHere reports whether the broker trades in this room. §3.2
// binds selling to where the merchant is present — the Exchange in
// the slice (§1.4), the same room-kind predicate as the looking
// glass (§4.14.4). Content carries no merchant flag, so the slice
// rule keys on the exchange room kind (DESIGNER: a world may want a
// real merchant flag).
func (e *Engine) brokerHere(room string) bool {
	return e.exchangeRoom(room)
}

// itemByID returns the live item instance with the given id, or nil.
func (e *Engine) itemByID(id string) *store.Item {
	if i := e.itemIndex(id); i >= 0 {
		return &e.st.Items[i]
	}
	return nil
}

// itemIndex is itemByID's index form (-1 when absent).
func (e *Engine) itemIndex(id string) int {
	for i := range e.st.Items {
		if e.st.Items[i].ID == id {
			return i
		}
	}
	return -1
}

// itemName resolves an itemtype slug to its display name; an unknown
// slug renders as itself (defensive — state refs are validated).
func (e *Engine) itemName(slug string) string {
	if e.world != nil {
		for _, it := range e.world.Itemtypes {
			if it.ID == slug {
				return it.Name
			}
		}
	}
	return slug
}

// itemValue is the itemtype's worth in marks (§1.7: the broker buys
// at value).
func (e *Engine) itemValue(slug string) int {
	if e.world != nil {
		for _, it := range e.world.Itemtypes {
			if it.ID == slug {
				return it.Value
			}
		}
	}
	return 0
}

// itemRef is the §2.2 item Ref of an emitted event: instance id and
// display name.
func (e *Engine) itemRef(it store.Item) event.Ref {
	return event.Ref{Kind: event.KindItem, ID: it.ID, Name: e.itemName(it.Itemtype)}
}

// newNoticeID mints n_<16 hex>, mirroring the ch_<16 hex> instance
// id style (§4.2 does not pin the format). crypto/rand, like the
// guest-name generator.
func newNoticeID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // crypto/rand never fails on this platform
	return "n_" + hex.EncodeToString(b[:])
}
