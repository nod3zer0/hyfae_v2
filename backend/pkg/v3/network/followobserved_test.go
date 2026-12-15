package network

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Network-pooling ticket 08: per-follow latest-observed stamps and the
// kind-30009 exchange that turns two observers of the same author into an
// instant gap check.

func TestFollowObserved_TrackedSetBoundsRecording(t *testing.T) {
	v, clock := newDecayView()
	v.TrackFollows([]string{"carol", "dave"})

	ts := clock.now().Add(-time.Hour)
	v.RecordFollowObserved("carol", ts, 1)
	v.RecordFollowObserved("stranger", ts.Add(time.Minute), 1) // untracked: ignored

	stamp, ok := v.FollowObserved("carol")
	require.True(t, ok)
	assert.Equal(t, ts, stamp.Latest, "followed author's stamp recorded")
	assert.False(t, stamp.UpdatedAt.IsZero(), "recording stamps the update instant")

	_, ok = v.FollowObserved("stranger")
	assert.False(t, ok, "stranger never gets an entry — the map is bounded by the follow set")

	// Re-seed preserves evidence and follows set exactly.
	v.TrackFollows([]string{"carol"})
	_, ok = v.FollowObserved("carol")
	require.True(t, ok, "re-seed preserves the known stamp's entry")
	assert.Equal(t, ts, stamp.Latest)
	_, ok = v.FollowObserved("dave")
	assert.False(t, ok, "unfollowed author's entry dropped on re-seed")
}

func TestFollowObserved_OutOfOrderDeliveryDoesNotRegress(t *testing.T) {
	v, clock := newDecayView()
	v.TrackFollows([]string{"carol"})

	newer := clock.now()
	older := newer.Add(-2 * time.Hour)
	v.RecordFollowObserved("carol", newer, 1)
	v.RecordFollowObserved("carol", older, 1) // a backfill arriving late

	stamp, _ := v.FollowObserved("carol")
	assert.Equal(t, newer, stamp.Latest, "the stamp tracks the newest observation, not arrival order")
}

func TestFollowObserved_CompareDetectsGaps(t *testing.T) {
	v, clock := newDecayView()
	v.TrackFollows([]string{"carol", "dave"})
	mine := clock.now()
	v.RecordFollowObserved("carol", mine, 1)
	v.RecordFollowObserved("dave", mine, 1)

	peerAhead := map[string]FollowStamp{
		"carol":    {Latest: mine.Add(time.Hour)}, // peer saw a newer carol note
		"dave":     {Latest: mine},                // level
		"stranger": {Latest: mine.Add(time.Hour)}, // not our follow
	}
	gaps := v.CompareFollowObserved(peerAhead)
	assert.Equal(t, []string{"carol"}, gaps, "only the author the peer is ahead on and we follow")

	peerBehind := map[string]FollowStamp{
		"carol": {Latest: mine.Add(-time.Hour)},
		"dave":  {Latest: mine},
	}
	assert.Empty(t, v.CompareFollowObserved(peerBehind), "a peer behind us is not our gap")
}

func TestFollowObserved_WireRoundTrip(t *testing.T) {
	v, clock := newDecayView()
	v.TrackFollows([]string{"carol"})
	v.RecordFollowObserved("carol", clock.now().Add(-time.Minute), 1)

	report := ReportFromSnapshot(v.FollowObservedSnapshot())
	note := report.ToNote(contact("alice"))
	require.Equal(t, KindFollowObserved, note.Kind)
	require.Equal(t, FollowObservedDTag, note.DTag, "parameterized-replaceable coordinate")

	got, ok := ParseFollowObserved(note)
	require.True(t, ok)
	assert.Equal(t, "alice", got.From, "From is taken from the note author, not the payload")

	decoded := SnapshotFromReport(got)
	require.Len(t, decoded, 1)
	gotStamp := decoded["carol"]
	wantStamp := v.FollowObservedSnapshot()["carol"]
	assert.Equal(t, wantStamp.Latest.Unix(), gotStamp.Latest.Unix(), "latest survives the wire at second granularity")
	assert.Equal(t, wantStamp.UpdatedAt.Unix(), gotStamp.UpdatedAt.Unix(), "updatedAt survives the wire at second granularity")
	assert.Equal(t, wantStamp.Counts, gotStamp.Counts, "week-keyed counts survive the wire unchanged")
}

func TestFollowObserved_CountsWindowAndWeeks(t *testing.T) {
	v, clock := newDecayView()
	v.TrackFollows([]string{"carol", "dave"})

	now := clock.now()
	// Three kinds this week, one kind last week, one event older than the
	// two-week window (counted nowhere, but Latest still advances only on
	// the newest). Seven days lands in the previous ISO week on every date;
	// the old nine-day offset crossed into two ISO weeks back around week
	// boundaries and was correctly pruned before the assertion read it.
	lastWeek := now.AddDate(0, 0, -7)
	v.RecordFollowObserved("carol", now, 1)
	v.RecordFollowObserved("carol", now, 1)
	v.RecordFollowObserved("carol", now, 1111)
	v.RecordFollowObserved("carol", lastWeek, 1)
	v.RecordFollowObserved("carol", now.AddDate(0, 0, -20), 1)

	stamp, ok := v.FollowObserved("carol")
	require.True(t, ok)
	currentWeek := stampWeekOf(now)
	previousWeek := stampWeekOf(lastWeek)
	assert.Equal(t, int64(2), stamp.Counts[currentWeek+"|1"], "this week's kind-1 count")
	assert.Equal(t, int64(1), stamp.Counts[currentWeek+"|1111"], "this week's other-kind count")
	assert.Equal(t, int64(1), stamp.Counts[previousWeek+"|1"], "last week's kind-1 count")
	for key := range stamp.Counts {
		assert.True(t, strings.HasPrefix(key, currentWeek+"|") || strings.HasPrefix(key, previousWeek+"|"),
			"the window keeps only the two most recent ISO weeks, not %q", key)
	}
	assert.Equal(t, now, stamp.Latest, "the newest event advances Latest")

	// A tracked-but-quiet author keeps a distinct zero/absent boundary:
	// entries exist (Latest stamped, windows present), an unobserved
	// author has none.
	quiet, ok := v.FollowObserved("dave")
	require.True(t, ok, "a tracked author keeps its entry even with no observations")
	assert.Nil(t, quiet.Counts, "no observations = no count evidence, distinct from a zero week")
}

func TestFollowObserved_CompareTellsAbsentFromZero(t *testing.T) {
	v, _ := newDecayView()
	v.TrackFollows([]string{"carol"})

	// A peer report naming carol with no counts is evidence the peer
	// knows the author but observed nothing; absence from the report is
	// no evidence at all. Both are valid; the comparison stays on Latest
	// (the count windows are per-observer views, not comparable facts).
	peerZero := map[string]FollowStamp{"carol": {}}
	assert.Empty(t, v.CompareFollowObserved(peerZero), "a zero stamp is level, not a gap")
	peerAhead := map[string]FollowStamp{"carol": {Latest: time.Now().Add(time.Hour)}}
	assert.Equal(t, []string{"carol"}, v.CompareFollowObserved(peerAhead), "a newer peer Latest is the gap signal")
}

func TestFollowObserved_ReportTruncatesToBudget(t *testing.T) {
	v, clock := newDecayView()
	authors := make([]string, FollowObservedMaxEntries+5)
	for i := range authors {
		authors[i] = string(rune('a'+i%26)) + string(rune('0'+i/26)) // distinct
	}
	v.TrackFollows(authors)
	// Each author observed, in order — later authors have newer updates, so
	// truncation must keep the most recently updated and drop the tail.
	for i, a := range authors {
		v.RecordFollowObserved(a, clock.now().Add(time.Duration(i)*time.Second), 1)
		clock.tick(time.Second)
	}

	snap := v.FollowObservedSnapshot()
	require.Len(t, snap, FollowObservedMaxEntries, "report payload capped at the budget")
	_, kept := snap[authors[0]]
	assert.False(t, kept, "the oldest-updated entry is the one truncated away")
	_, kept = snap[authors[len(authors)-1]]
	assert.True(t, kept, "the newest-updated entry survives")
}

func TestBackfill_RequestAuthorSinceEmitsWant(t *testing.T) {
	hub := newMemNet()
	alice := newNode(t, hub, "alice", []string{"alice"})

	// A raw observer on alice's outbox relay — the want's publish target —
	// reads the emitted event off the wire.
	r := hub.relay("wss://r-alice")
	obs, cancel := r.subscribe()
	defer cancel()

	since := time.Unix(1730000000, 0)
	alice.back.RequestAuthorSince("carol", since)

	select {
	case note := <-obs.ch:
		w, ok := ParseWantList(note)
		require.True(t, ok, "emitted event is a parsable want-list")
		assert.Equal(t, []string{"carol"}, w.Authors)
		assert.Equal(t, since.Unix(), w.Since.Unix())
	case <-time.After(2 * time.Second):
		t.Fatal("author-shaped want never left the node")
	}
}

// TestE2E_FollowObservedReportClosesMissedPostGap is the ticket's scripted
// scenario: alice and bob both follow carol; carol posts while only alice
// is subscribed (bob's live fan-out never happened — the miss); alice's
// kind-30009 report tells bob he is behind; the ordinary two-phase path
// fetches the missed note verbatim. Scripted relays (memNet hub) and users
// (plain pubkeys), the same tier TestE2E_TwoPhaseDiscoveryAcrossNodes uses.
func TestE2E_FollowObservedReportClosesMissedPostGap(t *testing.T) {
	hub := newMemNet()
	participants := []string{"alice", "bob", "carol"}

	// Alice is up and subscribed first; she follows carol.
	alice := newNode(t, hub, "alice", participants)
	alice.view.TrackFollows([]string{"carol"})

	// Carol posts while only alice's subscription is live. Alice observes
	// it (and holds it, so her fulfiller can answer a later want for it).
	carolPost := Note{
		ID: "n1", Kind: 1, Author: contact("carol"),
		Content: "post bob missed", Raw: []byte("signed-n1"),
		Timestamp: time.Now(),
	}
	alice.store.Put(carolPost)
	hub.relay("wss://r-carol").publish(carolPost)

	// Alice's stamp for carol advanced to the post's own timestamp — the
	// subscriber recorded it on live delivery.
	require.Eventually(t, func() bool {
		stamp, ok := alice.view.FollowObserved("carol")
		return ok && stamp.Latest.Equal(carolPost.Timestamp)
	}, 2*time.Second, 10*time.Millisecond, "alice observed carol's post live")

	// Bob comes up after the miss: no live sub existed when the post
	// fanned out, so he never received it.
	bob := newNode(t, hub, "bob", participants)
	bob.view.TrackFollows([]string{"carol"})
	time.Sleep(20 * time.Millisecond) // let bob's subscriptions register

	stamp, ok := bob.view.FollowObserved("carol")
	require.True(t, ok, "carol is tracked for bob")
	assert.True(t, stamp.Latest.IsZero(), "bob genuinely missed the post — his stamp never advanced")

	// Alice publishes her follow-observed report (the rendezvous Run leg's
	// publication body, driven here on the wire directly).
	report := ReportFromSnapshot(alice.view.FollowObservedSnapshot())
	require.Len(t, report.Stamps, 1, "report carries the followed author's stamp")
	hub.relay("wss://r-alice").publish(report.ToNote(contact("alice")))

	// Bob's subscriber routes the report to his backfill; the comparison
	// finds carol ahead of his zero stamp; one author-shaped want goes out;
	// alice's fulfiller answers from her store; bob fetches verbatim.
	assert.Eventually(t, func() bool {
		bob.back.sweep()
		return bob.store.Has("n1")
	}, 2*time.Second, 20*time.Millisecond, "missed post fetched after the report closed the gap")

	got, ok := bob.store.Get("n1")
	require.True(t, ok)
	assert.Equal(t, []byte("signed-n1"), got.Raw, "delivered verbatim, as every two-phase fetch is")
}
