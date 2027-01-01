package main

// §8 Phase 4 — the slice acceptance run (task 034), extended to area
// 5 (task 041) and area 6 (task 046): one scripted pass over a fresh
// server on each transport — register, walk the slice (exchange →
// gate → backbone → spur → loop → cut), fight both charts, gain XP,
// sell the brass tag at the broker, read the looking glass — then the
// routing table north of the Trunk (the trace-the-route commission
// accepted off the traceroute's dialogue keyword, its goto/kill/
// acquire steps walked to M5's appended talk step, `talk mo`
// completing it for the 20-mark reward, then
// the stray ping's patrol arrival, the leak's flapper ambush, the
// lost label drop and sale) — then the colo east of the Cut (the
// clear-the-rack commission accepted off the cage hand's dialogue
// keyword and walked goto → kill → acquire → talk (Casey) to its
// 20-mark reward on
// the colo legs, the cage hand's patrol, the rack's crawler ambush,
// the meme pin drop and sale) — then SIGTERM and check state.json is
// consistent. A refusal
// fails the run unless the design intends it (the safe-room attack
// refusal).

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/store"
	ws "github.com/lee8oi/websockets"
)

// sliceKnownRefusals is every §3.6 parse refusal plus the five
// handler refusals of §4.13 — the complete refusal vocabulary. Any
// one of them in the output is a design refusal; only the allowed set
// may appear in this script.
var sliceKnownRefusals = []string{
	"You don't know how to do that.",
	"That verb takes no argument.",
	"Which way?",
	"That verb needs words.",
	"One word only.",
	"You can't go that way.",
	"You see no such thing.",
	"No one here by that name.",
	"You can't start a fight here.",
	"You're not in a fight.",
	"You already carry that.",
	"You're not carrying that.",
	"The broker is not here.",
}

// sliceAllowedRefusals: the one refusal this script intentionally
// provokes — `attack` in the safe Exchange (§3.2).
var sliceAllowedRefusals = map[string]bool{
	"You can't start a fight here.": true,
}

// assertSliceRefusals fails when the blob carries a known refusal
// outside the allowed set. Prose lines ("You go north.", "You miss
// …") are not refusals and are never matched here.
func assertSliceRefusals(t *testing.T, blob string) {
	t.Helper()
	for _, line := range strings.Split(blob, "\n") {
		for _, r := range sliceKnownRefusals {
			if strings.Contains(line, r) && !sliceAllowedRefusals[r] {
				t.Errorf("unexpected refusal %q in output (line %q)", r, line)
			}
		}
		if strings.Contains(line, "Which one: ") {
			t.Errorf("unexpected ambiguity refusal in output (line %q)", line)
		}
	}
}

// --- serve lifecycle ---------------------------------------------------------

// sliceServe is one fresh serveRun on ephemeral ports with its own
// data dir (TestServeLifecycle's pattern).
type sliceServe struct {
	dataDir  string
	httpAddr string
	textAddr string
	stop     chan os.Signal
	code     chan int
	out      *syncOut
}

func startSliceServe(t *testing.T) *sliceServe {
	t.Helper()
	sv := &sliceServe{
		dataDir: t.TempDir(),
		stop:    make(chan os.Signal, 1),
		code:    make(chan int, 1),
		out:     &syncOut{},
	}
	go func() {
		sv.code <- serveRun(
			filepath.Join("..", "..", "content"), sv.dataDir,
			"127.0.0.1:0", "127.0.0.1:0", nil, sv.out, io.Discard, sv.stop)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := sv.out.String()
		h, okH := listenAddr(s, "http")
		x, okX := listenAddr(s, "text")
		if okH && okX {
			sv.httpAddr, sv.textAddr = h, x
			return sv
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve never reported its listeners: %q", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// shutdown sends SIGTERM and requires exit 0 inside 10 s (the serve
// timer itself is 4 s, §4.5).
func (sv *sliceServe) shutdown(t *testing.T) {
	t.Helper()
	sv.stop <- syscall.SIGTERM
	select {
	case c := <-sv.code:
		if c != 0 {
			t.Errorf("serve exit = %d, want 0", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop on SIGTERM")
	}
}

func findSliceChar(st *store.State, name string) *store.Character {
	for _, c := range st.Characters {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// assertSliceState reloads state.json through the store loader (§4.3
// fail-closed — a torn or inconsistent file refuses here) and checks
// the script's residue: the killer home with XP 59 / level 3 / 63
// marks (the slice's 20, area 5's stray ping 5 + flapper 16, area
// 6's crawler 18 — the XP pins every kill; 59 stops one short of the
// level-4 threshold at 60; marks carry the three sales — brass 5,
// lost label 8, meme pin 10 — plus trace-the-route's 20 and
// clear-the-rack's 20). The run
// outlives every killed chart's 60 s respawn except the last, so
// only the crawler — fallen seconds ago — is checked dead; all
// three drops are gone, both quests sit completed, the one notice
// remains, M5 Item 0's seeded lost label still stands in Lost
// Property Corner and M6's toolbox still stands in The Power Closet
// with its cookie inside (the script never opens the loose panel or
// enters the closet), and the
// 033 journal sits beside the file.
func assertSliceState(t *testing.T, dataDir, charName, noticeText string) {
	t.Helper()
	world, err := content.Load(filepath.Join("..", "..", "content"))
	if err != nil {
		t.Fatalf("content.Load: %v", err)
	}
	s := store.New(dataDir)
	if err := s.Load(world); err != nil {
		t.Fatalf("store Load after shutdown (state.json must be consistent): %v", err)
	}
	st := s.State()

	killer := findSliceChar(st, charName)
	if killer == nil {
		t.Fatalf("character %q missing from state.json (%d characters)", charName, len(st.Characters))
	}
	if killer.Room != "exchange" {
		t.Errorf("room = %q, want exchange (the script ends at the broker)", killer.Room)
	}
	if killer.XP != 59 {
		t.Errorf("XP = %d, want 59 (6 + 14 slice, +5 stray ping, +16 flapper, +18 crawler)", killer.XP)
	}
	if killer.Level != 3 {
		t.Errorf("level = %d, want 3 (59 XP stays under §1.7's level-4 threshold of 60)", killer.Level)
	}
	if killer.MaxHP != 40 {
		t.Errorf("MaxHP = %d, want 40 (30 + the three level-ups' +5)", killer.MaxHP)
	}
	if killer.HP <= 0 || killer.HP > killer.MaxHP {
		t.Errorf("HP = %d/%d, want a live character inside its max", killer.HP, killer.MaxHP)
	}
	if killer.Marks != 63 {
		t.Errorf("marks = %d, want 63 (brass tag 5 + lost label 8 + meme pin 10 + trace-the-route 20 + clear-the-rack 20)", killer.Marks)
	}
	if qs := killer.Quests["trace-the-route"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("quest trace-the-route = %+v, want completed (its 20 marks are inside the 63)", qs)
	}
	if qs := killer.Quests["clear-the-rack"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("quest clear-the-rack = %+v, want completed (its 20 marks are inside the 63)", qs)
	}
	if killer.Dead || killer.Guest {
		t.Errorf("dead=%v guest=%v, want a live player", killer.Dead, killer.Guest)
	}

	if acc := st.Accounts[charName]; acc == nil || acc.Character != killer.ID {
		t.Errorf("account %q binding = %+v, want character %q", charName, acc, killer.ID)
	}
	// The three drops were sold; the surviving records are M5 Item
	// 0's seeded label in Lost Property Corner and M6 Item 0's
	// Power Closet pair — the toolbox on the ground with the cookie
	// inside it (holder = the toolbox's instance id).
	if len(st.Items) != 3 {
		t.Errorf("items = %+v, want exactly the three seeded records", st.Items)
	}
	var box *store.Item
	for i := range st.Items {
		it := &st.Items[i]
		switch {
		case it.Itemtype == "prefix":
			if it.Room != "lost-property-corner" || it.Holder != "" {
				t.Errorf("label = %+v, want the unheld prefix on Lost Property Corner's ground", *it)
			}
		case it.Itemtype == "toolbox":
			if it.Room != "pdu" || it.Holder != "" {
				t.Errorf("toolbox = %+v, want the unheld toolbox on The Power Closet's ground", *it)
			}
			box = it
		case it.Itemtype == "keepalive":
			// the cookie: holder checked against box below
		default:
			t.Errorf("unexpected item = %+v", *it)
		}
	}
	if box == nil {
		t.Fatal("toolbox record missing from state.json")
	}
	cookieInBox := false
	for i := range st.Items {
		if st.Items[i].Itemtype == "keepalive" && st.Items[i].Holder == box.ID {
			cookieInBox = true
		}
	}
	if !cookieInBox {
		t.Errorf("items = %+v, want the cookie held by toolbox %q", st.Items, box.ID)
	}
	if len(st.Notices) != 1 || st.Notices[0].Text != noticeText || st.Notices[0].Author != killer.ID {
		t.Errorf("notices = %+v, want one %q authored by %s", st.Notices, noticeText, killer.ID)
	}

	// Every killed chart respawns home 60 s after it falls and the
	// run outlives that window for all but the last kill — XP 59
	// (above) proves all five. The crawler fell seconds before
	// shutdown: its body is still in the rack.
	if crawler := findSliceChar(st, "a lag slug"); crawler == nil || !crawler.Dead || crawler.Room != "rack" {
		t.Errorf("crawler = %+v, want dead in rack", crawler)
	}
	if broker := findSliceChar(st, "the broker"); broker == nil || broker.Dead {
		t.Errorf("broker = %+v, want alive in the exchange", broker)
	}

	if _, err := os.Stat(filepath.Join(dataDir, "events.jsonl")); err != nil {
		t.Errorf("events.jsonl beside state.json: %v", err)
	}
}

// --- text transport client ---------------------------------------------------

// sliceText is a plain-TCP client: a reader goroutine appends to a
// buffer; wait() matches from a moving cursor so repeated lines
// ("You go north.") each need their own occurrence.
type sliceText struct {
	conn net.Conn
	mu   sync.Mutex
	buf  []byte
	pos  int // cursor into buf; test goroutine only
}

func dialSliceText(t *testing.T, addr string) *sliceText {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("text dial %s: %v", addr, err)
	}
	tc := &sliceText{conn: conn}
	go func() {
		tmp := make([]byte, 4096)
		for {
			n, err := conn.Read(tmp)
			if n > 0 {
				tc.mu.Lock()
				tc.buf = append(tc.buf, tmp[:n]...)
				tc.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	return tc
}

func (tc *sliceText) send(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(tc.conn, line+"\n"); err != nil {
		t.Fatalf("text send %q: %v", line, err)
	}
}

func (tc *sliceText) snapshot() string {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return string(tc.buf)
}

func (tc *sliceText) wait(t *testing.T, substr string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		s := tc.snapshot()
		if i := strings.Index(s[tc.pos:], substr); i >= 0 {
			tc.pos += i + len(substr)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("text: timed out waiting for %q\n--- output so far ---\n%q", substr, s)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// waitAny matches the earliest of several substrings from the moving
// cursor, consumes it and reports which one — the fight outcomes
// (kill vs own death) are mutually exclusive, but only the first
// event may advance the cursor.
func (tc *sliceText) waitAny(t *testing.T, d time.Duration, subs ...string) string {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		s := tc.snapshot()
		at, which := -1, ""
		for _, sub := range subs {
			if i := strings.Index(s[tc.pos:], sub); i >= 0 && (at < 0 || i < at) {
				at, which = i, sub
			}
		}
		if at >= 0 {
			tc.pos += at + len(which)
			return which
		}
		if time.Now().After(deadline) {
			t.Fatalf("text: timed out waiting for any of %q\n--- output so far ---\n%q", subs, s)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (tc *sliceText) close() { _ = tc.conn.Close() }

// --- websocket transport client ---------------------------------------------

// sliceWS is a browser-protocol client over ws.ClientDial: a reader
// goroutine feeds a frame channel; waitLine() ingests frames into an
// arrival-ordered line stream (lines frames and refusal texts) and
// matches from a moving cursor.
type sliceWS struct {
	conn     *ws.Conn
	frames   chan map[string]any
	out      []string // arrival-ordered rendered lines + refusal texts
	pos      int      // cursor into out; test goroutine only
	refusals []string
	events   []string
	// lastInput paces sendInput to the server's per-session input
	// limit (T17: 5 lines/sec — extras answered "Slow down."): the
	// walk is scripted, but it must not move faster than the limit
	// allows or the pass trips the rate refusal.
	lastInput time.Time
}

func dialSliceWS(t *testing.T, httpAddr string) *sliceWS {
	t.Helper()
	conn, err := ws.ClientDial("ws://"+httpAddr+"/ws", 5*time.Second)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	wc := &sliceWS{conn: conn, frames: make(chan map[string]any, 256)}
	go func() {
		defer close(wc.frames)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var m map[string]any
			if err := json.Unmarshal(data, &m); err != nil {
				m = map[string]any{"kind": "undecodable", "raw": string(data)}
			}
			wc.frames <- m
		}
	}()
	return wc
}

func (wc *sliceWS) send(t *testing.T, env map[string]any) {
	t.Helper()
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("ws marshal %v: %v", env, err)
	}
	if err := wc.conn.WriteMessage(ws.TextMessage, data); err != nil {
		t.Fatalf("ws send %v: %v", env, err)
	}
}

// sendInput sends one input line, spaced so consecutive sends are at
// least the T17 rate window's fifth-slot apart (210 ms > 1000/5 ms):
// every send then lands ≥1 s after the fifth-before on the server's
// sliding window, so the scripted walk never draws "Slow down."
func (wc *sliceWS) sendInput(t *testing.T, line string) {
	t.Helper()
	if !wc.lastInput.IsZero() {
		if wait := 210*time.Millisecond - time.Since(wc.lastInput); wait > 0 {
			time.Sleep(wait)
		}
	}
	wc.lastInput = time.Now()
	wc.send(t, map[string]any{"kind": "input", "line": line})
}

// ingest files one frame: rendered lines and refusal texts join the
// out stream; events are recorded; an error frame fails the run.
func (wc *sliceWS) ingest(t *testing.T, m map[string]any) {
	t.Helper()
	switch m["kind"] {
	case "lines":
		ls, _ := m["lines"].([]any)
		for _, l := range ls {
			s, _ := l.(string)
			wc.out = append(wc.out, s)
		}
	case "refusal":
		txt, _ := m["text"].(string)
		wc.refusals = append(wc.refusals, txt)
		wc.out = append(wc.out, txt)
	case "event":
		if ev, ok := m["event"].(map[string]any); ok {
			ty, _ := ev["type"].(string)
			wc.events = append(wc.events, ty)
		}
	case "error":
		t.Fatalf("ws error frame: %v", m["text"])
	case "welcome", "state", "map":
		// recorded implicitly; nothing to surface (map = the §6.2
		// HUD known-room frame — browser-only, no transcript lines)
	case "undecodable":
		t.Fatalf("ws undecodable frame: %v", m["raw"])
	default:
		t.Fatalf("ws unknown frame: %v", m)
	}
}

// next pops and ingests the following frame.
func (wc *sliceWS) next(t *testing.T, d time.Duration) map[string]any {
	t.Helper()
	select {
	case m, ok := <-wc.frames:
		if !ok {
			t.Fatal("ws: connection closed while waiting for a frame")
		}
		wc.ingest(t, m)
		return m
	case <-time.After(d):
		t.Fatal("ws: timed out waiting for a frame")
	}
	return nil
}

func (wc *sliceWS) waitLine(t *testing.T, substr string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		joined := strings.Join(wc.out, "\n")
		if i := strings.Index(joined[wc.pos:], substr); i >= 0 {
			wc.pos += i + len(substr)
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("ws: timed out waiting for %q\n--- out ---\n%q\n--- refusals %v events %v",
				substr, joined, wc.refusals, wc.events)
		}
		select {
		case m, ok := <-wc.frames:
			if !ok {
				t.Fatalf("ws: connection closed waiting for %q\n--- out ---\n%q", substr, strings.Join(wc.out, "\n"))
			}
			wc.ingest(t, m)
		case <-time.After(remaining):
			t.Fatalf("ws: timed out waiting for %q\n--- out ---\n%q\n--- refusals %v events %v",
				substr, strings.Join(wc.out, "\n"), wc.refusals, wc.events)
		}
	}
}

// waitAnyLine is waitLine over several candidates: the earliest match
// wins, is consumed and reported (text's waitAny twin).
func (wc *sliceWS) waitAnyLine(t *testing.T, d time.Duration, subs ...string) string {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		joined := strings.Join(wc.out, "\n")
		at, which := -1, ""
		for _, sub := range subs {
			if i := strings.Index(joined[wc.pos:], sub); i >= 0 && (at < 0 || i < at) {
				at, which = i, sub
			}
		}
		if at >= 0 {
			wc.pos += at + len(which)
			return which
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("ws: timed out waiting for any of %q\n--- out ---\n%q\n--- refusals %v events %v",
				subs, joined, wc.refusals, wc.events)
		}
		select {
		case m, ok := <-wc.frames:
			if !ok {
				t.Fatalf("ws: connection closed waiting for %q\n--- out ---\n%q", subs, strings.Join(wc.out, "\n"))
			}
			wc.ingest(t, m)
		case <-time.After(remaining):
			t.Fatalf("ws: timed out waiting for any of %q\n--- out ---\n%q\n--- refusals %v events %v",
				subs, strings.Join(wc.out, "\n"), wc.refusals, wc.events)
		}
	}
}

func (wc *sliceWS) close() { _ = wc.conn.Close() }

// --- area 5 (§1.8): the routing table --------------------------------------

// walkToRoutingTable walks exchange → gate → Trunk → the join,
// pinning each §5.5 arrival block. Used at the leg's start and
// after every respawn (players return to the Exchange, §4.9.1).
func (tc *sliceText) walkToRoutingTable(t *testing.T) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\r\n\r\nThe Town Gate"},
		{"north", "\r\n\r\nThe Crossroads"},
		{"north", "\r\n\r\nForum Square"},
	} {
		tc.send(t, "go "+step.dir)
		tc.wait(t, "You go "+step.dir+".", 10*time.Second)
		tc.wait(t, step.block, 10*time.Second)
	}
}

// walkToRoutingTable is the WS twin (blocks join with "\n").
func (wc *sliceWS) walkToRoutingTable(t *testing.T) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\n\nThe Town Gate"},
		{"north", "\n\nThe Crossroads"},
		{"north", "\n\nForum Square"},
	} {
		wc.sendInput(t, "go "+step.dir)
		wc.waitLine(t, "You go "+step.dir+".", 10*time.Second)
		wc.waitLine(t, step.block, 10*time.Second)
	}
}

// sliceArea5Text is the text leg through area 5 (owner decision
// 2026-12-26): the join north of the Trunk, the stray ping's patrol
// grind, the leak's ambush, the lost label home to the broker — and, at
// its head, the trace-the-route commission (D5): accepted off the
// traceroute's dialogue keyword, walked goto → kill → acquire to the
// talk step, then completed by `talk mo` with the 20-mark reward
// (§9.2, M5 row 6).
//
// Two races are scripted around, not through:
//
//   - the stray ping patrols every 100 ticks and does not skip an
//     engagement, so the attack waits for a live arrival line — a
//     step has just happened, the next is 10 s away, and the target
//     cannot refuse the attack by being gone;
//   - the flapper opens the fight on sight (§4.15.1), so
//     combat.started must land before the script's own attack —
//     which finds the engagement open and does nothing. A level-2
//     character loses that open fight more often than it wins it, so
//     a death costs only the 60 s respawn: full HP on return, the
//     flapper keeps every point of damage, and the loop converges
//     (bounded at four engagements).
func sliceArea5Text(t *testing.T, tc *sliceText) {
	tc.walkToRoutingTable(t)

	// D5 accept (§9.2 lifecycle 2): the live arrival puts the
	// giver in the room with a 10 s dwell; one keyword say draws
	// the reply and the accept in the same tick, in emission order
	// (say → reply → accept). The say must precede any attack —
	// an engaged NPC never speaks.
	tc.wait(t, "Tracy, the route runner arrives.", 30*time.Second)
	tc.send(t, "say commission")
	tc.wait(t, `You say, "commission"`, 10*time.Second)
	tc.wait(t, `Tracy, the route runner says, "Lost label, last seen near The Lost Posts. There's a glitch gremlin in Comment Alley that keeps peeling them off. Bring one back and I'll make it worth your while."`, 10*time.Second)
	tc.wait(t, "You accept the commission: Find the Lost Label.", 10*time.Second)

	// The goto step: north through the Next Hop to the Blackhole —
	// room.entered fires the advance in the go's own event batch
	// (after the You-go line, ahead of the §5.5 block), then the
	// walk back to the routing table for the attack loop.
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Next Corner", 10*time.Second)
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "You advance Find the Lost Label to step 2.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Lost Posts", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Next Corner", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nForum Square", 10*time.Second)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("stray ping survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToRoutingTable(t)
		}
		tc.wait(t, "a pop-up pest arrives.", 30*time.Second)
		tc.send(t, "attack a pop-up pest")
		tc.wait(t, "You start clearing a pop-up pest.", 10*time.Second)
		if tc.waitAny(t, 60*time.Second, "You close the pop-up pest.", "You've been knocked offline for a moment.") == "You close the pop-up pest." {
			break
		}
		tc.wait(t, "You're back online at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 5 XP. (total 25)", 10*time.Second)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("flapper survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToRoutingTable(t)
		}
		tc.send(t, "go west")
		tc.wait(t, "You go west.", 10*time.Second)
		tc.wait(t, "a glitch gremlin starts a scuffle with you.", 10*time.Second)
		tc.wait(t, "\r\n\r\nComment Alley", 10*time.Second)
		tc.send(t, "attack a glitch gremlin")
		if tc.waitAny(t, 75*time.Second, "You smooth out the glitch gremlin.", "You've been knocked offline for a moment.") == "You smooth out the glitch gremlin." {
			break
		}
		tc.wait(t, "You're back online at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 16 XP. (total 41)", 10*time.Second)
	tc.wait(t, "You reach level 3.", 10*time.Second)
	tc.wait(t, "a glitch gremlin drops a lost label.", 10*time.Second)
	// The kill step's advance rides the killing-blow round after
	// the drop (§4.14.1–2 emission order), never on a lost retry.
	tc.wait(t, "You advance Find the Lost Label to step 3.", 10*time.Second)

	// marks before/after the reward: nothing has paid out since
	// the brass sale (5); the get mutates the pack and the acquire
	// step fires live — M5 row 6: it advances to the appended talk
	// step, so the 20 marks wait for Mo.
	tc.send(t, "status")
	tc.wait(t, "XP 41/60 — 5 marks", 10*time.Second)
	tc.send(t, "get lost label")
	tc.wait(t, "You pick up a lost label.", 10*time.Second)
	tc.wait(t, "You advance Find the Lost Label to step 4.", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 41/60 — 5 marks", 10*time.Second)

	// leak → Forum Square: `talk mo` draws Mo's reply and completes
	// the commission on the talk step (+20 lands here), then the
	// walk home: Forum Square → join → Trunk → gate → exchange; the
	// lost label sells for 8 and the catalog line carries both wares.
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.wait(t, "\r\n\r\nForum Square", 10*time.Second)
	tc.send(t, "talk mo")
	tc.wait(t, `Mo, the moderator says, "Nice is the house rule here. Threads behave, people behave, everybody goes home happy."`, 10*time.Second)
	tc.wait(t, "You complete Find the Lost Label. (+20 marks)", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 41/60 — 25 marks", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Crossroads", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Town Gate", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Exchange", 10*time.Second)
	tc.wait(t, `On the looking glass: "acceptance run" — slice-runner.`, 10*time.Second)
	tc.send(t, "sell lost label")
	tc.wait(t, "You sell a lost label for 8 marks.", 10*time.Second)
	tc.send(t, "list")
	tc.wait(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	tc.wait(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 41/60", 10*time.Second)
	tc.wait(t, "— 33 marks", 10*time.Second) // 5 + lost label 8 + reward 20
}

// sliceArea5WS is the WebSocket twin of sliceArea5Text.
func sliceArea5WS(t *testing.T, wc *sliceWS) {
	wc.walkToRoutingTable(t)

	// D5 accept twin: live arrival, keyword say, reply + accept in
	// one tick's emission order; the say precedes any attack.
	wc.waitLine(t, "Tracy, the route runner arrives.", 30*time.Second)
	wc.sendInput(t, "say commission")
	wc.waitLine(t, `You say, "commission"`, 10*time.Second)
	wc.waitLine(t, `Tracy, the route runner says, "Lost label, last seen near The Lost Posts. There's a glitch gremlin in Comment Alley that keeps peeling them off. Bring one back and I'll make it worth your while."`, 10*time.Second)
	wc.waitLine(t, "You accept the commission: Find the Lost Label.", 10*time.Second)

	// The goto step, text twin: You-go → advance → §5.5 block.
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Next Corner", 10*time.Second)
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "You advance Find the Lost Label to step 2.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Lost Posts", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Next Corner", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nForum Square", 10*time.Second)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("stray ping survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToRoutingTable(t)
		}
		wc.waitLine(t, "a pop-up pest arrives.", 30*time.Second)
		wc.sendInput(t, "attack a pop-up pest")
		wc.waitLine(t, "You start clearing a pop-up pest.", 10*time.Second)
		if wc.waitAnyLine(t, 60*time.Second, "You close the pop-up pest.", "You've been knocked offline for a moment.") == "You close the pop-up pest." {
			break
		}
		wc.waitLine(t, "You're back online at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 5 XP. (total 25)", 10*time.Second)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("flapper survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToRoutingTable(t)
		}
		wc.sendInput(t, "go west")
		wc.waitLine(t, "You go west.", 10*time.Second)
		wc.waitLine(t, "a glitch gremlin starts a scuffle with you.", 10*time.Second)
		wc.waitLine(t, "\n\nComment Alley", 10*time.Second)
		wc.sendInput(t, "attack a glitch gremlin")
		if wc.waitAnyLine(t, 75*time.Second, "You smooth out the glitch gremlin.", "You've been knocked offline for a moment.") == "You smooth out the glitch gremlin." {
			break
		}
		wc.waitLine(t, "You're back online at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 16 XP. (total 41)", 10*time.Second)
	wc.waitLine(t, "You reach level 3.", 10*time.Second)
	wc.waitLine(t, "a glitch gremlin drops a lost label.", 10*time.Second)
	// The kill step's advance rides the killing-blow round after
	// the drop (§4.14.1–2 emission order), never on a lost retry.
	wc.waitLine(t, "You advance Find the Lost Label to step 3.", 10*time.Second)

	// marks before/after the reward (text twin): the get advances to
	// M5 row 6's talk step (5 → 5), Mo's talk completes it (+20 →
	// 25), 33 once the lost label sells.
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 41/60 — 5 marks", 10*time.Second)
	wc.sendInput(t, "get lost label")
	wc.waitLine(t, "You pick up a lost label.", 10*time.Second)
	wc.waitLine(t, "You advance Find the Lost Label to step 4.", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 41/60 — 5 marks", 10*time.Second)

	// leak → Forum Square: talk to Mo completes the commission.
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.waitLine(t, "\n\nForum Square", 10*time.Second)
	wc.sendInput(t, "talk mo")
	wc.waitLine(t, `Mo, the moderator says, "Nice is the house rule here. Threads behave, people behave, everybody goes home happy."`, 10*time.Second)
	wc.waitLine(t, "You complete Find the Lost Label. (+20 marks)", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 41/60 — 25 marks", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Crossroads", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Town Gate", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Exchange", 10*time.Second)
	wc.waitLine(t, `On the looking glass: "ws acceptance run" — ws-runner.`, 10*time.Second)
	wc.sendInput(t, "sell lost label")
	wc.waitLine(t, "You sell a lost label for 8 marks.", 10*time.Second)
	wc.sendInput(t, "list")
	wc.waitLine(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	wc.waitLine(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 41/60", 10*time.Second)
	wc.waitLine(t, "— 33 marks", 10*time.Second) // 5 + lost label 8 + reward 20
}

// --- area 6 (§1.9): the colo ------------------------------------------------

// walkToRack walks exchange → gate → Trunk → Local Loop → Cut →
// Patch Panel → Cage Row → Cold Aisle → Rack, pinning each §5.5
// arrival block. On the first pass (confirmPatrol) it pins the cage
// hand's patrol and runs the D5 accept (§9.2): a fresh northbound
// arrival pins the hand's full 10 s Cage Row dwell for the keyword
// say — say → reply → accept in one tick, before the walk's
// cold-aisle arrival so the goto step registers on entry — then the
// schedule's cage-row → cold-aisle leg (guaranteed within one 20 s
// cycle whether the hand starts in either room), the goto advance
// ahead of the Cold Aisle block, and the hand pinned present in that
// block (the arrival lands well inside its dwell). The Back Stall arrival
// ends with the crawler's ambush waits
// (§4.15.1): You-go → combat.started → block, events pushing ahead
// of the §5.5 block. Retry walks (confirmPatrol false) skip the
// patrol pins; the ambush pins run every time.
func (tc *sliceText) walkToRack(t *testing.T, confirmPatrol bool) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\r\n\r\nThe Town Gate"},
		{"north", "\r\n\r\nThe Crossroads"},
		{"east", "\r\n\r\nLoop Street"},
		{"east", "\r\n\r\nThe Roadworks"},
		{"east", "\r\n\r\nMarket Gate"},
		{"east", "\r\n\r\nThe Meme Market"},
	} {
		tc.send(t, "go "+step.dir)
		tc.wait(t, "You go "+step.dir+".", 10*time.Second)
		tc.wait(t, step.block, 10*time.Second)
	}
	if confirmPatrol {
		// D5 accept: a fresh arrival pins the dwell — the hand
		// cannot step for 10 s, so the say's reply and accept
		// land safely before the next patrol step.
		tc.wait(t, "Casey, the stall keeper arrives.", 30*time.Second)
		tc.send(t, "say commission")
		tc.wait(t, `You say, "commission"`, 10*time.Second)
		tc.wait(t, `Casey, the stall keeper says, "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."`, 10*time.Second)
		tc.wait(t, "You accept the commission: Clear the Back Stall.", 10*time.Second)
		tc.wait(t, "Casey, the stall keeper leaves north.", 30*time.Second)
	}
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	if confirmPatrol {
		// The goto step advances in the go's own event batch,
		// after the You-go line and ahead of the §5.5 block
		// (079's emission order).
		tc.wait(t, "You advance Clear the Back Stall to step 2.", 10*time.Second)
	}
	tc.wait(t, "\r\n\r\nThe Quiet Aisle", 10*time.Second)
	if confirmPatrol {
		tc.wait(t, "Also here: Casey, the stall keeper.", 10*time.Second)
	}
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "a lag slug starts a scuffle with you.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Back Stall", 10*time.Second)
}

// walkToRack is the WS twin (blocks join with "\n").
func (wc *sliceWS) walkToRack(t *testing.T, confirmPatrol bool) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\n\nThe Town Gate"},
		{"north", "\n\nThe Crossroads"},
		{"east", "\n\nLoop Street"},
		{"east", "\n\nThe Roadworks"},
		{"east", "\n\nMarket Gate"},
		{"east", "\n\nThe Meme Market"},
	} {
		wc.sendInput(t, "go "+step.dir)
		wc.waitLine(t, "You go "+step.dir+".", 10*time.Second)
		wc.waitLine(t, step.block, 10*time.Second)
	}
	if confirmPatrol {
		// D5 accept twin: fresh arrival pins the dwell; say →
		// reply → accept in one tick, before the cold-aisle
		// arrival so the goto step registers on entry.
		wc.waitLine(t, "Casey, the stall keeper arrives.", 30*time.Second)
		wc.sendInput(t, "say commission")
		wc.waitLine(t, `You say, "commission"`, 10*time.Second)
		wc.waitLine(t, `Casey, the stall keeper says, "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."`, 10*time.Second)
		wc.waitLine(t, "You accept the commission: Clear the Back Stall.", 10*time.Second)
		wc.waitLine(t, "Casey, the stall keeper leaves north.", 30*time.Second)
	}
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	if confirmPatrol {
		// The goto step advances ahead of the §5.5 block (079's
		// emission order).
		wc.waitLine(t, "You advance Clear the Back Stall to step 2.", 10*time.Second)
	}
	wc.waitLine(t, "\n\nThe Quiet Aisle", 10*time.Second)
	if confirmPatrol {
		wc.waitLine(t, "Also here: Casey, the stall keeper.", 10*time.Second)
	}
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "a lag slug starts a scuffle with you.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Back Stall", 10*time.Second)
}

// sliceArea6Text is the text leg through area 6 (§1.9): the colo
// east of the Cut, the clear-the-rack commission (D5): accepted off
// the cage hand's dialogue keyword at the Cage Row dwell, its
// goto/kill/acquire steps walked on the colo legs to the appended
// talk step, then completed by `talk casey` at the market with the
// 20-mark reward (§9.2, M6 row 6) — then the cage hand's
// patrol, the rack's ambush and the meme pin home to the broker.
//
// The crawler out-damages whatever HP the walk arrives with (no regen
// between fights), so — like the flapper — a lost engagement costs
// only the 60 s respawn: full HP on return, the crawler keeps every
// point of damage, and the bounded loop converges. 59 XP stops one
// short of level 4, so no level-up fires here. The quest's kill step
// rides this walk's one crawler kill — never a second one.
func sliceArea6Text(t *testing.T, tc *sliceText) {
	tc.walkToRack(t, true)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("crawler survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToRack(t, false)
		}
		tc.send(t, "attack a lag slug")
		if tc.waitAny(t, 75*time.Second, "You speed up the lag slug, and it zooms off.", "You've been knocked offline for a moment.") == "You speed up the lag slug, and it zooms off." {
			break
		}
		tc.wait(t, "You're back online at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 18 XP. (total 59)", 10*time.Second)
	tc.wait(t, "a lag slug drops a meme pin.", 10*time.Second)
	// The kill step's advance rides the killing-blow round after
	// the drop (§4.14.1–2 emission order), never on a lost retry.
	tc.wait(t, "You advance Clear the Back Stall to step 3.", 10*time.Second)

	// marks before/after the reward: nothing has paid out since
	// the lost label sale (33); the get mutates the pack, the acquire
	// step fires live and — M6 row 6 — advances to the appended talk
	// step instead of completing; the 20 now wait for Casey.
	tc.send(t, "status")
	tc.wait(t, "XP 59/60 — 33 marks", 10*time.Second)
	tc.send(t, "get meme pin")
	tc.wait(t, "You pick up a meme pin.", 10*time.Second)
	tc.wait(t, "You advance Clear the Back Stall to step 4.", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 59/60 — 33 marks", 10*time.Second)

	// rack → Quiet Aisle → Meme Market; Casey's presence (either in
	// the arrival block or on her patrol arrival within one 20 s
	// cycle) pins the talk step — `talk casey` draws her reply and
	// completes the commission (+20 lands here).
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Quiet Aisle", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Meme Market", 10*time.Second)
	tc.waitAny(t, 30*time.Second, "Also here: Casey, the stall keeper", "Casey, the stall keeper arrives.")
	tc.send(t, "talk casey")
	tc.wait(t, `Casey, the stall keeper says, "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."`, 10*time.Second)
	tc.wait(t, "You complete Clear the Back Stall. (+20 marks)", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 59/60 — 53 marks", 10*time.Second)

	// Meme Market → Patch Panel → Cut → Local Loop → Trunk → gate →
	// exchange; the meme pin sells for 10.
	for _, step := range []struct{ dir, block string }{
		{"west", "\r\n\r\nMarket Gate"},
		{"west", "\r\n\r\nThe Roadworks"},
		{"west", "\r\n\r\nLoop Street"},
		{"west", "\r\n\r\nThe Crossroads"},
		{"south", "\r\n\r\nThe Town Gate"},
		{"south", "\r\n\r\nThe Exchange"},
	} {
		tc.send(t, "go "+step.dir)
		tc.wait(t, "You go "+step.dir+".", 10*time.Second)
		tc.wait(t, step.block, 10*time.Second)
	}
	tc.wait(t, `On the looking glass: "acceptance run" — slice-runner.`, 10*time.Second)
	tc.send(t, "sell meme pin")
	tc.wait(t, "You sell a meme pin for 10 marks.", 10*time.Second)
	tc.send(t, "list")
	tc.wait(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	tc.wait(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 59/60", 10*time.Second)
	tc.wait(t, "— 63 marks", 10*time.Second) // 5 + 8 + 10 + both 20s
}

// sliceArea6WS is the WebSocket twin of sliceArea6Text.
func sliceArea6WS(t *testing.T, wc *sliceWS) {
	wc.walkToRack(t, true)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("crawler survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToRack(t, false)
		}
		wc.sendInput(t, "attack a lag slug")
		if wc.waitAnyLine(t, 75*time.Second, "You speed up the lag slug, and it zooms off.", "You've been knocked offline for a moment.") == "You speed up the lag slug, and it zooms off." {
			break
		}
		wc.waitLine(t, "You're back online at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 18 XP. (total 59)", 10*time.Second)
	wc.waitLine(t, "a lag slug drops a meme pin.", 10*time.Second)
	// The kill step's advance rides the killing-blow round after
	// the drop (§4.14.1–2 emission order), never on a lost retry.
	wc.waitLine(t, "You advance Clear the Back Stall to step 3.", 10*time.Second)

	// marks before/after the reward (text twin): 33 stays through the
	// acquire (M6 row 6 advances to the talk step), 53 once Casey
	// completes it, 63 once the meme pin sells.
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 59/60 — 33 marks", 10*time.Second)
	wc.sendInput(t, "get meme pin")
	wc.waitLine(t, "You pick up a meme pin.", 10*time.Second)
	wc.waitLine(t, "You advance Clear the Back Stall to step 4.", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 59/60 — 33 marks", 10*time.Second)

	// rack → Quiet Aisle → Meme Market, Casey pinned present, the
	// talk step completed (text twin of the block above).
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Quiet Aisle", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Meme Market", 10*time.Second)
	wc.waitAnyLine(t, 30*time.Second, "Also here: Casey, the stall keeper", "Casey, the stall keeper arrives.")
	wc.sendInput(t, "talk casey")
	wc.waitLine(t, `Casey, the stall keeper says, "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."`, 10*time.Second)
	wc.waitLine(t, "You complete Clear the Back Stall. (+20 marks)", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 59/60 — 53 marks", 10*time.Second)

	for _, step := range []struct{ dir, block string }{
		{"west", "\n\nMarket Gate"},
		{"west", "\n\nThe Roadworks"},
		{"west", "\n\nLoop Street"},
		{"west", "\n\nThe Crossroads"},
		{"south", "\n\nThe Town Gate"},
		{"south", "\n\nThe Exchange"},
	} {
		wc.sendInput(t, "go "+step.dir)
		wc.waitLine(t, "You go "+step.dir+".", 10*time.Second)
		wc.waitLine(t, step.block, 10*time.Second)
	}
	wc.waitLine(t, `On the looking glass: "ws acceptance run" — ws-runner.`, 10*time.Second)
	wc.sendInput(t, "sell meme pin")
	wc.waitLine(t, "You sell a meme pin for 10 marks.", 10*time.Second)
	wc.sendInput(t, "list")
	wc.waitLine(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	wc.waitLine(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 59/60", 10*time.Second)
	wc.waitLine(t, "— 63 marks", 10*time.Second) // 5 + 8 + 10 + both 20s
}

// --- slice walk helpers ------------------------------------------------------

// walkToStub walks exchange → gate → Trunk → Stub with the script's
// original first-visit pins: each arrival delivers the §5.5 block
// behind the arrival line ("You go <dir>.", one blank, the block),
// `look` re-renders it, and the Stub block carries the spam blob. Used to
// open the run's first fight and to re-walk after a respawn — the
// spam blob is always home, so every pin holds on every visit.
func (tc *sliceText) walkToStub(t *testing.T) {
	t.Helper()
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Town Gate", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Town Gate", 10*time.Second)
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Crossroads", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Crossroads", 10*time.Second)
	tc.send(t, "go west")
	tc.wait(t, "You go west.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Cul-de-sac", 10*time.Second)
	tc.wait(t, "Also here: a spam blob.", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Cul-de-sac", 10*time.Second)
}

// walkToCut re-walks exchange → gate → Trunk → Local Loop → Cut after
// a respawn (the first visit walks in from the Stub inline — a
// different start point). Arrival pins mirror the first visit; the
// tapper is always home.
func (tc *sliceText) walkToCut(t *testing.T) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\r\n\r\nThe Town Gate"},
		{"north", "\r\n\r\nThe Crossroads"},
		{"east", "\r\n\r\nLoop Street"},
		{"east", "\r\n\r\nThe Roadworks"},
	} {
		tc.send(t, "go "+step.dir)
		tc.wait(t, "You go "+step.dir+".", 10*time.Second)
		tc.wait(t, step.block, 10*time.Second)
	}
	tc.wait(t, "Also here: a reply troll.", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Roadworks", 10*time.Second)
}

// walkToStub is the WS twin (blocks join with "\n").
func (wc *sliceWS) walkToStub(t *testing.T) {
	t.Helper()
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Town Gate", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Town Gate", 10*time.Second)
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Crossroads", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Crossroads", 10*time.Second)
	wc.sendInput(t, "go west")
	wc.waitLine(t, "You go west.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Cul-de-sac", 10*time.Second)
	wc.waitLine(t, "Also here: a spam blob.", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Cul-de-sac", 10*time.Second)
}

// walkToCut is the WS twin of walkToCut.
func (wc *sliceWS) walkToCut(t *testing.T) {
	t.Helper()
	for _, step := range []struct{ dir, block string }{
		{"north", "\n\nThe Town Gate"},
		{"north", "\n\nThe Crossroads"},
		{"east", "\n\nLoop Street"},
		{"east", "\n\nThe Roadworks"},
	} {
		wc.sendInput(t, "go "+step.dir)
		wc.waitLine(t, "You go "+step.dir+".", 10*time.Second)
		wc.waitLine(t, step.block, 10*time.Second)
	}
	wc.waitLine(t, "Also here: a reply troll.", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Roadworks", 10*time.Second)
}

// --- the two passes ----------------------------------------------------------

// sliceTextPass is the scripted text-socket run (§5): register,
// notice, safe-room refusal, both fights, the drop, the sale, the
// board.
func sliceTextPass(t *testing.T, sv *sliceServe) {
	tc := dialSliceText(t, sv.textAddr)
	defer tc.close()

	// §5.3 registration: banner → name → new account → confirm →
	// character name (empty line accepts the account default).
	tc.wait(t, "Peermoor — the lattice is open.", 10*time.Second)
	tc.wait(t, "name: ", 10*time.Second)
	tc.send(t, "slice-runner")
	tc.wait(t, "new account — password: ", 10*time.Second)
	tc.send(t, "slice-pass-8")
	tc.wait(t, "confirm: ", 10*time.Second)
	tc.send(t, "slice-pass-8")
	tc.wait(t, "new character — name [", 10*time.Second)
	tc.send(t, "")
	tc.wait(t, "The Exchange", 10*time.Second)
	tc.wait(t, "Also here: the broker.", 10*time.Second)

	// look on an empty board shows no glass line (§4.14.4).
	tc.send(t, "look")
	tc.wait(t, "Also here: the broker.", 10*time.Second)
	if got := tc.snapshot(); strings.Contains(got, "On the looking glass") {
		t.Errorf("looking-glass line on an empty board: %q", got)
	}

	// §3.2: the safe Exchange refuses the attack — the one intended
	// refusal of this run.
	tc.send(t, "attack the")
	tc.wait(t, "You can't start a fight here.", 10*time.Second)

	tc.send(t, "notice acceptance run")
	tc.wait(t, "You post a notice: acceptance run", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, `On the looking glass: "acceptance run" — slice-runner.`, 10*time.Second)

	// exchange → gate → backbone → spur — walkToStub carries the
	// §5.5 block + look pins (and serves the respawn re-walk).
	tc.walkToStub(t)

	// The spam blob (10 HP): bounded death-retry (041 flapper pattern) —
	// a rare seed streak can kill the player here (045's observed
	// flake); a death costs only the 60 s respawn and the spam blob keeps
	// its damage. XP/status pins are stable across retries: the kill
	// always lands at total 6.
	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("spam blob survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToStub(t)
		}
		tc.send(t, "attack a spam blob")
		tc.wait(t, "You start clearing a spam blob.", 10*time.Second)
		if tc.waitAny(t, 30*time.Second, "You filter out the spam blob.", "You've been knocked offline for a moment.") == "You filter out the spam blob." {
			break
		}
		tc.wait(t, "You're back online at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 6 XP. (total 6)", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 6/20", 10*time.Second)

	// spur → backbone → loop → cut, the reply troll (16 HP): 14 XP,
	// the level-up, and the brass-token drop — the slice's only one.
	// Same bounded death-retry as the spam blob; a retry re-walks from
	// the Exchange (walkToCut).
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Roadworks", 10*time.Second)
	tc.wait(t, "Also here: a reply troll.", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Roadworks", 10*time.Second)
	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("reply troll survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToCut(t)
		}
		tc.send(t, "attack a reply troll")
		tc.wait(t, "You start clearing a reply troll.", 10*time.Second)
		if tc.waitAny(t, 30*time.Second, "You mute the reply troll.", "You've been knocked offline for a moment.") == "You mute the reply troll." {
			break
		}
		tc.wait(t, "You're back online at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 14 XP. (total 20)", 10*time.Second)
	tc.wait(t, "You reach level 2.", 10*time.Second)
	tc.wait(t, "a reply troll drops a brass tag.", 10*time.Second)

	// The §3.3 example picks the drop up (C2, owner-notes T02: the
	// fuller "get brass token" phrase resolves too now).
	tc.send(t, "get brass")
	tc.wait(t, "You pick up a brass tag.", 10*time.Second)

	// cut → loop → backbone → gate → exchange (the entry block
	// carries the glass again, §4.14.4).
	tc.send(t, "go west")
	tc.wait(t, "You go west.", 10*time.Second)
	tc.send(t, "go west")
	tc.wait(t, "You go west.", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Exchange", 10*time.Second)
	tc.wait(t, `On the looking glass: "acceptance run" — slice-runner.`, 10*time.Second)

	// The broker buys the tag for 5 marks; the list line is the
	// re-pinned template over the post-036 item name — the catalog
	// now also carries area 5's lost label (value 8). Status shows the
	// levelled character.
	tc.send(t, "sell brass")
	tc.wait(t, "You sell a brass tag for 5 marks.", 10*time.Second)
	tc.send(t, "list")
	tc.wait(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	tc.wait(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 20/40", 10*time.Second)

	sliceArea5Text(t, tc)
	sliceArea6Text(t, tc)

	assertSliceRefusals(t, tc.snapshot())
}

// sliceWSPass is the same pass over one browser WebSocket (§6.2):
// login envelope, input lines, frames in return.
func sliceWSPass(t *testing.T, sv *sliceServe) {
	wc := dialSliceWS(t, sv.httpAddr)
	defer wc.close()

	// §6.2 login: a new account is created on first use — the
	// envelope carries no confirm step.
	wc.send(t, map[string]any{"kind": "login", "name": "ws-runner", "password": "slice-pass-8"})

	// §6.2 login sequence: welcome, lines (room block), state, map
	// (the HUD known-room frame), then the session's own connected
	// event (§4.14.3).
	w := wc.next(t, 10*time.Second)
	if w["kind"] != "welcome" {
		t.Fatalf("first frame = %v, want welcome", w)
	}
	ln := wc.next(t, 10*time.Second)
	if ln["kind"] != "lines" {
		t.Fatalf("second frame = %v, want lines", ln)
	}
	ls, _ := ln["lines"].([]any)
	if len(ls) == 0 || ls[0] != "The Exchange" {
		t.Errorf("login lines = %v, want The Exchange first", ls)
	}
	stF := wc.next(t, 10*time.Second)
	if stF["kind"] != "state" || stF["room"] != "exchange" {
		t.Errorf("third frame = %v, want state in exchange", stF)
	}
	mpF := wc.next(t, 10*time.Second)
	if mpF["kind"] != "map" {
		t.Fatalf("fourth frame = %v, want map after state", mpF)
	}
	ev := wc.next(t, 10*time.Second)
	if ev["kind"] != "event" {
		t.Fatalf("fifth frame = %v, want the connected event", ev)
	}
	inner, _ := ev["event"].(map[string]any)
	if inner["type"] != "session.connected" {
		t.Errorf("fifth frame event = %v, want session.connected", inner)
	}

	// Consume the login block, then look on an empty board.
	wc.waitLine(t, "Also here: the broker.", 10*time.Second)
	if joined := strings.Join(wc.out, "\n"); strings.Contains(joined, "On the looking glass") {
		t.Errorf("looking-glass line on an empty board: %q", joined)
	}
	wc.sendInput(t, "look")
	wc.waitLine(t, "Also here: the broker.", 10*time.Second)
	if joined := strings.Join(wc.out, "\n"); strings.Contains(joined, "On the looking glass") {
		t.Errorf("looking-glass line after look on an empty board: %q", joined)
	}

	// The one intended refusal, then the notice and its read-back.
	wc.sendInput(t, "attack the")
	wc.waitLine(t, "You can't start a fight here.", 10*time.Second)
	wc.sendInput(t, "notice ws acceptance run")
	wc.waitLine(t, "You post a notice: ws acceptance run", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, `On the looking glass: "ws acceptance run" — ws-runner.`, 10*time.Second)

	// exchange → gate → backbone → spur — walkToStub carries the
	// §5.5 block + look pins (and serves the respawn re-walk).
	wc.walkToStub(t)

	// Bounded death-retry (041 flapper pattern): a rare seed streak
	// can kill the player here; a death costs only the 60 s respawn
	// and the spam blob keeps its damage. XP pins are retry-stable.
	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("spam blob survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToStub(t)
		}
		wc.sendInput(t, "attack a spam blob")
		wc.waitLine(t, "You start clearing a spam blob.", 10*time.Second)
		if wc.waitAnyLine(t, 30*time.Second, "You filter out the spam blob.", "You've been knocked offline for a moment.") == "You filter out the spam blob." {
			break
		}
		wc.waitLine(t, "You're back online at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 6 XP. (total 6)", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 6/20", 10*time.Second)

	// spur → backbone → loop → cut — same bounded death-retry; a
	// retry re-walks from the Exchange (walkToCut).
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Roadworks", 10*time.Second)
	wc.waitLine(t, "Also here: a reply troll.", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Roadworks", 10*time.Second)
	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("reply troll survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToCut(t)
		}
		wc.sendInput(t, "attack a reply troll")
		wc.waitLine(t, "You start clearing a reply troll.", 10*time.Second)
		if wc.waitAnyLine(t, 30*time.Second, "You mute the reply troll.", "You've been knocked offline for a moment.") == "You mute the reply troll." {
			break
		}
		wc.waitLine(t, "You're back online at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 14 XP. (total 20)", 10*time.Second)
	wc.waitLine(t, "You reach level 2.", 10*time.Second)
	wc.waitLine(t, "a reply troll drops a brass tag.", 10*time.Second)
	wc.sendInput(t, "get brass")
	wc.waitLine(t, "You pick up a brass tag.", 10*time.Second)

	// Back to the broker; the exchange entry carries the glass.
	wc.sendInput(t, "go west")
	wc.waitLine(t, "You go west.", 10*time.Second)
	wc.sendInput(t, "go west")
	wc.waitLine(t, "You go west.", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Exchange", 10*time.Second)
	wc.waitLine(t, `On the looking glass: "ws acceptance run" — ws-runner.`, 10*time.Second)
	wc.sendInput(t, "sell brass")
	wc.waitLine(t, "You sell a brass tag for 5 marks.", 10*time.Second)
	wc.sendInput(t, "list")
	wc.waitLine(t, "The broker buys: a brass tag (5 marks), a lost label (8 marks), a meme pin (10 marks), a cookie (5 marks).", 10*time.Second)
	wc.waitLine(t, "The broker sells: a brass tag (5 marks), a lost label (16 marks), a meme pin (20 marks), a cookie (10 marks).", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 20/40", 10*time.Second)

	sliceArea5WS(t, wc)
	sliceArea6WS(t, wc)

	for _, r := range wc.refusals {
		if !sliceAllowedRefusals[r] {
			t.Errorf("unexpected refusal %q", r)
		}
	}
	assertSliceRefusals(t, strings.Join(wc.out, "\n"))
}

// TestSliceAcceptanceRun is the §8 Phase 4 gate: each transport gets
// its own fresh world (both charts must be alive to fight), runs the
// full pass, shuts down on SIGTERM, and leaves a consistent
// state.json.
func TestSliceAcceptanceRun(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		sv := startSliceServe(t)
		sliceTextPass(t, sv)
		time.Sleep(250 * time.Millisecond) // let the disconnect settle
		sv.shutdown(t)
		assertSliceState(t, sv.dataDir, "slice-runner", "acceptance run")
	})
	t.Run("websocket", func(t *testing.T) {
		sv := startSliceServe(t)
		sliceWSPass(t, sv)
		time.Sleep(250 * time.Millisecond)
		sv.shutdown(t)
		assertSliceState(t, sv.dataDir, "ws-runner", "ws acceptance run")
	})
}
