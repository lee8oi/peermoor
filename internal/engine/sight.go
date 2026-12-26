package engine

// §4.15 chart behaviour: `aggressive` attacks on sight (E1) and
// `schedule` patrol steps (E2). Both phases run inside Step and
// return events for the tick's seq-stamp; neither delivers §5.5
// lines (session-only — an NPC-initiated fight's defender line is
// the renderer's §5.6 subject view, not a session block).

import (
	"slices"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
)

// sightPhase opens NPC-initiated fights (§4.15.1): an alive,
// unengaged character of an aggressive chartype with damage > 0
// starts a fight with a living player (Chartype == "") in the same
// non-safe room who is itself unengaged. Deterministic order:
// chartypes in content order, then characters by id ascending; each
// NPC opens at most one fight per tick and, when its first eligible
// player is already engaged, tries the next. The engagement itself
// is startCombat's — it refuses participants already fighting, so
// this phase never bypasses it. Runs between the drain and the
// combat rounds: a fight opened on tick T has its first round on
// tick T+CombatRoundTicks (§4.9.3).
func (e *Engine) sightPhase() ([]event.Event, bool) {
	if e.world == nil {
		return nil, false
	}
	var evs []event.Event
	for _, chart := range e.world.Chartypes { // content order
		if !chart.Aggressive || chart.Damage <= 0 {
			continue // damage 0 starts nothing (§4.15.1)
		}
		var npcs []string
		for id, c := range e.st.Characters {
			if c.Chartype == chart.ID && !c.Dead && !e.engaged(id) {
				npcs = append(npcs, id)
			}
		}
		slices.Sort(npcs)
		for _, npcID := range npcs {
			npc := e.st.Characters[npcID]
			if e.safeRoom(npc.Room) {
				continue // never in a safe room (§4.15.1)
			}
			var players []string
			for id, c := range e.st.Characters {
				// Players only — NPCs never attack NPCs.
				if c.Chartype != "" || c.Dead || c.Room != npc.Room || e.engaged(id) {
					continue
				}
				players = append(players, id)
			}
			slices.Sort(players)
			for _, pid := range players {
				if opened := e.startCombat(npcID, pid); len(opened) > 0 {
					evs = append(evs, opened...)
					break // one fight per NPC per tick
				}
			}
		}
	}
	return evs, len(evs) > 0
}

// patrolPhase steps each scheduled chart one room (§4.15.2): on
// ticks where Tick%PatrolTicks == 0, chartypes in content order
// then character id ascending, announced exits only. The current
// room must appear in the schedule (else the chart stays put), the
// next entry wraps last → first, and neither a dead nor an engaged
// chart steps — an engaged one holds position for the tick (task
// 043: a fighting mob does not walk away mid-fight; the next
// cadence tick after the fight ends steps as usual). The move
// emits the same room.left + room.entered pair a player move does;
// no §5.5 block follows — session-only lines have no session here.
// The room change rides the normal commit path, so a restart
// resumes the chart wherever state.json holds it.
func (e *Engine) patrolPhase() ([]event.Event, bool) {
	if e.world == nil || e.st.Tick%PatrolTicks != 0 {
		return nil, false
	}
	var evs []event.Event
	for _, chart := range e.world.Chartypes { // content order
		if len(chart.Schedule) == 0 {
			continue // empty schedule = stationary (§4.15.2)
		}
		var ids []string
		for id, c := range e.st.Characters {
			if c.Chartype == chart.ID && !c.Dead && !e.engaged(id) {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids {
			c := e.st.Characters[id]
			idx := slices.Index(chart.Schedule, c.Room)
			if idx < 0 {
				continue // room not in the schedule: stay put
			}
			next := chart.Schedule[(idx+1)%len(chart.Schedule)]
			if next == c.Room {
				continue // single-entry loop: nowhere to step
			}
			dir, ok := e.announcedDir(c.Room, next)
			if !ok {
				continue // validation guarantees one; hand-edited state stays put
			}
			from := c.Room
			c.Room = next
			evs = append(evs,
				event.Event{
					Type:  event.TypeRoomLeft,
					Actor: refOf(c),
					Room:  from,
					Data:  map[string]any{"to": next, "direction": dir},
				},
				event.Event{
					Type:  event.TypeRoomEntered,
					Actor: refOf(c),
					Room:  next,
					Data:  map[string]any{"from": from, "direction": dir},
				},
			)
		}
	}
	return evs, len(evs) > 0
}

// engaged reports whether the character is in a live engagement
// (§4.9.2) — the sight phase's eligibility scan; startCombat remains
// the authority at open time.
func (e *Engine) engaged(id string) bool {
	for _, eng := range e.combat {
		if eng.attacker == id || eng.defender == id {
			return true
		}
	}
	return false
}

// announcedDir returns the direction of the announced exit from → to
// (§4.15.2 patrol moves follow announced exits only).
func (e *Engine) announcedDir(from, to string) (string, bool) {
	if e.world == nil {
		return "", false
	}
	for i := range e.world.Rooms {
		rm := e.world.Rooms[i]
		if rm.ID != from {
			continue
		}
		for _, x := range rm.Exits {
			if x.State == content.Announced && x.Target == to {
				return string(x.Direction), true
			}
		}
		return "", false
	}
	return "", false
}
