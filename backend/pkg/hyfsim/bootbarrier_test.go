package hyfsim

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// bootbarrier_test.go is relay-robustness ticket 04's measurement of the
// fake-bus boot race — the original radek artifact (factcheck3-sl: "one
// engine of 50 subscribed after turn-0 beats; its missed ancestry
// snowballed", 149 rating FK drops all at one store). The fake bus has no
// retention, so a delivery that lands on a not-yet-attached engine is not
// late, it is lost: exactly the permanent dangling thread the relay
// substrate plus ADR 0015 backfill closed for relay mode, and what a
// boot barrier has to close here.
//
// The scenario is radek's shape with the driver removed: every persona
// authors the moment the world boots — a post, then the two FK-dependent
// classes on top of other personas' fresh ids (comment, rating) — and the
// assertion is the invariant the race broke: after the content settles,
// every persona holds every post, lists every comment under its root, and
// carries every rating row. Zero dangling across N boots is the DoD; the
// per-boot FK log lines are the corroborating count.

func TestFakeBusBootRaceNoDanglingThreads(t *testing.T) {
	const (
		boots     = 20
		castSize  = 6
		settleFor = 300 * time.Millisecond
	)
	names := []string{"ana", "boz", "eva", "fid", "hus", "iva"}[:castSize]

	for b := 0; b < boots; b++ {
		t.Run(fmt.Sprintf("boot-%02d", b), func(t *testing.T) {
			cfg := &Config{Personas: make([]PersonaConfig, 0, castSize)}
			for _, n := range names {
				cfg.Personas = append(cfg.Personas, PersonaConfig{Name: n, Card: "boot race probe"})
			}
			w, err := NewWorld(cfg, t.TempDir())
			if err != nil {
				t.Fatalf("NewWorld: %v", err)
			}
			defer w.Shutdown()
			ctx := context.Background()

			personas := make([]*Persona, castSize)
			for i, n := range names {
				if personas[i] = w.Persona(n); personas[i] == nil {
					t.Fatalf("no persona %s", n)
				}
			}

			// Turn zero, immediately: no settle between boot and authoring.
			postIDs := make([]string, castSize)
			for i, p := range personas {
				postIDs[i] = posted(t, p, fmt.Sprintf("boot %d: %s authors first", b, p.Name))
			}
			comments := make([]string, castSize) // i's comment, under post (i+1)
			for i, p := range personas {
				root := postIDs[(i+1)%castSize]
				var cmt struct {
					Comment struct {
						ID string `json:"id"`
					} `json:"comment"`
				}
				if err := p.ActJSON(ctx, "comment", "create",
					map[string]any{"rootId": root, "content": fmt.Sprintf("boot %d: %s replies", b, p.Name), "agreement": 0.5, "quality": 0.5}, &cmt); err != nil {
					t.Fatalf("%s comment.create: %v", p.Name, err)
				}
				comments[i] = cmt.Comment.ID
			}
			// i rates post (i+2): ratings are the class whose FK refusal
			// was radek's visible symptom (149 log lines, one store).
			for i, p := range personas {
				target := postIDs[(i+2)%castSize]
				if err := p.ActJSON(ctx, "rating", "rate",
					map[string]any{"postId": target, "agreement": 0.6, "quality": 0.8}, &struct{}{}); err != nil {
					t.Fatalf("%s rating.rate: %v", p.Name, err)
				}
			}

			time.Sleep(settleFor)

			// The invariant: ancestry, comments and ratings complete at
			// every engine. These three checks are precisely the classes
			// the pilot report says dangled/skipped/FK-dropped for radek.
			for i, id := range postIDs {
				for _, p := range personas {
					if !holdsPost(t, p, id) {
						t.Fatalf("boot %d: %s never holds %s's post — the boot race lost the ancestry", b, p.Name, names[i])
					}
				}
			}
			for i, root := range postIDs {
				want := comments[(i-1+castSize)%castSize] // the comment whose author index precedes this root's
				for _, p := range personas {
					if !hasID(commentIDs(t, p, root), want) {
						t.Fatalf("boot %d: %s is missing comment %s under post %s — a comment dangled", b, p.Name, want, root)
					}
				}
			}
			for i := range personas {
				rater := personas[i]
				target := postIDs[(i+2)%castSize]
				for _, p := range personas {
					if !ratedHere(t, p, target, rater.Pubkey()) {
						t.Fatalf("boot %d: %s lacks %s's rating of %s's post — a rating FK-dropped", b, p.Name, rater.Name, names[(i+2)%castSize])
					}
				}
			}
		})
	}
}
