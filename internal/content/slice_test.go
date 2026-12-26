package content

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// contentDir is the authored slice data at the repo root.
var contentDir = filepath.Join("..", "..", "content")

func loadWorld(t *testing.T) *World {
	t.Helper()
	w, err := Load(contentDir)
	if err != nil {
		t.Fatalf("Load(%q): %v", contentDir, err)
	}
	return w
}

// roomIndex maps room id -> room.
func roomIndex(w *World) map[string]Room {
	m := make(map[string]Room, len(w.Rooms))
	for _, r := range w.Rooms {
		m[r.ID] = r
	}
	return m
}

func TestSliceLoad(t *testing.T) {
	w := loadWorld(t)

	if len(w.Realms) != 1 || w.Realms[0].ID != "peermoor" {
		t.Errorf("realms = %+v, want exactly realm peermoor", w.Realms)
	}
	if len(w.Rooms) != 16 {
		t.Errorf("len(Rooms) = %d, want 16", len(w.Rooms))
	}
	if len(w.Chartypes) != 7 {
		t.Errorf("len(Chartypes) = %d, want 7", len(w.Chartypes))
	}
	if len(w.Itemtypes) != 3 {
		t.Errorf("len(Itemtypes) = %d, want 3", len(w.Itemtypes))
	}
	wantItems := map[string]bool{"brass-token": true, "prefix": true, "jumper": true}
	for _, it := range w.Itemtypes {
		if !wantItems[it.ID] {
			t.Errorf("unexpected itemtype %q", it.ID)
		}
	}

	// All ids are valid slugs (§1.3).
	for _, r := range w.Realms {
		if !ValidSlug(r.ID) {
			t.Errorf("realm id %q: invalid slug", r.ID)
		}
	}
	for _, r := range w.Rooms {
		if !ValidSlug(r.ID) {
			t.Errorf("room id %q: invalid slug", r.ID)
		}
	}
	for _, c := range w.Chartypes {
		if !ValidSlug(c.ID) {
			t.Errorf("chartype id %q: invalid slug", c.ID)
		}
	}
	for _, it := range w.Itemtypes {
		if !ValidSlug(it.ID) {
			t.Errorf("itemtype id %q: invalid slug", it.ID)
		}
	}

	// Expected cast and item ids (§1.4 + area 5 §1.8 + area 6 §1.9).
	wantChartypes := map[string]bool{
		"factor": true, "road-tramp": true, "toll-taker": true,
		"traceroute": true, "flapper": true,
		"cage-hand": true, "hot-aisle-crawler": true,
	}
	for _, c := range w.Chartypes {
		if !wantChartypes[c.ID] {
			t.Errorf("unexpected chartype %q", c.ID)
		}
	}
}

func TestSliceExitsResolve(t *testing.T) {
	w := loadWorld(t)
	rooms := roomIndex(w)

	if len(rooms) != len(w.Rooms) {
		t.Fatalf("duplicate room ids in content data")
	}

	validDirs := map[Direction]bool{North: true, South: true, East: true, West: true}
	for _, r := range w.Rooms {
		if len(r.Exits) == 0 {
			t.Errorf("room %q: no exits", r.ID)
		}
		for _, e := range r.Exits {
			if !validDirs[e.Direction] {
				t.Errorf("room %q: invalid direction %q", r.ID, e.Direction)
			}
			if e.State != Announced {
				t.Errorf("room %q exit %s: state %q, slice ships all announced", r.ID, e.Direction, e.State)
			}
			target, ok := rooms[e.Target]
			if !ok {
				t.Errorf("room %q exit %s: target %q does not resolve", r.ID, e.Direction, e.Target)
				continue
			}
			// §1.3: all links in the slice are two-way.
			if !hasExit(target, reverse(e.Direction), r.ID) {
				t.Errorf("room %q exit %s -> %q: no reverse %s exit back", r.ID, e.Direction, e.Target, reverse(e.Direction))
			}
		}
	}
}

func hasExit(r Room, dir Direction, target string) bool {
	for _, e := range r.Exits {
		if e.Direction == dir && e.Target == target && e.State == Announced {
			return true
		}
	}
	return false
}

func reverse(d Direction) Direction {
	switch d {
	case North:
		return South
	case South:
		return North
	case East:
		return West
	case West:
		return East
	}
	return ""
}

func TestSliceExchangeReachable(t *testing.T) {
	w := loadWorld(t)
	rooms := roomIndex(w)

	for _, start := range w.Rooms {
		if !reachable(rooms, start.ID, "exchange") {
			t.Errorf("room %q cannot reach exchange", start.ID)
		}
	}
}

// reachable walks announced exits from start to goal.
func reachable(rooms map[string]Room, start, goal string) bool {
	if start == goal {
		return true
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, e := range rooms[id].Exits {
			if e.State != Announced || seen[e.Target] {
				continue
			}
			if e.Target == goal {
				return true
			}
			seen[e.Target] = true
			queue = append(queue, e.Target)
		}
	}
	return false
}

func TestSliceFlagsAndRealms(t *testing.T) {
	w := loadWorld(t)

	for _, r := range w.Rooms {
		wantSafe := r.ID == "exchange" || r.ID == "gate"
		if r.Flags.Safe != wantSafe {
			t.Errorf("room %q: safe = %v, want %v (safe on exchange and gate only)", r.ID, r.Flags.Safe, wantSafe)
		}

		inRealm := r.ID == "exchange" || r.ID == "gate"
		if inRealm {
			if r.Realm != "peermoor" {
				t.Errorf("room %q: realm = %q, want peermoor", r.ID, r.Realm)
			}
			if r.Kind != KindExchange && r.Kind != KindGate {
				t.Errorf("room %q: kind = %q, want exchange or gate", r.ID, r.Kind)
			}
		} else {
			if r.Realm != "" {
				t.Errorf("room %q: realm = %q, want realm-less (route/wild)", r.ID, r.Realm)
			}
			if r.Kind != KindRoute && r.Kind != KindWild {
				t.Errorf("room %q: kind = %q, want route or wild", r.ID, r.Kind)
			}
		}
	}
}

func TestSliceChartypeDrops(t *testing.T) {
	w := loadWorld(t)

	items := make(map[string]bool, len(w.Itemtypes))
	for _, it := range w.Itemtypes {
		items[it.ID] = true
	}
	for _, c := range w.Chartypes {
		for _, d := range c.Drops {
			if !items[d] {
				t.Errorf("chartype %q: drop %q does not resolve to an itemtype", c.ID, d)
			}
		}
	}
}

// TestSliceNumbers asserts the §1.7 settled slice numbers as authored
// in content/ JSON (area 5 carries §1.8's numbers), plus the shape
// rules: Schedule empty and omitted from JSON on every stationary
// chart — the traceroute is the one scheduled chart; realm key
// present only on exchange and gate.
func TestSliceNumbers(t *testing.T) {
	w := loadWorld(t)

	charts := make(map[string]Chartype, len(w.Chartypes))
	for _, c := range w.Chartypes {
		charts[c.ID] = c
	}
	want := map[string]struct {
		hp, damage, xp int
		aggressive     bool
	}{
		"road-tramp":        {hp: 10, damage: 2, xp: 6, aggressive: false},
		"toll-taker":        {hp: 16, damage: 4, xp: 14, aggressive: false},
		"factor":            {hp: 0, damage: 0, xp: 0, aggressive: false}, // non-combatant, hp unspecified
		"traceroute":        {hp: 8, damage: 2, xp: 5, aggressive: false}, // §1.8 area 5
		"flapper":           {hp: 18, damage: 5, xp: 16, aggressive: true},
		"cage-hand":         {hp: 12, damage: 3, xp: 8, aggressive: false}, // §1.9 area 6
		"hot-aisle-crawler": {hp: 20, damage: 5, xp: 18, aggressive: true},
	}
	for id, n := range want {
		c, ok := charts[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if c.HP != n.hp || c.Damage != n.damage || c.XP != n.xp {
			t.Errorf("chartype %q: hp/damage/xp = %d/%d/%d, want %d/%d/%d",
				id, c.HP, c.Damage, c.XP, n.hp, n.damage, n.xp)
		}
		if c.Aggressive != n.aggressive {
			t.Errorf("chartype %q: aggressive = %v, want %v (the flapper and the hot-aisle crawler are the aggressive charts)",
				id, c.Aggressive, n.aggressive)
		}
	}

	// Schedule: the stationary charts carry none; the traceroute and
	// the cage hand patrol their §1.8 / §1.9 pairs.
	for _, id := range []string{"factor", "road-tramp", "toll-taker", "flapper", "hot-aisle-crawler"} {
		if c, ok := charts[id]; !ok {
			t.Fatalf("chartype %q missing", id)
		} else if len(c.Schedule) != 0 {
			t.Errorf("chartype %q: Schedule = %v, stationary charts carry none", id, c.Schedule)
		}
	}
	for id, wantPair := range map[string][]string{
		"traceroute": {"routing-table", "next-hop"},
		"cage-hand":  {"cage-row", "cold-aisle"},
	} {
		c, ok := charts[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if len(c.Schedule) != 2 || c.Schedule[0] != wantPair[0] || c.Schedule[1] != wantPair[1] {
			t.Errorf("chartype %q: Schedule = %v, want %v", id, c.Schedule, wantPair)
		}
	}

	wantItemValues := map[string]int{"brass-token": 5, "prefix": 8, "jumper": 10}
	if len(w.Itemtypes) != len(wantItemValues) {
		t.Fatalf("itemtypes = %+v, want %d wares", w.Itemtypes, len(wantItemValues))
	}
	for _, it := range w.Itemtypes {
		if v, ok := wantItemValues[it.ID]; !ok {
			t.Errorf("unexpected itemtype %q", it.ID)
		} else if it.Value != v {
			t.Errorf("itemtype %q: value = %d, want %d", it.ID, it.Value, v)
		}
	}

	// Authored-shape checks on the raw JSON: factor's zero combat stats
	// are explicit keys; "schedule" appears only on the two patrollers
	// and carries its pair; "aggressive" is present on every chart and
	// true only on the flapper and the hot-aisle crawler; "drops"
	// appears only on the three dropping charts with exactly their
	// slugs; realm-less rooms omit "realm" (§1.7).
	rawCharts := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
	wantDrops := map[string][]string{
		"toll-taker":        {"brass-token"},
		"flapper":           {"prefix"},
		"hot-aisle-crawler": {"jumper"},
	}
	wantSchedules := map[string][]string{
		"traceroute": {"routing-table", "next-hop"},
		"cage-hand":  {"cage-row", "cold-aisle"},
	}
	for _, entry := range rawCharts {
		id := rawString(entry, "id")
		if id == "factor" {
			if _, ok := entry["damage"]; !ok {
				t.Error("factor: explicit \"damage\" key missing from JSON")
			}
			if _, ok := entry["xp"]; !ok {
				t.Error("factor: explicit \"xp\" key missing from JSON")
			}
		}
		_, hasSchedule := entry["schedule"]
		if want, ok := wantSchedules[id]; !ok {
			if hasSchedule {
				t.Errorf("chartype %q: \"schedule\" key present, must be omitted when empty", id)
			}
		} else {
			if !hasSchedule {
				t.Errorf("%s: \"schedule\" key missing", id)
				continue
			}
			var sched []string
			if err := json.Unmarshal(entry["schedule"], &sched); err != nil {
				t.Errorf("%s: schedule decode: %v", id, err)
			} else if len(sched) != 2 || sched[0] != want[0] || sched[1] != want[1] {
				t.Errorf("%s: schedule = %v, want %v", id, sched, want)
			}
		}
		agg, hasAggressive := entry["aggressive"]
		if !hasAggressive {
			t.Errorf("%s: \"aggressive\" key missing from JSON", id)
		} else {
			var v bool
			if err := json.Unmarshal(agg, &v); err != nil {
				t.Errorf("%s: aggressive decode: %v", id, err)
			} else if v != (id == "flapper" || id == "hot-aisle-crawler") {
				t.Errorf("%s: aggressive = %v, want %v in raw JSON", id, v, id == "flapper" || id == "hot-aisle-crawler")
			}
		}
		drops, hasDrops := entry["drops"]
		wantDrop, expectDrops := wantDrops[id]
		if hasDrops != expectDrops {
			t.Errorf("%s: \"drops\" key present = %v, want %v", id, hasDrops, expectDrops)
		} else if hasDrops {
			var got []string
			if err := json.Unmarshal(drops, &got); err != nil {
				t.Errorf("%s: drops decode: %v", id, err)
			} else if len(got) != 1 || got[0] != wantDrop[0] {
				t.Errorf("%s: drops = %v, want %v", id, got, wantDrop)
			}
		}
	}

	rawRooms := readJSONArray(t, filepath.Join(contentDir, "rooms.json"))
	for _, entry := range rawRooms {
		id := rawString(entry, "id")
		_, hasRealm := entry["realm"]
		wantRealm := id == "exchange" || id == "gate"
		if hasRealm != wantRealm {
			t.Errorf("room %q: realm key present = %v, want %v", id, hasRealm, wantRealm)
		}
	}
}

func readJSONArray(t *testing.T, path string) []map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return arr
}

func rawString(entry map[string]json.RawMessage, key string) string {
	var s string
	if err := json.Unmarshal(entry[key], &s); err != nil {
		return ""
	}
	return s
}

// TestSliceChartypePlacement asserts the §7.3 room/respawn fields as
// decoded and as authored (absent = not placed / no respawn).
func TestSliceChartypePlacement(t *testing.T) {
	w := loadWorld(t)
	byID := map[string]Chartype{}
	for _, c := range w.Chartypes {
		byID[c.ID] = c
	}

	want := map[string]struct {
		room    string
		respawn int
	}{
		"factor":            {room: "exchange", respawn: 0},
		"road-tramp":        {room: "spur", respawn: 60},
		"toll-taker":        {room: "cut", respawn: 60},
		"traceroute":        {room: "routing-table", respawn: 60}, // §1.8: spawn starts the patrol loop
		"flapper":           {room: "leak", respawn: 60},
		"cage-hand":         {room: "cage-row", respawn: 60}, // §1.9: spawn starts the patrol loop
		"hot-aisle-crawler": {room: "rack", respawn: 60},
	}
	for id, exp := range want {
		c, ok := byID[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if c.Room != exp.room {
			t.Errorf("%s: room = %q, want %q", id, c.Room, exp.room)
		}
		if c.Respawn != exp.respawn {
			t.Errorf("%s: respawn = %d, want %d", id, c.Respawn, exp.respawn)
		}
	}

	// Authored shape: factor carries no respawn key; every placed mob
	// carries respawn 60; only the two patrollers carry schedule
	// (§1.7, §1.8, §1.9).
	raw := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
	wantSchedules := map[string]bool{"traceroute": true, "cage-hand": true}
	for _, entry := range raw {
		id := rawString(entry, "id")
		_, hasRespawn := entry["respawn"]
		switch id {
		case "factor":
			if hasRespawn {
				t.Error("factor: \"respawn\" key present, must be absent")
			}
			if r := rawString(entry, "room"); r != "exchange" {
				t.Errorf("factor: room = %q, want exchange", r)
			}
		case "road-tramp", "toll-taker", "traceroute", "flapper", "cage-hand", "hot-aisle-crawler":
			if !hasRespawn {
				t.Errorf("%s: \"respawn\" key missing", id)
			}
		}
		_, hasSchedule := entry["schedule"]
		if wantSchedules[id] {
			if !hasSchedule {
				t.Errorf("%s: \"schedule\" key missing", id)
			}
		} else if hasSchedule {
			t.Errorf("%s: \"schedule\" key present, must be omitted when empty", id)
		}
	}
}

// writeContent builds a four-file content dir from per-file bodies;
// files not listed get an empty array.
func writeContent(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		"realms.json":    "[]",
		"rooms.json":     "[]",
		"chartypes.json": "[]",
		"itemtypes.json": "[]",
	}
	for name, body := range files {
		all[name] = body
	}
	for name, body := range all {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestLoadUnknownKeyRejected(t *testing.T) {
	cases := []struct {
		name string
		file string
		body string
	}{
		{"realm top-level", "realms.json", `[{"id":"r","name":"R","blurb":"b","bogus":1}]`},
		{"room top-level", "rooms.json", `[{"id":"x","name":"X","kind":"wild","description":"d","exits":[],"bogus":1}]`},
		{"room nested exit", "rooms.json", `[{"id":"x","name":"X","kind":"wild","description":"d","exits":[{"direction":"north","target":"y","bogus":1}]}]`},
		{"chartype top-level", "chartypes.json", `[{"id":"c","name":"n","description":"d","aggressive":false,"bogus":1}]`},
		{"itemtype top-level", "itemtypes.json", `[{"id":"i","name":"n","description":"d","value":1,"bogus":1}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeContent(t, map[string]string{tc.file: tc.body})
			if _, err := Load(dir); err == nil {
				t.Errorf("%s with unknown key: Load succeeded, want error", tc.file)
			}
		})
	}
}

func TestLoadTrailingDataRejected(t *testing.T) {
	dir := writeContent(t, map[string]string{
		"realms.json": `[{"id":"r","name":"R","blurb":"b"}] [{"id":"r2","name":"R2","blurb":"b"}]`,
	})
	if _, err := Load(dir); err == nil {
		t.Error("second document: Load succeeded, want error")
	}

	dir = writeContent(t, map[string]string{
		"itemtypes.json": `[] extra`,
	})
	if _, err := Load(dir); err == nil {
		t.Error("trailing garbage: Load succeeded, want error")
	}
}

func TestLoadExitStateDefaultsToAnnounced(t *testing.T) {
	// The fixture is a fully valid world (§7.5) so Load's validation
	// gate passes: exchange's two exits omit "state" and must decode
	// as announced; gate's explicit withdrawn exit must survive.
	dir := writeContent(t, map[string]string{
		"realms.json": `[{"id":"peermoor","name":"Peermoor","blurb":"b"}]`,
		"rooms.json": `[
 {"id":"exchange","name":"The Exchange","realm":"peermoor","kind":"exchange","description":"d","exits":[
   {"direction":"north","target":"gate"},
   {"direction":"east","target":"cage"}
 ],"flags":{"safe":true}},
 {"id":"gate","name":"The Gate","realm":"peermoor","kind":"gate","description":"d","exits":[
   {"direction":"south","target":"exchange","state":"announced"},
   {"direction":"north","target":"cage","state":"withdrawn"}
 ],"flags":{"safe":true}},
 {"id":"cage","name":"The Cage","kind":"wild","description":"d","exits":[
   {"direction":"south","target":"gate","state":"withdrawn"},
   {"direction":"west","target":"exchange","state":"announced"}
 ]}
]`,
	})
	w, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(w.Rooms) != 3 {
		t.Fatalf("rooms = %d, want 3", len(w.Rooms))
	}
	exchange := w.Rooms[0]
	for _, e := range exchange.Exits {
		if e.State != Announced {
			t.Errorf("omitted state on exchange %s decoded as %q, want announced", e.Direction, e.State)
		}
	}
	gateNorth := w.Rooms[1].Exits[1]
	if gateNorth.State != Withdrawn {
		t.Errorf("explicit state = %q, want withdrawn preserved", gateNorth.State)
	}
}
