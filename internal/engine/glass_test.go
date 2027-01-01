package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// glassPrefix opens every §4.14.4 read-back line.
const glassPrefix = `On the looking glass: "`

// lookingGlass filters the read-back lines out of a rendered block.
func lookingGlass(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, glassPrefix) {
			out = append(out, l)
		}
	}
	return out
}

// linesItem returns the Lines payload of the first line-bearing sink
// item (the handler's Outcome.Lines rides ahead of the pushed events).
func linesItem(t *testing.T, items []Item) []string {
	t.Helper()
	for _, it := range items {
		if len(it.Lines) > 0 {
			return it.Lines
		}
	}
	t.Fatalf("no lines item among %+v", items)
	return nil
}

// TestLookingGlassEmptyBoard pins the empty case: an Exchange look
// still renders the block and carries no read-back line at all (not
// even a header).
func TestLookingGlassEmptyBoard(t *testing.T) {
	e := newTestEngine(41)
	e.st.Notices = nil // the fixture ships one notice — start clean
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "look")
	got := collect(sink)
	if len(got) != 1 || got[0].Event != nil || got[0].Refusal != "" {
		t.Fatalf("items = %+v, want one lines item", got)
	}
	if g := lookingGlass(got[0].Lines); len(g) != 0 {
		t.Errorf("empty board glass = %q, want none", g)
	}
	if len(got[0].Lines) == 0 || got[0].Lines[0] != "The Exchange" {
		t.Errorf("block = %q, want The Exchange first", got[0].Lines)
	}
}

// TestLookingGlassOnLookAndEntry pins the two delivery moments: a
// posted notice shows on the next look in the Exchange — after the
// block — and after the next entry (the go handler's move in), but
// never outside the Exchange.
func TestLookingGlassOnLookAndEntry(t *testing.T) {
	e := newTestEngine(42)
	e.st.Notices = nil
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Post through the verb (§4.14.4 reads back a real posting).
	runLine(t, e, sink, "notice market opens at six")
	firstEvent(t, sink) // notice.posted — the event, not the read-back
	want := `On the looking glass: "market opens at six" — alice.`

	// Look in the Exchange: the glass follows the block.
	runLine(t, e, sink, "look")
	block := linesItem(t, collect(sink))
	if block[0] != "The Exchange" {
		t.Errorf("block first line = %q, want The Exchange", block[0])
	}
	if g := lookingGlass(block); len(g) != 1 || g[0] != want {
		t.Errorf("look glass = %q, want [%q]", g, want)
	}
	if block[len(block)-1] != want {
		t.Errorf("glass line = %q, want it last, after the block", block[len(block)-1])
	}

	// Outside the Exchange: no read-back.
	e.st.Characters["ch_aaa"].Room = "gate"
	runLine(t, e, sink, "look")
	if g := lookingGlass(linesItem(t, collect(sink))); len(g) != 0 {
		t.Errorf("gate look glass = %q, want none", g)
	}

	// Entering the Exchange (gate → exchange): the events arrive
	// first, then the arrival block + glass as session lines — one
	// separator blank (§5.4), the block, the read-back last.
	runLine(t, e, sink, "go south")
	items := collect(sink)
	entry := linesItem(t, items)
	if len(entry) < 2 || entry[0] != "" || entry[1] != "The Exchange" {
		t.Errorf("entry lines = %q, want [\"\" The Exchange …]", entry)
	}
	if g := lookingGlass(entry); len(g) != 1 || g[0] != want {
		t.Errorf("entry glass = %q, want [%q]", g, want)
	}
	if entry[len(entry)-1] != want {
		t.Errorf("entry glass line = %q, want it last", entry[len(entry)-1])
	}
}

// TestLookingGlassNewestFiveOldestFirst pins the cap and the order:
// six notices → the tail five, oldest first (the newest is the last
// line), the oldest dropped.
func TestLookingGlassNewestFiveOldestFirst(t *testing.T) {
	e := newTestEngine(43)
	e.st.Notices = nil
	for i := 1; i <= 6; i++ {
		e.st.Notices = append(e.st.Notices, store.Notice{
			ID:     fmt.Sprintf("n_%d", i),
			Author: "ch_aaa",
			Text:   fmt.Sprintf("notice %d", i),
		})
	}
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "look")
	g := lookingGlass(linesItem(t, collect(sink)))
	if len(g) != 5 {
		t.Fatalf("glass lines = %d (%q), want 5", len(g), g)
	}
	for i, n := range []int{2, 3, 4, 5, 6} { // notice 1 dropped, oldest first
		want := fmt.Sprintf(`On the looking glass: "notice %d" — alice.`, n)
		if g[i] != want {
			t.Errorf("line %d = %q, want %q", i, g[i], want)
		}
	}
}

// TestLookingGlassAuthorResolution pins the author rendering (T13):
// the notice's stored display name when set (captured at post time —
// a disconnected guest keeps theirs), else the snapshot character
// record's display name by id (older notices), else "someone" — the
// read-back never renders "unknown".
func TestLookingGlassAuthorResolution(t *testing.T) {
	e := newTestEngine(44)
	e.st.Notices = nil
	e.st.Notices = append(e.st.Notices,
		store.Notice{ID: "n_1", Author: "ch_aaa", Text: "by alice"},
		store.Notice{ID: "n_2", Author: "ch_gone", Text: "by nobody"},
		store.Notice{ID: "n_3", Author: "ch_gone", AuthorName: "sprocket", Text: "by guest"},
	)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "look")
	g := lookingGlass(linesItem(t, collect(sink)))
	want := []string{
		`On the looking glass: "by alice" — alice.`,
		`On the looking glass: "by nobody" — someone.`,
		`On the looking glass: "by guest" — sprocket.`,
	}
	if len(g) != len(want) {
		t.Fatalf("glass lines = %q, want %q", g, want)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, g[i], want[i])
		}
	}
	if joined := strings.Join(g, "\n"); strings.Contains(joined, "unknown") {
		t.Errorf("glass output must never say \"unknown\": %q", joined)
	}
}

// TestNoticeAuthorNameStoredAtPost pins T13's notice write: the
// author's display name rides the record from post time, so the
// read-back keeps it after the guest-style record removal — while the
// Author id stays for old records and id-based logic.
func TestNoticeAuthorNameStoredAtPost(t *testing.T) {
	e := newTestEngine(45)
	e.st.Notices = nil
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "notice guest book closes")
	firstEvent(t, sink) // notice.posted

	n := e.st.Notices[0]
	if n.Author != "ch_aaa" || n.AuthorName != "alice" || n.Text != "guest book closes" {
		t.Errorf("notice = %+v, want Author ch_aaa, AuthorName alice, the posted text", n)
	}

	// The record goes the way of a disconnected guest: the stored
	// name still renders.
	delete(e.st.Characters, "ch_aaa")
	g := glassLines(BuildSnapshot(e.st, e.world))
	want := `On the looking glass: "guest book closes" — alice.`
	if len(g) != 1 || g[0] != want {
		t.Errorf("glass = %q, want [%q]", g, want)
	}
}

// TestRoomBlockOnNonExchangeArrival pins the §5.5 delivery outside
// the Exchange: a go arrival carries the block — one separator blank
// (§5.4), then the block — and never the glass (§4.14.4 is
// exchange-kind only).
func TestRoomBlockOnNonExchangeArrival(t *testing.T) {
	e := newTestEngine(46)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "go north") // exchange → gate
	items := collect(sink)
	if len(items) != 3 {
		t.Fatalf("items = %+v, want room.left, room.entered, block", items)
	}
	if items[0].Event == nil || items[1].Event == nil {
		t.Fatalf("items = %+v, want the two movement events first", items)
	}
	want := []string{"", "The Gate", "d", "", "Exits: south."}
	got := items[2].Lines
	if len(got) != len(want) {
		t.Fatalf("arrival block = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if items[2].Event != nil || items[2].Refusal != "" {
		t.Errorf("arrival item = %+v, want session lines only", items[2])
	}
	for _, l := range got {
		if strings.HasPrefix(l, glassPrefix) {
			t.Errorf("glass line outside the Exchange: %q", l)
		}
	}
}

// TestRoomBlockRespawnReturn pins §5.5 on the respawn return: the
// character.respawned line leads (room.entered does not fire), then
// one separator blank, the Exchange block, and the glass last — the
// respawned session's sink gets both items in that order.
func TestRoomBlockRespawnReturn(t *testing.T) {
	e := newTestEngine(47)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Alice dies away in the Spur; the respawn is due this tick.
	c := e.st.Characters["ch_aaa"]
	c.Dead = true
	c.HP = 0
	c.Room = "spur"
	c.RespawnAt = e.st.Tick
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	items := collect(sink)
	if len(items) != 2 {
		t.Fatalf("items = %+v, want the respawned event then the block", items)
	}
	if items[0].Event == nil || items[0].Event.Type != event.TypeCharacterRespawned {
		t.Fatalf("item 0 = %+v, want character.respawned", items[0])
	}
	got := items[1].Lines
	wantGlass := `On the looking glass: "post at six" — alice.`
	if len(got) < 3 || got[0] != "" || got[1] != "The Exchange" {
		t.Fatalf("respawn block = %q, want [\"\" The Exchange …]", got)
	}
	if got[len(got)-1] != wantGlass {
		t.Errorf("respawn glass = %q, want %q last", got[len(got)-1], wantGlass)
	}
	if got[0] == "" && len(got) > 1 && got[1] == "" {
		t.Errorf("respawn block leads with two blanks: %q", got)
	}
	if c.Room != "exchange" || c.Dead || c.HP != c.MaxHP {
		t.Errorf("respawned alice = room %q dead %v HP %d/%d, want exchange, alive, full",
			c.Room, c.Dead, c.HP, c.MaxHP)
	}
}

// TestRoomBlockPlacementLines pins §5.5 on login/attach placement:
// Connect answers with the block (+ glass in the Exchange) and no
// separator blank — nothing event-shaped precedes a placement.
func TestRoomBlockPlacementLines(t *testing.T) {
	e := newTestEngine(48)

	room, lines, ok := e.Connect("ch_aaa") // loop not running: inline
	if !ok || room != "exchange" {
		t.Fatalf("Connect = %q,%v, want exchange,true", room, ok)
	}
	wantGlass := `On the looking glass: "post at six" — alice.`
	if len(lines) < 3 || lines[0] != "The Exchange" {
		t.Fatalf("placement lines = %q, want The Exchange first (no separator blank)", lines)
	}
	if lines[len(lines)-1] != wantGlass {
		t.Errorf("placement glass = %q, want %q last", lines[len(lines)-1], wantGlass)
	}
}
