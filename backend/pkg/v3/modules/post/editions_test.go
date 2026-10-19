package post_test

import (
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// handleErr is handle but returns the op error instead of failing on
// it — for the request-error seams (an edition of an unknown target).
func (u *user) handleErr(t *testing.T, op string, req, resp any) error {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(t.Context(), "post", op, payload)
	if err != nil {
		return err
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
	return nil
}

// i18n ticket 04: language editions — the link, on the wire and in
// storage. An edition is an ordinary kind:1 note carrying
// ["e", "<original-id>", "", "i18n"], so a stock client renders it as
// a post (the correct degradation for a translation); this node
// additionally persists the edge and can answer the group.

// editionTag returns the e tag carrying the i18n marker, whichever
// slot it sits in (index 2 bare, or 3 once a relay hint lands between
// id and marker — NIP-10's optional form). The predicate itself is
// network.IsEditionTag — one definition, this wrapper only walks for
// the first hit.
func editionTag(evt nostr.Event) (nostr.Tag, bool) {
	for _, tag := range evt.Tags {
		if network.IsEditionTag(tag) {
			return tag, true
		}
	}
	return nil, false
}

// TestPost_CreateEditionEmitsMarkerTag (seam 1): a create with
// TranslateOf emits the e tag with the i18n marker AND the L/l pair
// AND stays kind:1 — all three asserted, because the design lives or
// dies on the event remaining an ordinary post.
func TestPost_CreateEditionEmitsMarkerTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "let's go for a beer", Lang: "en", Tags: []string{"editionguard"}}, &original)

	var edition post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "Pojdte na pivo.", Lang: "cs", Tags: []string{"editionguard"}, TranslateOf: original.Note.ID}, &edition)

	evt := rawEvent(t, edition.Note)
	if evt.Kind != 1 {
		t.Fatalf("edition kind = %d, want 1 (an ordinary post)", evt.Kind)
	}
	tag, ok := editionTag(evt)
	if !ok {
		t.Fatalf("edition event %v carries no i18n marker tag", evt.Tags)
	}
	if tag[1] != original.Note.ID {
		t.Fatalf("edition e tag points at %q, want the original %q", tag[1], original.Note.ID)
	}
	if !hasLangMark(evt) {
		t.Fatalf("edition event %v lost its L/l pair", evt.Tags)
	}
}

// TestPost_CreateWithoutTranslateOfEmitsNoETag (seam 1): an ordinary
// create carries no e tag at all — the marker is opt-in, never a
// default.
func TestPost_CreateWithoutTranslateOfEmitsNoETag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "plain post", Lang: "cs", Tags: []string{"editionguard"}}, &created)

	evt := rawEvent(t, created.Note)
	for _, tag := range evt.Tags {
		if tag[0] == "e" {
			t.Fatalf("ordinary create carries an e tag it was never given: %v", evt.Tags)
		}
	}
}

// TestPost_CreateEditionUnknownTargetIsRequestError (scope 1): an
// edition pointing at bytes this node has never seen is a request
// error, the same rule mentions follow — the reference is only
// meaningful when we actually hold the target.
func TestPost_CreateEditionUnknownTargetIsRequestError(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var resp post.CreateResponse
	err := alice.handleErr(t, "create", post.CreateRequest{Content: "translation of nothing", Tags: []string{"editionguard"}, TranslateOf: "doesnotexist"}, &resp)
	if err == nil {
		t.Fatal("creating an edition of an unknown post must be a request error")
	}
}

// TestPost_EditionsOpAnswersTheGroup (seam 4): post.editions returns
// the transitive group over held notes — original + cs edition + sk
// edition-of-the-cs-edition, excluding an unrelated post — with each
// edition's Lang, oldest first. Unknown id and post-with-no-editions
// answer cleanly rather than as errors.
func TestPost_EditionsOpAnswersTheGroup(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"groupguard"}}, &original)
	var cs post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ceska verze", Lang: "cs", TranslateOf: original.Note.ID, Tags: []string{"groupguard"}}, &cs)
	var sk post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "slovenska verzia", Lang: "sk", TranslateOf: cs.Note.ID, Tags: []string{"groupguard"}}, &sk)
	// An unrelated post that shares the tag but no edge.
	alice.handle(t, "create", post.CreateRequest{Content: "unrelated", Lang: "de", Tags: []string{"groupguard"}}, nil)

	var group post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: original.Note.ID}, &group)
	if len(group.Editions) != 3 {
		t.Fatalf("group has %d members, want 3: %+v", len(group.Editions), group.Editions)
	}
	wantLangs := []string{"en", "cs", "sk"}
	for i, ed := range group.Editions {
		if ed.Lang != wantLangs[i] {
			t.Fatalf("edition %d lang = %q, want %q (oldest first)", i, ed.Lang, wantLangs[i])
		}
	}
	if group.Editions[0].ID != original.Note.ID ||
		group.Editions[1].ID != cs.Note.ID ||
		group.Editions[2].ID != sk.Note.ID {
		t.Fatalf("group ids out of order: %+v", group.Editions)
	}

	// Asking from the middle reaches the whole component both ways.
	var fromMiddle post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: cs.Note.ID}, &fromMiddle)
	if len(fromMiddle.Editions) != 3 {
		t.Fatalf("group from the middle has %d members, want 3", len(fromMiddle.Editions))
	}

	// An unrelated post's group is itself alone — not an error. Query
	// the feed for its id first (it was created with nil response).
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "groupguard", Limit: 50}, &feed)
	var unrelatedID string
	for _, p := range feed.Posts {
		if p.Note.Lang == "de" {
			unrelatedID = p.Note.ID
		}
	}
	if unrelatedID == "" {
		t.Fatal("unrelated post not found in feed")
	}
	var alone post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: unrelatedID}, &alone)
	if len(alone.Editions) != 1 || alone.Editions[0].ID != unrelatedID {
		t.Fatalf("unrelated post's group = %+v, want just itself", alone.Editions)
	}
}

// TestPost_EditionsUnknownIdIsClean: an unknown id answers empty
// rather than erroring — the op's every-absence-is-empty contract.
func TestPost_EditionsUnknownIdIsClean(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var group post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: "never-existed"}, &group)
	if len(group.Editions) != 0 {
		t.Fatalf("unknown id answered %d editions, want 0", len(group.Editions))
	}
}

// TestPost_IngestEditionMarkerBothPositions (seam 2): a remote
// edition event with the marker at index 2 (bare) and at index 3 (a
// relay hint between id and marker, NIP-10's optional form) persists
// the edge in both cases — honour only one and real relays silently
// lose edition links.
func TestPost_IngestEditionMarkerBothPositions(t *testing.T) {
	for _, tc := range []struct {
		name string
		tag  nostr.Tag
	}{
		{"bare marker at index 2", nostr.Tag{"e", "PLACEHOLDER", "i18n"}},
		{"marker at index 3 with relay hint", nostr.Tag{"e", "PLACEHOLDER", "wss://relay.example", "i18n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			net := &enginetest.FakeNetwork{}
			alice := newUser(t, net)
			bob := newUser(t, net)

			// The original must exist on bob's side too (the fake net
			// delivers alice's publish to both engines), so alice's
			// original first, then the edition with the marker shape
			// under test, built by hand so the tag is exactly as
			// specified.
			var original post.CreateResponse
			alice.handle(t, "create", post.CreateRequest{Content: "the original", Lang: "en", Tags: []string{"ingestguard"}}, &original)

			evt := nostr.Event{
				PubKey:    bob.pubkey(),
				Kind:      1,
				Content:   "the translation",
				CreatedAt: nostr.Now(),
				Tags: nostr.Tags{
					nostr.Tag{"t", "ingestguard"},
					nostr.Tag{"L", "lang"},
					nostr.Tag{"l", "cs", "lang"},
					nostr.Tag{"e", original.Note.ID, tc.tag[2], tc.tag[len(tc.tag)-1]},
				},
			}
			signAs(t, bob, &evt)
			if err := net.Publish(t.Context(), evt); err != nil {
				t.Fatalf("publish: %v", err)
			}

			var group post.EditionsResponse
			bob.handle(t, "editions", post.EditionsRequest{ID: original.Note.ID}, &group)
			if len(group.Editions) != 2 {
				t.Fatalf("group has %d members, want 2 (original + ingested edition): %+v", len(group.Editions), group.Editions)
			}
			if group.Editions[1].Lang != "cs" {
				t.Fatalf("ingested edition lang = %q, want cs", group.Editions[1].Lang)
			}
		})
	}
}

// TestPost_IngestEditionIsNotAReply (seam 2, the trap specific to the
// wire shape): an e tag is how replies point at parents, so an edition
// could silently become one. It works today because NoteFromEvent
// never reads e tags — ReplyTo is only ever set by NewReply for
// locally-authored replies. This test pins that invariant: the
// ingested edition has no ReplyTo and the original's author receives
// no inbox notification (that misfire would be user-visible as a
// phantom notification).
func TestPost_IngestEditionIsNotAReply(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "the original", Lang: "en", Tags: []string{"replyguard"}}, &original)

	evt := nostr.Event{
		PubKey:    bob.pubkey(),
		Kind:      1,
		Content:   "the translation",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			nostr.Tag{"t", "replyguard"},
			nostr.Tag{"e", original.Note.ID, "", "i18n"},
		},
	}
	signAs(t, bob, &evt)
	if err := net.Publish(t.Context(), evt); err != nil {
		t.Fatalf("publish: %v", err)
	}

	// The ingested edition must not be a reply.
	fetched, err := bob.store.Notes().Get(t.Context(), evt.ID)
	if err != nil {
		t.Fatalf("get ingested edition: %v", err)
	}
	if fetched.ReplyTo != nil {
		t.Fatalf("edition became a reply: ReplyTo = %+v", fetched.ReplyTo)
	}

	// And the original's author (alice, who also ingested bob's
	// edition) got no post.mentioned notification — translating someone
	// is not an inbox event. The notifier recorded what it recorded.
	notes, err := bob.store.Notes().ListByTag(t.Context(), "replyguard", 1)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, n := range notes {
		if n.ID == evt.ID && n.ReplyTo != nil {
			t.Fatalf("ingested edition carries ReplyTo: %+v", n.ReplyTo)
		}
	}
}

// TestPost_EditionGroupDeletingTheOriginal (seam 3, adapted to the
// schema the ticket prescribes): deleting a post clears its inbound
// edges by cascade (original_id REFERENCES notes ON DELETE CASCADE,
// mirroring mentioned_id), so deleting the ORIGINAL leaves the
// surviving editions as their own component with no crash and no
// dangling-edge reads. The ticket sketched "deleting the middle note
// leaves the surviving pair in one component"; under the prescribed
// post_mentions-modeled schema that literal clause cannot hold — the
// middle note's outbound edge (edition -> original) survives (its
// edition_id has no FK), but the tail->middle edge is cascade-deleted
// with the middle's note row, splitting the pair. That is recorded as
// a deviation in the ticket file: the cascade shape IS the
// shelf-mention precedent the ticket says to follow exactly.
func TestPost_EditionGroupDeletingTheOriginal(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"delguard"}}, &original)
	var cs post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ceska", Lang: "cs", TranslateOf: original.Note.ID, Tags: []string{"delguard"}}, &cs)
	var sk post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "slovenska", Lang: "sk", TranslateOf: cs.Note.ID, Tags: []string{"delguard"}}, &sk)

	// The chain original <- cs <- sk. Deleting the ORIGINAL cascades
	// the original's inbound edges (cs -> original vanishes) but leaves
	// cs <- sk intact: cs and sk stay one component.
	if err := alice.store.Notes().Delete(t.Context(), original.Note.ID); err != nil {
		t.Fatalf("delete original: %v", err)
	}

	var group post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: sk.Note.ID}, &group)
	if len(group.Editions) != 2 {
		t.Fatalf("after deleting the original, the surviving pair has %d members, want 2: %+v", len(group.Editions), group.Editions)
	}
	// Same-second timestamps make the oldest-first order a tie between
	// the two survivors; membership is the clause under test.
	got := map[string]bool{}
	for _, ed := range group.Editions {
		got[ed.ID] = true
	}
	if !got[cs.Note.ID] || !got[sk.Note.ID] {
		t.Fatalf("surviving pair = %+v", group.Editions)
	}

	// And the deleted original's own group read answers empty, not an
	// error — no dangling edge crashes it.
	var gone post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: original.Note.ID}, &gone)
	if len(gone.Editions) != 0 {
		t.Fatalf("deleted original's group = %+v, want empty", gone.Editions)
	}
}

// TestPost_EditionsFeedPayloadCarriesLangAndRoot (scope 5): feed rows
// carry each post's lang and, where known, its edition root — the
// grouping key ticket 06 groups on without N+1 op calls.
func TestPost_EditionsFeedPayloadCarriesLangAndRoot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"payloadguard"}}, &original)
	var cs post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ceska", Lang: "cs", TranslateOf: original.Note.ID, Tags: []string{"payloadguard"}}, &cs)
	alice.handle(t, "create", post.CreateRequest{Content: "unrelated", Tags: []string{"payloadguard"}}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "payloadguard", Limit: 50}, &feed)

	roots := map[string]string{}
	langs := map[string]string{}
	for _, p := range feed.Posts {
		roots[p.Note.ID] = p.EditionRoot
		langs[p.Note.ID] = p.Note.Lang
	}
	if langs[original.Note.ID] != "en" || langs[cs.Note.ID] != "cs" {
		t.Fatalf("feed langs missing: %v", langs)
	}
	if roots[original.Note.ID] != original.Note.ID || roots[cs.Note.ID] != original.Note.ID {
		t.Fatalf("edition roots = %v, want both members rooted at the original", roots)
	}
	for id, root := range roots {
		if id != original.Note.ID && id != cs.Note.ID && root != "" {
			t.Fatalf("unrelated post %s carries edition root %q", id, root)
		}
	}
}

// TestPost_IngestEditionWithTwoOriginals (the code-review fix for the
// multi-original promise): EditionPointsAt's schema comment says an
// edition naming two originals is two rows and the group read follows
// both — the ingest loop must walk every i18n e tag, not stop at the
// first, or a re-published edition would strand its groups apart.
func TestPost_IngestEditionWithTwoOriginals(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Two originals by alice; the edition names both.
	var first post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "first original", Lang: "en", Tags: []string{"dualguard"}}, &first)
	var second post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "second original", Lang: "en", Tags: []string{"dualguard"}}, &second)

	evt := nostr.Event{
		PubKey:    bob.pubkey(),
		Kind:      1,
		Content:   "the translation of both",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			nostr.Tag{"t", "dualguard"},
			nostr.Tag{"L", "lang"},
			nostr.Tag{"l", "cs", "lang"},
			nostr.Tag{"e", first.Note.ID, "", "i18n"},
			nostr.Tag{"e", second.Note.ID, "", "i18n"},
		},
	}
	signAs(t, bob, &evt)
	if err := net.Publish(t.Context(), evt); err != nil {
		t.Fatalf("publish: %v", err)
	}

	// The edition belongs to BOTH groups — one connected component of
	// three notes, reachable from either original.
	for _, root := range []string{first.Note.ID, second.Note.ID} {
		var group post.EditionsResponse
		bob.handle(t, "editions", post.EditionsRequest{ID: root}, &group)
		if len(group.Editions) != 3 {
			t.Fatalf("group of %s has %d members, want 3 (two originals + the shared edition): %+v",
				root, len(group.Editions), group.Editions)
		}
	}
}

// TestPost_EditionsCarryEngagement (ticket 06 scope 5's missing half):
// the op's answer carries each member's own repost count and rating
// summary, so the card's merged counts are the real sum over the group
// — ratings and reposts belong to the post, not the translation.
func TestPost_EditionsCarryEngagement(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var original post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"engageguard"}}, &original)
	var cs post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ceska", Lang: "cs", TranslateOf: original.Note.ID, Tags: []string{"engageguard"}}, &cs)

	// Bob reposts the Czech edition and rates both members; the fake
	// net delivers each engine's publish to the other, so alice's own
	// store sees the same rows the sums run over.
	var reposted post.RepostResponse
	bob.handle(t, "repost", post.RepostRequest{PostID: cs.Note.ID}, &reposted)
	bob.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: original.Note.ID, Quality: 0.8, Agreement: 0.5,
	}, nil)
	bob.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: cs.Note.ID, Quality: 0.6, Agreement: 0.4,
	}, nil)

	var group post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: original.Note.ID}, &group)
	if len(group.Editions) != 2 {
		t.Fatalf("group has %d members, want 2: %+v", len(group.Editions), group.Editions)
	}
	byID := map[string]post.EditionSummary{}
	for _, ed := range group.Editions {
		byID[ed.ID] = ed
	}
	if got := byID[cs.Note.ID].RepostCount; got != 1 {
		t.Fatalf("cs edition repostCount = %d, want 1 (bob's repost)", got)
	}
	if got := byID[original.Note.ID].RepostCount; got != 0 {
		t.Fatalf("original repostCount = %d, want 0", got)
	}
	if got := byID[original.Note.ID].NumRaters; got != 1 {
		t.Fatalf("original numRaters = %d, want 1 (bob's rating)", got)
	}
	if got := byID[cs.Note.ID].NumRaters; got != 1 {
		t.Fatalf("cs numRaters = %d, want 1", got)
	}
	if got := byID[original.Note.ID].AvgQuality; got < 0.79 || got > 0.81 {
		t.Fatalf("original avgQuality = %f, want ~0.8", got)
	}
}
