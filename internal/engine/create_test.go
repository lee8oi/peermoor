package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// TestCreateCharacterFirstLoginPersists pins the §4.12.2 player path
// on the queued intent: exactly one character is created and bound,
// the answer arrives only after the publish includes it, a second
// create for the same account returns the same character, and the
// record + binding reach state.json.
func TestCreateCharacterFirstLoginPersists(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Accounts["newbie"] = &store.Account{} // authenticated, unbound
	eng := New(st, world, event.New(), persist, 1)
	go eng.Run()
	deadline := time.Now().Add(2 * time.Second)
	for !eng.started.Load() {
		if time.Now().After(deadline) {
			t.Fatal("Run never started")
		}
		time.Sleep(time.Millisecond)
	}

	// First login: created, bound, published — the reply must not
	// race ahead of the snapshot (§4.12.2 answered after publish).
	charID, refusal := eng.CreateCharacter("newbie", "Mara")
	if refusal != "" || charID == "" {
		t.Fatalf("CreateCharacter = %q, %q; want a charID", charID, refusal)
	}
	snap := eng.Published()
	c, ok := snap.Characters[charID]
	if !ok {
		t.Fatal("published snapshot lacks the new character")
	}
	if c.Name != "mara" || c.Room != "exchange" || c.HP != 30 || c.MaxHP != 30 ||
		c.Level != 1 || c.XP != 0 || c.Marks != 0 || c.Dead || c.Chartype != "" || c.Guest {
		t.Errorf("new character = %+v, want the §4.12.2 stats in the Exchange", c)
	}
	if snap.Bindings["newbie"] != charID {
		t.Errorf("binding = %q, want %q", snap.Bindings["newbie"], charID)
	}
	if ch, ok := eng.Source().CharacterByAccount("newbie"); !ok || ch.ID != charID {
		t.Errorf("CharacterByAccount = %+v,%v; want the new character", ch, ok)
	}
	if room, _, ok := eng.Connect(charID); !ok || room != "exchange" {
		t.Errorf("Connect = %q,%v; want exchange,true", room, ok)
	}

	// Exactly one: a second create for the same account hands back
	// the bound character, never a second one.
	again, refusal2 := eng.CreateCharacter("newbie", "someone-else")
	if again != charID || refusal2 != "" {
		t.Errorf("second create = %q,%q; want the existing %q", again, refusal2, charID)
	}

	if err := eng.Shutdown(2 * time.Second); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	// The boot seed (§4.12.5) placed npc-road-tramp from testWorld's
	// chartype; exactly one more — the created player — on top.
	if n := len(st.Characters); n != 2 {
		t.Errorf("characters = %d, want 2 (seeded NPC + the new player)", n)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	var got store.State
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("state.json decode: %v", err)
	}
	if c := got.Characters[charID]; c == nil || c.Name != "mara" || c.Room != "exchange" {
		t.Errorf("persisted character = %+v, want mara in the exchange", c)
	}
	if acc := got.Accounts["newbie"]; acc == nil || acc.Character != charID {
		t.Errorf("persisted binding = %+v, want newbie → %q", acc, charID)
	}
}

// TestCreateCharacterRefusals pins the §4.12.2 refusals and the
// case-insensitive uniqueness rule (inline path — no loop running).
func TestCreateCharacterRefusals(t *testing.T) {
	e := newTestEngine(50) // fixture: alice bound to ch_aaa, ghost unbound

	for _, name := range []string{
		"",                          // empty
		"x",                         // too short
		"1st",                       // starts with a digit
		"a b",                       // space
		"-ab",                       // starts with a hyphen
		"ab*",                       // illegal character
		"aaaaaaaaaaaaaaaaaaaaaaaaa", // 25 bytes
	} {
		charID, refusal := e.CreateCharacter("ghost", name)
		if charID != "" || refusal != RefusalInvalidName {
			t.Errorf("CreateCharacter(%q) = %q,%q; want ,%q", name, charID, refusal, RefusalInvalidName)
		}
	}

	// Taken names refuse case-insensitively (§1.3): the fixture's
	// player is named "alice".
	for _, name := range []string{"alice", "ALICE"} {
		charID, refusal := e.CreateCharacter("ghost", name)
		if charID != "" || refusal != RefusalNameTaken {
			t.Errorf("CreateCharacter(%q) = %q,%q; want ,%q", name, charID, refusal, RefusalNameTaken)
		}
	}

	// Nothing was created or bound by the refusals. The fixture's 4
	// records plus the boot-seeded npc-road-tramp (§4.12.5).
	if id := e.st.Bindings()["ghost"]; id != "" {
		t.Errorf("ghost binding = %q, want none after refusals", id)
	}
	if n := len(e.st.Characters); n != 5 {
		t.Errorf("characters = %d, want the 4 fixture records + the seeded NPC", n)
	}

	// A valid, free name succeeds (input is folded to lowercase —
	// flagged judgment, §4.12.2 did not pin case handling).
	charID, refusal := e.CreateCharacter("ghost", "Mara")
	if charID == "" || refusal != "" {
		t.Fatalf("CreateCharacter(Mara) = %q,%q; want a charID", charID, refusal)
	}
	if got := e.st.Characters[charID].Name; got != "mara" {
		t.Errorf("stored name = %q, want folded %q", got, "mara")
	}
	if id := e.st.Bindings()["ghost"]; id != charID {
		t.Errorf("binding = %q, want %q", id, charID)
	}

	// And the name is now taken for everyone else.
	e.st.Accounts["second"] = &store.Account{}
	if _, refusal := e.CreateCharacter("second", "mara"); refusal != RefusalNameTaken {
		t.Errorf("duplicate after success = %q, want %q", refusal, RefusalNameTaken)
	}
}

// TestCreateGuestEphemeral pins §4.12.4: the guest lands in the
// Exchange and is visible to others, is never resolvable through an
// account, never reaches state.json, and is gone after Disconnect.
// TestCreateGuestEphemeral pins §4.12.4 on the inline path (no loop
// running — the test is the only goroutine touching state): the guest
// lands in the Exchange and is visible to others, never resolves
// through an account, is gone after Disconnect, and never reaches
// state.json.
func TestCreateGuestEphemeral(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	// alice: a real player in the Exchange, there to see the guest —
	// T13: fixture models her logged-in session (Online).
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
		Online: true,
	}
	st.Accounts["alice"] = &store.Account{Character: "ch_aaa"}
	eng := New(st, world, event.New(), persist, 1)

	gid, gname := eng.CreateGuest()
	if gid == "" || !strings.HasPrefix(gname, "guest-") || len(gname) != len("guest-")+4 {
		t.Fatalf("CreateGuest = %q,%q; want a ch_ id and guest-<4>", gid, gname)
	}
	// The transports Connect the guest right after creation — that is
	// what makes the session (and the record) present for the listing.
	if _, _, ok := eng.Connect(gid); !ok {
		t.Fatal("guest Connect must succeed")
	}

	// Appears in the Exchange and is visible to others: the published
	// snapshot carries it, and another character's view lists it.
	snap := eng.Published()
	g, ok := snap.Characters[gid]
	if !ok || g.Room != "exchange" || !g.Guest {
		t.Fatalf("guest in snapshot = %+v,%v; want exchange + guest flag", g, ok)
	}
	// Inline Connect has no commit to republish (no loop running), so
	// the view reads a fresh snapshot — the Published frame catches up
	// on the next tick in production.
	if cs := RenderView(BuildSnapshot(eng.st, world)).Characters("exchange"); len(cs) != 2 {
		t.Errorf("exchange view = %+v, want alice and the guest", cs)
	}

	// CharacterByAccount never sees guests (§4.12.4): no binding, and
	// the Source guard refuses one anyway.
	if _, ok := eng.Source().CharacterByAccount(gname); ok {
		t.Error("guest name must not resolve through an account")
	}

	// Disconnect removes it immediately (inline — no loop running).
	eng.Disconnect(gid)
	if _, ok := eng.st.Characters[gid]; ok {
		t.Fatal("guest survived Disconnect")
	}
	if _, ok := BuildSnapshot(eng.st, world).Characters[gid]; ok {
		t.Error("guest still present after Disconnect")
	}
	// The other character is untouched.
	if _, ok := eng.st.Characters["ch_aaa"]; !ok {
		t.Error("Disconnect must not touch player characters")
	}

	// Persist: a save with the guest present (before Disconnect would
	// also work — the point is Save never writes a guest record).
	gid2, _ := eng.CreateGuest()
	persist.MarkDirty()
	if err := persist.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	for _, bad := range []string{gid, gid2, gname, `"guest"`} {
		if bytes.Contains(raw, []byte(bad)) {
			t.Errorf("state.json contains %q — guests never persist", bad)
		}
	}
	var got store.State
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("state.json decode: %v", err)
	}
	if c := got.Characters["ch_aaa"]; c == nil || c.Name != "alice" {
		t.Error("state.json must still carry the player character")
	}
	// And the guest records are still live in memory after the save
	// (hide/restore around the marshal must not lose them).
	if _, ok := eng.st.Characters[gid2]; !ok {
		t.Error("Save must restore the guest it hid")
	}
}
