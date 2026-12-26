# Peermoor — in-fiction names: theme-per-area proposal

Status: **accepted and applied** — owner, 2026-12-25: all four areas
accepted; task 036 applied the names to `content/` (display names and
description only) and 037 re-pinned the engine prose that speaks the
merchant's name. This file remains the record of why each area is
named as it is; the naming rule (a theme per area) is the standing
direction as the map grows.

History: written 2026-12-25 as a proposal after the owner's steer
(use modern internet terms creatively, without being senselessly
random — different areas of the map each have a theme and relative
names for scenery, NPCs, mobs, and so on). It superseded the 2026-12-24
whole-world directions ("Plain Peering", "The Toll Road", "The Moor")
and their slot table, which the owner did not pick
(sessions/notes/owner-decisions.md).

## The rule

- The map divides into **areas**: groups of rooms that share one
  vocabulary layer.
- A name in an area is drawn from that layer and reads in two senses at
  once — the ordinary networking sense and the ordinary English sense.
  If network people do not really use the word in that sense, it does
  not go in.
- Areas do not mix layers: an area's rooms, scenery words, NPCs, mobs
  and items all belong to its own layer.
- Ids (slugs) do not change. A pick changes display names and
  description text in content/ only.

## The map in four areas

```
                   [ yard ]
                      |
[ spur ] — [ backbone ] — [ loop ] — [ cut ]
                      |
                   [ gate ]
                      |
                 [ exchange ]
```

| area | rooms | vocabulary layer |
|------|-------|------------------|
| 1 — the peering floor | exchange, gate | peering and the registry |
| 2 — the trunk | backbone | long-haul transport (outside plant) |
| 3 — the stub | spur | the dead end: stub networks, unallocated space |
| 4 — the local loop | loop, yard, cut | the access plant |

The umbrella words — *the lattice*, *Peermoor*, *marks*, the sixteen verbs —
stay as they are: they name the world, not an area.

## Area 1 — the peering floor (exchange, gate)

Layer: peering and the registry — the civic side of the network: the
place where networks agree to carry each other's traffic, and the books
that record who is who.

Words the layer owns: exchange, meet-me, port, route server, looking
glass, IRR, ROA, registry, registrar, delegation, broker.

| slot | now | proposed | the reading |
|------|-----|----------|-------------|
| square | the Exchange | the Exchange (unchanged) | the meet-me floor of an internet exchange |
| board | the looking glass | the looking glass (unchanged) | an exchange's looking-glass server |
| notice | a notice | a notice (unchanged) | an announcement to the membership |
| merchant | the factor | **the broker** | the route broker who matches networks at an exchange |
| gate | the Gate | the Gate (unchanged) | the border session that admits traffic |
| newcomer | — | a new port | a member's port on the peering LAN |

Why it fits: the Exchange is already "neutral ground where realms meet"
(§1) — that is what peering is; the Gate is the border where the realm
admits traffic. Only one name moves (the merchant), and "broker" keeps
the trade: the broker matches, the factor counts. Alternatives: the
registrar for the merchant; the Border for the Gate.

## Area 2 — the trunk (backbone)

Layer: long-haul transport — the outside plant between towns: the trunk
run, its spans, its splices, the repeater huts along it.

Words the layer owns: trunk, span, splice, repeater, amplifier, conduit,
duct, pole route, slack coil, handhole, drum.

| slot | now | proposed | the reading |
|------|-----|----------|-------------|
| room | the Backbone | **the Trunk** | the trunk run ("backbone" stays the concept, §1.1) |
| junction | "Ruts run east and west" | **the splice** | the forks are where the three runs are spliced |
| scenery | dirt trunk road | the pole route, a conduit, slack coils, a repeater hut | the plant of a long-haul span |

Why it fits: one road with two branches is a trunk with two spans; the
junction where it forks is a splice. No one lives here (a junction
room), so the area carries its theme through name, description and exits.

## Area 3 — the stub (spur)

Layer: the dead end — in network language a *stub* is a network with one
way out, and ground no one has allocated is *unallocated* space that
should not appear in a routing table at all.

Words the layer owns: stub, stub resolver, cache, TTL, glue, bogon,
unallocated.

| slot | now | proposed | the reading |
|------|-----|----------|-------------|
| room | the Spur | **the Stub** | a stub network: one link in, one link out |
| mob | a road-tramp | **a bogon** | an unallocated drifter that should not be on the table |
| scenery | weeds in the ruts | a cache box on a pole, its door hanging open | a cache at the end of a stub resolver |

Why it fits: the Spur is the map's first dead end — one link to the
Backbone and nothing beyond. Alternative: a flapper (a route that keeps
appearing and disappearing) for the mob.

## Area 4 — the local loop (loop, yard, cut)

Layer: the access plant — the loop from the trunk to the door: copper and
fibre on poles, pedestals, cross-connect cabinets, the cable yard, and
the cable cut.

Words the layer owns: local loop, drop, pedestal, cross-connect, NID,
demarc, cable yard, drum, cut, tap, backhoe fade.

| slot | now | proposed | the reading |
|------|-----|----------|-------------|
| room | the Loop | **the Local Loop** | the loop from the exchange out to the subscriber |
| room | the Yard | **the Cable Yard** | where the drums and coils are kept |
| room | the Cut | the Cut (unchanged) | a cable cut |
| mob | a toll-taker | **a line-tapper** | one who taps the line and takes what passes |
| item | a brass token | **a brass tag** | a cable tag tied to a run, brass for salvage |

Why it fits: all three rooms are already plant words — the local loop, a
cable yard, a cable cut. The Cut is where the run was cut, so the mob
there taps what still passes. Alternatives: the throttler for the mob; a
brass block for the item (an address block); keep the brass token.

## Area 5 — the routing table (routing-table, next-hop, leak, blackhole)

**Status: ACCEPTED by the owner 2026-12-26.** Owner picked
area 5 from the expansion ladder. Layer: the control plane — what a
router keeps in order to forward: the routing table itself, the next hop,
a route leak, a blackhole route, a prefix, a flapper.

Words the layer owns: routing table, next hop, prefix, metric, route
leak, blackhole, flapper, traceroute, default route, blackhole route.

| slot | now | proposed | the reading |
|------|-----|----------|-------------|
| room (join) | — | **The Routing Table** (`routing-table`) | where the routes are kept; joins the Trunk north |
| room | — | **The Next Hop** (`next-hop`) | the next hop on the path |
| room | — | **The Leak** (`leak`) | a route leak, a route that escaped its scope |
| room | — | **The Blackhole** (`blackhole`) | a blackhole route: traffic goes in, nothing comes out |
| mob (patrol) | — | **a traceroute** (`traceroute`) | a traceroute that walks the path in order; not aggressive |
| mob (aggressive) | — | **a flapper** (`flapper`) | a route that keeps appearing and disappearing; attacks on sight |
| item | — | **a prefix** (`prefix`) | an advertised prefix; dropped by the flapper, value 8 marks |

Why it fits: the routing table is the control plane no existing area
uses (the Trunk is plant, the Stub is a dead end, the loop is access
plant, the peering floor is civic). A traceroute is a walk along the
path — it patrols routing-table ↔ next-hop in path order. A flapper is
the classic unstable route — it attacks on sight at the Blackhole, the
colony's first deliberately aggressive chart (§4.15 `aggressive`).
"The Null Route" (the ladder's area 9 name) is NOT used here: the dead
end is **the Blackhole** instead, so the two names do not collide.

Alternatives considered: "The Default Route" for the join room (accurate
but longer; the Routing Table reads better as a place); "a leak" for the
aggressive mob (already a room); "a route" for the item (a prefix is the
thing that is advertised and dropped).

## Area 6 — the colo (patch-panel, cage-row, cold-aisle, rack, pdu)

**Status: ACCEPTED by the owner 2026-12-26** (as proposed; recorded in
sessions/notes/owner-decisions.md). Owner picked area 6 from the
expansion ladder. Layer: the data centre —
the physical hall a network's equipment sits in: the cage row, the cold
aisle, the rack, the PDU, the patch panel.

Words the layer owns: colo, cage, rack, cage row, cold aisle, hot aisle,
PDU, patch panel, cross-connect, cabinet, floor tile.

| slot | id | proposed display name | the reading |
|------|----|-----------------------|-------------|
| room (join) | `patch-panel` | **The Patch Panel** | where the run from the Cut is terminated and jumpered on |
| room (hub) | `cage-row` | **The Cage Row** | the row of cages that is the hall's spine |
| room | `cold-aisle` | **The Cold Aisle** | the aisle on the cool side of the racks |
| room (dead end) | `rack` | **The Rack** | one rack, the end of the row |
| room (dead end) | `pdu` | **The PDU** | the power strip that feeds it |

Why it fits: the colo is the one layer the map does not have — the
physical hall. The patch panel is where outside plant lands (the Cut's
run ends there), the cage row is the hall's spine, the cold aisle is the
walkway between rows, and the rack and the PDU are its two dead ends —
equipment and power. Every word is ordinary data-centre vocabulary used
in its ordinary sense; no invented slang, no cyber-anything. The A6.2
graph's shape carries the layer: a corridor (patch-panel → cage-row →
cold-aisle → rack) with a power spur (pdu) off the hub.

Alternatives considered: "The Cage" for the hub (shorter, but the row
reads as the spine and the cage reads as one enclosure); "The Cabinet"
for the rack (both correct; rack is the plainer word); "The Floor Tile"
for the cold aisle (too small a thing for a room); "The Cross-Connect"
for the join (already the Local Loop's word in Area 4, §1.4).

Cast and item slots (proposed alongside, pinned at A6.4): a cage hand
(patrol), a hot-aisle crawler (aggressive), and a jumper (item).

## What stays the same on any pick

- Room, chartype and itemtype ids (slugs are permanent, §1.3); the map
  graph; kinds; safe flags; stats; verbs; event types.
- The umbrella words: the lattice, Peermoor, marks, the looking glass,
  a notice.
- The §1.1 register rules: ordinary networking words in their ordinary
  senses; no invented slang; no cyber-anything.

## How the owner picked

Picked by area: the owner accepted all four areas on 2026-12-25. The
pick was by area, not by slot row.

Applied in one content task (036): display names and description text in
`content/rooms.json`, `content/chartypes.json`, `content/itemtypes.json`.
No engine or store change; no id change. 037 then re-pinned the engine
prose that speaks the merchant's name (§4.13).

## Superseded (2026-12-24 directions, kept for the record)

Three whole-world directions — A "Plain Peering" (keep the §1 defaults),
B "The Toll Road" (line plant, turnpike, tolls), C "The Moor" (moorland
English) — plus a slot table. Not chosen; superseded by the
theme-per-area scheme above.
