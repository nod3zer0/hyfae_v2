package wiki

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func TestEndorsementBonus(t *testing.T) {
	cases := []struct {
		name            string
		endorse, debunk int64
		want            float64
	}{
		{"no endorsements", 0, 0, 0},
		{"clamped at max", 100, 0, endorsementScoreWeight},
		{"clamped at min", 0, 100, -endorsementScoreWeight},
		{"half of max", maxCountedNetEndorsements / 2, 0, endorsementScoreWeight / 2},
		{"debunks cancel endorsements", 5, 5, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := endorsementBonus(tc.endorse, tc.debunk)
			if got != tc.want {
				t.Errorf("endorsementBonus(%d, %d) = %v, want %v", tc.endorse, tc.debunk, got, tc.want)
			}
		})
	}
}

func insertWikiHead(t *testing.T, ctx context.Context, db *store.DB, dTag, eventID, authorPub string, createdAt int64) {
	t.Helper()
	require.NoError(t, db.Q.InsertNode(ctx, authorPub))
	require.NoError(t, db.Q.InsertWikiArticle(ctx, dbgen.InsertWikiArticleParams{
		EventID:   eventID,
		DTag:      dTag,
		AuthorPub: authorPub,
		CreatedAt: createdAt,
	}))
	require.NoError(t, db.Q.UpsertWikiArticleHead(ctx, dbgen.UpsertWikiArticleHeadParams{
		DTag:      dTag,
		AuthorPub: authorPub,
		EventID:   eventID,
		CreatedAt: createdAt,
	}))
}

// TestSynthesize_NoSignalFallsBackToNewest documents the pre-existing tie-break this
// change deliberately preserves: with no personal trust evaluations and no
// endorsements for either author, the newer revision still wins.
func TestSynthesize_NoSignalFallsBackToNewest(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	insertWikiHead(t, ctx, db, "bitcoin", "alice-event", "alice-pub", 100)
	insertWikiHead(t, ctx, db, "bitcoin", "bob-event", "bob-pub", 200)

	synth, err := Synthesize(ctx, db, network.NewService(db), "bitcoin")
	require.NoError(t, err)
	require.NotNil(t, synth.Primary)
	require.Equal(t, "bob-event", synth.Primary.EventID)
}

// TestSynthesize_NetEndorsementsBreakTiesWhenTrustIsFlat verifies the actual gap this
// change closes: without it, a reader with no personal trust evaluations for either
// author gets a flat neutral CalculateOverallWoT score for both, so ranking degrades to
// "whichever was published most recently" - not a meaningful WoT pick. A well-endorsed
// older revision should now win over a merely-newer, unendorsed one.
func TestSynthesize_NetEndorsementsBreakTiesWhenTrustIsFlat(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	insertWikiHead(t, ctx, db, "bitcoin", "alice-event", "alice-pub", 100)
	insertWikiHead(t, ctx, db, "bitcoin", "bob-event", "bob-pub", 200)

	for i := 0; i < maxCountedNetEndorsements; i++ {
		labeler := fmt.Sprintf("endorser-%d-pub", i)
		require.NoError(t, db.Q.InsertNode(ctx, labeler))
		require.NoError(t, db.Q.InsertWikiEndorsement(ctx, dbgen.InsertWikiEndorsementParams{
			EventID:       fmt.Sprintf("endorsement-%d", i),
			TargetEventID: "alice-event",
			LabelerPub:    labeler,
			LabelValue:    "endorse",
			CreatedAt:     int64(i),
		}))
		require.NoError(t, db.Q.UpsertWikiEndorsementHead(ctx, dbgen.UpsertWikiEndorsementHeadParams{
			TargetEventID: "alice-event",
			LabelerPub:    labeler,
			LabelValue:    "endorse",
			CreatedAt:     int64(i),
		}))
	}

	synth, err := Synthesize(ctx, db, network.NewService(db), "bitcoin")
	require.NoError(t, err)
	require.NotNil(t, synth.Primary)
	require.Equal(t, "alice-event", synth.Primary.EventID,
		"the well-endorsed-but-older revision should win when trust is flat")
}

// TestSynthesize_DirectTrustStillDominatesLargeGaps ensures the bounded endorsement
// bonus can't overturn a real difference in personal trust - it's a fallback signal for
// the flat-trust case, not a replacement for direct trust.
func TestSynthesize_DirectTrustStillDominatesLargeGaps(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	insertWikiHead(t, ctx, db, "bitcoin", "alice-event", "alice-pub", 100)
	insertWikiHead(t, ctx, db, "bitcoin", "bob-event", "bob-pub", 200)

	// bob is heavily endorsed, but the reader directly distrusts him far more than the
	// endorsement bonus (+/-1.0 max) can offset against alice's default neutral score.
	for i := 0; i < maxCountedNetEndorsements; i++ {
		labeler := fmt.Sprintf("endorser-%d-pub", i)
		require.NoError(t, db.Q.InsertNode(ctx, labeler))
		require.NoError(t, db.Q.InsertWikiEndorsement(ctx, dbgen.InsertWikiEndorsementParams{
			EventID:       fmt.Sprintf("endorsement-%d", i),
			TargetEventID: "bob-event",
			LabelerPub:    labeler,
			LabelValue:    "endorse",
			CreatedAt:     int64(i),
		}))
		require.NoError(t, db.Q.UpsertWikiEndorsementHead(ctx, dbgen.UpsertWikiEndorsementHeadParams{
			TargetEventID: "bob-event",
			LabelerPub:    labeler,
			LabelValue:    "endorse",
			CreatedAt:     int64(i),
		}))
	}
	require.NoError(t, db.Q.UpsertTrustEvaluation(ctx, dbgen.UpsertTrustEvaluationParams{
		ID:         "trust-bob",
		SubjectPub: "bob-pub",
		Weight:     0.0, // reader's worst possible rating of bob
		Source:     "test",
	}))

	synth, err := Synthesize(ctx, db, network.NewService(db), "bitcoin")
	require.NoError(t, err)
	require.NotNil(t, synth.Primary)
	require.Equal(t, "alice-event", synth.Primary.EventID,
		"a real direct-trust gap should win over the bounded endorsement bonus")
}
