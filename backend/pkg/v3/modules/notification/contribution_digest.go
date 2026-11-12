package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// servedWindow is the digest's reporting window, settled in the
// media-webrtc ticket-10 grilling: a 7-day sliding window over the
// contribution ledger's ServedAt rows, no calendar edges, computed from
// the same rows the contribution summary folds — no second source of
// truth. Pruning bounds the scan.
const servedWindow = 7 * 24 * time.Hour

// servingDigestKey is the change-gate row's key in the impact-digest
// snapshot table. The value stored under it is the unix time of the
// newest serving row the digest has already accounted for — a watermark,
// not a count: a sliding window makes totals non-monotonic (rows age
// out), so "something new happened" is the only honest gate. The impact
// snapshot table is generic per-key integer state; reusing it keeps the
// change-gate durable through restarts without a new table.
const servingDigestKey = "contribution.served.watermark"

// ContributionServedPayload is the resource-serving digest line
// (media-webrtc ticket 10): both directions, counts only — items are
// served fetches on both planes (event rows count ids, blob rows count
// one sha256), peers are distinct counterparties. No bytes (accounting
// display), no per-peer names (the cooperative-incentives frame rejects
// score-keeping), window implicitly the 7 days before the digest ran.
// Deliberately local presentation data, same posture as
// ImpactDigestPayload: never a public score.
type ContributionServedPayload struct {
	ServedPeers   int `json:"servedPeers"`
	ServedItems   int `json:"servedItems"`
	ServedByPeers int `json:"servedByPeers"`
	ServedByItems int `json:"servedByItems"`
}

// ContributionServedResponse reports whether this pass raised the
// digest notification, mirroring ImpactDigestResponse.
type ContributionServedResponse struct {
	Raised int `json:"raised"`
}

// refreshContribution is the deterministic op-face of the serving
// digest, the twin of refreshImpact.
func (n *Notification) refreshContribution(ctx context.Context, _ struct{}) (ContributionServedResponse, error) {
	return n.runContributionServedDigest(ctx)
}

// runContributionServedDigest reads the contribution ledger into the
// 7-day both-direction summary and raises one "contribution.served"
// notification when — and only when — serving rows exist that are newer
// than the last accounted watermark. A zero-serving week stays silent:
// a digest that nags "you served nobody" is guilt-tripping, not
// visibility (ticket 10's change-gate decision).
func (n *Notification) runContributionServedDigest(ctx context.Context) (ContributionServedResponse, error) {
	n.digestMu.Lock()
	defer n.digestMu.Unlock()
	if n.nots == nil || n.contributions == nil || n.self == "" {
		return ContributionServedResponse{}, fmt.Errorf("notification: contribution digest is not fully configured")
	}
	now := n.now()
	cutoff := now.Add(-servedWindow).Unix()

	entries, err := n.contributions.ListContributions(ctx)
	if err != nil {
		return ContributionServedResponse{}, fmt.Errorf("notification: list contribution ledger: %w", err)
	}

	var payload ContributionServedPayload
	servedTo := make(map[string]struct{})
	servedBy := make(map[string]struct{})
	watermark := int64(0)
	newest := int64(0)
	for _, e := range entries {
		if e.ServedAt > watermark {
			watermark = e.ServedAt
		}
		if e.ServedAt < cutoff {
			continue // outside the window: folded to zero by definition, not by decay
		}
		if e.ServedAt > newest {
			newest = e.ServedAt
		}
		ids := idsOf(e)
		if e.Peer == n.self {
			// Responder-side: this node served someone. Rows written
			// before ticket 09 carry no requester — they still count
			// their items, they just cannot name a peer.
			payload.ServedItems += ids
			if e.Requester != "" {
				servedTo[e.Requester] = struct{}{}
			}
			continue
		}
		// Requester-side: a peer served this node.
		payload.ServedByItems += ids
		servedBy[e.Peer] = struct{}{}
	}
	payload.ServedPeers = len(servedTo)
	payload.ServedByPeers = len(servedBy)

	// The change-gate read: the watermark as of the last digest run.
	// Unset (first run ever, or the table predates this feature) reads
	// as zero — everything counts as new once, then never again until
	// fresh rows arrive. The snapshot table's value column is an int;
	// unix seconds fit until 2038, a distant problem for a watermark
	// whose resolution is a day.
	snapshot, err := n.nots.ImpactDigestSnapshot(ctx, n.self)
	if err != nil {
		return ContributionServedResponse{}, fmt.Errorf("notification: read serving watermark: %w", err)
	}
	previous := int64(snapshot[servingDigestKey])

	response := ContributionServedResponse{}

	// The window's presence check keeps a zero week silent even when
	// the watermark is zero: a first run on a fresh account files
	// nothing.
	if (payload.ServedItems > 0 || payload.ServedByItems > 0) && newest > previous {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return response, err
		}
		if _, err := n.handleRaise(ctx, RaiseRequest{
			Type: "contribution.served", Payload: encoded,
		}); err != nil {
			return response, err
		}
		response.Raised++
	}

	// Save decreases as well as increases, same rule as the impact
	// digest: the watermark never moves backward, so a re-run of the
	// same instant cannot re-notify, and rows that aged out cannot
	// resurrect themselves.
	if watermark < previous {
		watermark = previous
	}
	if err := n.nots.SaveImpactDigestSnapshot(ctx, n.self, servingDigestKey, int(watermark)); err != nil {
		return response, fmt.Errorf("notification: save serving watermark: %w", err)
	}
	return response, nil
}

// idsOf counts the served items in one ledger row the same way the
// module-side contribution summary does: the NoteIDs JSON array's
// length — event rows carry note ids, blob rows carry one sha256, and
// one row is one served fetch on either plane. A malformed row (never
// written by this code) counts as zero rather than failing the digest.
func idsOf(e repository.ContributionEntry) int {
	var ids []string
	if err := json.Unmarshal([]byte(e.NoteIDs), &ids); err != nil {
		return 0
	}
	return len(ids)
}
