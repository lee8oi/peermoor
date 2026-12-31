package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// shippedWorld loads the real content/ dir (§4.12.5 derives the seed
// set from content — the DONE bar names the shipped chartypes).
func shippedWorld(t *testing.T) *content.World {
	t.Helper()
	w, err := content.Load(filepath.Join("..", "..", "content"))
	if err != nil {
		t.Fatalf("content.Load: %v", err)
	}
	return w
}

// charCopy snapshots a character map by value so a test can compare
// before/after across a New call without aliasing live records.
func charCopy(m map[string]*store.Character) map[string]store.Character {
	out := make(map[string]store.Character, len(m))
	for id, c := range m {
		if c != nil {
			out[id] = *c
		}
	}
	return out
}

// TestSeedNPCsOnFreshBoot pins §4.12.5 on a fresh world: the boot
// snapshot (the first publish — no zero-status flash) already carries
// one npc-<slug> per placed chartype, in the chartype's room with the
// chartype's HP, level 1, zero XP/marks, not dead, not a guest.
func TestSeedNPCsOnFreshBoot(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := shippedWorld(t)
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	eng := New(st, world, event.New(), persist, 1)

	snap := eng.Published()
	if snap == nil {
		t.Fatal("no boot publish")
	}
	for _, tc := range []struct {
		id, chartype, room string
	}{
		{"npc-factor", "factor", "exchange"},
		{"npc-road-tramp", "road-tramp", "spur"},
		{"npc-toll-taker", "toll-taker", "cut"},
	} {
		c, ok := snap.Characters[tc.id]
		if !ok {
			t.Errorf("%s missing from the boot snapshot", tc.id)
			continue
		}
		var ct content.Chartype
		for _, w := range world.Chartypes {
			if w.ID == tc.chartype {
				ct = w
			}
		}
		if c.Name != ct.Name || c.Chartype != tc.chartype || c.Room != tc.room {
			t.Errorf("%s = %+v, want name %q chartype %q room %q",
				tc.id, c, ct.Name, tc.chartype, tc.room)
		}
		if c.HP != ct.HP || c.MaxHP != ct.HP {
			t.Errorf("%s HP = %d/%d, want %d/%d (chartype HP)",
				tc.id, c.HP, c.MaxHP, ct.HP, ct.HP)
		}
		if c.Level != 1 || c.XP != 0 || c.Marks != 0 || c.Dead || c.Guest || c.RespawnAt != 0 {
			t.Errorf("%s stats = %+v, want level 1, XP/marks 0, alive, non-guest", tc.id, c)
		}
	}
	// NPCs are not players: no account may bind to one at boot.
	for name, acc := range st.Accounts {
		if acc != nil && len(acc.Character) >= 4 && acc.Character[:4] == "npc-" {
			t.Errorf("account %q bound to NPC %q", name, acc.Character)
		}
	}

	// The fresh store is dirty from Load: one Save persists them.
	if err := persist.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	for _, id := range []string{"npc-factor", "npc-road-tramp", "npc-toll-taker"} {
		if !bytes.Contains(raw, []byte(`"`+id+`"`)) {
			t.Errorf("state.json missing %s", id)
		}
	}
}

// TestSeedNPCsIdempotent pins the restart half of §4.12.5: a second
// boot over the saved state creates nothing, changes no record, and
// leaves state.json byte-identical (a clean store saves nothing).
func TestSeedNPCsIdempotent(t *testing.T) {
	dir := t.TempDir()
	world := shippedWorld(t)

	// Boot 1: fresh → seed → save.
	persist1 := store.New(dir)
	if err := persist1.Load(world); err != nil {
		t.Fatalf("boot1 Load: %v", err)
	}
	New(persist1.State(), world, event.New(), persist1, 1)
	if err := persist1.Save(); err != nil {
		t.Fatalf("boot1 Save: %v", err)
	}
	raw1, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}

	// Boot 2: same dir. Capture the loaded records, build the engine
	// (seeding runs inside New), compare — nothing may move.
	persist2 := store.New(dir)
	if err := persist2.Load(world); err != nil {
		t.Fatalf("boot2 Load: %v", err)
	}
	st2 := persist2.State()
	before := charCopy(st2.Characters)
	New(st2, world, event.New(), persist2, 1)
	if after := charCopy(st2.Characters); !reflect.DeepEqual(before, after) {
		t.Errorf("second boot changed characters:\nbefore=%+v\nafter=%+v", before, after)
	}
	// Nothing was created → nothing marked dirty → Save is a no-op
	// and the file stays byte-identical.
	if err := persist2.Save(); err != nil {
		t.Fatalf("boot2 Save: %v", err)
	}
	raw2, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json after boot2: %v", err)
	}
	if string(raw1) != string(raw2) {
		t.Error("second boot rewrote state.json")
	}
}

// TestSeedNPCsRecreatedAfterDataReset pins the §4.3 reset half:
// rm data/ + boot re-creates the seeded set from content.
func TestSeedNPCsRecreatedAfterDataReset(t *testing.T) {
	dir := t.TempDir()
	world := shippedWorld(t)

	// Boot 1 writes state.json with the NPCs.
	persist1 := store.New(dir)
	if err := persist1.Load(world); err != nil {
		t.Fatalf("boot1 Load: %v", err)
	}
	New(persist1.State(), world, event.New(), persist1, 1)
	if err := persist1.Save(); err != nil {
		t.Fatalf("boot1 Save: %v", err)
	}

	// rm -rf data/ (§4.3).
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}

	persist2 := store.New(dir)
	if err := persist2.Load(world); err != nil {
		t.Fatalf("boot2 Load: %v", err)
	}
	eng := New(persist2.State(), world, event.New(), persist2, 1)
	snap := eng.Published()
	for _, id := range []string{"npc-factor", "npc-road-tramp", "npc-toll-taker"} {
		if _, ok := snap.Characters[id]; !ok {
			t.Errorf("%s not re-created after data reset", id)
		}
	}
}

// TestSeedNPCsSkipsUnplacedChartypes pins the content-derived edge:
// a chartype with no room (§1.2 "not placed") gets no character, and
// a second seed call over the same state is a no-op.
func TestSeedNPCsSkipsUnplacedChartypes(t *testing.T) {
	world := &content.World{
		Rooms: []content.Room{{ID: "gate", Name: "The Gate", Description: "d", X: intPtr(0), Y: intPtr(1)}},
		Chartypes: []content.Chartype{
			{ID: "wanderer", Name: "a wanderer", Description: "d"}, // no Room
			{ID: "guard", Name: "a guard", Description: "d", Room: "gate", HP: 8},
		},
	}
	st := &store.State{
		Version:    store.Version,
		Accounts:   map[string]*store.Account{},
		Characters: map[string]*store.Character{},
		Items:      []store.Item{},
		Notices:    []store.Notice{},
	}

	if !seedNPCs(st, world) {
		t.Fatal("first seed created nothing, want the guard")
	}
	if _, ok := st.Characters["npc-guard"]; !ok {
		t.Error("placed chartype not seeded")
	}
	if _, ok := st.Characters["npc-wanderer"]; ok {
		t.Error("roomless chartype must not be seeded")
	}
	if g := st.Characters["npc-guard"]; g.HP != 8 || g.MaxHP != 8 || g.Level != 1 ||
		g.Name != "a guard" || g.Chartype != "guard" || g.Room != "gate" {
		t.Errorf("guard = %+v", g)
	}
	if len(st.Accounts) != 0 {
		t.Errorf("seeding touched accounts: %+v", st.Accounts)
	}

	// Idempotent: a second pass creates nothing.
	if seedNPCs(st, world) {
		t.Error("second seed reported creation")
	}
	if len(st.Characters) != 1 {
		t.Errorf("characters = %d, want 1", len(st.Characters))
	}
}
