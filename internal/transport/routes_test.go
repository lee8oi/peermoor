package transport

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/web"
)

func webTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := newTestServer(t, newStubStore(), nil)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func get(t *testing.T, ts *httptest.Server, path string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return resp, string(body)
}

func TestStaticRoutes(t *testing.T) {
	ts := webTestServer(t)

	resp, body := get(t, ts, "/")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET / = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("GET / content-type = %q", ct)
	}
	for _, marker := range []string{`aria-live="polite"`, `viewport-fit=cover`, `src="/app.js"`} {
		if !strings.Contains(body, marker) {
			t.Errorf("index.html missing %q", marker)
		}
	}

	resp, body = get(t, ts, "/app.js")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /app.js = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("app.js content-type = %q", ct)
	}
	if !strings.Contains(body, "sessionStorage") {
		t.Error("app.js missing sessionStorage token handling")
	}

	resp, body = get(t, ts, "/style.css")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /style.css = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("style.css content-type = %q", ct)
	}
	if !strings.Contains(body, "900px") {
		t.Error("style.css missing the 900px breakpoint")
	}
}

func TestNothingElseRouted(t *testing.T) {
	ts := webTestServer(t)

	resp, _ := get(t, ts, "/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /nope = %d, want 404", resp.StatusCode)
	}
	resp, _ = get(t, ts, "/index.html")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /index.html = %d, want 404 (only / is routed)", resp.StatusCode)
	}

	// Wrong method on / → 405 from the method pattern.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/", nil)
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d, want 405", resp2.StatusCode)
	}

	// GET /ws without a handshake is a bad request, not a static file.
	resp, _ = get(t, ts, "/ws")
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET /ws (no upgrade) = %d, want 400", resp.StatusCode)
	}
}

func TestEmbeddedAppJsSafety(t *testing.T) {
	src, err := web.FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	code := string(src)

	// §6.4/§6.6 hard rules: text nodes only; token in sessionStorage
	// only; no cookie access anywhere in the file.
	for _, banned := range []string{"innerHTML", "localStorage", "document.cookie"} {
		if strings.Contains(code, banned) {
			t.Errorf("app.js contains banned %q", banned)
		}
	}
	if !strings.Contains(code, "textContent") {
		t.Error("app.js does not build transcript text with textContent")
	}
	if strings.Count(code, "sessionStorage.setItem") == 0 {
		t.Error("app.js never stores the resume token in sessionStorage")
	}

	// §6.10 pinned feed phrases: room.left carries "to"; room.entered
	// (§6.5 example "a road-tramp › spur") does not.
	if !strings.Contains(code, `(a.name || "") + " › to " + (d.to || ev.room || "")`) {
		t.Error(`app.js room.left feed phrase must be "<name> › to <room>" (§6.10)`)
	}
	if !strings.Contains(code, `(a.name || "") + " › " + (ev.room || "")`) {
		t.Error(`app.js room.entered feed phrase must stay "<name> › <room>" (§6.5)`)
	}
}

func TestEmbeddedIndexStructure(t *testing.T) {
	src, err := web.FS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(src)

	// Exactly one script tag, the external module — no inline scripts.
	if n := strings.Count(html, "<script"); n != 1 {
		t.Errorf("index.html has %d script tags, want 1", n)
	}
	if !strings.Contains(html, `<script type="module" src="/app.js">`) {
		t.Error("index.html script tag is not the external module")
	}

	for _, marker := range []string{
		`id="room-title"`,
		`id="transcript"`,
		`id="chips"`,
		`id="composer"`,
		`id="input"`,
		`id="feed"`,
		`id="login-card"`,
		`id="status"`,
		`id="retry"`,
		`aria-live="polite"`,
	} {
		if !strings.Contains(html, marker) {
			t.Errorf("index.html missing %q", marker)
		}
	}
}

func TestEmbeddedStyleResponsiveRules(t *testing.T) {
	src, err := web.FS.ReadFile("style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(src)

	for _, marker := range []string{
		"900px",           // the single breakpoint
		"44px",            // touch targets
		"16px",            // input font (iOS zoom)
		"100dvh",          // full-height layout
		"safe-area-inset", // notches / home bar
		"prefers-reduced-motion",
		"72ch",               // desktop transcript line length
		"overflow-x: hidden", // chips never scroll horizontally
	} {
		if !strings.Contains(css, marker) {
			t.Errorf("style.css missing %q", marker)
		}
	}
}
