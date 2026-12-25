package store

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/lee8oi/peermoor/internal/content"
)

// Store is the v1 state store: one state.json in a data directory
// (§4.2). The directory comes from the constructor (the -data flag of
// the serve mode).
//
// Concurrency (§4.4/§4.5): the world fields of State (characters,
// items, notices, tick) are owned by the engine's tick goroutine and
// are never touched here outside Load/Save. The session-facing
// fields — accounts, tokens, the binding table and the dirty flag —
// are guarded by State's own mutex, so logins and token writes from
// session goroutines serialise with each other, with Save's marshal
// and with the engine's snapshot copy (State.Bindings). Save itself
// runs on the tick goroutine (or before/after the loop), so the world
// fields it marshals are quiescent.
type Store struct {
	dir   string
	state *State
}

// New returns a Store for dir. The directory is created on first
// Save (0700); nothing is read until Load.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// State returns the live state for the engine to mutate. Callers
// must MarkDirty after any mutation so Save knows to write (§4.2:
// save only when dirty; the engine decides when).
func (s *Store) State() *State { return s.state }

// Dir reports the store's directory: the single source of truth for
// where state.json and its sibling files (the derived events.jsonl
// journal, §4.1) live.
func (s *Store) Dir() string { return s.dir }

// MarkDirty records that the live state changed and the next Save
// must write it.
func (s *Store) MarkDirty() {
	st := s.state
	if st == nil {
		return
	}
	st.mu.Lock()
	st.dirty = true
	st.mu.Unlock()
}

// Load reads state.json from the store's directory and validates it
// fail-closed (§4.3, F10): an unknown version, a bad account name,
// a dangling room/content reference, or a bad character binding
// (§4.12.1) refuses to start — Load returns an error and installs no
// state; nothing is repaired or silently re-homed. A missing file is
// a fresh world: an empty state, marked dirty so the first Save
// creates the file. Load runs before any goroutine starts, so it
// installs s.state without taking locks.
func (s *Store) Load(world *content.World) error {
	if world == nil {
		return errors.New("store: nil content world")
	}
	path := s.statePath()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		fresh := freshState()
		fresh.dirty = true
		s.state = fresh
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: read %s: %w", path, err)
	}

	st, err := decodeState(raw)
	if err != nil {
		return fmt.Errorf("store: decode %s: %w", path, err)
	}
	if st.Version != Version {
		return fmt.Errorf("store: unknown state version %d (want %d)", st.Version, Version)
	}
	if st.Accounts == nil {
		st.Accounts = map[string]*Account{}
	}
	if st.Characters == nil {
		st.Characters = map[string]*Character{}
	}
	if st.Items == nil {
		st.Items = []Item{}
	}
	if st.Notices == nil {
		st.Notices = []Notice{}
	}
	if err := validateState(st, world); err != nil {
		return err
	}

	s.state = st
	return nil
}

// Save writes state.json atomically (§4.2): temp file in the same
// directory → Sync → close → rename over the target → fsync the
// directory. Directory 0700, file 0600. A clean store is a no-op —
// the engine decides when to call; the store only saves when dirty.
// A failed save leaves the previous state.json untouched (no partial
// file). The whole check-marshals-clears sequence runs under the
// state's mutex, so a concurrent account write is either included or
// re-marks dirty — never lost.
func (s *Store) Save() error {
	st := s.state
	if st == nil {
		return errors.New("store: no state loaded")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.dirty {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("store: create dir: %w", err)
	}
	if err := os.Chmod(s.dir, 0o700); err != nil {
		return fmt.Errorf("store: chmod dir: %w", err)
	}

	// Guest characters are runtime-only (§4.12.4): hide them for the
	// marshal so state.json never carries a guest record (json:"-"
	// already keeps the flag off every record). Restored on every
	// return path — a failed save must not lose a live guest.
	hidden := st.hideGuests()
	defer st.restoreGuests(hidden)

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("store: encode state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("store: create temp: %w", err)
	}
	tmpName := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("store: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("store: sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("store: close temp: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("store: chmod temp: %w", err)
	}
	// Test-only failure point: lets tests abort a save between the
	// synced temp file and the rename, proving the previous
	// state.json survives. Production never sets it.
	if testHook != nil {
		if err := testHook(); err != nil {
			return fmt.Errorf("store: save aborted: %w", err)
		}
	}
	if err := os.Rename(tmpName, s.statePath()); err != nil {
		return fmt.Errorf("store: rename: %w", err)
	}
	keep = true

	// fsync the directory so the rename itself is durable (§4.2).
	d, err := os.Open(s.dir)
	if err != nil {
		return fmt.Errorf("store: open dir for sync: %w", err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("store: sync dir: %w", err)
	}

	st.dirty = false
	return nil
}

// guestLetters is the guest-name alphabet (guest-<4 letters>, §5.3).
const guestLetters = "abcdefghijklmnopqrstuvwxyz"

// testHook is an unexported failure-injection seam for Save (see the
// call site); nil in production.
var testHook func() error

// GenGuestName returns a fresh guest character name, guest-<4
// letters>, that collides with no live character's display name (F9:
// the generated name is checked before use). It reads the live
// character map, so it belongs on the engine's tick goroutine once
// character creation lands; the transport checks the published
// snapshot instead (race-free) — task 023. Guests are ephemeral
// (§4.9 item 5): nothing about them persists.
func (s *Store) GenGuestName() string {
	return s.genGuestName(func() string {
		var b [4]byte
		_, _ = rand.Read(b[:]) // crypto/rand never fails on this platform
		out := make([]byte, 4)
		for i, v := range b {
			out[i] = guestLetters[int(v)%len(guestLetters)]
		}
		return string(out)
	})
}

// genGuestName takes the suffix source so tests can drive
// collisions. The loop is unbounded by design: with 456,976 possible
// suffixes a free name is always found.
func (s *Store) genGuestName(suffix func() string) string {
	for {
		name := "guest-" + suffix()
		if !s.nameTaken(name) {
			return name
		}
	}
}

// nameTaken reports whether any live character already carries the
// display name (§1.3: names are unique among live characters).
func (s *Store) nameTaken(name string) bool {
	if s.state == nil {
		return false
	}
	for _, c := range s.state.Characters {
		if c != nil && c.Name == name {
			return true
		}
	}
	return false
}
