package wiki_test

import (
	"context"
	"fmt"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestWiki_DisplayReadsPaginateWithoutLosingContinuation(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()
	const author = "article-author"
	const dTag = "paged-article"

	for i := 0; i < 7; i++ {
		rev := pagedTestRevision(fmt.Sprintf("r%d", i), author, dTag, int64(100+i))
		if err := alice.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("SaveRevision(%d): %v", i, err)
		}
	}

	var collected []string
	for offset, pageNumber := 0, 0; ; pageNumber++ {
		var page wiki.ListRevisionsResponse
		alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{
			AuthorPubkey: author, DTag: dTag, Limit: 3, Offset: int32(offset),
		}, &page)
		if len(page.Revisions) > 3 {
			t.Fatalf("page %d returned %d revisions, want at most 3", pageNumber, len(page.Revisions))
		}
		for _, rev := range page.Revisions {
			collected = append(collected, rev.ID)
		}
		offset += len(page.Revisions)
		if !page.HasMore {
			break
		}
	}
	if len(collected) != 7 {
		t.Fatalf("revision pages returned %d unique-position rows, want 7: %v", len(collected), collected)
	}
	wantOrder := []string{"r4", "r5", "r6", "r1", "r2", "r3", "r0"}
	for i, id := range collected {
		if id != wantOrder[i] {
			t.Fatalf("collected revision %d = %q, want %q (pages newest-first, rows oldest-first)", i, id, wantOrder[i])
		}
	}

	for i := 0; i < 5; i++ {
		mr := pagedTestMergeRequest(fmt.Sprintf("mr%d", i), author, dTag, "r0", "r1", "proposer", int64(200+i))
		if err := alice.store.Wiki().SaveMergeRequest(ctx, mr); err != nil {
			t.Fatalf("SaveMergeRequest(%d): %v", i, err)
		}
	}
	var mergePage wiki.ListMergeRequestsResponse
	alice.handle(t, "listMergeRequests", wiki.ListMergeRequestsRequest{
		TargetAuthorPubkey: author, TargetDTag: dTag, Limit: 2, Offset: 2,
	}, &mergePage)
	if len(mergePage.MergeRequests) != 2 || !mergePage.HasMore ||
		mergePage.MergeRequests[0].ID != "mr2" || mergePage.MergeRequests[1].ID != "mr1" {
		t.Fatalf("merge page = %+v, hasMore=%v, want [mr2 mr1] with continuation", mergePage.MergeRequests, mergePage.HasMore)
	}

	for i := 0; i < 3; i++ {
		fork := pagedTestRevision(fmt.Sprintf("fork%d", i), fmt.Sprintf("forker%d", i), fmt.Sprintf("fork-article%d", i), int64(300+i))
		fork.ForkOf = "r0"
		if err := alice.store.Wiki().SaveRevision(ctx, fork); err != nil {
			t.Fatalf("SaveRevision(fork%d): %v", i, err)
		}
		if err := alice.store.Wiki().SaveResolution(ctx, repository.WikiResolution{
			ResolverPubkey: fmt.Sprintf("resolver%d", i), AuthorPubkey: author, DTag: dTag,
			RevisionID: "r0", ResolvedAt: int64(400 + i),
		}); err != nil {
			t.Fatalf("SaveResolution(%d): %v", i, err)
		}
	}
	var dagPage wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: author, DTag: dTag, Limit: 2}, &dagPage)
	if len(dagPage.Nodes) != 4 || len(dagPage.Resolutions) != 2 {
		t.Fatalf("bounded DAG = %d nodes, %d resolutions, want 2 own + 2 forks and 2 resolutions", len(dagPage.Nodes), len(dagPage.Resolutions))
	}
	if !dagPage.HasMoreRevisions || !dagPage.HasMoreForks || !dagPage.HasMoreResolutions {
		t.Fatalf("DAG continuation flags = revisions %v, forks %v, resolutions %v, want all true", dagPage.HasMoreRevisions, dagPage.HasMoreForks, dagPage.HasMoreResolutions)
	}

	var olderDag wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{
		AuthorPubkey: author, DTag: dTag, Limit: 2, RevisionOffset: 2,
	}, &olderDag)
	foundBoundaryEdge := false
	for _, edge := range olderDag.Edges {
		if edge.From == "r4" && edge.To == "r5" && edge.Kind == "revision" {
			foundBoundaryEdge = true
		}
	}
	if !foundBoundaryEdge {
		t.Fatalf("older DAG edges = %+v, want r4 -> r5 to connect the two revision pages", olderDag.Edges)
	}
}

func TestWiki_MergeInboxPaginatesDirectionsIndependently(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()
	for _, rev := range []repository.WikiRevision{
		pagedTestRevision("base", "base-author", "base-article", 1),
		pagedTestRevision("proposed", alice.pubkey(), "article", 2),
	} {
		if err := alice.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("SaveRevision(%s): %v", rev.ID, err)
		}
	}
	for i := 0; i < 4; i++ {
		mr := pagedTestMergeRequest(fmt.Sprintf("inbox%d", i), alice.pubkey(), "article", "base", "proposed", alice.pubkey(), int64(100+i))
		if err := alice.store.Wiki().SaveMergeRequest(ctx, mr); err != nil {
			t.Fatalf("SaveMergeRequest(%d): %v", i, err)
		}
	}

	var page wiki.MergeInboxResponse
	alice.handle(t, "mergeInbox", wiki.MergeInboxRequest{
		Limit: 2, IncomingOffset: 2, OutgoingOffset: 0,
	}, &page)
	if len(page.Incoming) != 2 || page.IncomingHasMore {
		t.Fatalf("incoming tail = %d rows, hasMore=%v, want 2 rows and no continuation", len(page.Incoming), page.IncomingHasMore)
	}
	if page.Incoming[0].MergeRequest.ID != "inbox1" || page.Incoming[1].MergeRequest.ID != "inbox0" {
		t.Fatalf("incoming tail = %+v, want [inbox1 inbox0]", page.Incoming)
	}
	if len(page.Outgoing) != 2 || !page.OutgoingHasMore {
		t.Fatalf("outgoing head = %d rows, hasMore=%v, want 2 rows and continuation", len(page.Outgoing), page.OutgoingHasMore)
	}
}

func TestWiki_ResolveCurrentReadsPastOnePageWithoutChangingAnswer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()
	author := alice.pubkey()
	const dTag = "long-history"
	const revisionCount = 205

	for i := 0; i < revisionCount; i++ {
		rev := pagedTestRevision(fmt.Sprintf("revision-%03d", i), author, dTag, int64(1000+i))
		if err := alice.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("SaveRevision(%d): %v", i, err)
		}
	}
	// Two hundred unknown labelers occupy the first endorsement page but add
	// no evidence. The viewer's own endorsement of the oldest revision is on
	// the second page; dropping that page would incorrectly choose the newest.
	for i := 0; i < 200; i++ {
		if err := alice.store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
			RevisionID:    fmt.Sprintf("revision-%03d", revisionCount-1),
			LabelerPubkey: fmt.Sprintf("unknown-%03d", i), Verdict: "endorse",
			CreatedAt: int64(i + 1),
		}); err != nil {
			t.Fatalf("SaveEndorsement(unknown %d): %v", i, err)
		}
	}
	if err := alice.store.Wiki().SaveEndorsement(ctx, repository.WikiEndorsement{
		RevisionID: "revision-000", LabelerPubkey: author, Verdict: "endorse", CreatedAt: 1000,
	}); err != nil {
		t.Fatalf("SaveEndorsement(self): %v", err)
	}

	var resolved wiki.ResolveCurrentResponse
	alice.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author, DTag: dTag}, &resolved)
	if resolved.Revision.ID != "revision-000" || resolved.Basis != "trusted-endorsement" {
		t.Fatalf("resolveCurrent = revision %q, basis %q; want revision-000 by trusted endorsement", resolved.Revision.ID, resolved.Basis)
	}
}

func pagedTestRevision(id, author, dTag string, createdAt int64) repository.WikiRevision {
	return repository.WikiRevision{
		ID: id, AuthorPubkey: author, DTag: dTag, Title: id, Content: id, CreatedAt: createdAt,
	}
}

func pagedTestMergeRequest(id, targetAuthor, targetDTag, base, proposed, proposer string, createdAt int64) repository.WikiMergeRequest {
	return repository.WikiMergeRequest{
		ID: id, TargetAuthorPubkey: targetAuthor, TargetDTag: targetDTag,
		BaseRevisionID: base, ProposedRevisionID: proposed,
		ProposerPubkey: proposer, CreatedAt: createdAt,
	}
}
