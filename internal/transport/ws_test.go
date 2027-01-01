package transport

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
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
	// First chip label carries the C9-style arrow (T10).
	first := aff[0].(map[string]any)
	if first["label"] != "→ north" {
		t.Errorf("go label = %v, want → north", first["label"])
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
	// T16 item 3: no resume token on the guest path — a guest record
	// dies with the connection, so a token could never resolve. The
	// account path still issues one (TestWSLoginOrderingAndState).
	if tok, _ := welcome["token"].(string); tok != "" {
		t.Errorf("guest welcome token = %q, want empty", tok)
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

// TestWSNameCheckProbe pins T15's pre-login name probe: one kind in,
// one bool out — exists:false for a name no account holds (the
// confirm field's cue), exists:true for one that does (the client
// keeps today's submit path) — and the probe never disturbs that
// path: the same connection then logs the existing account in
// exactly as before, welcome first, no confirm step on the wire.
// After a session is live the probe is out of place — protocol
// error, like attach/login/guest.
func TestWSNameCheckProbe(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn := dialWS(t, ts)

	sendFrame(t, conn, map[string]any{"kind": "namecheck", "name": "newbie"})
	m := readFrame(t, conn)
	wantKind(t, m, "nameresult")
	if m["exists"] != false {
		t.Errorf("exists for unknown name = %v, want false", m["exists"])
	}

	// A probe without a name (or with an empty one) answers the same
	// bool — the field can only be revealed by an explicit "new".
	sendFrame(t, conn, map[string]any{"kind": "namecheck"})
	m = readFrame(t, conn)
	wantKind(t, m, "nameresult")
	if m["exists"] != false {
		t.Errorf("exists for empty name = %v, want false", m["exists"])
	}

	sendFrame(t, conn, map[string]any{"kind": "namecheck", "name": "alice"})
	m = readFrame(t, conn)
	wantKind(t, m, "nameresult")
	if m["exists"] != true {
		t.Errorf("exists for alice = %v, want true", m["exists"])
	}

	// Existing-name login, unchanged: welcome answers the login
	// envelope exactly as it does with no probe having run.
	welcome, _, _ := loginWS(t, conn, "alice", "secret")
	wantKind(t, welcome, "welcome")
	if welcome["name"] != "alice" {
		t.Errorf("welcome name = %v, want alice", welcome["name"])
	}

	sendFrame(t, conn, map[string]any{"kind": "namecheck", "name": "alice"})
	m = readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "protocol error" {
		t.Errorf("post-login probe error = %v, want protocol error", m["text"])
	}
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
	welcome, _, _ := loginWS(t, conn, "newbie", "password1")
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
	if ref["text"] != "You don't know how to do that. Try 'help'." {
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

// TestWSF8InvalidNewAccountExplains pins §4.9.6 + A1 at the WS entry
// point: the auto-create path (no confirm step, §6.2) refuses an
// invalid password and an invalid name with {"kind":"error","text":
// "<that message>"} — the store's own words, never "store
// unavailable" — the connection stays open so the player can retry,
// and the account is never created. Short password on an EXISTING
// account is TestWSWrongPasswordThenRetry's "No such account."
// (Authenticate never matches an invalid password).
func TestWSF8InvalidNewAccountExplains(t *testing.T) {
	cases := []struct{ name, pw, want string }{
		{"shorty", "abc", "password must be at least 8 characters"},
		{"bad name!", "longenough",
			"account name may contain only letters, digits and hyphens, starting with a letter or digit"},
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
			if m["text"] != tc.want {
				t.Errorf("error text = %v, want %q", m["text"], tc.want)
			}
			// The connection stays open: the same login retries and
			// is refused again with the same message.
			sendFrame(t, conn, map[string]any{
				"kind": "login", "name": tc.name, "password": tc.pw,
			})
			m2 := readFrame(t, conn)
			wantKind(t, m2, "error")
			if m2["text"] != tc.want {
				t.Errorf("retry error text = %v, want %q", m2["text"], tc.want)
			}
			if n := len(real.State().Accounts); n != 0 {
				t.Errorf("accounts = %d, want 0 (sign-up refused)", n)
			}
		})
	}
}

// TestWSStoreFailureSaysUnavailable pins A1's other half at the WS
// entry point: a genuine store-seam failure on sign-up still answers
// {"kind":"error","text":"store unavailable"} — and only that.
func TestWSStoreFailureSaysUnavailable(t *testing.T) {
	st := newStubStore()
	st.createErr = errors.New("store: disk on fire")
	_, ts := wsTestServer(t, st, nil)

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{
		"kind": "login", "name": "newbie", "password": "longenough",
	})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "store unavailable" {
		t.Errorf("error text = %v, want store unavailable", m["text"])
	}

	st.mu.Lock()
	created := len(st.created)
	st.mu.Unlock()
	if created != 0 {
		t.Errorf("created = %d, want 0", created)
	}
}

// --- T10 contextual chips (L4 rows + C9 kinds) ----------------------------

// affordServer serves /ws over an engine with an EXPLICIT world —
// the T10 fixtures need chartypes the shared testWorld does not carry.
func affordServer(t *testing.T, world *content.World, mutate func(*store.State)) *httptest.Server {
	t.Helper()
	st := newStubStore()
	st.accounts["alice"] = "secret" // existing-account login path (no T03 sign-up validation)
	state := testState()
	if mutate != nil {
		mutate(state)
	}
	eng := engine.New(state, world, event.New(), nil, 1)
	go eng.Run()
	t.Cleanup(func() { _ = eng.Shutdown(2 * time.Second) })
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", New(st, eng).HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// chip is one decoded affordance entry for want-chips comparisons;
// kind "" = the optional field is absent.
type chip struct{ verb, arg, label, kind string }

// readChips decodes a state frame's affordances in payload order.
func readChips(t *testing.T, state map[string]any) []chip {
	t.Helper()
	aff, ok := state["affordances"].([]any)
	if !ok {
		t.Fatalf("state has no affordances array: %v", state)
	}
	out := make([]chip, 0, len(aff))
	for _, a := range aff {
		m, _ := a.(map[string]any)
		c := chip{
			verb:  m["verb"].(string),
			arg:   m["arg"].(string),
			label: m["label"].(string),
		}
		if k, ok := m["kind"].(string); ok {
			c.kind = k
		}
		out = append(out, c)
	}
	return out
}

// TestWSAffordancesContextRow pins T10 row 1 in a wild room: the
// arrow exit chip, per-character C9-kind look chips (⚔ hostile, ●
// npc, @ player), an `attack` chip ONLY for the hostile (never the
// peaceful NPC, never a player), the ▣ ground item, and the pack/me
// row-2 labels. No `talk`/`more` entries: neither fixture chartype
// carries dialogue (T10b gates talk on the snapshot's
// DialogueChartypes set — see TestWSAffordancesTalkChip) and `more`
// is client-built.
func TestWSAffordancesContextRow(t *testing.T) {
	w := testWorld()
	w.Chartypes = []content.Chartype{
		{ID: "tramp", Name: "a road-tramp", Description: "d", HP: 10, Damage: 2, Room: "spur"},
		{ID: "helper", Name: "a helper", Description: "d", HP: 0, Room: "spur"},
	}
	ts := affordServer(t, w, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "spur")
		addCharacter(state, "ch_bob", "bob", "spur")
		state.Items = append(state.Items,
			store.Item{ID: "i_brass", Itemtype: "brass-token", Room: "spur"})
	})

	conn := dialWS(t, ts)
	_, _, state := loginWS(t, conn, "alice", "secret")

	// Characters in name order (view.Characters sorts by display
	// name): a helper, a road-tramp, bob — alice is the observer.
	want := []chip{
		{verb: "go", arg: "south", label: "→ south"},
		{verb: "look", arg: "a helper", label: "● a helper", kind: "npc"},
		{verb: "look", arg: "a road-tramp", label: "⚔ a road-tramp", kind: "hostile"},
		{verb: "attack", arg: "a road-tramp", label: "attack a road-tramp", kind: "hostile"},
		{verb: "look", arg: "bob", label: "@ bob", kind: "player"},
		{verb: "get", arg: "a brass token", label: "▣ a brass token"},
		{verb: "look", label: "look"},
		{verb: "inventory", label: "pack"},
		{verb: "status", label: "me"},
		{verb: "help", label: "help"},
	}
	got := readChips(t, state)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("affordances =\n%+v\nwant\n%+v", got, want)
	}
}

// TestWSAffordancesExchangeFeatures pins T10's exchange place
// features: ▤ broker (sends list) and ▤ glass (sends look glass)
// alongside the broker's ● look chip — and, because factor is never
// hostile (hp 0), no attack chip anywhere in the room.
func TestWSAffordancesExchangeFeatures(t *testing.T) {
	w := testWorld()
	w.Chartypes = []content.Chartype{
		{ID: "factor", Name: "the broker", Description: "d", HP: 0, Room: "exchange"},
	}
	ts := affordServer(t, w, aliceAt("exchange"))

	conn := dialWS(t, ts)
	_, _, state := loginWS(t, conn, "alice", "secret")

	want := []chip{
		{verb: "go", arg: "north", label: "→ north"},
		{verb: "look", arg: "the broker", label: "● the broker", kind: "npc"},
		{verb: "list", label: "▤ broker"},
		{verb: "look", arg: "glass", label: "▤ glass"},
		{verb: "look", label: "look"},
		{verb: "inventory", label: "pack"},
		{verb: "status", label: "me"},
		{verb: "help", label: "help"},
	}
	got := readChips(t, state)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("affordances =\n%+v\nwant\n%+v", got, want)
	}
	// The optional kind field never rides the fixed row or the
	// argless feature entries — the §3.4 shape stays intact there.
	aff, _ := state["affordances"].([]any)
	for _, a := range aff {
		m := a.(map[string]any)
		if _, has := m["kind"]; has && m["arg"] == "" {
			t.Errorf("kind on argless entry: %v", m)
		}
	}
}

// TestWSAffordancesTalkChip pins T10b: a peaceful NPC whose chartype
// carries dialogue gets a `talk <name>` chip immediately after its
// look chip — and ONLY that NPC: the dialogue-less npc, both hostile
// npcs (even one carrying dialogue), and the player never do. The
// chip is the plain §3.4 triple with the C9 kind, so web/app.js needs
// no change (rebuildChips keeps any arg-bearing chip in row 1).
func TestWSAffordancesTalkChip(t *testing.T) {
	w := testWorld()
	w.Chartypes = []content.Chartype{
		{ID: "helper", Name: "a helper", Description: "d", HP: 0, Room: "spur"},
		{ID: "quest-giver", Name: "a quest-giver", Description: "d", HP: 0, Room: "spur",
			Dialogue: []content.DialogueEntry{{Keywords: []string{"hi"}, Response: "hello"}}},
		{ID: "raider", Name: "a raider", Description: "d", HP: 10, Damage: 3, Room: "spur",
			Dialogue: []content.DialogueEntry{{Keywords: []string{"hi"}, Response: "no"}}},
		{ID: "tramp", Name: "a road-tramp", Description: "d", HP: 10, Damage: 2, Room: "spur"},
	}
	ts := affordServer(t, w, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "spur")
		addCharacter(state, "ch_bob", "bob", "spur")
	})

	conn := dialWS(t, ts)
	_, _, state := loginWS(t, conn, "alice", "secret")

	// Characters in name order: a helper, a quest-giver, a raider, a
	// road-tramp, bob — alice is the observer. The quest-giver's talk
	// chip sits right after its look chip; the hostile WITH dialogue
	// (raider) still gets no talk chip — kind gates first.
	want := []chip{
		{verb: "go", arg: "south", label: "→ south"},
		{verb: "look", arg: "a helper", label: "● a helper", kind: "npc"},
		{verb: "look", arg: "a quest-giver", label: "● a quest-giver", kind: "npc"},
		{verb: "talk", arg: "a quest-giver", label: "talk a quest-giver", kind: "npc"},
		{verb: "look", arg: "a raider", label: "⚔ a raider", kind: "hostile"},
		{verb: "attack", arg: "a raider", label: "attack a raider", kind: "hostile"},
		{verb: "look", arg: "a road-tramp", label: "⚔ a road-tramp", kind: "hostile"},
		{verb: "attack", arg: "a road-tramp", label: "attack a road-tramp", kind: "hostile"},
		{verb: "look", arg: "bob", label: "@ bob", kind: "player"},
		{verb: "look", label: "look"},
		{verb: "inventory", label: "pack"},
		{verb: "status", label: "me"},
		{verb: "help", label: "help"},
	}
	got := readChips(t, state)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("affordances =\n%+v\nwant\n%+v", got, want)
	}
}

// --- T19 line spans (C9 names on WS lines) ---------------------------------

// readLineSpans reads one `lines` frame and returns its lines plus the
// optional parallel spans array (nil when the frame omits the field —
// a span-ignoring client sees exactly these lines either way).
func readLineSpans(t *testing.T, conn *ws.Conn) (lines []string, spans [][]map[string]any) {
	t.Helper()
	m := readFrame(t, conn)
	wantKind(t, m, "lines")
	raw, _ := m["lines"].([]any)
	for _, l := range raw {
		lines = append(lines, l.(string))
	}
	if s, ok := m["spans"].([]any); ok {
		for _, perLine := range s {
			if perLine == nil {
				spans = append(spans, nil)
				continue
			}
			arr, _ := perLine.([]any)
			var got []map[string]any
			for _, one := range arr {
				got = append(got, one.(map[string]any))
			}
			spans = append(spans, got)
		}
	}
	return lines, spans
}

// wantSpan pins one span entry: exact offsets into the final line text
// and the C9 kind — and that the range covers the expected name.
func wantSpan(t *testing.T, line string, sp map[string]any, start, end int, kind, name string) {
	t.Helper()
	if int(sp["start"].(float64)) != start || int(sp["end"].(float64)) != end {
		t.Errorf("span = %v, want [%d,%d) in %q", sp, start, end, line)
	}
	if sp["kind"] != kind {
		t.Errorf("span kind = %v, want %q in %q", sp["kind"], kind, line)
	}
	if line[start:end] != name {
		t.Errorf("span covers %q, want %q in %q", line[start:end], name, line)
	}
}

// TestWSLineSpans pins T19 items 2 and 3 end to end on the wire: the
// placement frame's Also-here line carries per-name spans (hostile NPC
// + player) at exact character offsets, an arrival and a departure
// event line carry the mover's span, and every frame's `lines` stay
// full plain text — a client that ignores `spans` renders identically.
func TestWSLineSpans(t *testing.T) {
	w := testWorld()
	w.Chartypes = []content.Chartype{
		{ID: "tramp", Name: "a road-tramp", Description: "d", HP: 10, Damage: 2, Room: "spur"},
	}
	// affordServer registers only alice's password — this fixture
	// needs a second signed-in player, so wire the same shape here.
	st := newStubStore()
	st.accounts["alice"] = "secret"
	st.accounts["bob"] = "secret"
	state := testState()
	addCharacter(state, "ch_alice", "alice", "spur")
	addCharacter(state, "ch_bob", "bob", "spur")
	eng := engine.New(state, w, event.New(), nil, 1)
	go eng.Run()
	t.Cleanup(func() { _ = eng.Shutdown(2 * time.Second) })
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", New(st, eng).HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	alice := dialWS(t, ts)
	_, placeLines, _ := loginWS(t, alice, "alice", "secret")

	// Placement block, text byte-exact (the span-ignoring view) …
	ls, _ := placeLines["lines"].([]any)
	want := []any{"The Spur", "You stand on open ground.", "", "Exits: south.",
		"Also here: a road-tramp, bob."}
	if !reflect.DeepEqual(ls, want) {
		t.Fatalf("placement lines = %v, want %v", ls, want)
	}
	// … with spans aligned one entry per line: only the Also-here line
	// (index 4) carries highlights — hostile at [11,23), player at
	// [25,28); every other entry is null.
	rawSpans, ok := placeLines["spans"].([]any)
	if !ok {
		t.Fatal("placement frame carries no spans field")
	}
	if len(rawSpans) != len(ls) {
		t.Fatalf("spans length = %d, want %d (one slot per line)", len(rawSpans), len(ls))
	}
	for i, s := range rawSpans[:4] {
		if s != nil {
			t.Errorf("spans[%d] = %v, want null", i, s)
		}
	}
	also, _ := rawSpans[4].([]any)
	if len(also) != 2 {
		t.Fatalf("Also-here spans = %v, want 2 entries", also)
	}
	line := ls[4].(string)
	wantSpan(t, line, also[0].(map[string]any), 11, 23, "hostile", "a road-tramp")
	wantSpan(t, line, also[1].(map[string]any), 25, 28, "player", "bob")

	// bob connects in the same room: alice's session gets the arrival
	// line with his span.
	bob := dialWS(t, ts)
	loginWS(t, bob, "bob", "secret")

	ev := readFrame(t, alice)
	wantKind(t, ev, "event")
	if inner, _ := ev["event"].(map[string]any); inner["type"] != "session.connected" {
		t.Fatalf("alice's event = %v, want session.connected", inner["type"])
	}
	arrLines, arrSpans := readLineSpans(t, alice)
	if len(arrLines) != 1 || arrLines[0] != "bob appears." {
		t.Fatalf("arrival lines = %v", arrLines)
	}
	if len(arrSpans) != 1 || len(arrSpans[0]) != 1 {
		t.Fatalf("arrival spans = %v, want one span", arrSpans)
	}
	wantSpan(t, arrLines[0], arrSpans[0][0], 0, 3, "player", "bob")
	// No state re-send follows: the fixture marks bob Online from the
	// start (T13 fixture shape), so alice's chips never changed.

	// bob heads south: alice hears the departure, span intact.
	sendFrame(t, bob, map[string]any{"kind": "input", "line": "go south"})
	ev = readFrame(t, alice)
	wantKind(t, ev, "event")
	if inner, _ := ev["event"].(map[string]any); inner["type"] != "room.left" {
		t.Fatalf("alice's event = %v, want room.left", inner["type"])
	}
	depLines, depSpans := readLineSpans(t, alice)
	if len(depLines) != 1 || depLines[0] != "bob leaves south." {
		t.Fatalf("departure lines = %v", depLines)
	}
	if len(depSpans) != 1 || len(depSpans[0]) != 1 {
		t.Fatalf("departure spans = %v, want one span", depSpans)
	}
	wantSpan(t, depLines[0], depSpans[0][0], 0, 3, "player", "bob")

	// bob's own frames after the move (§6.2 order, first entry into
	// the gate): room.left event → state → map → room.entered event →
	// "You go south." → the §5.5 block. Neither plain line frame
	// carries a spans field — omitempty keeps nameless frames plain.
	for i := 0; i < 4; i++ {
		readFrame(t, bob)
	}
	plainLines, plainSpans := readLineSpans(t, bob)
	if len(plainLines) != 1 || plainLines[0] != "You go south." {
		t.Fatalf("bob's movement lines = %v", plainLines)
	}
	if plainSpans != nil {
		t.Errorf("nameless movement frame carries spans: %v", plainSpans)
	}
	bobBlock, bobBlockSpans := readLineSpans(t, bob)
	joined := false
	for _, l := range bobBlock {
		if l == "The Gate" {
			joined = true
		}
	}
	if !joined {
		t.Fatalf("bob's block = %v, want the Gate block", bobBlock)
	}
	if bobBlockSpans != nil {
		t.Errorf("plain block frame carries spans: %v", bobBlockSpans)
	}
}
