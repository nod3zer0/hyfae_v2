package moderation_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func connectedError(t *testing.T, u *user, op string, req any) string {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	_, err = u.engine.Handle(context.Background(), "moderation", op, raw)
	if err == nil {
		t.Fatalf("%s unexpectedly succeeded", op)
	}
	return err.Error()
}

func feedContains(feed post.FeedResponse, id string) *post.PostWithEngagement {
	for i := range feed.Posts {
		if feed.Posts[i].Note.ID == id {
			return &feed.Posts[i]
		}
	}
	return nil
}

func TestConnectedModeration_ReportListNetworkAndLocalPolicies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true) // curator/viewer
	bob := newUser(t, net, true, true)   // reporter
	carol := newUser(t, net, true, true) // subject
	for _, person := range []string{bob.pubkey(), carol.pubkey()} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: person, Score: 0.9}, nil)
	}
	if err := alice.store.Follows().ReplaceAll(context.Background(), alice.pubkey(), []string{bob.pubkey()}, 10); err != nil {
		t.Fatal(err)
	}
	if err := alice.store.Follows().ReplaceAll(context.Background(), bob.pubkey(), []string{carol.pubkey()}, 10); err != nil {
		t.Fatal(err)
	}

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "held as report evidence", Tags: []string{"politics"}}, &created)
	bob.handle(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{carol.pubkey()}}, nil)
	bob.handle(t, "moderation", "attestRealPerson", moderation.AttestRealPersonRequest{Pubkey: carol.pubkey(), Reason: "met in person"}, nil)
	const reason = "repeated coordinated posts"
	var report moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{Pubkey: carol.pubkey(), Namespace: "ugc", Value: "coordinated-manipulation", Reason: reason}, &report)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "coordinated-manipulation", Reason: reason}, nil)
	carol.handle(t, "moderation", "votePerson", moderation.VotePersonRequest{LabelEventID: report.Label.EventID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "coordinated-manipulation", Agree: false}, nil)
	carol.handle(t, "moderation", "reportResponse", moderation.ReportResponseRequest{ReportEventID: report.Label.EventID, Reason: "my response"}, nil)
	if got := connectedError(t, bob, "reportResponse", moderation.ReportResponseRequest{ReportEventID: report.Label.EventID, Reason: "not the subject"}); !strings.Contains(got, "only the reported account") {
		t.Fatalf("non-subject response error = %q", got)
	}

	var detail moderation.ReportDetailResponse
	alice.handle(t, "moderation", "reportDetail", moderation.ReportDetailRequest{ReportEventID: report.Label.EventID}, &detail)
	if len(detail.Evidence) != 1 || detail.Evidence[0].PostID != created.Note.ID {
		t.Fatalf("report evidence = %+v", detail.Evidence)
	}
	if len(detail.Responses) != 1 || detail.Responses[0].Reason != "my response" {
		t.Fatalf("subject responses = %+v", detail.Responses)
	}
	if len(detail.DisagreeVoters) != 1 || detail.DisagreeVoters[0] != carol.pubkey() {
		t.Fatalf("disagree voters = %v", detail.DisagreeVoters)
	}

	var saved moderation.CuratedListSaveResponse
	alice.handle(t, "moderation", "curatedList.save", moderation.CuratedListSaveRequest{Name: "Coordinated manipulation", Scope: "Deceptive campaigns", Policy: "Require concrete examples"}, &saved)
	listID := saved.List.ListID
	var proposal moderation.CuratedListProposeResponse
	bob.handle(t, "moderation", "curatedList.propose", moderation.CuratedListProposeRequest{Author: alice.pubkey(), ListID: listID, ReportEventID: report.Label.EventID, Action: "add", Reason: "matches scope"}, &proposal)
	if got := connectedError(t, bob, "curatedList.decide", moderation.CuratedListDecideRequest{ProposalEventID: proposal.Proposal.EventID, Accept: true}); !strings.Contains(got, "only the list curator") {
		t.Fatalf("non-curator decision error = %q", got)
	}
	var decided moderation.CuratedListDecideResponse
	alice.handle(t, "moderation", "curatedList.decide", moderation.CuratedListDecideRequest{ProposalEventID: proposal.Proposal.EventID, Accept: true, Note: "evidence reviewed"}, &decided)
	if len(decided.List.Entries) != 1 || decided.List.Entries[0].ReportEventID != report.Label.EventID {
		t.Fatalf("accepted entries = %+v", decided.List.Entries)
	}
	connectedError(t, alice, "curatedList.decide", moderation.CuratedListDecideRequest{ProposalEventID: proposal.Proposal.EventID, Accept: false})

	var contextView moderation.NetworkContextResponse
	alice.handle(t, "moderation", "networkContext", moderation.NetworkContextRequest{Pubkey: carol.pubkey()}, &contextView)
	if contextView.FirstSeen == 0 {
		t.Fatal("the subject's published post did not establish a first observation")
	}
	if len(contextView.Followers) != 1 || len(contextView.Vouchers) != 1 || contextView.TrustedAttestationCount != 1 || contextView.ObservedAttestationCount != 1 {
		t.Fatalf("positive network context = %+v", contextView)
	}
	if len(contextView.Reports) != 1 || !contextView.Reports[0].Trusted || len(contextView.Reports[0].DisagreeVoters) != 1 {
		t.Fatalf("report network context = %+v", contextView.Reports)
	}
	if len(contextView.ListCitations) != 1 || contextView.ListCitations[0].ListName != "Coordinated manipulation" {
		t.Fatalf("list network context = %+v", contextView.ListCitations)
	}

	var forked moderation.CuratedListSaveResponse
	bob.handle(t, "moderation", "curatedList.save", moderation.CuratedListSaveRequest{Name: "Forked manipulation review", Scope: "Independent review", ForkedAuthor: alice.pubkey(), ForkedListID: listID}, &forked)
	if forked.List.ForkedFrom == "" || len(forked.List.Entries) != 1 {
		t.Fatalf("fork = %+v", forked.List)
	}

	alice.handle(t, "moderation", "curatedList.subscribe", moderation.CuratedListSubscribeRequest{Author: alice.pubkey(), ListID: listID, Policy: moderation.ListPolicyHide}, nil)
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{carol.pubkey()}}, &feed)
	if feedContains(feed, created.Note.ID) != nil {
		t.Fatal("hide subscription left the listed author visible")
	}
	alice.handle(t, "moderation", "curatedList.exception", moderation.CuratedListExceptionRequest{Pubkey: carol.pubkey(), Except: true}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{carol.pubkey()}}, &feed)
	if feedContains(feed, created.Note.ID) == nil {
		t.Fatal("target exception did not override the hide subscription")
	}
	alice.handle(t, "moderation", "curatedList.exception", moderation.CuratedListExceptionRequest{Pubkey: carol.pubkey(), Except: false}, nil)
	alice.handle(t, "moderation", "curatedList.subscribe", moderation.CuratedListSubscribeRequest{Author: alice.pubkey(), ListID: listID, Policy: moderation.ListPolicyCollapse}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{carol.pubkey()}}, &feed)
	if row := feedContains(feed, created.Note.ID); row == nil || !row.Collapsed {
		t.Fatalf("collapse subscription did not mark the card: %+v", feed.Posts)
	}

	alice.handle(t, "moderation", "curatedList.subscribe", moderation.CuratedListSubscribeRequest{Author: alice.pubkey(), ListID: listID, Policy: moderation.ListPolicyAnnotate}, nil)
	var removal moderation.CuratedListProposeResponse
	bob.handle(t, "moderation", "curatedList.propose", moderation.CuratedListProposeRequest{Author: alice.pubkey(), ListID: listID, ReportEventID: report.Label.EventID, Action: "remove", Reason: "retire entry"}, &removal)
	alice.handle(t, "moderation", "curatedList.decide", moderation.CuratedListDecideRequest{ProposalEventID: removal.Proposal.EventID, Accept: true, Note: "removed"}, nil)
	var listDetail moderation.CuratedListDetailResponse
	alice.handle(t, "moderation", "curatedList.get", moderation.CuratedListGetRequest{Author: alice.pubkey(), ListID: listID}, &listDetail)
	if len(listDetail.List.Entries) != 0 || len(listDetail.Revisions) != 3 {
		t.Fatalf("list detail after removal = %+v", listDetail)
	}

	var second moderation.FlagPersonResponse
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{Pubkey: carol.pubkey(), Namespace: "ugc", Value: "coordination-alt", Reason: "independent report"}, &second)
	var rejected moderation.CuratedListProposeResponse
	bob.handle(t, "moderation", "curatedList.propose", moderation.CuratedListProposeRequest{Author: alice.pubkey(), ListID: listID, ReportEventID: second.Label.EventID, Action: "add"}, &rejected)
	alice.handle(t, "moderation", "curatedList.decide", moderation.CuratedListDecideRequest{ProposalEventID: rejected.Proposal.EventID, Accept: false, Note: "insufficient evidence"}, nil)
	alice.handle(t, "moderation", "reportDetail", moderation.ReportDetailRequest{ReportEventID: second.Label.EventID}, &detail)
	if detail.Label.EventID != second.Label.EventID || len(detail.Citations) != 0 {
		t.Fatalf("rejection affected the independent report: %+v", detail)
	}
}

func TestConnectedModeration_CustomLabelRecommendationOverrideAndConflict(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	dave := newUser(t, net, true, true)
	for _, person := range []string{bob.pubkey(), dave.pubkey()} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: person, Score: 0.9}, nil)
	}
	var politics, fungi post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "political post", Tags: []string{"politics"}}, &politics)
	dave.handle(t, "post", "create", post.CreateRequest{Content: "fungal post", Tags: []string{"fungi"}}, &fungi)
	bob.handle(t, "moderation", "labelDefinition.save", moderation.LabelDefinitionSaveRequest{
		Value: "vatnik", DisplayName: "Coordinated manipulation", Description: "Behavioral coordination, not nationality",
		Targets: []string{moderation.LabelTargetPerson}, EvidenceGuidance: "Show coordination or deception",
		Effect: moderation.EffectHideAuthorTag, TagScopes: []string{"politics"},
	}, nil)
	bob.handle(t, "moderation", "flagPerson", moderation.FlagPersonRequest{Pubkey: dave.pubkey(), Namespace: "ugc", Value: "vatnik", Reason: "documented coordination"}, nil)

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "politics"}, &feed)
	if feedContains(feed, politics.Note.ID) != nil {
		t.Fatal("tag-scoped author effect left the politics post in that tag")
	}
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "fungi"}, &feed)
	if feedContains(feed, fungi.Note.ID) == nil {
		t.Fatal("tag-scoped author effect leaked into an unrelated tag")
	}
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{dave.pubkey()}}, &feed)
	if feedContains(feed, politics.Note.ID) == nil {
		t.Fatal("tag-scoped author effect hid the post from the untagged author feed")
	}

	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{Prefs: map[string]string{"vatnik": "collapse"}}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{dave.pubkey()}}, &feed)
	if row := feedContains(feed, politics.Note.ID); row == nil || !row.Collapsed {
		t.Fatalf("viewer collapse override did not win: %+v", feed.Posts)
	}
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{Prefs: map[string]string{"vatnik": "none"}}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "politics"}, &feed)
	if feedContains(feed, politics.Note.ID) == nil {
		t.Fatal("viewer badge override did not restore the tag post")
	}

	// A second trusted but incompatible recommendation makes the value
	// ambiguous; absent a local override it must return to badge, never pick a
	// winner by arrival order.
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{Prefs: map[string]string{}}, nil)
	dave.handle(t, "moderation", "labelDefinition.save", moderation.LabelDefinitionSaveRequest{
		Value: "vatnik", DisplayName: "Different reading", Description: "Conflicting curator definition",
		Targets: []string{moderation.LabelTargetPerson}, Effect: moderation.EffectBlur,
	}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Authors: []string{dave.pubkey()}}, &feed)
	if row := feedContains(feed, politics.Note.ID); row == nil || row.Collapsed || row.Blurred {
		t.Fatalf("conflicting trusted definitions did not fall back to badge: %+v", feed.Posts)
	}

	// Post-target custom effects use the same resolved presentation bit.
	bob.handle(t, "moderation", "labelDefinition.save", moderation.LabelDefinitionSaveRequest{
		Value: "review-fold", DisplayName: "Review fold", Description: "Fold for later review",
		Targets: []string{moderation.LabelTargetPost}, Effect: moderation.EffectCollapse,
	}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: fungi.Note.ID, Namespace: "ugc", Value: "review-fold", Reason: "review"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: fungi.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "review-fold", Agree: true}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "fungi"}, &feed)
	if row := feedContains(feed, fungi.Note.ID); row == nil || !row.Collapsed {
		t.Fatalf("custom post collapse did not act: %+v", feed.Posts)
	}
}

func TestConnectedModeration_MediaAndObjectEffectsStayReversible(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "an attachment and https://example.invalid/object",
		Tags:    []string{"golang"},
		Media:   []network.MediaAttachment{{URL: "https://example.invalid/a.png", SHA256: strings.Repeat("ab", 32)}},
	}, &created)
	for _, definition := range []moderation.LabelDefinitionSaveRequest{
		{Value: "media-fold", DisplayName: "Media fold", Description: "Fold media for review", Targets: []string{moderation.LabelTargetMedia}, Effect: moderation.EffectCollapse},
		{Value: "object-fold", DisplayName: "Object fold", Description: "Fold links for review", Targets: []string{moderation.LabelTargetObject}, Effect: moderation.EffectCollapse},
	} {
		bob.handle(t, "moderation", "labelDefinition.save", definition, nil)
	}
	for _, u := range []*user{alice, bob} {
		u.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{SHA256: strings.Repeat("ab", 32), Namespace: "ugc", Value: "media-fold", Reason: "review"}, nil)
		u.handle(t, "moderation", "flagObject", moderation.FlagObjectRequest{URL: "https://example.invalid/object", Namespace: "ugc", Value: "object-fold", Reason: "review"}, nil)
	}
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if row := feedContains(feed, created.Note.ID); row == nil || !row.Collapsed {
		t.Fatalf("custom media/object collapse did not act: %+v", feed.Posts)
	}
	if _, err := alice.store.Notes().Get(context.Background(), created.Note.ID); err != nil {
		t.Fatalf("label effect removed the held note: %v", err)
	}
	tombstones := alice.store.Notes().(repository.VerdictTombstoneRepository)
	if _, blocked := tombstones.VerdictTombstonesFor(context.Background(), created.Note.ID); blocked {
		t.Fatal("label effect created a destructive block tombstone")
	}
	alice.handle(t, "moderation", "effectPrefs.set", moderation.EffectPrefsRequest{Prefs: map[string]string{"media-fold": "none", "object-fold": "none"}}, nil)
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if row := feedContains(feed, created.Note.ID); row == nil || row.Collapsed {
		t.Fatalf("viewer badge overrides did not restore media/object presentation: %+v", feed.Posts)
	}
}

func TestConnectedModeration_StaleListRevisionKeepsCurrentProjection(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	repo := alice.store.ModerationArtifacts()
	artifact := repository.ModerationArtifact{
		EventID: "revision-1", Kind: moderation.KindModerationList,
		Author: alice.pubkey(), Coordinate: "list", CreatedAt: 20,
		Body: `{"name":"List","entries":[]}`,
	}
	if err := repo.SaveListRevision(context.Background(), artifact, nil); err != nil {
		t.Fatal(err)
	}
	stale := repository.ModerationArtifact{
		EventID: "revision-0", Kind: moderation.KindModerationList,
		Author: alice.pubkey(), Coordinate: "list", CreatedAt: 10,
		Body: `{"name":"Stale","entries":[]}`,
	}
	if err := repo.SaveListRevision(context.Background(), stale, nil); err != nil {
		t.Fatal(err)
	}
	current, err := repo.CurrentList(context.Background(), alice.pubkey(), "list")
	if err != nil || current.EventID != "revision-1" {
		t.Fatalf("stale revision moved current list: %+v, %v", current, err)
	}
}
