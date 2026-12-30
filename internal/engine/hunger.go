package engine

import "github.com/lee8oi/peermoor/internal/event"

// hungerClockEnabled gates the entire hunger phase in Step (D1,
// design/peermoor/hunger-thirst-disable.md): while false no counter
// decrements and no starvation hp-drain runs; status also hides the
// Hunger/Thirst line (D2). Re-enable = flip to true, restore the §5.7
// line gate and the enabled-path clock tests (checklist: card D5).
const hungerClockEnabled = false

// hungerPhase walks the D6a §4.15.4 clock: on ticks where
// Tick%600 == 0 every living player character (chartype "") loses
// 1 hunger and 1 thirst, floored at 0; while either counter is 0 the
// character also loses 1 hp on the same cadence, floored at 1 —
// starvation never kills and never triggers a respawn. NPCs are never
// ticked (they keep their boot default of 100). The cadence is
// derived from the tick, not a counter, so a restart continues it
// exactly. No event: a change marks the tick dirty so the save keeps
// the counters, but nothing is emitted, nothing is seq-stamped.
func (e *Engine) hungerPhase() ([]event.Event, bool) {
	if e.st.Tick%600 != 0 {
		return nil, false
	}
	changed := false
	for _, c := range e.st.Characters {
		if c.Chartype != "" || c.Dead {
			continue // players only, living only (§4.15.4)
		}
		if c.Hunger > 0 {
			c.Hunger--
			changed = true
		}
		if c.Thirst > 0 {
			c.Thirst--
			changed = true
		}
		if (c.Hunger == 0 || c.Thirst == 0) && c.HP > 1 {
			c.HP--
			changed = true
		}
	}
	return nil, changed
}
