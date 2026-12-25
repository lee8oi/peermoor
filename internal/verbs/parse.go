package verbs

import (
	"fmt"
	"strings"
	"unicode"
)

// Refusal texts (§3.3). Refusals are returned values for the actor's
// session only — never events, never written to the log.
const (
	// RefusalUnknown: the first word matches no name or alias.
	RefusalUnknown = "You don't know how to do that."
	// RefusalNoArg: an ArgShape none verb received words.
	RefusalNoArg = "That verb takes no argument."
	// RefusalWord: an ArgShape word verb that requires its word has
	// none, or its word is not a direction for an exit verb.
	RefusalWord = "Which way?"
	// RefusalNoText: an ArgShape text verb has no remainder.
	RefusalNoText = "That verb needs words."
	// RefusalExtraWord: an ArgShape word verb received more than one
	// word. (Not pinned by §3.3; wording provisional.)
	RefusalExtraWord = "One word only."
	// RefusalNoExit: the direction is not an announced exit of the room.
	RefusalNoExit = "You can't go that way."
	// RefusalNoItem: no reachable item matches. (Wording provisional.)
	RefusalNoItem = "You see no such thing."
	// RefusalNoTarget: no character in the room matches. (Wording
	// provisional.)
	RefusalNoTarget = "No one here by that name."
	// RefusalAmbiguousFmt names the matches (§3.3).
	RefusalAmbiguousFmt = "Which one: %s?"
)

// Refusal is a parse refusal: text returned to the actor, never an
// event (§3.3 "Refusals are returned, not emitted").
type Refusal struct {
	Text string
}

// Error lets Refusal interoperate with error handling; the message is
// the refusal text verbatim.
func (r *Refusal) Error() string { return r.Text }

// ItemRef is a reachable item as the parser sees it. The engine
// supplies instances through the Resolver.
type ItemRef struct {
	ID       string // item instance id
	Name     string // display name
	Itemtype string // itemtype slug
}

// CharacterRef is a character in the room as the parser sees it.
type CharacterRef struct {
	ID   string // character instance id
	Name string // display name
}

// TargetRef is a resolved target: either self (where the verb allows
// it) or a character in the room.
type TargetRef struct {
	Self      bool
	Character CharacterRef // valid when Self is false
}

// Resolver supplies the world lookups the parser needs (§3.3). The
// engine implements it later; tests supply fakes. The parser only
// reads through it — it never mutates state.
type Resolver interface {
	// Carried returns the actor's pack in display order.
	Carried() []ItemRef
	// Ground returns the room's ground in display order.
	Ground() []ItemRef
	// Characters returns the characters in the actor's room, excluding
	// the actor, in stable order.
	Characters() []CharacterRef
	// Exits returns the room's announced exits keyed by full direction
	// ("north", "south", "east", "west"). Withdrawn and missing
	// directions are absent.
	Exits() map[string]string
}

// Parsed is a successful parse: the verb plus its resolved argument.
// Exactly one of Word/Text/Item/Target is populated, matching the
// verb's ArgShape (all zero for ArgShape none).
type Parsed struct {
	Verb   Verb
	Word   string     // word shape: canonical direction, or the topic word
	Text   string     // text shape: the remainder verbatim
	Item   *ItemRef   // item shape: the resolved item
	Target *TargetRef // target shape: the resolved character or self
}

// shortDirections maps the n/s/e/w aliases of `go` to full directions.
var shortDirections = map[string]string{"n": "north", "s": "south", "e": "east", "w": "west"}

var fullDirections = map[string]bool{"north": true, "south": true, "east": true, "west": true}

// canonicalDirection maps a direction word (short or full,
// case-insensitive) to its full form.
func canonicalDirection(w string) (string, bool) {
	w = strings.ToLower(w)
	if fullDirections[w] {
		return w, true
	}
	if d, ok := shortDirections[w]; ok {
		return d, true
	}
	return "", false
}

func targetsExit(v Verb) bool {
	for _, t := range v.Targets {
		if t == TargetExit {
			return true
		}
	}
	return false
}

func allowsSelf(v Verb) bool {
	for _, t := range v.Targets {
		if t == TargetSelf {
			return true
		}
	}
	return false
}

// Parse turns an input line into a verb plus resolved arguments
// (§3.3). It is pure: no state is read except through res, and none
// is mutated. Refusals are returned, never emitted. A nil res is
// allowed for verbs that need no lookup; exit, item and target
// resolution then refuse.
func (r *Registry) Parse(line string, res Resolver) (Parsed, *Refusal) {
	line = strings.TrimSpace(line)
	if line == "" {
		v, ok := r.Lookup("look")
		if !ok {
			return Parsed{}, &Refusal{Text: RefusalUnknown}
		}
		return Parsed{Verb: v}, nil
	}

	end := strings.IndexFunc(line, unicode.IsSpace)
	var first, rest string
	if end < 0 {
		first, rest = line, ""
	} else {
		first, rest = line[:end], line[end:]
	}
	rest = strings.TrimLeft(rest, " \t\r\n")

	v, ok := r.Lookup(first)
	if !ok {
		return Parsed{}, &Refusal{Text: RefusalUnknown}
	}

	switch v.ArgShape {
	case ArgNone:
		if rest != "" {
			return Parsed{}, &Refusal{Text: RefusalNoArg}
		}
		return Parsed{Verb: v}, nil

	case ArgWord:
		// The n/s/e/w aliases of `go` carry their own direction
		// (§3.2: "go north and n are the same act").
		if dir, ok := aliasDirection(first, v); ok {
			if rest != "" {
				return Parsed{}, &Refusal{Text: RefusalExtraWord}
			}
			return exitArg(v, dir, res)
		}
		if rest == "" {
			// §3.2: help with no argument lists verbs. A word verb
			// that points at nothing (empty Targets) takes its word
			// optionally; one that points at an exit requires it.
			if len(v.Targets) == 0 {
				return Parsed{Verb: v}, nil
			}
			return Parsed{}, &Refusal{Text: RefusalWord}
		}
		fields := strings.Fields(rest)
		if len(fields) > 1 {
			return Parsed{}, &Refusal{Text: RefusalExtraWord}
		}
		w := fields[0]
		if targetsExit(v) {
			dir, ok := canonicalDirection(w)
			if !ok {
				return Parsed{}, &Refusal{Text: RefusalWord}
			}
			return exitArg(v, dir, res)
		}
		return Parsed{Verb: v, Word: w}, nil

	case ArgText:
		if rest == "" {
			return Parsed{}, &Refusal{Text: RefusalNoText}
		}
		return Parsed{Verb: v, Text: rest}, nil

	case ArgItem:
		if rest == "" {
			return Parsed{}, &Refusal{Text: RefusalNoItem}
		}
		item, ref := resolveItem(rest, res)
		if ref != nil {
			return Parsed{}, ref
		}
		return Parsed{Verb: v, Item: item}, nil

	case ArgTarget:
		if rest == "" {
			return Parsed{}, &Refusal{Text: RefusalNoTarget}
		}
		target, ref := resolveTarget(rest, v, res)
		if ref != nil {
			return Parsed{}, ref
		}
		return Parsed{Verb: v, Target: target}, nil
	}
	return Parsed{}, &Refusal{Text: RefusalUnknown}
}

// aliasDirection reports whether first reached v through a direction
// alias (n/s/e/w on an exit verb), returning the full direction.
func aliasDirection(first string, v Verb) (string, bool) {
	if !targetsExit(v) {
		return "", false
	}
	if strings.EqualFold(first, v.Name) {
		return "", false // matched by name, not alias
	}
	return canonicalDirection(first)
}

// exitArg checks the canonical direction against the room's announced
// exits and returns the parse for an exit verb.
func exitArg(v Verb, dir string, res Resolver) (Parsed, *Refusal) {
	if res == nil {
		return Parsed{}, &Refusal{Text: RefusalNoExit}
	}
	if _, ok := res.Exits()[dir]; !ok {
		return Parsed{}, &Refusal{Text: RefusalNoExit}
	}
	return Parsed{Verb: v, Word: dir}, nil
}

// resolveItem matches arg (case-insensitive prefix) against display
// name or itemtype slug: carried first, then ground. A unique match
// wins; several matches in one pool refuse naming them; an empty pool
// of matches falls through to the next.
func resolveItem(arg string, res Resolver) (*ItemRef, *Refusal) {
	if res == nil {
		return nil, &Refusal{Text: RefusalNoItem}
	}
	low := strings.ToLower(arg)
	for _, pool := range [][]ItemRef{res.Carried(), res.Ground()} {
		var matches []ItemRef
		for _, it := range pool {
			if strings.HasPrefix(strings.ToLower(it.Name), low) ||
				strings.HasPrefix(strings.ToLower(it.Itemtype), low) {
				matches = append(matches, it)
			}
		}
		switch len(matches) {
		case 0:
			continue
		case 1:
			m := matches[0]
			return &m, nil
		default:
			return nil, ambiguous(matches, func(it ItemRef) string { return it.Name })
		}
	}
	return nil, &Refusal{Text: RefusalNoItem}
}

// resolveTarget matches arg against the characters in the room by
// display-name prefix, or resolves self/me where the verb allows it.
func resolveTarget(arg string, v Verb, res Resolver) (*TargetRef, *Refusal) {
	low := strings.ToLower(arg)
	if allowsSelf(v) && (low == "self" || low == "me") {
		return &TargetRef{Self: true}, nil
	}
	if res == nil {
		return nil, &Refusal{Text: RefusalNoTarget}
	}
	var matches []CharacterRef
	for _, c := range res.Characters() {
		if strings.HasPrefix(strings.ToLower(c.Name), low) {
			matches = append(matches, c)
		}
	}
	switch len(matches) {
	case 0:
		return nil, &Refusal{Text: RefusalNoTarget}
	case 1:
		return &TargetRef{Character: matches[0]}, nil
	default:
		return nil, ambiguous(matches, func(c CharacterRef) string { return c.Name })
	}
}

// ambiguous builds the §3.3 ambiguity refusal, naming the matches.
func ambiguous[T any](matches []T, name func(T) string) *Refusal {
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = name(m)
	}
	return &Refusal{Text: fmt.Sprintf(RefusalAmbiguousFmt, strings.Join(names, ", "))}
}
