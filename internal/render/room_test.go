package render

import (
	"reflect"
	"strings"
	"testing"
)

func TestRoomBlockFull(t *testing.T) {
	obs := Observer{ID: "c-me", Name: "mara"}
	got := RoomBlock(stubSnap{}, "exchange", obs)
	want := []string{
		"The Exchange",
		"You stand in a brick square.",
		"",
		"Exits: north.",
		"You see a brass token.",
		"Also here: the broker.", // mara is the observer
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}
}

func TestRoomBlockExitOrder(t *testing.T) {
	// Exits arrive unordered; the block lists them N, S, E, W.
	got := RoomBlock(stubSnap{}, "gate", Observer{Name: "mara"})
	want := []string{
		"The Gate",
		"You stand at the border.",
		"",
		"Exits: north, south.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}
}

func TestRoomBlockOmitsAbsentSections(t *testing.T) {
	// A bare room: no exits, no ground, no others — no blank line
	// either, because no section follows the description.
	bare := bareSnap{}
	got := RoomBlock(bare, "yard", Observer{Name: "mara"})
	want := []string{"The Yard", "A yard of packed dirt."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}

	// Exits present but no ground/others: blank line, then Exits only.
	got = RoomBlock(bare, "spur", Observer{Name: "mara"})
	want = []string{
		"The Spur",
		"Fork in the road.",
		"",
		"Exits: east.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}
}

func TestRoomBlockOthersArrivalOrder(t *testing.T) {
	arrival := arrivalSnap{}
	got := RoomBlock(arrival, "room", Observer{Name: "observer"})
	var also string
	for _, l := range got {
		if strings.HasPrefix(l, "Also here:") {
			also = l
		}
	}
	if also != "Also here: first, second, third." {
		t.Errorf("got %q, want arrival order preserved", also)
	}
}

// D12 §5.5: Also here lists each character by listed form — the sdesc
// when set, else the display name — sorted case-insensitively by that
// string (not by name order).
func TestRoomBlockListedFormOrder(t *testing.T) {
	got := RoomBlock(listedSnap{}, "room", Observer{Name: "observer"})
	var also string
	for _, l := range got {
		if strings.HasPrefix(l, "Also here:") {
			also = l
		}
	}
	want := "Also here: alice, apple seller, Big Man, tall clerk."
	if also != want {
		t.Errorf("got %q, want %q", also, want)
	}
}

func TestRoomBlockUnknownRoom(t *testing.T) {
	got := RoomBlock(stubSnap{}, "nowhere", Observer{})
	if !reflect.DeepEqual(got, []string{"nowhere"}) {
		t.Errorf("got %#v", got)
	}
}

// bareSnap: one room with a description but nothing else.
type bareSnap struct{}

func (bareSnap) Room(slug string) (string, string, []string, bool) {
	switch slug {
	case "yard":
		return "The Yard", "A yard of packed dirt.", nil, true
	case "spur":
		return "The Spur", "Fork in the road.", []string{"east"}, true
	}
	return "", "", nil, false
}
func (bareSnap) Ground(string) []string             { return nil }
func (bareSnap) Characters(string) []Character      { return nil }
func (bareSnap) ItemtypeName(string) (string, bool) { return "", false }
func (bareSnap) ChannelName(string) (string, bool)  { return "", false }

// arrivalSnap: three characters, arrival order first, second, third.
type arrivalSnap struct{}

func (arrivalSnap) Room(string) (string, string, []string, bool) {
	return "A Room", "Describe it.", nil, true
}
func (arrivalSnap) Ground(string) []string { return nil }
func (arrivalSnap) Characters(string) []Character {
	return []Character{
		{ID: "c-1", Name: "first"},
		{ID: "c-2", Name: "second"},
		{ID: "c-3", Name: "third"},
	}
}
func (arrivalSnap) ItemtypeName(string) (string, bool) { return "", false }
func (arrivalSnap) ChannelName(string) (string, bool)  { return "", false }

// listedSnap: D12 fixture — sdesc characters mixed with name-only
// characters, arrival order deliberately not the listed-form order.
type listedSnap struct{}

func (listedSnap) Room(string) (string, string, []string, bool) {
	return "A Room", "Describe it.", nil, true
}
func (listedSnap) Ground(string) []string { return nil }
func (listedSnap) Characters(string) []Character {
	return []Character{
		{ID: "c-1", Name: "zoe", Sdesc: "tall clerk"},
		{ID: "c-2", Name: "alice"}, // no sdesc → display name
		{ID: "c-3", Name: "bob", Sdesc: "Big Man"},
		{ID: "c-4", Name: "carol", Sdesc: "apple seller"},
	}
}
func (listedSnap) ItemtypeName(string) (string, bool) { return "", false }
func (listedSnap) ChannelName(string) (string, bool)  { return "", false }
