package event

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// wantTypes pins every §2.4 name. Event names are permanent: this
// table may grow only if the design adds a type — never rename.
var wantTypes = map[string]string{
	"session.connected":    TypeSessionConnected,
	"session.disconnected": TypeSessionDisconnected,
	"room.entered":         TypeRoomEntered,
	"room.left":            TypeRoomLeft,
	"chat.spoken":          TypeChatSpoken,
	"chat.whispered":       TypeChatWhispered,
	"page.sent":            TypePageSent,
	"channel.spoken":       TypeChannelSpoken, // D10b
	"mail.sent":            TypeMailSent,      // D11a
	"emote.performed":      TypeEmotePerformed,
	"notice.posted":        TypeNoticePosted,
	"link.announced":       TypeLinkAnnounced,
	"link.withdrawn":       TypeLinkWithdrawn,
	"combat.started":       TypeCombatStarted,
	"combat.damage":        TypeCombatDamage,
	"combat.miss":          TypeCombatMiss,
	"combat.ended":         TypeCombatEnded,
	"character.died":       TypeCharacterDied,
	"character.respawned":  TypeCharacterRespawned,
	"character.xp_gained":  TypeCharacterXPGained,
	"character.level_up":   TypeCharacterLevelUp,
	"item.dropped":         TypeItemDropped,
	"item.acquired":        TypeItemAcquired,
	"item.used":            TypeItemUsed,
	"shop.transaction":     TypeShopTransaction,
	"door.changed":         TypeDoorChanged,
	"quest.accepted":       TypeQuestAccepted,
	"quest.step_advanced":  TypeQuestStepAdvanced,
	"quest.completed":      TypeQuestCompleted,
	"quest.abandoned":      TypeQuestAbandoned,
}

func TestTypeNames(t *testing.T) {
	if len(wantTypes) != 30 {
		t.Fatalf("wantTypes has %d entries, §2.4 defines 30", len(wantTypes))
	}
	for literal, constant := range wantTypes {
		if constant != literal {
			t.Errorf("constant = %q, want literal %q", constant, literal)
		}
	}
	seen := map[string]bool{}
	for _, name := range Types() {
		if seen[name] {
			t.Errorf("duplicate type %q", name)
		}
		seen[name] = true
		if _, ok := wantTypes[name]; !ok {
			t.Errorf("type %q not in the §2.4 table", name)
		}
	}
	if len(Types()) != 30 {
		t.Errorf("Types() has %d entries, want 30", len(Types()))
	}
	for literal := range wantTypes {
		if !seen[literal] {
			t.Errorf("type %q missing from Types()", literal)
		}
	}
}

func TestAudienceCoversEveryType(t *testing.T) {
	valid := map[Audience]bool{
		AudienceRoom: true, AudienceActor: true, AudienceSubject: true,
		AudienceChannel: true, AudienceWorld: true,
	}

	for _, name := range Types() {
		a, ok := AudienceOf(name)
		if !ok {
			t.Errorf("type %q has no audience entry", name)
			continue
		}
		if !valid[a] {
			t.Errorf("type %q: audience %q not in {room, actor, subject, channel, world}", name, a)
		}
	}

	// No audience entry may exist for an unknown type.
	for name := range audience {
		if _, ok := wantTypes[name]; !ok {
			t.Errorf("audience table has entry for non-§2.4 type %q", name)
		}
	}
	if len(audience) != 30 {
		t.Errorf("audience table has %d entries, want 30", len(audience))
	}
}

// TestAudienceSpotChecks pins the audience of the types §2.4 singles
// out: actor-only, world and — since §4.14.3 — the session pair
// (room: others get the line, the actor renders "—").
func TestAudienceSpotChecks(t *testing.T) {
	want := map[string]Audience{
		TypeSessionConnected:    AudienceRoom, // §4.14.3 corrected this entry
		TypeSessionDisconnected: AudienceRoom,
		TypeNoticePosted:        AudienceWorld,
		TypeLinkAnnounced:       AudienceWorld,
		TypeLinkWithdrawn:       AudienceWorld,
		TypeCharacterXPGained:   AudienceActor,
		TypeItemAcquired:        AudienceActor,
		TypeRoomEntered:         AudienceRoom,
		TypeChatSpoken:          AudienceRoom,
		TypePageSent:            AudienceSubject, // D9a
		TypeChannelSpoken:       AudienceChannel, // D10b
		TypeMailSent:            AudienceSubject, // D11a
		TypeCombatDamage:        AudienceRoom,
		TypeShopTransaction:     AudienceRoom,
		TypeQuestAccepted:       AudienceActor, // Q3a §9.3
		TypeQuestStepAdvanced:   AudienceActor,
		TypeQuestCompleted:      AudienceActor,
		TypeQuestAbandoned:      AudienceActor,
	}
	for name, w := range want {
		got, ok := AudienceOf(name)
		if !ok {
			t.Errorf("%q: no audience entry", name)
			continue
		}
		if got != w {
			t.Errorf("%q: audience = %q, want %q", name, got, w)
		}
	}
}

func TestRefKinds(t *testing.T) {
	want := []RefKind{KindCharacter, KindItem, KindRoom, KindRealm, KindSystem}
	if got := RefKinds(); !reflect.DeepEqual(got, want) {
		t.Errorf("RefKinds() = %v, want %v", got, want)
	}
	literals := map[RefKind]string{
		KindCharacter: "character",
		KindItem:      "item",
		KindRoom:      "room",
		KindRealm:     "realm",
		KindSystem:    "system",
	}
	for k, s := range literals {
		if string(k) != s {
			t.Errorf("kind constant = %q, want %q", k, s)
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	in := Event{
		Seq:  42,
		At:   time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
		Type: TypeCombatDamage,
		Actor: Ref{
			Kind: KindCharacter,
			ID:   "c-7",
			Name: "a road-tramp",
		},
		Subject: Ref{
			Kind: KindCharacter,
			ID:   "c-1",
			Name: "the broker",
		},
		Room: "spur",
		Data: map[string]any{"amount": 2, "hp_before": 10, "hp_after": 8},
	}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var out Event
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	// Re-marshal must reproduce the same bytes: encoding/json sorts map
	// keys, and numbers round-trip through float64 in map[string]any.
	raw2, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("re-Marshal: %v", err)
	}
	if string(raw) != string(raw2) {
		t.Errorf("round-trip bytes differ:\n first = %s\nsecond = %s", raw, raw2)
	}
	if out.Seq != in.Seq || out.Type != in.Type || out.Room != in.Room {
		t.Errorf("scalar fields lost: %+v", out)
	}
	if !reflect.DeepEqual(in.Actor, out.Actor) || !reflect.DeepEqual(in.Subject, out.Subject) {
		t.Errorf("refs lost: actor %+v subject %+v", out.Actor, out.Subject)
	}
	if !out.At.Equal(in.At) {
		t.Errorf("at = %v, want %v", out.At, in.At)
	}
	if out.At.Location() != time.UTC {
		t.Errorf("at location = %v, want UTC", out.At.Location())
	}
	if got := out.Data["amount"]; got != float64(2) {
		t.Errorf("data[amount] = %v (%T), want 2", got, got)
	}

	// Lowercase §2.2 keys decode as specified.
	fixture := `{"seq":1,"at":"2026-12-23T12:00:00Z","type":"notice.posted",` +
		`"actor":{"kind":"character","id":"c-1","name":"the broker"},` +
		`"subject":{"kind":"","id":"","name":""},"room":"exchange",` +
		`"data":{"text":"post at six"}}`
	var ev Event
	if err := json.Unmarshal([]byte(fixture), &ev); err != nil {
		t.Fatalf("fixture decode: %v", err)
	}
	if ev.Seq != 1 || ev.Type != TypeNoticePosted || ev.Room != "exchange" {
		t.Errorf("fixture decoded to %+v", ev)
	}
	if ev.Actor.Kind != KindCharacter || ev.Actor.ID != "c-1" {
		t.Errorf("actor = %+v", ev.Actor)
	}
	if ev.Data["text"] != "post at six" {
		t.Errorf("data = %+v", ev.Data)
	}
	if !ev.At.Equal(time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("at = %v", ev.At)
	}

	// World-caused events carry the zero Ref.
	world := Event{Seq: 2, Type: TypeLinkAnnounced, Room: "gate"}
	raw, err = json.Marshal(world)
	if err != nil {
		t.Fatalf("Marshal world event: %v", err)
	}
	var back Event
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("Unmarshal world event: %v", err)
	}
	raw2, err = json.Marshal(back)
	if err != nil {
		t.Fatalf("re-Marshal world event: %v", err)
	}
	if string(raw) != string(raw2) {
		t.Errorf("world round-trip bytes differ:\n first = %s\nsecond = %s", raw, raw2)
	}
	if back.Actor != (Ref{}) || back.Subject != (Ref{}) || back.Data != nil {
		t.Errorf("world event refs/data not zero: %+v", back)
	}
}
