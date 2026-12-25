package verbs

import (
	"sort"
	"strings"
)

// GuildOrder is the fixed display order of guilds in help listings
// (§3.2). Deterministic: guilds follow this order, then any guild not
// listed here alphabetically; verbs within a guild sort by name.
var GuildOrder = []string{
	GuildMovement,
	GuildTalk,
	GuildItems,
	GuildCombat,
	GuildSelf,
	GuildTrade,
	GuildSocial,
}

// Help renders help from the registry (§3.2). An empty topic lists
// every verb grouped by Guild. A non-empty topic is a verb name or
// alias (case-insensitive) and yields that verb's Summary and usage
// line; an unknown topic returns ok=false so the caller can refuse.
func (r *Registry) Help(topic string) (string, bool) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return r.listVerbs(), true
	}
	v, ok := r.Lookup(topic)
	if !ok {
		return "", false
	}
	return v.Summary + "\n" + "usage: " + usageLine(v), true
}

// usageLine builds the one-line usage for a verb from its ArgShape
// and Targets.
func usageLine(v Verb) string {
	switch v.ArgShape {
	case ArgNone:
		return v.Name
	case ArgWord:
		if targetsExit(v) {
			return v.Name + " <direction>"
		}
		return v.Name + " <word>"
	case ArgText:
		return v.Name + " <text>"
	case ArgItem:
		return v.Name + " <item>"
	case ArgTarget:
		return v.Name + " <target>"
	}
	return v.Name
}

// listVerbs renders the grouped listing: guild headers in GuildOrder
// (unknown guilds after, alphabetically), verbs by name inside each
// guild, aliases in parentheses.
func (r *Registry) listVerbs() string {
	groups := map[string][]Verb{}
	for _, v := range r.Verbs() {
		groups[v.Guild] = append(groups[v.Guild], v)
	}

	order := make([]string, 0, len(GuildOrder)+len(groups))
	seen := map[string]bool{}
	for _, g := range GuildOrder {
		if _, ok := groups[g]; ok {
			order = append(order, g)
			seen[g] = true
		}
	}
	var extra []string
	for g := range groups {
		if !seen[g] {
			extra = append(extra, g)
		}
	}
	sort.Strings(extra)
	order = append(order, extra...)

	var b strings.Builder
	for gi, g := range order {
		vs := groups[g]
		sort.Slice(vs, func(i, j int) bool { return vs[i].Name < vs[j].Name })
		if gi > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(g)
		b.WriteString(":\n")
		for i, v := range vs {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("  ")
			b.WriteString(v.Name)
			if len(v.Aliases) > 0 {
				b.WriteString(" (")
				b.WriteString(strings.Join(v.Aliases, ", "))
				b.WriteString(")")
			}
			b.WriteString(" - ")
			b.WriteString(v.Summary)
		}
	}
	return b.String()
}
