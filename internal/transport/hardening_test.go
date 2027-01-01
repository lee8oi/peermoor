package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	ws "github.com/lee8oi/websockets"
)

// --- T17 pre-hosting limits -----------------------------------------------

// TestWSLoginAttemptCap pins T17 item 2: at most maxLoginFails
// (5) failed login attempts per connection. Each of the first four
// refusals leaves the connection open for a retry; the fifth sends
// its refusal line and then closes — a sixth attempt is never
// processed into an answer.
func TestWSLoginAttemptCap(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn := dialWS(t, ts)
	wrong := map[string]any{"kind": "login", "name": "alice", "password": "wrong"}
	for i := 1; i < maxLoginFails; i++ {
		sendFrame(t, conn, wrong)
		m := readFrame(t, conn)
		wantKind(t, m, "error")
		if m["text"] != "No such account." {
			t.Errorf("attempt %d: error text = %v", i, m["text"])
		}
	}
	// The 5th: the refusal line goes out, then the close.
	sendFrame(t, conn, wrong)
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "No such account." {
		t.Errorf("5th attempt: error text = %v", m["text"])
	}
	// The connection is gone. The write may itself fail (the close
	// already landed); either way the server must answer nothing —
	// a data frame back means the 6th attempt was processed.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_ = conn.WriteMessage(ws.TextMessage,
		[]byte(`{"kind":"login","name":"alice","password":"wrong"}`))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("6th login attempt was answered, want a closed connection")
	}
}

// TestWSLoginCapSparesEstablished pins the cap's other halves:
// attempts UNDER the cap never block a later correct login, and an
// established session is unaffected — a login envelope after
// establish is a plain protocol error that does not feed the
// counter, and input keeps flowing.
func TestWSLoginCapSparesEstablished(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	_, ts := wsTestServer(t, st, aliceAt("gate"))

	conn := dialWS(t, ts)
	for i := 1; i < maxLoginFails; i++ {
		sendFrame(t, conn, map[string]any{"kind": "login", "name": "alice", "password": "wrong"})
		m := readFrame(t, conn)
		wantKind(t, m, "error")
	}
	// Under the cap the connection still logs in for real.
	welcome, _, _ := loginWS(t, conn, "alice", "secret")
	wantKind(t, welcome, "welcome")

	// Established: a stray login envelope is a protocol error — it
	// does NOT count, close, or disturb the session.
	sendFrame(t, conn, map[string]any{"kind": "login", "name": "alice", "password": "wrong"})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "protocol error" {
		t.Errorf("post-establish login: error text = %v", m["text"])
	}
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
	m = readFrame(t, conn)
	wantKind(t, m, "lines")
}

// dialRetry dials until success or the deadline — the per-IP slot is
// released when the SERVER notices the close, so the retry waits out
// that handoff instead of sleeping a fixed guess.
func dialRetry(t *testing.T, url string) (*ws.Conn, error) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		c, err := ws.ClientDial(url, 2*time.Second)
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestWSIPConnCap pins T17 item 3: at most maxConnsPerIP (20) open
// /ws connections per remote IP at the accept path. The 21st is
// refused with a plain HTTP 429 before any upgrade; closing one
// releases its slot; and a full churn (close everything, refill)
// proves no slot leaks — with a leak the last refill dial could
// never succeed — while the cap still holds afterwards.
func TestWSIPConnCap(t *testing.T) {
	st := newStubStore()
	_, ts := wsTestServer(t, st, nil)
	base := wsURL(ts.URL)

	open := make([]*ws.Conn, 0, maxConnsPerIP)
	t.Cleanup(func() {
		for _, c := range open {
			_ = c.Close()
		}
	})

	// The full cap upgrades, one by one.
	for i := 0; i < maxConnsPerIP; i++ {
		c, err := ws.ClientDial(base, 2*time.Second)
		if err != nil {
			t.Fatalf("dial %d of %d: %v", i+1, maxConnsPerIP, err)
		}
		open = append(open, c)
	}
	// Over the cap: refused, 429, no upgrade.
	if c, err := ws.ClientDial(base, 2*time.Second); err == nil {
		_ = c.Close()
		t.Fatalf("dial %d succeeded, want the 429 refusal", maxConnsPerIP+1)
	} else if !strings.Contains(err.Error(), "429") {
		t.Errorf("err = %v, want the 429 refusal", err)
	}

	// Release on close: one closed slot takes a fresh connection.
	last := open[len(open)-1]
	open = open[:len(open)-1]
	_ = last.Close()
	c, err := dialRetry(t, base)
	if err != nil {
		t.Fatalf("slot not released after close: %v", err)
	}
	open = append(open, c)

	// Churn: close them all, refill to the cap. A leaked slot makes
	// the final dial fail forever.
	for _, c := range open {
		_ = c.Close()
	}
	open = open[:0]
	for i := 0; i < maxConnsPerIP; i++ {
		c, err := dialRetry(t, base)
		if err != nil {
			t.Fatalf("post-churn dial %d of %d: %v (a slot leaked?)", i+1, maxConnsPerIP, err)
		}
		open = append(open, c)
	}
	// The cap is still enforced after the churn.
	if c, err := ws.ClientDial(base, 2*time.Second); err == nil {
		_ = c.Close()
		t.Fatal("post-churn dial over the cap succeeded, want 429")
	} else if !strings.Contains(err.Error(), "429") {
		t.Errorf("err = %v, want the 429 refusal", err)
	}
}

// TestWSInputRateLimit pins T17 item 4 end to end: five input lines
// pass, the sixth is answered exactly "Slow down." as an ERROR
// message — the session stays open — and the limiter recovers when
// the window slides. The clock is injected before the server exists,
// so the test never sleeps on the window.
func TestWSInputRateLimit(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	s := newTestServer(t, st, aliceAt("gate"))

	// Injected clock (T17 seam): set before httptest starts, so
	// every handler goroutine sees it only through this mutex.
	var mu sync.Mutex
	now := int64(1_000_000_000)
	s.now = func() int64 {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now += int64(d)
		mu.Unlock()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	conn := dialWS(t, ts)
	loginWS(t, conn, "alice", "secret")

	for i := 1; i <= maxInputRate; i++ {
		sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
		m := readFrame(t, conn)
		wantKind(t, m, "lines")
	}
	// The extra line: the exact string, as an error — not a close.
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
	m := readFrame(t, conn)
	wantKind(t, m, "error")
	if m["text"] != "Slow down." {
		t.Errorf("text = %q, want the exact \"Slow down.\"", m["text"])
	}
	// Window slides → the same input is accepted again, proving the
	// session survived the refusal (the round trip needs a live
	// connection) and the limiter resets.
	advance(inputWindow)
	sendFrame(t, conn, map[string]any{"kind": "input", "line": "look"})
	m = readFrame(t, conn)
	wantKind(t, m, "lines")
}

// TestInputLimiterSlides drives the limiter directly with synthetic
// timestamps — the ring semantics with no clock and no sleep: five
// accept, a sixth inside the window is refused and NOT recorded, the
// window slides exactly one accepted line later, and the fresh ring
// is still capped.
func TestInputLimiterSlides(t *testing.T) {
	var l inputLimiter
	base := int64(1_000_000_000)
	w := int64(inputWindow)

	for i := 0; i < maxInputRate; i++ {
		if !l.allow(base + int64(i)) {
			t.Fatalf("line %d of the first window: refused, want accepted", i+1)
		}
	}
	if l.allow(base + w - 1) {
		t.Error("6th line inside the window: passed, want refused")
	}
	if !l.allow(base + w) {
		t.Error("line one window after the oldest accepted: refused, want accepted")
	}
	// The ring now holds base+w and base+1..4 — the cap still
	// bites: those five expire one per nanosecond of their original
	// spacing, so the next five pass, then refusal resumes.
	for i := 1; i < maxInputRate; i++ {
		if !l.allow(base + w + int64(i)) {
			t.Fatalf("slide-phase line %d: refused, want accepted", i+1)
		}
	}
	if l.allow(base + w + int64(maxInputRate)) {
		t.Error("line past the fresh ring of five: passed, want refused")
	}
}
