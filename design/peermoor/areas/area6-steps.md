# Area 6 — the colo — step cards

Status: ladder drafted 2026-12-26 (DESIGNER); protocol confirmed by the
owner via PLANNER; A6.0–A6.7 settled — area 6 design complete; task
files ready for the PLANNER (A6.7).
Protocol: `design/peermoor/area-process.md`.
Facts gathered for the area: `design/peermoor/area6-wip.md`.

## Ladder

| step | question | gate |
|------|----------|------|
| A6.0 | fold 043 engaged-skip wording into §4.15.2; fix stale INDEX Growth line | — |
| A6.1 | join cell: Cut east (3,2) vs Cable Yard east (2,3) | owner pick |
| A6.2 | rooms: grid cells, ids, kinds, exits | — |
| A6.3 | names: names.md section | owner acceptance |
| A6.4 | cast, items, numbers, flee-order check | — |
| A6.5 | engine need: E3 disposition | owner (if an engine task) |
| A6.6 | write §1.9 block + §1.7 numbers + INDEX/expansion-plan | — |
| A6.7 | task files NAME/SCOPE/DONE + relay | — |

Cards are written one at a time: the next card is written only when the
previous step has a ledger line.

## A6.0 — housekeeping

    ID:           A6.0
    QUESTION:     fold the 043 engaged-skip rule into the §4.15.2 step
                  bullet, retire the flagged as-built note, and correct
                  the stale INDEX "Growth" line
    INPUTS:       area6-wip.md — "Design docs open state" (points to the
                  exact §4.15.2 line ranges and the INDEX Growth line);
                  sections/4-persistence.md §4.15.2 (~440–500) — one
                  targeted read for the wording to fold;
                  expansion-plan.md §6 (pointer line, first touch)
    OUTPUT:       sections/4-persistence.md §4.15.2 edited;
                  INDEX.md Growth paragraph edited;
                  expansion-plan.md §6 one-line supersession pointer
    DONE:         no "next DESIGNER pass" flag remains; the step bullet
                  names the engaged-skip case
    OUT OF SCOPE: any area 6 design content

## A6.1 — join cell

    ID:           A6.1
    QUESTION:     Which cell joins the colo to the map — Cut east (3,2)
                  or Cable Yard east (2,3)? Recommend one for owner pick.
    INPUTS:       area6-wip.md — "Map / grid state" and "standing rules"
                  (free cells, both candidates, rule 8 gist);
                  expansion-plan.md §3 grid anchor (only if a click is
                  missing); sections/1-vocabulary.md §1.8 (area 5 pattern)
    OUTPUT:       recommendation appended below; owner picks
    DONE:         one recommendation, with reasoning on graph shape,
                  flee-order exposure, neighbouring-area crowding, and
                  how each reads on the map; owner pick recorded
    OUT OF SCOPE: room ids, names, cast, numbers, E3

### A6.1 recommendation (DESIGNER, 2026-12-26)

**Recommendation: Cut east (3,2).** Join `cut` → new colo room at
(3,2); the colo grows east from there.

- **Graph shape.** The Local Loop has three arms: west→backbone,
  north→yard, east→cut. Both yard and cut are single-exit `wild` leaves
  one step from the loop. Joining at cut east **extends the east arm
  linearly** (loop → cut → colo): the map stays a clean tree, the colo
  has one unambiguous parent, and the "one join" rule is visible on the
  map. Joining at yard east puts the join room at (2,3), which is *also*
  north of cut — a cell adjacent to two existing rooms. Only the yard
  link is drawn (one join), so the cut-side adjacency is a sealed edge:
  the cell reads as belonging to the yard arm while sitting directly
  above the cut arm. Ambiguous on the map and a standing temptation to
  break one-join later.
- **Neighbouring-area crowding.** (2,3) is the corridor between the yard
  and the north-east. Area 8 (the last mile) is planned at Cable Yard
  north (1,4); the colo sitting at (2,3) would put its expansion
  (2,4)/(3,3) against (1,4)'s east side. Taking (3,2) leaves (2,3) and
  (2,4) open for area 8 or anything else north of the yard, and also
  keeps the yard a single-exit leaf (its north link reserved for area
  8, not a third exit from a room whose prose says "a fence closes three
  sides").
- **How it reads on the map and in the prose.** The Cut is open ground
  where the run was broken ("the severed ends are taped off"); the run
  continuing east into the colo's patch panel is the natural reading —
  the break sits on the run between the loop and the colo. The Cable
  Yard's description explicitly encloses it on three sides (only the
  south is open); an east exit would contradict the prose and need a
  rewrite of the fence line. Cut east needs one added sentence; the yard
  link is left alone. Rule 10 permits display-text polish either way,
  but cut is the smaller, cleaner change.
- **Flee-order exposure (rule 8).** Structurally symmetric for the join
  room itself: in both cells the way back to the map is **west**, which
  flee order (N, S, E, W) checks last, so the join room must be the
  calm entrance (no aggressive chart) and any aggressive room goes one
  step deeper, with its first announced exit by N/S/E/W leading to a
  non-worse room (the area-5 leak pattern: a dead-end aggressive room
  whose only exit is the back link). At (3,2) the colo is a straight
  eastward arm and the second room is a clean dead-end candidate for
  that pattern; at (2,3) the join room's only growth directions are
  north and east — both *before* west in flee order — so if the join
  room were ever dangerous, fleeing would always go deeper, never back
  to the yard. That asymmetry favours (3,2) for the join room (and in
  any case the aggressive room is not the join room).

Concretely for A6.2: new room at (3,2) with exits west→cut (the join,
announced, two-way) plus its colo-internal exits; cut gains east→the
new room and one added description sentence. No other existing room is
touched.

### Owner pick

RECORDED 2026-12-26: join = **Cut east (3,2)** (owner: "follow
recommendations").

## A6.2 — rooms

    ID:           A6.2
    QUESTION:     What are the colo's rooms: how many, their grid cells,
                  ids, kinds (route/wild), and exits (grid-honest, one
                  join at Cut east (3,2), no safe room)?
    INPUTS:       area6-wip.md — "Map / grid state" (free cells, occupied
                  neighbours), "standing rules" 1–10, "content state"
                  (existing ids/kinds);
                  A6.1 recommendation "Concretely for A6.2" (new room at
                  (3,2), west→cut announced two-way join; cut gains
                  east + one description sentence; nothing else existing
                  touched);
                  expansion-plan.md §1 rules 2–4 (only if a rule is in
                  doubt); sections/1-vocabulary.md §1.8 (area 5 pattern
                  for the table shape)
    OUTPUT:       "A6.2 rooms" section appended below: room table (cell,
                  id, kind, exits, one-line role) + the cut edit note;
                  ledger line
    DONE:         every room on a distinct integer cell; each exit to an
                  adjacent cell and two-way announced; exactly one link
                  to the existing map (cut east); no safe room (no gate);
                  all rooms reachable from exchange over announced exits
    OUT OF SCOPE: display names (A6.3), cast/items/numbers (A6.4), E3
                  (A6.5); writing content/*.json or design sections

### A6.2 rooms (DESIGNER, 2026-12-26)

Join: Cut (`cut`) east → `patch-panel` (3,2). The colo is an L-shaped
corridor east then north, with two wild dead-end leaves (rack, pdu).

```
                                             [ rack ] (4,4)
                                                 |
                                           [ cold-aisle ] (4,3)
                                                 |
[ cut ] (2,2) — [ patch-panel ] (3,2) — [ cage-row ] (4,2)
                                                 |
                                             [ pdu ] (4,1)
```

| cell | id | kind | exits | role |
|------|----|------|-------|------|
| (3,2) | `patch-panel` | route | west→cut, east→cage-row | the join; where the run from the Cut lands |
| (4,2) | `cage-row` | route | west→patch-panel, north→cold-aisle, south→pdu | the area's hub: the row of cages |
| (4,3) | `cold-aisle` | route | south→cage-row, north→rack | the cold aisle between the rows |
| (4,4) | `rack` | wild | south→cold-aisle | dead end: the rack |
| (4,1) | `pdu` | wild | north→cage-row | dead end: the PDU; quiet side room |

All links announced, two-way, grid-honest (every exit to an adjacent
cell, one room per cell). No `safe` flag (route/wild cannot be safe; no
gate in the area), no realm. Every room reachable from `exchange` over
announced exits: exchange → gate → backbone → loop → cut → patch-panel →
cage-row → cold-aisle → rack, cage-row → pdu.

Flee-order shape (rule 8): the journey in is all `route` (patch-panel,
cage-row, cold-aisle — calm, no aggressive chart to be placed there);
each `wild` leaf has exactly one exit back to a `route` room (rack:
south→cold-aisle; pdu: north→cage-row), so whichever dead end carries
an aggressive chart (A6.4) flees to a non-worse room.

Cells left free: (2,3), (2,4) (reserved for area 8's (1,4) approach),
(3,3), (3,1), (5,2), (5,3), (5,4), (4,0), (5,1).

Cut edit note: `cut` gains one exit `east → patch-panel` (announced)
and one appended description sentence (the run continues east into the
colo — exact wording pinned at A6.6). No other existing room is touched.

## A6.3 — names

    ID:           A6.3
    QUESTION:     What display names does the colo's vocabulary layer
                  give its rooms (and, to be proposed alongside, its cast
                  and item slots)? Write the names.md "Area 6 — the
                  colo" section and put it to the owner for acceptance.
    INPUTS:       area6-wip.md — "standing rules" 1 (area = one vocabulary
                  layer), the ladder entry (cage, rack, cold aisle, PDU,
                  patch panel); names.md — "The rule", Area 5 section
                  (table shape and status line), "What stays the same";
                  the A6.2 rooms table (ids to be named)
    OUTPUT:       names.md — new "## Area 6 — the colo" section with
                  Status: PROPOSED (awaiting owner acceptance); ledger
                  line only after acceptance
    DONE:         one table (slot | id | proposed display name | the
                  reading) covering the 5 A6.2 rooms; a "Why it fits"
                  paragraph; alternatives noted; nothing pre-commits the
                  owner; exact display-name casing follows §1.4/§4.12.2
    OUT OF SCOPE: cast/items/numbers pins (A6.4 — may be listed as
                  proposed slots only), E3 (A6.5), design sections (A6.6)

## A6.4 — cast, items, numbers, flee-order check

    ID:           A6.4
    QUESTION:     What cast and item(s) live in the colo, with what
                  hp/damage/xp/respawn/schedule/aggressive/drops and
                  item value — and does the flee-order check pass for
                  every aggressive room?
    INPUTS:       area6-wip.md — "content state" (existing chartypes and
                  numbers), "standing rules" 6 & 8 & 9, "Engine facts"
                  (no HP regen between fights; sightPhase opens fights on
                  aggressive damage>0 NPCs; seedNPCs one npc-<id> per
                  chartype);
                  A6.2 rooms table (kinds, exits, leaves);
                  names.md Area 6 — cast/item slots: a cage hand (patrol),
                  a hot-aisle crawler (aggressive), a jumper (item);
                  sections/1-vocabulary.md §1.8 numbers table (area 5
                  pattern and scale)
    OUTPUT:       "A6.4 cast and numbers" section appended below: cast
                  table (id, name, room, hp, damage, xp, respawn,
                  aggressive, schedule, drops), item table (id, value,
                  drops from), flee-order check paragraph; ledger line
    DONE:         every chart's room is a valid A6.2 cell; schedule (if
                  patrolling) is a connected announced loop starting at
                  its room; aggressive room's first N/S/E/W exit leads to
                  a no-worse room; numbers are area-6 values (not engine
                  limits); numbers fit the slice scale (compare §1.8)
    OUT OF SCOPE: E3 merchant decision (A6.5); writing content/*.json
                  or design sections; exact §1.7 table lines (A6.6)

### A6.4 cast and numbers (DESIGNER, 2026-12-26)

Rooms per A6.2; names per the accepted names.md Area 6 slots.

**Cast**

| id | name | room | hp | damage | xp | respawn | aggressive | schedule | drops |
|----|------|------|----|--------|----|---------|------------|----------|-------|
| `cage-hand` | a cage hand | `cage-row` | 12 | 3 | 8 | 60 | false | `["cage-row","cold-aisle"]` | — |
| `hot-aisle-crawler` | a hot-aisle crawler | `rack` | 20 | 5 | 18 | 60 | true | — | `jumper` |

**Item**

| id | name | value | drops from |
|----|------|-------|------------|
| `jumper` | a jumper | 10 | `hot-aisle-crawler` |

Numbers are area-6 values (not engine limits), one step above area 5 on
the same slice scale (player: 30 HP, damage 4 at level 1; level 2 at
20 XP). The crawler (20 hp, 5 dmg, 18 xp) is the area's hardest fight:
5 player hits at 4 dmg, player takes 4 blows = 20, survives at 10 HP;
no HP regen between fights (wip), so a second crawler before respawn is
not possible — one crawler per respawn. The cage hand (12 hp, 3 dmg,
8 xp) is a light patrol: 3 hits, takes 2 blows = 6. Both respawn at
60 s; the crawler respawns in `rack` (its content room), the hand in
`cage-row` (schedule[0]).

**Flee-order check (rule 8; §3.2: first announced exit in N, S, E, W
order).** The aggressive chart is the crawler, in `rack` (4,4) — the
only `wild` leaf with an aggressive chart. `rack`'s only exit is
south → `cold-aisle` (route, no aggressive chart; the cage hand patrols
`cage-row` ↔ `cold-aisle` and is not aggressive, so the flee target is
never worse). `pdu` (4,1) is a quiet dead end, exit north → `cage-row`
(route). Every `route` room on the entry path (patch-panel → cage-row →
cold-aisle) is calm: no aggressive chart is placed there, and the
crawler does not patrol, so it never leaves `rack`. A player entering
`rack` is attacked on sight and must win or flee south to the cold
aisle. Nobody flees into the crawler.

## A6.5 — engine need: E3 disposition

    ID:           A6.5
    QUESTION:     Does the colo need an exchange-like room (a merchant
                  without the broker rule, or a room kind change)? State
                  the E3 disposition: stays postponed, or a content-flag
                  spec (flags.merchant vs chartype rule) + engine task
                  NAME/SCOPE/DONE.
    INPUTS:       area6-wip.md — "Engine facts relevant to E3", "standing
                  rules" 6 & 7; A6.2 room kinds (5 rooms, no exchange
                  kind); sections/4-persistence.md §4.13 (broker presence
                  = exchange kind, flag is a future extension)
    OUTPUT:       "A6.5 E3 disposition" paragraph appended below; ledger
                  line; if a flag is proposed, an owner gate (proposal
                  only, no task cut)
    DONE:         one explicit disposition: E3 stays postponed (no
                  exchange-kind room in the colo, no merchant) OR a
                  precise flags.merchant spec with wording pins
    OUT OF SCOPE: writing content/*.json or design sections; task files
                  (A6.7)

### A6.5 E3 disposition (DESIGNER, 2026-12-26)

**E3 stays postponed — no exchange-kind room, no merchant in the colo.**
All five A6.2 rooms are `route` or `wild`; none is `exchange` or `gate`,
so no broker (`brokerHere` keys on `Kind == exchange`, §4.13), no looking
glass and no `list`/`sell` reach the area. The colo's economy stays the
slice economy: the crawler's `jumper` is carried back to the Exchange and
sold to the broker there (value 10; `value > 0` is all the broker needs,
§4.13). No content flag, no chartype rule, no engine task — the
`flags.merchant` question is not raised by this area and the E-ledger
entry for E3 is unchanged (postponed until a second exchange-kind room
or a merchant-less trading room exists). The §4.13 sentence "a content
flag for merchants is a future extension" is left as it stands.

## A6.6 — design block write

    ID:           A6.6
    QUESTION:     Write the area 6 design into the design authority:
                  does §1.9 (the colo block) match the settled A6.1–A6.5
                  decisions exactly, and are §1.7's numbers table, the
                  INDEX and expansion-plan entries consistent?
    INPUTS:       the A6.1–A6.5 sections of this file (join, rooms, names,
                  cast/numbers, E3); sections/1-vocabulary.md §1.8 (area 5
                  block shape) and §1.7 (numbers table shape);
                  INDEX.md Growth; expansion-plan.md §5 (area 5 record)
    OUTPUT:       sections/1-vocabulary.md — new §1.9 "Area 6 — the
                  colo" block + §1.7 "Area 6 numbers" table; INDEX.md
                  Growth/section map updated; expansion-plan.md area 6
                  marked designed; ledger line
    DONE:         §1.9 exists with grid diagram, room table, cast table,
                  item, flee-order paragraph; §1.7 numbers pinned; no
                  stale "area 6 next" text; every value matches A6.2/A6.4
    OUT OF SCOPE: writing content/*.json (EXECUTOR); task files (A6.7)

## A6.7 — task files

    ID:           A6.7
    QUESTION:     What task files does the PLANNER need to build area 6:
                  one content task (rooms, chartypes, itemtypes, cut
                  edit, slice-pin updates) and one acceptance update,
                  in NAME/SCOPE/DONE form?
    INPUTS:       the A6.1–A6.6 sections of this file; §1.9 + §1.7 area 6
                  numbers; area6-wip.md "Tests that pin the world";
                  expansion-plan.md §6 (task-file form) and §5a
    OUTPUT:       "A6.7 task files" section appended below: content task
                  + acceptance update (NAME/SCOPE/DONE, files, gates);
                  ledger line; relay
    DONE:         each task file names its scope, files and done-criteria;
                  engine task only if A6.5 had triggered one (it did not)
    OUT OF SCOPE: creating files in sessions/tasks/ (PLANNER owns the
                  queue); executing

### A6.7 task files (DESIGNER, 2026-12-26)

Two tasks, no engine task (A6.5: E3 stays postponed). The design
authority for every value is `sections/1-vocabulary.md §1.9` + §1.7
"Area 6 numbers"; names in `names.md` Area 6 (accepted).

**TASK 1 — content: area 6 the colo**

    NAME:   content: area 6 the colo (rooms, cast, jumper, cut edit, pins)
    SCOPE:  content/rooms.json — add the 5 rooms (patch-panel (3,2)
            route: west→cut, east→cage-row; cage-row (4,2) route:
            west→patch-panel, north→cold-aisle, south→pdu; cold-aisle
            (4,3) route: south→cage-row, north→rack; rack (4,4) wild:
            south→cold-aisle; pdu (4,1) wild: north→cage-row) — all
            announced, two-way, no flags, no realm; display names per
            names.md Area 6 (The Patch Panel, The Cage Row, The Cold
            Aisle, The Rack, The PDU) and a colo-vocabulary description
            each. Edit `cut`: add exit east→patch-panel (announced) and
            append one description sentence (the run continues east into
            the colo). content/chartypes.json — add cage-hand (a cage
            hand: cage-row, hp 12, damage 3, xp 8, respawn 60, aggressive
            false, schedule ["cage-row","cold-aisle"], no drops) and
            hot-aisle-crawler (a hot-aisle crawler: rack, hp 20, damage
            5, xp 18, respawn 60, aggressive true, drops ["jumper"]).
            content/itemtypes.json — add jumper (a jumper, value 10).
            internal/content/slice_test.go — grow the pins: TestSliceLoad
            counts 16 rooms / 7 chartypes / 3 itemtypes + cast map +
            wantItems; TestSliceNumbers area-6 rows + raw-JSON key
            presence (schedule only on traceroute + cage-hand; aggressive
            true only on flapper + hot-aisle-crawler; drops; respawn);
            TestSliceChartypePlacement (rooms + schedule shape);
            TestSliceChartypeDrops (jumper).
    DONE:   `go test ./...` green; content validates (§7.5) with no
            error; the 5 rooms + 2 chartypes + 1 itemtype load;
            TestSliceLoad == 16/7/3; every area-6 value matches §1.9 and
            §1.7; cut gains exactly one exit and one sentence; no other
            existing room's id/exits/kind/flags changed; reachability
            from exchange over announced exits holds for all 16 rooms;
            no safe flag and no realm on any area-6 room.
    GATES:  go test ./...    (content tests pin counts, numbers, placement)
            content validate (rooms.json, chartypes.json, itemtypes.json
            parse + rule checks)
    NOTES:  does NOT need an engine task (E3 postponed). Ids are
            permanent (§1.3). Flee-order rule 8: the crawler's room
            `rack` has one exit south→cold-aisle — keep it. Existing
            slice pins are grown deliberately, never loosened
            (expansion-plan §6).

**TASK 2 — acceptance: area 6 walk**

    NAME:   acceptance: area 6 walk (text + WS legs) + slice pins
    SCOPE:  cmd/peermoor/slice_test.go — extend the acceptance run with
            an area 6 leg (text and WS): exchange → gate → backbone →
            loop → cut → patch-panel → cage-row → cold-aisle → rack;
            enter rack, take a crawler attack (aggressive sight), kill
            it or flee south; collect a jumper; sell it at the Exchange
            (value 10); confirm the cage hand patrols cage-row ↔
            cold-aisle; pin the run's residue (XP/level/MaxHP/marks per
            the acceptance-run note) and runtime; update the known-
            refusal list only if a new refusal is legitimately reached.
    DONE:   `go test ./cmd/peermoor -run TestSliceAcceptanceRun` green
            (both legs) with the area 6 walk; new residue pins recorded
            (and the acceptance-run note updated if runtime moves
            outside its band); no rule loosened; every refusal asserted
            is in sliceAllowedRefusals/sliceKnownRefusals.
    GATES:  go test ./cmd/peermoor -run TestSliceAcceptanceRun
            (timeout 900s)
    NOTES:  the walk must not rely on HP regen (none between fights);
            crawler 20 hp / 5 dmg vs player 30 hp / 4 dmg → 5 hits,
            player at 10 HP. Schedule pins: cage hand starts in
            cage-row (schedule[0]).

Task order: TASK 1 then TASK 2 (acceptance walks the shipped content).

## Ledger

A6.0 | 2026-12-26 | engaged-skip folded into §4.15.2 step bullet; flag
retired; INDEX Growth fixed; expansion-plan §6 supersession pointer added
| wrote sections/4-persistence.md, INDEX.md, expansion-plan.md
A6.1 | 2026-12-26 | join = Cut east (3,2), owner pick recorded
| wrote areas/area6-steps.md (recommendation + pick)
A6.2 | 2026-12-26 | rooms: 5 new — patch-panel (3,2) join, cage-row (4,2)
hub, cold-aisle (4,3), rack (4,4) wild, pdu (4,1) wild; cut + east
| wrote areas/area6-steps.md (A6.2 rooms)
A6.3 | 2026-12-26 | names ACCEPTED as proposed: The Patch Panel, The
Cage Row, The Cold Aisle, The Rack, The PDU | wrote names.md (Area 6)
A6.4 | 2026-12-26 | cast: cage-hand (cage-row, patrol cage-row↔cold-aisle)
12/3/8; hot-aisle-crawler (rack, aggressive) 20/5/18, drops jumper (10);
flee check passes | wrote areas/area6-steps.md (A6.4)
A6.5 | 2026-12-26 | E3 stays postponed — no exchange-kind room, no
merchant, no flag, no engine task | wrote areas/area6-steps.md (A6.5)
A6.6 | 2026-12-26 | §1.9 the colo block + §1.7 area 6 numbers written;
INDEX Growth/section map and expansion-plan §5a + ladder updated
| wrote sections/1-vocabulary.md, INDEX.md, expansion-plan.md
A6.7 | 2026-12-26 | task files ready: content task (rooms, chartypes,
itemtypes, cut edit, slice pins) + acceptance update; no engine task
| wrote areas/area6-steps.md (A6.7 task files)

## Parked

- (none yet)

## Recovery notes

- area6-wip.md is the recovered facts file for area 6 and is the first
  INPUTS entry for each card until its fact is superseded by a design
  file.
- area6-wip-2026-12-26.md was named by the owner as a copy, but no such
  file exists on disk as of 2026-12-26 (find across the repo and the
  filesystem returned only area6-wip.md). Not created by DESIGNER — flag
  to the owner; the original area6-wip.md is intact (8685 B).
