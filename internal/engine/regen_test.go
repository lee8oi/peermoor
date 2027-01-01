package engine

// Task 142: passive player HP regen — out-of-combat 10 s window,
// 5 s cadence, ceil 5% (10% in a safe room) min 1, clamped at max.
// Deterministic only: the engine's time-injection pattern is the
// logical tick — tests drive Step directly (no wall clock, no
// sleeps); the fixture clock starts at Tick 7, so the first heal
// lands on the step whose phases see Tick 107 (the 101st step).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// stepN runs n logical ticks on the single test goroutine.
func stepN(t *testing.T, e *Engine, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
}

// (a) the heal math: ceil(pct% of max), minimum 1 — table-pinned at
// several maxHP values for both rates.
func TestRegenHealMath(t *testing.T) {
	cases := []struct {
		maxHP, pct, want int
	}{
		{30, 5, 2},  // ceil(1.5)
		{10, 5, 1},  // ceil(0.5) → floor 1
		{1, 5, 1},   // floor 1
		{20, 5, 1},  // exactly 1
		{21, 5, 2},  // ceil(1.05)
		{100, 5, 5}, // exactly 5
		{95, 5, 5},  // ceil(4.75)
		{94, 5, 5},  // ceil(4.7)
		{80, 5, 4},  // exactly 4
		{79, 5, 4},  // ceil(3.95)
		{30, 10, 3}, // safe doubling: ceil(3)
		{11, 10, 2}, // ceil(1.1)
		{10, 10, 1}, // exactly 1
		{1, 10, 1},  // floor 1
		{5, 10, 1},  // ceil(0.5) → floor 1
		{0, 5, 1},   // defensive: floor 1, clamp keeps HP at 0
	}
	for _, tc := range cases {
		if got := regenHeal(tc.maxHP, tc.pct); got != tc.want {
			t.Errorf("regenHeal(%d, %d%%) = %d, want %d", tc.maxHP, tc.pct, got, tc.want)
		}
	}
}

// (b) safe-room doubling: the same first-heal tick at 10% in a safe
// room (the fixture exchange) versus 5% in the wild (spur) — plus
// the exact window edge: nothing before Tick 107, the heal on it.
func TestRegenSafeRoomDoublesRate(t *testing.T) {
	t.Run("safe room 10%", func(t *testing.T) {
		e := newTestEngine(1)
		alice := e.st.Characters["ch_aaa"] // exchange: flags.safe
		stepN(t, e, 100)                   // phases saw ticks 7..106
		if alice.HP != 25 {
			t.Fatalf("hp after 100 steps = %d, want 25 (window not yet open)", alice.HP)
		}
		stepN(t, e, 1)                    // Tick 107 = 10 s out of combat
		if want := 28; alice.HP != want { // 25 + ceil(10% of 30) = 28
			t.Errorf("hp after the window = %d, want %d (safe 10%%: +3)", alice.HP, want)
		}
	})
	t.Run("wild room 5%", func(t *testing.T) {
		e := newTestEngine(1)
		alice := e.st.Characters["ch_aaa"]
		alice.Room = "spur" // no safe flag: the ordinary rate
		stepN(t, e, 100)
		if alice.HP != 25 {
			t.Fatalf("hp after 100 steps = %d, want 25 (window not yet open)", alice.HP)
		}
		stepN(t, e, 1)
		if want := 27; alice.HP != want { // 25 + ceil(5% of 30) = 27
			t.Errorf("hp after the window = %d, want %d (wild 5%%: +2)", alice.HP, want)
		}
	})
}

// (c) clamp: a heal that would overshoot sets exactly max, and a
// character already at max never moves above it.
func TestRegenClampAtMax(t *testing.T) {
	t.Run("heal at max-1", func(t *testing.T) {
		e := newTestEngine(2)
		alice := e.st.Characters["ch_aaa"]
		alice.HP = alice.MaxHP - 1 // 29; safe +3 would reach 32
		stepN(t, e, 101)
		if alice.HP != alice.MaxHP {
			t.Errorf("hp = %d, want exactly %d (clamped, never above)", alice.HP, alice.MaxHP)
		}
		// Cadence ticks keep it pinned at max.
		stepN(t, e, 150)
		if alice.HP != alice.MaxHP {
			t.Errorf("hp after later heals = %d, want %d", alice.HP, alice.MaxHP)
		}
	})
	t.Run("at max", func(t *testing.T) {
		e := newTestEngine(2)
		sink := NewSink(8)
		e.Subscribe("ch_aaa", sink)
		defer func() {
			e.Unsubscribe(sink)
			sink.Close()
		}()
		alice := e.st.Characters["ch_aaa"]
		alice.HP = alice.MaxHP
		stepN(t, e, 250) // two heal attempts at full HP
		if alice.HP != alice.MaxHP {
			t.Errorf("hp = %d, want %d (no overshoot)", alice.HP, alice.MaxHP)
		}
		// A clamped-at-max attempt changes nothing: no wake, no item.
		if n := len(sink.C()); n != 0 {
			t.Errorf("sink items at full hp = %d, want 0 (nothing changed)", n)
		}
	})
}

// (d) ineligibility: an engaged player never heals — combat start
// stops regen instantly, before any damage lands — and eligibility
// resumes once the fight is over against the original clock.
func TestRegenEngagedNeverHeals(t *testing.T) {
	e := newTestEngine(21)
	alice := e.st.Characters["ch_aaa"]
	vic := e.st.Characters["ch_vic"]

	stepN(t, e, 100) // ticks 7..106: clock {7,7}, window not open
	if alice.HP != 25 {
		t.Fatalf("hp before the window = %d, want 25", alice.HP)
	}
	// Open the engagement with the first round 10 ticks out: no
	// damage has landed, yet regen must already be off.
	if evs := e.startCombat("ch_aaa", "ch_vic"); len(evs) == 0 {
		t.Fatal("startCombat opened nothing")
	}
	stepN(t, e, 5) // ticks 107..111: window open, but engaged
	if alice.HP != 25 || vic.HP != 5 {
		t.Errorf("engaged players healed: alice %d (want 25), vic %d (want 5)", alice.HP, vic.HP)
	}
	// Fight over: eligibility resumes against the ORIGINAL clock —
	// still inside the damage window's start, past both thresholds.
	e.combat = nil
	stepN(t, e, 1)
	if alice.HP != 28 {
		t.Errorf("hp after combat ended = %d, want 28 (window still counts from the clock)", alice.HP)
	}
}

// (d) damage dealt and taken each restart the 10 s window on BOTH
// sides of the blow: the fight's first combat.damage stamps both
// player clocks, and neither heals until 10 s after that tick.
func TestRegenDamageRestartsWindow(t *testing.T) {
	e := newTestEngine(31)
	e.st.Characters["ch_vic"].HP = 30 // survive the exchange of blows
	startFight(t, e)                  // both to spur (wild); attack opens the fight

	// Drive rounds until the first combat.damage; the tick the
	// phases saw is the tick the stamps carry.
	damageTick := uint64(0)
	for i := 0; i < 500 && damageTick == 0; i++ {
		tick := e.st.Tick
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
		if countTypes(e.log, event.TypeCombatDamage) > 0 {
			damageTick = tick
		}
	}
	if damageTick == 0 {
		t.Fatal("fight produced no combat.damage")
	}
	if st, ok := e.regen["ch_aaa"]; !ok || st.lastDamage != damageTick {
		t.Errorf("attacker clock = %+v (ok=%v), want lastDamage %d", st, ok, damageTick)
	}
	if st, ok := e.regen["ch_vic"]; !ok || st.lastDamage != damageTick {
		t.Errorf("victim clock = %+v (ok=%v), want lastDamage %d", st, ok, damageTick)
	}

	// Conclude the engagement: the damage window alone must hold
	// both players for the full 10 s from the blow.
	e.combat = nil
	alice, vic := e.st.Characters["ch_aaa"], e.st.Characters["ch_vic"]
	hpA, hpV := alice.HP, vic.HP
	for e.st.Tick < damageTick+regenOutTicks {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
		if alice.HP != hpA || vic.HP != hpV {
			t.Fatalf("heal before the window closed (tick %d): alice %d→%d, vic %d→%d",
				e.st.Tick, hpA, alice.HP, hpV, vic.HP)
		}
	}
	// The tick that closes the window heals both once (spur: 5%).
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	wantA := min(int(hpA)+regenHeal(int(alice.MaxHP), 5), int(alice.MaxHP))
	wantV := min(int(hpV)+regenHeal(int(vic.MaxHP), 5), int(vic.MaxHP))
	if alice.HP != wantA {
		t.Errorf("attacker hp = %d, want %d (heal exactly at damageTick+100)", alice.HP, wantA)
	}
	if vic.HP != wantV {
		t.Errorf("victim hp = %d, want %d (heal exactly at damageTick+100)", vic.HP, wantV)
	}
}

// (d/f) a chart's blow stamps the PLAYER who took it — and the chart
// itself never gets a regen clock (players only, spec 7).
func TestRegenDamageSkipsNPCClocks(t *testing.T) {
	e := newTestEngine(33)
	tramp := e.st.Characters["npc-tramp"]
	alice := e.st.Characters["ch_aaa"]
	tramp.Room, alice.Room = "spur", "spur"
	alice.HP = alice.MaxHP

	if evs := e.startCombat("npc-tramp", "ch_aaa"); len(evs) == 0 {
		t.Fatal("startCombat opened nothing")
	}
	damageTick := uint64(0)
	for i := 0; i < 500 && damageTick == 0; i++ {
		tick := e.st.Tick
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
		if countTypes(e.log, event.TypeCombatDamage) > 0 {
			damageTick = tick
		}
	}
	if damageTick == 0 {
		t.Fatal("fight produced no combat.damage")
	}
	if st, ok := e.regen["ch_aaa"]; !ok || st.lastDamage != damageTick {
		t.Errorf("player clock = %+v (ok=%v), want lastDamage %d (taken damage stamps)", st, ok, damageTick)
	}
	if _, ok := e.regen["npc-tramp"]; ok {
		t.Error("chart has a regen clock — players only")
	}

	// End the fight; the chart's HP stays put forever after (no regen,
	// respawn is its only restore path).
	e.combat = nil
	wounded := tramp.HP
	stepN(t, e, 300)
	if tramp.HP != wounded {
		t.Errorf("chart hp = %d, want %d (charts never regen)", tramp.HP, wounded)
	}
}

// (e) the cadence: exactly one heal every 50 ticks — never one per
// tick, never skipped.
func TestRegenCadenceFiveSecondNotPerTick(t *testing.T) {
	e := newTestEngine(41)
	alice := e.st.Characters["ch_aaa"]
	alice.Room = "spur" // wild 5%
	alice.HP = 10
	alice.MaxHP = 100 // +5 per heal, room to observe several

	stepN(t, e, 101) // first heal on tick 107
	if alice.HP != 15 {
		t.Fatalf("hp after first heal = %d, want 15", alice.HP)
	}
	stepN(t, e, 49) // ticks 108..156: inside the cadence
	if alice.HP != 15 {
		t.Errorf("hp mid-cadence = %d, want 15 (heal is not per-tick)", alice.HP)
	}
	stepN(t, e, 1) // tick 157 = 107 + 50
	if alice.HP != 20 {
		t.Errorf("hp after cadence tick = %d, want 20 (one heal every 50 ticks)", alice.HP)
	}
	stepN(t, e, 50) // tick 207
	if alice.HP != 25 {
		t.Errorf("hp after next cadence = %d, want 25", alice.HP)
	}
}

// (f) dead players are excluded (no clock, no heal — the respawn
// path restores HP separately) and charts are never regened.
func TestRegenExcludesDeadAndNPCs(t *testing.T) {
	e := newTestEngine(51)
	alice := e.st.Characters["ch_aaa"]
	tramp := e.st.Characters["npc-tramp"]

	alice.Dead = true
	alice.RespawnAt = e.st.Tick + 1_000_000 // keep dead for the whole run
	alice.HP = 5
	tramp.HP = 5 // wounded chart: respawn, not regen

	stepN(t, e, 150) // ticks 7..156 — past both windows
	if alice.HP != 5 {
		t.Errorf("dead player hp = %d, want 5 (excluded)", alice.HP)
	}
	if tramp.HP != 5 {
		t.Errorf("chart hp = %d, want 5 (charts never regen)", tramp.HP)
	}
	if _, ok := e.regen["ch_aaa"]; ok {
		t.Error("dead player got a regen clock")
	}
	if _, ok := e.regen["npc-tramp"]; ok {
		t.Error("chart got a regen clock")
	}
}

// (g) healing items are unchanged and interact cleanly: a cookie
// mid-regen adds on top, both clamp at max, the refusal at full
// health still holds, and the item.used path still emits.
func TestRegenCookieStillWorksAndClamps(t *testing.T) {
	e := newTestEngine(71)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"] // exchange (safe), HP 25/30
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "cookie", Name: "a cookie", Description: "d", Value: 2,
		Behaviour: "consumable", Effect: "hp", Amount: 10,
	})
	e.st.Items = append(e.st.Items, store.Item{
		ID: "i_cookie", Itemtype: "cookie", Holder: "ch_aaa", Qty: 3,
	})

	stepN(t, e, 101) // regen heal: 25 → 28, silent state-wake
	if alice.HP != 28 {
		t.Fatalf("hp after regen = %d, want 28", alice.HP)
	}
	if it := <-sink.C(); !it.StateOnly || it.Event != nil {
		t.Fatalf("item after heal = %+v, want the silent state-wake", it)
	}

	// The cookie adds on top: 28 + 10 clamps to 30, one unit spent.
	runLine(t, e, sink, "use cookie")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemUsed || ev.Data["effect"] != "hp" || ev.Data["amount"] != 10 {
		t.Errorf("event = %+v, want item.used {hp 10}", ev)
	}
	if alice.HP != 30 {
		t.Errorf("hp after cookie = %d, want 30 (28 + 10 clamped)", alice.HP)
	}
	if it := e.itemByID("i_cookie"); it == nil || it.Qty != 2 {
		t.Errorf("stack = %+v, want qty 2 (one unit consumed)", it)
	}

	// Further regen attempts clamp at max: never above, and nothing
	// changes, so no further wake arrives.
	stepN(t, e, 60)
	if alice.HP != 30 {
		t.Errorf("hp after later heals = %d, want 30 (never above max)", alice.HP)
	}
	if n := len(sink.C()); n != 0 {
		t.Errorf("sink items after clamped heals = %d, want 0", n)
	}

	// Full health: the existing refusal still fires, item kept.
	runLine(t, e, sink, "use cookie")
	if it := <-sink.C(); it.Refusal != refusalFullHealth || it.Event != nil {
		t.Errorf("full use = %+v, want %q", it, refusalFullHealth)
	}
	if it := e.itemByID("i_cookie"); it == nil || it.Qty != 2 {
		t.Errorf("refused stack = %+v, want qty 2 kept", it)
	}
}

// (i) engine half of the HUD path: a heal commits a snapshot with
// the new HP, emits NO event (the type count stays 30), and delivers
// exactly one silent state-wake — nothing before the heal, nothing
// after it.
func TestRegenHealWakesStateWithoutEvent(t *testing.T) {
	e := newTestEngine(81)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	seq := e.log.NextSeq()

	stepN(t, e, 100) // before the window: no items at all
	if n := len(sink.C()); n != 0 {
		t.Fatalf("sink items before the heal = %d, want 0", n)
	}

	stepN(t, e, 1) // the heal tick
	it := <-sink.C()
	if !it.StateOnly || it.Event != nil || it.Refusal != "" || len(it.Lines) != 0 {
		t.Fatalf("item = %+v, want the silent state-wake (StateOnly only)", it)
	}
	if n := len(sink.C()); n != 0 {
		t.Errorf("extra items after the wake = %d, want exactly 1", n)
	}
	// The published snapshot carries the healed HP — what the
	// transport's §6.2 state recheck reads.
	if got := e.Published().Characters["ch_aaa"].HP; got != 28 {
		t.Errorf("published hp = %d, want 28", got)
	}
	// No event: the heal appended nothing to the log.
	if got := e.log.NextSeq(); got != seq {
		t.Errorf("next_seq = %d, want %d (regen emits no event)", got, seq)
	}
}
