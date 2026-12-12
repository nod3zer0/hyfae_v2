package moderation_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

const secondMediaHash = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"

type countingNoteRepository struct {
	repository.NoteRepository
	mediaBatchCalls        int
	lastHashCount          int
	labelBatchCalls        int
	lastLabelPostIDSize    int
	personBatchCalls       int
	singlePersonLabelCalls int
	lastPersonSubjectCount int
	singlePostLabelCalls   int
	singleFlagVoteCalls    int
	flagVoteBatchCalls     int
	labelSuppressionCalls  int
}

func (r *countingNoteRepository) ListMediaLabelsForHashes(ctx context.Context, hashes []string) ([]repository.MediaLabel, error) {
	r.mediaBatchCalls++
	r.lastHashCount = len(hashes)
	return r.NoteRepository.ListMediaLabelsForHashes(ctx, hashes)
}

func (r *countingNoteRepository) ListLabelsForPosts(ctx context.Context, postIDs []string) ([]repository.PostLabel, error) {
	r.labelBatchCalls++
	r.lastLabelPostIDSize = len(postIDs)
	return r.NoteRepository.ListLabelsForPosts(ctx, postIDs)
}

func (r *countingNoteRepository) ListPersonLabels(ctx context.Context, subjectPubkey string) ([]repository.PersonLabel, error) {
	r.singlePersonLabelCalls++
	return r.NoteRepository.ListPersonLabels(ctx, subjectPubkey)
}

func (r *countingNoteRepository) ListPersonLabelsFor(ctx context.Context, subjectPubkeys []string) ([]repository.PersonLabel, error) {
	r.personBatchCalls++
	r.lastPersonSubjectCount = len(subjectPubkeys)
	return r.NoteRepository.ListPersonLabelsFor(ctx, subjectPubkeys)
}

func (r *countingNoteRepository) ListLabels(ctx context.Context, postID string) ([]repository.PostLabel, error) {
	r.singlePostLabelCalls++
	return r.NoteRepository.ListLabels(ctx, postID)
}

func (r *countingNoteRepository) ListFlagVotesForPost(ctx context.Context, postID string) ([]repository.FlagVote, error) {
	r.singleFlagVoteCalls++
	return r.NoteRepository.ListFlagVotesForPost(ctx, postID)
}

func (r *countingNoteRepository) ListFlagVotesForPosts(ctx context.Context, postIDs []string) ([]repository.FlagVote, error) {
	r.flagVoteBatchCalls++
	return r.NoteRepository.ListFlagVotesForPosts(ctx, postIDs)
}

func (r *countingNoteRepository) ListLabelSuppressionsForPost(ctx context.Context, postID string) ([]repository.LabelSuppression, error) {
	r.labelSuppressionCalls++
	return r.NoteRepository.ListLabelSuppressionsForPost(ctx, postID)
}

type countingStore struct {
	repository.Store
	notes *countingNoteRepository
}

func (s *countingStore) Notes() repository.NoteRepository { return s.notes }

func newCountedMediaUser(t *testing.T, net testNet) (*user, *countingNoteRepository) {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	base, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Close() })
	notes := &countingNoteRepository{NoteRepository: base.Notes()}
	store := &countingStore{Store: base, notes: notes}
	e, err := engine.New(newModules(true, true),
		engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, store: base, engine: e}, notes
}

func TestModeration_MediaSpamExcludesTagFeedsOnlyAndBatches(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, counted := newCountedMediaUser(t, net)
	bob := newUser(t, net, true, false)

	var flagged, ordinary post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "flagged attachment", Tags: []string{"golang", "rust"},
		Media: []network.MediaAttachment{{URL: "https://example.invalid/a.png", SHA256: testMediaHash}},
	}, &flagged)
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "ordinary attachment", Tags: []string{"golang"},
		Media: []network.MediaAttachment{{URL: "https://example.invalid/b.png", SHA256: secondMediaHash}},
	}, &ordinary)
	// One post with a duplicate target does not fatten the batch either.
	if err := alice.store.Notes().SaveMediaLabel(context.Background(), repository.MediaLabel{
		SHA256: testMediaHash, LabelerPubkey: "unrelated", Namespace: "annotation", Value: "badge", CreatedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}
	alice.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: testMediaHash, Namespace: "ugc", Value: "spam",
	}, nil)

	counted.mediaBatchCalls = 0
	var tagFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &tagFeed)
	if feedHas(tagFeed, flagged.Note.ID) || !feedHas(tagFeed, ordinary.Note.ID) {
		t.Fatalf("tag feed after media spam = %+v, want only the ordinary post", tagFeed.Posts)
	}
	if counted.mediaBatchCalls != 1 || counted.lastHashCount != 2 {
		t.Fatalf("media hash reads = %d with %d hashes, want one read over two hashes", counted.mediaBatchCalls, counted.lastHashCount)
	}

	// The former unscoped "All" probe (the surface the pools cutover
	// removed) is answered by the surfaces that still exist: the spam
	// exclusion followed the post everywhere its tags take it (the tag
	// feed dropped it), while the UNtagged author shelf still lists it
	// — media spam is a tag-feed effect, not a store deletion.
	var profile post.ShelfResponse
	alice.handle(t, "post", "shelf", post.ShelfRequest{Author: bob.pubkey()}, &profile)
	profileHas := false
	for _, row := range profile.Posts {
		profileHas = profileHas || row.Note.ID == flagged.Note.ID
	}
	if !profileHas {
		t.Fatal("media spam removed the untagged author shelf")
	}
	var taggedProfile post.ShelfResponse
	alice.handle(t, "post", "shelf", post.ShelfRequest{Author: bob.pubkey(), Tag: "golang"}, &taggedProfile)
	for _, row := range taggedProfile.Posts {
		if row.Note.ID == flagged.Note.ID {
			t.Fatal("media spam did not apply to the tagged author shelf")
		}
	}
	var opened post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: flagged.Note.ID}, &opened)
	if opened.Post.Note.ID != flagged.Note.ID {
		t.Fatal("the deliberately opened post disappeared")
	}
	if _, err := alice.store.Notes().Get(context.Background(), flagged.Note.ID); err != nil {
		t.Fatalf("media exclusion deleted the stored post: %v", err)
	}
}

func TestModeration_MediaOffTopicScopesOneTagAndTagSet(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)
	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "diagram", Tags: []string{"golang", "rust", "go"},
		Media: []network.MediaAttachment{{URL: "https://example.invalid/a.png", SHA256: testMediaHash}},
	}, &created)
	alice.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: testMediaHash, Namespace: "annotation", Value: "off-topic/Golang",
	}, nil)

	for _, tag := range []string{"go", "rust"} {
		var feed post.FeedResponse
		alice.handle(t, "post", "feed", post.FeedRequest{Tag: tag}, &feed)
		if !feedHas(feed, created.Note.ID) {
			t.Fatalf("off-topic/golang removed #%s too", tag)
		}
	}
	var excluded post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &excluded)
	if feedHas(excluded, created.Note.ID) {
		t.Fatal("off-topic/Golang did not detach the normalized golang tag")
	}
	var anyOf post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"golang", "rust"}}, &anyOf)
	if !feedHas(anyOf, created.Note.ID) {
		t.Fatal("any-of lost the surviving rust membership")
	}
	var allOf post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"golang", "rust"}, MatchAll: true}, &allOf)
	if feedHas(allOf, created.Note.ID) {
		t.Fatal("all-of survived a detached required membership")
	}
}

func TestModeration_UntrustedMediaFlagHasNoActingEffect(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)
	stranger := newUser(t, net, true, false)
	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "diagram", Tags: []string{"golang"},
		Media: []network.MediaAttachment{{URL: "https://example.invalid/a.png", SHA256: testMediaHash}},
	}, &created)
	stranger.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: testMediaHash, Namespace: "ugc", Value: "spam",
	}, nil)

	var aliceFeed, strangerFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &aliceFeed)
	stranger.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &strangerFeed)
	if !feedHas(aliceFeed, created.Note.ID) {
		t.Fatal("a stranger's media label excluded content for alice")
	}
	if feedHas(strangerFeed, created.Note.ID) {
		t.Fatal("the viewer's own applied media label did not act for that viewer")
	}
}

func TestModeration_MediaTagSuggestionsAppliedOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)
	stranger := newUser(t, net, true, false)
	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{
		Content: "language diagrams", Tags: []string{"programming"},
		Media: []network.MediaAttachment{
			{URL: "https://example.invalid/a.png", SHA256: testMediaHash},
			{URL: "https://example.invalid/b.png", SHA256: secondMediaHash},
		},
	}, &created)
	for _, req := range []moderation.FlagMediaRequest{
		{SHA256: testMediaHash, Namespace: "annotation", Value: "suggest/Go"},
		{SHA256: secondMediaHash, Namespace: "annotation", Value: "suggest/go"},
		{SHA256: testMediaHash, Namespace: "ugc", Value: "suggest/rust"},
		{SHA256: testMediaHash, Namespace: "annotation", Value: "suggest/"},
	} {
		alice.handle(t, "moderation", "flagMedia", req, nil)
	}
	stranger.handle(t, "moderation", "flagMedia", moderation.FlagMediaRequest{
		SHA256: testMediaHash, Namespace: "annotation", Value: "suggest/rust",
	}, nil)

	var suggestions moderation.MediaTagSuggestionsResponse
	alice.handle(t, "moderation", "mediaTagSuggestions", moderation.MediaTagSuggestionsRequest{PostID: created.Note.ID}, &suggestions)
	if len(suggestions.Suggestions) != 1 {
		t.Fatalf("suggestions = %+v, want only annotation suggest/go", suggestions.Suggestions)
	}
	got := suggestions.Suggestions[0]
	if got.Tag != "go" || got.FlagCount != 2 || got.Tally < 0.6 {
		t.Fatalf("merged suggestion = %+v, want go with two applied own carriers", got)
	}
	// Reading candidates never changes the author's stored tag list.
	var opened post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: created.Note.ID}, &opened)
	if len(opened.Post.Note.Tags) != 1 || opened.Post.Note.Tags[0] != "programming" {
		t.Fatalf("suggestion read mutated author tags: %v", opened.Post.Note.Tags)
	}
}
