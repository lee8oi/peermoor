package transport

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// stubStore is an in-memory Store for tests — the account seam only
// (§4.4: Exists, Authenticate, Create; Position is gone). createErr,
// when set, fails every Create — the store-failure control (A1): the
// seam's own refusal, not a §4.9.6 validation error.
type stubStore struct {
	mu        sync.Mutex
	accounts  map[string]string // name -> password
	created   []string
	createErr error
}

func newStubStore() *stubStore {
	return &stubStore{accounts: map[string]string{}}
}

func (st *stubStore) Exists(name string) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	_, ok := st.accounts[name]
	return ok, nil
}

func (st *stubStore) Authenticate(name, password string) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	pw, ok := st.accounts[name]
	return ok && pw == password, nil
}

func (st *stubStore) Create(name, password string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.createErr != nil {
		return st.createErr
	}
	st.accounts[name] = password
	st.created = append(st.created, name)
	return nil
}

// intPtr is the required-coordinate shape (content rule 13).
func intPtr(i int) *int { return &i }

// testWorld: the exchange (safe) ↔ gate (safe) ↔ spur (wild).
func testWorld() *content.World {
	return &content.World{
		Rooms: []content.Room{
			{
				ID: "exchange", Name: "The Exchange", Kind: content.KindExchange,
				Description: "You stand in a brick square.",
				X:           intPtr(0), Y: intPtr(0),
				Flags: content.Flags{Safe: true},
				Exits: []content.Exit{{Direction: content.North, Target: "gate", State: content.Announced}},
			},
			{
				ID: "gate", Name: "The Gate", Kind: content.KindGate,
				Description: "You stand at the border.",
				X:           intPtr(0), Y: intPtr(1),
				Flags: content.Flags{Safe: true},
				Exits: []content.Exit{
					{Direction: content.South, Target: "exchange", State: content.Announced},
					{Direction: content.North, Target: "spur", State: content.Announced},
				},
			},
			{
				ID: "spur", Name: "The Spur", Kind: content.KindWild,
				Description: "You stand on open ground.",
				X:           intPtr(0), Y: intPtr(2),
				Exits: []content.Exit{{Direction: content.South, Target: "gate", State: content.Announced}},
			},
		},
		Itemtypes: []content.Itemtype{
			{ID: "brass-token", Name: "a brass token", Description: "d", Value: 5},
		},
	}
}

// testState is an EMPTY world: no characters. Each test adds exactly
// the ones it needs (via addCharacter), so room blocks stay exact —
// an empty room renders no "Also here" line.
func testState() *store.State {
	return &store.State{
		Version:    store.Version,
		Accounts:   map[string]*store.Account{},
		Characters: map[string]*store.Character{},
		Items:      []store.Item{},
		Notices:    []store.Notice{},
	}
}

// addCharacter places a player character (empty chartype, §4.2) in
// the given room and returns it for further tweaks. It also binds the
// account of the same name to it (§4.12.1) — characters in these
// fixtures arrive through their accounts. T13: fixtures model logged-
// in sessions (Online) — the room listing shows players only while
// online; Connect re-marks the flag when the session actually logs in.
func addCharacter(st *store.State, id, name, room string) *store.Character {
	c := &store.Character{
		ID: id, Name: name, Room: room,
		HP: 30, MaxHP: 30, Level: 1,
		Online: true,
	}
	st.Characters[id] = c
	st.Accounts[name] = &store.Account{Character: id}
	return c
}

// newTestServer wires a Server over a running engine (§4.4's one
// construction path). mutate adjusts the fixture state before the
// engine takes ownership — tests use it to place characters.
func newTestServer(t *testing.T, st *stubStore, mutate func(*store.State)) *Server {
	t.Helper()
	state := testState()
	if mutate != nil {
		mutate(state)
	}
	eng := engine.New(state, testWorld(), event.New(), nil, 1)
	go eng.Run()
	t.Cleanup(func() { _ = eng.Shutdown(2 * time.Second) })
	return New(st, eng)
}

// client is a test-side connection reader with a deadline and a
// record of everything read (for whole-session assertions).
type client struct {
	t    *testing.T
	c    net.Conn
	r    *bufio.Reader
	seen bytes.Buffer
}

func dial(t *testing.T, s *Server) (*client, <-chan struct{}) {
	t.Helper()
	srv, cli := net.Pipe()
	done := make(chan struct{})
	go func() {
		s.Session(srv)
		close(done)
	}()
	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() { _ = cli.Close() })
	return &client{t: t, c: cli, r: bufio.NewReader(cli)}, done
}

func (cl *client) readExact(want string) {
	cl.t.Helper()
	buf := make([]byte, len(want))
	if _, err := io.ReadFull(cl.r, buf); err != nil {
		cl.t.Fatalf("read %q: %v (seen so far: %q)", want, err, cl.seen.String())
	}
	cl.seen.Write(buf)
	if string(buf) != want {
		cl.t.Fatalf("got %q, want %q", buf, want)
	}
}

func (cl *client) readLine() string {
	cl.t.Helper()
	line, err := cl.r.ReadString('\n')
	if err != nil {
		cl.t.Fatalf("read line: %v", err)
	}
	cl.seen.WriteString(line)
	return strings.TrimRight(line, "\r\n")
}

func (cl *client) send(s string) {
	cl.t.Helper()
	if _, err := io.WriteString(cl.c, s); err != nil {
		cl.t.Fatalf("write %q: %v", s, err)
	}
}

func (cl *client) expectClosed() {
	cl.t.Helper()
	if b, err := cl.r.ReadByte(); err == nil {
		cl.t.Fatalf("expected close, got byte %q", b)
	}
}

// loginExisting walks banner + name + password to the first prompt.
func (cl *client) loginExisting(name, password string) {
	cl.t.Helper()
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send(name + "\r\n")
	// Password stage writes no prompt bytes (§5.3 diagram "").
	cl.send(password + "\r\n")
}

func TestSessionExistingAccountLoginLookQuit(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	// The engine is the authority on placement (§4.4): alice's
	// character stands where the state says — the Gate.
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "gate")
	})

	cl, done := dial(t, s)
	cl.loginExisting("alice", "secret")

	// Placed where the character stands: the Gate block, then prompt.
	cl.readExact("The Gate\r\n")
	cl.readExact("You stand at the border.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north, south.\r\n")
	cl.readExact("> ")

	// Prompt re-issued before each read: look re-renders the block.
	cl.send("look\r\n")
	cl.readExact("The Gate\r\n")
	cl.readExact("You stand at the border.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north, south.\r\n")
	cl.readExact("> ")

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
	cl.expectClosed()
}

func TestSessionNewCharacterStartsInExchange(t *testing.T) {
	st := newStubStore()
	st.accounts["bob"] = "pw"
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_bob", "bob", "exchange")
	})

	cl, done := dial(t, s)
	cl.loginExisting("bob", "pw")

	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
}

func TestSessionLoginFailureThreeTriesCloses(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"

	cl, done := dial(t, newTestServer(t, st, nil))
	cl.readExact("Peermoor — the lattice is open.\r\n")

	for tries := 1; tries <= 3; tries++ {
		cl.readExact("name: ")
		cl.send("alice\r\n")
		cl.send("wrong\r\n")
		if tries == 3 {
			break // third failure closes without another message
		}
		cl.readExact("No such account.\r\n")
	}
	<-done
	cl.expectClosed()
}

func TestSessionGuestFlow(t *testing.T) {
	st := newStubStore()
	// No fixture character: §4.12.4's intent creates the guest and
	// the engine names it — the session lands on that character.
	s := newTestServer(t, st, nil)

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("guest\r\n")

	// No password, no new-account prompts, no name prompt: straight
	// to placement (the guest intent answers after its publish).
	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done

	st.mu.Lock()
	created := len(st.created)
	st.mu.Unlock()
	if created != 0 {
		t.Errorf("guest created accounts: %v", st.created)
	}
}

func TestSessionNewAccountFlow(t *testing.T) {
	st := newStubStore()
	// The account is created by the flow; the fixture binds newbie
	// to a character up front (§4.12.1) — the password-confirm flow
	// then resolves the binding and never reaches the name prompt.
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_newbie", "newbie", "exchange")
	})

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")

	// First attempt: password mismatch restarts at the name prompt.
	// Both passwords meet §4.9.6 (the transport refuses short ones
	// before the confirm step — A1).
	cl.readExact("name: ")
	cl.send("newbie\r\n")
	cl.readExact("new account — password: ")
	cl.send("password1\r\n")
	cl.readExact("confirm: ")
	cl.send("password2\r\n") // mismatch

	cl.readExact("name: ")
	cl.send("newbie\r\n")
	cl.readExact("new account — password: ")
	cl.send("password1\r\n")
	cl.readExact("confirm: ")
	cl.send("password1\r\n")

	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done

	st.mu.Lock()
	created := append([]string{}, st.created...)
	st.mu.Unlock()
	if len(created) != 1 || created[0] != "newbie" {
		t.Errorf("created = %v, want [newbie]", created)
	}
}

// syncBuf is a goroutine-safe buffer for draining a connection.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestSessionTakeover(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "exchange")
	})

	// First connection: log in up to its prompt with exact reads…
	srv1, cli1 := net.Pipe()
	done1 := make(chan struct{})
	go s.Session(srv1)

	r1 := bufio.NewReader(cli1)
	readExact := func(want string) {
		buf := make([]byte, len(want))
		if _, err := io.ReadFull(r1, buf); err != nil {
			t.Fatalf("conn1 read %q: %v", want, err)
		}
		if string(buf) != want {
			t.Fatalf("conn1 got %q, want %q", buf, want)
		}
	}
	readExact("Peermoor — the lattice is open.\r\n")
	readExact("name: ")
	if _, err := io.WriteString(cli1, "alice\r\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(cli1, "secret\r\n"); err != nil {
		t.Fatal(err)
	}
	readExact("The Exchange\r\n")
	readExact("You stand in a brick square.\r\n")
	readExact("\r\n")
	readExact("Exits: north.\r\n")
	readExact("> ")

	// …then drain conn1 in the background (single reader from here)
	// so the takeover write never blocks on an unread pipe.
	drain := &syncBuf{}
	go func() {
		_, _ = io.Copy(drain, cli1)
		_ = cli1.Close()
		close(done1)
	}()

	// Second connection, same account: takes over.
	srv2, cli2 := net.Pipe()
	defer cli2.Close()
	_ = cli2.SetDeadline(time.Now().Add(5 * time.Second))
	done2 := make(chan struct{})
	go func() {
		s.Session(srv2)
		close(done2)
	}()
	c2 := &client{t: t, c: cli2, r: bufio.NewReader(cli2)}
	c2.loginExisting("alice", "secret")
	c2.readExact("The Exchange\r\n")
	c2.readExact("You stand in a brick square.\r\n")
	c2.readExact("\r\n")
	c2.readExact("Exits: north.\r\n")
	c2.readExact("> ")

	// The old connection was told and closed.
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(drain.String(), "You have been disconnected.\r\n") {
		if time.Now().After(deadline) {
			t.Fatalf("takeover message never arrived; drained: %q", drain.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-done1:
	case <-time.After(2 * time.Second):
		t.Fatal("old session did not exit after takeover")
	}

	// The new session still works.
	c2.send("quit\r\n")
	c2.readExact("You step out of the lattice.\r\n")
	<-done2
}

func TestSessionStripsControlCharsBeforeStore(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "exchange")
	})

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("a\x00lice\r\n") // NUL stripped → "alice"
	cl.send("secret\r\n")
	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")
	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
}

func TestSessionNoTelnetNegotiation(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "exchange")
	})

	cl, done := dial(t, s)
	cl.loginExisting("alice", "secret")
	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	// IAC DO ECHO (ff fd 01) fed in as text: taken as bytes, never
	// answered — no option negotiation (§5.1). The engine's parser
	// sees an unknown word (F5: transport never parses).
	cl.send("\xff\xfd\x01look\r\n")
	if line := cl.readLine(); line != "You don't know how to do that. Try 'help'." {
		t.Errorf("refusal = %q", line)
	}
	cl.readExact("> ")

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done

	if bytes.Contains(cl.seen.Bytes(), []byte{0xff}) {
		t.Error("output contains IAC bytes — negotiation leaked")
	}
}

// TestSessionNewAccountCreatesCharacter replaces the 023
// TestSessionNoCharacterCloses pin: a brand-new account no longer
// closes for lack of a character — §4.12.3 prompts for the name
// (empty line = the account name) and the session lands in the
// Exchange with the new character bound (§4.12.1).
func TestSessionNewAccountCreatesCharacter(t *testing.T) {
	s, _ := newRealStoreServer(t, nil)

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("newbie\r\n")
	cl.readExact("new account — password: ")
	cl.send("password1\r\n")
	cl.readExact("confirm: ")
	cl.send("password1\r\n")

	// No binding yet (§4.12.3): the name prompt, default in brackets.
	cl.readExact("new character — name [newbie]: ")
	cl.send("\r\n") // empty line accepts the default

	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	// Bound: the published snapshot carries newbie → the new
	// character, named after the account, in the Exchange.
	snap := s.Engine.Published()
	charID := snap.Bindings["newbie"]
	if charID == "" {
		t.Fatal("new account not bound to a character (§4.12.1)")
	}
	if c := snap.Characters[charID]; c.Name != "newbie" || c.Room != "exchange" {
		t.Errorf("character = %+v, want newbie in the exchange", c)
	}

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
	cl.expectClosed()
}

// TestSessionCharacterNameReprompt pins the §4.12.3 re-prompt: an
// invalid name and a taken name each answer with the reason and ask
// again; a free name lands the session (the name travels through to
// the engine — transport does no folding or validation of its own).
func TestSessionCharacterNameReprompt(t *testing.T) {
	s, _ := newRealStoreServer(t, func(_ *store.Store, state *store.State) {
		// A live character already holds "mara" — EqualFold counts
		// it as taken for a new player (she stands elsewhere, so
		// the Exchange block stays exact).
		addCharacter(state, "ch_mara", "mara", "gate")
	})

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("newbie\r\n")
	cl.readExact("new account — password: ")
	cl.send("password1\r\n")
	cl.readExact("confirm: ")
	cl.send("password1\r\n")

	cl.readExact("new character — name [newbie]: ")
	cl.send("1st\r\n") // digit start: §4.12.2 grammar
	cl.readExact("invalid character name\r\n")
	cl.readExact("new character — name [newbie]: ")
	cl.send("mara\r\n") // taken by the fixture character
	cl.readExact("name taken\r\n")
	cl.readExact("new character — name [newbie]: ")
	cl.send("sprocket\r\n")

	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")

	snap := s.Engine.Published()
	charID := snap.Bindings["newbie"]
	if charID == "" {
		t.Fatal("new account not bound to a character (§4.12.1)")
	}
	if c := snap.Characters[charID]; c.Name != "sprocket" {
		t.Errorf("character name = %q, want sprocket", c.Name)
	}

	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
}

// TestSessionCrossTransportSay proves the shared Sink (§4.8): bob's
// WebSocket `say` reaches alice's TEXT session as the renderer's
// third-person line — one event stream, both transports.
func TestSessionCrossTransportSay(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	st.accounts["bob"] = "secret"
	s := newTestServer(t, st, func(state *store.State) {
		addCharacter(state, "ch_alice", "alice", "gate")
		addCharacter(state, "ch_bob", "bob", "gate")
	})

	// alice on the text socket, standing at the Gate with bob.
	cl, _ := dial(t, s)
	cl.loginExisting("alice", "secret")
	cl.readExact("The Gate\r\n")
	cl.readExact("You stand at the border.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north, south.\r\n")
	cl.readExact("Also here: bob.\r\n")
	cl.readExact("> ")

	// bob in the browser on the same server.
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	conn := dialWS(t, ts)
	loginWS(t, conn, "bob", "secret")

	// bob's connect reaches alice's TEXT session — §4.14.3's room
	// audience across transports (the same event stream, §4.8).
	if line := cl.readLine(); line != "bob appears." {
		t.Errorf("alice's line = %q, want %q", line, "bob appears.")
	}

	// bob speaks; his own session gets the event frame and his
	// second-person line (§6.2).
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "say hi"})
	ev := readFrame(t, conn)
	wantKind(t, ev, "event")
	inner, _ := ev["event"].(map[string]any)
	if inner["type"] != "chat.spoken" {
		t.Errorf("event type = %v, want chat.spoken", inner["type"])
	}
	ln := readFrame(t, conn)
	wantKind(t, ln, "lines")
	ls, _ := ln["lines"].([]any)
	if len(ls) != 1 || ls[0] != `You say, "hi"` {
		t.Errorf("bob's lines = %v", ls)
	}

	// alice's text session got the room line from the same event.
	if line := cl.readLine(); line != `bob says, "hi"` {
		t.Errorf("alice's line = %q", line)
	}
}

// newRealStoreServer wires a Server over the REAL store — §4.9.6
// grammar/password validation lives in account.go (the transport runs
// those same validators before the seam, A1), with a running engine
// behind it. The engine runs on the store's OWN state (the §4.4
// production wiring): character creation needs store.Create and
// BindCharacter on the same State. setup (optional) runs after
// Load, before the engine takes the state.
func newRealStoreServer(t *testing.T, setup func(*store.Store, *store.State)) (*Server, *store.Store) {
	t.Helper()
	real := store.New(t.TempDir())
	if err := real.Load(testWorld()); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	state := real.State()
	if setup != nil {
		setup(real, state)
	}
	eng := engine.New(state, testWorld(), event.New(), nil, 1)
	go eng.Run()
	t.Cleanup(func() { _ = eng.Shutdown(2 * time.Second) })
	return New(real, eng), real
}

// wsRealServer serves /ws over a real-store server — the WS half of
// the creation flows needs the shared state too (§4.4).
func wsRealServer(t *testing.T, setup func(*store.Store, *store.State)) (*Server, *store.Store, *httptest.Server) {
	t.Helper()
	s, real := newRealStoreServer(t, setup)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return s, real, ts
}

// TestSessionF8InvalidNewAccountExplains pins §4.9.6 + A1 at the TEXT
// entry point: a refused sign-up tells the player why with the store's
// own words and returns to the name: prompt — never a silent close,
// never "store unavailable" for a validation error, no account created.
func TestSessionF8InvalidNewAccountExplains(t *testing.T) {
	t.Run("short password", func(t *testing.T) {
		s, real := newRealStoreServer(t, nil)
		cl, done := dial(t, s)
		cl.readExact("Peermoor — the lattice is open.\r\n")
		cl.readExact("name: ")
		cl.send("shorty\r\n")
		cl.readExact("new account — password: ")
		cl.send("abc\r\n")
		cl.readExact("password must be at least 8 characters\r\n")
		cl.readExact("name: ") // back at the prompt, connection open
		_ = cl.c.Close()
		<-done

		if n := len(real.State().Accounts); n != 0 {
			t.Errorf("accounts = %d, want 0 (sign-up refused)", n)
		}
	})

	t.Run("bad name", func(t *testing.T) {
		s, real := newRealStoreServer(t, nil)
		cl, done := dial(t, s)
		cl.readExact("Peermoor — the lattice is open.\r\n")
		cl.readExact("name: ")
		cl.send("bad name!\r\n")
		cl.readExact("account name may contain only letters, digits and hyphens, starting with a letter or digit\r\n")
		cl.readExact("name: ") // back at the prompt, connection open
		_ = cl.c.Close()
		<-done

		if n := len(real.State().Accounts); n != 0 {
			t.Errorf("accounts = %d, want 0 (sign-up refused)", n)
		}
	})
}

// TestSessionStoreFailureSaysUnavailable pins A1's other half at the
// TEXT entry point: a genuine store-seam failure on sign-up still says
// "store unavailable" — only then does the connection close (the store
// is down; there is nothing to retry against).
func TestSessionStoreFailureSaysUnavailable(t *testing.T) {
	st := newStubStore()
	st.createErr = errors.New("store: disk on fire")
	s := newTestServer(t, st, nil)

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("newbie\r\n")
	cl.readExact("new account — password: ")
	cl.send("longenough\r\n")
	cl.readExact("confirm: ")
	cl.send("longenough\r\n")
	cl.readExact("store unavailable\r\n")
	cl.expectClosed()
	<-done

	st.mu.Lock()
	created := len(st.created)
	st.mu.Unlock()
	if created != 0 {
		t.Errorf("created = %d, want 0", created)
	}
}

// TestSessionLoginCaseInsensitiveWithRealStore runs the text flow
// against the REAL store: §4.9.6 case canon survives the transport —
// "ALICE" logs into the "alice" account and binds the character.
func TestSessionLoginCaseInsensitiveWithRealStore(t *testing.T) {
	s, _ := newRealStoreServer(t, func(real *store.Store, state *store.State) {
		if err := real.Create("alice", "password1"); err != nil {
			t.Fatalf("store Create: %v", err)
		}
		// §4.12.1: bind the freshly created account (Create wrote
		// the hash) to her character — same record, set pre-boot.
		state.Characters["ch_alice"] = &store.Character{
			ID: "ch_alice", Name: "alice", Room: "exchange",
			HP: 30, MaxHP: 30, Level: 1,
		}
		state.Accounts["alice"].Character = "ch_alice"
	})

	cl, done := dial(t, s)
	cl.readExact("Peermoor — the lattice is open.\r\n")
	cl.readExact("name: ")
	cl.send("ALICE\r\n")
	cl.send("password1\r\n")
	cl.readExact("The Exchange\r\n")
	cl.readExact("You stand in a brick square.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: north.\r\n")
	cl.readExact("> ")
	cl.send("quit\r\n")
	cl.readExact("You step out of the lattice.\r\n")
	<-done
}

// --- promptOrClosed (task 044: the quit-path re-prompt race) ----------------

// A prompt blocks on the unbuffered connection until the client
// reads; on quit nobody reads any more. The sink's Close follows the
// quit line's enqueue on another goroutine, so the loop's
// check-then-prompt could pass a beat early and wedge forever
// (observed: TestSessionNewAccountFlow hung under -race + parallel
// packages, log 043). The re-prompt must end when the sink closes.
func TestPromptOrClosedEndsWhenSinkCloses(t *testing.T) {
	srv, cli := net.Pipe()
	defer srv.Close()
	defer cli.Close() // never read: Prompt stays blocked
	w := newWriter(srv)
	sink := engine.NewSink(4)

	go func() {
		time.Sleep(50 * time.Millisecond)
		sink.Close()
	}()

	type result struct {
		closed bool
		err    error
	}
	res := make(chan result, 1)
	go func() {
		closed, err := promptOrClosed(w, "> ", sink)
		res <- result{closed, err}
	}()

	select {
	case r := <-res:
		if r.err != nil {
			t.Errorf("err = %v, want nil (the sink ends it, not the write)", r.err)
		}
		if !r.closed {
			t.Error("closed = false, want true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("promptOrClosed wedged although the sink closed")
	}
}

// The ordinary path is untouched: the client reads, the prompt
// completes, no error, sink reported open — the loop would carry on.
func TestPromptOrClosedCompletesWhenClientReads(t *testing.T) {
	srv, cli := net.Pipe()
	defer srv.Close()
	w := newWriter(srv)
	sink := engine.NewSink(4)

	go func() {
		buf := make([]byte, len("> "))
		_, _ = io.ReadFull(cli, buf) // consume the prompt
		_ = cli.Close()
	}()

	closed, err := promptOrClosed(w, "> ", sink)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if closed {
		t.Error("closed = true, want false (prompt delivered)")
	}
}

// TestSessionTCPPlainNoANSI pins T19 item 5: the text port renders
// the same world — placement with its Also-here line, a look block and
// the combat lines of an opened fight — with zero escape bytes on the
// wire. The prose gets through complete; no colour rides along.
func TestSessionTCPPlainNoANSI(t *testing.T) {
	w := testWorld()
	w.Chartypes = []content.Chartype{
		{ID: "tramp", Name: "a road-tramp", Description: "d", HP: 10, Damage: 2, Room: "spur"},
	}
	st := newStubStore()
	st.accounts["alice"] = "secret"
	state := testState()
	addCharacter(state, "ch_alice", "alice", "spur")
	eng := engine.New(state, w, event.New(), nil, 1)
	go eng.Run()
	t.Cleanup(func() { _ = eng.Shutdown(2 * time.Second) })
	s := New(st, eng)

	cl, done := dial(t, s)
	cl.loginExisting("alice", "secret")

	// Placement block, occupancy line included — plain strings only.
	cl.readExact("The Spur\r\n")
	cl.readExact("You stand on open ground.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: south.\r\n")
	cl.readExact("Also here: a road-tramp.\r\n")
	cl.readExact("> ")

	// A look re-renders the block on this port, still plain.
	cl.send("look\r\n")
	cl.readExact("The Spur\r\n")
	cl.readExact("You stand on open ground.\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: south.\r\n")
	cl.readExact("Also here: a road-tramp.\r\n")
	cl.readExact("> ")

	// Open a fight: the combat line reaches the text port as prose
	// (retaliation lines may interleave — scan for the open line).
	cl.send("attack a road-tramp\r\n")
	attack := ""
	for i := 0; i < 8; i++ {
		if line := cl.readLine(); strings.Contains(line, "You start clearing a road-tramp.") {
			attack = line
			break
		}
	}
	if attack == "" {
		t.Fatalf("never saw the open-fight line (seen so far: %q)", cl.seen.String())
	}

	cl.send("quit\r\n")
	quit := false
	for i := 0; i < 12; i++ {
		if line := cl.readLine(); strings.Contains(line, "You step out of the lattice.") {
			quit = true
			break
		}
	}
	if !quit {
		t.Fatalf("never saw the quit line (seen so far: %q)", cl.seen.String())
	}
	<-done
	// Drain whatever the engine still pushed before the close.
	if rest, err := io.ReadAll(cl.r); err == nil {
		cl.seen.Write(rest)
	}

	// Item 5: zero escape bytes anywhere on the wire …
	if bytes.ContainsRune(cl.seen.Bytes(), '\x1b') {
		t.Errorf("ANSI escape byte in TCP output: %q", cl.seen.String())
	}
	// … while the world's prose — occupancy, look and combat — got
	// through byte-complete.
	for _, want := range []string{
		"Also here: a road-tramp.\r\n",
		"You start clearing a road-tramp.\r\n",
	} {
		if !strings.Contains(cl.seen.String(), want) {
			t.Errorf("TCP output missing %q (seen: %q)", want, cl.seen.String())
		}
	}
}
