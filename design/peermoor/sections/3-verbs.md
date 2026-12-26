<!-- Part of design/peermoor/INDEX.md (master design split, 2026-12-26). Section numbers unchanged; cite as sections/3-verbs.md §N. -->

## 3. Verb registry

### 3.1 Shape

A verb is a registry entry plus a handler. The entry is data the parser,
the help text and the GUI all read; the handler is Go code that alone
touches world state. The line is: **everything a caller needs to know
before dispatch is data; everything that happens after dispatch is code.**

```go
type Verb struct {
    Name       string      // canonical, lower-case: "look", "go", "say"
    Aliases    []string    // "l", "n", "s", "e", "w" — never a canonical name
    ArgShape   ArgShape    // none | word | text | item | target
    Targets    []TargetKind // what the verb may point at: room, exit, character, item, self
    Guild      string      // group for help and GUI affordance panels
    Summary    string      // one line, imperative: "walk through an exit"
    Handler    HandlerFunc // (ctx, actor, args) -> outcome
}
```

- `Name` is unique across the registry; aliases are unique across all
  names and aliases. A duplicate is a startup error, not a last-wins map.
- The registry is a fixed table built in Go. It is not loaded from
  `content/`: verbs are engine behaviour, not authored world data. (New
  verbs ship as code.)
- `ArgShape`:
  - `none` — no argument (`look`, `inventory`, `status`).
  - `word` — one word, e.g. a direction or a short noun (`go north`).
  - `text` — the rest of the line verbatim (`say ...`, `emote ...`, `notice ...`).
  - `item` — an item in the actor's reach: carried or on the room's ground.
  - `target` — a character in the room, or self when `self` is allowed.
- `Targets` lists what the verb accepts; the resolver only offers those
  kinds. A verb with `ArgShape: none` has empty `Targets`.

### 3.2 The slice verb table

Sixteen verbs. Aliases are part of the contract; the rest of the table is
the implementation reference.

| Name | Aliases | ArgShape | Targets | Guild | Summary |
|------|---------|----------|---------|-------|---------|
| `look` | `l` | none | — | movement | look around the room |
| `go` | `n`,`s`,`e`,`w` (short forms of the direction) | word | exit | movement | walk through an exit |
| `say` | — | text | — | talk | speak to the room |
| `emote` | — | text | — | talk | perform an action |
| `notice` | — | text | — | talk | post a notice on the looking glass |
| `inventory` | `i` | none | — | items | list what you carry |
| `get` | `take` | item | item | items | pick up an item |
| `drop` | — | item | item | items | put an item on the ground |
| `attack` | `kill` | target | character | combat | fight a character in the room |
| `flee` | — | none | — | combat | leave a fight |
| `status` | `hp` | none | — | self | show your condition |
| `help` | `?` | word | — | self | list verbs, or one verb's usage |
| `sell` | — | item | item | trade | sell an item to the broker |
| `list` | — | none | — | trade | see what the broker buys |
| `who` | — | none | — | social | list attached characters |
| `quit` | — | none | — | self | end the session |

Notes that bind behaviour:

- `go north` and `n` are the same act. The direction is resolved against
  the room's exits: a link in state `announced` is traversable, a
  `withdrawn` link is not; a missing direction is a refusal.
- `sell` exists only where a merchant is present (the Exchange); `list`
  likewise. Elsewhere `sell` is refused as "The broker is not here."
- `attack` on a `safe` room is refused before anything is emitted.
- `flee` succeeds only from a fight; it moves the actor to the room's
  first exit in direction order (north, south, east, west).
- `quit` ends the session; the character is left where it stands.
- `help` with no argument lists verbs grouped by `Guild`; with a verb name
  it prints `Summary` and the usage line.
- Text verbs (`say`, `emote`, `notice`) keep the rest of the line verbatim,
  including spaces; empty text is a refusal.
- There is no `buy` in the slice — trade is sell-to-broker only (§1.7).

### 3.3 Parse and dispatch

```
input line
  -> trim; empty line = "look" (the bare return convention)
  -> split first word; look it up by Name, then Aliases (case-insensitive)
  -> unknown word: refusal "You don't know how to do that." — no event
  -> arity per ArgShape:
       none   : extra words -> refusal "That verb takes no argument."
       word   : exactly one word; missing -> refusal "Which way?"
       text   : remainder verbatim; empty -> refusal "That verb needs words."
       item   : resolve one item in reach (carried first, then ground),
                by display name or itemtype slug prefix; no match -> refusal
       target : resolve one character in the room by name prefix,
                or "self"/"me" where allowed; no match -> refusal
  -> handler(ctx, actor, args) -> Outcome
```

**Refusals are returned, not emitted.** A refusal produces the text for
the actor's session only and never enters the event log (§2.4, "Not
events"). A handler returns either a refusal or the list of events it
emitted.

**Target resolution is the only fuzzy part.** Matching is a unique
case-insensitive prefix against the display name; an ambiguous prefix is
a refusal that names the matches ("Which one: a bogon, a line-tapper?").
No matching against hidden or absent things.

**Direction order** is fixed: north, south, east, west.

### 3.4 Affordances (the GUI reads the same table)

The browser view generates its affordances from the registry rather than
from a second list:

- For the current room: one affordance per exit the room has in state
  `announced`, labelled with the direction, calling `go <direction>`.
- For each visible character other than the actor: `attack` (only where
  the room is not `safe` and the other is a `character`).
- For each item on the ground: `get`.
- The always-available verbs are `look`, `inventory`, `status`, `help`.

An affordance is a `{verb, arg, label}` triple derived from the verb
entry's `Name`, `ArgShape` and `Summary`; the browser sends the same
input line a text player would type, so both transports enter the parser
at the same point.

### 3.5 What the registry owns vs the engine

- The registry owns the verb name, aliases, argument shape, target kinds,
  guild, summary, and the handler pointer.
- The engine owns state and emits events through the log (§2); the
  handler is the only thing that mutates state and it must emit via the
  log rather than writing prose.
- The renderer (§5) turns the events into lines; a verb never formats
  prose itself.

### 3.6 Resolved from implementation (confirmed 2026-12-23)

Four points left open in §3.3 were settled while tasks 006–008 were built;
they are confirmed here as the contract:

- **Refusal texts** (constants in `internal/verbs/parse.go`):
  `You don't know how to do that.` (unknown word), `That verb takes no
  argument.` (none + words), `Which way?` (word missing where required),
  `That verb needs words.` (text empty), `One word only.` (word + extra),
  `You can't go that way.` (no such announced exit), `You see no such
  thing.` (no such item), `No one here by that name.` (no such target),
  `Which one: %s?` (ambiguous; the matches, comma-separated).
- **Word arity:** the word is *optional* when `Targets` is empty and
  *required* when it is not. That is the rule that separates `help`
  (optional topic) from `go` (direction required); no verb name is special-
  cased.
- **Item and target arguments are a phrase**, not a single word: the
  remainder of the line is matched as one phrase (`get brass`: the
  argument is a prefix of the display name "a brass tag" — or of the
  slug "brass-token") (§4.13).
- **Help format** (provisional until the §5 renderer confirms): guild
  headers `guild:`, then `  name (aliases) - summary`; single verb:
  `summary` then `usage: ...`. Deterministic order: `GuildOrder`
  (movement, talk, items, combat, self, trade, social; unknown guilds
  alphabetical after), verbs by name inside a guild.

### 3.7 Resolved by §4 and §6 (2026-12-24)

- **Dispatch is queued, drained at the tick boundary** (§4.6): the
  registry is pure data — `verbs.Verb` drops `Handler`; the engine holds
  `map[verbName]HandlerFunc` returning `Outcome{Refusal, Events}`; a
  missing handler is a startup error.
- **Affordances are computed server-side** and sent in `state` (§6.9).

---

