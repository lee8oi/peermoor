package engine

// Q2b §9.2 build (task 073): the four step triggers wired to their
// Step phases, accept-on-D5-with-giver (content order, cap 3),
// cascade, completion payout, abandon key-removal, repeatable
// re-accept, and the §4.2 `quests` writes. 076 attached the four
// quest events at the transition points and wired the `abandon`
// verb (counts after 075: 40 verbs, 30 event types).

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// questFixture layers quests onto the voice fixture: alice in the
// exchange, one tester NPC there whose chartype carries the given D5
// dialogue (the accept channel needs a keyword that answers).
func questFixture(t *testing.T, seed uint64, dialogue []content.DialogueEntry, quests ...content.Quest) (*Engine, *Sink) {
	t.Helper()
	e, sink := voiceFixture(t, seed, nil, dialogue)
	e.world.Quests = append(e.world.Quests, quests...)
	return e, sink
}

// commissionDialogue is the D5 entry a test says to fire the accept
// channel (and the talk trigger when the step targets the tester).
func commissionDialogue() []content.DialogueEntry {
	return []content.DialogueEntry{
		{Keywords: []string{"commission"}, Response: "A task for you."},
	}
}

// gotoQuest is the simplest content quest: one goto step, no reward.
func gotoQuest(id, target string) content.Quest {
	return content.Quest{
		ID: id, Name: id, Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepGoto, Target: target}},
	}
}

// seedAccepted installs an accepted entry directly — trigger tests
// that do not exercise the accept channel itself start here.
func seedAccepted(c *store.Character, questIDs ...string) {
	if c.Quests == nil {
		c.Quests = map[string]*store.QuestState{}
	}
	for _, id := range questIDs {
		c.Quests[id] = &store.QuestState{Status: store.QuestAccepted}
	}
}

// openFight installs a live engagement whose next round is due now.
func openFight(e *Engine, attacker, defender string) {
	e.combat = append(e.combat, engagement{
		attacker: attacker, defender: defender, next: e.st.Tick,
	})
}

// fightToDeath steps until the defender is dead (bounded). The
// attacker strikes first each round (§4.9.2), and a 1-HP victim
// falls on the first landed blow.
func fightToDeath(t *testing.T, e *Engine, defender string) {
	t.Helper()
	vic := e.st.Characters[defender]
	for i := 0; i < 500 && !vic.Dead; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
	if !vic.Dead {
		t.Fatalf("%s never died", defender)
	}
}

// Accept rides an existing D5 reply: the giver's keyword fire writes
// the accepted entry (step 0), the journal gains the say, the reply
// and quest.accepted (076), and an NPC never carries a key.
func TestQuestAcceptOnGiverDialogueFire(t *testing.T) {
	e, sink := questFixture(t, 10, commissionDialogue(), gotoQuest("q-haul", "gate"))

	runLine(t, e, sink, "say commission")
	alice := e.st.Characters["ch_aaa"]
	qs, ok := alice.Quests["q-haul"]
	if !ok || qs.Status != store.QuestAccepted || qs.Step != 0 || qs.Progress != 0 {
		t.Fatalf("after fire: quests = %+v, want accepted step 0", alice.Quests)
	}
	// Say, reply, then quest.accepted — the accept event rides the
	// D5 fire's phase slice (§9.3 emission map, under the cap).
	evs := e.log.Events()
	if len(evs) != 3 {
		t.Fatalf("journal = %d events, want 3 (say + reply + accepted): %+v", len(evs), evs)
	}
	want := []string{event.TypeChatSpoken, event.TypeChatSpoken, event.TypeQuestAccepted}
	for i, w := range want {
		if evs[i].Type != w {
			t.Errorf("journal[%d] = %q, want %q", i, evs[i].Type, w)
		}
	}
	if a := evs[2].Actor; a.ID != alice.ID {
		t.Errorf("accepted actor = %+v, want alice", a)
	}
	if d := evs[2].Data; d["quest"] != "q-haul" || d["name"] != "q-haul" {
		t.Errorf("accepted data = %+v, want quest/name q-haul baked at emit", d)
	}
	if npc := e.st.Characters["npc-tester"]; npc.Quests != nil {
		t.Errorf("NPC quests = %+v, want nil (NPCs never accept)", npc.Quests)
	}

	// A second fire does not re-accept: the entry is already accepted
	// (not available), and the current goto step does not fire.
	runLine(t, e, sink, "say commission")
	if qs = alice.Quests["q-haul"]; qs.Status != store.QuestAccepted || qs.Step != 0 {
		t.Errorf("after second fire: %+v, want unchanged accepted step 0", qs)
	}
}

// Accept without a matching say never happens: the dialogue must
// answer for the fire to exist.
func TestQuestNoAcceptWithoutDialogueFire(t *testing.T) {
	e, sink := questFixture(t, 11, commissionDialogue(), gotoQuest("q-haul", "gate"))
	runLine(t, e, sink, "say nothing relevant")
	if _, ok := e.st.Characters["ch_aaa"].Quests["q-haul"]; ok {
		t.Fatal("unmatched say must not accept")
	}
}

// The accept pass walks content/quests.json order and stops at the
// cap of 3 (§9.2 lifecycle 1–2): at the cap further fires do nothing
// and the available quests stay available; completed quests never
// count against the cap.
func TestQuestAcceptContentOrderAndCap(t *testing.T) {
	quests := make([]content.Quest, 0, 5)
	for _, id := range []string{"q1", "q2", "q3", "q4", "q5"} {
		quests = append(quests, gotoQuest(id, "gate"))
	}
	e, sink := questFixture(t, 12, commissionDialogue(), quests...)
	alice := e.st.Characters["ch_aaa"]

	runLine(t, e, sink, "say commission") // fire 1
	for _, id := range []string{"q1", "q2", "q3"} {
		if qs := alice.Quests[id]; qs == nil || qs.Status != store.QuestAccepted {
			t.Errorf("%s = %+v, want accepted (content order, under cap)", id, qs)
		}
	}
	if alice.Quests["q4"] != nil || alice.Quests["q5"] != nil {
		t.Errorf("at cap: q4/q5 = %+v/%+v, want both absent", alice.Quests["q4"], alice.Quests["q5"])
	}

	runLine(t, e, sink, "say commission") // fire 2: still at the cap
	if alice.Quests["q4"] != nil {
		t.Errorf("at cap a further fire accepted q4: %+v", alice.Quests["q4"])
	}
	// Cap silence (§9.3 emission map): fire 2 adds only the say and
	// the reply — at the cap no quest.accepted is produced (5 from
	// fire 1: say + reply + three accepted).
	if n := e.log.Len(); n != 7 {
		t.Errorf("journal after at-cap fire = %d events, want 7 (no accepted at cap)", n)
	}

	// Complete one — a completed quest frees nothing (it never
	// counted), but the accepted count drops to 2, so the next fire
	// walks on to q4 and stops at q5.
	alice.Quests["q1"] = &store.QuestState{Status: store.QuestCompleted}
	runLine(t, e, sink, "say commission") // fire 3
	if qs := alice.Quests["q4"]; qs == nil || qs.Status != store.QuestAccepted {
		t.Errorf("after freeing a slot: q4 = %+v, want accepted", qs)
	}
	if alice.Quests["q5"] != nil {
		t.Errorf("q5 = %+v, want absent (cap reached at q4)", alice.Quests["q5"])
	}
}

// Availability rules (§9.2): an accepted quest is never re-accepted;
// a completed non-repeatable quest is terminal; a completed
// repeatable quest re-accepts on a later fire with step and progress
// reset to the start.
func TestQuestAvailabilityAndRepeatableReaccept(t *testing.T) {
	rep := content.Quest{
		ID: "q-cull", Name: "Cull", Giver: "tester",
		Steps: []content.QuestStep{
			{Kind: content.StepKill, Target: "road-tramp", Count: intPtr(3)},
			{Kind: content.StepTalk, Target: "tester"},
		},
		Repeatable: true,
	}
	e, sink := questFixture(t, 13, commissionDialogue(), rep, gotoQuest("q-once", "gate"))
	alice := e.st.Characters["ch_aaa"]

	runLine(t, e, sink, "say commission")
	if qs := alice.Quests["q-cull"]; qs == nil || qs.Status != store.QuestAccepted {
		t.Fatalf("q-cull = %+v, want accepted", qs)
	}

	// Completed state for both: the repeatable one must re-accept
	// with a fresh step/progress, the non-repeatable one stays put.
	alice.Quests["q-cull"] = &store.QuestState{Status: store.QuestCompleted}
	alice.Quests["q-once"] = &store.QuestState{Status: store.QuestCompleted}

	runLine(t, e, sink, "say commission")
	if qs := alice.Quests["q-cull"]; qs == nil || qs.Status != store.QuestAccepted ||
		qs.Step != 0 || qs.Progress != 0 {
		t.Errorf("repeatable re-accept: %+v, want fresh accepted step 0 progress 0", qs)
	}
	if qs := alice.Quests["q-once"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("completed non-repeatable: %+v, want terminal completed", qs)
	}
}

// goto fires on the character's own room.entered (drain: go/flee) and
// never on respawn placement — dying is not arriving (§9.2). After a
// respawn into the target room the step stands until a real re-entry.
func TestQuestGotoTriggerAndRespawnExclusion(t *testing.T) {
	e, sink := questFixture(t, 14, commissionDialogue(), gotoQuest("q-home", "exchange"))
	alice := e.st.Characters["ch_aaa"]
	// The say must reach the giver's NPC (same room, §4.15.3), and
	// alice must not stand in the target when the step goes live —
	// so the exchange of words happens at the gate.
	alice.Room = "gate"
	e.st.Characters["npc-tester"].Room = "gate"
	runLine(t, e, sink, "say commission") // accepted at gate, target exchange
	if qs := alice.Quests["q-home"]; qs == nil || qs.Step != 0 {
		t.Fatalf("after accept: %+v, want accepted step 0", qs)
	}

	alice.Dead = true
	alice.RespawnAt = e.st.Tick
	if err := e.Step(); err != nil {
		t.Fatal(err)
	}
	if alice.Room != "exchange" {
		t.Fatalf("respawn room = %q, want exchange (fixture)", alice.Room)
	}
	if qs := alice.Quests["q-home"]; qs == nil || qs.Status != store.QuestAccepted || qs.Step != 0 {
		t.Fatalf("after respawn into the target room: %+v, want still accepted step 0 (respawn is not entering)", qs)
	}

	runLine(t, e, sink, "go north") // exchange → gate: not the target
	if qs := alice.Quests["q-home"]; qs == nil || qs.Status != store.QuestAccepted || qs.Step != 0 {
		t.Fatalf("after leaving: %+v, want still accepted step 0", qs)
	}
	runLine(t, e, sink, "go south") // gate → exchange: the enter fires
	if qs := alice.Quests["q-home"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("after re-entry: %+v, want completed (the single step advanced)", qs)
	}
}

// The accept cascade (§9.2): the new current step is evaluated
// immediately, chaining until a step does not fire — a character who
// already stands in the target room, already holds the item, and
// whose reply is on screen now walks the whole chain to completion
// and the payout in the same moment.
func TestQuestCascadeChainsOnAccept(t *testing.T) {
	q := content.Quest{
		ID: "q-depot-haul", Name: "A Haul for the Depot", Giver: "tester",
		Steps: []content.QuestStep{
			{Kind: content.StepGoto, Target: "exchange"}, // alice stands here
			{Kind: content.StepAcquire, Target: "brass-token"},
			{Kind: content.StepTalk, Target: "tester"}, // this very reply
		},
		Reward: &content.QuestReward{Marks: 120},
	}
	e, sink := questFixture(t, 15, commissionDialogue(), q)
	alice := e.st.Characters["ch_aaa"]
	e.st.Items[0].Holder = alice.ID // the pack already holds the token
	e.st.Items[0].Room = ""
	alice.Marks = 7

	runLine(t, e, sink, "say commission")
	qs := alice.Quests["q-depot-haul"]
	if qs == nil || qs.Status != store.QuestCompleted {
		t.Fatalf("after fire: %+v, want completed by cascade", qs)
	}
	if qs.Step != 0 || qs.Progress != 0 {
		t.Errorf("completed record = %+v, want status alone (step/progress dropped)", qs)
	}
	if alice.Marks != 127 {
		t.Errorf("marks = %d, want 127 (7 + reward 120) paid on the completing transition", alice.Marks)
	}
	evs := e.log.Events()
	// Emission map (§9.3): say, reply, quest.accepted, two
	// non-final step_advanced (new 0-based index each), then
	// quest.completed alone on the final advance.
	want := []string{
		event.TypeChatSpoken, event.TypeChatSpoken,
		event.TypeQuestAccepted,
		event.TypeQuestStepAdvanced, event.TypeQuestStepAdvanced,
		event.TypeQuestCompleted,
	}
	if len(evs) != len(want) {
		t.Fatalf("journal = %d events, want %d: %+v", len(evs), len(want), evs)
	}
	for i, w := range want {
		if evs[i].Type != w {
			t.Errorf("journal[%d] = %q, want %q", i, evs[i].Type, w)
		}
	}
	if s, _ := evs[3].Data["step"].(int); s != 1 {
		t.Errorf("first step_advanced step = %v, want 1 (new 0-based index)", evs[3].Data["step"])
	}
	if s, _ := evs[4].Data["step"].(int); s != 2 {
		t.Errorf("second step_advanced step = %v, want 2 (new 0-based index)", evs[4].Data["step"])
	}
	if m, ok := evs[5].Data["marks"].(int); !ok || m != 120 {
		t.Errorf("completed marks = %v (present=%v), want 120 baked (reward paid)",
			evs[5].Data["marks"], ok)
	}
}

// kill: a killing blow by THIS character on the target chartype,
// combat phase — progress to count, then advance; a kill by anyone
// else never counts (§9.2, §4.9.2 killer alone).
func TestQuestKillTriggerProgressAndKillerCredit(t *testing.T) {
	q := content.Quest{
		ID: "q-bogon-cull", Name: "Cull the Bogons", Giver: "tester",
		Steps:  []content.QuestStep{{Kind: content.StepKill, Target: "road-tramp", Count: intPtr(2)}},
		Reward: &content.QuestReward{Marks: 60},
	}
	e, _ := questFixture(t, 1, nil, q) // seed 1: the first strike lands
	alice := e.st.Characters["ch_aaa"]
	seedAccepted(alice, "q-bogon-cull")
	alice.Room = "spur"
	alice.Marks = 7
	e.st.Characters["npc-vic"] = &store.Character{
		ID: "npc-vic", Name: "a bogon", Chartype: "road-tramp",
		Room: "spur", HP: 1, MaxHP: 10, Level: 1,
	}

	// Another player's killing blow: alice's step is untouched.
	e.st.Characters["ch_vic"].Room = "spur"
	openFight(e, "ch_vic", "npc-vic")
	fightToDeath(t, e, "npc-vic")
	if qs := alice.Quests["q-bogon-cull"]; qs.Progress != 0 || qs.Step != 0 {
		t.Fatalf("after ch_vic's kill: %+v, want alice's progress untouched", qs)
	}

	// Alice's own killing blows: progress 1, then the second advances
	// — the last step, so completed + payout, no partial record.
	vic := e.st.Characters["npc-vic"]
	vic.Dead, vic.HP = false, 1
	openFight(e, "ch_aaa", "npc-vic")
	fightToDeath(t, e, "npc-vic")
	if qs := alice.Quests["q-bogon-cull"]; qs == nil ||
		qs.Status != store.QuestAccepted || qs.Step != 0 || qs.Progress != 1 {
		t.Fatalf("after first own kill: %+v, want accepted step 0 progress 1", qs)
	}

	vic.Dead, vic.HP = false, 1
	openFight(e, "ch_aaa", "npc-vic")
	fightToDeath(t, e, "npc-vic")
	qs := alice.Quests["q-bogon-cull"]
	if qs == nil || qs.Status != store.QuestCompleted {
		t.Fatalf("after second own kill: %+v, want completed", qs)
	}
	if alice.Marks != 67 {
		t.Errorf("marks = %d, want 67 (7 + 60)", alice.Marks)
	}
}

// acquire is the live pack predicate (§9.2): already holding when the
// step goes live completes it (accept check), a later pack mutation
// (here `get`, also `buy`) re-checks it, and once complete it never
// regresses — dropping the item does not un-complete it (monotonic).
func TestQuestAcquirePredicate(t *testing.T) {
	q := content.Quest{
		ID: "q-fetch", Name: "Fetch", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepAcquire, Target: "brass-token"}},
	}

	t.Run("holding at accept completes immediately", func(t *testing.T) {
		e, sink := questFixture(t, 16, commissionDialogue(), q)
		alice := e.st.Characters["ch_aaa"]
		e.st.Items[0].Holder = alice.ID
		e.st.Items[0].Room = ""
		runLine(t, e, sink, "say commission")
		if qs := alice.Quests["q-fetch"]; qs == nil || qs.Status != store.QuestCompleted {
			t.Errorf("quest = %+v, want completed at accept (live predicate)", qs)
		}
	})

	t.Run("pack mutation re-checks the predicate", func(t *testing.T) {
		e, sink := questFixture(t, 17, commissionDialogue(), q)
		alice := e.st.Characters["ch_aaa"]
		runLine(t, e, sink, "say commission")
		if qs := alice.Quests["q-fetch"]; qs == nil || qs.Status != store.QuestAccepted || qs.Step != 0 {
			t.Fatalf("without the item: %+v, want accepted step 0", qs)
		}
		e.st.Items[0].Room = "exchange" // i_1 on the ground where alice stands
		out := e.handleGet("ch_aaa", verbs.Parsed{
			Item: &verbs.ItemRef{ID: "i_1", Itemtype: "brass-token"},
		})
		if out.Refusal != "" {
			t.Fatalf("get refused: %q", out.Refusal)
		}
		if qs := alice.Quests["q-fetch"]; qs == nil || qs.Status != store.QuestCompleted {
			t.Errorf("after get: %+v, want completed (acquire re-checked on mutation)", qs)
		}
	})

	t.Run("monotonic: dropping after completion does not regress", func(t *testing.T) {
		e, sink := questFixture(t, 18, commissionDialogue(), q)
		alice := e.st.Characters["ch_aaa"]
		e.st.Items[0].Holder = alice.ID
		e.st.Items[0].Room = ""
		runLine(t, e, sink, "say commission") // completes on accept
		out := e.handleDrop("ch_aaa", verbs.Parsed{
			Item: &verbs.ItemRef{ID: "i_1", Itemtype: "brass-token"},
		})
		if out.Refusal != "" {
			t.Fatalf("drop refused: %q", out.Refusal)
		}
		if qs := alice.Quests["q-fetch"]; qs == nil || qs.Status != store.QuestCompleted {
			t.Errorf("after drop: %+v, want still completed (steps never regress)", qs)
		}
	})

	t.Run("buy mutation re-checks the predicate", func(t *testing.T) {
		e, _ := questFixture(t, 19, nil, q)
		alice := e.st.Characters["ch_aaa"]
		alice.Room = "exchange"
		alice.Marks = 10
		seedAccepted(alice, "q-fetch")
		if out := e.buyFromBroker("ch_aaa", "brass-token"); out.Refusal != "" {
			t.Fatalf("buy refused: %q", out.Refusal)
		}
		if qs := alice.Quests["q-fetch"]; qs == nil || qs.Status != store.QuestCompleted {
			t.Errorf("after buy: %+v, want completed", qs)
		}
	})
}

// talk: the D5 keyword reply to THIS character's say — authorship is
// structural (the hook runs for the speaker only). Another player's
// keyword in the same room does not advance this character's step.
func TestQuestTalkTriggerRequiresAuthorship(t *testing.T) {
	q := content.Quest{
		ID: "q-word", Name: "A Word", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepTalk, Target: "tester"}},
	}
	e, sink := questFixture(t, 20, commissionDialogue(), q)
	alice := e.st.Characters["ch_aaa"]
	seedAccepted(alice, "q-word")

	vicSink := NewSink(8)
	e.Subscribe("ch_vic", vicSink)
	t.Cleanup(func() {
		e.Unsubscribe(vicSink)
		vicSink.Close()
	})

	// ch_vic's say draws the reply — it advances ch_vic's own accept
	// (his fire) but never alice's step.
	runLine(t, e, vicSink, "say commission")
	if qs := alice.Quests["q-word"]; qs.Status != store.QuestAccepted || qs.Step != 0 {
		t.Errorf("after another player's reply: %+v, want alice's step untouched", qs)
	}

	runLine(t, e, sink, "say commission") // alice's own reply
	if qs := alice.Quests["q-word"]; qs.Status != store.QuestCompleted {
		t.Errorf("after alice's reply: %+v, want completed (talk = this character's say)", qs)
	}
}

// Completion drops step/progress (status alone) and pays reward.marks
// on the same transition; a quest without a reward changes no marks
// (§9.2 lifecycle 4).
func TestQuestCompletionRewardPayout(t *testing.T) {
	paid := content.Quest{
		ID: "q-paid", Name: "Paid", Giver: "tester",
		Steps:  []content.QuestStep{{Kind: content.StepGoto, Target: "gate"}},
		Reward: &content.QuestReward{Marks: 120},
	}
	free := content.Quest{
		ID: "q-free", Name: "Free", Giver: "tester",
		Steps: []content.QuestStep{{Kind: content.StepGoto, Target: "gate"}},
	}
	e, sink := questFixture(t, 21, nil, paid, free)
	alice := e.st.Characters["ch_aaa"]
	seedAccepted(alice, "q-paid", "q-free")
	alice.Marks = 7

	runLine(t, e, sink, "go north") // exchange → gate completes both
	if qs := alice.Quests["q-paid"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("q-paid = %+v, want completed", qs)
	}
	if qs := alice.Quests["q-free"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("q-free = %+v, want completed", qs)
	}
	if alice.Marks != 127 {
		t.Errorf("marks = %d, want 127 (7 + 120); the reward-less quest pays nothing", alice.Marks)
	}
}

// Abandon is pure state (§9.2 lifecycle 5): the accepted key is
// removed — cap slot freed, all progress lost — a completed entry is
// never abandonable, an unknown key is a no-op. The verb and the
// quest.abandoned event are 076's; this is the effect it calls.
func TestQuestAbandonRemovesKeyAndFreesCap(t *testing.T) {
	quests := make([]content.Quest, 0, 4)
	for _, id := range []string{"q1", "q2", "q3", "q4"} {
		quests = append(quests, gotoQuest(id, "gate"))
	}
	e, sink := questFixture(t, 22, commissionDialogue(), quests...)
	alice := e.st.Characters["ch_aaa"]

	runLine(t, e, sink, "say commission") // q1, q2, q3 at the cap
	if len(alice.Quests) != 3 {
		t.Fatalf("accepted = %d, want 3 (cap)", len(alice.Quests))
	}
	alice.Quests["q3"] = &store.QuestState{ // mid-progress, then abandoned
		Status: store.QuestAccepted, Step: 0, Progress: 2,
	}
	if !e.questAbandon(alice, "q3") {
		t.Fatal("abandon of an accepted quest = false, want true")
	}
	if _, ok := alice.Quests["q3"]; ok {
		t.Fatalf("q3 still present: %+v, want the key removed", alice.Quests["q3"])
	}
	if n := acceptedCount(alice); n != 2 {
		t.Fatalf("accepted after abandon = %d, want 2 (cap slot freed, progress lost)", n)
	}

	// The freed slot: the next fire accepts again — q3 walks back in
	// content order with a fresh record (progress 2 is gone), and
	// the cap holds at 3 so q4 stays available but unaccepted.
	runLine(t, e, sink, "say commission")
	if qs := alice.Quests["q3"]; qs == nil || qs.Status != store.QuestAccepted ||
		qs.Step != 0 || qs.Progress != 0 {
		t.Errorf("after freed slot: q3 = %+v, want fresh accepted step 0 progress 0", qs)
	}
	if n := acceptedCount(alice); n != 3 {
		t.Errorf("accepted after re-accept = %d, want 3 (cap)", n)
	}
	if alice.Quests["q4"] != nil {
		t.Errorf("q4 = %+v, want absent (cap reached before it in content order)", alice.Quests["q4"])
	}

	// Completed is terminal for abandon: the entry stands.
	alice.Quests["q2"] = &store.QuestState{Status: store.QuestCompleted}
	if e.questAbandon(alice, "q2") {
		t.Error("abandon of a completed quest = true, want false")
	}
	if qs := alice.Quests["q2"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("completed entry after failed abandon: %+v, want intact", qs)
	}
	if e.questAbandon(alice, "q-nope") {
		t.Error("abandon of an unknown key = true, want false")
	}
}

// intPtr is the rule-12 count shape (present count, ≥ 1).
func intPtr(n int) *int { return &n }

// The `abandon` verb (Q3a §9.3, Q3b §5.6): all four refusals
// word-for-word, completed quests never targetable, and success
// removes the §4.2 key and emits quest.abandoned alone (audience
// actor, data baked at emit) — the rendered event line is the
// confirmation, no separate session line.
func TestAbandonVerbRefusalsAndSuccess(t *testing.T) {
	mk := func(id, name string) content.Quest {
		return content.Quest{
			ID: id, Name: name, Giver: "tester",
			Steps: []content.QuestStep{{Kind: content.StepGoto, Target: "gate"}},
		}
	}
	e, sink := questFixture(t, 30, commissionDialogue(),
		mk("q-rat-hunt", "Rat Hunt"), mk("q-rat-cull", "Rat Cull"))
	alice := e.st.Characters["ch_aaa"]

	// Bare: the parser's existing text-verb refusal, word-for-word.
	runLine(t, e, sink, "abandon")
	if it := <-sink.C(); it.Refusal != verbs.RefusalNoText {
		t.Errorf("bare abandon = %+v, want %q", it, verbs.RefusalNoText)
	}
	// No accepted quests → the pinned line.
	runLine(t, e, sink, "abandon rat")
	if it := <-sink.C(); it.Refusal != "You have no commissions to abandon." {
		t.Errorf("no accepted = %+v, want %q", it, "You have no commissions to abandon.")
	}

	seedAccepted(alice, "q-rat-hunt", "q-rat-cull")

	// Ambiguous: unique CI prefix on name or id, content order.
	runLine(t, e, sink, "abandon rat")
	if it := <-sink.C(); it.Refusal != "Which one: Rat Hunt, Rat Cull?" {
		t.Errorf("ambiguous = %+v, want %q", it, "Which one: Rat Hunt, Rat Cull?")
	}
	// No match among the accepted pool.
	runLine(t, e, sink, "abandon zzz")
	if it := <-sink.C(); it.Refusal != "You have no commission by that name." {
		t.Errorf("no match = %+v, want %q", it, "You have no commission by that name.")
	}
	// A completed quest is never targetable: its name (and id) land
	// in the no-match refusal even though the entry exists.
	alice.Quests["q-rat-cull"] = &store.QuestState{Status: store.QuestCompleted}
	runLine(t, e, sink, "abandon rat cull")
	if it := <-sink.C(); it.Refusal != "You have no commission by that name." {
		t.Errorf("completed name = %+v, want the no-match refusal", it)
	}

	// Success: unique name-prefix match; key removed, quest.abandoned
	// alone in the sink (no refusal, no session line), data baked.
	runLine(t, e, sink, "abandon rat h")
	if _, ok := alice.Quests["q-rat-hunt"]; ok {
		t.Errorf("q-rat-hunt still present: %+v, want the key removed", alice.Quests)
	}
	it := <-sink.C()
	if it.Refusal != "" || len(it.Lines) != 0 || it.Event == nil {
		t.Fatalf("success item = %+v, want the event alone (no refusal, no session line)", it)
	}
	ev := it.Event
	if ev.Type != event.TypeQuestAbandoned {
		t.Errorf("event type = %q, want quest.abandoned", ev.Type)
	}
	if ev.Actor.ID != alice.ID {
		t.Errorf("actor = %+v, want alice", ev.Actor.ID)
	}
	if ev.Data["quest"] != "q-rat-hunt" || ev.Data["name"] != "Rat Hunt" {
		t.Errorf("data = %+v, want quest q-rat-hunt / name Rat Hunt baked at emit", ev.Data)
	}
	// The completed entry stands: abandon never touched it.
	if qs := alice.Quests["q-rat-cull"]; qs == nil || qs.Status != store.QuestCompleted {
		t.Errorf("q-rat-cull = %+v, want intact completed", qs)
	}
}
