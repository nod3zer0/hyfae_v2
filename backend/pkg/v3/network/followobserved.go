package network

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Follow-observed timestamps (network-pooling ticket 08): per followed
// author, the newest note timestamp this node has observed and when that
// entry was last updated. The watermark (kind 30006) is the author's own
// signed counter — author-side truth about what was published. This is the
// observer-side complement: what the relays actually delivered to *us*.
// When two peers exchange their reports, a peer being ahead on a followed
// author means we missed content the network did deliver to someone — an
// instant gap signal with no counters required, and it works for authors
// who never publish watermarks.

// KindFollowObserved is the exchange event: one parameterized-replaceable
// report per node (d-tag "follow-observed"), content a JSON map of
// followed pubkey → stamps, capped at FollowObservedMaxEntries. The follow
// list is already public (kind 3); the stamps add only "when I last saw
// them post", so the report discloses no new reading interest.
const KindFollowObserved = 30009

// FollowObservedDTag is the report's replaceable coordinate: one live
// edition per signaling node, re-issued editions replace rather than
// append (the 30002/30006 retraction convention).
const FollowObservedDTag = "follow-observed"

// FollowStamp is one followed author's observation state.
type FollowStamp struct {
	// Latest is the timestamp of the newest note observed from the author.
	// It is the author's own embedded event timestamp — not this node's
	// clock — so two observers' stamps compare without clock-skew
	// tolerance: they read the same field of the same events.
	Latest time.Time
	// UpdatedAt is when this entry was last written here. Local clock;
	// used only for truncation ordering on publication, never compared
	// across nodes.
	UpdatedAt time.Time
	// Counts is the observed per-kind event count, keyed "ISOweek|kind"
	// (e.g. "2026-W49|1") by the EVENT's own timestamp — not arrival
	// time, so two observers' windows line up and a late backfilled
	// event lands in the week it belongs to. At most the current and
	// previous ISO week are retained: an event older than that updates
	// nothing but Latest (the windows are observation summaries, not an
	// archive). A zero count and an absent entry are distinct states
	// (zero = observed and quiet that week; absent = no evidence), which
	// is what lets a comparing peer tell "author alive, quiet lately"
	// from "this observer never saw the author".
	Counts map[string]int64
}

// stampWeekOf renders one time's ISO year-week key.
func stampWeekOf(t time.Time) string {
	year, week := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, week)
}

// stampWeekPair resolves the (current, previous) ISO week keys around now.
func stampWeekPair(now time.Time) (current, previous string) {
	return stampWeekOf(now), stampWeekOf(now.AddDate(0, 0, -7))
}

// stampCountsAdd adds one event's kind count to a copy of the stamp's
// week-keyed map. It does NOT prune: the window is anchored at the
// stamp's newest observed event (RecordFollowObserved's job), because an
// old backfilled delivery's own week must never become the window
// anchor.
func stampCountsAdd(counts map[string]int64, at time.Time, kind int) map[string]int64 {
	key := stampWeekOf(at) + "|" + strconv.Itoa(kind)
	next := make(map[string]int64, len(counts)+1)
	for k, v := range counts {
		next[k] = v
	}
	next[key]++
	return next
}

// stampCountsPrune drops week keys older than the ISO week before
// anchor's week (anchor = the author's newest observed event timestamp).
func stampCountsPrune(counts map[string]int64, anchor time.Time) map[string]int64 {
	if len(counts) == 0 {
		return nil
	}
	current, previous := stampWeekPair(anchor)
	currentPrefix, previousPrefix := current+"|", previous+"|"
	out := make(map[string]int64, len(counts))
	for key, n := range counts {
		if strings.HasPrefix(key, currentPrefix) || strings.HasPrefix(key, previousPrefix) {
			out[key] = n
		}
	}
	return out
}

// followStampWire is the wire encoding: unix seconds plus the week-keyed
// per-kind observation counts — the same map shape as the struct's, so
// producer and parser cannot drift.
type followStampWire struct {
	Latest    int64            `json:"latest"`
	UpdatedAt int64            `json:"updated_at"`
	Counts    map[string]int64 `json:"counts,omitempty"`
}

// FollowObservedReport is the wire payload: the sender's followed authors
// and their latest-observed stamps. From is stamped from the signature, as
// every coordination payload does.
type FollowObservedReport struct {
	From   string
	Stamps map[string]followStampWire
}

// ToNote renders the report as a parameterized-replaceable event: the
// d-tag is the one-live-edition coordinate, so a re-issued report replaces
// rather than appends (the 30002/30006 retraction convention).
func (r FollowObservedReport) ToNote(author social.Contact) Note {
	r.From = author.Node.Pubkey
	note := eventNote(author, KindFollowObserved, r)
	note.DTag = FollowObservedDTag
	return note
}

// stampFrom marks From from the signature — the eventNote/parseEvent
// contract every coordination payload follows.
func (r *FollowObservedReport) stampFrom(pubkey string) { r.From = pubkey }

// ParseFollowObserved decodes a report note. ok is false for a wrong-kind
// or malformed note; an empty report (nothing followed, or everything
// truncated away) is valid — an honest empty answer, never a parse error.
func ParseFollowObserved(note Note) (FollowObservedReport, bool) {
	return parseEvent[FollowObservedReport](note, KindFollowObserved, func(r FollowObservedReport) bool {
		return true
	})
}

// TrackFollows sets the tracked set: exactly the followed authors get
// entries, preserving known stamps across re-seeds (follow/unfollow changes
// the set, not the evidence). Called at boot and whenever the follow graph
// changes — the state is bounded by the follow set by construction, so
// strangers never get entries however many of their notes stream past.
func (v *NetworkView) TrackFollows(authors []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	next := make(map[string]FollowStamp, len(authors))
	for _, a := range authors {
		if a == "" {
			continue
		}
		if stamp, ok := v.followObserved[a]; ok {
			next[a] = stamp
		} else {
			next[a] = FollowStamp{}
		}
	}
	v.followObserved = next
}

// RecordFollowObserved advances a followed author's stamp to noteTS if it is
// newer than the recorded latest, and adds the event's kind to the stamp's
// week-keyed observation counts (the two most recent ISO weeks retained).
// A timestamp older than the recorded latest (an out-of-order or backfilled
// delivery) still adds its count when its week is in window — the count
// window is keyed by the event's own timestamp — but updates Latest only
// when newer. Authors without a tracked entry are ignored: bounded by
// TrackFollows.
func (v *NetworkView) RecordFollowObserved(author string, noteTS time.Time, kind int) {
	if author == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	stamp, tracked := v.followObserved[author]
	if !tracked {
		return
	}
	if noteTS.After(stamp.Latest) {
		stamp.Latest = noteTS
		stamp.UpdatedAt = v.clock()
	}
	counts := stampCountsAdd(stamp.Counts, noteTS, kind)
	// The window is anchored at the stamp's newest observed event, so an
	// old backfilled delivery cannot wipe the fresh weeks.
	if counts = stampCountsPrune(counts, stamp.Latest); len(counts) > 0 {
		stamp.Counts = counts
	} else {
		stamp.Counts = nil
	}
	v.followObserved[author] = stamp
}

// FollowObserved returns the author's stamp. ok is false for authors
// without a tracked entry.
func (v *NetworkView) FollowObserved(author string) (FollowStamp, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	stamp, ok := v.followObserved[author]
	return stamp, ok
}

// ObservedAuthors returns every pubkey whose notes this node has observed
// on the wire, most-recently-updated first — the coldstart relay-list
// sweep's discovery source: a stranger whose posts arrive on a shared
// relay is a peer worth a relay-list handshake, whether or not any follow
// exists yet. Bounded by the wire's own author population.
func (v *NetworkView) ObservedAuthors() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	type entry struct {
		pk string
		at time.Time
	}
	entries := make([]entry, 0, len(v.followObserved))
	for pk, stamp := range v.followObserved {
		entries = append(entries, entry{pk: pk, at: stamp.UpdatedAt})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].at.After(entries[j].at) })
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.pk)
	}
	return out
}

// RelayListKnown reports whether any relay list for pubkey has been
// ingested into the view. The coldstart sweep's skip rule: a peer whose
// list is already here costs the handshake query nothing and is skipped.
func (v *NetworkView) RelayListKnown(pubkey string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.relayLists[pubkey]) > 0
}

// FollowObservedSnapshot copies the tracked stamps for publication, capped
// at FollowObservedMaxEntries by most recently updated (the entries most
// likely to carry signal for a comparing peer), ID-ordered within the same
// instant for determinism.
func (v *NetworkView) FollowObservedSnapshot() map[string]FollowStamp {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if len(v.followObserved) <= FollowObservedMaxEntries {
		out := make(map[string]FollowStamp, len(v.followObserved))
		for a, s := range v.followObserved {
			out[a] = s
		}
		return out
	}
	type row struct {
		author string
		stamp  FollowStamp
	}
	rows := make([]row, 0, len(v.followObserved))
	for a, s := range v.followObserved {
		rows = append(rows, row{a, s})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].stamp.UpdatedAt != rows[j].stamp.UpdatedAt {
			return rows[i].stamp.UpdatedAt.After(rows[j].stamp.UpdatedAt)
		}
		return rows[i].author < rows[j].author
	})
	out := make(map[string]FollowStamp, FollowObservedMaxEntries)
	for _, r := range rows[:FollowObservedMaxEntries] {
		out[r.author] = r.stamp
	}
	return out
}

// CompareFollowObserved names the followed authors a peer is ahead of us
// on: their latest-observed note timestamp is strictly newer than ours. A
// peer behind us (or level) produces nothing — the comparison is a gap
// signal for the *reader*, never a leaderboard. Authors we do not follow
// are never compared: a stranger's stamps are not our business and not our
// gap. Comparison is on the notes' own timestamps, so a future-dated peer
// stamp is a real note timestamp this node has genuinely not seen, not
// clock skew.
func (v *NetworkView) CompareFollowObserved(peer map[string]FollowStamp) []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var gaps []string
	for author, mine := range v.followObserved {
		theirs, ok := peer[author]
		if !ok {
			continue
		}
		theirLatest := time.Unix(theirs.Latest.Unix(), 0)
		if theirLatest.After(mine.Latest) {
			gaps = append(gaps, author)
		}
	}
	sort.Strings(gaps)
	return gaps
}

// ReportFromSnapshot converts a snapshot into the wire payload, the same
// truncation discipline FollowObservedSnapshot applies. The counts map
// rides through unchanged — the wire's shape is the struct's shape, so
// producer and parser cannot drift.
func ReportFromSnapshot(snap map[string]FollowStamp) FollowObservedReport {
	stamps := make(map[string]followStampWire, len(snap))
	for a, s := range snap {
		stamps[a] = followStampWire{Latest: s.Latest.Unix(), UpdatedAt: s.UpdatedAt.Unix(), Counts: s.Counts}
	}
	return FollowObservedReport{Stamps: stamps}
}

// SnapshotFromReport decodes a parsed report's stamps into FollowStamps
// (the receiver-side half of the wire conversion).
func SnapshotFromReport(r FollowObservedReport) map[string]FollowStamp {
	out := make(map[string]FollowStamp, len(r.Stamps))
	for a, s := range r.Stamps {
		out[a] = FollowStamp{Latest: time.Unix(s.Latest, 0), UpdatedAt: time.Unix(s.UpdatedAt, 0), Counts: s.Counts}
	}
	return out
}

// RequestAuthorSince publishes the gap want: "author's notes since we last
// saw one" — the ordinary two-phase discovery path, not a new mechanism. A
// closed want (single author + since) retracts itself once satisfied, the
// same way every author-shaped backfill want does.
func (b *Backfill) RequestAuthorSince(author string, since time.Time) {
	if b.queue == nil || author == "" {
		return
	}
	b.emitWant(WantList{
		Handle:  b.newHandle(),
		Authors: []string{author},
		Since:   since,
	})
}

// FollowReconciliationBatch is one batch run's outcome: per-author
// verdicts (the summary's selection evidence) and how the roster split
// across the paths. Authors absent from Verdicts were never attempted —
// the batch's peer set did not reach them, which is not a completion
// claim (ticket 09: a summary is never a proof of equivalence).
type FollowReconciliationBatch struct {
	// Verdicts maps author → one of the Reconciliation* verdict values.
	Verdicts map[string]string
	// Opened counts the frame sessions the batch actually opened.
	Opened int
	// PlainWants counts the authors routed to the plain author-shaped
	// want (unsupported peers, or a peer roster empty of capabilities).
	PlainWants int
	// Peers lists the co-followers the batch actually aimed sessions at.
	Peers []string
}

// followBatchMaxConcurrent bounds the simultaneous child frames one batch
// runs: the sessions share one Home coordination listener (the frame
// plane is the Subscriber's standing coordination REQ — no per-author
// sockets), but each open session holds its own negentropy vector in
// memory, so the bound is a memory bound, not a connection one.
const followBatchMaxConcurrent = 8

// followBatchCofollowCap bounds how many co-followers one batch enlists.
// Two complementary peers usually cover a roster; more than this adds
// coordinating evidence for the same authors without new coverage.
const followBatchCofollowCap = 4

// ReconcileFollowBatch reconciles this node's whole follow roster against
// its co-followers (subscription-liveness ticket 09): the bounded batch
// above the per-author reconciliation machinery. Selection: co-followers
// (peers we share a follow edge with — the roster's actual community, not
// every capable stranger) that published CapNegentropy AND are Home
// hub-reachable (an advertised relay the node currently holds a
// connection for — one shared Home socket, never one per author).
//
// Per author the batch picks the first co-follower (deterministic by
// pubkey) that has not already been enlisted for that author's session
// and opens at most followBatchMaxConcurrent child frames — the
// per-author sessions' claimant locks, handles, and fetch paths stay
// exactly the ones RequestAuthorReconciliation established; the batch
// adds selection, bounding, and verdicts, not a second protocol.
//
// Authors whose verdict window shows a current fresh verdict are skipped
// (the summary is cheap evidence, re-evaluated next pass); unsupported
// peers route those authors to the plain want. The batch never claims
// equivalence from counts: verdicts select candidate work, and the
// frame exchange itself is the only equivalence evidence.
func (b *Backfill) ReconcileFollowBatch(coFollowers func() []string) FollowReconciliationBatch {
	out := FollowReconciliationBatch{Verdicts: map[string]string{}}
	if b.queue == nil || coFollowers == nil {
		return out
	}
	follows := b.followSource
	if follows == nil {
		return out
	}
	roster := follows()
	if len(roster) == 0 {
		return out
	}

	// Capability discovery: co-followers that claim the frame protocol
	// AND sit on a relay we currently hold a connection for — the
	// Home-connected shape (the batch rides the standing coordination
	// REQ those hubs already serve; a co-follower reachable only through
	// a dial we do not hold is next pass's candidate, not this one's).
	connected := make(map[string]struct{})
	for _, id := range b.conn.ConnectedRelayIDs() {
		connected[id] = struct{}{}
	}
	peers := make([]string, 0, followBatchCofollowCap)
	for _, peer := range coFollowers() {
		if peer == b.self.Node.Pubkey {
			continue
		}
		if !b.conn.view.PeerHasCapability(peer, CapNegentropy) {
			continue
		}
		hubReachable := false
		for _, relay := range b.conn.view.OutboxRelays(peer) {
			if _, ok := connected[relay.ID]; ok {
				hubReachable = true
				break
			}
		}
		if !hubReachable {
			continue
		}
		peers = append(peers, peer)
		if len(peers) == followBatchCofollowCap {
			break
		}
	}
	sort.Strings(peers)
	out.Peers = peers
	if len(peers) == 0 {
		// No capable hub-connected co-follower: the whole roster takes
		// the plain-want path — the same degrade the per-author flow
		// applies, applied once at the batch level.
		for _, author := range roster {
			stamp, _ := b.conn.view.FollowObserved(author)
			b.RequestAuthorSince(author, stamp.Latest)
			out.PlainWants++
			out.Verdicts[author] = ReconciliationUnsupported
		}
		return out
	}

	verdicts := b.FollowReconciliationVerdicts()
	// One peer per author this pass, round-robin over the peer list so
	// two complementary co-followers split the roster instead of both
	// covering the same head of it.
	opened := 0
	for i, author := range roster {
		if verdicts[author] == ReconciliationFresh {
			out.Verdicts[author] = ReconciliationFresh
			continue // the fresh verdict is current evidence; re-check next pass
		}
		if opened >= followBatchMaxConcurrent {
			break // the bound is the point: the rest is next pass's work
		}
		peer := peers[i%len(peers)]
		b.RequestAuthorReconciliation(author, peer)
		out.Verdicts[author] = ""
		out.Opened++
		opened++
	}
	return out
}

// RecordFollowObserved folds one peer report into the gap check: every
// followed author the peer has observed a newer note from than we have
// gets one author-shaped want since our latest — the ordinary two-phase
// path, no new mechanism. Our own report echoing back is a no-op (a
// self-comparison is all-equal by construction), and a malformed report
// is dropped silently, the parse-error convention every coordination
// ingest follows.
func (b *Backfill) RecordFollowObserved(note Note) {
	report, ok := ParseFollowObserved(note)
	if !ok || report.From == b.self.Node.Pubkey {
		return
	}
	gaps := b.conn.view.CompareFollowObserved(SnapshotFromReport(report))
	for _, author := range gaps {
		// Network-pooling ticket 09: a capable reporter gets the
		// reconciliation path — the difference computed in frames, the ids
		// fetched through the ordinary phase-B path. A stock nostr client
		// gets the plain author want, the missing-capability default (no
		// attempt, no timer against a peer that cannot answer).
		if b.conn.view.PeerHasCapability(report.From, CapNegentropy) {
			b.RequestAuthorReconciliation(author, report.From)
			continue
		}
		stamp, _ := b.conn.view.FollowObserved(author)
		b.RequestAuthorSince(author, stamp.Latest)
	}
}
