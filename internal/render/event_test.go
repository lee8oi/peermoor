package render

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
)

// stubSnap is the minimal Snapshot for renderer tests.
type stubSnap struct{}

func (stubSnap) Room(slug string) (string, string, []string, bool) {
	switch slug {
	case "exchange":
		return "The Exchange", "You stand in a brick square.", []string{"north"}, true
	case "gate":
		return "The Gate", "You stand at the border.", []string{"south", "north"}, true
	case "spur":
		return "The Spur", "You stand where a road forks.", []string{"east"}, true
	}
	return "", "", nil, false
}

func (stubSnap) Ground(slug string) []string {
	if slug == "exchange" {
		return []string{"a brass token"}
	}
	return nil
}

func (stubSnap) Characters(slug string) []Character {
	switch slug {
	case "exchange":
		return []Character{{ID: "c-factor", Name: "the broker"}, {ID: "c-me", Name: "mara"}}
	case "spur":
		return []Character{{ID: "c-tramp", Name: "a road-tramp"}}
	}
	return nil
}

func (stubSnap) ItemtypeName(slug string) (string, bool) {
	if slug == "brass-token" {
		return "a brass token", true
	}
	return "", false
}

func (stubSnap) ChannelName(id string) (string, bool) {
	if id == "ooc" {
		return "OOC", true
	}
	return "", false
}

func char(id, name string) event.Ref {
	return event.Ref{Kind: event.KindCharacter, ID: id, Name: name}
}

func item(id, name string) event.Ref {
	return event.Ref{Kind: event.KindItem, ID: id, Name: name}
}

// eventCases is the §5.6 table, literal: every one of the 25 event
// types with both views (both row variants for room.entered and
// combat.ended included).
var eventCases = []struct {
	name      string
	ev        event.Event
	actor     Observer // the second-person recipient
	others    Observer // a third party
	wantActor []string // nil = the table's "—"
	wantOther []string
}{
	{
		name:      "session.connected",
		ev:        event.Event{Type: event.TypeSessionConnected, Actor: char("c-me", "mara")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: nil,
		wantOther: []string{"mara appears."},
	},
	{
		name:      "session.disconnected",
		ev:        event.Event{Type: event.TypeSessionDisconnected, Actor: char("c-me", "mara")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: nil,
		wantOther: []string{"mara leaves."},
	},
	{
		name: "room.entered from room",
		ev: event.Event{Type: event.TypeRoomEntered, Room: "gate",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"from": "exchange", "direction": "north"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You go north."},
		wantOther: []string{"mara arrives."},
	},
	{
		name: "room.entered from empty",
		ev: event.Event{Type: event.TypeRoomEntered, Room: "gate",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"from": "", "direction": "north"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You arrive in The Gate."},
		wantOther: []string{"mara arrives."},
	},
	{
		name: "room.left",
		ev: event.Event{Type: event.TypeRoomLeft, Room: "spur",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"to": "backbone", "direction": "east"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: nil,
		wantOther: []string{"mara leaves east."},
	},
	{
		name:      "chat.spoken",
		ev:        event.Event{Type: event.TypeChatSpoken, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"text": "hello  there"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{`You say, "hello  there"`},
		wantOther: []string{`mara says, "hello  there"`},
	},
	{
		// D8: three views — whisperer, subject, others (no text leak).
		name:      "chat.whispered",
		ev:        event.Event{Type: event.TypeChatWhispered, Room: "exchange", Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"), Data: map[string]any{"text": "hello there"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "cara"},
		wantActor: []string{"You whisper to bob: hello there"},
		wantOther: []string{"mara whispers to bob."},
	},
	{
		// D9a: audience subject — actor line is session-only from the
		// handler; event render is subject-only (others = nil).
		name:      "page.sent",
		ev:        event.Event{Type: event.TypePageSent, Room: "exchange", Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"), Data: map[string]any{"text": "hello there"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "cara"},
		wantActor: []string{"You page bob: hello there"},
		wantOther: nil,
	},
	{
		// D10b: audience channel — actor line + third-person line;
		// the channel id resolves to its display name via the
		// snapshot; no data `title` → no prefix.
		name:      "channel.spoken",
		ev:        event.Event{Type: event.TypeChannelSpoken, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"channel": "ooc", "text": "hello there"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You channel OOC: hello there"},
		wantOther: []string{"mara channels OOC: hello there"},
	},
	{
		// D10b: the optional data `title` (speaker's membership
		// title at emit) prefixes only the others line.
		name:      "channel.spoken titled",
		ev:        event.Event{Type: event.TypeChannelSpoken, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"channel": "ooc", "text": "brb", "title": "AFK"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You channel OOC: brb"},
		wantOther: []string{"[AFK] mara channels OOC: brb"},
	},
	{
		// D11a: audience subject — actor line session-only from the
		// handler; event render is subject-only (others = nil).
		name:      "mail.sent",
		ev:        event.Event{Type: event.TypeMailSent, Room: "exchange", Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"), Data: map[string]any{"subject": "Hi"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "cara"},
		wantActor: []string{"You mail bob: Hi."},
		wantOther: nil,
	},
	{
		name:      "emote.performed",
		ev:        event.Event{Type: event.TypeEmotePerformed, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"text": "waves slowly"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"waves slowly"},
		wantOther: []string{"mara waves slowly"},
	},
	{
		// D1 §3.8 row: posed true (semipose) joins name and text
		// with no space; the actor view is unchanged.
		name:      "emote.performed posed",
		ev:        event.Event{Type: event.TypeEmotePerformed, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"text": "s hat", "posed": true}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"s hat"},
		wantOther: []string{"maras hat"},
	},
	{
		name: "item.used",
		ev: event.Event{Type: event.TypeItemUsed, Room: "spur",
			Actor:   char("c-me", "mara"),
			Subject: item("i_bread", "a bread"),
			Data:    map[string]any{"itemtype": "bread", "effect": "hunger", "amount": 25}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You use a bread."},
		wantOther: []string{"mara uses a bread."},
	},
	{
		name: "door.changed open",
		ev: event.Event{Type: event.TypeDoorChanged, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"door": "oak door", "direction": "north", "state": "open"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You open the oak door."},
		wantOther: []string{"mara opens the oak door."},
	},
	{
		name: "door.changed locked",
		ev: event.Event{Type: event.TypeDoorChanged, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"door": "oak door", "direction": "north", "state": "locked"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You lock the oak door."},
		wantOther: []string{"mara locks the oak door."},
	},
	{
		name: "door.changed close",
		ev: event.Event{Type: event.TypeDoorChanged, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"door": "oak door", "direction": "north", "state": "closed"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You close the oak door."},
		wantOther: []string{"mara closes the oak door."},
	},
	{
		name:      "notice.posted",
		ev:        event.Event{Type: event.TypeNoticePosted, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"text": "post at six"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You post a notice: post at six"},
		wantOther: []string{"A new notice is on the looking glass: post at six"},
	},
	{
		name: "link.announced world",
		ev: event.Event{Type: event.TypeLinkAnnounced, Room: "gate",
			Actor:   event.Ref{Kind: event.KindSystem},
			Subject: event.Ref{Kind: event.KindRoom, ID: "backbone", Name: "The Backbone"},
			Data:    map[string]any{"direction": "north", "target": "backbone"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"The Gate announces north."},
		wantOther: []string{"The Gate announces north."},
	},
	{
		name: "link.withdrawn world",
		ev: event.Event{Type: event.TypeLinkWithdrawn, Room: "gate",
			Actor:   event.Ref{Kind: event.KindSystem},
			Subject: event.Ref{Kind: event.KindRoom, ID: "exchange", Name: "The Exchange"},
			Data:    map[string]any{"direction": "south", "target": "exchange"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"The Gate withdraws south."},
		wantOther: []string{"The Gate withdraws south."},
	},
	{
		name:      "combat.started",
		ev:        event.Event{Type: event.TypeCombatStarted, Room: "spur", Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You start clearing a road-tramp."},
		wantOther: []string{"mara starts a scuffle with a road-tramp."},
	},
	{
		name: "combat.damage",
		ev: event.Event{Type: event.TypeCombatDamage, Room: "spur",
			Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp"),
			Data: map[string]any{"amount": 2, "hp_before": 10, "hp_after": 8}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You nudge a road-tramp for 2. (HP 10→8)"},
		wantOther: []string{"mara nudges a road-tramp for 2."},
	},
	{
		name:      "combat.miss",
		ev:        event.Event{Type: event.TypeCombatMiss, Room: "spur", Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You miss a road-tramp."},
		wantOther: []string{"mara misses a road-tramp."},
	},
	{
		name: "combat.ended fled",
		ev: event.Event{Type: event.TypeCombatEnded, Room: "spur",
			Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp"),
			Data: map[string]any{"reason": "fled"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You break off."},
		wantOther: []string{"mara breaks off."},
	},
	{
		name: "combat.ended died",
		ev: event.Event{Type: event.TypeCombatEnded, Room: "spur",
			Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp"),
			Data: map[string]any{"reason": "died"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: nil,
		wantOther: nil,
	},
	{
		name: "character.died",
		ev: event.Event{Type: event.TypeCharacterDied, Room: "spur",
			Actor: char("c-kill", "the broker"), Subject: char("c-me", "mara")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You've been knocked offline for a moment.", "You'll be back online at The Exchange in 10 seconds."},
		wantOther: []string{"mara is knocked offline for a moment."},
	},
	{
		name: "character.respawned",
		ev: event.Event{Type: event.TypeCharacterRespawned, Room: "spur",
			Actor: event.Ref{}, Subject: char("c-me", "mara")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You're back online at The Spur."},
		wantOther: []string{"mara is back online."},
	},
	{
		name: "character.xp_gained",
		ev: event.Event{Type: event.TypeCharacterXPGained,
			Actor: event.Ref{}, Subject: char("c-me", "mara"),
			Data: map[string]any{"amount": 6, "total": 6}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You gain 6 XP. (total 6)"},
		wantOther: nil,
	},
	{
		name: "character.level_up",
		ev: event.Event{Type: event.TypeCharacterLevelUp, Room: "exchange",
			Actor: event.Ref{}, Subject: char("c-me", "mara"),
			Data: map[string]any{"level": 2}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You reach level 2."},
		wantOther: []string{"mara reaches level 2."},
	},
	{
		name:      "item.dropped",
		ev:        event.Event{Type: event.TypeItemDropped, Room: "exchange", Actor: char("c-me", "mara"), Subject: item("i-1", "a brass token")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You drop a brass token."},
		wantOther: []string{"mara drops a brass token."},
	},
	{
		name: "item.acquired picked_up",
		ev: event.Event{Type: event.TypeItemAcquired, Room: "exchange",
			Actor: char("c-me", "mara"), Subject: item("i-1", "a brass token"),
			Data: map[string]any{"itemtype": "brass-token", "cause": "picked_up"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You pick up a brass token."},
		wantOther: nil,
	},
	{
		name: "item.acquired bought",
		ev: event.Event{Type: event.TypeItemAcquired, Room: "exchange",
			Actor: char("c-me", "mara"), Subject: item("i-1", "a brass token"),
			Data: map[string]any{"itemtype": "brass-token", "cause": "bought"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You buy a brass token."},
		wantOther: nil,
	},
	{
		name: "shop.transaction sell",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "quantity": 1, "price": 5, "direction": "sell"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You sell a brass token for 5 marks."},
		wantOther: []string{"mara sells a brass token to the broker."},
	},
	{
		name: "shop.transaction sell quantity>1",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "quantity": 2, "price": 10, "direction": "sell"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You sell a brass token (x2) for 10 marks."},
		wantOther: []string{"mara sells a brass token (x2) to the broker."},
	},
	{
		name: "shop.transaction sell quantity absent",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "price": 5, "direction": "sell"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You sell a brass token for 5 marks."},
		wantOther: []string{"mara sells a brass token to the broker."},
	},
	{
		name: "shop.transaction buy",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "quantity": 1, "price": 5, "direction": "buy"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You buy a brass token for 5 marks."},
		wantOther: []string{"mara buys a brass token from the broker."},
	},
	{
		name: "shop.transaction buy quantity>1",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "quantity": 2, "price": 10, "direction": "buy"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You buy a brass token (x2) for 10 marks."},
		wantOther: []string{"mara buys a brass token (x2) from the broker."},
	},
	{
		name: "shop.transaction buy quantity absent",
		ev: event.Event{Type: event.TypeShopTransaction, Room: "exchange",
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"itemtype": "brass-token", "price": 5, "direction": "buy"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You buy a brass token for 5 marks."},
		wantOther: []string{"mara buys a brass token from the broker."},
	},
	{
		name: "quest.accepted",
		ev: event.Event{Type: event.TypeQuestAccepted,
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"quest": "q-haul", "name": "A Haul"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You accept the commission: A Haul."},
		wantOther: nil,
	},
	{
		name: "quest.step_advanced",
		ev: event.Event{Type: event.TypeQuestStepAdvanced,
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"quest": "q-haul", "name": "A Haul", "step": 1}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You advance A Haul to step 2."},
		wantOther: nil,
	},
	{
		name: "quest.completed with reward",
		ev: event.Event{Type: event.TypeQuestCompleted,
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"quest": "q-haul", "name": "A Haul", "marks": 120}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You complete A Haul. (+120 marks)"},
		wantOther: nil,
	},
	{
		name: "quest.completed no reward",
		ev: event.Event{Type: event.TypeQuestCompleted,
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"quest": "q-haul", "name": "A Haul"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You complete A Haul."},
		wantOther: nil,
	},
	{
		name: "quest.abandoned",
		ev: event.Event{Type: event.TypeQuestAbandoned,
			Actor: char("c-me", "mara"),
			Data:  map[string]any{"quest": "q-haul", "name": "A Haul"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You abandon the commission: A Haul."},
		wantOther: nil,
	},
}

func linesEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func TestEventLineTable(t *testing.T) {
	seen := map[string]bool{}
	for _, tc := range eventCases {
		t.Run(tc.name, func(t *testing.T) {
			seen[tc.ev.Type] = true

			got := Lines(tc.ev, tc.actor, stubSnap{})
			if !linesEqual(got, tc.wantActor) {
				t.Errorf("actor view = %#v, want %#v", got, tc.wantActor)
			}
			got = Lines(tc.ev, tc.others, stubSnap{})
			if !linesEqual(got, tc.wantOther) {
				t.Errorf("others view = %#v, want %#v", got, tc.wantOther)
			}

			// One event = one or more lines when visible: every
			// non-nil expectation must be non-empty.
			for _, want := range [][]string{tc.wantActor, tc.wantOther} {
				if want != nil && len(want) == 0 {
					t.Error("empty non-nil expectation")
				}
			}
		})
	}

	// All 30 §2.4 types are covered by the table.
	for _, typ := range event.Types() {
		if !seen[typ] {
			t.Errorf("event type %q not covered by the §5.6 table test", typ)
		}
	}
	if len(seen) != 30 {
		t.Errorf("table covers %d types, want 30", len(seen))
	}
}

func TestLinesNoAnsiOrMarkup(t *testing.T) {
	for _, tc := range eventCases {
		for _, obs := range []Observer{tc.actor, tc.others} {
			for _, line := range Lines(tc.ev, obs, stubSnap{}) {
				// ESC only: the §5.6 `[<title>] …` prefix (D10b) is
				// pinned prose, not markup.
				if strings.Contains(line, "\x1b") {
					t.Errorf("%s: markup/ANSI in %q", tc.name, line)
				}
			}
		}
	}
}

func TestLinesUnknownTypeRendersNothing(t *testing.T) {
	got := Lines(event.Event{Type: "bogus.verb"}, Observer{ID: "c-me"}, stubSnap{})
	if len(got) != 0 {
		t.Errorf("unknown type rendered %#v", got)
	}
}

// subjectLine pins the §4.15 §5.6 amendment: the subject of
// combat.started (the defender in an NPC-opened fight) sees
// "<attacker> starts a scuffle with you."; everyone else keeps the
// third-person line.
func TestCombatStartedSubjectLine(t *testing.T) {
	ev := event.Event{Type: event.TypeCombatStarted, Room: "spur",
		Actor: char("c-tramp", "a road-tramp"), Subject: char("c-me", "mara")}

	got := Lines(ev, Observer{ID: "c-me", Name: "mara"}, stubSnap{})
	if len(got) != 1 || got[0] != "a road-tramp starts a scuffle with you." {
		t.Errorf("subject lines = %q, want [\"a road-tramp starts a scuffle with you.\"]", got)
	}

	// A mere room-mate keeps the third-person line.
	got = Lines(ev, Observer{ID: "c-x", Name: "bob"}, stubSnap{})
	if len(got) != 1 || got[0] != "a road-tramp starts a scuffle with mara." {
		t.Errorf("other lines = %q, want [\"a road-tramp starts a scuffle with mara.\"]", got)
	}
}

// D8: the subject of chat.whispered sees the "to you" line; a
// room-mate sees the no-text third-person line.
func TestChatWhisperedSubjectLine(t *testing.T) {
	ev := event.Event{Type: event.TypeChatWhispered, Room: "exchange",
		Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"),
		Data: map[string]any{"text": "hello there"}}

	got := Lines(ev, Observer{ID: "c-bob", Name: "bob"}, stubSnap{})
	if len(got) != 1 || got[0] != "mara whispers to you: hello there" {
		t.Errorf("subject lines = %q", got)
	}
	got = Lines(ev, Observer{ID: "c-x", Name: "cara"}, stubSnap{})
	if len(got) != 1 || got[0] != "mara whispers to bob." {
		t.Errorf("other lines = %q", got)
	}
	got = Lines(ev, Observer{ID: "c-me", Name: "mara"}, stubSnap{})
	if len(got) != 1 || got[0] != "You whisper to bob: hello there" {
		t.Errorf("whisperer lines = %q", got)
	}
}

// D9a: the subject of page.sent sees the "pages you" line; a
// room-mate gets nothing (audience subject).
func TestPageSentSubjectLine(t *testing.T) {
	ev := event.Event{Type: event.TypePageSent, Room: "exchange",
		Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"),
		Data: map[string]any{"text": "hello there"}}

	got := Lines(ev, Observer{ID: "c-bob", Name: "bob"}, stubSnap{})
	if len(got) != 1 || got[0] != "mara pages you: hello there" {
		t.Errorf("subject lines = %q", got)
	}
	if got := Lines(ev, Observer{ID: "c-x", Name: "cara"}, stubSnap{}); got != nil {
		t.Errorf("other lines = %q, want nil", got)
	}
}

// D11a: the subject of mail.sent sees the "sends you mail" line; a
// room-mate gets nothing (audience subject). The body is never in
// the event — only the subject rides the data.
func TestMailSentSubjectLine(t *testing.T) {
	ev := event.Event{Type: event.TypeMailSent, Room: "exchange",
		Actor: char("c-me", "mara"), Subject: char("c-bob", "bob"),
		Data: map[string]any{"subject": "Hi"}}

	got := Lines(ev, Observer{ID: "c-bob", Name: "bob"}, stubSnap{})
	if len(got) != 1 || got[0] != "mara sends you mail: Hi." {
		t.Errorf("subject lines = %q", got)
	}
	if got := Lines(ev, Observer{ID: "c-x", Name: "cara"}, stubSnap{}); got != nil {
		t.Errorf("other lines = %q, want nil", got)
	}
}

// S2 section A: a chart subject's character.died renders the
// per-pest finishing line — the killer (the event's actor) reads the
// "you" form, everyone else the third-person form — for all six
// slugs plus the generic "<name> is cleared." fallback for any other
// chart. Player subjects take the knocked-offline set (pinned in the
// §5.6 table above).
func TestChartDiedPerPestLines(t *testing.T) {
	cases := []struct {
		slug   string
		name   string
		you    string
		others string
	}{
		{"road-tramp", "a spam blob",
			"You filter out the spam blob.", "The spam blob is filtered out."},
		{"toll-taker", "a reply troll",
			"You mute the reply troll.", "The reply troll is muted and wanders off."},
		{"flapper", "a glitch gremlin",
			"You smooth out the glitch gremlin.", "The glitch gremlin smooths out and fades away."},
		{"hot-aisle-crawler", "a lag slug",
			"You speed up the lag slug, and it zooms off.", "The lag slug speeds up and zooms off."},
		{"stray-ping", "a pop-up pest",
			"You close the pop-up pest.", "The pop-up pest is closed."},
		{"loose-patch", "a tangled cable",
			"You untangle the cable and coil it up neatly.", "The tangled cable is untangled and neatly coiled."},
	}
	for _, tc := range cases {
		t.Run(tc.slug, func(t *testing.T) {
			ev := event.Event{Type: event.TypeCharacterDied, Room: "spur",
				Actor:   char("ch_k", "mara"),
				Subject: char("npc-"+tc.slug, tc.name)}
			if got := Lines(ev, Observer{ID: "ch_k", Name: "mara"}, stubSnap{}); len(got) != 1 || got[0] != tc.you {
				t.Errorf("killer lines = %#v, want [%q]", got, tc.you)
			}
			if got := Lines(ev, Observer{ID: "ch_x", Name: "bob"}, stubSnap{}); len(got) != 1 || got[0] != tc.others {
				t.Errorf("others lines = %#v, want [%q]", got, tc.others)
			}
		})
	}

	// Generic fallback: any chart outside the six — both audiences
	// read the same cleared line.
	generic := event.Event{Type: event.TypeCharacterDied, Room: "spur",
		Actor:   char("ch_k", "mara"),
		Subject: char("npc-notification-gnat", "a notification gnat")}
	for _, obs := range []Observer{{ID: "ch_k", Name: "mara"}, {ID: "ch_x", Name: "bob"}} {
		if got := Lines(generic, obs, stubSnap{}); len(got) != 1 || got[0] != "a notification gnat is cleared." {
			t.Errorf("observer %q lines = %#v, want [%q]", obs.ID, got, "a notification gnat is cleared.")
		}
	}
}

// S2 section B (respawn site): the room view of character.respawned
// branches on the subject — a player is back online, a chart pops
// back up. The session.connected "appears." line is a different
// event and stays (pinned in the §5.6 table above).
func TestRespawnRoomViewBranchesOnSubject(t *testing.T) {
	player := event.Event{Type: event.TypeCharacterRespawned, Room: "exchange",
		Subject: char("ch_me", "mara")}
	if got := Lines(player, Observer{ID: "ch_x", Name: "bob"}, stubSnap{}); len(got) != 1 || got[0] != "mara is back online." {
		t.Errorf("player room view = %#v, want [\"mara is back online.\"]", got)
	}
	chart := event.Event{Type: event.TypeCharacterRespawned, Room: "spur",
		Subject: char("npc-flapper", "a glitch gremlin")}
	want := "a glitch gremlin pops back up, like things always do on the internet."
	if got := Lines(chart, Observer{ID: "ch_x", Name: "bob"}, stubSnap{}); len(got) != 1 || got[0] != want {
		t.Errorf("chart room view = %#v, want [%q]", got, want)
	}
	// The victim's own return line (actor view).
	if got := Lines(player, Observer{ID: "ch_me", Name: "mara"}, stubSnap{}); len(got) != 1 || got[0] != "You're back online at The Exchange." {
		t.Errorf("victim return lines = %#v, want the back-online line", got)
	}
}

// S2 swap: item.acquired with cause "looted" displays "collect" —
// the cause VALUE stays "looted" (data untouched).
func TestLootCauseDisplaysCollect(t *testing.T) {
	ev := event.Event{Type: event.TypeItemAcquired,
		Actor:   char("ch_me", "mara"),
		Subject: item("i-1", "a brass tag"),
		Data:    map[string]any{"cause": "looted"}}
	got := Lines(ev, Observer{ID: "ch_me", Name: "mara"}, stubSnap{})
	if len(got) != 1 || got[0] != "You collect a brass tag." {
		t.Errorf("looted lines = %#v, want [\"You collect a brass tag.\"]", got)
	}
}
