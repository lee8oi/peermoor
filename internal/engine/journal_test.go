package engine

// §4.14.5 journal tests: a dirty tick appends in seq order, boot
// never reads the file, the ~10 000-line bound drops the oldest, and
// a write failure never fails the tick (the snapshot save stays the
// commit).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// newJournalEngine builds an engine over a real store directory (the
// journal's home) with alice in the Exchange, ready to move.
func newJournalEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	dir := t.TempDir()
	world := testWorld()
	persist := store.New(dir)
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
	}
	eng := New(st, world, event.New(), persist, 1)
	return eng, dir
}

// A dirty tick appends one line per event in seq order; each line is
// the event.Event envelope (the seven §4.14.5 fields, no second field
// set), `at` round-trips as RFC 3339, and the file is 0600 like
// state.json.
func TestJournalAppendsCommittedEventsInSeqOrder(t *testing.T) {
	eng, dir := newJournalEngine(t)
	sink := NewSink(8)
	eng.Subscribe("ch_aaa", sink)
	defer func() {
		eng.Unsubscribe(sink)
		sink.Close()
	}()

	// Two moves, two events each: room.left + room.entered per tick.
	runLine(t, eng, sink, "go north") // exchange → gate
	runLine(t, eng, sink, "go south") // gate → exchange

	data, err := os.ReadFile(filepath.Join(dir, journalName))
	if err != nil {
		t.Fatalf("journal: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	wantTypes := []string{"room.left", "room.entered", "room.left", "room.entered"}
	if len(lines) != len(wantTypes) {
		t.Fatalf("lines = %d, want %d (%q)", len(lines), len(wantTypes), data)
	}
	for i, line := range lines {
		// Unmarshal proves one physical line per event and that `at`
		// was written as RFC 3339 (time.Time's json form).
		var ev event.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("line %d (%q): %v", i, line, err)
		}
		if ev.Type != wantTypes[i] {
			t.Errorf("line %d type = %q, want %q", i, ev.Type, wantTypes[i])
		}
		if ev.Seq != uint64(i+1) {
			t.Errorf("line %d seq = %d, want %d (append order = seq order)", i, ev.Seq, i+1)
		}
		if ev.At.IsZero() {
			t.Errorf("line %d: at is zero, want a stamped RFC 3339 time", i)
		}

		// Exactly the §4.14.5 field set — no invented fields.
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			t.Fatalf("line %d keys: %v", i, err)
		}
		wantKeys := []string{"seq", "at", "type", "actor", "subject", "room", "data"}
		if len(raw) != len(wantKeys) {
			t.Errorf("line %d fields = %d, want %d (%v)", i, len(raw), len(wantKeys), raw)
		}
		for _, k := range wantKeys {
			if _, ok := raw[k]; !ok {
				t.Errorf("line %d missing field %q", i, k)
			}
		}
	}

	fi, err := os.Stat(filepath.Join(dir, journalName))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("journal mode = %o, want 600 (state.json's mode)", fi.Mode().Perm())
	}
}

// Boot never reads the journal: a corrupt file survives Load/New
// untouched, and a later dirty tick appends without parsing what was
// there (the snapshot save is unaffected).
func TestBootIgnoresCorruptJournal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, journalName)
	garbage := "{{{ not json \x00\xff\n"
	if err := os.WriteFile(path, []byte(garbage), 0o600); err != nil {
		t.Fatalf("seed garbage: %v", err)
	}

	world := testWorld()
	persist := store.New(dir)
	if err := persist.Load(world); err != nil {
		t.Fatalf("Load with corrupt journal: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
	}
	eng := New(st, world, event.New(), persist, 1)

	// Boot did not touch the file — no read, no rewrite.
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != garbage {
		t.Errorf("journal at boot = %q, want the seeded garbage untouched", got)
	}

	// A dirty tick appends after the garbage without parsing it.
	sink := NewSink(8)
	eng.Subscribe("ch_aaa", sink)
	defer func() {
		eng.Unsubscribe(sink)
		sink.Close()
	}()
	eng.SubmitLine(sink, "go north")
	if err := eng.Step(); err != nil {
		t.Fatalf("Step with corrupt journal present: %v", err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("read after tick: %v", err)
	}
	if !strings.HasPrefix(string(got), garbage) {
		t.Errorf("garbage prefix lost: %q", got)
	}
	lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
	if len(lines) != 3 { // garbage line + room.left + room.entered
		t.Fatalf("lines = %d, want 3 (garbage + 2 events)", len(lines))
	}
	var ev event.Event
	if err := json.Unmarshal([]byte(lines[2]), &ev); err != nil || ev.Type != "room.entered" {
		t.Errorf("appended line = %q (%v), want the room.entered event", lines[2], err)
	}
	// The snapshot save is the commit and stands regardless.
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Errorf("state.json: %v", err)
	}
}

// The bound holds across restarts: lines a previous process left are
// counted on the first append, and once the file passes the cap the
// oldest are dropped, the newest kept.
func TestJournalBoundDropsOldest(t *testing.T) {
	eng, dir := newJournalEngine(t)
	path := filepath.Join(dir, journalName)

	// A previous process wrote cap-1 lines (content never parsed).
	var seedBuf []byte
	for i := 1; i < journalCap; i++ {
		seedBuf = append(seedBuf, []byte(fmt.Sprintf("old-%d\n", i))...)
	}
	if err := os.WriteFile(path, seedBuf, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Two more push the file past the cap: cap-1 + 2 = cap+1.
	evs := []event.Event{
		{Seq: 90001, At: time.Now(), Type: "test.one"},
		{Seq: 90002, At: time.Now(), Type: "test.two"},
	}
	eng.journalAppend(evs)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != journalCap {
		t.Fatalf("lines = %d, want %d (cap holds)", len(lines), journalCap)
	}
	if lines[0] != "old-2" {
		t.Errorf("oldest line = %q, want old-2 (old-1 dropped)", lines[0])
	}
	var one, two event.Event
	if err := json.Unmarshal([]byte(lines[journalCap-2]), &one); err != nil || one.Seq != 90001 {
		t.Errorf("line cap-2 = %q (%v), want the test.one event", lines[journalCap-2], err)
	}
	if err := json.Unmarshal([]byte(lines[journalCap-1]), &two); err != nil || two.Seq != 90002 {
		t.Errorf("newest line = %q (%v), want the test.two event", lines[journalCap-1], err)
	}
}

// A write failure is logged and dropped: Step still returns nil and
// the snapshot still saves (the save stays the commit, §4.14.5).
func TestJournalWriteErrorDoesNotFailStep(t *testing.T) {
	dir := t.TempDir()
	// A directory where events.jsonl should be: every write fails.
	if err := os.MkdirAll(filepath.Join(dir, journalName), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	world := testWorld()
	persist := store.New(dir)
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
	}
	eng := New(st, world, event.New(), persist, 1)
	sink := NewSink(8)
	eng.Subscribe("ch_aaa", sink)
	defer func() {
		eng.Unsubscribe(sink)
		sink.Close()
	}()

	eng.SubmitLine(sink, "go north")
	if err := eng.Step(); err != nil {
		t.Fatalf("Step with unwritable journal: %v (write error must not fail the tick)", err)
	}
	if eng.SaveError() != nil {
		t.Errorf("SaveError = %v, want nil", eng.SaveError())
	}
	if eng.saves != 1 {
		t.Errorf("saves = %d, want 1 (the snapshot save still ran)", eng.saves)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Errorf("state.json missing after the tick: %v", err)
	}
}
