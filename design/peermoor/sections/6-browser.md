<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/6-browser.md §N. -->

## 6. Browser view

The browser client is the second transport of the brief: a thin page on the
same HTTP listener, a WebSocket on `ws/`, the same session layer and the
same events as §5. It is a **view**, not a second engine.

Owner constraint (in-session 2026-12-23): **responsive** — one client for
mobile and desktop. Hard rules from the brief: minimal JS, DOM text nodes
only, no `innerHTML`; one GUI widget in the slice.

### 6.1 Surface and transport

- One plain-HTTP listener, `127.0.0.1:<port>`:
  - `GET /` → `web/index.html`; `GET /app.js`, `GET /style.css` — static,
    `go:embed` from `web/` (no filesystem reads at runtime).
  - `GET /ws` → `ws.Upgrade`, JSON text frames only. Set the read cap to
    `ws.MaxMessage(16 << 10)` — input lines are capped at 512 bytes (§5.1);
    the server→client direction is small and bounded too.
  - Nothing else is routed in the slice. No cookies, no server-side
    templates.
- Text frames are UTF-8 JSON. One JSON object per frame, one frame per
  message.
- The WebSocket carries the **structured** stream (§2.2 events, §6.2
  envelopes). The prose lines of §5 are *also* delivered — from the same
  renderer, for the transcript — so the page never formats world prose
  itself and the text and browser surfaces cannot drift.
- Keepalive: the `ws` package's ping/pong (soshell-compatible); the
  server pings an idle connection every 30 s and closes after two missed
  pongs. The browser answers pings automatically (WS API).

### 6.2 Message envelopes

Client → server:

```
{"kind":"attach","token":"…"}                       resume a session
{"kind":"login","name":"…","password":"…"}          account login
{"kind":"guest"}                                     guest session
{"kind":"input","line":"go north"}                   one verb line (§3.3)
```

Server → client:

```
{"kind":"welcome","name":"…","token":"…","resumed":false}
{"kind":"lines","lines":["The Exchange","You stand in a brick square.",…]}
{"kind":"event","event":{ … §2.2 Event envelope … }}
{"kind":"state","room":"exchange","title":"The Exchange","hp":30,"max_hp":30,
 "level":1,"xp":0,"xp_next":20,"marks":0,
 "affordances":[{"verb":"go","arg":"north","label":"north"},…]}
{"kind":"refusal","text":"You can't go that way."}
{"kind":"error","text":"…"}                          protocol-level only
```

- Sequence: on attach/login the server sends `welcome`, then `lines` for
  the room block (§5.5), then `state`. After that, each event the observer
  sees produces one `event` frame (§2.3 audience applied server-side, the
  same `event.Sees` as the text view) and the renderer's lines for it in
  a `lines` frame. `refusal` carries §3.6 texts only.
- `state` is re-sent whenever the observer's visible state changes
  (room entered, hp/xp/marks changed, affordances changed) — not on every
  event.
- `token` is the resume token (§6.3). The client never puts it in a URL.

### 6.3 Session and resume

Reuses the soshell auth model named in the brief; the concrete shape is
the store's (§4) and the transport seam's:

- Account login (`login`) and guest sessions (`guest`) both end in a
  session bound to one character.
- On `welcome` the server issues a **resume token** (cryptographically
  random, opaque; the server keeps the mapping token → session). The
  client stores it in `sessionStorage` — never `localStorage`, never a
  cookie — and sends it as `attach` on reconnect, including after a page
  reload in the same tab.
- Sliding expiry: 7 days, refreshed on each successful attach.
- A token that is unknown or expired answers `error` with
  `text: "session expired"`; the page clears the token and shows the
  login card again.
- One session per connection: a second attach with the same token is
  allowed only after the first connection closes; a fresh login on the
  same account replaces the old session (same takeover rule as §5.1).

### 6.4 The page

Three regions, one column on every screen size:

```
+-----------------------------------------------+
| header: Peermoor  ·  The Exchange  · [feed]    |
+-----------------------------------------------+
| transcript  (scrolling, aria-live="polite")   |
|                                               |
+-----------------------------------------------+
| affordances  [north] [look] [inventory] …     |
+-----------------------------------------------+
| input:  > ______________________________  [go]|
+-----------------------------------------------+
```

- **Header** — the world name, the current room title, and the toggle for
  the one widget (the feed). On mobile the header is one line, no
  wrapping; the room title truncates with ellipsis.
- **Transcript** — the `lines` frames, each a text node in its own
  `<p>`; a `refusal` appends a line in the refusal class; capped at 500
  lines (oldest dropped from the DOM). Rendered from text nodes only:
  `document.createTextNode`, `textContent`. `innerHTML` is never assigned.
  `aria-live="polite"` on the transcript container.
- **Affordances** — a horizontal wrapping row of `<button>` elements built
  from the `state.affordances` triples (§3.4). Each button sends
  `{"kind":"input","line":"<verb> <arg>"}` — the same input a text player
  types. Always-available verbs (`look`, `inventory`, `status`, `help`)
  appear after the room-specific ones, visually secondary.
- **Input** — a single-line `<input>` inside a `<form>`; Enter or the send
  button sends `input`. A bare Enter sends `look` only if the input is
  empty (the empty-line rule of §3.3).

### 6.5 The slice widget — the feed

One widget, reading events directly from the `event` frames (never
parsing prose). It is the §2.5 list: `room.entered`, `room.left`,
`chat.spoken`, `emote.performed`, `notice.posted`, `combat.*`,
`character.died`, `character.level_up`, `item.dropped`, `item.acquired`,
`shop.transaction`.

- A right-hand panel on desktop (≥ 900 px), a full-height overlay sheet on
  mobile (opened from the header toggle, closed with its own close button
  or the backdrop).
- One row per event: the `at` time (HH:MM), then a phrase built from the
  event's typed fields — never from the §5 prose lines (the widget is a
  second, independent reader of the same events, which is the brief's
  "one GUI widget reading an event").
- Row phrases are fixed per type and terse, e.g.
  `room.entered` → "a bogon › spur"; `combat.damage` →
  "a bogon hit you for 2"; `notice.posted` → "notice: text".
- Newest at the top, capped at 100 rows.
- Empty state: "Nothing has happened here yet."

### 6.6 Responsive rules

Mobile-first CSS, no framework, no build step.

- `<meta name="viewport" content="width=device-width, initial-scale=1,
  viewport-fit=cover">`; layout uses `dvh` for full height, with
  `env(safe-area-inset-*)` padding for notches and home bars.
- Base layout is a single column; the transcript takes the remaining
  height (`flex: 1; min-height: 0; overflow-y: auto`). The composer is
  pinned to the bottom of the column and stays above the on-screen
  keyboard.
- One breakpoint: at `min-width: 900px` the page centres a column of
  max-width 720 px and the feed becomes a side panel (320 px). No other
  layout switch.
- Touch targets ≥ 44 × 44 CSS px (buttons, affordance chips, toggle).
  Chips wrap; they never scroll horizontally.
- Font size of the input ≥ 16 px (prevents iOS focus zoom).
- No hover-only affordances: hover styles are additive only.
- `prefers-reduced-motion`: no animated transitions; state changes are
  instantaneous.
- Text is the content: line length on desktop capped at ~72 ch in the
  transcript; no fixed-height text blocks.
- Works without JS beyond the module script: if the socket fails, the
  page shows a one-line status and a Retry button; it never blanks.

### 6.7 Files

```
web/index.html     structure only; no inline scripts
web/style.css      mobile-first; the single 900 px breakpoint
web/app.js         one ES module: socket, state, render (text nodes only)
internal/transport/ws.go   /ws upgrade + envelopes over ws.Conn
```

`web/` is embedded with `go:embed` and served from the same listener as
the text socket (§5.1).

### 6.8 Confirmations from implementation (2026-12-23)

§5 confirmations that touch this section and are adopted here: the
second-person recipient is the subject for subject-addressed events
(§5.8); pinned wording stands; the session flow has no "account or
guest" stage. The seams are now confirmed by §4.4: `render.Snapshot`
unchanged; `transport.Store` is accounts only; `Observer.ID` is the
character id (F1); delivery is push through the shared Sink (§4.8).

### 6.9 Resolved (2026-12-24)

- §4 shapes the store and the snapshot (§4.2–§4.5); the `state` envelope's
  fields follow the snapshot, its transport is fixed here. Delivery is
  push through one shared Sink for both transports (§4.8); the WS session
  is handed events after commit, audience applied at emission time.
- Affordance triples are **server-side** (sent in `state`), because the
  engine owns the room/exit knowledge; the client only renders what
  `state` gives it.

Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (§1.4).

### 6.10 Resolved from implementation (confirmed 2026-12-23)

- **WS login auto-creates an unknown account.** The browser login card is
  one step: `{"kind":"login","name":…,"password":…}` on an unknown name
  creates the account with that password — the first password is its own
  confirmation. The text flow keeps password + confirm (§5.3). No confirm
  envelope is added. Confirmed.
- **Protocol error texts** (an `error` frame, never a `refusal`):
  `protocol error` (malformed frame / unknown kind / bad field),
  `not logged in` (an `input` before login/attach),
  `session in use` (attach while the token's session is live),
  `store unavailable` (the store seam returned an error). Pinned.
- **Takeover on the browser side** is a `lines` frame carrying
  `You have been disconnected.` — the same sentence as §5.1; the page
  then stops reading and shows the login card. Confirmed.
- **`StateSource` seam** (`Status` + `Safe`) feeds `state.hp/max_hp/level/
  xp/xp_next/marks` and gates the attack chip; nil until the engine
  exists (zeros, unsafe). Same provisional standing as `render.Snapshot`
  and the `Store` seam: respec-able without touching §6's envelopes.
- **Feed wording pinned:** `room.left` → `<name> › to <room>`;
  `chat.spoken` → `<name>: text`; `combat.started` → `<n1> attacked <n2>`;
  `combat.ended` with `reason: died` → `<subject> died`; `shop.*` rows use
  the itemtype slug (the client has no display-name table).

### 6.11 Open questions

- Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (§1.4).

---

