package engine

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// combatEngine is a plain engine with the shipped handlers: alice
// (player, damage 4) vs victim (5 HP). The exchange is safe, so the
// fight is staged in the wild spur room.
func combatEngine(seed uint64) *Engine {
	return newTestEngine(seed)
}

// startFight queues an attack from the spur and steps once: the
// engagement opens at the current tick with its first round due 10
// ticks later.
func startFight(t *testing.T, e *Engine) *Sink {
	t.Helper()
	// Out of the safe exchange: §3.2 refuses attack there.
	e.st.Characters["ch_aaa"].Room = "spur"
	e.st.Characters["ch_vic"].Room = "spur"
	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	e.SubmitLine(sink, "attack victim")
	if err := e.Step(); err != nil {
		t.Fatalf("attack Step: %v", err)
	}
	if len(e.combat) != 1 {
		t.Fatalf("engagements = %d, want 1", len(e.combat))
	}
	return sink
}

func TestCombatRoundOnExactTick(t *testing.T) {
	e := combatEngine(11)
	e.st.Characters["ch_vic"].HP = 30 // survive the first round
	sink := startFight(t, e)
	// Engagement opened during the drain at Tick T; first round at
	// T+CombatRoundTicks exactly — not before.
	for i := 0; i < int(CombatRoundTicks)-1; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
	if n := countTypes(e.log, event.TypeCombatDamage, event.TypeCombatMiss); n != 0 {
		t.Fatalf("round fired early: %d strike events before the deadline", n)
	}
	if err := e.Step(); err != nil {
		t.Fatalf("deadline Step: %v", err)
	}
	if n := countTypes(e.log, event.TypeCombatDamage, event.TypeCombatMiss); n != 2 {
		t.Fatalf("strikes on the deadline tick = %d, want exactly 2 (one round)", n)
	}

	// Starter first: the first strike of the round belongs to the
	// attacker, the second to the defender.
	strikes := strikeActors(e.log)
	if len(strikes) < 2 {
		t.Fatalf("want two strikes in round 1, got %d", len(strikes))
	}
	if strikes[0] != "ch_aaa" || strikes[1] != "ch_vic" {
		t.Errorf("strike order = %v, want [ch_aaa ch_vic] (starter first)", strikes)
	}

	// A second round lands exactly CombatRoundTicks later.
	before := countTypes(e.log, event.TypeCombatDamage, event.TypeCombatMiss)
	for i := 0; i < int(CombatRoundTicks)-1; i++ {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if got := countTypes(e.log, event.TypeCombatDamage, event.TypeCombatMiss); got != before {
		t.Errorf("second round fired early: %d strikes before deadline", got-before)
	}
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if got := countTypes(e.log, event.TypeCombatDamage, event.TypeCombatMiss); got != before+2 {
		t.Errorf("second round strikes = %d, want 2 more", got-before)
	}
	_ = sink
}

func TestKillEndsFightAndSetsRespawn(t *testing.T) {
	e := combatEngine(12)
	e.st.Characters["ch_vic"].HP = 1 // one hit kills
	startTick := e.st.Tick
	startFight(t, e)

	// Drive rounds until the victim dies.
	for i := 0; i < int(CombatRoundTicks)+2 && len(e.combat) > 0; i++ {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.combat) != 0 {
		t.Fatal("engagement not removed after death")
	}
	vic := e.st.Characters["ch_vic"]
	if !vic.Dead || vic.HP != 0 {
		t.Fatalf("victim = %+v, want dead at 0 HP", vic)
	}
	// ch_vic is a player (no chartype): death lands on the first
	// round (start + 10); player respawn 100 ticks later (§4.9.1).
	want := uint64(startTick) + CombatRoundTicks + PlayerRespawnTicks
	if vic.RespawnAt != want {
		t.Errorf("respawn_at = %d, want %d (first round tick + 100)", vic.RespawnAt, want)
	}
	// combat.ended (died) then character.died (§5.6 order).
	types := typeList(e.log)
	var ended, died int
	for i, ty := range types {
		if ty == event.TypeCombatEnded {
			ended = i
		}
		if ty == event.TypeCharacterDied {
			died = i
		}
	}
	if ended == 0 || died <= ended {
		t.Errorf("event order = %v, want combat.ended before character.died", types)
	}
}

func TestRespawnOnExactTick(t *testing.T) {
	e := combatEngine(13)

	// A dead player, due 100 ticks from now, was in the cut.
	alice := e.st.Characters["ch_aaa"]
	alice.Dead = true
	alice.HP = 0
	alice.RespawnAt = e.st.Tick + PlayerRespawnTicks
	alice.Room = "cut"

	// A dead chart, due 600 ticks from now, respawns in its home room.
	tramp := e.st.Characters["npc-tramp"]
	tramp.Dead = true
	tramp.HP = 0
	tramp.RespawnAt = e.st.Tick + RespawnTicks
	tramp.Room = "exchange"

	// Player deadline: still dead after PlayerRespawnTicks steps
	// (respawnTick sees Tick at the start of each step; RespawnAt is
	// start+100, so the first eligible step is the one after Tick
	// reaches RespawnAt). The chart must still be dead throughout.
	for i := 0; i < int(PlayerRespawnTicks); i++ {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if !e.st.Characters["ch_aaa"].Dead {
		t.Fatal("player respawned before the 100-tick deadline")
	}
	if !e.st.Characters["npc-tramp"].Dead {
		t.Fatal("chart respawned before the 600-tick deadline")
	}
	if n := countTypes(e.log, event.TypeCharacterRespawned); n != 0 {
		t.Fatalf("respawn events before deadline: %d", n)
	}

	// The next step's phase sees Tick == player RespawnAt: alice returns.
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	alice = e.st.Characters["ch_aaa"]
	if alice.Dead || alice.HP != alice.MaxHP || alice.Room != "exchange" {
		t.Errorf("player after respawn = %+v, want alive at full HP in the exchange", alice)
	}
	if alice.Level != 2 || alice.XP != 25 || alice.Marks != 7 {
		t.Errorf("respawn must keep level/XP/marks: %+v", alice)
	}
	if !e.st.Characters["npc-tramp"].Dead {
		t.Fatal("chart must still be dead at the player deadline")
	}
	if n := countTypes(e.log, event.TypeCharacterRespawned); n != 1 {
		t.Fatalf("respawn events after player deadline = %d, want 1", n)
	}

	// Chart deadline: still dead until its own 600-tick mark.
	// After the player's return step, Tick = start+PlayerRespawnTicks+1;
	// RespawnTicks-PlayerRespawnTicks further steps put the chart's
	// RespawnAt on the next respawnTick (the last of those steps).
	for i := 0; i < int(RespawnTicks-PlayerRespawnTicks); i++ {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	tramp = e.st.Characters["npc-tramp"]
	if tramp.Dead || tramp.HP != tramp.MaxHP || tramp.Room != "spur" {
		t.Errorf("chart after respawn = %+v, want alive in its home room spur", tramp)
	}
	if n := countTypes(e.log, event.TypeCharacterRespawned); n != 2 {
		t.Errorf("respawn events = %d, want 2", n)
	}
}

// Mob-deadline regression (task 084): a chart kill still sets
// RespawnAt = deathTick + RespawnTicks (600 = content respawn:60 ×
// 10 Hz). Player path is 100 ticks — this pins the chart path so a
// shared-constant slip cannot silently shorten mob timers.
func TestChartKillKeeps600TickDeadline(t *testing.T) {
	e := killEngine(t, 1, "road-tramp", "road-tramp", "spur")

	// Content authority: chartypes.json respawn:60 for road-tramp.
	var chartRespawn int
	for i := range e.world.Chartypes {
		if e.world.Chartypes[i].ID == "road-tramp" {
			chartRespawn = e.world.Chartypes[i].Respawn
		}
	}
	if chartRespawn != 60 {
		t.Fatalf("content road-tramp respawn = %d, want 60", chartRespawn)
	}
	// 60 s × 10 Hz == RespawnTicks — content-derived equality.
	if uint64(chartRespawn)*10 != RespawnTicks {
		t.Errorf("content %ds × 10 = %d, want RespawnTicks %d",
			chartRespawn, chartRespawn*10, RespawnTicks)
	}

	driveKill(t, e)
	vic := e.st.Characters["npc-vic"]
	if !vic.Dead {
		t.Fatal("chart victim never died")
	}
	// fightRound stamps RespawnAt = Tick + RespawnTicks during the
	// death Step; Step then increments Tick. driveKill exits on that
	// death Step, so RespawnAt == (st.Tick-1) + RespawnTicks.
	want := e.st.Tick - 1 + RespawnTicks
	if vic.RespawnAt != want {
		t.Errorf("chart RespawnAt = %d, want %d (death tick %d + 600)",
			vic.RespawnAt, want, e.st.Tick-1)
	}
	if vic.RespawnAt <= e.st.Tick {
		t.Errorf("chart RespawnAt = %d must still be in the future (tick %d)",
			vic.RespawnAt, e.st.Tick)
	}
	// Player path stays distinct (§4.9.1 owner answer).
	if PlayerRespawnTicks != 100 {
		t.Errorf("PlayerRespawnTicks = %d, want 100", PlayerRespawnTicks)
	}
}

func TestSameSeedSameSequence(t *testing.T) {
	run := func(seed uint64) []event.Event {
		e := combatEngine(seed)
		e.st.Characters["ch_vic"].HP = 30 // long fight, many rolls
		sink := startFight(t, e)
		for i := 0; i < int(CombatRoundTicks)*6; i++ {
			if err := e.Step(); err != nil {
				t.Fatal(err)
			}
		}
		_ = sink
		return withoutTimes(e.log.Events())
	}
	a := run(42)
	b := run(42)
	if len(a) == 0 {
		t.Fatal("fight produced no events")
	}
	if len(a) != len(b) {
		t.Fatalf("event counts differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Seq != b[i].Seq || a[i].Type != b[i].Type || !sameData(a[i].Data, b[i].Data) {
			t.Fatalf("event %d differs:\n%+v\n%+v", i, a[i], b[i])
		}
	}
}

func TestHitThreeInFour(t *testing.T) {
	e := newTestEngine(99)
	const draws = 4000
	misses := 0
	for i := 0; i < draws; i++ {
		if !e.strikeHits() {
			misses++
		}
	}
	// P(miss)=1/4: 1000 expected; ±100 is a wide, stable band for a
	// fixed seed (deterministic — this is not a flake risk).
	if misses < 900 || misses > 1100 {
		t.Errorf("misses = %d/%d, want about 1000 (3-in-4 hits)", misses, draws)
	}

	// Damage: charts use their content damage; players 4 + (level-1).
	if d := e.damageOf(e.st.Characters["npc-tramp"]); d != 2 {
		t.Errorf("road-tramp damage = %d, want 2 (content §1.7)", d)
	}
	if d := e.damageOf(e.st.Characters["ch_vic"]); d != 4 {
		t.Errorf("level-1 player damage = %d, want 4 (§1.7)", d)
	}
	if d := e.damageOf(e.st.Characters["ch_aaa"]); d != 5 {
		t.Errorf("level-2 player damage = %d, want 5 (§1.7 levelling)", d)
	}
}

func TestShutdownFinalSaveAndClose(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	if err := persist.Load(testWorld()); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	e := New(testState(), testWorld(), event.New(), persist, 7)
	e.tickEvery = time.Millisecond
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)

	go e.Run()
	// Wait for Run to mark itself started.
	deadline := time.Now().Add(2 * time.Second)
	for !e.started.Load() {
		if time.Now().After(deadline) {
			t.Fatal("Run never started")
		}
		time.Sleep(time.Millisecond)
	}

	if err := e.Shutdown(2 * time.Second); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	// Final save landed (the fresh store was dirty).
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Errorf("final save missing: %v", err)
	}
	// Sinks closed — the one signal the transports watch.
	select {
	case <-sink.Closed():
	default:
		t.Error("Shutdown must close sinks")
	}
	// Acceptance stopped.
	if _, _, ok := e.Connect("ch_aaa"); ok {
		t.Error("Connect after Shutdown must refuse")
	}
	e.SubmitLine(sink, "say hi") // dropped, must not panic
	// The loop exited.
	select {
	case <-e.loopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit after Shutdown")
	}
}

func TestShutdownHardTimer(t *testing.T) {
	e := newTestEngine(8)
	e.tickEvery = time.Millisecond
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	e.stepHook = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	go e.Run()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Step never entered the hook")
	}

	// The tick is stuck: Shutdown must give up at the hard timer,
	// still close the sinks, and never touch state from this
	// goroutine (no final save on the timeout path).
	sink := NewSink(2)
	e.Subscribe("ch_aaa", sink)
	start := time.Now()
	err := e.Shutdown(50 * time.Millisecond)
	if !errors.Is(err, ErrShutdownTimeout) {
		t.Fatalf("Shutdown error = %v, want ErrShutdownTimeout", err)
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("Shutdown returned after %v, want ~50ms hard bound", elapsed)
	}
	select {
	case <-sink.Closed():
	default:
		t.Error("hard-timeout Shutdown must still close sinks")
	}

	// Release the tick: Run exits cleanly.
	close(release)
	select {
	case <-e.loopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit after the hook released")
	}
}

// TestRunConcurrentAccess exercises the loop under -race: submits,
// connects and snapshot reads while Step runs, then shutdown.
func TestRunConcurrentAccess(t *testing.T) {
	e := combatEngine(21)
	e.tickEvery = time.Millisecond
	go e.Run()

	sink := NewSink(64)
	e.Subscribe("ch_aaa", sink)
	defer sink.Close()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(3)
	go func() { // submitter
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				e.SubmitLine(sink, "say ping")
			}
		}
	}()
	go func() { // reader of published snapshots
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if s := e.Publisher().Published(); s != nil {
					_ = s.Tick
				}
				_, _, _ = e.Connect("ch_aaa")
				e.Disconnect("ch_aaa")
			}
		}
	}()
	go func() { // sink drainer
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			case <-sink.Closed():
				return
			case <-sink.C():
			}
		}
	}()

	time.Sleep(150 * time.Millisecond)
	close(stop)
	wg.Wait()
	if err := e.Shutdown(2 * time.Second); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

// --- helpers ---------------------------------------------------------------

func countTypes(l *event.Log, types ...string) int {
	want := map[string]bool{}
	for _, ty := range types {
		want[ty] = true
	}
	n := 0
	for _, ev := range l.Events() {
		if want[ev.Type] {
			n++
		}
	}
	return n
}

func strikeActors(l *event.Log) []string {
	var out []string
	for _, ev := range l.Events() {
		if ev.Type == event.TypeCombatDamage || ev.Type == event.TypeCombatMiss {
			out = append(out, ev.Actor.ID)
		}
	}
	return out
}

func typeList(l *event.Log) []string {
	var out []string
	for _, ev := range l.Events() {
		out = append(out, ev.Type)
	}
	return out
}

// withoutTimes strips At (stamped at append time) so two runs with the
// same seed can be compared event for event.
func withoutTimes(evs []event.Event) []event.Event {
	out := make([]event.Event, len(evs))
	copy(out, evs)
	for i := range out {
		out[i].At = time.Time{}
	}
	return out
}

func sameData(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || av != bv {
			return false
		}
	}
	return true
}
