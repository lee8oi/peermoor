// web/app.js — the browser client (master-design §6). One ES module,
// no build step, no framework. The page never formats world prose:
// transcript lines arrive from the server's renderer, and this file
// builds DOM with text nodes only (createElement + textContent);
// markup strings are never assigned as HTML.

const ROOM_CAP = 500; // transcript lines (§6.4)
const FEED_CAP = 100; // feed rows (§6.5)
const TOKEN_KEY = "peermoor.token"; // sessionStorage only (§6.3)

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

// Always-available verbs (§3.4) render after room-specific chips and
// visually secondary.
const ALWAYS = new Set(["look", "inventory", "status", "help"]);

const $ = (id) => document.getElementById(id);
const ui = {
  roomTitle: $("room-title"),
  hudStats: $("hud-stats"),
  hudMap: $("hud-map"),
  transcript: $("transcript"),
  chips: $("chips"),
  composer: $("composer"),
  input: $("input"),
  status: $("status"),
  statusText: $("status-text"),
  retry: $("retry"),
  loginCard: $("login-card"),
  loginForm: $("login-form"),
  loginName: $("login-name"),
  loginPassword: $("login-password"),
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

function connect() {
  showStatus("Connecting…", false);
  const proto = location.protocol === "https:" ? "wss://" : "ws://";
  ws = new WebSocket(proto + location.host + "/ws");

  ws.onopen = () => {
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
    showStatus("Connection lost.", true);
  };

  ws.onerror = () => {
    // onclose follows and shows the status + Retry; never blank.
  };
}

function send(obj) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(obj));
  }
}

function sendLine(line) {
  // Command separator (§6.4): same OPEN guard as send — a dead socket
  // leaves no dangling rule; separator goes out before the command.
  if (ws && ws.readyState === WebSocket.OPEN) {
    appendSep();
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

    case "lines":
      for (const line of msg.lines || []) appendLine(line);
      break;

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

function appendLine(text, cls) {
  const p = document.createElement("p");
  if (cls) p.className = cls;
  p.textContent = text;
  appendTranscriptChild(p);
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

function rebuildChips(affordances) {
  // Room-specific chips first; always-available verbs last (§6.4).
  const specific = affordances.filter((a) => !ALWAYS.has(a.verb));
  const always = affordances.filter((a) => ALWAYS.has(a.verb));
  const ordered = specific.concat(always);

  // Re-stick on rebuild (§6.4, live-test 2026-12-30): Chrome
  // dispatches a transcript `scroll` when the scrollport height
  // changes — a chips rebuild that wraps to a second row shrinks the
  // pane while scrollTop holds, the at-bottom distance jumps past
  // 2 px, and the queued scroll event flips tracking off. Measure
  // at-bottom live (≤ 2 px, the same definition — not the possibly
  // stale `tracking` boolean) BEFORE the rebuild; after it, if the
  // reader was at bottom, set scrollTop = scrollHeight at once (the
  // queued scroll event then measures 0 px and tracking stays on).
  // Scrolled up → the viewport does not move (rule 2 holds).
  const t = ui.transcript;
  const atBottom = t.scrollHeight - t.scrollTop - t.clientHeight <= 2;

  ui.chips.replaceChildren(
    ...ordered.map((a) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "chip" + (ALWAYS.has(a.verb) ? " secondary" : "");
      b.textContent = a.label || a.verb;
      b.addEventListener("click", () => {
        sendLine(a.arg ? a.verb + " " + a.arg : a.verb);
      });
      return b;
    })
  );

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
  // Exact §3 shape: "Lv 1 · HP 30/30 · XP 0/20 · 0 marks".
  ui.hudStats.textContent =
    "Lv " + msg.level +
    " · HP " + msg.hp + "/" + msg.max_hp +
    " · XP " + msg.xp + "/" + msg.xp_next +
    " · " + msg.marks + " marks";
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

// --- login card (§6.3) ---------------------------------------------------

function showLogin() {
  ui.loginCard.hidden = false;
}

function hideLogin() {
  ui.loginCard.hidden = true;
}

ui.loginForm.addEventListener("submit", (ev) => {
  ev.preventDefault();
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
  const cause = { picked_up: "picked up", looted: "looted", bought: "bought" };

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
      return (a.name || "") + " attacked " + subject;
    case "combat.damage":
      return (a.name || "") + " hit " + subject + " for " + d.amount;
    case "combat.miss":
      return (a.name || "") + " missed " + subject;
    case "combat.ended":
      return d.reason === "died" ? subject + " died" : (a.name || "") + " broke off";
    case "character.died":
      return subject + " died";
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

// --- boot ----------------------------------------------------------------

connect();
