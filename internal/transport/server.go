package transport

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
	ws "github.com/lee8oi/websockets"
)

// Store is the account seam (§4.4): accounts only — Exists,
// Authenticate, Create. Characters and placement belong to the engine
// via Connect(charID); Position is gone (§4.4, F4).
type Store interface {
	// Exists reports whether an account name is taken.
	Exists(name string) (bool, error)
	// Authenticate verifies a password against an existing account.
	Authenticate(name, password string) (bool, error)
	// Create registers a new account with the given password.
	Create(name, password string) error
}

// sinkBuf bounds each session's FIFO (§4.5): a session that stops
// reading gets its sink closed instead of blocking the tick.
const sinkBuf = 64

// silentPrompt is how long the text session waits for a response to
// its last line before re-issuing the prompt anyway — the engine
// answers within a tick (100 ms), but a handler may legitimately
// produce no output at all (a silent no-op), and the human still
// needs their prompt back.
const silentPrompt = 500 * time.Millisecond

// Server runs the session layer for both transports (§5 text, §6
// browser): one connection = one session; a second login on the same
// account takes over (§5.1). Every session owns one engine Sink
// (§4.8) — input goes in with SubmitLine, everything the player sees
// comes back out of the sink. Neither transport parses, resolves or
// dispatches (F5, F6).
type Server struct {
	Store Store
	// Engine is the world: characters, verbs, the published
	// snapshot. Required — a session with no engine ends at once.
	Engine *engine.Engine

	// Tokens maps resume tokens to live session records (§6.3).
	// nil → in-memory default; TokenPersist adds account-persisted
	// tokens on top (§4.4 — cmd wires the store here).
	Tokens       Tokens
	TokenPersist TokenStore

	mu       sync.Mutex
	sessions map[string]*liveSession

	// Keepalive overrides for tests; zero → §6.1 defaults.
	pingEvery time.Duration
	idleAfter time.Duration

	// originOpt is the prebuilt /ws Origin allowlist option (§6.1,
	// RFC 6455 §10.2). The websockets module validates AllowOrigins
	// AT CONSTRUCTION — an invalid entry must panic at setup, never
	// on a request — so the option is built once by SetOrigins and
	// only appended here. nil = no origin check configured.
	originOpt ws.Option

	// ipConns counts open /ws connections per remote IP (T17 item 3):
	// at most maxConnsPerIP each; HandleWS acquires before the
	// upgrade and releases when it returns — the connection's close.
	ipConns ipConns

	// now is the per-session input-limiter clock in unix nanos (T17
	// item 4); nil → time.Now. A test seam so the rate window never
	// sleeps.
	now func() int64
}

// liveSession is a logged-in session registered for takeover.
type liveSession struct {
	account string
	// disconnect tells the session "You have been disconnected." and
	// closes it — the §5.1 takeover rule, shared by both transports.
	disconnect func()
}

// New returns a Server over the account store and the world engine —
// the one construction path; cmd wires both (§4.4 seams).
func New(store Store, eng *engine.Engine) *Server {
	return &Server{
		Store:    store,
		Engine:   eng,
		sessions: map[string]*liveSession{},
	}
}

// Serve accepts connections on ln until it fails, running one
// session goroutine per connection.
func (s *Server) Serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.Session(conn)
	}
}

// Session runs one connection's §5.3 flow from banner to close.
// Exported so tests can drive it over net.Pipe.
func (s *Server) Session(conn net.Conn) {
	defer conn.Close()
	if s.Engine == nil {
		return
	}

	r := newLineReader(conn)
	w := newWriter(conn)

	if err := w.Line("Peermoor — the lattice is open."); err != nil {
		return
	}

	account, guest := s.login(r, w)
	if account == "" && !guest {
		return // closed or failed
	}

	// §4.12.6: the session's character — the account's binding, or
	// a new one created at login (§4.12.3's name prompt; §4.12.4's
	// guest intent). No path closes for lack of a character.
	var charID, chName string
	if guest {
		id, name := s.Engine.CreateGuest()
		if id == "" {
			return // engine stopped — like a Connect miss
		}
		// The session runs on the guest character (F1): the engine
		// names it, and that name keys the takeover slot too.
		charID, chName, account = id, name, name
	} else if ch, ok := s.Engine.Source().CharacterByAccount(account); ok {
		charID, chName = ch.ID, ch.Name
	} else {
		id, name, ok := s.promptCharacter(r, w, account)
		if !ok {
			return
		}
		charID, chName = id, name
	}

	// Register for takeover (§5.1), bind one sink to the character —
	// the shared FIFO both transports drain (§4.8) — then Connect
	// (§4.12.6's order): the engine is the only authority on where
	// it stands (§4.4).
	sess := s.takeover(account, func() {
		_ = w.Line("You have been disconnected.")
		_ = conn.Close()
	})
	sink := engine.NewSink(sinkBuf)
	s.Engine.Subscribe(charID, sink)
	defer func() {
		if s.release(sess) {
			s.Engine.Disconnect(charID)
		}
		s.Engine.Unsubscribe(sink)
		sink.Close()
	}()
	_, lines, ok := s.Engine.Connect(charID)
	if !ok {
		return // engine stopped; the deferred cleanup runs
	}

	obs := render.Observer{ID: charID, Name: chName} // F1: the character

	// On success: the engine's §5.5 placement lines — the block,
	// with the glass in an exchange-kind room — then the prompt
	// (§5.3). The transport no longer renders the block itself.
	_ = w.Lines(lines)
	s.promptLoop(r, w, sink, obs)
}

// promptCharacter runs the §4.12.3 name prompt for an authenticated
// account with no binding: `new character — name [<account>]: ` — an
// empty line accepts the account name; an invalid or taken name
// (§4.12.2) writes the reason and prompts again. ok==false means give
// up: EOF, a write error, or the engine stopped — the session ends
// the way a Connect miss does.
func (s *Server) promptCharacter(r *lineReader, w *writer, account string) (charID, name string, ok bool) {
	for {
		if err := w.Prompt(fmt.Sprintf("new character — name [%s]: ", account)); err != nil {
			return "", "", false
		}
		line, err := r.ReadLine()
		if err != nil {
			return "", "", false
		}
		want := strings.TrimSpace(line)
		if want == "" {
			want = account // empty line accepts the default (§4.12.3)
		}
		id, refusal := s.Engine.CreateCharacter(account, want)
		if refusal != "" {
			if err := w.Line(refusal); err != nil {
				return "", "", false
			}
			continue // re-prompt with the reason (§4.12.3)
		}
		if id == "" {
			return "", "", false // engine stopped — like a Connect miss
		}
		// Reply-after-publish (026): the new character and its
		// stored name are already in the published snapshot.
		c, found := s.Engine.Published().Characters[id]
		if !found {
			return "", "", false // defensive — must be there
		}
		return id, c.Name, true
	}
}

// promptOrClosed writes prompt unless sink closes first. A prompt
// blocks on the session's unbuffered connection until the client
// reads, and on quit nobody reads any more — so the write runs beside
// a select on Closed() and a closed sink always wins the race
// (task 044: the loop's check-then-prompt could pass a beat before
// the engine's Close landed and wedge forever). The abandoned write
// is released by Session's deferred conn close. Reports whether the
// sink closed; a write error is returned as-is.
func promptOrClosed(w *writer, prompt string, sink *engine.Sink) (closed bool, err error) {
	prompted := make(chan error, 1)
	go func() { prompted <- w.Prompt(prompt) }()
	select {
	case err := <-prompted:
		return false, err
	case <-sink.Closed():
		return true, nil
	}
}

// promptLoop is the logged-in text session (§4.8): one reader
// goroutine feeds input lines to the engine; this loop drains the
// session's Sink and writes whatever comes back — events rendered
// with §5.4's renderer from the published snapshot, response lines
// verbatim, refusals as their one line. The prompt is re-issued
// before each read (§5.2): exactly one is outstanding while waiting
// for input, so the next appears after the response to the last line
// (or after silentPrompt when a line produced nothing at all).
//
// A response can span the commit: the drain enqueues the inline
// Lines (and marks the sink, engine-side) while the events and the
// §5.5 arrival block land at the commit — so while the mark stands
// the loop must NOT prompt (the prompt/afterPush race: a "> " here
// would split "You go <dir>." from its block). The engine's
// TurnDone signal fires after the commit's last enqueue; the loop
// drains everything the signal covers, then prompts through
// promptOrClosed (task 044's guard stays). Inline turns — look,
// refusal, help — are never marked and keep prompting immediately
// on the wrote && pending path with no added latency.
func (s *Server) promptLoop(r *lineReader, w *writer, sink *engine.Sink, obs render.Observer) {
	// The reader feeds lines until the connection dies; done frees it
	// if it is blocked on a send when this loop has already exited.
	done := make(chan struct{})
	defer close(done)
	lines := make(chan string)
	go func() {
		defer close(lines)
		for {
			line, err := r.ReadLine()
			if err != nil {
				return
			}
			select {
			case lines <- line:
			case <-done:
				return
			}
		}
	}()

	if err := w.Prompt("> "); err != nil {
		return
	}
	pending := false
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return // the connection went away
			}
			// Drop a turn-complete signal left over from the
			// previous turn: its delivery was already prompted, and
			// a stale wake after this line could prompt ahead of
			// this line's own response. The fire's flag-clear and
			// signal share the sink mutex, so any signal still in
			// the buffer by now belongs to an earlier turn.
			select {
			case <-sink.TurnDone():
			default:
			}
			s.Engine.SubmitLine(sink, line)
			pending = true

		case it, ok := <-sink.C():
			if !ok {
				return // quit, overflow or shutdown ends the session
			}
			wrote, err := writeSinkItem(w, it, obs, s.Engine)
			if err != nil {
				return
			}
			// Commit turn: events and the §5.5 block for this
			// response are still to land — wait for TurnDone
			// instead of prompting (the race this suppresses: an
			// empty drain here is a gap, not the end of the
			// response). pending stays true; the signal case
			// prompts after draining the rest.
			if sink.CommitPending() {
				continue
			}
			// Not a commit turn (inline look/refusal/help — prompt
			// with no added latency), or its commit has fully
			// landed: drain whatever the channel holds now — the
			// read comes AFTER the mark check, so a commit that
			// finished mid-decision cannot leave items unwritten —
			// then one response, one prompt. A silent item (the
			// actor's view of session.connected, §4.14.3) never
			// burns an outstanding input.
			for more := true; more; {
				select {
				case it2, ok2 := <-sink.C():
					if !ok2 {
						return // quit closed the sink mid-burst
					}
					w2, err2 := writeSinkItem(w, it2, obs, s.Engine)
					if err2 != nil {
						return
					}
					wrote = wrote || w2
				default:
					more = false
				}
			}
			// Quit delivers its line and closes the sink (§5.3):
			// end before re-prompting.
			select {
			case <-sink.Closed():
				return
			default:
			}
			if wrote && pending {
				pending = false
				// The check above can pass a beat before the
				// engine's Close lands (the quit line's enqueue
				// precedes it on another goroutine): prompt beside
				// Closed() so that interleaving ends the session
				// instead of wedging the loop on the unbuffered
				// connection (task 044).
				closed, err := promptOrClosed(w, "> ", sink)
				if err != nil || closed {
					return
				}
			}

		case <-sink.TurnDone():
			// The commit that marked this turn has enqueued
			// everything (events first, the block last): the signal
			// fires after the last enqueue, so draining here writes
			// the full remainder in FIFO order before the prompt.
			for more := true; more; {
				select {
				case it2, ok2 := <-sink.C():
					if !ok2 {
						return // quit closed the sink mid-burst
					}
					if _, err := writeSinkItem(w, it2, obs, s.Engine); err != nil {
						return
					}
				default:
					more = false
				}
			}
			select {
			case <-sink.Closed():
				return
			default:
			}
			// A newer marked turn (a pipelined submit drained again
			// before this wake) waits for its own signal instead.
			if sink.CommitPending() {
				continue
			}
			// Prompt whenever a read is outstanding — even when the
			// turn's events rendered nothing, the input still owes
			// its prompt back.
			if pending {
				pending = false
				closed, err := promptOrClosed(w, "> ", sink)
				if err != nil || closed {
					return
				}
			}

		case <-time.After(silentPrompt):
			// Never prompt while a commit turn is mid-flight — its
			// TurnDone is imminent; keep pending for that wake.
			if pending && !sink.CommitPending() {
				pending = false
				if err := w.Prompt("> "); err != nil {
					return
				}
			}
		}
	}
}

// writeSinkItem writes one engine item to a text session: a refusal
// is one line to this session only; response lines travel verbatim;
// an event renders through §5.4 from the published snapshot. It
// reports whether it wrote anything — a silent render (the actor's
// "—" view of session.connected, §5.6, and the StateOnly regen
// state-wake) writes nothing and must not consume an outstanding
// input's prompt.
func writeSinkItem(w *writer, it engine.Item, obs render.Observer, eng *engine.Engine) (bool, error) {
	switch {
	case it.Refusal != "":
		return true, w.Line(it.Refusal)
	case len(it.Lines) > 0:
		return true, w.Lines(it.Lines)
	case it.Event != nil:
		lines := render.Lines(*it.Event, obs, engine.RenderView(eng.Published()))
		return len(lines) > 0, w.Lines(lines)
	}
	return false, nil
}

// login runs the §5.3 login flow. It returns the account name and a
// guest flag: guest sessions return no account name — the engine's
// §4.12.4 intent creates and names the character. An empty account
// with guest false means give up (failure, EOF).
//
// Interpretation notes (§5.3's diagram is terse): the password stage
// writes no prompt bytes (the diagram's ""), input is never echoed,
// a wrong password on an existing account answers "No such account."
// and restarts at the name prompt, three failures close the
// connection, and a password mismatch in the new-account flow
// restarts silently at the name prompt.
func (s *Server) login(r *lineReader, w *writer) (account string, guest bool) {
	tries := 0
	for {
		if err := w.Prompt("name: "); err != nil {
			return "", false
		}
		name, err := r.ReadLine()
		if err != nil {
			return "", false
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if strings.EqualFold(name, "guest") {
			return "", true
		}
		// A1 (T03): a refused sign-up always tells the player why —
		// §4.9.6 validation refusals answer with the store's own
		// words and re-prompt at name:, never a silent close and
		// never "store unavailable".
		if _, err := store.CanonicaliseAccount(name); err != nil {
			if w.Line(err.Error()) != nil {
				return "", false
			}
			continue
		}

		exists, err := s.Store.Exists(name)
		if err != nil {
			_ = w.Line("store unavailable") // real store failure (A1)
			return "", false
		}
		if !exists {
			// New account: password + confirm; mismatch restarts.
			if err := w.Prompt("new account — password: "); err != nil {
				return "", false
			}
			pw1, err := r.ReadLine()
			if err != nil {
				return "", false
			}
			// A1 (T03): refuse a bad password before the confirm
			// step — the player is told why and returns to name:.
			if err := store.ValidatePassword(pw1); err != nil {
				if w.Line(err.Error()) != nil {
					return "", false
				}
				continue
			}
			if err := w.Prompt("confirm: "); err != nil {
				return "", false
			}
			pw2, err := r.ReadLine()
			if err != nil {
				return "", false
			}
			if pw1 != pw2 {
				continue // mismatch restarts the prompt (§5.3)
			}
			if err := s.Store.Create(name, pw1); err != nil {
				// Validated above: a Create refusal here is a real
				// store failure (A1) — say so, never close silently.
				_ = w.Line("store unavailable")
				return "", false
			}
			return canonicalAccount(name), false
		}

		// Existing account: password read with no prompt line and no
		// echo (the server never echoes input).
		pw, err := r.ReadLine()
		if err != nil {
			return "", false
		}
		ok, err := s.Store.Authenticate(name, pw)
		if err != nil {
			_ = w.Line("store unavailable") // real store failure (A1)
			return "", false
		}
		if ok {
			return canonicalAccount(name), false
		}
		tries++
		if tries >= 3 {
			return "", false // three failures then close
		}
		if err := w.Line("No such account."); err != nil {
			return "", false
		}
	}
}

// canonicalAccount returns the §4.9.6 canonical form of an account
// name the store has already accepted — the session, its takeover key
// and the character lookup all speak canonical, so "ALICE" and
// "alice" are one account everywhere downstream.
func canonicalAccount(name string) string {
	if c, err := store.CanonicaliseAccount(name); err == nil {
		return c
	}
	return name // unreachable for accepted names; defensive
}

// takeover registers a live session for account and disconnects any
// previous one — the §5.1 rule, shared with the browser transport.
func (s *Server) takeover(account string, disconnect func()) *liveSession {
	sess := &liveSession{account: account, disconnect: disconnect}
	s.mu.Lock()
	old := s.sessions[account]
	s.sessions[account] = sess
	s.mu.Unlock()
	if old != nil && old.disconnect != nil {
		old.disconnect()
	}
	return sess
}

// release unregisters sess, but only if it is still the live session
// for its account (a takeover may have replaced it). It reports
// whether it was: the caller disconnects the character only when the
// session still owned it, so a replaced session never takes the new
// one's character offline.
func (s *Server) release(sess *liveSession) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions[sess.account] == sess {
		delete(s.sessions, sess.account)
		return true
	}
	return false
}

// tokens lazily installs the resume-token map (§6.3): account-
// persisted when TokenStore is wired, in-memory otherwise.
func (s *Server) tokens() Tokens {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Tokens == nil {
		if s.TokenPersist != nil {
			s.Tokens = newStoreTokens(s.TokenPersist)
		} else {
			s.Tokens = newMemoryTokens()
		}
	}
	return s.Tokens
}

func (s *Server) pingInterval() time.Duration {
	if s.pingEvery > 0 {
		return s.pingEvery
	}
	return wsPingDefault
}

func (s *Server) idleTimeout() time.Duration {
	if s.idleAfter > 0 {
		return s.idleAfter
	}
	return wsIdleDefault
}
