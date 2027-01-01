package main

import (
	"bytes"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	ws "github.com/lee8oi/websockets"
)

func runCmd(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestValidateShippedContent(t *testing.T) {
	// The real content/ dir, relative to this package's directory.
	code, stdout, stderr := runCmd("validate", filepath.Join("..", "..", "content"))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if !strings.HasPrefix(stdout, "valid: ") {
		t.Errorf("stdout = %q, want a valid: confirmation", stdout)
	}
}

func TestValidateBrokenFixture(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"realms.json":    "[]",
		"chartypes.json": "[]",
		"channels.json":  "[]",
		"quests.json":    "[]",
		"rooms.json": `[
 {"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[],"flags":{"safe":true}},
 {"id":"x","name":"X","kind":"town","description":"d","x":1,"y":1,"exits":[]}
]`,
		"itemtypes.json": `[{"id":"t","name":"t","description":"d","value":-1}]`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	code, stdout, stderr := runCmd("validate", dir)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on failure", stdout)
	}

	// Every error line reaches stderr — the full §7.5 list, one per
	// line, in rule order.
	lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
	want := []string{
		`room "x": invalid kind "town"`,
		`room "x" is not reachable from "exchange" over announced exits`,
		`itemtype "t": value -1 must be >= 0`,
	}
	if len(lines) != len(want) {
		t.Fatalf("stderr lines = %d, want %d:\n%s", len(lines), len(want), stderr)
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

func TestValidateMissingDir(t *testing.T) {
	code, _, stderr := runCmd("validate", filepath.Join(t.TempDir(), "nope"))
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr, "content: read") {
		t.Errorf("stderr = %q, want the read error", stderr)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := [][]string{
		{},                     // no args
		{"validate"},           // missing dir
		{"validate", "a", "b"}, // extra arg
		{"serve", "-bogus"},    // unknown flag
		{"serve", "extra"},     // positional arg
		{"validate-dir"},       // near-miss subcommand
	}
	for _, args := range cases {
		code, stdout, stderr := runCmd(args...)
		if code != 2 {
			t.Errorf("run(%v) exit = %d, want 2", args, code)
		}
		if !strings.Contains(stderr, "usage: peermoor validate <dir>") {
			t.Errorf("run(%v) stderr = %q, want usage", args, stderr)
		}
		if stdout != "" {
			t.Errorf("run(%v) stdout = %q, want empty", args, stdout)
		}
	}
}

func TestServeMissingContentDir(t *testing.T) {
	code, stdout, stderr := runCmd("serve",
		"-content", filepath.Join(t.TempDir(), "nope"),
		"-data", t.TempDir())
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on failure", stdout)
	}
	if !strings.Contains(stderr, "content: read") {
		t.Errorf("stderr = %q, want the read error", stderr)
	}
}

// syncOut collects serve's stdout across goroutines.
type syncOut struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncOut) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncOut) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// listenAddr pulls "<kind> listening on <addr>" out of serve's stdout.
func listenAddr(out, kind string) (string, bool) {
	prefix := kind + " listening on "
	i := strings.Index(out, prefix)
	if i < 0 {
		return "", false
	}
	rest := out[i+len(prefix):]
	j := strings.IndexByte(rest, '\n')
	if j < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:j]), true
}

// TestServeLifecycle runs the whole serve body: content + state load,
// engine, both listeners on ephemeral ports, the HTTP surface, then
// SIGTERM → stop accepting → engine.Shutdown → clean exit (§4.5).
func TestServeLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	var out syncOut
	stop := make(chan os.Signal, 1)
	code := make(chan int, 1)
	go func() {
		code <- serveRun(
			filepath.Join("..", "..", "content"), dataDir,
			"127.0.0.1:0", "127.0.0.1:0", nil, &out, io.Discard, stop)
	}()

	// Both listeners report their addresses on stdout.
	var httpAddr string
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := out.String()
		if h, ok := listenAddr(s, "http"); ok {
			httpAddr = h
		}
		if httpAddr != "" && strings.Contains(s, "text listening on ") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve never reported its listeners: %q", s)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// The HTTP surface serves the embedded page (§6.1).
	resp, err := http.Get("http://" + httpAddr + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "app.js") {
		t.Errorf("GET / = %d, body %q", resp.StatusCode, body)
	}

	// SIGTERM: stop accepting → engine.Shutdown → exit (§4.5).
	stop <- syscall.SIGTERM
	select {
	case c := <-code:
		if c != 0 {
			t.Errorf("serve exit = %d, want 0", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop on SIGTERM")
	}

	// The final save landed: state.json exists (fresh world, dirty
	// from Load).
	if _, err := os.Stat(filepath.Join(dataDir, "state.json")); err != nil {
		t.Errorf("state.json missing after shutdown: %v", err)
	}
}

// TestServeFreshDataDirBeforeFirstJournal is the fresh-checkout nit:
// the -data path does not exist yet, and the engine journals on its
// first dirty tick — serveRun must create the dir (0700) before the
// engine starts, so the first append finds it instead of logging
// `journal append: open data/events.jsonl: no such file or directory`.
// A registered character's arrival emits room.entered, forcing that
// first journal write.
func TestServeFreshDataDirBeforeFirstJournal(t *testing.T) {
	// The fresh-checkout condition: the data dir itself is absent
	// (t.TempDir() exists — the -data path below it must not).
	dataDir := filepath.Join(t.TempDir(), "data")

	// The journal logs to the stdlib default logger (the engine has
	// no logger); capture it to assert the error never appears.
	oldLog := log.Writer()
	var logOut syncOut
	log.SetOutput(&logOut)
	defer log.SetOutput(oldLog)

	var out syncOut
	stop := make(chan os.Signal, 1)
	code := make(chan int, 1)
	go func() {
		code <- serveRun(
			filepath.Join("..", "..", "content"), dataDir,
			"127.0.0.1:0", "127.0.0.1:0", nil, &out, io.Discard, stop)
	}()

	// Both listeners report (TestServeLifecycle's pattern) — the
	// engine is already running by then, so the dir must exist now.
	var textAddr string
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := out.String()
		_, okH := listenAddr(s, "http")
		if x, ok := listenAddr(s, "text"); ok {
			textAddr = x
		}
		if okH && textAddr != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve never reported its listeners: %q", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
	fi, err := os.Stat(dataDir)
	if err != nil {
		t.Fatalf("data dir missing before first journal write: %v", err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode = %o, want 700 (store.Save's mode)", fi.Mode().Perm())
	}

	// Force the first dirty tick: register a character — the arrival
	// emits room.entered (arrivals always emit, §4.14.3), and the
	// commit journals it.
	tc := dialSliceText(t, textAddr)
	defer tc.close()
	tc.wait(t, "Peermoor — the lattice is open.", 10*time.Second)
	tc.wait(t, "name: ", 10*time.Second)
	tc.send(t, "fresh-runner")
	tc.wait(t, "new account — password: ", 10*time.Second)
	tc.send(t, "fresh-pass-8")
	tc.wait(t, "confirm: ", 10*time.Second)
	tc.send(t, "fresh-pass-8")
	tc.wait(t, "new character — name [", 10*time.Second)
	tc.send(t, "")
	tc.wait(t, "The Exchange", 10*time.Second)

	// The journal write itself succeeded: O_CREATE makes events.jsonl
	// only when OpenFile found the directory.
	journal := filepath.Join(dataDir, "events.jsonl")
	deadline = time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(journal); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("events.jsonl never appeared: %v (log: %q)", err, logOut.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
	if s := logOut.String(); strings.Contains(s, "journal append") {
		t.Errorf("journal error logged on fresh serve: %s", s)
	}

	// Clean shutdown, exit 0 (§4.5).
	stop <- syscall.SIGTERM
	select {
	case c := <-code:
		if c != 0 {
			t.Errorf("serve exit = %d, want 0", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop on SIGTERM")
	}
}

// TestServeStopsOnSIGINT: Ctrl-C takes the same drain path as
// SIGTERM (T16 item 1) — serve() wires both signals into the one
// stop channel, so SIGINT → stop accepting → engine.Shutdown →
// exit 0. The signal is sent to this test process after serve has
// reported its listeners (signal.Notify runs before they open); if
// the wiring is missing, SIGINT's default action kills the run —
// that crash is the failure signal.
func TestServeStopsOnSIGINT(t *testing.T) {
	dataDir := t.TempDir()
	args := []string{
		"-content", filepath.Join("..", "..", "content"),
		"-data", dataDir,
		"-http", "127.0.0.1:0",
		"-text", "127.0.0.1:0",
	}
	var out syncOut
	code := make(chan int, 1)
	go func() {
		code <- serve(args, &out, io.Discard)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		s := out.String()
		_, okH := listenAddr(s, "http")
		_, okX := listenAddr(s, "text")
		if okH && okX {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve never reported its listeners: %q", s)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("send SIGINT: %v", err)
	}
	select {
	case c := <-code:
		if c != 0 {
			t.Errorf("serve exit = %d, want 0 after SIGINT", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop on SIGINT")
	}
}

// TestHTTPServerReadHeaderTimeout pins the serve HTTP server's
// read-header timeout (T16 item 2): 10 s, built by newHTTPServer on
// every serve path.
func TestHTTPServerReadHeaderTimeout(t *testing.T) {
	if got := newHTTPServer(nil).ReadHeaderTimeout; got != 10*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 10s", got)
	}
}

// TestServeOriginFlag pins T17 item 1 end to end, through the real
// serve flag path: -origin is repeatable and UNIONED with the
// loopback origins — the flag only ADDS, so loopback upgrades even
// when it is present, and with no flag only loopback upgrades. Each
// value is an exact-match allowlist entry: scheme and host must
// match after the module's normalization, no wildcards (the
// scheme-mismatch refusal below).
func TestServeOriginFlag(t *testing.T) {
	cases := []struct {
		name   string
		extra  []string // -origin values, repeated in order
		allow  []string // origins ({port} substituted) that must upgrade
		refuse []string // origins that must be refused with 403
	}{
		{
			name:  "absent loopback only",
			allow: []string{"http://127.0.0.1:{port}", "http://localhost:{port}"},
			// Nothing else passes without the flag.
			refuse: []string{"http://app.example"},
		},
		{
			name:  "present adds to loopback",
			extra: []string{"http://app.example", "https://play.example"},
			allow: []string{
				"http://127.0.0.1:{port}",
				"http://localhost:{port}",
				"http://app.example",
				"https://play.example",
			},
			// An unlisted origin, and a scheme mismatch on a listed
			// host — exact match, not a host suffix.
			refuse: []string{"http://evil.example", "http://play.example"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{
				"-content", filepath.Join("..", "..", "content"),
				"-data", t.TempDir(),
				"-http", "127.0.0.1:0",
				"-text", "127.0.0.1:0",
			}
			for _, o := range tc.extra {
				args = append(args, "-origin", o)
			}
			var out syncOut
			code := make(chan int, 1)
			go func() { code <- serve(args, &out, io.Discard) }()

			// Both listeners reported (the TestServeStopsOnSIGINT
			// pattern): the HTTP address carries the real port.
			deadline := time.Now().Add(5 * time.Second)
			var httpAddr string
			for {
				s := out.String()
				if h, ok := listenAddr(s, "http"); ok {
					httpAddr = h
				}
				if httpAddr != "" && strings.Contains(s, "text listening on ") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("serve never reported its listeners: %q", s)
				}
				time.Sleep(10 * time.Millisecond)
			}
			_, port, err := net.SplitHostPort(httpAddr)
			if err != nil {
				t.Fatalf("split http addr %q: %v", httpAddr, err)
			}
			withPort := func(o string) string { return strings.ReplaceAll(o, "{port}", port) }

			for _, origin := range tc.allow {
				o := withPort(origin)
				conn, err := ws.ClientDial("ws://"+httpAddr+"/ws", 2*time.Second, ws.Origin(o))
				if err != nil {
					t.Errorf("Origin %s: %v, want upgrade", o, err)
					continue
				}
				_ = conn.Close()
			}
			for _, origin := range tc.refuse {
				o := withPort(origin)
				_, err := ws.ClientDial("ws://"+httpAddr+"/ws", 2*time.Second, ws.Origin(o))
				if err == nil {
					t.Errorf("Origin %s: upgraded, want the 403 refusal", o)
					continue
				}
				if !strings.Contains(err.Error(), "403") {
					t.Errorf("Origin %s: err = %v, want the 403 refusal", o, err)
				}
			}

			// Clean stop: SIGINT → drain → exit 0.
			if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
				t.Fatalf("send SIGINT: %v", err)
			}
			select {
			case c := <-code:
				if c != 0 {
					t.Errorf("serve exit = %d, want 0", c)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("serve did not stop on SIGINT")
			}
		})
	}
}
