package store

import (
	"encoding/json"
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

// intPtr is the required-coordinate shape (content rule 13).
func intPtr(i int) *int { return &i }

// testWorld is a minimal valid content world for reference checks.
func testWorld() *content.World {
	return &content.World{
		Rooms: []content.Room{
			{ID: "exchange", Name: "The Exchange", Kind: content.KindExchange, Description: "d", X: intPtr(0), Y: intPtr(0)},
			{ID: "gate", Name: "The Gate", Kind: content.KindGate, Description: "d", X: intPtr(0), Y: intPtr(1)},
			{ID: "cut", Name: "The Cut", Kind: content.KindWild, Description: "d", X: intPtr(1), Y: intPtr(0)},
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

// D2 §4.2: the away field is additive — omitempty keeps the v1 file
// shape for characters without one, and an old record (no away key)
// decodes as not-away.
func TestCharacterAwayJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "away") {
		t.Errorf("empty away must be omitted: %s", b)
	}
	b, err = json.Marshal(Character{ID: "c1", Name: "alice", Away: "back later"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"away":"back later"`) {
		t.Errorf("set away missing from JSON: %s", b)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.Away != "" {
		t.Errorf("old record away = %q, want empty (not away)", old.Away)
	}
}

// D3 §4.2: description and attributes are additive omitempty fields —
// absent for characters without them (v1 file shape unchanged) and
// an old record decodes with neither.
func TestCharacterPresentationJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "description") || strings.Contains(string(b), "attributes") {
		t.Errorf("empty presentation fields must be omitted: %s", b)
	}
	b, err = json.Marshal(Character{
		ID: "c1", Name: "alice",
		Description: "quiet and watchful",
		Attributes:  map[string]string{"lore": "quiet"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"description":"quiet and watchful"`) ||
		!strings.Contains(string(b), `"attributes":{"lore":"quiet"}`) {
		t.Errorf("presentation fields missing from JSON: %s", b)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.Description != "" || old.Attributes != nil {
		t.Errorf("old record = desc %q attrs %v, want neither", old.Description, old.Attributes)
	}
}

// D9a §4.2: last_paged is an additive omitempty character field —
// absent when unset (v1 shape unchanged) and an old record decodes
// with no last pager.
func TestCharacterLastPagedJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "last_paged") {
		t.Errorf("empty last_paged must be omitted: %s", b)
	}
	b, err = json.Marshal(Character{ID: "c1", Name: "alice", LastPaged: "ch_bob"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"last_paged":"ch_bob"`) {
		t.Errorf("set last_paged missing from JSON: %s", b)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.LastPaged != "" {
		t.Errorf("old record last_paged = %q, want empty", old.LastPaged)
	}
}

// D9b §4.2: page_blocked is an additive omitempty bool — absent when
// false (v1 shape unchanged) and an old record decodes with pages
// accepted.
func TestCharacterPageBlockedJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "page_blocked") {
		t.Errorf("false page_blocked must be omitted: %s", b)
	}
	b, err = json.Marshal(Character{ID: "c1", Name: "alice", PageBlocked: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"page_blocked":true`) {
		t.Errorf("page_blocked true missing from JSON: %s", b)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.PageBlocked {
		t.Error("old record page_blocked = true, want false (pages accepted)")
	}
}

// D10a §4.2: channels is an additive omitempty map — absent when
// empty (v1 shape unchanged), membership (id → title) survives a JSON
// round trip, and an old record decodes with no memberships.
func TestCharacterChannelsJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "channels") {
		t.Errorf("empty channels must be omitted: %s", b)
	}
	in := Character{ID: "c1", Name: "alice", Channels: map[string]string{"ooc": "", "tech": "op"}}
	b, err = json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"channels":{"ooc":"","tech":"op"}`) {
		t.Errorf("channels missing or reordered from JSON: %s", b)
	}
	var back Character
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("round-trip decode: %v", err)
	}
	if len(back.Channels) != 2 || back.Channels["ooc"] != "" || back.Channels["tech"] != "op" {
		t.Errorf("round-trip channels = %+v, want both memberships", back.Channels)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.Channels != nil {
		t.Errorf("old record channels = %+v, want nil (in no channels)", old.Channels)
	}
}

// D12 §4.2: sdesc is an additive omitempty character field — absent
// when unset (v1 shape unchanged, no sdesc key on an old state file)
// and an old record decodes with no sdesc.
func TestCharacterSdescJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "sdesc") {
		t.Errorf("empty sdesc must be omitted: %s", b)
	}
	b, err = json.Marshal(Character{ID: "c1", Name: "alice", Sdesc: "tall clerk"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"sdesc":"tall clerk"`) {
		t.Errorf("set sdesc missing from JSON: %s", b)
	}
	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.Sdesc != "" {
		t.Errorf("old record sdesc = %q, want empty", old.Sdesc)
	}
}

// D11a §4.2: mail is an additive omitempty top-level array — an old
// state (no mail key) decodes as an empty mailbox, a populated
// mailbox round-trips field-for-field, and an empty one never
// reaches the file (v1 shape unchanged).
func TestStateMailJSON(t *testing.T) {
	// Old state: the key is absent → empty mailbox, no error.
	old, err := decodeState([]byte(`{"version":1,"next_seq":1,"tick":0,` +
		`"accounts":{},"characters":{},"items":[],"notices":[]}`))
	if err != nil {
		t.Fatalf("old state decode: %v", err)
	}
	if len(old.Mail) != 0 {
		t.Errorf("old state mail = %+v, want empty", old.Mail)
	}

	// Round trip: every field survives, read flag included.
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	in := State{
		Version: Version,
		Mail: []MailMessage{
			{ID: "m_a1b2c3d4e5f60718", From: "ch_aaa", To: "ch_vic",
				Subject: "Hi", Text: "Are you there?", At: at},
			{ID: "m_1122334455667788", From: "ch_vic", To: "ch_aaa",
				Subject: "Re: Hi", Text: "Yes.", At: at, Read: true},
		},
	}
	b, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"mail":[`) {
		t.Errorf("mail array missing from JSON: %s", b)
	}
	var back State
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("round-trip decode: %v", err)
	}
	if len(back.Mail) != 2 {
		t.Fatalf("round-trip mail = %d records, want 2", len(back.Mail))
	}
	got := back.Mail[0]
	if got.ID != "m_a1b2c3d4e5f60718" || got.From != "ch_aaa" || got.To != "ch_vic" ||
		got.Subject != "Hi" || got.Text != "Are you there?" || got.Read {
		t.Errorf("record 0 = %+v", got)
	}
	if !got.At.Equal(at) {
		t.Errorf("at = %v, want %v", got.At, at)
	}
	if !back.Mail[1].Read {
		t.Errorf("record 1 read = false, want true")
	}

	// Empty mailbox: the key is absent (v1 file shape unchanged).
	empty, err := json.Marshal(&State{Version: Version})
	if err != nil {
		t.Fatalf("marshal empty: %v", err)
	}
	if strings.Contains(string(empty), "mail") {
		t.Errorf("empty mailbox must be omitted: %s", empty)
	}
}

// D13 §4.2: qty is an additive omitempty item field — absent = 1
// (old state files decode unchanged), a stack round-trips its count,
// and a singleton never writes the key (v1 shape unchanged).
func TestStateItemQtyJSON(t *testing.T) {
	// Old state: an item record with no qty key decodes with Qty 0
	// (the engine's qtyOf reads 0/absent as 1).
	old, err := decodeState([]byte(`{"version":1,"next_seq":1,"tick":0,` +
		`"accounts":{},"characters":{},"notices":[],` +
		`"items":[{"id":"i_1","itemtype":"brass-token","holder":"ch_aaa"}]}`))
	if err != nil {
		t.Fatalf("old state decode: %v", err)
	}
	if len(old.Items) != 1 || old.Items[0].Qty != 0 {
		t.Errorf("old item qty = %+v, want absent (0 → reads as 1)", old.Items)
	}

	// Round trip: a stack of 7 keeps qty; a singleton omits the key.
	in := State{
		Version: Version,
		Items: []Item{
			{ID: "i_stack", Itemtype: "brass-token", Holder: "ch_aaa", Qty: 7},
			{ID: "i_one", Itemtype: "brass-token", Holder: "ch_aaa"},
		},
	}
	b, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"qty":7`) {
		t.Errorf("stack qty missing from JSON: %s", b)
	}
	if strings.Contains(string(b), `"qty":1`) || strings.Contains(string(b), `"qty":0`) {
		t.Errorf("singleton must omit qty (v1 shape): %s", b)
	}
	var back State
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("round-trip decode: %v", err)
	}
	if len(back.Items) != 2 || back.Items[0].Qty != 7 || back.Items[1].Qty != 0 {
		t.Errorf("round-trip items = %+v, want qty 7 and absent", back.Items)
	}
}

// D11a §4.2: MailAtCap counts only the recipient's own records — 49
// is below the cap, 50 is at it, another recipient is unaffected.
func TestMailAtCap(t *testing.T) {
	var st State
	for i := 0; i < 49; i++ {
		st.Mail = append(st.Mail, MailMessage{ID: "m_x", To: "ch_b"})
	}
	st.Mail = append(st.Mail, MailMessage{ID: "m_y", To: "ch_other"})
	if st.MailAtCap("ch_b") {
		t.Error("49 messages: MailAtCap = true, want false")
	}
	if st.MailAtCap("ch_c") {
		t.Error("empty mailbox: MailAtCap = true, want false")
	}
	st.Mail = append(st.Mail, MailMessage{ID: "m_z", To: "ch_b"})
	if !st.MailAtCap("ch_b") {
		t.Error("50 messages: MailAtCap = false, want true")
	}
	if st.MailAtCap("ch_other") {
		t.Error("1 message: MailAtCap = true, want false")
	}
}

// Q2b §4.2: quests is an additive omitempty character field — absent
// when unset (v1 file shape unchanged), an accepted record carries
// status with step/progress (absent = 0, so 0 is never written), a
// completed record carries status alone, and an old state file
// decodes with no quests.
func TestCharacterQuestsJSON(t *testing.T) {
	b, err := json.Marshal(Character{ID: "c1", Name: "alice", Room: "exchange"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "quests") {
		t.Errorf("empty quests must be omitted: %s", b)
	}

	in := Character{ID: "c1", Name: "alice", Room: "exchange", Quests: map[string]*QuestState{
		"q-haul": {Status: QuestAccepted, Step: 2, Progress: 1},
		"q-cull": {Status: QuestCompleted},
		"q-new":  {Status: QuestAccepted}, // step 0, progress 0: absent
	}}
	b, err = json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"q-haul":{"status":"accepted","step":2,"progress":1}`,
		`"q-cull":{"status":"completed"}`,
		`"q-new":{"status":"accepted"}`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("quests JSON missing %s:\n%s", want, b)
		}
	}
	if strings.Contains(string(b), `"q-cull":{"status":"completed","step"`) {
		t.Errorf("completed record must carry status alone:\n%s", b)
	}

	var back Character
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("round-trip decode: %v", err)
	}
	qs := back.Quests["q-haul"]
	if qs == nil || qs.Status != QuestAccepted || qs.Step != 2 || qs.Progress != 1 {
		t.Errorf("round-trip q-haul = %+v, want accepted step 2 progress 1", qs)
	}
	if qs = back.Quests["q-cull"]; qs == nil || qs.Status != QuestCompleted || qs.Step != 0 {
		t.Errorf("round-trip q-cull = %+v, want completed status alone", qs)
	}
	if qs = back.Quests["q-new"]; qs == nil || qs.Status != QuestAccepted || qs.Step != 0 {
		t.Errorf("round-trip q-new = %+v, want accepted with absent step/progress = 0", qs)
	}

	var old Character
	if err := json.Unmarshal([]byte(`{"id":"c1","name":"alice","room":"exchange","hp":1}`), &old); err != nil {
		t.Fatalf("old-shape decode: %v", err)
	}
	if old.Quests != nil {
		t.Errorf("old record quests = %+v, want nil (no quest state)", old.Quests)
	}
}

// Q2b §4.3 fail-closed: a quest key must name a content quest, the
// status must be one of the two persisted values, step/progress may
// never be negative — one problem per line, and a valid quest state
// loads untouched.
func TestLoadQuestRefsFailClosed(t *testing.T) {
	world := testWorld()
	world.Quests = []content.Quest{{
		ID: "q-haul", Name: "A Haul", Giver: "factor",
		Steps: []content.QuestStep{{Kind: content.StepGoto, Target: "gate"}},
	}}
	charBody := func(quests string) string {
		return `{"version":1,"next_seq":0,"tick":0,"accounts":{},` +
			`"characters":{"ch_ok":{"id":"ch_ok","name":"alice","chartype":"","room":"exchange",` +
			`"hp":1,"max_hp":1,"level":1,"xp":0,"marks":0,"dead":false,"respawn_at":0,` +
			`"quests":` + quests + `}},"items":[],"notices":[]}`
	}

	// Fail closed: every quest problem travels in one error.
	dir := t.TempDir()
	bad := charBody(`{"q-ghost":{"status":"accepted"},"q-bad":{"status":"failed"},` +
		`"q-neg":{"status":"accepted","step":-1}}`)
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir)
	err := s.Load(world)
	if err == nil {
		t.Fatal("bad quest references: Load succeeded, want fail closed")
	}
	for _, want := range []string{
		`character "ch_ok": quest "q-ghost" does not exist`,
		`character "ch_ok": quest "q-bad": invalid status "failed"`,
		`character "ch_ok": quest "q-neg": negative step/progress -1/0`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%s", want, err)
		}
	}
	if s.State() != nil {
		t.Error("failed Load must install no state")
	}

	// A valid accepted record loads as written.
	good := charBody(`{"q-haul":{"status":"accepted","step":0,"progress":0}}`)
	if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	s = New(dir)
	if err := s.Load(world); err != nil {
		t.Fatalf("valid quest state refused: %v", err)
	}
	qs := s.State().Characters["ch_ok"].Quests["q-haul"]
	if qs == nil || qs.Status != QuestAccepted {
		t.Errorf("loaded quest = %+v, want accepted", qs)
	}
}
