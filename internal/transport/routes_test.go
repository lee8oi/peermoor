package transport

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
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

	// Hard rules: text nodes only (§6.4 L8); no cookie access anywhere
	// (§6.1). The resume token lives in sessionStorage — never
	// localStorage, never a cookie (§6.3:99-100). The one sanctioned
	// localStorage use is the L3 map open/closed preference (locked
	// 2026-12-31, §6.4:306-309): key peermoor.map. Amended 2026-12-31
	// (task 109): this replaces the pre-L3 blanket `localStorage` ban
	// while keeping its original intent — no token/session material in
	// localStorage — enforced by appJsLocalStorageIssues below.
	for _, banned := range []string{"innerHTML", "document.cookie"} {
		if strings.Contains(code, banned) {
			t.Errorf("app.js contains banned %q", banned)
		}
	}
	for _, issue := range appJsLocalStorageIssues(code) {
		t.Error(issue)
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

// T16 item 3 (client half): the welcome token is written to
// sessionStorage only when it carries one. The guest welcome's token
// is "" (server-side pin: TestWSGuestWelcome), so the truthiness
// guard keeps guests out of sessionStorage while the account path —
// a non-empty token (TestWSLoginOrderingAndState) — still stores.
func TestEmbeddedAppJsStoresTokenOnlyWhenPresent(t *testing.T) {
	src, err := web.FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	code := string(src)
	const store = `sessionStorage.setItem(TOKEN_KEY, msg.token)`
	i := strings.Index(code, store)
	if i < 0 {
		t.Fatalf("app.js never stores msg.token in sessionStorage")
	}
	// The guard must be the statement the store sits inside: look for
	// `if (msg.token)` in the window right before the store call.
	window := code[max(0, i-160):i]
	if !strings.Contains(window, `if (msg.token)`) {
		t.Errorf("sessionStorage token store is not guarded by if (msg.token); window:\n%s", window)
	}
}

// T16 item 6: the browser HUD stats line keeps the pinned order —
// level, HP, XP, marks ("Lv 1 · HP 30/30 · XP 0/20 · 0 marks") —
// matching render.StatusLine's server order (byte-exact pins:
// internal/render TestStatusLine, engine status/profile lines).
func TestEmbeddedStatsOrderMatchesHUD(t *testing.T) {
	src, err := web.FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	code := string(src)
	start := strings.Index(code, "function renderStats")
	if start < 0 {
		t.Fatal("app.js missing renderStats")
	}
	end := strings.Index(code[start:], "\nfunction ")
	if end < 0 {
		t.Fatal("renderStats end not found")
	}
	body := code[start : start+end]
	marks := []string{`"Lv "`, `" · HP "`, `" · XP "`, `msg.marks + " marks"`}
	last := -1
	for _, m := range marks {
		idx := strings.Index(body, m)
		if idx < 0 {
			t.Errorf("renderStats missing %s", m)
			continue
		}
		if idx <= last {
			t.Errorf("renderStats order: %s at %d after previous marker %d", m, idx, last)
		}
		last = idx
	}
}

// appJsLocalStorageIssues reports every localStorage-touching line in
// app.js source that violates the storage rules: only the L3 map key
// (literal peermoor.map, or the MAP_KEY identifier bound to it) may use
// localStorage (§6.4 L3), and no token/session/resume material may ride
// along even under that key (§6.3 — sessionStorage-only tokens). Line
// comments are stripped first so prose documenting the rule itself is
// not penalized. Returns nil for compliant source.
func appJsLocalStorageIssues(code string) []string {
	var issues []string
	for i, raw := range strings.Split(code, "\n") {
		line := raw
		if c := strings.Index(line, "//"); c >= 0 {
			line = line[:c]
		}
		if !strings.Contains(line, "localStorage") {
			continue
		}
		at := "app.js:" + strconv.Itoa(i+1)
		if !strings.Contains(line, "peermoor.map") && !strings.Contains(line, "MAP_KEY") {
			issues = append(issues, at+": localStorage use outside the L3 map key is banned: "+
				strings.TrimSpace(raw))
		}
		lower := strings.ToLower(line)
		for _, word := range []string{"token", "session", "resume", "secret", "cookie", "auth"} {
			if strings.Contains(lower, word) {
				issues = append(issues, at+": localStorage line mentions "+word+
					" — session material never in localStorage (§6.3): "+
					strings.TrimSpace(raw))
			}
		}
	}
	return issues
}

// Negative cases for the amended pin: a token written to localStorage
// must be rejected. Synthetic sources only — web/app.js is not modified.
func TestEmbeddedAppJsSafetyRejectsLocalStorageTokens(t *testing.T) {
	for _, tc := range []struct{ name, code string }{
		{"token identifier key", `localStorage.setItem(TOKEN_KEY, msg.token);`},
		{"literal token key", `localStorage.setItem("peermoor.token", tok);`},
		{"token value under map key", `localStorage.setItem(MAP_KEY, msg.token);`},
		{"bracket assignment", `localStorage["peermoor.token"] = tok;`},
		{"token alias binding", `const ls = localStorage; ls.setItem(SESSION_KEY, s);`},
	} {
		if issues := appJsLocalStorageIssues(tc.code); len(issues) == 0 {
			t.Errorf("%s: safety check accepted token-in-localStorage source %q",
				tc.name, tc.code)
		}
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
		"72ch",                             // desktop transcript line length
		"overflow-x: hidden",               // chips never scroll horizontally
		"padding: 0.75rem 0.75rem 0.25rem", // transcript bottom trim (133): short-log gap ≤16px
		"padding: 0.25rem 0.75rem",         // action-row top trim (133): the other half of the gap
	} {
		if !strings.Contains(css, marker) {
			t.Errorf("style.css missing %q", marker)
		}
	}
}

// T19 items 3 and 4 (client half): a `lines` frame's optional spans
// wrap each name in a nested <span class="n-hostile|n-npc|n-player">
// built from text nodes (never innerHTML), coloured with the T12
// tokens; the span-less path still assigns the whole line as text.
// The chip classes and their token colours are verified unchanged
// (T12 ships them — this pins them; no edit was needed).
func TestEmbeddedNameSpansAndChipColours(t *testing.T) {
	src, err := web.FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	code := string(src)
	for _, frag := range []string{
		// The kind → class map the span wrapper reads.
		`const NAME_CLASS = { hostile: "n-hostile", npc: "n-npc", player: "n-player" };`,
		// The parallel spans field off the lines frame.
		`const spans = msg.spans;`,
		// Text-node construction: spans and gaps are DOM text, the
		// plain path assigns textContent — no markup strings.
		`document.createTextNode`,
		`p.textContent = text;`,
		`inner.textContent = text.slice(start, end);`,
		// Chips keep the T12 class names app.js already emitted.
		`return " chip-hostile";`,
		`return " chip-npc";`,
		`return " chip-player";`,
	} {
		if !strings.Contains(code, frag) {
			t.Errorf("app.js missing %q", frag)
		}
	}

	cssSrc, err := web.FS.ReadFile("style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssSrc)
	for _, rule := range []string{
		// Span classes → the T12 tokens (item 3).
		".transcript .n-hostile {\n  color: var(--hostile);\n}",
		".transcript .n-npc {\n  color: var(--friendly);\n}",
		".transcript .n-player {\n  color: var(--people);\n}",
		// Chips → the same tokens, unchanged from T12 (item 4).
		".chip-hostile {\n  color: var(--hostile);\n}",
		".chip-npc {\n  color: var(--friendly);\n}",
		".chip-player {\n  color: var(--people);\n}",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("style.css missing rule:\n%s", rule)
		}
	}
}

// Task 141 (client half): the composer input is focused exactly once
// per entry into the game view. Every entry path — account login,
// guest, token-resume at load, re-login after expiry — funnels through
// the welcome case → hideLogin() while the login card is still
// visible, so hideLogin focuses #input only on that visible→hidden
// transition; a reconnect welcome re-runs hideLogin with the card
// already hidden and must not steal focus back from wherever the user
// has clicked since. Static source pin: the embedded harness has no JS
// runtime, so observability stops at the structure the browser
// executes (focus() is a DOM side effect no Go test can observe).
func TestEmbeddedAppJsFocusesInputOnEntry(t *testing.T) {
	src, err := web.FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	code := string(src)

	// The focus call sits inside hideLogin's body, guarded by the
	// card-visibility transition (the probe that keeps reconnect
	// welcomes quiet).
	start := strings.Index(code, "function hideLogin")
	if start < 0 {
		t.Fatal("app.js missing function hideLogin")
	}
	end := strings.Index(code[start:], "\nfunction ")
	if end < 0 {
		t.Fatal("hideLogin end not found")
	}
	body := code[start : start+end]
	if !strings.Contains(body, "!ui.loginCard.hidden") {
		t.Errorf("hideLogin must probe the card's visible state before hiding (reconnect welcome must not refocus); body:\n%s", body)
	}
	if !strings.Contains(body, "if (entry) ui.input.focus()") {
		t.Errorf("hideLogin must focus #input only on the visible→hidden entry transition; body:\n%s", body)
	}

	// Single funnel: exactly one call site, in the welcome case.
	const call = "hideLogin();"
	if n := strings.Count(code, call); n != 1 {
		t.Fatalf("app.js has %d hideLogin() call sites, want exactly 1 (the welcome case)", n)
	}
	if i := strings.Index(code, call); !strings.Contains(code[max(0, i-300):i], `case "welcome":`) {
		t.Errorf("hideLogin() call is not inside the welcome case; window:\n%s",
			code[max(0, i-300):i])
	}
}
