package engine

// M6 area-6 upgrade pins (2026-12-31): the market-district behaviours
// the content task requires at runtime — the three `look` extras, the
// Item 0 container contents in The Power Closet (seed shape, `look in
// toolbox`, `get … from toolbox`), the appended talk-to-Casey
// completion of Clear the Back Stall, and the clickbait crab's
// aggressive combat path. Counts stay 43 verbs / 30 events: no verb
// or event type was added.

import (
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// TestM6LookBuntingStallsChargers pins rows 1 + 8: `look bunting`,
// `look stalls` and `look chargers` each answer their authored text as
// one session line — no event, no refusal.
func TestM6LookBuntingStallsChargers(t *testing.T) {
	cases := []struct {
		room, word, want string
	}{
		{
			"patch-panel", "bunting",
			"Rows of little flags, each one a reaction face.",
		},
		{
			"cage-row", "stalls",
			"A row of canvas awnings and hand-lettered signs, with a chalkboard where today's joke gets one last polish.",
		},
		{
			"pdu", "chargers",
			"Rows of chargers bolted to the wall in colours nobody would pick, each socket labelled in careful handwriting — and one that has never been used by anybody.",
		},
	}
	for i, tc := range cases {
		e := m5Engine(t, uint64(1400+i), tc.room)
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

// TestM6ToolboxCookieInPowerCloset pins row 4 + the Item 0 container
// extension: a fresh boot seeds the toolbox on The Power Closet's
// ground with the cookie inside it (holder = the minted toolbox id),
// `look in toolbox` lists the cookie, and `get cookie from toolbox`
// moves it into the pack silently (§5.7).
func TestM6ToolboxCookieInPowerCloset(t *testing.T) {
	e := m5Engine(t, 1410, "pdu")
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// The seed shape: toolbox on the ground, cookie held by it.
	var box, cookie *store.Item
	for i := range e.st.Items {
		it := &e.st.Items[i]
		switch {
		case it.Itemtype == "toolbox" && it.Room == "pdu" && it.Holder == "":
			box = it
		case it.Itemtype == "keepalive":
			cookie = it
		}
	}
	if box == nil {
		t.Fatalf("items = %+v, want the seeded toolbox on The Power Closet's ground", e.st.Items)
	}
	if cookie == nil || cookie.Holder != box.ID {
		t.Fatalf("cookie = %+v, want the keepalive held by toolbox %q", cookie, box.ID)
	}

	// The container inspect path lists its one content, byte-exact.
	runLine(t, e, sink, "look in toolbox")
	it := <-sink.C()
	if len(it.Lines) != 1 || it.Lines[0] != "The toolbox holds: a cookie." {
		t.Fatalf("look in toolbox = %+v, want the holds line naming the cookie", it)
	}

	// The from-form takes it: silent success, holder moves to alice.
	runLine(t, e, sink, "get cookie from toolbox")
	if got := collect(sink); len(got) != 0 {
		t.Errorf("get-from success = %+v, want silence (§5.7)", got)
	}
	found := false
	for i := range e.st.Items {
		if e.st.Items[i].Itemtype == "keepalive" && e.st.Items[i].Holder == "ch_aaa" {
			found = true
		}
	}
	if !found {
		t.Errorf("items after get = %+v, want the cookie held by ch_aaa", e.st.Items)
	}

	// The emptied toolbox says so.
	runLine(t, e, sink, "look in toolbox")
	it = <-sink.C()
	if len(it.Lines) != 1 || it.Lines[0] != "The toolbox is empty." {
		t.Errorf("emptied look in = %+v, want the empty line", it)
	}
}

// TestM6TalkCaseyCompletesBackStall pins row 6: with Clear the Back
// Stall on its appended talk step, `talk casey` draws Casey's reply
// and completes the quest with the 20-mark reward — chat.spoken
// first, then quest.completed (voice.go's emission order).
func TestM6TalkCaseyCompletesBackStall(t *testing.T) {
	e := m5Engine(t, 1420, "cage-row")
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	alice.Quests = map[string]*store.QuestState{
		"clear-the-rack": {Status: store.QuestAccepted, Step: 3}, // the talk step
	}
	// Casey patrols; pin her home so the talk resolves on this step.
	e.st.Characters["npc-cage-hand"].Room = "cage-row"

	runLine(t, e, sink, "talk casey")
	evs := e.log.Events()
	// The reply and the completion ride the drain phase first; the
	// tick-0 ambient/patrol events follow behind them in the journal.
	if len(evs) < 2 {
		t.Fatalf("journal = %d events, want at least reply + completed: %+v", len(evs), evs)
	}
	if evs[0].Type != event.TypeChatSpoken || evs[0].Actor.ID != "npc-cage-hand" {
		t.Errorf("events[0] = %+v, want Casey's chat.spoken reply", evs[0])
	}
	const wantReply = "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."
	if got, _ := evs[0].Data["text"].(string); got != wantReply {
		t.Errorf("reply text = %q, want byte-exact %q", got, wantReply)
	}
	if evs[1].Type != event.TypeQuestCompleted {
		t.Errorf("events[1] = %+v, want quest.completed", evs[1])
	}
	if evs[1].Data["quest"] != "clear-the-rack" || evs[1].Data["marks"] != 20 {
		t.Errorf("quest.completed data = %v, want quest clear-the-rack marks 20", evs[1].Data)
	}
	qs := alice.Quests["clear-the-rack"]
	if qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("quest state = %+v, want completed", qs)
	}
	if alice.Marks != 20 {
		t.Errorf("marks = %d, want 20 (the reward paid on the talk completion)", alice.Marks)
	}
}

// TestM6ClickbaitCrabAttackable pins row 7: the clickbait crab
// resolves by the word after its article (`attack crab`) and opens a
// normal fight — the hp-0 "doesn't fight" refusal never fires.
func TestM6ClickbaitCrabAttackable(t *testing.T) {
	e := m5Engine(t, 1430, "sticker-wall")
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "attack crab")
	it := <-sink.C()
	if it.Refusal != "" {
		t.Fatalf("attack crab = %+v, want the combat path, not a refusal", it)
	}
	if it.Event == nil || it.Event.Type != event.TypeCombatStarted {
		t.Fatalf("attack crab = %+v, want combat.started", it)
	}
	if it.Event.Subject.ID != "npc-clickbait-crab" {
		t.Errorf("combat target = %+v, want npc-clickbait-crab", it.Event.Subject)
	}
	crab := e.st.Characters["npc-clickbait-crab"]
	if crab == nil || crab.HP != 18 {
		t.Errorf("crab = %+v, want a live 18-HP chart", crab)
	}
	if !strings.HasPrefix(crab.Name, "a clickbait crab") {
		t.Errorf("crab name = %q, want the article+creature display name", crab.Name)
	}
}
