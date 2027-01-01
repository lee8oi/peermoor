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
	// Mail is the D11a §4.2 mailbox: every player message in append
	// order (oldest first). Absent key decodes as empty; omitempty
	// keeps the v1 file shape unchanged when no mail exists.
	// Additive, v1 unchanged.
	Mail []MailMessage `json:"mail,omitempty"`
	// Doors is the D7a §4.15.7 door state: doorKey → "open" |
	// "closed"; an absent key — and an absent map — mean closed.
	// Additive, v1: an old state file decodes with nil = all closed.
	Doors map[string]string `json:"doors,omitempty"`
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
	// Away is the D2 §3.9 away message: optional, absent/empty =
	// not away. omitempty keeps the v1 file shape unchanged for
	// characters without one (§4.2).
	Away string `json:"away,omitempty"`
	// Description is the D3 §3.10 one-line character description:
	// optional, absent/empty = none. RP data only — no mechanic
	// reads it.
	Description string `json:"description,omitempty"`
	// Sdesc is the D12 §3.12 short description: optional, one line,
	// ≤ 80 bytes (cap enforced by the sdesc verb), absent/empty =
	// none. RP presentation only — read by the §5.5 listed form and
	// §3.3 target recognition; no other mechanic reads it (§4.2).
	Sdesc string `json:"sdesc,omitempty"`
	// Attributes is the D3 §3.10 attribute bag: optional, absent/
	// empty = none; key slug, value one line (§4.2 caps live in
	// the handler, not here).
	Attributes map[string]string `json:"attributes,omitempty"`
	// Hunger and Thirst are the D6a §4.15.4 counters: 0–100,
	// absent = 100. omitempty never writes 0 — a saved empty
	// counter reloads as absent and boots as 100 (the engine's
	// New applies the default); live 0s only arise from the clock.
	Hunger int `json:"hunger,omitempty"`
	Thirst int `json:"thirst,omitempty"`
	// LastPaged is the D9a char id of the character this one last
	// successfully paged; absent/empty = none (§4.2).
	LastPaged string `json:"last_paged,omitempty"`
	// PageBlocked is the D9b flag: true = refuses incoming pages;
	// absent/false = accepts pages (the default) (§4.2).
	PageBlocked bool `json:"page_blocked,omitempty"`
	// Channels is the D10a channel membership: channel id (slug,
	// content/channels.json) → per-membership title, empty = no
	// title. Absent/empty = in no channels. The title value is
	// reserved for D10b's speak render — D10a has no setter. Keys
	// are engine-joined; a stale key after content shrink is inert
	// (§4.2). Additive, v1 unchanged; an old state file decodes
	// with no memberships.
	Channels map[string]string `json:"channels,omitempty"`
	// Quests is the Q2b §4.2 quest state: quest id (content/
	// quests.json) → per-quest record. Absent map = no quest state;
	// NPCs never accept and carry no key. Abandon removes the key; a
	// repeatable re-accept rewrites the entry to accepted with
	// step/progress reset. Additive, v1 unchanged; an old state file
	// decodes with no quests (§9.2).
	Quests map[string]*QuestState `json:"quests,omitempty"`
	// Guest marks an ephemeral guest character (§4.12.4): runtime
	// only. json:"-" keeps the flag out of state.json — the §4.2
	// record shape stays exactly as documented — and Save omits whole
	// guest records (see Save), so a guest never reaches the file.
	Guest bool `json:"-"`
	// Online marks a live session on this record (T13): set by the
	// engine on Connect, cleared on disconnect — runtime-only like
	// Guest, json:"-" so state.json keeps the §4.2 shape (a reloaded
	// character boots offline). The room listing shows player records
	// only while online; NPC records (Chartype set) never carry a
	// session and always list.
	Online bool `json:"-"`
}

// QuestState is one character's per-quest record (§4.2, Q2b §9.2):
// status is QuestAccepted or QuestCompleted — the only two persisted
// statuses; availability is derived, never stored. Step is the current
// live step index and Progress the kills tallied toward the current
// kill step; both appear on accepted records only, absent = 0
// (omitempty: step 0 and progress 0 are never written), and a
// completed record carries status alone. There is no fail status:
// quests complete or are abandoned, never fail (owner 2026-12-28).
type QuestState struct {
	Status   string `json:"status"`             // QuestAccepted | QuestCompleted
	Step     int    `json:"step,omitempty"`     // current live step index; absent = 0
	Progress int    `json:"progress,omitempty"` // kills toward the current kill step; absent = 0
}

// The two persisted quest statuses (§4.2). Anything else in a state
// file fails closed at Load (validateState).
const (
	QuestAccepted  = "accepted"
	QuestCompleted = "completed"
)

// Item is one item instance: held (Holder set) or on the ground
// (Room set) (§4.2).
type Item struct {
	ID       string `json:"id"`
	Itemtype string `json:"itemtype"` // content slug
	Holder   string `json:"holder"`   // character id, item id (in a container); "" if on the ground
	Room     string `json:"room"`     // room slug; "" if held
	// Charges is the D6c §4.15.6 remaining uses of a charged item
	// instance. 0/absent = "not yet initialised": an omitempty int
	// cannot distinguish 0 from absent, and a spent item is removed
	// rather than stored at 0, so the read falls back to the
	// itemtype's charges. Ignored on any other item.
	Charges int `json:"charges,omitempty"`
	// Qty is the D13 §4.2 stack count (2026-12-29): absent = 1
	// (existing files decode unchanged; additive, v1 unchanged). A
	// pack entry with qty > 1 is that copy's carried supply; the
	// inventory line shows it in the §5.7 (xN) format. Values ≤ 1
	// are stored absent (omitempty) — the read normalises 0 to 1.
	Qty int `json:"qty,omitempty"`
}

// Notice is a looking-glass entry (§4.2, §7.7): state, never content.
type Notice struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Author string    `json:"author"`
	// AuthorName is the author's display name captured at post time
	// (T13): a guest's record dies with their session, but the
	// read-back keeps the name. Absent/empty on older notices — the
	// renderer then resolves Author against the snapshot (additive,
	// v1 unchanged; old state.json files simply lack the key).
	AuthorName string `json:"author_name,omitempty"`
	Text       string `json:"text"`
}

// MailMessage is one mailbox record (§4.2 D11a): id m_<16 hex>,
// from/to are character ids, subject non-empty ≤ 80 bytes, text
// single-line non-empty ≤ 480 bytes (no CR/LF), at RFC 3339, read
// false = unread (set by `mail read`). The caps live in the handler
// (§4.2), not here.
type MailMessage struct {
	ID      string    `json:"id"`
	From    string    `json:"from"`
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
	Read    bool      `json:"read"`
}

// MailCap is the §4.2 per-recipient mailbox cap: at most MailCap
// messages with the same `to` (D11a send refuses at the cap).
const MailCap = 50

// MailAtCap reports whether to's mailbox already holds MailCap
// messages (D11a: "Their mailbox is full."). Mail is a world field
// (§4.5): the handler runs on the tick goroutine, like every other
// Mail consumer.
func (st *State) MailAtCap(to string) bool {
	n := 0
	for _, m := range st.Mail {
		if m.To == to {
			n++
			if n >= MailCap {
				return true
			}
		}
	}
	return false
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
	questIDs := map[string]bool{}
	for _, r := range world.Rooms {
		rooms[r.ID] = true
	}
	for _, c := range world.Chartypes {
		chartypes[c.ID] = true
	}
	for _, it := range world.Itemtypes {
		itemtypes[it.ID] = true
	}
	for _, q := range world.Quests {
		questIDs[q.ID] = true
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
		// Q2b §4.2 quest keys fail closed like every other content
		// reference (§4.3): a quest id must exist in content, the
		// status must be one of the two persisted values, and
		// step/progress may never be negative. Deterministic order:
		// quest keys sorted.
		qids := make([]string, 0, len(c.Quests))
		for qid := range c.Quests {
			qids = append(qids, qid)
		}
		sort.Strings(qids)
		for _, qid := range qids {
			qs := c.Quests[qid]
			if qs == nil {
				problems = append(problems, fmt.Sprintf("character %q: quest %q: missing record", id, qid))
				continue
			}
			if !questIDs[qid] {
				problems = append(problems, fmt.Sprintf("character %q: quest %q does not exist", id, qid))
			}
			if qs.Status != QuestAccepted && qs.Status != QuestCompleted {
				problems = append(problems, fmt.Sprintf("character %q: quest %q: invalid status %q", id, qid, qs.Status))
			}
			if qs.Step < 0 || qs.Progress < 0 {
				problems = append(problems, fmt.Sprintf("character %q: quest %q: negative step/progress %d/%d",
					id, qid, qs.Step, qs.Progress))
			}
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
