// web/app.js — the browser client (master-design §6). One ES module,
// no build step, no framework. The page never formats world prose:
// transcript lines arrive from the server's renderer, and this file
// builds DOM with text nodes only (createElement + textContent);
// markup strings are never assigned as HTML.

const ROOM_CAP = 500; // transcript lines (§6.4)
const FEED_CAP = 100; // feed rows (§6.5)
const TOKEN_KEY = "peermoor.token"; // sessionStorage only (§6.3)
const MAP_KEY = "peermoor.map"; // map panel open/closed (§6.4 L3)

// The §2.5 feed list — the one slice widget reads these event types
// and nothing else.
const FEED_TYPES = new Set([
  "room.entered",
  "room.left",
  "chat.spoken",
  "emote.performed",
  "notice.posted",
  "combat.started",
  "combat.damage",
  "combat.miss",
  "combat.ended",
  "character.died",
  "character.level_up",
  "item.dropped",
  "item.acquired",
  "shop.transaction",
]);

// Always-available verbs (§3.4) render in the chips area's second row,
// fixed beside the room-specific first row (§6.4 L4). T10: only their
// no-argument forms — a `look <name>` context chip stays row 1
// (isFixedChip below).
const ALWAYS = new Set(["look", "inventory", "status", "help"]);

const $ = (id) => document.getElementById(id);
const ui = {
  app: document.querySelector(".app"),
  roomTitle: $("room-title"),
  hudStats: $("hud-stats"),
  hudMap: $("hud-map"),
  mapPanel: $("map-panel"),
  mapToggle: $("map-toggle"),
  hereList: $("here-list"),
  transcript: $("transcript"),
  chips: $("chips"),
  chips2: $("chips-2"),
  composer: $("composer"),
  input: $("input"),
  status: $("status"),
  statusText: $("status-text"),
  retry: $("retry"),
  loginCard: $("login-card"),
  loginForm: $("login-form"),
  loginName: $("login-name"),
  loginPassword: $("login-password"),
  loginConfirm: $("login-confirm"),
  loginConfirmLabel: $("login-confirm-label"),
  loginError: $("login-error"),
  guest: $("guest"),
  feedToggle: $("feed-toggle"),
  feed: $("feed"),
  feedClose: $("feed-close"),
  feedList: $("feed-list"),
  feedEmpty: $("feed-empty"),
  backdrop: $("backdrop"),
};

let ws = null;
let sessionName = ""; // character display name from welcome
let currentState = null;
// Stick-to-bottom tracking (§6.4): on until the user scrolls up. The
// scroll handler only flips this boolean; glue runs from appendLine.
let tracking = true;

// --- socket -------------------------------------------------------------

// Auto-reconnect (T06): after any close, retry at 1, 2, 4, 8, 16s and
// then every 30s; each attempt re-attaches with the saved sessionStorage
// token through the unchanged onopen path (§6.3). While the socket is
// down the status line reads `Reconnecting…` — shown on the existing
// #status socket-failure element (§6.6), which already coexists with the
// stats bar as its own conditional element. Retry stays visible and
// still forces an immediate attempt (it cancels the pending timer).
const RECONNECT_DELAYS = [1000, 2000, 4000, 8000, 16000, 30000]; // 1/2/4/8/16 then 30s repeats
let reconnectStep = 0; // index into RECONNECT_DELAYS; reset on open
let reconnectTimer = null;
let reconnecting = false; // true from first close until the socket reopens

function scheduleReconnect() {
  const delay = RECONNECT_DELAYS[Math.min(reconnectStep, RECONNECT_DELAYS.length - 1)];
  reconnectStep++;
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    connect();
  }, delay);
}

function connect() {
  // One attempt at a time: a pending timer or an in-flight/live socket
  // wins over a duplicate call (Retry double-click, timer vs. manual).
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  if (ws && (ws.readyState === WebSocket.CONNECTING || ws.readyState === WebSocket.OPEN)) {
    return;
  }
  // Reconnect attempts keep the `Reconnecting…` label up for the whole
  // down period; only the first (pre-close) connect shows "Connecting…".
  if (!reconnecting) showStatus("Connecting…", false);
  const proto = location.protocol === "https:" ? "wss://" : "ws://";
  ws = new WebSocket(proto + location.host + "/ws");

  ws.onopen = () => {
    reconnecting = false;
    reconnectStep = 0;
    const token = sessionStorage.getItem(TOKEN_KEY);
    if (token) {
      send({ kind: "attach", token });
    } else {
      showLogin();
      hideStatus();
    }
  };

  ws.onmessage = (ev) => {
    let msg;
    try {
      msg = JSON.parse(ev.data);
    } catch {
      return;
    }
    handle(msg);
  };

  ws.onclose = () => {
    reconnecting = true;
    showStatus("Reconnecting…", true);
    scheduleReconnect();
  };

  ws.onerror = () => {
    // onclose follows and shows Reconnecting… + Retry + the timer; never blank.
  };
}

function send(obj) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(obj));
  }
}

function sendLine(line) {
  // Command separator (§6.4): same OPEN guard as send — a dead socket
  // leaves no dangling rule; separator goes out first, then the dim
  // echo line (T06/L7) follows it, then the command. Echo rides the
  // same append path (500-cap + glue unchanged), and history records
  // only commands actually sent.
  if (ws && ws.readyState === WebSocket.OPEN) {
    appendSep();
    appendLine("> " + line, "echo");
    pushHistory(line);
    send({ kind: "input", line });
  }
}

// --- envelope handling (§6.2) -------------------------------------------

function handle(msg) {
  switch (msg.kind) {
    case "welcome":
      sessionName = msg.name || "";
      if (msg.token) {
        // sessionStorage only: never the local store, never a cookie,
        // never the URL (§6.3).
        sessionStorage.setItem(TOKEN_KEY, msg.token);
      }
      hideLogin();
      hideStatus();
      break;

    case "lines": {
      // T19: an optional parallel `spans` array annotates line i with
      // {start, end, kind} name highlights; a frame without it (or a
      // client ignoring it) renders the same plain lines as before.
      const lines = msg.lines || [];
      const spans = msg.spans;
      for (let i = 0; i < lines.length; i++) {
        appendLine(lines[i], undefined, Array.isArray(spans) ? spans[i] : null);
      }
      updateHere(lines);
      break;
    }

    case "event":
      feedEvent(msg.event);
      break;

    case "state":
      applyState(msg);
      break;

    case "map":
      applyMap(msg);
      break;

    case "refusal":
      appendLine(msg.text || "", "refusal");
      break;

    case "nameresult":
      // T15 probe reply: only an explicit exists:false reveals the
      // confirm field; anything else keeps the rest state.
      setConfirmShown(msg.exists === false);
      break;

    case "error":
      if (msg.text === "session expired") {
        sessionStorage.removeItem(TOKEN_KEY);
        showLogin();
      }
      // §4.12.3: a refused character name brings the login card back
      // (the card was never hidden — welcome hides it — so this is
      // explicit belt-and-braces for the login-time errors).
      if (msg.text === "name taken" || msg.text === "invalid character name") {
        showLogin();
      }
      showStatus(msg.text || "error", true);
      break;
  }
}

// --- transcript (§6.4): text nodes only, 500-line cap -------------------

// Stick-to-bottom (§6.4): at bottom = distance ≤ 2 px (rounding slack).
// Sets the boolean only — never scrolls from here (glue lives in
// appendLine, so no feedback loop; a glue landing at bottom re-arms by
// this same rule while tracking is already on).
ui.transcript.addEventListener("scroll", () => {
  const t = ui.transcript;
  tracking = t.scrollHeight - t.scrollTop - t.clientHeight <= 2;
});

// Shared append → trim → glue core (§6.4): every transcript child —
// line or command separator — goes through this exact path, so glue
// sticks on the separator append too. Rules 1–3 and the re-stick rule
// untouched.
function appendTranscriptChild(p) {
  ui.transcript.appendChild(p);
  while (ui.transcript.childElementCount > ROOM_CAP) {
    ui.transcript.removeChild(ui.transcript.firstElementChild);
  }
  if (tracking) {
    // Glue after append + trim (§6.4), instant — never smooth.
    ui.transcript.scrollTop = ui.transcript.scrollHeight;
  }
}

// T19 name-span classes: the server's C9 kind on each line span maps
// to one class; style.css colours them with the T12 tokens (hostile →
// --hostile, npc → --friendly, player → --people), the same mapping
// the chips use. An unknown kind wraps nothing — the text still lands.
const NAME_CLASS = { hostile: "n-hostile", npc: "n-npc", player: "n-player" };

function appendLine(text, cls, spans) {
  const p = document.createElement("p");
  if (cls) p.className = cls;
  if (Array.isArray(spans) && spans.length > 0) {
    fillLineSpans(p, text, spans);
  } else {
    p.textContent = text;
  }
  appendTranscriptChild(p);
}

// T19: wrap each usable span in a nested <span class="n-*"> built
// from text nodes — createElement + textContent, no markup strings.
// The whole line always lands in the paragraph (gap runs plus every
// span's own textContent), so malformed, unknown-kind or overlapping
// spans degrade to the plain line instead of dropping characters.
function fillLineSpans(p, text, spans) {
  const usable = spans
    .filter((s) => s && Number.isInteger(s.start) && Number.isInteger(s.end) && NAME_CLASS[s.kind])
    .slice()
    .sort((a, b) => a.start - b.start);
  let pos = 0;
  for (const s of usable) {
    const start = Math.max(pos, Math.min(s.start, text.length));
    const end = Math.max(start, Math.min(s.end, text.length));
    if (end <= start) continue;
    if (start > pos) p.appendChild(document.createTextNode(text.slice(pos, start)));
    const inner = document.createElement("span");
    inner.className = NAME_CLASS[s.kind];
    inner.textContent = text.slice(start, end);
    p.appendChild(inner);
    pos = end;
  }
  if (pos < text.length) p.appendChild(document.createTextNode(text.slice(pos)));
}

// Command separator (§6.4): empty <p class="sep"> — CSS border, no
// text, so the copy-out stream stays pure. Counted in the 500 cap and
// aged out with its group (no type-aware trim). Guards: skip when the
// transcript is empty or its last child is already a separator
// (consecutive silent sends share one rule).
function appendSep() {
  const t = ui.transcript;
  if (!t.lastElementChild) return;
  if (t.lastElementChild.classList.contains("sep")) return;
  const p = document.createElement("p");
  p.className = "sep";
  appendTranscriptChild(p);
}

// --- "Here" list (L5 rail, simplest viable) --------------------------------
// Reuses the room block's "Also here:" line (§5.5) as it arrives in
// `lines` frames — no new envelope, no event bookkeeping. A frame
// carrying "Also here:" sets the list (names exactly as the renderer
// listed them); a frame carrying another room-body line ("Exits:" /
// "You see:") without one clears it — that is a look or arrival block
// for a room with nobody else in it; any other frame leaves the list
// alone. Staleness accepted: occupants who leave while you idle stay
// listed until the next room block — nothing else the client receives
// says who is present. Format [OPEN] (owner-notes-gaps item 4), chosen:
// plain text "here: name, name", "here" alone when the room has nobody
// else; text nodes only (L8). C9 colouring is not applied — the wire
// carries no kind data on this line and colours are T12's.

const HERE_PREFIX = "Also here: ";

function updateHere(lines) {
  let names = null;
  let roomBlock = false;
  for (const line of lines || []) {
    if (line.startsWith(HERE_PREFIX)) {
      names = line.slice(HERE_PREFIX.length).replace(/\.$/, "").split(", ");
      roomBlock = true;
    } else if (line.startsWith("Exits: ") || line.startsWith("You see ")) {
      roomBlock = true;
    }
  }
  if (names) {
    ui.hereList.textContent = "here: " + names.join(", ");
  } else if (roomBlock) {
    ui.hereList.textContent = "here";
  }
}

// --- state + affordance chips (§6.4, §6.9 server-side) ------------------

function applyState(msg) {
  // Map re-render only on a room change (highlight moves) — §2's
  // trigger list; every state re-send still refreshes the stats line.
  const roomChanged = !currentState || currentState.room !== msg.room;
  currentState = msg;
  ui.roomTitle.textContent = msg.title || msg.room || "";
  rebuildChips(Array.isArray(msg.affordances) ? msg.affordances : []);
  renderStats(msg);
  if (roomChanged) renderMap();
}

// T12 colour key: character kinds ride the optional `kind` field the
// server attaches to room-character triples (hostile|npc|player); a
// ground item keys on its verb (`get`, ▣ label). Colour only — the
// label (icon + name) is untouched; style.css maps hostile→--hostile,
// npc→--friendly, player→--people, items→--items.
function chipKindClass(a) {
  switch (a.kind) {
    case "hostile":
      return " chip-hostile";
    case "npc":
      return " chip-npc";
    case "player":
      return " chip-player";
    default:
      break;
  }
  return a.verb === "get" ? " chip-item" : "";
}

function chipButton(a) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "chip" + (isFixedChip(a) ? " secondary" : "") + chipKindClass(a);
  b.textContent = a.label || a.verb;
  b.addEventListener("click", () => {
    // Every chip sends the same input a text player types (§6.4) —
    // except exits (T10): those send the bare direction, which the
    // C1/T01 bare-direction parse resolves to `go <dir>`.
    const line = a.verb === "go" ? a.arg : a.arg ? a.verb + " " + a.arg : a.verb;
    sendLine(line);
  });
  return b;
}

// Row-2 membership (T10): the fixed set WITHOUT an argument. A
// `look <name>` character chip shares look's verb but carries an arg,
// so it stays row 1 context — the arg is the discriminator.
function isFixedChip(a) {
  return ALWAYS.has(a.verb) && !a.arg;
}

// `more` (T10): a fixed row-2 chip opening a small client-side menu
// of quests / who / time — each sends its command through sendLine
// and closes the menu. Not a verb: neither chip nor menu is ever part
// of the affordance payload. The menu is a SIBLING of the chips rows
// (never inside #chips — replaceChildren would destroy it).
let moreMenu = null;

function moreChipButton() {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "chip secondary";
  b.textContent = "more";
  b.setAttribute("aria-expanded", String(!!moreMenu && !moreMenu.hidden));
  b.addEventListener("click", () => {
    if (!moreMenu) buildMoreMenu();
    moreMenu.hidden = !moreMenu.hidden;
    b.setAttribute("aria-expanded", String(!moreMenu.hidden));
  });
  return b;
}

function buildMoreMenu() {
  moreMenu = document.createElement("div");
  moreMenu.className = "more-menu";
  moreMenu.hidden = true;
  moreMenu.setAttribute("role", "group");
  moreMenu.setAttribute("aria-label", "more commands");
  for (const cmd of ["quests", "who", "time"]) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "chip";
    b.textContent = cmd;
    b.addEventListener("click", () => {
      sendLine(cmd);
      closeMoreMenu();
    });
    moreMenu.appendChild(b);
  }
  ui.chips.parentElement.appendChild(moreMenu);
}

function closeMoreMenu() {
  if (moreMenu) moreMenu.hidden = true;
}

function rebuildChips(affordances) {
  // Two rows (§6.4 L4): row 1 the room context (exits, characters,
  // items, place features), row 2 the fixed set — `look`, `pack`
  // (= inventory), `me` (= status), `help` — plus the local `more`
  // chip (T10). Server labels already read pack/me; the `more` menu
  // closes on any rebuild so its aria state stays consistent.
  const specific = affordances.filter((a) => !isFixedChip(a));
  const always = affordances.filter(isFixedChip);

  // Re-stick on rebuild (§6.4, live-test 2026-12-30): Chrome
  // dispatches a transcript `scroll` when the scrollport height
  // changes — a chips rebuild that changes a row's presence shrinks the
  // pane while scrollTop holds, the at-bottom distance jumps past
  // 2 px, and the queued scroll event flips tracking off. Measure
  // at-bottom live (≤ 2 px, the same definition — not the possibly
  // stale `tracking` boolean) BEFORE the rebuild; after it, if the
  // reader was at bottom, set scrollTop = scrollHeight at once (the
  // queued scroll event then measures 0 px and tracking stays on).
  // Scrolled up → the viewport does not move (rule 2 holds).
  const t = ui.transcript;
  const atBottom = t.scrollHeight - t.scrollTop - t.clientHeight <= 2;

  closeMoreMenu();
  ui.chips.replaceChildren(...specific.map(chipButton));
  ui.chips2.replaceChildren(...always.map(chipButton), moreChipButton());

  if (atBottom) {
    t.scrollTop = t.scrollHeight;
  }
}

// --- HUD: stats line + explored map (browser-hud.md §2/§3, §6.4) --------
// The HUD is a sibling region outside the transcript: everything here
// mutates HUD DOM only — never the transcript container, never via
// appendLine — so the stick-to-bottom rules above stay undisturbed.
// Text nodes only (textContent, never markup strings); stats come solely from
// the `state` envelope, the map solely from whole `map` frames (the
// frame IS the known set); unknown message kinds still fall through
// handle()'s switch untouched.

let currentMap = null; // last `map` frame's rooms — replaced whole

function renderStats(msg) {
  // Exact §3 shape: "Lv 1 · HP 30/30 · XP 0/20 · 0 marks" — kept as
  // text (copy-out, screen readers); T12 adds a small value-driven HP
  // bar beside it (fill width = hp/max_hp, --good fill in style.css).
  const text = document.createElement("span");
  text.className = "stats-text";
  text.textContent =
    "Lv " + msg.level +
    " · HP " + msg.hp + "/" + msg.max_hp +
    " · XP " + msg.xp + "/" + msg.xp_next +
    " · " + msg.marks + " marks";
  const max = Number(msg.max_hp) || 0;
  const hp = Number(msg.hp) || 0;
  const pct = max > 0 ? Math.min(100, Math.max(0, Math.round((hp / max) * 100))) : 0;
  const bar = document.createElement("span");
  bar.className = "hp-bar";
  bar.setAttribute("role", "img");
  bar.setAttribute("aria-label", "HP " + msg.hp + "/" + msg.max_hp);
  const fill = document.createElement("span");
  fill.className = "hp-fill";
  fill.style.width = pct + "%";
  bar.appendChild(fill);
  ui.hudStats.replaceChildren(text, bar);
}

function applyMap(msg) {
  currentMap = Array.isArray(msg.rooms) ? msg.rooms : [];
  renderMap();
}

// renderMap rebuilds the whole 5×5 viewport (§2): player-centred,
// y+ = north = up (screen up = higher y), x+ = east = right, clipped
// at the edges (no panning, no wrapping), explored-only fog (unknown
// cells = plain spaces), glyphs from the closed kind table, and `-`/`|`
// stubs for every announced exit — including stubs into fog. No
// labels, no markers. Whole-frame replace on each call — no diffing.
// Re-render triggers: a `map` frame, or a `state.room` change (from
// applyState) — nothing else.
function renderMap() {
  const rooms = Array.isArray(currentMap) ? currentMap : [];
  const currentID = currentState ? currentState.room : "";
  let player = null;
  const byCell = new Map();
  for (const r of rooms) {
    if (!r || typeof r.x !== "number" || typeof r.y !== "number") continue;
    byCell.set(r.x + "," + r.y, r);
    if (r.id === currentID) player = r;
  }

  const rows = [];
  if (player) {
    for (let i = 0; i < 5; i++) {
      const y = player.y + 2 - i;
      if (i > 0) rows.push(connectorRow(y, player.x, byCell));
      rows.push(roomRow(y, player.x, byCell, currentID));
    }
  }
  ui.hudMap.replaceChildren(...rows);
}

// hasExit: the known room at (x, y) announces `dir`. The frame carries
// announced exits only — withdrawn ones are simply absent, so they are
// never drawn. Rule 13 guarantees each exit points at the adjacent
// cell, so the direction alone places the stub.
function hasExit(x, y, dir, byCell) {
  const r = byCell.get(x + "," + y);
  return !!r && !!r.exits && Object.prototype.hasOwnProperty.call(r.exits, dir);
}

// kindGlyph: the closed four-kind structural set (§1.3 / §7.2) —
// exchange E, gate G, route +, wild o. The current room is `[@]`
// regardless of kind, handled by roomRow.
function kindGlyph(kind) {
  switch (kind) {
    case "exchange":
      return "E";
    case "gate":
      return "G";
    case "route":
      return "+";
    default:
      return "o";
  }
}

// roomRow: one viewport row = 5 cells × 3 chars + 4 gaps × 1 = 19.
// A horizontal gap carries `-` when either neighbouring known room
// announces the exit across it — the stub may end in fog.
function roomRow(y, px, byCell, currentID) {
  const el = document.createElement("div");
  el.className = "hud-map-row";
  const frag = document.createDocumentFragment();
  const x0 = px - 2;
  for (let i = 0; i < 5; i++) {
    if (i > 0) {
      const gx = x0 + i - 1;
      const stub = hasExit(gx, y, "east", byCell) || hasExit(gx + 1, y, "west", byCell);
      const gap = document.createElement("span");
      gap.textContent = stub ? "-" : " ";
      frag.appendChild(gap);
    }
    const cell = document.createElement("span");
    const r = byCell.get(x0 + i + "," + y);
    if (!r) {
      cell.textContent = "   "; // fog: plain spaces, no placeholder glyph
    } else if (r.id === currentID) {
      cell.className = "you"; // `[@]`, accent colour (§2)
      cell.textContent = "[@]";
    } else {
      cell.textContent = "[" + kindGlyph(r.kind) + "]";
    }
    frag.appendChild(cell);
  }
  el.appendChild(frag);
  return el;
}

// connectorRow: the row between viewport rows y+1 (up) and y (down);
// `|` sits at each column whose known room announces north/south
// across the gap — either side suffices (same glyph). Connectors only
// exist between viewport rows, so stubs past the edge clip away.
function connectorRow(y, px, byCell) {
  const el = document.createElement("div");
  el.className = "hud-map-row";
  const chars = new Array(19).fill(" ");
  const x0 = px - 2;
  for (let i = 0; i < 5; i++) {
    const x = x0 + i;
    if (hasExit(x, y, "north", byCell) || hasExit(x, y + 1, "south", byCell)) {
      chars[1 + i * 4] = "|"; // cell centres: 1, 5, 9, 13, 17
    }
  }
  el.textContent = chars.join("");
  return el;
}

// --- input (§6.4) --------------------------------------------------------

ui.composer.addEventListener("submit", (ev) => {
  ev.preventDefault();
  const line = ui.input.value;
  ui.input.value = "";
  if (line === "") {
    sendLine("look"); // bare Enter sends look only if input is empty
  } else {
    sendLine(line);
  }
});

// --- input history (T06): last 50 commands sent in this tab --------------
// Tab-scoped by design — a plain module array, no storage, so the
// history dies with the tab. pushHistory is the single choke point
// (sendLine covers typed lines, bare-Enter look and chip sends) and
// also ends any browse in progress: the next Up starts fresh from the
// just-sent entry. Cap enforced on push (oldest drops).
//
// Edge rule (chosen so Up/Down never fight the caret mid-text): Up
// steps only when the caret sits at position 0 with no selection, Down
// only when the caret sits at the end with no selection. After a
// recall the caret is pinned to that same edge, so repeat presses keep
// stepping; a real user edit (input event — programmatic recall fires
// none) ends the browse and keeps the edited text as the new draft.
const HISTORY_CAP = 50;
const cmdHistory = [];
let histIdx = null; // null = not browsing; else index into cmdHistory
let histDraft = ""; // input text captured when the browse began

function pushHistory(line) {
  cmdHistory.push(line);
  while (cmdHistory.length > HISTORY_CAP) cmdHistory.shift();
  histIdx = null; // a fresh send ends any browse; next Up starts anew
}

ui.input.addEventListener("keydown", (ev) => {
  if (ev.key !== "ArrowUp" && ev.key !== "ArrowDown") return;
  const el = ui.input;
  const noSel = el.selectionStart === el.selectionEnd;
  if (ev.key === "ArrowUp") {
    if (!noSel || el.selectionStart !== 0) return; // not at the start edge
    if (cmdHistory.length === 0) return;
    ev.preventDefault();
    if (histIdx === null) {
      histDraft = el.value;
      histIdx = cmdHistory.length - 1;
    } else if (histIdx > 0) {
      histIdx--;
    }
    el.value = cmdHistory[histIdx];
    el.setSelectionRange(0, 0); // stay at the start edge: repeat Up keeps stepping
  } else {
    if (!noSel || el.selectionEnd !== el.value.length) return; // not at the end edge
    if (histIdx === null) return;
    ev.preventDefault();
    histIdx++;
    if (histIdx >= cmdHistory.length) {
      // Past the newest entry: restore the draft and leave the browse.
      histIdx = null;
      el.value = histDraft;
      el.setSelectionRange(histDraft.length, histDraft.length);
    } else {
      el.value = cmdHistory[histIdx];
      const end = el.value.length;
      el.setSelectionRange(end, end); // stay at the end edge: repeat Down keeps stepping
    }
  }
});

ui.input.addEventListener("input", () => {
  if (histIdx !== null) {
    // The user edited a recalled line: that edit becomes the draft.
    histIdx = null;
    histDraft = ui.input.value;
  }
});

// --- login card (§6.3) ---------------------------------------------------

function showLogin() {
  ui.loginCard.hidden = false;
  clearLoginError(); // a re-shown card never carries a stale mismatch line
}

function hideLogin() {
  // Single focus on entry: every path that makes the game view ready —
  // account login, guest, token-resume at load, re-login after expiry —
  // funnels through welcome → hideLogin with the card still visible, so
  // the caret lands in the composer exactly once per entry. A reconnect
  // welcome re-runs this with the card already hidden; that must not
  // steal focus back from wherever the user has clicked since.
  const entry = !ui.loginCard.hidden;
  ui.loginCard.hidden = true;
  if (entry) ui.input.focus();
}

// T15: the confirm field exists only for a NEW name, which the client
// can't know locally — a debounced namecheck probe (one kind, one bool
// reply) reveals it; an existing name keeps it hidden and the submit
// path below is byte-identical to today's.
function setConfirmShown(shown) {
  ui.loginConfirmLabel.hidden = !shown;
  ui.loginConfirm.hidden = !shown;
  if (!shown) ui.loginConfirm.value = "";
}

function clearLoginError() {
  ui.loginError.textContent = "";
  ui.loginError.hidden = true;
}

const NAME_PROBE_DELAY = 300;
let nameProbeTimer = null;

ui.loginName.addEventListener("input", () => {
  clearLoginError();
  if (nameProbeTimer) {
    clearTimeout(nameProbeTimer);
    nameProbeTimer = null;
  }
  if (!ui.loginName.value.trim()) {
    setConfirmShown(false);
    return;
  }
  nameProbeTimer = setTimeout(() => {
    nameProbeTimer = null;
    send({ kind: "namecheck", name: ui.loginName.value });
  }, NAME_PROBE_DELAY);
});

ui.loginPassword.addEventListener("input", clearLoginError);
ui.loginConfirm.addEventListener("input", clearLoginError);

ui.loginForm.addEventListener("submit", (ev) => {
  ev.preventDefault();
  clearLoginError();
  // A mismatch is answered here — no round-trip. The check runs only
  // while the confirm field is visible (a new name); an existing name
  // sends exactly today's envelope.
  if (!ui.loginConfirm.hidden && ui.loginConfirm.value !== ui.loginPassword.value) {
    ui.loginError.textContent = "passwords don't match";
    ui.loginError.hidden = false;
    return;
  }
  send({
    kind: "login",
    name: ui.loginName.value,
    password: ui.loginPassword.value,
  });
});

ui.guest.addEventListener("click", () => {
  send({ kind: "guest" });
});

// --- status + Retry (§6.6: never blank) ----------------------------------

function showStatus(text, withRetry) {
  ui.statusText.textContent = text;
  ui.retry.hidden = !withRetry;
  ui.status.hidden = false;
}

function hideStatus() {
  ui.status.hidden = true;
}

ui.retry.addEventListener("click", () => {
  connect();
});

// --- feed widget (§6.5): event frames only, typed fields only ------------

function feedEvent(ev) {
  if (!ev || !FEED_TYPES.has(ev.type)) return;

  const li = document.createElement("li");
  li.textContent = clock(ev.at) + "  " + feedPhrase(ev);
  ui.feedList.prepend(li);
  while (ui.feedList.childElementCount > FEED_CAP) {
    ui.feedList.removeChild(ui.feedList.lastElementChild);
  }
  ui.feedEmpty.hidden = ui.feedList.childElementCount > 0;
}

function clock(at) {
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "--:--";
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return hh + ":" + mm;
}

// feedPhrase builds a terse line from the event's typed fields only —
// never from §5 prose. The observer's own name reads as "you" in the
// subject slot (§6.5 example: "a road-tramp hit you for 2").
function feedPhrase(ev) {
  const a = ev.actor || {};
  const s = ev.subject || {};
  const d = ev.data || {};
  const subject = s.name && s.name === sessionName ? "you" : s.name || "";
  const cause = { picked_up: "picked up", looted: "collected", bought: "bought" };
  // S2 feed wording: a chart subject (npc-<slug>) reads "is
  // cleared"; a player subject reads the knocked-offline phrasing.
  // Event names and payloads are untouched — these rows are display.
  const isChart = (s.id || "").indexOf("npc-") === 0;
  const cleared = subject + " is cleared";
  const offline =
    subject === "you" ? "you were knocked offline" : subject + " was knocked offline";

  switch (ev.type) {
    case "room.entered":
      return (a.name || "") + " › " + (ev.room || "");
    case "room.left":
      return (a.name || "") + " › to " + (d.to || ev.room || "");
    case "chat.spoken":
      return (a.name || "") + ": " + (d.text || "");
    case "emote.performed":
      return (a.name || "") + " " + (d.text || "");
    case "notice.posted":
      return "notice: " + (d.text || "");
    case "combat.started":
      return (a.name || "") + " started a scuffle with " + subject;
    case "combat.damage":
      return (a.name || "") + " nudged " + subject + " for " + d.amount;
    case "combat.miss":
      return (a.name || "") + " missed " + subject;
    case "combat.ended":
      if (d.reason !== "died") return (a.name || "") + " broke off";
      return isChart ? cleared : offline;
    case "character.died":
      return isChart ? cleared : offline;
    case "character.level_up":
      return subject + " reached level " + d.level;
    case "item.dropped":
      return (a.name || "") + " dropped " + subject;
    case "item.acquired":
      return (a.name || "") + " " + (cause[d.cause] || "got") + " " + subject;
    case "shop.transaction":
      // Feed quantity suffix (§5.6 / §6.10, live-test 2026-12-30):
      // quantity > 1 appends ` (xN)` after the itemtype slug —
      // `alice sold brass-token (x2) for 10 marks`. Driven by
      // quantity alone; quantity 1 and buy rows stay byte-identical.
      return (
        (a.name || "") +
        (d.direction === "buy" ? " bought " : " sold ") +
        (d.itemtype || "") +
        (d.quantity > 1 ? " (x" + d.quantity + ")" : "") +
        " for " +
        d.price +
        " marks"
      );
    default:
      return "";
  }
}

// --- feed open/close (§6.5) ----------------------------------------------

function setFeedOpen(open) {
  ui.feed.hidden = !open;
  ui.backdrop.hidden = !open;
  ui.feedToggle.setAttribute("aria-expanded", open ? "true" : "false");
}

ui.feedToggle.addEventListener("click", () => {
  setFeedOpen(ui.feed.hidden);
});
ui.feedClose.addEventListener("click", () => setFeedOpen(false));
ui.backdrop.addEventListener("click", () => setFeedOpen(false));

// --- phone map panel (§6.4 L3) --------------------------------------------
// Collapsible panel under the status line, closed by default; the
// open/closed choice persists in localStorage under peermoor.map and
// survives a reload. At ≥900 px the panel lives in the left rail (L5):
// CSS forces it visible there regardless of the stored choice and hides
// the header button, so this wiring only drives the phone. The panel is
// a sibling region outside the transcript; the map render path
// (renderMap) is untouched by open/closed.

function mapOpen() {
  return localStorage.getItem(MAP_KEY) === "1";
}

function setMapOpen(open) {
  ui.mapPanel.hidden = !open;
  ui.mapToggle.setAttribute("aria-expanded", open ? "true" : "false");
  localStorage.setItem(MAP_KEY, open ? "1" : "0");
}

ui.mapToggle.addEventListener("click", () => {
  // Additive re-stick (same live-measure pattern as rebuildChips):
  // opening or closing resizes the transcript's scrollport, and the
  // queued scroll event would flip tracking off while the reader sits
  // at the bottom — re-arm in the same task. Scrolled up → no move
  // (rule 2 holds).
  const t = ui.transcript;
  const atBottom = t.scrollHeight - t.scrollTop - t.clientHeight <= 2;
  setMapOpen(ui.mapPanel.hidden);
  if (atBottom) {
    t.scrollTop = t.scrollHeight;
  }
});

// boot: apply the stored choice (absent = closed by default).
setMapOpen(mapOpen());

// --- keyboard / visual viewport (T14) ------------------------------------
// Phones: when the on-screen keyboard opens, the visual viewport shrinks
// while the layout viewport stays full — pin .app (the root container
// holding header/log/chips/composer) to visualViewport.height so the
// composer rides above the keyboard, and clear the inline height when the
// keyboard closes so the CSS 100dvh takes over again. Feature-detected:
// browsers without window.visualViewport (older desktop engines) never
// reach this code — no listener, no inline height, today's behaviour.
// Desktop steady state: visualViewport.height always equals
// window.innerHeight, so the handler early-returns with nothing to do —
// window resizes behave exactly as before.
// Re-stick reuses the existing live atBottom measure (the ≤2 px
// definition shared by rebuildChips, the map toggle, and the scroll
// handler that maintains `tracking`): the height change resizes the
// transcript's scrollport, so measure before the change and, if the
// reader was at bottom, set scrollTop = scrollHeight in the same task —
// the queued scroll event then measures 0 px and tracking stays on.
// Scrolled up → the viewport does not move (rule 2 holds).

if (window.visualViewport) {
  const vv = window.visualViewport;
  vv.addEventListener("resize", () => {
    // Keyboard open = visual viewport shorter than the layout viewport
    // (1 px rounding slack); equal heights = keyboard closed (and the
    // always-equal desktop case).
    const open = vv.height < window.innerHeight - 1;
    const next = open ? vv.height + "px" : "";
    if (ui.app.style.height === next) return;
    const t = ui.transcript;
    const atBottom = t.scrollHeight - t.scrollTop - t.clientHeight <= 2;
    ui.app.style.height = next;
    if (atBottom) {
      t.scrollTop = t.scrollHeight;
    }
  });
}

// --- boot ----------------------------------------------------------------

connect();
