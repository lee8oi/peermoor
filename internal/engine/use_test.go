package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// addConsumable installs a consumable itemtype and one instance in
// alice's pack.
func addConsumable(e *Engine, id, effect string, amount int) string {
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: id, Name: "a " + id, Description: "d", Value: 2,
		Behaviour: "consumable", Effect: effect, Amount: amount,
	})
	itemID := "i_" + id
	e.st.Items = append(e.st.Items, store.Item{ID: itemID, Itemtype: id, Holder: "ch_aaa"})
	return itemID
}

// D6a §4.15.4: a consumable applies the clamped effect, removes the
// item instance, and emits item.used (audience room) with the pinned
// data.
func TestUseConsumable(t *testing.T) {
	e := newTestEngine(91)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]

	// Success at hunger 50: +25 → 75, item gone, one item.used.
	addConsumable(e, "bread", "hunger", 25)
	alice.Hunger = 50
	runLine(t, e, sink, "use bread")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemUsed || ev.Actor.ID != "ch_aaa" ||
		ev.Subject.ID != "i_bread" || ev.Subject.Name != "a bread" ||
		ev.Room != "exchange" {
		t.Errorf("event = %+v, want item.used for a bread in the exchange", ev)
	}
	if ev.Data["itemtype"] != "bread" || ev.Data["effect"] != "hunger" || ev.Data["amount"] != 25 {
		t.Errorf("data = %+v, want {bread hunger 25}", ev.Data)
	}
	if alice.Hunger != 75 {
		t.Errorf("hunger = %d, want 75", alice.Hunger)
	}
	for _, it := range e.st.Items {
		if it.ID == "i_bread" {
			t.Error("used item instance still in state")
		}
	}
	// Audience is the room (§2.4).
	if a, ok := event.AudienceOf(event.TypeItemUsed); !ok || a != event.AudienceRoom {
		t.Errorf("audience = %v,%v, want room", a, ok)
	}

	// Clamped: hunger 90 + 25 → 100, not beyond.
	addConsumable(e, "bread", "hunger", 25)
	alice.Hunger = 90
	runLine(t, e, sink, "use bread")
	firstEvent(t, sink)
	if alice.Hunger != 100 {
		t.Errorf("clamped hunger = %d, want 100", alice.Hunger)
	}

	// Full: refused, item kept.
	addConsumable(e, "bread", "hunger", 25)
	alice.Hunger = 100
	runLine(t, e, sink, "use bread")
	it := <-sink.C()
	if it.Refusal != refusalNotHungry || it.Event != nil {
		t.Errorf("full use = %+v, want %q", it, refusalNotHungry)
	}
	kept := false
	for _, i := range e.st.Items {
		if i.ID == "i_bread" {
			kept = true
		}
	}
	if !kept {
		t.Error("refused use must keep the item")
	}
}

// D6a §4.15.4: every refusal branch keeps the item and emits
// nothing; thirst and hp effects clamp the same way.
func TestUseRefusalsAndEffects(t *testing.T) {
	e := newTestEngine(92)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]

	// A plain item (the shipped brass token) → can't use that.
	// ("brass" is the matching prefix — §3.3 name/slug prefix rule.)
	e.st.Items[0].Holder = "ch_aaa"
	e.st.Items[0].Room = ""
	runLine(t, e, sink, "use brass")
	if it := <-sink.C(); it.Refusal != refusalNotConsumable || it.Event != nil {
		t.Errorf("plain use = %+v, want %q", it, refusalNotConsumable)
	}

	// On the ground → not in the pack.
	e.st.Items[0].Holder = ""
	e.st.Items[0].Room = "exchange"
	runLine(t, e, sink, "use brass")
	if it := <-sink.C(); it.Refusal != refusalNotInPack || it.Event != nil {
		t.Errorf("ground use = %+v, want %q", it, refusalNotInPack)
	}

	// thirst: set and full.
	addConsumable(e, "water", "thirst", 30)
	alice.Thirst = 50
	runLine(t, e, sink, "use water")
	firstEvent(t, sink)
	if alice.Thirst != 80 {
		t.Errorf("thirst = %d, want 80", alice.Thirst)
	}
	addConsumable(e, "water", "thirst", 30)
	alice.Thirst = 100
	runLine(t, e, sink, "use water")
	if it := <-sink.C(); it.Refusal != refusalNotThirsty {
		t.Errorf("full thirst use = %+v, want %q", it, refusalNotThirsty)
	}

	// hp: clamped to max, then full refusal.
	addConsumable(e, "tonic", "hp", 25)
	alice.HP = 25 // MaxHP 30
	runLine(t, e, sink, "use tonic")
	firstEvent(t, sink)
	if alice.HP != 30 {
		t.Errorf("hp = %d, want 30 (clamped)", alice.HP)
	}
	addConsumable(e, "tonic", "hp", 25)
	runLine(t, e, sink, "use tonic")
	if it := <-sink.C(); it.Refusal != refusalFullHealth {
		t.Errorf("full hp use = %+v, want %q", it, refusalFullHealth)
	}

	// The two successes (water, tonic) are the only emissions —
	// every refusal above emitted nothing.
	if got := e.log.NextSeq(); got != 3 {
		t.Errorf("next_seq = %d, want 3 (two successes, refusals silent)", got)
	}
}

// D6a §4.15.4: an old state file (no hunger/thirst keys) boots the
// counters at 100 — absent = 100.
func TestHungerOldStateLoads100(t *testing.T) {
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
	New(st, world, event.New(), persist, 1) // boot applies the default
	c := st.Characters["ch_old"]
	if c == nil {
		t.Fatal("ch_old missing after load")
	}
	if c.Hunger != 100 || c.Thirst != 100 {
		t.Errorf("counters = %d/%d, want 100/100 (absent = 100)", c.Hunger, c.Thirst)
	}
}

// D6c §4.15.6: use on a charged item — clamped effect per use,
// instance charges resolved from the absent=initialised read and
// decremented 3→2→1→0, removal on the use that hits 0, a refused use
// costs nothing, and the item.used data is D6a's unchanged.
func TestUseCharged(t *testing.T) {
	e := newTestEngine(93)
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]
	e.world.Itemtypes = append(e.world.Itemtypes, content.Itemtype{
		ID: "wand", Name: "a tin wand", Description: "d", Value: 20,
		Behaviour: "charged", Effect: "hp", Amount: 10, Charges: 3,
	})
	// The instance stores Charges 0 = "not yet initialised" — the
	// read falls back to the itemtype's 3 (§4.15.6).
	e.st.Items = append(e.st.Items, store.Item{ID: "i_wand", Itemtype: "wand", Holder: "ch_aaa"})
	alice.HP = 5 // MaxHP 30

	// Use 1: 5 → 15, charges 3→2, item stays; D6a data unchanged.
	runLine(t, e, sink, "use wand")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemUsed || ev.Data["itemtype"] != "wand" ||
		ev.Data["effect"] != "hp" || ev.Data["amount"] != 10 || ev.Room != "exchange" {
		t.Errorf("event = %+v, want item.used {wand hp 10} in the exchange", ev)
	}
	if alice.HP != 15 {
		t.Errorf("hp after use 1 = %d, want 15", alice.HP)
	}
	if wand := e.itemByID("i_wand"); wand == nil || wand.Charges != 2 {
		t.Errorf("wand after use 1 = %+v, want present with charges 2", wand)
	}

	// Use 2: 15 → 25, charges 1.
	runLine(t, e, sink, "use wand")
	firstEvent(t, sink)
	if alice.HP != 25 {
		t.Errorf("hp after use 2 = %d, want 25", alice.HP)
	}
	if wand := e.itemByID("i_wand"); wand == nil || wand.Charges != 1 {
		t.Errorf("wand after use 2 = %+v, want present with charges 1", wand)
	}

	// Use 3 (clamped): 25 → 30 (max), charges 1→0 → spent and removed.
	runLine(t, e, sink, "use wand")
	firstEvent(t, sink)
	if alice.HP != 30 {
		t.Errorf("hp after use 3 = %d, want 30 (clamped)", alice.HP)
	}
	if wand := e.itemByID("i_wand"); wand != nil {
		t.Errorf("wand after use 3 = %+v, want removed at 0 charges", wand)
	}

	// A fourth use: the pack wand is gone. The pinned refusal text
	// needs a resolvable-but-not-held instance (parse refuses "You
	// see no such thing." when the item exists nowhere) — a ground
	// wand stands in for the spent one's absence in the pack.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_wand_g", Itemtype: "wand", Room: "exchange"})
	runLine(t, e, sink, "use wand")
	if it := <-sink.C(); it.Refusal != refusalNotInPack {
		t.Errorf("use after spent = %+v, want %q", it, refusalNotInPack)
	}

	// A refused use costs nothing: a fresh 3-charge wand at full hp.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_wand2", Itemtype: "wand", Holder: "ch_aaa", Charges: 3})
	runLine(t, e, sink, "use wand")
	if it := <-sink.C(); it.Refusal != refusalFullHealth {
		t.Errorf("full-hp use = %+v, want %q", it, refusalFullHealth)
	}
	if wand := e.itemByID("i_wand2"); wand == nil || wand.Charges != 3 {
		t.Errorf("refused use touched the wand: %+v, want charges 3", wand)
	}

	// Exactly three events (the three successes); refusals emit none.
	if got := e.log.NextSeq(); got != 4 {
		t.Errorf("next_seq = %d, want 4 (three uses, refusals silent)", got)
	}
}

// heal-path 085: the SHIPPED keepalive (content/itemtypes.json) —
// flat amount 10, clamp at max, full-HP refusal, consumed on use.
// Engine machinery is D6a's; this pins the content authoring against
// it.
func TestShippedKeepaliveUse(t *testing.T) {
	world := shippedWorld(t)
	var ka *content.Itemtype
	for i := range world.Itemtypes {
		if world.Itemtypes[i].ID == "keepalive" {
			ka = &world.Itemtypes[i]
		}
	}
	if ka == nil {
		t.Fatal("keepalive missing from shipped content")
	}
	if ka.Behaviour != "consumable" || ka.Effect != "hp" || ka.Amount != 10 {
		t.Fatalf("keepalive = %+v, want consumable/hp amount 10", ka)
	}

	e := newTestEngine(85)
	e.world = world
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]

	// Flat restore: HP 20 + 10 → 30 (MaxHP 30), item gone, one item.used.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_ka", Itemtype: "keepalive", Holder: "ch_aaa"})
	alice.HP = 20
	runLine(t, e, sink, "use keepalive")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemUsed || ev.Data["itemtype"] != "keepalive" ||
		ev.Data["effect"] != "hp" || ev.Data["amount"] != 10 {
		t.Errorf("event = %+v, want item.used {keepalive hp 10}", ev)
	}
	if alice.HP != 30 {
		t.Errorf("hp = %d, want 30 (20 + 10)", alice.HP)
	}
	if e.itemByID("i_ka") != nil {
		t.Error("used keepalive still in state (consumable is gone after one use)")
	}

	// Clamp: HP 25 + 10 → 30, not beyond.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_ka2", Itemtype: "keepalive", Holder: "ch_aaa"})
	alice.HP = 25
	runLine(t, e, sink, "use keepalive")
	firstEvent(t, sink)
	if alice.HP != 30 {
		t.Errorf("clamped hp = %d, want 30", alice.HP)
	}

	// Full: refused with the existing message, item kept.
	e.st.Items = append(e.st.Items, store.Item{ID: "i_ka3", Itemtype: "keepalive", Holder: "ch_aaa"})
	alice.HP = 30
	runLine(t, e, sink, "use keepalive")
	if it := <-sink.C(); it.Refusal != refusalFullHealth || it.Event != nil {
		t.Errorf("full use = %+v, want %q", it, refusalFullHealth)
	}
	if e.itemByID("i_ka3") == nil {
		t.Error("refused use must keep the item")
	}
}

// Owner direction 2026-12-30: the SHIPPED keepalive is stackable —
// a stacked use consumes one unit (qty N → N−1), effect once, record
// stays while qty > 1 (D13 D4a grain; generic coverage in
// TestStackUseOneUnit — this pins the shipped content flag wiring).
func TestShippedKeepaliveStackedUse(t *testing.T) {
	world := shippedWorld(t)

	e := newTestEngine(130)
	e.world = world
	sink := NewSink(8)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()
	alice := e.st.Characters["ch_aaa"]

	e.st.Items = append(e.st.Items, store.Item{ID: "i_ka", Itemtype: "keepalive", Holder: "ch_aaa", Qty: 3})
	alice.HP = 20
	runLine(t, e, sink, "use keepalive")
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeItemUsed || ev.Data["itemtype"] != "keepalive" ||
		ev.Data["effect"] != "hp" || ev.Data["amount"] != 10 {
		t.Errorf("event = %+v, want item.used {keepalive hp 10}", ev)
	}
	if alice.HP != 30 {
		t.Errorf("hp = %d, want 30 (20 + 10)", alice.HP)
	}
	if it := e.itemByID("i_ka"); it == nil || it.Qty != 2 {
		t.Errorf("stack after use = %+v, want qty 2 (one unit consumed)", it)
	}
}
