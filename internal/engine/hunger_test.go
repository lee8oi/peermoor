package engine

import "testing"

// D6a §4.15.4: the hunger clock — decrement only on Tick%600==0,
// floors at 0, hp drains while a counter is empty (floor 1), NPCs
// and the dead are never ticked, and the phase emits no event.
func TestHungerClock(t *testing.T) {
	e := newTestEngine(92)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"] // Hunger/Thirst boot at 100 (New)
	tramp := e.st.Characters["npc-tramp"]
	vic := e.st.Characters["ch_vic"]

	// Not due: no change at 599.
	alice.Hunger, alice.Thirst, alice.HP = 50, 50, 25
	e.st.Tick = 599
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 50 || alice.Thirst != 50 || alice.HP != 25 {
		t.Fatalf("tick 599: %d/%d/%d, want 50/50/25 (not due)", alice.Hunger, alice.Thirst, alice.HP)
	}

	// Due at 600: both counters −1, hp untouched while non-empty.
	e.st.Tick = 600
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 49 || alice.Thirst != 49 || alice.HP != 25 {
		t.Errorf("tick 600: %d/%d/%d, want 49/49/25", alice.Hunger, alice.Thirst, alice.HP)
	}

	// Entering 0: both counters hit 0 and hp drops once (not twice).
	alice.Hunger, alice.Thirst, alice.HP = 1, 1, 25
	e.st.Tick = 1200
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 0 || alice.Thirst != 0 || alice.HP != 24 {
		t.Errorf("tick 1200: %d/%d/%d, want 0/0/24 (one hp drop for both empty)", alice.Hunger, alice.Thirst, alice.HP)
	}

	// Starvation floors at 1 hp and stays silent.
	alice.HP = 1
	e.st.Tick = 1800
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.HP != 1 || alice.Hunger != 0 {
		t.Errorf("tick 1800: hp %d hunger %d, want hp floor 1", alice.HP, alice.Hunger)
	}

	// A dead player is not ticked (RespawnAt keeps vic dead).
	vic.Dead = true
	vic.RespawnAt = 1_000_000
	vic.Hunger, vic.Thirst = 50, 50
	e.st.Tick = 2400
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if vic.Hunger != 50 || vic.Thirst != 50 {
		t.Errorf("dead player ticked: %d/%d, want 50/50", vic.Hunger, vic.Thirst)
	}

	// An NPC is never ticked (keeps its boot 100).
	e.st.Tick = 3000
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if tramp.Hunger != 100 || tramp.Thirst != 100 {
		t.Errorf("NPC ticked: %d/%d, want 100/100", tramp.Hunger, tramp.Thirst)
	}

	// The whole clock is silent: no event, no seq.
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (hunger emits no event)", got)
	}
}
