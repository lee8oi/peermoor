package engine

// §4.15.2 patrol tests: a scheduled chart steps one room per 100
// ticks along its loop (announced exits only), emits the player-move
// event pair, skips when dead or engaged, stays put on an empty
// schedule, and survives a restart from state.json.

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// patrolWorld is the fixture world plus one patrolling chartype whose
// loop exchange → gate → (wrap) exchange follows the fixture's
// announced exits both ways.
func patrolWorld() *content.World {
	w := testWorld()
	w.Chartypes = append(w.Chartypes, content.Chartype{
		ID: "patrolman", Name: "a patrolman", Description: "d",
		HP: 5, Damage: 1, Room: "exchange",
		Schedule: []string{"exchange", "gate"},
	})
	return w
}

// The cadence: no step before Tick%100==0, then one room per step,
// wrapping last → first with the matching move events.
func TestPatrolStepsOneRoomPerHundredTicks(t *testing.T) {
	dir := t.TempDir()
	world := patrolWorld()
	persist := store.New(dir)
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	e := New(persist.State(), world, event.New(), persist, 1)

	// Tick 99: not yet.
	e.st.Tick = 99
	if err := e.Step(); err != nil {
		t.Fatalf("Step(99): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Fatalf("room at tick 99 = %q, want exchange (no step yet)", got)
	}

	// Tick 100: exchange → gate (north).
	if err := e.Step(); err != nil {
		t.Fatalf("Step(100): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "gate" {
		t.Fatalf("room at tick 100 = %q, want gate", got)
	}
	evs := e.log.Events()
	if len(evs) != 2 ||
		evs[0].Type != event.TypeRoomLeft || evs[0].Room != "exchange" ||
		evs[1].Type != event.TypeRoomEntered || evs[1].Room != "gate" {
		t.Fatalf("events = %+v, want room.left(exchange) then room.entered(gate)", evs)
	}
	if evs[0].Actor.ID != "npc-patrolman" || evs[1].Actor.ID != "npc-patrolman" {
		t.Errorf("actors = %s/%s, want npc-patrolman", evs[0].Actor.ID, evs[1].Actor.ID)
	}
	if evs[0].Data["to"] != "gate" || evs[0].Data["direction"] != "north" ||
		evs[1].Data["from"] != "exchange" || evs[1].Data["direction"] != "north" {
		t.Errorf("move data = %v / %v", evs[0].Data, evs[1].Data)
	}

	// The wrap: next cadence at tick 200 walks gate → exchange
	// (south) — the loop's last → first step.
	e.st.Tick = 199
	if err := e.Step(); err != nil {
		t.Fatalf("Step(199): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "gate" {
		t.Fatalf("room at tick 199 = %q, want gate (no step yet)", got)
	}
	if err := e.Step(); err != nil {
		t.Fatalf("Step(200): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Fatalf("room after wrap = %q, want exchange", got)
	}
	evs = e.log.Events()
	tail := evs[len(evs)-2:]
	if tail[0].Type != event.TypeRoomLeft || tail[0].Room != "gate" ||
		tail[1].Type != event.TypeRoomEntered || tail[1].Room != "exchange" ||
		tail[0].Data["direction"] != "south" {
		t.Errorf("wrap events = %+v, want gate→exchange heading south", tail)
	}
}

// A dead chart does not step (the respawn is a separate phase that
// runs before patrol but cannot revive a chart whose deadline has
// not passed).
func TestPatrolSkipsDeadCharts(t *testing.T) {
	world := patrolWorld()
	e := New(testState(), world, event.New(), nil, 1)
	c := e.st.Characters["npc-patrolman"]
	c.Dead = true
	c.RespawnAt = e.st.Tick + RespawnTicks // still dead at tick 100

	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if n := e.log.Len(); n != 0 {
		t.Errorf("events = %d, want none (dead charts do not step)", n)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Errorf("room = %q, want exchange (stayed put)", got)
	}
}

// An empty schedule is stationary: on a cadence tick the shipped
// charts emit nothing and do not move.
func TestPatrolEmptyScheduleStaysPut(t *testing.T) {
	e := newTestEngine(78) // fixture charts carry no schedule

	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if n := e.log.Len(); n != 0 {
		t.Errorf("events = %d, want none (stationary charts)", n)
	}
	if got := e.st.Characters["npc-road-tramp"].Room; got != "spur" {
		t.Errorf("road-tramp room = %q, want spur", got)
	}
}

// An engaged chart skips its patrol step (task 043): a fighting mob
// does not walk away mid-fight. The skip is per-tick — once the
// engagement ends, the next cadence step walks the loop as usual,
// which doubles as the unengaged-still-steps confirmation.
func TestPatrolSkipsEngagedCharts(t *testing.T) {
	world := patrolWorld()
	e := New(testState(), world, event.New(), nil, 1)

	// Open the fight the way sight/startCombat would (fightRound
	// checks no rooms, so the pair's locations do not matter).
	if opened := e.startCombat("npc-patrolman", "ch_aaa"); len(opened) == 0 {
		t.Fatal("startCombat opened no engagement")
	}

	// Cadence tick 100: the fight is open — no step, no move events
	// (the round that comes due fires; its combat.* events are not
	// moves).
	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatalf("Step(100): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Errorf("room = %q, want exchange (engaged chart holds position)", got)
	}
	if n := len(eventsOf(e.log, event.TypeRoomLeft)); n != 0 {
		t.Errorf("room.left events = %d, want 0 (engaged chart did not step)", n)
	}
	if n := len(eventsOf(e.log, event.TypeRoomEntered)); n != 0 {
		t.Errorf("room.entered events = %d, want 0", n)
	}

	// The fight ends (combat.ended clears the engagement): the next
	// cadence tick steps the loop — unengaged behaviour unchanged.
	e.combat = nil
	e.st.Tick = 199
	if err := e.Step(); err != nil {
		t.Fatalf("Step(199): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Fatalf("room at tick 199 = %q, want exchange (no cadence yet)", got)
	}
	if err := e.Step(); err != nil { // tick 200
		t.Fatalf("Step(200): %v", err)
	}
	if got := e.st.Characters["npc-patrolman"].Room; got != "gate" {
		t.Errorf("room after the fight = %q, want gate (unengaged patrol steps)", got)
	}
}

// The room change rides the commit path: a restart loads the
// patrolled room from state.json and keeps walking the loop from
// there.
func TestPatrolResumesAfterRestart(t *testing.T) {
	dir := t.TempDir()
	world := patrolWorld()
	persist := store.New(dir)
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	e := New(persist.State(), world, event.New(), persist, 1)
	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	// Fresh load — the patrolled room is on disk.
	persist2 := store.New(dir)
	if err := persist2.Load(world); err != nil {
		t.Fatalf("reload: %v", err)
	}
	st2 := persist2.State()
	if got := st2.Characters["npc-patrolman"].Room; got != "gate" {
		t.Fatalf("reloaded room = %q, want the patrolled gate", got)
	}

	// The new engine resumes the cadence from the persisted tick:
	// the next step (200) wraps gate → exchange.
	e2 := New(st2, world, event.NewWithNext(st2.NextSeq), persist2, 1)
	e2.st.Tick = 199
	if err := e2.Step(); err != nil {
		t.Fatalf("resume Step(199): %v", err)
	}
	if err := e2.Step(); err != nil {
		t.Fatalf("resume Step(200): %v", err)
	}
	if got := e2.st.Characters["npc-patrolman"].Room; got != "exchange" {
		t.Errorf("room after resumed wrap = %q, want exchange", got)
	}
}
