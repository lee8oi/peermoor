package transport

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	ws "github.com/lee8oi/websockets"
)

// originFixture is wsTestServer with the production wiring's
// allowlist: LocalOrigins of the listener the test serves on.
func originFixture(t *testing.T) (*Server, string) {
	t.Helper()
	st := newStubStore()
	s, ts := wsTestServer(t, st, aliceAt("gate"))
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse ts URL: %v", err)
	}
	s.SetOrigins(LocalOrigins(u.Host)...)
	return s, ts.URL
}

func wsURL(httpURL string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http") + "/ws"
}

// The same-origin browser path: the page at the served origin dials
// back with that exact Origin — both loopback forms must upgrade.
func TestWSOriginAllowedSameOrigin(t *testing.T) {
	_, base := originFixture(t)
	for _, origin := range []string{
		"http://127.0.0.1:" + portOf(t, base),
		"http://localhost:" + portOf(t, base),
	} {
		conn, err := ws.ClientDial(wsURL(base), 2*time.Second, ws.Origin(origin))
		if err != nil {
			t.Errorf("dial with Origin %s: %v, want upgrade", origin, err)
			continue
		}
		_ = conn.Close()
	}
}

// A foreign Origin is refused with 403 and no upgrade.
func TestWSOriginDenied(t *testing.T) {
	_, base := originFixture(t)
	_, err := ws.ClientDial(wsURL(base), 2*time.Second, ws.Origin("http://evil.example"))
	if err == nil {
		t.Fatal("dial with foreign Origin: want failure, got a connection")
	}
	if !strings.Contains(err.Error(), "403") {
		t.Errorf("err = %v, want the 403 refusal", err)
	}
}

// A missing Origin still upgrades — non-browser clients (the Go
// test client, the module's own dial paths) send none.
func TestWSOriginMissingAllowed(t *testing.T) {
	_, base := originFixture(t)
	conn, err := ws.ClientDial(wsURL(base), 2*time.Second)
	if err != nil {
		t.Fatalf("dial without Origin: %v, want upgrade", err)
	}
	_ = conn.Close()
}

// More than one Origin header line is 403 before any matching —
// even when every listed value would otherwise be allowed.
func TestWSOriginRepeatedHeader(t *testing.T) {
	_, base := originFixture(t)
	port := portOf(t, base)
	code := rawWSHandshake(t, base, []string{
		"http://127.0.0.1:" + port,
		"http://localhost:" + port,
	})
	if code != 403 {
		t.Errorf("status = %d, want 403 for repeated Origin", code)
	}
}

// With no allowlist configured the check is off: any Origin passes
// (the pre-053 behaviour every existing WS test relies on).
func TestWSOriginUnsetUnchanged(t *testing.T) {
	st := newStubStore()
	_, ts := wsTestServer(t, st, aliceAt("gate"))
	conn, err := ws.ClientDial(wsURL(ts.URL), 2*time.Second, ws.Origin("http://evil.example"))
	if err != nil {
		t.Fatalf("dial without an allowlist: %v, want the unchanged behaviour", err)
	}
	_ = conn.Close()
}

// The allowlist shape is pinned: loopback forms with addr's port.
func TestLocalOrigins(t *testing.T) {
	got := LocalOrigins("127.0.0.1:8080")
	want := []string{"http://127.0.0.1:8080", "http://localhost:8080"}
	if len(got) != len(want) {
		t.Fatalf("LocalOrigins = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("LocalOrigins[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := LocalOrigins("no-port"); got != nil {
		t.Errorf("addr without a port = %v, want nil (no allowlist)", got)
	}
}

// portOf pulls the port out of an http://host:port test-server URL.
func portOf(t *testing.T, httpURL string) string {
	t.Helper()
	u, err := url.Parse(httpURL)
	if err != nil {
		t.Fatalf("parse %q: %v", httpURL, err)
	}
	_, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("split %q: %v", u.Host, err)
	}
	return port
}

// rawWSHandshake performs a hand-rolled upgrade request carrying
// one Origin header line per entry and returns the status code —
// the only way to send MORE THAN ONE Origin (the client option
// sends at most one).
func rawWSHandshake(t *testing.T, httpURL string, origins []string) int {
	t.Helper()
	u, err := url.Parse(httpURL)
	if err != nil {
		t.Fatalf("parse %q: %v", httpURL, err)
	}
	nc, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatalf("dial %s: %v", u.Host, err)
	}
	defer nc.Close()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	var b strings.Builder
	fmt.Fprintf(&b, "GET /ws HTTP/1.1\r\nHost: %s\r\n"+
		"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n",
		u.Host, key)
	for _, o := range origins {
		fmt.Fprintf(&b, "Origin: %s\r\n", o)
	}
	b.WriteString("\r\n")
	if _, err := nc.Write([]byte(b.String())); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	_ = nc.SetReadDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(nc).ReadString('\n')
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		t.Fatalf("status line = %q", line)
	}
	code, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatalf("status code in %q: %v", line, err)
	}
	return code
}
