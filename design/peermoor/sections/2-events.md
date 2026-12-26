<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/2-events.md §N. -->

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

