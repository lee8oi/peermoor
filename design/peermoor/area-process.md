# Peermoor — area design protocol (one step per session)

Status: drafted 2026-12-26 (DESIGNER) for owner confirmation. Replaces the
single-session-per-area process in `expansion-plan.md §6` for area work.

## The failure this fixes

Area sessions tried to settle join cell, rooms, cast, numbers, names,
engine needs, doc writes and task files in one sitting. Each answer pulled
in another question; context filled; the session looped and left nothing
the PLANNER could use.

Fix: cut an area into **steps**. A step has one question and one output.
A session runs exactly one step.

## The step card

Every step is a card written *before* the session runs (DESIGNER at the
end of the previous step, or the owner from the ladder):

    ID:           A6.1
    QUESTION:     one sentence, answerable
    INPUTS:       exact files and line ranges to read — nothing else
    OUTPUT:       the one file/section the step writes
    DONE:         how you know the step is finished
    OUT OF SCOPE: named questions that belong to other steps

## Rules for a step session

1. **Load the card, run the step, stop.** Read only INPUTS. If the answer
   needs a file not on INPUTS, that question belongs to another step —
   park it.
2. **Answer first.** The first substantive reply states the answer, or
   for an owner gate gives the options and a recommendation. Evidence
   after, not before.
3. **Budget.** At most ~3 evidence reads beyond INPUTS. If the question
   is still not answerable, the step is too big: split it, write HELD,
   and relay.
4. **Park, don't chase.** Anything noticed outside the question gets one
   line in the ledger's PARKED list; it is not investigated this session.
5. **Owner gates stop the session.** When the answer is the owner's
   call, the session ends with the question. Never design both branches
   to depth.
6. **Never reopen a settled step.** Settled = it has a ledger line.
7. **Write before relaying.** A step is done when its ledger line and
   OUTPUT both exist on disk.
8. **No lookahead.** Do not start the next step's work, even if it looks
   one line away.
9. **The relay is the step's result only**: STEP, DECIDED, WROTE,
   PARKED, NEXT — at most ten lines.

## Ledger

`design/peermoor/areas/<area>-steps.md` holds the step cards and an
append-only ledger line per completed step:

    A6.1 | 2026-12-26 | join = Cut east (3,2) | owner pick | wrote ...

A new session resumes at the first card with no ledger line.

## The ladder (shape every area takes)

- A<n>.0 — housekeeping owed from earlier areas (folded notes, stale
  INDEX lines) — optional, tiny.
- A<n>.1 — join cell: recommendation + owner pick (owner gate).
- A<n>.2 — rooms: grid cells, ids, kinds, exits (no names yet).
- A<n>.3 — names: write the `names.md` section → owner acceptance
  (owner gate).
- A<n>.4 — cast, items, numbers table, flee-order check.
- A<n>.5 — engine need: E-ledger disposition; spec only if needed
  (engine task proposal is an owner gate).
- A<n>.6 — write the design block (e.g. `§1.9`), numbers in `§1.7`,
  INDEX / expansion-plan updates.
- A<n>.7 — task files in NAME/SCOPE/DONE form + relay to PLANNER.

A card is written only when the step before it is settled; later steps
start as one-line placeholders on the ladder.
