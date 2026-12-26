# Peermoor — expansion plan

Status: working document (2026-12-26). The master design is split under
`design/peermoor/sections/` (INDEX at `design/peermoor/INDEX.md`); this
file is the live roadmap for growth. Area 5 (the routing table) is
accepted by the owner and designed — §5 and
`sections/1-vocabulary.md §1.8`.

How the map grows beyond the seven-room slice (§1.4): the rules every new
area follows, what the engine supports and what it does not, the grid the
slice sits on, a ladder of candidate areas, and the per-area process.
One area per DESIGNER session.

## 1. Standing rules for every new area

1. **Area = unit of growth** (names.md rule). One coherent networking
   vocabulary layer per area; a name reads in both senses; no random
   words, no cyber-anything, no invented slang (§1.1).
2. **One join.** A new area attaches to the existing map by exactly one
   new link (two-way, announced). Every room must stay reachable from
   room id `exchange` over announced exits (§7.5 rule 6).
3. **Four directions only.** north, south, east, west — the content
   validator, the verb parser and §5.5 all fix this set. No up/down/in/
   out unless a design session changes the set everywhere (E6).
4. **Grid-honest.** Lay rooms on integer (x, y): north = y+1, south =
   y−1, east = x+1, west = x−1; one room per cell; an exit leads to the
   adjacent cell. `Validate` does not check this — it is a design rule so
   the map stays drawable and the §1.4 diagram stays true.
5. **Ids are permanent** (§1.3). New slugs are chosen for the ages (§1.4,
   the 036 lesson); display names may be re-picked later.
6. **Safe only on exchange/gate** (§7.5 rule 5). A resting place in a new
   area therefore needs a gate room (or an exchange room) — a `wild` or
   `route` room cannot be safe.
7. **Realm** only on exchange and gate rooms (§1.4, §7.2). A new realm
   needs its own gate room as its border.
8. **Flee order is fixed** (§3.2): the first announced exit in north,
   south, east, west order. When adding exits, check that fleeing from a
   dangerous room does not walk into a worse one; the per-room rule
   cannot be overridden.
9. **Numbers are authored per area** and pinned in §1.7's table; slice
   values are not engine limits.
10. **Content is additive.** `content/*.json` grows by new array entries.
    An existing room's id, exits, kind or flags are never edited once
    shipped (display text may be polished); the graph is the map.

## 2. The engine as built (v0.1.0): what supports growth, what is inert

Supports any area today:
- Arbitrary counts of rooms, chartypes and itemtypes in the §7 schema;
  validation of grammar, uniqueness, references, symmetry, flags,
  reachability and numbers.
- NPC seeding: one `npc-<chartype id>` per chartype with a `room`, seeded
  idempotently at boot (`seedNPCs`).
- Combat for any two characters; chart damage/HP/XP from content; drops
  from `drops`; respawn 600 ticks (charts to their content room, players
  to room id `exchange`).
- The broker's presence and the looking glass both key on room kind
  `exchange`; `list`/`sell` work in any exchange-kind room.

Inert or narrow today (engine gaps; each is a candidate engine task):
- **E1 `aggressive`** — §7.3 says "attacks on sight". The field is parsed
  and validated but read by nothing in `internal/engine`: all combat is
  player-initiated (`attack` → `startCombat`). No mob ever starts a fight.
  **Built 2026-12-25 — task 040, master-design §4.15 (as built note).**
- **E2 `schedule`** — §7.3's patrol order is parsed and validated but
  read by nothing: NPCs never move. ("Every chart in the slice is
  stationary" was a statement about the slice, not the engine.)
  **Built 2026-12-25 — task 040, master-design §4.15 (as built note).**
- **E3 merchant presence** — `brokerHere` is `Kind == exchange`
  (`internal/engine/handlers.go`, comment: "DESIGNER: a world may want a
  real merchant flag"). A second exchange-kind room would get a broker
  and a glass automatically; a room with its own trader or none needs a
  content flag (`flags.merchant`) or a chartype-based rule.
- **E4 player respawn** — hard-coded to room id `exchange`
  (`respawnRoom`). Fine while there is one home; ask before adding a
  second.
- **E5 notice room** — `handleNotice` records room `exchange`.
- **E6 direction set** — four directions, in `content`, `verbs`,
  `render` and §5.5 together. Changing it is one design session.
- **E7 grid-honesty** — see §1 rule 4; not validated.

## 3. The grid anchor (v0.1.0)

x east, y north:

```
                        [ Cable Yard ] (1,3)
                              |
[ Stub ] (-1,2) — [ Trunk ] (0,2) — [ Local Loop ] (1,2) — [ Cut ] (2,2)
                              |
                          [ Gate ] (0,1)
                              |
                        [ Exchange ] (0,0)
```

Free cells adjacent to the map: Trunk north (0,3) — also west of the
Cable Yard (1,3); Gate west (−1,1) and east (1,1) — (1,1) is also south
of the Local Loop; Cable Yard north (1,4), east (2,3), west (0,3); Cut
north (2,3), south (2,1), east (3,2); Stub west (−2,2), north (−1,3),
south (−1,1); Exchange east (1,0), west (−1,0).

## 4. Candidate ladder (owner picks the order)

| area | working name | vocabulary layer | joins at | wakes |
|---|---|---|---|---|
| 5 | the routing table | control plane: route, prefix, next hop, metric, preference, default route, blackhole, flap, leak, traceroute | Trunk north (0,3) | E1, E2 |
| 6 | the colo | the data centre: cage, rack, cage row, cold aisle, PDU, patch panel | Cut east (3,2) | E3 (stays postponed) |
| 7 | the peering fabric | a second exchange in a neighbouring realm: peering, meet-me, route server | Gate west (−1,1) | new realm + gate; E3 |
| 8 | the last mile | the subscriber end: NID, demarc, drop, handhole, pedestal | Cable Yard north (1,4) | — |
| 9 | the null route | where traffic is discarded: blackhole, discard, sinkhole, drop | deep (TBD) | E1 |

The order is a suggestion, not a decision: the owner picks the next area.
Each area gets its own DESIGNER session (ELEMENT phase); its names are
presented for owner acceptance before any content task is cut.

## 5. Area 5 — the routing table (DESIGNED 2026-12-26)

Owner picked area 5. The design (grid cells, links, cast, item, numbers,
flee-order check) lives in `sections/1-vocabulary.md §1.8` and the names
in `names.md` Area 5 (proposed, awaiting owner acceptance). Built against
v0.1.0 + task 040: no engine change needed — E1 and E2 are the first
capabilities put to work (the flapper aggressive, the traceroute
patrolling).

Summary: join Trunk (0,2) north → `routing-table` (0,3); the area is
`routing-table` (0,3) → `next-hop` (0,4) → `blackhole` (0,5), and
`leak` (−1,3) west of the hub. Cast: a traceroute (patrols
routing-table ↔ next-hop, not aggressive), a flapper (aggressive, in
leak, drops the prefix). Item: a prefix (value 8). No merchant, no glass,
no realm.

## 5a. Area 6 — the colo (DESIGNED 2026-12-26)

Owner picked area 6; the join cell was owner-picked at A6.1: Cut east
(3,2). The design lives in `sections/1-vocabulary.md §1.9` and the names
in `names.md` Area 6 (accepted 2026-12-26). No engine change: E3 stays
postponed (no exchange-kind room, no merchant).

Summary: join `cut` east → `patch-panel` (3,2); the area is
`patch-panel` (3,2) → `cage-row` (4,2) → `cold-aisle` (4,3) → `rack`
(4,4), with `pdu` (4,1) south of the hub. Cast: a cage hand (patrols
cage-row ↔ cold-aisle, not aggressive, 12/3/8), a hot-aisle crawler
(aggressive, in rack, 20/5/18, drops the jumper). Item: a jumper (value
10). No merchant, no glass, no realm. Step ladder:
`design/peermoor/areas/area6-steps.md` (A6.0–A6.5 settled; A6.6 design
block written; A6.7 task files next).

## 6. Per-area process

Superseded by `design/peermoor/area-process.md` (owner-confirmed
2026-12-26): area work is cut into one-question steps per session, with
step cards in `design/peermoor/areas/<area>-steps.md`.

A DESIGNER session for one area: (a) confirm the area and its grid cells;
(b) write the area's names into `names.md` and ask for acceptance;
(c) add the area to `master-design.md` (rooms/cast/items/numbers table,
links, stat pins in §1.7's table); (d) spec any engine change it needs in
§4/§7 with exact behaviour and wording pins; (e) return task files to the
PLANNER in NAME/SCOPE/DONE form — engine first if the area needs it, then
one content task, then an acceptance update.

A content task for an area also updates the slice pins the tests hold:
`internal/content/slice_test.go` (`TestSliceLoad` counts and cast map,
`TestSliceFlagsAndRealms`, `TestSliceNumbers`, `TestSliceChartypePlacement`)
and, if the area is walked in the acceptance run,
`cmd/peermoor/slice_test.go`. Those tests pin the shipped world; growing
the world updates the pins deliberately, never by loosening a rule.

## 7. Open questions for the owner

1. Which area next? **Answered 2026-12-26: area 5, the routing table**
   (designed — §5, `sections/1-vocabulary.md §1.8`). Next area after 5:
   the ladder in §4.
2. Do new areas get realms of their own (a neighbouring realm via a new
   gate), or does the map stay Peermoor plus unpeered ground for now?
   Area 5 is realm-less (the default); still open for a later area.
3. Merchant presence: keep "exchange kind = broker" (E3 postponed) until
   a second exchange-kind room exists, or make it a content flag first?
4. Should E1/E2 (aggressive, schedule) be designed before an area needs
   them, or together with area 5? **Answered: built first (task 040);
   area 5 is the first area to use them.**
