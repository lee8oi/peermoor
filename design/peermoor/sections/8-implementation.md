<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/8-implementation.md §N. -->

## 8. Implementation plan — what remains

> **As built (2026-12-25).** Every item in this section (025–034) was
> cut, executed and logged; nothing here is still open. The section is
> kept as the record of how the build was phased. The live forward plan
> for expansion is `design/peermoor/expansion-plan.md`.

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
