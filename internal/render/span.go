package render

import (
	"strings"

	"github.com/lee8oi/peermoor/internal/event"
)

// C9 character kinds — the shared vocabulary of the snapshot's
// classification (engine CharKind), the line spans below and the
// transport's chip payload (T19).
const (
	KindHostile = "hostile"
	KindNPC     = "npc"
	KindPlayer  = "player"
)

// Span is T19's optional name highlight on one rendered line: a
// half-open [Start, End) character-offset range into the line's FINAL
// text and the C9 kind of the name inside it. Spans ride the
// WebSocket line payloads only; the text port writes the same lines
// with no attachment (T19 item 5). Clients that ignore a span render
// the line's plain text unchanged.
type Span struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Kind  string `json:"kind"`
}

// kindSource is the optional snapshot extension that classifies a
// character id by C9 kind (engine.RenderView implements it). A
// snapshot without it produces no spans — the plain line stands.
type kindSource interface {
	CharKind(id string) string
}

// charKindOf resolves ref's C9 kind through the snapshot's optional
// kindSource; "" means "cannot classify" and no span is emitted.
// Non-character refs (rooms, system) never span.
func charKindOf(snap Snapshot, ref event.Ref) string {
	if ref.ID == "" || (ref.Kind != "" && ref.Kind != event.KindCharacter) {
		return ""
	}
	ks, ok := snap.(kindSource)
	if !ok {
		return ""
	}
	switch k := ks.CharKind(ref.ID); k {
	case KindHostile, KindNPC, KindPlayer:
		return k
	}
	return ""
}

// EventSpans returns the T19 name spans parallel to lines — the
// output of Lines for the same event and observer. Coverage is the
// three accept classes only: arrivals/departures (session connect and
// disconnect, room entered and left, the respawn appear) and combat
// lines (started, damage, miss, ended, plus the others' death line);
// every other class yields nil entries (first cut, T19 NOTES).
// Offsets are computed from the same pieces Lines joins and verified
// against the final text — a mismatch yields no span for that line,
// never a wrong range. Returns nil when no line carries a span.
func EventSpans(ev event.Event, obs Observer, snap Snapshot, lines []string) [][]Span {
	if len(lines) == 0 {
		return nil
	}
	second := obs.ID != "" && obs.ID == recipient(ev)
	var out [][]Span
	set := func(i int, sp []Span) {
		if len(sp) == 0 {
			return
		}
		if out == nil {
			out = make([][]Span, len(lines))
		}
		out[i] = sp
	}
	// pair spans a third-person "A … B …" line: A at the head, B at
	// the offset after sep (the exact piece Lines joined).
	pair := func(line string, a event.Ref, sep string, b event.Ref) []Span {
		off := len(a.Name) + len(sep)
		sp := leadSpan(line, a, snap)
		sp = append(sp, midSpan(line, off, b, snap)...)
		return sp
	}

	switch ev.Type {
	case event.TypeSessionConnected:
		if !second {
			set(0, leadSpan(lines[0], ev.Actor, snap))
		}
	case event.TypeSessionDisconnected:
		if !second {
			set(0, leadSpan(lines[0], ev.Actor, snap))
		}
	case event.TypeRoomEntered:
		if !second { // "You …" lines name no other character
			set(0, leadSpan(lines[0], ev.Actor, snap))
		}
	case event.TypeRoomLeft:
		if !second {
			set(0, leadSpan(lines[0], ev.Actor, snap))
		}
	case event.TypeCharacterRespawned:
		if !second {
			set(0, leadSpan(lines[0], ev.Subject, snap))
		}
	case event.TypeCombatStarted:
		switch {
		case second: // "You start clearing <subject>."
			set(0, midSpan(lines[0], len("You start clearing "), ev.Subject, snap))
		case obs.ID != "" && obs.ID == ev.Subject.ID: // "<actor> starts a scuffle with you."
			set(0, leadSpan(lines[0], ev.Actor, snap))
		default: // "<actor> starts a scuffle with <subject>."
			set(0, pair(lines[0], ev.Actor, " starts a scuffle with ", ev.Subject))
		}
	case event.TypeCombatDamage:
		if second { // "You nudge <subject> for N. (HP …)"
			set(0, midSpan(lines[0], len("You nudge "), ev.Subject, snap))
		} else { // "<actor> nudges <subject> for N."
			set(0, pair(lines[0], ev.Actor, " nudges ", ev.Subject))
		}
	case event.TypeCombatMiss:
		if second { // "You miss <subject>."
			set(0, midSpan(lines[0], len("You miss "), ev.Subject, snap))
		} else { // "<actor> misses <subject>."
			set(0, pair(lines[0], ev.Actor, " misses ", ev.Subject))
		}
	case event.TypeCombatEnded:
		if !second { // "You break off." names nobody
			set(0, leadSpan(lines[0], ev.Actor, snap))
		}
	case event.TypeCharacterDied:
		// Third-person views lead with the subject's name ("<name>
		// is knocked offline …" / the generic "<name> is cleared.");
		// the per-pest finishing lines and both You-line views name
		// no ref at that offset — leadSpan's text check omits them.
		if !second {
			set(0, leadSpan(lines[0], ev.Subject, snap))
		}
	}
	return out
}

// AlsoHereSpans returns the T19 spans for one final Also-here line:
// each comma-separated listed form matched against chars — the room's
// occupants as the snapshot reports them (kinds included) — by its
// D12 listed form (sdesc when set, else display name). A segment
// matching no occupant, or an occupant with no classifiable kind,
// carries no span; the line text itself is never touched. Offsets
// track the join exactly, so a skipped segment never shifts the ones
// after it.
func AlsoHereSpans(line string, chars []Character) []Span {
	if len(chars) == 0 || !strings.HasPrefix(line, alsoHerePrefix) {
		return nil
	}
	body := strings.TrimSuffix(strings.TrimPrefix(line, alsoHerePrefix), ".")
	if body == "" {
		return nil
	}
	// Listed forms are unique among live characters (§1.3); map each
	// to its kind. A form that appears twice keeps the last kind —
	// indistinguishable in the line either way.
	byListed := make(map[string]string, len(chars))
	for _, c := range chars {
		listed := c.Name
		if c.Sdesc != "" {
			listed = c.Sdesc
		}
		if listed != "" && c.Kind != "" {
			byListed[listed] = c.Kind
		}
	}
	if len(byListed) == 0 {
		return nil
	}
	off := len(alsoHerePrefix)
	var out []Span
	for i, seg := range strings.Split(body, ", ") {
		if i > 0 {
			off += 2 // ", " — the join RoomBlock used
		}
		if kind, ok := byListed[seg]; ok && seg != "" {
			out = append(out, Span{Start: off, End: off + len(seg), Kind: kind})
		}
		off += len(seg)
	}
	return out
}

// leadSpan spans ref's name at the head of line (third-person lines
// open with it); nil when the text or the kind does not line up.
func leadSpan(line string, ref event.Ref, snap Snapshot) []Span {
	kind := charKindOf(snap, ref)
	if kind == "" || ref.Name == "" || !strings.HasPrefix(line, ref.Name) {
		return nil
	}
	return []Span{{Start: 0, End: len(ref.Name), Kind: kind}}
}

// midSpan spans ref's name at offset off in line; nil when the text
// there does not match or the kind does not resolve.
func midSpan(line string, off int, ref event.Ref, snap Snapshot) []Span {
	kind := charKindOf(snap, ref)
	if kind == "" || ref.Name == "" || off < 0 || off+len(ref.Name) > len(line) {
		return nil
	}
	if line[off:off+len(ref.Name)] != ref.Name {
		return nil
	}
	return []Span{{Start: off, End: off + len(ref.Name), Kind: kind}}
}
