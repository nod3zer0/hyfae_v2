package hyfsim

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Event is one entry in the run's append-only JSONL event log — the
// raw truth every later report (and the overseer) reads. Every engine
// call the driver makes, every scenario beat, every steering decision
// lands here exactly once.
type Event struct {
	// Seq is the entry's 1-based sequence number, assigned at write.
	Seq int64 `json:"seq"`

	// Time is the wall clock at write.
	Time time.Time `json:"time"`

	// Turn is the global turn counter at write (0 for pre-turn
	// events like seed state and beats fired outside a persona turn).
	Turn int64 `json:"turn"`

	// Persona names the acting persona ("" for world-level events).
	Persona string `json:"persona,omitempty"`

	// Kind is the event's type: "turn", "act", "beat", "seed",
	// "error", "snapshot", "resume".
	Kind string `json:"kind"`

	// Module and Op name the engine call for Kind=="act" or "observe"
	// (also set on retry/idle decisions, kind "think").
	Module string `json:"module,omitempty"`
	Op     string `json:"op,omitempty"`

	// Request and Response carry the op payloads verbatim (JSON
	// encoded inside the JSONL line).
	Request  json.RawMessage `json:"request,omitempty"`
	Response json.RawMessage `json:"response,omitempty"`

	// Err is the op's error string, when it failed.
	Err string `json:"err,omitempty"`

	// Detail is free-form event payload (beat metadata, seed
	// description, snapshot path...).
	Detail json.RawMessage `json:"detail,omitempty"`
}

// Event kinds.
const (
	EventTurn     = "turn"
	EventAct      = "act"
	EventThink    = "think" // the decision before an act (brain output, retries, idle)
	EventObserve  = "observe"
	EventLLM      = "llm" // one brain round trip: model, attempt, token usage
	EventBeat     = "beat"
	EventSteer    = "steer"   // an overseer adjustment: activity rate, memory note
	EventControl  = "control" // an implementation variant applied before turns
	EventSeed     = "seed"
	EventRNGSeed  = "rng-seed" // the driver's random source seed, logged once at run start (hyfsim seed, not EventSeed's follow seeding)
	EventError    = "error"
	EventSnapshot = "snapshot"
	EventResume   = "resume"
	// EventBelief is phase 2's belief record: one persona's full
	// per-claim belief vector after a snapshot-step update, or the
	// card-ratchet fire (Detail carries "ratchet" for the ratchet
	// record, "belief" for the trajectory record). The scorer's
	// primary phase-2 metric source.
	EventBelief = "belief"

	// EventTurnTimeout marks a turn whose TurnTimeout deadline fired —
	// the census must be able to tell turns the harness cut from turns
	// the persona chose to idle.
	EventTurnTimeout = "turn-timeout"
)

// EventLog is the run's append-only JSONL writer. It is safe for
// concurrent use by multiple goroutines and assigns Seq under its
// lock so the log is a total order, not a per-writer interleave. (The
// driver runs persona turns concurrently when an LLM brain is wired —
// this lock is what keeps that safe.)
type EventLog struct {
	mu   sync.Mutex
	f    *os.File
	w    *bufio.Writer
	seq  int64
	path string
	now  func() time.Time
}

// SetNowFunc selects the event timestamp source before Run starts. Existing
// timestamps, including resumed history and explicit test fixtures, are kept.
func (l *EventLog) SetNowFunc(now func() time.Time) { l.now = now }

// OpenEventLog opens (creating if needed) the run's events.jsonl.
func OpenEventLog(runDir string) (*EventLog, error) {
	path := filepath.Join(runDir, "events.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("hyfsim: open event log: %w", err)
	}
	return &EventLog{f: f, w: bufio.NewWriter(f), path: path, now: time.Now}, nil
}

// Append writes one event, assigning Seq and Time. Detail/Request/
// Response are used as given; the caller fills the semantic fields.
func (l *EventLog) Append(e Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e.Seq = l.seq
	if e.Time.IsZero() {
		if l.now != nil {
			e.Time = l.now()
		} else {
			e.Time = time.Now()
		}
	}
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("hyfsim: encode event %d: %w", e.Seq, err)
	}
	if _, err := l.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("hyfsim: write event %d: %w", e.Seq, err)
	}
	if err := l.w.Flush(); err != nil {
		return fmt.Errorf("hyfsim: flush event %d: %w", e.Seq, err)
	}
	return nil
}

// Sync flushes buffered events and fsyncs the underlying file — the
// "fsync-on-snapshot" durability point. Appends already flush to the
// OS, which survives a process kill; Sync additionally survives a
// machine crash.
func (l *EventLog) Sync() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.w.Flush(); err != nil {
		return fmt.Errorf("hyfsim: flush for sync: %w", err)
	}
	if err := l.f.Sync(); err != nil {
		return fmt.Errorf("hyfsim: fsync event log: %w", err)
	}
	return nil
}

// LastSeq returns the highest sequence number written. On a resumed
// run this is rebuilt by Replay.
func (l *EventLog) LastSeq() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq
}

// Close flushes and closes the underlying file.
func (l *EventLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.w.Flush(); err != nil {
		return err
	}
	return l.f.Close()
}

// ReadEvents reads a run's whole event log — used by resume (to find
// the turn counter) and by the report.
func ReadEvents(runDir string) ([]Event, error) {
	f, err := os.Open(filepath.Join(runDir, "events.jsonl"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("hyfsim: read event log: %w", err)
	}
	defer f.Close()

	var out []Event
	sc := bufio.NewScanner(f)
	// Beat posts can be large (whole post bodies in Detail); allow
	// generous lines without going unbounded.
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("hyfsim: parse event line %d: %w", len(out)+1, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// replayInto rebuilds an EventLog's sequence counter from an existing
// file, so a resumed run's Seq continues where the interrupted one
// left off.
func (l *EventLog) replayInto(events []Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range events {
		if e.Seq > l.seq {
			l.seq = e.Seq
		}
	}
}
