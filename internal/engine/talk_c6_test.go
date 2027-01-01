package engine

// C6 (owner-notes T09, locked decision C6): `talk`, the parse-routed
// `ask <npc> about <topic>` and `quests` (alias `commissions`). The
// D5 dialogue path on demand — the same reply event and commission
// accept a matching `say` draws — the pinned nothing-to-say line, the
// accepted-commission listing (`name — next step`, the §5.6 format
// gap) and the target resolution (C10 three-way, same rule as
// resolveTarget and the handler-side twins). Session refusals carry
// no event; the reply rides chat.spoken and the existing quest
// events — events stay 30, verbs 43. C10 runs against the CURRENT
// shipped display names (renames not yet applied).

import (
	"reflect"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// talkFixture builds alice in the exchange with one "a traceroute"
// NPC there — its chartype carries the commission dialogue — and the
// given quests (giver traceroute). The chart is appended (content
// order last), not seeded; the instance is added by hand.
func talkFixture(t *testing.T, seed uint64, quests ...content.Quest) (*Engine, *Sink) {
	t.Helper()
	e := newTestEngine(seed)
	e.world.Chartypes = append(e.world.Chartypes, content.Chartype{
		ID: "traceroute", Name: "a traceroute", Description: "d",
		HP: 10, Room: "exchange",
		Dialogue: commissionDialogue(),
	})
	e.st.Characters["npc-traceroute"] = &store.Character{
		ID: "npc-traceroute", Name: "a traceroute", Chartype: "traceroute",
		Room: "exchange", HP: 10, MaxHP: 10,
	}
	e.world.Quests = append(e.world.Quests, quests...)
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})
	return e, sink
}

// traceRouteQuest is the shipped quest's shape: name "Trace the
// Route", giver traceroute, one goto step — the `quests` listing pin.
func traceRouteQuest() content.Quest {
	return content.Quest{
		ID: "trace-the-route", Name: "Trace the Route", Giver: "traceroute",
		Steps: []content.QuestStep{{Kind: content.StepGoto, Target: "blackhole"}},
	}
}

// zeroStamp zeroes seq and the wall-clock stamp so two engines'
// journals compare on content (type, actor, subject, room, data).
func zeroStamp(evs []event.Event) []event.Event {
	out := make([]event.Event, len(evs))
	copy(out, evs)
	for i := range out {
		out[i].Seq = 0
		out[i].At = time.Time{}
	}
	return out
}

// `talk traceroute` and `ask traceroute about commission` reproduce
// the `say commission` reply + commission accept exactly: the say
// journal minus the player's own chat.spoken — same order, same
// payload — and the accepted record lands identically.
func TestTalkReproducesSayCommissionAccept(t *testing.T) {
	q := traceRouteQuest()

	eSay, sinkSay := talkFixture(t, 301, q)
	runLine(t, eSay, sinkSay, "say commission")
	sayEvs := eSay.log.Events()
	if len(sayEvs) != 3 {
		t.Fatalf("say journal = %d events, want 3 (say + reply + accepted): %+v",
			len(sayEvs), sayEvs)
	}
	want := []string{event.TypeChatSpoken, event.TypeChatSpoken, event.TypeQuestAccepted}
	for i, w := range want {
		if sayEvs[i].Type != w {
			t.Fatalf("say journal[%d] = %q, want %q", i, sayEvs[i].Type, w)
		}
	}

	for _, line := range []string{"talk traceroute", "ask traceroute about commission"} {
		e, sink := talkFixture(t, 301, q)
		runLine(t, e, sink, line)
		evs := e.log.Events()
		// Reply + accept only — the player's own say is the one
		// piece talk does not reproduce.
		if len(evs) != 2 {
			t.Fatalf("%q journal = %d events, want 2: %+v", line, len(evs), evs)
		}
		got, wantEvs := zeroStamp(evs), zeroStamp(sayEvs[1:])
		if !reflect.DeepEqual(got, wantEvs) {
			t.Errorf("%q journal =\n%+v\nwant\n%+v", line, got, wantEvs)
		}
		alice := e.st.Characters["ch_aaa"]
		qs, ok := alice.Quests["trace-the-route"]
		if !ok || qs.Status != store.QuestAccepted || qs.Step != 0 {
			t.Errorf("%q after: quests = %+v, want trace-the-route accepted step 0",
				line, alice.Quests)
		}
	}
}

// The §5.6 pinned nothing-to-say line: `talk broker` near the
// dialogue-less broker, an unknown `ask` topic, and a player target
// all answer it — templated with the target's display name minus its
// leading article (the §5.6 gap; the broker pin is byte-exact).
// Session refusal, no event.
func TestTalkNothingToSayLine(t *testing.T) {
	e, sink := talkFixture(t, 302)
	// The fixture world ships no factor chartype — append it so the
	// dialogue-less chartype path (chart present, Dialogue empty) is
	// the one under test, as in the shipped content.
	e.world.Chartypes = append(e.world.Chartypes, content.Chartype{
		ID: "factor", Name: "the broker", Description: "d",
	})

	for _, tc := range []struct{ line, want string }{
		{"talk broker", "The broker has nothing to say."},
		{"ask traceroute about frobnicate", "The traceroute has nothing to say."},
		{"talk victim", "The victim has nothing to say."}, // a player has no dialogue
	} {
		runLine(t, e, sink, tc.line)
		if it := <-sink.C(); it.Event != nil || it.Refusal != tc.want ||
			len(it.Lines) != 0 {
			t.Errorf("%q = %+v, want the refusal %q alone", tc.line, it, tc.want)
		}
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (talk refusals emit no event)", got)
	}
}

// Talk's target resolution follows C10: any-word and article forms
// resolve, two matches answer `Which one: …?` with the listed forms,
// an absent target gets the no-target refusal. Session-only.
func TestTalkTargetResolution(t *testing.T) {
	e, sink := talkFixture(t, 304)
	e.st.Characters["ch_cage"] = &store.Character{
		ID: "ch_cage", Name: "a cage hand", Room: "exchange",
	}
	e.st.Characters["ch_handy"] = &store.Character{
		ID: "ch_handy", Name: "handy worker", Room: "exchange",
	}

	// Unique hits — any-word ("worker" is not a name prefix) and the
	// article-normalized form; these fixture NPCs carry no dialogue,
	// so the answer is the nothing-to-say line.
	for line, want := range map[string]string{
		"talk worker": "The handy worker has nothing to say.",
		"talk cage":   "The cage hand has nothing to say.",
	} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Event != nil || it.Refusal != want {
			t.Errorf("%q = %+v, want refusal %q", line, it, want)
		}
	}

	// Two matches keep `Which one: …?` with the listed forms in
	// listed-form CI order.
	runLine(t, e, sink, "talk hand")
	if it := <-sink.C(); it.Refusal != "Which one: a cage hand, handy worker?" {
		t.Errorf("talk hand = %+v, want the listed-form ambiguity", it)
	}

	// No match: the §3.3 no-target refusal.
	runLine(t, e, sink, "talk ghost")
	if it := <-sink.C(); it.Refusal != "No one here by that name." {
		t.Errorf("talk ghost = %+v, want the no-target refusal", it)
	}
	if got := e.log.NextSeq(); got != 1 {
		t.Errorf("next_seq = %d, want 1 (talk refusals emit no event)", got)
	}
}

// `quests` (and the `commissions` alias): none accepted → the pinned
// empty line; after a talk accept → one line per commission, name —
// next step, content order. Session lines, no event.
func TestQuestsListing(t *testing.T) {
	e, sink := talkFixture(t, 303, traceRouteQuest())

	runLine(t, e, sink, "quests")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != "You have no commissions." {
		t.Fatalf("quests (empty) = %+v, want the pinned empty line", it)
	}

	// Accept via talk, drain the reply + accepted events.
	runLine(t, e, sink, "talk traceroute")
	collect(sink)

	// The accepted listing through the alias: `name — next step`
	// (§5.6 format gap — simplest form; the step as authored).
	runLine(t, e, sink, "commissions")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != "Trace the Route — goto blackhole" {
		t.Errorf("commissions = %+v, want the accepted listing", it)
	}
	if got := e.log.NextSeq(); got != 3 {
		t.Errorf("next_seq = %d, want 3 (talk reply + accepted only)", got)
	}
}

// S2 display: a kill step in the `quests` listing reads
// `name — Clear <target>` — the StepKill data kind stays "kill",
// only the player-facing rendering changes.
func TestQuestsListingKillStepClears(t *testing.T) {
	q := content.Quest{
		ID: "cull-the-clickbait", Name: "Cull the Clickbait", Giver: "traceroute",
		Steps: []content.QuestStep{{Kind: content.StepKill, Target: "clickbait-crab"}},
	}
	e, sink := talkFixture(t, 304, q)
	e.st.Characters["ch_aaa"].Quests = map[string]*store.QuestState{
		"cull-the-clickbait": {Status: store.QuestAccepted},
	}

	runLine(t, e, sink, "quests")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != "Cull the Clickbait — Clear clickbait-crab" {
		t.Errorf("quests (kill step) = %+v, want %q", it, "Cull the Clickbait — Clear clickbait-crab")
	}
}
