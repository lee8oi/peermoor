package engine

import (
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// runLine queues one input line for sink and drains one tick.
func runLine(t *testing.T, e *Engine, sink *Sink, line string) {
	t.Helper()
	e.SubmitLine(sink, line)
	if err := e.Step(); err != nil {
		t.Fatalf("Step(%q): %v", line, err)
	}
}

// collect drains whatever currently sits in the sink (it stops at a
// closed channel instead of looping on the closed-case zero value).
func collect(sink *Sink) []Item {
	var out []Item
	for {
		select {
		case it, ok := <-sink.C():
			if !ok {
				return out
			}
			out = append(out, it)
		default:
			return out
		}
	}
}

// --- wiring and startup -----------------------------------------------------

func TestDefaultHandlersCoverEverySliceVerb(t *testing.T) {
	e := newTestEngine(1)
	h := DefaultHandlers(e)
	if len(h) != 16 {
		t.Fatalf("DefaultHandlers has %d entries, want 16", len(h))
	}
	for _, v := range verbs.Default.Verbs() {
		if h[v.Name] == nil {
			t.Errorf("verb %q has no handler", v.Name)
		}
	}
	// New installs the full map — the engine is born wired (§4.6).
	if len(e.handlers) != 16 {
		t.Errorf("New installed %d handlers, want 16", len(e.handlers))
	}
}

func TestSetHandlersMissingVerbIsStartupError(t *testing.T) {
	e := newTestEngine(2)

	h := DefaultHandlers(e)
	delete(h, "go")
	err := e.SetHandlers(h)
	if err == nil {
		t.Fatal("SetHandlers without go: want startup error, got nil")
	}
	if !strings.Contains(err.Error(), "go") {
		t.Errorf("error %q does not name the missing verb", err)
	}
	// A refused map is not applied: the engine keeps its full wiring.
	if e.handlers["go"] == nil {
		t.Error("failed SetHandlers must leave the installed map in place")
	}

	if err := e.SetHandlers(nil); err == nil {
		t.Fatal("SetHandlers(nil): want startup error, got nil")
	}
}

func TestSetHandlersAcceptsFullOverride(t *testing.T) {
	e := newTestEngine(3)
	h := DefaultHandlers(e)
	h["say"] = func(charID string, p verbs.Parsed) Outcome {
		return Outcome{Refusal: "Not now."}
	}
	if err := e.SetHandlers(h); err != nil {
		t.Fatalf("full override: %v", err)
	}
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "say hello")
	it := <-sink.C()
	if it.Refusal != "Not now." || it.Event != nil {
		t.Errorf("item = %+v, want the overridden refusal", it)
	}
}

// --- parse and resolve run engine-side (F5) ---------------------------------

func TestParseAndResolveEngineSide(t *testing.T) {
	e := newTestEngine(30)
	boot := e.pub.Published() // New publishes the loaded state once
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	cases := []struct{ line, want string }{
		{"bogus", verbs.RefusalUnknown},
		{"go west", verbs.RefusalNoExit}, // resolve: no such announced exit
		{"go", verbs.RefusalWord},
		{"look now", verbs.RefusalNoArg},
		{"say", verbs.RefusalNoText},
		{"get xyzzy", verbs.RefusalNoItem}, // resolve: no such item in reach
		{"attack nobody", verbs.RefusalNoTarget},
		{"help bogus", verbs.RefusalUnknown},
	}
	for _, tc := range cases {
		runLine(t, e, sink, tc.line)
		it := <-sink.C()
		if it.Refusal != tc.want {
			t.Errorf("%q → refusal %q, want %q", tc.line, it.Refusal, tc.want)
		}
		if it.Event != nil || len(it.Lines) > 0 {
			t.Errorf("%q → %+v, want refusal only", tc.line, it)
		}
	}

	// Refusals are never events: no seq, no commit (§4.6).
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (refusals consumed no seq)", got)
	}
	if e.pub.Published() != boot {
		t.Error("refusal-only ticks must not commit/publish")
	}
}

// --- read-side verbs: lines, no events, no seq ------------------------------

func TestLookRendersRoomBlock(t *testing.T) {
	e := newTestEngine(31)
	boot := e.pub.Published() // New publishes the loaded state once
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "look")
	want := []string{
		"The Exchange",
		"d",
		"",
		"Exits: north.",
		"Also here: a road-tramp, the broker, victim.",
		// The fixture posts one notice; the Exchange read-back
		// follows the block (§4.14.4), author resolved to alice.
		`On the looking glass: "post at six" — alice.`,
	}
	got := collect(sink)
	if len(got) != 1 || got[0].Event != nil || got[0].Refusal != "" {
		t.Fatalf("items = %+v, want one lines item", got)
	}
	if len(got[0].Lines) != len(want) {
		t.Fatalf("look lines = %q, want %q", got[0].Lines, want)
	}
	for i := range want {
		if got[0].Lines[i] != want[i] {
			t.Errorf("line[%d] = %q, want %q", i, got[0].Lines[i], want[i])
		}
	}

	// The bare-return convention parses to look (§3.3).
	runLine(t, e, sink, "")
	if got := collect(sink); len(got) != 1 || len(got[0].Lines) == 0 {
		t.Errorf("empty line items = %+v, want the look block", got)
	}

	// Read-side only: no event, no seq, no commit.
	if e.log.NextSeq() != 1 {
		t.Errorf("next_seq = %d, want 1", e.log.NextSeq())
	}
	if e.pub.Published() != boot {
		t.Error("look must not commit/publish")
	}
}

func TestStatusInventoryWhoHelpLines(t *testing.T) {
	e := newTestEngine(32)
	boot := e.pub.Published() // New publishes the loaded state once
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "inventory")
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "You carry nothing." {
		t.Errorf("inventory = %+v, want the empty §5.7 line", got)
	}

	// Pack the fixture token: the line becomes the §5.7 shape.
	e.st.Items[0].Holder = "ch_aaa"
	e.st.Items[0].Room = ""
	runLine(t, e, sink, "i") // alias
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "You carry: a brass token (x1)." {
		t.Errorf("inventory = %+v, want the carried §5.7 line", got)
	}

	runLine(t, e, sink, "status")
	want := "alice — level 2, HP 25/30, XP 25/40 — 7 marks"
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != want {
		t.Errorf("status = %+v, want %q", got, want)
	}

	runLine(t, e, sink, "help")
	help := <-sink.C()
	if len(help.Lines) == 0 || help.Lines[0] != "movement:" {
		t.Errorf("help head = %+v, want the movement guild header", help)
	}
	joined := strings.Join(help.Lines, "\n")
	if !strings.Contains(joined, "look (l) - look around the room") {
		t.Errorf("help listing missing the look row:\n%s", joined)
	}

	runLine(t, e, sink, "help go")
	if got := <-sink.C(); strings.Join(got.Lines, "\n") != "walk through an exit\nusage: go <direction>" {
		t.Errorf("help go = %+v", got)
	}

	// Nobody attached yet (connects happen below): who is §5.7 empty.
	runLine(t, e, sink, "who")
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "Attached: nobody." {
		t.Errorf("who = %+v, want Attached: nobody.", got)
	}

	// Connection order: vic first, then alice; drop vic again.
	e.Connect("ch_vic")
	e.Connect("ch_aaa")
	runLine(t, e, sink, "who")
	if got := <-sink.C(); got.Lines[0] != "Attached: victim, alice." {
		t.Errorf("who = %+v, want connection order", got)
	}
	e.Disconnect("ch_vic")
	runLine(t, e, sink, "who")
	if got := <-sink.C(); got.Lines[0] != "Attached: alice." {
		t.Errorf("who after disconnect = %+v", got)
	}

	// None of the above produced a single event or seq.
	if e.log.NextSeq() != 1 {
		t.Errorf("next_seq = %d, want 1 (read-side verbs are not events)", e.log.NextSeq())
	}
	if e.pub.Published() != boot {
		t.Error("read-side verbs must not commit/publish")
	}
}

// --- movement ----------------------------------------------------------------

func TestGoThroughAnnouncedExit(t *testing.T) {
	e := newTestEngine(33)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "go north")
	if got := e.st.Characters["ch_aaa"].Room; got != "gate" {
		t.Fatalf("room = %q, want gate", got)
	}
	types := typeList(e.log)
	if len(types) != 2 || types[0] != event.TypeRoomLeft || types[1] != event.TypeRoomEntered {
		t.Fatalf("events = %v, want room.left then room.entered", types)
	}
	evs := e.log.Events()
	if evs[0].Data["to"] != "gate" || evs[0].Data["direction"] != "north" {
		t.Errorf("room.left data = %v", evs[0].Data)
	}
	if evs[1].Data["from"] != "exchange" || evs[1].Data["direction"] != "north" {
		t.Errorf("room.entered data = %v", evs[1].Data)
	}
	// The actor's session received both events (self view; the
	// transport renders room.left as nothing for the mover, §5.6),
	// then the §5.5 arrival block: one separator blank (§5.4) and
	// the block — session lines, no seq, no event.
	got := collect(sink)
	if len(got) != 3 || got[0].Event == nil || got[1].Event == nil {
		t.Fatalf("pushed items = %+v, want the two movement events then the block", got)
	}
	if got[0].Event.Seq != 1 || got[1].Event.Seq != 2 {
		t.Errorf("seqs = %d,%d, want 1,2 (commit stamps before push)", got[0].Event.Seq, got[1].Event.Seq)
	}
	wantBlock := []string{"", "The Gate", "d", "", "Exits: south."}
	if len(got[2].Lines) != len(wantBlock) {
		t.Fatalf("arrival block = %q, want %q", got[2].Lines, wantBlock)
	}
	for i := range wantBlock {
		if got[2].Lines[i] != wantBlock[i] {
			t.Errorf("block[%d] = %q, want %q", i, got[2].Lines[i], wantBlock[i])
		}
	}
	if got[2].Event != nil || got[2].Refusal != "" {
		t.Errorf("arrival item = %+v, want session lines only", got[2])
	}
}

// --- talk --------------------------------------------------------------------

func TestSayEmoteNotice(t *testing.T) {
	e := newTestEngine(34)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "say hello there")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeChatSpoken || ev.Data["text"] != "hello there" {
		t.Errorf("event = %+v, want chat.spoken with the verbatim remainder", ev)
	}
	if ev.Room != "exchange" || ev.Actor.ID != "ch_aaa" {
		t.Errorf("room/actor = %q/%q", ev.Room, ev.Actor.ID)
	}

	runLine(t, e, sink, "emote spits")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeEmotePerformed || ev.Data["text"] != "spits" {
		t.Errorf("event = %+v, want emote.performed", ev)
	}

	before := len(e.st.Notices)
	runLine(t, e, sink, "notice post at six")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeNoticePosted || ev.Room != "exchange" || ev.Data["text"] != "post at six" {
		t.Errorf("event = %+v, want notice.posted at the looking glass", ev)
	}
	if len(e.st.Notices) != before+1 {
		t.Fatalf("notices = %d, want %d (the notice persists, §4.2)", len(e.st.Notices), before+1)
	}
	n := e.st.Notices[len(e.st.Notices)-1]
	if n.Author != "ch_aaa" || n.Text != "post at six" || !strings.HasPrefix(n.ID, "n_") || n.At.IsZero() {
		t.Errorf("stored notice = %+v", n)
	}
}

// --- items -------------------------------------------------------------------

func TestGetAndDrop(t *testing.T) {
	e := newTestEngine(35)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Put the fixture token on the exchange ground.
	e.st.Items[0].Holder = ""
	e.st.Items[0].Room = "exchange"

	runLine(t, e, sink, "get brass") // slug prefix (§3.3 phrase match)
	it := e.st.Items[0]
	if it.Holder != "ch_aaa" || it.Room != "" {
		t.Fatalf("item after get = %+v, want held by ch_aaa", it)
	}
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemAcquired ||
		ev.Data["cause"] != "picked_up" || ev.Data["itemtype"] != "brass-token" {
		t.Errorf("event = %+v, want item.acquired picked_up", ev)
	}
	if ev.Subject.Kind != event.KindItem || ev.Subject.Name != "a brass token" {
		t.Errorf("subject = %+v, want the item's display name", ev.Subject)
	}

	// Getting what you already carry refuses (parse resolves the pack
	// first, §3.3) — provisional wording.
	runLine(t, e, sink, "get brass") // slug prefix (§3.3 phrase match)
	if got := <-sink.C(); got.Refusal != refusalCarrying {
		t.Errorf("second get = %+v, want %q", got, refusalCarrying)
	}

	runLine(t, e, sink, "drop brass")
	it = e.st.Items[0]
	if it.Holder != "" || it.Room != "exchange" {
		t.Fatalf("item after drop = %+v, want on the exchange ground", it)
	}
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeItemDropped || ev.Data["itemtype"] != "brass-token" {
		t.Errorf("event = %+v, want item.dropped", ev)
	}

	// Dropping what is not carried refuses — provisional wording.
	runLine(t, e, sink, "drop brass")
	if got := <-sink.C(); got.Refusal != refusalNotCarrying {
		t.Errorf("second drop = %+v, want %q", got, refusalNotCarrying)
	}
}

// --- combat ------------------------------------------------------------------

func TestAttackRefusedInSafeRoomBeforeAnyEvent(t *testing.T) {
	e := newTestEngine(36)
	boot := e.pub.Published() // New publishes the loaded state once
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// ch_aaa stands in the exchange — safe (§1.4).
	runLine(t, e, sink, "attack victim")
	if got := <-sink.C(); got.Refusal != refusalSafeRoom {
		t.Fatalf("item = %+v, want the safe-room refusal", got)
	}
	if len(e.combat) != 0 {
		t.Error("engagement opened in a safe room")
	}
	if e.log.Len() != 0 || e.log.NextSeq() != 1 {
		t.Errorf("log = %d events, next_seq = %d; safe refusal emits nothing", e.log.Len(), e.log.NextSeq())
	}
	if e.pub.Published() != boot {
		t.Error("refused attack must not commit/publish")
	}
}

func TestAttackOpensFightAndFleeRunsToFirstExit(t *testing.T) {
	e := newTestEngine(37)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Stage both in the crossroads: exits declared west-first, so the
	// flee order (§3.2: north, south, east, west) must pick north.
	e.st.Characters["ch_aaa"].Room = "cross"
	e.st.Characters["ch_vic"].Room = "cross"

	runLine(t, e, sink, "attack victim")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_vic" {
		t.Fatalf("event = %+v, want combat.started on victim", ev)
	}
	if len(e.combat) != 1 {
		t.Fatalf("engagements = %d, want 1", len(e.combat))
	}

	// A second attack while already fighting is a silent no-op: no
	// second engagement, no event, no refusal.
	runLine(t, e, sink, "attack victim")
	if got := collect(sink); len(got) != 0 {
		t.Errorf("second attack delivered %+v, want nothing", got)
	}
	if len(e.combat) != 1 {
		t.Errorf("engagements = %d, want still 1", len(e.combat))
	}

	runLine(t, e, sink, "flee")
	if len(e.combat) != 0 {
		t.Fatalf("engagements after flee = %d, want 0", len(e.combat))
	}
	if got := e.st.Characters["ch_aaa"].Room; got != "spur" {
		t.Fatalf("fled to %q, want spur (first exit in N,S,E,W order)", got)
	}
	types := typeList(e.log)
	want := []string{
		event.TypeCombatStarted,
		event.TypeCombatEnded,
		event.TypeRoomLeft,
		event.TypeRoomEntered,
	}
	if len(types) != len(want) {
		t.Fatalf("events = %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Errorf("event[%d] = %s, want %s", i, types[i], want[i])
		}
	}
	ended := e.log.Events()[1]
	if ended.Data["reason"] != "fled" || ended.Actor.ID != "ch_aaa" ||
		ended.Subject.ID != "ch_vic" || ended.Room != "cross" {
		t.Errorf("combat.ended = %+v, want actor ch_aaa (the flee-er), subject ch_vic (the foe), reason fled, at the crossroads", ended)
	}
	// The flee response: three pushed events, then the §5.5 arrival
	// block for the destination (one separator blank + block —
	// session lines, no seq).
	items := collect(sink)
	if len(items) != 4 {
		t.Fatalf("flee items = %d, want 3 events + the arrival block: %+v", len(items), items)
	}
	for i := 0; i < 3; i++ {
		if items[i].Event == nil {
			t.Errorf("item %d = %+v, want an event", i, items[i])
		}
	}
	wantBlock := []string{"", "The Spur", "d", "", "Exits: east.", "Also here: a road-tramp."}
	if len(items[3].Lines) != len(wantBlock) {
		t.Fatalf("flee arrival block = %q, want %q", items[3].Lines, wantBlock)
	}
	for i := range wantBlock {
		if items[3].Lines[i] != wantBlock[i] {
			t.Errorf("block[%d] = %q, want %q", i, items[3].Lines[i], wantBlock[i])
		}
	}

	// Out of the fight: flee refuses (provisional wording).
	runLine(t, e, sink, "flee")
	if got := <-sink.C(); got.Refusal != refusalNotFighting {
		t.Errorf("second flee = %+v, want %q", got, refusalNotFighting)
	}
}

func TestFleeWithoutExitKeepsTheFight(t *testing.T) {
	e := newTestEngine(38)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// The cell has no exits: flee has nowhere to go and must not
	// break the engagement off.
	e.st.Characters["ch_aaa"].Room = "cell"
	e.st.Characters["ch_vic"].Room = "cell"
	runLine(t, e, sink, "attack victim")
	if len(e.combat) != 1 {
		t.Fatalf("engagements = %d, want 1", len(e.combat))
	}
	collect(sink) // drop combat.started before reading the refusal
	runLine(t, e, sink, "flee")
	if got := <-sink.C(); got.Refusal != verbs.RefusalNoExit {
		t.Errorf("flee in a dead end = %+v, want %q", got, verbs.RefusalNoExit)
	}
	if len(e.combat) != 1 {
		t.Errorf("engagements = %d, want the fight to stand", len(e.combat))
	}
	if got := e.st.Characters["ch_aaa"].Room; got != "cell" {
		t.Errorf("room = %q, want cell", got)
	}
}

// --- trade -------------------------------------------------------------------

func TestSellAndListAtTheBroker(t *testing.T) {
	e := newTestEngine(39)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// alice carries the token (value 5, §1.7) in the exchange.
	e.st.Items[0].Holder = "ch_aaa"
	e.st.Items[0].Room = ""

	runLine(t, e, sink, "sell brass")
	alice := e.st.Characters["ch_aaa"]
	if alice.Marks != 12 {
		t.Fatalf("marks = %d, want 12 (7 + value 5)", alice.Marks)
	}
	if len(e.st.Items) != 0 {
		t.Errorf("items = %d, want 0 (the broker keeps what it buys)", len(e.st.Items))
	}
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeShopTransaction || ev.Room != "exchange" {
		t.Fatalf("event = %+v, want shop.transaction in the exchange", ev)
	}
	if ev.Data["itemtype"] != "brass-token" || ev.Data["price"] != 5 ||
		ev.Data["quantity"] != 1 || ev.Data["direction"] != "sell" {
		t.Errorf("data = %v", ev.Data)
	}

	runLine(t, e, sink, "list")
	if got := <-sink.C(); len(got.Lines) != 1 || got.Lines[0] != "The broker buys: a brass token (5 marks)." {
		t.Errorf("list = %+v", got)
	}

	// Elsewhere the broker is not here (§3.2) — for both verbs, and
	// the item is untouched when sell refuses.
	e.st.Characters["ch_aaa"].Room = "gate"
	e.st.Items = append(e.st.Items, store.Item{ID: "i_2", Itemtype: "brass-token", Holder: "ch_aaa"})
	marks := e.st.Characters["ch_aaa"].Marks

	runLine(t, e, sink, "list")
	if got := <-sink.C(); got.Refusal != refusalBrokerAbsent {
		t.Errorf("list at the gate = %+v, want %q", got, refusalBrokerAbsent)
	}
	runLine(t, e, sink, "sell brass")
	if got := <-sink.C(); got.Refusal != refusalBrokerAbsent {
		t.Errorf("sell at the gate = %+v, want %q", got, refusalBrokerAbsent)
	}
	if len(e.st.Items) != 1 || e.st.Characters["ch_aaa"].Marks != marks {
		t.Errorf("refused sell mutated state: items=%d marks=%d", len(e.st.Items), e.st.Characters["ch_aaa"].Marks)
	}
	if e.log.Len() != 1 {
		t.Errorf("events = %d, want only the one transaction", e.log.Len())
	}
}

// --- quit --------------------------------------------------------------------

func TestQuitDeliversLineAndClosesSink(t *testing.T) {
	e := newTestEngine(40)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer e.Unsubscribe(sink)

	runLine(t, e, sink, "quit")
	it := <-sink.C()
	if len(it.Lines) != 1 || it.Lines[0] != "You step out of the lattice." {
		t.Fatalf("item = %+v, want the §5.3 quit line", it)
	}
	select {
	case <-sink.Closed():
	default:
		t.Fatal("quit must close the sink — the transport's end-of-session signal")
	}
	// The character is left where it stands (§3.2), no event, no seq.
	if got := e.st.Characters["ch_aaa"].Room; got != "exchange" {
		t.Errorf("room after quit = %q, want exchange", got)
	}
	if e.log.Len() != 0 || e.log.NextSeq() != 1 {
		t.Errorf("quit emitted events: len=%d next=%d", e.log.Len(), e.log.NextSeq())
	}
}

// firstEvent returns the single event item drained from sink.
func firstEvent(t *testing.T, sink *Sink) event.Event {
	t.Helper()
	it := <-sink.C()
	if it.Event == nil {
		t.Fatalf("item = %+v, want an event", it)
	}
	return *it.Event
}
