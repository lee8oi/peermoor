package engine

import "github.com/lee8oi/peermoor/internal/event"

// Passive player regen (task 142): a living player who has neither
// dealt nor taken combat damage for regenOutTicks (10 s × 10 Hz) and
// is not currently engaged heals regenCadenceTicks apart (5 s × 10
// Hz). The heal is ceil(pct% of MaxHP), never less than 1, clamped
// at MaxHP — pct is 5, doubled to 10 in a safe room (the same
// flags.safe the attack refusal reads). Players only: charts keep
// respawn, not regen. No event type is added (30 stays) and no line
// is printed — a heal marks the tick dirty so the commit publishes
// the new HP, and Step enqueues each healed character's silent
// state-wake (Item.StateOnly) right behind the publish, which is
// what makes the browser's §6.2 state frame recheck fire on an
// HP-only change.
const (
	// regenOutTicks is the 10 s out-of-combat window before passive
	// regen may start (no combat.damage dealt or taken in it, and
	// not engaged now): 10 s × 10 Hz = 100 ticks.
	regenOutTicks uint64 = 100
	// regenCadenceTicks is the 5 s between heals: 5 s × 10 Hz = 50
	// ticks. The first heal lands as soon as both windows allow
	// (typically the out-of-combat window itself), then every 50
	// ticks after that.
	regenCadenceTicks uint64 = 50
)

// regenClock is one character's passive-regen timing, in logical
// ticks: lastDamage is the tick of the last combat.damage they dealt
// or took; lastRegen the tick of their last passive heal (or clock
// creation). Runtime-only on the Engine — never persisted; a missing
// entry means "start the windows at now", so a fresh join (or a
// restart) never regens instantly.
type regenClock struct {
	lastDamage uint64
	lastRegen  uint64
}

// regenPhase walks the passive-regen clocks once per tick (Step 3e,
// after hunger, before patrol): every living player — charts skipped,
// dead skipped — out of combat and clear of the damage window heals
// on the 50-tick cadence, clamped at MaxHP, at 5% (10% in a safe
// room) of MaxHP rounded up with a floor of 1. An engaged character
// is skipped outright (combat start stops regen the same tick, before
// any damage lands); the damage stamps then hold the window for the
// full 10 s after the fight's last blow. No event: a heal marks the
// tick dirty so the commit keeps and publishes the new HP, and the
// healed id rides e.regenWake for Step to wake the session's state
// frame after the publish. Returns no events, ever.
func (e *Engine) regenPhase() ([]event.Event, bool) {
	changed := false
	for id, c := range e.st.Characters {
		if c.Chartype != "" || c.Dead {
			continue // players only; dead/knocked-offline excluded
		}
		if e.engaged(id) {
			continue // combat start stops regen instantly (spec 4)
		}
		now := e.st.Tick
		st, ok := e.regen[id]
		if !ok {
			// Fresh clock: the out-of-combat window starts now, so a
			// character observed mid-window waits the full 10 s.
			e.regen[id] = regenClock{lastDamage: now, lastRegen: now}
			continue
		}
		if now-st.lastDamage < regenOutTicks || now-st.lastRegen < regenCadenceTicks {
			continue
		}
		pct := 5
		if e.safeRoom(c.Room) {
			pct = 10 // safe rooms double the rate (spec 3)
		}
		before := c.HP
		c.HP = min(before+regenHeal(c.MaxHP, pct), c.MaxHP) // clamp (spec 5)
		st.lastRegen = now
		e.regen[id] = st
		if c.HP != before {
			changed = true
			e.regenWake = append(e.regenWake, id)
		}
	}
	return nil, changed
}

// regenHeal is one passive heal: pct percent of maxHP rounded up
// (ceil), never less than 1 — ceil via integer math on the percent
// (maxHP*pct/100, +99 before the divide).
func regenHeal(maxHP, pct int) int {
	h := (maxHP*pct + 99) / 100
	if h < 1 {
		h = 1
	}
	return h
}

// stampDamage records a combat.damage on id's regen clock: both
// sides of every blow — dealt and taken — restart the 10 s
// out-of-combat window (spec 1). Players only: a chart's damage
// never starts a regen clock (charts have respawn, not regen). A
// character with no clock yet gets one anchored at this tick.
func (e *Engine) stampDamage(id string) {
	c, ok := e.st.Characters[id]
	if !ok || c.Chartype != "" {
		return
	}
	st, ok := e.regen[id]
	if !ok {
		st = regenClock{lastDamage: e.st.Tick, lastRegen: e.st.Tick}
	} else {
		st.lastDamage = e.st.Tick
	}
	e.regen[id] = st
}

// wakeState enqueues one silent state-wake (Item.StateOnly) on every
// sink currently bound to charID — no sink (an offline character) is
// a no-op. Step calls it right after the commit's publish, so the
// transport's §6.2 state recheck reads the freshly published snapshot
// (an HP-only change carries no event to ride). No lines, no event:
// the wake writes nothing on either transport.
func (e *Engine) wakeState(charID string) {
	e.sinkMu.Lock()
	var sinks []*Sink
	for s, id := range e.sinks {
		if id == charID {
			sinks = append(sinks, s)
		}
	}
	e.sinkMu.Unlock()
	for _, s := range sinks {
		s.Enqueue(Item{StateOnly: true})
	}
}
