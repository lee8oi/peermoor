package engine

import "testing"

// D13 disable (hungerClockEnabled=false): the hunger phase never runs
// in Step — counters and hp are unchanged across clock periods and no
// event is emitted. These disabled assertions are the re-enable
// tripwire: flipping the flag fails here until the enabled-path
// assertions are restored (card D5, design/peermoor/hunger-thirst-disable.md).
func TestHungerClockDisabled(t *testing.T) {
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

	// Clock period 600: counters and hp all unchanged.
	alice.Hunger, alice.Thirst, alice.HP = 50, 50, 25
	e.st.Tick = 599
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 50 || alice.Thirst != 50 || alice.HP != 25 {
		t.Fatalf("tick 599: %d/%d/%d, want 50/50/25", alice.Hunger, alice.Thirst, alice.HP)
	}
	e.st.Tick = 600
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 50 || alice.Thirst != 50 || alice.HP != 25 {
		t.Errorf("tick 600: %d/%d/%d, want 50/50/25 (clock disabled)", alice.Hunger, alice.Thirst, alice.HP)
	}

	// Clock period 1200 from a starving state: no counter change and
	// no starvation hp-drain. Full HP keeps passive regen (task 142)
	// clamped to a no-op, so the hp figure still reads "unchanged"
	// (a starvation drain would show 29).
	alice.Hunger, alice.Thirst, alice.HP = 0, 0, alice.MaxHP
	e.st.Tick = 1200
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Hunger != 0 || alice.Thirst != 0 || alice.HP != alice.MaxHP {
		t.Errorf("tick 1200: %d/%d/%d, want 0/0/%d (no starvation drain)",
			alice.Hunger, alice.Thirst, alice.HP, alice.MaxHP)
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
