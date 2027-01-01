package content

import (
	"errors"
	"strings"
	"testing"
)

// intPtr is the required-coordinate shape (§7.5 rule 13: x/y present;
// 0 is a legal cell, so absence needs a pointer).
func intPtr(i int) *int { return &i }

// validWorld is a minimal world that passes all thirteen §7.5 rules —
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
				X: intPtr(0), Y: intPtr(0),
				Exits: []Exit{{Direction: North, Target: "gate", State: Announced}},
				Flags: Flags{Safe: true},
			},
			{
				ID: "gate", Name: "The Gate", Realm: "peermoor",
				Kind: KindGate, Description: "d",
				X: intPtr(0), Y: intPtr(1),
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
	// Positive case for all thirteen rules at once: grammar,
	// uniqueness, references, symmetry, flags, reachability from
	// exchange, numbers (factor hp 0), grid (rule 13).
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
		X: intPtr(5), Y: intPtr(5),
		Exits: []Exit{
			{Direction: "up", Target: "exchange", State: "sideways"},
			{Direction: "up", Target: "gate", State: Announced}, // duplicate direction
		},
	})
	w.Chartypes = append(w.Chartypes, Chartype{ID: "z", Name: "", Description: "d"})
	w.Itemtypes = append(w.Itemtypes, Itemtype{ID: "z", Name: "n", Description: ""})
	w.Quests = append(w.Quests, Quest{
		ID: "Bad Id", Name: "", Giver: "factor",
		Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}}, // other fields valid — rules 1 only
	})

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
	assertHas(t, errs, `quest "Bad Id": id is not a valid slug`)
	assertHas(t, errs, `quest "Bad Id": empty name`)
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
	w.Quests = []Quest{
		{ID: "q-dup", Name: "One", Giver: "factor", Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}}},
		{ID: "q-dup", Name: "Two", Giver: "factor", Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}}},
	}

	errs := Validate(w)
	// The duplicate gate shares id (rule 2) and cell (rule 13) with
	// the original: five id duplicates plus one duplicate cell.
	if len(errs) != 6 {
		t.Fatalf("got %d errors, want exactly six: %v", len(errs), errs)
	}
	assertHas(t, errs, `duplicate realm id "peermoor"`)
	assertHas(t, errs, `duplicate room id "gate"`)
	assertHas(t, errs, `rooms "gate" and "gate": duplicate cell (0,1)`)
	assertHas(t, errs, `duplicate chartype id "factor"`)
	assertHas(t, errs, `duplicate itemtype id "brass-token"`)
	assertHas(t, errs, `duplicate quest id "q-dup"`)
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

// M5 Item 0 (M6 extended): a room's static `items` placement is a
// rule-3 reference list — every type must name an existing itemtype,
// and an `in` target must be a ground placement of the same room's
// list whose itemtype is a container. A valid list passes with no
// error; each violation refuses the world at Load.
func TestValidateRule3RoomItems(t *testing.T) {
	withContainer := func(w *World) *World {
		w.Itemtypes = append(w.Itemtypes, Itemtype{
			ID: "chest", Name: "a chest", Description: "d",
			Behaviour: "container", Capacity: 2,
		})
		return w
	}

	t.Run("valid itemtype accepted", func(t *testing.T) {
		w := validWorld()
		w.Rooms[0].Items = []RoomItem{{Type: "brass-token"}}
		if errs := Validate(w); len(errs) != 0 {
			t.Fatalf("valid room items rejected: %v", errs)
		}
	})

	t.Run("unknown itemtype refused", func(t *testing.T) {
		w := validWorld()
		w.Rooms[0].Items = []RoomItem{{Type: "brass-token"}, {Type: "ghost-label"}}
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": item "ghost-label" is not an itemtype`)
	})

	t.Run("container contents accepted", func(t *testing.T) {
		w := withContainer(validWorld())
		w.Rooms[0].Items = []RoomItem{{Type: "chest"}, {Type: "brass-token", In: "chest"}}
		if errs := Validate(w); len(errs) != 0 {
			t.Fatalf("valid container contents rejected: %v", errs)
		}
	})

	t.Run("in target outside the room refused", func(t *testing.T) {
		w := withContainer(validWorld())
		w.Rooms[0].Items = []RoomItem{{Type: "brass-token", In: "chest"}}
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": item "brass-token": in target "chest" is not placed in this room`)
	})

	t.Run("in target must be a ground placement", func(t *testing.T) {
		w := withContainer(validWorld())
		// The only chest entry is itself an in-entry — no ground copy
		// in this room attaches to.
		w.Rooms[0].Items = []RoomItem{{Type: "chest", In: "chest"}}
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": item "chest": in target "chest" is not a ground placement`)
	})

	t.Run("in target must be a container", func(t *testing.T) {
		w := validWorld() // brass-token is a plain itemtype
		w.Rooms[0].Items = []RoomItem{{Type: "brass-token"}, {Type: "brass-token", In: "brass-token"}}
		errs := Validate(w)
		if len(errs) != 1 {
			t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
		}
		assertHas(t, errs, `room "exchange": item "brass-token": in target "brass-token" is not a container`)
	})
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
	// A safe yard, symmetrically wired and reachable: the safe flag
	// is legal on any kind (owner 2027-01-01: safe = pest-free, not
	// a kind restriction — superseding §7.5's exchange/gate-only
	// rule 5; the shipped split is pinned in slice_test).
	w.Rooms[0].Exits = append(w.Rooms[0].Exits, Exit{Direction: South, Target: "yard", State: Announced})
	w.Rooms = append(w.Rooms, Room{
		ID: "yard", Name: "The Yard", Kind: KindWild, Description: "d",
		X: intPtr(0), Y: intPtr(-1), // south of exchange, per the new exit
		Exits: []Exit{{Direction: North, Target: "exchange", State: Announced}},
		Flags: Flags{Safe: true},
	})

	if errs := Validate(w); len(errs) != 0 {
		t.Fatalf("safe wild room: got %d errors, want 0: %v", len(errs), errs)
	}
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
			X: intPtr(5), Y: intPtr(5),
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
			X: intPtr(1), Y: intPtr(0), // east of exchange, per its west exit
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

// Q1b §7.4 price rules: a present price is ≥ 1 and ≥ value (the
// arbitrage guard); absent (0), price == value and price > value are
// accepted. Plain-int optional — 0 reads as absent.
func TestValidateRule7Price(t *testing.T) {
	cases := []struct {
		name    string
		price   int
		value   int
		wantErr string // "" = accepted
	}{
		{"absent", 0, 5, ""},
		{"equal to value", 5, 5, ""},
		{"above value", 10, 5, ""},
		{"below value", 3, 5, `itemtype "brass-token": price 3 must be >= value 5`},
		{"negative", -1, 5, `itemtype "brass-token": price -1 must be >= 1`},
		{"price on value-0", 4, 0, ""}, // never offered (value > 0 rule), but legal
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := validWorld()
			w.Itemtypes[0].Value = tc.value
			w.Itemtypes[0].Price = tc.price
			errs := Validate(w)
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Fatalf("errs = %v, want none", errs)
				}
				return
			}
			if len(errs) != 1 {
				t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
			}
			assertHas(t, errs, tc.wantErr)
		})
	}
}

// C8: a quest giver's chart never fights — ruleNumbers refuses a
// giver with hp > 0 or damage > 0, accepts an hp-0 (absent) giver,
// and leaves a non-giver fighter alone. The shipped givers ride the
// accepted path (TestValidateShippedContent).
func TestValidateRule7GiverNeverFights(t *testing.T) {
	// hp > 0 giver refused (the only error in this world).
	w := validWorld()
	w.Chartypes = append(w.Chartypes,
		Chartype{ID: "brawler", Name: "a brawler", Description: "d", HP: 8})
	w.Quests = []Quest{{
		ID: "q-brawl", Name: "Brawl", Giver: "brawler",
		Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}},
	}}
	errs := Validate(w)
	if len(errs) != 1 {
		t.Fatalf("hp>0 giver: got %d errors, want 1: %v", len(errs), errs)
	}
	assertHas(t, errs, `chartype "brawler": quest giver must have hp 0 and damage 0`)

	// damage > 0 giver refused (hp > 0 keeps rule 7's hp-0 clause
	// out of this world, so the giver check is the only error).
	w = validWorld()
	w.Chartypes = append(w.Chartypes,
		Chartype{ID: "hitter", Name: "a hitter", Description: "d", HP: 5, Damage: 2})
	w.Quests = []Quest{{
		ID: "q-hit", Name: "Hit", Giver: "hitter",
		Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}},
	}}
	errs = Validate(w)
	if len(errs) != 1 {
		t.Fatalf("damage>0 giver: got %d errors, want 1: %v", len(errs), errs)
	}
	assertHas(t, errs, `chartype "hitter": quest giver must have hp 0 and damage 0`)

	// hp 0 (absent) + damage 0 giver accepted: no errors at all.
	w = validWorld()
	w.Quests = []Quest{{
		ID: "q-calm", Name: "Calm", Giver: "factor",
		Steps: []QuestStep{{Kind: StepGoto, Target: "exchange"}},
	}}
	if errs := Validate(w); len(errs) != 0 {
		t.Fatalf("hp0 giver refused: %v", errs)
	}

	// The same fighter is legal while no quest names it as giver.
	w = validWorld()
	w.Chartypes = append(w.Chartypes,
		Chartype{ID: "brawler", Name: "a brawler", Description: "d", HP: 8})
	if errs := Validate(w); len(errs) != 0 {
		t.Fatalf("non-giver fighter refused: %v", errs)
	}
}

func TestValidateRuleOrder(t *testing.T) {
	// One violation per enforced rule (rule 6 contributes three
	// rooms; rule 5 no longer runs — safe flags are legal on any
	// kind); the returned slice must be ordered 1,2,3,4,6…,7.
	w := &World{
		Realms: []Realm{
			{ID: "peermoor", Name: "Peermoor", Blurb: "b"},
			{ID: "peermoor", Name: "Peermoor", Blurb: "b"}, // rule 2
		},
		Rooms: []Room{
			{
				ID: "exchange", Name: "The Exchange", Realm: "peermoor",
				Kind: KindExchange, Description: "d",
				X: intPtr(0), Y: intPtr(0),
				Exits: []Exit{
					{Direction: North, Target: "gate", State: Announced},   // rule 4: no reverse
					{Direction: East, Target: "nowhere", State: Announced}, // rule 3
				},
				Flags: Flags{Safe: true},
			},
			{ID: "gate", Name: "The Gate", Realm: "peermoor", Kind: KindGate, Description: "d", Flags: Flags{Safe: true},
				X: intPtr(0), Y: intPtr(1)},
			{ID: "bad", Name: "Bad", Realm: "peermoor", Kind: "town", Description: "d", // rules 1 + 6
				X: intPtr(2), Y: intPtr(0)},
			{ID: "wild1", Name: "Wild", Realm: "peermoor", Kind: KindRoute, Description: "d", // rules 6 + 13
				Flags: Flags{Safe: true}, X: intPtr(2), Y: intPtr(0)}, // shares bad's cell
			{ID: "lost", Name: "Lost", Realm: "peermoor", Kind: KindWild, Description: "d", // rule 6
				X: intPtr(3), Y: intPtr(0)},
		},
		Itemtypes: []Itemtype{
			{ID: "token", Name: "a token", Description: "d", Value: -1}, // rule 7
		},
	}

	errs := Validate(w)
	// One per enforced rule (rule 6 contributes three rooms) plus
	// rule 13's duplicate cell: 8 + 1.
	if len(errs) != 9 {
		t.Fatalf("got %d errors, want 9: %v", len(errs), errs)
	}
	markers := []string{
		`invalid kind`,       // 1
		`duplicate realm id`, // 2
		`is not a room`,      // 3
		`no reverse exit`,    // 4
		`not reachable`,      // 6
		`must be >= 0`,       // 7
		`duplicate cell`,     // 13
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
 {"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[],"flags":{"safe":true}},
 {"id":"x","name":"X","kind":"town","description":"d","x":1,"y":1,"exits":[]}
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
		X:           intPtr(5), Y: intPtr(5), // off-grid on purpose: the fixture's exit cannot sit adjacent (see rule 13)
		Exits: []Exit{{Direction: North, Target: "gate", State: Announced}},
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

// D4 §7.5 rule 8: room texture — extra keys are non-empty single
// non-direction words with non-empty text; a textured world passes.
func TestValidateRule8RoomTexture(t *testing.T) {
	w := validWorld()
	w.Rooms[0].Extra = map[string]string{"sign": "A painted sign.", "lamp-post": "Iron, lit."}
	w.Rooms[0].Exits[0].Text = "The Gate lies north."
	if errs := Validate(w); len(errs) != 0 {
		t.Fatalf("valid texture refused: %v", errs)
	}

	w = validWorld()
	w.Rooms[0].Extra = map[string]string{"": "x"}
	if errs := Validate(w); !hasErr(errs, "empty extra key") {
		t.Errorf("empty key = %v, want the rule 8 refusal", errs)
	}

	w = validWorld()
	w.Rooms[0].Extra = map[string]string{"two words": "x"}
	if errs := Validate(w); !hasErr(errs, "not a single word") {
		t.Errorf("whitespace key = %v, want the rule 8 refusal", errs)
	}

	w = validWorld()
	w.Rooms[0].Extra = map[string]string{"north": "x"}
	if errs := Validate(w); !hasErr(errs, "direction word") {
		t.Errorf("direction key = %v, want the rule 8 refusal", errs)
	}

	w = validWorld()
	w.Rooms[0].Extra = map[string]string{"sign": ""}
	if errs := Validate(w); !hasErr(errs, "empty text") {
		t.Errorf("empty extra value = %v, want the rule 8 refusal", errs)
	}
}

// D5 §7.5 rule 9: NPC voice caps — ambient cadence/lines, dialogue
// entries/keywords/response; absent fields are silent and valid.
func TestValidateRule9NPCVoice(t *testing.T) {
	valid := func() *World {
		w := validWorld()
		w.Chartypes[0].Ambient = &Ambient{Every: 600, Lines: []string{"tap tap", "…"}}
		w.Chartypes[0].Dialogue = []DialogueEntry{
			{Keywords: []string{"toll"}, Response: "One brass tag."},
			{Keywords: []string{"gate", "north"}, Response: "The Gate lies north."},
		}
		return w
	}
	if errs := Validate(valid()); len(errs) != 0 {
		t.Fatalf("valid voice refused: %v", errs)
	}
	// The bounds themselves are valid.
	w := valid()
	w.Chartypes[0].Ambient.Every = 100
	w.Chartypes[0].Ambient.Lines = []string{strings.Repeat("x", 480)}
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("lower bounds refused: %v", errs)
	}
	w = valid()
	w.Chartypes[0].Ambient.Every = 14400
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("upper every refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"every below", func(w *World) { w.Chartypes[0].Ambient.Every = 99 }, "out of range"},
		{"every above", func(w *World) { w.Chartypes[0].Ambient.Every = 14401 }, "out of range"},
		{"no lines", func(w *World) { w.Chartypes[0].Ambient.Lines = nil }, "want 1..8"},
		{"nine lines", func(w *World) {
			w.Chartypes[0].Ambient.Lines = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
		}, "want 1..8"},
		{"empty line", func(w *World) { w.Chartypes[0].Ambient.Lines = []string{""} }, "ambient line 0: empty"},
		{"newline line", func(w *World) { w.Chartypes[0].Ambient.Lines = []string{"a\nb"} }, "not a single line"},
		{"long line", func(w *World) {
			w.Chartypes[0].Ambient.Lines = []string{strings.Repeat("x", 481)}
		}, "want ≤480"},
		{"no entries", func(w *World) { w.Chartypes[0].Dialogue = []DialogueEntry{} }, "want 1..16"},
		{"seventeen entries", func(w *World) {
			for i := 0; i < 17; i++ {
				w.Chartypes[0].Dialogue = append(w.Chartypes[0].Dialogue,
					DialogueEntry{Keywords: []string{"k"}, Response: "r"})
			}
		}, "want 1..16"},
		{"no keywords", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Response: "r"}}
		}, "want 1..8"},
		{"nine keywords", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{
				Keywords: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"},
				Response: "r",
			}}
		}, "want 1..8"},
		{"empty keyword", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Keywords: []string{""}, Response: "r"}}
		}, "empty keyword"},
		{"whitespace keyword", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Keywords: []string{"two words"}, Response: "r"}}
		}, "whitespace"},
		{"upper keyword", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Keywords: []string{"TOLL"}, Response: "r"}}
		}, "not lower-case"},
		{"duplicate keyword", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{
				{Keywords: []string{"toll"}, Response: "a"},
				{Keywords: []string{"toll"}, Response: "b"},
			}
		}, "duplicate"},
		{"empty response", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Keywords: []string{"toll"}, Response: ""}}
		}, "response 0: empty"},
		{"newline response", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{Keywords: []string{"toll"}, Response: "a\nb"}}
		}, "not a single line"},
		{"long response", func(w *World) {
			w.Chartypes[0].Dialogue = []DialogueEntry{{
				Keywords: []string{"toll"}, Response: strings.Repeat("x", 481),
			}}
		}, "want ≤480"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := valid()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// D6a §7.5 rule 10: item behaviour — closed vocabulary; effect and
// amount ride a consumable only, which requires both.
func TestValidateRule10ItemBehaviour(t *testing.T) {
	consumable := func() *World {
		w := validWorld()
		w.Itemtypes[0].Behaviour = "consumable"
		w.Itemtypes[0].Effect = "hunger"
		w.Itemtypes[0].Amount = 25
		return w
	}
	if errs := Validate(consumable()); len(errs) != 0 {
		t.Fatalf("valid consumable refused: %v", errs)
	}
	for _, behaviour := range []string{"", "plain", "container", "charged"} {
		w := validWorld()
		w.Itemtypes[0].Behaviour = behaviour
		if behaviour == "container" {
			w.Itemtypes[0].Capacity = 1 // D6b: a container must carry capacity
		}
		if behaviour == "charged" { // D6c: charged requires charges + the pair
			w.Itemtypes[0].Charges = 3
			w.Itemtypes[0].Effect = "hp"
			w.Itemtypes[0].Amount = 10
		}
		if errs := Validate(w); len(errs) != 0 {
			t.Errorf("behaviour %q refused: %v", behaviour, errs)
		}
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"bad behaviour", func(w *World) { w.Itemtypes[0].Behaviour = "vending" }, "invalid behaviour"},
		{"effect on container", func(w *World) {
			w.Itemtypes[0].Behaviour = "container"
			w.Itemtypes[0].Effect = "hunger"
		}, "effect only on a consumable"},
		{"amount on plain", func(w *World) { w.Itemtypes[0].Amount = 25 }, "amount only on a consumable"},
		{"consumable without effect", func(w *World) {
			w.Itemtypes[0].Behaviour = "consumable"
			w.Itemtypes[0].Amount = 25
		}, "needs effect hunger|thirst|hp"},
		{"consumable without amount", func(w *World) {
			w.Itemtypes[0].Behaviour = "consumable"
			w.Itemtypes[0].Effect = "hp"
		}, "needs amount"},
		{"bad effect", func(w *World) {
			w.Itemtypes[0].Behaviour = "consumable"
			w.Itemtypes[0].Effect = "stamina"
			w.Itemtypes[0].Amount = 1
		}, "needs effect hunger|thirst|hp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := validWorld()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// D6b §7.5 rule 10 extension: capacity only on a container, and a
// container must carry capacity ≥ 1.
func TestValidateRule10Capacity(t *testing.T) {
	container := func() *World {
		w := validWorld()
		w.Itemtypes[0].Behaviour = "container"
		w.Itemtypes[0].Capacity = 4
		return w
	}
	if errs := Validate(container()); len(errs) != 0 {
		t.Fatalf("valid container refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"container without capacity", func(w *World) {
			w.Itemtypes[0].Behaviour = "container"
		}, "needs capacity ≥ 1"},
		{"container capacity zero", func(w *World) {
			w.Itemtypes[0].Behaviour = "container"
			w.Itemtypes[0].Capacity = 0
		}, "needs capacity ≥ 1"},
		{"container capacity negative", func(w *World) {
			w.Itemtypes[0].Behaviour = "container"
			w.Itemtypes[0].Capacity = -1
		}, "needs capacity ≥ 1"},
		{"capacity on plain", func(w *World) { w.Itemtypes[0].Capacity = 4 }, "capacity only on a container"},
		{"capacity on consumable", func(w *World) {
			w.Itemtypes[0].Behaviour = "consumable"
			w.Itemtypes[0].Effect = "hunger"
			w.Itemtypes[0].Amount = 5
			w.Itemtypes[0].Capacity = 4
		}, "capacity only on a container"},
		{"capacity on charged", func(w *World) {
			w.Itemtypes[0].Behaviour = "charged"
			w.Itemtypes[0].Capacity = 4
		}, "capacity only on a container"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := validWorld()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// D6c §7.5 rule 10 extension: charges only on a charged item, which
// requires charges ≥ 1 plus the same effect/amount pair as a
// consumable.
func TestValidateRule10Charges(t *testing.T) {
	charged := func() *World {
		w := validWorld()
		w.Itemtypes[0].Behaviour = "charged"
		w.Itemtypes[0].Effect = "hp"
		w.Itemtypes[0].Amount = 10
		w.Itemtypes[0].Charges = 3
		return w
	}
	if errs := Validate(charged()); len(errs) != 0 {
		t.Fatalf("valid charged item refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"charged without charges", func(w *World) {
			w.Itemtypes[0].Behaviour = "charged"
			w.Itemtypes[0].Effect = "hp"
			w.Itemtypes[0].Amount = 10
		}, "needs charges ≥ 1"},
		{"charges zero", func(w *World) {
			w.Itemtypes[0].Behaviour = "charged"
			w.Itemtypes[0].Effect = "hp"
			w.Itemtypes[0].Amount = 10
			w.Itemtypes[0].Charges = 0
		}, "needs charges ≥ 1"},
		{"charges on consumable", func(w *World) {
			w.Itemtypes[0].Behaviour = "consumable"
			w.Itemtypes[0].Effect = "hunger"
			w.Itemtypes[0].Amount = 5
			w.Itemtypes[0].Charges = 3
		}, "charges only on a charged item"},
		{"charges on container", func(w *World) {
			w.Itemtypes[0].Behaviour = "container"
			w.Itemtypes[0].Capacity = 2
			w.Itemtypes[0].Charges = 3
		}, "charges only on a charged item"},
		{"charges on plain", func(w *World) { w.Itemtypes[0].Charges = 3 }, "charges only on a charged item"},
		{"charged missing effect", func(w *World) {
			w.Itemtypes[0].Behaviour = "charged"
			w.Itemtypes[0].Amount = 10
			w.Itemtypes[0].Charges = 3
		}, "needs effect hunger|thirst|hp"},
		{"charged missing amount", func(w *World) {
			w.Itemtypes[0].Behaviour = "charged"
			w.Itemtypes[0].Effect = "hp"
			w.Itemtypes[0].Charges = 3
		}, "needs amount"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := validWorld()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// D13a §7.5 rule 10 stacking: stackable, when present, is a bool
// (JSON absent = false). stackable: true on a container or charged
// itemtype is an error — the world is refused (hard-bar, designer
// call). Absent or false on any behaviour is valid; true on plain /
// consumable is valid.
func TestValidateRule10StackableHardBar(t *testing.T) {
	// Valid: stackable on plain (the default behaviour) and consumable.
	w := validWorld()
	w.Itemtypes[0].Stackable = true
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("stackable on plain refused: %v", errs)
	}
	w = validWorld()
	w.Itemtypes[0].Behaviour = "consumable"
	w.Itemtypes[0].Effect = "hunger"
	w.Itemtypes[0].Amount = 25
	w.Itemtypes[0].Stackable = true
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("stackable on consumable refused: %v", errs)
	}

	// Hard-bar: stackable true on container / charged → error.
	w = validWorld()
	w.Itemtypes[0].Behaviour = "container"
	w.Itemtypes[0].Capacity = 2
	w.Itemtypes[0].Stackable = true
	if errs := Validate(w); !hasErr(errs, "stackable not allowed on a container") {
		t.Errorf("stackable container errs = %v, want hard-bar", errs)
	}
	w = validWorld()
	w.Itemtypes[0].Behaviour = "charged"
	w.Itemtypes[0].Effect = "hp"
	w.Itemtypes[0].Amount = 10
	w.Itemtypes[0].Charges = 3
	w.Itemtypes[0].Stackable = true
	if errs := Validate(w); !hasErr(errs, "stackable not allowed on a charged") {
		t.Errorf("stackable charged errs = %v, want hard-bar", errs)
	}

	// Absent / false on every behaviour stays valid.
	for _, behaviour := range []string{"", "plain", "container", "charged"} {
		w := validWorld()
		w.Itemtypes[0].Behaviour = behaviour
		w.Itemtypes[0].Stackable = false
		if behaviour == "container" {
			w.Itemtypes[0].Capacity = 1
		}
		if behaviour == "charged" {
			w.Itemtypes[0].Charges = 3
			w.Itemtypes[0].Effect = "hp"
			w.Itemtypes[0].Amount = 10
		}
		if errs := Validate(w); len(errs) != 0 {
			t.Errorf("stackable false on %q refused: %v", behaviour, errs)
		}
	}
}

// D7a §7.5 rule 11: doors — name non-empty single-line ≤ 480 bytes,
// announced exits only, symmetric across the link.
func TestValidateRule11Doors(t *testing.T) {
	doored := func() *World {
		w := validWorld()
		w.Rooms[0].Exits[0].Door = &Door{Name: "oak door"} // exchange north
		w.Rooms[1].Exits[0].Door = &Door{Name: "oak door"} // gate south
		return w
	}
	if errs := Validate(doored()); len(errs) != 0 {
		t.Fatalf("valid doors refused: %v", errs)
	}
	// Names may differ per side.
	w := doored()
	w.Rooms[1].Exits[0].Door = &Door{Name: "the garden door"}
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("differing names refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"door on withheld exit", func(w *World) {
			w.Rooms[0].Exits[0].State = Withdrawn
			w.Rooms[1].Exits[0].Door = nil // avoid the asymmetry error too
		}, "door on a withheld exit"},
		{"asymmetric door", func(w *World) {
			w.Rooms[1].Exits[0].Door = nil
		}, "must be symmetric"},
		{"empty name", func(w *World) {
			w.Rooms[0].Exits[0].Door = &Door{Name: ""}
			w.Rooms[1].Exits[0].Door = &Door{Name: ""}
		}, "door name: empty"},
		{"newline name", func(w *World) {
			w.Rooms[0].Exits[0].Door = &Door{Name: "oak\ndoor"}
			w.Rooms[1].Exits[0].Door = &Door{Name: "oak\ndoor"}
		}, "not a single line"},
		{"long name", func(w *World) {
			long := strings.Repeat("x", 481)
			w.Rooms[0].Exits[0].Door = &Door{Name: long}
			w.Rooms[1].Exits[0].Door = &Door{Name: long}
		}, "want ≤480"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doored() // the door base — each case mutates one rule-11 property
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// D7b §7.5 rule 11 extension: door.key — an existing itemtype slug,
// the same key on both sides of the link.
func TestValidateRule11DoorKey(t *testing.T) {
	keyed := func() *World {
		w := validWorld()
		w.Rooms[0].Exits[0].Door = &Door{Name: "oak door", Key: "brass-token"}
		w.Rooms[1].Exits[0].Door = &Door{Name: "oak door", Key: "brass-token"}
		return w
	}
	if errs := Validate(keyed()); len(errs) != 0 {
		t.Fatalf("valid keyed doors refused: %v", errs)
	}
	// A door without a key is fine (not lockable).
	w := validWorld()
	w.Rooms[0].Exits[0].Door = &Door{Name: "oak door"}
	w.Rooms[1].Exits[0].Door = &Door{Name: "oak door"}
	if errs := Validate(w); len(errs) != 0 {
		t.Errorf("keyless doors refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"unknown key", func(w *World) {
			w.Rooms[0].Exits[0].Door = &Door{Name: "oak door", Key: "no-such-item"}
			w.Rooms[1].Exits[0].Door = &Door{Name: "oak door", Key: "no-such-item"}
		}, "is not an itemtype"},
		{"asymmetric keys", func(w *World) {
			w.Rooms[0].Exits[0].Door = &Door{Name: "oak door", Key: "brass-token"}
			w.Rooms[1].Exits[0].Door = &Door{Name: "oak door", Key: "rusty-key"}
		}, "keys must be symmetric"},
		{"key on one side", func(w *World) {
			w.Rooms[0].Exits[0].Door = &Door{Name: "oak door", Key: "brass-token"}
			w.Rooms[1].Exits[0].Door = &Door{Name: "oak door"}
		}, "keys must be symmetric"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := validWorld()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// Q3b §7.5 rule 12: quest structure — giver reference, non-empty
// steps, the closed kind vocabulary, per-kind target references,
// count ≥ 1 on kill/acquire only, reward marks ≥ 1 when present.
// (Id slug, uniqueness and name are rules 1 and 2; unknown keys and
// the repeatable bool are decode-time §7.1.)
func TestValidateRule12Quests(t *testing.T) {
	// The positive base: one full quest (§9.2 example shape) plus a
	// minimal one — no reward, no count, repeatable absent.
	questWorld := func() *World {
		w := validWorld()
		w.Quests = []Quest{
			{
				ID: "q-depot-haul", Name: "A Haul for the Depot", Giver: "factor",
				Steps: []QuestStep{
					{Kind: StepGoto, Target: "exchange"},
					{Kind: StepKill, Target: "factor", Count: intPtr(2)},
					{Kind: StepAcquire, Target: "brass-token"},
					{Kind: StepTalk, Target: "factor"},
				},
				Reward: &QuestReward{Marks: 120},
			},
			{
				ID: "q-minimal", Name: "Minimal", Giver: "factor",
				Steps: []QuestStep{{Kind: StepAcquire, Target: "brass-token"}},
			},
		}
		return w
	}
	if errs := Validate(questWorld()); len(errs) != 0 {
		t.Fatalf("valid quests refused: %v", errs)
	}

	cases := []struct {
		name   string
		mutate func(*World)
		want   string
	}{
		{"giver not a chartype", func(w *World) {
			w.Quests[0].Giver = "ghost"
		}, `giver "ghost" is not a chartype`},
		{"empty steps", func(w *World) {
			w.Quests[0].Steps = nil
		}, `steps must be a non-empty array`},
		{"invalid kind", func(w *World) {
			w.Quests[0].Steps[0].Kind = "deliver"
		}, `invalid kind "deliver"`},
		{"goto target not a room", func(w *World) {
			w.Quests[0].Steps[0].Target = "nowhere"
		}, `target "nowhere" is not a room`},
		{"kill target not a chartype", func(w *World) {
			w.Quests[0].Steps[1].Target = "ghost"
		}, `target "ghost" is not a chartype`},
		{"acquire target not an itemtype", func(w *World) {
			w.Quests[0].Steps[2].Target = "ghost"
		}, `target "ghost" is not an itemtype`},
		{"talk target not a chartype", func(w *World) {
			w.Quests[0].Steps[3].Target = "ghost"
		}, `target "ghost" is not a chartype`},
		{"count on goto", func(w *World) {
			w.Quests[0].Steps[0].Count = intPtr(1)
		}, `count only on kill or acquire`},
		{"count on talk", func(w *World) {
			w.Quests[0].Steps[3].Count = intPtr(1)
		}, `count only on kill or acquire`},
		{"count zero", func(w *World) {
			w.Quests[0].Steps[1].Count = intPtr(0)
		}, `count 0 must be >= 1`},
		{"count negative", func(w *World) {
			w.Quests[0].Steps[1].Count = intPtr(-1)
		}, `count -1 must be >= 1`},
		{"reward marks zero", func(w *World) {
			w.Quests[0].Reward.Marks = 0
		}, `reward marks 0 must be >= 1`},
		{"reward marks negative", func(w *World) {
			w.Quests[0].Reward.Marks = -5
		}, `reward marks -5 must be >= 1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := questWorld()
			tc.mutate(w)
			if errs := Validate(w); !hasErr(errs, tc.want) {
				t.Errorf("errs = %v, want one containing %q", errs, tc.want)
			}
		})
	}
}

// GATE 1 A §7.5 rule 13 (browser-hud.md §4): x/y present on every
// room, one room per cell, every exit's target on the adjacent cell
// per expansion-plan §1 rule 4 (north y+1, south y−1, east x+1,
// west x−1). Failing cases live here: Load runs Validate before the
// engine starts, so a grid violation refuses boot, not a serve path.
func TestValidateRule13Grid(t *testing.T) {
	t.Run("missing x", func(t *testing.T) {
		w := validWorld()
		w.Rooms[0].X = nil
		assertHas(t, Validate(w), `room "exchange": missing x`)
	})
	t.Run("missing y", func(t *testing.T) {
		w := validWorld()
		w.Rooms[1].Y = nil
		assertHas(t, Validate(w), `room "gate": missing y`)
	})
	t.Run("zero is a legal cell", func(t *testing.T) {
		// (0,0) is the Exchange's own cell: absence must never be
		// confused with the value 0.
		w := validWorld()
		w.Rooms[0].X, w.Rooms[0].Y = intPtr(0), intPtr(0)
		if errs := Validate(w); len(errs) != 0 {
			t.Fatalf("exchange at (0,0) refused: %v", errs)
		}
	})
	t.Run("duplicate cell", func(t *testing.T) {
		w := validWorld()
		w.Rooms = append(w.Rooms, Room{
			ID: "clone", Name: "The Clone", Kind: KindWild, Description: "d",
			X: intPtr(0), Y: intPtr(1), // gate's cell
		})
		assertHas(t, Validate(w), `rooms "gate" and "clone": duplicate cell (0,1)`)
	})

	// The rule-4 math per direction: the target on the demanded cell
	// is accepted; the same direction with the target one cell further
	// off (or diagonal) is refused.
	cases := []struct {
		dir   Direction
		gate  [2]int // gate's cell, exchange fixed at (0,0)
		valid bool
	}{
		{North, [2]int{0, 1}, true},
		{South, [2]int{0, -1}, true},
		{East, [2]int{1, 0}, true},
		{West, [2]int{-1, 0}, true},
		{North, [2]int{0, 2}, false}, // y+2, not y+1
		{South, [2]int{0, -2}, false},
		{East, [2]int{2, 0}, false},
		{West, [2]int{-2, 0}, false},
		{North, [2]int{1, 1}, false}, // diagonal
	}
	for _, tc := range cases {
		name := string(tc.dir)
		if tc.valid {
			name += " adjacent"
		} else {
			name += " off cell"
		}
		t.Run(name, func(t *testing.T) {
			w := validWorld()
			w.Rooms[0].Exits = []Exit{{Direction: tc.dir, Target: "gate", State: Announced}}
			w.Rooms[1].Exits = []Exit{{Direction: opposite(tc.dir), Target: "exchange", State: Announced}}
			w.Rooms[1].X, w.Rooms[1].Y = intPtr(tc.gate[0]), intPtr(tc.gate[1])
			errs := Validate(w)
			if tc.valid {
				if len(errs) != 0 {
					t.Fatalf("adjacent %s refused: %v", tc.dir, errs)
				}
				return
			}
			assertHas(t, errs, `exit "`+string(tc.dir)+`" to "gate": target not adjacent`)
		})
	}
}

// A missing coordinate refuses Load as a ValidationError (rule 13(a)
// through the Load gate), and a non-integer coordinate refuses at
// decode — x/y are integers (§7.2), so 1.5 never reaches Validate.
func TestLoadRefusesBadCoords(t *testing.T) {
	t.Run("missing y", func(t *testing.T) {
		dir := writeContent(t, map[string]string{
			"rooms.json": `[
 {"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[],"flags":{"safe":true}},
 {"id":"gate","name":"The Gate","kind":"gate","description":"d","x":0,"exits":[],"flags":{"safe":true}}
]`,
		})
		_, err := Load(dir)
		if err == nil {
			t.Fatal("room without y: Load succeeded, want refusal")
		}
		var ve ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("error type = %T, want ValidationError", err)
		}
		assertHas(t, ve.Errs, `room "gate": missing y`)
	})
	t.Run("non-integer x", func(t *testing.T) {
		dir := writeContent(t, map[string]string{
			"rooms.json": `[{"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":1.5,"y":0,"exits":[],"flags":{"safe":true}}]`,
		})
		_, err := Load(dir)
		if err == nil {
			t.Fatal("fractional x: Load succeeded, want a decode refusal")
		}
		if !strings.Contains(err.Error(), "cannot unmarshal") {
			t.Errorf("Load = %v, want a json unmarshal refusal", err)
		}
	})
}
