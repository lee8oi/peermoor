package engine

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/store"
)

// containerFixture gives alice a pack of satchel (capacity 2), bowl
// (capacity 1, a second container for the depth rule), bread, key and
// flint (plain), plus the sink.
func containerFixture(t *testing.T, seed uint64) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Itemtypes = append(e.world.Itemtypes,
		content.Itemtype{ID: "satchel", Name: "a satchel", Description: "d", Value: 5,
			Behaviour: "container", Capacity: 2},
		content.Itemtype{ID: "bowl", Name: "a bowl", Description: "d", Value: 1,
			Behaviour: "container", Capacity: 1},
		content.Itemtype{ID: "bread", Name: "a bread", Description: "d", Value: 2},
		content.Itemtype{ID: "key", Name: "a key", Description: "d", Value: 1},
		content.Itemtype{ID: "flint", Name: "a flint", Description: "d", Value: 1},
	)
	e.st.Items = append(e.st.Items,
		store.Item{ID: "i_satchel", Itemtype: "satchel", Holder: "ch_aaa"},
		store.Item{ID: "i_bowl", Itemtype: "bowl", Holder: "ch_aaa"},
		store.Item{ID: "i_bread", Itemtype: "bread", Holder: "ch_aaa"},
		store.Item{ID: "i_key", Itemtype: "key", Holder: "ch_aaa"},
		store.Item{ID: "i_flint", Itemtype: "flint", Holder: "ch_aaa"},
	)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

func holderOf(e *Engine, id string) string {
	it := e.itemByID(id)
	if it == nil {
		return "<missing>"
	}
	return it.Holder
}

// D6b §4.15.5: put moves pack items into the pack container — silent
// success (the inventory view is the state), the capacity boundary
// refuses at full and leaves the item in the pack, no event.
func TestPutIntoContainer(t *testing.T) {
	e, sink := containerFixture(t, 93)

	runLine(t, e, sink, "put bread in satchel")
	if got := collect(sink); len(got) != 0 {
		t.Errorf("put success = %+v, want silence (§5.7)", got)
	}
	if holderOf(e, "i_bread") != "i_satchel" {
		t.Errorf("bread holder = %q, want i_satchel", holderOf(e, "i_bread"))
	}

	runLine(t, e, sink, "put key in satchel")
	if got := collect(sink); len(got) != 0 {
		t.Errorf("second put = %+v, want silence", got)
	}
	if holderOf(e, "i_key") != "i_satchel" {
		t.Errorf("key holder = %q, want i_satchel", holderOf(e, "i_key"))
	}

	// count == capacity (2) → full; the item stays in the pack.
	runLine(t, e, sink, "put flint in satchel")
	if it := <-sink.C(); it.Refusal != "The satchel is full." {
		t.Errorf("third put = %+v, want the full refusal", it)
	}
	if holderOf(e, "i_flint") != "ch_aaa" {
		t.Errorf("flint holder = %q, want it left in the pack", holderOf(e, "i_flint"))
	}

	// Session-only throughout: no event, no seq.
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (put emits no event)", got)
	}
}

// D6b §4.15.5: every put refusal is text-only with nothing moved.
func TestPutRefusals(t *testing.T) {
	e, sink := containerFixture(t, 94)

	cases := []struct {
		line string
		want string
	}{
		{"put xyz in satchel", refusalNotInPack},    // unknown item
		{"put bread in chest", refusalNotInPack},    // unknown container
		{"put bread in flint", refusalNotContainer}, // target not a container
		{"put satchel in bowl", refusalDepth},       // depth 1
		{"put bread", refusalNotInPack},             // no container side named
	}
	for _, tc := range cases {
		runLine(t, e, sink, tc.line)
		if it := <-sink.C(); it.Refusal != tc.want || it.Event != nil {
			t.Errorf("%q = %+v, want refusal %q", tc.line, it, tc.want)
		}
	}

	// An item found on the ground (not held) is not in the pack:
	// move the pack flint out first so only the ground pool matches.
	e.itemByID("i_flint").Holder = ""
	e.itemByID("i_flint").Room = "exchange"
	runLine(t, e, sink, "put flint in satchel")
	if it := <-sink.C(); it.Refusal != refusalNotInPack {
		t.Errorf("ground item put = %+v, want %q", it, refusalNotInPack)
	}

	// Two pack items with the same name → the §3.3 ambiguity refusal.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_bread2", Itemtype: "bread", Holder: "ch_aaa"})
	runLine(t, e, sink, "put bread in bowl")
	if it := <-sink.C(); it.Refusal != "Which one: a bread, a bread?" {
		t.Errorf("ambiguous put = %+v, want the Which one refusal", it)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (refusals emit nothing)", got)
	}
}

// D6b §4.15.5: get … from resolves inside the named container, moves
// the item back to the pack silently; a miss names the container.
func TestGetFromContainer(t *testing.T) {
	e, sink := containerFixture(t, 95)
	runLine(t, e, sink, "put bread in satchel")
	collect(sink)

	runLine(t, e, sink, "get bread from satchel")
	if got := collect(sink); len(got) != 0 {
		t.Errorf("get-from success = %+v, want silence (§5.7)", got)
	}
	if holderOf(e, "i_bread") != "ch_aaa" {
		t.Errorf("bread holder = %q, want it back in the pack", holderOf(e, "i_bread"))
	}

	// Not in that container — the refusal names the container.
	runLine(t, e, sink, "get key from satchel")
	if it := <-sink.C(); it.Refusal != "You don't see that in the satchel." {
		t.Errorf("miss = %+v, want the in-container refusal", it)
	}

	// A non-container's contents are simply empty.
	runLine(t, e, sink, "get bread from flint")
	if it := <-sink.C(); it.Refusal != "You don't see that in the flint." {
		t.Errorf("non-container get = %+v, want the in-container refusal", it)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (get-from emits no event)", got)
	}
}

// D6b §4.15.5: look in lists contents in item-id order, then empty;
// a non-container refuses; the listing is a session-only line.
func TestLookInContainer(t *testing.T) {
	e, sink := containerFixture(t, 96)

	runLine(t, e, sink, "look in satchel")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "The satchel is empty." {
		t.Errorf("empty look in = %+v", it)
	}

	runLine(t, e, sink, "put bread in satchel")
	collect(sink)
	runLine(t, e, sink, "put key in satchel")
	collect(sink)
	runLine(t, e, sink, "look in satchel")
	if it := <-sink.C(); len(it.Lines) != 1 ||
		it.Lines[0] != "The satchel holds: a bread, a key." {
		t.Errorf("listing = %+v, want the id-ordered holds line", it)
	}

	// Take both out → empty again.
	runLine(t, e, sink, "get bread from satchel")
	collect(sink)
	runLine(t, e, sink, "get key from satchel")
	collect(sink)
	runLine(t, e, sink, "look in satchel")
	if it := <-sink.C(); len(it.Lines) != 1 || it.Lines[0] != "The satchel is empty." {
		t.Errorf("emptied look in = %+v", it)
	}

	// Not a container / unknown.
	runLine(t, e, sink, "look in flint")
	if it := <-sink.C(); it.Refusal != refusalNotContainer {
		t.Errorf("look in plain = %+v, want %q", it, refusalNotContainer)
	}
	runLine(t, e, sink, "look in chest")
	if it := <-sink.C(); it.Refusal != refusalNotInPack {
		t.Errorf("look in unknown = %+v, want %q", it, refusalNotInPack)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (look in emits no event)", got)
	}
}

// D6b §6: the fixture's plain shipped item as the put target refuses
// That won't hold anything., an unknown item refuses You don't have
// that., and look in a plain item refuses the same not-a-container
// text. (M6's shipped toolbox is a container — pinned in m6_test.)
func TestContainerVerbsRefuseOnShippedItems(t *testing.T) {
	e := newTestEngine(97)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	// The shipped brass token, in alice's pack.
	e.st.Items[0].Holder = "ch_aaa"
	e.st.Items[0].Room = ""

	// The token resolves as both sides; the target is not a
	// container → That won't hold anything. (the DONE "put on a
	// plain item" pin).
	runLine(t, e, sink, "put brass in brass")
	if it := <-sink.C(); it.Refusal != refusalNotContainer {
		t.Errorf("put on a plain item = %+v, want %q", it, refusalNotContainer)
	}

	runLine(t, e, sink, "put xyzzy in brass")
	if it := <-sink.C(); it.Refusal != refusalNotInPack {
		t.Errorf("put unknown = %+v, want %q", it, refusalNotInPack)
	}

	runLine(t, e, sink, "look in brass")
	if it := <-sink.C(); it.Refusal != refusalNotContainer {
		t.Errorf("look in shipped item = %+v, want %q", it, refusalNotContainer)
	}

	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1", got)
	}
}
