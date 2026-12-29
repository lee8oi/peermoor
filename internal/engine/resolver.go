package engine

import "github.com/lee8oi/peermoor/internal/verbs"

// worldResolver adapts the live state and content to the parser's
// lookup hooks (§3.3) — engine-side resolution (F5): pack = items the
// actor holds, ground = items in the room, characters in the room
// (excluding the actor and the dead), announced exits from content.
// It reads world state on the tick goroutine only.
type worldResolver struct {
	e      *Engine
	charID string
	room   string
}

func (r *worldResolver) Carried() []verbs.ItemRef {
	var out []verbs.ItemRef
	for _, it := range r.e.st.Items {
		if it.Holder == r.charID {
			out = append(out, r.itemRef(it.ID, it.Itemtype))
		}
	}
	return out
}

func (r *worldResolver) Ground() []verbs.ItemRef {
	var out []verbs.ItemRef
	for _, it := range r.e.st.Items {
		if it.Holder == "" && it.Room == r.room {
			out = append(out, r.itemRef(it.ID, it.Itemtype))
		}
	}
	return out
}

func (r *worldResolver) Characters() []verbs.CharacterRef {
	var out []verbs.CharacterRef
	for id, c := range r.e.st.Characters {
		if id == r.charID || c.Dead || c.Room != r.room {
			continue
		}
		out = append(out, verbs.CharacterRef{ID: c.ID, Name: c.Name, Sdesc: c.Sdesc})
	}
	return out
}

func (r *worldResolver) Exits() map[string]string {
	if r.e.world == nil {
		return nil
	}
	for _, rm := range r.e.world.Rooms {
		if rm.ID != r.room {
			continue
		}
		m := map[string]string{}
		for _, e := range rm.Exits {
			if e.State == "announced" {
				m[string(e.Direction)] = e.Target
			}
		}
		return m
	}
	return nil
}

func (r *worldResolver) itemRef(id, itemtype string) verbs.ItemRef {
	name := itemtype
	if r.e.world != nil {
		for _, it := range r.e.world.Itemtypes {
			if it.ID == itemtype {
				name = it.Name
				break
			}
		}
	}
	return verbs.ItemRef{ID: id, Name: name, Itemtype: itemtype}
}
