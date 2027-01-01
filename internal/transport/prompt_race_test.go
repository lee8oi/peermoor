package transport

// Task 138 — the prompt/afterPush race: the text loop must never
// emit "> " between a movement turn's echo ("You go <dir>.") and its
// §5.5 arrival block. These tests drive promptLoop directly with a
// hand-fed Sink in the engine's exact turn order (mark → echo →
// block → fire), so the interleaving is deterministic: the old
// wrote && pending prompt fires as soon as its burst comes up empty
// and would put the prompt in flight before the block exists.

import (
	"bufio"
	"net"
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/render"
)

// newPromptHarness starts promptLoop over a net.Pipe against a sink
// the test drives by hand. The engine is constructed but never run,
// so the only bytes on the wire are what the test enqueues. The
// harness tears the loop down through the sink's own lifecycle.
func newPromptHarness(t *testing.T) (*client, *engine.Sink) {
	t.Helper()
	srv, cli := net.Pipe()
	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))

	eng := engine.New(testState(), testWorld(), event.New(), nil, 1)
	s := New(newStubStore(), eng)
	sink := engine.NewSink(16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.promptLoop(newLineReader(srv), newWriter(srv), sink,
			render.Observer{ID: "ch_test", Name: "tester"})
	}()
	t.Cleanup(func() {
		sink.Close()
		_ = cli.Close()
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("promptLoop did not end after the sink closed")
		}
	})
	return &client{t: t, c: cli, r: bufio.NewReader(cli)}, sink
}

// TestPromptWaitsForTurnCompleteAfterMovementEcho pins the fix: on a
// commit turn (events and/or the §5.5 block land at the commit,
// after the drain's inline lines) the loop must not prompt while the
// mark stands — the prompt comes only after FireTurnDone, through
// promptOrClosed. On net.Pipe the old prompt's write blocks in
// flight, so the first bytes after the echo are the racing "> ":
// readExact for the block would see it and fail.
func TestPromptWaitsForTurnCompleteAfterMovementEcho(t *testing.T) {
	cl, sink := newPromptHarness(t)
	cl.readExact("> ")

	// The player's line: pending goes true inside promptLoop. The
	// engine is never run, so this submit just sits in the queue.
	cl.send("go north\r\n")

	// The drain side of a movement turn, in drainOne's order: mark
	// first, then the inline echo.
	sink.MarkCommitPending()
	sink.Enqueue(engine.Item{Lines: []string{"You go north."}})
	cl.readExact("You go north.\r\n")

	// Between the echo and this enqueue the loop must be waiting,
	// not writing: anything else on the wire now is a prompt that
	// beat the block. The commit side then delivers the §5.5 block
	// and fires the turn-complete signal — after the last enqueue,
	// as Step does.
	sink.Enqueue(engine.Item{Lines: []string{
		"", "The Town Gate", "d", "", "Exits: south.",
	}})
	sink.FireTurnDone()

	cl.readExact("\r\n")
	cl.readExact("The Town Gate\r\n")
	cl.readExact("d\r\n")
	cl.readExact("\r\n")
	cl.readExact("Exits: south.\r\n")
	cl.readExact("> ")
}

// TestInlineTurnPromptsWithoutTurnComplete pins the no-latency rule:
// an inline turn (look/refusal/help — no events, no block) is never
// marked, and its prompt must arrive without any turn-complete
// signal at all. Nothing here ever fires TurnDone, so a loop that
// waited on the signal for inline turns would never re-prompt (the
// 500 ms silentPrompt is a fallback for silent items, not this path:
// the prompt below follows the response directly).
func TestInlineTurnPromptsWithoutTurnComplete(t *testing.T) {
	cl, sink := newPromptHarness(t)
	cl.readExact("> ")

	cl.send("look\r\n")
	sink.Enqueue(engine.Item{Lines: []string{
		"The Gate", "You stand at the border.",
	}})
	cl.readExact("The Gate\r\n")
	cl.readExact("You stand at the border.\r\n")
	// No MarkCommitPending, no FireTurnDone anywhere in this test.
	cl.readExact("> ")
}
