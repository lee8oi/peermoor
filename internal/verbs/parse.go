package verbs

import (
	"fmt"
	"strings"
	"unicode"
)

// Refusal texts (§3.3). Refusals are returned values for the actor's
// session only — never events, never written to the log.
const (
	// RefusalUnknown: the first word matches no name, alias or unique
	// verb-name prefix (C4 §5.6 base line — no suggestion).
	RefusalUnknown = "You don't know how to do that. Try 'help'."
	// RefusalUnknownSuggestFmt: the C4 line with a closest match
	// (verb, alias or direction within edit distance 2) inserted.
	RefusalUnknownSuggestFmt = "You don't know how to do that. Did you mean '%s'? Try 'help'."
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
	// RefusalLookAtWhat: `look at` / `look at the` with nothing left
	// after the C3 at/the strip (§5.6 C7, pinned in the §3.11 C3
	// amendment).
	RefusalLookAtWhat = "Look at what?"
	// RefusalGetWhat: `get` with no argument (§5.6 C7 — supersedes
	// RefusalNoItem FOR THIS FORM ONLY; an argument that is present
	// but unmatched still answers RefusalNoItem).
	RefusalGetWhat = "Get what?"
	// RefusalSayWhat: `say` with no argument (§5.6 C7 — supersedes
	// RefusalNoText FOR THIS FORM ONLY; every other text verb keeps
	// RefusalNoText).
	RefusalSayWhat = "Say what?"
	// RefusalNoItem: no reachable item matches. (Wording provisional.)
	RefusalNoItem = "You see no such thing."
	// RefusalNoTarget: no character in the room matches. (Wording
	// provisional.)
	RefusalNoTarget = "No one here by that name."
	// RefusalAmbiguousFmt names the matches (§3.3).
	RefusalAmbiguousFmt = "Which one: %s?"
	// RefusalRollWhat: `roll` received a word that is not an NdM
	// shape in bounds (D1 §3.8; wording pinned there).
	RefusalRollWhat = "Roll what?"
	// RefusalNoOneByName: `ignore <name>` matched no character
	// (D2 §3.9; wording pinned there).
	RefusalNoOneByName = "No one by that name."
	// RefusalNotIgnoringAnyone: `unignore <name>` where the name is
	// not on the list (D2 §3.9; wording pinned there).
	RefusalNotIgnoringAnyone = "You are not ignoring anyone by that name."
	// RefusalAttrName: `attr` got a key that is not a §1.3 slug
	// (D3 §3.10; wording pinned there).
	RefusalAttrName = "That is not an attribute name."
	// RefusalAttrMissing: `attr <key>` read a key that is not set
	// (D3 §3.10; wording pinned there).
	RefusalAttrMissing = "You don't have that attribute."
	// RefusalAttrLong: an attribute value over 200 bytes (D3 §3.10;
	// wording pinned there).
	RefusalAttrLong = "That attribute is too long."
	// RefusalAttrMany: a NEW attribute key past the 32-key cap
	// (D3 §3.10; wording pinned there).
	RefusalAttrMany = "You have too many attributes."
	// RefusalSdescLong: an sdesc over 80 bytes (D12 §3.12; wording
	// pinned there).
	RefusalSdescLong = "That sdesc is too long."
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
	ID    string // character instance id
	Name  string // display name
	Sdesc string // D12 §3.12 short description, "" = none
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
// verb's ArgShape (all zero for ArgShape none), with two D6b §4.15.5
// pass-through exceptions: get's "… from …" form and look's "in …"
// form carry their raw text in Text for the handler to resolve.
// Posed is orthogonal: set only by the `;` shorthand on an emote
// (D1 §3.8).
type Parsed struct {
	Verb   Verb
	Word   string     // word shape: canonical direction, or the topic word — for look, the phrase after the C3 at/the strip
	Text   string     // text shape: the remainder verbatim
	Item   *ItemRef   // item shape: the resolved item
	Target *TargetRef // target shape: the resolved character or self
	Posed  bool       // semipose shorthand `;`: emote.performed posed (§3.8)
	// All is the D4c `all` qualifier on `sell`/`drop` and the §3.2
	// `get all` sweep (live-test 2026-12-30; grammar extension of
	// the existing verbs — 0 new verbs): true when the first word of
	// the item argument was `all` (case-insensitive) — the whole
	// pack supply of the resolved itemtype (sell/drop), or the whole
	// ground supply / floor sweep (get). Item holds one resolved
	// copy for itemtype identification (nil on bare `get all`, which
	// names no item); the handler collects the rest. Absent/false on
	// every other parse.
	All bool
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

	// Leading-character shorthands (D1 §3.8): after trim, before the
	// first-word lookup, `"` → say, `:` → emote, `;` → semipose (an
	// emote that carries posed). The remainder after the character is
	// the text, verbatim — no closing quote is required or stripped.
	// An empty remainder (a bare character, or whitespace only after
	// it) is the existing text refusal.
	switch line[0] {
	case '"', ':', ';':
		name := "emote"
		if line[0] == '"' {
			name = "say"
		}
		v, ok := r.Lookup(name)
		if !ok {
			return Parsed{}, &Refusal{Text: RefusalUnknown}
		}
		rest := strings.TrimLeft(line[1:], " \t\r\n")
		if rest == "" {
			// D1 §3.8: the shorthand keeps the generic text refusal —
			// C7's "Say what?" is the `say` word form only (§5.6).
			return Parsed{}, &Refusal{Text: RefusalNoText}
		}
		p := Parsed{Verb: v, Text: rest}
		if line[0] == ';' {
			p.Posed = true
		}
		return p, nil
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
		// C1 (T01): a bare direction word resolves to `go` before
		// the unknown-command path — `north`/`NORTH` are the same
		// act as `n`/`go north`. A direction the room does not
		// announce refuses "You can't go that way." (RefusalNoExit),
		// never the unknown message. Directions never reach C5 —
		// they canonicalize here (T01/104).
		if dir, isDir := canonicalDirection(first); isDir {
			if rest != "" {
				return Parsed{}, &Refusal{Text: RefusalExtraWord}
			}
			gv, gok := r.Lookup("go")
			if !gok {
				return Parsed{}, &Refusal{Text: RefusalUnknown}
			}
			return exitArg(gv, dir, res)
		}
		// C4 (§5.6): unknown first word — base refusal, plus
		// `Did you mean '<closest>'?` only when a verb, alias or
		// direction is within edit distance 2.
		// C6 (T09): `ask <npc> about <topic>` routes into `talk`'s
		// handler — not a third verb (two rows → 43). Only the shaped
		// form routes (SplitAskAbout: a whole-word "about" with a
		// non-empty phrase on both sides); anything else keeps `ask`
		// on the unknown-command path below.
		if strings.EqualFold(first, "ask") {
			if _, _, ok := SplitAskAbout(rest); ok {
				if tv, tok := r.Lookup("talk"); tok {
					return Parsed{Verb: tv, Text: rest}, nil
				}
			}
		}
		return Parsed{}, &Refusal{Text: r.UnknownRefusal(first)}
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
		// D6b §4.15.5: `look in <container>` passes the phrase
		// through for the handler (a word verb's normal path would
		// refuse the second word). Case-insensitive "in" with a
		// container name after it. Checked BEFORE the C3 at/the
		// strip so `look in the chest` keeps its D6b precedence
		// (T08).
		if v.Name == "look" {
			if w, more, ok := strings.Cut(rest, " "); ok &&
				strings.EqualFold(w, "in") && strings.TrimSpace(more) != "" {
				return Parsed{Verb: v, Text: rest}, nil
			}
			// C3 (T08): an optional leading "at" / "at the" is
			// stripped before matching; nothing left after the
			// strip refuses "Look at what?" (§5.6 C7).
			rest = stripLookAt(rest)
			if rest == "" {
				return Parsed{}, &Refusal{Text: RefusalLookAtWhat}
			}
		}
		fields := strings.Fields(rest)
		if len(fields) > 1 {
			// C3 supersedes the single-word arity pin: look's
			// argument is a phrase (`look a b`), so the whole
			// phrase rides Word for the handler's match. Every
			// other word verb keeps the one-word refusal.
			if v.Name == "look" {
				return Parsed{Verb: v, Word: strings.Join(fields, " ")}, nil
			}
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
			// D2 §3.9 / D3 §3.10 / D10a / D11a / D12 §3.12 / Q3a §9.3:
			// away, describe, attr, channel, mail, sdesc and buy take
			// an empty remainder — the handler decides what it means
			// (clear / show / list; bare `buy` lists broker stock).
			// The text-empty refusal stays for every other text verb
			// (emote, notice, whisper, page, put); `say` joins the
			// C7 forms below.
			switch v.Name {
			case "away", "describe", "attr", "channel", "mail", "sdesc", "buy":
				return Parsed{Verb: v}, nil
			case "say":
				// C7 (§5.6): empty `say` supersedes the generic
				// text refusal for this form only.
				return Parsed{}, &Refusal{Text: RefusalSayWhat}
			}
			return Parsed{}, &Refusal{Text: RefusalNoText}
		}
		return Parsed{Verb: v, Text: rest}, nil

	case ArgItem:
		if rest == "" {
			// C7 (§5.6): bare `get` supersedes the generic item
			// refusal for this form only; every other item verb
			// (drop, sell, use) keeps RefusalNoItem.
			if v.Name == "get" {
				return Parsed{}, &Refusal{Text: RefusalGetWhat}
			}
			return Parsed{}, &Refusal{Text: RefusalNoItem}
		}
		// D6b §4.15.5: `get <item> from <container>` (alias take)
		// passes through unparse-resolved — the handler resolves the
		// item inside the named container, not in the carried pool.
		if v.Name == "get" && strings.Contains(strings.ToLower(rest), " from ") {
			return Parsed{Verb: v, Text: rest}, nil
		}
		// §3.2 `get all` (live-test 2026-12-30): the D4c/D13 `all`
		// qualifier extends to get — parsed AFTER the from-container
		// check above, so the container form is untouched (a literal
		// `all` phrase inside it resolves as a phrase there). Bare
		// `get all` (exactly that first word, case-insensitive)
		// sweeps every ground record of the room; `get all <item>`
		// takes that itemtype's whole ground supply — the D13
		// same-itemtype collapse over the ground pool only (D4b:
		// get never consults the pack; empty ground / no match →
		// the no-target refusal). Grammar extension of an existing
		// verb — 0 new verbs, events stay 30.
		if v.Name == "get" {
			if strings.EqualFold(rest, "all") {
				if res == nil || len(res.Ground()) == 0 {
					return Parsed{}, &Refusal{Text: RefusalNoItem}
				}
				return Parsed{Verb: v, All: true}, nil
			}
			if head, more, ok := strings.Cut(rest, " "); ok && strings.EqualFold(head, "all") {
				more = strings.TrimSpace(more)
				if more == "" {
					return Parsed{}, &Refusal{Text: RefusalNoItem}
				}
				var ground []ItemRef
				if res != nil {
					ground = res.Ground()
				}
				item, ref := resolveItemAllFrom(more, ground)
				if ref != nil {
					return Parsed{}, ref
				}
				return Parsed{Verb: v, Item: item, All: true}, nil
			}
		}
		// D4c (owner gate 2): `sell all <item>` / `drop all <item>` —
		// the first word `all` (exact, case-insensitive) is the
		// whole-supply qualifier; the remainder resolves as the item.
		// Grammar extension of the existing verbs, not a new verb.
		// Same-itemtype matches collapse (the qualifier targets one
		// itemtype's whole supply); several distinct itemtypes refuse
		// as ambiguous.
		if v.Name == "sell" || v.Name == "drop" {
			if head, more, ok := strings.Cut(rest, " "); ok && strings.EqualFold(head, "all") {
				more = strings.TrimSpace(more)
				if more == "" {
					return Parsed{}, &Refusal{Text: RefusalNoItem}
				}
				item, ref := resolveItemAll(more, res)
				if ref != nil {
					return Parsed{}, ref
				}
				return Parsed{Verb: v, Item: item, All: true}, nil
			}
		}
		// D4b: `get` resolves an in-reach (ground) copy unconditionally
		// — a held copy never blocks resolution (§3.2). The carried
		// pool is not consulted for plain `get`; the from-form above
		// resolves inside the container instead.
		if v.Name == "get" {
			if res == nil {
				return Parsed{}, &Refusal{Text: RefusalNoItem}
			}
			item, ref := resolveItemFrom(rest, res.Ground())
			if ref != nil {
				return Parsed{}, ref
			}
			return Parsed{Verb: v, Item: item}, nil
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

// resolveItem matches arg under the C2 four-shape rule (ItemNameHit)
// against display name or itemtype slug: carried first, then ground.
// A unique match wins; several matches in one pool refuse naming them;
// an empty pool of matches falls through to the next.
func resolveItem(arg string, res Resolver) (*ItemRef, *Refusal) {
	if res == nil {
		return nil, &Refusal{Text: RefusalNoItem}
	}
	return resolveItemFrom(arg, res.Carried(), res.Ground())
}

// resolveItemFrom matches arg against the given pools in order (the
// §3.3 shape with the pool list supplied by the caller — `get` passes
// ground only, D4b), each item hit tested by the C2 four-shape rule
// (ItemNameHit). A unique match wins; several matches in one pool
// collapse by itemtype (§3.3 same-itemtype rule, live-test
// 2026-12-30: one itemtype → the first in pool order; distinct
// itemtypes refuse naming one representative each); an empty pool of
// matches falls through to the next; no pool matches → RefusalNoItem.
func resolveItemFrom(arg string, pools ...[]ItemRef) (*ItemRef, *Refusal) {
	low := strings.ToLower(arg)
	for _, pool := range pools {
		var matches []ItemRef
		for _, it := range pool {
			if ItemNameHit(low, it.Name, it.Itemtype) {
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
			// §3.3 same-itemtype collapse: several matches sharing
			// ONE itemtype are one answer for a one-item command —
			// first in pool order (a second identical command takes
			// the next copy). Distinct itemtypes still refuse, one
			// representative per itemtype (the refusal text is
			// unchanged for real cross-itemtype ties).
			reps := itemtypeReps(matches)
			if len(reps) == 1 {
				first := matches[0]
				return &first, nil
			}
			return nil, ambiguous(reps, func(it ItemRef) string { return it.Name })
		}
	}
	return nil, &Refusal{Text: RefusalNoItem}
}

// itemtypeReps returns one representative per itemtype in
// first-occurrence order — the §3.3 same-itemtype collapse core,
// shared by the single-item resolver (resolveItemFrom) and the D4c/
// D13 `all` qualifier (resolveItemAllFrom): N copies of one itemtype
// are one answer, not an ambiguity.
func itemtypeReps(matches []ItemRef) []ItemRef {
	seen := map[string]bool{}
	reps := make([]ItemRef, 0, len(matches))
	for _, m := range matches {
		if seen[m.Itemtype] {
			continue
		}
		seen[m.Itemtype] = true
		reps = append(reps, m)
	}
	return reps
}

// resolveItemAll matches arg for the D4c `all` qualifier (sell/drop):
// carried first, then ground — the whole-supply command targets one
// itemtype, so N copies of it are one answer, not an ambiguity.
// Several distinct itemtypes refuse naming them; no match anywhere →
// RefusalNoItem.
func resolveItemAll(arg string, res Resolver) (*ItemRef, *Refusal) {
	if res == nil {
		return nil, &Refusal{Text: RefusalNoItem}
	}
	return resolveItemAllFrom(arg, res.Carried(), res.Ground())
}

// resolveItemAllFrom is resolveItemAll's pool-list form (the §3.3
// shape, caller-supplied pools; each item hit tested by the C2
// four-shape rule, ItemNameHit): the D13 same-itemtype collapse over
// the matches — one representative per itemtype in first-occurrence
// order. `get all <item>` (§3.2) passes the ground pool only (D4b:
// get never consults the pack); no match in the pools → RefusalNoItem.
func resolveItemAllFrom(arg string, pools ...[]ItemRef) (*ItemRef, *Refusal) {
	low := strings.ToLower(arg)
	var matches []ItemRef
	for _, pool := range pools {
		for _, it := range pool {
			if ItemNameHit(low, it.Name, it.Itemtype) {
				matches = append(matches, it)
			}
		}
	}
	reps := itemtypeReps(matches)
	switch len(reps) {
	case 0:
		return nil, &Refusal{Text: RefusalNoItem}
	case 1:
		m := reps[0]
		return &m, nil
	default:
		return nil, ambiguous(reps, func(it ItemRef) string { return it.Name })
	}
}

// SplitAskAbout cuts the C6 `ask <npc> about <topic>` shape (T09): the
// first whole-word "about" (case-insensitive, space-delimited on both
// sides) with a non-empty phrase before and after it (trimmed).
// ok=false when the shape is absent — Parse then keeps `ask` on the
// unknown-command path, and handleTalk treats its whole text as the
// target phrase. One rule on both sides of the wire: the parser
// validates with it, the engine handler re-cuts with it.
func SplitAskAbout(text string) (npc, topic string, ok bool) {
	low := strings.ToLower(text)
	i := strings.Index(low, " about ")
	if i < 0 {
		return "", "", false
	}
	npc = strings.TrimSpace(text[:i])
	topic = strings.TrimSpace(text[i+len(" about "):])
	if npc == "" || topic == "" {
		return "", "", false
	}
	return npc, topic, true
}

// resolveTarget matches arg against the characters in the room, or
// resolves self/me where the verb allows it (§3.3). Two-pass (D12
// §3.12): pass 1 is the C10 three-way character match (charNameHit —
// full name / name-minus-article / any word, commas ignored; T09
// grows the §3.3 article-strip rule here) — and any name hit wins,
// sdesc is never consulted; only on zero name hits does pass 2 match
// by CI word-prefix on sdesc. Ambiguity in either pass lists each
// match's listed form (sdesc when set, else display name).
func resolveTarget(arg string, v Verb, res Resolver) (*TargetRef, *Refusal) {
	low := strings.ToLower(arg)
	if allowsSelf(v) && (low == "self" || low == "me") {
		return &TargetRef{Self: true}, nil
	}
	if res == nil {
		return nil, &Refusal{Text: RefusalNoTarget}
	}
	chars := res.Characters()
	var matches []CharacterRef
	for _, c := range chars {
		if charNameHit(arg, c.Name) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		// Pass 2 (D12 §3.3): CI word-prefix on sdesc; characters
		// without an sdesc never match.
		for _, c := range chars {
			if sdescWordPrefix(c.Sdesc, low) {
				matches = append(matches, c)
			}
		}
	}
	switch len(matches) {
	case 0:
		return nil, &Refusal{Text: RefusalNoTarget}
	case 1:
		return &TargetRef{Character: matches[0]}, nil
	default:
		return nil, ambiguous(matches, listedForm)
	}
}

// stripLookAt removes a leading "at" / "at the" word sequence from a
// look argument (C3 §3.11, T08): case-insensitive, word-boundary
// ("atom" keeps its "at"), and "at the" with nothing after it strips
// to empty so the caller can refuse "Look at what?". Anything else
// passes through verbatim — `look a b` keeps the whole phrase.
func stripLookAt(rest string) string {
	low := strings.ToLower(rest)
	if low == "at" {
		return ""
	}
	if !strings.HasPrefix(low, "at ") {
		return rest
	}
	after := strings.TrimLeft(rest[len("at "):], " \t")
	lowAfter := strings.ToLower(after)
	if lowAfter == "the" {
		return ""
	}
	if strings.HasPrefix(lowAfter, "the ") {
		return strings.TrimLeft(after[len("the "):], " \t")
	}
	return after
}

// stripArticle is the verbs-package twin of the engine's helper
// (handlers.go): the string minus a leading "a ", "an " or "the "
// (case-insensitive, §3.3 article-strip). The strip NEVER empties —
// len(name) > len(art) — so a bare "a" stays "a" and the normalized
// branch cannot invent an empty-prefix match: `attack a` keeps
// exactly today's every-`a…` ambiguity.
func stripArticle(name string) string {
	low := strings.ToLower(name)
	for _, art := range []string{"a ", "an ", "the "} {
		if strings.HasPrefix(low, art) && len(name) > len(art) {
			return name[len(art):]
		}
	}
	return name
}

// namePrefixHit is the §3.3 article-strip name match (pass 1): the
// raw CI prefix (today's rule, kept verbatim) OR the
// article-normalized prefix — stripArticle applied to BOTH the arg
// and the candidate display name, then CI prefix. low is the
// already-lowercased arg. The rule only ever widens; the ambiguity
// list and every rendered name keep their listed (article-carrying)
// forms.
func namePrefixHit(low, name string) bool {
	if strings.HasPrefix(strings.ToLower(name), low) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(stripArticle(name)),
		strings.ToLower(stripArticle(low)))
}

// charNameHit is the verbs-package twin of the engine's C10 three-way
// character name match (T08, extended to every character name-prefix
// site by T09): arg (lowercased, commas removed — "commas ignored")
// hits when it is a case-insensitive prefix of (a) the full display
// name, (b) the name without a leading a/an/the, or (c) any
// whitespace-separated word of the name — with the name comma-stripped
// on the same rule (both sides comma-ignored: `Dex, the creator`
// matches as `Dex the creator`, so the identical full-name arg the
// chips send resolves). Shapes (a)+(b) are exactly the §3.3
// article-strip namePrefixHit; (c) tries the raw and article-stripped
// arg alongside — ItemNameHit's word branch with the slug branch
// dropped (C10: characters have no slug). Only ever widens; the
// ambiguity list keeps the listed (article-carrying) forms. An arg
// that is empty after the comma strip matches nothing (never
// everything). Twin of the engine helper (handlers.go) — the packages
// cannot share it (engine imports verbs).
func charNameHit(arg, name string) bool {
	low := strings.ToLower(strings.ReplaceAll(arg, ",", ""))
	if low == "" {
		return false
	}
	// Name side comma-stripped on the same rule (T146): the full
	// display name resolves from the identical full-name arg.
	nname := strings.ReplaceAll(name, ",", "")
	if namePrefixHit(low, nname) {
		return true
	}
	nlow := strings.ToLower(stripArticle(low))
	for _, w := range strings.Fields(nname) {
		lw := strings.ToLower(w)
		if strings.HasPrefix(lw, low) || strings.HasPrefix(lw, nlow) {
			return true
		}
	}
	return false
}

// ItemNameHit is the C2 four-shape item match (owner-notes T02,
// locked decision C2): low (already lowercased) hits when it is a
// case-insensitive prefix of (a) the full display name, (b) the name
// without a leading a/an/the, (c) any whitespace-separated word of
// the name, or (d) the itemtype slug. Shapes (a)+(b) are exactly the
// §3.3 article-strip two-branch namePrefixHit; (c) and (d) extend it
// and, like it, try the article-stripped arg (nlow) alongside the raw
// one — an article on the ARG side is optional too (`get a tag` ≡
// `get tag`). One rule for every item match: the parser-side pools
// (resolveItemFrom/resolveItemAllFrom) and the handler-side pools
// (handleBuy, handleInspect stock, reachPool — put/get-from/look-in
// and inspect's instance pools) all call this single function. Only
// ever widens; refusal lists and rendered names keep their listed
// (article-carrying) forms.
func ItemNameHit(low, name, slug string) bool {
	if namePrefixHit(low, name) {
		return true
	}
	nlow := strings.ToLower(stripArticle(low))
	for _, w := range strings.Fields(name) {
		lw := strings.ToLower(w)
		if strings.HasPrefix(lw, low) || strings.HasPrefix(lw, nlow) {
			return true
		}
	}
	ls := strings.ToLower(slug)
	return strings.HasPrefix(ls, low) || strings.HasPrefix(ls, nlow)
}

// sdescWordPrefix reports whether low is a case-insensitive prefix of
// any whitespace-separated word of sdesc (D12 §3.3 pass 2). An empty
// sdesc never matches.
func sdescWordPrefix(sdesc, low string) bool {
	if sdesc == "" {
		return false
	}
	for _, w := range strings.Fields(sdesc) {
		if strings.HasPrefix(strings.ToLower(w), low) {
			return true
		}
	}
	return false
}

// listedForm is a room character's D12 §5.5 listed form: the sdesc
// when set, else the display name.
func listedForm(c CharacterRef) string {
	if c.Sdesc != "" {
		return c.Sdesc
	}
	return c.Name
}

// ambiguous builds the §3.3 ambiguity refusal, naming the matches.
func ambiguous[T any](matches []T, name func(T) string) *Refusal {
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = name(m)
	}
	return &Refusal{Text: fmt.Sprintf(RefusalAmbiguousFmt, strings.Join(names, ", "))}
}
