package wiki_test

// The full distributed wiki lifecycle, over the wire, end to end —
// the "does it actually work" pass over every wiki op surface: new
// articles, federation, discovery (feed, search, byDTag), forks, new
// revisions, merge proposals (proposal, federated inbox, response,
// adoption), endorsements, the library, backlinks, and the DAG.
//
// Three nodes on one FakeNetwork: alice authors, bob forks and
// proposes, carol is a third reader whose library and discovery
// views must reflect what the other two did.

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
)

// wikiLifecycleNet records raw events so federation assertions can
// look past the op responses to what actually went out on the wire.
type wikiLifecycleNet struct {
	*enginetest.FakeNetwork
	published []nostr.Event
}

func (n *wikiLifecycleNet) Publish(ctx context.Context, evt nostr.Event) error {
	n.published = append(n.published, evt)
	return n.FakeNetwork.Publish(ctx, evt)
}

func TestWiki_DistributedLifecycleEndToEnd(t *testing.T) {
	net := &wikiLifecycleNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	// ── 1. New article: alice publishes, and the article federates. ──
	var pub wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{
		DTag: "go-basics", Title: "Go Basics", Content: "learn [[golang]]", Tags: []string{"golang"},
	}, &pub)
	if pub.Revision.ID == "" || pub.Revision.DTag != "go-basics" {
		t.Fatalf("publish = %+v, want a persisted go-basics revision", pub.Revision)
	}
	if !pub.Published {
		t.Fatalf("publish.Published = false, want true on a healthy network")
	}
	if pub.Revision.AuthorPubkey != alice.pubkey() {
		t.Fatalf("publish author = %s, want alice", pub.Revision.AuthorPubkey)
	}

	// Bob (a different node) can get the revision by id - federation.
	var got wiki.GetResponse
	bob.handle(t, "get", wiki.GetRequest{RevisionID: pub.Revision.ID}, &got)
	if got.Revision.ID != pub.Revision.ID || got.Revision.Content != "learn [[golang]]" {
		t.Fatalf("bob's get of the federated revision = %+v, want alice's content", got.Revision)
	}

	// ── 2. Discovery: feed by tag, search by keyword, byDTag. ──
	// Carol (a third node, no direct relationship to either author)
	// discovers the article through the tag feed.
	var feed wiki.FeedResponse
	carol.handle(t, "feed", wiki.FeedRequest{Tag: "golang"}, &feed)
	var found bool
	for _, r := range feed.Revisions {
		if r.ID == pub.Revision.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("carol's tag feed for golang does not carry alice's revision - the article never federated to a third node")
	}

	// Search by keyword in the content, on the third node.
	var search wiki.SearchResponse
	carol.handle(t, "search", wiki.SearchRequest{Query: "golang", Limit: 50}, &search)
	if len(search.Revisions) == 0 {
		t.Fatal("carol's search for 'golang' found nothing - the federated article is unsearchable")
	}

	// byDTag: every article under the slug, on the third node.
	var byTag wiki.ByDTagResponse
	carol.handle(t, "byDTag", wiki.ByDTagRequest{DTag: "go-basics"}, &byTag)
	if len(byTag.Revisions) == 0 {
		t.Fatal("carol's byDTag for go-basics is empty - the federated article is unresolvable by slug")
	}

	// ── 3. Alice publishes a second revision; the old one survives. ──
	var pub2 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{
		DTag: "go-basics", Title: "Go Basics", Content: "learn golang properly", Tags: []string{"golang"},
	}, &pub2)
	if pub2.Revision.ID == pub.Revision.ID {
		t.Fatalf("second publish reused revision id %s - revisions must be immutable rows", pub2.Revision.ID)
	}
	var old wiki.GetResponse
	alice.handle(t, "get", wiki.GetRequest{RevisionID: pub.Revision.ID}, &old)
	if old.Revision.ID != pub.Revision.ID {
		t.Fatalf("get of the first revision after a second publish = %+v, want the original still readable", old)
	}

	// Bob sees both revisions of the article, oldest first.
	var revs wiki.ListRevisionsResponse
	bob.handle(t, "listRevisions", wiki.ListRevisionsRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &revs)
	if len(revs.Revisions) != 2 || revs.Revisions[0].ID != pub.Revision.ID || revs.Revisions[1].ID != pub2.Revision.ID {
		t.Fatalf("bob's listRevisions = %d revisions, want 2 oldest-first", len(revs.Revisions))
	}

	// ── 4. Fork: bob forks alice's article into his own. ──
	var fork wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: pub2.Revision.ID, DTag: "bobs-go", Title: "Bob's Go", Content: "bob says", Tags: []string{"golang"},
	}, &fork)
	if fork.Revision.ID == "" || fork.Revision.ForkOf != pub2.Revision.ID {
		t.Fatalf("fork = %+v, want a new revision with ForkOf = alice's %s", fork.Revision, pub2.Revision.ID)
	}
	if fork.Revision.AuthorPubkey != bob.pubkey() {
		t.Fatalf("fork author = %s, want bob", fork.Revision.AuthorPubkey)
	}

	// Alice sees the fork as a backlink on her article.
	var links wiki.BacklinksResponse
	alice.handle(t, "backlinks", wiki.BacklinksRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &links)
	var forkSeen bool
	for _, l := range links.Backlinks {
		if l.Kind == "fork" && l.AuthorPubkey == bob.pubkey() {
			forkSeen = true
		}
	}
	if !forkSeen {
		t.Fatalf("alice's backlinks = %+v, want bob's fork among them", links.Backlinks)
	}

	// ── 5. Merge: bob evolves his fork and proposes it into alice's article. ──
	// A new revision of the fork, so the proposal carries a lineage the
	// validation can walk (proposed descended from base).
	var forkRev2 wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{
		DTag: "bobs-go", Title: "Bob's Go", Content: "bob says, improved", Tags: []string{"golang"},
	}, &forkRev2)

	var proposal wiki.ProposeMergeResponse
	bob.handle(t, "proposeMerge", wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(),
		TargetDTag:        "go-basics",
		BaseRevisionID:     pub2.Revision.ID,
		ProposedRevisionID: forkRev2.Revision.ID,
		Message:            "my improvements",
	}, &proposal)
	if proposal.MergeRequest.ID == "" {
		t.Fatalf("proposeMerge = %+v, want a persisted merge request", proposal)
	}
	if !proposal.Published {
		t.Fatal("proposal.Published = false, want true on a healthy network")
	}

	// Alice's inbox sees the incoming proposal with the diffable halves.
	var inbox wiki.MergeInboxResponse
	alice.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &inbox)
	if len(inbox.Incoming) != 1 {
		t.Fatalf("alice's merge inbox has %d incoming, want 1", len(inbox.Incoming))
	}
	in := inbox.Incoming[0]
	if in.MergeRequest.ID != proposal.MergeRequest.ID || in.Verdict != "pending" {
		t.Fatalf("inbox entry = %+v, want the proposal pending", in)
	}
	if in.Base == nil || in.Base.ID != pub2.Revision.ID || in.Proposed == nil || in.Proposed.ID != forkRev2.Revision.ID {
		t.Fatalf("inbox entry base/proposed = %+v / %+v, want alice's base and bob's proposed", in.Base, in.Proposed)
	}

	// Bob's own inbox lists it as outgoing.
	var bobInbox wiki.MergeInboxResponse
	bob.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &bobInbox)
	if len(bobInbox.Outgoing) != 1 {
		t.Fatalf("bob's merge inbox has %d outgoing, want 1", len(bobInbox.Outgoing))
	}

	// listMergeRequests on alice's article, the article-screen read.
	var mrList wiki.ListMergeRequestsResponse
	alice.handle(t, "listMergeRequests", wiki.ListMergeRequestsRequest{TargetAuthorPubkey: alice.pubkey(), TargetDTag: "go-basics"}, &mrList)
	if len(mrList.MergeRequests) != 1 {
		t.Fatalf("listMergeRequests = %d, want 1", len(mrList.MergeRequests))
	}

	// Alice accepts AND adopts: the proposed content becomes her own
	// next revision of the article in the same operation.
	var verdict wiki.RespondMergeResponse
	alice.handle(t, "respondMerge", wiki.RespondMergeRequest{
		MergeRequestID: proposal.MergeRequest.ID, Verdict: "accept", Adopt: true,
	}, &verdict)
	if verdict.AcceptedRevision == nil {
		t.Fatalf("respondMerge(accept, adopt) = %+v, want the adopted revision", verdict)
	}
	if verdict.AcceptedRevision.Content != forkRev2.Revision.Content {
		t.Fatalf("adopted content = %q, want bob's proposed %q", verdict.AcceptedRevision.Content, forkRev2.Revision.Content)
	}

	// After adoption, alice's article has a THIRD revision whose
	// content is bob's proposed content, authored by alice.
	var revsAfter wiki.ListRevisionsResponse
	alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &revsAfter)
	if len(revsAfter.Revisions) != 3 {
		t.Fatalf("alice's article has %d revisions after adoption, want 3", len(revsAfter.Revisions))
	}
	adopted := revsAfter.Revisions[2]
	if adopted.Content != forkRev2.Revision.Content {
		t.Fatalf("adopted revision content = %q, want bob's proposed %q", adopted.Content, forkRev2.Revision.Content)
	}
	if adopted.AuthorPubkey != alice.pubkey() {
		t.Fatalf("adopted revision author = %s, want alice (adoption publishes as her own)", adopted.AuthorPubkey)
	}

	// The inbox reflects the verdict now.
	var inboxAfter wiki.MergeInboxResponse
	alice.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &inboxAfter)
	if len(inboxAfter.Incoming) != 1 || inboxAfter.Incoming[0].Verdict != "accept" {
		t.Fatalf("alice's inbox after respond = %+v, want the proposal marked accepted", inboxAfter.Incoming)
	}

	// ── 6. Endorse: bob endorses the adopted revision. ──
	var endorse wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: adopted.ID, Verdict: "endorse", Reason: "good"}, &endorse)
	if endorse.Endorsement.RevisionID != adopted.ID {
		t.Fatalf("endorse = %+v, want the endorsement on the adopted revision", endorse.Endorsement)
	}

	// Trending on carol's node must surface the article - the
	// endorsed, tagged article she holds.
	var trending wiki.TrendingResponse
	carol.handle(t, "trending", wiki.TrendingRequest{Limit: 10}, &trending)
	var trendSeen bool
	for _, s := range trending.Articles {
		if s.DTag == "go-basics" {
			trendSeen = true
		}
	}
	if !trendSeen {
		t.Fatalf("carol's trending lacks the go-basics article: %+v", trending.Articles)
	}

	// ── 7. Library: carol saves and lists; authored lists alice's own. ──
	carol.handle(t, "save", wiki.SaveRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, nil)
	var lib wiki.LibraryResponse
	carol.handle(t, "library", wiki.LibraryRequest{}, &lib)
	if len(lib.Saved) != 1 || lib.Saved[0].DTag != "go-basics" {
		t.Fatalf("carol's library saved = %+v, want the go-basics entry", lib.Saved)
	}
	var aliceLib wiki.LibraryResponse
	alice.handle(t, "library", wiki.LibraryRequest{}, &aliceLib)
	var authoredSeen bool
	for _, e := range aliceLib.Authored {
		if e.DTag == "go-basics" {
			authoredSeen = true
		}
	}
	if !authoredSeen {
		t.Fatalf("alice's authored library lacks her own article: %+v", aliceLib.Authored)
	}

	// Unsave round-trips.
	carol.handle(t, "unsave", wiki.SaveRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, nil)
	var lib2 wiki.LibraryResponse
	carol.handle(t, "library", wiki.LibraryRequest{}, &lib2)
	if len(lib2.Saved) != 0 {
		t.Fatalf("carol's library after unsave = %+v, want empty", lib2.Saved)
	}

	// ── 8. The DAG ties the fork and revision chains together. ──
	var dag wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	if len(dag.Nodes) == 0 || len(dag.Edges) == 0 {
		t.Fatalf("dag = %d nodes / %d edges, want the article graph materialized", len(dag.Nodes), len(dag.Edges))
	}

	// ── 9. acceptVersion bumps trust (the rating bridge leg). ──
	var accept wiki.AcceptVersionResponse
	carol.handle(t, "acceptVersion", wiki.AcceptVersionRequest{RevisionID: adopted.ID, Score: 5}, &accept)
	if !accept.Accepted {
		t.Fatalf("acceptVersion = %+v, want accepted", accept)
	}

	// The wire carried real events: the publishes (x2 alice, fork,
	// fork evolution, adoption), the proposal, the endorsement, the
	// verdict. The kinds are the project's own (8818 revision, 8819
	// merge request, 8820 endorsement, 8824 merge response), not
	// NIP-23's.
	kinds := map[int]int{}
	for _, evt := range net.published {
		kinds[evt.Kind]++
	}
	if kinds[wiki.KindRevision] < 5 {
		t.Fatalf("only %d kind:8818 revision events on the wire, want >= 5 (2 alice revisions, fork, fork evolution, adoption)", kinds[wiki.KindRevision])
	}
	if kinds[wiki.KindMergeRequest] < 1 {
		t.Fatalf("no kind:8819 merge request event on the wire")
	}
	if kinds[wiki.KindEndorsement] < 1 {
		t.Fatalf("no kind:8820 endorsement event on the wire")
	}
	if kinds[wiki.KindMergeResponse] < 1 {
		t.Fatalf("no kind:8824 merge response event on the wire")
	}
}
