package engine

import (
	"sync"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
)

func testWorld() *content.World {
	return &content.World{
		Rooms: []content.Room{
			{
				ID: "exchange", Name: "The Exchange", Kind: content.KindExchange,
				Description: "d", Flags: content.Flags{Safe: true},
				X: intPtr(0), Y: intPtr(0),
				Exits: []content.Exit{{Direction: content.North, Target: "gate", State: content.Announced}},
			},
			{
				ID: "gate", Name: "The Gate", Kind: content.KindGate,
				Description: "d", Flags: content.Flags{Safe: true},
				X: intPtr(0), Y: intPtr(1),
				Exits: []content.Exit{{Direction: content.South, Target: "exchange", State: content.Announced}},
			},
			{
				ID: "spur", Name: "The Spur", Kind: content.KindWild,
				Description: "d",
				X:           intPtr(-1), Y: intPtr(0),
				Exits: []content.Exit{{Direction: content.East, Target: "exchange", State: content.Announced}},
			},
			{
				ID: "cut", Name: "The Cut", Kind: content.KindWild,
				Description: "d",
				X:           intPtr(2), Y: intPtr(0),
				Exits: []content.Exit{{Direction: content.West, Target: "loop", State: content.Announced}},
			},
			{
				// Flee-order fixture: exits declared west-first; the
				// §3.2 N,S,E,W scan must still pick north.
				ID: "cross", Name: "The Cross", Kind: content.KindRoute,
				Description: "d",
				X:           intPtr(1), Y: intPtr(1),
				Exits: []content.Exit{
					{Direction: content.West, Target: "gate", State: content.Announced},
					{Direction: content.North, Target: "spur", State: content.Announced},
				},
			},
			{
				// Dead end: flee has nowhere to go.
				ID: "cell", Name: "The Cell", Kind: content.KindWild,
				Description: "d",
				X:           intPtr(3), Y: intPtr(0),
				Exits: []content.Exit{},
			},
		},
		Chartypes: []content.Chartype{
			{ID: "road-tramp", Name: "a road-tramp", Description: "d", HP: 10, Damage: 2, XP: 6, Room: "spur", Aggressive: false}, // 040: matches the shipped flip
		},
		Itemtypes: []content.Itemtype{
			{ID: "brass-token", Name: "a brass token", Description: "d", Value: 5},
		},
	}
}

func testState() *store.State {
	st := &store.State{
		Version: store.Version,
		Accounts: map[string]*store.Account{
			"alice": {Character: "ch_aaa"}, // §4.12.1 binding
			"ghost": {},                    // an account with no character yet
		},
		Characters: map[string]*store.Character{},
		Items:      []store.Item{},
		Notices:    []store.Notice{},
	}
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 25, MaxHP: 30, Level: 2, XP: 25, Marks: 7,
	}
	st.Characters["ch_vic"] = &store.Character{
		ID: "ch_vic", Name: "victim", Room: "exchange",
		HP: 5, MaxHP: 30, Level: 1,
	}
	st.Characters["npc-factor"] = &store.Character{
		ID: "npc-factor", Name: "the broker", Chartype: "factor", Room: "exchange",
	}
	st.Characters["npc-tramp"] = &store.Character{
		ID: "npc-tramp", Name: "a road-tramp", Chartype: "road-tramp", Room: "exchange",
		HP: 10, MaxHP: 10, Level: 1,
	}
	st.Items = []store.Item{{ID: "i_1", Itemtype: "brass-token", Room: "cut"}}
	st.Notices = []store.Notice{{ID: "n_1", Author: "ch_aaa", Text: "post at six"}}
	st.Tick = 7
	st.NextSeq = 99
	return st
}

func TestBuildSnapshotCopies(t *testing.T) {
	st := testState()
	world := testWorld()
	snap := BuildSnapshot(st, world)

	// Mutate every source afterwards: the snapshot must not move.
	st.Characters["ch_aaa"].HP = 1
	st.Characters["ch_new"] = &store.Character{ID: "ch_new", Name: "bob"}
	st.Accounts["alice"].Character = "ch_zzz"
	st.Items[0].Room = "exchange"
	st.Notices[0].Text = "changed"
	st.Tick = 999
	world.Rooms[0].Exits = append(world.Rooms[0].Exits,
		content.Exit{Direction: content.South, Target: "yard", State: content.Announced})
	world.Rooms[0].Name = "Changed"
	world.Itemtypes[0].Name = "Changed"

	if snap.Characters["ch_aaa"].HP != 25 {
		t.Errorf("char hp = %d, want 25 (copy)", snap.Characters["ch_aaa"].HP)
	}
	if _, ok := snap.Characters["ch_new"]; ok {
		t.Error("snapshot saw a later-added character")
	}
	if snap.Items[0].Room != "cut" {
		t.Errorf("item room = %q, want cut (copy)", snap.Items[0].Room)
	}
	if snap.Notices[0].Text != "post at six" {
		t.Errorf("notice text = %q (copy)", snap.Notices[0].Text)
	}
	if snap.Tick != 7 || snap.NextSeq != 99 {
		t.Errorf("tick/next_seq = %d/%d, want 7/99 (copy)", snap.Tick, snap.NextSeq)
	}
	if len(snap.Rooms["exchange"].Exits) != 1 {
		t.Errorf("exits copied = %d, want 1 (copy)", len(snap.Rooms["exchange"].Exits))
	}
	if snap.Rooms["exchange"].Name != "The Exchange" {
		t.Errorf("room name = %q (copy)", snap.Rooms["exchange"].Name)
	}
	if len(snap.Itemtypes) != 1 || snap.Itemtypes[0].Name != "a brass token" {
		t.Errorf("itemtypes = %+v, want the copied content templates", snap.Itemtypes)
	}
	// The render view resolves item names from the snapshot alone.
	view := RenderView(snap)
	if name, ok := view.ItemtypeName("brass-token"); !ok || name != "a brass token" {
		t.Errorf("ItemtypeName = %q,%v", name, ok)
	}
	if g := view.Ground("cut"); len(g) != 1 || g[0] != "a brass token" {
		t.Errorf("ground = %v, want the display name", g)
	}
	// The binding table copies too (§4.12.1) and does not move.
	if snap.Bindings["alice"] != "ch_aaa" {
		t.Errorf("binding = %q, want ch_aaa (copy)", snap.Bindings["alice"])
	}
	if snap.Bindings["ghost"] != "" {
		t.Errorf("unbound account binding = %q, want empty", snap.Bindings["ghost"])
	}
}

func TestBuildSnapshotNilInputs(t *testing.T) {
	snap := BuildSnapshot(nil, nil)
	if snap == nil {
		t.Fatal("nil inputs: want a usable empty snapshot")
	}
	if snap.Characters == nil || snap.Items == nil || snap.Notices == nil ||
		snap.Rooms == nil || snap.Bindings == nil {
		t.Error("empty snapshot must have non-nil containers")
	}
	if snap.Tick != 0 || snap.NextSeq != 0 || len(snap.Characters) != 0 {
		t.Errorf("empty snapshot = %+v", snap)
	}
}

func TestPublishHandoff(t *testing.T) {
	var pub Publisher
	if pub.Published() != nil {
		t.Fatal("zero Publisher must publish nil")
	}
	src := NewSource(&pub)

	a := BuildSnapshot(testState(), testWorld())
	pub.Publish(a)
	if pub.Published() != a {
		t.Error("Published() did not return the published snapshot")
	}
	if src.Safe("exchange") != true {
		t.Error("safe room unreadable after publish")
	}

	b := BuildSnapshot(nil, nil)
	pub.Publish(b)
	if pub.Published() != b {
		t.Error("second Publish did not hand off")
	}
	if src.Safe("exchange") {
		t.Error("empty snapshot must report unsafe")
	}
}

func TestSourceStatus(t *testing.T) {
	var pub Publisher
	src := NewSource(&pub)

	// No snapshot yet: zero status (same as a nil StateSource).
	if got := src.Status("ch_aaa"); got != (render.Status{}) {
		t.Errorf("nil snapshot status = %+v, want zero", got)
	}

	pub.Publish(BuildSnapshot(testState(), testWorld()))

	got := src.Status("ch_aaa")
	if got.Name != "alice" || got.Level != 2 || got.HP != 25 || got.MaxHP != 30 ||
		got.XP != 25 || got.Marks != 7 {
		t.Errorf("status = %+v", got)
	}
	// xp_next = level * 20 (§1.7: level 2 at 20, step repeats 20).
	if got.NextXP != 40 {
		t.Errorf("xp_next at level 2 = %d, want 40", got.NextXP)
	}
	if z := src.Status("nope"); z.Name != "" || z.HP != 0 || z.NextXP != 0 {
		t.Errorf("unknown id status = %+v, want zero", z)
	}
}

func TestXpNextThresholds(t *testing.T) {
	// §1.7: level 2 at 20 XP; the same 20 XP step repeats — the next
	// threshold from level L is L*20 (§6.2 ships level 1 / 20).
	var pub Publisher
	src := NewSource(&pub)
	st := testState()
	pub.Publish(BuildSnapshot(st, testWorld()))

	for level, want := range map[int]int{1: 20, 2: 40, 3: 60} {
		st.Characters["ch_aaa"].Level = level
		pub.Publish(BuildSnapshot(st, testWorld()))
		if got := src.Status("ch_aaa").NextXP; got != want {
			t.Errorf("level %d: xp_next = %d, want %d", level, got, want)
		}
	}
}

func TestSourceSafe(t *testing.T) {
	var pub Publisher
	src := NewSource(&pub)

	if src.Safe("exchange") {
		t.Error("nil snapshot must be unsafe")
	}
	pub.Publish(BuildSnapshot(testState(), testWorld()))

	if !src.Safe("exchange") {
		t.Error("exchange carries safe: want true")
	}
	if src.Safe("cut") {
		t.Error("cut is wild: want false")
	}
	if src.Safe("nowhere") {
		t.Error("unknown room: want false")
	}
}

func TestCharacterByAccount(t *testing.T) {
	var pub Publisher
	src := NewSource(&pub)

	// No snapshot: not found.
	if _, ok := src.CharacterByAccount("alice"); ok {
		t.Error("no snapshot: want not found")
	}
	pub.Publish(BuildSnapshot(testState(), testWorld()))

	// A bound account resolves to its character (§4.12.1).
	ch, ok := src.CharacterByAccount("alice")
	if !ok {
		t.Fatal("bound account: alice not found")
	}
	if ch.ID != "ch_aaa" || ch.Name != "alice" {
		t.Errorf("character = %+v, want ch_aaa/alice", ch)
	}

	// An account with no binding resolves to not-found — correct until
	// character creation lands (§4.12.2).
	if _, ok := src.CharacterByAccount("ghost"); ok {
		t.Error("unbound account must not resolve")
	}
	// Unknown account: not found.
	if _, ok := src.CharacterByAccount("bob"); ok {
		t.Error("unknown account: want not found")
	}
	// NPCs have no account binding (the 020 name-equality world is
	// gone: a character merely NAMED like an account never matches).
	if _, ok := src.CharacterByAccount("the broker"); ok {
		t.Error("an account name that equals an NPC's display name must not resolve")
	}

	// A dangling binding (Load refuses this at startup — defensive):
	// the character lookup misses, not-found.
	pub.Publish(&Snapshot{
		Bindings:   map[string]string{"dangling": "ch_missing"},
		Characters: map[string]store.Character{},
	})
	if _, ok := src.CharacterByAccount("dangling"); ok {
		t.Error("binding to a missing character must not resolve")
	}

	// A binding that names a guest (impossible through the APIs —
	// guests never bind) must not resolve either (§4.12.4: guests are
	// never visible via CharacterByAccount).
	pub.Publish(&Snapshot{
		Bindings: map[string]string{"ghosty": "ch_g1"},
		Characters: map[string]store.Character{
			"ch_g1": {ID: "ch_g1", Name: "guest-aaaa", Guest: true},
		},
	})
	if _, ok := src.CharacterByAccount("ghosty"); ok {
		t.Error("a guest character must never resolve through an account")
	}
}

// TestPublishConcurrentReaders drives Publish in a loop while
// goroutines read Status/Safe/Published — the §4.5 handoff under -race.
func TestPublishConcurrentReaders(t *testing.T) {
	var pub Publisher
	src := NewSource(&pub)
	world := testWorld()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = src.Status("ch_aaa")
					_ = src.Safe("exchange")
					_ = src.Safe("cut")
					_ = pub.Published()
				}
			}
		}()
	}

	st := testState()
	for i := 0; i < 300; i++ {
		st.Characters["ch_aaa"].HP = i%30 + 1
		st.Tick = uint64(i)
		pub.Publish(BuildSnapshot(st, world))
	}
	close(stop)
	wg.Wait()
}
