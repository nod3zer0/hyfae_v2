package network

import (
	"sort"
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
}

// followStampWire is the wire encoding: unix seconds.
type followStampWire struct {
	Latest    int64 `json:"latest"`
	UpdatedAt int64 `json:"updated_at"`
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
// newer than the recorded latest. A timestamp older than the recorded
// latest (an out-of-order or backfilled delivery) updates nothing but is
// not an error — the stamp tracks the newest observation, not arrival
// order. Authors without a tracked entry are ignored: bounded by TrackFollows.
func (v *NetworkView) RecordFollowObserved(author string, noteTS time.Time) {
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
		v.followObserved[author] = FollowStamp{Latest: noteTS, UpdatedAt: v.clock()}
	}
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
// truncation discipline FollowObservedSnapshot applies.
func ReportFromSnapshot(snap map[string]FollowStamp) FollowObservedReport {
	stamps := make(map[string]followStampWire, len(snap))
	for a, s := range snap {
		stamps[a] = followStampWire{Latest: s.Latest.Unix(), UpdatedAt: s.UpdatedAt.Unix()}
	}
	return FollowObservedReport{Stamps: stamps}
}

// SnapshotFromReport decodes a parsed report's stamps into FollowStamps
// (the receiver-side half of the wire conversion).
func SnapshotFromReport(r FollowObservedReport) map[string]FollowStamp {
	out := make(map[string]FollowStamp, len(r.Stamps))
	for a, s := range r.Stamps {
		out[a] = FollowStamp{Latest: time.Unix(s.Latest, 0), UpdatedAt: time.Unix(s.UpdatedAt, 0)}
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
