package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

const impactDigestInterval = 24 * time.Hour

// ImpactDigestPayload is deliberately local presentation data, not a public
// reputation score. The count is distinct trusted adopters whose current
// judgment exactly matches one of this node's own contributions.
type ImpactDigestPayload struct {
	Kind            string `json:"kind"`
	TargetID        string `json:"targetId"`
	Namespace       string `json:"namespace,omitempty"`
	Value           string `json:"value,omitempty"`
	TrustedAdopters int    `json:"trustedAdopters"`
}

// ImpactDigestResponse reports freshly filed rows, not the total number of
// moving contributions already seen by an earlier run.
type ImpactDigestResponse struct {
	Raised int `json:"raised"`
}

type impactContribution struct {
	payload ImpactDigestPayload
	key     string
}

// Run recounts on open and once per day. Fail-open logging at the caller is
// unnecessary: a failed read returns before any snapshots advance, and the
// next open/daily tick retries the whole digest. The explicit refreshImpact op
// makes the same pass deterministic for tests and on-demand hosts.
func (n *Notification) Run(ctx context.Context) error {
	_, _ = n.runImpactDigest(ctx)
	_, _ = n.runContributionServedDigest(ctx)
	ticker := time.NewTicker(impactDigestInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			_, _ = n.runImpactDigest(ctx)
			_, _ = n.runContributionServedDigest(ctx)
		}
	}
}

func (n *Notification) refreshImpact(ctx context.Context, _ struct{}) (ImpactDigestResponse, error) {
	return n.runImpactDigest(ctx)
}

func (n *Notification) runImpactDigest(ctx context.Context) (ImpactDigestResponse, error) {
	n.digestMu.Lock()
	defer n.digestMu.Unlock()
	if n.notes == nil || n.wiki == nil || n.wotStore == nil || n.nots == nil || n.self == "" {
		return ImpactDigestResponse{}, fmt.Errorf("notification: impact digest is not fully configured")
	}

	labels, err := n.notes.ListContributionAdoptions(ctx, n.self)
	if err != nil {
		return ImpactDigestResponse{}, fmt.Errorf("notification: list label adoptions: %w", err)
	}
	endorsements, err := n.wiki.ListEndorsementAdoptions(ctx, n.self)
	if err != nil {
		return ImpactDigestResponse{}, fmt.Errorf("notification: list wiki adoptions: %w", err)
	}
	rows := append(labels, endorsements...)
	counts := make(map[string]impactContribution)
	adopters := make(map[string]map[string]struct{})
	for _, row := range rows {
		keyBytes, err := json.Marshal([4]string{row.Kind, row.TargetID, row.Namespace, row.Value})
		if err != nil {
			return ImpactDigestResponse{}, err
		}
		key := string(keyBytes)
		if _, found := counts[key]; !found {
			counts[key] = impactContribution{
				key: key,
				payload: ImpactDigestPayload{
					Kind: row.Kind, TargetID: row.TargetID,
					Namespace: row.Namespace, Value: row.Value,
				},
			}
			adopters[key] = make(map[string]struct{})
		}
		if row.LabelerPubkey != n.self {
			adopters[key][row.LabelerPubkey] = struct{}{}
		}
	}

	engine, err := n.wotCache.Get(ctx, n.wotStore)
	if err != nil {
		return ImpactDigestResponse{}, fmt.Errorf("notification: rehydrate impact trust graph: %w", err)
	}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		contrib := counts[key]
		for adopter := range adopters[key] {
			// The existing trusted/untrusted split's rule: positive belief
			// mass is an accepted position; absence and pure distrust are not.
			p, u, found := engine.GetOpinion("", adopter)
			if found && p > wot.BaseRate*u {
				contrib.payload.TrustedAdopters++
			}
		}
		counts[key] = contrib
	}

	snapshot, err := n.nots.ImpactDigestSnapshot(ctx, n.self)
	if err != nil {
		return ImpactDigestResponse{}, fmt.Errorf("notification: read impact snapshot: %w", err)
	}
	response := ImpactDigestResponse{}
	for _, key := range keys {
		contrib := counts[key]
		count := contrib.payload.TrustedAdopters
		if count > snapshot[key] {
			payload, err := json.Marshal(contrib.payload)
			if err != nil {
				return response, err
			}
			if _, err := n.handleRaise(ctx, RaiseRequest{
				Type: "impact.adopted", Payload: payload,
			}); err != nil {
				return response, err
			}
			response.Raised++
		}
		// Save decreases as well as increases. A retraction stays silent but
		// makes a later fresh adoption visible against the real baseline.
		if err := n.nots.SaveImpactDigestSnapshot(ctx, n.self, contrib.key, count); err != nil {
			return response, err
		}
	}
	return response, nil
}
