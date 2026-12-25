package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
)

// testWorld is a minimal valid content world for reference checks.
func testWorld() *content.World {
	return &content.World{
		Rooms: []content.Room{
			{ID: "exchange", Name: "The Exchange", Kind: content.KindExchange, Description: "d"},
			{ID: "gate", Name: "The Gate", Kind: content.KindGate, Description: "d"},
			{ID: "cut", Name: "The Cut", Kind: content.KindWild, Description: "d"},
		},
		Chartypes: []content.Chartype{
			{ID: "factor", Name: "the broker", Description: "d"},
		},
		Itemtypes: []content.Itemtype{
			{ID: "brass-token", Name: "a brass token", Description: "d", Value: 5},
		},
	}
}

// fullState exercises every §4.2 section: accounts with a token,
// player and NPC characters, held and ground items, a notice.
func fullState() *State {
	st := freshState()
	st.NextSeq = 42
	st.Tick = 1234
	st.Accounts["alice"] = &Account{
		Hash: "$2a$10$abcdefghijklmnopqrstuv",
		Tokens: []TokenEntry{
			{Hash: "token-hash", Expiry: time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC)},
		},
	}
	st.Characters["ch_0123456789abcdef"] = &Character{
		ID: "ch_0123456789abcdef", Name: "alice", Chartype: "",
		Room: "cut", HP: 10, MaxHP: 30, Level: 2, XP: 25, Marks: 7,
		Dead: true, RespawnAt: 900,
	}
	st.Characters["npc-factor"] = &Character{
		ID: "npc-factor", Name: "the broker", Chartype: "factor",
		Room: "exchange", HP: 30, MaxHP: 30, Level: 1,
	}
	st.Items = []Item{
		{ID: "i_1", Itemtype: "brass-token", Holder: "ch_0123456789abcdef"},
		{ID: "i_2", Itemtype: "brass-token", Room: "cut"},
	}
	st.Notices = []Notice{
		{ID: "n_1", At: time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC),
			Author: "ch_0123456789abcdef", Text: "post at six"},
	}
	return st
}

func mustLoad(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Load(testWorld()); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	mustLoad(t, s)
	s.state = fullState()
	s.MarkDirty()
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Modes: dir 0700, file 0600 (§4.2).
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %o, want 700", di.Mode().Perm())
	}
	fi, err := os.Stat(filepath.Join(dir, stateFile))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o, want 600", fi.Mode().Perm())
	}

	// No temp leftovers: only state.json in the directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != stateFile {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("dir entries = %v, want only [%s]", names, stateFile)
	}

	// Reload equals what was saved.
	s2 := New(dir)
	mustLoad(t, s2)
	if !reflect.DeepEqual(s.State(), s2.State()) {
		t.Errorf("round-trip mismatch:\n first = %+v\nsecond = %+v", s.State(), s2.State())
	}
	if s2.State().NextSeq != 42 || s2.State().Tick != 1234 {
		t.Errorf("next_seq/tick = %d/%d, want 42/1234", s2.State().NextSeq, s2.State().Tick)
	}
}

func TestMissingFileIsFreshWorld(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	mustLoad(t, s)

	st := s.State()
	if st == nil || st.Version != Version {
		t.Fatalf("fresh state = %+v, want version 1", st)
	}
	if len(st.Accounts) != 0 || len(st.Characters) != 0 || len(st.Items) != 0 || len(st.Notices) != 0 {
		t.Errorf("fresh state not empty: %+v", st)
	}
	if !s.state.dirty {
		t.Error("fresh state must be dirty so the first Save creates the file")
	}

	// First Save materialises the file; a second store loads it back.
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	s2 := New(dir)
	mustLoad(t, s2)
	if s2.state.dirty {
		t.Error("loaded state must be clean")
	}
}

func TestSaveSkipsWhenClean(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	mustLoad(t, s)
	s.state = fullState()
	s.MarkDirty()
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Corrupt the file on disk; a clean Save must not rewrite it.
	path := filepath.Join(dir, stateFile)
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("clean Save: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "not json" {
		t.Errorf("clean Save rewrote the file: %q", raw)
	}

	// Marked dirty, Save writes again and the state loads.
	s.MarkDirty()
	if err := s.Save(); err != nil {
		t.Fatalf("dirty Save: %v", err)
	}
	s2 := New(dir)
	mustLoad(t, s2)
	if !reflect.DeepEqual(s.State(), s2.State()) {
		t.Error("state after re-save does not load back")
	}
}

func TestFailedSavePreservesPreviousState(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	mustLoad(t, s)
	s.state = fullState()
	s.MarkDirty()
	if err := s.Save(); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, stateFile))
	if err != nil {
		t.Fatal(err)
	}

	// Abort between the synced temp file and the rename: the previous
	// state.json must survive untouched, with no temp leftovers.
	testHook = func() error { return errors.New("injected failure") }
	s.State().Tick = 999999 // would be the new content
	s.MarkDirty()
	saveErr := s.Save()
	testHook = nil
	if saveErr == nil {
		t.Fatal("injected Save: want error, got nil")
	}

	after, err := os.ReadFile(filepath.Join(dir, stateFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("failed Save modified state.json — no partial writes allowed")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != stateFile {
			t.Errorf("leftover after failed save: %s", e.Name())
		}
	}

	s2 := New(dir)
	mustLoad(t, s2)
	if s2.State().Tick != 1234 {
		t.Errorf("tick = %d, want the saved 1234 (not 999999)", s2.State().Tick)
	}
}

func TestLoadUnknownVersion(t *testing.T) {
	dir := t.TempDir()
	body := `{"version":2,"next_seq":0,"tick":0,"accounts":{},"characters":{},"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	err := s.Load(testWorld())
	if err == nil {
		t.Fatal("version 2: Load succeeded, want fail closed")
	}
	if !strings.Contains(err.Error(), "unknown state version 2") {
		t.Errorf("error = %q", err)
	}
	if s.State() != nil {
		t.Error("failed Load must install no state")
	}
}

func TestLoadRejectsBadAccountNames(t *testing.T) {
	dir := t.TempDir()
	body := `{"version":1,"next_seq":0,"tick":0,` +
		`"accounts":{` +
		`"guest":{"hash":"x","tokens":null},` +
		`"-bad":{"hash":"x","tokens":null},` +
		`"Alice":{"hash":"x","tokens":null},` +
		`"a":{"hash":"x","tokens":null}},` +
		`"characters":{},"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	err := s.Load(testWorld())
	if err == nil {
		t.Fatal("bad account names: Load succeeded, want fail closed")
	}
	for _, want := range []string{
		`account "guest"`,
		`account "-bad"`,
		`account "Alice"`,
		`account "a"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%s", want, err)
		}
	}
}

func TestLoadDanglingReferencesFailClosed(t *testing.T) {
	dir := t.TempDir()
	// ch_ok is a player (empty chartype is legal) in a real room.
	// The other records name rooms/content ids that do not exist.
	body := `{"version":1,"next_seq":0,"tick":0,"accounts":{},` +
		`"characters":{` +
		`"ch_ok":{"id":"ch_ok","name":"alice","chartype":"","room":"exchange","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0},` +
		`"ch_bad_room":{"id":"ch_bad_room","name":"bob","chartype":"","room":"nowhere","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0},` +
		`"npc_ghost":{"id":"npc_ghost","name":"ghost","chartype":"ghost","room":"gate","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0}},` +
		`"items":[` +
		`{"id":"i_ok","itemtype":"brass-token","holder":"","room":"cut"},` +
		`{"id":"i_ghost","itemtype":"ghost","holder":"","room":""},` +
		`{"id":"i_room","itemtype":"brass-token","holder":"","room":"void"}],` +
		`"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	err := s.Load(testWorld())
	if err == nil {
		t.Fatal("dangling references: Load succeeded, want fail closed")
	}
	msg := err.Error()
	for _, want := range []string{
		`character "ch_bad_room": room "nowhere" does not exist`,
		`character "npc_ghost": chartype "ghost" does not exist`,
		`item "i_ghost": itemtype "ghost" does not exist`,
		`item "i_room": room "void" does not exist`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing %q:\n%s", want, msg)
		}
	}
	// No silent re-home (F10): nothing is installed, and the valid
	// player's record was not rewritten to the exchange.
	if s.State() != nil {
		t.Error("failed Load must install no state")
	}
	if strings.Contains(msg, `character "ch_ok"`) {
		t.Error("valid player record must not be reported")
	}
}

func TestLoadRejectsUnknownJSONKey(t *testing.T) {
	dir := t.TempDir()
	body := `{"version":1,"next_seq":0,"tick":0,"accounts":{},"characters":{},"items":[],"notices":[],"bogus":1}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	if err := s.Load(testWorld()); err == nil {
		t.Fatal("unknown key: Load succeeded, want error")
	}
}

func TestLoadRequiresWorld(t *testing.T) {
	s := New(t.TempDir())
	if err := s.Load(nil); err == nil {
		t.Fatal("nil world: Load succeeded, want error")
	}
}

func TestGenGuestNameCollisionChecked(t *testing.T) {
	s := New(t.TempDir())
	mustLoad(t, s)
	s.State().Characters["npc-guest-aaaa"] = &Character{
		ID: "npc-guest-aaaa", Name: "guest-aaaa", Chartype: "factor", Room: "cut",
	}

	// The first suffix collides with a live character; the second wins.
	seq := []string{"aaaa", "aaab"}
	i := 0
	got := s.genGuestName(func() string {
		v := seq[i]
		i++
		return v
	})
	if got != "guest-aaab" {
		t.Errorf("genGuestName = %q, want guest-aaab (collision skipped)", got)
	}

	// The exported generator always yields a fresh, well-formed name.
	re := regexp.MustCompile(`^guest-[a-z]{4}$`)
	for n := 0; n < 20; n++ {
		name := s.GenGuestName()
		if !re.MatchString(name) {
			t.Fatalf("GenGuestName = %q, want guest-<4 letters>", name)
		}
		if nameTaken(s, name) {
			t.Fatalf("GenGuestName = %q collides with a live character", name)
		}
	}
}

func nameTaken(s *Store, name string) bool {
	for _, c := range s.State().Characters {
		if c.Name == name {
			return true
		}
	}
	return false
}

func TestGenGuestNameBeforeLoad(t *testing.T) {
	// A store with no state yet must not panic (023 may generate a
	// guest name before the world finishes wiring).
	s := New(t.TempDir())
	if !regexp.MustCompile(`^guest-[a-z]{4}$`).MatchString(s.GenGuestName()) {
		t.Error("GenGuestName before Load produced a malformed name")
	}
}

// --- §4.12.1 account → character binding ----------------------------------

func TestLoadCharacterBindingFailClosed(t *testing.T) {
	dir := t.TempDir()
	// alice binds a character that does not exist; bob and carol
	// both bind the same real character — both are startup errors
	// (§4.3 fail-closed, §4.12.1).
	body := `{"version":1,"next_seq":0,"tick":0,"accounts":{` +
		`"alice":{"hash":"x","character":"ch_missing","tokens":null},` +
		`"bob":{"hash":"x","character":"ch_ok","tokens":null},` +
		`"carol":{"hash":"x","character":"ch_ok","tokens":null}},` +
		`"characters":{` +
		`"ch_ok":{"id":"ch_ok","name":"alice","chartype":"","room":"exchange","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0}},` +
		`"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	err := s.Load(testWorld())
	if err == nil {
		t.Fatal("bad bindings: Load succeeded, want fail closed")
	}
	msg := err.Error()
	for _, want := range []string{
		`account "alice": character "ch_missing" does not exist`,
		`accounts "bob" and "carol" bind the same character "ch_ok"`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing %q:\n%s", want, msg)
		}
	}
	if s.State() != nil {
		t.Error("failed Load must install no state")
	}
}

func TestLoadCharacterBinding(t *testing.T) {
	dir := t.TempDir()

	// A file written before the binding field existed: the key is
	// absent and decodes as "" (strict decode, §4.2 forward shape).
	old := `{"version":1,"next_seq":0,"tick":0,"accounts":{` +
		`"alice":{"hash":"x","tokens":null}},` +
		`"characters":{` +
		`"ch_ok":{"id":"ch_ok","name":"alice","chartype":"","room":"exchange","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0}},` +
		`"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	if err := s.Load(testWorld()); err != nil {
		t.Fatalf("pre-binding file: %v", err)
	}
	if got := s.State().Accounts["alice"].Character; got != "" {
		t.Errorf("absent character key = %q, want empty", got)
	}

	// A bound file loads, and the binding survives a save round-trip.
	bound := `{"version":1,"next_seq":0,"tick":0,"accounts":{` +
		`"alice":{"hash":"x","character":"ch_ok","tokens":null}},` +
		`"characters":{` +
		`"ch_ok":{"id":"ch_ok","name":"alice","chartype":"","room":"exchange","hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0}},` +
		`"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(bound), 0o600); err != nil {
		t.Fatal(err)
	}
	s2 := New(dir)
	if err := s2.Load(testWorld()); err != nil {
		t.Fatalf("bound file: %v", err)
	}
	if got := s2.State().Accounts["alice"].Character; got != "ch_ok" {
		t.Errorf("binding = %q, want ch_ok", got)
	}
	s2.MarkDirty()
	if err := s2.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	s3 := New(dir)
	if err := s3.Load(testWorld()); err != nil {
		t.Fatalf("re-load after save: %v", err)
	}
	if got := s3.State().Accounts["alice"].Character; got != "ch_ok" {
		t.Errorf("binding after round-trip = %q, want ch_ok", got)
	}
}
