package engine

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// voicePhase runs the D5 §4.15.3 NPC voice between the respawns and
// the patrol: (a) ambient cadence lines, (b) dialogue replies to this
// tick's player says. Both emit chat.spoken with the NPC as actor —
// no new event type (§2.4 stays 20), no state, no per-NPC bookkeeping
// (the ambient rotation is a pure function of Tick). Deterministic
// order: chartypes in content order, then NPC instances by character
// id ascending — the sight/patrol order. A dead or engaged NPC never
// speaks; a chart respawned earlier this tick may (respawn runs
// first). says is this tick's drained chat.spoken events in emission
// order, captured before any reply — so NPC speech never triggers
// dialogue. Returns the emitted events and whether anything fired.
func (e *Engine) voicePhase(says []event.Event) ([]event.Event, bool) {
	if e.world == nil {
		return nil, false
	}
	var evs []event.Event
	dirty := false

	// (a) ambient — due when Tick%every==0; line index
	// (Tick/every)%len(lines) continues exactly across restarts.
	for _, chart := range e.world.Chartypes { // content order
		amb := chart.Ambient
		if amb == nil || amb.Every <= 0 || len(amb.Lines) == 0 {
			continue // absent — silent (rule 9 refuses a malformed block)
		}
		if e.st.Tick%uint64(amb.Every) != 0 {
			continue
		}
		line := amb.Lines[(e.st.Tick/uint64(amb.Every))%uint64(len(amb.Lines))]
		for _, id := range e.voiceNPCs(chart.ID) { // id ascending
			npc := e.st.Characters[id]
			if !e.voiceReady(npc, id) || !e.voiceAudible(npc.Room) {
				continue
			}
			evs = append(evs, npcSpeech(npc, line))
		}
	}

	// (b) dialogue — first matching say per NPC per tick, in emission
	// order; only player says are listened to (an NPC actor never
	// triggers dialogue, and the replies are not in says anyway).
	for _, chart := range e.world.Chartypes { // content order
		if len(chart.Dialogue) == 0 {
			continue
		}
		for _, id := range e.voiceNPCs(chart.ID) { // id ascending
			npc := e.st.Characters[id]
			if !e.voiceReady(npc, id) {
				continue
			}
			for _, say := range says {
				if say.Type != event.TypeChatSpoken {
					continue
				}
				speaker, ok := e.st.Characters[say.Actor.ID]
				if !ok || speaker.Chartype != "" {
					continue // player says only (§4.15.3)
				}
				if say.Room != npc.Room {
					continue // matching is on the say's room (§4.15.3)
				}
				text, _ := say.Data["text"].(string)
				entry := matchDialogue(chart.Dialogue, text)
				if entry == nil {
					continue
				}
				evs = append(evs, npcSpeech(npc, entry.Response))
				// Q2b §9.2: this D5 reply is the accept channel (a
				// giver-chartype fire) and the talk trigger for the
				// speaker's accepted quests. Accept-without-events
				// still changes state, hence dirty.
				qevs, qdirty := e.questFireDialogue(speaker, chart.ID)
				evs = append(evs, qevs...)
				dirty = dirty || qdirty
				break // one reply per NPC per tick
			}
		}
	}
	return evs, len(evs) > 0 || dirty
}

// voiceNPCs returns the chartype's NPC instances by character id
// ascending (the §4.15.1/§4.15.2 order).
func (e *Engine) voiceNPCs(chartID string) []string {
	var ids []string
	for id, c := range e.st.Characters {
		if c.Chartype == chartID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// voiceReady is the shared D5 silence rule: alive and unengaged — a
// dead or fighting chart speaks nothing this tick.
func (e *Engine) voiceReady(npc *store.Character, id string) bool {
	return !npc.Dead && !e.engaged(id)
}

// voiceAudible reports whether the room holds at least one living
// player character (§4.15.3 — no ambient chatter into an empty room).
func (e *Engine) voiceAudible(room string) bool {
	for _, c := range e.st.Characters {
		if c.Chartype == "" && !c.Dead && c.Room == room {
			return true
		}
	}
	return false
}

// npcSpeech builds the D5 chat.spoken: actor the NPC's character Ref,
// room the NPC's room, data {text} — the same event a player's say
// emits (§2.4). The NPC has no session, so only the §5.6 third-person
// line `<name> says, "text"` is ever rendered.
func npcSpeech(npc *store.Character, text string) event.Event {
	return event.Event{
		Type:  event.TypeChatSpoken,
		Actor: refOf(npc),
		Room:  npc.Room,
		Data:  map[string]any{"text": text},
	}
}

// matchDialogue returns the first entry in list order with a keyword
// occurring in text as a case-insensitive whole word (§4.15.3):
// tokens are maximal runs of letters/digits — `toll` matches "Toll?"
// and "toll," but not "tollbooth".
func matchDialogue(entries []content.DialogueEntry, text string) *content.DialogueEntry {
	for i := range entries {
		for _, kw := range entries[i].Keywords {
			if hasWholeWord(text, kw) {
				return &entries[i]
			}
		}
	}
	return nil
}

// hasWholeWord reports whether word equals one of text's
// letters/digits tokens, case-insensitively.
func hasWholeWord(text, word string) bool {
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if strings.EqualFold(tok, word) {
			return true
		}
	}
	return false
}

// handleTalk wires `talk` and the parse-routed `ask <npc> about
// <topic>` form (C6 §3.2/§5.6, T09): resolve the target phrase
// against the room's other living characters under the C10 three-way
// rule (charNameHit — the same rule as resolveTarget and the
// handler-side twins), then run the D5 dialogue path synchronously —
// the same reply event and commission accept a matching `say` draws
// (voicePhase above), in the same order: npcSpeech first, then the
// quest fire. Bare `talk` takes the chartype's first dialogue entry
// (C6 gap: which entry a multi-entry chart answers is unspecified —
// simplest is list order; the shipped charts carry one); `ask` matches
// the topic by the D5 keyword rule, and an unmatched topic answers
// the nothing-to-say line (voice.go has no unknown-topic handling —
// T09 NOTES simplest). A dialogue-less target (no chartype, no
// dialogue entries) and an NPC that never speaks while engaged
// (voiceReady — the D5 silence rule) answer the same pinned line,
// templated with the display name minus its leading article (the §5.6
// gap — the broker pin reproduces byte-exact). Session refusals emit
// no event; the reply rides chat.spoken and the existing quest
// events — events stay 30.
func (e *Engine) handleTalk(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		return Outcome{Refusal: verbs.RefusalNoText} // defensive: the parser refuses bare
	}
	phrase, topic, hasTopic := verbs.SplitAskAbout(p.Text)
	if !hasTopic {
		phrase = p.Text
	}

	// Resolve the target: the room's other living characters under
	// charNameHit. Ambiguity lists each match's listed form (sdesc
	// when set, else display name) in listed-form CI order —
	// st.Characters is a map, so the sort keeps the refusal
	// deterministic (the lookCharacter pattern).
	type hit struct {
		ch     *store.Character
		listed string
	}
	var hits []hit
	for id, ch := range e.st.Characters {
		if id == c.ID || ch.Dead || ch.Room != c.Room {
			continue
		}
		if charNameHit(phrase, ch.Name) {
			listed := ch.Sdesc
			if listed == "" {
				listed = ch.Name
			}
			hits = append(hits, hit{ch: ch, listed: listed})
		}
	}
	switch len(hits) {
	case 0:
		return Outcome{Refusal: verbs.RefusalNoTarget}
	case 1:
		// unique target — continue below
	default:
		sort.Slice(hits, func(i, j int) bool {
			li, lj := strings.ToLower(hits[i].listed), strings.ToLower(hits[j].listed)
			if li != lj {
				return li < lj
			}
			return hits[i].listed < hits[j].listed
		})
		names := make([]string, len(hits))
		for i, h := range hits {
			names[i] = h.listed
		}
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}
	npc := hits[0].ch

	nothing := func() Outcome {
		return Outcome{Refusal: fmt.Sprintf(nothingToSayFmt, stripArticle(npc.Name))}
	}
	// The D5 silence rule: a dead or engaged NPC never speaks.
	if !e.voiceReady(npc, npc.ID) {
		return nothing()
	}
	chart := e.chartypeOf(npc)
	if chart == nil || len(chart.Dialogue) == 0 {
		return nothing()
	}
	var entry *content.DialogueEntry
	if hasTopic {
		entry = matchDialogue(chart.Dialogue, topic)
	} else {
		entry = &chart.Dialogue[0]
	}
	if entry == nil {
		return nothing()
	}
	// The reply and the commission accept, exactly as voicePhase
	// emits them for a matching say — npcSpeech first, then the quest
	// fire. The player's own chat.spoken is the only piece `talk`
	// does not reproduce.
	evs := []event.Event{npcSpeech(npc, entry.Response)}
	qevs, qdirty := e.questFireDialogue(c, chart.ID)
	evs = append(evs, qevs...)
	return Outcome{Events: evs, Dirty: qdirty}
}
