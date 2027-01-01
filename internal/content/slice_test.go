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
	if len(w.Rooms) != 19 {
		t.Errorf("len(Rooms) = %d, want 19", len(w.Rooms))
	}
	if len(w.Chartypes) != 13 {
		t.Errorf("len(Chartypes) = %d, want 13", len(w.Chartypes))
	}
	if len(w.Itemtypes) != 5 {
		t.Errorf("len(Itemtypes) = %d, want 5", len(w.Itemtypes))
	}
	wantItems := map[string]bool{"brass-token": true, "prefix": true, "jumper": true, "keepalive": true, "toolbox": true}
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
		"mo-moderator": true, "notification-gnat": true, // M5 area 5
		"dex-creator": true, "clickbait-crab": true, // M6 area 6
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
		// M5 area 5 additions (2026-12-31)
		"thread-garden": {-1, 4}, "lost-property-corner": {-2, 3},
		// area 6 (§1.9, area6-steps)
		"patch-panel": {3, 2}, "cage-row": {4, 2},
		"cold-aisle": {4, 3}, "rack": {4, 4}, "pdu": {4, 1},
		// M6 area 6 addition (2026-12-31): east of The Meme Market
		"sticker-wall": {5, 2},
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

// safeRooms is the owner's pest-free split (task 142): safe = no
// hostile spawn home or schedule room. The eight pest rooms — spur,
// cut, routing-table, next-hop, leak, cage-row, sticker-wall, rack —
// stay unsafe (wantSafe below reports false for every room not
// listed).
var safeRooms = map[string]bool{
	"exchange": true, "gate": true, "backbone": true, "loop": true,
	"yard": true, "thread-garden": true, "lost-property-corner": true,
	"blackhole": true, "patch-panel": true, "cold-aisle": true,
	"pdu": true,
}

func TestSliceFlagsAndRealms(t *testing.T) {
	w := loadWorld(t)

	safeCount := 0
	for _, r := range w.Rooms {
		wantSafe := safeRooms[r.ID]
		if r.Flags.Safe != wantSafe {
			t.Errorf("room %q: safe = %v, want %v (pest-free rooms only)", r.ID, r.Flags.Safe, wantSafe)
		}
		if r.Flags.Safe {
			safeCount++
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
	if safeCount != len(safeRooms) {
		t.Errorf("safe rooms = %d, want %d (the pest-free split)", safeCount, len(safeRooms))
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
		"mo-moderator":      {hp: 0, damage: 0, xp: 0, aggressive: false},  // M5: townsfolk, hp 0 / damage 0
		"notification-gnat": {hp: 8, damage: 2, xp: 5, aggressive: false},  // M5: tier-1 gnat, respawn 30
		"dex-creator":       {hp: 0, damage: 0, xp: 0, aggressive: false},  // M6: townsfolk, hp 0 / damage 0
		"clickbait-crab":    {hp: 18, damage: 5, xp: 16, aggressive: true}, // M6: flapper's tier-2 numbers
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
			t.Errorf("chartype %q: aggressive = %v, want %v (the flapper, the hot-aisle crawler and the clickbait crab are the aggressive charts)",
				id, c.Aggressive, n.aggressive)
		}
	}

	// Theme-wave renames: byte-exact display names and descriptions
	// for every chart (M2). The two givers and the broker keep the
	// "Does not fight" line; no killable chart may carry it.
	wantNames := map[string]string{
		"factor":            "the broker",
		"road-tramp":        "a spam blob",
		"toll-taker":        "a reply troll",
		"traceroute":        "Tracy, the route runner",
		"stray-ping":        "a pop-up pest",
		"flapper":           "a glitch gremlin",
		"cage-hand":         "Casey, the stall keeper",
		"loose-patch":       "a tangled cable",
		"hot-aisle-crawler": "a lag slug",
		"mo-moderator":      "Mo, the moderator",   // M5 (R1: <Name>, the <job>)
		"notification-gnat": "a notification gnat", // M5 (R3: article + creature noun)
		"dex-creator":       "Dex, the creator",    // M6 (R1: <Name>, the <job>)
		"clickbait-crab":    "a clickbait crab",    // M6 (R3: article + creature noun)
	}
	for id, wantName := range wantNames {
		c, ok := charts[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if c.Name != wantName {
			t.Errorf("chartype %q: name = %q, want byte-exact %q", id, c.Name, wantName)
		}
	}
	wantDescriptions := map[string]string{
		"factor":            "The Exchange's broker. Buys brass tags. Does not fight.",
		"road-tramp":        "A spam blob loitering at the end of The Cul-de-sac.",
		"toll-taker":        "A reply troll hanging around The Roadworks. Drops a brass tag.",
		"traceroute":        "Tracy, the route runner. Patrols Forum Square and The Next Corner. Does not fight.",
		"stray-ping":        "A pop-up pest bouncing loose in Forum Square. Snaps back when struck.",
		"flapper":           "A glitch gremlin flickering in and out of Comment Alley. Drops a lost label.",
		"cage-hand":         "Casey, the stall keeper. Patrols The Meme Market and The Quiet Aisle. Does not fight.",
		"loose-patch":       "A tangled cable trailing across The Meme Market. Lashes back when disturbed.",
		"hot-aisle-crawler": "A lag slug oozing along the back of the stalls. Holds The Back Stall. Drops a meme pin.",
		"mo-moderator":      "Mo, the moderator. Keeps Forum Square's threads civil. Does not fight.",
		"notification-gnat": "A notification gnat zipping around The Next Corner with one tiny red badge it cannot wait to show you.",
		"dex-creator":       "Dex, the creator. Keeps the stall displays fresh between builds. Does not fight.",
		"clickbait-crab":    "A clickbait crab scuttling along the wall, one claw raised, forever about to show you what happened next.",
	}
	for id, wantDesc := range wantDescriptions {
		c, ok := charts[id]
		if !ok {
			t.Fatalf("chartype %q missing", id)
		}
		if c.Description != wantDesc {
			t.Errorf("chartype %q: description = %q, want %q", id, c.Description, wantDesc)
		}
	}
	// Killable charts (hp>0 or damage>0 or aggressive) never carry the
	// givers' refusal line; the two givers and the broker do.
	for id, c := range charts {
		if (c.HP > 0 || c.Damage > 0 || c.Aggressive) &&
			strings.Contains(c.Description, "Does not fight") {
			t.Errorf("chartype %q: killable description carries \"Does not fight\"", id)
		}
	}
	for _, id := range []string{"factor", "traceroute", "cage-hand"} {
		if !strings.Contains(charts[id].Description, "Does not fight") {
			t.Errorf("chartype %q: peaceful chart must keep \"Does not fight\"", id)
		}
	}

	// Schedule: the stationary charts carry none; the traceroute, the
	// stray ping and the cage hand patrol their §1.8 / §1.9 pairs.
	for _, id := range []string{"factor", "road-tramp", "toll-taker", "flapper", "loose-patch", "hot-aisle-crawler", "mo-moderator", "notification-gnat", "dex-creator", "clickbait-crab"} {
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

	wantItemValues := map[string]int{"brass-token": 5, "prefix": 8, "jumper": 10, "keepalive": 5, "toolbox": 0}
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
			wantAgg := id == "flapper" || id == "hot-aisle-crawler" || id == "clickbait-crab"
			if err := json.Unmarshal(agg, &v); err != nil {
				t.Errorf("%s: aggressive decode: %v", id, err)
			} else if v != wantAgg {
				t.Errorf("%s: aggressive = %v, want %v in raw JSON", id, v, wantAgg)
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
		"mo-moderator":      {room: "routing-table", respawn: 0}, // M5: townsfolk — no respawn key
		"notification-gnat": {room: "next-hop", respawn: 30},     // M5: quick respawn per the brief
		"dex-creator":       {room: "cage-row", respawn: 0},      // M6: townsfolk — no respawn key
		"clickbait-crab":    {room: "sticker-wall", respawn: 60}, // M6: home of the new room (brief's either/or)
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
	// carries respawn 60 (the M5 gnat carries 30); only the three
	// patrollers carry schedule (§1.7, §1.8, §1.9).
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
		case "mo-moderator", "dex-creator": // M5/M6 townsfolk, hp 0 — no respawn key
			if hasRespawn {
				t.Errorf("%s: \"respawn\" key present, must be absent (townsfolk)", id)
			}
		case "road-tramp", "toll-taker", "stray-ping", "flapper", "loose-patch", "hot-aisle-crawler", "notification-gnat", "clickbait-crab":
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

// Voice surface, pinned as sets (A5.8's "slice is silent" pick,
// amended by M5's area-5 upgrade 2026-12-31): ambient ships on
// exactly the two forum-district voices — Mo (the new moderator) and
// Tracy (the lost-post notice line, row 5) — and dialogue ships on
// the quest givers (the D5 accept channel) plus Mo (row 3's
// keywords). Every other chart stays voiceless. The dialogue rule
// stays data-derived: givers come from quests.json, Mo from the
// explicit allow-list below.
func TestSliceChartypesSilent(t *testing.T) {
	w := loadWorld(t)
	givers := make(map[string]bool, len(w.Quests))
	for _, q := range w.Quests {
		givers[q.Giver] = true
	}
	wantAmbient := map[string]bool{"traceroute": true, "mo-moderator": true, "cage-hand": true, "dex-creator": true} // +M6 rows 3/5
	wantDialogue := map[string]bool{"mo-moderator": true, "dex-creator": true}                                       // plus every giver, derived; +M6 row 3
	gotAmbient := map[string]bool{}
	gotDialogue := map[string]bool{}
	for _, c := range w.Chartypes {
		if c.Ambient != nil {
			gotAmbient[c.ID] = true
		}
		if c.Dialogue != nil {
			gotDialogue[c.ID] = true
		}
	}
	for id := range gotAmbient {
		if !wantAmbient[id] {
			t.Errorf("chartype %q ships an ambient block outside the M5 allow-list", id)
		}
	}
	for id := range wantAmbient {
		if !gotAmbient[id] {
			t.Errorf("chartype %q: ambient block missing", id)
		}
	}
	for id := range gotDialogue {
		if !givers[id] && !wantDialogue[id] {
			t.Errorf("chartype %q ships dialogue but is neither a quest giver nor on the allow-list", id)
		}
	}
	for id := range wantDialogue {
		if !gotDialogue[id] {
			t.Errorf("chartype %q: dialogue missing", id)
		}
	}
	for _, c := range w.Chartypes {
		if givers[c.ID] && c.Dialogue == nil {
			t.Errorf("chartype %q: giver ships no dialogue (D5 accept channel)", c.ID)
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
		if it.Behaviour == "container" {
			// M6 row 4: the shipped container (the toolbox) is not
			// usable — it only holds. Capacity ≥ 1 is rule 10's.
			if it.Capacity < 1 {
				t.Errorf("itemtype %q: container capacity %d, want ≥ 1", it.ID, it.Capacity)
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
	if ka.Name != "a cookie" || ka.Behaviour != "consumable" ||
		ka.Effect != "hp" || ka.Amount != 10 || ka.Value != 5 || ka.Price != 10 ||
		!ka.Stackable {
		t.Errorf("keepalive = %+v, want name a cookie, consumable/hp amount 10, value 5, price 10, stackable true", ka)
	}
}

// D7a §7.2 door pin (M5 row 4, 2026-12-31): the shipped slice
// carries exactly ONE door pair — Comment Alley's loose panel into
// Lost Property Corner, both sides named "loose panel" with no key —
// and every other exit stays doorless (the verbs answer You see no
// such thing everywhere else, and door.changed fires only on that
// link).
func TestSliceDoors(t *testing.T) {
	w := loadWorld(t)
	want := map[string]Direction{"leak": West, "lost-property-corner": East}
	found := map[string]bool{}
	for _, rm := range w.Rooms {
		for _, x := range rm.Exits {
			if x.Door == nil {
				continue
			}
			wantDir, ok := want[rm.ID]
			if !ok || x.Direction != wantDir {
				t.Errorf("room %q exit %q ships an unexpected door", rm.ID, x.Direction)
				continue
			}
			if x.Door.Name != "loose panel" {
				t.Errorf("room %q exit %q: door name = %q, want byte-exact %q", rm.ID, x.Direction, x.Door.Name, "loose panel")
			}
			if x.Door.Key != "" {
				t.Errorf("room %q exit %q: door key = %q, want none (not lockable)", rm.ID, x.Direction, x.Door.Key)
			}
			found[rm.ID] = true
		}
	}
	for id := range want {
		if !found[id] {
			t.Errorf("room %q: the loose panel door is missing", id)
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
// A6.9 ledger (design/peermoor/areas/area6-steps.md) + M5 row 6
// (2026-12-31): the shipped slice carries exactly the two adopted
// exercise-quests rows — trace-the-route (A5.8/A5.9, now with the
// appended talk-to-Mo step) and clear-the-rack (A6.9) — in content
// order, each pinned full-row (id, giver, steps kind+target in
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
				{Kind: StepTalk, Target: "mo-moderator"}, // M5 row 6: talk to Mo completes
			},
			marks: 20,
		},
		{
			id: "clear-the-rack", giver: "cage-hand",
			steps: []QuestStep{
				{Kind: StepGoto, Target: "cold-aisle"},
				{Kind: StepKill, Target: "hot-aisle-crawler"},
				{Kind: StepAcquire, Target: "jumper"},
				{Kind: StepTalk, Target: "cage-hand"}, // M6 row 6: talk to Casey completes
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

// M3 theme-wave renames: byte-exact display names and descriptions for
// every itemtype, the two quest names, and the realm blurb. Ids, values
// and prices ride the same table (wantItemValues / TestSliceNoConsumable
// pin them; the offer/sell lines in cmd/peermoor/slice_test.go pin
// prices end-to-end) and stay byte-unchanged from the pre-rename
// content.
func TestSliceThemeWaveRenamesM3(t *testing.T) {
	w := loadWorld(t)

	wantItems := map[string]struct{ name, desc string }{
		"brass-token": {"a brass tag", "A small brass tag from The Roadworks. The broker buys it."},
		"prefix":      {"a lost label", "A label peeled off a lost post in Comment Alley. The broker buys it."},
		"jumper":      {"a meme pin", "A pin shaped like a very old joke, dropped by the lag slug."},
		"keepalive":   {"a cookie", "A cookie that restores 10 HP. The broker sells it."},
		"toolbox":     {"a toolbox", "A dented steel toolbox with a proud dent in the lid. It holds things, which is rather the point."}, // M6 row 4: no value → off the broker board
	}
	wantPrices := map[string]int{"brass-token": 0, "prefix": 16, "jumper": 20, "keepalive": 10, "toolbox": 0}
	if len(w.Itemtypes) != len(wantItems) {
		t.Fatalf("itemtypes = %+v, want %d wares", w.Itemtypes, len(wantItems))
	}
	for _, it := range w.Itemtypes {
		exp, ok := wantItems[it.ID]
		if !ok {
			t.Errorf("unexpected itemtype %q", it.ID)
			continue
		}
		if it.Name != exp.name {
			t.Errorf("itemtype %q: name = %q, want byte-exact %q", it.ID, it.Name, exp.name)
		}
		if it.Description != exp.desc {
			t.Errorf("itemtype %q: description = %q, want byte-exact %q", it.ID, it.Description, exp.desc)
		}
		if it.Price != wantPrices[it.ID] {
			t.Errorf("itemtype %q: price = %d, want %d", it.ID, it.Price, wantPrices[it.ID])
		}
	}

	wantQuests := map[string]string{
		"trace-the-route": "Find the Lost Label",
		"clear-the-rack":  "Clear the Back Stall",
	}
	if len(w.Quests) != len(wantQuests) {
		t.Fatalf("quests = %+v, want %d rows", w.Quests, len(wantQuests))
	}
	for _, q := range w.Quests {
		want, ok := wantQuests[q.ID]
		if !ok {
			t.Errorf("unexpected quest %q", q.ID)
			continue
		}
		if q.Name != want {
			t.Errorf("quest %q: name = %q, want byte-exact %q", q.ID, q.Name, want)
		}
	}

	if len(w.Realms) != 1 {
		t.Fatalf("realms = %+v, want exactly one", w.Realms)
	}
	r := w.Realms[0]
	if r.ID != "peermoor" || r.Name != "Peermoor" {
		t.Errorf("realm = id %q name %q, want peermoor / Peermoor", r.ID, r.Name)
	}
	const wantBlurb = "A cozy little town built out of the internet, gathered around The Exchange and the Town Gate."
	if r.Blurb != wantBlurb {
		t.Errorf("realm blurb = %q, want byte-exact %q", r.Blurb, wantBlurb)
	}
}

// M5 area-5 upgrade (2026-12-31): the forum-district rows that are
// not already pinned elsewhere — the three `look` extras (board
// byte-pinned by the task, sign/pile authored here), the two new
// rooms' names/descriptions and their exit wiring, the Item 0 ground
// placement on Lost Property Corner, and the Mo/Tracy voice shapes
// (row 3 dialogue + moved-stamp ambient, row 5's single lost-post
// line).
func TestSliceM5ForumUpgrades(t *testing.T) {
	w := loadWorld(t)
	rooms := roomIndex(w)

	// Row 1: Forum Square's board keyword, byte-exact.
	const wantBoard = "Threads pinned on top, arguments further down, and a note from Mo asking everyone to be nice."
	if got := rooms["routing-table"].Extra["board"]; got != wantBoard {
		t.Errorf("routing-table extra board = %q, want byte-exact %q", got, wantBoard)
	}

	// Row 8: the sign and pile keywords, byte-pinned as authored.
	const wantSign = "The sign reads: you are here — comfortably, and with excellent bench access."
	if got := rooms["next-hop"].Extra["sign"]; got != wantSign {
		t.Errorf("next-hop extra sign = %q, want byte-exact %q", got, wantSign)
	}
	const wantPile = "A drift of lost posts, still warm from the keyboard, each one certain it was about to be famous."
	if got := rooms["blackhole"].Extra["pile"]; got != wantPile {
		t.Errorf("blackhole extra pile = %q, want byte-exact %q", got, wantPile)
	}

	// Row 2: The Thread Garden, north of Comment Alley (one new exit
	// from leak; the reverse rides the garden's south exit).
	tg, ok := rooms["thread-garden"]
	if !ok {
		t.Fatal("room thread-garden missing")
	}
	if tg.Name != "The Thread Garden" {
		t.Errorf("thread-garden name = %q, want byte-exact %q", tg.Name, "The Thread Garden")
	}
	const wantGardenDesc = "Old threads grow here like hedges, pruned by nobody and quoted by everybody. Comment Alley lies south."
	if tg.Description != wantGardenDesc {
		t.Errorf("thread-garden description = %q, want byte-exact %q", tg.Description, wantGardenDesc)
	}
	if !hasExit(rooms["leak"], North, "thread-garden") || !hasExit(tg, South, "leak") {
		t.Errorf("thread-garden wiring: leak north → garden and garden south → leak must both stand")
	}

	// Row 4: Lost Property Corner — the one seeded item and its
	// door pair (the door names pin in TestSliceDoors).
	lpc, ok := rooms["lost-property-corner"]
	if !ok {
		t.Fatal("room lost-property-corner missing")
	}
	if lpc.Name != "Lost Property Corner" {
		t.Errorf("lost-property-corner name = %q, want byte-exact %q", lpc.Name, "Lost Property Corner")
	}
	const wantCornerDesc = "A small corner where things that fell off their posts wait patiently to be claimed. Comment Alley lies east."
	if lpc.Description != wantCornerDesc {
		t.Errorf("lost-property-corner description = %q, want byte-exact %q", lpc.Description, wantCornerDesc)
	}
	if len(lpc.Items) != 1 || lpc.Items[0].Type != "prefix" || lpc.Items[0].In != "" {
		t.Errorf("lost-property-corner items = %+v, want exactly [{prefix}] (the lost label, Item 0 object form)", lpc.Items)
	}
	if !hasExit(rooms["leak"], West, "lost-property-corner") || !hasExit(lpc, East, "leak") {
		t.Errorf("lost-property-corner wiring: leak west → corner and corner east → leak must both stand")
	}
	// M5's two placement rooms only: Lost Property Corner (the label)
	// and — since M6 row 4 — The Power Closet (the toolbox + cookie).
	for _, rm := range w.Rooms {
		if rm.ID != "lost-property-corner" && rm.ID != "pdu" && len(rm.Items) != 0 {
			t.Errorf("room %q: items = %+v, only Lost Property Corner and The Power Closet place items", rm.ID, rm.Items)
		}
	}

	// Rows 3 + 5: the two voice blocks.
	charts := make(map[string]Chartype, len(w.Chartypes))
	for _, c := range w.Chartypes {
		charts[c.ID] = c
	}
	mo, ok := charts["mo-moderator"]
	if !ok {
		t.Fatal("chartype mo-moderator missing")
	}
	if mo.Ambient == nil || mo.Ambient.Every < 100 || mo.Ambient.Every > 14400 ||
		len(mo.Ambient.Lines) < 2 || len(mo.Ambient.Lines) > 4 {
		t.Fatalf("mo-moderator ambient = %+v, want a 2..4 line block inside the rule-9 cadence", mo.Ambient)
	}
	moved := false
	for _, ln := range mo.Ambient.Lines {
		if strings.Contains(ln, `"moved"`) {
			moved = true
		}
	}
	if !moved {
		t.Errorf("mo-moderator ambient = %v, want the thread-stamped \"moved\" flavor line", mo.Ambient.Lines)
	}
	if len(mo.Dialogue) < 2 || len(mo.Dialogue) > 4 {
		t.Fatalf("mo-moderator dialogue = %d entries, want 2..4", len(mo.Dialogue))
	}
	wantMoKeys := [][]string{{"nice"}, {"thread", "threads"}, {"moderate", "moderation", "mod"}}
	if len(mo.Dialogue) != len(wantMoKeys) {
		t.Errorf("mo-moderator dialogue = %d entries, want %d", len(mo.Dialogue), len(wantMoKeys))
	} else {
		for i, want := range wantMoKeys {
			got := mo.Dialogue[i].Keywords
			if len(got) != len(want) {
				t.Errorf("mo dialogue[%d] keywords = %v, want %v", i, got, want)
				continue
			}
			for j := range want {
				if got[j] != want[j] {
					t.Errorf("mo dialogue[%d] keywords = %v, want %v (order pinned)", i, got, want)
					break
				}
			}
		}
	}
	tracy, ok := charts["traceroute"]
	if !ok {
		t.Fatal("chartype traceroute missing")
	}
	if tracy.Ambient == nil || len(tracy.Ambient.Lines) != 1 {
		t.Fatalf("traceroute ambient = %+v, want exactly one line (row 5)", tracy.Ambient)
	}
	if !strings.Contains(tracy.Ambient.Lines[0], "lost-post") {
		t.Errorf("traceroute ambient line = %q, want lost-post notice flavor", tracy.Ambient.Lines[0])
	}
	// S3a: Tracy's commission reply, byte-exact; keywords/schedule stay.
	const wantTracyCommission = "Lost label, last seen near The Lost Posts. There's a glitch gremlin in Comment Alley that keeps peeling them off. Bring one back and I'll make it worth your while."
	if len(tracy.Dialogue) != 1 || len(tracy.Dialogue[0].Keywords) != 2 ||
		tracy.Dialogue[0].Keywords[0] != "commission" || tracy.Dialogue[0].Keywords[1] != "job" ||
		tracy.Dialogue[0].Response != wantTracyCommission {
		t.Errorf("traceroute dialogue = %+v, want single commission/job entry with byte-exact response", tracy.Dialogue)
	}
	if len(tracy.Schedule) != 2 || tracy.Schedule[0] != "routing-table" || tracy.Schedule[1] != "next-hop" {
		t.Errorf("traceroute schedule = %v, want [routing-table next-hop] untouched", tracy.Schedule)
	}
}

// M6 area-6 upgrade (2026-12-31): the market-district rows that are
// not already pinned elsewhere — the three `look` extras (bunting
// byte-pinned by the task), the sticker-wall room's name/description
// and its one-new-exit wiring, the Power Closet's container placement
// (M6 Item 0 shape (a)), the toolbox's off-broker shape, the two new
// charts' stats/placement/voice, and Casey's ambient block with her
// dialogue/schedule/stats untouched. The appended talk step rides
// TestSliceQuestsAdopted; the counts ride TestSliceLoad.
func TestSliceM6MarketUpgrades(t *testing.T) {
	w := loadWorld(t)
	rooms := roomIndex(w)

	// Row 1: Market Gate's bunting keyword, byte-exact.
	const wantBunting = "Rows of little flags, each one a reaction face."
	if got := rooms["patch-panel"].Extra["bunting"]; got != wantBunting {
		t.Errorf("patch-panel extra bunting = %q, want byte-exact %q", got, wantBunting)
	}

	// Row 8: the stalls and chargers keywords, byte-pinned as authored
	// (the chosen reading: stalls belong to The Meme Market, chargers
	// to The Power Closet).
	const wantStalls = "A row of canvas awnings and hand-lettered signs, with a chalkboard where today's joke gets one last polish."
	if got := rooms["cage-row"].Extra["stalls"]; got != wantStalls {
		t.Errorf("cage-row extra stalls = %q, want byte-exact %q", got, wantStalls)
	}
	const wantChargers = "Rows of chargers bolted to the wall in colours nobody would pick, each socket labelled in careful handwriting — and one that has never been used by anybody."
	if got := rooms["pdu"].Extra["chargers"]; got != wantChargers {
		t.Errorf("pdu extra chargers = %q, want byte-exact %q", got, wantChargers)
	}

	// Row 2: The Sticker Wall — the one new room, east of The Meme
	// Market, with the single new exit link on the existing room and
	// its reverse.
	sw, ok := rooms["sticker-wall"]
	if !ok {
		t.Fatal("room sticker-wall missing")
	}
	if sw.Name != "The Sticker Wall" {
		t.Errorf("sticker-wall name = %q, want byte-exact %q", sw.Name, "The Sticker Wall")
	}
	const wantWallDesc = "A wall layered thick with stickers people left behind — punchlines, tiny logos and one extremely pleased frog. The Meme Market lies west."
	if sw.Description != wantWallDesc {
		t.Errorf("sticker-wall description = %q, want byte-exact %q", sw.Description, wantWallDesc)
	}
	if !hasExit(rooms["cage-row"], East, "sticker-wall") || !hasExit(sw, West, "cage-row") {
		t.Errorf("sticker-wall wiring: cage-row east → wall and wall west → cage-row must both stand")
	}
	if len(rooms["cage-row"].Exits) != 4 {
		t.Errorf("cage-row exits = %d, want 4 (its three plus the one new link)", len(rooms["cage-row"].Exits))
	}
	const wantCageDesc = "A row of stalls selling jokes, stickers and reaction pictures. Casey's patch. Market Gate lies west. The Quiet Aisle lies north. The Power Closet lies south. The Sticker Wall lies east."
	if rooms["cage-row"].Description != wantCageDesc {
		t.Errorf("cage-row description = %q, want byte-exact %q", rooms["cage-row"].Description, wantCageDesc)
	}

	// Row 4: The Power Closet's container placement (M6 Item 0 shape
	// (a): the toolbox on the ground, the cookie inside it) and the
	// toolbox's off-broker shape (value 0 → neither board line).
	pduItems := rooms["pdu"].Items
	if len(pduItems) != 2 || pduItems[0].Type != "toolbox" || pduItems[0].In != "" ||
		pduItems[1].Type != "keepalive" || pduItems[1].In != "toolbox" {
		t.Errorf("pdu items = %+v, want exactly [{toolbox} {keepalive in toolbox}]", pduItems)
	}
	var toolbox *Itemtype
	for i := range w.Itemtypes {
		if w.Itemtypes[i].ID == "toolbox" {
			toolbox = &w.Itemtypes[i]
		}
	}
	if toolbox == nil {
		t.Fatal("toolbox itemtype missing")
	}
	if toolbox.Behaviour != "container" || toolbox.Capacity < 1 || toolbox.Value != 0 || toolbox.Price != 0 || toolbox.Stackable {
		t.Errorf("toolbox = %+v, want a capacity ≥ 1 container with no value/price and no stack flag", *toolbox)
	}

	charts := make(map[string]Chartype, len(w.Chartypes))
	for _, c := range w.Chartypes {
		charts[c.ID] = c
	}

	// Row 3: Dex, the creator — R1 townsfolk at the market, voice
	// blocks inside the rule-9 caps.
	dex, ok := charts["dex-creator"]
	if !ok {
		t.Fatal("chartype dex-creator missing")
	}
	if dex.Name != "Dex, the creator" || dex.Room != "cage-row" ||
		dex.HP != 0 || dex.Damage != 0 || dex.XP != 0 || dex.Respawn != 0 || dex.Aggressive {
		t.Errorf("dex-creator = %+v, want R1 townsfolk home cage-row, hp/damage/xp/respawn 0, non-aggressive", dex)
	}
	if len(dex.Dialogue) < 2 || len(dex.Dialogue) > 4 {
		t.Errorf("dex-creator dialogue = %d entries, want 2..4", len(dex.Dialogue))
	}
	if dex.Ambient == nil || dex.Ambient.Every < 100 || dex.Ambient.Every > 14400 ||
		len(dex.Ambient.Lines) < 2 || len(dex.Ambient.Lines) > 4 {
		t.Errorf("dex-creator ambient = %+v, want a 2..4 line block inside the rule-9 cadence", dex.Ambient)
	}

	// Row 7: the clickbait crab — flapper's tier-2 numbers, aggressive,
	// respawn 60, home of the new room, no drops.
	cr, ok := charts["clickbait-crab"]
	if !ok {
		t.Fatal("chartype clickbait-crab missing")
	}
	if cr.Name != "a clickbait crab" || cr.Room != "sticker-wall" || cr.Respawn != 60 ||
		!cr.Aggressive || cr.HP != 18 || cr.Damage != 5 || cr.XP != 16 || len(cr.Drops) != 0 {
		t.Errorf("clickbait-crab = %+v, want article+creature name, home sticker-wall, respawn 60, aggressive, 18/5/16, no drops", cr)
	}
	if !strings.Contains(cr.Description, "claw") {
		t.Errorf("clickbait-crab description = %q, want the one-claw flavor", cr.Description)
	}

	// Row 5: Casey's first ambient block; her dialogue, schedule and
	// stats stay exactly as M2 authored them.
	casey, ok := charts["cage-hand"]
	if !ok {
		t.Fatal("chartype cage-hand missing")
	}
	if casey.Ambient == nil || casey.Ambient.Every < 100 || casey.Ambient.Every > 14400 ||
		len(casey.Ambient.Lines) < 2 || len(casey.Ambient.Lines) > 3 {
		t.Errorf("cage-hand ambient = %+v, want a 2..3 line block inside the rule-9 cadence", casey.Ambient)
	}
	// S3a: Casey's commission reply, byte-exact; keywords/schedule/stats stay.
	const wantCaseyCommission = "A lag slug has moved into the Back Stall and business is crawling. Clear it out and bring me the meme pin it's sitting on."
	if len(casey.Dialogue) != 1 || len(casey.Dialogue[0].Keywords) != 2 ||
		casey.Dialogue[0].Keywords[0] != "commission" || casey.Dialogue[0].Keywords[1] != "job" ||
		casey.Dialogue[0].Response != wantCaseyCommission {
		t.Errorf("cage-hand dialogue = %+v, want single commission/job entry with byte-exact response", casey.Dialogue)
	}
	if len(casey.Schedule) != 2 || casey.Schedule[0] != "cage-row" || casey.Schedule[1] != "cold-aisle" {
		t.Errorf("cage-hand schedule = %v, want [cage-row cold-aisle] untouched", casey.Schedule)
	}
	if casey.HP != 0 || casey.Damage != 0 || casey.XP != 0 || casey.Aggressive || casey.Respawn != 0 {
		t.Errorf("cage-hand stats = %+v, want the giver's 0/0/0 non-aggressive no-respawn shape", casey)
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
