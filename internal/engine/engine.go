package engine

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/verbs"
)

// Tick numbers (§4.7, §4.9): deadlines are logical ticks, never
// wall-clock times.
const (
	// TickEvery is the fixed 10 Hz step interval the loop uses;
	// Step() itself takes no clock.
	TickEvery = 100 * time.Millisecond
	// CombatRoundTicks is the 1 s combat round (§4.9.3).
	CombatRoundTicks uint64 = 10
	// PlayerRespawnTicks is the 10 s player death-to-respawn delay
	// (§4.9.1; owner gate 2026-12-29: 10 s player-only — mobs stay
	// at RespawnTicks). Tick math: 10 s × 10 Hz = 100 ticks.
	PlayerRespawnTicks uint64 = 100
	// RespawnTicks is the 60 s chart/mob death-to-respawn delay
	// (§1-vocabulary mob rows; content chartypes.json respawn:60).
	// Content Chartype.Respawn is validated but not read at death —
	// this constant still drives chart RespawnAt (flagged task 084).
	RespawnTicks uint64 = 600
	// PatrolTicks is the §4.15.2 patrol cadence: a scheduled chart
	// steps one room on every tick where Tick%PatrolTicks == 0.
	PatrolTicks uint64 = 100
	// playerBaseDamage is the §1.7 level-1 player damage; each level
	// adds +1 (§1.7 levelling).
	playerBaseDamage = 4
	// submitBuffer sizes the in-queue; a full queue blocks the
	// session goroutine, never the tick.
	submitBuffer = 256
	// DefaultShutdownHard is §4.5's 4 s SIGTERM hard timer.
	DefaultShutdownHard = 4 * time.Second
)

// ErrShutdownTimeout reports that Shutdown's hard timer expired before
// the current tick finished; sinks were still closed, but the final
// save was skipped (a tick overrunning the hard timer forfeits it —
// expected runtime is well under 200 ms).
var ErrShutdownTimeout = errors.New("engine: shutdown hard timer expired before the current tick finished")

// Outcome is what a verb handler returns (§4.6). The fields are
// mutually exclusive in normal use: a refusal text for that session
// only (no seq, never an event), the world events it emitted
// (seq-stamped by the tick at commit), or read-side response lines
// for that session only — a look block, status line, help listing —
// which handlers build with internal/render and which are never
// events (no seq). AfterLines are the §5.5 arrival block: session
// lines the commit enqueues on the actor's sink right after the
// push, so the actor's room.entered line leads and the block follows
// (also never events, no seq). Quit ends the session after its lines
// are delivered (the sink closes; the transport treats that as the
// §5.3 session end).
type Outcome struct {
	Refusal    string
	Events     []event.Event
	Lines      []string
	AfterLines []string
	Quit       bool
	// Dirty marks a state mutation that emitted no events (D2
	// `away`): the tick must still commit, publish and save, or the
	// change would not reach state.json.
	Dirty bool
}

// HandlerFunc is the engine-side verb handler (§4.6). charID is the
// acting character; p is the parsed line. Handlers run on the tick
// goroutine inside the drain phase — they mutate the world directly
// and return events; the engine assigns seq and delivers after
// commit. They never format prose themselves: read-side verbs build
// their Lines with internal/render shapes. All 43 slice verbs are
// wired in DefaultHandlers; a handler missing from the map is a
// startup error (SetHandlers refuses it), never a nil call at
// dispatch.
type HandlerFunc func(charID string, p verbs.Parsed) Outcome

type submitKind uint8

const (
	submitLine submitKind = iota
	submitConnect
	submitDisconnect
	submitCreate
)

type connectReply struct {
	room  string
	lines []string // §5.5 placement: block (+ glass in an exchange)
	ok    bool
}

// createReply answers one creation intent (§4.12.2 player, §4.12.4
// guest). Exactly one outcome is set: charID for a player (with
// refusal "" on success), charID+name for a guest, refusal for a §4.12
// name refusal, or the zero reply when the engine stopped.
type createReply struct {
	charID  string
	name    string // guest display name; "" for players
	refusal string
}

type submit struct {
	kind    submitKind
	sink    *Sink
	line    string
	charID  string
	account string            // create: account to bind (canonical, §4.9.6)
	name    string            // create: requested character name
	guest   bool              // create: ephemeral guest (§4.12.4)
	reply   chan connectReply // connect only, buffered 1
	creply  chan createReply  // create only, buffered 1
}

// engagement is a live fight (runtime only — not in state.json):
// attacker is the starter (§4.9.2 strikes in order, starter first);
// next is the tick of the next round.
type engagement struct {
	attacker string
	defender string
	next     uint64
}

// Engine is the world engine (§4): one tick goroutine owns the live
// store.State; readers take the published Snapshot (§4.5). Step() is
// one logical tick — callable directly by tests, no clock. Run drives
// it at 10 Hz. Not safe for concurrent Step calls: one goroutine
// drives the world (the loop, or a single-threaded test).
type Engine struct {
	st       *store.State
	world    *content.World
	log      *event.Log
	persist  *store.Store // nil: no persistence (tests)
	rng      *rand.Rand
	reg      *verbs.Registry
	pub      Publisher
	handlers map[string]HandlerFunc // all 43 slice verbs, installed by New

	// World-runtime state: tick-goroutine owned (or the single test
	// goroutine when the loop is not running).
	combat []engagement
	// regen holds each character's passive-regen clock (task 142):
	// the tick of the last combat.damage dealt or taken and of the
	// last passive heal. Runtime-only, never persisted — rebuilt on
	// the first regen tick after a restart (a missing entry starts
	// its windows at "now"). Tick-goroutine owned.
	regen map[string]regenClock
	// regenWake lists the characters healed this tick; Step enqueues
	// their silent state-wakes (Item.StateOnly) right after the
	// publish. Tick-goroutine owned.
	regenWake []string
	// online holds connected character ids in connection order —
	// who (§5.7) lists them in exactly this order.
	online []string
	// presenceMu guards lastInput and ignore: both are written by the
	// tick goroutine (drain, push) and by the inline Connect and
	// Disconnect path, which runs on the caller's goroutine while the
	// loop is not (yet) running (D2 §3.9).
	presenceMu sync.Mutex
	// lastInput records, per connected character, the wall-clock time
	// their session last submitted an input line (any line, including
	// a refusal) — D2 §3.9 idle for `who`. Runtime-only, never
	// persisted; cleared on connect (a fresh session has no record)
	// and on disconnect. Guarded by presenceMu.
	lastInput map[string]time.Time
	// ignore holds D2 §3.9 session-local ignore lists keyed by
	// character id: display names in insertion order. Runtime-only,
	// cleared on connect and disconnect; filters chat.spoken and
	// emote.performed at push for that session only. Guarded by
	// presenceMu.
	ignore map[string][]string
	// visitedMu guards visited: written by the tick goroutine
	// (connect, movement, respawn) and by the inline Connect path
	// (the caller's goroutine while the loop is not running), read
	// by transport goroutines assembling the §6.2 map frame.
	visitedMu sync.Mutex
	// visited is the per-character known-room set for the browser
	// HUD map frame (§6.2, browser-hud GAP 2): visited ∪ current,
	// initialised on Connect, grown on room entry. Runtime-only —
	// never persisted, lost on server restart (GATE 3); survives
	// reconnect/attach within one process. Guarded by visitedMu.
	visited map[string]map[string]bool
	// deferred holds intent replies that wait on this tick's publish
	// (creation, §4.12.2: callers must not see the character before
	// the snapshot does). Tick-goroutine owned; flushed on commit.
	deferred []func()

	// Delivery plumbing — its own mutex, not world state (§4.5).
	sinkMu sync.Mutex
	sinks  map[*Sink]string // sink → charID

	// In-queue (§4.6): lines and session intents.
	submits  chan submit
	stop     chan struct{}
	stopOne  sync.Once
	started  atomic.Bool // Run has been entered
	loopDone chan struct{}
	loopOnce sync.Once

	// Timing and test seams.
	tickEvery time.Duration
	stepHook  func() // test seam: runs at the top of Step (nil normally)

	// saveErr records the last Step save failure; written only by the
	// loop goroutine, read only after loopDone (or by direct-Step
	// tests on their own goroutine).
	saveErr error
	// saves counts persist.Save calls made from Step (tests assert
	// one save per dirty tick); tick-goroutine owned.
	saves int

	// §5.5 arrival blocks waiting for this tick's push to finish —
	// the block rides the sink after the event stream (§4.1: commit
	// first, delivery after). Tick-goroutine owned.
	afterPush []afterPushItem

	// §4.14.5 derived journal: path resolved at New ("" when persist
	// is nil — no journal); lines/seen are tick-goroutine owned.
	journalPath  string
	journalLines int
	journalSeen  bool
}

// afterPushItem is one session's queued §5.5 block lines: the sink
// they ride and the lines themselves (block-first package, or the
// §5.4 separator blank + block for an arrival).
type afterPushItem struct {
	sink  *Sink
	lines []string
}

// seedNPCs runs at boot, after Load and before the first publish
// (§4.12.5): every chartype with a non-empty spawn room gets one
// character, npc-<slug>, unless that id already exists — idempotent
// across restarts (a reset, rm data/ §4.3, re-creates them from
// content). The record carries the chartype's name and HP (max =
// HP), level 1; XP, marks, dead and guest are the zero values.
// Returns true if any record was created.
func seedNPCs(st *store.State, world *content.World) bool {
	if st == nil || world == nil {
		return false
	}
	if st.Characters == nil {
		st.Characters = map[string]*store.Character{}
	}
	created := false
	for _, ct := range world.Chartypes {
		if ct.Room == "" {
			continue // not placed (§1.2)
		}
		id := "npc-" + ct.ID
		if _, ok := st.Characters[id]; ok {
			continue // already seeded
		}
		st.Characters[id] = &store.Character{
			ID: id, Name: ct.Name, Chartype: ct.ID, Room: ct.Room,
			HP: ct.HP, MaxHP: ct.HP, Level: 1,
		}
		created = true
	}
	return created
}

// seedRoomItems runs at boot beside seedNPCs (M5 Item 0, 2026-12-31;
// M6 extended the same day for container contents): every room's
// authored `items` entry gets one record unless an identical record
// already stands for that room — idempotent across restarts. Entries
// without `in` seed on the room's ground exactly as M5 did; entries
// with `in` (M6 Item 0 shape (a)) seed inside the room's own ground
// copy of the named container — the container is placed first in the
// same room pass, then the content lands with Holder set to that
// minted instance's id (store.Item.Holder's item-id form). A save
// that already carries the copy skips re-adding (saves survive); a
// fresh record is added when none exists (new content appears on the
// next boot; a copy the players carried away is restocked the same
// way — including a content taken out of its container). Returns true
// if any record was created.
func seedRoomItems(st *store.State, world *content.World) bool {
	if st == nil || world == nil {
		return false
	}
	created := false
	for _, rm := range world.Rooms {
		// Pass 1: ground placements (the containers first — their
		// instance ids are the pass-2 holders). ground maps an
		// itemtype id to this room's ground instance id.
		ground := map[string]string{}
		for _, entry := range rm.Items {
			if entry.In != "" {
				continue
			}
			id := ""
			for i := range st.Items {
				it := &st.Items[i]
				if it.Itemtype == entry.Type && it.Room == rm.ID && it.Holder == "" {
					id = it.ID
					break
				}
			}
			if id == "" {
				id = newSeedItemID(st)
				st.Items = append(st.Items, store.Item{
					ID: id, Itemtype: entry.Type, Room: rm.ID,
				})
				created = true
			}
			if _, ok := ground[entry.Type]; !ok {
				ground[entry.Type] = id // first ground copy wins
			}
		}
		// Pass 2: contents attach to their container's ground copy.
		for _, entry := range rm.Items {
			if entry.In == "" {
				continue
			}
			holder, ok := ground[entry.In]
			if !ok {
				continue // unreachable: Load's rule 3 refuses this
			}
			exists := false
			for i := range st.Items {
				it := &st.Items[i]
				if it.Itemtype == entry.Type && it.Holder == holder {
					exists = true
					break
				}
			}
			if exists {
				continue // an identical content copy already stands
			}
			st.Items = append(st.Items, store.Item{
				ID: newSeedItemID(st), Itemtype: entry.Type, Holder: holder,
			})
			created = true
		}
	}
	return created
}

// New builds an engine over live state st, the loaded content world,
// the event log (NewWithNext for a restart), and an optional
// persistence store (nil disables saving). seed drives the engine RNG
// (§4.7: same seed → same sequence).
func New(st *store.State, world *content.World, log *event.Log, persist *store.Store, seed uint64) *Engine {
	e := &Engine{
		st:        st,
		world:     world,
		log:       log,
		persist:   persist,
		rng:       rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15)),
		reg:       verbs.Default,
		sinks:     map[*Sink]string{},
		regen:     map[string]regenClock{},
		lastInput: map[string]time.Time{},
		ignore:    map[string][]string{},
		visited:   map[string]map[string]bool{},
		submits:   make(chan submit, submitBuffer),
		stop:      make(chan struct{}),
		loopDone:  make(chan struct{}),
		tickEvery: TickEvery,
		// §4.14.5: the journal lives beside state.json in the store's
		// own directory; nil persist means no journal.
		journalPath: journalPathFor(persist),
	}
	e.handlers = DefaultHandlers(e)
	// NPC seeding (§4.12.5): after Load, before the boot publish,
	// so the first snapshot already carries the placed charts — no
	// zero-status flash for the first Look. Seeded records mark the
	// store dirty: the next save (a dirty tick or the final save at
	// shutdown) persists them.
	seeded := seedNPCs(st, world)
	// M5 Item 0: the room `items` ground placement seeds the same way
	// (after Load, before the publish — the first snapshot carries
	// the placed item).
	seeded = seedRoomItems(st, world) || seeded
	if seeded && persist != nil {
		persist.MarkDirty()
	}
	// D6a §4.15.4: absent hunger/thirst decode as 0 (omitempty
	// never writes 0 — a saved empty counter reloads as absent);
	// boot the default of 100 onto every record. Live 0s only arise
	// from the clock after this point.
	for _, c := range st.Characters {
		if c.Hunger == 0 {
			c.Hunger = 100
		}
		if c.Thirst == 0 {
			c.Thirst = 100
		}
	}
	// The loaded state is the world at boot: publish it once so
	// readers (the transport's room blocks, §5.5) never see a nil
	// snapshot. Later publishes happen only on dirty commits.
	e.pub.Publish(BuildSnapshot(st, world))
	return e
}

// SetHandlers replaces the handler map after validating it against
// the engine's verb registry (§4.6): every verb — all 43 slice verbs
// — must have a non-nil handler, so a missing one fails at startup
// instead of at dispatch. On error the engine keeps its current
// handlers. Set it before Run.
func (e *Engine) SetHandlers(h map[string]HandlerFunc) error {
	var missing []string
	for _, v := range e.reg.Verbs() {
		if h[v.Name] == nil {
			missing = append(missing, v.Name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("engine: no handler wired for verb(s): %s",
			strings.Join(missing, ", "))
	}
	e.handlers = h
	return nil
}

// Source returns the StateSource view over this engine's publisher
// (§4.4: Status/Safe/CharacterByAccount).
func (e *Engine) Source() *Source { return NewSource(&e.pub) }

// Publisher exposes the snapshot handoff (§4.5) for readers.
func (e *Engine) Publisher() *Publisher { return &e.pub }

// Published returns the latest committed snapshot (§4.5) — the read
// side transports render from. Never nil after New (the loaded state
// publishes once at construction).
func (e *Engine) Published() *Snapshot { return e.pub.Published() }

// SaveError reports the last save failure of a driven Step (direct
// tests read it after their own Step; the loop's copy is read only
// after Shutdown waits for the loop).
func (e *Engine) SaveError() error { return e.saveErr }

// --- session plumbing -----------------------------------------------------

// Subscribe registers a per-session Sink for push delivery, bound to
// the session's character (§4.8). The sink registry carries its own
// mutex — delivery plumbing, not world state.
func (e *Engine) Subscribe(charID string, s *Sink) {
	e.sinkMu.Lock()
	e.sinks[s] = charID
	e.sinkMu.Unlock()
}

// Unsubscribe removes a sink from push delivery.
func (e *Engine) Unsubscribe(s *Sink) {
	e.sinkMu.Lock()
	delete(e.sinks, s)
	e.sinkMu.Unlock()
}

// SubmitLine queues one input line from a session for the next
// drain (§4.6). It blocks only if the in-queue is full (the session
// goroutine waits, never the tick) and drops after shutdown.
func (e *Engine) SubmitLine(s *Sink, line string) {
	select {
	case e.submits <- submit{kind: submitLine, sink: s, line: line}:
	case <-e.stop:
	}
}

// Connect marks the character online and returns the room to place
// the session in plus the §5.5 placement lines (block, with the
// §4.14.4 glass in an exchange-kind room) — the transport writes
// those instead of rendering the block itself (§4.4 seam). It blocks
// until the tick goroutine drains the intent — while the loop is not
// running (tests) it is answered inline on the caller's goroutine.
// After shutdown Connect refuses. The queued intent carries §4.14.3's
// session.connected into that tick's commit; the inline path has no
// commit and drops it (§4.1: delivery only after commit — no loop,
// no session to deliver to).
func (e *Engine) Connect(charID string) (string, []string, bool) {
	select {
	case <-e.stop:
		return "", nil, false
	default:
	}
	if !e.started.Load() {
		room, lines, _, ok := e.connectNow(charID)
		return room, lines, ok
	}
	reply := make(chan connectReply, 1)
	select {
	case e.submits <- submit{kind: submitConnect, charID: charID, reply: reply}:
	case <-e.stop:
		return "", nil, false
	}
	select {
	case r := <-reply:
		return r.room, r.lines, r.ok
	case <-e.stop:
		return "", nil, false
	}
}

// Disconnect marks the character offline (same rules as Connect).
// The queued intent carries §4.14.3's session.disconnected; the
// inline path drops it, like Connect's.
func (e *Engine) Disconnect(charID string) {
	select {
	case <-e.stop:
		return
	default:
	}
	if !e.started.Load() {
		_ = e.disconnectNow(charID)
		return
	}
	select {
	case e.submits <- submit{kind: submitDisconnect, charID: charID}:
	case <-e.stop:
	}
}

// connectNow runs one Connect intent on the tick goroutine (or the
// caller's goroutine inline): it marks the character online and
// returns the room, the §5.5 placement lines (block + glass — nothing
// event-shaped precedes them, so no separator blank), plus §4.14.3's
// session.connected — actor the character, room the room they stand
// in — unstamped for the commit to seq and push (the inline caller
// drops it).
func (e *Engine) connectNow(charID string) (string, []string, []event.Event, bool) {
	c, ok := e.st.Characters[charID]
	if !ok {
		return "", nil, nil, false
	}
	if !slices.Contains(e.online, charID) {
		e.online = append(e.online, charID)
	}
	// T13: the record marks itself present for the room listing —
	// cleared on disconnect (a guest record dies with the session
	// instead). The snapshot copies the flag with the record.
	c.Online = true
	// A connect is a fresh session (D2 §3.9): no recorded input yet
	// (the idle annotation waits for the first line) and no ignore
	// list (session-local — a takeover replaces the old session,
	// which never Disconnects, §5.1).
	e.clearSessionRecords(charID)
	// Browser map (§6.2): the known set starts at the placement
	// room; a reconnect within this process keeps what it has.
	e.noteVisited(charID, c.Room)
	// Every Connect intent emits (§4.14.3): a takeover re-connects
	// an already-online character and the room hears the new
	// session; the replaced session never Disconnects (§5.1).
	return c.Room, e.roomBlockLines(charID, c.Room, false), []event.Event{{
		Type:  event.TypeSessionConnected,
		Actor: refOf(c),
		Room:  c.Room,
	}}, true
}

// disconnectNow runs one Disconnect intent: it marks the character
// offline and returns §4.14.3's session.disconnected — room where
// they stood at this moment, not the room they connected in — for
// the commit to seq and push (dropped inline). A guest record is
// removed here (§4.12.4); no MarkDirty: guest records never reach
// state.json (Save hides them), so the file cannot change.
func (e *Engine) disconnectNow(charID string) []event.Event {
	var evs []event.Event
	if c, ok := e.st.Characters[charID]; ok {
		evs = append(evs, event.Event{
			Type:  event.TypeSessionDisconnected,
			Actor: refOf(c),
			Room:  c.Room,
		})
	}
	e.online = slices.DeleteFunc(e.online, func(id string) bool { return id == charID })
	// Session-local presence records die with the session (D2 §3.9).
	e.clearSessionRecords(charID)
	if c, ok := e.st.Characters[charID]; ok {
		// T13: a persistent player leaves the room listing until the
		// next Connect; a guest record dies with the session (§4.12.4).
		c.Online = false
		if c.Guest {
			delete(e.st.Characters, charID)
			// The character record dies with the guest session, so its
			// browser known set goes too (ids are never reused).
			e.dropVisited(charID)
		}
	}
	return evs
}

// flushDeferred answers the intent replies queued during this tick's
// drain — creation (§4.12.2) — now that the snapshot is published.
// Queued creations always mark the tick dirty, so this runs on the
// commit path; the clean-tick path never has deferred replies.
func (e *Engine) flushDeferred() {
	for _, send := range e.deferred {
		send()
	}
	e.deferred = nil
}

// --- the loop and shutdown -------------------------------------------------

// Run drives Step every TickEvery until Shutdown. Start it before
// serving connections; one Run per engine.
func (e *Engine) Run() {
	e.started.Store(true)
	defer e.loopOnce.Do(func() { close(e.loopDone) })
	t := time.NewTicker(e.tickEvery)
	defer t.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-t.C:
			if err := e.Step(); err != nil {
				e.saveErr = err // read only after loopDone
			}
		}
	}
}

// Shutdown stops acceptance, lets the in-flight tick finish (bounded
// by hard, default §4.5's 4 s), performs the final save, and closes
// every sink. Safe to call from any goroutine; if the loop never
// started, the wait is skipped. On hard expiry the save is skipped
// (the tick may still be mutating state) but sinks still close.
func (e *Engine) Shutdown(hard time.Duration) error {
	if hard <= 0 {
		hard = DefaultShutdownHard
	}
	e.stopOne.Do(func() { close(e.stop) })

	if e.started.Load() {
		select {
		case <-e.loopDone:
		case <-time.After(hard):
			e.closeSinks()
			return ErrShutdownTimeout
		}
	}

	var errs []error
	if e.saveErr != nil {
		errs = append(errs, e.saveErr)
	}
	if e.persist != nil {
		if err := e.persist.Save(); err != nil {
			errs = append(errs, fmt.Errorf("engine: final save: %w", err))
		}
	}
	e.closeSinks()
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (e *Engine) closeSinks() {
	e.sinkMu.Lock()
	sinks := make([]*Sink, 0, len(e.sinks))
	for s := range e.sinks {
		sinks = append(sinks, s)
	}
	e.sinks = map[*Sink]string{}
	e.sinkMu.Unlock()
	for _, s := range sinks {
		s.Close()
	}
}

// --- Step: one logical tick ------------------------------------------------

// Step runs one logical tick of 100 ms of world time (§4.7): no
// clock, no sleep. Order is fixed (§4.6): drain submits → sight →
// combat rounds → respawns → voice → hunger → regen → patrol →
// stamp → commit → publish → push. A dirty tick commits exactly
// once: one snapshot publish, one push, one save. Returns the save
// error of a dirty tick, if any.
func (e *Engine) Step() error {
	if e.stepHook != nil {
		e.stepHook()
	}

	var tickEvents []event.Event
	dirty := false

	// 1. drain the in-queue: lines (parse → handler) and intents.
	for draining := true; draining; {
		select {
		case s := <-e.submits:
			evs, d := e.drainOne(s)
			tickEvents = append(tickEvents, evs...)
			dirty = dirty || d
		default:
			draining = false
		}
	}

	// 1b. sight (§4.15.1): aggressive charts open a fight on an
	// unengaged player in their non-safe room — after this tick's
	// submits, before the rounds (first round T+CombatRoundTicks).
	evs, d := e.sightPhase()
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// 2. combat rounds (10-tick cadence, starter first).
	evs, d = e.combatRounds()
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// 3. respawns (player 100-tick / chart 600-tick deadlines).
	evs, d = e.respawnTick()
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// 3c. voice (D5 §4.15.3): NPC ambient + dialogue — after the
	// respawns (a chart respawned this tick may speak), before the
	// patrol (it speaks in the room it stood in, then steps). Replies
	// follow the say's own event in this tick's emission order.
	evs, d = e.voicePhase(tickEvents)
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// 3d. hunger (D6a §4.15.4): player counters on the 600-tick
	// cadence — after voice, before patrol; no event, but a change
	// marks the tick dirty so the save keeps it. Disabled 2026-12-29
	// (§4.15.4 item 7): while hungerClockEnabled is false the phase
	// does not run — no decrements, no starvation hp-drain.
	if hungerClockEnabled {
		evs, d = e.hungerPhase()
		tickEvents = append(tickEvents, evs...)
		dirty = dirty || d
	}

	// 3e. regen (task 142): passive out-of-combat player HP — after
	// hunger, before patrol; no event, but a heal marks the tick
	// dirty so the commit publishes the new HP, and each healed
	// character's silent state-wake rides behind the publish below
	// (the §6.2 state recheck has no event to ride; 30 event types
	// stay 30).
	evs, d = e.regenPhase()
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// 3b. patrol (§4.15.2): scheduled charts step one room per 100
	// ticks — after the rounds and respawns (a chart that died this
	// tick does not step), before the seq stamp.
	evs, d = e.patrolPhase()
	tickEvents = append(tickEvents, evs...)
	dirty = dirty || d

	// Stamp seq on everything emitted this tick (§4.1: seq assigned
	// in emission order; refusals never reach here — no seq).
	for i := range tickEvents {
		tickEvents[i] = e.log.Append(tickEvents[i])
	}

	// Logical time always advances; only a dirty world is committed.
	e.st.Tick++

	if !dirty {
		// No commit, no delivery (§4.1): a handler's arrival block
		// without events never reaches the wire (arrivals always
		// emit — this only guards the invariant).
		e.fireMarkedSinks() // a dropped stash must not strand its mark
		e.afterPush = nil
		e.regenWake = nil // invariant: heals always mark dirty
		return nil
	}

	// 4. commit → publish → push (§4.1: delivery only after commit).
	e.st.NextSeq = e.log.NextSeq()
	e.pub.Publish(BuildSnapshot(e.st, e.world))
	// Passive regen's silent state-wakes (task 142): enqueued right
	// behind the publish, so the transport's §6.2 state recheck reads
	// the healed HP — an HP-only change carries no event.
	for _, id := range e.regenWake {
		e.wakeState(id)
	}
	e.regenWake = nil
	e.flushDeferred()
	e.push(tickEvents)
	// §5.5: the arrival blocks ride their sinks right behind the
	// pushed events — actor's room.entered line first, then the
	// block — session-only lines, never events, no seq.
	for _, ap := range e.afterPush {
		ap.sink.Enqueue(Item{Lines: ap.lines})
	}
	e.afterPush = nil
	// Turn-complete: every marked sink's delivery (events, then the
	// block) is now enqueued — signal the transports so the text
	// loop prompts only after the full response (prompt/afterPush
	// race). Fires no-op on unmarked sinks.
	e.fireMarkedSinks()
	// §4.14.5: the derived journal echoes this tick's events after
	// commit; a write failure is logged and never fails the tick (the
	// snapshot save below stays the commit).
	e.journalAppend(tickEvents)

	if e.persist != nil {
		e.persist.MarkDirty()
		e.saves++
		if err := e.persist.Save(); err != nil {
			return err
		}
	}
	return nil
}

// fireMarkedSinks signals turn-complete to every sink a drain or a
// stash marked this tick: called after the commit's last enqueue,
// and on the no-commit path that drops a stash, so TurnDone always
// lands after the full delivery (or after the delivery's deliberate
// drop). Unmarked sinks are untouched — a spurious signal could
// prompt a transport ahead of an undrained line.
func (e *Engine) fireMarkedSinks() {
	e.sinkMu.Lock()
	sinks := make([]*Sink, 0, len(e.sinks))
	for s := range e.sinks {
		sinks = append(sinks, s)
	}
	e.sinkMu.Unlock()
	for _, s := range sinks {
		s.FireTurnDone() // no-op unless this sink is marked
	}
}

// drainOne processes a single queued submit on the tick goroutine.
// Parse and resolve run engine-side against live world state (F5):
// refusal texts go straight to that session's sink — no seq, no
// commit (§4.6). Handler events are returned for this tick's
// seq-stamp and push; handler Lines go to the sink immediately (they
// are session-only, like refusals — never events, never seq). Quit
// delivers its lines, then closes the sink: the transport's one
// signal to end the session (§5.3).
func (e *Engine) drainOne(s submit) ([]event.Event, bool) {
	switch s.kind {
	case submitConnect:
		room, lines, evs, ok := e.connectNow(s.charID)
		if s.reply != nil {
			s.reply <- connectReply{room: room, lines: lines, ok: ok}
		}
		// §4.14.3: the connected event rides this tick's commit —
		// seq-stamped and pushed with every other event.
		return evs, len(evs) > 0

	case submitDisconnect:
		evs := e.disconnectNow(s.charID)
		return evs, len(evs) > 0

	case submitCreate:
		r := e.createNow(s.account, s.name, s.guest)
		if s.creply != nil {
			// Answer after this tick's publish (§4.12.2): a queued
			// creation is always a dirty tick, so the reply lands on
			// the commit path once the snapshot includes the new
			// character.
			e.deferred = append(e.deferred, func() { s.creply <- r })
		}
		return nil, true
	}

	// submitLine
	if s.sink == nil {
		return nil, false
	}
	charID := e.sinkChar(s.sink)
	// D2 §3.9 idle: every submitted line counts — refusals too —
	// stamped when the tick drains it (≤ 100 ms after submit).
	if charID != "" {
		e.stampInput(charID)
	}
	actor, ok := e.st.Characters[charID]
	if !ok {
		s.sink.Enqueue(Item{Refusal: verbs.RefusalUnknown})
		return nil, false
	}
	res := &worldResolver{e: e, charID: charID, room: actor.Room}
	p, ref := e.reg.Parse(s.line, res)
	if ref != nil {
		s.sink.Enqueue(Item{Refusal: ref.Text})
		return nil, false
	}
	// D13 §4.9.1 dead-state action gate: while dead, every verb is
	// refused at dispatch except `look`, on the existing refusal
	// channel (static text — no timer math). No event, no commit.
	if actor.Dead && p.Verb.Name != "look" {
		s.sink.Enqueue(Item{Refusal: refusalDead})
		return nil, false
	}
	h := e.handlers[p.Verb.Name]
	if h == nil {
		// Startup invariant (§4.6): New installs all 43 and
		// SetHandlers refuses a partial map, so dispatch never
		// reaches here. Defensive refusal, never a nil call.
		s.sink.Enqueue(Item{Refusal: verbs.RefusalUnknown})
		return nil, false
	}
	out := h(charID, p)
	if out.Refusal != "" {
		s.sink.Enqueue(Item{Refusal: out.Refusal})
		return nil, false
	}
	// A turn whose delivery spans the commit — events and/or the
	// §5.5 arrival block ride the commit after these inline lines —
	// marks the sink BEFORE the first enqueue, so a transport that
	// sees any of the turn's items sees the mark too and never
	// prompts between the echo and the block (the prompt/afterPush
	// race). Inline turns (look/refusal/help) never mark: they
	// deliver here and only here.
	if len(out.Events) > 0 || len(out.AfterLines) > 0 {
		s.sink.MarkCommitPending()
	}
	if len(out.Lines) > 0 {
		s.sink.Enqueue(Item{Lines: out.Lines})
	}
	if len(out.AfterLines) > 0 {
		// §5.5 arrival block: held until this tick's push has
		// delivered the room.entered line ahead of it.
		e.afterPush = append(e.afterPush, afterPushItem{sink: s.sink, lines: out.AfterLines})
	}
	if out.Quit {
		s.sink.Close()
	}
	// A dirty outcome (D2 `away`: state changed, no event) commits
	// and saves like an emitted event would (§4.2 save discipline).
	return out.Events, len(out.Events) > 0 || out.Dirty
}

func (e *Engine) sinkChar(s *Sink) string {
	e.sinkMu.Lock()
	defer e.sinkMu.Unlock()
	return e.sinks[s]
}

// --- presence records (D2 §3.9, guarded by presenceMu) ----------------------

// stampInput records a submitted input line for charID's idle clock.
func (e *Engine) stampInput(charID string) {
	e.presenceMu.Lock()
	e.lastInput[charID] = time.Now()
	e.presenceMu.Unlock()
}

// clearSessionRecords drops a character's session-local presence
// records: called on connect (fresh session) and on disconnect.
func (e *Engine) clearSessionRecords(charID string) {
	e.presenceMu.Lock()
	delete(e.lastInput, charID)
	delete(e.ignore, charID)
	e.presenceMu.Unlock()
}

// idleSince returns charID's last recorded input time (ok=false when
// the session has no record yet — never annotated, D2 §3.9).
func (e *Engine) idleSince(charID string) (time.Time, bool) {
	e.presenceMu.Lock()
	defer e.presenceMu.Unlock()
	t, ok := e.lastInput[charID]
	return t, ok
}

// ignoreList returns a copy of charID's ignore list (insertion order).
func (e *Engine) ignoreList(charID string) []string {
	e.presenceMu.Lock()
	defer e.presenceMu.Unlock()
	return append([]string(nil), e.ignore[charID]...)
}

// addIgnore appends name to charID's ignore list; reports false when
// already ignored (a silent no-op, D2 §3.9).
func (e *Engine) addIgnore(charID, name string) bool {
	e.presenceMu.Lock()
	defer e.presenceMu.Unlock()
	for _, n := range e.ignore[charID] {
		if strings.EqualFold(n, name) {
			return false
		}
	}
	e.ignore[charID] = append(e.ignore[charID], name)
	return true
}

// removeIgnore drops name from charID's ignore list (case-insensitive);
// reports false when it was not listed.
func (e *Engine) removeIgnore(charID, name string) bool {
	e.presenceMu.Lock()
	defer e.presenceMu.Unlock()
	list := e.ignore[charID]
	for i, n := range list {
		if strings.EqualFold(n, name) {
			list = append(list[:i], list[i+1:]...)
			if len(list) == 0 {
				delete(e.ignore, charID)
			} else {
				e.ignore[charID] = list
			}
			return true
		}
	}
	return false
}

// --- combat (§4.7 round = 10 ticks, §4.9.2 hit 3 in 4) --------------------

// startCombat opens an engagement and emits combat.started. It runs
// on the tick goroutine (inside a drain, or from a single-threaded
// test); the returned events must be handed to the handler's Outcome
// (or the test's tick buffer).
func (e *Engine) startCombat(starter, target string) []event.Event {
	if starter == target {
		return nil
	}
	a, ok1 := e.st.Characters[starter]
	d, ok2 := e.st.Characters[target]
	if !ok1 || !ok2 || a.Dead || d.Dead {
		return nil
	}
	for _, eng := range e.combat {
		if eng.attacker == starter || eng.defender == starter ||
			eng.attacker == target || eng.defender == target {
			return nil // already fighting
		}
	}
	e.combat = append(e.combat, engagement{
		attacker: starter,
		defender: target,
		next:     e.st.Tick + CombatRoundTicks,
	})
	return []event.Event{{
		Type:    event.TypeCombatStarted,
		Actor:   refOf(a),
		Subject: refOf(d),
		Room:    a.Room,
	}}
}

// combatRounds runs every engagement whose next round has come due,
// in tick order; a round that kills removes the engagement.
func (e *Engine) combatRounds() ([]event.Event, bool) {
	var evs []event.Event
	for i := 0; i < len(e.combat); {
		if e.st.Tick < e.combat[i].next {
			i++
			continue
		}
		round, over := e.fightRound(&e.combat[i])
		evs = append(evs, round...)
		if over {
			e.combat[i] = e.combat[len(e.combat)-1]
			e.combat = e.combat[:len(e.combat)-1]
			continue
		}
		e.combat[i].next += CombatRoundTicks
		i++
	}
	return evs, len(evs) > 0
}

// fightRound strikes in order — starter first (§4.9.2) — each strike
// missing with probability 1 in 4 (§4.9.2). A death ends the
// engagement: combat.ended (died) then character.died (§5.6 order),
// then the §4.14 kill rewards — xp_gained, level_up*, drops*.
func (e *Engine) fightRound(eng *engagement) ([]event.Event, bool) {
	order := [2]string{eng.attacker, eng.defender}
	var evs []event.Event
	for _, strikerID := range order {
		otherID := eng.defender
		if strikerID == eng.defender {
			otherID = eng.attacker
		}
		striker, ok1 := e.st.Characters[strikerID]
		other, ok2 := e.st.Characters[otherID]
		if !ok1 || !ok2 || striker.Dead || other.Dead {
			return evs, true // a participant is gone: stop the fight
		}

		if !e.strikeHits() {
			evs = append(evs, event.Event{
				Type:    event.TypeCombatMiss,
				Actor:   refOf(striker),
				Subject: refOf(other),
				Room:    striker.Room,
			})
			continue
		}

		dmg := e.damageOf(striker)
		before := other.HP
		after := before - dmg
		if after < 0 {
			after = 0
		}
		other.HP = after
		// Passive regen window (task 142): both sides of every
		// combat.damage — dealt and taken — restart the 10 s clock.
		e.stampDamage(strikerID)
		e.stampDamage(otherID)
		evs = append(evs, event.Event{
			Type:    event.TypeCombatDamage,
			Actor:   refOf(striker),
			Subject: refOf(other),
			Room:    striker.Room,
			Data:    map[string]any{"amount": dmg, "hp_before": before, "hp_after": after},
		})
		if after <= 0 {
			other.Dead = true
			other.RespawnAt = e.st.Tick + respawnTicksFor(other)
			evs = append(evs,
				event.Event{
					Type:    event.TypeCombatEnded,
					Actor:   refOf(striker),
					Subject: refOf(other),
					Room:    striker.Room,
					Data:    map[string]any{"reason": "died"},
				},
				event.Event{
					Type:    event.TypeCharacterDied,
					Actor:   refOf(striker),
					Subject: refOf(other),
					Room:    striker.Room,
				},
			)
			// §4.14.1–2: the killer's rewards follow character.died
			// in the same round — xp_gained, the level-up loop, then
			// a chart's drops — all stamped with this tick's commit.
			evs = append(evs, e.killRewards(striker, other)...)
			// Q2b §9.2: the kill trigger (combat phase) — the killer
			// alone is credited; a player victim matches no step.
			qevs, _ := e.questFireKill(striker, other)
			evs = append(evs, qevs...)
			return evs, true
		}
	}
	return evs, false
}

// killRewards is the §4.14.1–2 tail of a death, in emission order:
// the killer gains the dead chart's Chartype.XP — 0 for a player
// victim — as character.xp_gained (actor none, subject the killer);
// then, while XP >= Level*20, one character.level_up per threshold
// crossed (a big gain can cross several; XP stays cumulative);
// then, when the victim is a chart, each of its drops list spawns on
// the room ground with item.dropped (a player victim drops nothing).
// The victim must already be marked dead.
func (e *Engine) killRewards(killer, victim *store.Character) []event.Event {
	var evs []event.Event

	xp := 0
	if ct := e.chartypeOf(victim); ct != nil {
		xp = ct.XP
	}
	killer.XP += xp
	evs = append(evs, event.Event{
		Type:    event.TypeCharacterXPGained,
		Subject: refOf(killer),
		Room:    killer.Room,
		Data:    map[string]any{"amount": xp, "total": killer.XP},
	})

	// §4.14.1: while, not if — one level per threshold the total has
	// reached; HP follows MaxHP and is capped at it.
	for killer.XP >= killer.Level*20 {
		killer.Level++
		killer.MaxHP += 5
		killer.HP += 5
		if killer.HP > killer.MaxHP {
			killer.HP = killer.MaxHP
		}
		evs = append(evs, event.Event{
			Type:    event.TypeCharacterLevelUp,
			Subject: refOf(killer),
			Room:    killer.Room,
			Data:    map[string]any{"level": killer.Level},
		})
	}

	// §4.14.2: drops fire where the chart fell, before anything
	// else can move the room.
	if ct := e.chartypeOf(victim); ct != nil {
		for _, slug := range ct.Drops {
			it := store.Item{ID: e.newItemID(), Itemtype: slug, Room: victim.Room}
			e.st.Items = append(e.st.Items, it)
			evs = append(evs, event.Event{
				Type:    event.TypeItemDropped,
				Actor:   refOf(victim),
				Subject: e.itemRef(it),
				Room:    victim.Room,
				Data:    map[string]any{"itemtype": slug},
			})
		}
	}
	return evs
}

// chartypeOf returns the content chartype a character instances, or
// nil — a player instances none, and a dangling slug resolves to nil
// (Load refuses those; a hand-built fixture must not crash the tick).
func (e *Engine) chartypeOf(c *store.Character) *content.Chartype {
	if e.world == nil || c.Chartype == "" {
		return nil
	}
	for i := range e.world.Chartypes {
		if e.world.Chartypes[i].ID == c.Chartype {
			return &e.world.Chartypes[i]
		}
	}
	return nil
}

// strikeHits rolls one strike: 3 of 4 land (§4.9.2).
func (e *Engine) strikeHits() bool {
	return e.rng.IntN(4) != 0 // miss on 0 → 1 in 4
}

// damageOf is the fixed per-blow damage (§1.7): a chart's damage, or
// the player's 4 + 1 per level above 1 (§1.7 levelling).
func (e *Engine) damageOf(c *store.Character) int {
	if c.Chartype != "" {
		for _, ch := range e.world.Chartypes {
			if ch.ID == c.Chartype {
				return ch.Damage
			}
		}
		return 0
	}
	d := playerBaseDamage + (c.Level - 1)
	if d < 0 {
		return 0
	}
	return d
}

// respawnTicksFor is the death-to-respawn deadline for a victim:
// players PlayerRespawnTicks (100 = 10 s, §4.9.1 owner answer);
// charts RespawnTicks (600 = 60 s, §1-vocabulary + content
// respawn:60 authority). Chartype.Respawn does not flow into
// RespawnAt — RespawnTicks remains the chart path constant.
func respawnTicksFor(c *store.Character) uint64 {
	if c.Chartype == "" {
		return PlayerRespawnTicks
	}
	return RespawnTicks
}

// --- respawns (§4.9.1: player 100 / chart 600 ticks, full HP, home room) ---

// respawnTick returns every character whose respawn deadline has
// arrived: back at full HP in their room — players in the Exchange,
// charts in their home room (§4.9.1) — keeping level, XP, marks and
// pack. Emits character.respawned.
func (e *Engine) respawnTick() ([]event.Event, bool) {
	var evs []event.Event
	for id, c := range e.st.Characters {
		if !c.Dead || e.st.Tick < c.RespawnAt {
			continue
		}
		room := e.respawnRoom(c)
		c.Dead = false
		c.HP = c.MaxHP
		c.RespawnAt = 0
		c.Room = room
		e.noteVisited(id, room)
		evs = append(evs, event.Event{
			Type:    event.TypeCharacterRespawned,
			Subject: refOf(c),
			Room:    room,
			Data:    map[string]any{"room": room},
		})
		// §5.5: the respawn return delivers the block after the
		// character.respawned line (no room.entered fires — the
		// commit's push still leads). Online sessions only; an
		// offline respawn queues nothing.
		e.stashForChar(c.ID, e.roomBlockLines(c.ID, room, true))
	}
	return evs, len(evs) > 0
}

// stashForChar queues lines on every sink currently subscribed to
// charID — the §5.5 arrival-block delivery for respawns, which have
// no submit of their own. No sink (an offline character) is a no-op.
func (e *Engine) stashForChar(charID string, lines []string) {
	if len(lines) == 0 {
		return
	}
	e.sinkMu.Lock()
	var sinks []*Sink
	for s, id := range e.sinks {
		if id == charID {
			sinks = append(sinks, s)
		}
	}
	e.sinkMu.Unlock()
	for _, s := range sinks {
		// The respawn block rides this tick's commit behind the
		// pushed events — same mark discipline as a handler's
		// arrival block: the sink's turn is not complete until the
		// commit's last enqueue.
		s.MarkCommitPending()
		e.afterPush = append(e.afterPush, afterPushItem{sink: s, lines: lines})
	}
}

// respawnRoom is the Exchange for players and the chart's home room
// for NPCs (§4.9.1, §1.7 respawn in the chart's room).
func (e *Engine) respawnRoom(c *store.Character) string {
	if c.Chartype != "" {
		for _, ch := range e.world.Chartypes {
			if ch.ID == c.Chartype && ch.Room != "" {
				return ch.Room
			}
		}
	}
	return "exchange"
}

// --- push (§4.8) -----------------------------------------------------------

// push delivers this tick's events: audience applied at emission time
// from the committed world state (§4.8), in seq order, to every
// subscribed session's Sink. Enqueue never blocks.
func (e *Engine) push(evs []event.Event) {
	if len(evs) == 0 {
		return
	}
	e.sinkMu.Lock()
	regs := make(map[*Sink]string, len(e.sinks))
	for s, id := range e.sinks {
		regs[s] = id
	}
	e.sinkMu.Unlock()

	for sink, charID := range regs {
		c, ok := e.st.Characters[charID]
		if !ok {
			continue
		}
		obs := event.Observer{ID: charID, Room: c.Room, Channels: c.Channels}
		for i := range evs {
			if event.Sees(evs[i], obs) {
				// D2 §3.9 / D8 / D10b: an ignored character's
				// chat.spoken, emote.performed, chat.whispered and
				// channel.spoken never reach this session —
				// delivery filter only; the log and journal keep
				// the event, and other sessions are unaffected.
				// You never filter your own speech.
				if charID != evs[i].Actor.ID && e.ignoredSpeech(charID, evs[i]) {
					continue
				}
				ev := evs[i]
				sink.Enqueue(Item{Event: &ev})
			}
		}
	}
}

// ignoredSpeech reports whether ev is an ignored character's speech
// event for this session's ignore list (D2 §3.9, D8, D10b).
// chat.spoken, emote.performed, chat.whispered and channel.spoken are
// filtered; the list compares display names case-insensitively.
func (e *Engine) ignoredSpeech(charID string, ev event.Event) bool {
	switch ev.Type {
	case event.TypeChatSpoken, event.TypeEmotePerformed, event.TypeChatWhispered,
		event.TypeChannelSpoken:
	default:
		return false
	}
	e.presenceMu.Lock()
	defer e.presenceMu.Unlock()
	for _, name := range e.ignore[charID] {
		if strings.EqualFold(name, ev.Actor.Name) {
			return true
		}
	}
	return false
}

// refOf builds the character Ref of an emitted event (§2.2).
func refOf(c *store.Character) event.Ref {
	return event.Ref{Kind: event.KindCharacter, ID: c.ID, Name: c.Name}
}
