package network

import (
	"math"
	"sort"
	"sync"
	"time"
)

// RelayRanker measures which relays actually deliver, so relay selection can
// prefer the ones that do.
//
// The signal already existed and was thrown away. Every note the node learns
// carries the relays it was seen on, and the backfill knows exactly which
// notes it had to go and dig for — but nothing joined the two, so a relay that
// answered every author query this node ever sent and a relay that has never
// returned a byte were the same size in Convergence's set-cover, and the
// tie between them was broken by which relay ID sorts first
// (netview.go's selectByCoverageLocked). That is the "measured, then discarded"
// gap relays-as-trackers ticket 03 exists to close.
//
// What counts as having served us is deliberately narrow: this node asked for
// something over the relay plane and received a note it did not hold. Not
// "was reachable" (liveness already measures that, and a reachable relay that
// returns nothing is exactly the relay this ranking should demote), not
// "published something" (that is the responder's tally in NetState, and
// serving other people says nothing about whether they will answer us).
//
// Credit decays: UsefulnessHalfLife says how long a served want keeps voting,
// UsefulnessCredit is where repeated service stops adding anything, and
// UsefulnessFloor is where a tally is dropped rather than kept. All three are
// in budgets.go rather than here, so the sim run ticket 07 asserts against
// quotes the same numbers this code uses.
//
// Nil is a usable ranker: an unwired node scores every relay 0, which is
// today's behaviour, so the degrade is the absence of a preference and never a
// failed selection.
type RelayRanker struct {
	mu     sync.Mutex
	served map[string]tally
	// now is the clock seam the tests drive, so "half a half-life ago" has
	// one answer per test instead of depending on wall time.
	now func() time.Time
}

// NewRelayRanker returns a ranker that has measured nothing yet, which is the
// same posture as a node that has never fetched anything: no preference, no
// penalty.
func NewRelayRanker() *RelayRanker {
	return &RelayRanker{served: map[string]tally{}, now: time.Now}
}

// tally is one subject's decayed credit and the instant it was last worth
// that much. Keeping the instant rather than a timestamp-per-event is what
// bounds memory: a relay's whole history is two numbers, however many notes it
// has handed us.
type tally struct {
	credit float64
	at     time.Time
}

// creditAt is the credit as of now: halved for every half-life that has passed
// since it was earned, and zero once it has decayed past UsefulnessFloor —
// at which point "served us a fortnight ago" and "never served us" are the
// same answer to every question ranking asks, and saying otherwise would let a
// long-ago favour buy a slot forever.
func (t tally) creditAt(now time.Time) float64 {
	if t.credit == 0 {
		return 0
	}
	age := now.Sub(t.at)
	if age <= 0 {
		return t.credit
	}
	credit := t.credit * math.Pow(0.5, float64(age)/float64(UsefulnessHalfLife))
	if credit < UsefulnessFloor {
		return 0
	}
	return credit
}

// RecordServed credits relayID with one want it delivered.
//
// The keys are relay IDs this node dialed — the SeenOn of a note its own query
// returned — so the map is bounded by the connection set rather than by
// anything a peer chooses to name. That is why this plane needs no eviction
// policy: the only way to grow it is to talk to more relays, which is a
// decision this node already caps.
func (k *RelayRanker) RecordServed(relayID string) {
	if k == nil || relayID == "" {
		return
	}
	now := k.clock()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.served == nil {
		k.served = make(map[string]tally)
	}
	credit := k.served[relayID].creditAt(now) + 1
	if credit > UsefulnessCredit {
		// Saturated: the question is answered, and letting volume keep
		// buying credit is how a chatty relay outranks an honest one.
		credit = UsefulnessCredit
	}
	k.served[relayID] = tally{credit: credit, at: now}
}

// Score is relayID's credit as of now, 0 for a relay that has never served us
// (or served us so long ago it no longer counts as evidence).
func (k *RelayRanker) Score(relayID string) float64 {
	if k == nil {
		return 0
	}
	now := k.clock()
	k.mu.Lock()
	defer k.mu.Unlock()
	t := k.served[relayID]
	if t.credit == 0 {
		return 0
	}
	credit := t.creditAt(now)
	if credit == 0 {
		// Retire it: the panel should be able to say "this relay is not a
		// thing we remember", and a map of expired tallies would say
		// otherwise to Readout forever.
		delete(k.served, relayID)
		return 0
	}
	return credit
}

// Preference is the shape NetworkView.SelectByCoverageOutbox consults: higher
// wins between two relays that cover the same people. Returns nil for a nil
// ranker so an unwired node installs today's lexicographic tie-break.
func (k *RelayRanker) Preference() func(relayID string) float64 {
	if k == nil {
		return nil
	}
	return k.Score
}

// RelayUsefulness is one relay's measured credit. Presence in a Readout is
// itself the statement "this relay has served us recently": a relay we asked and
// got nothing from has no entry, because the ranker records fills rather than
// asks, and the panel's reachability figures (connected, latency, last error)
// are where "asked and got nothing" belongs.
type RelayUsefulness struct {
	RelayID string
	// Credit is the decayed tally, from UsefulnessFloor up to UsefulnessCredit.
	Credit float64
}

// Readout lists what the ranker currently believes — only what it believes:
// highest credit first, ties by relay ID, so the screen and any export of it are
// stable between two polls of the same state.
func (k *RelayRanker) Readout() []RelayUsefulness {
	if k == nil {
		return nil
	}
	type row struct {
		id     string
		credit float64
	}
	now := k.clock()
	k.mu.Lock()
	rows := make([]row, 0, len(k.served))
	for id, t := range k.served {
		credit := t.creditAt(now)
		if credit == 0 {
			delete(k.served, id)
			continue
		}
		rows = append(rows, row{id: id, credit: credit})
	}
	k.mu.Unlock()

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].credit != rows[j].credit {
			return rows[i].credit > rows[j].credit
		}
		return rows[i].id < rows[j].id
	})
	out := make([]RelayUsefulness, 0, len(rows))
	for _, r := range rows {
		out = append(out, RelayUsefulness{RelayID: r.id, Credit: r.credit})
	}
	return out
}

func (k *RelayRanker) clock() time.Time {
	if k.now == nil {
		return time.Now()
	}
	return k.now()
}
