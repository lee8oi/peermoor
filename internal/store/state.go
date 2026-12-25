// Package store persists the world's runtime state as data/state.json,
// versioned v1 (design master-design.md §4.2). It owns the atomic save
// discipline, the fail-closed loader (§4.3, F10), account grammar and
// password hashing (§4.9.6, F8), and the collision-checked guest-name
// generator (F9).
//
// Concurrency: the world fields (characters, items, notices, tick)
// are owned by the engine's tick goroutine (§4.5); the session-facing
// fields — accounts, tokens and the dirty flag — are guarded by the
// mutex on State itself, so store operations, Save's marshal and the
// engine's snapshot copy (Bindings) serialise against each other.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"golang.org/x/crypto/bcrypt"
)

// Version is the only state-file schema version this build reads
// (§4.2); an unknown version refuses to start.
const Version = 1

// stateFile is the fixed file name inside the data directory.
const stateFile = "state.json"

// State is the v1 persisted world state (§4.2).
type State struct {
	// mu guards the session-facing fields — Accounts (with each
	// account's tokens and character binding) and dirty — across
	// store operations, Save's marshal and Bindings. Unexported: JSON
	// encode/decode ignore it. The world fields are tick-owned (§4.5)
	// and need no lock.
	mu    sync.Mutex
	dirty bool

	Version    int                   `json:"version"`
	NextSeq    uint64                `json:"next_seq"`
	Tick       uint64                `json:"tick"`
	Accounts   map[string]*Account   `json:"accounts"`
	Characters map[string]*Character `json:"characters"`
	Items      []Item                `json:"items"`
	Notices    []Notice              `json:"notices"`
}

// Account holds one account's password hash, its character binding
// and its persisted resume tokens (§4.2, §4.12.1): tokens exist for
// accounts only (§4.9 item 5).
type Account struct {
	Hash string `json:"hash"` // bcrypt of the password
	// Character is the charID of the account's one player character
	// (§4.12.1); "" = none yet. Files written before the binding
	// field existed decode as "".
	Character string       `json:"character"`
	Tokens    []TokenEntry `json:"tokens"`
}

// Bindings returns a copy of the account → character binding table
// (§4.12.1), taken under the state's account lock so the engine's
// tick goroutine can snapshot it while sessions create accounts.
func (st *State) Bindings() map[string]string {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]string, len(st.Accounts))
	for name, acc := range st.Accounts {
		if acc != nil {
			out[name] = acc.Character
		}
	}
	return out
}

// BindCharacter binds the account to charID and marks the state dirty
// so the binding persists on the next save (§4.12.1). It returns the
// character id actually bound: the one passed in, or the account's
// existing binding when it is already bound (a concurrent session
// created first — the caller should use that character). An account
// that does not exist is an error. The account must be canonical
// (§4.9.6): transports canonicalise at the entry point.
func (st *State) BindCharacter(account, charID string) (string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	acc := st.Accounts[account]
	if acc == nil {
		return "", fmt.Errorf("store: unknown account %q", account)
	}
	if acc.Character != "" {
		return acc.Character, nil
	}
	acc.Character = charID
	st.dirty = true
	return charID, nil
}

// hideGuests removes guest characters from the live map so they never
// reach state.json (§4.12.4), returning them for restoreGuests.
// Callers hold st.mu; Save runs on the tick goroutine, which owns the
// Characters map.
func (st *State) hideGuests() map[string]*Character {
	var hidden map[string]*Character
	for id, c := range st.Characters {
		if c != nil && c.Guest {
			if hidden == nil {
				hidden = map[string]*Character{}
			}
			hidden[id] = c
			delete(st.Characters, id)
		}
	}
	return hidden
}

// restoreGuests puts back what hideGuests removed (deferred around
// the marshal so an error path cannot lose a live guest).
func (st *State) restoreGuests(hidden map[string]*Character) {
	for id, c := range hidden {
		st.Characters[id] = c
	}
}

// TokenEntry persists a resume token as its hash plus a wall-clock
// absolute expiry (§6.3's sliding 7-day window — not a tick deadline,
// §4.9). The raw token is never written.
type TokenEntry struct {
	Hash   string    `json:"hash"`
	Expiry time.Time `json:"expiry"`
}

// Character is the shared player/NPC record (§4.2). Player ids are
// ch_<16 hex>; NPC ids are npc-<slug>. Pack contents live in Items by
// holder reference, not on this record.
type Character struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Chartype  string `json:"chartype"` // content slug
	Room      string `json:"room"`     // room slug
	HP        int    `json:"hp"`
	MaxHP     int    `json:"max_hp"`
	Level     int    `json:"level"`
	XP        int    `json:"xp"`
	Marks     int    `json:"marks"`
	Dead      bool   `json:"dead"`
	RespawnAt uint64 `json:"respawn_at"` // tick number (§4.7)
	// Guest marks an ephemeral guest character (§4.12.4): runtime
	// only. json:"-" keeps the flag out of state.json — the §4.2
	// record shape stays exactly as documented — and Save omits whole
	// guest records (see Save), so a guest never reaches the file.
	Guest bool `json:"-"`
}

// Item is one item instance: held (Holder set) or on the ground
// (Room set) (§4.2).
type Item struct {
	ID       string `json:"id"`
	Itemtype string `json:"itemtype"` // content slug
	Holder   string `json:"holder"`   // character id; "" if on the ground
	Room     string `json:"room"`     // room slug; "" if held
}

// Notice is a looking-glass entry (§4.2, §7.7): state, never content.
type Notice struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Author string    `json:"author"`
	Text   string    `json:"text"`
}

// freshState is the empty world a first boot starts from (§4.3:
// rm -rf data/ then start). It is marked dirty by Load so the first
// Save materialises the file.
func freshState() *State {
	return &State{
		Version:    Version,
		Accounts:   map[string]*Account{},
		Characters: map[string]*Character{},
		Items:      []Item{},
		Notices:    []Notice{},
	}
}

// decodeState strictly decodes one v1 document: unknown keys are
// errors (a typo must not silently vanish — same spirit as §7.1) and
// trailing data after the document is rejected.
func decodeState(raw []byte) (*State, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var st State
	if err := dec.Decode(&st); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("trailing data: %w", err)
		}
		return nil, errors.New("trailing data after JSON document")
	}
	return &st, nil
}

// validateState checks a decoded state against the loaded world —
// fail closed (§4.3, F10): a state naming a room or content id that
// does not exist refuses to start; nothing is repaired or re-homed.
// Account names must be canonical and legal (§4.9.6); a character
// binding must name an existing character, and no character may be
// bound twice (§4.12.1). Every problem travels in one error, one per
// line.
func validateState(st *State, world *content.World) error {
	var problems []string

	names := make([]string, 0, len(st.Accounts))
	for name := range st.Accounts {
		names = append(names, name)
	}
	sort.Strings(names)
	boundBy := make(map[string]string, len(st.Accounts))
	for _, name := range names {
		acc := st.Accounts[name]
		if acc == nil {
			problems = append(problems, fmt.Sprintf("account %q: missing record", name))
			continue
		}
		canonical, err := CanonicaliseAccount(name)
		if err != nil {
			problems = append(problems, fmt.Sprintf("account %q: %s", name, err))
			continue
		}
		if canonical != name {
			problems = append(problems, fmt.Sprintf("account %q: not canonical (want %q)", name, canonical))
		}
		// §4.12.1: a binding must name a character that exists
		// (§4.3 fail-closed — same shape as the dangling room checks).
		if acc.Character != "" {
			if _, ok := st.Characters[acc.Character]; !ok {
				problems = append(problems, fmt.Sprintf("account %q: character %q does not exist", name, acc.Character))
			}
			// One character binds at most one account; names are
			// already sorted, so the report is deterministic.
			if first, dup := boundBy[acc.Character]; dup {
				problems = append(problems, fmt.Sprintf("accounts %q and %q bind the same character %q", first, name, acc.Character))
			} else {
				boundBy[acc.Character] = name
			}
		}
	}

	rooms := map[string]bool{}
	chartypes := map[string]bool{}
	itemtypes := map[string]bool{}
	for _, r := range world.Rooms {
		rooms[r.ID] = true
	}
	for _, c := range world.Chartypes {
		chartypes[c.ID] = true
	}
	for _, it := range world.Itemtypes {
		itemtypes[it.ID] = true
	}

	charIDs := make([]string, 0, len(st.Characters))
	for id := range st.Characters {
		charIDs = append(charIDs, id)
	}
	sort.Strings(charIDs)
	for _, id := range charIDs {
		c := st.Characters[id]
		if c == nil {
			problems = append(problems, fmt.Sprintf("character %q: missing record", id))
			continue
		}
		if !rooms[c.Room] {
			problems = append(problems, fmt.Sprintf("character %q: room %q does not exist", id, c.Room))
		}
		// Players carry no chartype (§1.2: an instance of a player OR
		// of a chartype); charts must name one that exists.
		if c.Chartype != "" && !chartypes[c.Chartype] {
			problems = append(problems, fmt.Sprintf("character %q: chartype %q does not exist", id, c.Chartype))
		}
	}

	for _, it := range st.Items {
		if !itemtypes[it.Itemtype] {
			problems = append(problems, fmt.Sprintf("item %q: itemtype %q does not exist", it.ID, it.Itemtype))
		}
		if it.Room != "" && !rooms[it.Room] {
			problems = append(problems, fmt.Sprintf("item %q: room %q does not exist", it.ID, it.Room))
		}
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// bcryptHash and bcryptCompare wrap x/crypto/bcrypt (§5.3: hashing is
// the store's business).
func bcryptHash(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

func bcryptCompare(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// statePath is the fixed state.json location inside the data dir.
func (s *Store) statePath() string {
	return filepath.Join(s.dir, stateFile)
}
