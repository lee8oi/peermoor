package engine

// §4.14.5 / §4.1: the derived events.jsonl journal. After each dirty
// commit, Step appends one JSON line per event of the tick — the
// event.Event envelope marshalled with its own json tags (seq, at,
// type, actor, subject, room, data), seq order, one line each. The
// file is echo only: never read at startup, never authoritative,
// bounded to about 10 000 lines (oldest dropped). Write failures are
// logged (stdlib log — the engine has no logger) and never fail the
// tick: Step's error stays reserved for the snapshot save.

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
)

const (
	// journalName is the §4.1 file, beside state.json.
	journalName = "events.jsonl"
	// journalCap is the §4.1 bound: about 10 000 lines, oldest
	// dropped.
	journalCap = 10000
)

// journalPathFor resolves the journal path from the store's own
// directory (the single source of truth, §4.2); no store, no journal.
func journalPathFor(p *store.Store) string {
	if p == nil {
		return ""
	}
	return filepath.Join(p.Dir(), journalName)
}

// journalAppend writes one JSON line per committed-tick event (§4.14.5).
// A derived file: a failure is logged and dropped, never returned.
func (e *Engine) journalAppend(evs []event.Event) {
	if e.journalPath == "" || len(evs) == 0 {
		return
	}
	if !e.journalSeen {
		// Count what a previous process left so the cap holds across
		// restarts. This is not a boot read — Load/New never touch
		// the file; it runs on the first append only, and only the
		// newline count is taken (never parsed, never authoritative).
		e.journalSeen = true
		if data, err := os.ReadFile(e.journalPath); err == nil {
			e.journalLines = bytes.Count(data, []byte("\n"))
		}
	}
	var buf []byte
	written := 0
	for _, ev := range evs {
		line, err := json.Marshal(ev)
		if err != nil {
			// Data holds handler-set scalars; a failure here skips
			// the line and keeps the rest of the tick.
			log.Printf("peermoor: journal marshal: %v", err)
			continue
		}
		// json.Marshal escapes every raw newline inside strings, so
		// one marshal is exactly one physical line.
		buf = append(buf, line...)
		buf = append(buf, '\n')
		written++
	}
	if written == 0 {
		return
	}
	f, err := os.OpenFile(e.journalPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		log.Printf("peermoor: journal append: %v", err)
		return
	}
	_, werr := f.Write(buf)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		log.Printf("peermoor: journal append: %v", werr)
		return
	}
	e.journalLines += written
	if e.journalLines > journalCap {
		e.trimJournal()
	}
}

// trimJournal rewrites the journal with its newest journalCap lines
// (§4.1: oldest dropped). File mode 0600, like state.json; the store
// directory stays 0700 (§4.2).
func (e *Engine) trimJournal() {
	data, err := os.ReadFile(e.journalPath)
	if err != nil {
		log.Printf("peermoor: journal trim: %v", err)
		return
	}
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	if len(lines) <= journalCap {
		return
	}
	tail := strings.Join(lines[len(lines)-journalCap:], "\n") + "\n"
	if err := os.WriteFile(e.journalPath, []byte(tail), 0o600); err != nil {
		log.Printf("peermoor: journal trim: %v", err)
		return
	}
	e.journalLines = journalCap
}
