<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/1-vocabulary.md §N. -->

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

**Area 5 numbers** (the routing table, 2026-12-26 — §1.8)

| Thing | HP | Damage | XP | Other |
|-------|----|--------|----|-------|
| a traceroute (`traceroute`) | 8 | 2 | 5 | patrols routing-table ↔ next-hop (§4.15 `schedule`); not aggressive; respawns 60 s, in `routing-table`; no drops |
| a flapper (`flapper`) | 18 | 5 | 16 | aggressive (§4.15 `aggressive`): attacks on sight; respawns 60 s, in `leak`; drops `prefix` |
| a prefix (`prefix`) | — | — | — | value 8 marks (the broker buys at value) |

**Area 6 numbers** (the colo, 2026-12-26 — §1.9)

| Thing | HP | Damage | XP | Other |
|-------|----|--------|----|-------|
| a cage hand (`cage-hand`) | 12 | 3 | 8 | patrols cage-row ↔ cold-aisle (§4.15 `schedule`); not aggressive; respawns 60 s, in `cage-row`; no drops |
| a hot-aisle crawler (`hot-aisle-crawler`) | 20 | 5 | 18 | aggressive (§4.15 `aggressive`): attacks on sight; respawns 60 s, in `rack`; drops `jumper` |
| a jumper (`jumper`) | — | — | — | value 10 marks (the broker buys at value) |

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

### 1.8 Area 5 — the routing table (expansion, 2026-12-26)

First area beyond the seven-room slice (§1.4). One link in: the Trunk
(`backbone`) north to the area's join room. Control-plane vocabulary
layer (`names.md` Area 5); realm-less; no merchant, no looking glass, no
new realm. Designed against the v0.1.0 + task 040 engine: no engine
change, no new event type, no schema change.

Grid cells (x east, y north; §1.4 map continues north from the Trunk):

```
                 [ blackhole ] (0,5)
                       |
                [ next-hop ] (0,4)
                       |
[ leak ] (−1,3) — [ routing-table ] (0,3)
                       |
                  [ backbone ] (0,2)
```

| id | name | kind | exits | contents | notes |
|----|------|------|-------|----------|-------|
| `routing-table` | The Routing Table | route | south→backbone, north→next-hop, west→leak | a traceroute | the join; the area's hub |
| `next-hop` | The Next Hop | route | south→routing-table, north→blackhole | — | the path forward; quiet |
| `leak` | The Leak | wild | east→routing-table | a flapper | the aggressive room; the flee exit must not lead to a worse room (it leads only to the hub) |
| `blackhole` | The Blackhole | wild | south→next-hop | — | the dead end: traffic in, nothing out |

All links announced, two-way, grid-honest; no `safe` on any room (route
and wild cannot be safe); every room reachable from `exchange` over
announced exits (through the existing Trunk north link).

Cast (ids permanent; displayed lower-case article form):

| id | name | room | hp | damage | xp | respawn | aggressive | schedule | drops |
|----|------|------|----|--------|----|---------|------------|----------|-------|
| `traceroute` | a traceroute | `routing-table` | 8 | 2 | 5 | 60 | false | `["routing-table","next-hop"]` | — |
| `flapper` | a flapper | `leak` | 18 | 5 | 16 | 60 | true | — | `prefix` |

Item: **a prefix** (`prefix`) — value 8 marks, the flapper's drop, bought
by the broker in the Exchange (value > 0, no merchant change needed).

Flee-order check (§1 rule 8, §3.2: first announced exit in north,
south, east, west order): from `leak` the only exit is east → the hub;
from `blackhole` the only exit is south → `next-hop`; from `next-hop`
south → the hub. Nobody flees into the flapper.

Aggression in context: the flapper is the first aggressive chart on the
map. A player entering The Leak is attacked on sight and must win or
flee east. The flapper does not patrol, so the hub and the path are safe
to stand in. The traceroute patrols `routing-table` ↔ `next-hop` every
10 s (§4.15) and is not aggressive — it is scenery that walks.

Numbers are area-5 values, not engine limits.

### 1.9 Area 6 — the colo (expansion, 2026-12-26)

Second area beyond the seven-room slice (§1.4), after area 5 (§1.8). One
link in: the Cut (`cut`) east to the area's join room. Data-centre
vocabulary layer (`names.md` Area 6, accepted 2026-12-26); realm-less;
no merchant, no looking glass, no new realm, no new kind. Designed
against the v0.1.0 + task 040 engine: no engine change, no new event
type, no schema change. **E3 stays postponed** — no exchange-kind room;
the colo's item is sold at the Exchange.

Grid cells (x east, y north; joins the Cut at (2,2) east):

```
                                        [ rack ] (4,4)
                                            |
                                      [ cold-aisle ] (4,3)
                                            |
[ cut ] (2,2) — [ patch-panel ] (3,2) — [ cage-row ] (4,2)
                                            |
                                        [ pdu ] (4,1)
```

| id | name | kind | exits | contents | notes |
|----|------|------|-------|----------|-------|
| `patch-panel` | The Patch Panel | route | west→cut, east→cage-row | — | the join; where the run from the Cut lands |
| `cage-row` | The Cage Row | route | west→patch-panel, north→cold-aisle, south→pdu | a cage hand | the area's hub: the row of cages |
| `cold-aisle` | The Cold Aisle | route | south→cage-row, north→rack | — (patrol stop) | the cold aisle; the cage hand's far room |
| `rack` | The Rack | wild | south→cold-aisle | a hot-aisle crawler | the dead end; the aggressive room |
| `pdu` | The PDU | wild | north→cage-row | — | quiet dead end; the power strip |

All links announced, two-way, grid-honest; no `safe` on any room (route
and wild cannot be safe); every room reachable from `exchange` over
announced exits (through the existing Cut east link). `cut` gains one
exit east→patch-panel and one description sentence; no other existing
room is touched.

Cast (ids permanent; displayed lower-case article form):

| id | name | room | hp | damage | xp | respawn | aggressive | schedule | drops |
|----|------|------|----|--------|----|---------|------------|----------|-------|
| `cage-hand` | a cage hand | `cage-row` | 12 | 3 | 8 | 60 | false | `["cage-row","cold-aisle"]` | — |
| `hot-aisle-crawler` | a hot-aisle crawler | `rack` | 20 | 5 | 18 | 60 | true | — | `jumper` |

Item: **a jumper** (`jumper`) — value 10 marks, the crawler's drop,
bought by the broker in the Exchange (value > 0, no merchant change
needed).

Flee-order check (§1 rule 8, §3.2: first announced exit in north,
south, east, west order): the aggressive crawler sits in `rack`, whose
only exit is south → `cold-aisle` (route, no aggressive chart; the cage
hand patrols there and is not aggressive, so the flee target is never
worse). `pdu`'s only exit is north → `cage-row` (route). Every route
room on the entry path is calm, and the crawler does not patrol, so it
never leaves `rack`. Nobody flees into the crawler.

Aggression in context: the crawler is the colo's only aggressive chart —
a player entering The Rack is attacked on sight and must win or flee
south. The cage hand patrols `cage-row` ↔ `cold-aisle` every 10 s
(§4.15) and is not aggressive — a light patrol that walks the row.

Numbers are area-6 values, not engine limits.

---

