// Package engine is the world engine: the snapshot-authoritative
// state model of design master-design.md §4 — an immutable world
// snapshot published behind an atomic.Pointer after each commit
// (§4.1, §4.5), with readers (render, transport, StateSource) reading
// the published snapshot only. This file holds the Snapshot, the
// publish handoff and RenderView — the renderer's bridge from a
// published snapshot to §5.4's read view.
package engine

import (
	"sort"
	"sync/atomic"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/render"
	"github.com/lee8oi/peermoor/internal/store"
)

// Snapshot is an immutable view of the world at one commit point
// (§4.1). BuildSnapshot copies every slice and map out of the live
// store.State and content.World — nothing in a published Snapshot
// aliases live state, so readers never see a half-applied mutation.
// Record shapes are the store's own (§4.2): this is a read view, not
// a second definition.
type Snapshot struct {
	Tick       uint64
	NextSeq    uint64
	Characters map[string]store.Character
	Items      []store.Item
	Notices    []store.Notice
	// Rooms copies the content rooms (name, description, flags,
	// exits) so exit slices never alias the content world either.
	Rooms map[string]content.Room
	// Itemtypes copies the content item templates so item display
	// names resolve from the snapshot alone (render view, §5.4).
	Itemtypes []content.Itemtype
	// Channels copies the content channels so channel display names
	// resolve from the snapshot alone (D10b channel.spoken lines).
	Channels []content.Channel
	// Bindings is the account → character binding table (§4.12.1),
	// copied from the live state under its account lock: canonical
	// account name → charID; "" = the account has no character yet.
	Bindings map[string]string
	// DialogueChartypes maps chartype ID → true for every content
	// chartype carrying a non-empty Dialogue list (T10b): the
	// snapshot's own record of which NPC kinds can be talked to, so
	// the transport can gate `talk <name>` chips without reading the
	// live content world.
	DialogueChartypes map[string]bool
	// ChartypeKinds maps chartype ID → C9 kind (T19): "hostile" when
	// the chart carries damage > 0 or is aggressive — the exact C9
	// rule — "npc" for every other chart. Built fresh from the
	// content copy like DialogueChartetypes; CharKind reads it,
	// superseding the T10 MaxHP>0 chip proxy in the transport.
	ChartypeKinds map[string]string
}

// BuildSnapshot copies st and world into a new immutable Snapshot.
// nil st yields an empty world at tick 0; nil world yields no rooms.
// The engine calls this on the tick goroutine at commit (§4.5).
func BuildSnapshot(st *store.State, world *content.World) *Snapshot {
	s := &Snapshot{
		Characters:        map[string]store.Character{},
		Items:             []store.Item{},
		Notices:           []store.Notice{},
		Rooms:             map[string]content.Room{},
		Itemtypes:         []content.Itemtype{},
		Channels:          []content.Channel{},
		Bindings:          map[string]string{},
		DialogueChartypes: map[string]bool{},
		ChartypeKinds:     map[string]string{},
	}
	if st != nil {
		s.Tick = st.Tick
		s.NextSeq = st.NextSeq
		for id, c := range st.Characters {
			if c != nil {
				s.Characters[id] = *c // flat struct: value copy
			}
		}
		s.Items = append(s.Items, st.Items...)
		s.Notices = append(s.Notices, st.Notices...)
		// The binding table is session-facing: copy it under the
		// state's account lock (§4.12.1), never by reading
		// st.Accounts directly — sessions create accounts concurrently.
		s.Bindings = st.Bindings()
	}
	if world != nil {
		for _, r := range world.Rooms {
			rc := r
			rc.Exits = append([]content.Exit(nil), r.Exits...)
			s.Rooms[r.ID] = rc
		}
		s.Itemtypes = append(s.Itemtypes, world.Itemtypes...)
		s.Channels = append(s.Channels, world.Channels...)
		// Dialogue presence (T10b) and the C9 kind (T19): fresh maps
		// built from the content copy — never aliasing world.Chartypes.
		for _, ct := range world.Chartypes {
			if len(ct.Dialogue) > 0 {
				s.DialogueChartypes[ct.ID] = true
			}
			kind := render.KindNPC
			if ct.Damage > 0 || ct.Aggressive {
				kind = render.KindHostile
			}
			s.ChartypeKinds[ct.ID] = kind
		}
	}
	return s
}

// CharKind classifies a character record by C9 (T19): a player (empty
// chartype, §4.2), a hostile (chart damage > 0 or aggressive — the
// exact C9 rule), or a peaceful npc. An unknown id or chartype
// reports npc, the chip payload's standing fallback. This SUPERSEDES
// the T10 MaxHP>0 proxy: a hp>0 chart with no damage that is not
// aggressive now reads npc, as C9 words it; every shipped chart
// classifies identically under both rules.
func (s *Snapshot) CharKind(id string) string {
	if s == nil {
		return render.KindNPC
	}
	c, ok := s.Characters[id]
	if !ok {
		return render.KindNPC
	}
	if c.Chartype == "" {
		return render.KindPlayer
	}
	if k, ok := s.ChartypeKinds[c.Chartype]; ok {
		return k
	}
	return render.KindNPC
}

// Publisher hands the latest committed Snapshot to concurrent readers
// (§4.5: atomic.Pointer; readers read the published snapshot only).
// The zero Publisher publishes nothing yet — Published returns nil.
type Publisher struct {
	ptr atomic.Pointer[Snapshot]
}

// Publish makes s the snapshot every reader sees from now on. s must
// already be immutable (built by BuildSnapshot).
func (p *Publisher) Publish(s *Snapshot) {
	p.ptr.Store(s)
}

// Published returns the current snapshot, or nil before the first
// publish.
func (p *Publisher) Published() *Snapshot {
	return p.ptr.Load()
}

// RenderView adapts a Snapshot to the renderer's read-only view
// (§5.4) — the transport's bridge from the published snapshot to
// render.RoomBlock, render.Lines and the affordance computation. A
// nil snap behaves like an empty world (no rooms). Announced exits
// only; ground in state order; characters in the room excluding the
// dead — player records only while their session is online (T13: a
// logged-out player leaves "Also here" and the browser chips), NPC
// records (Chartype set) always — sorted by display name (state
// carries no arrival order).
func RenderView(snap *Snapshot) render.Snapshot {
	if snap == nil {
		snap = BuildSnapshot(nil, nil)
	}
	return renderView{snap: snap}
}

// renderView is the render.Snapshot adapter over one immutable
// Snapshot; itemtype names resolve from the snapshot's own copy.
type renderView struct {
	snap *Snapshot
}

func (v renderView) Room(slug string) (name, description string, exits []string, ok bool) {
	r, ok := v.snap.Rooms[slug]
	if !ok {
		return "", "", nil, false
	}
	for _, x := range r.Exits {
		if x.State == content.Announced {
			exits = append(exits, string(x.Direction))
		}
	}
	return r.Name, r.Description, exits, true
}

func (v renderView) Ground(slug string) []string {
	var out []string
	for _, it := range v.snap.Items {
		if it.Holder == "" && it.Room == slug {
			out = append(out, v.itemName(it.Itemtype))
		}
	}
	return out
}

func (v renderView) Characters(slug string) []render.Character {
	var out []render.Character
	for _, c := range v.snap.Characters {
		// T13: player records list only while online (a logged-out
		// persistent player leaves "Also here" and the affordance
		// chips); NPC records (Chartype set) never carry a session
		// and always list. The `look` resolver reads st.Characters
		// directly and is deliberately not filtered here.
		if c.Room == slug && !c.Dead && (c.Chartype != "" || c.Online) {
			out = append(out, render.Character{
				ID: c.ID, Name: c.Name, Sdesc: c.Sdesc,
				Kind: v.snap.CharKind(c.ID),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CharKind is the render side's T19 kindSource: the snapshot's exact
// C9 classification, so the renderer can span (and the transport can
// colour) room and event names without reading content itself.
func (v renderView) CharKind(id string) string {
	return v.snap.CharKind(id)
}

func (v renderView) ItemtypeName(slug string) (string, bool) {
	for _, it := range v.snap.Itemtypes {
		if it.ID == slug {
			return it.Name, true
		}
	}
	return "", false
}

func (v renderView) ChannelName(id string) (string, bool) {
	for _, ch := range v.snap.Channels {
		if ch.ID == id {
			return ch.Name, true
		}
	}
	return "", false
}

func (v renderView) itemName(slug string) string {
	if name, ok := v.ItemtypeName(slug); ok {
		return name
	}
	return slug
}
