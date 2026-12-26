package content

import (
	"errors"
	"strings"
	"testing"
)

// validWorld is a minimal world that passes all seven §7.5 rules —
// the positive case for every rule.
func validWorld() *World {
	return &World{
		Realms: []Realm{
			{ID: "peermoor", Name: "Peermoor", Blurb: "the lattice"},
		},
		Rooms: []Room{
			{
				ID: "exchange", Name: "The Exchange", Realm: "peermoor",
				Kind: KindExchange, Description: "d",
				Exits: []Exit{{Direction: North, Target: "gate", State: Announced}},
				Flags: Flags{Safe: true},
			},
			{
				ID: "gate", Name: "The Gate", Realm: "peermoor",
				Kind: KindGate, Description: "d",
				Exits: []Exit{{Direction: South, Target: "exchange", State: Announced}},
				Flags: Flags{Safe: true},
			},
		},
		Chartypes: []Chartype{
			{ID: "factor", Name: "the broker", Description: "d", Room: "exchange"}, // hp 0 legal: not aggressive, damage 0
		},
		Itemtypes: []Itemtype{
			{ID: "brass-token", Name: "a brass token", Description: "d", Value: 5},
		},
	}
}

func hasErr(errs []error, substr string) bool {
	for _, err := range errs {
		if strings.Contains(err.Error(), substr) {
			return true
		}
	}
	return false
}

func assertHas(t *testing.T, errs []error, substr string) {
	t.Helper()
	if !hasErr(errs, substr) {
		var all []string
		for _, err := range errs {
			all = append(all, err.Error())
		}
		t.Errorf("no error containing %q in:\n%s", substr, strings.Join(all, "\n"))
	}
}

func TestValidateAcceptsValidWorld(t *testing.T) {
	// Positive case for all seven rules at once: grammar, uniqueness,
	// references, symmetry, flags, reachability from exchange,
	// numbers (factor hp 0).
	if errs := Validate(validWorld()); len(errs) != 0 {
		t.Fatalf("valid world rejected: %v", errs)
	}
}

func TestValidateShippedContent(t *testing.T) {
	w := loadWorld(t) // Load already validates; this pins Validate itself
	if errs := Validate(w); len(errs) != 0 {
		t.Fatalf("shipped content/ rejected: %v", errs)
	}
}

func TestValidateRule1Grammar(t *testing.T) {
	w := validWorld()
	w.Realms = append(w.Realms, Realm{ID: "Bad Id", Name: ""})     // bad slug + empty name
	w.Realms = append(w.Realms, Realm{ID: "other", Name: "Other"}) // empty blurb is exempt
	w.Rooms = append(w.Rooms, Room{
		ID: "x", Name: "", Kind: "town", Description: "",
		Exits: []Exit{
			{Direction: "up", Target: "exchange", State: "sideways"},
			{Direction: "up", Target: "gate", State: Announced}, // duplicate direction
		},
	})
	w.Chartypes = append(w.Chartypes, Chartype{ID: "z", Name: "", Description: "d"})
	w.Itemtypes = append(w.Itemtypes, Itemtype{ID: "z", Name: "n", Description: ""})

	errs := Validate(w)
	assertHas(t, errs, `realm "Bad Id": id is not a valid slug`)
	assertHas(t, errs, `realm "Bad Id": empty name`)
	assertHas(t, errs, `room "x": empty name`)
	assertHas(t, errs, `room "x": empty description`)
	assertHas(t, errs, `room "x": invalid kind "town"`)
	assertHas(t, errs, `room "x": exit with invalid direction "up"`)
	assertHas(t, errs, `room "x": exit "up": invalid state "sideways"`)
	assertHas(t, errs, `room "x": duplicate exit direction "up"`)
	assertHas(t, errs, `chartype "z": empty name`)
	assertHas(t, errs, `itemtype "z": empty description`)
	if hasErr(errs, "other") {
		t.Error("empty realm blurb must be exempt (§7.5 rule 1)")
	}
}

func TestValidateRule2Uniqueness(t *testing.T) {
	w := validWorld()
	w.Realms = append(w.Realms, w.Realms[0])
	w.Rooms = append(w.Rooms, w.Rooms[1])
	w.Chartypes = append(w.Chartypes, w.Chartypes[0])
	w.Itemtypes = append(w.Itemtypes, w.Itemtypes[0])

	errs := Validate(w)
	if len(errs) != 4 {
		t.Fatalf("got %d errors, want exactly the four duplicates: %v", len(errs), errs)
	}
	assertHas(t, errs, `duplicate realm id "peermoor"`)
	assertHas(t, errs, `duplicate room id "gate"`)
	assertHas(t, errs, `duplicate chartype id "factor"`)
	assertHas(t, errs, `duplicate itemtype id "brass-token"`)
}

func TestValidateRule3References(t *testing.T) {
	w := validWorld()
	w.Rooms[0].Realm = "ghost"
	w.Rooms[0].Exits = append(w.Rooms[0].Exits, Exit{Direction: East, Target: "nowhere", State: Announced})
	w.Chartypes[0].Drops = []string{"nope"}
	w.Chartypes[0].Room = "gone"
	w.Chartypes[0].Schedule = []string{"phantom"}

	errs := Validate(w)
	if len(errs) != 6 {
		t.Fatalf("got %d errors, want 6: %v", len(errs), errs)
	}
	assertHas(t, errs, `room "exchange": realm "ghost" is not a realm`)
	assertHas(t, errs, `room "exchange": exit "east": target "nowhere" is not a room`)
	assertHas(t, errs, `chartype "factor": drop "nope" is not an itemtype`)
	assertHas(t, errs, `chartype "factor": room "gone" is not a room`)
	assertHas(t, errs, `chartype "factor": schedule entry "phantom" is not a room`)
	// §4.15.3: the spawn must start the loop (room set + schedule).
	assertHas(t, errs, `chartype "factor": room "gone" must be schedule[0] "phantom"`)
}

func TestValidateRule4Symmetry(t *testing.T) {
	t.Run("missing reverse", func(t *testing.T) {
		w := validWorld()
		w.Rooms[1].Exits = nil // gate loses its way back
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": exit "north" to "gate": no reverse exit "south" back to "exchange" with state "announced"`)
	})

	t.Run("state mismatch", func(t *testing.T) {
		w := validWorld()
		w.Rooms[1].Exits = []Exit{{Direction: South, Target: "exchange", State: Withdrawn}}
		errs := Validate(w)
		// Both sides of the asymmetric pair report the mismatch.
		if len(errs) != 2 {
			t.Fatalf("got %d errors, want 2: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": exit "north" to "gate": no reverse exit "south" back to "exchange" with state "announced"`)
		assertHas(t, errs, `room "gate": exit "south" to "exchange": no reverse exit "north" back to "gate" with state "withdrawn"`)
	})
}

func TestValidateRule5Flags(t *testing.T) {
	w := validWorld()
	// A safe yard, symmetrically wired and reachable, so the only
	// error is the flag itself.
	w.Rooms[0].Exits = append(w.Rooms[0].Exits, Exit{Direction: South, Target: "yard", State: Announced})
	w.Rooms = append(w.Rooms, Room{
		ID: "yard", Name: "The Yard", Kind: KindWild, Description: "d",
		Exits: []Exit{{Direction: North, Target: "exchange", State: Announced}},
		Flags: Flags{Safe: true},
	})

	errs := Validate(w)
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	assertHas(t, errs, `room "yard": safe flag on kind "wild"`)
}

func TestValidateRule6Reachability(t *testing.T) {
	t.Run("no exchange room", func(t *testing.T) {
		w := validWorld()
		w.Rooms = nil
		w.Chartypes = nil // factor's room reference would be its own error
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		if errs[0].Error() != `no room with id "exchange"` {
			t.Errorf("error = %q", errs[0])
		}
	})

	t.Run("disconnected room", func(t *testing.T) {
		w := validWorld()
		w.Rooms = append(w.Rooms, Room{
			ID: "lost", Name: "The Lost", Kind: KindWild, Description: "d",
		})
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "lost" is not reachable from "exchange" over announced exits`)
	})

	t.Run("behind withdrawn link only", func(t *testing.T) {
		w := validWorld()
		w.Rooms[0].Exits = append(w.Rooms[0].Exits, Exit{Direction: East, Target: "vault", State: Withdrawn})
		w.Rooms = append(w.Rooms, Room{
			ID: "vault", Name: "The Vault", Kind: KindWild, Description: "d",
			Exits: []Exit{{Direction: West, Target: "exchange", State: Withdrawn}},
		})
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "vault" is not reachable from "exchange" over announced exits`)
	})
}

func TestValidateRule7Numbers(t *testing.T) {
	w := validWorld()
	w.Itemtypes[0].Value = -1
	w.Chartypes = append(w.Chartypes,
		Chartype{ID: "neg-hp", Name: "n", Description: "d", HP: -1},
		Chartype{ID: "zero-agg", Name: "n", Description: "d", HP: 0, Aggressive: true},
		Chartype{ID: "zero-dmg", Name: "n", Description: "d", HP: 0, Damage: 1},
		Chartype{ID: "neg-dmg", Name: "n", Description: "d", HP: 1, Damage: -1},
		Chartype{ID: "neg-xp", Name: "n", Description: "d", XP: -1},
		Chartype{ID: "neg-respawn", Name: "n", Description: "d", Respawn: -1},
	)

	errs := Validate(w)
	if len(errs) != 7 {
		t.Fatalf("got %d errors, want 7: %v", len(errs), errs)
	}
	assertHas(t, errs, `itemtype "brass-token": value -1 must be >= 0`)
	assertHas(t, errs, `chartype "neg-hp": hp -1 must be >= 0`)
	assertHas(t, errs, `chartype "zero-agg": hp 0 is only allowed when aggressive is false and damage is 0`)
	assertHas(t, errs, `chartype "zero-dmg": hp 0 is only allowed when aggressive is false and damage is 0`)
	assertHas(t, errs, `chartype "neg-dmg": damage -1 must be >= 0`)
	assertHas(t, errs, `chartype "neg-xp": xp -1 must be >= 0`)
	assertHas(t, errs, `chartype "neg-respawn": respawn -1 must be >= 0`)
}

func TestValidateRuleOrder(t *testing.T) {
	// One violation per rule (rule 6 contributes three rooms); the
	// returned slice must be ordered 1,2,3,4,5,6…,7.
	w := &World{
		Realms: []Realm{
			{ID: "peermoor", Name: "Peermoor", Blurb: "b"},
			{ID: "peermoor", Name: "Peermoor", Blurb: "b"}, // rule 2
		},
		Rooms: []Room{
			{
				ID: "exchange", Name: "The Exchange", Realm: "peermoor",
				Kind: KindExchange, Description: "d",
				Exits: []Exit{
					{Direction: North, Target: "gate", State: Announced},   // rule 4: no reverse
					{Direction: East, Target: "nowhere", State: Announced}, // rule 3
				},
				Flags: Flags{Safe: true},
			},
			{ID: "gate", Name: "The Gate", Realm: "peermoor", Kind: KindGate, Description: "d", Flags: Flags{Safe: true}},
			{ID: "bad", Name: "Bad", Realm: "peermoor", Kind: "town", Description: "d"}, // rules 1 + 6
			{ID: "wild1", Name: "Wild", Realm: "peermoor", Kind: KindRoute, Description: "d", // rules 5 + 6
				Flags: Flags{Safe: true}},
			{ID: "lost", Name: "Lost", Realm: "peermoor", Kind: KindWild, Description: "d"}, // rule 6
		},
		Itemtypes: []Itemtype{
			{ID: "token", Name: "a token", Description: "d", Value: -1}, // rule 7
		},
	}

	errs := Validate(w)
	if len(errs) != 9 {
		t.Fatalf("got %d errors, want 9: %v", len(errs), errs)
	}
	markers := []string{
		`invalid kind`,       // 1
		`duplicate realm id`, // 2
		`is not a room`,      // 3
		`no reverse exit`,    // 4
		`safe flag on kind`,  // 5
		`not reachable`,      // 6
		`must be >= 0`,       // 7
	}
	last := -1
	for _, m := range markers {
		idx := -1
		for i, err := range errs {
			if strings.Contains(err.Error(), m) {
				idx = i
				break
			}
		}
		if idx < 0 {
			t.Fatalf("no error containing %q in:\n%v", m, errs)
		}
		if idx <= last {
			t.Fatalf("marker %q at index %d, after earlier rule at %d — wrong order:\n%v", m, idx, last, errs)
		}
		last = idx
	}
}

func TestLoadRefusesBrokenWorld(t *testing.T) {
	dir := writeContent(t, map[string]string{
		"rooms.json": `[
 {"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","exits":[],"flags":{"safe":true}},
 {"id":"x","name":"X","kind":"town","description":"d","exits":[]}
]`,
		"itemtypes.json": `[{"id":"t","name":"t","description":"d","value":-1}]`,
	})

	w, err := Load(dir)
	if err == nil {
		t.Fatal("broken world: Load succeeded, want error")
	}
	if w != nil {
		t.Errorf("World = %v, want nil on validation failure", w)
	}

	var ve ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error type = %T, want ValidationError", err)
	}
	if len(ve.Errs) != 3 {
		t.Errorf("Errs = %d, want 3: %v", len(ve.Errs), ve.Errs)
	}

	// The full list travels in the message, one error per line —
	// task 017 prints it as-is.
	lines := strings.Split(err.Error(), "\n")
	want := []string{
		`room "x": invalid kind "town"`,
		`room "x" is not reachable from "exchange" over announced exits`,
		`itemtype "t": value -1 must be >= 0`,
	}
	if len(lines) != len(want) {
		t.Fatalf("message lines = %d, want %d:\n%s", len(lines), len(want), err)
	}
	for i, wnt := range want {
		if lines[i] != wnt {
			t.Errorf("line %d = %q, want %q", i, lines[i], wnt)
		}
	}
}

// §4.15.3: a schedule whose consecutive pairs (incl. the wrap) follow
// announced exits is accepted.
func TestValidateRule3ScheduleAccepted(t *testing.T) {
	w := validWorld()
	w.Chartypes[0].Room = "exchange"
	w.Chartypes[0].Schedule = []string{"exchange", "gate"}
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("valid patrol refused: %v", errs)
	}
}

// A non-adjacent pair without an announced exit is refused — both the
// broken step and the wrap; the valid step is not flagged.
func TestValidateRule3SchedulePair(t *testing.T) {
	w := validWorld()
	w.Rooms = append(w.Rooms, Room{
		ID: "yard", Name: "The Yard", Realm: "peermoor", Kind: KindWild,
		Description: "d",
		Exits:       []Exit{{Direction: North, Target: "gate", State: Announced}},
	})
	w.Chartypes[0].Room = "exchange"
	w.Chartypes[0].Schedule = []string{"exchange", "gate", "yard"}

	errs := Validate(w)
	assertHas(t, errs, `chartype "factor": schedule step "gate" → "yard" has no announced exit`)
	assertHas(t, errs, `chartype "factor": schedule step "yard" → "exchange" has no announced exit`)
	if hasErr(errs, `schedule step "exchange" → "gate"`) {
		t.Errorf("the connected step was flagged: %v", errs)
	}
}

// The spawn starts the loop: room must equal schedule[0].
func TestValidateRule3ScheduleSpawn(t *testing.T) {
	w := validWorld()
	w.Chartypes[0].Room = "gate"
	w.Chartypes[0].Schedule = []string{"exchange", "gate"}
	errs := Validate(w)
	assertHas(t, errs, `chartype "factor": room "gate" must be schedule[0] "exchange"`)
}
