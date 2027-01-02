package engine

// T146: full display names containing commas resolve end to end at
// every engine site — look (lookCharacter), talk (handleTalk) and the
// parse-side attack/clear target (verbs resolveTarget on the same
// charNameHit) — from the identical full-name argument the chips send.
// Short typed forms and the non-matches stay as they were; the
// ambiguity listing and the sdesc pass are untouched (covered by the
// existing C10 suites). Twin of the verbs-side table in parse_test.go.

import (
	"testing"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

func TestFullNameCommaTargets(t *testing.T) {
	const dex = "Dex, the creator"
	e := newTestEngine(307)
	e.st.Characters["ch_dex"] = &store.Character{
		ID: "ch_dex", Name: dex, Room: "exchange",
	}
	e.st.Characters["ch_tracy"] = &store.Character{
		ID: "ch_tracy", Name: "Tracy, the route runner", Room: "exchange",
	}
	sink := NewSink(16)
	e.Subscribe("ch_aaa", sink)
	t.Cleanup(func() {
		e.Unsubscribe(sink)
		sink.Close()
	})

	// look: the phrase rides Word whole and lookCharacter resolves
	// the full display name (no description set → the listed form).
	runLine(t, e, sink, "look "+dex)
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != dex {
		t.Errorf("look full name = %+v, want the listed form %q", it, dex)
	}
	// Short typed form unchanged.
	runLine(t, e, sink, "look dex")
	if it := <-sink.C(); it.Event != nil || it.Refusal != "" ||
		len(it.Lines) != 1 || it.Lines[0] != dex {
		t.Errorf("look dex = %+v, want the listed form %q", it, dex)
	}

	// talk: handleTalk resolves the same phrase — the dialogue-less
	// NPC answers the pinned nothing-to-say line, not the no-target
	// refusal. Short typed forms ride the same path unchanged.
	for line, want := range map[string]string{
		"talk " + dex: "The " + dex + " has nothing to say.",
		"talk dex":    "The " + dex + " has nothing to say.",
		"talk tracy":  "The Tracy, the route runner has nothing to say.",
	} {
		runLine(t, e, sink, line)
		if it := <-sink.C(); it.Event != nil || it.Refusal != want {
			t.Errorf("%q = %+v, want refusal %q", line, it, want)
		}
	}

	// Non-match still refuses at both sites.
	runLine(t, e, sink, "look De x")
	if it := <-sink.C(); it.Event != nil || it.Lines != nil ||
		it.Refusal != verbs.RefusalNoItem {
		t.Errorf("look De x = %+v, want %q", it, verbs.RefusalNoItem)
	}
	runLine(t, e, sink, "talk De x")
	if it := <-sink.C(); it.Event != nil || it.Refusal != verbs.RefusalNoTarget {
		t.Errorf("talk De x = %+v, want %q", it, verbs.RefusalNoTarget)
	}

	// attack: the ArgTarget verb resolves in the parser (the verbs
	// twin) — from the cross (the exchange is safe), the full-name
	// target opens combat on Dex.
	e.st.Characters["ch_aaa"].Room = "cross"
	e.st.Characters["ch_dex"].Room = "cross"
	e.st.Characters["ch_dex"].HP = 10
	e.st.Characters["ch_dex"].MaxHP = 10
	e.st.Characters["ch_dex"].Level = 1
	runLine(t, e, sink, "attack "+dex)
	ev := firstEvent(t, sink)
	if ev.Type != event.TypeCombatStarted || ev.Subject.ID != "ch_dex" {
		t.Errorf("attack full name → event %+v, want combat.started on ch_dex", ev)
	}
}
