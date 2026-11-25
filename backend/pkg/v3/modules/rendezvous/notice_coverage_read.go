package rendezvous

// The notice-coverage read (post-notice forwarding, network-view ticket
// 11): the covered-set gate's verdict as THIS viewer computed it — per
// covered subject, the qualifying claimants and the relays they publish
// to. It is a read-only projection of NetworkView memory (claims,
// presence, trust-gated adoption all live there; nothing is persisted),
// so the answer is honest about being local: "who covers this subject
// for me, right now" — never a global claim.
//
// The screen pairs this with rendezvous.graph and relay.map: the graph
// read supplies people and follow edges, the relay map supplies health
// and tag evidence, this op supplies the forwarding layer the other two
// cannot see.

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// NoticeClaimantReadout is one qualifying claimant of a covered subject:
// who covers it, where their notices publish, and how fresh the presence
// edition their claim borrows its liveness from is.
type NoticeClaimantReadout struct {
	Pubkey string `json:"pubkey"`
	// Name is the stored profile name when the nodes table holds one;
	// empty means the client renders the pubkey fallback.
	Name string `json:"name,omitempty"`
	// RelayIDs are the claimant's outbox relays — the notice REQ leg's
	// dial targets for this subject.
	RelayIDs []string `json:"relayIds"`
	// PresenceAgeSeconds is how old the claimant's latest presence
	// edition is. A claim is only as fresh as this number is small
	// (under PresenceFreshnessWindow); the age is the honest display,
	// not a boolean "online".
	PresenceAgeSeconds int `json:"presenceAgeSeconds"`
}

// NoticeCoverageEntry is one covered subject with its claimants.
type NoticeCoverageEntry struct {
	// SubjectType is "author", "tag", or "thread" — the fixed claim
	// vocabulary, not a free-form label.
	SubjectType string `json:"subjectType"`
	SubjectID   string `json:"subjectId"`
	// SubjectName is the human rendering when the backend holds one: the
	// tag's own spelling for tag subjects, a stored profile name for
	// author subjects. Empty means the client falls back to the ID.
	SubjectName string                  `json:"subjectName,omitempty"`
	Claimants   []NoticeClaimantReadout `json:"claimants"`
}

// NoticeCoverageResponse lists every subject the viewer's gate currently
// counts as covered, sorted by subject type then ID for deterministic
// rendering. Empty is a valid day-zero answer, not an error.
type NoticeCoverageResponse struct {
	Entries []NoticeCoverageEntry `json:"entries"`
}

// handleNoticeCoverage projects the covered set. The gate itself runs
// inside NoticeClaimants (freshness, trust, presence cross-check); this
// handler only joins names and resolves the claimants' outbox relays.
func (r *Rendezvous) handleNoticeCoverage(ctx context.Context) (NoticeCoverageResponse, error) {
	if r.view == nil {
		return NoticeCoverageResponse{}, fmt.Errorf("rendezvous: no network view configured")
	}
	now := time.Now()
	claimants := r.view.NoticeClaimants(now)

	// Names: one nodes-list read, the graph read's join shape — the UI
	// must not need one profile.get per claimant.
	names := make(map[string]string)
	if r.nodeRepo != nil {
		if nodes, err := r.nodeRepo.List(ctx); err == nil {
			for _, n := range nodes {
				if n.Name != "" {
					names[n.Pubkey] = n.Name
				}
			}
		}
	}

	entries := make([]NoticeCoverageEntry, 0, len(claimants))
	for subject, cks := range claimants {
		entry := NoticeCoverageEntry{
			SubjectType: subject.Type,
			SubjectID:   subject.ID,
		}
		switch subject.Type {
		case network.ClaimSubjectTag:
			// The tag is its own name — the spelling IS the community.
			entry.SubjectName = subject.ID
		case network.ClaimSubjectAuthor:
			entry.SubjectName = names[subject.ID]
		}
		for _, ck := range cks {
			readout := NoticeClaimantReadout{
				Pubkey:   ck,
				Name:     names[ck],
				RelayIDs: make([]string, 0, 2),
			}
			if at, ok := r.view.ForwarderPresenceAt(ck); ok {
				readout.PresenceAgeSeconds = int(now.Sub(at).Seconds())
			}
			for _, relay := range r.view.OutboxRelays(ck) {
				readout.RelayIDs = append(readout.RelayIDs, relay.ID)
			}
			entry.Claimants = append(entry.Claimants, readout)
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].SubjectType == entries[j].SubjectType {
			return entries[i].SubjectID < entries[j].SubjectID
		}
		return entries[i].SubjectType < entries[j].SubjectType
	})
	return NoticeCoverageResponse{Entries: entries}, nil
}
