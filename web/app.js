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
  send({ kind: "input", line });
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

function appendLine(text, cls) {
  const p = document.createElement("p");
  if (cls) p.className = cls;
  p.textContent = text;
  ui.transcript.appendChild(p);
  while (ui.transcript.childElementCount > ROOM_CAP) {
    ui.transcript.removeChild(ui.transcript.firstElementChild);
  }
}

// --- state + affordance chips (§6.4, §6.9 server-side) ------------------

function applyState(msg) {
  currentState = msg;
  ui.roomTitle.textContent = msg.title || msg.room || "";
  rebuildChips(Array.isArray(msg.affordances) ? msg.affordances : []);
}

function rebuildChips(affordances) {
  // Room-specific chips first; always-available verbs last (§6.4).
  const specific = affordances.filter((a) => !ALWAYS.has(a.verb));
  const always = affordances.filter((a) => ALWAYS.has(a.verb));
  const ordered = specific.concat(always);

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
      return (
        (a.name || "") +
        (d.direction === "buy" ? " bought " : " sold ") +
        (d.itemtype || "") +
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
