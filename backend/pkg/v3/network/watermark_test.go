package network

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// newTestSigner builds a throwaway identity for the signed-note tests.
// pkg/v3/network does not import identity outside tests (the network
// layer signs nothing itself — its callers do), so the test-only
// dependency is the seam that keeps that rule intact.
func newTestSigner(t *testing.T) identity.Signer {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	return id.Signer
}

// isoWeekOf tests the ISO-week tag the watermark's d-tag carries: Monday
// UTC starts a week, and the tag must be stable for every instant inside
// one week so author and follower independently derive the same address.
func TestISOWeekTag(t *testing.T) {
	// A Wednesday in October 2026, mid-day UTC: week 2026-W42.
	wed := time.Date(2026, time.October, 14, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-W42", ISOWeekTag(wed))

	// Monday 00:00 UTC is already the new week...
	monday := time.Date(2026, time.October, 12, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-W42", ISOWeekTag(monday))
	// ...and Sunday 23:59 is still it.
	sunday := time.Date(2026, time.October, 18, 23, 59, 59, 0, time.UTC)
	assert.Equal(t, "2026-W42", ISOWeekTag(sunday))

	// The next Monday rolls over.
	nextMonday := time.Date(2026, time.October, 19, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-W43", ISOWeekTag(nextMonday))

	// A local timezone far from UTC does not shift the week: the tag is
	// computed in UTC by design (Monday UTC reset, per the ticket). This
	// instant is Oct 19 07:00 JST — still Oct 18 22:00 UTC, week 42.
	tokyo := time.Date(2026, time.October, 19, 7, 0, 0, 0, time.FixedZone("JST", 9*3600))
	assert.Equal(t, "2026-W42", ISOWeekTag(tokyo))
}

// weekStart tests the Monday-UTC boundary helper the follower-side
// "since Monday" count uses.
func TestWeekStart(t *testing.T) {
	wed := time.Date(2026, time.October, 14, 12, 0, 0, 0, time.UTC)
	start := WeekStart(wed)
	assert.Equal(t, time.Date(2026, time.October, 12, 0, 0, 0, 0, time.UTC), start)
	// The start is exactly the week's own Monday midnight UTC, even when
	// handed a Monday itself (truncation, not floor-plus-seven).
	assert.Equal(t, start, WeekStart(start))
}

// TestWatermarkNoteRoundTrip proves the parameterized-replaceable wire
// shape: kind 30006, the ISO-week d-tag, and the per-kind counters
// surviving the ToNote/ParseWatermark round trip — the follower side
// reads exactly what the author side wrote.
func TestWatermarkNoteRoundTrip(t *testing.T) {
	author := social.Contact{Node: social.NewNode("author-pk", "")}
	w := Watermark{
		Week: ISOWeekTag(time.Date(2026, time.October, 14, 0, 0, 0, 0, time.UTC)),
		Counts: map[string]int{
			"1":    4, // posts
			"6":    2, // reposts
			"1111": 7, // comments
		},
	}
	note := w.toNote(author)

	assert.Equal(t, KindWatermark, note.Kind)
	assert.Equal(t, w.Week, note.DTag, "the ISO-week rides the d-tag so the event is parameterized-replaceable per week")

	parsed, ok := ParseWatermark(note)
	require.True(t, ok, "a well-formed watermark must parse")
	assert.Equal(t, author.Node.Pubkey, parsed.From)
	assert.Equal(t, w.Week, parsed.Week)
	assert.Equal(t, w.Counts, parsed.Counts)
}

// TestWatermarkParseRejectsWrongKindAndEmpty proves the decoder's guards:
// a note of another kind, or a watermark naming no week or carrying no
// counters, is not a watermark — an empty counters map would make every
// follower-side comparison trivially pass and silently mask gaps.
func TestWatermarkParseRejectsWrongKindAndEmpty(t *testing.T) {
	author := social.Contact{Node: social.NewNode("author-pk", "")}

	wrongKind := Watermark{Week: "2026-W41", Counts: map[string]int{"1": 1}}.toNote(author)
	wrongKind.Kind = 1
	_, ok := ParseWatermark(wrongKind)
	assert.False(t, ok, "a kind-1 note is not a watermark")

	emptyCounts := Watermark{Week: "2026-W41"}.toNote(author)
	_, ok = ParseWatermark(emptyCounts)
	assert.False(t, ok, "a watermark with no counters matches nothing and is rejected")

	noWeek := Watermark{Counts: map[string]int{"1": 1}}.toNote(author)
	_, ok = ParseWatermark(noWeek)
	assert.False(t, ok, "a watermark naming no week cannot be keyed and is rejected")

	garbage := Note{Kind: KindWatermark, Content: "not json"}
	_, ok = ParseWatermark(garbage)
	assert.False(t, ok, "malformed content is not a watermark")
}

// TestWatermarkSignedNote proves the production publish shape: a signed
// kind-30006 event whose Raw bytes survive intact, so wssConn.Publish
// (which rejects Raw-less notes) accepts it and a relay stores a real
// Nostr event, not an unsigned coordination ghost.
func TestWatermarkSignedNote(t *testing.T) {
	signer := newTestSigner(t)
	author := social.Contact{Node: social.NewNode(signer.Pubkey(), "")}
	w := Watermark{
		Week:   "2026-W41",
		Counts: map[string]int{"1": 3},
	}
	now := time.Date(2026, time.October, 14, 8, 0, 0, 0, time.UTC)
	note, err := w.SignedNote(signer, author, now)
	require.NoError(t, err)

	assert.Equal(t, KindWatermark, note.Kind)
	assert.Equal(t, w.Week, note.DTag)
	assert.Equal(t, signer.Pubkey(), note.Author.Node.Pubkey)
	require.NotEmpty(t, note.Raw, "the wire form needs signed Raw bytes")
	assert.Equal(t, now, note.Timestamp)

	// Raw is a verifiable signed event carrying the d-tag and payload.
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt))
	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	require.True(t, ok, "the marshaled bytes must verify as signed")
	assert.Equal(t, KindWatermark, evt.Kind)
	assert.Equal(t, w.Week, evt.Tags.GetD())

	// And it parses back through the same decoder the follower uses.
	parsed, ok := ParseWatermark(note)
	require.True(t, ok)
	assert.Equal(t, signer.Pubkey(), parsed.From)
	assert.Equal(t, w.Week, parsed.Week)
	assert.Equal(t, w.Counts, parsed.Counts)
}
