package engine

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/lee8oi/peermoor/internal/store"
)

// §4.12.2 creation refusals — the exact texts transports surface
// (the text flow re-prompts with them, the WS flow answers error
// frames with them).
const (
	// RefusalNameTaken: the name is already used by a live
	// character (case-insensitive, §1.3).
	RefusalNameTaken = "name taken"
	// RefusalInvalidName: the name fails the §4.12.2 grammar —
	// letters, digits and hyphen, 2–24, starting with a letter.
	RefusalInvalidName = "invalid character name"
)

// guestLetters is the §4.12.4 guest-name alphabet: guest-<4 letters>.
const guestLetters = "abcdefghijklmnopqrstuvwxyz"

// CreateCharacter queues the §4.12.2 creation intent: a new player
// character for account under name, bound to the account (§4.12.1).
// It returns (charID, "") on success, ("", refusal) with the §4.12.2
// refusal text, or ("", "") when the engine has stopped or the
// account does not exist. An account that is already bound gets its
// existing character back — a racing session created first (§4.12.6
// resolves the binding before creating).
//
// The account must be canonical (§4.9.6): transports canonicalise at
// the entry point. Like Connect, the intent runs on the tick
// goroutine (or inline when the loop is not running), and a queued
// call is answered only after that tick's publish — once it returns,
// the published snapshot includes the new character.
func (e *Engine) CreateCharacter(account, name string) (string, string) {
	r := e.createIntent(account, name, false)
	return r.charID, r.refusal
}

// CreateGuest queues the §4.12.4 ephemeral guest creation: a
// runtime-only character (never written to state.json, removed at
// Disconnect) in the Exchange. It returns (charID, name) — the
// transport carries the charID itself; CharacterByAccount never sees
// guests. ("", "") when the engine has stopped. Same queuing and
// publish rules as CreateCharacter.
func (e *Engine) CreateGuest() (string, string) {
	r := e.createIntent("", "", true)
	return r.charID, r.name
}

// createIntent is the shared plumbing behind CreateCharacter and
// CreateGuest: stop check, inline answer when the loop is not
// running, otherwise a queued intent answered from the tick.
func (e *Engine) createIntent(account, name string, guest bool) createReply {
	select {
	case <-e.stop:
		return createReply{}
	default:
	}
	if !e.started.Load() {
		r := e.createNow(account, name, guest)
		// Inline (no tick will publish): hand readers the snapshot
		// that includes the new character, matching the queued
		// answer-after-publish contract.
		e.pub.Publish(BuildSnapshot(e.st, e.world))
		return r
	}
	creply := make(chan createReply, 1)
	select {
	case e.submits <- submit{kind: submitCreate, account: account, name: name, guest: guest, creply: creply}:
	case <-e.stop:
		return createReply{}
	}
	select {
	case r := <-creply:
		return r
	case <-e.stop:
		return createReply{}
	}
}

// createNow runs one creation intent — on the tick goroutine when
// queued, on the caller's goroutine inline (the same rule as
// connectNow; the loop is not running in the inline case, so there is
// no concurrent tick to race).
func (e *Engine) createNow(account, name string, guest bool) createReply {
	if guest {
		id, gname := e.createGuestChar()
		return createReply{charID: id, name: gname}
	}
	// Already bound? A concurrent session for this account won the
	// race — hand back its character instead of a second one.
	if id, ok := e.st.Bindings()[account]; ok && id != "" {
		return createReply{charID: id}
	}
	name = foldASCIIName(name)
	if !validCharacterName(name) {
		return createReply{refusal: RefusalInvalidName}
	}
	if e.nameTaken(name) {
		return createReply{refusal: RefusalNameTaken}
	}
	id := e.newCharacterID()
	e.st.Characters[id] = &store.Character{
		ID: id, Name: name, Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
		Hunger: 100, Thirst: 100, // D6a §4.15.4 defaults
	}
	if _, err := e.st.BindCharacter(account, id); err != nil {
		// The account does not exist (never happens in the slice:
		// accounts are not deleted) — roll the character back; no
		// charID and no §4.12 refusal, so the caller fails the
		// session the way a Connect miss does.
		delete(e.st.Characters, id)
		return createReply{}
	}
	return createReply{charID: id}
}

// createGuestChar builds the §4.12.4 ephemeral guest: generated name,
// new id, the same stats as a new player, Guest true. It never binds
// an account and never marks the state dirty — guest records never
// reach state.json (Save hides them), so there is nothing to persist.
func (e *Engine) createGuestChar() (string, string) {
	var name string
	for {
		b := make([]byte, 4)
		for i := range b {
			b[i] = guestLetters[e.rng.IntN(len(guestLetters))]
		}
		name = "guest-" + string(b)
		if !e.nameTaken(name) {
			break
		}
	}
	id := e.newCharacterID()
	e.st.Characters[id] = &store.Character{
		ID: id, Name: name, Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
		Hunger: 100, Thirst: 100, // D6a §4.15.4 defaults
		Guest: true,
	}
	return id, name
}

// nameTaken reports whether any live character already carries the
// name (§1.3: unique among live characters, case-insensitive — guests
// and NPCs count).
func (e *Engine) nameTaken(name string) bool {
	for _, c := range e.st.Characters {
		if c != nil && strings.EqualFold(c.Name, name) {
			return true
		}
	}
	return false
}

// newCharacterID mints ch_<16 hex> (§4.12.2 pins crypto/rand),
// collision-checked against the live characters.
func (e *Engine) newCharacterID() string {
	for {
		var b [8]byte
		_, _ = rand.Read(b[:]) // crypto/rand never fails on this platform
		id := "ch_" + hex.EncodeToString(b[:])
		if _, ok := e.st.Characters[id]; !ok {
			return id
		}
	}
}

// newItemID mints it_<16 hex> (§4.14.2 — the item twin of ch_/n_),
// collision-checked against the live items.
func (e *Engine) newItemID() string {
	for {
		var b [8]byte
		_, _ = rand.Read(b[:]) // crypto/rand never fails on this platform
		id := "it_" + hex.EncodeToString(b[:])
		if e.itemByID(id) == nil {
			return id
		}
	}
}

// newSeedItemID is the boot-time twin of newItemID for M5 Item 0's
// seedRoomItems: same it_<16 hex> shape (§4.14.2), collision-checked
// against the state's live items — it runs inside New, before the
// engine (and its RNG) exists.
func newSeedItemID(st *store.State) string {
	for {
		var b [8]byte
		_, _ = rand.Read(b[:])
		id := "it_" + hex.EncodeToString(b[:])
		free := true
		for i := range st.Items {
			if st.Items[i].ID == id {
				free = false
				break
			}
		}
		if free {
			return id
		}
	}
}

// foldASCIIName lower-cases A–Z in place (the §4.12.2 grammar is
// ASCII; non-ASCII bytes pass through and fail validation). Storage
// stays lowercase, matching §5.4's "names are lowercase display
// names"; mirrors how accounts canonicalise (§4.9.6). Flagged: §4.12.2
// did not pin case handling — strict refusal of capitals would also
// satisfy the grammar.
func foldASCIIName(name string) string {
	b := []byte(name)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// validCharacterName is the §4.12.2 grammar after folding: letters,
// digits and hyphen, 2–24 bytes, starting with a letter.
func validCharacterName(name string) bool {
	if len(name) < 2 || len(name) > 24 {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-':
		default:
			return false
		}
	}
	return true
}
