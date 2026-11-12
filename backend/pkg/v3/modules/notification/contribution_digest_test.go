package notification_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	notification "nod3zer0/hyfae-v2/backend/pkg/v3/modules/notification"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Contribution-served digest coverage (media-webrtc ticket 10): the
// 7-day fold arithmetic (a row at day-8 counts as zero), both
// directions populated from the ledger, the change-gate's silence on
// unchanged and empty weeks, and the restart-persistent watermark that
// keeps a re-run from re-notifying.

func seedContribution(t *testing.T, u *impactUser, e repository.ContributionEntry) {
	t.Helper()
	if err := u.store.Contributions().RecordContribution(context.Background(), e); err != nil {
		t.Fatalf("RecordContribution: %v", err)
	}
}

func runContributionDigest(t *testing.T, u *impactUser) notification.ContributionServedResponse {
	t.Helper()
	var resp notification.ContributionServedResponse
	u.handle(t, "notification", "refreshContribution", struct{}{}, &resp)
	return resp
}

func contributionServedNotifications(t *testing.T, u *impactUser) []notification.ContributionServedPayload {
	t.Helper()
	var list notification.ListResponse
	u.handle(t, "notification", "list", notification.ListRequest{}, &list)
	out := []notification.ContributionServedPayload{}
	for _, item := range list.Items {
		if item.Type != "contribution.served" {
			continue
		}
		var payload notification.ContributionServedPayload
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			t.Fatalf("unmarshal contribution.served payload: %v", err)
		}
		out = append(out, payload)
	}
	return out
}

func TestNotification_ContributionDigestCountsWindowAndBothDirections(t *testing.T) {
	u := newImpactUser(t)
	ctx := context.Background()
	_ = ctx
	now := time.Now().Unix()

	// Responder-side (this node served): one recent blob row to alice,
	// one event row to bob that has already aged out of the window.
	seedContribution(t, u, repository.ContributionEntry{Peer: u.pubkey, NoteIDs: `["aa11"]`, Weight: 1,
		ServedAt: now - int64(time.Hour.Seconds()), Kind: repository.ContributionKindBlob, Requester: "alice"})
	seedContribution(t, u, repository.ContributionEntry{Peer: u.pubkey, NoteIDs: `["n1","n2","n3"]`, Weight: 1,
		ServedAt: now - 8*24*3600, Kind: repository.ContributionKindEvent, Requester: "bob"})
	// Requester-side (peers served this node): carol with two ids,
	// dave with one, both recent.
	seedContribution(t, u, repository.ContributionEntry{Peer: "carol", NoteIDs: `["n4","n5"]`, Weight: 1,
		ServedAt: now - int64(time.Minute.Seconds()), Kind: repository.ContributionKindEvent})
	seedContribution(t, u, repository.ContributionEntry{Peer: "dave", NoteIDs: `["n6"]`, Weight: 1,
		ServedAt: now - 2*int64(time.Hour.Seconds()), Kind: repository.ContributionKindEvent})

	if resp := runContributionDigest(t, u); resp.Raised != 1 {
		t.Fatalf("first digest raised %d notifications, want 1", resp.Raised)
	}
	got := contributionServedNotifications(t, u)
	if len(got) != 1 {
		t.Fatalf("digest filed %d contribution.served rows, want 1", len(got))
	}
	p := got[0]
	// bob's aged-out row must not count; alice is the one served peer.
	if p.ServedPeers != 1 || p.ServedItems != 1 {
		t.Fatalf("served = %d peers %d items, want 1 and 1 (bob's day-8 row is outside the window)", p.ServedPeers, p.ServedItems)
	}
	if p.ServedByPeers != 2 || p.ServedByItems != 3 {
		t.Fatalf("served-by = %d peers %d items, want 2 and 3", p.ServedByPeers, p.ServedByItems)
	}

	// The change-gate: a re-run on the same ledger files nothing, the
	// same persistence a restart would read back.
	if resp := runContributionDigest(t, u); resp.Raised != 0 {
		t.Fatalf("unchanged digest raised %d, want 0", resp.Raised)
	}
	if got := contributionServedNotifications(t, u); len(got) != 1 {
		t.Fatalf("re-run filed %d contribution.served rows, want still 1", len(got))
	}

	// Fresh serving arrives: one new notification, not a re-count of
	// the week.
	seedContribution(t, u, repository.ContributionEntry{Peer: u.pubkey, NoteIDs: `["bb22"]`, Weight: 1,
		ServedAt: now + 60, Kind: repository.ContributionKindBlob, Requester: "erin"})
	if resp := runContributionDigest(t, u); resp.Raised != 1 {
		t.Fatalf("digest after fresh serving raised %d, want 1", resp.Raised)
	}
	got = contributionServedNotifications(t, u)
	if len(got) != 2 {
		t.Fatalf("digest history now %d rows, want 2", len(got))
	}
	// The list is newest first; the second payload is the whole
	// current window, both directions.
	latest := got[0]
	if latest.ServedPeers != 2 || latest.ServedItems != 2 {
		t.Fatalf("second payload served = %d peers %d items, want 2 and 2 (alice + erin)", latest.ServedPeers, latest.ServedItems)
	}
}

func TestNotification_ContributionDigestZeroWeekStaysSilent(t *testing.T) {
	u := newImpactUser(t)

	// A fresh account with no serving history: the digest runs and
	// files nothing — a zero week is not news.
	if resp := runContributionDigest(t, u); resp.Raised != 0 {
		t.Fatalf("empty digest raised %d, want 0", resp.Raised)
	}
	if got := contributionServedNotifications(t, u); len(got) != 0 {
		t.Fatalf("empty digest filed %d rows, want 0", len(got))
	}

	// Aged-out-only history is still a zero week.
	seedContribution(t, u, repository.ContributionEntry{Peer: u.pubkey, NoteIDs: `["old"]`, Weight: 1,
		ServedAt: time.Now().Add(-9 * 24 * time.Hour).Unix(), Kind: repository.ContributionKindEvent, Requester: "someone"})
	if resp := runContributionDigest(t, u); resp.Raised != 0 {
		t.Fatalf("aged-out-only digest raised %d, want 0", resp.Raised)
	}
}
