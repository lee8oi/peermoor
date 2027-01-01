package verbs

import (
	"fmt"
	"strings"
)

// sliceTable is the fixed slice verb table (§3.2), in doc order.
// Aliases are part of the contract. The table is pure data: handlers
// are wired engine-side (§4.6).
var sliceTable = []Verb{
	{Name: "look", Aliases: []string{"l", "examine"}, ArgShape: ArgWord, Guild: GuildMovement, Summary: "look around the room, or at a keyword or exit"},
	{Name: "go", Aliases: []string{"n", "s", "e", "w"}, ArgShape: ArgWord, Targets: []TargetKind{TargetExit}, Guild: GuildMovement, Summary: "walk through an exit"},
	{Name: "say", ArgShape: ArgText, Guild: GuildTalk, Summary: "speak to the room"},
	{Name: "emote", ArgShape: ArgText, Guild: GuildTalk, Summary: "perform an action"},
	{Name: "notice", ArgShape: ArgText, Guild: GuildTalk, Summary: "post a notice on the looking glass"},
	{Name: "whisper", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildTalk, Summary: "whisper to a character in the room"},
	{Name: "page", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildSocial, Summary: "page a character anywhere"},
	{Name: "block", ArgShape: ArgNone, Guild: GuildSocial, Summary: "stop taking pages"},
	{Name: "unblock", ArgShape: ArgNone, Guild: GuildSocial, Summary: "start taking pages again"},
	{Name: "channel", ArgShape: ArgText, Guild: GuildSocial, Summary: "join, leave, or list channels"},
	{Name: "mail", ArgShape: ArgText, Guild: GuildSocial, Summary: "list, read, or send player mail"},
	{Name: "sdesc", ArgShape: ArgText, Guild: GuildSelf, Summary: "set or show your short description"},
	{Name: "inventory", Aliases: []string{"i", "inv"}, ArgShape: ArgNone, Guild: GuildItems, Summary: "list what you carry"},
	{Name: "get", Aliases: []string{"take"}, ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "pick up an item"},
	{Name: "drop", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "put an item on the ground"},
	{Name: "clear", HiddenAliases: []string{"attack", "kill", "a", "k"}, ArgShape: ArgTarget, Targets: []TargetKind{TargetCharacter}, Guild: GuildCombat, Summary: "clear a pest in the room"},
	{Name: "flee", ArgShape: ArgNone, Guild: GuildCombat, Summary: "leave a fight"},
	{Name: "status", Aliases: []string{"hp"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "show your condition"},
	{Name: "help", Aliases: []string{"?"}, ArgShape: ArgWord, Guild: GuildSelf, Summary: "list verbs, or one verb's usage"},
	{Name: "sell", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildTrade, Summary: "sell an item to the broker"},
	{Name: "list", ArgShape: ArgNone, Guild: GuildTrade, Summary: "see what the broker buys and sells"},
	{Name: "buy", ArgShape: ArgText, Guild: GuildTrade, Summary: "buy an item from the broker"},
	{Name: "who", ArgShape: ArgNone, Guild: GuildSocial, Summary: "list attached characters"},
	{Name: "quit", ArgShape: ArgNone, Guild: GuildSelf, Summary: "end the session"},
	{Name: "roll", ArgShape: ArgWord, Guild: GuildSelf, Summary: "roll dice"},
	{Name: "away", ArgShape: ArgText, Guild: GuildSocial, Summary: "set or clear your away message"},
	{Name: "ignore", ArgShape: ArgWord, Guild: GuildSocial, Summary: "ignore a character's speech"},
	{Name: "unignore", ArgShape: ArgWord, Guild: GuildSocial, Summary: "stop ignoring a character"},
	{Name: "describe", ArgShape: ArgText, Guild: GuildSelf, Summary: "set or show your description"},
	{Name: "attr", ArgShape: ArgText, Guild: GuildSelf, Summary: "set, show or list your attributes"},
	{Name: "profile", ArgShape: ArgWord, Guild: GuildSelf, Summary: "show a character's profile sheet"},
	{Name: "time", ArgShape: ArgNone, Guild: GuildSelf, Summary: "show the world clock"},
	{Name: "use", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "consume a consumable in your pack"},
	{Name: "put", ArgShape: ArgText, Guild: GuildItems, Summary: "put <item> in <container>"},
	{Name: "open", ArgShape: ArgWord, Guild: GuildMovement, Summary: "open a door in the room"},
	{Name: "close", ArgShape: ArgWord, Guild: GuildMovement, Summary: "close a door in the room"},
	{Name: "lock", ArgShape: ArgWord, Guild: GuildMovement, Summary: "lock a keyed door"},
	{Name: "unlock", ArgShape: ArgWord, Guild: GuildMovement, Summary: "unlock a keyed door with its key"},
	{Name: "pick", ArgShape: ArgWord, Guild: GuildMovement, Summary: "pick a lock — always refused", Hidden: true},
	{Name: "abandon", ArgShape: ArgText, Guild: GuildSelf, Summary: "abandon an accepted commission"},
	{Name: "inspect", ArgShape: ArgText, Guild: GuildItems, Summary: "examine an item — description and value"},
	{Name: "talk", ArgShape: ArgText, Targets: []TargetKind{TargetCharacter}, Guild: GuildTalk, Summary: "talk to a character, or ask about a topic"},
	{Name: "quests", Aliases: []string{"commissions"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "list accepted commissions and each one's next step"},
}

// Registry is a validated verb table with its lookup index. Names,
// aliases and hidden aliases share one namespace: every key is
// unique, case-insensitively.
type Registry struct {
	verbs []Verb
	index map[string]int // lower-cased name, alias or hidden alias -> index into verbs
}

// New validates vs (unique names, aliases and hidden aliases — a
// duplicate is an error, never a last-wins map; non-empty name,
// Summary and Guild) and returns an indexed registry.
func New(vs []Verb) (*Registry, error) {
	idx := make(map[string]int, 2*len(vs))
	for i, v := range vs {
		if v.Name == "" {
			return nil, fmt.Errorf("verbs: entry %d has no name", i)
		}
		if v.Summary == "" {
			return nil, fmt.Errorf("verbs: verb %q has no summary", v.Name)
		}
		if v.Guild == "" {
			return nil, fmt.Errorf("verbs: verb %q has no guild", v.Name)
		}
		keys := make([]string, 0, 1+len(v.Aliases)+len(v.HiddenAliases))
		keys = append(keys, v.Name)
		keys = append(keys, v.Aliases...)
		keys = append(keys, v.HiddenAliases...)
		for _, k := range keys {
			lk := strings.ToLower(k)
			if _, dup := idx[lk]; dup {
				return nil, fmt.Errorf("verbs: duplicate name or alias %q (verb %q)", k, v.Name)
			}
			idx[lk] = i
		}
	}
	cp := make([]Verb, len(vs))
	for i, v := range vs {
		cp[i] = detach(v)
	}
	return &Registry{verbs: cp, index: idx}, nil
}

// mustNew builds a registry or panics — startup-error semantics for
// the shipped table.
func mustNew(vs []Verb) *Registry {
	r, err := New(vs)
	if err != nil {
		panic(err)
	}
	return r
}

// Default is the shipped slice registry (§3.2). A duplicate in the
// shipped table is a startup error, not a last-wins map.
var Default = mustNew(sliceTable)

// Lookup resolves word against names, aliases then hidden aliases,
// case-insensitively (exact match wins), then a unique verb-name
// prefix (C5 §3.2: a prefix matching two or more verb names is not
// guessed and fails). Aliases are never prefix-matched — only names.
// The returned verb carries copies of its slice fields, so callers
// cannot corrupt the registry.
func (r *Registry) Lookup(word string) (Verb, bool) {
	lk := strings.ToLower(word)
	if i, ok := r.index[lk]; ok {
		return detach(r.verbs[i]), true
	}
	if lk == "" {
		return Verb{}, false
	}
	hit := -1
	for i, v := range r.verbs {
		if !strings.HasPrefix(strings.ToLower(v.Name), lk) {
			continue
		}
		if hit >= 0 {
			return Verb{}, false // ambiguous prefix — not guessed
		}
		hit = i
	}
	if hit < 0 {
		return Verb{}, false
	}
	return detach(r.verbs[hit]), true
}

// Verbs returns a copy of the table in table order, with slice fields
// detached from the registry.
func (r *Registry) Verbs() []Verb {
	out := make([]Verb, len(r.verbs))
	for i, v := range r.verbs {
		out[i] = detach(v)
	}
	return out
}

// suggestionDirections are the full direction words C4 considers as
// suggestion candidates (the short n/s/e/w forms ride the table as
// `go` aliases). Fixed order for deterministic tie-breaks.
var suggestionDirections = []string{"north", "south", "east", "west"}

// maxSuggestDist is the C4 edit-distance threshold (§5.6): only a
// verb name, visible alias or direction within this distance is
// offered. Hidden aliases are never candidates — a renamed verb's
// old spellings stay typeable but never surface in `Did you mean`.
const maxSuggestDist = 2

// Suggest returns the closest known word — a verb name, visible alias
// or direction — within edit distance 2 of word (case-insensitive),
// for the C4 `Did you mean` line. Distance is Damerau-Levenshtein (OSA:
// insert/delete/substitute + adjacent transposition), chosen over
// plain Levenshtein so transpose typos like `norht` score 1 rather
// than 2 (both still clear the ≤2 threshold for the pinned cases).
// Candidates are scanned in table order (each verb's name then its
// VISIBLE aliases — HiddenAliases are excluded), then the full
// directions; a strict improvement replaces the best hit, so
// equal-distance ties keep the earliest candidate.
// ok=false when nothing is within the threshold (`xyzzy`).
func (r *Registry) Suggest(word string) (string, bool) {
	low := strings.ToLower(word)
	best := ""
	bestDist := maxSuggestDist + 1
	consider := func(cand string) {
		d := osaDistance(low, strings.ToLower(cand))
		if d < bestDist {
			bestDist = d
			best = cand
		}
	}
	for _, v := range r.verbs {
		consider(v.Name)
		for _, a := range v.Aliases {
			consider(a)
		}
	}
	for _, d := range suggestionDirections {
		consider(d)
	}
	if bestDist <= maxSuggestDist {
		return best, true
	}
	return "", false
}

// UnknownRefusal builds the C4 unknown-command refusal for word: the
// base line, or the base line with `Did you mean '<closest>'?`
// inserted when Suggest finds a hit (§5.6 pinned strings). Shared by
// the parse unknown path and `help <unknown>`.
func (r *Registry) UnknownRefusal(word string) string {
	if s, ok := r.Suggest(word); ok {
		return fmt.Sprintf(RefusalUnknownSuggestFmt, s)
	}
	return RefusalUnknown
}

// osaDistance is the optimal-string-alignment (restricted
// Damerau-Levenshtein) edit distance: insert, delete, substitute, or
// swap of two adjacent characters. Input lengths are tiny (command
// words), so the full matrix is fine.
func osaDistance(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	// 1-based rows/cols so prev-prev is safe at the boundary.
	prev2 := make([]int, lb+1)
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, min(cur[j-1]+1, prev[j-1]+cost))
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		copy(prev2, prev)
		copy(prev, cur)
	}
	return prev[lb]
}

func detach(v Verb) Verb {
	if len(v.Aliases) > 0 {
		v.Aliases = append([]string(nil), v.Aliases...)
	}
	if len(v.HiddenAliases) > 0 {
		v.HiddenAliases = append([]string(nil), v.HiddenAliases...)
	}
	if len(v.Targets) > 0 {
		v.Targets = append([]TargetKind(nil), v.Targets...)
	}
	return v
}
