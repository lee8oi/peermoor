package engine

// §4.15.1 sight tests: an aggressive chart opens a fight on a player
// in its non-safe room; every eligibility rule and the deterministic
// order are pinned here. The fixture's road-tramp ships passive (the
// 040 flip) — each test opts in with setChart.

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
)

// setChart mutates one fixture chartype in place.
func setChart(t *testing.T, e *Engine, id string, f func(*content.Chartype)) {
	t.Helper()
	for i := range e.world.Chartypes {
		if e.world.Chartypes[i].ID == id {
			f(&e.world.Chartypes[i])
			return
		}
	}
	t.Fatalf("chartype %q not in fixture", id)
}

// filterTypes returns the log's events of the given type, in order.
func filterTypes(l *event.Log, ty string) []event.Event {
	var out []event.Event
	for _, ev := range l.Events() {
		if ev.Type == ty {
			out = append(out, ev)
		}
	}
	return out
}

// A player stepping into an aggressive chart's room is attacked the
// same tick (sight runs after the drain), and the subject sees
// "<attacker> starts a scuffle with you." (§4.15 render amendment).
func TestSightAggressiveChartAttacksOnEnter(t *testing.T) {
	e := newTestEngine(70)
	setChart(t, e, "road-tramp", func(c *content.Chartype) { c.Aggressive = true })
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	e.st.Characters["ch_aaa"].Room = "cross"
	runLine(t, e, sink, "go north") // cross → spur

	want := []string{event.TypeRoomLeft, event.TypeRoomEntered, event.TypeCombatStarted}
	got := typeList(e.log)
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event[%d] = %s, want %s", i, got[i], want[i])
		}
	}
	started := filterTypes(e.log, event.TypeCombatStarted)[0]
	if started.Actor.ID != "npc-road-tramp" || started.Subject.ID != "ch_aaa" || started.Room != "spur" {
		t.Fatalf("combat.started = %+v, want npc-road-tramp on ch_aaa in the spur", started)
	}

	// The subject's view of the event (§4.15 / §5.6).
	lines := render.Lines(started, render.Observer{ID: "ch_aaa", Name: "alice"}, RenderView(e.Published()))
	if len(lines) != 1 || lines[0] != "a road-tramp starts a scuffle with you." {
		t.Errorf("subject lines = %q, want [\"a road-tramp starts a scuffle with you.\"]", lines)
	}
}

// A non-aggressive chart never opens a fight (the shipped default
// after the 040 flip).
func TestSightNonAggressiveChartNeverAttacks(t *testing.T) {
	e := newTestEngine(71)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	e.st.Characters["ch_aaa"].Room = "cross"
	runLine(t, e, sink, "go north")

	got := typeList(e.log)
	if len(got) != 2 || got[0] != event.TypeRoomLeft || got[1] != event.TypeRoomEntered {
		t.Errorf("events = %v, want only the two move events", got)
	}
}

// A safe room is never attacked from — the fixture's second tramp
// stands in the safe Exchange beside two players.
func TestSightNeverAttacksInSafeRoom(t *testing.T) {
	e := newTestEngine(72)
	setChart(t, e, "road-tramp", func(c *content.Chartype) { c.Aggressive = true })

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if n := e.log.Len(); n != 0 {
		t.Errorf("events = %d, want none (the Exchange is safe)", n)
	}
}

// Target order is deterministic: the lowest character id wins.
func TestSightTargetLowestIDFirst(t *testing.T) {
	e := newTestEngine(73)
	setChart(t, e, "road-tramp", func(c *content.Chartype) { c.Aggressive = true })
	e.st.Characters["ch_aaa"].Room = "spur"
	e.st.Characters["ch_vic"].Room = "spur"

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}
	started := filterTypes(e.log, event.TypeCombatStarted)
	if len(started) != 1 {
		t.Fatalf("fights opened = %d, want exactly 1: %+v", len(started), started)
	}
	if started[0].Subject.ID != "ch_aaa" {
		t.Errorf("subject = %q, want ch_aaa (lowest id first)", started[0].Subject.ID)
	}
}

// An engaged first choice is skipped for the next eligible player
// (§4.15.1 "tries the next").
func TestSightSkipsEngagedPlayerForTheNext(t *testing.T) {
	e := newTestEngine(74)
	setChart(t, e, "road-tramp", func(c *content.Chartype) { c.Aggressive = true })
	e.st.Characters["ch_aaa"].Room = "spur"
	e.st.Characters["ch_vic"].Room = "spur"
	e.st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "spur", HP: 10, MaxHP: 10, Level: 1,
	}
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// The drain opens alice ↔ victim; sight then walks its sorted
	// player list — alice engaged, bob free — same tick.
	runLine(t, e, sink, "attack victim")

	started := filterTypes(e.log, event.TypeCombatStarted)
	if len(started) != 2 {
		t.Fatalf("fights opened = %d, want 2: %+v", len(started), started)
	}
	if started[0].Actor.ID != "ch_aaa" || started[0].Subject.ID != "ch_vic" {
		t.Errorf("first fight = %+v, want alice on victim (the drain)", started[0])
	}
	if started[1].Actor.ID != "npc-road-tramp" || started[1].Subject.ID != "ch_bob" {
		t.Errorf("second fight = %+v, want the tramp on bob (alice engaged, next tried)", started[1])
	}
}

// NPCs never attack NPCs: an aggressive chart with only NPCs in the
// room starts nothing.
func TestSightNeverNPCvsNPC(t *testing.T) {
	e := newTestEngine(75)
	setChart(t, e, "road-tramp", func(c *content.Chartype) { c.Aggressive = true })
	e.st.Characters["npc-factor"].Room = "spur" // a second NPC, no players

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if n := e.log.Len(); n != 0 {
		t.Errorf("events = %d, want none (no players in the room)", n)
	}
}

// An aggressive chart with damage 0 starts nothing (legal content
// per §7.5 — hp 0 is the constrained case, damage 0 with hp > 0 is
// not).
func TestSightDamageZeroStartsNothing(t *testing.T) {
	e := newTestEngine(76)
	setChart(t, e, "road-tramp", func(c *content.Chartype) {
		c.Aggressive = true
		c.Damage = 0
	})
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	e.st.Characters["ch_aaa"].Room = "cross"
	runLine(t, e, sink, "go north")

	got := typeList(e.log)
	if len(got) != 2 || got[0] != event.TypeRoomLeft || got[1] != event.TypeRoomEntered {
		t.Errorf("events = %v, want only the two move events", got)
	}
}
