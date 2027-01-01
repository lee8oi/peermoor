package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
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
	if len(h) != 43 {
		t.Fatalf("DefaultHandlers has %d entries, want 43", len(h))
	}
	for _, v := range verbs.Default.Verbs() {
		if h[v.Name] == nil {
			t.Errorf("verb %q has no handler", v.Name)
		}
	}
	// New installs the full map — the engine is born wired (§4.6).
	if len(e.handlers) != 43 {
		t.Errorf("New installed %d handlers, want 43", len(e.handlers))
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
		{"look now", verbs.RefusalNoItem},    // D4: word miss is the §3.6 refusal
		{"look at", verbs.RefusalLookAtWhat}, // C7: empty at-strip form (§5.6)
		{"say", verbs.RefusalSayWhat},        // C7: empty say (§5.6)
		{"get", verbs.RefusalGetWhat},        // C7: bare get (§5.6)
		{"get xyzzy", verbs.RefusalNoItem},   // resolve: no such item in reach — NOT Get what?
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

// C7 §5.6: the defensive bare-get / empty-say handler returns carry
// the C7 wording. The parser refuses both forms before dispatch, so
// only direct handler calls reach these branches.
func TestC7BareGetAndEmptySayHandlerRefusals(t *testing.T) {
	e := newTestEngine(3)
	if out := e.handleGet("ch_aaa", verbs.Parsed{}); out.Refusal != verbs.RefusalGetWhat {
		t.Errorf("bare handleGet = %+v, want %q", out, verbs.RefusalGetWhat)
	}
	if out := e.handleSay("ch_aaa", verbs.Parsed{}); out.Refusal != verbs.RefusalSayWhat {
		t.Errorf("empty handleSay = %+v, want %q", out, verbs.RefusalSayWhat)
	}
}

// TestC4C5EngineSide pins T07 end-to-end: C5 unique verb-name
// prefixes resolve (`stat` → status), C4 unknown messages carry the
// edit-distance-2 suggestion (or the base line), and `help <unknown>`
// shares the identical suggestion logic.
func TestC4C5EngineSide(t *testing.T) {
	e := newTestEngine(77)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// C5: `stat` runs status (session lines, no event).
	runLine(t, e, sink, "stat")
	it := <-sink.C()
	if it.Refusal != "" || it.Event != nil || len(it.Lines) == 0 {
		t.Errorf("stat = %+v, want status lines", it)
	}

	// C4: unknown with suggestion / without, via the parse path.
	refusals := []struct{ line, want string }{
		{"norht", "You don't know how to do that. Did you mean 'north'? Try 'help'."},
		{"inventroy", "You don't know how to do that. Did you mean 'inventory'? Try 'help'."},
		{"xyzzy", "You don't know how to do that. Try 'help'."},
		// help <unknown> — identical text.
		{"help norht", "You don't know how to do that. Did you mean 'north'? Try 'help'."},
		{"help xyzzy", "You don't know how to do that. Try 'help'."},
	}
	for _, tc := range refusals {
		runLine(t, e, sink, tc.line)
		got := <-sink.C()
		if got.Refusal != tc.want {
			t.Errorf("%q → refusal %q, want %q", tc.line, got.Refusal, tc.want)
		}
		if got.Event != nil || len(got.Lines) > 0 {
			t.Errorf("%q → %+v, want refusal only", tc.line, got)
		}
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

// T13 §5.5: "Also here" lists online players only — a logged-out
// persistent player leaves the listing (NPC records always stay, a
// never-connected player never enters), while `look` at the logged-out
// player still resolves (the filter pins the listing, nothing else).
func TestAlsoHereDropsLoggedOutPlayer(t *testing.T) {
	e := newTestEngine(119)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// A persistent player who never connected shares the room.
	e.st.Characters["ch_off"] = &store.Character{
		ID: "ch_off", Name: "olive", Room: "exchange",
		HP: 10, MaxHP: 10, Level: 1,
	}

	alsoHere := func() string {
		t.Helper()
		runLine(t, e, sink, "look")
		for _, l := range linesItem(t, collect(sink)) {
			if strings.HasPrefix(l, "Also here:") {
				return l
			}
		}
		return ""
	}

	// Fixture players (testState) model logged-in sessions; the
	// never-connected player is absent; NPCs always list.
	if got, want := alsoHere(), "Also here: a road-tramp, the broker, victim."; got != want {
		t.Fatalf("Also here = %q, want %q (olive never connected)", got, want)
	}

	// A disconnect drops the player from the listing; the persistent
	// record itself stays.
	e.Disconnect("ch_vic")
	if got, want := alsoHere(), "Also here: a road-tramp, the broker."; got != want {
		t.Errorf("after disconnect: Also here = %q, want %q (victim logged out)", got, want)
	}

	// The listing filter does not widen: `look olive` still resolves.
	runLine(t, e, sink, "look olive")
	if it := <-sink.C(); it.Refusal != "" || len(it.Lines) == 0 {
		t.Errorf("look at logged-out player = %+v, want a description line, not a refusal", it)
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
		t.Errorf("status = %+v, want %q (one line; Hunger/Thirst hidden)", got, want)
	}

	runLine(t, e, sink, "help")
	help := <-sink.C()
	if len(help.Lines) == 0 || help.Lines[0] != "movement:" {
		t.Errorf("help head = %+v, want the movement guild header", help)
	}
	joined := strings.Join(help.Lines, "\n")
	if !strings.Contains(joined, "look (l, examine) - look around the room") {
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

// D1 §3.8 engine side: the shorthands reach the same handlers — `"
// says, `:` emotes without the posed field, `;` emotes with
// posed true — and a bare character refuses the existing text
// refusal.
func TestShorthandBindsSayAndEmote(t *testing.T) {
	e := newTestEngine(60)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, `"hello`)
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeChatSpoken || ev.Data["text"] != "hello" {
		t.Errorf(`event = %+v, want chat.spoken "hello"`, ev)
	}

	runLine(t, e, sink, `:waves`)
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeEmotePerformed || ev.Data["text"] != "waves" {
		t.Errorf("event = %+v, want emote.performed waves", ev)
	}
	if _, posed := ev.Data["posed"]; posed {
		t.Error("plain emote must omit posed (absent = false, §2.4)")
	}

	runLine(t, e, sink, `;s hat`)
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeEmotePerformed || ev.Data["text"] != "s hat" {
		t.Errorf("event = %+v, want emote.performed s hat", ev)
	}
	if ev.Data["posed"] != true {
		t.Errorf("posed = %v, want true for the `;` shorthand", ev.Data["posed"])
	}

	runLine(t, e, sink, `;`)
	it := <-sink.C()
	if it.Refusal != verbs.RefusalNoText {
		t.Errorf("bare `;` → %+v, want refusal %q", it, verbs.RefusalNoText)
	}
}

// D1 §3.8: roll is session-only lines drawn from e.rng — no event,
// no seq, no publish; refusals for anything not NdM in bounds; the
// word is optional (bare `roll` = 1d6); same seed, same total.
func TestRollBoundsRefusalsAndDeterminism(t *testing.T) {
	e := newTestEngine(41)
	boot := e.pub.Published()
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Not an NdM shape in bounds → Roll what? (§3.8, pinned).
	for _, line := range []string{
		"roll 0d6",   // N below 1
		"roll 21d6",  // N above 20
		"roll 2d1",   // M below 2
		"roll 2d101", // M above 100
		"roll 2x6",   // no d
		"roll abc",   // unparsable
		"roll 2d",    // missing sides
		"roll d6",    // missing count
	} {
		runLine(t, e, sink, line)
		it := <-sink.C()
		if it.Refusal != verbs.RefusalRollWhat {
			t.Errorf("%q → refusal %q, want %q", line, it.Refusal, verbs.RefusalRollWhat)
		}
		if it.Event != nil || len(it.Lines) > 0 {
			t.Errorf("%q → %+v, want refusal only", line, it)
		}
	}

	// Bare roll: word optional (empty Targets, §3.6) → 1d6.
	runLine(t, e, sink, "roll")
	it := <-sink.C()
	if it.Event != nil || len(it.Lines) != 1 {
		t.Fatalf("roll → %+v, want one session line", it)
	}
	n, m, total := parseRollLine(t, it.Lines[0])
	if n != 1 || m != 6 || total < 1 || total > 6 {
		t.Errorf("%q → %dd%d total %d, want 1d6 in 1..6", it.Lines[0], n, m, total)
	}

	// roll 2d6 → sum in 2..12, exact line shape.
	runLine(t, e, sink, "roll 2d6")
	it = <-sink.C()
	n, m, total = parseRollLine(t, it.Lines[0])
	if n != 2 || m != 6 || total < 2 || total > 12 {
		t.Errorf("%q → %dd%d total %d, want 2d6 in 2..12", it.Lines[0], n, m, total)
	}

	// Session-only: refusals and lines consume no seq and never
	// commit (§4.6).
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (roll emits no event)", got)
	}
	if e.pub.Published() != boot {
		t.Error("roll must not commit/publish")
	}

	// Deterministic under the seed: two engines, same seed, same
	// word → identical line.
	a, b := newTestEngine(41), newTestEngine(41)
	outA := a.handleRoll("ch_aaa", verbs.Parsed{Word: "3d20"})
	outB := b.handleRoll("ch_aaa", verbs.Parsed{Word: "3d20"})
	if len(outA.Lines) != 1 || len(outB.Lines) != 1 || outA.Lines[0] != outB.Lines[0] {
		t.Errorf("same seed: %v vs %v, want identical lines", outA.Lines, outB.Lines)
	}
}

// parseRollLine parses the pinned `You roll NdM: T.` line.
func parseRollLine(t *testing.T, line string) (n, m, total int) {
	t.Helper()
	if _, err := fmt.Sscanf(line, "You roll %dd%d: %d.", &n, &m, &total); err != nil {
		t.Fatalf("roll line %q: %v", line, err)
	}
	return n, m, total
}

// --- D2 presence (§3.9) -----------------------------------------------------

// D2 §3.9: who keeps connection order; annotations only at ≥ 60 s
// idle (minutes truncated) and when away, in fixed order idle then
// away. A session with no recorded input is never annotated; only
// the asking session's line restamps its own idle.
func TestWhoIdleAndAwayAnnotations(t *testing.T) {
	e := newTestEngine(61)
	alice := NewSink(8)
	vic := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		alice.Close()
		vic.Close()
	}()
	e.Connect("ch_vic")
	e.Connect("ch_aaa")

	// Fresh sessions: no recorded input, no away → no annotation.
	runLine(t, e, alice, "who")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "Attached: victim, alice." {
		t.Fatalf("fresh who = %+v", it)
	}

	// victim: idle 2m + away, in that fixed order.
	e.lastInput["ch_vic"] = time.Now().Add(-2 * time.Minute)
	e.st.Characters["ch_vic"].Away = "back later"
	runLine(t, e, alice, "who")
	if it := <-alice.C(); it.Lines[0] != "Attached: victim (idle 2m, away: back later), alice." {
		t.Errorf("annotated who = %q", it.Lines[0])
	}

	// Below the 60 s threshold: no idle (away stays).
	e.lastInput["ch_vic"] = time.Now().Add(-59 * time.Second)
	runLine(t, e, alice, "who")
	if it := <-alice.C(); it.Lines[0] != "Attached: victim (away: back later), alice." {
		t.Errorf("sub-minute who = %q", it.Lines[0])
	}

	// From an hour on: hours and minutes, truncated.
	e.lastInput["ch_vic"] = time.Now().Add(-65 * time.Minute)
	runLine(t, e, alice, "who")
	if it := <-alice.C(); it.Lines[0] != "Attached: victim (idle 1h 5m, away: back later), alice." {
		t.Errorf("hour idle who = %q", it.Lines[0])
	}

	// victim asks: their own line restamps only victim; alice's
	// earlier stamp still shows (victim's away message persists).
	delete(e.lastInput, "ch_vic")
	e.lastInput["ch_aaa"] = time.Now().Add(-2 * time.Minute)
	runLine(t, e, vic, "who")
	if it := <-vic.C(); it.Lines[0] != "Attached: victim (away: back later), alice (idle 2m)." {
		t.Errorf("asker restamp who = %q", it.Lines[0])
	}
}

// D2 §3.9 + §4.2: away <text> sets the message and reaches
// state.json (the no-event mutation still commits — Outcome.Dirty);
// bare away clears it and omitempty drops the key again.
func TestAwaySetClearPersists(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange", HP: 25, MaxHP: 30,
	}
	e := New(st, world, event.New(), persist, 1)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "away back later")
	it := <-sink.C()
	if it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You are away: back later." {
		t.Fatalf("away set = %+v, want the session-only confirmation", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (away emits no event)", got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	var saved store.State
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("state.json decode: %v", err)
	}
	if c := saved.Characters["ch_aaa"]; c == nil || c.Away != "back later" {
		t.Errorf("persisted away = %+v, want back later", c)
	}

	runLine(t, e, sink, "away")
	it = <-sink.C()
	if it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You are back." {
		t.Fatalf("away clear = %+v, want You are back.", it)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json after clear: %v", err)
	}
	if strings.Contains(string(raw), `"away"`) {
		t.Errorf("cleared away must be omitted (omitempty):\n%s", raw)
	}
}

// D2 §3.9: ignore is session-local — an ignored character's
// chat.spoken and emote.performed never reach the ignorer's sink
// while the log keeps them and other sessions still see them; the
// list lines and refusals are §3.9's; add/remove are silent (a
// duplicate add is a no-op); the list clears on disconnect.
func TestIgnoreUnignoreListAndFilter(t *testing.T) {
	e := newTestEngine(62)
	e.st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	bob := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_bob", bob)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(bob)
		alice.Close()
		vic.Close()
		bob.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.Connect("ch_bob")

	// Unknown name refuses; a fresh list says so.
	runLine(t, e, alice, "ignore xyzzy")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoOneByName {
		t.Errorf("ignore xyzzy = %+v, want %q", it, verbs.RefusalNoOneByName)
	}
	runLine(t, e, alice, "ignore")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You are not ignoring anyone." {
		t.Errorf("empty list = %+v", it)
	}

	// First add and a case-insensitive duplicate are both silent.
	runLine(t, e, alice, "ignore bob")
	if got := collect(alice); len(got) != 0 {
		t.Errorf("first ignore must be silent, got %+v", got)
	}
	runLine(t, e, alice, "ignore BOB")
	if got := collect(alice); len(got) != 0 {
		t.Errorf("duplicate ignore must be a silent no-op, got %+v", got)
	}
	runLine(t, e, alice, "ignore")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You are ignoring: bob." {
		t.Errorf("list = %+v", it)
	}

	// bob speaks: filtered for alice, delivered to bob (actor) and
	// vic (third session).
	runLine(t, e, bob, `say hello`)
	if got := collect(alice); len(got) != 0 {
		t.Errorf("ignored chat reached the ignorer: %+v", got)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChatSpoken {
		t.Errorf("third session = %+v, want the chat.spoken", got)
	}
	if got := collect(bob); len(got) != 1 || got[0].Event == nil {
		t.Errorf("actor session = %+v, want its own say", got)
	}

	// emote.performed filters the same way.
	runLine(t, e, bob, `:waves`)
	if got := collect(alice); len(got) != 0 {
		t.Errorf("ignored emote reached the ignorer: %+v", got)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeEmotePerformed {
		t.Errorf("third session = %+v, want the emote.performed", got)
	}
	collect(bob)

	// Delivery filter only: the log kept both events.
	if n := e.log.Len(); n != 2 {
		t.Errorf("log len = %d, want 2 (filter is delivery-only)", n)
	}

	// The ignorer's own speech still reaches their own session.
	runLine(t, e, alice, `say mine`)
	if got := collect(alice); len(got) != 1 || got[0].Event == nil {
		t.Errorf("own say = %+v, want it delivered", got)
	}
	collect(vic)
	collect(bob)

	// unignore: silent remove, then the pinned refusal once gone.
	runLine(t, e, alice, "unignore bob")
	if got := collect(alice); len(got) != 0 {
		t.Errorf("successful unignore must be silent, got %+v", got)
	}
	runLine(t, e, alice, "unignore bob")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNotIgnoringAnyone {
		t.Errorf("second unignore = %+v, want %q", it, verbs.RefusalNotIgnoringAnyone)
	}
	runLine(t, e, alice, "ignore")
	if it := <-alice.C(); it.Lines[0] != "You are not ignoring anyone." {
		t.Errorf("list after unignore = %+v", it)
	}

	// Session-local: the list clears on disconnect.
	runLine(t, e, alice, "ignore bob") // silent re-add
	e.Disconnect("ch_aaa")
	e.Connect("ch_aaa")
	runLine(t, e, alice, "ignore")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You are not ignoring anyone." {
		t.Errorf("list after reconnect = %+v, want a cleared list", it)
	}
}

// D8: whisper — chat.whispered with subject target, three §5.6 views,
// the pinned refusals, and the ignore delivery filter (with the event
// still logged).
func TestWhisperThreeViewsAndRefusals(t *testing.T) {
	e := newTestEngine(63)
	// ch_vic is already in exchange (testState); add a third in-room
	// character for the others view.
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	cara := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.Connect("ch_car")

	// Success: A (alice) whispers to B (victim) — event shape + three
	// rendered views (the transport renders via render.Lines).
	runLine(t, e, alice, "whisper victim hello there")
	ev := firstEvent(t, alice)
	if ev.Type != event.TypeChatWhispered {
		t.Fatalf("type = %q, want chat.whispered", ev.Type)
	}
	if ev.Actor.ID != "ch_aaa" || ev.Subject.ID != "ch_vic" || ev.Room != "exchange" {
		t.Errorf("actor/subject/room = %q/%q/%q", ev.Actor.ID, ev.Subject.ID, ev.Room)
	}
	if ev.Data["text"] != "hello there" {
		t.Errorf("text = %v, want %q", ev.Data["text"], "hello there")
	}
	snap := RenderView(e.Published())
	obsA := render.Observer{ID: "ch_aaa", Name: "alice"}
	obsB := render.Observer{ID: "ch_vic", Name: "victim"}
	obsC := render.Observer{ID: "ch_car", Name: "cara"}
	if got := render.Lines(ev, obsA, snap); len(got) != 1 || got[0] != "You whisper to victim: hello there" {
		t.Errorf("A view = %q", got)
	}
	if got := render.Lines(ev, obsB, snap); len(got) != 1 || got[0] != "alice whispers to you: hello there" {
		t.Errorf("B view = %q", got)
	}
	if got := render.Lines(ev, obsC, snap); len(got) != 1 || got[0] != "alice whispers to victim." {
		t.Errorf("C view = %q", got)
	}
	if strings.Contains(render.Lines(ev, obsC, snap)[0], "hello") {
		t.Error("others view must not leak text")
	}
	// B and C sessions receive the event; B is subject.
	if got := collect(vic); len(got) != 1 || got[0].Event == nil || got[0].Event.Type != event.TypeChatWhispered {
		t.Errorf("B sink = %+v", got)
	}
	if got := collect(cara); len(got) != 1 || got[0].Event == nil {
		t.Errorf("C sink = %+v", got)
	}

	// Refusals: empty text (bare / target only), unknown, self.
	runLine(t, e, alice, "whisper")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("bare whisper = %+v, want %q", it, verbs.RefusalNoText)
	}
	runLine(t, e, alice, "whisper victim")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("whisper with no text = %+v, want %q", it, verbs.RefusalNoText)
	}
	runLine(t, e, alice, "whisper nobody hi")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoTarget {
		t.Errorf("unknown target = %+v, want %q", it, verbs.RefusalNoTarget)
	}
	runLine(t, e, alice, "whisper alice hi")
	if it := <-alice.C(); it.Refusal != refusalWhisperSelf {
		t.Errorf("self = %+v, want %q", it, refusalWhisperSelf)
	}
	// Prefix of own name also refuses self (alice / a…).
	runLine(t, e, alice, "whisper ali hi")
	if it := <-alice.C(); it.Refusal != refusalWhisperSelf {
		t.Errorf("self prefix = %+v, want %q", it, refusalWhisperSelf)
	}
}

// D8: ignore filters chat.whispered for the ignoring session only;
// the log keeps the event; the whisperer's own session still sees it.
func TestIgnoreFiltersWhisper(t *testing.T) {
	e := newTestEngine(64)
	e.st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	bob := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_bob", bob)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(bob)
		alice.Close()
		vic.Close()
		bob.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.Connect("ch_bob")

	runLine(t, e, alice, "ignore bob") // silent
	if got := collect(alice); len(got) != 0 {
		t.Fatalf("ignore must be silent, got %+v", got)
	}

	// bob whispers to vic: alice (ignoring bob) gets nothing; vic
	// (subject) and bob (actor) get the event.
	runLine(t, e, bob, "whisper victim secret")
	if got := collect(alice); len(got) != 0 {
		t.Errorf("ignored whisper reached the ignorer: %+v", got)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChatWhispered {
		t.Errorf("subject sink = %+v", got)
	}
	if got := collect(bob); len(got) != 1 || got[0].Event == nil {
		t.Errorf("whisperer sink = %+v", got)
	}

	// Delivery filter only: the log kept the whisper.
	if n := e.log.Len(); n != 1 {
		t.Errorf("log len = %d, want 1 (filter is delivery-only)", n)
	}

	// alice's own whisper still reaches alice.
	runLine(t, e, alice, "whisper victim mine")
	if got := collect(alice); len(got) != 1 || got[0].Event == nil {
		t.Errorf("own whisper = %+v", got)
	}
	collect(vic)
	collect(bob)
}

// D9a: page — directed and reply forms, three-session delivery pin
// (subject only), last_paged persistence, and the pinned refusals.
func TestPageDirectedReplyAndRefusals(t *testing.T) {
	e := newTestEngine(65)
	// Put the target in a different room (cross-room page).
	e.st.Characters["ch_vic"].Room = "gate"
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	cara := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.Connect("ch_car")

	// Directed: A pages B (B is in gate, A in exchange).
	runLine(t, e, alice, "page victim hello there")
	// Actor gets a session-only line, not an event.
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 ||
		it.Lines[0] != "You page victim: hello there" {
		t.Fatalf("A session = %+v, want the You page line", it)
	}
	// B (subject) receives the event; C (room-mate of A) gets nothing.
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypePageSent {
		t.Fatalf("B sink = %+v, want page.sent", got)
	} else {
		ev := *got[0].Event
		if ev.Actor.ID != "ch_aaa" || ev.Subject.ID != "ch_vic" || ev.Room != "exchange" {
			t.Errorf("actor/subject/room = %q/%q/%q", ev.Actor.ID, ev.Subject.ID, ev.Room)
		}
		if ev.Data["text"] != "hello there" {
			t.Errorf("text = %v", ev.Data["text"])
		}
		snap := RenderView(e.Published())
		if got := render.Lines(ev, render.Observer{ID: "ch_vic", Name: "victim"}, snap); len(got) != 1 ||
			got[0] != "alice pages you: hello there" {
			t.Errorf("B render = %q", got)
		}
		if got := render.Lines(ev, render.Observer{ID: "ch_car", Name: "cara"}, snap); got != nil {
			t.Errorf("C render = %q, want nil", got)
		}
	}
	if got := collect(cara); len(got) != 0 {
		t.Errorf("C sink = %+v, want nothing", got)
	}
	if e.st.Characters["ch_aaa"].LastPaged != "ch_vic" {
		t.Errorf("LastPaged = %q, want ch_vic", e.st.Characters["ch_aaa"].LastPaged)
	}

	// Reply form: whole line goes to last_paged.
	runLine(t, e, alice, "page still there")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 ||
		it.Lines[0] != "You page victim: still there" {
		t.Errorf("reply A session = %+v", it)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Data["text"] != "still there" {
		t.Errorf("reply B sink = %+v", got)
	}
	collect(cara)

	// Refusals.
	runLine(t, e, alice, "page")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("bare page = %+v, want %q", it, verbs.RefusalNoText)
	}
	runLine(t, e, alice, "page victim")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("directed no text = %+v, want %q", it, verbs.RefusalNoText)
	}
	runLine(t, e, alice, "page nobody hi")
	// nobody doesn't match a name → reply form; LastPaged is still
	// ch_vic, so this succeeds as a reply (drain both sides).
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You page victim: nobody hi" {
		t.Errorf("reply-via-nobody A session = %+v", it)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil {
		t.Errorf("reply-via-nobody B sink = %+v", got)
	}
	collect(cara)
	// Clear LastPaged for the no-last-paged refusal.
	e.st.Characters["ch_aaa"].LastPaged = ""
	runLine(t, e, alice, "page nobody hi")
	if it := <-alice.C(); it.Refusal != refusalNoPageAnyone {
		t.Errorf("no last_paged = %+v, want %q", it, refusalNoPageAnyone)
	}
	runLine(t, e, alice, "page alice hi")
	if it := <-alice.C(); it.Refusal != refusalPageSelf {
		t.Errorf("self = %+v, want %q", it, refusalPageSelf)
	}
	// Ambiguous: add another character sharing a prefix with victim.
	e.st.Characters["ch_vic2"] = &store.Character{
		ID: "ch_vic2", Name: "victor", Room: "gate", HP: 5, MaxHP: 5, Level: 1,
	}
	runLine(t, e, alice, "page vict hi")
	if it := <-alice.C(); it.Refusal == "" || !strings.Contains(it.Refusal, "Which one:") {
		t.Errorf("ambiguous = %+v, want Which one refusal", it)
	}

	// Offline recipient still emits (vic's sink drained; vic still
	// "connected" here — use a character with no sink).
	e.st.Characters["ch_off"] = &store.Character{
		ID: "ch_off", Name: "offline", Room: "yard", HP: 5, MaxHP: 5, Level: 1,
	}
	before := e.log.Len()
	runLine(t, e, alice, "page offline hi")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 {
		t.Errorf("offline A session = %+v", it)
	}
	if e.log.Len() != before+1 {
		t.Errorf("log len = %d, want %d (offline still emits)", e.log.Len(), before+1)
	}
	if e.st.Characters["ch_aaa"].LastPaged != "ch_off" {
		t.Errorf("LastPaged after offline = %q", e.st.Characters["ch_aaa"].LastPaged)
	}
}

// D9b: block/unblock toggle lines + persistence; a blocked target
// refuses page (directed and reply) with no event and no LastPaged
// write; unblock restores delivery; whisper/say are unaffected.
func TestPageBlockToggleAndRefusal(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange", HP: 25, MaxHP: 30, Level: 2,
	}
	st.Characters["ch_bob"] = &store.Character{
		ID: "ch_bob", Name: "bob", Room: "gate", HP: 10, MaxHP: 10, Level: 1,
	}
	e := New(st, world, event.New(), persist, 66)
	alice := NewSink(8)
	bob := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_bob", bob)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(bob)
		alice.Close()
		bob.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_bob")

	// B blocks: set line, then already-state.
	runLine(t, e, bob, "block")
	if it := <-bob.C(); len(it.Lines) != 1 || it.Lines[0] != "You are not taking pages." {
		t.Fatalf("block = %+v", it)
	}
	if !e.st.Characters["ch_bob"].PageBlocked {
		t.Fatal("PageBlocked not set")
	}
	runLine(t, e, bob, "block")
	if it := <-bob.C(); len(it.Lines) != 1 || it.Lines[0] != "You are already not taking pages." {
		t.Errorf("block again = %+v", it)
	}

	// A's directed page refuses; no event; LastPaged unchanged.
	runLine(t, e, alice, "page bob hi")
	if it := <-alice.C(); it.Refusal != refusalPageBlocked || it.Event != nil || len(it.Lines) != 0 {
		t.Fatalf("blocked directed = %+v", it)
	}
	if e.st.Characters["ch_aaa"].LastPaged != "" {
		t.Errorf("LastPaged = %q, want empty after refused page", e.st.Characters["ch_aaa"].LastPaged)
	}
	if got := collect(bob); len(got) != 0 {
		t.Errorf("B sink after refused page = %+v", got)
	}

	// Reply form to a blocked last_paged also refuses: seed LastPaged
	// then block (already blocked — set LastPaged directly).
	e.st.Characters["ch_aaa"].LastPaged = "ch_bob"
	runLine(t, e, alice, "page hello there")
	if it := <-alice.C(); it.Refusal != refusalPageBlocked {
		t.Errorf("blocked reply = %+v", it)
	}
	if e.st.Characters["ch_aaa"].LastPaged != "ch_bob" {
		t.Errorf("LastPaged after blocked reply = %q", e.st.Characters["ch_aaa"].LastPaged)
	}

	// Persistence: flag survives save/load.
	if err := persist.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := persist.Load(world); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !persist.State().Characters["ch_bob"].PageBlocked {
		t.Error("page_blocked lost across save/load")
	}

	// Unblock: clear line + already-state; page then succeeds.
	runLine(t, e, bob, "unblock")
	if it := <-bob.C(); len(it.Lines) != 1 || it.Lines[0] != "You are taking pages again." {
		t.Fatalf("unblock = %+v", it)
	}
	if e.st.Characters["ch_bob"].PageBlocked {
		t.Fatal("PageBlocked still set after unblock")
	}
	runLine(t, e, bob, "unblock")
	if it := <-bob.C(); len(it.Lines) != 1 || it.Lines[0] != "You aren't blocking pages." {
		t.Errorf("unblock again = %+v", it)
	}
	e.st.Characters["ch_aaa"].LastPaged = ""
	runLine(t, e, alice, "page bob hi")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You page bob: hi" {
		t.Fatalf("page after unblock = %+v", it)
	}
	if got := collect(bob); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypePageSent {
		t.Errorf("B sink after unblock = %+v", got)
	}
	if e.st.Characters["ch_aaa"].LastPaged != "ch_bob" {
		t.Errorf("LastPaged after success = %q", e.st.Characters["ch_aaa"].LastPaged)
	}

	// Block does not affect whisper/say (same room so both deliver).
	e.st.Characters["ch_bob"].PageBlocked = true
	e.st.Characters["ch_bob"].Room = "exchange"
	runLine(t, e, bob, "say still talking")
	if got := collect(alice); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChatSpoken {
		t.Errorf("say while blocked = %+v", got)
	}
	collect(bob) // bob's own say line/event
	runLine(t, e, alice, "whisper bob psst")
	if got := collect(bob); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChatWhispered {
		t.Errorf("whisper while blocked = %+v", got)
	}
}

// --- D10a channels (§3.2) ----------------------------------------------------

// D10a §3.2: the pinned join/leave/list flow against one content
// channel — success lines, already/unknown/not-member refusals, bare
// `channel` listing, the usage refusal on an unknown first word
// (D10b speak owns `channel <name> <text>`: its own refusals live in
// TestChannelSpeak), membership on the character surviving save/load,
// and no event on any of it.
func TestChannelJoinLeaveList(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	world.Channels = []content.Channel{{ID: "ooc", Name: "OOC"}}
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange", HP: 25, MaxHP: 30, Level: 2,
	}
	e := New(st, world, event.New(), persist, 1)
	sink := NewSink(32)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Bare `channel` lists: empty membership first.
	runLine(t, e, sink, "channel")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You are in no channels." {
		t.Fatalf("bare channel (empty) = %+v", it)
	}

	// Join → line + membership; list and bare both show it.
	runLine(t, e, sink, "channel join ooc")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You join OOC." {
		t.Fatalf("join = %+v", it)
	}
	if _, ok := e.st.Characters["ch_aaa"].Channels["ooc"]; !ok {
		t.Fatalf("membership not stored: %+v", e.st.Characters["ch_aaa"].Channels)
	}
	runLine(t, e, sink, "channel list")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "Channels: OOC." {
		t.Errorf("list = %+v", it)
	}
	runLine(t, e, sink, "channel")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "Channels: OOC." {
		t.Errorf("bare channel = %+v", it)
	}

	// Already a member; unknown channel on join and leave.
	runLine(t, e, sink, "channel join ooc")
	if it := <-sink.C(); it.Refusal != refusalAlreadyChannel || it.Event != nil || len(it.Lines) != 0 {
		t.Errorf("rejoin = %+v", it)
	}
	runLine(t, e, sink, "channel join zzz")
	if it := <-sink.C(); it.Refusal != refusalNoChannel || it.Event != nil || len(it.Lines) != 0 {
		t.Errorf("unknown join = %+v", it)
	}

	// Leave → line + membership dropped; then not-member and unknown.
	runLine(t, e, sink, "channel leave ooc")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You leave OOC." {
		t.Errorf("leave = %+v", it)
	}
	if _, ok := e.st.Characters["ch_aaa"].Channels["ooc"]; ok {
		t.Errorf("membership still present after leave: %+v", e.st.Characters["ch_aaa"].Channels)
	}
	runLine(t, e, sink, "channel leave ooc")
	if it := <-sink.C(); it.Refusal != refusalNotInChannel || it.Event != nil {
		t.Errorf("leave not a member = %+v", it)
	}
	runLine(t, e, sink, "channel leave zzz")
	if it := <-sink.C(); it.Refusal != refusalNoChannel || it.Event != nil {
		t.Errorf("unknown leave = %+v", it)
	}
	runLine(t, e, sink, "channel list")
	if it := <-sink.C(); it.Lines == nil || it.Lines[0] != "You are in no channels." {
		t.Errorf("list after leave = %+v", it)
	}

	// An unknown first word is the usage refusal — no speak
	// fall-through on garbage (D10b §3.2).
	for _, line := range []string{"channel frobnicate", "channel zzz hi"} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Refusal != refusalChannelUsage || it.Event != nil || len(it.Lines) != 0 {
			t.Errorf("%q = %+v, want the usage refusal only", line, it)
		}
	}

	// No event was emitted anywhere above (join/leave/list are
	// session-only): the log still holds the untouched next seq.
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("NextSeq = %d, want 1 (channel emitted no event)", got)
	}

	// Membership persists: a fresh join dirties the tick, the save
	// reaches state.json, and a reload still holds the key.
	runLine(t, e, sink, "channel join ooc")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You join OOC." {
		t.Fatalf("rejoin for persist = %+v", it)
	}
	if err := persist.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := persist.Load(world); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, ok := persist.State().Characters["ch_aaa"].Channels["ooc"]; !ok {
		t.Errorf("channel membership lost across save/load: %+v",
			persist.State().Characters["ch_aaa"].Channels)
	}
}

// D10a §3.2: resolution is a case-insensitive unique prefix over id
// or name; `list` prints the joined channels in content order (never
// join order); an ambiguous word refuses before any membership check.
func TestChannelResolveAndListOrder(t *testing.T) {
	e := newTestEngine(7)
	e.world.Channels = []content.Channel{
		{ID: "ooc", Name: "OOC"},
		{ID: "tech", Name: "Tech Support"},
		{ID: "oss", Name: "OSS"},
	}
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "channel")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You are in no channels." {
		t.Fatalf("empty list = %+v", it)
	}

	// Join the second channel first, the third by upper-case id prefix.
	runLine(t, e, sink, "channel join oss")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You join OSS." {
		t.Fatalf("join oss = %+v", it)
	}
	runLine(t, e, sink, "channel join TECH")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You join Tech Support." {
		t.Fatalf("join TECH = %+v", it)
	}

	// Content order, not join order: tech sits before oss in the file.
	runLine(t, e, sink, "channel list")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "Channels: Tech Support, OSS." {
		t.Errorf("list order = %+v", it)
	}

	// "o" prefixes two channels — ambiguous, and it refuses before
	// the not-member check on leave.
	runLine(t, e, sink, "channel join o")
	if it := <-sink.C(); it.Refusal != "Which one: OOC, OSS?" || it.Event != nil {
		t.Errorf("ambiguous join = %+v", it)
	}
	runLine(t, e, sink, "channel leave o")
	if it := <-sink.C(); it.Refusal != "Which one: OOC, OSS?" {
		t.Errorf("ambiguous leave = %+v", it)
	}
	runLine(t, e, sink, "channel leave ooc")
	if it := <-sink.C(); it.Refusal != refusalNotInChannel {
		t.Errorf("leave non-member ooc = %+v", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("NextSeq = %d, want 1 (channel emitted no event)", got)
	}
}

// --- D10c channel lock (§3.2, §7.4) -----------------------------------------

// D10c §3.2/§7.4: content `locked` gates join only. Non-member join
// refuses with the pinned line and writes no membership (no Dirty —
// no event, no key). The already-member check runs first: a member
// rejoining a locked channel gets the already refusal, not the lock.
// Existing members keep speak and leave on a locked channel; an
// unlocked channel joins normally. No verb/event count moves (the
// 43/30 pins live in the registry and event tests).
func TestChannelJoinLocked(t *testing.T) {
	e := newTestEngine(67)
	e.world.Channels = []content.Channel{
		{ID: "vault", Name: "Vault", Locked: true},
		{ID: "ooc", Name: "OOC"},
	}
	// alice is already in vault (seeded membership on a locked
	// channel); vic is a non-member.
	e.st.Characters["ch_aaa"].Channels = map[string]string{"vault": ""}
	alice := NewSink(8)
	vic := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		alice.Close()
		vic.Close()
	}()

	// Non-member join on a locked channel → the pinned refusal, no
	// membership write, no event.
	runLine(t, e, vic, "channel join vault")
	if it := <-vic.C(); it.Refusal != refusalChannelLocked || it.Event != nil || len(it.Lines) != 0 {
		t.Fatalf("locked join = %+v, want %q", it, refusalChannelLocked)
	}
	if refusalChannelLocked != "That channel is locked." {
		t.Errorf("lock line = %q", refusalChannelLocked)
	}
	if _, ok := e.st.Characters["ch_vic"].Channels["vault"]; ok {
		t.Errorf("locked join wrote membership: %+v", e.st.Characters["ch_vic"].Channels)
	}

	// Member rejoin: the already check runs before the lock check.
	runLine(t, e, alice, "channel join vault")
	if it := <-alice.C(); it.Refusal != refusalAlreadyChannel || it.Event != nil || len(it.Lines) != 0 {
		t.Errorf("member rejoin locked = %+v, want %q", it, refusalAlreadyChannel)
	}

	// Existing member still speaks on the locked channel (emits
	// channel.spoken) and still leaves.
	runLine(t, e, alice, "channel vault hi")
	got := collect(alice)
	if len(got) != 1 || got[0].Event == nil || got[0].Event.Type != event.TypeChannelSpoken {
		t.Fatalf("member speak on locked = %+v, want the channel.spoken", got)
	}
	if id, _ := got[0].Event.Data["channel"].(string); id != "vault" {
		t.Errorf("spoken channel = %v, want vault", got[0].Event.Data["channel"])
	}
	runLine(t, e, alice, "channel leave vault")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You leave Vault." {
		t.Errorf("leave locked = %+v", it)
	}
	if _, ok := e.st.Characters["ch_aaa"].Channels["vault"]; ok {
		t.Errorf("leave did not drop membership: %+v", e.st.Characters["ch_aaa"].Channels)
	}

	// Unlocked channel joins normally.
	runLine(t, e, vic, "channel join ooc")
	if it := <-vic.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You join OOC." {
		t.Errorf("unlocked join = %+v", it)
	}
	if _, ok := e.st.Characters["ch_vic"].Channels["ooc"]; !ok {
		t.Errorf("unlocked join wrote no membership: %+v", e.st.Characters["ch_vic"].Channels)
	}

	// Only the speak emitted: join refusals, leave and unlocked join
	// are session-only (NextSeq starts at 1).
	if got := e.log.NextSeq(); got != 2 {
		t.Errorf("NextSeq = %d, want 2 (only the speak emitted)", got)
	}
}

// --- D10b channel speak / title / recall (§3.2, §5.6) -----------------------

// D10b §3.2/§5.6: speak — membership is the only permission (D10c
// locks gate join only); the three delivery pins (actor self line,
// other member's third-person line, silence for the non-member); the
// emit shape (channel.spoken, data {channel, text}, speaker's room,
// title absent when unset); the refusals (non-member, empty text,
// unknown first word → usage, ambiguous); and the grown six-form
// usage line.
func TestChannelSpeak(t *testing.T) {
	e := newTestEngine(66)
	e.world.Channels = []content.Channel{
		{ID: "ooc", Name: "OOC"},
		{ID: "oss", Name: "OSS"},
	}
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	cara := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()

	// alice and victim join; cara stays out.
	runLine(t, e, alice, "channel join ooc")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You join OOC." {
		t.Fatalf("alice join = %+v", it)
	}
	runLine(t, e, vic, "channel join ooc")
	if it := <-vic.C(); len(it.Lines) != 1 || it.Lines[0] != "You join OOC." {
		t.Fatalf("vic join = %+v", it)
	}

	// Refusals: non-member, empty text (member), unknown first word,
	// ambiguous channel.
	runLine(t, e, cara, "channel ooc hi")
	if it := <-cara.C(); it.Refusal != refusalNotInChannel || it.Event != nil || len(it.Lines) != 0 {
		t.Errorf("non-member speak = %+v, want %q", it, refusalNotInChannel)
	}
	runLine(t, e, alice, "channel ooc")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoText || it.Event != nil {
		t.Errorf("empty text = %+v, want %q", it, verbs.RefusalNoText)
	}
	runLine(t, e, alice, "channel frobnicate hi")
	if it := <-alice.C(); it.Refusal != refusalChannelUsage || it.Event != nil {
		t.Errorf("unknown first word = %+v, want the usage refusal", it)
	}
	// The §3.2 six-form usage pin (the line grew for recall, title
	// and speak in D10b).
	if refusalChannelUsage != "Channel usage: channel join <name>, channel leave <name>, channel list, channel recall <name>, channel title <name> <text>, channel <name> <text>." {
		t.Errorf("usage line = %q", refusalChannelUsage)
	}
	runLine(t, e, alice, "channel o hi")
	if it := <-alice.C(); it.Refusal != "Which one: OOC, OSS?" {
		t.Errorf("ambiguous speak = %+v, want the §3.3 line", it)
	}

	// Success: alice speaks. No session-only line — the actor line
	// comes from the event render (§5.6).
	runLine(t, e, alice, "channel ooc hello there")
	got := collect(alice)
	if len(got) != 1 || got[0].Event == nil {
		t.Fatalf("alice sink = %+v, want the channel.spoken", got)
	}
	ev := *got[0].Event
	if ev.Type != event.TypeChannelSpoken || ev.Actor.ID != "ch_aaa" || ev.Room != "exchange" {
		t.Errorf("event = %+v, want channel.spoken by ch_aaa in exchange", ev)
	}
	if ev.Data["channel"] != "ooc" || ev.Data["text"] != "hello there" {
		t.Errorf("data = %+v, want {channel: ooc, text: hello there}", ev.Data)
	}
	if _, ok := ev.Data["title"]; ok {
		t.Errorf("title must be absent when unset: %+v", ev.Data)
	}

	// B (member) receives it; C (non-member) gets nothing.
	vicGot := collect(vic)
	if len(vicGot) != 1 || vicGot[0].Event == nil ||
		vicGot[0].Event.Type != event.TypeChannelSpoken {
		t.Fatalf("vic sink = %+v, want the channel.spoken", vicGot)
	}
	if got := collect(cara); len(got) != 0 {
		t.Errorf("cara sink = %+v, want nothing (non-member)", got)
	}

	// §5.6 three-view render pins.
	snap := RenderView(e.Published())
	if lines := render.Lines(ev, render.Observer{ID: "ch_aaa", Name: "alice"}, snap); len(lines) != 1 ||
		lines[0] != "You channel OOC: hello there" {
		t.Errorf("actor render = %q", lines)
	}
	if lines := render.Lines(*vicGot[0].Event, render.Observer{ID: "ch_vic", Name: "victim"}, snap); len(lines) != 1 ||
		lines[0] != "alice channels OOC: hello there" {
		t.Errorf("other render = %q", lines)
	}

	// Join and refusals never emit: the log holds exactly the one
	// channel.spoken.
	if n := e.log.Len(); n != 1 {
		t.Errorf("log len = %d, want 1", n)
	}
}

// D10b §3.2: title set/clear — `Title set.` / `Title cleared.`, the
// membership key kept with an empty value on clear, the others line
// carrying the `[title]` prefix baked in at emit while the actor line
// never does, and the unknown/non-member gates on the setter.
func TestChannelTitle(t *testing.T) {
	e := newTestEngine(67)
	e.world.Channels = []content.Channel{{ID: "ooc", Name: "OOC"}}
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	cara := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()

	runLine(t, e, alice, "channel join ooc")
	if it := <-alice.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("join = %+v", it)
	}
	runLine(t, e, vic, "channel join ooc")
	if it := <-vic.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("vic join = %+v", it)
	}

	// Gates: unknown channel, non-member.
	runLine(t, e, alice, "channel title zzz AFK")
	if it := <-alice.C(); it.Refusal != refusalNoChannel {
		t.Errorf("unknown title = %+v, want %q", it, refusalNoChannel)
	}
	runLine(t, e, cara, "channel title ooc AFK")
	if it := <-cara.C(); it.Refusal != refusalNotInChannel {
		t.Errorf("non-member title = %+v, want %q", it, refusalNotInChannel)
	}

	// Set: session-only line, title stored on the membership.
	runLine(t, e, alice, "channel title ooc AFK")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "Title set." {
		t.Fatalf("title set = %+v", it)
	}
	if got := e.st.Characters["ch_aaa"].Channels["ooc"]; got != "AFK" {
		t.Fatalf("stored title = %q, want AFK", got)
	}

	// Speak: the others line carries [AFK], the actor line never does.
	runLine(t, e, alice, "channel ooc brb")
	aliceGot := collect(alice)
	if len(aliceGot) != 1 || aliceGot[0].Event == nil {
		t.Fatalf("alice sink = %+v", aliceGot)
	}
	vicGot := collect(vic)
	if len(vicGot) != 1 || vicGot[0].Event == nil {
		t.Fatalf("vic sink = %+v", vicGot)
	}
	if got := vicGot[0].Event.Data["title"]; got != "AFK" {
		t.Errorf("data title = %v, want AFK (baked at emit)", got)
	}
	snap := RenderView(e.Published())
	if lines := render.Lines(*aliceGot[0].Event, render.Observer{ID: "ch_aaa", Name: "alice"}, snap); len(lines) != 1 ||
		lines[0] != "You channel OOC: brb" {
		t.Errorf("actor render = %q, want no title prefix", lines)
	}
	if lines := render.Lines(*vicGot[0].Event, render.Observer{ID: "ch_vic", Name: "victim"}, snap); len(lines) != 1 ||
		lines[0] != "[AFK] alice channels OOC: brb" {
		t.Errorf("other render = %q, want the [AFK] prefix", lines)
	}

	// Clear: the key stays (membership kept), the value empties.
	runLine(t, e, alice, "channel title ooc")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "Title cleared." {
		t.Fatalf("title clear = %+v", it)
	}
	title, member := e.st.Characters["ch_aaa"].Channels["ooc"]
	if !member || title != "" {
		t.Fatalf("after clear: member=%v title=%q, want membership kept with empty title", member, title)
	}

	// The next speak's others line has no prefix.
	runLine(t, e, alice, "channel ooc again")
	aliceGot = collect(alice)
	vicGot = collect(vic)
	if len(aliceGot) != 1 || aliceGot[0].Event == nil || len(vicGot) != 1 || vicGot[0].Event == nil {
		t.Fatalf("speak after clear: alice=%+v vic=%+v", aliceGot, vicGot)
	}
	snap = RenderView(e.Published())
	if lines := render.Lines(*vicGot[0].Event, render.Observer{ID: "ch_vic", Name: "victim"}, snap); len(lines) != 1 ||
		lines[0] != "alice channels OOC: again" {
		t.Errorf("other render after clear = %q, want no prefix", lines)
	}
}

// D10b §3.2: recall reads the live event log (never state.json) —
// last 10 channel.spoken for that channel only, oldest first among
// the ten, `[<Channel>] <name>: text` with no title, the pinned empty
// line, and the unknown/non-member gates. Session-only Lines.
func TestChannelRecall(t *testing.T) {
	e := newTestEngine(68)
	e.world.Channels = []content.Channel{
		{ID: "ooc", Name: "OOC"},
		{ID: "tech", Name: "Tech Support"},
	}
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(8)
	vic := NewSink(8)
	cara := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()

	runLine(t, e, alice, "channel join ooc")
	if it := <-alice.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("alice join = %+v", it)
	}
	runLine(t, e, vic, "channel join ooc")
	if it := <-vic.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("vic join = %+v", it)
	}
	runLine(t, e, vic, "channel join tech")
	if it := <-vic.C(); it.Lines == nil || it.Lines[0] != "You join Tech Support." {
		t.Fatalf("vic join tech = %+v", it)
	}

	// Empty history first; then the unknown and non-member gates.
	runLine(t, e, alice, "channel recall ooc")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "No channel history." {
		t.Fatalf("empty recall = %+v", it)
	}
	runLine(t, e, alice, "channel recall zzz")
	if it := <-alice.C(); it.Refusal != refusalNoChannel || len(it.Lines) != 0 {
		t.Errorf("unknown recall = %+v, want %q", it, refusalNoChannel)
	}
	runLine(t, e, cara, "channel recall ooc")
	if it := <-cara.C(); it.Refusal != refusalNotInChannel || len(it.Lines) != 0 {
		t.Errorf("non-member recall = %+v, want %q", it, refusalNotInChannel)
	}

	// A title is set so the history lines prove titles are omitted.
	runLine(t, e, alice, "channel title ooc AFK")
	if it := <-alice.C(); it.Lines == nil || it.Lines[0] != "Title set." {
		t.Fatalf("title set = %+v", it)
	}

	// Twelve ooc speaks: the ring keeps the last ten, oldest first.
	for i := 0; i < 12; i++ {
		runLine(t, e, alice, fmt.Sprintf("channel ooc msg%02d", i))
		if got := collect(alice); len(got) != 1 || got[0].Event == nil {
			t.Fatalf("speak %d: alice sink = %+v", i, got)
		}
		collect(vic)
	}
	// One tech speak: a different channel's history must never leak
	// into the ooc recall.
	runLine(t, e, vic, "channel tech note")
	if got := collect(vic); len(got) != 1 || got[0].Event == nil {
		t.Fatalf("tech speak: vic sink = %+v", got)
	}
	collect(alice)

	runLine(t, e, alice, "channel recall ooc")
	it := <-alice.C()
	if it.Event != nil || it.Refusal != "" || len(it.Lines) != 10 {
		t.Fatalf("recall = %+v, want 10 session-only lines", it)
	}
	want := make([]string, 0, 10)
	for i := 2; i < 12; i++ {
		want = append(want, fmt.Sprintf("[OOC] alice: msg%02d", i))
	}
	for i := range want {
		if it.Lines[i] != want[i] {
			t.Errorf("recall line %d = %q, want %q", i, it.Lines[i], want[i])
		}
	}

	// vic recalls tech: the one line, its own channel.
	runLine(t, e, vic, "channel recall tech")
	if got := <-vic.C(); len(got.Lines) != 1 || got.Lines[0] != "[Tech Support] victim: note" {
		t.Errorf("tech recall = %+v", got)
	}

	// Recall is session-only: the log holds exactly the 13 speaks.
	if n := e.log.Len(); n != 13 {
		t.Errorf("log len = %d, want 13 (recall emits nothing)", n)
	}
}

// D10b: the D2 §3.9 push filter covers channel.spoken — an ignored
// speaker's channel line never reaches the ignorer's sink, the log
// keeps it, other members still receive it, and your own channel
// speech always reaches you.
func TestIgnoreFiltersChannelSpoken(t *testing.T) {
	e := newTestEngine(69)
	e.world.Channels = []content.Channel{{ID: "ooc", Name: "OOC"}}
	alice := NewSink(8)
	vic := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		alice.Close()
		vic.Close()
	}()

	runLine(t, e, alice, "channel join ooc")
	if it := <-alice.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("alice join = %+v", it)
	}
	runLine(t, e, vic, "channel join ooc")
	if it := <-vic.C(); it.Lines == nil || it.Lines[0] != "You join OOC." {
		t.Fatalf("vic join = %+v", it)
	}
	runLine(t, e, alice, "ignore victim")
	if got := collect(alice); len(got) != 0 {
		t.Fatalf("ignore must be silent, got %+v", got)
	}

	runLine(t, e, vic, "channel ooc hi")
	if got := collect(alice); len(got) != 0 {
		t.Errorf("ignored channel speech reached the ignorer: %+v", got)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChannelSpoken {
		t.Errorf("speaker's own sink = %+v, want the channel.spoken", got)
	}
	// Delivery filter only: the log kept the event.
	if n := e.log.Len(); n != 1 {
		t.Errorf("log len = %d, want 1 (filter is delivery-only)", n)
	}

	// The ignorer's own channel speech still reaches them.
	runLine(t, e, alice, "channel ooc mine")
	if got := collect(alice); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeChannelSpoken {
		t.Errorf("own speak = %+v, want it delivered", got)
	}
}

// --- D3 character presentation (§3.10) --------------------------------------

// D3 §3.10: describe sets verbatim, shows back, and survives the
// save (state.json carries it); session-only Lines, no event.
func TestDescribeSetShowPersists(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange", HP: 25, MaxHP: 30, Level: 2, XP: 25,
	}
	e := New(st, world, event.New(), persist, 1)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "describe")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You have no description." {
		t.Fatalf("empty describe = %+v", it)
	}

	runLine(t, e, sink, "describe walks with a limp")
	it := <-sink.C()
	if it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You set your description." {
		t.Fatalf("describe set = %+v", it)
	}

	runLine(t, e, sink, "describe")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "walks with a limp" {
		t.Errorf("describe show = %+v, want the stored text", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (describe emits no event)", got)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	var saved store.State
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("state.json decode: %v", err)
	}
	if c := saved.Characters["ch_aaa"]; c == nil || c.Description != "walks with a limp" {
		t.Errorf("persisted description = %+v, want walks with a limp", c)
	}
}

// D3 §3.10: the attribute bag — list empty, set, show, key-ordered
// list, clear (silent when absent), the slug/value/key caps, and no
// events anywhere.
func TestAttrSetShowListClearAndCaps(t *testing.T) {
	e := newTestEngine(63)
	sink := NewSink(64)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "attr")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You have no attributes." {
		t.Fatalf("empty attr = %+v", it)
	}

	runLine(t, e, sink, "attr lore quiet")
	if it := <-sink.C(); it.Lines[0] != "You set lore." {
		t.Errorf("attr set = %+v", it)
	}
	runLine(t, e, sink, "attr lore")
	if it := <-sink.C(); it.Lines[0] != "lore: quiet" {
		t.Errorf("attr show = %+v", it)
	}
	runLine(t, e, sink, "attr LORE")
	if it := <-sink.C(); it.Lines[0] != "lore: quiet" {
		t.Errorf("attr show case-insensitive = %+v", it)
	}

	// Two more keys: the list is key-alphabetical, not insertion.
	runLine(t, e, sink, "attr zeta last")
	<-sink.C()
	runLine(t, e, sink, "attr alpha first")
	<-sink.C()
	runLine(t, e, sink, "attr")
	it := <-sink.C()
	wantList := []string{"alpha: first", "lore: quiet", "zeta: last"}
	if len(it.Lines) != 3 || it.Lines[0] != wantList[0] || it.Lines[1] != wantList[1] || it.Lines[2] != wantList[2] {
		t.Errorf("attr list = %#v, want %#v", it.Lines, wantList)
	}

	runLine(t, e, sink, "attr lore -")
	if it := <-sink.C(); it.Lines[0] != "You clear lore." {
		t.Errorf("attr clear = %+v", it)
	}
	runLine(t, e, sink, "attr lore")
	if it := <-sink.C(); it.Refusal != verbs.RefusalAttrMissing {
		t.Errorf("cleared read = %+v, want %q", it, verbs.RefusalAttrMissing)
	}
	runLine(t, e, sink, "attr lore -") // absent key — silent no-op
	if got := collect(sink); len(got) != 0 {
		t.Errorf("clear of absent key must be silent, got %+v", got)
	}

	runLine(t, e, sink, "attr 1bad x")
	if it := <-sink.C(); it.Refusal != verbs.RefusalAttrName {
		t.Errorf("bad key = %+v, want %q", it, verbs.RefusalAttrName)
	}
	runLine(t, e, sink, "attr bad! x")
	if it := <-sink.C(); it.Refusal != verbs.RefusalAttrName {
		t.Errorf("bad key punct = %+v, want %q", it, verbs.RefusalAttrName)
	}
	runLine(t, e, sink, "attr big "+strings.Repeat("x", 201))
	if it := <-sink.C(); it.Refusal != verbs.RefusalAttrLong {
		t.Errorf("long value = %+v, want %q", it, verbs.RefusalAttrLong)
	}

	// The 32-key cap: alpha + zeta + 30 more = 32; the next NEW key
	// refuses, an update at the cap still sets.
	for i := 0; i < 30; i++ {
		runLine(t, e, sink, fmt.Sprintf("attr key%02d v", i))
		<-sink.C()
	}
	runLine(t, e, sink, "attr extra v")
	if it := <-sink.C(); it.Refusal != verbs.RefusalAttrMany {
		t.Errorf("33rd key = %+v, want %q", it, verbs.RefusalAttrMany)
	}
	runLine(t, e, sink, "attr alpha second")
	if it := <-sink.C(); it.Lines[0] != "You set alpha." {
		t.Errorf("update at cap = %+v", it)
	}

	// Session-only throughout: no event, no seq.
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (attr emits no event)", got)
	}
}

// D3 §3.10: profile — status line alone when empty; description and
// key-ordered attributes after; the named sheet via world-wide
// lookup; unknown name refuses; no events.
func TestProfileSheet(t *testing.T) {
	e := newTestEngine(64)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Empty sheet: the status line alone, exactly as `status` renders.
	runLine(t, e, sink, "profile")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "alice — level 2, HP 25/30, XP 25/40 — 7 marks" {
		t.Errorf("empty profile = %+v", it)
	}

	// Fill the bag, then the full block in §3.10 order.
	runLine(t, e, sink, "describe quiet and watchful")
	<-sink.C()
	runLine(t, e, sink, "attr zeta last")
	<-sink.C()
	runLine(t, e, sink, "attr alpha first")
	<-sink.C()
	runLine(t, e, sink, "profile")
	it := <-sink.C()
	want := []string{
		"alice — level 2, HP 25/30, XP 25/40 — 7 marks",
		"quiet and watchful",
		"alpha: first",
		"zeta: last",
	}
	if len(it.Lines) != len(want) {
		t.Fatalf("profile = %#v, want %#v", it.Lines, want)
	}
	for i := range want {
		if it.Lines[i] != want[i] {
			t.Errorf("profile line %d = %q, want %q", i, it.Lines[i], want[i])
		}
	}

	// The named sheet: victim, world-wide lookup, status line alone.
	runLine(t, e, sink, "profile victim")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "victim — level 1, HP 5/30, XP 0/20 — 0 marks" {
		t.Errorf("profile victim = %+v", it)
	}

	runLine(t, e, sink, "profile nobody")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoOneByName {
		t.Errorf("unknown profile = %+v, want %q", it, verbs.RefusalNoOneByName)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (profile emits no event)", got)
	}
}

// --- D12 sdesc (§3.12) -------------------------------------------------------

// D12 §3.12: bare show (none or the stored text), set, clear `-`,
// the 80-byte cap with the pinned refusal (the refused set leaves the
// value untouched), persistence via Dirty, no event anywhere.
func TestSdescSetShowClearTooLong(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange", HP: 25, MaxHP: 30, Level: 2,
	}
	e := New(st, world, event.New(), persist, 71)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "sdesc")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You have no sdesc." {
		t.Fatalf("empty sdesc = %+v", it)
	}

	runLine(t, e, sink, "sdesc tall clerk")
	it := <-sink.C()
	if it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != "You set your sdesc." {
		t.Fatalf("sdesc set = %+v", it)
	}

	runLine(t, e, sink, "sdesc")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "tall clerk" {
		t.Errorf("sdesc show = %+v, want the stored text", it)
	}

	// Dirty → the change reaches state.json (§4.2).
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	var saved store.State
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("state.json decode: %v", err)
	}
	if c := saved.Characters["ch_aaa"]; c == nil || c.Sdesc != "tall clerk" {
		t.Errorf("persisted sdesc = %+v, want tall clerk", c)
	}

	// The 80-byte cap: exactly 80 sets, 81 refuses with the pinned
	// wording and leaves the stored value untouched.
	runLine(t, e, sink, "sdesc "+strings.Repeat("x", 80))
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You set your sdesc." {
		t.Errorf("80-byte set = %+v", it)
	}
	runLine(t, e, sink, "sdesc "+strings.Repeat("y", 81))
	if it := <-sink.C(); it.Refusal != verbs.RefusalSdescLong || len(it.Lines) != 0 {
		t.Errorf("81-byte set = %+v, want %q", it, verbs.RefusalSdescLong)
	}
	runLine(t, e, sink, "sdesc")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != strings.Repeat("x", 80) {
		t.Errorf("value after refused set = %+v, want the 80-byte x string", it)
	}

	runLine(t, e, sink, "sdesc -")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You clear your sdesc." {
		t.Errorf("sdesc clear = %+v", it)
	}
	runLine(t, e, sink, "sdesc")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "You have no sdesc." {
		t.Errorf("after clear = %+v", it)
	}

	// Session-only throughout: no event, no seq (adds no §2.4 type).
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (sdesc emits no event)", got)
	}
}

// D12 §5.5: the room block lists other characters by listed form —
// sdesc when set (in CI listed-form order), display name when not.
func TestLookListsSdescListedForm(t *testing.T) {
	e := newTestEngine(72)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	e.st.Characters["ch_vic"].Sdesc = "tall clerk"
	runLine(t, e, sink, "look")
	got := collect(sink)
	if len(got) != 1 || got[0].Event != nil || got[0].Refusal != "" {
		t.Fatalf("items = %+v, want one lines item", got)
	}
	var also string
	for _, l := range got[0].Lines {
		if strings.HasPrefix(l, "Also here:") {
			also = l
		}
	}
	// broker and road-tramp have no sdesc → display names; victim's
	// sdesc sorts under "t" — before "the broker", after "a road-tramp".
	want := "Also here: a road-tramp, tall clerk, the broker."
	if also != want {
		t.Errorf("Also here = %q, want %q", also, want)
	}
}

// D12 §3.3: `attack <sdesc-word>` resolves through pass 2 end to end
// (worldResolver fills Sdesc) when no name in the room matches.
func TestAttackResolvesViaSdesc(t *testing.T) {
	e := newTestEngine(73)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// The exchange is safe (§1.4) — fight from the cross instead.
	e.st.Characters["ch_aaa"].Room = "cross"
	e.st.Characters["ch_vic"].Room = "cross"
	e.st.Characters["ch_vic"].Sdesc = "tall clerk"

	runLine(t, e, sink, "attack tall")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_vic" {
		t.Fatalf("event = %+v, want combat.started on victim via sdesc", ev)
	}
}

// §3.3 article-strip (live-test 2026-12-30): the handler-side twins
// whisper, page and mail-send share resolveTarget's two-branch name
// match — raw CI prefix OR article-normalized prefix — so an
// article-less first word resolves a chartype display name. Rendered
// Ref names and the ambiguity list keep their listed (article-carrying)
// forms; ignore stays an exact EqualFold match and attack inherits the
// rule end to end.
func TestArticleStripNameMatch(t *testing.T) {
	e := newTestEngine(74)
	e.st.Characters["ch_cage"] = &store.Character{
		ID: "ch_cage", Name: "a cage hand", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(16)
	e.Subscribe("ch_aaa", alice)
	defer func() {
		e.Unsubscribe(alice)
		alice.Close()
	}()
	e.Connect("ch_aaa")

	// Whisper (room-local): the article-less first word, the bare
	// article word (raw, kept verbatim) and the name minus its own
	// article all resolve; the event's Ref name keeps the article.
	for _, tc := range []struct{ line, id, name string }{
		{"whisper cage hi", "ch_cage", "a cage hand"},     // normalized
		{"whisper the hi", "npc-factor", "the broker"},    // raw
		{"whisper broker hi", "npc-factor", "the broker"}, // name article strips
	} {
		runLine(t, e, alice, tc.line)
		ev := firstEvent(t, alice)
		if ev.Type != event.TypeChatWhispered || ev.Subject.ID != tc.id ||
			ev.Subject.Name != tc.name {
			t.Errorf("%q → event %+v, want chat.whispered on %s (%s)",
				tc.line, ev, tc.id, tc.name)
		}
	}
	// Bare `a` still refuses with the listed forms (room-local pool).
	runLine(t, e, alice, "whisper a hi")
	if it := <-alice.C(); it.Refusal == "" ||
		!strings.Contains(it.Refusal, "Which one:") ||
		!strings.Contains(it.Refusal, "a cage hand") ||
		!strings.Contains(it.Refusal, "a road-tramp") {
		t.Errorf("whisper a = %+v, want a Which-one listing the listed forms", it)
	}

	// Page (world-wide): same three forms, session line keeps the
	// listed name.
	for _, tc := range []struct{ line, want string }{
		{"page cage hi", "You page a cage hand: hi"},
		{"page the hi", "You page the broker: hi"},
		{"page broker hi", "You page the broker: hi"},
	} {
		runLine(t, e, alice, tc.line)
		if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != tc.want {
			t.Errorf("%q → %+v, want line %q", tc.line, it, tc.want)
		}
	}
	runLine(t, e, alice, "page a hi")
	if it := <-alice.C(); it.Refusal == "" ||
		!strings.Contains(it.Refusal, "Which one:") ||
		!strings.Contains(it.Refusal, "a cage hand") ||
		!strings.Contains(it.Refusal, "alice") {
		t.Errorf("page a = %+v, want a Which-one listing the listed forms", it)
	}

	// Mail send (world-wide): the recipient resolves article-less;
	// the record and the actor line carry the listed name.
	mailBefore := len(e.st.Mail)
	for _, tc := range []struct{ line, to, want string }{
		{"mail send cage Hi = x", "ch_cage", "You mail a cage hand: Hi."},
		{"mail send the hi = x", "npc-factor", "You mail the broker: hi."},
		{"mail send broker hi = x", "npc-factor", "You mail the broker: hi."},
	} {
		runLine(t, e, alice, tc.line)
		if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != tc.want {
			t.Errorf("%q → %+v, want line %q", tc.line, it, tc.want)
		}
		if len(e.st.Mail) != mailBefore+1 {
			t.Fatalf("%q → mail = %d records, want %d", tc.line, len(e.st.Mail), mailBefore+1)
		}
		mailBefore++
		if got := e.st.Mail[len(e.st.Mail)-1].To; got != tc.to {
			t.Errorf("%q → recipient %q, want %q", tc.line, got, tc.to)
		}
	}
	runLine(t, e, alice, "mail send a hi = x")
	if it := <-alice.C(); it.Refusal == "" ||
		!strings.Contains(it.Refusal, "Which one:") ||
		!strings.Contains(it.Refusal, "a cage hand") ||
		!strings.Contains(it.Refusal, "alice") {
		t.Errorf("mail send a = %+v, want a Which-one listing the listed forms", it)
	}

	// ignore is an exact EqualFold match on the full name — it never
	// inherited the prefix rule.
	runLine(t, e, alice, "ignore cage")
	if it := <-alice.C(); it.Refusal != verbs.RefusalNoOneByName {
		t.Errorf("ignore cage = %+v, want %q", it, verbs.RefusalNoOneByName)
	}

	// Attack inherits the rule end to end (the Exchange is safe —
	// fight from the cross like TestAttackResolvesViaSdesc).
	e.st.Characters["ch_aaa"].Room = "cross"
	e.st.Characters["ch_cage"].Room = "cross"
	runLine(t, e, alice, "attack cage")
	ev := firstEvent(t, alice)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_cage" {
		t.Fatalf("attack cage → event = %+v, want combat.started on a cage hand", ev)
	}
}

// --- D4 room & exit texture + clock (§3.11) --------------------------------

// D4 §3.11: `look <word>` — exit text verbatim, the derived way
// line when the exit has none, the §3.6 refusals for a withdrawn
// direction and a miss, the extra keyword case-insensitively, and
// the bare/empty block unchanged. Session-only: no event.
func TestLookWord(t *testing.T) {
	e := newTestEngine(65)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	// alice starts in the exchange; exchange → gate north, announced,
	// no text, no extras yet.

	runLine(t, e, sink, "look north")
	if it := <-sink.C(); it.Event != nil || len(it.Lines) != 1 ||
		it.Lines[0] != "The way north leads to The Gate." {
		t.Fatalf("derived way line = %+v", it)
	}

	// Exit text wins when present; a room extra appears (mutating
	// this engine's own world copy — testWorld builds fresh per call).
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID != "exchange" {
			continue
		}
		for j := range e.world.Rooms[i].Exits {
			if e.world.Rooms[i].Exits[j].Direction == content.North {
				e.world.Rooms[i].Exits[j].Text = "The Gate lies north, a toll post."
			}
		}
		e.world.Rooms[i].Extra = map[string]string{
			"sign": "A painted sign reads: all links announced daily.",
		}
	}

	runLine(t, e, sink, "look north")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "The Gate lies north, a toll post." {
		t.Errorf("exit text = %+v", it)
	}
	runLine(t, e, sink, "look n") // short form, case-insensitive
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "The Gate lies north, a toll post." {
		t.Errorf("short direction = %+v", it)
	}

	// Withdrawn → the §3.6 refusal, not the way line.
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID != "exchange" {
			continue
		}
		for j := range e.world.Rooms[i].Exits {
			if e.world.Rooms[i].Exits[j].Direction == content.North {
				e.world.Rooms[i].Exits[j].State = content.Withdrawn
			}
		}
	}
	runLine(t, e, sink, "look north")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoExit {
		t.Errorf("withdrawn look = %+v, want %q", it, verbs.RefusalNoExit)
	}
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID != "exchange" {
			continue
		}
		for j := range e.world.Rooms[i].Exits {
			if e.world.Rooms[i].Exits[j].Direction == content.North {
				e.world.Rooms[i].Exits[j].State = content.Announced
			}
		}
	}

	// Extra keyword: hit (case-insensitive), miss, and the intended
	// `look around` consequence of the shape change.
	runLine(t, e, sink, "look sign")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "A painted sign reads: all links announced daily." {
		t.Errorf("extra hit = %+v", it)
	}
	runLine(t, e, sink, "look SIGN")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "A painted sign reads: all links announced daily." {
		t.Errorf("extra hit case-insensitive = %+v", it)
	}
	runLine(t, e, sink, "look foo")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoItem {
		t.Errorf("extra miss = %+v, want %q", it, verbs.RefusalNoItem)
	}
	runLine(t, e, sink, "look around")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoItem {
		t.Errorf("look around = %+v, want %q (D4 shape change)", it, verbs.RefusalNoItem)
	}

	// Bare look and the empty line still render the §5.5 block.
	runLine(t, e, sink, "look")
	if it := <-sink.C(); it.Refusal != "" || len(it.Lines) == 0 {
		t.Errorf("bare look = %+v, want the room block", it)
	}
	runLine(t, e, sink, "")
	if it := <-sink.C(); it.Refusal != "" || len(it.Lines) == 0 {
		t.Errorf("empty line = %+v, want the room block", it)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (look emits no event)", got)
	}
}

// D4 §3.11: the clock at the pinned ticks — tick 0 is day 1 00:00,
// 600 an hour, 14 400 a day; no event.
func TestTimeClock(t *testing.T) {
	e := newTestEngine(66)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	// Full HP: passive regen (task 142) clamps to a no-op at max, so
	// it emits no state-wake and the sink carries only the time lines.
	alice := e.st.Characters["ch_aaa"]
	alice.HP = alice.MaxHP

	cases := []struct {
		tick uint64
		want string
	}{
		{0, "The lattice clock reads day 1, 00:00."},
		{599, "The lattice clock reads day 1, 00:59."},
		{600, "The lattice clock reads day 1, 01:00."},
		{14399, "The lattice clock reads day 1, 23:59."},
		{14400, "The lattice clock reads day 2, 00:00."},
	}
	for _, tc := range cases {
		e.st.Tick = tc.tick
		runLine(t, e, sink, "time")
		it := <-sink.C()
		if it.Event != nil || len(it.Lines) != 1 || it.Lines[0] != tc.want {
			t.Errorf("tick %d → %+v, want %q", tc.tick, it, tc.want)
		}
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (time emits no event)", got)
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

	// D4b: a held copy is not in reach for plain `get` — the
	// no-target refusal when nothing is in reach is unchanged
	// (refusalCarrying's get-line is retired).
	runLine(t, e, sink, "get brass") // slug prefix (§3.3 phrase match)
	if got := <-sink.C(); got.Refusal != "You see no such thing." {
		t.Errorf("second get = %+v, want %q", got, "You see no such thing.")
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

// C8: a chart that never fights (hp absent-or-0, damage 0, not
// aggressive) refuses `attack` with the named line — byte-exact — and
// starts no combat: no event, no engagement, no journal entry. An
// hp>0 chart still opens the fight; a player target (no chartype) is
// unaffected, so the PvP path is unchanged.
func TestAttackPeacefulChartRefused(t *testing.T) {
	e := newTestEngine(371)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// The two never-fight charts, their instances, and the new hp>0
	// grinding mob — all staged at the cross (the exchange is safe).
	// M2 names: Tracy/Casey pass through as authored (no leading
	// article → no "The " prefix); the broker still strips + prefixes.
	e.world.Chartypes = append(e.world.Chartypes,
		content.Chartype{ID: "traceroute", Name: "Tracy, the route runner", Description: "d"},
		content.Chartype{ID: "cage-hand", Name: "Casey, the stall keeper", Description: "d"},
		content.Chartype{ID: "factor", Name: "the broker", Description: "d"},
		content.Chartype{ID: "stray-ping", Name: "a pop-up pest", Description: "d", HP: 8, Damage: 2},
	)
	e.st.Characters["npc-traceroute"] = &store.Character{
		ID: "npc-traceroute", Name: "Tracy, the route runner", Chartype: "traceroute",
		Room: "cross", HP: 0, MaxHP: 0, Level: 1,
	}
	e.st.Characters["npc-cage"] = &store.Character{
		ID: "npc-cage", Name: "Casey, the stall keeper", Chartype: "cage-hand",
		Room: "cross", HP: 0, MaxHP: 0, Level: 1,
	}
	e.st.Characters["npc-stray"] = &store.Character{
		ID: "npc-stray", Name: "a pop-up pest", Chartype: "stray-ping",
		Room: "cross", HP: 8, MaxHP: 8, Level: 1,
	}
	e.st.Characters["npc-factor"].Room = "cross"
	e.st.Characters["ch_aaa"].Room = "cross"

	// Byte-exact refusal lines, alone in the item: no event, no
	// lines, no engagement, nothing journaled.
	for _, tc := range []struct{ line, want string }{
		{"attack tracy", "Tracy, the route runner doesn't fight."},
		{"attack casey", "Casey, the stall keeper doesn't fight."},
		{"attack broker", "The broker doesn't fight."},
	} {
		runLine(t, e, sink, tc.line)
		it := <-sink.C()
		if it.Refusal != tc.want {
			t.Errorf("%q → refusal %q, want byte-exact %q", tc.line, it.Refusal, tc.want)
		}
		if it.Event != nil || len(it.Lines) != 0 {
			t.Errorf("%q → item %+v, want the refusal alone (no combat event)", tc.line, it)
		}
	}
	if len(e.combat) != 0 {
		t.Errorf("engagements = %d, want 0 (the refusal opens none)", len(e.combat))
	}
	if e.log.Len() != 0 || e.log.NextSeq() != 1 {
		t.Errorf("log = %d events, next_seq = %d; the refusal emits nothing", e.log.Len(), e.log.NextSeq())
	}

	// An hp>0 chart is attackable as before.
	runLine(t, e, sink, "attack pest")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "npc-stray" {
		t.Fatalf("attack pest → event = %+v, want combat.started on the pop-up pest", ev)
	}
	if len(e.combat) != 1 {
		t.Errorf("engagements = %d, want 1", len(e.combat))
	}

	// PvP unchanged: a player target (empty chartype) opens the
	// fight on a fresh engine — the peaceful charts above never
	// touch this path.
	e2 := newTestEngine(372)
	sink2 := NewSink(8)
	e2.Subscribe("ch_aaa", sink2)
	defer func() {
		e2.Unsubscribe(sink2)
		sink2.Close()
	}()
	e2.st.Characters["ch_aaa"].Room = "cross"
	e2.st.Characters["ch_vic"].Room = "cross"
	runLine(t, e2, sink2, "attack victim")
	ev = firstEvent(t, sink2)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_vic" {
		t.Fatalf("attack victim → event = %+v, want combat.started (PvP unchanged)", ev)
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
	if got := <-sink.C(); len(got.Lines) != 2 ||
		got.Lines[0] != "The broker buys: a brass token (5 marks)." ||
		got.Lines[1] != "The broker sells: a brass token (5 marks)." {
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

// --- D11a mail (§3.2) -------------------------------------------------------

// D11a: the DONE walk — empty list, send success (state append +
// session-only actor line + mail.sent event shape with data
// {subject} ONLY + subject render + third session nothing), list
// with the unread header (D11b) and the unread star, read prints
// the body and marks the record, the star clears, out-of-range and
// malformed reads, and a second message keeps oldest-first
// numbering.
func TestMailListReadSend(t *testing.T) {
	e := newTestEngine(68)
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(16)
	vic := NewSink(16)
	cara := NewSink(16)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	e.Subscribe("ch_car", cara)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		e.Unsubscribe(cara)
		alice.Close()
		vic.Close()
		cara.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.Connect("ch_car")

	// Empty inbox: bare `mail` and `mail list` both pin the empty line.
	runLine(t, e, alice, "mail")
	if it := <-alice.C(); it.Refusal != "" || len(it.Lines) != 1 ||
		it.Lines[0] != "You have no mail." {
		t.Fatalf("bare mail = %+v, want the empty-inbox line", it)
	}
	runLine(t, e, alice, "mail list")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You have no mail." {
		t.Errorf("mail list = %+v", it)
	}

	// A sends B: actor session line, subject event, third nothing.
	runLine(t, e, alice, "mail send victim Hi = Are you there?")
	if it := <-alice.C(); it.Event != nil || len(it.Lines) != 1 ||
		it.Lines[0] != "You mail victim: Hi." {
		t.Fatalf("A session = %+v, want the You mail line", it)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeMailSent {
		t.Fatalf("B sink = %+v, want mail.sent", got)
	} else {
		ev := *got[0].Event
		if ev.Actor.ID != "ch_aaa" || ev.Subject.ID != "ch_vic" || ev.Room != "exchange" {
			t.Errorf("actor/subject/room = %q/%q/%q", ev.Actor.ID, ev.Subject.ID, ev.Room)
		}
		// data {subject} ONLY — the body never rides the event.
		if len(ev.Data) != 1 || ev.Data["subject"] != "Hi" {
			t.Errorf("data = %+v, want {subject: Hi} only", ev.Data)
		}
		snap := RenderView(e.Published())
		if got := render.Lines(ev, render.Observer{ID: "ch_vic", Name: "victim"}, snap); len(got) != 1 ||
			got[0] != "alice sends you mail: Hi." {
			t.Errorf("B render = %q", got)
		}
		if got := render.Lines(ev, render.Observer{ID: "ch_car", Name: "cara"}, snap); got != nil {
			t.Errorf("C render = %q, want nil", got)
		}
	}
	if got := collect(cara); len(got) != 0 {
		t.Errorf("C sink = %+v, want nothing", got)
	}

	// Stored record: m_<16hex> id, fields, unread.
	if len(e.st.Mail) != 1 {
		t.Fatalf("state mail = %d records, want 1", len(e.st.Mail))
	}
	m := e.st.Mail[0]
	if !strings.HasPrefix(m.ID, "m_") || len(m.ID) != 18 {
		t.Errorf("id = %q, want m_<16 hex>", m.ID)
	}
	if m.From != "ch_aaa" || m.To != "ch_vic" || m.Subject != "Hi" ||
		m.Text != "Are you there?" || m.Read {
		t.Errorf("record = %+v", m)
	}

	// B lists: unread header, oldest-first numbering, unread star.
	runLine(t, e, vic, "mail")
	if it := <-vic.C(); len(it.Lines) != 2 ||
		it.Lines[0] != "Your mail (1 unread):" ||
		it.Lines[1] != "1. * From alice: Hi" {
		t.Errorf("B list = %+v", it)
	}

	// B reads: From/subject + body, record marked read.
	runLine(t, e, vic, "mail read 1")
	if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 2 ||
		it.Lines[0] != "From alice, subject: Hi" || it.Lines[1] != "Are you there?" {
		t.Errorf("B read = %+v", it)
	}
	if !e.st.Mail[0].Read {
		t.Error("mail read must mark the record")
	}

	// B lists again: the star is gone; the header stays with the
	// unread count now at zero.
	runLine(t, e, vic, "mail")
	if it := <-vic.C(); len(it.Lines) != 2 ||
		it.Lines[0] != "Your mail (0 unread):" ||
		it.Lines[1] != "1. From alice: Hi" {
		t.Errorf("B list after read = %+v", it)
	}

	// Out of range and malformed <n>.
	runLine(t, e, vic, "mail read 2")
	if it := <-vic.C(); it.Refusal != "No such message." {
		t.Errorf("OOR = %+v", it)
	}
	runLine(t, e, vic, "mail read")
	if it := <-vic.C(); it.Refusal != refusalMailUsage {
		t.Errorf("read no n = %+v", it)
	}

	// Unknown subcommand → usage.
	runLine(t, e, vic, "mail frobnicate")
	if it := <-vic.C(); it.Refusal != refusalMailUsage {
		t.Errorf("unknown sub = %+v", it)
	}

	// A second message: numbering stays oldest-first; only the
	// unread one carries the star.
	runLine(t, e, cara, "mail send victim Second = later")
	if it := <-cara.C(); len(it.Lines) != 1 || it.Lines[0] != "You mail victim: Second." {
		t.Errorf("C send = %+v", it)
	}
	if got := collect(vic); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeMailSent {
		t.Fatalf("B second event = %+v", got)
	}
	if got := collect(alice); len(got) != 0 {
		t.Errorf("A sink = %+v, want nothing", got)
	}
	runLine(t, e, vic, "mail")
	if it := <-vic.C(); len(it.Lines) != 3 ||
		it.Lines[0] != "Your mail (1 unread):" ||
		it.Lines[1] != "1. From alice: Hi" ||
		it.Lines[2] != "2. * From cara: Second" {
		t.Errorf("B list two = %+v", it)
	}
}

// D11a: the send refusals (self, cap, unknown, ambiguous, missing
// separator, empty subject/text, length caps) and the offline
// recipient path — the record stores and mail.sent is logged with
// no session to push to.
func TestMailSendRefusalsAndOffline(t *testing.T) {
	e := newTestEngine(69)
	alice := NewSink(8)
	e.Subscribe("ch_aaa", alice)
	defer func() {
		e.Unsubscribe(alice)
		alice.Close()
	}()
	e.Connect("ch_aaa")

	runMail := func(line, want string) {
		t.Helper()
		runLine(t, e, alice, line)
		if it := <-alice.C(); it.Refusal != want {
			t.Errorf("%q = %+v, want %q", line, it, want)
		}
	}

	// Self.
	runMail("mail send alice hi = x", refusalMailSelf)
	// Missing ` = `.
	runMail("mail send victim hi there", refusalMailUsage)
	// Empty subject (the left side is name-only).
	runMail("mail send victim = hi", refusalMailUsage)
	// Empty text: the right side is present but blank. The line
	// reader trims a trailing ` = ` into the missing-separator form
	// above, so drive the handler directly for this arm.
	if out := e.handleMail("ch_aaa", verbs.Parsed{Text: "send victim hi = "}); out.Refusal != verbs.RefusalNoText {
		t.Errorf("empty text = %+v, want %q", out, verbs.RefusalNoText)
	}
	// Length caps (§4.2): 81-byte subject, 481-byte text.
	if out := e.handleMail("ch_aaa", verbs.Parsed{
		Text: "send victim " + strings.Repeat("s", 81) + " = x",
	}); out.Refusal != refusalMailSubjectLong {
		t.Errorf("81-byte subject = %+v, want %q", out, refusalMailSubjectLong)
	}
	if out := e.handleMail("ch_aaa", verbs.Parsed{
		Text: "send victim hi = " + strings.Repeat("t", 481),
	}); out.Refusal != refusalMailTextLong {
		t.Errorf("481-byte text = %+v, want %q", out, refusalMailTextLong)
	}
	// Unknown name.
	runMail("mail send nobody hi = x", verbs.RefusalNoOneByName)
	// Ambiguous prefix: "al" matches alice and alicia (added here —
	// the fixture's two road-tramps would muddy an "a" prefix).
	e.st.Characters["ch_ali"] = &store.Character{
		ID: "ch_ali", Name: "alicia", Room: "exchange", HP: 1, MaxHP: 1, Level: 1,
	}
	runMail("mail send al hi = x", "Which one: alice, alicia?")

	// Cap: the recipient already holds 50 records.
	for i := 0; i < store.MailCap; i++ {
		e.st.Mail = append(e.st.Mail, store.MailMessage{
			ID: fmt.Sprintf("m_%016x", i), From: "ch_car", To: "ch_vic",
			Subject: "s", Text: "t",
		})
	}
	runMail("mail send victim hi = x", refusalMailFull)

	// Offline recipient: no sink, never connected — the record
	// stores and mail.sent is logged (log-only delivery).
	e.st.Characters["ch_off"] = &store.Character{
		ID: "ch_off", Name: "offline", Room: "gate", HP: 1, MaxHP: 1, Level: 1,
	}
	before := len(e.st.Mail)
	logBefore := e.log.Len()
	runLine(t, e, alice, "mail send offline Ping = pong")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You mail offline: Ping." {
		t.Errorf("offline send session = %+v", it)
	}
	if len(e.st.Mail) != before+1 {
		t.Fatalf("mail = %d records, want %d", len(e.st.Mail), before+1)
	}
	m := e.st.Mail[len(e.st.Mail)-1]
	if m.To != "ch_off" || m.From != "ch_aaa" || m.Subject != "Ping" || m.Text != "pong" || m.Read {
		t.Errorf("offline record = %+v", m)
	}
	if e.log.Len() != logBefore+1 {
		t.Errorf("log len = %d, want %d (event logged for offline recipient)", e.log.Len(), logBefore+1)
	}
}

// --- D11b mail: unread header, delete, reply (§3.2) --------------------------

// D11b: delete removes the nth own-inbox record and renumbers the
// survivors (OOR → pinned refusal, malformed <n> → usage); reply
// resolves the nth message's from to a live character, builds the
// `Re:` subject (CI prefix, no double) and runs the full send path
// (append + mail.sent + You mail line); refusals: OOR, dead from,
// empty text, mailbox cap. The unread header (0 and N) rides list.
func TestMailDeleteReply(t *testing.T) {
	e := newTestEngine(70)
	alice := NewSink(16)
	vic := NewSink(16)
	e.Subscribe("ch_aaa", alice)
	e.Subscribe("ch_vic", vic)
	defer func() {
		e.Unsubscribe(alice)
		e.Unsubscribe(vic)
		alice.Close()
		vic.Close()
	}()
	e.Connect("ch_aaa")
	e.Connect("ch_vic")
	e.st.Characters["ch_car"] = &store.Character{
		ID: "ch_car", Name: "cara", Room: "exchange", HP: 1, MaxHP: 1, Level: 1,
	}

	// B's inbox: two crafted records, both unread.
	e.st.Mail = append(e.st.Mail,
		store.MailMessage{ID: "m_0000000000000001", From: "ch_aaa", To: "ch_vic", Subject: "First", Text: "one"},
		store.MailMessage{ID: "m_0000000000000002", From: "ch_car", To: "ch_vic", Subject: "Second", Text: "two"},
	)

	// Reply success: session line with the Re: subject, alice's
	// mail.sent ping (data {subject} only), new record to the
	// original from.
	runLine(t, e, vic, "mail reply 1 Thanks")
	if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 1 ||
		it.Lines[0] != "You mail alice: Re: First." {
		t.Fatalf("reply session = %+v", it)
	}
	if got := collect(alice); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeMailSent {
		t.Fatalf("A sink = %+v, want mail.sent", got)
	} else {
		ev := *got[0].Event
		if ev.Actor.ID != "ch_vic" || ev.Subject.ID != "ch_aaa" {
			t.Errorf("actor/subject = %q/%q", ev.Actor.ID, ev.Subject.ID)
		}
		if len(ev.Data) != 1 || ev.Data["subject"] != "Re: First" {
			t.Errorf("data = %+v, want {subject: Re: First}", ev.Data)
		}
	}
	m := e.st.Mail[len(e.st.Mail)-1]
	if m.From != "ch_vic" || m.To != "ch_aaa" || m.Subject != "Re: First" ||
		m.Text != "Thanks" || m.Read {
		t.Errorf("reply record = %+v", m)
	}

	// No double prefix (CI): an original already titled `re: hi`
	// keeps its own form in the reply subject.
	e.st.Mail = append(e.st.Mail, store.MailMessage{
		ID: "m_0000000000000003", From: "ch_aaa", To: "ch_vic", Subject: "re: hi", Text: "again",
	})
	runLine(t, e, vic, "mail reply 3 ok")
	if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 1 ||
		it.Lines[0] != "You mail alice: re: hi." {
		t.Errorf("CI no-double = %+v", it)
	}
	if got := collect(alice); len(got) != 1 || got[0].Event == nil ||
		got[0].Event.Type != event.TypeMailSent {
		t.Fatalf("A second ping = %+v", got)
	} else if ev := *got[0].Event; ev.Data["subject"] != "re: hi" {
		t.Errorf("subject = %v, want re: hi unchanged", ev.Data["subject"])
	}

	// OOR and malformed <n>.
	runLine(t, e, vic, "mail reply 9 hi")
	if it := <-vic.C(); it.Refusal != "No such message." {
		t.Errorf("reply OOR = %+v", it)
	}
	runLine(t, e, vic, "mail reply nope hi")
	if it := <-vic.C(); it.Refusal != refusalMailUsage {
		t.Errorf("reply malformed n = %+v", it)
	}

	// Dead from: a record whose sender no longer exists.
	e.st.Mail = append(e.st.Mail, store.MailMessage{
		ID: "m_0000000000000004", From: "ch_dead", To: "ch_vic", Subject: "Ghost", Text: "boo",
	})
	runLine(t, e, vic, "mail reply 4 hi")
	if it := <-vic.C(); it.Refusal != "No such message." {
		t.Errorf("dead from = %+v", it)
	}

	// Empty text: reachable through the line path (n resolves).
	runLine(t, e, vic, "mail reply 1")
	if it := <-vic.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("empty text = %+v, want %q", it, verbs.RefusalNoText)
	}

	// Delete: success line, the record is gone, survivors renumber
	// (list header counts the three unread; the dead-from sender
	// lists as unknown).
	runLine(t, e, vic, "mail delete 1")
	if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 1 ||
		it.Lines[0] != "Message deleted." {
		t.Fatalf("delete = %+v", it)
	}
	runLine(t, e, vic, "mail")
	if it := <-vic.C(); len(it.Lines) != 4 ||
		it.Lines[0] != "Your mail (3 unread):" ||
		it.Lines[1] != "1. * From cara: Second" ||
		it.Lines[2] != "2. * From alice: re: hi" ||
		it.Lines[3] != "3. * From unknown: Ghost" {
		t.Errorf("list after delete = %+v", it)
	}
	runLine(t, e, vic, "mail delete 4")
	if it := <-vic.C(); it.Refusal != "No such message." {
		t.Errorf("delete OOR = %+v", it)
	}
	runLine(t, e, vic, "mail delete x")
	if it := <-vic.C(); it.Refusal != refusalMailUsage {
		t.Errorf("delete malformed n = %+v", it)
	}

	// Cap: reply refuses when the target's mailbox already holds
	// 50 (alice holds the two replies; top it up to MailCap; inbox
	// slot 2 is the one from alice).
	n := 0
	for _, rec := range e.st.Mail {
		if rec.To == "ch_aaa" {
			n++
		}
	}
	for ; n < store.MailCap; n++ {
		e.st.Mail = append(e.st.Mail, store.MailMessage{
			ID: fmt.Sprintf("m_%016x", n), From: "ch_car", To: "ch_aaa",
			Subject: "s", Text: "t",
		})
	}
	runLine(t, e, vic, "mail reply 2 hi")
	if it := <-vic.C(); it.Refusal != refusalMailFull {
		t.Errorf("cap reply = %+v", it)
	}
	if got := collect(alice); len(got) != 0 {
		t.Errorf("A sink after refused reply = %+v, want nothing", got)
	}

	// Drain the inbox: each delete lands the pinned line, the last
	// one returns bare `mail` to the empty line.
	for i := 3; i >= 1; i-- {
		runLine(t, e, vic, fmt.Sprintf("mail delete %d", i))
		if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 1 ||
			it.Lines[0] != "Message deleted." {
			t.Fatalf("drain delete %d = %+v", i, it)
		}
	}
	runLine(t, e, vic, "mail")
	if it := <-vic.C(); it.Refusal != "" || len(it.Lines) != 1 ||
		it.Lines[0] != "You have no mail." {
		t.Errorf("list empty after drain = %+v", it)
	}
}

// --- D13 §4.9.1 dead-state action gate ---------------------------------------

// While `dead`, every verb is refused at dispatch except `look`, on
// the existing refusal channel with the pinned static text (no timer
// math). Refusals emit no event and leave state untouched. Respawn
// path itself (full HP, home room, character.respawned) is unchanged.
func TestDeadStateVerbGate(t *testing.T) {
	e := newTestEngine(84)
	alice := e.st.Characters["ch_aaa"]
	alice.Dead = true
	alice.HP = 0
	alice.RespawnAt = e.st.Tick + PlayerRespawnTicks
	// Stage resolvable args so a missing gate would not refuse at
	// parse: wild room (attack legal), victim in room, item on the
	// ground, announced exit east.
	alice.Room = "spur"
	e.st.Characters["ch_vic"].Room = "spur"
	e.st.Items[0].Room = "spur" // fixture brass-token

	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})

	// attack / get / go: refused with the D13 line — not the parse
	// or handler refusals those lines would otherwise produce.
	// (`get brass` is the §3.3 slug-prefix form that resolves.)
	for _, line := range []string{"attack victim", "get brass", "go east"} {
		runLine(t, e, sink, line)
		it := <-sink.C()
		if it.Refusal != refusalDead {
			t.Errorf("%q → %+v, want refusal %q", line, it, refusalDead)
		}
		if it.Event != nil || len(it.Lines) != 0 {
			t.Errorf("%q must be a pure refusal (no event/lines): %+v", line, it)
		}
	}
	if refusalDead != "You're still offline. You'll be back online at The Exchange." {
		t.Errorf("refusalDead = %q, want the offline-action pin", refusalDead)
	}

	// State untouched by the refusals: still dead, same room/pack.
	if !alice.Dead || alice.Room != "spur" || alice.HP != 0 {
		t.Errorf("dead actor mutated: %+v", alice)
	}
	if e.st.Items[0].Holder != "" {
		t.Errorf("get while dead acquired item: %+v", e.st.Items[0])
	}
	if e.log.Len() != 0 || e.log.NextSeq() != 1 {
		t.Errorf("gate emitted events: len=%d next=%d", e.log.Len(), e.log.NextSeq())
	}

	// look is the allowlist exception: session lines, no refusal.
	runLine(t, e, sink, "look")
	it := <-sink.C()
	if it.Refusal != "" || it.Event != nil || len(it.Lines) == 0 {
		t.Errorf("look while dead = %+v, want room-block lines", it)
	}
}

// Two-line knock-out notice (D13 §4.9.1, S2 wording): the victim's
// character.died view is the two knocked-offline lines; the others'
// view is `<name> is knocked offline for a moment.`. Respawn arrival
// feedback (character.respawned + §5.5 block) is covered by glass_test.
func TestDeathNoticeTwoLines(t *testing.T) {
	e := combatEngine(85)
	e.st.Characters["ch_vic"].HP = 1
	startFight(t, e)
	for i := 0; i < int(CombatRoundTicks)+2 && len(e.combat) > 0; i++ {
		if err := e.Step(); err != nil {
			t.Fatal(err)
		}
	}
	vic := e.st.Characters["ch_vic"]
	if !vic.Dead {
		t.Fatal("victim never died")
	}
	died := eventsOf(e.log, event.TypeCharacterDied)
	if len(died) != 1 {
		t.Fatalf("character.died events = %d, want 1", len(died))
	}
	got := render.Lines(died[0], render.Observer{ID: "ch_vic", Name: "victim"}, RenderView(e.Published()))
	want := []string{
		"You've been knocked offline for a moment.",
		"You'll be back online at The Exchange in 10 seconds.",
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("victim death lines = %#v, want %#v", got, want)
	}
	// Player deadline on this death: 100 ticks (not 600).
	if vic.RespawnAt == 0 || vic.RespawnAt-e.st.Tick > PlayerRespawnTicks+1 {
		t.Errorf("player RespawnAt = %d (tick %d), want ~%d ahead",
			vic.RespawnAt, e.st.Tick, PlayerRespawnTicks)
	}
	// Others still see the one-line room view of a player knock-out.
	other := render.Lines(died[0], render.Observer{ID: "ch_aaa", Name: "alice"}, RenderView(e.Published()))
	if len(other) != 1 || other[0] != "victim is knocked offline for a moment." {
		t.Errorf("other death lines = %#v, want [\"victim is knocked offline for a moment.\"]", other)
	}
}
