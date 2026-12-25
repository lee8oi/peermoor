package engine

import (
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
)

// xpPerLevel is the §1.7 levelling step: level 2 at 20 XP, and the
// same 20 XP step repeats for every level after — so the next
// threshold from level L is L*20 (level 1 → 20, level 2 → 40, …;
// §6.2's state example ships level 1 / xp_next 20).
const xpPerLevel = 20

// Source serves the state-envelope seams (§4.4) from a Publisher's
// snapshot: Status and Safe for the browser state frame, and the F1
// character lookup the transports build their Observer from.
//
// Status takes the CHARACTER id (§4.4, F1) — the transports call it
// through Source once they have resolved the character. With no
// published snapshot the answers are the zero value and false.
type Source struct {
	pub *Publisher
}

// NewSource returns a Source reading from pub. A nil pub behaves like
// a publisher with no snapshot.
func NewSource(pub *Publisher) *Source { return &Source{pub: pub} }

func (s *Source) published() *Snapshot {
	if s == nil || s.pub == nil {
		return nil
	}
	return s.pub.Published()
}

// Status returns the character's visible condition (§6.2 state
// fields) from the published snapshot; unknown id or no snapshot is
// the zero Status.
func (s *Source) Status(charID string) render.Status {
	snap := s.published()
	if snap == nil {
		return render.Status{}
	}
	c, ok := snap.Characters[charID]
	if !ok {
		return render.Status{}
	}
	return render.Status{
		Name:   c.Name,
		Level:  c.Level,
		HP:     c.HP,
		MaxHP:  c.MaxHP,
		XP:     c.XP,
		NextXP: c.Level * xpPerLevel,
		Marks:  c.Marks,
	}
}

// Safe reports whether the room carries the safe flag, from the
// published snapshot's copied content rooms; no snapshot or unknown
// room is false (unsafe).
func (s *Source) Safe(room string) bool {
	snap := s.published()
	if snap == nil {
		return false
	}
	r, ok := snap.Rooms[room]
	return ok && r.Flags.Safe
}

// CharacterByAccount resolves an account to its bound player
// character — the F1 seam: transports build Observer{ID: char.ID,
// Name: char.Name}, never from the account name alone.
//
// It reads the §4.12.1 binding (Account.Character) from the published
// snapshot: the account's charID, then that character's record. An
// account with no binding, an unknown account, or a snapshot with no
// binding table resolves to not-found — correct until character
// creation lands (§4.12.2). The 020 name-equality stopgap is retired.
func (s *Source) CharacterByAccount(account string) (store.Character, bool) {
	snap := s.published()
	if snap == nil {
		return store.Character{}, false
	}
	charID, ok := snap.Bindings[account]
	if !ok || charID == "" {
		return store.Character{}, false
	}
	c, ok := snap.Characters[charID]
	if !ok || c.Guest {
		// §4.12.4: CharacterByAccount never sees guests — the
		// transport carries a guest's charID from the creation
		// intent. (A binding can only ever name a player character;
		// this guards the invariant.)
		return store.Character{}, false
	}
	return c, true
}
