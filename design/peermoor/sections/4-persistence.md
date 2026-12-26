<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/4-persistence.md §N. -->

## 4. Persistence & tick

The AUDITOR answered the brief's §7 questions (relay 2026-12-24, recorded
in `sessions/notes/section4-auditor-answers.md`, answers A1–E11). This
section transcribes those answers as the contract and settles the six
items referred back to the DESIGNER/owner (§4.9). Where this section and
a cross-reference conflict, this section governs.

### 4.1 State model — snapshot-authoritative (A1, A2)

- **The world state is the authority.** It lives in memory and is
  persisted as `data/state.json`. The event log is a **derived journal**
  (`data/events.jsonl`) — it is not event sourcing. Replay never rebuilds
  state; the log is echo only, appended after commit, never read at
  startup, bounded to about 10 000 lines (oldest dropped).
- **Commit point:** at the end of every tick that changed state. Events
  are delivered to observers only **after** the commit.
- **`seq`** persists via `next_seq` in `state.json`; it continues across
  restarts (never restarts at 1 unless the world is reset). `seq` 1 is
  the first event of a fresh world; 0 is never used; gaps are legal. A
  reset (`data/` removed) is the only thing that sends `seq` back to 1.

### 4.2 v1 state shape and save discipline (B3)

`data/state.json`, versioned `version: 1`:

```
{
  "version": 1,
  "next_seq": 0,
  "tick": 0,
  "accounts":  { ... },            // name → {hash, tokens:[…], character: "ch_<16hex>"}
  "characters":{ ... },            // id → character record
  "items":     [ ... ],            // item instance records
  "notices":   [ ... ]             // looking-glass notices
}
```

- **Accounts** carry their resume tokens (hash, expiry) — persisted for
  accounts only (§4.9 item 5) — and, added 2026-12-24, their **character
  binding**: `character` is the charID of the account's player character
  (`""` / absent = the account has no character yet, creation pending,
  §4.12). One account binds to at most one character in the slice.
- **Character record** gains `guest` as a *runtime-only* flag (not
  serialised): a guest character lives in memory and is never written to
  state.json (§4.12.4).
- **Character record** is shared by players and NPCs:
  `{id, name, chartype, room, hp, max_hp, level, xp, marks, dead,
  respawn_at}` (plus pack contents by reference). Player ids are
  `ch_<16 hex>`; NPC ids are `npc-<slug>`.
- **Items**: an item instance has `id, itemtype, holder, room`. Pack = an
  item whose `holder` is a character id; ground = an item whose `room` is
  a room slug.
- **Notices** are in `state.json` (never in `content/`, §7.7):
  `{id, at, author, text}`.
- **Atomic save:** write to a temp file in the same directory → `Sync` →
  close → `rename` over the target → fsync the directory. One save per
  tick, only when dirty; plus a final save on shutdown. Directory `0700`,
  files `0600`.
- **Location:** `-data <dir>` flag, default `data` (gitignored).

### 4.3 Recovery and reset (B4)

- **Survives a restart:** accounts, characters (hp/max_hp/level/xp/marks/
  room/dead/respawn_at), items, notices, tick, next_seq, account tokens.
- **Lost:** at most the uncommitted tick (≤ 100 ms of work).
- **Reset:** `rm -rf data/` — everything is gone, `seq` → 1, charts are
  re-instantiated from `content/`.
- **Downtime does not advance timers:** deadlines are tick numbers
  (§4.7), so a stopped world resumes exactly where it stopped; a dead
  *player* char does not respawn while the world is down.
- **Guests** are ephemeral: no persisted token, no persisted character.
- **Dangling references are a startup error** (fail closed): a state
  record naming a room or content id that does not exist refuses to
  start; the loader never silently re-homes (F10). This matches §7.5's
  "invalid world refused" — both guards fail the start, neither repairs.
- **A content rename does not reach a world that already exists
  (operations note, 036).** Seeded NPCs are persisted on first boot with
  their display names copied from `content/` at that moment; `seedNPCs`
  is idempotent **by id** (`npc-<chartype slug>`), so after a content
  rename an existing `data/` keeps the old NPC names (and the old item
  display names carried in saved item records) until the world is reset
  (`rm -rf data/`, above) or the records are renamed by hand. Fresh
  worlds pick up the new content names at once; slugs never move, so
  nothing else in state.json needs touching.

### 4.4 Seams (B5)

- `render.Snapshot` — confirmed unchanged (read view only).
- `transport.Store` — accounts only: `Exists`, `Authenticate`, `Create`.
  `Position` is dropped; the engine owns characters via `Connect(charID)`.
- `StateSource` — `Status(charID)` and `Safe(room)`, unchanged.
- `Observer.ID` comes from the character record (this fixes F1: the
  observer is the character, never the account name).
- **`CharacterByAccount(account)`** (added 2026-12-24, §4.12): reads the
  account's `character` binding from the **live** state — the 020
  name-equality stopgap is replaced. It returns the bound character, or
  not-found when the account has no binding. Accounts with no binding
  are the "create me a character" case (§4.12.2), not a dead end.
- Tokens are persisted for accounts; the `Tokens` interface stays;
  `Attached` remains runtime-only.

### 4.5 Concurrency (B6)

- **One tick goroutine owns the world** — no world mutex. All mutation
  happens on that goroutine.
- After each commit an **immutable snapshot** is published
  (`atomic.Pointer`); readers (render, transport, `StateSource`) read the
  published snapshot only.
- **In:** a `Submit` queue (lines and session intents). **Out:** a
  per-session `Sink` (FIFO). A slow consumer whose sink overflows is
  closed rather than allowed to block the tick.
- Saves run on the engine goroutine at tick end.
- **SIGTERM:** stop accepting → finish the current tick → final save →
  close sinks; hard timer 4 s (expected under 200 ms).

### 4.6 Verbs: code vs data, and dispatch (C7, C8)

- The registry stays **data**: `verbs.Verb` loses its `Handler` field and
  the `any`-typed `verbs.HandlerFunc` is replaced by an engine-side
  `HandlerFunc` returning `Outcome{Refusal string, Events []event.Event}`.
- The engine holds `map[verbName]HandlerFunc`; a missing handler is a
  **startup error** (all 16 verbs must be wired).
- **Dispatch is queued, drained at the tick boundary** — not synchronous
  inside the read loop. Tick order, every tick:

  1. drain queued submits (parse → resolve → handler → outcome; a
     refusal returns its text to that session only, no seq);
  2. combat rounds;
  3. respawns;
  4. commit → publish snapshot → push events.

- The transport no longer parses or resolves; `Server.act` and the
  session resolver shrink away (F5, F6).

### 4.7 Tick model (D9, D10)

- **Fixed-rate 10 Hz logical tick** (100 ms). `Step()` is called directly
  by tests — no real clock is required to test the world; the loop calls
  `Step` every 100 ms.
- **Deadlines are tick numbers**, never wall-clock times: respawn 60 s =
  **600 ticks**; combat round 1 s = **10 ticks**. All comparisons use the
  tick counter.
- **RNG is owned by the engine** and seeded explicitly, so a run is
  deterministic given its seed.
- No regen (none in §1.7); XP is not time-based.

### 4.8 Delivery — push (E11)

- Delivery is **push**: after commit, walk the tick's events in `seq`
  order, apply §2.3 audience **at emission time from world state**, and
  enqueue to each session's `Sink`. Transport renders `render.Lines`
  from its snapshot and writes.
- Pull is rejected: audience depends on where the observer was when the
  event was emitted, which a pull reader cannot reconstruct. (A pull ring
  is only ever justified if scrollback is needed.)
- **One shared `Sink` for both transports** — the text session and the
  WebSocket session consume the same FIFO stream; `Broadcast` (F3) goes
  away.

### 4.9 The six referred items — resolved

1. **Player death and respawn (§1.7 addendum).** A dead player character
   respawns in the **Exchange** after **60 s (600 ticks)** at full HP,
   keeping level, XP, marks and pack; the engine emits
   `character.respawned` at the Exchange. (Charts follow §1.7: 60 s in
   their home room.)
2. **Hit probability.** A combat round strikes in order (starter first).
   Each strike misses with probability **1 in 4** (i.e. a hit lands on
   3 of 4); a miss emits `combat.miss`. The roll is drawn from the
   engine RNG.
3. **Tick rate and combat round.** Confirmed as the AUDITOR chose: tick
   **10 Hz**, combat round **1 s = 10 ticks**.
4. **Offline progression.** **None.** No timers elapse while the world is
   down; deadlines are tick numbers (§4.3).
5. **Guest sessions.** Confirmed ephemeral: no persisted token, no
   persisted character; a guest's character is discarded when the
   session ends.
6. **Account-name grammar and password (F8).** Account names are
   canonicalised to lower case and must match `[a-z0-9][a-z0-9-]{1,23}`
   (2–24 chars, no leading hyphen); `guest` is reserved (the guest
   keyword) and cannot be an account name. Passwords must be **non-empty
   and at least 8 characters** (≤ 72 bytes — amended §4.13: bcrypt's
   limit); the account name is
   case-insensitive on login. Character display names keep §1.3's rule
   (letters and hyphen, 2–24).

### 4.10 Findings in existing code — implementation checklist

> **As built (2026-12-24, tasks 020–024).** F1–F10 were all fixed and
> closed; the table is the record of the AUDITOR's findings, kept for
> reference only.

Queued as fixes when the engine lands; severity from the AUDITOR:

| # | Sev | Where | Fix |
|---|-----|-------|-----|
| F1 | HIGH | server.go:149, ws.go:352, render.go:54 | Observer uses the character (`Observer{ID: char.ID, Name: char.Name}`), never the account name |
| F2 | HIGH | event/log.go:21-22, :31 | Log always starts at 1 — add `NewWithNext(next)` and restore `next_seq` |
| F3 | MED | ws.go:504 Broadcast, server.go:326 promptLoop | shared Sink for both transports; drop Broadcast |
| F4 | MED | ws.go:88-92 | TokenEntry gains expiry; trust Position over entry.Room |
| F5 | MED | server.go:359/385 sessionResolver | parse+resolve+dispatch move engine-side; Snapshot stays renderer-only |
| F6 | MED | server.go:300-323 act() | silent for 13 verbs — the engine boundary replaces it |
| F7 | LOW | event/log.go | unbounded log, Since scans from 0 — ring ~1000 |
| F8 | LOW | server.go:169-236, ws.go:292 | account-name grammar, non-empty password, case canon (§4.9.6) |
| F9 | LOW | server.go:95-107 genGuest | collision-check the generated guest name |
| F10 | LOW | server.go:241-246 place() | dangling room silently → exchange; must be a startup error (§4.3) |

### 4.11 Open questions

- Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (§1.4).

### 4.12 Account → character binding, creation, guests, NPC seeding

Added 2026-12-24 (DESIGNER) to close the top gap: an account or guest
authenticated and the connection then closed with no frame and no line.
§4.2 now carries the binding field.

**1. Binding field.** `Account.Character string` (`json:"character"`), the
charID of the account's player character. Empty = no character yet. One
account binds at most one character in the slice; a character binds at
most one account. `CharacterByAccount(account)` reads this field from the
live state (on the tick goroutine) — the 020 name-equality stopgap is
retired. A binding naming a missing character is a startup error
(§4.3 fail-closed).

**2. New player character.** Created on first login by the engine, on the
tick goroutine, through a `CreateCharacter(account, name)` intent (queued
like Connect, answered with the new charID):

- id `ch_<16 hex>` (crypto/rand, collision-checked);
- name = the chosen display name, **unique among live characters**
  (case-insensitive); §1.3 amended: character names are one word,
  letters, digits and hyphen, 2–24, starting with a letter — the account
  grammar, so an account name is always a legal default;
- name case (pinned 2026-12-25): the entered name is lower-cased (A–Z
  folded to a–z) before the grammar is checked — `Mara` becomes `mara`;
  capitals are folded, never refused. The stored and displayed name is
  lower case (§5.4); uniqueness compares case-insensitively;
- room `exchange`; HP 30 / max 30; level 1; XP 0; marks 0; dead false;
  chartype empty; guest false.

**3. Name choice.** The character name defaults to the account name; it
may be overridden once, at creation, only:
- text flow: after account creation/authentication, if the account has
  no binding: prompt `new character — name [<account>]: ` — an empty line
  accepts the default, an invalid or taken name re-prompts with the
  reason;
- WS flow: the `login` envelope gains an optional `"character":"…"`
  field; absent = the account name; invalid/taken answers `error` with
  `"name taken"` (or `"invalid character name"`) and the client shows
  the login card again.

**4. Guests.** A guest session creates an **ephemeral** character in
memory (`guest` flag true, id `ch_<16 hex>`, name `guest-<4 letters>`,
room exchange, the same stats as a new player). It is never written to
state.json and is removed from the state map when the session ends; no
token is persisted (§4.9.5). `CharacterByAccount` never sees guests —
the transport carries the guest's charID directly from the creation
intent.

**5. NPC seeding.** On boot, after Load and before the first publish:
for every chartype with a non-empty `room`, if no character with id
`npc-<slug>` exists, the engine creates one — id `npc-<chartype id>`,
name = chartype name, chartype = slug, room = chartype room, HP =
chartype HP (max = HP), level 1, XP 0, marks 0. Seeding is idempotent:
a restart with the character already present changes nothing; a world
reset (`rm data/`, §4.3) re-creates them. Seeded NPCs are persisted on
the next dirty tick like any other character.

**6. What the transports do now.** After authentication: resolve the
binding; if none, run the creation step above; then `subscribe` the
session's sink and `Connect(charID)`. There is no path that closes a
session for lack of a character: every authenticated account and every
guest leaves login with a character in the Exchange.

### 4.13 Wording and rule pins (2026-12-24)

Provisional texts and rules raised by the implementation are pinned here
as the contract:

**Handler refusal texts** (constant in `internal/engine/handlers.go`):
- `You can't start a fight here.` — `attack` in a safe room.
- `You're not in a fight.` — `flee` with no engagement.
- `You already carry that.` — `get` resolves an item already held.
- `You're not carrying that.` — `drop`/`sell` resolves an item not held.
- `The broker is not here.` — `sell`/`list` away from the Exchange.

**Trade rules.** The broker's presence = the room's kind is `exchange` (a
content flag for merchants is a future extension). The broker buys every
itemtype with `value > 0`. `list` output:
`The broker buys: <name> (<n> marks), <name> (<n> marks).` or
`The broker buys nothing.` (one line; itemtypes in content order; names
joined with `, ` and the full stop directly after the last — the gap
before the full stop in the earlier `… .` template was placeholder
spacing, not literal).

**Spoken merchant name (re-pinned 2026-12-25).** The engine's prose uses
the merchant's display name, "the broker" (owner decision 2026-12-25
after the 036 content rename; names.md Area 1). The texts pinned above
and in the §5.6 rows were re-pinned from "the factor" to "the broker":
`The broker is not here.`, `The broker buys nothing.`,
`The broker buys: <name> (<n> marks), ….`, `%s sells <name> to the
broker.` / `%s buys <name> from the broker.` (the §5.6
`shop.transaction` row / `internal/render`); the verb registry summaries
read "sell an item to the broker" / "see what the broker buys". Built as
task 037. The chartype **id** `factor` is unchanged (§1.3) — ids never
follow a display-name change.

**Ids.** Notice ids are `n_<16 hex>` (crypto/rand), mirroring
`ch_<16 hex>`.

**Room listing order.** `renderView.Characters` excludes the dead and
sorts by display name (state carries no arrival order); §5.5's "in
arrival order" is amended to **name order**.

**Fight ends.** `flee`'s `combat.ended` has `actor` = the fleeing
character and `subject` = the other combatant; `reason: "fled"`. A
second `attack` while already engaged is a silent no-op (no event, no
refusal).

**Password cap (amends §4.9.6).** bcrypt rejects inputs over 72 bytes.
The cap is **≤ 72 bytes** (still ≥ 8 characters): `ValidatePassword`
refuses longer passwords; the §4.9.6 sentence "(≤ 256 bytes)" is struck.

**Item argument example (§3.3).** `get brass` — the argument is matched
as a prefix against the display name ("a brass tag") or the itemtype
slug ("brass-token"); "get brass token" is *not* a match for "a brass
tag" (not a prefix) nor for the slug ("brass token" ≠ "brass-token").
The §3.3 example is corrected to `get brass token` → `get brass`.
(The itemtype id `brass-token` is permanent, §1.3; only the display name
moved to "a brass tag" in 036.)

**§4.6 wording as built (confirmed).** `Outcome{Refusal string, Lines
[]string, Events []event.Event, Quit bool}`: a refusal short-circuits
(no events, no seq); `Lines` are session-only read-side output (never
events); `Quit` delivers its lines and then closes the sink (§5.3);
`Item` carries `Lines`; `DefaultHandlers` is installed by `New`;
`SetHandlers` returns an error on a partial map. Read-side verbs build a
fresh snapshot of live tick state (the published snapshot lags the
drain).

### 4.14 Event emitters and the journal (2026-12-24)

Closes the "unemitted events" list: five of the twenty §2.4 types had no
emitter, and the derived journal was not built.

**1. Kill XP and levelling** (in the tick's combat phase, at the death
event): the killer (the other combatant) gains the dead chart's
`Chartype.XP` (0 for a player victim). Emit `character.xp_gained`
(actor: none, subject: the killer, room: the room, data `amount`,
`total`); then, while `XP >= Level*20`: `Level++`, `MaxHP += 5`,
`HP += 5` (capped at MaxHP), emit `character.level_up` (subject: the
character, room, data `level`). The slice numbers are §1.7's: 6 XP for
a bogon, 14 for a line-tapper, level 2 at 20 XP.

**2. Drops.** When a chart dies, each itemtype in its `drops` list
spawns a new item instance on the room's ground (id
`it_<16 hex>`, crypto/rand) and emits `item.dropped` (actor: the killer,
subject: the item, room, data `itemtype`). The §1.7 drop (toll-taker →
brass-token) must fire on death, before the corpse is cleaned up.

**3. Session events.** `session.connected` — audience **room** (audience
table corrected here: the code's `AudienceActor` entry is wrong; §5.6
gives others `<name> appears.` and the actor "—", which only a room
audience can produce). Actor the character; room the connecting
character's room; emitted when a session's character is connected (the
`Connect` intent). `session.disconnected` — audience room; actor the
character; room where they stood; emitted at `Disconnect`; renders
`<name> leaves.` (the actor gets no line).

**4. Notices read-back (§7.7).** Whenever the §5.5 room block is
delivered for an exchange-kind room — on arriving in the Exchange
(`go`, `flee`), on respawn return to it, on login/attach placement
there, and on `look` there — the looking glass is listed after the
block: the newest **5** notices in posting order, one line each:
`On the looking glass: "<text>" — <author display name>.`; none when the
board is empty. The author is resolved through the character record; a
missing author renders `unknown`.

**5. `events.jsonl` journal (§4.1).** The derived journal is written
after each dirty commit: append one JSON line per event of the tick
(`seq`, `at`, `type`, `actor`, `subject`, `room`, `data`), bounded to
about 10 000 lines (oldest dropped), never read at startup, never
authoritative. Any write failure is logged and never fails the tick
(the snapshot save stays the commit).

### 4.15 Chart behaviour: `aggressive` and `schedule` (E1/E2) (2026-12-26)

Two §7.3 fields that the v0.1.0 engine parses and validates but never
reads. This section pins their behaviour so an area can be authored
against them. **No new event types** (the §2.4 set stays at 20), **no
content-schema change**, **no state-schema change**.

**1. `aggressive` — attacks on sight.**

- *Phase.* A new **sight** phase in `Step`, between the drain (1) and
  combat rounds (2): after this tick's submits, before this tick's
  rounds, so a fight a chart opens on tick T has its first round on
  tick T+10 — the same cadence as a player-opened fight (§4.9.3).
- *Trigger.* An aggressive chartype's NPC (`npc-<chartype id>`) that is
  alive and in no engagement starts a fight with a living **player**
  character in the same room when the player is in no engagement either
  and the room is not `safe`. The NPC is the **starter** (§4.9.2: the
  starter strikes first).
- *Targets.* Player characters only — NPCs never attack NPCs. A chart
  whose damage is 0 (`aggressive: true, damage: 0, hp: 0` is legal
  content per §7.5) starts nothing.
- *Order.* Deterministic: chartypes in `content/` order, then within a
  chartype NPCs by character id ascending, then eligible players by
  character id ascending; at most one fight opened per NPC per tick; an
  NPC whose first eligible player is already engaged tries the next,
  else nothing.
- *Events.* `combat.started` with actor the NPC and subject the player —
  the same event a player-opened fight uses. Its `Data` stays `{}`.
- *Render (§5.6 amendment).* An observer who is the **subject** of
  `combat.started` sees `<attacker name> attacks you.` (second person);
  the actor's view stays `You attack <name>.`; others see the existing
  `<n1> attacks <n2>.`. (The attacker is an NPC with no session, so the
  actor's view is unreachable for NPC-initiated fights; a player who is
  attacked gets the defender line.)
- *No aggro memory.* The fight is an ordinary engagement: fleeing breaks
  it (§3.2), and the NPC — stationary — attacks again the next tick it
  sees a player in its room.
- *Out of scope.* Charts never flee and never leave an engagement;
  combat does not check the room once engaged (unchanged from v0.1.0).
- *Slice consequence.* The shipped bogon and line-tapper carry
  `aggressive: true` (inert until now). E1 therefore changes the slice
  the moment it lands. To keep the shipped slice and the acceptance run
  as they are, the E1 task also sets those two chartypes to
  `aggressive: false` — display and ids untouched; the slice's mobs stay
  passive until an area authors aggressive charts deliberately (area 5,
  numbers authored with it).

**2. `schedule` — patrol order.**

- *Meaning.* `schedule` is a loop. A chartype with a non-empty
  `schedule` and a `room` walks its list in order, one room per patrol
  step, cycling forever. `room` is the spawn and the first room of the
  loop.
- *Cadence.* One step per **`PatrolTicks` = 100 ticks (10 s)**; every
  patrolling NPC steps on ticks where `Tick % 100 == 0`, in `content/`
  order then character id ascending. (A per-chartype interval is a
  later content field if wanted; one constant now.)
- *A step.* From the current room, find its index in the schedule and
  move to the next entry, wrapping last → first. The move requires an
  announced exit from current to next (validation below guarantees one).
  A dead chart does not step. A chart whose room is not in its schedule
  stays put. A chart engaged in combat skips its patrol step for that
  tick (per-tick: when the engagement ends, the next cadence tick steps
  the loop from wherever the chart stands).
- *Events.* The same `room.left` + `room.entered` pair a player move
  emits (§2.4): actor the NPC, room as for any move, `direction` the
  exit's direction (and `to` / `from` room slugs). The existing renderer
  gives the room `<name> arrives.` / `<name> leaves <dir>.`; no §5.5
  block is delivered (session-only lines belong to a session, an NPC has
  none).
- *Persistence.* The room change dirties the tick and is saved on the
  normal commit path; a restart resumes the chart wherever state.json
  holds it.
- *Composition.* An aggressive patrolling chart runs the sight phase in
  every room it stands in.

**3. Validation additions (§7.5 rule 3).** Two schedule checks join
References:

- every consecutive pair in `schedule`, **including the wrap** from last
  to first, is joined by an announced exit from the first room to the
  second (checked once per pair — rule 4 already gives the reverse
  exit, so "an announced exit between them" holds in both directions);
- when `schedule` is non-empty and `room` is set, `room` is
  `schedule[0]` (the spawn is the start of the loop).

An empty schedule stays stationary — every chart in the shipped slice is
stationary.

**As built (task 040, confirmed 2026-12-25).** Step order is drain →
sight → combat rounds → respawns → **patrol** → stamp: patrol runs after
respawns and before the seq stamp, so a chart whose respawn falls due on
a cadence tick revives first and may step that same tick. Sight keys on
the chartype field (any chart instance), not on the `npc-` id. Within a
chartype, NPCs are ordered by character id ascending alongside the
player order.

**As built (task 043, 2026-12-26).** A scheduled chart engaged in
combat skips its patrol step for that tick (folded into the §4.15.2
step bullet above). The skip is per-tick: when the engagement ends, the
next cadence tick steps the loop from wherever the chart stands; dead,
out-of-schedule and empty-schedule behaviour is unchanged.

---

