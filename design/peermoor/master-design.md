# Peermoor — master design

Status: complete — §1–§8 written. §4 folded 2026-12-24 (AUDITOR A1–E11); §4.12–§4.14 added 2026-12-24 (binding & creation; wording pins; emitters); §8 implementation plan written 2026-12-24; §4.12.2, §4.13 and §4.14.4 pinned 2026-12-25 (name case; list punctuation; block on entry, glass on placement and respawn). 2026-12-25: §5.5 respawn separator confirmed as built (035); x/crypto closure and the owner's theme-per-area names steer recorded (Roadmap); names.md revised theme-per-area and accepted by the owner — 036 applied it to content/ and 037 re-pinned the engine prose; §4.13 re-pinned to "the broker" wording (§4.13 "Spoken merchant name"), and the doc's display-name examples refreshed to the 036 names (§1.4, §1.7, §3.2, §5.5, §5.6, §5.7, §6.5, §7.3, §8, §4.3 operations note).
Input: `design/peermoor/brief.md` (owner). Licence: MIT (owner, 2026-12-24).

Standing rule (owner, in-session 2026-12-23): dependencies are the Go stdlib
plus Go team modules only. No third-party packages. Hand-roll for control,
licensing, and customisation.

## Roadmap

| § | Section | State |
|---|---------|-------|
| 1 | Vocabulary & world model | written 2026-12-23 |
| 2 | Event taxonomy | written 2026-12-23 |
| 3 | Verb registry | written 2026-12-23 |
| 4 | Persistence & tick (AUDITOR A1–E11, folded 2026-12-24) | written 2026-12-24 |
| 5 | Text protocol & prose renderer | written 2026-12-23 |
| 6 | Browser view & the slice widget | written 2026-12-23 |
| 7 | Builder schema & validation | written 2026-12-23 |
| 8 | Implementation plan (task-file format) | written 2026-12-24 |

Each section is a separate DESIGNER session. Sections accumulate here; none
restates another.

Recorded owner constraints:
- §6 Browser view: the interface is responsive — the same browser client
  must work on mobile devices and desktop browsers (owner, in-session
  2026-12-23).
- Brief §7 questions are answered by the AUDITOR and folded into §4
  (2026-12-24).
- Dependencies: `golang.org/x/crypto` (bcrypt) stays — a Go team module
  under the standing rule; no move to `crypto/pbkdf2` (owner, 2026-12-25;
  brief §8 closed).
- In-fiction names: no single world direction — theme-per-area naming,
  each area of the map with its own coherent networking vocabulary
  (owner, 2026-12-25; revised proposal at `design/peermoor/names.md`,
  superseding the 2026-12-24 directions and slot table).

---

## 1. Vocabulary & world model

### 1.1 Register and word list

The world speaks ordinary networking words in their ordinary senses. No
invented slang, no leetspeak, no hacker-cinema vocabulary. Working-class
frontier and civic register: clerks, brokers, keepers, freight, ledgers,
notices, tolls.

**Words the world uses**

| Word | Meaning |
|------|---------|
| lattice | the whole world: every realm, room and link. The map. |
| realm | an autonomous division of the lattice — a named territory that keeps its own rooms and announces its own links. |
| exchange | neutral ground where realms meet; a room. The town square is an exchange. No realm owns it. |
| room | a single place a character can be in. The unit of presence and of the map. |
| link | a connection between two rooms. Announced (open) or withdrawn (closed). |
| hop | one traversal of one link. Distance is counted in hops. |
| gate | the border room where a realm admits traffic from the next realm or from unpeered ground. |
| backbone | a trunk route across unpeered ground — the main road between gates. |
| last mile | the final stretch from a route to a destination room. |
| unpeered | ground no realm has announced: the wilds. |
| looking glass | the public window — the notice and echo board in the exchange. |
| announce / withdraw | the two peering acts: announce opens a link, withdraw closes it. (Verbs; see §3.) |
| account | the human identity that logs in. Out of the world. |
| player | the human at the keyboard. |
| character | the in-world body: what moves, fights, carries. |
| npc | a character not driven by a player. |
| mob | a hostile, combat-capable NPC. |
| broker | the Exchange's merchant. A title, not a species. (chartype id `factor`, §1.3) |
| item | a portable thing, on the ground or carried. |
| ground | the floor of a room: where items lie. |
| pack | what a character carries. |

**Words the world does not use**: cyber-anything, cyberspace, jack in, ICE,
matrix, netrunner, deck, avatar, neon, chrome, corpo, mainframe.

**Register rules**: second person, present tense; short declarative
sentences; describe what is there, never how to feel about it. The world is
dry, civic, and a little tired — not menacing, not whimsical.

### 1.2 Entity model

Two layers: **content** (authored, versioned, loaded from `content/`) and
**state** (runtime, persisted).

| Noun | Layer | Identity | Notes |
|------|-------|----------|-------|
| realm | content | slug | id, name, blurb |
| room | content | slug | id, name, realm (or none), kind, description, exits, flags |
| exit (link) | content, on the room | direction | target room id + state announced \| withdrawn |
| itemtype | content | slug | template: name, description, value |
| chartype | content | slug | template for an NPC or mob: name, description, hp, damage, xp, drops, schedule, aggressive |
| character | state | instance id | an instance of a player or of a chartype; the only thing that is *in* a room and acts |
| item | state | instance id | an instance of an itemtype; on a room's ground or in a character's pack |
| account | store | account id | login identity; bound to one character in the slice |

**One body, two drivers.** A player character and an NPC are the same
`character` record. They differ only in what drives them (a human session or
a schedule). Nothing in the world model branches on "is there a human
attached" — that is a runtime fact, not a type.

**Links are content, their state is live.** A room declares its exits with a
target; each exit carries a runtime state, announced or withdrawn. The slice
ships every link announced.

### 1.3 Identity rules

- **Slug grammar** for realm, room, itemtype, chartype ids:
  `[a-z][a-z0-9-]{0,31}`. A slug names one thing forever: once shipped,
  never reused for something else (ids appear in saved state and in the
  event history).
- **Display names** are separate from ids: free text, changeable, not keys.
- **Instances** get opaque ids from the store; the type slug travels with
  them.
- **Directions** in the slice: north, south, east, west (short forms n/s/e/w
  in text only). All links in the slice are two-way.
- **Character names** are single words (letters, digits and hyphen,
  2–24 chars, starting with a letter — amended §4.12.2 so an account
  name is always a legal default), unique among live characters
  (case-insensitive); the verb parser uses them to find targets.

### 1.4 The slice map

Seven rooms: the exchange, the gate, and five rooms of unpeered ground.

```
                   [ yard ]
                      |
[ spur ] — [ backbone ] — [ loop ] — [ cut ]
                      |
                   [ gate ]
                      |
                 [ exchange ]
```

The graph is by id and is permanent; the display names below are the
2026-12-25 theme-per-area pick (036, `design/peermoor/names.md`):

| id | name | kind | realm | exits | contents | role |
|----|------|------|-------|-------|----------|------|
| `exchange` | The Exchange | exchange | peermoor | north→gate | the broker; the looking glass | start room, social centre; safe |
| `gate` | The Gate | gate | peermoor | south→exchange, north→backbone | — | border of the realm; safe |
| `backbone` | The Trunk | route | — | south→gate, west→spur, east→loop | — | trunk junction of the wilds |
| `spur` | The Stub | wild | — | east→backbone | a bogon | first fight |
| `loop` | The Local Loop | route | — | west→backbone, north→yard, east→cut | — | crossroads |
| `yard` | The Cable Yard | wild | — | south→loop | — | quiet dead end; geography only |
| `cut` | The Cut | wild | — | west→loop | a line-tapper | harder fight; drops the brass tag |

Room kinds: `exchange`, `gate`, `route`, `wild`. Only `exchange` and `gate`
carry the `safe` flag (no combat). Wild and route rooms have no realm.

**Slice cast**

| id | display name | where | notes |
|----|--------------|-------|-------|
| `factor` | the broker | exchange | merchant; buys brass tags; does not fight |
| `road-tramp` | a bogon | spur | weak mob |
| `toll-taker` | a line-tapper | cut | less-weak mob; drops `brass-token` |

**Slice item**

| id | display name | notes |
|----|--------------|-------|
| `brass-token` | a brass tag | dropped by the line-tapper; the broker buys it |

**Ids are permanent.** Chartype ids `factor`, `road-tramp`, `toll-taker`
and itemtype id `brass-token` predate the renames and never change
(§1.3: a slug names one thing forever); only display names and
description text follow a naming pick.

### 1.5 Open questions for the owner

- In-fiction names — **decided 2026-12-25**. Steer: theme-per-area
  naming (each area of the map carries its own coherent networking
  vocabulary), not one whole-world direction. The owner accepted all
  four areas of `design/peermoor/names.md` (revised 2026-12-25) and
  task 036 applied them: the map names (The Trunk, The Stub, The Local
  Loop, The Cable Yard), the cast (the broker, a bogon, a line-tapper)
  and the item (a brass tag). Umbrella words unchanged: *the lattice*,
  *Peermoor*, *the Exchange*, marks, the looking glass. Ids are
  untouched (§1.3).
- Licence: MIT (owner, 2026-12-24) — **decided**.

### 1.6 Open questions for the PLANNER / AUDITOR

- Whether wild rooms stay realm-less (decided here: yes) — carried into §7
  (realm absent = realm-less).

### 1.7 Deferred answers (settled after 001/002 were built)

These close the questions left open in §1 and deferred by the owner, in the
terms the code already uses. Numbers are slice values, not engine limits.

**Slice numbers**

| Thing | HP | Damage | XP | Other |
|-------|----|--------|----|-------|
| player character | 30 | 4 | — | starts level 1, 0 XP |
| a bogon (`road-tramp`) | 10 | 2 | 6 | respawns 60 s after death, in `spur` |
| a line-tapper (`toll-taker`) | 16 | 4 | 14 | respawns 60 s after death, in `cut`; drops `brass-token` |
| the broker (`factor`) | — | 0 | 0 | not combat-capable |
| a brass tag (`brass-token`) | — | — | — | value 5 marks (the broker buys at value) |

- **Player death and respawn (§4.9.1):** a dead player character respawns
  in the Exchange after 60 s (600 ticks) at full HP, keeping level, XP,
  marks and pack.
- Levelling: level 2 at 20 XP. A level-up adds +5 max HP (and heals that
  amount) and +1 damage. Beyond level 2 the same step repeats (20 XP each);
  the slice only guarantees the level-2 step is reachable.
- Damage is a fixed number, not a range: attacker's Damage per landed blow.
  A character at 0 HP dies.
- Currency is **marks** (ordinary coin). The broker *buys* brass tags at
  value — the slice direction is sell-to-broker only.
- All timings in this doc are seconds; §4.7 converts them to a 10 Hz tick
  (1 s = 10 ticks; 60 s = 600 ticks).

**Settled nouns and shapes**

- **The looking glass** is the notice board in the Exchange; one entry is a
  **notice**. Notices are world audience (everyone attached sees them).
- **Schedule**: `Chartype.Schedule` is a list of room slugs in patrol order;
  empty means stationary. Every chart in the slice is stationary (empty).
  The field is always present in Go, omitted in JSON when empty.
- **Realm-less rooms**: the `realm` key is absent in JSON; the loader reads
  absent as `""`. No sentinel value.
- **In-fiction names** (decided 2026-12-25): the whole is *the lattice*;
  the home realm is *Peermoor*; its seat is *the Exchange*. Owner
  decision 2026-12-25: theme-per-area naming, all four areas of
  `names.md` accepted and applied in task 036 (§1.4 has the names in
  force).

---

## 2. Event taxonomy

### 2.1 Contract

The engine emits typed events. Every view — the text renderer (§5), the
browser client (§6), the notice board — reads the same events and nothing
else. No view parses prose. An event is a fact that has happened; it is
never edited and never withdrawn.

This section defines the **interface** — the envelope, the naming rule, the
audience rule, and the slice's event set. Whether the event log is itself
the state or a journal beside a state snapshot was the AUDITOR's call;
§4.1 settles it: the log is a derived journal beside the authoritative
snapshot. The taxonomy is unaffected.

### 2.2 Envelope

```
Event
  seq      uint64    monotonic per world, assigned in emission order,
                     never reused (gaps allowed after a restart)
  at       time.Time UTC, recorded for display; never used for ordering
  type     string    "subject.verb" — from the closed set in 2.4
  actor    Ref       who caused it; zero Ref for world-caused events
  subject  Ref       who/what it happened to; zero Ref if none
  room     string    room slug where it happened; "" = world scope
  data     object    per-type fields (2.4); fields not listed are absent
```

`Ref` is `{kind, id, name}`:

| kind | id | name |
|------|----|------|
| `character` | character instance id | display name ("a bogon") |
| `item` | item instance id | display name ("a brass tag") |
| `room` | room slug | room name |
| `realm` | realm slug | realm name |
| `system` | — | "" |

`seq` is the only order. Transport delivers to each observer in `seq`
order. `at` is for display and for the notice board.

### 2.3 Audience

Audience is **not stored** on the event; it is fixed per type by the table
in 2.4 and applied by the view:

- `room` — every character currently in `room`, except the actor, who gets
  the self view (the renderer's second-person line);
- `actor` — only the actor's own session;
- `world` — every attached session, and the notice board.

Rules: a view filters by audience first, then renders. The text renderer
and the browser widget must agree on the audience table because it is part
of the event contract, not of either view.

### 2.4 Slice event set

Naming rule: `subject.verb`, lower-case ASCII, dot-separated, the verb in
past tense (or a noun when the act is a transaction). A shipped name is
never renamed or reused — views key on it.

**Presence and movement** (audience `room` unless noted)

| type | actor | subject | room | data |
|------|-------|---------|------|------|
| `session.connected` | character | — | where they are | `{}` — audience `room` (others see `<name> appears.`; the actor gets no line, the room description follows, §5.6) |
| `session.disconnected` | character | — | where they are | `{}` |
| `room.entered` | character | — | destination | `from` (room slug or ""), `direction` (n/s/e/w) |
| `room.left` | character | — | origin | `to` (room slug), `direction` |

**Talk**

| type | actor | subject | room | data |
|------|-------|---------|------|------|
| `chat.spoken` | character | — | room | `text` |
| `emote.performed` | character | — | room | `text` |
| `notice.posted` | character or system | — | `exchange` | `text` — audience `world` |

**Links**

| type | actor | subject | room | data |
|------|-------|---------|------|------|
| `link.announced` | system | room (target) | room | `direction`, `target` — audience `world` |
| `link.withdrawn` | system | room (target) | room | `direction`, `target` — audience `world` |

**Combat** (audience `room`)

| type | actor | subject | data |
|------|-------|---------|------|
| `combat.started` | attacker | defender | `{}` |
| `combat.damage` | attacker | defender | `amount`, `hp_before`, `hp_after` |
| `combat.miss` | attacker | defender | `{}` |
| `combat.ended` | attacker | defender | `reason` (`died` \| `fled`) |
| `character.died` | killer | the dead | `{}` |
| `character.respawned` | — | the returned | `room` — audience `room` |

**Character progress** (audience `actor` unless noted)

| type | actor | subject | room | data |
|------|-------|---------|------|------|
| `character.xp_gained` | — | character | — | `amount`, `total` — audience `actor` |
| `character.level_up` | — | character | room | `level` — audience `room` |

**Items and trade**

| type | actor | subject | room | data | audience |
|------|-------|---------|------|------|----------|
| `item.dropped` | character | item | room | `itemtype` | `room` |
| `item.acquired` | character | item | room | `itemtype`, `cause` (`picked_up` \| `looted` \| `bought`) | `actor` |
| `shop.transaction` | character | — | room | `itemtype`, `quantity`, `price`, `direction` (`sell` \| `buy`) | `room` |

**Audience resolution, confirmed.** An `actor`-audience event is delivered to
the session of `actor` when set, otherwise to the session of `subject`
(the recipient). `character.xp_gained` uses this: it has no actor, and its
subject is the character who gained the XP. No separate "subject" audience
class exists. (Implemented in `internal/event/log.go`, `Sees`.)

**Count.** The slice event set in these tables is exactly 20 types. (An
earlier relay said 26; that was a miscount — the doc's tables are the
authority and no type was omitted.)

**Not events.** A refused verb (unknown word, no such target, link
withdrawn, nothing to buy) is *not* a world event: the verb layer returns
the refusal text to the actor's session only (§3). Keeping refusals out of
the stream keeps the log a record of what happened, not of what was tried.

### 2.5 What each view reads

- **Text renderer (§5)**: every type in 2.4, filtered by audience, into
  second-person lines for the actor and third-person for the room.
- **Browser widget (§6)**: `room.entered`, `room.left`, `chat.spoken`,
  `emote.performed`, `notice.posted`, `combat.*`, `character.died`,
  `character.level_up`, `item.dropped`, `item.acquired`,
  `shop.transaction` — the single slice widget is a live event feed over
  these, rendered with DOM text nodes only.
- **Notice board (looking glass)**: `notice.posted` and `link.*`.

### 2.6 Resolved by §4 (2026-12-24)

- **The log is not the state.** State is snapshot-authoritative
  (`data/state.json`); `events.jsonl` is a derived, bounded journal,
  never read at startup (§4.1).
- **`seq` continues across restarts** via persisted `next_seq`; it starts
  at 1 on a fresh world and resets only with a world reset (§4.1).
- Delivery is push after commit, audience applied at emission time (§4.8).

Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (see §1.4).

---

## 3. Verb registry

### 3.1 Shape

A verb is a registry entry plus a handler. The entry is data the parser,
the help text and the GUI all read; the handler is Go code that alone
touches world state. The line is: **everything a caller needs to know
before dispatch is data; everything that happens after dispatch is code.**

```go
type Verb struct {
    Name       string      // canonical, lower-case: "look", "go", "say"
    Aliases    []string    // "l", "n", "s", "e", "w" — never a canonical name
    ArgShape   ArgShape    // none | word | text | item | target
    Targets    []TargetKind // what the verb may point at: room, exit, character, item, self
    Guild      string      // group for help and GUI affordance panels
    Summary    string      // one line, imperative: "walk through an exit"
    Handler    HandlerFunc // (ctx, actor, args) -> outcome
}
```

- `Name` is unique across the registry; aliases are unique across all
  names and aliases. A duplicate is a startup error, not a last-wins map.
- The registry is a fixed table built in Go. It is not loaded from
  `content/`: verbs are engine behaviour, not authored world data. (New
  verbs ship as code.)
- `ArgShape`:
  - `none` — no argument (`look`, `inventory`, `status`).
  - `word` — one word, e.g. a direction or a short noun (`go north`).
  - `text` — the rest of the line verbatim (`say ...`, `emote ...`, `notice ...`).
  - `item` — an item in the actor's reach: carried or on the room's ground.
  - `target` — a character in the room, or self when `self` is allowed.
- `Targets` lists what the verb accepts; the resolver only offers those
  kinds. A verb with `ArgShape: none` has empty `Targets`.

### 3.2 The slice verb table

Sixteen verbs. Aliases are part of the contract; the rest of the table is
the implementation reference.

| Name | Aliases | ArgShape | Targets | Guild | Summary |
|------|---------|----------|---------|-------|---------|
| `look` | `l` | none | — | movement | look around the room |
| `go` | `n`,`s`,`e`,`w` (short forms of the direction) | word | exit | movement | walk through an exit |
| `say` | — | text | — | talk | speak to the room |
| `emote` | — | text | — | talk | perform an action |
| `notice` | — | text | — | talk | post a notice on the looking glass |
| `inventory` | `i` | none | — | items | list what you carry |
| `get` | `take` | item | item | items | pick up an item |
| `drop` | — | item | item | items | put an item on the ground |
| `attack` | `kill` | target | character | combat | fight a character in the room |
| `flee` | — | none | — | combat | leave a fight |
| `status` | `hp` | none | — | self | show your condition |
| `help` | `?` | word | — | self | list verbs, or one verb's usage |
| `sell` | — | item | item | trade | sell an item to the broker |
| `list` | — | none | — | trade | see what the broker buys |
| `who` | — | none | — | social | list attached characters |
| `quit` | — | none | — | self | end the session |

Notes that bind behaviour:

- `go north` and `n` are the same act. The direction is resolved against
  the room's exits: a link in state `announced` is traversable, a
  `withdrawn` link is not; a missing direction is a refusal.
- `sell` exists only where a merchant is present (the Exchange); `list`
  likewise. Elsewhere `sell` is refused as "The broker is not here."
- `attack` on a `safe` room is refused before anything is emitted.
- `flee` succeeds only from a fight; it moves the actor to the room's
  first exit in direction order (north, south, east, west).
- `quit` ends the session; the character is left where it stands.
- `help` with no argument lists verbs grouped by `Guild`; with a verb name
  it prints `Summary` and the usage line.
- Text verbs (`say`, `emote`, `notice`) keep the rest of the line verbatim,
  including spaces; empty text is a refusal.
- There is no `buy` in the slice — trade is sell-to-broker only (§1.7).

### 3.3 Parse and dispatch

```
input line
  -> trim; empty line = "look" (the bare return convention)
  -> split first word; look it up by Name, then Aliases (case-insensitive)
  -> unknown word: refusal "You don't know how to do that." — no event
  -> arity per ArgShape:
       none   : extra words -> refusal "That verb takes no argument."
       word   : exactly one word; missing -> refusal "Which way?"
       text   : remainder verbatim; empty -> refusal "That verb needs words."
       item   : resolve one item in reach (carried first, then ground),
                by display name or itemtype slug prefix; no match -> refusal
       target : resolve one character in the room by name prefix,
                or "self"/"me" where allowed; no match -> refusal
  -> handler(ctx, actor, args) -> Outcome
```

**Refusals are returned, not emitted.** A refusal produces the text for
the actor's session only and never enters the event log (§2.4, "Not
events"). A handler returns either a refusal or the list of events it
emitted.

**Target resolution is the only fuzzy part.** Matching is a unique
case-insensitive prefix against the display name; an ambiguous prefix is
a refusal that names the matches ("Which one: a bogon, a line-tapper?").
No matching against hidden or absent things.

**Direction order** is fixed: north, south, east, west.

### 3.4 Affordances (the GUI reads the same table)

The browser view generates its affordances from the registry rather than
from a second list:

- For the current room: one affordance per exit the room has in state
  `announced`, labelled with the direction, calling `go <direction>`.
- For each visible character other than the actor: `attack` (only where
  the room is not `safe` and the other is a `character`).
- For each item on the ground: `get`.
- The always-available verbs are `look`, `inventory`, `status`, `help`.

An affordance is a `{verb, arg, label}` triple derived from the verb
entry's `Name`, `ArgShape` and `Summary`; the browser sends the same
input line a text player would type, so both transports enter the parser
at the same point.

### 3.5 What the registry owns vs the engine

- The registry owns the verb name, aliases, argument shape, target kinds,
  guild, summary, and the handler pointer.
- The engine owns state and emits events through the log (§2); the
  handler is the only thing that mutates state and it must emit via the
  log rather than writing prose.
- The renderer (§5) turns the events into lines; a verb never formats
  prose itself.

### 3.6 Resolved from implementation (confirmed 2026-12-23)

Four points left open in §3.3 were settled while tasks 006–008 were built;
they are confirmed here as the contract:

- **Refusal texts** (constants in `internal/verbs/parse.go`):
  `You don't know how to do that.` (unknown word), `That verb takes no
  argument.` (none + words), `Which way?` (word missing where required),
  `That verb needs words.` (text empty), `One word only.` (word + extra),
  `You can't go that way.` (no such announced exit), `You see no such
  thing.` (no such item), `No one here by that name.` (no such target),
  `Which one: %s?` (ambiguous; the matches, comma-separated).
- **Word arity:** the word is *optional* when `Targets` is empty and
  *required* when it is not. That is the rule that separates `help`
  (optional topic) from `go` (direction required); no verb name is special-
  cased.
- **Item and target arguments are a phrase**, not a single word: the
  remainder of the line is matched as one phrase (`get brass`: the
  argument is a prefix of the display name "a brass tag" — or of the
  slug "brass-token") (§4.13).
- **Help format** (provisional until the §5 renderer confirms): guild
  headers `guild:`, then `  name (aliases) - summary`; single verb:
  `summary` then `usage: ...`. Deterministic order: `GuildOrder`
  (movement, talk, items, combat, self, trade, social; unknown guilds
  alphabetical after), verbs by name inside a guild.

### 3.7 Resolved by §4 and §6 (2026-12-24)

- **Dispatch is queued, drained at the tick boundary** (§4.6): the
  registry is pure data — `verbs.Verb` drops `Handler`; the engine holds
  `map[verbName]HandlerFunc` returning `Outcome{Refusal, Events}`; a
  missing handler is a startup error.
- **Affordances are computed server-side** and sent in `state` (§6.9).

---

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

---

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
| `combat.started` | `You attack <name>.` | `<name> attacks <name>.` |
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

## 7. Builder schema & validation

The builder is **out-of-band**: an agent drafts `content/` JSON against
the schema in this section, the validator checks it, the owner reviews a
diff, and the world reloads. The engine loads exactly this schema. Nothing
in the builder runs in the runtime loop.

### 7.1 Files and top-level shape

`content/` holds four JSON arrays (the loader's file names are fixed):

| File | Element | Key |
|------|---------|-----|
| `realms.json` | realm | `id` |
| `rooms.json` | room | `id` |
| `chartypes.json` | chartype | `id` |
| `itemtypes.json` | itemtype | `id` |

One array per file, no wrapper object, no comments. Unknown keys are an
error (a typo must not silently vanish). `internal/content` types gain
explicit JSON tags matching the tables below.

### 7.2 Room

```json
{
  "id": "exchange",
  "name": "The Exchange",
  "realm": "peermoor",
  "kind": "exchange",
  "description": "You stand in a brick square. …",
  "exits": [
    {"direction": "north", "target": "gate", "state": "announced"}
  ],
  "flags": {"safe": true}
}
```

| field | req | rule |
|-------|-----|------|
| `id` | yes | slug (§1.3) |
| `name` | yes | non-empty display name |
| `realm` | no | realm slug that exists in `realms.json`; absent = realm-less (route/wild) |
| `kind` | yes | `exchange` \| `gate` \| `route` \| `wild` |
| `description` | yes | non-empty; plain text, no markup |
| `exits` | yes | array, may be empty; each `{direction, target, state}` |
| `flags` | no | `{"safe": bool}`; `safe: true` is valid only on kind `exchange` or `gate` |

Exit rules: `direction` ∈ {north, south, east, west}; no two exits with
the same direction on one room; `target` is a room slug that exists;
`state` ∈ {announced, withdrawn} (default `announced` when omitted).
**Symmetry:** every exit must have a reverse exit on its target room in
the opposite direction with the same state (all links are two-way, §1.3).

### 7.3 Chartype

```json
{
  "id": "toll-taker",
  "name": "a line-tapper",
  "description": "A line-tapper holding the Cut. Drops a brass tag.",
  "hp": 16, "damage": 4, "xp": 14,
  "room": "cut",
  "respawn": 60,
  "drops": ["brass-token"],
  "aggressive": true
}
```

| field | req | rule |
|-------|-----|------|
| `id` | yes | slug, unique |
| `name` | yes | display name (lower-case article form: "a bogon") |
| `description` | yes | non-empty |
| `hp` | yes | ≥ 1 for a combat-capable chart; 0 allowed only when `aggressive` is false and `damage` is 0 |
| `damage` | yes | ≥ 0; 0 = does not fight |
| `xp` | yes | ≥ 0 |
| `drops` | no | itemtype slugs that exist; each dropped once on death |
| `aggressive` | yes | bool — attacks on sight |
| `room` | no | room slug where the chart spawns; absent = not placed |
| `respawn` | no | seconds after death before re-spawn (≥ 0); 0/absent = no respawn |
| `schedule` | no | array of room slugs in patrol order; absent or `[]` = stationary |

This closes two items left unmodelled in §1.7: `room` is the
chartype→room placement, and `respawn` is the 60 s re-spawn timer.
`Schedule` is a plain `[]string` of room slugs (patrol order); validation
checks each slug resolves to a room — every chart in the slice is
stationary.

### 7.4 Itemtype and realm

- **itemtype:** `id` (slug, unique), `name`, `description`, `value`
  (int ≥ 0, in marks).
- **realm:** `id` (slug, unique), `name`, `blurb`.

### 7.5 Validation rules (the `internal/content` validator)

`Validate(w *World) []error` (or a `ValidationError` list) runs at load
and in the builder. A world with any error is refused — the engine does
not start on invalid content. Checks, in this order:

1. **Grammar** — every id is a slug; names and descriptions non-empty.
2. **Uniqueness** — ids unique within each of the four lists.
3. **References** — every exit target is a room; every room `realm` is a
   realm; every chartype `drops` entry is an itemtype; every chartype
   `room` and `schedule` entry is a room.
4. **Symmetry** — exits are two-way (opposite direction, same state).
   A one-way link is an error in this schema.
5. **Flags** — `safe` only on `exchange`/`gate`.
6. **Reachability** — every room is reachable from the exchange (±the
   start room) through `announced` exits only. A room behind only
   withdrawn links is an error.
7. **Numbers** — non-negative; `hp`/`damage` rules of §7.3.

The slice (`content/` as shipped) must pass all seven; the existing
slice tests stay as regression.

### 7.6 Builder workflow (out of band)

```
draft JSON  ->  content.Validate  ->  error list (none = valid)
           ->  owner reviews the diff of content/
           ->  world reload (engine restarts against the new content)
```

- No write path from the running engine to `content/`; the builder is a
  separate command (`cmd/peermoor` has a `validate <dir>` subcommand or a
  small `internal/builder` tool) — its shape is an implementation choice.
- `world reload` is a server restart in the slice; hot reload is out of
  scope.

### 7.7 Notices and Event.Data (deferred items closed here)

- **Notices** are state, not content: a notice is
  `{id, at, author, text}` on the looking glass; it is produced by the
  `notice` verb and read back on entering the Exchange. Per §4.2 they
  live in `data/state.json` (same durability as world state) and never
  in `content/`.
- **Event.Data** stays `map[string]any` in the event envelope; the §2.4
  tables are its schema. Typed per-event structs are an optional future
  refinement; the envelope does not change. A validator for event data is
  not needed in the slice because only the engine emits events.

### 7.8 Resolved by §4 (2026-12-24)

- Notices persist in `data/state.json` (§4.2).
- Dangling references (state naming a missing room/content id) are a
  **startup error** (§4.3, F10), consistent with §7.5's "invalid world
  refused": both guards fail closed, neither repairs.

Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (§1.4).

---

## 8. Implementation plan — what remains

Sections §1–§7 are built (tasks 001–024; `go build ./...` and
`go test ./... -race` green). This plan covers the whole remaining
engagement in task-file format (NAME / SCOPE / DONE) so the PLANNER can
distil it directly into task files. Order is the dependency order: each
item's DONE is reachable once the items above it are done.

### Phase 1 — Admit people (the blocker, §4.12)

**025 — account → character binding field and lookup**
SCOPE: `store.State.Account.Character` (`json:"character"`), validation
(binding names an existing character; one character per account);
`engine.Source.CharacterByAccount` reads the binding from live state;
retire the 020 name-equality stopgap; store tests.
DONE: an account with `character:"ch_…"` resolves to that character;
an account with no binding resolves to not-found; a binding to a missing
character fails Load (fail closed); tests cover all three.

**026 — character creation intent (player + guest)**
SCOPE: engine `CreateCharacter(account, name)` intent (queued on the
tick goroutine like Connect; answered with the new charID); id
`ch_<16 hex>` collision-checked; name uniqueness case-insensitive;
name grammar §4.12.2; stats room exchange / HP 30 / level 1; guest flag
runtime-only and guest removal at Disconnect; no persistence of guests.
DONE: first login creates exactly one character and persists it with
the binding; a taken or invalid name is refused with the §4.12 reasons;
a guest character appears in the Exchange, is visible to others, and is
gone after Disconnect (not in state.json); tests cover each.

**027 — NPC seeding on boot**
SCOPE: engine boot (after Load, before first publish): for each
chartype with a non-empty room, create `npc-<slug>` if absent.
DONE: fresh world boot has the broker in exchange, the bogon in spur,
the line-tapper in cut (`npc-factor`, `npc-road-tramp`, `npc-toll-taker`
— ids from the chartype slugs); a second boot changes nothing
(idempotent); `rm data/` + boot re-creates them.

**028 — transport: creation + name prompt on both transports**
SCOPE: text flow `new character — name [<account>]: ` after auth when
no binding (empty = account name; invalid/taken re-prompts); WS `login`
envelope optional `character` field (absent = account name; errors
"name taken" / "invalid character name"); guest path calls the creation
intent instead of name-equality.
DONE: a brand-new account logging in over text lands in the Exchange
and sees the room block; the same over WS; a guest does too; no
authenticated session ever closes for lack of a character; tests cover
text + WS new account, existing account, guest.

### Phase 2 — Finish the world's behaviour (§4.13, §4.14)

**029 — kill XP, levelling, drops**
SCOPE: tick combat phase at death: award the dead chart's XP to the
killer, emit `character.xp_gained`; level-up loop (`XP >= Level*20` →
Level++, MaxHP+5, HP+5 capped, emit `character.level_up`); drops spawn
`it_<16 hex>` items on the room ground and emit `item.dropped`.
DONE: killing a bogon yields 6 XP; a line-tapper yields 14 XP and a
brass tag on the ground in cut; 20 XP reaches level 2 (+5 HP, +1
damage); a second level at 40; drop id is `it_<16 hex>`; deterministic
under the engine seed; tests cover each.

**030 — session events**
SCOPE: emit `session.connected` at Connect (audience actor; room the
character's room) and `session.disconnected` at Disconnect (audience
room; actor the character; room where they stood).
DONE: another character in the room sees "<name> appears." on connect
and "<name> leaves." on disconnect; the actor's own view gets no line;
tests cover both directions.

**031 — looking-glass read-back**
SCOPE: on entering the Exchange and on `look` there, after the room
block, list the newest 5 notices in posting order as
`On the looking glass: "<text>" — <author>.`; unknown author prints
`unknown`; none when the board is empty.
DONE: a posted notice shows on the next look there and after the next
entry; the list caps at 5, oldest dropped; tests cover empty, one, six.

**032 — wording pins (§4.13) as tests**
SCOPE: lock the handler refusal texts, `list` output, `flee` combat.ended
actor/subject, second-attack silent no-op, `Attack` refused safe-room
text, password cap ≤ 72 bytes in `ValidatePassword`, and the §4.13 item
prefix example; adjust code/tests where they differ.
DONE: each §4.13 sentence has a test asserting the exact text or rule;
the §4.9.6 sentence everywhere reads ≤ 72 bytes; `go test ./... -race`
green.

### Phase 3 — The journal (§4.14.5)

**033 — events.jsonl derived journal**
SCOPE: after each dirty commit append one JSON line per tick event
(seq, at, type, actor, subject, room, data) to `data/events.jsonl`;
bounded to ~10 000 lines (drop oldest); never read at startup; write
failure logged, never fails the tick.
DONE: a dirty tick appends in seq order; the file is never read on boot
(tests prove boot ignores a corrupt journal); the bound holds (trim
oldest); a write error does not fail Step.

### Phase 4 — The slice acceptance pass

**034 — end-to-end slice run**
SCOPE: `cmd/peermoor serve` smoke: fresh data dir → text client
registers/logs in → lands in Exchange → walks to spur → fights a
bogon → gains XP → sells a brass tag to the broker → sees the
notice board; same over the browser WS; SIGTERM drains cleanly.
DONE: a scripted pass over the text socket completes without a refusal
the design did not intend; state.json is consistent; shutdown within the
4 s timer.

**Names pick (done 2026-12-25)**: `design/peermoor/names.md` — theme-per-area
proposal; the owner accepted all four areas and 036 applied them to
content/ (display names and description text only; ids, slugs and the
map graph unchanged). 037 re-pinned the engine prose that speaks the
merchant's name (§4.13).
