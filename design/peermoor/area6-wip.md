# Area 6 (the colo) — WIP notes, session interrupted 2026-12-26

STATUS: INCOMPLETE — NO DECISIONS FINALISED. Working scratch notes only.
Not a spec. A fresh DESIGNER session must finish the work from here.
(Delete or supersede this file once the area 6 design is written.)

## Relay received (PLANNER → DESIGNER, 2026-12-26) — task summary

- ENGAGEMENT: ELEMENT, area 6 — THE COLO (data-centre layer).
- Context: 041–044 done & logged; area 5 built; 0.1.1 released local-only;
  E1/E2 proven; 043 = patrol engaged-skip; 044 = transport quit-race.
- Follow-up owed from 043 (fold into this session's close-out):
  §4.15.2 normative step bullet (~line 450 of sections/4-persistence.md)
  lists only dead and out-of-schedule skips; the as-built engaged-skip
  paragraph sits beside it flagged. Fold rule into the bullet, pin the
  wording, retire the flag.
- FIRST ITEM TO PIN: THE JOIN CELL — Cut east (3,2) vs Cable Yard east
  (2,3). Give recommendation WITH reasoning (graph shape, flee-order
  exposure, neighbouring-area crowding, how each reads on the map);
  owner picks.
- E3 GATE: colo with no exchange-kind rooms → E3 stays postponed (say so
  explicitly). Colo wanting a merchant-less exchange-like room → spec the
  content flag precisely (flags.merchant vs chartype rule), pin behaviour
  and wording; PLANNER cuts the engine task after the report. DO NOT
  PRE-COMMIT E3.
- Authority/constraints: design home sections/N-*.md + INDEX.md; names
  into names.md for owner acceptance BEFORE any content task;
  expansion-plan.md §1 ten standing rules; §4 ladder entry area 6 =
  cage, rack, cold aisle, PDU, patch panel; E-ledger §2; theme-per-area
  standing direction; flee-order check (rule 8) is DESIGNER's to run.
- RETURN: task files in NAME/SCOPE/DONE form (engine first if any, then
  one content task, then an acceptance update, per expansion-plan §6) +
  join-cell recommendation + E3 disposition as explicit answers. OPEN
  QUESTIONS allowed: realm question (area 7, not 6).

## Facts gathered from disk (verified this session)

### Map / grid state
- 11 rooms as of 041. Area 5 occupies (0,3) routing-table, (0,4) next-hop,
  (0,5) blackhole, (−1,3) leak.
- Free cells adjacent to map (expansion-plan §3):
  Cut (2,2) east = (3,2); north = (2,3); south = (2,1).
  Cable Yard (1,3) north = (1,4); east = (2,3); west = (0,3) [taken by
  routing-table].
  Local Loop (1,2) — occupied neighbours: backbone west, yard north,
  cut east. Nothing free directly.
  Trunk (0,2) — all four neighbours used (gate south, spur west, loop
  east, routing-table north).
- JOIN CANDIDATES per relay: Cut east (3,2) vs Cable Yard east (2,3).
  (2,3) is also Cut north — shared free cell with two possible parents,
  but rule "one join" means only one link into the new area.

### Standing rules that constrain the colo (expansion-plan §1, verbatim gist)
1 area = one vocabulary layer; 2 one join (two-way announced); 3 four
directions only; 4 grid-honest (one room per cell, exit to adjacent
cell); 5 ids permanent; 6 safe only on exchange/gate (so no safe room in
colo unless a gate room is added); 7 realm only on exchange/gate rooms;
8 flee order fixed N,S,E,W first announced exit, check dangerous rooms;
9 numbers authored per area, pinned in §1.7 table; 10 content additive,
never edit shipped room ids/exits/kinds/flags.

### Engine facts relevant to E3
- internal/engine/handlers.go:
  - `exchangeRoom(room)` → true iff Room.Kind == content.KindExchange
    (line ~584).
  - `brokerHere(room)` → delegates to exchangeRoom (line ~602) with
    comment "Content carries no merchant flag, so the slice rule keys on
    the exchange room kind (DESIGNER: a world may want a real merchant
    flag)".
  - `roomBlockLines` appends glassLines(snap) when exchangeRoom(room)
    (line ~114).
  - handleSell / handleList refuse with refusalBrokerAbsent
    ("The broker is not here.") when !brokerHere(c.Room).
  - handleNotice always emits notice.posted with Room "exchange"
    (hard-coded; notices are world-audience; not gated on room kind).
- handleFlee: first announced exit in N,S,E,W order; no exit = refusal.
- Combat: startCombat refuses if either participant already engaged;
  sightPhase opens fights on aggressive damage>0 NPCs.
- content.Flags currently only has `Safe bool json:"safe"` (types.go).
- validate.go ruleFlags: safe only on exchange/gate.
- ruleReferences: schedule pairs announced-connected incl. wrap;
  room == schedule[0].
- seedNPCs: one npc-<chartype id> per chartype with Room != "".
- Death respawn: player → room id "exchange"; NPC → its content room
  (per expansion-plan §2).
- No HP regen between fights (only level-up heal +5 and full HP on
  respawn) — relevant to number balance for multi-mob areas.

### Content state (content/*.json)
- rooms.json: 11 rooms (exchange, gate, backbone, spur, loop, yard, cut,
  routing-table, next-hop, leak, blackhole).
- chartypes.json: factor (broker, exchange, no hp key explicitly 0/dm0),
  road-tramp (bogon, spur, 10/2/6), toll-taker (line-tapper, cut,
  16/4/14, drops brass-token), traceroute (routing-table, 8/2/5,
  schedule [routing-table,next-hop], passive), flapper (leak, 18/5/16,
  aggressive, drops prefix).
- itemtypes.json: brass-token (5), prefix (8).
- realms.json: peermoor only.

### Tests that pin the world (must be grown deliberately by the content task)
- internal/content/slice_test.go: TestSliceLoad (counts 11 rooms / 5
  chartypes / 2 itemtypes, cast map), TestSliceExitsResolve,
  TestSliceExchangeReachable, TestSliceFlagsAndRealms (safe and realm
  only on exchange/gate; others route/wild realm-less),
  TestSliceChartypeDrops, TestSliceNumbers (hp/damage/xp, aggressive
  flags, schedule shape, item values, raw-JSON key presence:
  factor explicit damage/xp; schedule only on traceroute; realm key
  only on exchange/gate), TestSliceChartypePlacement (room/respawn per
  chartype; respawn key presence; schedule only on traceroute).
- cmd/peermoor/slice_test.go: acceptance run both legs (text + WS);
  sliceArea5Text / sliceArea5WS walk area 5; residue pins XP 41,
  level 3, MaxHP 40, marks 13; runtime ~140–170 s;
  -timeout 900s; sliceKnownRefusals list; sliceAllowedRefusals only the
  safe-room attack refusal.
- notes/acceptance-run-041.md holds runtime/seeds/residue/pins detail.

### Design docs open state
- sections/1-vocabulary.md §1.7 has Slice numbers + Area 5 numbers;
  §1.8 is the area 5 design block (pattern to copy for area 6).
- names.md Area 5 accepted 2026-12-26; no Area 6 section yet.
- expansion-plan.md §4 ladder: area 6 = the colo — cage, rack, cold
  aisle, PDU, patch panel; joins at Cut or Cable Yard east; wakes E3.
- INDEX.md "Growth" still says "Area 5 (the routing table) is the next
  area" — stale, needs updating when area 6 lands (DESIGNER-owned doc).
- sections/4-persistence.md §4.15.2 lines ~447–451: "A dead chart does
  not step. A chart whose room is not in its schedule stays put." —
  needs engaged-skip added; lines ~485–492 the "As built (task 043)"
  paragraph flagged with "(…folding this rule into it is the next
  DESIGNER pass.)" — fold and retire the flag.
- sections/4-persistence.md §4.13 Trade rules: "The broker's presence =
  the room's kind is exchange (a content flag for merchants is a future
  extension)."

## What remains to be designed (NOT done, no decisions made)
1. Join cell recommendation (Cut east (3,2) vs Cable Yard east (2,3))
   with reasoning; owner picks.
2. Area 6 room list: ids, display names, kinds (route/wild), exits
   (grid-honest, one join, no safe), descriptions in data-centre
   vocabulary.
3. Cast + item(s): stats authored per area, flee-order check for any
   aggressive room, schedule checks if patrolling.
4. names.md Area 6 section (proposal, owner acceptance pending).
5. §1.9 (new) area 6 design block + §1.7 "Area 6 numbers" table.
6. E3 decision: does the colo need an exchange-like room without a
   broker? If yes → content-flag spec (flags.merchant vs chartype rule),
   wording pins, engine task NAME/SCOPE/DONE. If no → state explicitly
   "E3 stays postponed".
7. Fold the 043 engaged-skip wording into §4.15.2 bullet (~line 450) and
   retire the flagged as-built paragraph's note.
8. Task files NAME/SCOPE/DONE: content task for area 6 + acceptance
   update (slice pins); engine task only if E3 triggered.
9. Update expansion-plan.md (mark area 6 designed; remove from ladder or
   annotate), INDEX.md Growth line.

## Working directory
/home/lee8oi/code/peermoor
Design files: design/peermoor/{INDEX.md,names.md,expansion-plan.md,
sections/1-vocabulary.md,sections/4-persistence.md,...}
