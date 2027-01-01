package engine

// M5 area-5 upgrade pins (2026-12-31): the four forum-district
// behaviours the content task requires at runtime — the three `look`
// extras, the loose-panel walk into Lost Property Corner and its
// `get lost label`, the appended talk-to-Mo completion of Find the
// Lost Label, and the notification gnat's refusal-free combat path.
// Counts stay 43 verbs / 30 events: no verb or event type was added.

import (
	"path/filepath"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// m5Engine builds an engine over the SHIPPED content with alice alone
// (killState's fixture) placed in room — the seed runs inside New, so
// the NPCs and M5 Item 0's corner label stand.
func m5Engine(t *testing.T, seed uint64, room string) *Engine {
	t.Helper()
	w, err := content.Load(filepath.Join("..", "..", "content"))
	if err != nil {
		t.Fatalf("content.Load: %v", err)
	}
	st := killState()
	st.Characters["ch_aaa"].Room = room
	return New(st, w, event.New(), nil, seed)
}

// TestM5LookBoardSignPile pins the row-1/row-8 extras: `look board`,
// `look sign` and `look pile` each answer their authored text as one
// session line — no event, no refusal.
func TestM5LookBoardSignPile(t *testing.T) {
	cases := []struct {
		room, word, want string
	}{
		{
			"routing-table", "board",
			"Threads pinned on top, arguments further down, and a note from Mo asking everyone to be nice.",
		},
		{
			"next-hop", "sign",
			"The sign reads: you are here — comfortably, and with excellent bench access.",
		},
		{
			"blackhole", "pile",
			"A drift of lost posts, still warm from the keyboard, each one certain it was about to be famous.",
		},
	}
	for i, tc := range cases {
		e := m5Engine(t, uint64(1300+i), tc.room)
		sink := NewSink(8)
		e.Subscribe("ch_aaa", sink)
		runLine(t, e, sink, "look "+tc.word)
		it := <-sink.C()
		e.Unsubscribe(sink)
		sink.Close()
		if it.Event != nil || it.Refusal != "" || len(it.Lines) != 1 || it.Lines[0] != tc.want {
			t.Errorf("look %s in %s = %+v, want the single line %q", tc.word, tc.room, it, tc.want)
		}
	}
}

// TestM5LostLabelCornerGet pins row 4 end-to-end: the loose panel
// blocks Comment Alley's west exit until `open`, the walk lands in
// Lost Property Corner, and `get lost label` picks the Item 0 seed
// off the ground into the pack.
func TestM5LostLabelCornerGet(t *testing.T) {
	e := m5Engine(t, 1310, "leak")
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]

	// Shut by default (absent door state = closed): the walk refuses.
	// The flapper opens its ambush on this same step (§4.15.1 sight
	// runs every tick) — drain both items and keep the refusal.
	runLine(t, e, sink, "go west")
	{
		items := collect(sink)
		var refusal string
		for _, it := range items {
			if it.Refusal != "" {
				refusal = it.Refusal
			}
		}
		if refusal != "The loose panel is closed." {
			t.Fatalf("go west items = %+v, want the closed-door refusal", items)
		}
	}
	if alice.Room != "leak" {
		t.Fatalf("room = %q, want leak (the refusal must not move)", alice.Room)
	}

	// Open the door by name; door.changed fires (existing event type).
	runLine(t, e, sink, "open loose")
	var changed *event.Event
	for _, it := range collect(sink) {
		if it.Event != nil && it.Event.Type == event.TypeDoorChanged {
			ev := *it.Event
			changed = &ev
		}
	}
	if changed == nil {
		t.Fatal("open loose: no door.changed event")
	}
	if changed.Data["door"] != "loose panel" || changed.Data["state"] != "open" {
		t.Errorf("door.changed data = %v, want door loose panel state open", changed.Data)
	}

	// The walk now lands in the corner.
	runLine(t, e, sink, "go west")
	collect(sink) // room.left / room.entered (and any fight rounds)
	if alice.Room != "lost-property-corner" {
		t.Fatalf("room = %q, want lost-property-corner", alice.Room)
	}

	// The seeded label is on the ground here and picks up.
	var seeded *store.Item
	for i := range e.st.Items {
		if e.st.Items[i].Room == "lost-property-corner" && e.st.Items[i].Holder == "" {
			seeded = &e.st.Items[i]
		}
	}
	if seeded == nil || seeded.Itemtype != "prefix" {
		t.Fatalf("ground items = %+v, want the seeded lost label", e.st.Items)
	}
	runLine(t, e, sink, "get lost label")
	var acquired *event.Event
	for _, it := range collect(sink) {
		if it.Event != nil && it.Event.Type == event.TypeItemAcquired {
			ev := *it.Event
			acquired = &ev
		}
	}
	if acquired == nil {
		t.Fatal("get lost label: no item.acquired event")
	}
	found := false
	for i := range e.st.Items {
		if e.st.Items[i].Holder == "ch_aaa" && e.st.Items[i].Itemtype == "prefix" {
			found = true
		}
	}
	if !found {
		t.Errorf("items after get = %+v, want the label held by ch_aaa", e.st.Items)
	}
}

// TestM5TalkMoCompletesLostLabel pins row 6: with Find the Lost
// Label on its appended talk step, `talk mo` draws Mo's reply and
// completes the quest with the 20-mark reward — chat.spoken first,
// then quest.completed (voice.go's emission order).
func TestM5TalkMoCompletesLostLabel(t *testing.T) {
	e := m5Engine(t, 1320, "routing-table")
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Quests = map[string]*store.QuestState{
		"trace-the-route": {Status: store.QuestAccepted, Step: 3}, // the talk step
	}

	runLine(t, e, sink, "talk mo")
	evs := e.log.Events()
	// The reply and the completion ride the drain phase first; the
	// tick-0 ambient/patrol events follow behind them in the journal.
	if len(evs) < 2 {
		t.Fatalf("journal = %d events, want at least reply + completed: %+v", len(evs), evs)
	}
	if evs[0].Type != event.TypeChatSpoken || evs[0].Actor.ID != "npc-mo-moderator" {
		t.Errorf("events[0] = %+v, want Mo's chat.spoken reply", evs[0])
	}
	const wantReply = "Nice is the house rule here. Threads behave, people behave, everybody goes home happy."
	if got, _ := evs[0].Data["text"].(string); got != wantReply {
		t.Errorf("reply text = %q, want byte-exact %q", got, wantReply)
	}
	if evs[1].Type != event.TypeQuestCompleted {
		t.Errorf("events[1] = %+v, want quest.completed", evs[1])
	}
	if evs[1].Data["quest"] != "trace-the-route" || evs[1].Data["marks"] != 20 {
		t.Errorf("quest.completed data = %v, want quest trace-the-route marks 20", evs[1].Data)
	}
	qs := alice.Quests["trace-the-route"]
	if qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("quest state = %+v, want completed", qs)
	}
	if alice.Marks != 20 {
		t.Errorf("marks = %d, want 20 (the reward paid on the talk completion)", alice.Marks)
	}
}

// TestM5GnatAttackable pins row 7: the notification gnat resolves by
// the word after its article (`attack gnat`) and opens a normal
// fight — the hp-0 "doesn't fight" refusal never fires.
func TestM5GnatAttackable(t *testing.T) {
	e := m5Engine(t, 1330, "next-hop")
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "attack gnat")
	it := <-sink.C()
	if it.Refusal != "" {
		t.Fatalf("attack gnat = %+v, want the combat path, not a refusal", it)
	}
	if it.Event == nil || it.Event.Type != event.TypeCombatStarted {
		t.Fatalf("attack gnat = %+v, want combat.started", it)
	}
	if it.Event.Subject.ID != "npc-notification-gnat" {
		t.Errorf("combat target = %+v, want npc-notification-gnat", it.Event.Subject)
	}
	gnat := e.st.Characters["npc-notification-gnat"]
	if gnat == nil || gnat.HP != 8 {
		t.Errorf("gnat = %+v, want a live 8-HP chart", gnat)
	}
}
