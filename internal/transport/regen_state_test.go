package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
)

// TestWSStateFrameOnSilentHeal pins task 142's HUD path end to end:
// a passive regen heal changes HP with no event and no line, and the
// browser still receives a state frame carrying the new HP — the
// engine's Item.StateOnly wake drives the existing §6.2 recheck in
// drainWS (no new event type). The engine loop is NOT started: the
// test drives Step directly — the deterministic logical-tick pattern,
// no sleeps.
func TestWSStateFrameOnSilentHeal(t *testing.T) {
	st := newStubStore()
	st.accounts["alice"] = "secret"
	state := testState()
	alice := addCharacter(state, "ch_alice", "alice", "gate")
	alice.HP = 25 // MaxHP 30; gate is safe → the first heal is +3

	// One construction path (§4.4), loop not running.
	eng := engine.New(state, testWorld(), event.New(), nil, 1)
	s := New(st, eng)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	conn := dialWS(t, ts)
	sendFrame(t, conn, map[string]any{"kind": "login", "name": "alice", "password": "secret"})

	// Inline login (no loop): welcome → lines → state → map, and no
	// session.connected event — the inline Connect drops it (§4.1).
	if w := readFrame(t, conn); w["kind"] != "welcome" {
		t.Fatalf("first frame = %v, want welcome", w)
	}
	if l := readFrame(t, conn); l["kind"] != "lines" {
		t.Fatalf("second frame = %v, want lines", l)
	}
	first := readFrame(t, conn)
	wantKind(t, first, "state")
	if first["hp"] != float64(25) {
		t.Fatalf("connect state hp = %v, want 25", first["hp"])
	}
	if m := readFrame(t, conn); m["kind"] != "map" {
		t.Fatalf("fourth frame = %v, want map", m)
	}

	// Drive 101 logical ticks: the regen clock starts at tick 0, the
	// first heal lands on tick 100 (the 10 s out-of-combat window),
	// gate is safe → +3 → 28. Nothing else emits in these ticks, so
	// the next frame can only be the wake-driven state resend.
	for i := 0; i < 101; i++ {
		if err := eng.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
	heal := readFrame(t, conn)
	wantKind(t, heal, "state")
	if heal["hp"] != float64(28) || heal["max_hp"] != float64(30) {
		t.Errorf("resent state hp/max = %v/%v, want 28/30 (HP-only change, no event)",
			heal["hp"], heal["max_hp"])
	}
	if heal["room"] != "gate" {
		t.Errorf("resent state room = %v, want gate", heal["room"])
	}
}
