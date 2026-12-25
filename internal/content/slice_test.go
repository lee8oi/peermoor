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
	if len(w.Rooms) != 7 {
		t.Errorf("len(Rooms) = %d, want 7", len(w.Rooms))
	}
	if len(w.Chartypes) != 3 {
		t.Errorf("len(Chartypes) = %d, want 3", len(w.Chartypes))
	}
	if len(w.Itemtypes) != 1 || w.Itemtypes[0].ID != "brass-token" {
		t.Errorf("itemtypes = %+v, want exactly brass-token", w.Itemtypes)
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

	// Expected cast and item ids (§1.4).
	wantChartypes := map[string]bool{"factor": true, "road-tramp": true, "toll-taker": true}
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
// in content/ JSON, plus the shape rules: Schedule empty everywhere and
// omitted from JSON; realm key present only on exchange and gate.
func TestSliceNumbers(t *testing.T) {
	w := loadWorld(t)

	charts := make(map[string]Chartype, len(w.Chartypes))
	for _, c := range w.Chartypes {
		charts[c.ID] = c
	}
	want := map[string]struct{ hp, damage, xp int }{
		"road-tramp": {hp: 10, damage: 2, xp: 6},
		"toll-taker": {hp: 16, damage: 4, xp: 14},
		"factor":     {hp: 0, damage: 0, xp: 0}, // non-combatant, hp unspecified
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
		if len(c.Schedule) != 0 {
			t.Errorf("chartype %q: Schedule = %v, slice charts are stationary", id, c.Schedule)
		}
	}

	if len(w.Itemtypes) != 1 || w.Itemtypes[0].ID != "brass-token" {
		t.Fatalf("itemtypes = %+v, want brass-token", w.Itemtypes)
	}
	if v := w.Itemtypes[0].Value; v != 5 {
		t.Errorf("brass-token value = %d, want 5", v)
	}

	// Authored-shape checks on the raw JSON: factor's zero combat stats
	// are explicit keys; no chartype carries "schedule"; realm-less rooms
	// omit "realm" (§1.7).
	rawCharts := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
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
		if _, ok := entry["schedule"]; ok {
			t.Errorf("chartype %q: \"schedule\" key present, must be omitted when empty", id)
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
		"factor":     {room: "exchange", respawn: 0},
		"road-tramp": {room: "spur", respawn: 60},
		"toll-taker": {room: "cut", respawn: 60},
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

	// Authored shape: factor carries no respawn key; the mobs carry
	// respawn 60; no chartype carries schedule (§1.7).
	raw := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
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
		case "road-tramp", "toll-taker":
			if !hasRespawn {
				t.Errorf("%s: \"respawn\" key missing", id)
			}
		}
		if _, ok := entry["schedule"]; ok {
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
