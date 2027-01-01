package engine

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// killState is the §4.14 fixture: alice alone, level 1, 0 XP, full
// health — tests set XP/Level/HP per scenario and place the victim.
func killState() *store.State {
	return &store.State{
		Version:  store.Version,
		Accounts: map[string]*store.Account{},
		Characters: map[string]*store.Character{
			"ch_aaa": {ID: "ch_aaa", Name: "alice", Room: "spur", HP: 30, MaxHP: 30, Level: 1},
		},
		Items:   []store.Item{},
		Notices: []store.Notice{},
	}
}

// killEngine builds an engine over the SHIPPED content — §1.7's
// numbers are the contract (road-tramp 6 XP, toll-taker 14 XP +
// brass-token drop) — with alice and a 1-HP chart victim sharing
// `room` (a wild room, so attack is legal). The victim's display
// name is the bare slug: the seeded chart of the same chartype is
// named "a …", which no bare-slug prefix can match, so the attack
// resolves unambiguously. Seed 1 lands the very first strike (the
// PCG's first draw), so the victim never retaliates and the exact
// HP arithmetic in the level tests stays clean.
func killEngine(t *testing.T, seed uint64, victimName, slug, room string) *Engine {
	t.Helper()
	world := shippedWorld(t)
	st := killState()
	st.Characters["ch_aaa"].Room = room
	st.Characters["npc-vic"] = &store.Character{
		ID: "npc-vic", Name: victimName, Chartype: slug, Room: room,
		HP: 1, MaxHP: 16, Level: 1,
	}
	return New(st, world, event.New(), nil, seed)
}

// driveKill opens alice's attack on the victim and steps until the
// victim is dead (bounded — a landed strike kills the 1-HP victim).
func driveKill(t *testing.T, e *Engine) {
	t.Helper()
	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	vic := e.st.Characters["npc-vic"]
	e.SubmitLine(sink, "attack "+vic.Name)
	if err := e.Step(); err != nil {
		t.Fatalf("attack Step: %v", err)
	}
	if len(e.combat) != 1 {
		t.Fatalf("engagements = %d, want 1", len(e.combat))
	}
	for i := 0; i < 500 && len(e.combat) > 0; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
	if !e.st.Characters["npc-vic"].Dead {
		t.Fatal("victim never died — the seed's first strikes missed too long")
	}
}

// eventsOf returns the log's events of one type, in log order.
func eventsOf(l *event.Log, ty string) []event.Event {
	var out []event.Event
	for _, ev := range l.Events() {
		if ev.Type == ty {
			out = append(out, ev)
		}
	}
	return out
}

// logIndex is the first index of type ty in the log (-1 if absent).
func logIndex(l *event.Log, ty string) int {
	for i, ev := range l.Events() {
		if ev.Type == ty {
			return i
		}
	}
	return -1
}

// TestKillRoadTrampGrants6XP pins §4.14.1 on a chart kill: the
// killer gains the chartype's XP (§1.7: 6), xp_gained carries
// amount/total with no actor, nothing levels at 6 XP, the
// road-tramp drops nothing, and the reward follows character.died in
// the same commit (contiguous seq).
func TestKillRoadTrampGrants6XP(t *testing.T) {
	e := killEngine(t, 1, "road-tramp", "road-tramp", "spur")
	alice := e.st.Characters["ch_aaa"]
	driveKill(t, e)

	if alice.XP != 6 || alice.Level != 1 {
		t.Errorf("alice XP/level = %d/%d, want 6/1 (§1.7 road-tramp)", alice.XP, alice.Level)
	}
	gains := eventsOf(e.log, event.TypeCharacterXPGained)
	if len(gains) != 1 {
		t.Fatalf("xp_gained events = %d, want 1", len(gains))
	}
	g := gains[0]
	if g.Actor.ID != "" {
		t.Errorf("xp_gained actor = %+v, want none (§4.14.1)", g.Actor)
	}
	if g.Subject.ID != "ch_aaa" || g.Room != "spur" {
		t.Errorf("xp_gained subject/room = %+v/%q, want alice/spur", g.Subject, g.Room)
	}
	if g.Data["amount"] != 6 || g.Data["total"] != 6 {
		t.Errorf("xp_gained data = %v, want amount 6, total 6", g.Data)
	}
	if n := len(eventsOf(e.log, event.TypeCharacterLevelUp)); n != 0 {
		t.Errorf("level_up events = %d, want 0 (6 < 20)", n)
	}
	// The road-tramp drops nothing: the three seeded records stand —
	// M5's corner label, M6's Power Closet toolbox and the cookie
	// inside it (M6 Item 0's first container contents).
	if n := len(e.st.Items); n != 3 {
		t.Errorf("items = %d, want 3 (the seeded corner label, toolbox and cookie; the road-tramp's drops list is empty)", n)
	} else if it := e.st.Items[0]; it.Itemtype != "prefix" || it.Room != "lost-property-corner" || it.Holder != "" {
		t.Errorf("item = %+v, want the seeded prefix on Lost Property Corner's ground", it)
	}

	// §4.14 order: combat.ended → character.died → xp_gained, the
	// rewards contiguous with the death in this tick's commit.
	ended, died := logIndex(e.log, event.TypeCombatEnded), logIndex(e.log, event.TypeCharacterDied)
	xp := logIndex(e.log, event.TypeCharacterXPGained)
	if !(ended < died && died < xp) {
		t.Errorf("order = ended:%d died:%d xp:%d, want ended < died < xp", ended, died, xp)
	}
	if g.Seq != e.log.Events()[died].Seq+1 {
		t.Errorf("xp_gained seq = %d, want %d (same commit as the death)",
			g.Seq, e.log.Events()[died].Seq+1)
	}
}

// TestKillTollTakerDropsBrassToken pins §4.14.2: 14 XP, one item
// instance on the cut's ground (it_<16 hex>), item.dropped with the
// victim chart as actor and the instance as subject — after xp_gained.
func TestKillTollTakerDropsBrassToken(t *testing.T) {
	e := killEngine(t, 1, "toll-taker", "toll-taker", "cut")
	alice := e.st.Characters["ch_aaa"]
	driveKill(t, e)

	if alice.XP != 14 {
		t.Errorf("alice XP = %d, want 14 (§1.7 toll-taker)", alice.XP)
	}
	// Four records: the three M5/M6 seeds (corner label, toolbox,
	// cookie) + the brass-token drop. Find the drop by itemtype — the
	// seed appends first, so index 0 is the label.
	if len(e.st.Items) != 4 {
		t.Fatalf("items = %d, want 4 (three seeded records + brass-token)", len(e.st.Items))
	}
	var it *store.Item
	for i := range e.st.Items {
		if e.st.Items[i].Itemtype == "brass-token" {
			it = &e.st.Items[i]
		}
	}
	if it == nil {
		t.Fatalf("items = %+v, want the brass-token drop", e.st.Items)
	}
	if it.Room != "cut" || it.Holder != "" {
		t.Errorf("item = %+v, want brass-token on the cut's ground, unheld", *it)
	}
	// id shape: it_<16 hex> (§4.14.2, the item twin of ch_/n_).
	if !strings.HasPrefix(it.ID, "it_") || len(it.ID) != len("it_")+16 {
		t.Errorf("item id = %q, want it_<16 hex>", it.ID)
	}
	for _, r := range strings.TrimPrefix(it.ID, "it_") {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Errorf("item id %q: non-hex digit %q", it.ID, r)
		}
	}

	drops := eventsOf(e.log, event.TypeItemDropped)
	if len(drops) != 1 {
		t.Fatalf("item.dropped events = %d, want 1", len(drops))
	}
	d := drops[0]
	if d.Actor.ID != "npc-vic" || d.Actor.Name != "toll-taker" || d.Subject.ID != it.ID || d.Room != "cut" {
		t.Errorf("item.dropped actor/subject/room = %+v/%+v/%q, want npc-vic/toll-taker/<item>/cut",
			d.Actor, d.Subject, d.Room)
	}
	if d.Data["itemtype"] != "brass-token" {
		t.Errorf("item.dropped data = %v, want itemtype brass-token", d.Data)
	}

	// Order: died → xp_gained → item.dropped, one commit.
	died := logIndex(e.log, event.TypeCharacterDied)
	xp := logIndex(e.log, event.TypeCharacterXPGained)
	drop := logIndex(e.log, event.TypeItemDropped)
	if !(died < xp && xp < drop) {
		t.Errorf("order = died:%d xp:%d drop:%d, want died < xp < drop", died, xp, drop)
	}
	if d.Seq != e.log.Events()[xp].Seq+1 {
		t.Errorf("item.dropped seq = %d, want %d (contiguous with xp_gained)",
			d.Seq, e.log.Events()[xp].Seq+1)
	}
}

// TestLevelTwoAt20XP pins the §1.7 threshold: 14 XP + a road-tramp
// kill = 20 → level 2, +5 MaxHP/HP, and the +1 damage that follows
// from the level alone.
func TestLevelTwoAt20XP(t *testing.T) {
	e := killEngine(t, 1, "road-tramp", "road-tramp", "spur")
	alice := e.st.Characters["ch_aaa"]
	alice.XP = 14 // one road-tramp away from 20
	driveKill(t, e)

	if alice.XP != 20 || alice.Level != 2 {
		t.Errorf("XP/level = %d/%d, want 20/2", alice.XP, alice.Level)
	}
	if alice.MaxHP != 35 || alice.HP != 35 {
		t.Errorf("HP = %d/%d, want 35/35 (+5/+5)", alice.HP, alice.MaxHP)
	}
	if d := e.damageOf(alice); d != 5 {
		t.Errorf("damage at level 2 = %d, want 5 (§1.7: 4 + level−1)", d)
	}

	lv := eventsOf(e.log, event.TypeCharacterLevelUp)
	if len(lv) != 1 {
		t.Fatalf("level_up events = %d, want 1", len(lv))
	}
	if lv[0].Subject.ID != "ch_aaa" || lv[0].Data["level"] != 2 || lv[0].Room != "spur" {
		t.Errorf("level_up = %+v, want alice reaching level 2 in spur", lv[0])
	}
	gains := eventsOf(e.log, event.TypeCharacterXPGained)
	if len(gains) != 1 || gains[0].Data["amount"] != 6 || gains[0].Data["total"] != 20 {
		t.Errorf("xp_gained = %+v, want amount 6 total 20", gains)
	}
	// Order: xp_gained then level_up, same commit.
	if !(logIndex(e.log, event.TypeCharacterXPGained) < logIndex(e.log, event.TypeCharacterLevelUp)) {
		t.Error("want xp_gained before character.level_up")
	}
}

// TestLevelThreeAt40XP pins the second threshold: 26 XP + a
// toll-taker kill = exactly 40 → level 3 (XP stays cumulative).
func TestLevelThreeAt40XP(t *testing.T) {
	e := killEngine(t, 1, "toll-taker", "toll-taker", "cut")
	alice := e.st.Characters["ch_aaa"]
	alice.XP = 26
	alice.Level = 2
	alice.MaxHP, alice.HP = 35, 35
	driveKill(t, e)

	if alice.XP != 40 || alice.Level != 3 {
		t.Errorf("XP/level = %d/%d, want 40/3", alice.XP, alice.Level)
	}
	if alice.MaxHP != 40 || alice.HP != 40 {
		t.Errorf("HP = %d/%d, want 40/40 (+5/+5)", alice.HP, alice.MaxHP)
	}
	if d := e.damageOf(alice); d != 6 {
		t.Errorf("damage at level 3 = %d, want 6 (§1.7)", d)
	}
	lv := eventsOf(e.log, event.TypeCharacterLevelUp)
	if len(lv) != 1 || lv[0].Data["level"] != 3 {
		t.Errorf("level_up = %+v, want one level 3", lv)
	}
}

// TestLevelLoopCrossesTwoThresholds pins the while (not if): a gain
// that reaches past two thresholds levels twice, and HP never
// exceeds the MaxHP the levels just raised. The starting HP sits
// above MaxHP on purpose — the only state that exercises the cap
// (§4.14.1: HP += 5, capped at MaxHP).
func TestLevelLoopCrossesTwoThresholds(t *testing.T) {
	e := killEngine(t, 1, "road-tramp", "road-tramp", "spur")
	alice := e.st.Characters["ch_aaa"]
	alice.XP = 55 // degenerate: two thresholds away from level 2
	alice.Level = 2
	alice.MaxHP, alice.HP = 30, 40 // HP above MaxHP pins the cap
	driveKill(t, e)

	if alice.XP != 61 || alice.Level != 4 {
		t.Errorf("XP/level = %d/%d, want 61/4 (two level-ups in one kill)", alice.XP, alice.Level)
	}
	if alice.MaxHP != 40 || alice.HP != 40 {
		t.Errorf("HP = %d/%d, want 40/40 (capped at the raised MaxHP)", alice.HP, alice.MaxHP)
	}
	lv := eventsOf(e.log, event.TypeCharacterLevelUp)
	if len(lv) != 2 {
		t.Fatalf("level_up events = %d, want 2", len(lv))
	}
	if lv[0].Data["level"] != 3 || lv[1].Data["level"] != 4 {
		t.Errorf("level_up levels = %v/%v, want 3 then 4", lv[0].Data["level"], lv[1].Data["level"])
	}
}

// TestKillRewardsDeterministicUnderSeed runs the same seeded kill
// twice: identical seq/type/data, event for event. The it_ ids are
// crypto/rand by design (§4.14.2) and live in the Refs, which this
// comparison excludes — everything the seed controls must match.
func TestKillRewardsDeterministicUnderSeed(t *testing.T) {
	run := func() []event.Event {
		e := killEngine(t, 1, "toll-taker", "toll-taker", "cut")
		driveKill(t, e)
		return withoutTimes(e.log.Events())
	}
	a, b := run(), run()
	if len(a) == 0 {
		t.Fatal("kill produced no events")
	}
	if len(a) != len(b) {
		t.Fatalf("event counts differ: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Seq != b[i].Seq || a[i].Type != b[i].Type || !sameData(a[i].Data, b[i].Data) {
			t.Fatalf("event %d differs:\n%+v\n%+v", i, a[i], b[i])
		}
	}
	// The reward arithmetic landed identically too.
	if x, y := a[len(a)-1], b[len(b)-1]; x.Type != event.TypeItemDropped {
		t.Fatalf("last event = %s, want item.dropped", x.Type)
	} else if !sameData(x.Data, y.Data) {
		t.Fatalf("drop data differs: %v vs %v", x.Data, y.Data)
	}
}

// TestPlayerVictimGrantsNoXPOrDrops pins the §4.14 player-victim
// rule: 0 XP (the event still fires, amount 0) and no drops.
func TestPlayerVictimGrantsNoXPOrDrops(t *testing.T) {
	world := shippedWorld(t)
	st := killState()
	st.Characters["ch_aaa"].Room = "spur"
	st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "spur",
		HP: 1, MaxHP: 30, Level: 1, // a player: no chartype
	}
	e := New(st, world, event.New(), nil, 1)

	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	e.SubmitLine(sink, "attack bob")
	if err := e.Step(); err != nil {
		t.Fatalf("attack Step: %v", err)
	}
	for i := 0; i < 500 && len(e.combat) > 0; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
	if !e.st.Characters["ch_bob"].Dead {
		t.Fatal("victim never died")
	}

	alice := e.st.Characters["ch_aaa"]
	if alice.XP != 0 || alice.Level != 1 {
		t.Errorf("alice XP/level = %d/%d, want 0/1 (player victim)", alice.XP, alice.Level)
	}
	gains := eventsOf(e.log, event.TypeCharacterXPGained)
	if len(gains) != 1 || gains[0].Data["amount"] != 0 || gains[0].Data["total"] != 0 {
		t.Errorf("xp_gained = %+v, want one event with amount 0", gains)
	}
	if n := len(eventsOf(e.log, event.TypeCharacterLevelUp)); n != 0 {
		t.Errorf("level_up events = %d, want 0", n)
	}
	// Players drop nothing: the three seeded records stand (M5's
	// corner label + M6's toolbox and its cookie).
	if n := len(e.st.Items); n != 3 {
		t.Errorf("items = %d, want 3 (players drop nothing; the three seeded records stand)", n)
	} else if it := e.st.Items[0]; it.Itemtype != "prefix" || it.Room != "lost-property-corner" {
		t.Errorf("item = %+v, want the seeded prefix on Lost Property Corner's ground", it)
	}
}

// S1: `clear` drives the identical fight path the combat verb always
// took — same combat.started event (payload-equal, `At` aside) and
// the same engagement — and every hidden alias (attack, kill, a, k)
// resolves to that same handler.
func TestClearOpensFightAndHiddenAliasesShareHandler(t *testing.T) {
	// `clear <victim>` on a hostile fixture opens the fight.
	e := killEngine(t, 1, "road-tramp", "road-tramp", "spur")
	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	e.SubmitLine(sink, "clear road-tramp")
	if err := e.Step(); err != nil {
		t.Fatalf("clear Step: %v", err)
	}
	starts := eventsOf(e.log, event.TypeCombatStarted)
	if len(starts) != 1 || starts[0].Subject.ID != "npc-vic" {
		t.Fatalf("clear road-tramp → combat.started = %+v, want one on npc-vic", starts)
	}
	if len(e.combat) != 1 {
		t.Fatalf("engagements = %d, want 1", len(e.combat))
	}
	clearEv := starts[0]
	clearEv.At = time.Time{} // wall clock differs per engine

	// Each hidden alias on a fresh engine: the identical event and
	// engagement — the rename changed the spelling, not the path.
	for _, line := range []string{"attack road-tramp", "kill road-tramp", "a road-tramp", "k road-tramp"} {
		fresh := killEngine(t, 1, "road-tramp", "road-tramp", "spur")
		s := NewSink(32)
		fresh.Subscribe("ch_aaa", s)
		fresh.SubmitLine(s, line)
		if err := fresh.Step(); err != nil {
			t.Fatalf("%q Step: %v", line, err)
		}
		got := eventsOf(fresh.log, event.TypeCombatStarted)
		if len(got) != 1 {
			t.Errorf("%q → combat.started = %d events, want 1", line, len(got))
			continue
		}
		ev := got[0]
		ev.At = time.Time{}
		if !reflect.DeepEqual(ev, clearEv) {
			t.Errorf("%q event = %+v, want the clear-path event %+v", line, ev, clearEv)
		}
		if len(fresh.combat) != 1 {
			t.Errorf("%q → engagements = %d, want 1", line, len(fresh.combat))
		}
		fresh.Unsubscribe(s)
		s.Close()
	}
}
