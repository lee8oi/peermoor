package main

// §8 Phase 4 — the slice acceptance run (task 034), extended to area
// 5 (task 041): one scripted pass over a fresh server on each
// transport — register, walk the slice (exchange → gate → backbone →
// spur → loop → cut), fight both charts, gain XP, sell the brass tag
// at the broker, read the looking glass — then the routing table north
// of the Trunk: the traceroute's patrol arrival, the leak's flapper
// ambush (§4.15.1), the prefix drop and its sale — then SIGTERM and
// check state.json is consistent. A refusal fails the run unless the
// design intends it (the safe-room attack refusal).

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
	"github.com/lee8oi/peermoor/ws"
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
			"127.0.0.1:0", "127.0.0.1:0", sv.out, io.Discard, sv.stop)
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
// the script's residue: the killer home with XP 41 / level 3 / 13
// marks (the slice's 20 plus area 5's traceroute 5 + flapper 16 —
// the XP pins every kill; the run now outlives the charts' 60 s
// respawn, so the bogon and line-tapper are back home by shutdown and
// only the flapper, fallen seconds ago, is checked dead), both drops
// gone, one notice, and the 033 journal beside the file.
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
	if killer.XP != 41 {
		t.Errorf("XP = %d, want 41 (6 + 14 from the slice, +5 traceroute, +16 flapper)", killer.XP)
	}
	if killer.Level != 3 {
		t.Errorf("level = %d, want 3 (41 XP crosses §1.7's level-3 threshold)", killer.Level)
	}
	if killer.MaxHP != 40 {
		t.Errorf("MaxHP = %d, want 40 (30 + the three level-ups' +5)", killer.MaxHP)
	}
	if killer.HP <= 0 || killer.HP > killer.MaxHP {
		t.Errorf("HP = %d/%d, want a live character inside its max", killer.HP, killer.MaxHP)
	}
	if killer.Marks != 13 {
		t.Errorf("marks = %d, want 13 (brass tag 5 + prefix 8)", killer.Marks)
	}
	if killer.Dead || killer.Guest {
		t.Errorf("dead=%v guest=%v, want a live player", killer.Dead, killer.Guest)
	}

	if acc := st.Accounts[charName]; acc == nil || acc.Character != killer.ID {
		t.Errorf("account %q binding = %+v, want character %q", charName, acc, killer.ID)
	}
	if len(st.Items) != 0 {
		t.Errorf("items = %+v, want none (both drops were sold, not left dangling)", st.Items)
	}
	if len(st.Notices) != 1 || st.Notices[0].Text != noticeText || st.Notices[0].Author != killer.ID {
		t.Errorf("notices = %+v, want one %q authored by %s", st.Notices, noticeText, killer.ID)
	}

	// The slice's charts respawn home 60 s after they fall and this
	// run outlives that window — XP 41 (above) is their kill proof.
	// The flapper fell seconds before shutdown: its body is still in
	// the leak.
	if flapper := findSliceChar(st, "a flapper"); flapper == nil || !flapper.Dead || flapper.Room != "leak" {
		t.Errorf("flapper = %+v, want dead in leak", flapper)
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

func (wc *sliceWS) sendInput(t *testing.T, line string) {
	t.Helper()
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
	case "welcome", "state":
		// recorded implicitly; nothing to surface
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
		{"north", "\r\n\r\nThe Gate"},
		{"north", "\r\n\r\nThe Trunk"},
		{"north", "\r\n\r\nThe Routing Table"},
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
		{"north", "\n\nThe Gate"},
		{"north", "\n\nThe Trunk"},
		{"north", "\n\nThe Routing Table"},
	} {
		wc.sendInput(t, "go "+step.dir)
		wc.waitLine(t, "You go "+step.dir+".", 10*time.Second)
		wc.waitLine(t, step.block, 10*time.Second)
	}
}

// sliceArea5Text is the text leg through area 5 (owner decision
// 2026-12-26): the join north of the Trunk, the traceroute's patrol,
// the leak's ambush, the prefix home to the broker.
//
// Two races are scripted around, not through:
//
//   - the traceroute patrols every 100 ticks and does not skip an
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

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("traceroute survived %d engagements", attempt)
		}
		if attempt > 0 {
			tc.walkToRoutingTable(t)
		}
		tc.wait(t, "a traceroute arrives.", 30*time.Second)
		tc.send(t, "attack a traceroute")
		tc.wait(t, "You attack a traceroute.", 10*time.Second)
		if tc.waitAny(t, 60*time.Second, "a traceroute is dead.", "You are dead.") == "a traceroute is dead." {
			break
		}
		tc.wait(t, "You return to the lattice at The Exchange.", 90*time.Second)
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
		tc.wait(t, "a flapper attacks you.", 10*time.Second)
		tc.wait(t, "\r\n\r\nThe Leak", 10*time.Second)
		tc.send(t, "attack a flapper")
		if tc.waitAny(t, 75*time.Second, "a flapper is dead.", "You are dead.") == "a flapper is dead." {
			break
		}
		tc.wait(t, "You return to the lattice at The Exchange.", 90*time.Second)
	}
	tc.wait(t, "You gain 16 XP. (total 41)", 10*time.Second)
	tc.wait(t, "You reach level 3.", 10*time.Second)
	tc.wait(t, "You drop a prefix.", 10*time.Second)
	tc.send(t, "get prefix")
	tc.wait(t, "You pick up a prefix.", 10*time.Second)

	// leak → join → Trunk → gate → exchange; the prefix sells for 8
	// and the catalog line carries both wares.
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Routing Table", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Trunk", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Gate", 10*time.Second)
	tc.send(t, "go south")
	tc.wait(t, "You go south.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Exchange", 10*time.Second)
	tc.wait(t, `On the looking glass: "acceptance run" — slice-runner.`, 10*time.Second)
	tc.send(t, "sell prefix")
	tc.wait(t, "You sell a prefix for 8 marks.", 10*time.Second)
	tc.send(t, "list")
	tc.wait(t, "The broker buys: a brass tag (5 marks), a prefix (8 marks).", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 41/60", 10*time.Second)
}

// sliceArea5WS is the WebSocket twin of sliceArea5Text.
func sliceArea5WS(t *testing.T, wc *sliceWS) {
	wc.walkToRoutingTable(t)

	for attempt := 0; ; attempt++ {
		if attempt >= 4 {
			t.Fatalf("traceroute survived %d engagements", attempt)
		}
		if attempt > 0 {
			wc.walkToRoutingTable(t)
		}
		wc.waitLine(t, "a traceroute arrives.", 30*time.Second)
		wc.sendInput(t, "attack a traceroute")
		wc.waitLine(t, "You attack a traceroute.", 10*time.Second)
		if wc.waitAnyLine(t, 60*time.Second, "a traceroute is dead.", "You are dead.") == "a traceroute is dead." {
			break
		}
		wc.waitLine(t, "You return to the lattice at The Exchange.", 90*time.Second)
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
		wc.waitLine(t, "a flapper attacks you.", 10*time.Second)
		wc.waitLine(t, "\n\nThe Leak", 10*time.Second)
		wc.sendInput(t, "attack a flapper")
		if wc.waitAnyLine(t, 75*time.Second, "a flapper is dead.", "You are dead.") == "a flapper is dead." {
			break
		}
		wc.waitLine(t, "You return to the lattice at The Exchange.", 90*time.Second)
	}
	wc.waitLine(t, "You gain 16 XP. (total 41)", 10*time.Second)
	wc.waitLine(t, "You reach level 3.", 10*time.Second)
	wc.waitLine(t, "You drop a prefix.", 10*time.Second)
	wc.sendInput(t, "get prefix")
	wc.waitLine(t, "You pick up a prefix.", 10*time.Second)

	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Routing Table", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Trunk", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Gate", 10*time.Second)
	wc.sendInput(t, "go south")
	wc.waitLine(t, "You go south.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Exchange", 10*time.Second)
	wc.waitLine(t, `On the looking glass: "ws acceptance run" — ws-runner.`, 10*time.Second)
	wc.sendInput(t, "sell prefix")
	wc.waitLine(t, "You sell a prefix for 8 marks.", 10*time.Second)
	wc.sendInput(t, "list")
	wc.waitLine(t, "The broker buys: a brass tag (5 marks), a prefix (8 marks).", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 41/60", 10*time.Second)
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

	// exchange → gate → backbone → spur. Each arrival now delivers
	// the §5.5 block behind the arrival line: "You go <dir>.", one
	// blank (§5.4), the block — `look` then re-renders it.
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Gate", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Gate", 10*time.Second)
	tc.send(t, "go north")
	tc.wait(t, "You go north.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Trunk", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Trunk", 10*time.Second)
	tc.send(t, "go west")
	tc.wait(t, "You go west.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Stub", 10*time.Second)
	tc.wait(t, "Also here: a bogon.", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Stub", 10*time.Second)

	// The bogon (10 HP): rounds until it dies, then the 6 XP.
	tc.send(t, "attack a bogon")
	tc.wait(t, "You attack a bogon.", 10*time.Second)
	tc.wait(t, "a bogon is dead.", 30*time.Second)
	tc.wait(t, "You gain 6 XP. (total 6)", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 6/20", 10*time.Second)

	// spur → backbone → loop → cut, the line-tapper (16 HP): 14 XP,
	// the level-up, and the brass-token drop — the slice's only one.
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.send(t, "go east")
	tc.wait(t, "You go east.", 10*time.Second)
	tc.wait(t, "\r\n\r\nThe Cut", 10*time.Second)
	tc.wait(t, "Also here: a line-tapper.", 10*time.Second)
	tc.send(t, "look")
	tc.wait(t, "The Cut", 10*time.Second)
	tc.send(t, "attack a line-tapper")
	tc.wait(t, "You attack a line-tapper.", 10*time.Second)
	tc.wait(t, "a line-tapper is dead.", 30*time.Second)
	tc.wait(t, "You gain 14 XP. (total 20)", 10*time.Second)
	tc.wait(t, "You reach level 2.", 10*time.Second)
	tc.wait(t, "You drop a brass tag.", 10*time.Second)

	// The §3.3 example picks the drop up ("get brass token" would
	// not resolve — §4.13).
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
	// now also carries area 5's prefix (value 8). Status shows the
	// levelled character.
	tc.send(t, "sell brass")
	tc.wait(t, "You sell a brass tag for 5 marks.", 10*time.Second)
	tc.send(t, "list")
	tc.wait(t, "The broker buys: a brass tag (5 marks), a prefix (8 marks).", 10*time.Second)
	tc.send(t, "status")
	tc.wait(t, "XP 20/40", 10*time.Second)

	sliceArea5Text(t, tc)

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

	// §6.2 login sequence: welcome, lines (room block), state, then
	// the session's own connected event (§4.14.3).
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
	ev := wc.next(t, 10*time.Second)
	if ev["kind"] != "event" {
		t.Fatalf("fourth frame = %v, want the connected event", ev)
	}
	inner, _ := ev["event"].(map[string]any)
	if inner["type"] != "session.connected" {
		t.Errorf("fourth frame event = %v, want session.connected", inner)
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

	// exchange → gate → backbone → spur.
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Gate", 10*time.Second) // §5.5: blank + block
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Gate", 10*time.Second)
	wc.sendInput(t, "go north")
	wc.waitLine(t, "You go north.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Trunk", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Trunk", 10*time.Second)
	wc.sendInput(t, "go west")
	wc.waitLine(t, "You go west.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Stub", 10*time.Second)
	wc.waitLine(t, "Also here: a bogon.", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Stub", 10*time.Second)

	wc.sendInput(t, "attack a bogon")
	wc.waitLine(t, "You attack a bogon.", 10*time.Second)
	wc.waitLine(t, "a bogon is dead.", 30*time.Second)
	wc.waitLine(t, "You gain 6 XP. (total 6)", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 6/20", 10*time.Second)

	// spur → backbone → loop → cut.
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.sendInput(t, "go east")
	wc.waitLine(t, "You go east.", 10*time.Second)
	wc.waitLine(t, "\n\nThe Cut", 10*time.Second)
	wc.waitLine(t, "Also here: a line-tapper.", 10*time.Second)
	wc.sendInput(t, "look")
	wc.waitLine(t, "The Cut", 10*time.Second)
	wc.sendInput(t, "attack a line-tapper")
	wc.waitLine(t, "You attack a line-tapper.", 10*time.Second)
	wc.waitLine(t, "a line-tapper is dead.", 30*time.Second)
	wc.waitLine(t, "You gain 14 XP. (total 20)", 10*time.Second)
	wc.waitLine(t, "You reach level 2.", 10*time.Second)
	wc.waitLine(t, "You drop a brass tag.", 10*time.Second)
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
	wc.waitLine(t, "The broker buys: a brass tag (5 marks), a prefix (8 marks).", 10*time.Second)
	wc.sendInput(t, "status")
	wc.waitLine(t, "XP 20/40", 10*time.Second)

	sliceArea5WS(t, wc)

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
