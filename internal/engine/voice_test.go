package engine

import (
	"reflect"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// voiceFixture builds an engine with alice (a living player) in the
// exchange and one tester NPC there too, its chartype carrying the
// given D5 voice fields. The chart is appended (content order last),
// not seeded — the instance is added by hand.
func voiceFixture(t *testing.T, seed uint64, amb *content.Ambient, dialogue []content.DialogueEntry) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Chartypes = append(e.world.Chartypes, content.Chartype{
		ID: "tester", Name: "a tester", Description: "d",
		HP: 10, Room: "exchange",
		Ambient: amb, Dialogue: dialogue,
	})
	e.st.Characters["npc-tester"] = &store.Character{
		ID: "npc-tester", Name: "a tester", Chartype: "tester",
		Room: "exchange", HP: 10, MaxHP: 10,
	}
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

// voiceEvents drains the sink and keeps only the event items.
func voiceEvents(items []Item) []event.Event {
	var out []event.Event
	for _, it := range items {
		if it.Event != nil {
			out = append(out, *it.Event)
		}
	}
	return out
}

// stripAt zeroes the wall-clock stamp so two engines' events compare
// on content (seq, type, actor, room, data) — the stamp is not part
// of the deterministic contract.
func stripAt(evs []event.Event) []event.Event {
	out := make([]event.Event, len(evs))
	copy(out, evs)
	for i := range out {
		out[i].At = time.Time{}
	}
	return out
}

// D5 §4.15.3: ambient due on Tick%every==0 with the tick-derived
// rotation; a non-due tick is silent.
func TestVoiceAmbientRotation(t *testing.T) {
	amb := &content.Ambient{Every: 100, Lines: []string{"a", "b"}}
	e, sink := voiceFixture(t, 70, amb, nil)

	// Line index (Tick/every)%len per §4.15.3: 0→a, 100→b,
	// 200→a, 300→b. (The task DONE's example — 100→a, 200→b,
	// 300→a, 0→a — is not a rotation of any period and contradicts
	// the formula §4.15.3 states twice; the design is the authority.)
	cases := []struct {
		tick uint64
		want string // "" = silent
	}{
		{0, "a"},
		{50, ""}, // not due
		{100, "b"},
		{200, "a"},
		{300, "b"},
	}
	for _, tc := range cases {
		e.st.Tick = tc.tick
		if err := e.Step(); err != nil {
			t.Fatalf("Step at %d: %v", tc.tick, err)
		}
		evs := voiceEvents(collect(sink))
		if tc.want == "" {
			if len(evs) != 0 {
				t.Errorf("tick %d: events = %+v, want silence", tc.tick, evs)
			}
			continue
		}
		if len(evs) != 1 {
			t.Fatalf("tick %d: %d events, want exactly the ambient line: %+v", tc.tick, len(evs), evs)
		}
		ev := evs[0]
		if ev.Type != event.TypeChatSpoken || ev.Actor.ID != "npc-tester" ||
			ev.Room != "exchange" || ev.Data["text"] != tc.want {
			t.Errorf("tick %d: ambient = %+v, want npc-tester saying %q", tc.tick, ev, tc.want)
		}
	}
}

// D5 §4.15.3: no ambient line when the room holds no living player,
// while the NPC is engaged, or while it is dead.
func TestVoiceAmbientGates(t *testing.T) {
	amb := &content.Ambient{Every: 100, Lines: []string{"a"}}

	t.Run("empty room", func(t *testing.T) {
		e, sink := voiceFixture(t, 71, amb, nil)
		e.st.Characters["ch_aaa"].Room = "gate" // the only player leaves
		e.st.Tick = 100
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
		if evs := voiceEvents(collect(sink)); len(evs) != 0 {
			t.Errorf("events = %+v, want silence in an empty room", evs)
		}
	})

	t.Run("engaged", func(t *testing.T) {
		e, sink := voiceFixture(t, 72, amb, nil)
		e.combat = append(e.combat, engagement{
			attacker: "npc-tester", defender: "ch_aaa", next: e.st.Tick + 999,
		})
		e.st.Tick = 100
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
		if evs := voiceEvents(collect(sink)); len(evs) != 0 {
			t.Errorf("events = %+v, want silence while engaged", evs)
		}
	})

	t.Run("dead", func(t *testing.T) {
		e, sink := voiceFixture(t, 73, amb, nil)
		npc := e.st.Characters["npc-tester"]
		npc.Dead = true
		npc.RespawnAt = 1_000_000 // stays dead past this tick
		e.st.Tick = 100
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
		if evs := voiceEvents(collect(sink)); len(evs) != 0 {
			t.Errorf("events = %+v, want silence while dead", evs)
		}
	})
}

// D5 §4.15.3: a chart respawned earlier the same tick may speak —
// the respawn event precedes the voice event in emission order.
func TestVoiceAmbientAfterRespawn(t *testing.T) {
	amb := &content.Ambient{Every: 100, Lines: []string{"a"}}
	e, sink := voiceFixture(t, 74, amb, nil)
	npc := e.st.Characters["npc-tester"]
	npc.Dead = true
	npc.RespawnAt = 100 // due exactly at this tick

	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	evs := voiceEvents(collect(sink))
	if len(evs) != 2 {
		t.Fatalf("events = %+v, want respawn then ambient", evs)
	}
	if evs[0].Type != event.TypeCharacterRespawned || evs[0].Subject.ID != "npc-tester" {
		t.Errorf("first = %+v, want character.respawned for the chart", evs[0])
	}
	if evs[1].Type != event.TypeChatSpoken || evs[1].Actor.ID != "npc-tester" ||
		evs[1].Data["text"] != "a" {
		t.Errorf("second = %+v, want the ambient line after the respawn", evs[1])
	}
}

// D5 §4.15.3: a player's say answers in the same tick with a later
// seq; matching is a case-insensitive whole word (tollbooth is not
// toll); the first entry in list order answers; one reply per NPC
// per tick; NPC speech never triggers dialogue.
func TestVoiceDialogue(t *testing.T) {
	toll := []content.DialogueEntry{
		{Keywords: []string{"toll"}, Response: "The toll is one brass tag."},
	}

	t.Run("reply same tick later seq", func(t *testing.T) {
		e, sink := voiceFixture(t, 75, nil, toll)
		runLine(t, e, sink, "say toll")
		evs := voiceEvents(collect(sink))
		if len(evs) != 2 {
			t.Fatalf("events = %+v, want say then reply", evs)
		}
		if evs[0].Type != event.TypeChatSpoken || evs[0].Actor.ID != "ch_aaa" ||
			evs[0].Data["text"] != "toll" {
			t.Errorf("first = %+v, want the player's say", evs[0])
		}
		if evs[1].Type != event.TypeChatSpoken || evs[1].Actor.ID != "npc-tester" ||
			evs[1].Data["text"] != "The toll is one brass tag." {
			t.Errorf("second = %+v, want the NPC reply", evs[1])
		}
		if evs[1].Seq <= evs[0].Seq {
			t.Errorf("reply seq %d, want later than the say's %d", evs[1].Seq, evs[0].Seq)
		}
	})

	t.Run("whole word only", func(t *testing.T) {
		e, sink := voiceFixture(t, 76, nil, toll)
		runLine(t, e, sink, "say tollbooth")
		evs := voiceEvents(collect(sink))
		if len(evs) != 1 || evs[0].Actor.ID != "ch_aaa" {
			t.Errorf("events = %+v, want only the unmatched say", evs)
		}
	})

	t.Run("first entry wins", func(t *testing.T) {
		entries := []content.DialogueEntry{
			{Keywords: []string{"toll"}, Response: "first response"},
			{Keywords: []string{"gate"}, Response: "second response"},
		}
		e, sink := voiceFixture(t, 77, nil, entries)
		runLine(t, e, sink, "say the toll and the gate")
		evs := voiceEvents(collect(sink))
		if len(evs) != 2 || evs[1].Data["text"] != "first response" {
			t.Errorf("events = %+v, want the first entry's response", evs)
		}
	})

	t.Run("one reply per tick", func(t *testing.T) {
		e, sink := voiceFixture(t, 78, nil, toll)
		e.SubmitLine(sink, "say toll")
		e.SubmitLine(sink, "say the toll again")
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
		evs := voiceEvents(collect(sink))
		if len(evs) != 3 {
			t.Fatalf("events = %+v, want two says and one reply", evs)
		}
		replies := 0
		for _, ev := range evs {
			if ev.Actor.ID == "npc-tester" {
				replies++
			}
		}
		if replies != 1 {
			t.Errorf("NPC replies = %d, want 1 per tick", replies)
		}
	})

	t.Run("npc speech never triggers", func(t *testing.T) {
		e, sink := voiceFixture(t, 79, nil, []content.DialogueEntry{
			{Keywords: []string{"hello"}, Response: "cross the bridge"},
		})
		e.world.Chartypes = append(e.world.Chartypes, content.Chartype{
			ID: "two", Name: "another", Description: "d",
			HP: 10, Room: "exchange",
			Dialogue: []content.DialogueEntry{
				{Keywords: []string{"bridge"}, Response: "blocked"},
			},
		})
		e.st.Characters["npc-two"] = &store.Character{
			ID: "npc-two", Name: "another", Chartype: "two",
			Room: "exchange", HP: 10, MaxHP: 10,
		}
		runLine(t, e, sink, "say hello")
		evs := voiceEvents(collect(sink))
		if len(evs) != 2 {
			t.Fatalf("events = %+v, want say + one reply", evs)
		}
		if evs[1].Actor.ID != "npc-tester" || evs[1].Data["text"] != "cross the bridge" {
			t.Errorf("reply = %+v, want tester's line; the reply must not chain", evs[1])
		}
	})
}

// D5: a chartype with neither field never speaks (the shipped slice
// is silent — its chartypes carry no voice).
func TestVoiceSilentWithoutFields(t *testing.T) {
	e, sink := voiceFixture(t, 80, nil, nil)
	e.st.Tick = 100
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if evs := voiceEvents(collect(sink)); len(evs) != 0 {
		t.Errorf("events = %+v, want silence for a chartype without voice fields", evs)
	}
}

// D5 §4.15.3: voice is a pure function of tick + content — identical
// worlds produce identical voice events under different seeds.
func TestVoiceDeterministic(t *testing.T) {
	amb := &content.Ambient{Every: 100, Lines: []string{"a", "b"}}
	dialogue := []content.DialogueEntry{
		{Keywords: []string{"toll"}, Response: "One brass tag."},
	}
	a, sinkA := voiceFixture(t, 1, amb, dialogue)
	b, sinkB := voiceFixture(t, 999, amb, dialogue)

	for _, e := range []*Engine{a, b} {
		e.st.Tick = 100
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	gotA := stripAt(voiceEvents(collect(sinkA)))
	gotB := stripAt(voiceEvents(collect(sinkB)))
	if !reflect.DeepEqual(gotA, gotB) {
		t.Errorf("ambient differs across seeds:\n%+v\n%+v", gotA, gotB)
	}

	runLine(t, a, sinkA, "say toll")
	runLine(t, b, sinkB, "say toll")
	gotA = stripAt(voiceEvents(collect(sinkA)))
	gotB = stripAt(voiceEvents(collect(sinkB)))
	if !reflect.DeepEqual(gotA, gotB) {
		t.Errorf("dialogue differs across seeds:\n%+v\n%+v", gotA, gotB)
	}
}
