package engine

import "slices"

// This file holds the per-character known-room set behind the §6.2
// `map` frame (browser-hud GAP 2): engine runtime state only —
// never persisted, lost on server restart (GATE 3), surviving
// reconnect/attach within one process. The transport reads it
// through KnownRooms; coords/kind/exits come from the published
// snapshot's content rooms.

// noteVisited records room as known for charID. Every room entry
// calls it once, at the commit site (connect, go, flee, respawn) —
// never per render. A character with no entry yet gets one (lazy
// create), so the set only ever grows within a process.
func (e *Engine) noteVisited(charID, room string) {
	if charID == "" || room == "" {
		return
	}
	e.visitedMu.Lock()
	defer e.visitedMu.Unlock()
	set := e.visited[charID]
	if set == nil {
		set = map[string]bool{}
		e.visited[charID] = set
	}
	set[room] = true
}

// KnownRooms returns the character's known rooms sorted — stable
// order for the transport's DeepEqual growth check. Empty (non-nil)
// for a character with no entry. Safe to call from any goroutine.
func (e *Engine) KnownRooms(charID string) []string {
	e.visitedMu.Lock()
	defer e.visitedMu.Unlock()
	set := e.visited[charID]
	out := make([]string, 0, len(set))
	for room := range set {
		out = append(out, room)
	}
	slices.Sort(out)
	return out
}

// dropVisited forgets a character's known set entirely — used when
// the character record itself dies (guest disconnect), never on an
// ordinary disconnect (the set must survive reconnects).
func (e *Engine) dropVisited(charID string) {
	e.visitedMu.Lock()
	defer e.visitedMu.Unlock()
	delete(e.visited, charID)
}
