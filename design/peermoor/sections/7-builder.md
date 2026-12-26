<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/7-builder.md §N. -->

## 7. Builder schema & validation

The builder is **out-of-band**: an agent drafts `content/` JSON against
the schema in this section, the validator checks it, the owner reviews a
diff, and the world reloads. The engine loads exactly this schema. Nothing
in the builder runs in the runtime loop.

### 7.1 Files and top-level shape

`content/` holds four JSON arrays (the loader's file names are fixed):

| File | Element | Key |
|------|---------|-----|
| `realms.json` | realm | `id` |
| `rooms.json` | room | `id` |
| `chartypes.json` | chartype | `id` |
| `itemtypes.json` | itemtype | `id` |

One array per file, no wrapper object, no comments. Unknown keys are an
error (a typo must not silently vanish). `internal/content` types gain
explicit JSON tags matching the tables below.

### 7.2 Room

```json
{
  "id": "exchange",
  "name": "The Exchange",
  "realm": "peermoor",
  "kind": "exchange",
  "description": "You stand in a brick square. …",
  "exits": [
    {"direction": "north", "target": "gate", "state": "announced"}
  ],
  "flags": {"safe": true}
}
```

| field | req | rule |
|-------|-----|------|
| `id` | yes | slug (§1.3) |
| `name` | yes | non-empty display name |
| `realm` | no | realm slug that exists in `realms.json`; absent = realm-less (route/wild) |
| `kind` | yes | `exchange` \| `gate` \| `route` \| `wild` |
| `description` | yes | non-empty; plain text, no markup |
| `exits` | yes | array, may be empty; each `{direction, target, state}` |
| `flags` | no | `{"safe": bool}`; `safe: true` is valid only on kind `exchange` or `gate` |

Exit rules: `direction` ∈ {north, south, east, west}; no two exits with
the same direction on one room; `target` is a room slug that exists;
`state` ∈ {announced, withdrawn} (default `announced` when omitted).
**Symmetry:** every exit must have a reverse exit on its target room in
the opposite direction with the same state (all links are two-way, §1.3).

### 7.3 Chartype

```json
{
  "id": "toll-taker",
  "name": "a line-tapper",
  "description": "A line-tapper holding the Cut. Drops a brass tag.",
  "hp": 16, "damage": 4, "xp": 14,
  "room": "cut",
  "respawn": 60,
  "drops": ["brass-token"],
  "aggressive": true
}
```

| field | req | rule |
|-------|-----|------|
| `id` | yes | slug, unique |
| `name` | yes | display name (lower-case article form: "a bogon") |
| `description` | yes | non-empty |
| `hp` | yes | ≥ 1 for a combat-capable chart; 0 allowed only when `aggressive` is false and `damage` is 0 |
| `damage` | yes | ≥ 0; 0 = does not fight |
| `xp` | yes | ≥ 0 |
| `drops` | no | itemtype slugs that exist; each dropped once on death |
| `aggressive` | yes | bool — attacks on sight |
| `room` | no | room slug where the chart spawns; absent = not placed |
| `respawn` | no | seconds after death before re-spawn (≥ 0); 0/absent = no respawn |
| `schedule` | no | array of room slugs in patrol order; absent or `[]` = stationary |

This closes two items left unmodelled in §1.7: `room` is the
chartype→room placement, and `respawn` is the 60 s re-spawn timer.
`Schedule` is a plain `[]string` of room slugs (patrol order); validation
checks each slug resolves to a room — every chart in the slice is
stationary.

### 7.4 Itemtype and realm

- **itemtype:** `id` (slug, unique), `name`, `description`, `value`
  (int ≥ 0, in marks).
- **realm:** `id` (slug, unique), `name`, `blurb`.

### 7.5 Validation rules (the `internal/content` validator)

`Validate(w *World) []error` (or a `ValidationError` list) runs at load
and in the builder. A world with any error is refused — the engine does
not start on invalid content. Checks, in this order:

1. **Grammar** — every id is a slug; names and descriptions non-empty.
2. **Uniqueness** — ids unique within each of the four lists.
3. **References** — every exit target is a room; every room `realm` is a
   realm; every chartype `drops` entry is an itemtype; every chartype
   `room` and `schedule` entry is a room.
4. **Symmetry** — exits are two-way (opposite direction, same state).
   A one-way link is an error in this schema.
5. **Flags** — `safe` only on `exchange`/`gate`.
6. **Reachability** — every room is reachable from the exchange (±the
   start room) through `announced` exits only. A room behind only
   withdrawn links is an error.
7. **Numbers** — non-negative; `hp`/`damage` rules of §7.3.

The slice (`content/` as shipped) must pass all seven; the existing
slice tests stay as regression.

### 7.6 Builder workflow (out of band)

```
draft JSON  ->  content.Validate  ->  error list (none = valid)
           ->  owner reviews the diff of content/
           ->  world reload (engine restarts against the new content)
```

- No write path from the running engine to `content/`; the builder is a
  separate command (`cmd/peermoor` has a `validate <dir>` subcommand or a
  small `internal/builder` tool) — its shape is an implementation choice.
- `world reload` is a server restart in the slice; hot reload is out of
  scope.

### 7.7 Notices and Event.Data (deferred items closed here)

- **Notices** are state, not content: a notice is
  `{id, at, author, text}` on the looking glass; it is produced by the
  `notice` verb and read back on entering the Exchange. Per §4.2 they
  live in `data/state.json` (same durability as world state) and never
  in `content/`.
- **Event.Data** stays `map[string]any` in the event envelope; the §2.4
  tables are its schema. Typed per-event structs are an optional future
  refinement; the envelope does not change. A validator for event data is
  not needed in the slice because only the engine emits events.

### 7.8 Resolved by §4 (2026-12-24)

- Notices persist in `data/state.json` (§4.2).
- Dangling references (state naming a missing room/content id) are a
  **startup error** (§4.3, F10), consistent with §7.5's "invalid world
  refused": both guards fail closed, neither repairs.

Licence: MIT (owner, 2026-12-24). In-fiction names: decided 2026-12-25 — theme-per-area, applied in 036 (§1.4).

---

