package rendezvous

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

type RelayCoverage struct {
	RelayURL       string
	CoveredFollows []string
	UniqueCovered  []string
}

type FollowCoverage struct {
	TotalFollows     int
	ReachableFollows int
	CoverageRatio    float64
	PerRelay         map[string]*RelayCoverage
}

func ComputeFollowCoverage(ctx context.Context, db *store.DB, myPub string) (*FollowCoverage, error) {
	follows, err := db.Q.GetFollows(ctx, myPub)
	if err != nil {
		return nil, err
	}

	coverage := &FollowCoverage{
		TotalFollows: len(follows),
		PerRelay:     make(map[string]*RelayCoverage),
	}

	reachable := make(map[string]bool)

	for _, friendPub := range follows {
		outboxRelays, err := db.Q.GetUserOutboxRelays(ctx, friendPub)
		if err != nil || len(outboxRelays) == 0 {
			continue
		}

		reachable[friendPub] = true

		for _, relayURL := range outboxRelays {
			rc, ok := coverage.PerRelay[relayURL]
			if !ok {
				rc = &RelayCoverage{RelayURL: relayURL}
				coverage.PerRelay[relayURL] = rc
			}
			rc.CoveredFollows = append(rc.CoveredFollows, friendPub)
		}
	}

	coverage.ReachableFollows = len(reachable)
	if coverage.TotalFollows > 0 {
		coverage.CoverageRatio = float64(coverage.ReachableFollows) / float64(coverage.TotalFollows)
	}

	// Compute unique coverage per relay
	for relayURL, rc := range coverage.PerRelay {
		for _, pub := range rc.CoveredFollows {
			unique := true
			for otherURL, otherRC := range coverage.PerRelay {
				if otherURL == relayURL {
					continue
				}
				for _, otherPub := range otherRC.CoveredFollows {
					if otherPub == pub {
						unique = false
						break
					}
				}
				if !unique {
					break
				}
			}
			if unique {
				rc.UniqueCovered = append(rc.UniqueCovered, pub)
			}
		}
	}

	return coverage, nil
}
