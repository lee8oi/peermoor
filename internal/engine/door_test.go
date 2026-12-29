package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// doorFixture hangs an "oak door" on exchange's north exit and gate's
// south exit (both sides of one link, D7a §4.15.7).
func doorFixture(t *testing.T, seed uint64) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	hangDoor(e.world, "exchange", content.North, "oak door", "")
	hangDoor(e.world, "gate", content.South, "oak door", "")
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

func hangDoor(w *content.World, room string, dir content.Direction, name, key string) {
	for i := range w.Rooms {
		if w.Rooms[i].ID != room {
			continue
		}
		for j := range w.Rooms[i].Exits {
			if w.Rooms[i].Exits[j].Direction == dir {
				w.Rooms[i].Exits[j].Door = &content.Door{Name: name, Key: key}
			}
		}
	}
}

// D7a §4.15.7: a closed door blocks go (no move, no event); open
// emits door.changed with the canonical key; both sides share the
// one key; direction words and name prefixes resolve; the state
// refusals and the word/unknown refusals are the pinned texts.
func TestDoorLifecycle(t *testing.T) {
	e, sink := doorFixture(t, 98)
	alice := e.st.Characters["ch_aaa"]

	// Closed by default: no move, no event, pinned refusal.
	runLine(t, e, sink, "go north")
	if it := <-sink.C(); it.Refusal != "The oak door is closed." || it.Event != nil {
		t.Fatalf("closed go = %+v, want the door refusal", it)
	}
	if alice.Room != "exchange" {
		t.Errorf("room = %q, want exchange (no move)", alice.Room)
	}

	// Open: one event, the canonical key, state open.
	runLine(t, e, sink, "open door")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["door"] != "oak door" ||
		ev.Data["direction"] != "north" || ev.Data["state"] != "open" ||
		ev.Room != "exchange" {
		t.Errorf("event = %+v, want door.changed {oak door north open} in the exchange", ev)
	}
	if got := e.st.Doors["exchange~gate:north"]; got != "open" {
		t.Errorf("doors key = %q, want open", got)
	}

	// Open door walks as an ordinary exit.
	runLine(t, e, sink, "go north")
	if alice.Room != "gate" {
		t.Fatalf("room after open go = %q, want gate", alice.Room)
	}
	collect(sink) // room.left + room.entered + block

	// Closing from the OTHER side writes the same key; the event
	// carries the actor-side direction (south).
	runLine(t, e, sink, "close door")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["direction"] != "south" ||
		ev.Data["state"] != "closed" {
		t.Errorf("close event = %+v, want south/closed", ev)
	}
	if len(e.st.Doors) != 1 {
		t.Errorf("doors map = %v, want exactly the one canonical key", e.st.Doors)
	}
	if got := e.st.Doors["exchange~gate:north"]; got != "closed" {
		t.Errorf("canonical key = %q, want closed (both sides share it)", got)
	}

	// Closed from this side too: no move, no event.
	runLine(t, e, sink, "go south")
	if it := <-sink.C(); it.Refusal != "The oak door is closed." || it.Event != nil {
		t.Errorf("closed go (gate side) = %+v", it)
	}
	if alice.Room != "gate" {
		t.Errorf("room = %q, want gate (no move)", alice.Room)
	}

	// A direction word opens it; the walk succeeds.
	runLine(t, e, sink, "open south")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["state"] != "open" ||
		ev.Data["direction"] != "south" {
		t.Errorf("direction open = %+v", ev)
	}
	runLine(t, e, sink, "go south")
	if alice.Room != "exchange" {
		t.Fatalf("room after direction open = %q, want exchange", alice.Room)
	}
	collect(sink)

	// Prefix match + already-open / already-closed state refusals.
	runLine(t, e, sink, "open oak")
	if it := <-sink.C(); it.Refusal != refusalAlreadyOpen || it.Event != nil {
		t.Errorf("reopen = %+v, want %q", it, refusalAlreadyOpen)
	}
	runLine(t, e, sink, "close door")
	firstEvent(t, sink)
	runLine(t, e, sink, "close door")
	if it := <-sink.C(); it.Refusal != refusalAlreadyClosed || it.Event != nil {
		t.Errorf("double close = %+v, want %q", it, refusalAlreadyClosed)
	}

	// Bare word and unknown door.
	runLine(t, e, sink, "open")
	if it := <-sink.C(); it.Refusal != verbs.RefusalWord {
		t.Errorf("bare open = %+v, want Which way?", it)
	}
	runLine(t, e, sink, "close")
	if it := <-sink.C(); it.Refusal != verbs.RefusalWord {
		t.Errorf("bare close = %+v, want Which way?", it)
	}
	runLine(t, e, sink, "open chest")
	if it := <-sink.C(); it.Refusal != "You see no such thing." {
		t.Errorf("unknown door = %+v, want You see no such thing.", it)
	}
}

// D7a §4.15.7: an ambiguous name refuses naming the matches; a
// direction word still resolves its own exit's door first.
func TestDoorAmbiguousName(t *testing.T) {
	e, sink := doorFixture(t, 99)
	// A second door on exchange's east exit, sharing the prefix.
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == "exchange" {
			e.world.Rooms[i].Exits = append(e.world.Rooms[i].Exits, content.Exit{
				Direction: content.East, Target: "spur", State: content.Announced,
				Door: &content.Door{Name: "oak panel"},
			})
		}
	}

	runLine(t, e, sink, "open oak")
	if it := <-sink.C(); it.Refusal != "Which one: oak door, oak panel?" {
		t.Errorf("ambiguous = %+v, want the Which one refusal", it)
	}

	// The direction word is unambiguous regardless of names.
	runLine(t, e, sink, "open north")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["door"] != "oak door" {
		t.Errorf("direction resolve = %+v, want the north door", ev)
	}
}

// D7a §4.15.7 + §4.2/§4.3: the doors map round-trips through
// state.json — an old file decodes nil (all closed), an untouched
// save writes no doors key, an open survives restart.
func TestDoorPersistence(t *testing.T) {
	dir := t.TempDir()
	raw := `{"version":1,"next_seq":0,"tick":7,"accounts":{},` +
		`"characters":{"ch_old":{"id":"ch_old","name":"old","chartype":"",` +
		`"room":"exchange","hp":10,"max_hp":10,"level":1,"xp":0,"marks":0,` +
		`"dead":false,"respawn_at":0}},` +
		`"items":[],"notices":[]}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("Load: %v", err)
	}
	st := persist.State()
	if st.Doors != nil {
		t.Fatalf("old file Doors = %v, want nil (all closed)", st.Doors)
	}

	// An untouched save writes no doors key (omitempty).
	persist.MarkDirty()
	if err := persist.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fresh, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(fresh), `"doors"`) {
		t.Errorf("untouched save carries a doors key:\n%s", fresh)
	}

	// Boot, hang the doors on this world, open one, save.
	// brass-token is an existing testWorld itemtype — store.Load
	// validates item references, so the key must name a real one.
	hangDoor(world, "exchange", content.North, "oak door", "brass-token")
	hangDoor(world, "gate", content.South, "oak door", "brass-token")
	e := New(st, world, event.New(), persist, 1)
	sink := NewSink(8)
	e.Subscribe("ch_old", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	runLine(t, e, sink, "open door")
	firstEvent(t, sink) // the dirty tick saves

	// Restart: a fresh store sees the open door.
	again := store.New(dir)
	if err := again.Load(world); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := again.State().Doors["exchange~gate:north"]; got != "open" {
		t.Errorf("doors after restart = %q, want open", got)
	}

	// And the file itself carries the key (decoded check is above;
	// the raw bytes too).
	final, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded store.State
	if err := json.Unmarshal(final, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Doors["exchange~gate:north"] != "open" {
		t.Errorf("state.json doors = %v, want the open key", decoded.Doors)
	}

	// D7b: a locked state persists the same way (close, key, lock,
	// save, reload).
	e.st.Items = append(e.st.Items, store.Item{ID: "i_key", Itemtype: "brass-token", Holder: "ch_old"})
	runLine(t, e, sink, "close door")
	firstEvent(t, sink)
	runLine(t, e, sink, "lock door")
	firstEvent(t, sink)
	final2, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded2 store.State
	if err := json.Unmarshal(final2, &decoded2); err != nil {
		t.Fatalf("decode 2: %v", err)
	}
	if decoded2.Doors["exchange~gate:north"] != "locked" {
		t.Errorf("state.json doors = %v, want locked", decoded2.Doors)
	}
	again2 := store.New(dir)
	if err := again2.Load(world); err != nil {
		t.Fatalf("reload 2: %v", err)
	}
	if got := again2.State().Doors["exchange~gate:north"]; got != "locked" {
		t.Errorf("doors after second restart = %q, want locked", got)
	}
}

// D7b §4.15.7 §5: lock/unlock on a keyed door, the state refusals,
// the key check (not consumed), pick's always-refusal, and the
// locked go refusal.
func TestDoorLocks(t *testing.T) {
	e, sink := doorFixture(t, 101)
	// Key the doors (engine fixture — rule 11 does not run here).
	for _, side := range []struct {
		room string
		dir  content.Direction
	}{{"exchange", content.North}, {"gate", content.South}} {
		for i := range e.world.Rooms {
			if e.world.Rooms[i].ID != side.room {
				continue
			}
			for j := range e.world.Rooms[i].Exits {
				if e.world.Rooms[i].Exits[j].Direction == side.dir {
					e.world.Rooms[i].Exits[j].Door.Key = "brass-key"
				}
			}
		}
	}
	alice := e.st.Characters["ch_aaa"]
	key := "exchange~gate:north"

	// lock a closed door → locked + door.changed.
	runLine(t, e, sink, "lock door")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["state"] != "locked" ||
		ev.Data["door"] != "oak door" || ev.Data["direction"] != "north" {
		t.Errorf("lock event = %+v, want {oak door north locked}", ev)
	}
	if e.st.Doors[key] != "locked" {
		t.Fatalf("doors = %v, want locked", e.st.Doors)
	}

	// go through a locked door: the pinned line, no move, no event.
	runLine(t, e, sink, "go north")
	if it := <-sink.C(); it.Refusal != "The oak door is locked." || it.Event != nil {
		t.Errorf("locked go = %+v", it)
	}
	if alice.Room != "exchange" {
		t.Errorf("room = %q, want exchange", alice.Room)
	}

	// unlock without the key: the SAME line; still locked.
	runLine(t, e, sink, "unlock door")
	if it := <-sink.C(); it.Refusal != "The oak door is locked." || it.Event != nil {
		t.Errorf("keyless unlock = %+v", it)
	}
	if e.st.Doors[key] != "locked" {
		t.Errorf("doors = %v, want still locked", e.st.Doors)
	}

	// With the key in the pack: unlock → closed, key NOT consumed.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_key", Itemtype: "brass-key", Holder: "ch_aaa"})
	runLine(t, e, sink, "unlock door")
	ev = firstEvent(t, sink)
	if ev.Type != event.TypeDoorChanged || ev.Data["state"] != "closed" {
		t.Errorf("unlock event = %+v, want state closed", ev)
	}
	if e.st.Doors[key] != "closed" {
		t.Errorf("doors = %v, want closed", e.st.Doors)
	}
	k := e.itemByID("i_key")
	if k == nil || k.Holder != "ch_aaa" {
		t.Errorf("key after unlock = %+v, want it still in the pack", k)
	}

	// unlock when not locked.
	runLine(t, e, sink, "unlock door")
	if it := <-sink.C(); it.Refusal != refusalNotLocked {
		t.Errorf("unlock closed = %+v, want %q", it, refusalNotLocked)
	}

	// open, then lock refuses (must be closed first).
	runLine(t, e, sink, "open door")
	firstEvent(t, sink)
	runLine(t, e, sink, "lock door")
	if it := <-sink.C(); it.Refusal != refusalMustBeClosed {
		t.Errorf("lock open = %+v, want %q", it, refusalMustBeClosed)
	}
	// Substring match reaches the door: `open oak` resolves (and
	// refuses already-open because the door IS open).
	runLine(t, e, sink, "open oak")
	if it := <-sink.C(); it.Refusal != refusalAlreadyOpen {
		t.Errorf("open oak = %+v, want %q (substring reached the door)", it, refusalAlreadyOpen)
	}
	runLine(t, e, sink, "close door")
	firstEvent(t, sink)

	// pick: resolves the door, then always refuses; unknown door is
	// the generic miss; bare words are Which way?.
	runLine(t, e, sink, "pick door")
	if it := <-sink.C(); it.Refusal != refusalCantPick || it.Event != nil {
		t.Errorf("pick = %+v, want %q", it, refusalCantPick)
	}
	runLine(t, e, sink, "pick chest")
	if it := <-sink.C(); it.Refusal != "You see no such thing." {
		t.Errorf("pick unknown = %+v", it)
	}
	for _, line := range []string{"lock", "unlock", "pick"} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Refusal != verbs.RefusalWord {
			t.Errorf("bare %q = %+v, want Which way?", line, it)
		}
	}

	// A keyless door has no lock either way.
	hangDoor(e.world, "exchange", content.East, "iron gate", "")
	// (exchange has no east exit in the fixture — add one)
	for i := range e.world.Rooms {
		if e.world.Rooms[i].ID == "exchange" {
			e.world.Rooms[i].Exits = append(e.world.Rooms[i].Exits, content.Exit{
				Direction: content.East, Target: "spur", State: content.Announced,
				Door: &content.Door{Name: "iron gate"},
			})
		}
	}
	runLine(t, e, sink, "lock gate")
	if it := <-sink.C(); it.Refusal != refusalNoLock {
		t.Errorf("lock keyless = %+v, want %q", it, refusalNoLock)
	}
	runLine(t, e, sink, "unlock gate")
	if it := <-sink.C(); it.Refusal != refusalNoLock {
		t.Errorf("unlock keyless = %+v, want %q", it, refusalNoLock)
	}

	// Four events total (lock, unlock, open, close); refusals silent.
	if got := e.log.NextSeq(); got != 5 {
		t.Errorf("next_seq = %d, want 5 (four successes)", got)
	}
}

// D7a §5: the shipped slice has no door — the verbs refuse and
// door.changed never fires.
func TestDoorVerbsRefuseOnSlice(t *testing.T) {
	e := newTestEngine(100)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	runLine(t, e, sink, "open door")
	if it := <-sink.C(); it.Refusal != "You see no such thing." || it.Event != nil {
		t.Errorf("slice open = %+v, want You see no such thing.", it)
	}
	runLine(t, e, sink, "close gate")
	if it := <-sink.C(); it.Refusal != "You see no such thing." || it.Event != nil {
		t.Errorf("slice close = %+v, want You see no such thing.", it)
	}
	for _, line := range []string{"lock door", "unlock door", "pick door"} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Refusal != "You see no such thing." || it.Event != nil {
			t.Errorf("slice %q = %+v, want You see no such thing.", line, it)
		}
	}
	for _, line := range []string{"lock", "unlock", "pick"} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Refusal != verbs.RefusalWord {
			t.Errorf("slice bare %q = %+v, want Which way?", line, it)
		}
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (door.changed never fires on the slice)", got)
	}
}
