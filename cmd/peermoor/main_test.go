package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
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
 {"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","exits":[],"flags":{"safe":true}},
 {"id":"x","name":"X","kind":"town","description":"d","exits":[]}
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
			"127.0.0.1:0", "127.0.0.1:0", &out, io.Discard, stop)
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
