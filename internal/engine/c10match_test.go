package engine

// C10 fold (owner-notes T09, locked decision C10): the three-way
// character match grows to EVERY character name-prefix site —
// resolveTarget (attack, the verbs-side fold) plus the handler-side
// twins whisper, page and mail-send — one rule with T08's look site
// (charNameHit: CI prefix of the full name / name minus a leading
// a/an/the / any word in the name; commas ignored). Any-word and
// article forms resolve; two matches keep `Which one: …?` listing the
// listed forms; ignore/profile stay exact-match and the sdesc pass
// stays untouched (covered elsewhere). C10 runs against the CURRENT
// shipped display names (renames not yet applied).

import (
	"strings"
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

// TestC10ThreeWayWhisperPageMail extends the article-strip pin with
// the C10 any-word branch on the three handler-side twins, keeps the
// two-match `Which one:` form, and checks attack end to end through
// the parse-side resolveTarget fold.
func TestC10ThreeWayWhisperPageMail(t *testing.T) {
	e := newTestEngine(305)
	e.st.Characters["ch_cage"] = &store.Character{
		ID: "ch_cage", Name: "a cage hand", Room: "exchange",
		HP: 10, MaxHP: 10, Level: 1,
	}
	alice := NewSink(16)
	e.Subscribe("ch_aaa", alice)
	defer func() {
		e.Unsubscribe(alice)
		alice.Close()
	}()
	e.Connect("ch_aaa")

	// Any-word: "hand" is not a prefix of "a cage hand" or of
	// "cage hand" — only the C10 word branch reaches it (the
	// article-strip pin covered the article forms).
	runLine(t, e, alice, "whisper hand hi")
	ev := firstEvent(t, alice)
	if ev.Type != event.TypeChatWhispered || ev.Subject.ID != "ch_cage" ||
		ev.Subject.Name != "a cage hand" {
		t.Errorf("whisper hand → event %+v, want chat.whispered on a cage hand", ev)
	}

	runLine(t, e, alice, "page hand hi")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You page a cage hand: hi" {
		t.Errorf("page hand = %+v, want the directed page line", it)
	}

	runLine(t, e, alice, "mail send hand hi = x")
	if it := <-alice.C(); len(it.Lines) != 1 || it.Lines[0] != "You mail a cage hand: hi." {
		t.Errorf("mail send hand = %+v, want the mail actor line", it)
	}

	// Two matches keep `Which one: …?` naming both listed forms (the
	// sites' own listing orders differ — assert contents, not order).
	e.st.Characters["ch_vic2"] = &store.Character{
		ID: "ch_vic2", Name: "victim two", Room: "exchange",
	}
	for _, line := range []string{"whisper vic hi", "page vic hi", "mail send vic hi = x"} {
		runLine(t, e, alice, line)
		it := <-alice.C()
		if it.Refusal == "" || !strings.Contains(it.Refusal, "Which one:") ||
			!strings.Contains(it.Refusal, "victim") ||
			!strings.Contains(it.Refusal, "victim two") {
			t.Errorf("%q = %+v, want a Which-one naming both", line, it)
		}
	}

	// Attack inherits the rule end to end (the Exchange is safe —
	// fight from the cross), through the parse-side resolveTarget
	// fold: "hand" reaches "a cage hand" only via the word branch.
	e.st.Characters["ch_aaa"].Room = "cross"
	e.st.Characters["ch_cage"].Room = "cross"
	runLine(t, e, alice, "attack hand")
	ev = firstEvent(t, alice)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_cage" {
		t.Errorf("attack hand → event %+v, want combat.started on a cage hand", ev)
	}
}
