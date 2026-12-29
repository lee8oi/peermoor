package event

import (
	"testing"
	"time"
)

func TestAppendAssignsMonotonicSeq(t *testing.T) {
	l := New()

	var got []uint64
	for i := 0; i < 10; i++ {
		ev := l.Append(Event{Seq: 9999, Type: TypeChatSpoken, Room: "spur"}) // input seq ignored
		got = append(got, ev.Seq)
	}
	for i, seq := range got {
		want := uint64(i + 1)
		if seq != want {
			t.Fatalf("seq[%d] = %d, want %d", i, seq, want)
		}
	}

	// Reads never rewind or reuse seq.
	if len(l.Since(0)) != 10 {
		t.Fatalf("Since(0) = %d events, want 10", len(l.Since(0)))
	}
	ev := l.Append(Event{Type: TypeRoomLeft, Room: "spur"})
	if ev.Seq != 11 {
		t.Errorf("seq after reads = %d, want 11 (never reused)", ev.Seq)
	}

	// Stored events carry their assigned seq, in order.
	all := l.Events()
	if len(all) != 11 {
		t.Fatalf("Events() = %d, want 11", len(all))
	}
	for i, e := range all {
		if e.Seq != uint64(i+1) {
			t.Errorf("stored seq[%d] = %d, want %d", i, e.Seq, i+1)
		}
	}
	for i := 1; i < len(all); i++ {
		if all[i].Seq <= all[i-1].Seq {
			t.Fatalf("seq not strictly increasing at %d: %d then %d", i, all[i-1].Seq, all[i].Seq)
		}
	}
}

func TestAppendStampsAt(t *testing.T) {
	l := New()
	before := time.Now().UTC().Add(-time.Second)
	ev := l.Append(Event{Type: TypeSessionConnected, Room: "exchange"})
	if ev.At.Before(before) {
		t.Errorf("zero At not stamped: %v", ev.At)
	}
	if ev.At.Location() != time.UTC {
		t.Errorf("At location = %v, want UTC", ev.At.Location())
	}

	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ev2 := l.Append(Event{Type: TypeRoomEntered, At: at})
	if !ev2.At.Equal(at) {
		t.Errorf("explicit At overwritten: %v, want %v", ev2.At, at)
	}
}

// sliceWorld builds a small log covering the audience classes.
func sliceWorld(t *testing.T) *Log {
	t.Helper()
	l := New()
	l.Append(Event{Type: TypeChatSpoken, Room: "spur", Actor: Ref{Kind: KindCharacter, ID: "c-2"}})
	l.Append(Event{Type: TypeChatSpoken, Room: "cut", Actor: Ref{Kind: KindCharacter, ID: "c-3"}})
	l.Append(Event{Type: TypeNoticePosted, Room: "exchange", Actor: Ref{Kind: KindCharacter, ID: "c-1"}, Data: map[string]any{"text": "post at six"}})
	l.Append(Event{Type: TypeLinkWithdrawn, Room: "gate", Actor: Ref{Kind: KindSystem}})
	l.Append(Event{Type: TypeCharacterXPGained, Room: "", Actor: Ref{Kind: KindSystem}, Subject: Ref{Kind: KindCharacter, ID: "c-1"}, Data: map[string]any{"amount": 6, "total": 6}})
	l.Append(Event{Type: TypeRoomEntered, Room: "gate", Actor: Ref{Kind: KindCharacter, ID: "c-1"}})
	return l
}

func typesOf(evs []Event) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.Type
	}
	return out
}

func TestSeesRoomAudience(t *testing.T) {
	inSpur := Observer{ID: "c-9", Room: "spur"}
	inCut := Observer{ID: "c-8", Room: "cut"}
	elsewhere := Observer{ID: "c-7", Room: "yard"}

	spurChat := Event{Type: TypeChatSpoken, Room: "spur"}
	cutChat := Event{Type: TypeChatSpoken, Room: "cut"}

	if !Sees(spurChat, inSpur) {
		t.Error("session in spur must see spur chat")
	}
	if Sees(spurChat, inCut) || Sees(spurChat, elsewhere) {
		t.Error("spur chat must not leave spur")
	}
	if !Sees(cutChat, inCut) {
		t.Error("session in cut must see cut chat")
	}
	// Empty-room events never leak into a room.
	if Sees(Event{Type: TypeChatSpoken, Room: ""}, inSpur) {
		t.Error("room-audience event with no room must not be delivered")
	}
}

func TestSeesActorAudience(t *testing.T) {
	xp := Event{
		Type:    TypeCharacterXPGained,
		Actor:   Ref{Kind: KindSystem},
		Subject: Ref{Kind: KindCharacter, ID: "c-1"},
	}
	self := Observer{ID: "c-1", Room: "spur"}
	other := Observer{ID: "c-2", Room: "spur"}
	bare := Observer{}

	if !Sees(xp, self) {
		t.Error("actor must see own xp_gained")
	}
	if Sees(xp, other) {
		t.Error("xp_gained is actor-only")
	}
	if Sees(xp, bare) {
		t.Error("bare session must not see actor-only events")
	}
	// A system-caused actor-audience event reaches nobody by id match
	// unless the observer shares the (empty) id — which we exclude.
	sys := Event{Type: TypeCharacterXPGained, Actor: Ref{Kind: KindSystem}}
	if Sees(sys, bare) {
		t.Error("zero-id actor must not match a bare session")
	}
}

// D9a: audience subject reaches only the subject's session — never
// the actor's and never a room-mate's.
func TestSeesSubjectAudience(t *testing.T) {
	page := Event{
		Type:    TypePageSent,
		Actor:   Ref{Kind: KindCharacter, ID: "c-1", Name: "alice"},
		Subject: Ref{Kind: KindCharacter, ID: "c-2", Name: "bob"},
		Room:    "exchange",
	}
	subject := Observer{ID: "c-2", Room: "gate"} // different room
	actor := Observer{ID: "c-1", Room: "exchange"}
	other := Observer{ID: "c-3", Room: "exchange"}
	bare := Observer{}

	if !Sees(page, subject) {
		t.Error("subject must see page.sent")
	}
	if Sees(page, actor) {
		t.Error("page.sent is subject-only — actor must not see it")
	}
	if Sees(page, other) {
		t.Error("page.sent is not room audience")
	}
	if Sees(page, bare) {
		t.Error("bare session must not see subject-only events")
	}
}

// D10b: audience channel reaches only sessions subscribed to data
// `channel` — membership, not room. The actor is included exactly
// when subscribed (an Observer built without the channel set — the
// engine-push landmine — delivers nothing, not even the self view).
func TestSeesChannelAudience(t *testing.T) {
	spoken := Event{
		Type:  TypeChannelSpoken,
		Actor: Ref{Kind: KindCharacter, ID: "c-1", Name: "alice"},
		Room:  "exchange",
		Data:  map[string]any{"channel": "ooc", "text": "hi"},
	}
	member := Observer{ID: "c-1", Room: "exchange", Channels: map[string]string{"ooc": ""}}
	// A second member in a different room still sees it.
	otherMember := Observer{ID: "c-2", Room: "gate", Channels: map[string]string{"ooc": "AFK"}}
	// Subscribed to another channel only.
	nonMember := Observer{ID: "c-3", Room: "exchange", Channels: map[string]string{"tech": ""}}
	noChannels := Observer{ID: "c-4", Room: "exchange"}
	bare := Observer{}

	if !Sees(spoken, member) {
		t.Error("member must see channel.spoken (actor self view)")
	}
	if !Sees(spoken, otherMember) {
		t.Error("a member in another room must see channel.spoken")
	}
	if Sees(spoken, nonMember) {
		t.Error("a non-subscriber must not see channel.spoken")
	}
	if Sees(spoken, noChannels) {
		t.Error("a session with no channels must not see channel.spoken")
	}
	if Sees(spoken, bare) {
		t.Error("bare session must not see channel.spoken")
	}
	// The channel key decides: an unknown/absent data.channel
	// delivers to nobody, whatever the observer carries.
	noKey := Event{Type: TypeChannelSpoken, Actor: spoken.Actor}
	if Sees(noKey, member) {
		t.Error("channel.spoken without a data.channel must not be delivered")
	}
	// Room is irrelevant: a member standing elsewhere still sees it.
	away := Observer{ID: "c-2", Room: "spur", Channels: map[string]string{"ooc": ""}}
	if !Sees(spoken, away) {
		t.Error("channel audience must ignore the room")
	}
}

func TestSeesWorldAudience(t *testing.T) {
	notice := Event{Type: TypeNoticePosted, Room: "exchange"}
	link := Event{Type: TypeLinkWithdrawn, Room: "gate"}

	observers := []Observer{
		{ID: "c-1", Room: "spur"},
		{ID: "c-2", Room: "exchange"},
		{}, // attached session, no character, no room
	}
	for _, obs := range observers {
		if !Sees(notice, obs) {
			t.Errorf("notice.world must reach observer %+v", obs)
		}
		if !Sees(link, obs) {
			t.Errorf("link.withdrawn must reach observer %+v", obs)
		}
	}
}

func TestSeesActorSelfViewOfRoomEvents(t *testing.T) {
	entered := Event{
		Type:  TypeRoomEntered,
		Room:  "gate",
		Actor: Ref{Kind: KindCharacter, ID: "c-1"},
	}
	// The actor gets the self view even when standing elsewhere.
	if !Sees(entered, Observer{ID: "c-1", Room: "yard"}) {
		t.Error("actor must receive own room event (self view)")
	}
	// Others receive it only from inside the room.
	if !Sees(entered, Observer{ID: "c-2", Room: "gate"}) {
		t.Error("co-room session must receive room event")
	}
	if Sees(entered, Observer{ID: "c-2", Room: "yard"}) {
		t.Error("out-of-room session must not receive room event")
	}
}

func TestSeesUnknownTypeNotDelivered(t *testing.T) {
	obs := Observer{ID: "c-1", Room: "spur"}
	if Sees(Event{Type: "bogus.verb", Room: "spur"}, obs) {
		t.Error("types outside the §2.4 set must not be delivered")
	}
}

func TestViewFiltersAndOrders(t *testing.T) {
	l := sliceWorld(t)

	// Session in spur: own-room chat, the world notice and link, and
	// nothing from cut; xp_gained is actor-only (c-1, not c-9).
	inSpur := Observer{ID: "c-9", Room: "spur"}
	got := typesOf(l.View(inSpur, 0))
	want := []string{TypeChatSpoken, TypeNoticePosted, TypeLinkWithdrawn}
	if len(got) != len(want) {
		t.Fatalf("View(spur) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("View(spur)[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	// Actor c-1: world events, own xp, own room.entered — but not the
	// spur/cut chats.
	actor := Observer{ID: "c-1", Room: "gate"}
	got = typesOf(l.View(actor, 0))
	want = []string{TypeNoticePosted, TypeLinkWithdrawn, TypeCharacterXPGained, TypeRoomEntered}
	if len(got) != len(want) {
		t.Fatalf("View(c-1) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("View(c-1)[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	// after: only events with seq greater than the cursor, still ordered.
	after := l.View(inSpur, 0)
	if len(after) < 2 {
		t.Fatalf("need at least 2 delivered events, got %d", len(after))
	}
	cursor := after[0].Seq
	rest := l.View(inSpur, cursor)
	if len(rest) != len(after)-1 {
		t.Fatalf("View(after cursor) = %d events, want %d", len(rest), len(after)-1)
	}
	var last uint64
	for _, ev := range rest {
		if ev.Seq <= cursor {
			t.Errorf("event seq %d not greater than cursor %d", ev.Seq, cursor)
		}
		if ev.Seq <= last {
			t.Errorf("view not in seq order: %d after %d", ev.Seq, last)
		}
		last = ev.Seq
	}
}

func TestViewDoesNotMutateEvents(t *testing.T) {
	l := sliceWorld(t)
	before := l.Events()

	inSpur := Observer{ID: "c-9", Room: "spur"}
	l.View(inSpur, 0)

	after := l.Events()
	for i := range before {
		if before[i].Seq != after[i].Seq || before[i].Type != after[i].Type || before[i].Room != after[i].Room {
			t.Fatalf("stored event %d changed across a read", i)
		}
	}
}

// --- F2 / §4.1: next_seq restore ------------------------------------------

func TestNewWithNextContinuesSeq(t *testing.T) {
	l := NewWithNext(50)
	if got := l.NextSeq(); got != 50 {
		t.Fatalf("NextSeq before append = %d, want 50", got)
	}
	ev := l.Append(Event{Type: TypeChatSpoken, Room: "gate"})
	if ev.Seq != 50 {
		t.Errorf("first seq = %d, want 50 (continue, not restart)", ev.Seq)
	}
	if got := l.NextSeq(); got != 51 {
		t.Errorf("NextSeq after append = %d, want 51", got)
	}
	ev = l.Append(Event{Type: TypeChatSpoken, Room: "gate"})
	if ev.Seq != 51 {
		t.Errorf("second seq = %d, want 51", ev.Seq)
	}
}

func TestNewWithNextClampsZero(t *testing.T) {
	// state.json starts at next_seq 0 on a fresh world: that means
	// "start at 1", never seq 0 (§4.1).
	l := NewWithNext(0)
	ev := l.Append(Event{Type: TypeChatSpoken})
	if ev.Seq != 1 {
		t.Errorf("seq from next=0 = %d, want 1", ev.Seq)
	}
	if NewWithNext(0).NextSeq() != 1 {
		t.Error("NewWithNext(0) must clamp to 1")
	}
}

func TestNewWithNextSimulatedRestart(t *testing.T) {
	// A run emits some events, the world stops, next_seq persists,
	// and a new log continues — gaps legal, never renumbered, never
	// back to 1.
	first := New()
	first.Append(Event{Type: TypeChatSpoken})
	first.Append(Event{Type: TypeChatSpoken})
	next := first.NextSeq() // 3, persisted as next_seq

	second := NewWithNext(next)
	ev := second.Append(Event{Type: TypeChatSpoken})
	if ev.Seq != 3 {
		t.Errorf("restarted first seq = %d, want 3 (continue)", ev.Seq)
	}
	if ev.Seq == 1 {
		t.Error("restart must not send seq back to 1")
	}

	// A gap in the persisted next_seq is legal: it is used as-is.
	gapped := NewWithNext(100)
	if ev := gapped.Append(Event{Type: TypeChatSpoken}); ev.Seq != 100 {
		t.Errorf("gapped seq = %d, want 100 (never renumber)", ev.Seq)
	}
}

// --- F7: the in-memory ring -----------------------------------------------

func TestRingCapsOldestDroppedSeqKeepsCounting(t *testing.T) {
	l := New()
	total := DefaultCap + 25
	for i := 0; i < total; i++ {
		l.Append(Event{Type: TypeChatSpoken, Room: "spur"})
	}

	// The ring caps retention at DefaultCap (§4.10 F7).
	if got := l.Len(); got != DefaultCap {
		t.Fatalf("Len = %d, want the ring cap %d", got, DefaultCap)
	}
	all := l.Events()
	if len(all) != DefaultCap {
		t.Fatalf("Events() = %d, want %d", len(all), DefaultCap)
	}

	// The oldest events are gone; the newest are kept, in order.
	first, last := all[0].Seq, all[len(all)-1].Seq
	if want := uint64(total - DefaultCap + 1); first != want {
		t.Errorf("oldest retained seq = %d, want %d (oldest dropped)", first, want)
	}
	if last != uint64(total) {
		t.Errorf("newest seq = %d, want %d", last, total)
	}
	for i := 1; i < len(all); i++ {
		if all[i].Seq != all[i-1].Seq+1 {
			t.Fatalf("retained window broken at %d: %d then %d", i, all[i-1].Seq, all[i].Seq)
		}
	}

	// Seq kept increasing across the drops: never reused, never
	// renumbered (§4.1).
	if got := l.NextSeq(); got != uint64(total+1) {
		t.Errorf("NextSeq = %d, want %d (drops consume no seqs)", got, total+1)
	}

	// Since sees only the retained window — a cursor older than the
	// ring returns the retained events and nothing more (gap legal).
	if got := l.Since(0); len(got) != DefaultCap || got[0].Seq != first {
		t.Errorf("Since(0) = %d events starting at %d, want %d starting at %d",
			len(got), got[0].Seq, DefaultCap, first)
	}
	if got := l.Since(uint64(total - 5)); len(got) != 5 {
		t.Errorf("Since(total-5) = %d events, want 5", len(got))
	}
	if got := l.Since(uint64(total)); len(got) != 0 {
		t.Errorf("Since(total) = %d events, want 0", len(got))
	}
}
