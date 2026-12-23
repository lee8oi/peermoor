# Peermoor — design brief (owner input)

Status: pre-design. This file is owner-supplied input to the DESIGNER
engagement; it is not a spec. Everything below is either a decision the
owner has made or a question still open. The DESIGNER's job is to turn
this into design/peermoor/master-design.md with concrete decisions, a
component inventory, and an implementation plan ready for PLANNER task
files.

## 1. What this is

A persistent, text-native multiplayer world — a reimagined MUD — with a
modern interface. Terminal fundamentals stay canonical; the GUI is a
view over structured events, not a scraper over prose.

Name: **peermoor** · module `github.com/lee8oi/peermoor` · binary
`peermoor` (server). Early dev host: `peermoor.leeforest.dev` behind
the leeforest gateway (same pattern as soshell).

## 2. Theme (decided)

Inspired by the modern internet, not by cyberpunk/hacker aesthetics.
The organising metaphor is **peering**: autonomous systems (realms)
agreeing to carry each other's traffic, with treaties, announcements,
and withdrawals.

- The town square is an internet exchange — neutral ground where
  realms meet. That is *why* the social layer is the natural centre.
- Neighbouring realms are always there doing diplomacy, so a solo
  player is never standing in an empty room.
- World vocabulary is the ordinary language of networking, not
  invented slang: realm, hop, link, edge, backbone, last mile,
  route, withdrawal, announce, looking glass, root, lattice.
- Tone: working-class frontier / civic, not neon-noir. No
  "hacker" tropes.

Open: the in-fiction vocabulary list and the precise tone guide
(DESIGNER to produce; owner will review).

## 3. Decided constraints

- **Language: Go (1.27), stdlib-first.** Allowed deps: Go team
  modules only (e.g. `golang.org/x/crypto`). No third-party packages.
  Goal is full control of sources and open-source licensing.
- **Own `ws/` as a first-class package of this module** — peermoor/ws
  was copied from ~/code/soshell/ws and its import path rewritten.
  Self-contained from here: no dependency on the soshell module, no
  backports, no shared module. It exists to be customized for
  peermoor's needs (the hand-rolled ws was written to be owned, not
  reused verbatim).
- **Persistence: no embedded DB.** Atomically-written JSON / JSONL,
  the soshell `store.go` pattern.
- **Transport: two, one engine.** Plain-text socket (telnet-ish) and
  browser WebSocket speak to the same session layer; browser gets
  structured events, text gets the prose renderer.
- **Browser client**: minimal JS, DOM text nodes only, no innerHTML.
- **Auth**: reuse the soshell model — accounts (bcrypt), guest
  sessions, cryptographic resume token in sessionStorage, 7-day
  sliding expiry, persisted registry.
- **Deployment**: single plain-HTTP listener on 127.0.0.1:<port>,
  SIGTERM drain inside the leeforest gateway's 5s window, keepalive
  pings (soshell-compatible).

## 4. Architecture decisions already agreed (owner + prior discussion)

- **The structured event stream is the source of truth.** The engine
  emits typed events (`combat.damage`, `room.entered`,
  `item.acquired`, `shop.transaction`, ...); the text renderer and
  GUI widgets are views over the same events. No regex parsing of
  prose.
- **Verbs are data.** A verb registry (name, argument shape, target
  types, handler). The parser reads it for text input; the GUI
  generates affordances from the same table.
- **Single-player is not a degraded mode.** Same engine; "how many
  humans are attached" is a runtime fact, not an architectural
  branch. Persistent shared world state from commit one.
- **Social structure from day one**: identity, presence (who is in
  which room), room-scoped chat/emotes, durable world echoes
  (notices, public event log), shared world state.
- **Solo-play cast**: deterministic NPCs with schedules (guard,
  merchant, traveller) plus a couple of rival-adventurer NPCs who use
  the same verbs players do.
- **Builder agent is out-of-band**: drafts room/mob/item/quest data
  against a strict schema; a validator checks cross-references and
  reachability; owner reviews a diff; world reloads. Same schema the
  engine loads.
- **No LLM in the runtime loop** (owner chose against direct LLM
  integration).

## 5. Slice scope (first end-to-end cut)

In:
- 6–8 rooms: town square, gate, 4–5 wilds.
- 1 friendly NPC (merchant).
- 2 mobs (a weak one, a slightly less weak one).
- 1 lootable item type, 1 loot drop.
- Combat + levels + XP.
- Buy *or* sell (not both).
- Event log, prose renderer, one GUI widget reading an event.

Out (deliberately deferred):
- Any second town, any dungeon, bosses, factions, quests.
- Dialogue trees beyond 5–10 lines.
- Crafting entirely.
- Skills, spells, status effects beyond HP.
- Map, inventory UI, character sheet.
- The full economy.

## 6. Repository shape (proposed; DESIGNER to confirm)

```
cmd/peermoor/        server binary
internal/world/      rooms, objects, mobs, players; the state graph
internal/sim/        tick loop, scheduling, combat, spawn/respawn
internal/event/      typed event log — the source of truth
internal/verbs/      verb registry: parse, validate, dispatch
internal/render/     prose renderer (per-observer view)
internal/transport/  text socket + WebSocket session layer (imports ws/)
internal/store/      accounts, characters, world persistence
internal/content/    JSON schema for rooms/items/mobs + validation
internal/builder/    authoring tool surface (out-of-band)
web/                 browser client (minimal JS, DOM text nodes only)
content/             the actual world files
```

## 7. Open questions for AUDITOR (expensive to reverse)

1. **Is the event log the state, or derived from state?** (Event
   sourcing vs state-with-event-log.) Affects replay, save format,
   and how the GUI stays consistent.
2. **Persistence format**: JSON-per-entity snapshot vs JSONL event
   log vs both (snapshot + log). Affects crash recovery and world
   reset semantics.
3. **How much of the verb system is code vs data** — where is the
   line between a registry entry and a Go handler?
4. **Tick model**: fixed-rate tick vs scheduled timers vs
   on-demand. Affects determinism and testability.

## 8. Decisions still needed from the owner

- Whether `golang.org/x/crypto` stays (bcrypt) or the project goes
  fully stdlib via `crypto/pbkdf2`.
- Working name of the world in-fiction (Peermoor the region, the
  town square's own name, etc.).
- License for the open-source release.

## 9. Next steps (kit routing)

1. DESIGNER engagement → `design/peermoor/master-design.md`
   (world model, event taxonomy, verb registry shape, slice scope,
   persistence format, solo-play cast, builder schema, implementation
   plan in task-file format).
2. AUDITOR → decisions on §7.
3. PLANNER → distill implementation plan into task files.
4. EXECUTOR → first slice.
