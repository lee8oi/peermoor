// Quest state machine (Q2b §9.2): the four step triggers, the
// accept → progress → complete/abandon lifecycle, the engine cap of
// 3, and the §4.2 `quests` map writes. Everything here is passive
// observation of engine-seen events — no timers, no scripts, no fail
// path (owner confirmed 2026-12-28: quests never fail).
//
// Transition points: 076 attached the four quest events at their
// marked points. quest.accepted / quest.step_advanced /
// quest.completed are built inside the transition helpers and flow
// out through their ([]event.Event, bool) returns into each call
// site's phase event slice (drain handlers → out.Events, fightRound
// → evs, voicePhase → evs). quest.abandoned is emitted by the
// `abandon` verb (handleAbandon) after questAbandon returns true.
// Counts after 075: 40 verbs, 30 event types.
package engine

import (
	"fmt"
	"strings"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// QuestCap is the §9.2 lifecycle 2 active cap: at most QuestCap
// accepted quests per character — an engine rule in the mail-cap
// class, not a content field. Completed quests never count; at the
// cap further accepts do nothing and the available quests stay
// available.
const QuestCap = 3

// questCtx carries a trigger through a cascade. Only a D5 dialogue
// reply creates one (talk needs the reply's authorship and chartype,
// §9.2); every other cascade passes nil, so a talk step never fires
// off a room enter, a kill or a pack mutation.
type questCtx struct {
	speaker  string // the player char id whose say drew the reply
	chartype string // the replying NPC's chartype
}

// stepCount is a step's target count: the authored count on kill and
// acquire, the §9.2 default of 1 otherwise (and on an authored 1).
func stepCount(s content.QuestStep) int {
	if s.Count != nil && *s.Count > 0 {
		return *s.Count
	}
	return 1
}

// holdCount is the live acquire predicate: units of itemtype held
// directly by charID (§4.2 pack = items whose holder is the
// character). D13: a stack counts as its quantity — a stack of 5
// satisfies count 5 (§9.2 reads quantity-friendly; no §9 change).
// The pack is the truth — there is no stored acquire counter (§9.2).
func (e *Engine) holdCount(charID, itemtype string) int {
	n := 0
	for i := range e.st.Items {
		it := &e.st.Items[i]
		if it.Holder == charID && it.Itemtype == itemtype {
			n += qtyOf(it)
		}
	}
	return n
}

// acceptedCount is the character's live accepted entries — the count
// the §9.2 cap applies against.
func acceptedCount(c *store.Character) int {
	n := 0
	for _, qs := range c.Quests {
		if qs != nil && qs.Status == store.QuestAccepted {
			n++
		}
	}
	return n
}

// questAvailable is the derived availability rule (§9.2 lifecycle):
// not accepted, and not (completed and not repeatable). Never
// stored — availability is a pure function of the entry + content.
func questAvailable(c *store.Character, q *content.Quest) bool {
	qs, ok := c.Quests[q.ID]
	if !ok || qs == nil {
		return true
	}
	if qs.Status == store.QuestAccepted {
		return false
	}
	return q.Repeatable // completed: available again only if repeatable
}

// stepFires evaluates one step at a cascade point (§9.2 cascade on
// accept and on every step advance): goto by standing in the target
// room, acquire by the live pack predicate, talk only against the
// reply's ctx (authorship + chartype). A kill step never fires here —
// it advances only from questFireKill's fresh killing blow, so one
// event advances a given step at most once.
func (e *Engine) stepFires(c *store.Character, s content.QuestStep, ctx *questCtx) bool {
	switch s.Kind {
	case content.StepGoto:
		return c.Room == s.Target
	case content.StepAcquire:
		return e.holdCount(c.ID, s.Target) >= stepCount(s)
	case content.StepTalk:
		return ctx != nil && ctx.speaker == c.ID && ctx.chartype == s.Target
	default: // StepKill and any defensive unknown kind
		return false
	}
}

// questAdvance steps the quest forward from a satisfied current step
// and cascades (§9.2): the new current step is evaluated immediately,
// chaining until a step does not fire or the quest completes. The
// caller has already established satisfaction (a firing trigger or
// kill progress at count). Returns the transition events — empty in
// 073 — and always true (the record changed).
func (e *Engine) questAdvance(c *store.Character, q *content.Quest, qs *store.QuestState, ctx *questCtx) ([]event.Event, bool) {
	var evs []event.Event
	for {
		qs.Step++
		qs.Progress = 0 // progress drops off on every advance (§9.2)
		if qs.Step >= len(q.Steps) {
			// §9.2 lifecycle 4: status → completed, reward paid on
			// the same transition, step/progress drop off (a
			// completed entry carries status alone).
			c.Quests[q.ID] = &store.QuestState{Status: store.QuestCompleted}
			if q.Reward != nil {
				c.Marks += q.Reward.Marks
			}
			// quest.completed {quest, name, marks when a reward
			// is present} — audience actor, data baked at emit
			// (§9.3). The §9.3 emission map: the final advance
			// emits completed only, never step_advanced alongside.
			data := map[string]any{"quest": q.ID, "name": q.Name}
			if q.Reward != nil {
				data["marks"] = q.Reward.Marks
			}
			evs = append(evs, event.Event{
				Type:  event.TypeQuestCompleted,
				Actor: refOf(c),
				Data:  data,
			})
			return evs, true
		}
		// quest.step_advanced {quest, name, step (the new 0-based
		// index)} — audience actor, data baked at emit (§9.3);
		// only a non-final advance emits it (§9.3 emission map).
		evs = append(evs, event.Event{
			Type:  event.TypeQuestStepAdvanced,
			Actor: refOf(c),
			Data:  map[string]any{"quest": q.ID, "name": q.Name, "step": qs.Step},
		})
		if !e.stepFires(c, q.Steps[qs.Step], ctx) {
			return evs, true // cascade stops: the step does not fire
		}
	}
}

// questAccept writes the accepted record (fresh or a repeatable
// re-accept — both reset step and progress to the start, §9.2
// lifecycle 4) and runs the accept-time cascade with the dialogue
// ctx, so a character who already stands in the target room or
// already holds the item chains forward in the same moment.
func (e *Engine) questAccept(c *store.Character, q *content.Quest, ctx *questCtx) ([]event.Event, bool) {
	if c.Quests == nil {
		c.Quests = map[string]*store.QuestState{}
	}
	qs := &store.QuestState{Status: store.QuestAccepted} // step 0, progress 0 (omitempty)
	c.Quests[q.ID] = qs
	// quest.accepted {quest, name} — audience actor, data baked at
	// emit (§9.3). A repeatable re-accept emits it again (fresh
	// state); at the cap the caller never reaches here.
	evs := []event.Event{{
		Type:  event.TypeQuestAccepted,
		Actor: refOf(c),
		Data:  map[string]any{"quest": q.ID, "name": q.Name},
	}}
	if len(q.Steps) > 0 && e.stepFires(c, q.Steps[0], ctx) {
		more, _ := e.questAdvance(c, q, qs, ctx)
		evs = append(evs, more...)
	}
	return evs, true
}

// questFireEnter is the goto trigger (§9.2): a successful go/flee
// moved the character — a room.entered for this actor, drain phase.
// Respawn placement never reaches here (character.respawned is not
// room.entered: dying is not arriving).
func (e *Engine) questFireEnter(c *store.Character) ([]event.Event, bool) {
	if e.world == nil || len(c.Quests) == 0 {
		return nil, false
	}
	var evs []event.Event
	dirty := false
	for i := range e.world.Quests { // content order
		q := &e.world.Quests[i]
		qs, ok := c.Quests[q.ID]
		if !ok || qs == nil || qs.Status != store.QuestAccepted || qs.Step >= len(q.Steps) {
			continue
		}
		s := q.Steps[qs.Step]
		if s.Kind != content.StepGoto || c.Room != s.Target {
			continue
		}
		more, _ := e.questAdvance(c, q, qs, nil)
		evs = append(evs, more...)
		dirty = true
	}
	return evs, dirty
}

// questFireKill is the kill trigger (§9.2): a chart died whose killer
// is this character — combat phase, credit the killer alone (§4.9.2,
// no party, no assist share). progress += 1 until count; a victim
// with no chartype (a player) matches no step target.
func (e *Engine) questFireKill(killer, victim *store.Character) ([]event.Event, bool) {
	if e.world == nil || len(killer.Quests) == 0 || victim.Chartype == "" {
		return nil, false
	}
	var evs []event.Event
	dirty := false
	for i := range e.world.Quests { // content order
		q := &e.world.Quests[i]
		qs, ok := killer.Quests[q.ID]
		if !ok || qs == nil || qs.Status != store.QuestAccepted || qs.Step >= len(q.Steps) {
			continue
		}
		s := q.Steps[qs.Step]
		if s.Kind != content.StepKill || s.Target != victim.Chartype {
			continue
		}
		qs.Progress++ // the live counter; no event until a step advances
		dirty = true
		if qs.Progress >= stepCount(s) {
			// The step is satisfied: advance and cascade. ctx is
			// nil — this kill is consumed; a new kill step starts
			// at 0 and waits for its own blow.
			more, _ := e.questAdvance(killer, q, qs, nil)
			evs = append(evs, more...)
		}
	}
	return evs, dirty
}

// questFirePack is the acquire trigger's drain-side hook (§9.2): the
// pack mutated (get / put / use / sell / buy) — re-check the live
// predicate on the current step. Decreases can never newly satisfy
// it; the re-check after every listed mutation keeps the predicate
// honest in one place. A satisfied step advances and cascades.
func (e *Engine) questFirePack(char *store.Character) ([]event.Event, bool) {
	if e.world == nil || len(char.Quests) == 0 {
		return nil, false
	}
	var evs []event.Event
	dirty := false
	for i := range e.world.Quests { // content order
		q := &e.world.Quests[i]
		qs, ok := char.Quests[q.ID]
		if !ok || qs == nil || qs.Status != store.QuestAccepted || qs.Step >= len(q.Steps) {
			continue
		}
		s := q.Steps[qs.Step]
		if s.Kind != content.StepAcquire || e.holdCount(char.ID, s.Target) < stepCount(s) {
			continue
		}
		more, _ := e.questAdvance(char, q, qs, nil)
		evs = append(evs, more...)
		dirty = true
	}
	return evs, dirty
}

// questFireDialogue is the accept channel and the talk trigger (§9.2):
// one D5 keyword reply — an NPC of chartype `giver` answering
// `speaker`'s say in the voice phase. First the accept pass: every
// available quest of that giver, in content/quests.json order,
// stopping at the active cap (at the cap further accepts do nothing;
// completed quests never count). Then the talk pass over the
// speaker's accepted quests, so a quest completed by this reply is
// not re-accepted until a later fire (§9.2 example 2). Authorship is
// structural: only the speaker whose say drew the reply runs.
func (e *Engine) questFireDialogue(speaker *store.Character, giver string) ([]event.Event, bool) {
	if e.world == nil {
		return nil, false
	}
	ctx := &questCtx{speaker: speaker.ID, chartype: giver}
	var evs []event.Event
	dirty := false

	// Accept pass (content order, cap 3).
	for i := range e.world.Quests {
		q := &e.world.Quests[i]
		if q.Giver != giver {
			continue
		}
		if acceptedCount(speaker) >= QuestCap {
			break // stopping at the active cap (§9.2 lifecycle 1)
		}
		if !questAvailable(speaker, q) {
			continue
		}
		more, _ := e.questAccept(speaker, q, ctx)
		evs = append(evs, more...)
		dirty = true
	}

	// Talk pass (content order): the reply itself advances a current
	// talk step targeting this chartype (§9.2 talk row).
	for i := range e.world.Quests {
		q := &e.world.Quests[i]
		qs, ok := speaker.Quests[q.ID]
		if !ok || qs == nil || qs.Status != store.QuestAccepted || qs.Step >= len(q.Steps) {
			continue
		}
		s := q.Steps[qs.Step]
		if s.Kind != content.StepTalk || s.Target != giver {
			continue
		}
		more, _ := e.questAdvance(speaker, q, qs, ctx)
		evs = append(evs, more...)
		dirty = true
	}
	return evs, dirty
}

// questAbandon is the §9.2 lifecycle 5 state effect: the accepted
// entry is removed — the quest returns to available, the cap slot is
// freed, all progress is lost (no partial recovery). A completed
// entry is never abandonable (terminal / re-accept rules stand) and
// an unknown key is a no-op. Returns whether an entry was removed.
// State only — the `abandon` verb (handleAbandon) calls this and, on
// true, emits quest.abandoned (audience actor, §9.3): the verb's
// output is that event alone, no separate session line.
func (e *Engine) questAbandon(c *store.Character, questID string) bool {
	qs, ok := c.Quests[questID]
	if !ok || qs == nil || qs.Status != store.QuestAccepted {
		return false
	}
	delete(c.Quests, questID)
	return true
}

// handleAbandon wires the `abandon` verb (Q3a §9.3, Q3b §5.6): the
// phrase matches the actor's accepted quests (§4.2 `quests`) by
// unique case-insensitive prefix on content name or id, in content
// order. Completed quests are never in the pool, so a completed
// quest's name is simply no match. The bare form never reaches here
// — the parser refuses it (verbs.RefusalNoText). Success = key
// removal (questAbandon) + quest.abandoned emitted (audience actor,
// data baked at emit): the rendered event line is the confirmation,
// no separate session line.
func (e *Engine) handleAbandon(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	if p.Text == "" {
		return Outcome{Refusal: verbs.RefusalNoText} // defensive: the parser refuses bare
	}
	// Pool: the accepted entries only, content order (§9.2 order of
	// the emission map's world scan).
	type cand struct{ id, name string }
	var pool []cand
	if e.world != nil {
		for i := range e.world.Quests {
			q := &e.world.Quests[i]
			if qs, ok := c.Quests[q.ID]; ok && qs != nil &&
				qs.Status == store.QuestAccepted {
				pool = append(pool, cand{id: q.ID, name: q.Name})
			}
		}
	}
	if len(pool) == 0 {
		return Outcome{Refusal: refusalNoCommissions}
	}
	low := strings.ToLower(p.Text)
	var matches []cand
	for _, cd := range pool {
		if strings.HasPrefix(strings.ToLower(cd.name), low) ||
			strings.HasPrefix(strings.ToLower(cd.id), low) {
			matches = append(matches, cd)
		}
	}
	switch len(matches) {
	case 0:
		return Outcome{Refusal: refusalNoCommission}
	case 1:
		// unique match — abandon it below
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.name
		}
		return Outcome{Refusal: fmt.Sprintf(verbs.RefusalAmbiguousFmt, strings.Join(names, ", "))}
	}
	target := matches[0]
	if !e.questAbandon(c, target.id) {
		// Defensive: the pool was read from the same accepted state
		// the helper re-checks, on the same tick goroutine.
		return Outcome{Refusal: refusalNoCommission}
	}
	return Outcome{Events: []event.Event{{
		Type:  event.TypeQuestAbandoned,
		Actor: refOf(c),
		Data:  map[string]any{"quest": target.id, "name": target.name},
	}}}
}

// handleQuests wires `quests` (alias `commissions`, C6 §3.2/§5.6,
// T09): lists the actor's accepted commissions in content order, one
// line each — the commission's name and its next step. The §5.6
// listing format is unspecified (gap reported), so the simplest
// `name — next step` form stands, the step rendered as authored
// (`<kind> <target>`, save a kill step's display: "Clear <target>").
// None accepted answers the pinned empty line
// (the no-mail / no-channels empty-list precedent: a session line, no
// event). Completed quests never list — the filter is status
// accepted. Extra words never reach here: the parser refuses them
// (ArgShape none).
func (e *Engine) handleQuests(charID string, p verbs.Parsed) Outcome {
	c, out := e.requireActor(charID)
	if c == nil {
		return out
	}
	var lines []string
	if e.world != nil {
		for i := range e.world.Quests { // content order
			q := &e.world.Quests[i]
			qs, ok := c.Quests[q.ID]
			if !ok || qs == nil || qs.Status != store.QuestAccepted ||
				qs.Step >= len(q.Steps) {
				continue
			}
			s := q.Steps[qs.Step]
			// S2 display: a kill step reads "Clear <target>"; every
			// other kind stays `<kind> <target>` (data unchanged).
			if s.Kind == content.StepKill {
				lines = append(lines, fmt.Sprintf("%s — Clear %s", q.Name, s.Target))
				continue
			}
			lines = append(lines, fmt.Sprintf("%s — %s %s", q.Name, s.Kind, s.Target))
		}
	}
	if len(lines) == 0 {
		return Outcome{Lines: []string{noCommissionsLine}}
	}
	return Outcome{Lines: lines}
}
