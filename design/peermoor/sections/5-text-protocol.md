<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/5-text-protocol.md §N. -->

## 5. Text protocol & prose renderer

The plain-text socket is the canonical surface: a telnet-ish, line-based
UTF-8 stream. "Telnet-ish" describes this wire only — a bare TCP line
stream with no option negotiation — not peermoor's transport model.

Both transports from the brief remain: (1) this plain-text TCP socket and
(2) the browser WebSocket on `ws/` (§6). They are peers on one session
layer over one event stream — neither replaces the other. Nothing in §5
is browser-specific, and nothing in §6 may change a line defined here;
the browser presents the same events, with a structured envelope for
widgets.

### 5.1 Wire

- Transport: one TCP listener, plain, no negotiation. No telnet option
  processing (no IAC, no NAWS): input bytes are taken as UTF-8 text.
- Line ending: input accepts `\n`, `\r\n`, or bare `\r`; output always
  ends a line with `\r\n` (so any client, telnet or nc, renders cleanly).
- Encoding: UTF-8, no BOM. Control characters other than tab are stripped
  from input; input lines longer than 512 bytes are truncated at a rune
  boundary.
- Flow: the server writes lines as events occur. There is no pagination
  and no "press enter to continue" in the slice.
- Keepalive: an idle TCP connection carries no application-level ping in
  the slice (the ws package handles its own pings, §6).
- One connection = one session; a second login on the same account takes
  over (the older connection is told "You have been disconnected." and
  closed).

### 5.2 Lines the server writes

Every server → client line is exactly one of:

| Kind | Shape | Example |
|------|-------|---------|
| prose | plain text | `The Exchange is a brick square.` |
| prompt | `> ` with no newline, re-issued before each read | `> ` |
| refusal | `You ...` — one line, actor only | `You can't go that way.` |
| blank | empty line | — |

There is no markup, no colour, no ANSI in the slice. The renderer is
plain text only; a colour policy (if one ever ships) is a later addition
behind a client capability check. Nothing a client needs to parse, ever:
the text stream is for humans.

### 5.3 Session flow

```
connect
  -> "Peermoor — the lattice is open." (1 line)
  -> login prompt:   "name: "   (account name; "guest" for a guest session)
  -> password:       no prompt bytes are written (the client's terminal
                     does not echo input; the server never echoes anyway)
  -> on success:     room description (5.5) + prompt
  -> on failure:     "No such account." and re-prompt, 3 tries then close
```

- **Guest**: typing `guest` at the name prompt creates a guest session
  with a generated character name (`guest-<4 letters>`), no password.
  The guest character is ephemeral (§4.12.4).
- **New account**: an unknown name asks `new account — password: ` and
  then `confirm: `; mismatch restarts at the name prompt (no line).
  Account creation is in-slice; bcrypt hashing is the store's business (§4).
  If the account has no character yet (§4.12), the flow then asks
  `new character — name [<account>]: ` — an empty line accepts the
  default.
- **"No such account."** is the answer for a wrong password on an
  existing account (never reveal which of name or password was wrong);
  an unknown name goes straight to the new-account flow.
- After login the character is placed where it was last left (persisted
  position) — for a new character, the Exchange.
- On entering the Exchange (and on `look` there) the room block is
  followed by the looking-glass lines (§4.14.4); the same holds on
  respawn return and login/attach placement in the Exchange (§5.5).
- `quit` closes the connection after one line: `You step out of the
  lattice.`

There is no separate "account or guest" stage: the name prompt is the only
gate, and guest is simply a name.

### 5.4 Renderer: the rules

The renderer is a pure function of (event, observer, world snapshot). It
is the **only** place prose is produced. Audience filtering (§2.3) runs
first; the renderer then sees only events the observer receives.

- **Second person** for the actor's own view, **third person** for other
  observers. The actor gets a different line only where the table below
  gives one; otherwise the third-person line stands with the observer's
  own name never printed in the second person.
- One event = one or more lines; never zero for a visible event. A room
  description is a block separated from the event stream by a blank line.
- Names are lowercase display names as authored ("a bogon", "the
  broker").
- Present tense for describing what the room looks like now; past tense
  for things that just happened.

### 5.5 Room description block

On entering a room (and on `look`):

```
<Room name>
<description>

Exits: north, east.
You see a brass tag.
Also here: the broker.
```

- The description is the authored room text (`Room.Description`).
- The Exits line lists announced exits' directions in fixed order north,
  south, east, west; absent if none. (Withdrawn links are not listed.)
- `You see ...` lists ground items, one line, names as display names;
  absent if none.
- `Also here: ...` lists characters in the room other than the observer,
  comma-separated, in name order (amended §4.13: state carries no
  arrival order); the dead are not listed; absent if none.

**Delivery (pinned 2026-12-25).** The block is delivered whenever a
character arrives in a room — `go`, `flee`, respawn return — on
login/attach placement, and on `look` (which re-renders it). When the
arrival emits `room.entered`, the actor's §5.6 line comes first
(`You go north.`), then one blank line (§5.4), then the block. On a
respawn return, where `character.respawned` leads and no `room.entered`
fires, the same separator applies: the event line, one blank line, then
the block. Placement and `look` carry no separator — nothing event-shaped
precedes them. The block is session-only lines: never an event, no seq.
In a room whose kind is `exchange` the §4.14.4 looking-glass lines follow
the block. Before this pin the engine delivered the block on entry to
the Exchange only (plus placement and `look`); "On entering a room" is
confirmed in its wider reading. Built as task 035 (2026-12-25):
`roomBlockLines` in the engine (`afterEvent` = the one separator blank)
serves `go`, `flee`, respawn return, placement and `look`; the transports
no longer render the block themselves.

### 5.6 Event → line table

Third-person line (seen by others in the room) and the actor's own view.

| Event | Actor's view | Others in the room |
|-------|--------------|--------------------|
| `room.entered` (from a room) | `You go north.` | `<name> arrives.` |
| `room.entered` (from "") | `You arrive in <Room name>.` | `<name> arrives.` |
| `room.left` | — (no line; the entered line covers it) | `<name> leaves north.` |
| `chat.spoken` | `You say, "text"` | `<name> says, "text"` |
| `emote.performed` | `<text>` | `<name> <text>` |
| `notice.posted` | `You post a notice: text` | `A new notice is on the looking glass: text` |
| `link.announced` / `link.withdrawn` | `<Room name> announces <dir>.<br>` / `<Room name> withdraws <dir>.` | same (world) |
| `combat.started` | `You attack <name>.` | `<name> attacks <n>.`; its subject sees `<n1> attacks you.` (§4.15) |
| `combat.damage` | `You hit <name> for N. (HP a→b)` | `<n1> hits <n2> for N.` |
| `combat.miss` | `You miss <name>.` | `<n1> misses <n2>.` |
| `combat.ended` (fled) | `You break off.` | `<name> breaks off.` |
| `combat.ended` (died) | — (death line follows) | — |
| `character.died` | `You are dead.` | `<name> is dead.` |
| `character.respawned` | `You return to the lattice at <Room name>.` | `<name> appears.` |
| `character.xp_gained` | `You gain N XP. (total)` | — (actor only) |
| `character.level_up` | `You reach level N.` | `<name> reaches level N.` |
| `item.dropped` | `You drop <name>.` | `<name> drops a brass tag.` |
| `item.acquired` | `You pick up <name>.` / `You buy <name>.` | — (actor only) |
| `shop.transaction` | `You sell <name> for N marks.` | `<name> sells a brass tag to the broker.` |
| `session.connected` | — (description follows) | `<name> appears.` |
| `session.disconnected` | — | `<name> leaves.` |

- `room.left` and `room.entered` always arrive together for a move; the
  actor sees only the entered line (its refusal-free confirmation), others
  see both lines in that order: who left and where, then who arrived.
- Refusal lines (§3.6) are appended by the verb layer, not by the event
  renderer; they never carry a blank line.

### 5.7 `look`, `status`, `inventory` output

- `look` re-renders the §5.5 block.
- `status`: `<name> — level N, HP h/max, XP x/N — N marks` (one line).
- `inventory`: `You carry: a brass tag (x1).` or `You carry nothing.`
- `who`: `Attached: name, name, ...` in connection order.
- `help` uses §3.6's format.

### 5.8 Resolved from implementation (confirmed 2026-12-23)

- **Second-person recipient.** The `actor`-audience rule delivers to
  `Actor.ID` else `Subject.ID` (§2.4). Where §5.6's row addresses the
  *subject* — `character.died`, `character.respawned`,
  `character.xp_gained`, `character.level_up` — the second-person line
  goes to the subject (the one who died / returned / gained), not to the
  `actor` field (which is the killer or empty). Confirmed.
- **Pinned wording:** `You gain N XP. (total T)`; `item.acquired` with
  `cause: looted` → `You loot <name>.`; the buy direction mirrors the sell
  lines (the slice never emits it); empty `who` → `Attached: nobody.`;
  every list line ends with a full stop.
- **Session flow:** the password stage writes no bytes; no
  "account or guest" stage exists (the earlier diagram line was an
  artefact and is removed from §5.3); new-account password mismatch
  restarts silently at the name prompt; wrong password → `No such
  account.` with three tries, then close.
- **Seams confirmed by §4.4:** `render.Snapshot` unchanged;
  `transport.Store` is accounts only (Exists, Authenticate, Create —
  Position dropped); delivery is push through one shared per-session
  Sink for both transports (§4.8).

### 5.9 Resolved by §4 (2026-12-24)

- Delivery is **push** from the engine into a per-session `Sink`; the
  text session renders `render.Lines` from its snapshot and writes
  (§4.8). The line contract above is unchanged by the transport.
- §6: the browser view must present the same text for the same events;
  any richer presentation is additive and must not change these lines.

---

