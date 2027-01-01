package content

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	if len(w.Chartypes) != 9 {
		t.Errorf("len(Chartypes) = %d, want 9", len(w.Chartypes))
	}
	if len(w.Itemtypes) != 4 {
		t.Errorf("len(Itemtypes) = %d, want 4", len(w.Itemtypes))
	}
	wantItems := map[string]bool{"brass-token": true, "prefix": true, "jumper": true, "keepalive": true}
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
		"traceroute": true, "stray-ping": true, "flapper": true,
		"cage-hand": true, "loose-patch": true, "hot-aisle-crawler": true,
	}
	for _, c := range w.Chartypes {
		if !wantChartypes[c.ID] {
			t.Errorf("unexpected chartype %q", c.ID)
		}
	}
}

// TestSliceGridCoords pins the shipped rooms to the design anchor —
// the GATE 1 A backfill (browser-hud.md §4): expansion-plan §3 for
// the seven slice rooms, §1.8 for area 5's four, §1.9 / area6-steps
// for the colo's five. The diagram is truth; content carries it.
func TestSliceGridCoords(t *testing.T) {
	w := loadWorld(t)
	want := map[string][2]int{
		// expansion-plan §3 anchor
		"exchange": {0, 0}, "gate": {0, 1}, "backbone": {0, 2},
		"spur": {-1, 2}, "loop": {1, 2}, "cut": {2, 2}, "yard": {1, 3},
		// area 5 (§1.8)
		"routing-table": {0, 3}, "next-hop": {0, 4},
		"blackhole": {0, 5}, "leak": {-1, 3},
		// area 6 (§1.9, area6-steps)
		"patch-panel": {3, 2}, "cage-row": {4, 2},
		"cold-aisle": {4, 3}, "rack": {4, 4}, "pdu": {4, 1},
	}
	if len(w.Rooms) != len(want) {
		t.Fatalf("len(Rooms) = %d, want %d", len(w.Rooms), len(want))
	}
	for _, r := range w.Rooms {
		cell, ok := want[r.ID]
		if !ok {
			t.Errorf("room %q: not in the design anchor", r.ID)
			continue
		}
		if r.X == nil || r.Y == nil {
			t.Errorf("room %q: missing coordinates", r.ID)
			continue
		}
		if *r.X != cell[0] || *r.Y != cell[1] {
			t.Errorf("room %q = (%d,%d), want (%d,%d)", r.ID, *r.X, *r.Y, cell[0], cell[1])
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
// chart — the traceroute, the stray ping and the cage hand are the
// scheduled charts; realm key present only on exchange and gate.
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
		"traceroute":        {hp: 0, damage: 0, xp: 0, aggressive: false}, // C8: giver never fights, keys dropped
		"stray-ping":        {hp: 8, damage: 2, xp: 5, aggressive: false}, // C8: the old traceroute stats
		"flapper":           {hp: 18, damage: 5, xp: 16, aggressive: true},
		"cage-hand":         {hp: 0, damage: 0, xp: 0, aggressive: false},  // C8: giver never fights, keys dropped
		"loose-patch":       {hp: 12, damage: 3, xp: 5, aggressive: false}, // C8: the old cage-hand stats, accept's xp 5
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

	// C8: the two grinding mobs ship one-line on-theme descriptions
	// that fight — the exact strings, and never the givers' refusal
	// line.
	wantDescriptions := map[string]string{
		"stray-ping":  "A stray ping loose on the routing path. Snaps back when struck.",
		"loose-patch": "A loose patch cable trailing across the Cage Row. Lashes back when disturbed.",
	}
	for id, wantDesc := range wantDescriptions {
		c, ok := charts[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if c.Description != wantDesc {
			t.Errorf("chartype %q: description = %q, want %q", id, c.Description, wantDesc)
		}
		if strings.Contains(c.Description, "Does not fight") {
			t.Errorf("chartype %q: description carries the giver's \"Does not fight\" line", id)
		}
	}

	// Schedule: the stationary charts carry none; the traceroute, the
	// stray ping and the cage hand patrol their §1.8 / §1.9 pairs.
	for _, id := range []string{"factor", "road-tramp", "toll-taker", "flapper", "loose-patch", "hot-aisle-crawler"} {
		if c, ok := charts[id]; !ok {
			t.Fatalf("chartype %q missing", id)
		} else if len(c.Schedule) != 0 {
			t.Errorf("chartype %q: Schedule = %v, stationary charts carry none", id, c.Schedule)
		}
	}
	for id, wantPair := range map[string][]string{
		"traceroute": {"routing-table", "next-hop"},
		"stray-ping": {"routing-table", "next-hop"},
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

	wantItemValues := map[string]int{"brass-token": 5, "prefix": 8, "jumper": 10, "keepalive": 5}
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
	// are explicit keys; the two C8 givers' combat keys are dropped
	// entirely (absent hp reads as 0); "schedule" appears only on the
	// three patrollers and carries its pair; "aggressive" is present on
	// every chart and true only on the flapper and the hot-aisle
	// crawler; "drops" appears only on the three dropping charts with
	// exactly their slugs; realm-less rooms omit "realm" (§1.7).
	rawCharts := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
	wantDrops := map[string][]string{
		"toll-taker":        {"brass-token"},
		"flapper":           {"prefix"},
		"hot-aisle-crawler": {"jumper"},
	}
	wantSchedules := map[string][]string{
		"traceroute": {"routing-table", "next-hop"},
		"stray-ping": {"routing-table", "next-hop"},
		"cage-hand":  {"cage-row", "cold-aisle"},
	}
	// C8 byte-check: the givers dropped hp/damage/xp/respawn — the
	// keys must be absent from the raw entries, not zero-valued.
	for _, entry := range rawCharts {
		id := rawString(entry, "id")
		if id != "traceroute" && id != "cage-hand" {
			continue
		}
		for _, key := range []string{"hp", "damage", "xp", "respawn"} {
			if _, ok := entry[key]; ok {
				t.Errorf("%s: %q key present, must be absent (giver never fights)", id, key)
			}
		}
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
		"traceroute":        {room: "routing-table", respawn: 0},  // C8: giver — no respawn key (patrol schedule stays)
		"stray-ping":        {room: "routing-table", respawn: 60}, // C8: home + patrol mirrors the traceroute
		"flapper":           {room: "leak", respawn: 60},
		"cage-hand":         {room: "cage-row", respawn: 0},  // C8: giver — no respawn key (patrol schedule stays)
		"loose-patch":       {room: "cage-row", respawn: 60}, // C8: single room, no schedule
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
	// carries respawn 60; only the three patrollers carry schedule
	// (§1.7, §1.8, §1.9).
	raw := readJSONArray(t, filepath.Join(contentDir, "chartypes.json"))
	wantSchedules := map[string]bool{"traceroute": true, "stray-ping": true, "cage-hand": true}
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
		case "traceroute", "cage-hand": // C8: givers dropped the key
			if hasRespawn {
				t.Errorf("%s: \"respawn\" key present, must be absent (giver never fights)", id)
			}
		case "road-tramp", "toll-taker", "stray-ping", "flapper", "loose-patch", "hot-aisle-crawler":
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

// writeContent builds a six-file content dir from per-file bodies;
// files not listed get an empty array.
func writeContent(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		"realms.json":    "[]",
		"rooms.json":     "[]",
		"chartypes.json": "[]",
		"itemtypes.json": "[]",
		"channels.json":  "[]",
		"quests.json":    "[]",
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
		{"channel top-level", "channels.json", `[{"id":"c","name":"n","bogus":1}]`},
		{"quest top-level", "quests.json", `[{"id":"q","name":"n","giver":"f","steps":[],"bogus":1}]`},
		{"quest nested step", "quests.json", `[{"id":"q","name":"n","giver":"f","steps":[{"kind":"goto","target":"x","bogus":1}]}]`},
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
	// Grid (rule 13): the withdrawn exit runs east to vault — gate's
	// north neighbour cannot also be exchange's east neighbour, and a
	// withdrawn-only room would fail reachability, so vault sits at
	// (1,1) with an announced link from cage.
	dir := writeContent(t, map[string]string{
		"realms.json": `[{"id":"peermoor","name":"Peermoor","blurb":"b"}]`,
		"rooms.json": `[
 {"id":"exchange","name":"The Exchange","realm":"peermoor","kind":"exchange","description":"d","x":0,"y":0,"exits":[
   {"direction":"north","target":"gate"},
   {"direction":"east","target":"cage"}
 ],"flags":{"safe":true}},
 {"id":"gate","name":"The Gate","realm":"peermoor","kind":"gate","description":"d","x":0,"y":1,"exits":[
   {"direction":"south","target":"exchange","state":"announced"},
   {"direction":"east","target":"vault","state":"withdrawn"}
 ],"flags":{"safe":true}},
 {"id":"cage","name":"The Cage","kind":"wild","description":"d","x":1,"y":0,"exits":[
   {"direction":"west","target":"exchange","state":"announced"},
   {"direction":"north","target":"vault","state":"announced"}
 ]},
 {"id":"vault","name":"The Vault","kind":"wild","description":"d","x":1,"y":1,"exits":[
   {"direction":"west","target":"gate","state":"withdrawn"},
   {"direction":"south","target":"cage","state":"announced"}
 ]}
]`,
	})
	w, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(w.Rooms) != 4 {
		t.Fatalf("rooms = %d, want 4", len(w.Rooms))
	}
	exchange := w.Rooms[0]
	for _, e := range exchange.Exits {
		if e.State != Announced {
			t.Errorf("omitted state on exchange %s decoded as %q, want announced", e.Direction, e.State)
		}
	}
	gateWithdrawn := w.Rooms[1].Exits[1]
	if gateWithdrawn.State != Withdrawn {
		t.Errorf("explicit state = %q, want withdrawn preserved", gateWithdrawn.State)
	}
}

// A5.8 owner pick ("adopt as listed", output section 2026-12-29):
// the shipped slice stays ambient-silent everywhere, and dialogue
// ships only where the adopted row named it — the quest giver
// (A5.9 landed traceroute dialogue as the D5 accept channel). The
// exemption is data-derived, not hardcoded: a chartype may carry
// dialogue only if some quest in the shipped quests.json declares it
// as giver. D5 §7.5 rule 9's "slice is silent" wording amendment
// rides A5.10 — the owner pick is the current authority.
func TestSliceChartypesSilent(t *testing.T) {
	w := loadWorld(t)
	givers := make(map[string]bool, len(w.Quests))
	for _, q := range w.Quests {
		givers[q.Giver] = true
	}
	for _, c := range w.Chartypes {
		if c.Ambient != nil {
			t.Errorf("chartype %q ships an ambient block", c.ID)
		}
		if c.Dialogue != nil && !givers[c.ID] {
			t.Errorf("chartype %q ships dialogue but is not a quest giver", c.ID)
		}
	}
}

// heal-path card + §4.15.4 item 6: the shipped slice carries exactly
// one usable itemtype — keepalive (behaviour consumable, effect hp) —
// and every other itemtype stays plain, so `use` is refused on all of
// them.
func TestSliceNoConsumable(t *testing.T) {
	w := loadWorld(t)
	var usable []string
	for _, it := range w.Itemtypes {
		if it.Behaviour == "consumable" || it.Behaviour == "charged" ||
			it.Effect != "" || it.Amount != 0 || it.Charges != 0 {
			usable = append(usable, it.ID)
			if it.ID != "keepalive" {
				t.Errorf("itemtype %q ships behaviour fields but is not the slice's one consumable (behaviour %q, effect %q, amount %d, charges %d)",
					it.ID, it.Behaviour, it.Effect, it.Amount, it.Charges)
			}
			continue
		}
		if it.Behaviour != "" && it.Behaviour != "plain" {
			t.Errorf("itemtype %q: behaviour %q, want plain or absent", it.ID, it.Behaviour)
		}
	}
	if len(usable) != 1 || usable[0] != "keepalive" {
		t.Errorf("usable itemtypes = %v, want exactly [keepalive]", usable)
	}

	// heal-path 085: the one consumable's authored shape — flat hp
	// amount, owner-gated price 10 (value 5, convention B), sold by
	// the broker via the Q1b offer rule. stackable true: owner
	// direction 2026-12-30 (consumable+stackable legal under §7.5
	// rule 10; content is authority).
	var ka *Itemtype
	for i := range w.Itemtypes {
		if w.Itemtypes[i].ID == "keepalive" {
			ka = &w.Itemtypes[i]
		}
	}
	if ka == nil {
		t.Fatal("keepalive itemtype missing")
	}
	if ka.Name != "a keepalive" || ka.Behaviour != "consumable" ||
		ka.Effect != "hp" || ka.Amount != 10 || ka.Value != 5 || ka.Price != 10 ||
		!ka.Stackable {
		t.Errorf("keepalive = %+v, want name a keepalive, consumable/hp amount 10, value 5, price 10, stackable true", ka)
	}
}

// D7a §7.2: no shipped exit carries a door — the verbs refuse on the
// slice and door.changed never fires.
func TestSliceNoDoors(t *testing.T) {
	w := loadWorld(t)
	for _, rm := range w.Rooms {
		for _, x := range rm.Exits {
			if x.Door != nil {
				t.Errorf("room %q exit %q ships a door", rm.ID, x.Direction)
			}
		}
	}
}

// D10a §7.1: the shipped slice carries an empty channels.json — the
// fifth file exists, decodes, and contributes no rows.
func TestSliceChannelsEmpty(t *testing.T) {
	w := loadWorld(t)
	if len(w.Channels) != 0 {
		t.Errorf("len(Channels) = %d (%+v), slice ships []", len(w.Channels), w.Channels)
	}
}

// D10a §7.1: channels.json is one of the six fixed files — a content
// dir without it does not load.
func TestLoadRequiresChannelsFile(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"realms.json", "rooms.json", "chartypes.json", "itemtypes.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("[]"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "channels.json") {
		t.Errorf("Load without channels.json = %v, want a read error naming channels.json", err)
	}
}

// D10a §7.4: channels.json decodes to World.Channels in content
// order and passes validation (empty list is legal too — the default
// writeContent body covers that path through every other Load test).
// D10c: `locked` decodes true / false / absent (absent = false).
func TestLoadChannelsDecode(t *testing.T) {
	dir := writeContent(t, map[string]string{
		"rooms.json":    `[{"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[],"flags":{"safe":true}}]`,
		"channels.json": `[{"id":"ooc","name":"OOC"},{"id":"tech","name":"Tech Support","locked":false},{"id":"vault","name":"Vault","locked":true}]`,
	})
	w, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(w.Channels) != 3 {
		t.Fatalf("len(Channels) = %d, want 3", len(w.Channels))
	}
	want := []Channel{
		{ID: "ooc", Name: "OOC"}, // absent → false
		{ID: "tech", Name: "Tech Support"},
		{ID: "vault", Name: "Vault", Locked: true},
	}
	for i, ch := range w.Channels {
		if ch != want[i] {
			t.Errorf("Channels[%d] = %+v, want %+v (content order)", i, ch, want[i])
		}
	}
	if !w.Channels[2].Locked || w.Channels[0].Locked || w.Channels[1].Locked {
		t.Errorf("locked flags = %v %v %v, want false false true",
			w.Channels[0].Locked, w.Channels[1].Locked, w.Channels[2].Locked)
	}
}

// D10a §7.5 rules 1 and 2 over the fifth list: a channel id must be a
// slug, its name non-empty, and ids unique among channels.
func TestValidateChannelPins(t *testing.T) {
	w := loadWorld(t) // valid base — only the channel rows below can fail
	w.Channels = []Channel{
		{ID: "ooc", Name: "OOC"},
		{ID: "ooc", Name: "Duplicate"}, // rule 2
		{ID: "Bad Id", Name: "X"},      // rule 1 slug
		{ID: "tech", Name: ""},         // rule 1 name
	}
	errs := Validate(w)
	assertHas(t, errs, `duplicate channel id "ooc"`)
	assertHas(t, errs, `channel "Bad Id": id is not a valid slug`)
	assertHas(t, errs, `channel "tech": empty name`)
	if len(errs) != 3 {
		t.Errorf("got %d errors, want exactly the three channel violations: %v", len(errs), errs)
	}
}

// A5.8 owner pick ("adopt as listed", output section 2026-12-29) +
// A6.9 ledger (design/peermoor/areas/area6-steps.md): the shipped
// slice carries exactly the two adopted exercise-quests rows —
// trace-the-route (A5.8/A5.9) and clear-the-rack (A6.9) — in content
// order, each pinned full-row (id, giver, three steps kind+target in
// order, reward marks, repeatable false). This is the conscious
// update 078's flag anticipated when the second row landed: a pin
// evolution, not a loosening. Content order matters (D5 derives
// acceptance priority in content order), so the rows are index-pinned
// rather than set-matched — strictly stronger than a set form. The
// Q3b §7.1 "empty quests.json" statement amendment rides A5.10 —
// the owner pick is the current authority.
func TestSliceQuestsAdopted(t *testing.T) {
	w := loadWorld(t)
	want := []struct {
		id, giver string
		steps     []QuestStep
		marks     int
	}{
		{
			id: "trace-the-route", giver: "traceroute",
			steps: []QuestStep{
				{Kind: StepGoto, Target: "blackhole"},
				{Kind: StepKill, Target: "flapper"},
				{Kind: StepAcquire, Target: "prefix"},
			},
			marks: 20,
		},
		{
			id: "clear-the-rack", giver: "cage-hand",
			steps: []QuestStep{
				{Kind: StepGoto, Target: "cold-aisle"},
				{Kind: StepKill, Target: "hot-aisle-crawler"},
				{Kind: StepAcquire, Target: "jumper"},
			},
			marks: 20,
		},
	}
	if len(w.Quests) != len(want) {
		t.Fatalf("len(Quests) = %d (%+v), want the %d adopted rows (A5.8 + A6.9)",
			len(w.Quests), w.Quests, len(want))
	}
	for i, exp := range want {
		q := w.Quests[i]
		if q.ID != exp.id || q.Giver != exp.giver {
			t.Errorf("quest[%d] = id %q giver %q, want %q / %q", i, q.ID, q.Giver, exp.id, exp.giver)
		}
		if len(q.Steps) != len(exp.steps) {
			t.Errorf("quest[%d] (%s) steps = %d (%+v), want %d", i, q.ID, len(q.Steps), q.Steps, len(exp.steps))
			continue
		}
		for j, s := range exp.steps {
			if q.Steps[j] != s {
				t.Errorf("quest[%d] (%s) step[%d] = %+v, want %+v", i, q.ID, j, q.Steps[j], s)
			}
		}
		if q.Reward == nil || q.Reward.Marks != exp.marks {
			t.Errorf("quest[%d] (%s) reward = %+v, want marks %d", i, q.ID, q.Reward, exp.marks)
		}
		if q.Repeatable {
			t.Errorf("quest[%d] (%s) repeatable = true, want false", i, q.ID)
		}
	}
}

// Q3b §7.1: quests.json is one of the six fixed files — a content dir
// without it does not load.
func TestLoadRequiresQuestsFile(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"realms.json", "rooms.json", "chartypes.json", "itemtypes.json", "channels.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("[]"), 0o644); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "quests.json") {
		t.Errorf("Load without quests.json = %v, want a read error naming quests.json", err)
	}
}

// Q3b §7.5 rule 12 through the Load gate: any quest violation makes
// Validate fail the world — Load returns a ValidationError naming it,
// so an invalid world refuses startup.
func TestLoadRefusesInvalidQuest(t *testing.T) {
	dir := writeContent(t, map[string]string{
		"rooms.json":     `[{"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[]}]`,
		"chartypes.json": `[{"id":"factor","name":"the broker","description":"d"}]`,
		"quests.json":    `[{"id":"q-bad","name":"Bad Quest","giver":"ghost","steps":[]}]`,
	})
	_, err := Load(dir)
	if err == nil {
		t.Fatal("world with an invalid quest: Load succeeded, want a validation refusal")
	}
	if !strings.Contains(err.Error(), `quest "q-bad": giver "ghost" is not a chartype`) ||
		!strings.Contains(err.Error(), `quest "q-bad": steps must be a non-empty array`) {
		t.Errorf("Load = %v, want both rule 12 violations", err)
	}
}

// Q3b §9.2: quests.json decodes to World.Quests in content order —
// the record-shape example (giver ref, ordered steps, reward, absent
// optional fields) loads and passes validation; the default writeContent
// body covers the empty-list path through every other Load test.
func TestLoadQuestsDecode(t *testing.T) {
	dir := writeContent(t, map[string]string{
		"rooms.json":     `[{"id":"exchange","name":"The Exchange","kind":"exchange","description":"d","x":0,"y":0,"exits":[]}]`,
		"chartypes.json": `[{"id":"factor","name":"the broker","description":"d"},{"id":"road-tramp","name":"a road-tramp","description":"d"}]`,
		"itemtypes.json": `[{"id":"brass-token","name":"a brass token","description":"d","value":5}]`,
		"quests.json": `[
  {"id":"q-depot-haul","name":"A Haul for the Depot","giver":"factor","steps":[
    {"kind":"goto","target":"exchange"},
    {"kind":"acquire","target":"brass-token","count":1},
    {"kind":"talk","target":"factor"}
  ],"reward":{"marks":120},"repeatable":false},
  {"id":"q-second","name":"A Second Errand","giver":"road-tramp","steps":[
    {"kind":"kill","target":"road-tramp","count":3}
  ]}
]`,
	})
	w, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(w.Quests) != 2 {
		t.Fatalf("len(Quests) = %d, want 2 (content order)", len(w.Quests))
	}

	q := w.Quests[0]
	if q.ID != "q-depot-haul" || q.Name != "A Haul for the Depot" || q.Giver != "factor" {
		t.Errorf("quest[0] = %+v, want the §9.2 example ids", q)
	}
	if len(q.Steps) != 3 {
		t.Fatalf("quest[0] steps = %d, want 3 (ordered)", len(q.Steps))
	}
	if q.Steps[0].Kind != StepGoto || q.Steps[0].Target != "exchange" || q.Steps[0].Count != nil {
		t.Errorf("step[0] = %+v, want goto exchange with no count", q.Steps[0])
	}
	if q.Steps[1].Kind != StepAcquire || q.Steps[1].Target != "brass-token" ||
		q.Steps[1].Count == nil || *q.Steps[1].Count != 1 {
		t.Errorf("step[1] = %+v, want acquire brass-token count 1", q.Steps[1])
	}
	if q.Steps[2].Kind != StepTalk || q.Steps[2].Target != "factor" {
		t.Errorf("step[2] = %+v, want talk factor", q.Steps[2])
	}
	if q.Reward == nil || q.Reward.Marks != 120 {
		t.Errorf("reward = %+v, want marks 120", q.Reward)
	}
	if q.Repeatable {
		t.Error("repeatable false decoded as true")
	}

	// Absent optional fields: no reward object, repeatable defaults
	// false, count absent (§9.2 default 1 lives engine-side).
	q2 := w.Quests[1]
	if q2.Reward != nil || q2.Repeatable {
		t.Errorf("quest[1] reward/repeatable = %+v/%v, want nil/false when absent", q2.Reward, q2.Repeatable)
	}
	if len(q2.Steps) != 1 || q2.Steps[0].Kind != StepKill || q2.Steps[0].Count == nil || *q2.Steps[0].Count != 3 {
		t.Errorf("quest[1] steps = %+v, want one kill step count 3", q2.Steps)
	}
}
