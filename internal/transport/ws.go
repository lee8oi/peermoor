package transport

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
	ws "github.com/lee8oi/websockets"
)

const (
	wsMaxMessage  = 16 << 10 // §6.1 read cap
	wsPingDefault = 30 * time.Second
	wsIdleDefault = 2 * wsPingDefault  // two missed pongs → close (§6.1)
	tokenTTL      = 7 * 24 * time.Hour // §6.3 sliding expiry

	// T17 pre-hosting limits: maxLoginFails failed login attempts
	// per /ws connection (the 5th refusal line is sent, then the
	// connection closes); maxConnsPerIP open /ws connections per
	// remote IP; maxInputRate input lines per inputWindow per
	// session — extras answered "Slow down.", never a close.
	maxLoginFails = 5
	maxConnsPerIP = 20
	maxInputRate  = 5
	inputWindow   = time.Second
)

// --- envelopes (§6.2) ----------------------------------------------------

// inEnvelope is any client → server frame. Character is the optional
// §4.12.3 login field: the new character's name (absent = the
// account name); attach and guest never carry it.
type inEnvelope struct {
	Kind      string `json:"kind"`
	Token     string `json:"token,omitempty"`
	Name      string `json:"name,omitempty"`
	Password  string `json:"password,omitempty"`
	Character string `json:"character,omitempty"`
	Line      string `json:"line,omitempty"`
}

type welcomeMsg struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Token   string `json:"token"`
	Resumed bool   `json:"resumed"`
}

type linesMsg struct {
	Kind  string   `json:"kind"`
	Lines []string `json:"lines"`
	// Spans (T19): optional per-line name highlights — Spans[i]
	// annotates Lines[i] with character offsets into that line's
	// final text and its C9 kind. Omitted when no line carries one;
	// a client that ignores the field renders the same plain lines.
	Spans [][]render.Span `json:"spans,omitempty"`
}

type eventMsg struct {
	Kind  string       `json:"kind"`
	Event *event.Event `json:"event"`
}

// stateMsg carries the observer's visible state. Affordances are
// computed server-side (§6.9); the client only renders them.
type stateMsg struct {
	Kind        string       `json:"kind"`
	Room        string       `json:"room"`
	Title       string       `json:"title"`
	HP          int          `json:"hp"`
	MaxHP       int          `json:"max_hp"`
	Level       int          `json:"level"`
	XP          int          `json:"xp"`
	XPNext      int          `json:"xp_next"`
	Marks       int          `json:"marks"`
	Affordances []Affordance `json:"affordances"`
}

// Affordance is the {verb, arg, label} triple of §3.4, plus the
// optional T10/C9 character kind on room-character chips
// (hostile|npc|player) — the chip icons key on it client-side (and
// T12's colours will too). omitempty keeps every non-character entry
// on the exact §3.4 shape.
type Affordance struct {
	Verb  string `json:"verb"`
	Arg   string `json:"arg"`
	Label string `json:"label"`
	Kind  string `json:"kind,omitempty"`
}

// C9 character kinds on the chip payload (T10) — the shared render
// vocabulary (T19): snapshot classification, line spans and chips all
// speak these same strings.
const (
	kindHostile = render.KindHostile
	kindNPC     = render.KindNPC
	kindPlayer  = render.KindPlayer
)

// mapMsg carries the character's known rooms for the browser HUD map
// (§6.2): a server→client envelope like state/refusal — NOT a §2.4
// event (the event count stays 30), push-only, no client→server
// counterpart. Sent once after state on connect and re-sent whole
// whenever the known set grows (browser-hud GAP 2).
type mapMsg struct {
	Kind  string    `json:"kind"`
	Rooms []mapRoom `json:"rooms"`
}

// mapRoom is one known room: id, integer grid cell, kind and the
// announced exits only (direction → target room id).
type mapRoom struct {
	ID    string            `json:"id"`
	X     int               `json:"x"`
	Y     int               `json:"y"`
	Kind  string            `json:"kind"`
	Exits map[string]string `json:"exits"`
}

type refusalMsg struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// errorMsg is protocol-level only (§6.2); refusals never travel here.
type errorMsg struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// nameResultMsg is the login card's pre-login name probe reply (T15):
// one bool about existence only — nothing else about the account.
type nameResultMsg struct {
	Kind   string `json:"kind"`
	Exists bool   `json:"exists"`
}

// --- resume tokens (§6.3, §4.4) ------------------------------------------

// TokenEntry is the server-side record behind a resume token.
// Expiry is the sliding deadline (§6.3); Attached is runtime-only
// (§4.4) and never persisted. Room records where the session stood
// when issued — attach does NOT trust it for placement: the engine's
// Connect is the authority (F4 vs §4.4, flagged).
type TokenEntry struct {
	Account  string
	Room     string
	Expiry   time.Time
	Attached bool
}

// Tokens maps opaque resume tokens to live session records (§6.3).
type Tokens interface {
	// Issue registers token for account/room, replacing any earlier
	// token for that account, with a fresh sliding expiry.
	Issue(token, account, room string, ttl time.Duration)
	// Lookup validates token (known and unexpired), refreshes the
	// sliding expiry, and returns a copy of its entry.
	Lookup(token string, ttl time.Duration) (TokenEntry, bool)
	// SetAttached marks the token's entry attached or free (§6.3: a
	// second attach is allowed only after the first connection closes).
	SetAttached(token string, attached bool)
	// Revoke drops token.
	Revoke(token string)
}

// TokenStore is the persisted-token seam (§4.2, §4.4): an account's
// resume tokens by hash — the raw token never reaches it. *store.Store
// implements it.
type TokenStore interface {
	// Tokens returns the account's stored token entries.
	Tokens(account string) []store.TokenEntry
	// SetTokens replaces the account's token entries.
	SetTokens(account string, toks []store.TokenEntry) error
	// TokenByHash resolves a token hash to its account and entry.
	TokenByHash(hash string) (account string, entry store.TokenEntry, ok bool)
}

// --- in-memory Tokens (default) -------------------------------------------

// memoryTokens is the in-memory Tokens: the server keeps token →
// session (§6.3), one live token per account, nothing on disk.
type memoryTokens struct {
	mu        sync.Mutex
	byToken   map[string]*TokenEntry
	byAccount map[string]string
}

func newMemoryTokens() *memoryTokens {
	return &memoryTokens{
		byToken:   map[string]*TokenEntry{},
		byAccount: map[string]string{},
	}
}

func (m *memoryTokens) Issue(token, account, room string, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.byAccount[account]; ok && old != token {
		delete(m.byToken, old) // a fresh login replaces the old token
	}
	m.byToken[token] = &TokenEntry{
		Account: account,
		Room:    room,
		Expiry:  time.Now().Add(ttl),
	}
	m.byAccount[account] = token
}

func (m *memoryTokens) Lookup(token string, ttl time.Duration) (TokenEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.byToken[token]
	if !ok {
		return TokenEntry{}, false
	}
	if time.Now().After(rec.Expiry) {
		m.drop(token, rec)
		return TokenEntry{}, false
	}
	rec.Expiry = time.Now().Add(ttl) // sliding refresh (§6.3)
	return *rec, true
}

func (m *memoryTokens) SetAttached(token string, attached bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.byToken[token]; ok {
		rec.Attached = attached
	}
}

func (m *memoryTokens) Revoke(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.byToken[token]; ok {
		m.drop(token, rec)
	}
}

func (m *memoryTokens) drop(token string, rec *TokenEntry) {
	delete(m.byToken, token)
	if acc, ok := m.byAccount[rec.Account]; ok && acc == token {
		delete(m.byAccount, rec.Account)
	}
}

// --- persisted Tokens (§4.2, §4.4) ----------------------------------------

// storeTokens persists resume tokens through the account store: the
// raw token is hashed (SHA-256) before it leaves, the expiry rides
// on the stored entry (wall clock, §4.9), and Attached stays
// runtime-only in memory. Writes mark the store dirty — the engine's
// next Save persists them (§4.5); a write failure leaves the token
// usable for this process and merely unpersisted.
type storeTokens struct {
	mu       sync.Mutex
	persist  TokenStore
	attached map[string]bool // token → attached (runtime only)
}

func newStoreTokens(p TokenStore) *storeTokens {
	return &storeTokens{persist: p, attached: map[string]bool{}}
}

// hashToken is the stored form of an opaque resume token (§4.2: the
// raw token is never written).
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (st *storeTokens) Issue(token, account, room string, ttl time.Duration) {
	st.mu.Lock()
	defer st.mu.Unlock()
	// One live token per account (§6.3): a fresh login replaces.
	_ = st.persist.SetTokens(account, []store.TokenEntry{
		{Hash: hashToken(token), Expiry: time.Now().Add(ttl)},
	})
}

func (st *storeTokens) Lookup(token string, ttl time.Duration) (TokenEntry, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	h := hashToken(token)
	account, entry, ok := st.persist.TokenByHash(h)
	if !ok {
		return TokenEntry{}, false
	}
	if time.Now().After(entry.Expiry) {
		st.dropHash(account, h) // expired: remove it (§6.3)
		return TokenEntry{}, false
	}
	// Sliding refresh (§6.3): one entry per account, new deadline.
	refreshed := store.TokenEntry{Hash: h, Expiry: time.Now().Add(ttl)}
	_ = st.persist.SetTokens(account, []store.TokenEntry{refreshed})
	return TokenEntry{
		Account:  account,
		Expiry:   refreshed.Expiry,
		Attached: st.attached[token],
	}, true
}

func (st *storeTokens) SetAttached(token string, attached bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.attached[token] = attached
}

func (st *storeTokens) Revoke(token string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	h := hashToken(token)
	account, _, ok := st.persist.TokenByHash(h)
	if !ok {
		return
	}
	st.dropHash(account, h)
}

// dropHash removes one hash from its account's set and forgets the
// runtime attached flag. Callers hold st.mu.
func (st *storeTokens) dropHash(account, hash string) {
	toks := st.persist.Tokens(account)
	keep := make([]store.TokenEntry, 0, len(toks))
	for _, t := range toks {
		if t.Hash != hash {
			keep = append(keep, t)
		}
	}
	_ = st.persist.SetTokens(account, keep)
	for tok := range st.attached {
		if hashToken(tok) == hash {
			delete(st.attached, tok)
		}
	}
}

// newResumeToken returns a cryptographically random, opaque token
// (§6.3): 32 bytes, URL-safe base64.
func newResumeToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// --- the /ws session (§6.1–§6.3) -----------------------------------------

// wsConn is one attached browser session on one connection.
type wsConn struct {
	conn     *ws.Conn
	charID   string
	obs      render.Observer
	token    string // resume token this connection attached/issued
	sess     *liveSession
	sink     *engine.Sink // the session's FIFO (§4.8)
	state    stateMsg     // last state frame sent (§6.2 resend rule)
	mapFrame mapMsg       // last map frame sent (§6.2 growth re-send)
	input    inputLimiter // this session's input rate (T17 item 4)
}

// inputLimiter bounds one session's input rate (T17 item 4): at most
// maxInputRate accepted lines per inputWindow, extras answered
// "Slow down." on the wsInput path. A ring of the last accepted
// receive times; a REFUSED line is not recorded, so the window
// slides forward on accepted lines alone and a burst over the cap
// recovers one window after its fifth accepted line.
type inputLimiter struct {
	times [maxInputRate]int64 // unix nanos of accepted lines
	n     int                 // filled slots (grows to maxInputRate)
	next  int                 // ring slot of the oldest accepted time
}

// allow reports whether a line received at now (unix nanos) passes.
func (l *inputLimiter) allow(now int64) bool {
	if l.n < maxInputRate {
		l.times[l.n] = now
		l.n++
		return true
	}
	if now-l.times[l.next] < int64(inputWindow) {
		return false
	}
	l.times[l.next] = now
	l.next = (l.next + 1) % maxInputRate
	return true
}

// ipConns counts open /ws connections per remote IP (T17 item 3):
// at most maxConnsPerIP per address. The map deletes a key at zero
// so a churned IP leaves no residue.
type ipConns struct {
	mu sync.Mutex
	m  map[string]int
}

// acquire takes one slot for ip; false when the IP is at the cap.
func (c *ipConns) acquire(ip string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]int{}
	}
	if c.m[ip] >= maxConnsPerIP {
		return false
	}
	c.m[ip]++
	return true
}

// release returns one slot for ip (the connection's close).
func (c *ipConns) release(ip string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch n := c.m[ip]; {
	case n <= 1:
		delete(c.m, ip)
	default:
		c.m[ip] = n - 1
	}
}

// remoteIP is the IP half of a RemoteAddr ("host:port"); an address
// that will not split is taken as-is (defensive — never empty-keyed
// beyond what the net layer hands us).
func remoteIP(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// SetOrigins installs the browser Origin allowlist for /ws (§6.1 —
// cross-site WebSocket hijacking defence, RFC 6455 §10.2). The
// websockets option is constructed HERE, once: an invalid entry
// panics at setup (startup), never on a request — the module's rule.
// Call it before serving; an empty list leaves origin checking off
// (behaviour unchanged). CheckOrigin is deliberately unused: it
// would win over AllowOrigins.
func (s *Server) SetOrigins(origins ...string) {
	if len(origins) == 0 {
		s.originOpt = nil
		return
	}
	s.originOpt = ws.AllowOrigins(origins...)
}

// LocalOrigins returns the same-origin browser origins for a page
// served from addr (host:port): the two loopback forms with addr's
// port — exactly what the embedded page sends back to /ws on the
// dev listener (§6.1, web/app.js dials location.host). An addr with
// no usable port yields nil (no allowlist → checking stays off).
// http only: the TLS/production origin belongs to the VPS task.
func LocalOrigins(addr string) []string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return nil
	}
	return []string{
		"http://127.0.0.1:" + port,
		"http://localhost:" + port,
	}
}

// HandleWS upgrades r to a WebSocket (§6.1) and runs one browser
// session: envelope dispatch, resume tokens, keepalive.
func (s *Server) HandleWS(w http.ResponseWriter, r *http.Request) {
	// Per-IP connection cap (T17 item 3): counted at the accept
	// path, BEFORE the upgrade. Over the cap the upgrade is refused
	// with a plain HTTP 429 line — pre-session there is no WS frame
	// to carry an error, and refusing costs no session machinery.
	// The slot is released when this handler returns, i.e. on the
	// connection's close — every exit path, no leaks.
	ip := remoteIP(r.RemoteAddr)
	if !s.ipConns.acquire(ip) {
		http.Error(w, "too many connections", http.StatusTooManyRequests)
		return
	}
	defer s.ipConns.release(ip)

	// Options are assembled per request from prebuilt values; the
	// AllowOrigins option itself was constructed once in SetOrigins.
	opts := []ws.Option{ws.MaxReadMessage(wsMaxMessage)}
	if s.originOpt != nil {
		opts = append(opts, s.originOpt)
	}
	conn, err := ws.Upgrade(w, r, opts...)
	if err != nil {
		return
	}
	defer conn.Close()
	s.serveWS(conn)
}

func (s *Server) serveWS(conn *ws.Conn) {
	if s.Engine == nil {
		return
	}
	// Keepalive (§6.1): ping every 30 s; each pong (or ping) pushes
	// the read deadline out by idle — two missed pongs expire it and
	// the session ends.
	idle := s.idleTimeout()
	_ = conn.SetReadDeadline(time.Now().Add(idle))
	conn.SetIdleRefresh(idle)

	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(s.pingInterval())
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if err := conn.Ping(); err != nil {
					return
				}
			}
		}
	}()

	var wc *wsConn
	// Failed login attempts on THIS connection (T17 item 2). It
	// lives here, not on wsConn: wsConn only exists once a login
	// establishes, while the counter must span the pre-login
	// attempts. Established sessions never touch it — a login
	// envelope arriving after establish is a protocol error below.
	var loginFails int
	defer func() {
		if wc != nil {
			s.detachWS(wc)
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var in inEnvelope
		if err := json.Unmarshal(data, &in); err != nil {
			_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
			continue
		}
		switch in.Kind {
		case "attach":
			if wc != nil {
				_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
				continue
			}
			wc = s.wsAttach(conn, &in)
		case "login":
			if wc != nil {
				_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
				continue
			}
			wc = s.wsLogin(conn, &in, &loginFails)
		case "guest":
			if wc != nil {
				_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
				continue
			}
			wc = s.wsGuest(conn)
		case "namecheck":
			if wc != nil {
				_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
				continue
			}
			s.wsNameCheck(conn, &in)
		case "input":
			if wc == nil {
				_ = wsSend(conn, errorMsg{Kind: "error", Text: "not logged in"})
				continue
			}
			s.wsInput(&in, wc)
		default:
			_ = wsSend(conn, errorMsg{Kind: "error", Text: "protocol error"})
		}
	}
}

// wsLogin verifies an existing account (or creates one on first use —
// the §6.2 login envelope still carries no confirm step: the browser
// card gates sign-up behind the client-side confirm field, revealed
// by the wsNameCheck probe, and the first password IS the
// confirmation) and establishes the session.
//
// fails counts this connection's failed attempts (T17 item 2). Every
// login-path REFUSAL counts — wrong password, validation refusals on
// account and character create, the malformed login name — and the
// 5th sends its line then closes the connection. Not counted:
// "store unavailable" (a server-side fault the client cannot retry
// its way out of) and the engine-stopped path (already closes). Pure
// protocol errors OUTSIDE this function (bad JSON, unknown kinds,
// envelopes after establish) are not login attempts and never count.
func (s *Server) wsLogin(conn *ws.Conn, in *inEnvelope, fails *int) *wsConn {
	// refuse sends one login-path refusal, counts it, and applies
	// the per-connection cap: on the 5th failure the refusal line
	// goes out first, then the connection closes — the 6th attempt
	// is never read.
	refuse := func(text string) *wsConn {
		_ = wsSend(conn, errorMsg{Kind: "error", Text: text})
		*fails++
		if *fails >= maxLoginFails {
			_ = conn.Close()
		}
		return nil
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || strings.EqualFold(name, "guest") {
		return refuse("protocol error")
	}
	// A1 (T03): a refused sign-up answers with the store's own
	// validation words; the connection stays open for a retry and
	// "store unavailable" is reserved for real store-seam failures.
	if _, err := store.CanonicaliseAccount(name); err != nil {
		return refuse(err.Error())
	}
	exists, err := s.Store.Exists(name)
	if err != nil {
		_ = wsSend(conn, errorMsg{Kind: "error", Text: "store unavailable"})
		return nil
	}
	if !exists {
		if err := store.ValidatePassword(in.Password); err != nil {
			return refuse(err.Error())
		}
		if err := s.Store.Create(name, in.Password); err != nil {
			// Validated above: a Create refusal here is a real
			// store failure (A1).
			_ = wsSend(conn, errorMsg{Kind: "error", Text: "store unavailable"})
			return nil
		}
	} else {
		ok, err := s.Store.Authenticate(name, in.Password)
		if err != nil {
			_ = wsSend(conn, errorMsg{Kind: "error", Text: "store unavailable"})
			return nil
		}
		if !ok {
			return refuse("No such account.")
		}
	}
	// §4.9.6 case canon (F8): the session speaks the canonical name —
	// takeover key, welcome and character lookup all agree.
	account := canonicalAccount(name)
	charID, charName, refusal, ok := s.resolveCharacter(account, in.Character)
	if !ok {
		if refusal != "" {
			return refuse(refusal) // §4.12.2 — counts (T17)
		}
		_ = conn.Close() // engine stopped — like a Connect miss
		return nil
	}
	return s.wsEstablish(conn, account, charID, charName, false, "", false)
}

// wsNameCheck answers the login card's debounced pre-login name probe
// (T15): exists tells the client whether the typed name is already an
// account — the confirm field stays hidden and the submit path is the
// unchanged login envelope — or is new, which reveals it. One bool and
// no account detail; a store failure answers exists:false (the login
// path itself surfaces "store unavailable" if it is real). The login
// envelope and every login refusal are untouched.
func (s *Server) wsNameCheck(conn *ws.Conn, in *inEnvelope) {
	exists := false
	if name := strings.TrimSpace(in.Name); name != "" {
		if ok, err := s.Store.Exists(name); err == nil {
			exists = ok
		}
	}
	_ = wsSend(conn, nameResultMsg{Kind: "nameresult", Exists: exists})
}

// wsGuest starts a guest session (§5.3 naming, no password): the
// engine's §4.12.4 intent creates the ephemeral character and names
// it — no transport-side name generation (the 020-era seam is gone).
func (s *Server) wsGuest(conn *ws.Conn) *wsConn {
	charID, name := s.Engine.CreateGuest()
	if charID == "" {
		_ = conn.Close() // engine stopped — like a Connect miss
		return nil
	}
	return s.wsEstablish(conn, name, charID, name, false, "", true)
}

// resolveCharacter runs §4.12.6 for a browser session: the account's
// bound character, or — none — a new one created under wanted ("" =
// the account name, §4.12.3). A §4.12.2 refusal comes back verbatim
// for the error frame; ok==false with an empty refusal means the
// engine stopped (or the account vanished) and the session ends the
// way a Connect miss does.
func (s *Server) resolveCharacter(account, wanted string) (charID, charName, refusal string, ok bool) {
	if ch, found := s.Engine.Source().CharacterByAccount(account); found {
		return ch.ID, ch.Name, "", true
	}
	if wanted == "" {
		wanted = account
	}
	id, refusal := s.Engine.CreateCharacter(account, wanted)
	if refusal != "" {
		return "", "", refusal, false
	}
	if id == "" {
		return "", "", "", false
	}
	// Reply-after-publish (026): the character and its stored name
	// are already in the published snapshot.
	c, found := s.Engine.Published().Characters[id]
	if !found {
		return "", "", "", false // defensive — must be there
	}
	return id, c.Name, "", true
}

// characterFailure ends a login whose character could not be
// resolved: a §4.12.2 refusal answers an error frame and leaves the
// connection open — the client shows the login card again (§4.12.3);
// anything else (engine stopped) closes the connection like a Connect
// miss.
func (s *Server) characterFailure(conn *ws.Conn, refusal string) *wsConn {
	if refusal != "" {
		_ = wsSend(conn, errorMsg{Kind: "error", Text: refusal})
		return nil
	}
	_ = conn.Close()
	return nil
}

// wsAttach resumes a session from its token (§6.3): validate, refuse
// while the first connection still holds it, then establish on the
// SAME token (expiry already refreshed by Lookup). Placement comes
// from the engine's Connect, never from the token record (F4 vs
// §4.4, flagged).
func (s *Server) wsAttach(conn *ws.Conn, in *inEnvelope) *wsConn {
	entry, ok := s.tokens().Lookup(in.Token, tokenTTL)
	if !ok {
		_ = wsSend(conn, errorMsg{Kind: "error", Text: "session expired"})
		return nil
	}
	if entry.Attached {
		_ = wsSend(conn, errorMsg{Kind: "error", Text: "session in use"})
		return nil
	}
	// A resume always resolves a character (§4.12.6 — no path closes
	// for lack of one); a token's account normally has its binding
	// already, so creation here is the defensive default name.
	charID, charName, refusal, ok := s.resolveCharacter(entry.Account, "")
	if !ok {
		return s.characterFailure(conn, refusal)
	}
	return s.wsEstablish(conn, entry.Account, charID, charName, true, in.Token, false)
}

// wsEstablish runs the §6.2 sequence for a session whose character is
// already resolved (§4.12.6): takeover, subscribe, Connect — then
// welcome, lines (room block), state. account is the takeover key;
// token=="" means issue a new one, otherwise the caller's token is
// kept (attach). guest==true (the wsGuest path) skips issuance and
// attach entirely: a guest record dies with its connection, so a
// guest resume token could never resolve — the welcome carries an
// empty token and nothing enters the token store.
func (s *Server) wsEstablish(conn *ws.Conn, account, charID, charName string, resumed bool, token string, guest bool) *wsConn {
	obs := render.Observer{ID: charID, Name: charName} // F1: the character

	// Takeover rule §5.1 — the same map the text transport uses.
	sess := s.takeover(account, func() {
		_ = wsSend(conn, linesMsg{Kind: "lines", Lines: []string{"You have been disconnected."}})
		_ = conn.Close()
	})
	sink := engine.NewSink(sinkBuf)
	s.Engine.Subscribe(charID, sink)
	// The §4.12.6 failure path before the connection is live: free
	// what the takeover registered and drop the sink.
	cleanup := func() {
		if s.release(sess) {
			s.Engine.Disconnect(charID)
		}
		s.Engine.Unsubscribe(sink)
		sink.Close()
	}
	room, lines, ok := s.Engine.Connect(charID)
	if !ok {
		cleanup()
		_ = conn.Close()
		return nil
	}

	if token == "" && !guest {
		tok, err := newResumeToken()
		if err != nil {
			_ = wsSend(conn, errorMsg{Kind: "error", Text: "store unavailable"})
			cleanup()
			return nil
		}
		token = tok
		s.tokens().Issue(token, account, room, tokenTTL)
	}
	if token != "" {
		s.tokens().SetAttached(token, true)
	}

	wc := &wsConn{
		conn:   conn,
		charID: charID,
		obs:    obs,
		token:  token,
		sess:   sess,
		sink:   sink,
	}
	wc.state = s.stateMsg(charID, obs)
	wc.mapFrame = s.mapMsg(charID)

	_ = wsSend(conn, welcomeMsg{Kind: "welcome", Name: account, Token: token, Resumed: resumed})
	// §6.2 order stands; the lines frame carries the engine's §5.5
	// placement lines (block + glass in an exchange) — the transport
	// no longer renders the block itself. The map frame follows
	// state: welcome → lines → state → map (browser-hud GAP 2).
	// T19: the frame carries Also-here spans alongside the text.
	_ = wsSend(conn, s.sessionLines(charID, lines))
	_ = wsSend(conn, wc.state)
	_ = wsSend(conn, wc.mapFrame)

	go s.drainWS(wc)
	return wc
}

// wsInput queues one input line with the engine (§4.8). The
// transport neither parses nor resolves (F5, F6): the drain goroutine
// delivers the outcome frames.
//
// T17 item 4: the session's limiter allows maxInputRate lines per
// inputWindow; an extra line is answered {"kind":"error","text":
// "Slow down."} — an error message, NOT a close — and never reaches
// the engine. The clock is injectable so tests never sleep.
func (s *Server) wsInput(in *inEnvelope, wc *wsConn) {
	if !wc.input.allow(s.nowNano()) {
		_ = wsSend(wc.conn, errorMsg{Kind: "error", Text: "Slow down."})
		return
	}
	line := string(sanitize([]byte(in.Line)))
	s.Engine.SubmitLine(wc.sink, line)
}

// nowNano is the input-limiter clock in unix nanos: the injected
// test seam when set, the wall clock otherwise.
func (s *Server) nowNano() int64 {
	if s.now != nil {
		return s.now()
	}
	return time.Now().UnixNano()
}

// drainWS pushes the session's Sink to the browser (§4.8): refusal
// frames, response lines verbatim, event frames plus the renderer's
// lines for them — and a state frame whenever the observer's visible
// state changes (§6.2). The sink closing — quit, overflow or engine
// shutdown — ends the connection after the buffered items are
// delivered.
func (s *Server) drainWS(wc *wsConn) {
	defer wc.conn.Close()
	for it := range wc.sink.C() {
		switch {
		case it.Refusal != "":
			_ = wsSend(wc.conn, refusalMsg{Kind: "refusal", Text: it.Refusal})
		case len(it.Lines) > 0:
			_ = wsSend(wc.conn, s.sessionLines(wc.charID, it.Lines))
		case it.Event != nil:
			_ = wsSend(wc.conn, eventMsg{Kind: "event", Event: it.Event})
			view := engine.RenderView(s.Engine.Published())
			if lines := render.Lines(*it.Event, wc.obs, view); len(lines) > 0 {
				_ = wsSend(wc.conn, linesMsg{
					Kind: "lines", Lines: lines,
					Spans: render.EventSpans(*it.Event, wc.obs, view, lines),
				})
			}
		}
		// §6.2: re-send state when room/numbers/affordances changed.
		// A StateOnly item (the silent regen state-wake) falls
		// through the switch above with nothing written and lands
		// here — this recheck is the wake's whole purpose.
		next := s.stateMsg(wc.charID, wc.obs)
		if !reflect.DeepEqual(next, wc.state) {
			_ = wsSend(wc.conn, next)
			wc.state = next
		}
		// §6.2 (browser-hud GAP 2): re-send the WHOLE map frame when
		// the known set grew — same DeepEqual pattern as state. A
		// known-room re-entry changes nothing and sends nothing.
		nextMap := s.mapMsg(wc.charID)
		if !reflect.DeepEqual(nextMap, wc.mapFrame) {
			_ = wsSend(wc.conn, nextMap)
			wc.mapFrame = nextMap
		}
	}
}

// sessionLines builds the `lines` frame for engine session lines
// (placement, look and arrival blocks — §4.8 Items carrying Lines):
// the text verbatim, plus T19 spans for any Also-here line in it,
// matched against the observer's room occupants (their kinds ride the
// snapshot's CharKind). WS only — the text port writes the same lines
// with no attachment (item 5). A frame with no Also-here line ships
// no spans field at all.
func (s *Server) sessionLines(charID string, lines []string) linesMsg {
	msg := linesMsg{Kind: "lines", Lines: lines}
	snap := s.Engine.Published()
	if snap == nil || len(lines) == 0 {
		return msg
	}
	room := ""
	if c, ok := snap.Characters[charID]; ok {
		room = c.Room
	}
	if room == "" {
		return msg
	}
	chars := engine.RenderView(snap).Characters(room)
	var spans [][]render.Span
	for i, line := range lines {
		sp := render.AlsoHereSpans(line, chars)
		if len(sp) == 0 {
			continue
		}
		if spans == nil {
			spans = make([][]render.Span, len(lines))
		}
		spans[i] = sp
	}
	msg.Spans = spans
	return msg
}

// --- registration, state, affordances ------------------------------------

// detachWS runs when a browser connection closes: free the token for
// the next attach (§6.3 — the token survives, only the attachment
// ends), release the account if this session still owns it, and drop
// the sink so the drain goroutine exits.
func (s *Server) detachWS(wc *wsConn) {
	if wc.token != "" {
		s.tokens().SetAttached(wc.token, false)
	}
	if wc.sess != nil && s.release(wc.sess) {
		s.Engine.Disconnect(wc.charID)
	}
	s.Engine.Unsubscribe(wc.sink)
	wc.sink.Close()
}

// stateMsg assembles the §6.2 state envelope from the published
// snapshot: the character's current room and numbers — the engine is
// the authority on both (§4.4) — and the server-side affordances
// (§6.9).
func (s *Server) stateMsg(charID string, obs render.Observer) stateMsg {
	raw := s.Engine.Published()
	view := engine.RenderView(raw)
	room := ""
	if raw != nil {
		if c, ok := raw.Characters[charID]; ok {
			room = c.Room
		}
	}
	m := stateMsg{Kind: "state", Room: room, Affordances: []Affordance{}}
	if room != "" {
		if name, _, _, ok := view.Room(room); ok && name != "" {
			m.Title = name
		} else {
			m.Title = room
		}
	}
	st := s.Engine.Source().Status(charID)
	m.HP = st.HP
	m.MaxHP = st.MaxHP
	m.Level = st.Level
	m.XP = st.XP
	m.XPNext = st.NextXP
	m.Marks = st.Marks
	m.Affordances = s.affordances(room, obs)
	return m
}

// mapMsg assembles the §6.2 map envelope: the engine's runtime known
// set for charID (visited ∪ current — the current room is always
// included, browser-hud §5) with each room's id/x/y/kind and
// announced exits from the published snapshot's content rooms (§7.2).
// Nil-safe by construction: a room missing from the snapshot or
// carrying no coordinates (content rule 13 refuses them at Load; this
// is belt-and-braces) is skipped rather than emitted as null. The
// plain-text transport never sees this frame (GATE 2).
func (s *Server) mapMsg(charID string) mapMsg {
	m := mapMsg{Kind: "map", Rooms: []mapRoom{}}
	snap := s.Engine.Published()
	if snap == nil {
		return m
	}
	known := s.Engine.KnownRooms(charID)
	if c, ok := snap.Characters[charID]; ok && c.Room != "" && !slices.Contains(known, c.Room) {
		known = append(known, c.Room)
	}
	slices.Sort(known)
	for _, id := range known {
		r, ok := snap.Rooms[id]
		if !ok || r.X == nil || r.Y == nil {
			continue // unknown or unplaceable room: no frame entry
		}
		exits := map[string]string{}
		for _, x := range r.Exits {
			if x.State == content.Announced {
				exits[string(x.Direction)] = x.Target
			}
		}
		m.Rooms = append(m.Rooms, mapRoom{
			ID: id, X: *r.X, Y: *r.Y, Kind: string(r.Kind), Exits: exits,
		})
	}
	return m
}

// affordances computes the §3.4 triples server-side for the browser
// chips (§6.9, T10/§6.4 L4): row 1 context first — announced exits
// (N,S,E,W, label carrying the C9-style arrow), each other room
// character as exactly ONE chip whose verb is the kind default —
// hostile `clear <name>` (S1's canonical verb; the kind gate means
// `clear` still only ever reaches hostiles), peaceful npc
// `talk <name>` (kind-based, so EVERY npc qualifies including
// dialogue-less ones such as the broker — the existing no-dialogue
// refusal answers that send), player `look <name>` — labelled with
// the C9 icon + name (⚔/●/@), then each ground item (`▣ name`) and
// an exchange-kind room's place features (`▤ broker` → list,
// `▤ glass` → look glass) — then the always-available set last,
// relabelled `pack`/`me` (T10: labels are not commands; the sends
// stay inventory/status). The `more` chip is client-built (T10): it
// is not a verb and never appears here. web/app.js is display-only:
// it renders the verb/label the server sends and builds the send
// from the triple, so the payload shape needs no client change.
func (s *Server) affordances(room string, obs render.Observer) []Affordance {
	out := []Affordance{}
	if room != "" {
		snap := s.Engine.Published()
		view := engine.RenderView(snap)
		if _, _, exits, ok := view.Room(room); ok {
			for _, d := range render.SortDirections(exits) {
				out = append(out, Affordance{Verb: "go", Arg: d, Label: "→ " + d})
			}
		}
		for _, c := range view.Characters(room) {
			if sameObserver(c, obs) {
				continue
			}
			kind := charKind(snap, c.ID)
			// One chip per character: the kind-default verb IS the
			// chip, so no duplicate look/attack/talk pairs remain.
			// The verb follows the C9 kind alone (T12/T10 gating:
			// `clear` only ever for hostiles, `talk` only ever for
			// peaceful npcs, `look` for players).
			verb := "look"
			switch kind {
			case kindHostile:
				verb = "clear"
			case kindNPC:
				verb = "talk"
			}
			out = append(out, Affordance{
				Verb: verb, Arg: c.Name,
				Label: chipIcon(kind) + " " + c.Name, Kind: kind,
			})
		}
		for _, g := range view.Ground(room) {
			out = append(out, Affordance{Verb: "get", Arg: g, Label: "▣ " + g})
		}
		// Place features of an exchange-kind room (T10) — the same
		// room-kind key the engine's brokerHere/glassLines use.
		if snap != nil {
			if r, ok := snap.Rooms[room]; ok && r.Kind == content.KindExchange {
				out = append(out, Affordance{Verb: "list", Label: "▤ broker"})
				out = append(out, Affordance{Verb: "look", Arg: "glass", Label: "▤ glass"})
			}
		}
	}
	return append(out,
		Affordance{Verb: "look", Label: "look"},
		Affordance{Verb: "inventory", Label: "pack"},
		Affordance{Verb: "status", Label: "me"},
		Affordance{Verb: "help", Label: "help"},
	)
}

// charKind classifies a room character for the chip payload (C9) via
// the snapshot's exact-C9 CharKind (T19): a player (empty chartype,
// §4.2), a hostile (chart damage > 0 or aggressive — C9's own rule,
// the chartype fields the snapshot now carries), or a peaceful npc.
// This SUPERSEDES the T10 MaxHP>0 proxy: a hp>0 damage-0 non-
// aggressive chart now reads npc, as C9 words it (the proxy's noted
// over-report case); every shipped chart classifies identically under
// both rules. Unknown ids keep the npc fallback.
func charKind(snap *engine.Snapshot, id string) string {
	return snap.CharKind(id)
}

// chipIcon is the C9 chip icon for a character kind: hostile ⚔,
// npc ●, player @ (C9 supersedes the older ●-for-players wording).
func chipIcon(kind string) string {
	switch kind {
	case kindHostile:
		return "⚔"
	case kindPlayer:
		return "@"
	default:
		return "●"
	}
}

// sameObserver mirrors render's observer-exclusion rule (id when both
// sides have one, else display name).
func sameObserver(c render.Character, obs render.Observer) bool {
	if obs.ID != "" && c.ID != "" {
		return c.ID == obs.ID
	}
	return obs.Name != "" && c.Name == obs.Name
}

// wsSend marshals one envelope as a single JSON text frame.
func wsSend(conn *ws.Conn, msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return conn.WriteMessage(ws.TextMessage, data)
}
