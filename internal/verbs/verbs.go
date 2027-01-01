// Package verbs is the engine's verb registry (design master-design.md
// §3): the fixed Go table of slice verbs, the pure parser that turns an
// input line into a verb plus resolved arguments, and the help
// formatter that reads the same table.
//
// Everything a caller needs before dispatch is data; everything after
// dispatch is code. The registry is engine behaviour, not authored
// world data — it is never loaded from content/. Refusals are returned
// values and never enter the event log. Nothing in this package
// mutates world state.
package verbs

// ArgShape is the argument shape of a verb (§3.1).
type ArgShape string

const (
	ArgNone   ArgShape = "none"   // no argument
	ArgWord   ArgShape = "word"   // one word (a direction or short noun)
	ArgText   ArgShape = "text"   // the rest of the line verbatim
	ArgItem   ArgShape = "item"   // an item in the actor's reach
	ArgTarget ArgShape = "target" // a character in the room, or self if allowed
)

// TargetKind is what a verb may point at (§3.1). The resolver only
// offers these kinds. A verb with ArgShape none has empty Targets.
type TargetKind string

const (
	TargetRoom      TargetKind = "room"
	TargetExit      TargetKind = "exit"
	TargetCharacter TargetKind = "character"
	TargetItem      TargetKind = "item"
	TargetSelf      TargetKind = "self"
)

// Guilds group verbs for help and GUI affordance panels (§3.2).
const (
	GuildMovement = "movement"
	GuildTalk     = "talk"
	GuildItems    = "items"
	GuildCombat   = "combat"
	GuildSelf     = "self"
	GuildTrade    = "trade"
	GuildSocial   = "social"
)

// Verb is one registry entry: the pure data the parser, the help text
// and the GUI read (§3.1, §4.6). The registry carries no handler
// pointer — dispatch code lives engine-side in map[verbName]HandlerFunc,
// and a verb missing from that map is a startup error.
type Verb struct {
	Name     string       // canonical, lower-case
	Aliases  []string     // never a canonical name of any verb; shown in help listings
	ArgShape ArgShape     // none | word | text | item | target
	Targets  []TargetKind // what the verb may point at
	Guild    string       // group for help and GUI panels
	Summary  string       // one line, imperative
	Hidden   bool         // omitted from the grouped help listing; lookup, parse and dispatch unchanged
	// HiddenAliases resolve in Lookup/Parse exactly like Aliases but
	// are never displayed (grouped listing, alias parentheses) and
	// never offered by Suggest — the old spellings of a renamed verb
	// stay typed-compatible while help shows only the canonical name.
	HiddenAliases []string // never a canonical name of any verb
}
