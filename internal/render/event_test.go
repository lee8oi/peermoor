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

func char(id, name string) event.Ref {
	return event.Ref{Kind: event.KindCharacter, ID: id, Name: name}
}

func item(id, name string) event.Ref {
	return event.Ref{Kind: event.KindItem, ID: id, Name: name}
}

// eventCases is the §5.6 table, literal: every one of the 20 event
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
		name:      "emote.performed",
		ev:        event.Event{Type: event.TypeEmotePerformed, Room: "exchange", Actor: char("c-me", "mara"), Data: map[string]any{"text": "waves slowly"}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"waves slowly"},
		wantOther: []string{"mara waves slowly"},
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
		wantActor: []string{"You attack a road-tramp."},
		wantOther: []string{"mara attacks a road-tramp."},
	},
	{
		name: "combat.damage",
		ev: event.Event{Type: event.TypeCombatDamage, Room: "spur",
			Actor: char("c-me", "mara"), Subject: char("c-tramp", "a road-tramp"),
			Data: map[string]any{"amount": 2, "hp_before": 10, "hp_after": 8}},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You hit a road-tramp for 2. (HP 10→8)"},
		wantOther: []string{"mara hits a road-tramp for 2."},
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
		wantActor: []string{"You are dead."},
		wantOther: []string{"mara is dead."},
	},
	{
		name: "character.respawned",
		ev: event.Event{Type: event.TypeCharacterRespawned, Room: "spur",
			Actor: event.Ref{}, Subject: char("c-me", "mara")},
		actor:     Observer{ID: "c-me", Name: "mara"},
		others:    Observer{ID: "c-x", Name: "bob"},
		wantActor: []string{"You return to the lattice at The Spur."},
		wantOther: []string{"mara appears."},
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

	// All 20 §2.4 types are covered by the table.
	for _, typ := range event.Types() {
		if !seen[typ] {
			t.Errorf("event type %q not covered by the §5.6 table test", typ)
		}
	}
	if len(seen) != 20 {
		t.Errorf("table covers %d types, want 20", len(seen))
	}
}

func TestLinesNoAnsiOrMarkup(t *testing.T) {
	for _, tc := range eventCases {
		for _, obs := range []Observer{tc.actor, tc.others} {
			for _, line := range Lines(tc.ev, obs, stubSnap{}) {
				if strings.ContainsAny(line, "\x1b[]") {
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
// "<attacker> attacks you."; everyone else keeps the third-person
// line.
func TestCombatStartedSubjectLine(t *testing.T) {
	ev := event.Event{Type: event.TypeCombatStarted, Room: "spur",
		Actor: char("c-tramp", "a road-tramp"), Subject: char("c-me", "mara")}

	got := Lines(ev, Observer{ID: "c-me", Name: "mara"}, stubSnap{})
	if len(got) != 1 || got[0] != "a road-tramp attacks you." {
		t.Errorf("subject lines = %q, want [\"a road-tramp attacks you.\"]", got)
	}

	// A mere room-mate keeps the third-person line.
	got = Lines(ev, Observer{ID: "c-x", Name: "bob"}, stubSnap{})
	if len(got) != 1 || got[0] != "a road-tramp attacks mara." {
		t.Errorf("other lines = %q, want [\"a road-tramp attacks mara.\"]", got)
	}
}
