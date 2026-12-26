# Peermoor — design INDEX (design authority)

This directory is the DESIGNER engagement workspace and the project's
design authority. `master-design.md` was split into per-section files
under `sections/` on 2026-12-26 (owner decision: the 86 KB single file
was a context cost for every session that needed one part of it).

## Design authority

- **`design/peermoor/INDEX.md`** (this file) — the roadmap/status header,
  the section map, and the compatibility line for old citations.
- **`design/peermoor/sections/N-*.md`** — the design proper, one file per
  §; these files ARE the master design. "As built" notes and wording pins
  stay with their section: they are live authority, not archive.
- **`design/peermoor/expansion-plan.md`** — the working document for
  world expansion: standing rules for new areas, the engine capability
  ledger (E1–E7), the grid anchor, the candidate ladder, the per-area
  process. The live roadmap detail lives here.
- `design/peermoor/names.md` — theme-per-area naming rule and the
  accepted area tables (the record of the why).
- `design/peermoor/brief.md` — owner-supplied input (unchanged).

**Compatibility line.** Old references of the form "master-design §N[.M]"
resolve to the section file whose `## N.` header is that section: §1 →
`sections/1-vocabulary.md`, §2 → `sections/2-events.md`, §3 →
`sections/3-verbs.md`, §4 → `sections/4-persistence.md`, §5 →
`sections/5-text-protocol.md`, §6 → `sections/6-browser.md`, §7 →
`sections/7-builder.md`, §8 → `sections/8-implementation.md`. Section
numbers and sub-section numbers (§4.15, §5.6, §7.5, …) are unchanged.
Cite as `sections/4-persistence.md §4.15` from now on.

## Status header

Status: complete — §1–§8 written. §4 folded 2026-12-24 (AUDITOR A1–E11);
§4.12–§4.14 added 2026-12-24 (binding & creation; wording pins;
emitters); §8 implementation plan written 2026-12-24; §4.12.2, §4.13 and
§4.14.4 pinned 2026-12-25 (name case; list punctuation; block on entry,
glass on placement and respawn). 2026-12-25: §5.5 respawn separator
confirmed as built (035); x/crypto closure and the owner's
theme-per-area names steer recorded; names.md revised theme-per-area and
accepted by the owner — 036 applied it to content/ and 037 re-pinned the
engine prose; §4.13 re-pinned to "the broker" wording, and the doc's
display-name examples refreshed to the 036 names (§1.4, §1.7, §3.2,
§5.5, §5.6, §5.7, §6.5, §7.3, §8, §4.3 operations note). 2026-12-26:
§4.15 added — `aggressive` (E1) and `schedule` (E2) behaviour pinned,
built by task 040 (as built note in §4.15); the document is split into
`sections/` (this file).

## Section map (the roadmap)

| § | Section | File | State |
|---|---------|------|-------|
| 1 | Vocabulary & world model | `sections/1-vocabulary.md` | written 2026-12-23; names 2026-12-25; §1.9 area 6 2026-12-26 |
| 2 | Event taxonomy | `sections/2-events.md` | written 2026-12-23 |
| 3 | Verb registry | `sections/3-verbs.md` | written 2026-12-23 |
| 4 | Persistence & tick (AUDITOR A1–E11, folded 2026-12-24) | `sections/4-persistence.md` | written 2026-12-24; §4.15 2026-12-26 |
| 5 | Text protocol & prose renderer | `sections/5-text-protocol.md` | written 2026-12-23 |
| 6 | Browser view & the slice widget | `sections/6-browser.md` | written 2026-12-23 |
| 7 | Builder schema & validation | `sections/7-builder.md` | written 2026-12-23 |
| 8 | Implementation plan (task-file format) | `sections/8-implementation.md` | written 2026-12-24 |

Each section is a separate DESIGNER session. Sections accumulate here;
none restates another.

## Recorded owner constraints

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
- Design doc split into `sections/` (owner, 2026-12-26; 86 KB single file
  was a context-cost problem).

Input: `design/peermoor/brief.md` (owner). Licence: MIT (owner,
2026-12-24).

Standing rule (owner, in-session 2026-12-23): dependencies are the Go
stdlib plus Go team modules only. No third-party packages. Hand-roll for
control, licensing, and customisation.

## Growth

Expansion of the world (new areas, new capabilities) is governed by
`design/peermoor/expansion-plan.md`: the standing rules every new area
follows, the engine capability ledger, the grid anchor, and the candidate
ladder. Area 5 (the routing table) is designed — `sections/1-vocabulary.md
§1.8`. Area 6 (the colo) is designed — `sections/1-vocabulary.md §1.9`
(step ladder `design/peermoor/areas/area6-steps.md`). Per-area work runs
one step per session under `design/peermoor/area-process.md` (which
supersedes expansion-plan.md §6). Area 7 (the peering fabric) is the next
area on the ladder.

---

Licence: MIT (owner, 2026-12-24).
