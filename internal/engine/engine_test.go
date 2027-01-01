package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// newTestEngine builds an engine over the shared fixtures with no
// persistence (tests drive Step directly on one goroutine).
func newTestEngine(seed uint64) *Engine {
	return New(testState(), testWorld(), event.New(), nil, seed)
}

func TestSinkOverflowClosesNeverBlocks(t *testing.T) {
	s := NewSink(1)
	if !s.Enqueue(Item{Refusal: "first"}) {
		t.Fatal("first enqueue failed")
	}
	// Second offer overflows: the sink closes instead of blocking.
	if s.Enqueue(Item{Refusal: "second"}) {
		t.Error("overflow enqueue must fail")
	}
	select {
	case <-s.Closed():
	default:
		t.Fatal("overflow must signal Closed")
	}
	if s.Enqueue(Item{Refusal: "third"}) {
		t.Error("enqueue after close must fail")
	}
	// Draining still yields the buffered item, then EOF.
	if it := <-s.C(); it.Refusal != "first" {
		t.Errorf("buffered item = %+v", it)
	}
	if _, ok := <-s.C(); ok {
		t.Error("channel must be closed after Close")
	}

	// Idempotent.
	s.Close()
}

func TestConnectDisconnectInline(t *testing.T) {
	e := newTestEngine(1)

	// Loop not running: answered inline on the caller's goroutine.
	room, _, ok := e.Connect("ch_aaa")
	if !ok || room != "exchange" {
		t.Errorf("Connect(ch_aaa) = %q,%v; want exchange,true", room, ok)
	}
	if !slices.Contains(e.online, "ch_aaa") {
		t.Error("character must be marked connected")
	}
	if _, _, ok := e.Connect("ch_nope"); ok {
		t.Error("unknown character: want false")
	}

	e.Disconnect("ch_aaa")
	if slices.Contains(e.online, "ch_aaa") {
		t.Error("character must be marked disconnected")
	}
}

func TestConnectQueuedWhileRunning(t *testing.T) {
	e := newTestEngine(2)
	e.tickEvery = time.Millisecond
	go e.Run()
	defer func() { _ = e.Shutdown(2 * time.Second) }()

	// Give Run a moment to set started, then Connect via the queue.
	deadline := time.Now().Add(2 * time.Second)
	for !e.started.Load() {
		if time.Now().After(deadline) {
			t.Fatal("Run never started")
		}
		time.Sleep(time.Millisecond)
	}
	room, _, ok := e.Connect("ch_aaa")
	if !ok || room != "exchange" {
		t.Errorf("queued Connect = %q,%v; want exchange,true", room, ok)
	}
}

func TestSubscribeAndPushAudience(t *testing.T) {
	e := newTestEngine(3)
	// ch_aaa stands in exchange; move ch_vic to gate.
	e.st.Characters["ch_vic"].Room = "gate"

	inExchange := NewSink(8)
	inGate := NewSink(8)
	e.Subscribe("ch_aaa", inExchange)
	e.Subscribe("ch_vic", inGate)

	// Room-audience chat in exchange: only the exchange session.
	e.push([]event.Event{{
		Type:  event.TypeChatSpoken,
		Room:  "exchange",
		Actor: event.Ref{Kind: event.KindCharacter, ID: "ch_x", Name: "mara"},
		Data:  map[string]any{"text": "hi"},
	}})
	if n := len(inExchange.C()); n != 1 {
		t.Errorf("exchange sink items = %d, want 1", n)
	}
	if n := len(inGate.C()); n != 0 {
		t.Errorf("gate sink items = %d, want 0", n)
	}

	// World audience reaches everyone.
	e.push([]event.Event{{
		Type:  event.TypeNoticePosted,
		Room:  "exchange",
		Actor: event.Ref{Kind: event.KindCharacter, ID: "ch_x", Name: "mara"},
		Data:  map[string]any{"text": "post at six"},
	}})
	if len(inExchange.C()) != 2 || len(inGate.C()) != 1 {
		t.Errorf("after world event: exchange=%d gate=%d, want 2 and 1",
			len(inExchange.C()), len(inGate.C()))
	}

	// Unsubscribed sinks stop receiving.
	e.Unsubscribe(inGate)
	e.push([]event.Event{{
		Type: event.TypeNoticePosted, Room: "exchange",
		Actor: event.Ref{Kind: event.KindSystem},
		Data:  map[string]any{"text": "again"},
	}})
	if len(inGate.C()) != 1 {
		t.Errorf("unsubscribed sink received %d items", len(inGate.C()))
	}
}

func TestRefusalConsumesNoSeqAndNoCommit(t *testing.T) {
	e := newTestEngine(4)
	boot := e.pub.Published() // New publishes the loaded state once
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)

	before := e.st.Tick
	e.SubmitLine(sink, "bogus verb")
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	it := <-sink.C()
	if it.Event != nil || it.Refusal != verbs.RefusalUnknown {
		t.Fatalf("item = %+v, want the §3.6 refusal", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (refusal consumed no seq)", got)
	}
	if e.pub.Published() != boot {
		t.Error("refusal-only tick must not commit/publish")
	}
	if e.st.Tick != before+1 {
		t.Errorf("tick = %d, want %d (logical time still advances)", e.st.Tick, before+1)
	}
}

func TestDirtyTickCommitsAndPushesAfterCommit(t *testing.T) {
	e := newTestEngine(5)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)

	// Concurrent reader: every item must arrive after the commit —
	// publish happens before push (§4.6/§4.8).
	got := make(chan Item, 16)
	go func() {
		for it := range sink.C() {
			if e.pub.Published() == nil {
				t.Error("item pushed before the first commit")
			}
			got <- it
		}
	}()

	e.SubmitLine(sink, "say hello")
	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	snap := e.pub.Published()
	if snap == nil {
		t.Fatal("dirty tick must publish exactly one snapshot")
	}
	if got := e.log.NextSeq(); got != 2 {
		t.Errorf("next_seq = %d, want 2 (one event appended)", got)
	}
	if snap.NextSeq != 2 || snap.Tick != e.st.Tick {
		t.Errorf("snapshot next_seq/tick = %d/%d, want %d/%d",
			snap.NextSeq, snap.Tick, e.log.NextSeq(), e.st.Tick)
	}

	select {
	case it := <-got:
		if it.Event == nil || it.Event.Seq != 1 || it.Event.Type != event.TypeChatSpoken {
			t.Errorf("pushed item = %+v, want chat.spoken seq 1", it)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("event never pushed")
	}

	// A clean tick commits nothing: same snapshot pointer, no event.
	e.SubmitLine(nil, "ignored") // nil sink is dropped in drain
	if err := e.Step(); err != nil {
		t.Fatalf("clean Step: %v", err)
	}
	if e.pub.Published() != snap {
		t.Error("clean tick must not republish")
	}
	if e.log.NextSeq() != 2 {
		t.Errorf("clean tick changed next_seq to %d", e.log.NextSeq())
	}

	e.Unsubscribe(sink)
	sink.Close()
}

func TestSaveOncePerDirtyTick(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	if err := persist.Load(testWorld()); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	e := New(testState(), testWorld(), event.New(), persist, 6)
	sink := NewSink(4)
	e.Subscribe("ch_aaa", sink)
	defer func() {
		e.Unsubscribe(sink)
		sink.Close()
	}()

	// Clean tick: no save (the store's own fresh-dirty flag is not
	// the engine's to spend).
	if err := e.Step(); err != nil {
		t.Fatalf("clean Step: %v", err)
	}
	if e.saves != 0 {
		t.Errorf("clean tick saved %d times, want 0", e.saves)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); !os.IsNotExist(err) {
		t.Errorf("state.json exists after clean tick (err=%v)", err)
	}

	// Two dirty ticks: exactly one save each.
	for i := 0; i < 2; i++ {
		e.SubmitLine(sink, "say hi")
		if err := e.Step(); err != nil {
			t.Fatalf("dirty Step %d: %v", i, err)
		}
		if want := i + 1; e.saves != want {
			t.Errorf("after dirty tick %d: saves = %d, want %d", i, e.saves, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Errorf("state.json missing after dirty ticks: %v", err)
	}
}

// TestAccountCreatesRaceWithCommits pins the §4.12.1 concurrency
// model on the production wiring: the engine and the store share ONE
// State, so account writes from a session goroutine (store.Create)
// run against the tick's snapshot copy (BuildSnapshot →
// State.Bindings) and Save's marshal. Under -race this fails if any
// of the three touches Accounts without the state's mutex.
func TestAccountCreatesRaceWithCommits(t *testing.T) {
	dir := t.TempDir()
	persist := store.New(dir)
	world := testWorld()
	if err := persist.Load(world); err != nil {
		t.Fatalf("store Load: %v", err)
	}
	st := persist.State()
	st.Characters["ch_aaa"] = &store.Character{
		ID: "ch_aaa", Name: "alice", Room: "exchange",
		HP: 30, MaxHP: 30, Level: 1,
	}
	eng := New(st, world, event.New(), persist, 1)
	sink := NewSink(128)
	eng.Subscribe("ch_aaa", sink)
	defer func() {
		eng.Unsubscribe(sink)
		sink.Close()
	}()
	go eng.Run()
	deadline := time.Now().Add(2 * time.Second)
	for !eng.started.Load() {
		if time.Now().After(deadline) {
			t.Fatal("Run never started")
		}
		time.Sleep(time.Millisecond)
	}

	// Session goroutines: create accounts in parallel while the tick
	// commits — several bcrypt hashes overlap the submit loop.
	const n = 4
	created := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			created <- persist.Create(fmt.Sprintf("user%02d", i), "password1")
		}(i)
	}
	go func() {
		wg.Wait()
		close(created)
	}()

	// Tick side: dirty commits (say → event → MarkDirty + Save) while
	// the creates land — a few saves overlap the hashes.
	for i := 0; i < 3; i++ {
		eng.SubmitLine(sink, "say hi")
		time.Sleep(20 * time.Millisecond)
	}
	for err := range created {
		if err != nil {
			t.Errorf("Create: %v", err)
		}
	}

	// The binding table also reads through the snapshot.
	src := eng.Source()
	for i := 0; i < n; i++ {
		if _, ok := src.CharacterByAccount(fmt.Sprintf("user%02d", i)); ok {
			t.Errorf("user%02d has no character: must not resolve", i)
		}
	}
	if err := eng.Shutdown(2 * time.Second); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}
