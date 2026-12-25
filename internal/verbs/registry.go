package verbs

import (
	"fmt"
	"strings"
)

// sliceTable is the fixed slice verb table (§3.2), in doc order.
// Aliases are part of the contract. The table is pure data: handlers
// are wired engine-side (§4.6).
var sliceTable = []Verb{
	{Name: "look", Aliases: []string{"l"}, ArgShape: ArgNone, Guild: GuildMovement, Summary: "look around the room"},
	{Name: "go", Aliases: []string{"n", "s", "e", "w"}, ArgShape: ArgWord, Targets: []TargetKind{TargetExit}, Guild: GuildMovement, Summary: "walk through an exit"},
	{Name: "say", ArgShape: ArgText, Guild: GuildTalk, Summary: "speak to the room"},
	{Name: "emote", ArgShape: ArgText, Guild: GuildTalk, Summary: "perform an action"},
	{Name: "notice", ArgShape: ArgText, Guild: GuildTalk, Summary: "post a notice on the looking glass"},
	{Name: "inventory", Aliases: []string{"i"}, ArgShape: ArgNone, Guild: GuildItems, Summary: "list what you carry"},
	{Name: "get", Aliases: []string{"take"}, ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "pick up an item"},
	{Name: "drop", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildItems, Summary: "put an item on the ground"},
	{Name: "attack", Aliases: []string{"kill"}, ArgShape: ArgTarget, Targets: []TargetKind{TargetCharacter}, Guild: GuildCombat, Summary: "fight a character in the room"},
	{Name: "flee", ArgShape: ArgNone, Guild: GuildCombat, Summary: "leave a fight"},
	{Name: "status", Aliases: []string{"hp"}, ArgShape: ArgNone, Guild: GuildSelf, Summary: "show your condition"},
	{Name: "help", Aliases: []string{"?"}, ArgShape: ArgWord, Guild: GuildSelf, Summary: "list verbs, or one verb's usage"},
	{Name: "sell", ArgShape: ArgItem, Targets: []TargetKind{TargetItem}, Guild: GuildTrade, Summary: "sell an item to the broker"},
	{Name: "list", ArgShape: ArgNone, Guild: GuildTrade, Summary: "see what the broker buys"},
	{Name: "who", ArgShape: ArgNone, Guild: GuildSocial, Summary: "list attached characters"},
	{Name: "quit", ArgShape: ArgNone, Guild: GuildSelf, Summary: "end the session"},
}

// Registry is a validated verb table with its lookup index. Names and
// aliases share one namespace: every key is unique, case-insensitively.
type Registry struct {
	verbs []Verb
	index map[string]int // lower-cased name or alias -> index into verbs
}

// New validates vs (unique names and aliases — a duplicate is an
// error, never a last-wins map; non-empty name, Summary and Guild) and
// returns an indexed registry.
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
		keys := make([]string, 0, 1+len(v.Aliases))
		keys = append(keys, v.Name)
		keys = append(keys, v.Aliases...)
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

// Lookup resolves word against names then aliases, case-insensitively.
// The returned verb carries copies of its slice fields, so callers
// cannot corrupt the registry.
func (r *Registry) Lookup(word string) (Verb, bool) {
	i, ok := r.index[strings.ToLower(word)]
	if !ok {
		return Verb{}, false
	}
	return detach(r.verbs[i]), true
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

func detach(v Verb) Verb {
	if len(v.Aliases) > 0 {
		v.Aliases = append([]string(nil), v.Aliases...)
	}
	if len(v.Targets) > 0 {
		v.Targets = append([]TargetKind(nil), v.Targets...)
	}
	return v
}
