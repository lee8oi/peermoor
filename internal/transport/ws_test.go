package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	ws "github.com/lee8oi/websockets"
)

// wsTestServer serves only /ws over the same Server the text tests
// use — one server, both transports (§4.8).
func wsTestServer(t *testing.T, st *stubStore, mutate func(*store.State)) (*Server, *httptest.Server) {
	t.Helper()
	s := newTestServer(t, st, mutate)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return s, ts
}

// aliceAt is the common fixture: alice's player character in room.
func aliceAt(room string) func(*store.State) {
	return func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", room)
	}
}

func dialWS(t *testing.T, ts *httptest.Server) *ws.Conn {
	t.Helper()
	u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, err := ws.ClientDial(u, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", u, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func sendFrame(t *testing.T, conn *ws.Conn, obj any) {
	t.Helper()
	data, err := json.Marshal(obj)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := conn.WriteMessage(ws.TextMessage, data); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func readFrame(t *testing.T, conn *ws.Conn) map[string]any {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("frame is not JSON object: %q (%v)", data, err)
	}
	return m
}

// loginWS walks the welcome → lines → state → map sequence (§6.2),
// then consumes the session's own session.connected event frame —
// §4.14.3 room audience includes the actor's self view, and the
// renderer's actor line is "—" (no lines frame follows it).
func loginWS(t *testing.T, conn *ws.Conn, name, password string) (welcome, lines, state map[string]any) {
	t.Helper()
	sendFrame(t, conn, map[string]any{"kind": "login", "name": name, "password": password})
	welcome = readFrame(t, conn)
	lines = readFrame(t, conn)
	state = readFrame(t, conn)
	mp := readFrame(t, conn)
	wantKind(t, mp, "map") // §6.2: the map frame follows state
	ev := readFrame(t, conn)
	wantKind(t, ev, "event")
	inner, _ := ev["event"].(map[string]any)
	if inner["type"] != "session.connected" {
		t.Errorf("5th frame = %v, want session.connected", inner["type"])
	}
	return welcome, lines, state
}

func wantKind(t *testing.T, m map[string]any, kind string) {
	t.Helper()
	if m["kind"] != kind {
		t.Fatalf("frame kind = %v, want %q (frame: %v)", m["kind"], kind, m)
	}
}

// mapRoomIDs pulls the id list out of a map frame, in payload order.
func mapRoomIDs(t *testing.T, m map[string]any) []string {
	t.Helper()
	wantKind(t, m, "map")
	rooms, ok := m["rooms"].([]any)
	if !ok {
		t.Fatalf("map frame has no rooms array: %v", m)
	}
	out := make([]string, 0, len(rooms))
	for _, r := range rooms {
		rm, _ := r.(map[string]any)
		id, _ := rm["id"].(string)
		out = append(out, id)
	}
	return out
}

func TestWSLoginOrderingAndState(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, func(state *store.State) {
		alice := addCharacter(state, "ch_alice", "alice", "gate")
		alice.HP = 25 // the state frame must read the character (F1/§4.4)
	})

	conn := dialWS(t, ts)
	welcome, lines, state := loginWS(t, conn, "alice", "secret")

	wantKind(t, welcome, "welcome")
	if welcome["name"] != "alice" {
		t.Errorf("welcome name = %v", welcome["name"])
	}
	if welcome["resumed"] != false {
		t.Errorf("welcome resumed = %v, want false", welcome["resumed"])
	}
	token, _ := welcome["token"].(string)
	if len(token) < 20 {
		t.Errorf("resume token too short: %q", token)
	}

	wantKind(t, lines, "lines")
	ls, _ := lines["lines"].([]any)
	if len(ls) == 0 || ls[0] != "The Gate" {
		t.Errorf("room block lines = %v, want first line The Gate", ls)
	}

	wantKind(t, state, "state")
	if state["room"] != "gate" || state["title"] != "The Gate" {
		t.Errorf("state room/title = %v/%v", state["room"], state["title"])
	}
	// Status(charID): the numbers come from alice's character, not
	// zeros — the StateSource seam aligned on the character id.
	if state["hp"] != float64(25) || state["max_hp"] != float64(30) {
		t.Errorf("state hp/max = %v/%v, want 25/30", state["hp"], state["max_hp"])
	}
	// Exact §6.2 field set.
	want := map[string]bool{
		"kind": true, "room": true, "title": true, "hp": true,
		"max_hp": true, "level": true, "xp": true, "xp_next": true,
		"marks": true, "affordances": true,
	}
	for k := range state {
		if !want[k] {
			t.Errorf("unexpected state field %q", k)
		}
	}
	for k := range want {
		if _, ok := state[k]; !ok {
			t.Errorf("missing state field %q", k)
		}
	}

	// Server-side affordances (§6.9): exits N,S,E,W then always-available.
	aff, _ := state["affordances"].([]any)
	var got []string
	for _, a := range aff {
		m := a.(map[string]any)
		got = append(got, m["verb"].(string)+"/"+m["arg"].(string))
	}
	wantAff := []string{"go/north", "go/south", "look/", "inventory/", "status/", "help/"}
	if strings.Join(got, ",") != strings.Join(wantAff, ",") {
		t.Errorf("affordances = %v, want %v", got, wantAff)
	}
	// First chip label is the direction (§6.2 example).
	first := aff[0].(map[string]any)
	if first["label"] != "north" {
		t.Errorf("go label = %v, want north", first["label"])
	}
}

func TestWSGuestWelcome(t *testing.T) {
	st := newStubStore()
	// No fixture character: §4.12.4's intent creates the guest and
	// the engine names it.
	_, ts := wsTestServer(t, st, nil)

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "guest"})
	welcome := readFrame(t, conn)
	lines := readFrame(t, conn)
	state := readFrame(t, conn)

	wantKind(t, welcome, "welcome")
	// The engine names the guest guest-<4 letters> (§4.12.4).
	name, _ := welcome["name"].(string)
	if !strings.HasPrefix(name, "guest-") || len(name) != len("guest-")+4 {
		t.Errorf("guest name = %q, want guest-<4 letters>", name)
	}
	wantKind(t, lines, "lines")
	wantKind(t, state, "state")
	if state["room"] != "exchange" {
		t.Errorf("guest room = %v, want exchange", state["room"])
	}
	// Guests never create accounts (§4.12.4).
	st.mu.Lock()
	created := len(st.created)
	st.mu.Unlock()
	if created != 0 {
		t.Errorf("guest created accounts: %d", created)
	}
}

func TestWSWrongPasswordThenRetry(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("exchange"))

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "login", "name": "alice", "password": "nope"})
	errFrame := readFrame(t, conn)
	wantKind(t, errFrame, "error")
	if errFrame["text"] != "No such account." {
		t.Errorf("error text = %v", errFrame["text"])
	}

	// The connection stays usable: retry with the right password.
	welcome, _, _ := loginWS(t, conn, "alice", "secret")
	wantKind(t, welcome, "welcome")
}

func TestWSLoginCreatesUnknownAccount(t *testing.T) {
	// §6.2 has no confirm step: the first login's password creates the
	// account (flagged design decision). The fixture binds newbie to
	// a character up front (§4.12.1) — the login resolves the binding
	// and never runs the creation step.
	st := newStubStore()
	_, ts := wsTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_newbie", "newbie", "exchange")
	})

	conn := dialWS(t, ts)
	welcome, _, _ := loginWS(t, conn, "newbie", "pw1")
	wantKind(t, welcome, "welcome")

	st.mu.Lock()
	created := append([]string{}, st.created...)
	st.mu.Unlock()
	if len(created) != 1 || created[0] != "newbie" {
		t.Errorf("created = %v, want [newbie]", created)
	}
}

// TestWSLoginNewAccountCreatesCharacter is the browser half of
// §4.12.3/§4.12.6: a first login with no "character" field creates
// the character after the account name and lands in the Exchange —
// the 023 silent-close pin, replaced.
func TestWSLoginNewAccountCreatesCharacter(t *testing.T) {
	s, _, ts := wsRealServer(t, nil)
	conn := dialWS(t, ts)
	welcome, lines, state := loginWS(t, conn, "newbie", "password1")

	wantKind(t, welcome, "welcome")
	if welcome["name"] != "newbie" {
		t.Errorf("welcome name = %v, want newbie", welcome["name"])
	}
	wantKind(t, lines, "lines")
	ls, _ := lines["lines"].([]any)
	if len(ls) == 0 || ls[0] != "The Exchange" {
		t.Errorf("room block = %v, want The Exchange first", ls)
	}
	wantKind(t, state, "state")
	if state["room"] != "exchange" {
		t.Errorf("state room = %v, want exchange", state["room"])
	}

	snap := s.Engine.Published()
	charID := snap.Bindings["newbie"]
	if charID == "" {
		t.Fatal("new account not bound to a character (§4.12.1)")
	}
	if c := snap.Characters[charID]; c.Name != "newbie" {
		t.Errorf("character name = %q, want the account default", c.Name)
	}
}

// TestWSLoginCharacterFieldAndRefusals pins §4.12.3's WS half: the
// optional "character" field names the new character; a refusal
// answers an error frame with the §4.12.2 text and the SAME
// connection can log in again (the client shows the login card).
func TestWSLoginCharacterFieldAndRefusals(t *testing.T) {
	s, _, ts := wsRealServer(t, func(_ *store.Store, state *store.State) {
		addCharacter(state, "ch_mara", "mara", "gate")
	})
	conn := dialWS(t, ts)

	// Invalid name → error; the connection stays usable.
	sendFrame(t, conn, map[string]any{
		"kind": "login", "name": "newbie", "password": "password1",
		"character": "1st",
	})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "invalid character name" {
		t.Errorf("error text = %v, want invalid character name", m["text"])
	}

	// Taken name → error (the account was created on the first
	// attempt — §6.10 auto-create — so this one authenticates).
	sendFrame(t, conn, map[string]any{
		"kind": "login", "name": "newbie", "password": "password1",
		"character": "mara",
	})
	m = readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "name taken" {
		t.Errorf("error text = %v, want name taken", m["text"])
	}

	// A free name completes the login on the same connection.
	sendFrame(t, conn, map[string]any{
		"kind": "login", "name": "newbie", "password": "password1",
		"character": "sprocket",
	})
	welcome := readFrame(t, conn)
	wantKind(t, welcome, "welcome")
	_ = readFrame(t, conn) // lines
	_ = readFrame(t, conn) // state

	snap := s.Engine.Published()
	charID := snap.Bindings["newbie"]
	if charID == "" {
		t.Fatal("new account not bound to a character (§4.12.1)")
	}
	if c := snap.Characters[charID]; c.Name != "sprocket" {
		t.Errorf("character name = %q, want sprocket", c.Name)
	}
}

// tryAttach attempts one attach and reports the first frame.
func tryAttach(t *testing.T, ts *httptest.Server, token string) (*ws.Conn, map[string]any) {
	t.Helper()
	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "attach", "token": token})
	return conn, readFrame(t, conn)
}

func TestWSAttachResume(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	// Placement on resume comes from the engine's Connect — the
	// character's room, never a token record (F4 vs §4.4).
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn1 := dialWS(t, ts)
	welcome, _, _ := loginWS(t, conn1, "alice", "secret")
	token := welcome["token"].(string)
	_ = conn1.Close()

	// The first connection must release the token before re-attach.
	var conn2 *ws.Conn
	var m map[string]any
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn2, m = tryAttach(t, ts, token)
		if m["kind"] != "error" {
			break
		}
		if m["text"] != "session in use" {
			t.Fatalf("attach failed: %v", m)
		}
		_ = conn2.Close()
		if time.Now().After(deadline) {
			t.Fatal("token never released after first connection closed")
		}
		time.Sleep(50 * time.Millisecond)
	}

	wantKind(t, m, "welcome")
	if m["resumed"] != true {
		t.Errorf("resumed = %v, want true", m["resumed"])
	}
	if m["token"] != token {
		t.Errorf("token rotated on attach: %v", m["token"])
	}
	lines := readFrame(t, conn2)
	state := readFrame(t, conn2)
	wantKind(t, lines, "lines")
	ls, _ := lines["lines"].([]any)
	if len(ls) == 0 || ls[0] != "The Gate" {
		t.Errorf("resumed room block = %v, want The Gate", ls)
	}
	wantKind(t, state, "state")
}

func TestWSAttachExpiredToken(t *testing.T) {
	st := newStubStore()
	_, ts := wsTestServer(t, st, nil)

	_, m := tryAttach(t, ts, "not-a-real-token")
	wantKind(t, m, "error")
	if m["text"] != "session expired" {
		t.Errorf("error text = %v", m["text"])
	}
}

func TestWSAttachInUseRejected(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("exchange"))

	conn1 := dialWS(t, ts)
	welcome, _, _ := loginWS(t, conn1, "alice", "secret")
	token := welcome["token"].(string)

	// Same token while conn1 is live: rejected.
	conn2, m := tryAttach(t, ts, token)
	wantKind(t, m, "error")
	if m["text"] != "session in use" {
		t.Errorf("error text = %v", m["text"])
	}
	_ = conn2.Close()

	// conn1 still works after the rejected attach.
	sendFrame(t, conn1, map[string]any{"kind": "input", "line": "look"})
	lines := readFrame(t, conn1)
	wantKind(t, lines, "lines")
}

func TestWSInputRefusalAndLook(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("exchange"))

	conn := dialWS(t, ts)
	loginWS(t, conn, "alice", "secret")

	sendFrame(t, conn, map[string]any{"kind": "input", "line": "bogus"})
	ref := readFrame(t, conn)
	wantKind(t, ref, "refusal")
	if ref["text"] != "You don't know how to do that." {
		t.Errorf("refusal text = %v", ref["text"])
	}

	sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
	lines := readFrame(t, conn)
	wantKind(t, lines, "lines")
	ls, _ := lines["lines"].([]any)
	if len(ls) == 0 || ls[0] != "The Exchange" {
		t.Errorf("look lines = %v", ls)
	}

	// Quit sends its one line, then the connection closes (§5.3).
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "quit"})
	q := readFrame(t, conn)
	wantKind(t, q, "lines")
	qls, _ := q["lines"].([]any)
	if len(qls) != 1 || qls[0] != "You step out of the lattice." {
		t.Errorf("quit lines = %v", qls)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Error("connection still open after quit")
	}
}

func TestWSInputBeforeLoginRejected(t *testing.T) {
	st := newStubStore()
	_, ts := wsTestServer(t, st, nil)

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "not logged in" {
		t.Errorf("error text = %v", m["text"])
	}
}

func TestWSTakeoverSameAccount(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("exchange"))

	conn1 := dialWS(t, ts)
	loginWS(t, conn1, "alice", "secret")

	// Fresh login on the same account replaces the session (§5.1).
	conn2 := dialWS(t, ts)
	welcome, _, _ := loginWS(t, conn2, "alice", "secret")
	wantKind(t, welcome, "welcome")

	// The old connection is told, then closed.
	got := readFrame(t, conn1)
	wantKind(t, got, "lines")
	gls, _ := got["lines"].([]any)
	if len(gls) != 1 || gls[0] != "You have been disconnected." {
		t.Errorf("old conn lines = %v", gls)
	}
	_ = conn1.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn1.ReadMessage(); err == nil {
		t.Error("old connection still open after takeover")
	}

	// The new session works.
	sendFrame(t, conn2, map[string]any{"kind": "input", "line": "look"})
	lines := readFrame(t, conn2)
	wantKind(t, lines, "lines")
}

// TestWSRoomEventOverSharedSink replaces the old Broadcast test: the
// engine pushes one event to every subscribed sink (§4.8), and the
// WebSocket session turns it into an event frame plus the renderer's
// lines — the same event and lines the text view shows.
func TestWSRoomEventOverSharedSink(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	st.accounts["bob"] = "secret"
	_, ts := wsTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "gate")
		addCharacter(state, "ch_bob", "bob", "gate")
	})

	alice := dialWS(t, ts)
	loginWS(t, alice, "alice", "secret")
	bob := dialWS(t, ts)
	loginWS(t, bob, "bob", "secret")

	// bob's connect reaches alice — §4.14.3's room audience: an
	// event frame plus the renderer's third-person line.
	aEv := readFrame(t, alice)
	wantKind(t, aEv, "event")
	aInner, _ := aEv["event"].(map[string]any)
	if aInner["type"] != "session.connected" {
		t.Errorf("alice's event = %v, want session.connected", aInner["type"])
	}
	aLines := readFrame(t, alice)
	wantKind(t, aLines, "lines")
	appears, _ := aLines["lines"].([]any)
	if len(appears) != 1 || appears[0] != "bob appears." {
		t.Errorf("alice's lines = %v, want [bob appears.]", appears)
	}

	// bob speaks: his session gets the event frame + his own line.
	sendFrame(t, bob, map[string]any{"kind": "input", "line": "say hello"})
	ev := readFrame(t, bob)
	wantKind(t, ev, "event")
	inner, _ := ev["event"].(map[string]any)
	if inner["type"] != "chat.spoken" {
		t.Errorf("event type = %v, want chat.spoken", inner["type"])
	}
	bobLines := readFrame(t, bob)
	wantKind(t, bobLines, "lines")
	bls, _ := bobLines["lines"].([]any)
	if len(bls) != 1 || bls[0] != `You say, "hello"` {
		t.Errorf("bob's lines = %v", bls)
	}

	// alice's session got the same event as an event frame plus the
	// third-person line (§6.2: both frames, same renderer).
	aliceEv := readFrame(t, alice)
	wantKind(t, aliceEv, "event")
	aliceLines := readFrame(t, alice)
	wantKind(t, aliceLines, "lines")
	als, _ := aliceLines["lines"].([]any)
	if len(als) != 1 || als[0] != `bob says, "hello"` {
		t.Errorf("alice's lines = %v", als)
	}

	// A say changes no visible state: no state frame follows, so
	// look's lines arrive as the very next frame.
	sendFrame(t, alice, map[string]any{"kind": "input", "line": "look"})
	look := readFrame(t, alice)
	wantKind(t, look, "lines")
}

// TestWSStateResendOnMove pins §6.2's resend rule: moving changes the
// room, so a state frame follows the movement events — and the first
// entry into an unvisited room re-sends the whole map frame after it
// (browser-hud GAP 2).
func TestWSStateResendOnMove(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn := dialWS(t, ts)
	loginWS(t, conn, "alice", "secret")

	sendFrame(t, conn, map[string]any{"kind": "input", "line": "go north"})

	// Drain: room.left event → state (room already changed) → map
	// (known set grew: gate + spur) → room.entered event → the
	// actor's line. The next state would be identical and is not
	// sent; the next map would be identical and is not sent.
	left := readFrame(t, conn)
	wantKind(t, left, "event")
	inner, _ := left["event"].(map[string]any)
	if inner["type"] != "room.left" {
		t.Errorf("first event = %v, want room.left", inner["type"])
	}
	state := readFrame(t, conn)
	wantKind(t, state, "state")
	if state["room"] != "spur" {
		t.Errorf("resent state room = %v, want spur", state["room"])
	}
	mp := readFrame(t, conn)
	wantKind(t, mp, "map")
	if rooms := mapRoomIDs(t, mp); strings.Join(rooms, ",") != "gate,spur" {
		t.Errorf("grown map rooms = %v, want [gate spur]", rooms)
	}
	entered := readFrame(t, conn)
	wantKind(t, entered, "event")
	inner, _ = entered["event"].(map[string]any)
	if inner["type"] != "room.entered" {
		t.Errorf("second event = %v, want room.entered", inner["type"])
	}
	lines := readFrame(t, conn)
	wantKind(t, lines, "lines")
	ls, _ := lines["lines"].([]any)
	if len(ls) != 1 || ls[0] != "You go north." {
		t.Errorf("movement lines = %v", ls)
	}

	// §5.5 delivery: right behind the arrival line, the block as its
	// own lines frame — one separator blank (§5.4), then the block.
	block := readFrame(t, conn)
	wantKind(t, block, "lines")
	bs, _ := block["lines"].([]any)
	if len(bs) < 2 || bs[0] != "" || bs[1] != "The Spur" {
		t.Errorf("arrival block frame = %v, want [\"\" The Spur …]", bs)
	}
}

// TestWSMapKnownSetLifecycle pins browser-hud GAP 2 end to end: the
// welcome → lines → state → map connect sequence with the placement
// room as the only known room, no map re-send on a known-room
// re-entry, and the known set surviving a reconnect within the same
// process (the GATE 3 restart wipe lives in the engine test).
func TestWSMapKnownSetLifecycle(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "login", "name": "alice", "password": "secret"})
	welcome := readFrame(t, conn)
	wantKind(t, welcome, "welcome")
	lines := readFrame(t, conn)
	wantKind(t, lines, "lines")
	state := readFrame(t, conn)
	wantKind(t, state, "state")
	if state["room"] != "gate" {
		t.Errorf("state room = %v, want gate", state["room"])
	}
	// The map frame follows state — the connect sequence order
	// (§6.2): welcome → lines → state → map.
	mp := readFrame(t, conn)
	wantKind(t, mp, "map")
	rooms, _ := mp["rooms"].([]any)
	if len(rooms) != 1 {
		t.Fatalf("connect map rooms = %v, want exactly the placement room", mp["rooms"])
	}
	gate, _ := rooms[0].(map[string]any)
	// Exact §6.2 field set per room: id, x, y, kind, exits.
	want := map[string]bool{"id": true, "x": true, "y": true, "kind": true, "exits": true}
	for k := range gate {
		if !want[k] {
			t.Errorf("unexpected map room field %q", k)
		}
	}
	for k := range want {
		if _, ok := gate[k]; !ok {
			t.Errorf("missing map room field %q", k)
		}
	}
	if gate["id"] != "gate" || gate["x"] != float64(0) || gate["y"] != float64(1) ||
		gate["kind"] != "gate" {
		t.Errorf("placement room = %v, want id=gate x=0 y=1 kind=gate", gate)
	}
	exits, _ := gate["exits"].(map[string]any)
	if exits["north"] != "spur" || exits["south"] != "exchange" {
		t.Errorf("gate exits = %v, want north→spur south→exchange", exits)
	}
	// The session.connected event follows the connect sequence.
	ev := readFrame(t, conn)
	wantKind(t, ev, "event")

	// Growth: first entry into the unvisited spur re-sends the whole
	// frame (frame order pinned in TestWSStateResendOnMove) — here
	// only the reads, to land on the no-growth case after it.
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "go north"})
	_ = readFrame(t, conn) // room.left
	stGrew := readFrame(t, conn)
	wantKind(t, stGrew, "state")
	_ = readFrame(t, conn) // map (growth: gate + spur)
	_ = readFrame(t, conn) // room.entered
	_ = readFrame(t, conn) // "You go north."
	_ = readFrame(t, conn) // arrival block

	// No growth: re-entering a known room sends no map frame — the
	// very next frame after state is room.entered, not map.
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "go south"})
	left := readFrame(t, conn)
	wantKind(t, left, "event")
	stBack := readFrame(t, conn)
	wantKind(t, stBack, "state")
	if stBack["room"] != "gate" {
		t.Errorf("state after re-entry = %v, want gate", stBack["room"])
	}
	entered := readFrame(t, conn)
	wantKind(t, entered, "event")
	inner, _ := entered["event"].(map[string]any)
	if inner["type"] != "room.entered" {
		t.Errorf("frame after state = %v, want room.entered (no map re-send)", inner["type"])
	}
	_ = conn.Close()

	// Reconnect within the same process: the known set survives and
	// the full sequence carries it (browser-hud §5: reconnect →
	// state + map rebuilt from engine runtime).
	var conn2 *ws.Conn
	var m map[string]any
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn2, m = tryAttach(t, ts, welcome["token"].(string))
		if m["kind"] != "error" {
			break
		}
		if m["text"] != "session in use" {
			t.Fatalf("attach failed: %v", m)
		}
		_ = conn2.Close()
		if time.Now().After(deadline) {
			t.Fatal("token never released after first connection closed")
		}
		time.Sleep(50 * time.Millisecond)
	}
	wantKind(t, m, "welcome")
	_ = readFrame(t, conn2) // lines
	st2 := readFrame(t, conn2)
	wantKind(t, st2, "state")
	mp2 := readFrame(t, conn2)
	if rooms := mapRoomIDs(t, mp2); strings.Join(rooms, ",") != "gate,spur" {
		t.Errorf("reconnect map rooms = %v, want [gate spur] (set survives)", rooms)
	}
}

// TestWSMapSkipsCoordlessRooms pins the defensive frame assembly: a
// room without coordinates (content rule 13 refuses such content at
// Load) is left out of the payload — never a crash, never a null
// coordinate in an int field.
func TestWSMapSkipsCoordlessRooms(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	state := testState()
	aliceAt("gate")(state) // alice stands in the coordless room
	w := testWorld()
	for i := range w.Rooms {
		if w.Rooms[i].ID == "gate" {
			w.Rooms[i].X = nil
			w.Rooms[i].Y = nil
		}
	}
	eng := engine.New(state, w, event.New(), nil, 1)
	s := New(st, eng)

	// Connect notes the placement room; the frame skips it (no
	// coords, no placement) instead of crashing.
	if _, _, ok := eng.Connect("ch_alice"); !ok {
		t.Fatal("Connect failed")
	}
	if m := s.mapMsg("ch_alice"); len(m.Rooms) != 0 {
		t.Errorf("map rooms = %+v, want none (current room has no coords)", m.Rooms)
	}

	// A known room WITH coords is kept alongside the skipped one.
	state.Characters["ch_alice"].Room = "exchange"
	if _, _, ok := eng.Connect("ch_alice"); !ok {
		t.Fatal("second Connect failed")
	}
	m := s.mapMsg("ch_alice")
	var ids []string
	for _, r := range m.Rooms {
		ids = append(ids, r.ID)
	}
	if strings.Join(ids, ",") != "exchange" {
		t.Errorf("map rooms = %v, want [exchange] only (gate skipped)", ids)
	}
}

// TestWSPlacementLinesCarryGlass pins §5.5/§4.14.4 on the WS
// placement: the lines frame after welcome is the engine's block —
// no separator blank, placement is not an arrival line — and in the
// Exchange the looking-glass lines follow it.
func TestWSPlacementLinesCarryGlass(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "exchange")
		state.Notices = append(state.Notices,
			store.Notice{ID: "n_1", Author: "ch_alice", Text: "market opens"})
	})

	conn := dialWS(t, ts)
	_, lines, _ := loginWS(t, conn, "alice", "secret")
	ls, _ := lines["lines"].([]any)
	if len(ls) < 3 || ls[0] != "The Exchange" {
		t.Fatalf("placement lines = %v, want The Exchange first (no separator blank)", ls)
	}
	last, _ := ls[len(ls)-1].(string)
	want := `On the looking glass: "market opens" — alice.`
	if last != want {
		t.Errorf("placement glass = %q, want %q last", last, want)
	}
}

func TestWSPingKeepalive(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	s := newTestServer(t, st, aliceAt("exchange"))
	s.pingEvery = 50 * time.Millisecond
	s.idleAfter = 150 * time.Millisecond
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// Live client: a background reader auto-pongs inside ReadMessage.
	live := dialWS(t, ts)
	loginWS(t, live, "alice", "secret")
	frames := make(chan map[string]any, 32)
	go func() {
		defer close(frames)
		for {
			_ = live.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, data, err := live.ReadMessage()
			if err != nil {
				return
			}
			var m map[string]any
			if json.Unmarshal(data, &m) == nil {
				frames <- m
			}
		}
	}()
	time.Sleep(300 * time.Millisecond) // three ping periods, past idle

	sendFrame(t, live, map[string]any{"kind": "input", "line": "look"})
	select {
	case m := <-frames:
		if m["kind"] != "lines" {
			t.Errorf("live client frame = %v, want lines", m["kind"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("live client got no response after keepalive window")
	}

	// Silent client: never reads, so never pongs — two missed pongs
	// (idle) must close it.
	dead := dialWS(t, ts)
	loginWS(t, dead, "alice", "secret") // reads the three welcome frames
	time.Sleep(400 * time.Millisecond)  // > idle with no pongs
	_ = dead.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := dead.ReadMessage(); err == nil {
		t.Fatal("silent connection was not closed after missed pongs")
	}
}

func TestWSUnknownKindIsProtocolError(t *testing.T) {
	st := newStubStore()
	_, ts := wsTestServer(t, st, nil)

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "teleport"})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "protocol error" {
		t.Errorf("error text = %v", m["text"])
	}
}

// TestWSF8InvalidNewAccountRefused pins §4.9.6 at the WS entry point:
// the auto-create path (no confirm step, §6.2) refuses an invalid
// password and an invalid name with "store unavailable" — the
// account is never created. Short password on an EXISTING account is
// TestWSWrongPasswordThenRetry's "No such account." (Authenticate
// never matches an invalid password).
func TestWSF8InvalidNewAccountRefused(t *testing.T) {
	cases := []struct{ name, pw string }{
		{"shorty", "abc"},           // password under 8 runes (§4.9.6)
		{"Bad_Name!", "longenough"}, // outside [a-z0-9][a-z0-9-]{1,23}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, real := newRealStoreServer(t, nil)
			mux := http.NewServeMux()
			mux.HandleFunc("/ws", s.HandleWS)
			ts := httptest.NewServer(mux)
			defer ts.Close()

			conn := dialWS(t, ts)
			sendFrame(t, conn, map[string]any{
				"kind": "login", "name": tc.name, "password": tc.pw,
			})
			m := readFrame(t, conn)
			wantKind(t, m, "error")
			if m["text"] != "store unavailable" {
				t.Errorf("error text = %v, want store unavailable", m["text"])
			}
			if n := len(real.State().Accounts); n != 0 {
				t.Errorf("accounts = %d, want 0 (store.Create refused)", n)
			}
		})
	}
}
