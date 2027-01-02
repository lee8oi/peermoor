package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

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
	// wording provisional. D13 (2026-12-29): RETIRED for `get` — the
	// get-line goes unused (in-reach resolution never fires it); the
	// constant stays for the §4.13 pin list.
	refusalCarrying = "You already carry that."
	// refusalNotCarrying: `drop`/`sell` resolved an item the actor
	// does not hold; wording provisional.
	refusalNotCarrying = "You're not carrying that."
	// refusalStackCap: D13 §5.6 — a `get` merge into a held stack at
	// the §4.2 cap (qty 100); both copies kept, no data loss.
	refusalStackCap = "You can't carry any more of those."
	// refusalBrokerAbsent: the merchant-absent refusal (§3.2); the
	// spoken merchant name follows the display name per §4.13
	// "Spoken merchant name (re-pinned 2026-12-25)".
	refusalBrokerAbsent = "The broker is not here."
	// noBuysLine answers `list` where the broker trades but buys
	// nothing; wording pinned by §4.13.
	noBuysLine = "The broker buys nothing."
	// refusalNotOffered / refusalNoMarks: the buy side's refusals —
	// re-pinned word-for-word at Q3b (§5.6); they ride both the
	// direct buyFromBroker call and the `buy` verb.
	refusalNotOffered = "The broker doesn't sell that."
	refusalNoMarks    = "You don't have that many marks."
	// refusalBuyTooMany: §1 quantity-shape refusal (N > 100), §5.6
	// live-test pin — checked before phrase resolution (input shape
	// ahead of content lookup).
	refusalBuyTooMany = "You can't buy that many."
	// noSellsLine answers bare `buy` where the broker trades but
	// offers nothing; wording pinned at Q3b (§5.6, mirrors noBuysLine).
	noSellsLine = "The broker sells nothing."
	// quitLine is §5.3's pinned quit line.
	quitLine = "You step out of the lattice."
	// D6a §4.15.4 `use` refusals (wording pinned there).
	refusalNotInPack     = "You don't have that."
	refusalNotConsumable = "You can't use that."
	refusalNotHungry     = "You're not hungry."
	refusalNotThirsty    = "You're not thirsty."
	refusalFullHealth    = "You're already at full health."
	// D6b §4.15.5 container refusals (wording pinned there); the
	// two Fmt forms name the container's display name.
	refusalNotContainer = "That won't hold anything."
	refusalDepth        = "You can't put a container in a container."
	refusalFullFmt      = "The %s is full."
	refusalNotInContFmt = "You don't see that in the %s."
	// D7a §4.15.7 door refusals (wording pinned there).
	refusalAlreadyOpen   = "It's already open."
	refusalAlreadyClosed = "It's already closed."
	refusalDoorShutFmt   = "The %s is closed."
	// D7b §4.15.7 §5 lock refusals (wording pinned there).
	refusalNoLock        = "That door has no lock."
	refusalMustBeClosed  = "It must be closed first."
	refusalAlreadyLocked = "It's already locked."
	refusalNotLocked     = "It's not locked."
	refusalDoorLockedFmt = "The %s is locked."
	refusalCantPick      = "You can't pick locks."
	// D8 whisper self-target refusal (wording pinned in D8).
	refusalWhisperSelf = "You can't whisper to yourself."
	// D9a page refusals (wording pinned in D9a).
	refusalPageSelf     = "You can't page yourself."
	refusalNoPageAnyone = "You haven't paged anyone."
	// D9b sender refusal when the target blocks pages (D9 card).
	refusalPageBlocked = "They are not taking pages."
	// D10a §3.2 channel join/leave/list (wording pinned there): the
	// refusals (unknown, not a member, already a member, usage) and
	// the fmt lines the handler stamps with the channel's display
	// name. D10b (§3.2) grows the usage line with recall, title and
	// the speak form, and adds the recall/title lines. D10c (§3.2)
	// adds the locked-join refusal.
	refusalNoChannel      = "No such channel."
	refusalNotInChannel   = "You aren't in that channel."
	refusalAlreadyChannel = "You are already in that channel."
	refusalChannelLocked  = "That channel is locked."
	refusalChannelUsage   = "Channel usage: channel join <name>, channel leave <name>, channel list, channel recall <name>, channel title <name> <text>, channel <name> <text>."
	channelJoinFmt        = "You join %s."
	channelLeaveFmt       = "You leave %s."
	channelListFmt        = "Channels: %s."
	noChannelsLine        = "You are in no channels."
	channelTitleSet       = "Title set."
	channelTitleClear     = "Title cleared."
	channelRecallFmt      = "[%s] %s: %s"
	noChannelHistoryLine  = "No channel history."
	// D11a §3.2 mail refusals and lines (wording pinned there); the
	// usage line is §3.2's full subcommand pin (delete + reply
	// landed with D11b). Unknown-name and ambiguous reuse the §3.3
	// constants (same words as §3.2 pins); empty text is the §3.6
	// no-words refusal. D11b adds the unread header, the delete
	// line and the `Re:` reply path (wording pinned there too).
	refusalMailSelf  = "You can't mail yourself."
	refusalMailFull  = "Their mailbox is full."
	refusalMailUsage = "Mail usage: mail list, mail read <n>, mail delete <n>, mail reply <n> <text>, mail send <name> <subject> = <text>."
	noMailLine       = "You have no mail."
	noSuchMailLine   = "No such message."
	mailUnreadHdrFmt = "Your mail (%d unread):"
	mailDeletedLine  = "Message deleted."
	// §4.2 caps (80-byte subject, 480-byte text); wording unpinned —
	// provisional, mirroring the attr/sdesc "too long" pattern.
	refusalMailSubjectLong = "That subject is too long."
	refusalMailTextLong    = "That text is too long."
	refusalMailTextLine    = "Mail text must be one line."
	// Q3b §5.6 `abandon` refusals (wording pinned there): no
	// accepted quests at all, and no prefix match among them (a
	// completed quest's name lands here — completed is never
	// targetable, §9.3).
	refusalNoCommissions = "You have no commissions to abandon."
	refusalNoCommission  = "You have no commission by that name."
	// C6 §5.6 `talk`/`quests` lines (wording pinned there; T09):
	// the nothing-to-say answer templates the target's display name
	// minus its leading article (the §5.6 gap — the broker pin
	// reproduces byte-exact: "the broker" → "The broker has nothing
	// to say."); the empty `quests` list follows the no-mail /
	// no-channels empty-list precedent (a line, not a refusal).
	nothingToSayFmt   = "The %s has nothing to say."
	noCommissionsLine = "You have no commissions."
	// D13 §4.9.1 dead-state action gate (wording pinned there):
	// every verb except `look` while `dead`. Static — no timer math.
	refusalDead = "You're still offline. You'll be back online at The Exchange."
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
		"whisper":   e.handleWhisper,
		"page":      e.handlePage,
		"block":     e.handleBlock,
		"unblock":   e.handleUnblock,
		"channel":   e.handleChannel,
		"mail":      e.handleMail,
		"sdesc":     e.handleSdesc,
		"inventory": e.handleInventory,
		"get":       e.handleGet,
		"drop":      e.handleDrop,
		"use":       e.handleUse,
		"put":       e.handlePut,
		"open":      e.handleOpen,
		"close":     e.handleClose,
		"lock":      e.handleLock,
		"unlock":    e.handleUnlock,
		"pick":      e.handlePick,
		"clear":     e.handleAttack,
		"flee":      e.handleFlee,
		"status":    e.handleStatus,
		"help":      e.handleHelp,
		"sell":      e.handleSell,
		"list":      e.handleList,
		"buy":       e.handleBuy,
		"who":       e.handleWho,
		"quit":      e.handleQuit,
		"roll":      e.handleRoll,
		"away":      e.handleAway,
		"ignore":    e.handleIgnore,
		"unignore":  e.handleUnignore,
		"describe":  e.handleDescribe,
		"attr":      e.handleAttr,
		"profile":   e.handleProfile,
		"time":      e.handleTime,
		"abandon":   e.handleAbandon,
		"inspect":   e.handleInspect,
		"talk":      e.handleTalk,
		"quests":    e.handleQuests,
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
	// D6b §4.15.5: `look in <container>` — the third form; lists
	// the contents, session-only, no block re-render.
	if p.Text != "" {
		return e.lookIn(c, p.Text)
	}
	// D4 §3.11 / C3 T08: `look <phrase>` resolves a direction among
	// announced exits, else a room extra keyword, else the room's
	// glass line, a character, or an item — session-only lines, no
	// block re-render. Bare `look` (and the empty line, §3.3) is
	// the unchanged §5.5 block.
	if p.Word != "" {
		return e.lookWord(c, p.Word)
	}
	return Outcome{Lines: e.roomBlockLines(charID, c.Room, false)}
}

// lookIn lists a container's contents (D6b §4.15.5): "in <container>"
// arrives as the parser's pass-through text; the container resolves
// pack-then-ground, must be a container, and the contents print in
// item-id order.
func (e *Engine) lookIn(c *store.Character, text string) Outcome {
	_, contWord, ok := strings.Cut(text, " ")
	if !ok || strings.TrimSpace(contWord) == "" {
		return Outcome{Refusal: refusalNotInPack}
	}
	cont, ref := e.resolveReachable(c.ID, c.Room, strings.TrimSpace(contWord))
	if cont == nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		return Outcome{Refusal: refusalNotInPack}
	}
	itype := e.itemtypeByID(cont.Itemtype)
	if itype == nil || itype.Behaviour != "container" {
		return Outcome{Refusal: refusalNotContainer}
	}
	name := stripArticle(e.itemName(cont.Itemtype))
	contents := e.contentsOf(cont.ID)
	if len(contents) == 0 {
		return Outcome{Lines: []string{fmt.Sprintf("The %s is empty.", name)}}
	}
	names := make([]string, len(contents))
	for i, it := range contents {
		names[i] = e.itemName(it.Itemtype)
	}
	return Outcome{Lines: []string{fmt.Sprintf("The %s holds: %s.",
		name, strings.Join(names, ", "))}}
}

// lookDir canonicalizes a `look` argument as a direction (full or
// short, case-insensitive, §3.11 step 1).
func lookDir(word string) (string, bool) {
	switch strings.ToLower(word) {
	case "north", "n":
		return "north", true
	case "south", "s":
		return "south", true
	case "east", "e":
		return "east", true
	case "west", "w":
		return "west", true
	}
	return "", false
}

// lookWord resolves `look <phrase>` (§3.11 D4 + C3 T08): (1) a
// direction among the room's announced exits — its `text` verbatim,
// else the derived "The way <dir> leads to <Room name>."; a
// non-announced direction refuses You can't go that way. (2) a room
// `extra` keyword, case-insensitive, its text verbatim. (3) `look
// glass` in an exchange-kind room prints the room's glass line — the
// §4.14.4 looking-glass read-back (no content room authors an
// `extra` for it; an empty board yields no lines). (4) a character
// in the room by the C10 three-way match — its description line.
// (5) an item in reach (pack first, then ground) by the C2 four-way
// match — the itemtype description alone, no `inspect` trade lines.
// Else You see no such thing. Precedence direction → room-extra →
// glass line → character → item (gap-list 13, simplest-option; only
// direction-first is pinned). Session-only Lines: no event, no room
// block.
func (e *Engine) lookWord(c *store.Character, word string) Outcome {
	var rm *content.Room
	if e.world != nil {
		for i := range e.world.Rooms {
			if e.world.Rooms[i].ID == c.Room {
				rm = &e.world.Rooms[i]
				break
			}
		}
	}
	if rm == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if dir, ok := lookDir(word); ok {
		for _, x := range rm.Exits {
			if x.State != content.Announced || string(x.Direction) != dir {
				continue
			}
			if x.Text != "" {
				return Outcome{Lines: []string{x.Text}}
			}
			name := x.Target
			if tr := e.roomByID(x.Target); tr != nil {
				name = tr.Name
			}
			return Outcome{Lines: []string{"The way " + dir + " leads to " + name + "."}}
		}
		return Outcome{Refusal: verbs.RefusalNoExit}
	}
	for k, v := range rm.Extra {
		if strings.EqualFold(k, word) {
			return Outcome{Lines: []string{v}}
		}
	}
	// C3 T08: the room's glass line — the looking glass exists only
	// in an exchange-kind room; anywhere else `glass` falls through
	// to characters/items and refuses (no scenery invented).
	if strings.EqualFold(word, "glass") && e.exchangeRoom(c.Room) {
		return Outcome{Lines: glassLines(BuildSnapshot(e.st, e.world))}
	}
	if out, ok := e.lookCharacter(c, word); ok {
		return out
	}
	if it, ref := e.resolveReachableCollapse(c.ID, c.Room, word); ref != "" || it != nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		if ity := e.itemtypeOf(it.Itemtype); ity != nil && ity.Description != "" {
			return Outcome{Lines: []string{ity.Description}}
		}
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	return Outcome{Refusal: verbs.RefusalNoItem}
}

// lookCharacter resolves a C3 look phrase against the room's other
// characters under the C10 three-way rule (T08): a case-insensitive
// prefix of the full name, of the name minus a leading a/an/the, or
// of any word in the name — characters have no slug; commas in the
// phrase are ignored. The actor, the dead and other rooms are out of
// scope (the §5.5 listing set). Zero hits → not found (the caller
// falls through to items); one hit → its description line; several →
// `Which one: …?` naming each match's listed form (sdesc when set,
// else display name) in listed-form CI order — st.Characters is a
// map, so the sort keeps the refusal deterministic.
func (e *Engine) lookCharacter(c *store.Character, phrase string) (Outcome, bool) {
	type hit struct {
		ch     *store.Character
		listed string
	}
	var hits []hit
	for id, ch := range e.st.Characters {
		if id == c.ID || ch.Dead || ch.Room != c.Room {
			continue
		}
		if charNameHit(phrase, ch.Name) {
			listed := ch.Sdesc
			if listed == "" {
				listed = ch.Name
			}
			hits = append(hits, hit{ch: ch, listed: listed})
		}
	}
	switch len(hits) {
	case 0:
		return Outcome{}, false
	case 1:
		return Outcome{Lines: []string{e.lookDesc(hits[0].ch)}}, true
	default:
		sort.Slice(hits, func(i, j int) bool {
			li, lj := strings.ToLower(hits[i].listed), strings.ToLower(hits[j].listed)
			if li != lj {
				return li < lj
			}
			return hits[i].listed < hits[j].listed
		})
		names := make([]string, len(hits))
		for i, h := range hits {
			names[i] = h.listed
		}
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}, true
	}
}

// charNameHit is the C10 three-way character name match (T08): arg
// (lowercased, commas removed — "commas ignored") hits when it is a
// case-insensitive prefix of (a) the full display name, (b) the name
// without a leading a/an/the, or (c) any whitespace-separated word of
// the name — with the name comma-stripped on the same rule (both
// sides comma-ignored: `Dex, the creator` matches as `Dex the
// creator`, so the identical full-name arg the chips send resolves).
// Shapes (a)+(b) are exactly the §3.3 article-strip namePrefixHit;
// (c) tries the raw and article-stripped arg alongside — ItemNameHit's
// word branch with the slug branch dropped (C10: characters have no
// slug). Only ever widens; the ambiguity list keeps the listed
// (article-carrying) forms. An arg that is empty after the comma
// strip matches nothing (never everything).
func charNameHit(arg, name string) bool {
	low := strings.ToLower(strings.ReplaceAll(arg, ",", ""))
	if low == "" {
		return false
	}
	// Name side comma-stripped on the same rule (T146): the full
	// display name resolves from the identical full-name arg.
	nname := strings.ReplaceAll(name, ",", "")
	if namePrefixHit(low, nname) {
		return true
	}
	nlow := strings.ToLower(stripArticle(low))
	for _, w := range strings.Fields(nname) {
		lw := strings.ToLower(w)
		if strings.HasPrefix(lw, low) || strings.HasPrefix(lw, nlow) {
			return true
		}
	}
	return false
}

// lookDesc is a matched character's C3 look line: the NPC's chartype
// description (content-validated non-empty), else the character's own
// D3 one-line description when set, else the D12 sdesc when set,
// else the display name — no description is pinned for a bare player,
// so the listed form shows rather than nothing (T08 judgment).
func (e *Engine) lookDesc(ch *store.Character) string {
	if ct := e.chartypeOf(ch); ct != nil && ct.Description != "" {
		return ct.Description
	}
	if ch.Description != "" {
		return ch.Description
	}
	if ch.Sdesc != "" {
		return ch.Sdesc
	}
	return ch.Name
}

// roomByID is the content room lookup for the tick goroutine.
func (e *Engine) roomByID(id string) *content.Room {
	if e.world == nil {
		return nil
	}
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == id {
			return &e.world.Rooms[i]
		}
	}
	return nil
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
// author resolves from the notice's stored display name (set at post
// time, T13 — a disconnected guest keeps theirs); older notices fall
// back to the snapshot's character record by id, and a record that is
// gone renders `someone`. An empty board yields no lines at all.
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
		author := "someone"
		if n.AuthorName != "" {
			author = n.AuthorName
		} else if c, ok := snap.Characters[n.Author]; ok {
			author = c.Name
		}
		lines = append(lines, fmt.Sprintf(`On the looking glass: "%s" — %s.`, n.Text, author))
	}
	return lines
}

// statusOf builds the §5.7 Status for any character — handleStatus
// and the D3 §3.10 profile sheet share it (NextXP = the §1.7
// levelling denominator).
func statusOf(c *store.Character) render.Status {
	return render.Status{
		Name:   c.Name,
		Level:  c.Level,
		HP:     c.HP,
		MaxHP:  c.MaxHP,
		XP:     c.XP,
		NextXP: c.Level * xpPerLevel,
		Marks:  c.Marks,
	}
}

// handleStatus renders the §5.7 status lines from the live
// character: the level line, then — only while the hunger clock is
// enabled — the D6a hunger/thirst counters (D2: hidden while
// hungerClockEnabled is false; status ends at the level line).
func (e *Engine) handleStatus(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	lines := []string{render.StatusLine(statusOf(c))}
	if hungerClockEnabled {
		lines = append(lines, render.HungerLine(c.Hunger, c.Thirst))
	}
	return Outcome{Lines: lines}
}

// handleInventory renders the §5.7 inventory line: one entry per held
// record in pack (state) order — a stack record shows its qty as
// (xN); non-stackable duplicates list unaggregated (one (x1) entry
// each, D13 §5.7 verify — multi-copy packs are official).
func (e *Engine) handleInventory(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	var stacks []render.Stack
	for _, it := range e.st.Items {
		if it.Holder != charID {
			continue
		}
		stacks = append(stacks, render.Stack{Name: e.itemName(it.Itemtype), Count: qtyOf(&it)})
	}
	return Outcome{Lines: []string{render.InventoryLine(stacks)}}
}

// handleWho renders the §5.7 who line: attached characters in
// connection order, each with its D2 §3.9 annotations (idle from the
// session's last input, ≥ 60 s; away from the character record).
func (e *Engine) handleWho(charID string, p verbs.Parsed) Outcome {
	entries := make([]render.WhoEntry, 0, len(e.online))
	for _, id := range e.online {
		c, ok := e.st.Characters[id]
		if !ok {
			continue
		}
		we := render.WhoEntry{Name: c.Name, Away: c.Away}
		if t, ok := e.idleSince(id); ok {
			we.Idle = render.IdleAnnotation(time.Since(t))
		}
		entries = append(entries, we)
	}
	return Outcome{Lines: []string{render.WhoLine(entries)}}
}

// handleHelp lists the registry's verbs grouped by Guild, or one
// verb's summary and usage line (§3.6 format). An unknown topic is
// the C4 §5.6 refusal — the same suggestion logic as the parse
// unknown path (`help <unknown>` suggests identically).
func (e *Engine) handleHelp(charID string, p verbs.Parsed) Outcome {
	text, ok := e.reg.Help(p.Word)
	if !ok {
		return Outcome{Refusal: e.reg.UnknownRefusal(p.Word)}
	}
	return Outcome{Lines: strings.Split(text, "\n")}
}

// handleQuit delivers §5.3's one line and ends the session: the
// character is left where it stands (§3.2). The drain closes the sink
// after the line — the transport's signal to drop the connection.
func (e *Engine) handleQuit(charID string, p verbs.Parsed) Outcome {
	return Outcome{Lines: []string{quitLine}, Quit: true}
}

// handleRoll is D1 §3.8 dice (§3.8): session-only lines, no event, no
// state. The word is optional — empty Targets makes it so by the §3.6
// arity rule, so a bare `roll` is 1d6. The shape is NdM with
// 1 ≤ N ≤ 20 and 2 ≤ M ≤ 100, decimal integers, no modifier; anything
// else refuses Roll what?, including a topic-shaped word (a refusal,
// not a help lookup). The total is N uniform 1..M draws from e.rng —
// the same generator combat uses, deterministic under the seed.
func (e *Engine) handleRoll(charID string, p verbs.Parsed) Outcome {
	if c, out := e.requireActor(charID); c == nil {
		return out
	}
	n, m := 1, 6
	if p.Word != "" {
		var ok bool
		n, m, ok = parseDice(p.Word)
		if !ok {
			return Outcome{Refusal: verbs.RefusalRollWhat}
		}
	}
	total := 0
	for i := 0; i < n; i++ {
		total += e.rng.IntN(m) + 1
	}
	return Outcome{Lines: []string{fmt.Sprintf("You roll %dd%d: %d.", n, m, total)}}
}

// parseDice splits the NdM word (D1 §3.8): exactly one `d`, decimal
// integers on both sides, 1 ≤ n ≤ 20, 2 ≤ m ≤ 100. Any other shape
// (missing d, extra separators, unparsable, out of bounds) is not a
// roll.
func parseDice(w string) (n, m int, ok bool) {
	parts := strings.SplitN(w, "d", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	m, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	if n < 1 || n > 20 || m < 2 || m > 100 {
		return 0, 0, false
	}
	return n, m, true
}

// --- D2 presence (§3.9) -----------------------------------------------------

// handleAway sets or clears the character's away message (§3.9):
// `away <text>` sets — the rest of the line verbatim — `away` alone
// clears. Both are session-only Lines; the state change marks the
// tick dirty so the save reaches state.json (§4.2). No event.
func (e *Engine) handleAway(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		changed := c.Away != ""
		c.Away = ""
		return Outcome{Lines: []string{"You are back."}, Dirty: changed}
	}
	changed := c.Away != p.Text
	c.Away = p.Text
	return Outcome{Lines: []string{"You are away: " + p.Text + "."}, Dirty: changed}
}

// handleIgnore runs the D2 §3.9 session-local ignore list. The word
// is a display name compared case-insensitively against the world's
// characters — not a room-target resolution, so a character in
// another room is ignorable. Bare `ignore` lists the list; an
// already-ignored name is a silent no-op; an unknown name refuses.
// Adding is silent — §3.9 pins only the list line and the refusals.
func (e *Engine) handleIgnore(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Word == "" {
		list := e.ignoreList(charID)
		if len(list) == 0 {
			return Outcome{Lines: []string{"You are not ignoring anyone."}}
		}
		return Outcome{Lines: []string{"You are ignoring: " + strings.Join(list, ", ") + "."}}
	}
	name, ok := e.characterName(p.Word)
	if !ok {
		return Outcome{Refusal: verbs.RefusalNoOneByName}
	}
	e.addIgnore(charID, name) // false = already ignored — silent no-op
	return Outcome{}
}

// handleUnignore removes a name from the D2 §3.9 ignore list; a name
// not on it (including a bare `unignore`, which names nothing)
// refuses. Removal is silent — §3.9 pins the refusals only.
func (e *Engine) handleUnignore(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !e.removeIgnore(charID, p.Word) {
		return Outcome{Refusal: verbs.RefusalNotIgnoringAnyone}
	}
	return Outcome{}
}

// characterName resolves word to a character's display name by
// case-insensitive exact match across the world's characters (D2
// §3.9: not room-scoped).
func (e *Engine) characterName(word string) (string, bool) {
	if c, ok := e.characterByName(word); ok {
		return c.Name, true
	}
	return "", false
}

// characterByName resolves word to a character record by the same
// world-wide case-insensitive display-name match (D2 §3.9, reused by
// D3 §3.10 profile). Names are unique (§1.3), so any match is the
// match.
func (e *Engine) characterByName(word string) (*store.Character, bool) {
	for _, c := range e.st.Characters {
		if strings.EqualFold(c.Name, word) {
			return c, true
		}
	}
	return nil, false
}

// --- D3 character presentation (§3.10) -------------------------------------

// handleDescribe sets or shows the character's one-line description
// (§3.10): `describe <text>` stores verbatim, `describe` echoes it
// (or says there is none). Session-only Lines; a change marks the
// tick dirty so the save reaches state.json. No event.
func (e *Engine) handleDescribe(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		if c.Description == "" {
			return Outcome{Lines: []string{"You have no description."}}
		}
		return Outcome{Lines: []string{c.Description}}
	}
	changed := c.Description != p.Text
	c.Description = p.Text
	return Outcome{Lines: []string{"You set your description."}, Dirty: changed}
}

// handleAttr runs the D3 §3.10 attribute bag: the remainder reads as
// first word = key, rest = value — set (`You set <key>.`), clear on
// a value of exactly `-` (`You clear <key>.`, silent when the key is
// absent), show (`key: value`), or — bare `attr` — list in key
// order. Keys are §1.3 slugs stored lower-case; caps: 32 keys, 200
// byte values. Session-only Lines; a change marks the tick dirty.
// No event.
func (e *Engine) handleAttr(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		if len(c.Attributes) == 0 {
			return Outcome{Lines: []string{"You have no attributes."}}
		}
		keys := make([]string, 0, len(c.Attributes))
		for k := range c.Attributes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		lines := make([]string, len(keys))
		for i, k := range keys {
			lines[i] = k + ": " + c.Attributes[k]
		}
		return Outcome{Lines: lines}
	}

	key, value, _ := strings.Cut(p.Text, " ")
	key = strings.ToLower(key)
	if !validAttrKey(key) {
		return Outcome{Refusal: verbs.RefusalAttrName}
	}
	switch {
	case value == "":
		v, ok := c.Attributes[key]
		if !ok {
			return Outcome{Refusal: verbs.RefusalAttrMissing}
		}
		return Outcome{Lines: []string{key + ": " + v}}
	case value == "-":
		if _, ok := c.Attributes[key]; !ok {
			return Outcome{} // absent key — silent no-op
		}
		delete(c.Attributes, key)
		return Outcome{Lines: []string{"You clear " + key + "."}, Dirty: true}
	}
	if len(value) > attrValueMax {
		return Outcome{Refusal: verbs.RefusalAttrLong}
	}
	_, exists := c.Attributes[key]
	if !exists && len(c.Attributes) >= attrKeyMax {
		return Outcome{Refusal: verbs.RefusalAttrMany}
	}
	changed := !exists || c.Attributes[key] != value
	if c.Attributes == nil {
		c.Attributes = map[string]string{}
	}
	c.Attributes[key] = value
	return Outcome{Lines: []string{"You set " + key + "."}, Dirty: changed}
}

// handleProfile prints the D3 §3.10 sheet: the actor's own, or the
// world-wide name match's (not a room target). A pure read — Lines
// only, no event, no dirty.
func (e *Engine) handleProfile(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	target := c
	if p.Word != "" {
		found, ok := e.characterByName(p.Word)
		if !ok {
			return Outcome{Refusal: verbs.RefusalNoOneByName}
		}
		target = found
	}
	return Outcome{Lines: render.ProfileLines(statusOf(target), target.Description, target.Attributes)}
}

// Attribute caps (D3 §3.10): the §1.3 slug grammar, the 32-key bag,
// the 200-byte value.
const (
	attrKeyMax   = 32
	attrValueMax = 200
)

// validAttrKey reports whether k matches the §1.3 slug grammar
// [a-z][a-z0-9-]{0,31} — k must already be lower-case; byte-wise,
// so any non-ASCII byte fails.
func validAttrKey(k string) bool {
	if len(k) < 1 || len(k) > 32 {
		return false
	}
	if k[0] < 'a' || k[0] > 'z' {
		return false
	}
	for i := 1; i < len(k); i++ {
		ch := k[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' {
			continue
		}
		return false
	}
	return true
}

// --- D4 room & exit texture + clock (§3.11) ---------------------------------

// handleTime prints the D4 §3.11 world clock — a pure read of the
// persisted tick (§4.2): tick 0 is day 1 00:00; 600 ticks one game
// hour, 14 400 one day. Session-only Lines, no event, no seq.
func (e *Engine) handleTime(charID string, p verbs.Parsed) Outcome {
	if c, out := e.requireActor(charID); c == nil {
		return out
	}
	tick := e.st.Tick
	day := tick/14400 + 1
	hour := (tick % 14400) / 600
	minute := ((tick % 14400) % 600) / 10
	return Outcome{Lines: []string{fmt.Sprintf(
		"The lattice clock reads day %d, %02d:%02d.", day, hour, minute)}}
}

// --- talk verbs -------------------------------------------------------------

// handleSay emits chat.spoken with the rest of the line verbatim
// (§3.2 text verbs keep interior spaces).
func (e *Engine) handleSay(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		// C7 §5.6: empty `say` answers Say what? (defensive — the
		// parser refuses bare `say` before dispatch; the `"`
		// shorthand's empty remainder keeps the generic refusal).
		return Outcome{Refusal: verbs.RefusalSayWhat}
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeChatSpoken,
		Actor: refOf(c),
		Room:  c.Room,
		Data:  map[string]any{"text": p.Text},
	}}}
}

// handleWhisper (D8): ArgShape text — first word is a C10 three-way
// room-character match (T09: full name / name-minus-article / any
// word, commas ignored — including a match on the actor's own display
// name for the self refusal); the remainder after one separating space
// is the text verbatim. Emits chat.whispered with subject = target,
// audience room.
func (e *Engine) handleWhisper(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	word, text, ok := strings.Cut(p.Text, " ")
	if !ok || text == "" {
		return Outcome{Refusal: verbs.RefusalNoText}
	}

	// Match pool: the actor (for the self refusal) plus living room
	// characters other than the actor — same rule as ArgTarget: the
	// C10 three-way character match (T09: article-strip + any word,
	// commas ignored).
	type cand struct {
		id, name string
		self     bool
	}
	var matches []cand
	if charNameHit(word, c.Name) {
		matches = append(matches, cand{id: c.ID, name: c.Name, self: true})
	}
	res := &worldResolver{e: e, charID: c.ID, room: c.Room}
	for _, ch := range res.Characters() {
		if charNameHit(word, ch.Name) {
			matches = append(matches, cand{id: ch.ID, name: ch.Name})
		}
	}
	switch len(matches) {
	case 0:
		return Outcome{Refusal: verbs.RefusalNoTarget}
	case 1:
		if matches[0].self {
			return Outcome{Refusal: refusalWhisperSelf}
		}
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.name
		}
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}
	target := matches[0]
	return Outcome{Events: []event.Event{{
		Type:    event.TypeChatWhispered,
		Actor:   refOf(c),
		Subject: event.Ref{Kind: event.KindCharacter, ID: target.id, Name: target.name},
		Room:    c.Room,
		Data:    map[string]any{"text": text},
	}}}
}

// handlePage (D9a): ArgShape text, world-wide. First word is a
// C10 three-way character match (T09: full name / name-minus-article /
// any word, commas ignored — §3.3 article-strip grown by C10),
// including the actor, for the self refusal): unique → directed form
// with the remainder after one space as text; zero matches → reply
// form, the whole line is text to last_paged; multi → ambiguous (no
// reply fall-through). Success sets last_paged (Dirty), emits page.sent
// (audience subject), and returns the session-only actor line.
func (e *Engine) handlePage(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		return Outcome{Refusal: verbs.RefusalNoText}
	}
	word, rest, hasSpace := strings.Cut(p.Text, " ")

	type cand struct {
		id, name string
		self     bool
	}
	var matches []cand
	for id, ch := range e.st.Characters {
		if charNameHit(word, ch.Name) {
			matches = append(matches, cand{id: id, name: ch.Name, self: id == c.ID})
		}
	}

	var target cand
	var text string
	switch len(matches) {
	case 0:
		// Reply form: whole line is the text to last_paged.
		if c.LastPaged == "" {
			return Outcome{Refusal: refusalNoPageAnyone}
		}
		t, ok := e.st.Characters[c.LastPaged]
		if !ok {
			return Outcome{Refusal: refusalNoPageAnyone}
		}
		target = cand{id: t.ID, name: t.Name}
		text = p.Text
	case 1:
		if matches[0].self {
			return Outcome{Refusal: refusalPageSelf}
		}
		if !hasSpace || rest == "" {
			return Outcome{Refusal: verbs.RefusalNoText}
		}
		target = matches[0]
		text = rest
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.name
		}
		sort.Strings(names)
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}

	// D9b: a blocked target refuses before any emit or last_paged write.
	if tc, ok := e.st.Characters[target.id]; ok && tc.PageBlocked {
		return Outcome{Refusal: refusalPageBlocked}
	}

	c.LastPaged = target.id
	return Outcome{
		Lines: []string{fmt.Sprintf("You page %s: %s", target.name, text)},
		Events: []event.Event{{
			Type:    event.TypePageSent,
			Actor:   refOf(c),
			Subject: event.Ref{Kind: event.KindCharacter, ID: target.id, Name: target.name},
			Room:    c.Room,
			Data:    map[string]any{"text": text},
		}},
		Dirty: true,
	}
}

// handleBlock / handleUnblock (D9b): toggle the actor's own
// page_blocked flag. Session-only Lines, no event; Dirty on change.
func (e *Engine) handleBlock(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if c.PageBlocked {
		return Outcome{Lines: []string{"You are already not taking pages."}}
	}
	c.PageBlocked = true
	return Outcome{Lines: []string{"You are not taking pages."}, Dirty: true}
}

func (e *Engine) handleUnblock(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !c.PageBlocked {
		return Outcome{Lines: []string{"You aren't blocking pages."}}
	}
	c.PageBlocked = false
	return Outcome{Lines: []string{"You are taking pages again."}, Dirty: true}
}

// --- D10a channels (§3.2) ----------------------------------------------------

// handleChannel runs the D10a/D10b/D10c `channel` verb: one verb, the
// subcommands join / leave / list / recall / title, bare = list, and
// the speak form `channel <name> <text>`. The first word picks the
// subcommand (case-insensitive); join and leave resolve their
// argument as a case-insensitive unique prefix over the content
// channel id or name. Join refuses on a D10c content-locked channel
// after the already-member check (member check first — an existing
// member gets the already refusal, not the lock). Any other first
// word resolves as that same channel reference with the remainder as
// speak text (D10b) — no channel match is the usage refusal (no
// garbage fall-through). Join/leave/list are session-only Lines;
// speak emits channel.spoken (audience channel, §2.4), recall prints
// the last 10 from the event log, title sets or clears the membership
// title (Dirty).
func (e *Engine) handleChannel(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		return e.channelList(c) // bare `channel` = `channel list`
	}
	word, rest, _ := strings.Cut(p.Text, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(word) {
	case "list":
		return e.channelList(c)
	case "join", "leave":
		// §3.2 pins no line for a missing name; the usage line
		// carries the required `<name>` form (an empty prefix would
		// otherwise resolve whatever single channel exists).
		if rest == "" {
			return Outcome{Refusal: refusalChannelUsage}
		}
		ch, ref := e.resolveChannel(rest)
		if ch == nil {
			return Outcome{Refusal: ref}
		}
		_, member := c.Channels[ch.ID]
		if strings.ToLower(word) == "join" {
			if member {
				return Outcome{Refusal: refusalAlreadyChannel}
			}
			if ch.Locked {
				// D10c §3.2: content lock gates join only — no Dirty,
				// no membership write; existing members keep every
				// other subcommand (speak/leave/list/recall/title).
				return Outcome{Refusal: refusalChannelLocked}
			}
			if c.Channels == nil {
				c.Channels = map[string]string{}
			}
			// The title value stays "" — the D10b setter owns it.
			c.Channels[ch.ID] = ""
			return Outcome{Lines: []string{fmt.Sprintf(channelJoinFmt, ch.Name)}, Dirty: true}
		}
		if !member {
			return Outcome{Refusal: refusalNotInChannel}
		}
		delete(c.Channels, ch.ID)
		return Outcome{Lines: []string{fmt.Sprintf(channelLeaveFmt, ch.Name)}, Dirty: true}
	case "recall":
		// §3.2: member-only; the log is the ring (§4.14.5) — no
		// separate history state field. A missing name carries the
		// required `<name>` form on the usage line, like join/leave.
		if rest == "" {
			return Outcome{Refusal: refusalChannelUsage}
		}
		ch, ref := e.resolveChannel(rest)
		if ch == nil {
			return Outcome{Refusal: ref}
		}
		if _, member := c.Channels[ch.ID]; !member {
			return Outcome{Refusal: refusalNotInChannel}
		}
		return e.channelRecall(ch)
	case "title":
		// §3.2: `channel title <name> <text>` — the name is the
		// first word, the title is the remainder (empty clears).
		if rest == "" {
			return Outcome{Refusal: refusalChannelUsage}
		}
		name, text, _ := strings.Cut(rest, " ")
		text = strings.TrimSpace(text)
		ch, ref := e.resolveChannel(name)
		if ch == nil {
			return Outcome{Refusal: ref}
		}
		if _, member := c.Channels[ch.ID]; !member {
			return Outcome{Refusal: refusalNotInChannel}
		}
		if text == "" {
			// Clearing the title keeps the membership: the key
			// stays with an empty value (§4.2).
			c.Channels[ch.ID] = ""
			return Outcome{Lines: []string{channelTitleClear}, Dirty: true}
		}
		c.Channels[ch.ID] = text
		return Outcome{Lines: []string{channelTitleSet}, Dirty: true}
	default:
		// D10b speak: the first word is a channel reference, the
		// remainder is the text.
		return e.channelSpeak(c, word, rest)
	}
}

// channelSpeak (D10b §3.2) is the `channel <name> <text>` form: word
// resolves as a channel (unique CI prefix on id or name), membership
// is the only speak permission (D10c locks gate join only — speak
// stays membership-only), and a non-empty remainder emits
// channel.spoken with data {channel, text} plus the speaker's live
// membership title when non-empty — the title bakes into the others
// line at emit (§2.4 `title` optional).
// An unknown first word is the usage refusal (no speak fall-through
// on garbage — unlike join/leave's `No such channel.`), ambiguous →
// the §3.3 line, empty remainder → the no-words refusal, non-member
// → the not-in-channel refusal.
func (e *Engine) channelSpeak(c *store.Character, word, text string) Outcome {
	ch, ref := e.resolveChannel(word)
	if ch == nil {
		if ref == refusalNoChannel {
			// No channel match: a garbage first word gets the usage
			// line, not the speak-shaped unknown-channel refusal.
			return Outcome{Refusal: refusalChannelUsage}
		}
		return Outcome{Refusal: ref} // ambiguous
	}
	if _, member := c.Channels[ch.ID]; !member {
		return Outcome{Refusal: refusalNotInChannel}
	}
	if text == "" {
		return Outcome{Refusal: verbs.RefusalNoText}
	}
	data := map[string]any{"channel": ch.ID, "text": text}
	if title := c.Channels[ch.ID]; title != "" {
		data["title"] = title
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeChannelSpoken,
		Actor: refOf(c),
		Room:  c.Room,
		Data:  data,
	}}}
}

// channelRecall (D10b §3.2) prints the last 10 channel.spoken events
// for ch, read from the live event log (the journal ring, §4.14.5 —
// never state.json), oldest first among the ten, each as
// `[<Channel name>] <name>: text` (history lines omit titles). No
// history → the pinned empty line.
func (e *Engine) channelRecall(ch *content.Channel) Outcome {
	hits := make([]event.Event, 0, 10)
	for _, ev := range e.log.Events() {
		if ev.Type != event.TypeChannelSpoken {
			continue
		}
		if id, _ := ev.Data["channel"].(string); id == ch.ID {
			hits = append(hits, ev)
		}
	}
	if len(hits) == 0 {
		return Outcome{Lines: []string{noChannelHistoryLine}}
	}
	if len(hits) > 10 {
		hits = hits[len(hits)-10:]
	}
	lines := make([]string, 0, len(hits))
	for _, ev := range hits {
		text, _ := ev.Data["text"].(string)
		lines = append(lines, fmt.Sprintf(channelRecallFmt, ch.Name, ev.Actor.Name, text))
	}
	return Outcome{Lines: lines}
}

// resolveChannel matches word (case-insensitive) as a unique prefix
// against the content channels' id or name, in content order (D10a
// §3.2). A nil channel returns the refusal text: unknown for no
// match, the §3.3 ambiguity line naming the display names for
// several. A nil world has no channels to match.
func (e *Engine) resolveChannel(word string) (*content.Channel, string) {
	if e.world == nil {
		return nil, refusalNoChannel
	}
	low := strings.ToLower(word)
	var matches []int
	for i := range e.world.Channels {
		ch := &e.world.Channels[i]
		if strings.HasPrefix(strings.ToLower(ch.ID), low) ||
			strings.HasPrefix(strings.ToLower(ch.Name), low) {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return nil, refusalNoChannel
	case 1:
		return &e.world.Channels[matches[0]], ""
	default:
		names := make([]string, len(matches))
		for i, idx := range matches {
			names[i] = e.world.Channels[idx].Name
		}
		return nil, fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))
	}
}

// channelList prints the content channels the actor belongs to, in
// content order (D10a §3.2); a membership key with no content channel
// is stale (§4.2) and never lists. No membership → the empty line.
func (e *Engine) channelList(c *store.Character) Outcome {
	if e.world != nil {
		var joined []string
		for _, ch := range e.world.Channels {
			if _, ok := c.Channels[ch.ID]; ok {
				joined = append(joined, ch.Name)
			}
		}
		if len(joined) > 0 {
			return Outcome{Lines: []string{fmt.Sprintf(channelListFmt, strings.Join(joined, ", "))}}
		}
	}
	return Outcome{Lines: []string{noChannelsLine}}
}

// --- D11a mail (§3.2) -------------------------------------------------------

// §4.2 caps, in bytes (enforced here, like attrKeyMax/attrValueMax).
const (
	mailSubjectMax = 80
	mailTextMax    = 480
)

// handleMail (D11a, D11b): ArgShape text, one verb, subcommands
// list / read / delete / reply / send — bare `mail` = list (§3.2).
// The first word picks the subcommand (case-insensitive); a
// missing-argument form or an unknown first word carries the pinned
// usage line. list, read, delete and reply act on the actor's own
// inbox only (oldest-first §4.2 append order, `*` unread marker,
// list gains the D11b unread header); send parses the first ` = `
// split and emits mail.sent (audience subject, data {subject} only).
func (e *Engine) handleMail(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		return e.mailList(c) // bare `mail` = `mail list`
	}
	word, rest, _ := strings.Cut(p.Text, " ")
	// TrimLeft only: the line path already strips trailing space
	// (Parse's TrimSpace), but a direct call's trailing ` = ` is the
	// empty-text form — mailSend must still see it.
	rest = strings.TrimLeft(rest, " \t")
	switch strings.ToLower(word) {
	case "list":
		return e.mailList(c)
	case "read":
		return e.mailRead(c, rest)
	case "delete":
		return e.mailDelete(c, rest)
	case "reply":
		return e.mailReply(c, rest)
	case "send":
		return e.mailSend(c, rest)
	default:
		return Outcome{Refusal: refusalMailUsage}
	}
}

// mailInbox returns the indices into st.Mail of the messages
// addressed to charID, in array order — the §4.2 append order that
// is oldest-first, the numbering base for list, read, delete and
// reply.
func (e *Engine) mailInbox(charID string) []int {
	var idx []int
	for i, m := range e.st.Mail {
		if m.To == charID {
			idx = append(idx, i)
		}
	}
	return idx
}

// mailFromName resolves a record's `from` char id to its display
// name; a missing record lists as "unknown" (§3.2).
func (e *Engine) mailFromName(id string) string {
	if c, ok := e.st.Characters[id]; ok && c != nil {
		return c.Name
	}
	return "unknown"
}

// mailList prints the actor's inbox oldest-first, numbered from 1:
// `N. * From <name>: <subject>` for unread (`*`), without the star
// once read. A non-empty inbox is preceded by the D11b header
// `Your mail (N unread):` (N = unread count). Empty → the pinned
// line. Session-only, no event.
func (e *Engine) mailList(c *store.Character) Outcome {
	idx := e.mailInbox(c.ID)
	if len(idx) == 0 {
		return Outcome{Lines: []string{noMailLine}}
	}
	unread := 0
	for _, ix := range idx {
		if !e.st.Mail[ix].Read {
			unread++
		}
	}
	lines := make([]string, 0, len(idx)+1)
	lines = append(lines, fmt.Sprintf(mailUnreadHdrFmt, unread))
	for i, ix := range idx {
		m := e.st.Mail[ix]
		mark := " "
		if !m.Read {
			mark = " * "
		}
		lines = append(lines, fmt.Sprintf("%d.%sFrom %s: %s",
			i+1, mark, e.mailFromName(m.From), m.Subject))
	}
	return Outcome{Lines: lines}
}

// mailRead prints the nth message of the actor's inbox (same
// numbering as list): `From <name>, subject: <subject>` then the
// body line; the first read marks the record (Dirty). A malformed
// <n> carries the usage line; out of range is the pinned refusal.
func (e *Engine) mailRead(c *store.Character, rest string) Outcome {
	n, err := strconv.Atoi(rest)
	if err != nil {
		return Outcome{Refusal: refusalMailUsage}
	}
	idx := e.mailInbox(c.ID)
	if n < 1 || n > len(idx) {
		return Outcome{Refusal: noSuchMailLine}
	}
	m := &e.st.Mail[idx[n-1]]
	lines := []string{
		fmt.Sprintf("From %s, subject: %s", e.mailFromName(m.From), m.Subject),
		m.Text,
	}
	if m.Read {
		return Outcome{Lines: lines}
	}
	m.Read = true
	return Outcome{Lines: lines, Dirty: true}
}

// mailDelete (D11b §3.2) removes the nth message of the actor's own
// inbox (list numbering; the splice renumbers the survivors). A
// malformed <n> carries the usage line (as read); out of range is
// the pinned refusal. Success returns the pinned line (Dirty, no
// event).
func (e *Engine) mailDelete(c *store.Character, rest string) Outcome {
	n, err := strconv.Atoi(rest)
	if err != nil {
		return Outcome{Refusal: refusalMailUsage}
	}
	idx := e.mailInbox(c.ID)
	if n < 1 || n > len(idx) {
		return Outcome{Refusal: noSuchMailLine}
	}
	e.st.Mail = slices.Delete(e.st.Mail, idx[n-1], idx[n-1]+1)
	return Outcome{Lines: []string{mailDeletedLine}, Dirty: true}
}

// mailReply (D11b §3.2) sends `mail reply <n> <text>`: the target is
// the `from` of the nth inbox message and must resolve to a live
// character (else the pinned refusal); the subject is
// `Re: <original>`, kept unchanged when the original already begins
// with `Re: ` case-insensitively; the text is the remainder after
// <n> (non-empty, ≤ 480 bytes, one line — the §3.6 no-words refusal
// when empty). Cap / self / unknown refusals mirror mailSend, in the
// same order. Success runs the full send path: append the record
// (Dirty), emit mail.sent (audience subject, data {subject} only),
// session-only line `You mail <name>: <Re subject>.` No ` = ` split
// — the remainder is the body verbatim.
func (e *Engine) mailReply(c *store.Character, rest string) Outcome {
	nStr, text, _ := strings.Cut(rest, " ")
	n, err := strconv.Atoi(nStr)
	if err != nil {
		return Outcome{Refusal: refusalMailUsage}
	}
	idx := e.mailInbox(c.ID)
	if n < 1 || n > len(idx) {
		return Outcome{Refusal: noSuchMailLine}
	}
	orig := e.st.Mail[idx[n-1]]
	target, ok := e.st.Characters[orig.From]
	if !ok || target == nil {
		return Outcome{Refusal: noSuchMailLine}
	}
	subject := orig.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re: ") {
		subject = "Re: " + subject
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return Outcome{Refusal: verbs.RefusalNoText}
	}
	if len(text) > mailTextMax {
		return Outcome{Refusal: refusalMailTextLong}
	}
	if strings.ContainsAny(text, "\r\n") {
		return Outcome{Refusal: refusalMailTextLine}
	}
	if target.ID == c.ID {
		return Outcome{Refusal: refusalMailSelf}
	}
	if e.st.MailAtCap(target.ID) {
		return Outcome{Refusal: refusalMailFull}
	}

	e.st.Mail = append(e.st.Mail, store.MailMessage{
		ID:      newMailID(),
		From:    c.ID,
		To:      target.ID,
		Subject: subject,
		Text:    text,
		At:      time.Now().UTC(),
	})
	return Outcome{
		Lines: []string{fmt.Sprintf("You mail %s: %s.", target.Name, subject)},
		Events: []event.Event{{
			Type:    event.TypeMailSent,
			Actor:   refOf(c),
			Subject: event.Ref{Kind: event.KindCharacter, ID: target.ID, Name: target.Name},
			Room:    c.Room,
			Data:    map[string]any{"subject": subject},
		}},
		Dirty: true,
	}
}

// mailSend (D11a §3.2) runs `mail send <name> <subject> = <text>`:
// split on the FIRST ` = `; the left's first word is a world-wide
// unique case-insensitive name prefix (§3.3 article-strip: raw or
// article-normalized; the actor included, so self
// resolves to the self refusal), the rest of the left is the subject
// (non-empty, ≤ 80 bytes), the right the text (non-empty, ≤ 480
// bytes, one line). Missing ` = ` or an empty side carries the usage
// line. Refusals follow §3.2: unknown, ambiguous, self, recipient at
// cap. Success appends the m_<16hex> record (Dirty), returns the
// session-only actor line, and emits mail.sent (audience subject,
// data {subject} ONLY — the body never leaves state). The
// recipient's online status is irrelevant: an offline recipient
// stores the record and the event is log-only until a session
// attaches. Ignore (§3.9) does not filter mail.sent (private, like
// page — the delivery filter's type switch never lists it).
func (e *Engine) mailSend(c *store.Character, rest string) Outcome {
	left, right, ok := strings.Cut(rest, " = ")
	if !ok {
		return Outcome{Refusal: refusalMailUsage}
	}
	name, subject, _ := strings.Cut(left, " ")
	name = strings.TrimSpace(name)
	subject = strings.TrimSpace(subject)
	if name == "" || subject == "" {
		return Outcome{Refusal: refusalMailUsage}
	}

	type cand struct{ id, name string }
	var matches []cand
	for id, ch := range e.st.Characters {
		if charNameHit(name, ch.Name) {
			matches = append(matches, cand{id: id, name: ch.Name})
		}
	}
	var target cand
	switch len(matches) {
	case 0:
		return Outcome{Refusal: verbs.RefusalNoOneByName}
	case 1:
		target = matches[0]
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.name
		}
		sort.Strings(names)
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}

	if len(subject) > mailSubjectMax {
		return Outcome{Refusal: refusalMailSubjectLong}
	}
	text := strings.TrimSpace(right)
	if text == "" {
		return Outcome{Refusal: verbs.RefusalNoText}
	}
	if len(text) > mailTextMax {
		return Outcome{Refusal: refusalMailTextLong}
	}
	if strings.ContainsAny(text, "\r\n") {
		return Outcome{Refusal: refusalMailTextLine}
	}
	if target.id == c.ID {
		return Outcome{Refusal: refusalMailSelf}
	}
	if e.st.MailAtCap(target.id) {
		return Outcome{Refusal: refusalMailFull}
	}

	e.st.Mail = append(e.st.Mail, store.MailMessage{
		ID:      newMailID(),
		From:    c.ID,
		To:      target.id,
		Subject: subject,
		Text:    text,
		At:      time.Now().UTC(),
	})
	return Outcome{
		Lines: []string{fmt.Sprintf("You mail %s: %s.", target.name, subject)},
		Events: []event.Event{{
			Type:    event.TypeMailSent,
			Actor:   refOf(c),
			Subject: event.Ref{Kind: event.KindCharacter, ID: target.id, Name: target.name},
			Room:    c.Room,
			Data:    map[string]any{"subject": subject},
		}},
		Dirty: true,
	}
}

// handleEmote emits emote.performed with the rest of the line
// verbatim. The `;` shorthand parse carries Posed (D1 §3.8): the
// event then carries `posed: true` for the renderer's no-space join;
// a plain emote omits the field (absent = false, §2.4).
func (e *Engine) handleEmote(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	data := map[string]any{"text": p.Text}
	if p.Posed {
		data["posed"] = true
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeEmotePerformed,
		Actor: refOf(c),
		Room:  c.Room,
		Data:  data,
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
		// T13: capture the display name at post time — a guest's
		// record dies with their session, the read-back must not.
		AuthorName: c.Name,
		Text:       p.Text,
	})
	return Outcome{Events: []event.Event{{
		Type:  event.TypeNoticePosted,
		Actor: refOf(c),
		Room:  "exchange",
		Data:  map[string]any{"text": p.Text},
	}}}
}

// --- D12 sdesc (§3.12) -------------------------------------------------------

// handleSdesc sets, shows or clears the character's short description
// (§3.12): `sdesc <text>` stores verbatim (≤ 80 bytes, cap-checked),
// `sdesc` alone echoes it (or says there is none), `sdesc -` (value
// exactly one hyphen) clears — the attr clear convention. Session-only
// Lines; a change marks the tick dirty so the save reaches state.json
// (§4.2). No event (adds no §2.4 type).
func (e *Engine) handleSdesc(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		if c.Sdesc == "" {
			return Outcome{Lines: []string{"You have no sdesc."}}
		}
		return Outcome{Lines: []string{c.Sdesc}}
	}
	if p.Text == "-" {
		changed := c.Sdesc != ""
		c.Sdesc = ""
		return Outcome{Lines: []string{"You clear your sdesc."}, Dirty: changed}
	}
	if len(p.Text) > 80 {
		return Outcome{Refusal: verbs.RefusalSdescLong}
	}
	changed := c.Sdesc != p.Text
	c.Sdesc = p.Text
	return Outcome{Lines: []string{"You set your sdesc."}, Dirty: changed}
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
	// D7a/D7b §4.15.7: a closed or locked door blocks the exit —
	// session-only refusal, no room.left/room.entered, no state
	// change. An open door (or no door) walks as an ordinary exit.
	if block := e.doorBlock(c.Room, p.Word); block != "" {
		return Outcome{Refusal: block}
	}
	from := c.Room
	c.Room = target
	e.noteVisited(charID, target) // §6.2 map: first entry grows the known set
	out = Outcome{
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
	// Q2b §9.2: this room.entered is the goto trigger (drain phase).
	qevs, qdirty := e.questFireEnter(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
}

// --- items ------------------------------------------------------------------

// handleGet picks the resolved item off the ground into the pack and
// emits item.acquired (actor audience, §2.4).
func (e *Engine) handleGet(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	// D6b §4.15.5: `get <item> from <container>` (alias take) — the
	// pass-through form resolves the item inside the named container
	// (not the carried pool); the move always succeeds and is silent
	// (§5.7: the inventory view is the state).
	if p.Text != "" {
		return e.getFromContainer(c, p.Text)
	}
	// §3.2 `get all` (live-test 2026-12-30): bare floor sweep
	// (All, no Item) or the resolved itemtype's whole ground supply
	// (All + Item). The container form never reaches here (Text).
	if p.All {
		return e.getAll(c, p.Item)
	}
	if p.Item == nil {
		// C7 §5.6: bare `get` answers Get what? (defensive — the
		// parser refuses the empty form before dispatch); a present
		// but unmatched argument never reaches this branch.
		return Outcome{Refusal: verbs.RefusalGetWhat}
	}
	it := e.itemByID(p.Item.ID)
	if it == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	// D4b: the parser resolves `get` against the ground only — a held
	// copy never blocks resolution and refusalCarrying is retired for
	// get (§3.2). A held item here is a defensive direct call: nothing
	// in reach to pick up (the no-target refusal).
	if it.Holder == charID {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if it.Holder != "" {
		// Held by someone else, or inside a container (use the
		// from-form). Not the actor's pack.
		return Outcome{Refusal: refusalNotCarrying}
	}
	// Ground copy: stackable → MERGE into the held stack before any
	// refusal (§3.3 parenthetical); non-stackable → the incoming
	// record becomes a new pack record (copies addable, D4b).
	if e.stackable(it) {
		if held := e.findHeldStack(charID, it.Itemtype); held != nil {
			if qtyOf(held)+qtyOf(it) > 100 {
				return Outcome{Refusal: refusalStackCap} // both copies kept
			}
			// Copy the subject before DeleteFunc: compaction may
			// move the held record under the live pointer.
			subject := e.itemRef(*held)
			mergedType := held.Itemtype
			setQty(held, qtyOf(held)+qtyOf(it))
			e.st.Items = slices.DeleteFunc(e.st.Items, func(x store.Item) bool {
				return x.ID == it.ID
			})
			out = Outcome{Events: []event.Event{{
				Type:    event.TypeItemAcquired,
				Actor:   refOf(c),
				Subject: subject,
				Room:    c.Room,
				Data:    map[string]any{"itemtype": mergedType, "cause": "picked_up"},
			}}}
			qevs, qdirty := e.questFirePack(c)
			out.Events = append(out.Events, qevs...)
			out.Dirty = qdirty
			return out
		} else if e.heldStackExists(charID, it.Itemtype) {
			// Every held stack is full (the first-with-room lookup
			// found none): the §4.2 cap refusal still fires.
			return Outcome{Refusal: refusalStackCap}
		}
	}
	it.Holder = charID
	it.Room = ""
	out = Outcome{Events: []event.Event{{
		Type:    event.TypeItemAcquired,
		Actor:   refOf(c),
		Subject: e.itemRef(*it),
		Room:    c.Room,
		Data:    map[string]any{"itemtype": it.Itemtype, "cause": "picked_up"},
	}}}
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps.
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
}

// getAll runs §3.2 `get all` (live-test 2026-12-30): every ground
// record of the actor's room (bare sweep, target nil) or of the one
// resolved itemtype (`get all <item>`) moves exactly as a single get
// would — stackable merges into the held stack, non-stackable becomes
// a new pack record (D4b/D13) — in ground pool order (room state
// order, deterministic), emitting ONE item.acquired (cause picked_up)
// per record moved: a per-record batch, not an event-shape change
// (§2.4 has no quantity field on item.acquired). The stack-cap
// pre-check is ATOMIC: any merge that would exceed the §4.2 cap of
// 100 (cumulative per itemtype against the pre-batch held stack)
// refuses the whole sweep `You can't carry any more of those.` before
// anything moves. The quest re-check (questFirePack, Q2b) runs once
// after the batch, not per record. Empty ground / no match → the
// existing no-target refusal.
func (e *Engine) getAll(c *store.Character, target *verbs.ItemRef) Outcome {
	// Ids only, in ground pool order: DeleteFunc compaction during
	// the move pass invalidates record pointers between iterations.
	type grec struct {
		id        string
		itemtype  string
		qty       int
		stackable bool
	}
	var batch []grec
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder != "" || it.Room != c.Room {
			continue
		}
		if target != nil && it.Itemtype != target.Itemtype {
			continue
		}
		batch = append(batch, grec{
			id:        it.ID,
			itemtype:  it.Itemtype,
			qty:       qtyOf(it),
			stackable: e.stackable(it),
		})
	}
	if len(batch) == 0 {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	// ATOMIC stack-cap pre-check (D13 both-copies-kept applied to
	// the batch): cumulative merge per stackable itemtype against
	// the pre-batch held stack — any overflow refuses before
	// anything moves.
	sums := map[string]int{}
	for _, r := range batch {
		if r.stackable {
			sums[r.itemtype] += r.qty
		}
	}
	for itype, sum := range sums {
		base := 0
		if held := e.findHeldStack(c.ID, itype); held != nil {
			base = qtyOf(held)
		} else if e.heldStackExists(c.ID, itype) {
			// Every held stack full: no merge target — the §4.2
			// cap refusal, atomic before anything moves.
			return Outcome{Refusal: refusalStackCap}
		}
		if base+sum > 100 {
			return Outcome{Refusal: refusalStackCap}
		}
	}
	var evs []event.Event
	for _, r := range batch {
		it := e.itemByID(r.id) // fresh each pass: compaction moves records
		if it == nil {
			continue // defensive: impossible single-threaded
		}
		if e.stackable(it) {
			if held := e.findHeldStack(c.ID, it.Itemtype); held != nil {
				// Copy the subject before DeleteFunc: compaction may
				// move the held record under the live pointer.
				subject := e.itemRef(*held)
				mergedType := held.Itemtype
				setQty(held, qtyOf(held)+qtyOf(it))
				e.st.Items = slices.DeleteFunc(e.st.Items, func(x store.Item) bool {
					return x.ID == it.ID
				})
				evs = append(evs, event.Event{
					Type:    event.TypeItemAcquired,
					Actor:   refOf(c),
					Subject: subject,
					Room:    c.Room,
					Data:    map[string]any{"itemtype": mergedType, "cause": "picked_up"},
				})
				continue
			}
		}
		it.Holder = c.ID
		it.Room = ""
		evs = append(evs, event.Event{
			Type:    event.TypeItemAcquired,
			Actor:   refOf(c),
			Subject: e.itemRef(*it),
			Room:    c.Room,
			Data:    map[string]any{"itemtype": it.Itemtype, "cause": "picked_up"},
		})
	}
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps
	// ONCE after the batch, not per record.
	qevs, qdirty := e.questFirePack(c)
	return Outcome{Events: append(evs, qevs...), Dirty: qdirty}
}

// getFromContainer runs the D6b §4.15.5 from-form: resolve the
// container (pack or ground, §3.3 shape), then the item among its
// contents; not-found refuses naming the container. The holder write
// is silent and marks the tick dirty so the move saves.
func (e *Engine) getFromContainer(c *store.Character, text string) Outcome {
	low := strings.ToLower(text)
	idx := strings.LastIndex(low, " from ")
	if idx < 0 {
		return Outcome{Refusal: refusalNotInPack}
	}
	itemWord := strings.TrimSpace(text[:idx])
	contWord := strings.TrimSpace(text[idx+len(" from "):])
	if itemWord == "" || contWord == "" {
		return Outcome{Refusal: refusalNotInPack}
	}
	cont, ref := e.resolveReachable(c.ID, c.Room, contWord)
	if cont == nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		return Outcome{Refusal: refusalNotInPack}
	}
	item, iref := e.resolveInContainer(cont.ID, itemWord)
	if item == nil {
		if iref != "" {
			return Outcome{Refusal: iref}
		}
		return Outcome{Refusal: fmt.Sprintf(refusalNotInContFmt, stripArticle(e.itemName(cont.Itemtype)))}
	}
	// D13 merge on entry: an eligible copy entering a held stack
	// increments qty and removes the incoming record (§4.2); cap 100.
	if e.stackable(item) {
		if held := e.findHeldStack(c.ID, item.Itemtype); held != nil {
			if qtyOf(held)+qtyOf(item) > 100 {
				return Outcome{Refusal: refusalStackCap} // both copies kept
			}
			setQty(held, qtyOf(held)+qtyOf(item))
			e.st.Items = slices.DeleteFunc(e.st.Items, func(x store.Item) bool {
				return x.ID == item.ID
			})
			out := Outcome{Dirty: true}
			qevs, qdirty := e.questFirePack(c)
			out.Events = append(out.Events, qevs...)
			out.Dirty = out.Dirty || qdirty
			return out
		} else if e.heldStackExists(c.ID, item.Itemtype) {
			// Every held stack full (the first-with-room lookup
			// found none): the §4.2 cap refusal still fires.
			return Outcome{Refusal: refusalStackCap}
		}
	}
	item.Holder = c.ID
	item.Room = ""
	out := Outcome{Dirty: true} // silent success (§5.7)
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps.
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = out.Dirty || qdirty
	return out
}

// handlePut moves an item from the pack into a container in the pack
// (D6b §4.15.5): `put <item> in <container>` is parsed here (the verb
// is text, §3.2), both names resolved §3.3-shape, every refusal
// text-only with nothing moved. Success is a silent holder write —
// the inventory view is the state (§5.7) — and marks the tick dirty
// so the move saves. Depth is 1: a container never holds a container.
func (e *Engine) handlePut(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	low := strings.ToLower(p.Text)
	idx := strings.LastIndex(low, " in ")
	if idx < 0 {
		return Outcome{Refusal: refusalNotInPack} // no container side named
	}
	itemWord := strings.TrimSpace(p.Text[:idx])
	contWord := strings.TrimSpace(p.Text[idx+len(" in "):])
	if itemWord == "" || contWord == "" {
		return Outcome{Refusal: refusalNotInPack}
	}
	item, ref := e.resolveReachable(charID, c.Room, itemWord)
	if item == nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		return Outcome{Refusal: refusalNotInPack}
	}
	cont, ref := e.resolveReachable(charID, c.Room, contWord)
	if cont == nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		return Outcome{Refusal: refusalNotInPack}
	}
	if cont.Holder != charID {
		return Outcome{Refusal: refusalNotInPack} // container not in the pack
	}
	if item.Holder != charID {
		return Outcome{Refusal: refusalNotInPack} // item not in the pack
	}
	itype := e.itemtypeByID(cont.Itemtype)
	if itype == nil || itype.Behaviour != "container" {
		return Outcome{Refusal: refusalNotContainer}
	}
	if itemType := e.itemtypeByID(item.Itemtype); itemType != nil &&
		itemType.Behaviour == "container" {
		return Outcome{Refusal: refusalDepth}
	}
	if len(e.contentsOf(cont.ID)) >= itype.Capacity {
		return Outcome{Refusal: fmt.Sprintf(refusalFullFmt, stripArticle(e.itemName(cont.Itemtype)))}
	}
	// D13 unit grain: `put` moves ONE unit per command — a stack
	// splits (qty ± 1; qty 1 → record moved as today).
	if q := qtyOf(item); q > 1 {
		setQty(item, q-1)
		unit := store.Item{ID: e.newItemID(), Itemtype: item.Itemtype, Holder: cont.ID}
		e.st.Items = append(e.st.Items, unit)
	} else {
		item.Holder = cont.ID
		item.Room = ""
	}
	out = Outcome{Dirty: true} // silent success (§5.7)
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps.
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = out.Dirty || qdirty
	return out
}

// handleDrop puts a carried item on the room's ground and emits
// item.dropped (room audience, §2.4). D13 unit grain: one unit per
// command (qty ± 1; qty 1 → record moved as today). D4c `drop all`:
// the whole pack supply moves as-is — a stack lands as one ground
// record (qty N), N non-stackable records land as N records (one
// item.dropped per record moved).
func (e *Engine) handleDrop(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Item == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if p.All {
		return e.dropAll(c, p.Item.Itemtype)
	}
	it := e.itemByID(p.Item.ID)
	if it == nil {
		return Outcome{Refusal: verbs.RefusalNoItem}
	}
	if it.Holder != charID {
		return Outcome{Refusal: refusalNotCarrying}
	}
	if q := qtyOf(it); q > 1 {
		// Split one unit to the ground; the held stack shrinks.
		setQty(it, q-1)
		unit := store.Item{ID: e.newItemID(), Itemtype: it.Itemtype, Room: c.Room}
		e.st.Items = append(e.st.Items, unit)
		return Outcome{Events: []event.Event{{
			Type:    event.TypeItemDropped,
			Actor:   refOf(c),
			Subject: e.itemRef(unit),
			Room:    c.Room,
			Data:    map[string]any{"itemtype": unit.Itemtype},
		}}}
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

// dropAll runs D4c `drop all <item>`: every held record of the
// itemtype moves to the room's ground as-is (no merge on drop —
// merge-on-entry stays get/buy into a held stack). Zero held copies →
// the standard not-held refusal.
func (e *Engine) dropAll(c *store.Character, itemtype string) Outcome {
	var evs []event.Event
	// Pointers stay valid: no append/realloc during the loop, only
	// field writes on existing records.
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder != c.ID || it.Itemtype != itemtype {
			continue
		}
		it.Holder = ""
		it.Room = c.Room
		evs = append(evs, event.Event{
			Type:    event.TypeItemDropped,
			Actor:   refOf(c),
			Subject: e.itemRef(*it),
			Room:    c.Room,
			Data:    map[string]any{"itemtype": it.Itemtype},
		})
	}
	if len(evs) == 0 {
		return Outcome{Refusal: refusalNotCarrying}
	}
	return Outcome{Events: evs}
}

// handleUse consumes a D6a §4.15.4 consumable from the pack: the
// item must be held (a ground or missing item refuses), the
// itemtype behaviour must be consumable, and the effect must not be
// already full. Success applies the clamped effect, removes the item
// instance, and emits item.used (audience room).
func (e *Engine) handleUse(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	var held *store.Item
	if p.Item != nil {
		if it := e.itemByID(p.Item.ID); it != nil && it.Holder == charID {
			held = it
		}
	}
	if held == nil {
		return Outcome{Refusal: refusalNotInPack}
	}
	itype := e.itemtypeByID(held.Itemtype)
	if itype == nil || (itype.Behaviour != "consumable" && itype.Behaviour != "charged") {
		return Outcome{Refusal: refusalNotConsumable}
	}
	amount := itype.Amount
	// The effect pair and the full-refusals are D6a's exactly (D6c
	// §4.15.6): a refused use returns here, before any charge is
	// read or decremented — a refused use costs nothing.
	switch itype.Effect {
	case "hunger":
		if c.Hunger >= 100 {
			return Outcome{Refusal: refusalNotHungry}
		}
		c.Hunger = min(100, c.Hunger+amount)
	case "thirst":
		if c.Thirst >= 100 {
			return Outcome{Refusal: refusalNotThirsty}
		}
		c.Thirst = min(100, c.Thirst+amount)
	case "hp":
		if c.HP >= c.MaxHP {
			return Outcome{Refusal: refusalFullHealth}
		}
		c.HP = min(c.MaxHP, c.HP+amount)
	default:
		// §7.5 rule 10 refuses a consumable or charged item without
		// a known effect at load; defensive for hand-built worlds.
		return Outcome{Refusal: refusalNotConsumable}
	}
	subject := e.itemRef(*held)
	spend := true // a consumable is gone after one use
	if itype.Behaviour == "charged" {
		if charges := chargesOf(held, itype) - 1; charges > 0 {
			held.Charges = charges // stays in the pack while > 0
			spend = false
		}
		// at 0 the instance is spent and removed (§4.15.6) — no
		// zero-charge item lingers.
	} else if q := qtyOf(held); q > 1 {
		// D13 D4a: stacked consumable use consumes ONE unit —
		// effect already applied once above; qty − 1, record stays
		// while qty > 1. Charged items are hard-barred non-stackable
		// (D2), so charges grain is untouched.
		setQty(held, q-1)
		spend = false
	}
	if spend {
		e.st.Items = slices.DeleteFunc(e.st.Items, func(it store.Item) bool {
			return it.ID == held.ID
		})
	}
	out = Outcome{Events: []event.Event{{
		Type:    event.TypeItemUsed,
		Actor:   refOf(c),
		Subject: subject,
		Room:    c.Room,
		Data: map[string]any{
			"itemtype": itype.ID,
			"effect":   itype.Effect,
			"amount":   amount,
		},
	}}}
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps.
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
}

// --- combat -----------------------------------------------------------------

// handleAttack refuses in a safe room before anything is emitted
// (§3.2), then — C8 — refuses a target whose chart never fights
// (the named "doesn't fight" line, no event), then opens the
// engagement (§4.9.2 strikes from there). A target already fighting
// or a dead starter yields startCombat's nil: no event, no refusal
// (nothing happened).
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
	// C8: the target's chart never fights — hp absent-or-0 AND
	// damage 0 AND aggressive false — so the strike refuses before
	// startCombat: no combat.started, no engagement. A player
	// instances no chartype (chartypeOf nil), so the PvP path is
	// untouched. Display: the chart name as authored, with "The "
	// prepended only when stripArticle actually removed a leading
	// a/an/the — the prefix then carries the sentence capital
	// ("the broker" → "The broker"); a name with no leading article
	// passes through ("Tracy, the route runner doesn't fight.").
	if target, ok := e.st.Characters[p.Target.Character.ID]; ok {
		if tc := e.chartypeOf(target); tc != nil &&
			tc.HP == 0 && tc.Damage == 0 && !tc.Aggressive {
			stripped := stripArticle(tc.Name)
			display := tc.Name
			if stripped != tc.Name {
				display = "The " + stripped
			}
			return Outcome{Refusal: display + " doesn't fight."}
		}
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
	e.noteVisited(charID, target) // §6.2 map: the flee's room is now known

	evs := []event.Event{{
		Type:  event.TypeCombatEnded,
		Actor: refOf(c),
		Room:  from,
		Data:  map[string]any{"reason": "fled"},
	}}
	if foe, ok := e.st.Characters[other]; ok {
		evs[0].Subject = refOf(foe)
	}
	evs = append(evs,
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
	)
	out = Outcome{
		// §5.5: the block follows the break-off/arrival lines, same
		// shape as a go arrival (session-only, no seq).
		AfterLines: e.roomBlockLines(charID, target, true),
		Events:     evs,
	}
	// Q2b §9.2: this room.entered is the goto trigger (drain phase).
	qevs, qdirty := e.questFireEnter(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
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
	if p.All {
		return e.sellAll(c, p.Item.Itemtype)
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
	// D13 unit grain: `sell` moves ONE unit per command — a stack
	// shrinks (qty ± 1; qty 1 → record removed as today). The
	// transaction stays quantity 1 (sell unit grain is D4; the §1
	// quantity form is buy-side only).
	if q := qtyOf(&it); q > 1 {
		setQty(&it, q-1)
		e.st.Items[idx] = it // write the decremented stack back
	} else {
		e.st.Items = append(e.st.Items[:idx], e.st.Items[idx+1:]...)
	}
	c.Marks += price
	out = Outcome{Events: []event.Event{{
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
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps.
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
}

// sellAll runs D4c `sell all <item>`: the whole pack supply of the
// itemtype sells in ONE shop.transaction with quantity = total units
// (stack = full qty; all non-stackable records too) and price =
// value × total. Zero held copies → the standard not-held refusal.
// The sell-all quantity-N precedent the §1 buy quantity form mirrors.
func (e *Engine) sellAll(c *store.Character, itemtype string) Outcome {
	var held []store.Item
	for _, it := range e.st.Items {
		if it.Holder == c.ID && it.Itemtype == itemtype {
			held = append(held, it)
		}
	}
	if len(held) == 0 {
		return Outcome{Refusal: refusalNotCarrying}
	}
	units := 0
	for i := range held {
		units += qtyOf(&held[i])
	}
	unitPrice := e.itemValue(itemtype)
	total := unitPrice * units
	e.st.Items = slices.DeleteFunc(e.st.Items, func(it store.Item) bool {
		return it.Holder == c.ID && it.Itemtype == itemtype
	})
	c.Marks += total
	out := Outcome{Events: []event.Event{{
		Type:  event.TypeShopTransaction,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"itemtype":  itemtype,
			"quantity":  units,
			"price":     total,
			"direction": "sell",
		},
	}}}
	qevs, qdirty := e.questFirePack(c)
	out.Events = append(out.Events, qevs...)
	out.Dirty = qdirty
	return out
}

// handleList shows the broker's two-line shop board (§4.13,
// 2026-12-30 re-pin): line 1 what the broker buys at value — the
// historic buys line, byte-identical — line 2 what it sells at
// price-else-value, the bare-`buy` listing string (broker-inspect §1).
// Refused where the broker is not (§3.2); no offered wares keeps the
// single noBuysLine.
func (e *Engine) handleList(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !e.brokerHere(c.Room) {
		return Outcome{Refusal: refusalBrokerAbsent}
	}
	buys := e.brokerBoardLine("The broker buys", func(it *content.Itemtype) int {
		if it.Value > 0 {
			return it.Value
		}
		return 0
	})
	if buys == "" {
		return Outcome{Lines: []string{noBuysLine}}
	}
	lines := []string{buys}
	// Line 2 ≡ bare `buy` (one vocabulary, two doors). Both sides
	// iterate value > 0, so the empties cannot diverge; the guard
	// keeps a lone buys line if they ever do.
	if sells := e.brokerBoardLine("The broker sells", offerPrice); sells != "" {
		lines = append(lines, sells)
	}
	return Outcome{Lines: lines}
}

// brokerBoardLine composes one broker board line: the offered
// itemtypes in content order at the caller's price rule, each
// "<name> (<n> marks)", joined ", " after "<prefix>: " and closed
// with a full stop (§5.8). "" when nothing qualifies — the caller
// renders its pinned empty line. Shared by handleList's two lines and
// bare `buy`'s listing so the sells string stays one vocabulary.
func (e *Engine) brokerBoardLine(prefix string, priceOf func(*content.Itemtype) int) string {
	var parts []string
	if e.world != nil {
		for i := range e.world.Itemtypes {
			it := &e.world.Itemtypes[i]
			if p := priceOf(it); p > 0 {
				parts = append(parts, it.Name+" ("+strconv.Itoa(p)+" marks)")
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return prefix + ": " + strings.Join(parts, ", ") + "."
}

// offerPrice is the Q1b buy-side offer rule (§9.1): the itemtype's
// authored price when present, else its value — and only for
// itemtypes with value > 0, mirroring the sell side's buy-every
// rule. 0 means the broker does not offer the itemtype. Pure, so the
// transaction and Q3a/Q3b's listing line read the same rule.
func offerPrice(it *content.Itemtype) int {
	if it == nil || it.Value <= 0 {
		return 0
	}
	if it.Price > 0 {
		return it.Price
	}
	return it.Value
}

// buyFromBroker runs the Q1b broker purchase transaction (§9.1) for
// direct callers: ONE unit, the Q1a/Q1b contract (state only, no
// composed events — the `buy` verb's quantity form rides
// buyFromBrokerN through handleBuy). See buyFromBrokerN for the
// transaction rules.
func (e *Engine) buyFromBroker(charID, slug string) Outcome {
	out, _ := e.buyFromBrokerN(charID, slug, 1)
	return out
}

// buyFromBrokerN runs the Q1b broker purchase transaction (§9.1) for
// n units (§1 quantity form): the offer price × n leaves the
// character's marks and n units enter their hold per the §4.2 buy
// clause — fill-and-spill, buy never refuses for space (handleBuy's
// flat N ≤ 100 input shape bounds the purchase). Infinite stock in v1
// — content is never consumed and no stock state exists in the save;
// a purchase is a transaction, not regen (§4.7 untouched). Checks run
// in the sell side's order: actor, then the §3.2 merchant-absent
// refusal (the §4.13 pin — same rule for the buy side), then the
// ware, then the purse on the total (price × n — atomic: a short
// purse refuses the whole command).
//
// Fill-and-spill: stackable fills the FIRST held stack with room to
// the cap 100; any remainder of n spills as ONE new stack record
// (qty ≤ 100 by the flat cap); no held stack → one new record qty n;
// non-stackable → n separate pack records (D4b multi-copy — the flat
// cap bounds the purchase, not the record count). Returns the
// receiving pack record refs so handleBuy can compose item.acquired
// per record: stackable exactly one (the filled held stack or the
// fresh/spill record — subject always named, never empty),
// non-stackable one per created record.
//
// State only beyond the quest re-check: no composed events, no
// lines. The `buy` verb's grammar, listing, quantity head and
// purchase events wrap this entry point (handleBuy); it stays
// absent from DefaultHandlers itself (verbs 43 — `buy` is the entry).
func (e *Engine) buyFromBrokerN(charID, slug string, n int) (Outcome, []event.Ref) {
	c, out := e.requireActor(charID)
	if c == nil {
		return out, nil
	}
	if !e.brokerHere(c.Room) {
		return Outcome{Refusal: refusalBrokerAbsent}, nil
	}
	it := e.itemtypeOf(slug)
	price := offerPrice(it)
	if price <= 0 {
		return Outcome{Refusal: refusalNotOffered}, nil
	}
	if c.Marks < price*n {
		return Outcome{Refusal: refusalNoMarks}, nil // price × n, atomic
	}
	c.Marks -= price * n
	var recv []event.Ref
	if it.Stackable && it.Behaviour != "container" && it.Behaviour != "charged" {
		remaining := n
		if held := e.findHeldStack(charID, it.ID); held != nil {
			take := min(100-qtyOf(held), remaining)
			setQty(held, qtyOf(held)+take)
			remaining -= take
			recv = append(recv, e.itemRef(*held))
		}
		if remaining > 0 {
			rec := store.Item{ID: e.newItemID(), Itemtype: it.ID, Holder: charID}
			setQty(&rec, remaining)
			e.st.Items = append(e.st.Items, rec)
			if len(recv) == 0 {
				recv = append(recv, e.itemRef(rec)) // fresh/spill took the units
			}
		}
	} else {
		for i := 0; i < n; i++ {
			rec := store.Item{ID: e.newItemID(), Itemtype: it.ID, Holder: charID}
			e.st.Items = append(e.st.Items, rec)
			recv = append(recv, e.itemRef(rec))
		}
	}
	// Q2b §9.2: drain-phase pack mutation — re-check acquire steps
	// ONCE after the batch (get-all precedent), not per unit.
	qevs, qdirty := e.questFirePack(c)
	return Outcome{Events: qevs, Dirty: qdirty}, recv
}

// handleBuy wires the `buy` verb (Q3a §9.3, Q3b §5.6): Guild trade,
// text shape, empty remainder = the buy-side listing (session-only
// Lines, no event — the §3.3 carve-out reaches `buy` at the parser).
// A phrase resolves against the broker's offered itemtypes (value >
// 0) by the C2 four-shape match (verbs.ItemNameHit: CI prefix of the
// full name, of the name minus a leading article, of any word in the
// name, or of the itemtype slug), unique, content order — stock only,
// never reach: instances are not
// consulted and stock is infinite. Ambiguous names the matches; no
// match (including a not-offered ware) is the §5.6 refusal.
//
// Quantity form (§1, handler-side — the channel/mail subcommand
// precedent, parse.go and Parsed untouched): an all-ASCII-digit first
// token parsing as N ≥ 1 with a non-empty trimmed phrase after it
// buys N units, N ≤ 100 flat; N > 100 refuses `You can't buy that
// many.` before phrase resolution (input shape ahead of content
// lookup). Every other shape falls through to whole-text resolution
// byte-identically (bare `buy`, `buy <item>`, `buy 2`, `buy 0
// <phrase>`, non-numeric heads). Checks order: actor → broker →
// quantity shape → phrase → purse on price × N (atomic, inside
// buyFromBrokerN) → mutate. Success wraps buyFromBrokerN
// (fill-and-spill) and composes the two existing §2.4 rows ahead of
// any quest events: ONE shop.transaction (direction buy, quantity N,
// price × N) for the room and one item.acquired (cause bought) per
// receiving record for the actor — both §5.6 buy rows, no new event
// type.
func (e *Engine) handleBuy(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if !e.brokerHere(c.Room) {
		return Outcome{Refusal: refusalBrokerAbsent}
	}
	if p.Text == "" {
		// Bare `buy`: the buy-side listing — offered itemtypes in
		// content order at price-else-value, the same composed line
		// `list`'s line 2 emits (broker-inspect §1).
		if line := e.brokerBoardLine("The broker sells", offerPrice); line != "" {
			return Outcome{Lines: []string{line}}
		}
		return Outcome{Lines: []string{noSellsLine}}
	}
	// Quantity head (§1): numeric head + non-empty remainder = the
	// quantity form, always; the N > 100 shape refusal fires before
	// phrase resolution. Everything else resolves whole-text exactly
	// as before the quantity form shipped.
	qty := 1
	text := p.Text
	if n, phrase, ok := buyQuantityHead(p.Text); ok {
		if n > 100 {
			return Outcome{Refusal: refusalBuyTooMany}
		}
		qty = n
		text = phrase
	}
	low := strings.ToLower(text)
	var matches []*content.Itemtype
	if e.world != nil {
		for i := range e.world.Itemtypes {
			it := &e.world.Itemtypes[i]
			if offerPrice(it) <= 0 {
				continue // value ≤ 0: not offered
			}
			if verbs.ItemNameHit(low, it.Name, it.ID) {
				matches = append(matches, it)
			}
		}
	}
	var target *content.Itemtype
	switch len(matches) {
	case 0:
		return Outcome{Refusal: refusalNotOffered}
	case 1:
		target = matches[0]
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.Name
		}
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}
	price := offerPrice(target)
	var recv []event.Ref
	out, recv = e.buyFromBrokerN(charID, target.ID, qty)
	if out.Refusal != "" {
		return out // broker / ware / purse refusals, state untouched
	}
	// ONE shop.transaction (quantity N, price × N — the sell-all
	// precedent's field shape) then one item.acquired per receiving
	// record: the subject always names the record that took the
	// units (filled held stack or fresh/spill; non-stackable, one
	// per created record) — never an empty subject.
	bought := []event.Event{{
		Type:  event.TypeShopTransaction,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"itemtype":  target.ID,
			"quantity":  qty,
			"price":     price * qty,
			"direction": "buy",
		},
	}}
	for _, subj := range recv {
		bought = append(bought, event.Event{
			Type:    event.TypeItemAcquired,
			Actor:   refOf(c),
			Subject: subj,
			Room:    c.Room,
			Data:    map[string]any{"itemtype": target.ID, "cause": "bought"},
		})
	}
	out.Events = append(bought, out.Events...)
	return out
}

// buyQuantityHead splits the §1 quantity head off a `buy` remainder:
// the first whitespace-delimited token must be all ASCII digits
// parsing as N ≥ 1 with a non-empty trimmed phrase following — `buy 2
// cookie` → (2, "cookie", true). Every other shape reports
// ok=false so handleBuy resolves the whole text byte-identically
// (bare `buy`, `buy <item>`, `buy 2` — digits with no phrase, `buy 0
// <phrase>` — N < 1, non-numeric heads, digit overflow). Handler-side
// grammar — the channel/mail subcommand precedent; parse.go and
// Parsed untouched.
func buyQuantityHead(text string) (n int, rest string, ok bool) {
	i := strings.IndexFunc(text, unicode.IsSpace)
	if i < 0 {
		return 0, "", false // single token: no phrase follows
	}
	head := text[:i]
	for j := 0; j < len(head); j++ {
		if head[j] < '0' || head[j] > '9' {
			return 0, "", false // non-numeric head: whole text
		}
	}
	v, err := strconv.Atoi(head)
	if err != nil || v < 1 {
		return 0, "", false // overflow or N < 1 (empty head included)
	}
	phrase := strings.TrimSpace(text[i:])
	if phrase == "" {
		return 0, "", false // `buy 2`: digits, empty remainder
	}
	return v, phrase, true
}

// handleInspect wires the `inspect` verb (broker-inspect card §2,
// GATE 1 dispositioned 2026-12-30 — the 41st verb under the no-freeze
// rule): Guild items, text shape, resolution entirely handler-side in
// three pools — carried instances, then the room's ground
// (resolveReachable → reachPool), then the broker's offered itemtypes
// while the broker is in the room (handleBuy's stock rule exactly:
// offerPrice > 0, content order) — every pool tested by the C2
// four-shape match (verbs.ItemNameHit). An
// instance always beats stock — same itemtype facts either way — and
// the first pool that matches decides; several matches inside one
// pool refuse naming them (§3.3), zero matches everywhere is §3.3's
// not-found refusal. Output
// is session-only Lines — no event, no
// dirty, no block re-render: the itemtype description verbatim, then
// (on an offered ware, value > 0) the two §5.7 trade lines at
// single-item grain. Deliberately NO broker-absent gate: the trade
// lines are static itemtype facts (card not-gate ruling), so the
// stock pool alone is what keys on broker presence.
func (e *Engine) handleInspect(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		// The parser already refuses bare `inspect` (the verb is not
		// on the §3.3 empty-remainder carve-out); defensive reuse for
		// direct handler calls.
		return Outcome{Refusal: verbs.RefusalNoText}
	}
	// Pools 1+2: pack then ground, with the §3.3 same-itemtype
	// collapse (identical to the parser-side rule): resolveReachable
	// returns on the first pool with a match (amb non-empty names
	// that pool's hits — one representative per itemtype).
	if item, ref := e.resolveReachableCollapse(charID, c.Room, p.Text); ref != "" || item != nil {
		if ref != "" {
			return Outcome{Refusal: ref}
		}
		itype := e.itemtypeOf(item.Itemtype)
		if itype == nil {
			// Defensive: a validated world always ships an instance's
			// itemtype (§7.5); without it there is nothing to describe
			// or price, so the not-found refusal stands.
			return Outcome{Refusal: verbs.RefusalNoItem}
		}
		return inspectLines(itype)
	}
	// Pool 3: broker stock, only while the broker trades here —
	// offered itemtypes only (value > 0); instances are never mixed
	// into this match.
	if e.brokerHere(c.Room) && e.world != nil {
		low := strings.ToLower(p.Text)
		var matches []*content.Itemtype
		for i := range e.world.Itemtypes {
			it := &e.world.Itemtypes[i]
			if offerPrice(it) <= 0 {
				continue // value ≤ 0: not offered
			}
			if verbs.ItemNameHit(low, it.Name, it.ID) {
				matches = append(matches, it)
			}
		}
		if len(matches) == 1 {
			return inspectLines(matches[0])
		}
		if len(matches) > 1 {
			names := make([]string, len(matches))
			for i, m := range matches {
				names[i] = m.Name
			}
			return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
		}
	}
	return Outcome{Refusal: verbs.RefusalNoItem}
}

// inspectLines composes §5.7's inspect output for one itemtype: the
// description verbatim (content validation keeps it non-empty — the
// emptiness check is defensive), then, for an offered ware (value >
// 0), `The broker buys it for <value> marks.` and `The broker sells
// it for <price> marks.` (price = price-else-value, §9.1). A
// non-offered item (value ≤ 0) gets the description line alone.
// Session-only: Lines only — no event, no dirty.
func inspectLines(it *content.Itemtype) Outcome {
	lines := make([]string, 0, 3)
	if it.Description != "" {
		lines = append(lines, it.Description)
	}
	if it.Value > 0 {
		lines = append(lines, fmt.Sprintf("The broker buys it for %d marks.", it.Value))
		lines = append(lines, fmt.Sprintf("The broker sells it for %d marks.", offerPrice(it)))
	}
	return Outcome{Lines: lines}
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
// --- D7a doors (§4.15.7) ---------------------------------------------------

// doorKey is the canonical doors-map key for a link: the two room
// ids sorted lexicographically joined by "~", then the direction
// FROM the smaller id — both sides compute the same key (the north
// exit of exchange to gate is "exchange~gate:north", and gate's
// south exit resolves to the same).
func doorKey(room, dir, target string) string {
	if room < target {
		return room + "~" + target + ":" + dir
	}
	return target + "~" + room + ":" + oppositeDir(dir)
}

// oppositeDir maps a direction word to its opposite (§3.2 direction
// order); anything else is returned unchanged (never reached for a
// parsed direction).
func oppositeDir(dir string) string {
	switch dir {
	case "north":
		return "south"
	case "south":
		return "north"
	case "east":
		return "west"
	case "west":
		return "east"
	}
	return dir
}

// doorBlock returns the §4.15.7 go-refusal for an announced exit of
// room in direction dir: "" when walkable (no door, or open), else
// "The <name> is closed." or — D7b — "The <name> is locked.".
func (e *Engine) doorBlock(room, dir string) string {
	if e.world == nil {
		return ""
	}
	rm := e.roomByID(room)
	if rm == nil {
		return ""
	}
	for _, x := range rm.Exits {
		if string(x.Direction) != dir || x.State != content.Announced || x.Door == nil {
			continue
		}
		switch e.st.Doors[doorKey(room, dir, x.Target)] {
		case "open":
			return ""
		case "locked":
			return fmt.Sprintf(refusalDoorLockedFmt, x.Door.Name)
		default: // absent or closed
			return fmt.Sprintf(refusalDoorShutFmt, x.Door.Name)
		}
	}
	return ""
}

// doorExit pairs a door with the exit that carries it.
type doorExit struct {
	door   *content.Door
	dir    string
	target string
}

// matchDoor resolves open/close's word against the doors of room: a
// direction word (full or short, case-insensitive) names that exit's
// door; otherwise a case-insensitive substring of the door's name —
// the D7a DONE pins both `open oak` and `open door` against the name
// "oak door", which a strict name-prefix cannot do (flagged).
// Ambiguity refuses naming the matches (§3.3 shape); no match
// refuses You see no such thing.
func (e *Engine) matchDoor(room, word string) (doorExit, string) {
	var zero doorExit
	rm := e.roomByID(room)
	if rm == nil {
		return zero, verbs.RefusalNoItem
	}
	var doors []doorExit
	for _, x := range rm.Exits {
		if x.Door != nil {
			doors = append(doors, doorExit{x.Door, string(x.Direction), x.Target})
		}
	}
	if len(doors) == 0 {
		return zero, verbs.RefusalNoItem
	}
	if d, ok := lookDir(word); ok {
		for _, de := range doors {
			if de.dir == d {
				return de, ""
			}
		}
	}
	low := strings.ToLower(word)
	var matches []doorExit
	for _, de := range doors {
		if strings.Contains(strings.ToLower(de.door.Name), low) {
			matches = append(matches, de)
		}
	}
	switch len(matches) {
	case 0:
		return zero, verbs.RefusalNoItem
	case 1:
		return matches[0], ""
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.door.Name
		}
		return zero, fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))
	}
}

// handleOpen and handleClose toggle a door in the actor's room
// (D7a §4.15.7): resolve by direction word or name prefix, refuse
// when already in the requested state, write the one canonical
// doors key, and emit door.changed (audience room). A bare word
// refuses Which way? (§3.6 — the word is required here even though
// the arity rule would allow it to be absent).
func (e *Engine) handleOpen(charID string, p verbs.Parsed) Outcome {
	return e.toggleDoor(charID, p, true)
}

func (e *Engine) handleClose(charID string, p verbs.Parsed) Outcome {
	return e.toggleDoor(charID, p, false)
}

// handleLock runs D7b §4.15.7 §5: a keyed door, shut and unlocked,
// becomes locked and emits door.changed {state: "locked"}. Session-
// only refusals otherwise; no state change on a refusal.
func (e *Engine) handleLock(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Word == "" {
		return Outcome{Refusal: verbs.RefusalWord}
	}
	de, ref := e.matchDoor(c.Room, p.Word)
	if ref != "" {
		return Outcome{Refusal: ref}
	}
	if de.door.Key == "" {
		return Outcome{Refusal: refusalNoLock}
	}
	key := doorKey(c.Room, de.dir, de.target)
	switch e.st.Doors[key] {
	case "open":
		return Outcome{Refusal: refusalMustBeClosed}
	case "locked":
		return Outcome{Refusal: refusalAlreadyLocked}
	}
	if e.st.Doors == nil {
		e.st.Doors = map[string]string{}
	}
	e.st.Doors[key] = "locked"
	return Outcome{Events: []event.Event{{
		Type:  event.TypeDoorChanged,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"door":      de.door.Name,
			"direction": de.dir,
			"state":     "locked",
		},
	}}}
}

// handleUnlock runs D7b §4.15.7 §5: the actor's pack must hold an
// instance of the door's key itemtype (not consumed); locked becomes
// closed and emits door.changed {state: "closed"}.
func (e *Engine) handleUnlock(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Word == "" {
		return Outcome{Refusal: verbs.RefusalWord}
	}
	de, ref := e.matchDoor(c.Room, p.Word)
	if ref != "" {
		return Outcome{Refusal: ref}
	}
	if de.door.Key == "" {
		return Outcome{Refusal: refusalNoLock}
	}
	key := doorKey(c.Room, de.dir, de.target)
	if e.st.Doors[key] != "locked" {
		return Outcome{Refusal: refusalNotLocked}
	}
	haveKey := false
	for _, it := range e.st.Items {
		if it.Holder == charID && it.Itemtype == de.door.Key {
			haveKey = true // any instance; the key is not consumed
			break
		}
	}
	if !haveKey {
		return Outcome{Refusal: fmt.Sprintf(refusalDoorLockedFmt, de.door.Name)}
	}
	e.st.Doors[key] = "closed"
	return Outcome{Events: []event.Event{{
		Type:  event.TypeDoorChanged,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"door":      de.door.Name,
			"direction": de.dir,
			"state":     "closed",
		},
	}}}
}

// handlePick is D7b's untrained fallback: with no skill system it
// always refuses — after the door resolves, so an unknown door is
// still You see no such thing. Nothing changes, no event.
func (e *Engine) handlePick(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Word == "" {
		return Outcome{Refusal: verbs.RefusalWord}
	}
	if _, ref := e.matchDoor(c.Room, p.Word); ref != "" {
		return Outcome{Refusal: ref}
	}
	return Outcome{Refusal: refusalCantPick}
}

func (e *Engine) toggleDoor(charID string, p verbs.Parsed, open bool) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Word == "" {
		return Outcome{Refusal: verbs.RefusalWord}
	}
	de, ref := e.matchDoor(c.Room, p.Word)
	if ref != "" {
		return Outcome{Refusal: ref}
	}
	key := doorKey(c.Room, de.dir, de.target)
	if open && e.st.Doors[key] == "open" {
		return Outcome{Refusal: refusalAlreadyOpen}
	}
	// D7b: a locked door neither opens (the lock is the blocker —
	// judged, §4.15.7 pins no open-on-locked text) nor re-closes
	// (locked already implies shut; the existing "already closed"
	// branch catches it — no keyless unlock bypass).
	if open && e.st.Doors[key] == "locked" {
		return Outcome{Refusal: fmt.Sprintf(refusalDoorLockedFmt, de.door.Name)}
	}
	if !open && e.st.Doors[key] != "open" {
		return Outcome{Refusal: refusalAlreadyClosed}
	}
	if e.st.Doors == nil {
		e.st.Doors = map[string]string{}
	}
	state := "closed"
	if open {
		state = "open"
	}
	e.st.Doors[key] = state
	return Outcome{Events: []event.Event{{
		Type:  event.TypeDoorChanged,
		Actor: refOf(c),
		Room:  c.Room,
		Data: map[string]any{
			"door":      de.door.Name,
			"direction": de.dir,
			"state":     state,
		},
	}}}
}

// reachPool does §3.3's item match over one pool, tested by the C2
// four-shape rule (verbs.ItemNameHit: CI prefix of the full name, of
// the name minus a leading article, of any word in the name, or of
// the itemtype slug); a unique match wins, several refuse naming them
// (amb non-empty), none → (nil, ""). With
// collapse (the §3.3 same-itemtype rule, live-test 2026-12-30),
// several matches sharing ONE itemtype are one answer for a one-item
// command — the first in pool order — and distinct itemtypes name
// one representative per itemtype (refusal text unchanged for real
// ties). The pointer addresses the live record in e.st.Items.
func (e *Engine) reachPool(match func(*store.Item) bool, word string, collapse bool) (it *store.Item, amb string) {
	low := strings.ToLower(word)
	var matches []*store.Item
	for i := range e.st.Items {
		cand := &e.st.Items[i]
		if !match(cand) {
			continue
		}
		if verbs.ItemNameHit(low, e.itemName(cand.Itemtype), cand.Itemtype) {
			matches = append(matches, cand)
		}
	}
	if collapse && len(matches) > 1 {
		seen := map[string]bool{}
		var reps []*store.Item // one representative per itemtype, pool order
		for _, m := range matches {
			if seen[m.Itemtype] {
				continue
			}
			seen[m.Itemtype] = true
			reps = append(reps, m)
		}
		if len(reps) == 1 {
			return matches[0], ""
		}
		names := make([]string, len(reps))
		for i, m := range reps {
			names[i] = e.itemName(m.Itemtype)
		}
		return nil, fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))
	}
	switch len(matches) {
	case 0:
		return nil, ""
	case 1:
		return matches[0], ""
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = e.itemName(m.Itemtype)
		}
		return nil, fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))
	}
}

// resolveReachable resolves word to an item in the actor's pack first,
// then the room's ground — §3.3's shape for the D6b handlers. The
// refusal return is the ambiguity text or "" (the caller supplies its
// own not-found refusal).
func (e *Engine) resolveReachable(charID, room, word string) (*store.Item, string) {
	return e.reachable(charID, room, word, false)
}

// resolveReachableCollapse is resolveReachable with the §3.3
// same-itemtype collapse (live-test 2026-12-30): within the first
// pool that matches, several matches sharing ONE itemtype resolve to
// the first in pool order (carried, else ground state order);
// distinct itemtypes still refuse with one representative per
// itemtype. inspect's handler-side pools use it (carried → ground →
// stock; the stock pool's rows are already one per itemtype).
func (e *Engine) resolveReachableCollapse(charID, room, word string) (*store.Item, string) {
	return e.reachable(charID, room, word, true)
}

func (e *Engine) reachable(charID, room, word string, collapse bool) (*store.Item, string) {
	if it, ref := e.reachPool(func(it *store.Item) bool {
		return it.Holder == charID
	}, word, collapse); it != nil || ref != "" {
		return it, ref
	}
	return e.reachPool(func(it *store.Item) bool {
		return it.Holder == "" && it.Room == room
	}, word, collapse)
}

// resolveInContainer resolves word among a container's contents
// (holder == the container's id, D6b §4.15.5).
func (e *Engine) resolveInContainer(containerID, word string) (*store.Item, string) {
	return e.reachPool(func(it *store.Item) bool {
		return it.Holder == containerID
	}, word, false)
}

// contentsOf lists a container's contents in item-id order (§4.15.5).
func (e *Engine) contentsOf(containerID string) []*store.Item {
	var out []*store.Item
	for i := range e.st.Items {
		if e.st.Items[i].Holder == containerID {
			out = append(out, &e.st.Items[i])
		}
	}
	slices.SortFunc(out, func(a, b *store.Item) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// chargesOf resolves a charged instance's remaining uses (D6c
// §4.15.6): a stored 0 means "not yet initialised" — an omitempty
// int cannot distinguish 0 from absent, and a spent item is removed
// rather than stored at 0 — so the read falls back to the itemtype's
// charges. The caller checks the behaviour first.
func chargesOf(it *store.Item, itype *content.Itemtype) int {
	if it.Charges > 0 {
		return it.Charges
	}
	return itype.Charges
}

// qtyOf reads a D13 §4.2 stack count: absent/0 = 1 (existing files
// decode unchanged; values ≤ 1 normalise to 1 on read). The stored
// field keeps values > 1 only — qty 1 is written absent (omitempty).
func qtyOf(it *store.Item) int {
	if it.Qty < 1 {
		return 1
	}
	return it.Qty
}

// setQty writes a stack count back, normalising 1 to absent so the
// state file keeps the v1 shape for singletons (§4.2: absent = 1).
func setQty(it *store.Item, n int) {
	if n <= 1 {
		it.Qty = 0
		return
	}
	it.Qty = n
}

// stackable reports whether an item's itemtype may stack (D13a §7.4):
// the content `stackable` flag. Validation hard-bars true on
// container/charged (§7.5 rule 10); the behaviour re-check here is
// defensive for hand-built test worlds — those never merge.
func (e *Engine) stackable(it *store.Item) bool {
	itype := e.itemtypeByID(it.Itemtype)
	if itype == nil || !itype.Stackable {
		return false
	}
	return itype.Behaviour != "container" && itype.Behaviour != "charged"
}

// findHeldStack returns the actor's FIRST held stack of the given
// itemtype WITH ROOM to the cap (stackable types only; nil when none
// has room). Full stacks are skipped so a second stack with room
// fills — the first-with-room rule that shipped with the §1 quantity
// form (the dormant multi-stack bug: the pre-fix helper returned the
// first stack even when full, so a second stack with room never
// filled). Callers needing "any held stack exists" — the get-side
// §4.2 cap refusals — check heldStackExists.
func (e *Engine) findHeldStack(charID, itemtype string) *store.Item {
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == charID && it.Itemtype == itemtype && e.stackable(it) && qtyOf(it) < 100 {
			return it
		}
	}
	return nil
}

// heldStackExists reports any held stack record of the itemtype
// (stackable types only) — the get-side companion to findHeldStack's
// first-with-room rule: when every stack is full, findHeldStack
// returns nil but the §4.2 get cap refusal must still fire (both
// copies kept, no data loss).
func (e *Engine) heldStackExists(charID, itemtype string) bool {
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == charID && it.Itemtype == itemtype && e.stackable(it) {
			return true
		}
	}
	return false
}

// stripArticle renders the §4.15.5 <name> (D6c fold-in): the display
// name minus a leading "a ", "an " or "the " ("a satchel" → "satchel")
// so the container formats read "The satchel is full." itemName's
// general behaviour (inventory, resolver matching) is unchanged — the
// strip is scoped to the §4.15.5 render sites and the §3.3 name match
// (namePrefixHit).
func stripArticle(name string) string {
	low := strings.ToLower(name)
	for _, art := range []string{"a ", "an ", "the "} {
		if strings.HasPrefix(low, art) && len(name) > len(art) {
			return name[len(art):]
		}
	}
	return name
}

// namePrefixHit is the §3.3 article-strip name match the handler-side
// twins (whisper, page, mail-send) share with resolveTarget pass 1:
// the raw CI prefix (today's rule, kept verbatim) OR the
// article-normalized prefix — stripArticle applied to BOTH sides,
// never emptying (a bare `a` arg stays `a`, so `whisper a …` keeps
// today's ambiguity). low is the already-lowercased arg. Only ever
// widens; listed/Ref names keep their articles.
func namePrefixHit(low, name string) bool {
	if strings.HasPrefix(strings.ToLower(name), low) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(stripArticle(name)),
		strings.ToLower(stripArticle(low)))
}

// itemtypeByID is the content itemtype lookup for the tick goroutine.
func (e *Engine) itemtypeByID(slug string) *content.Itemtype {
	if e.world == nil {
		return nil
	}
	for i := range e.world.Itemtypes {
		if e.world.Itemtypes[i].ID == slug {
			return &e.world.Itemtypes[i]
		}
	}
	return nil
}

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

// itemtypeOf returns the content itemtype with the given slug, or nil
// — the buy side's catalog lookup (itemName/itemValue are the display
// and sell-side forms of the same scan).
func (e *Engine) itemtypeOf(slug string) *content.Itemtype {
	if e.world != nil {
		for i := range e.world.Itemtypes {
			if e.world.Itemtypes[i].ID == slug {
				return &e.world.Itemtypes[i]
			}
		}
	}
	return nil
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

// newMailID mints m_<16 hex> (§4.2 D11a), the mail twin of n_/ch_.
// crypto/rand, same as newNoticeID.
func newMailID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // crypto/rand never fails on this platform
	return "m_" + hex.EncodeToString(b[:])
}
