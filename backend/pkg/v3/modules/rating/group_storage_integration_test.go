//go:build !js

package rating_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	storage "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func newGroupStorageUser(t *testing.T, net testNetwork) (*user, string) {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := sqlstore.NewStore(filepath.Join(dir, "group.sqlite"), sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(), "rating": (&rating.Rating{}).HyfaeModule(),
		"retention": (&retention.Retention{}).HyfaeModule(), "storage": (&storage.Storage{}).HyfaeModule(),
		"media": (&media.Media{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store), engine.WithDataDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, store: store, engine: e}, dir
}

func groupNote(t *testing.T, u *user, id string, tags []string) {
	t.Helper()
	note := network.Note{ID: id, Kind: 1, Content: strings.Repeat(id+"-", 5), Timestamp: time.Unix(100, 0),
		Tags: tags, Author: social.Contact{Node: social.NewNode("foreign-author", "")}}
	if err := u.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatal(err)
	}
}

func groupTags(t *testing.T, u *user) storage.TagsResponse {
	t.Helper()
	var response storage.TagsResponse
	u.handle(t, "storage", "tags", storage.ReadRequest{}, &response)
	return response
}

func groupRow(t *testing.T, u *user, members ...string) storage.TagUsage {
	t.Helper()
	for _, row := range groupTags(t, u).Tags {
		if row.GroupID == acceptedgroup.Key(members) {
			return row
		}
	}
	t.Fatalf("no accepted-group row %v: %+v", members, groupTags(t, u))
	return storage.TagUsage{}
}

func exactRow(t *testing.T, u *user, tag string) storage.TagUsage {
	t.Helper()
	for _, row := range groupTags(t, u).Tags {
		if row.GroupID == "exact:"+tag {
			return row
		}
	}
	t.Fatalf("no exact-tag row %s", tag)
	return storage.TagUsage{}
}

func setGroupLimits(t *testing.T, u *user, members []string, limits retention.RetentionLimits) {
	t.Helper()
	var response retention.SetResponse
	u.handle(t, "retention", "set", retention.SetRequest{Scope: acceptedgroup.Scope(members), Limits: &limits}, &response)
	if response.Status == "pending-confirmation" {
		u.handle(t, "retention", "apply", retention.ApplyRequest{PlanID: response.Plan.PlanID, Confirm: true}, &retention.Plan{})
	}
}

func groupPolicies(t *testing.T, u *user) []retention.GroupPolicyStatus {
	t.Helper()
	var response retention.GroupPoliciesResponse
	u.handle(t, "retention", "groupPolicies", struct{}{}, &response)
	return response.Policies
}

func groupPolicy(t *testing.T, u *user, members []string) retention.GroupPolicyStatus {
	t.Helper()
	for _, policy := range groupPolicies(t, u) {
		if policy.GroupKey == acceptedgroup.Key(members) {
			return policy
		}
	}
	t.Fatalf("group policy not found: %v", members)
	return retention.GroupPolicyStatus{}
}

func TestAcceptedGroupComposition_PreservesOrdinaryForeignRatingBeforeRoot(t *testing.T) {
	u, _ := newGroupStorageUser(t, enginetest.NewRecordingNet())
	declareTestAlias(t, u, "rating-a18", "rating-b18")
	// This is deliberately not an alias declaration/withdrawal: it exercises
	// the same ordinary kind-8801 path as the real relay backfill gate.
	evt := nostr.Event{PubKey: "carol", Kind: rating.KindRating, CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Content: `{"agreement":0.6,"quality":0.8}`,
		Tags: nostr.Tags{{"e", "missing-root18"}, {"p", "alice"}, {"t", "backfillgate"}}, ID: "ordinary-pending-rating18"}
	u.engine.DeliverEvent(&evt)
	if _, err := u.store.Ratings().Get(context.Background(), "missing-root18", "carol"); err != nil {
		t.Fatalf("composition lost pending rating before its root: %v", err)
	}
	var before storage.OrphansResponse
	u.handle(t, "storage", "orphans", storage.ReadRequest{}, &before)
	foundPending := false
	for _, orphan := range before.Rows {
		if orphan.Kind == "orphan:rating" && orphan.ReferenceID == "missing-root18:carol" {
			foundPending = orphan.MissingRoot && !orphan.Protected
		}
	}
	if !foundPending { t.Fatalf("ordinary foreign rating is not pending root-missing evidence: %+v", before.Rows) }
	note := network.Note{ID: "missing-root18", Kind: 1, Content: "root", Timestamp: time.Now(),
		Tags: []string{"backfillgate"}, Author: social.Contact{Node: social.NewNode("alice", "")}}
	if err := u.store.Notes().Save(context.Background(), note); err != nil { t.Fatal(err) }
	var after storage.OrphansResponse
	u.handle(t, "storage", "orphans", storage.ReadRequest{}, &after)
	for _, orphan := range after.Rows {
		if orphan.Kind == "orphan:rating" && orphan.ReferenceID == "missing-root18:carol" {
			t.Fatalf("held root did not adopt pending rating as ordinary accepted evidence: %+v", orphan)
		}
	}
}

func TestAcceptedGroupFileAccounting_CombinesAndDrillsDownWithoutDoubleCount(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u, _ := newGroupStorageUser(t, net)
	groupNote(t, u, "one", []string{"music"})
	groupNote(t, u, "both", []string{"music", "tunes"})
	groupNote(t, u, "outside", []string{"other"})
	declareTestAlias(t, u, "music", "tunes")

	row := groupRow(t, u, "music", "tunes")
	if row.GroupKind != "accepted-group" || row.UniqueObjectCount-row.ProtectedObjectCount != 2 || row.ProtectedObjectCount != 1 {
		t.Fatalf("combined row double-counted multi-member object: %+v", row)
	}
	if exactRow(t, u, "music").UniqueObjectCount-exactRow(t, u, "music").ProtectedObjectCount != 2 || exactRow(t, u, "tunes").UniqueObjectCount-exactRow(t, u, "tunes").ProtectedObjectCount != 1 {
		t.Fatal("exact-member drill-down no longer reflects signed literal tags")
	}
}

type groupAttachmentRef struct {
	referenceID string
	tags        []string
}

func putGroupMedia(t *testing.T, u *user, dir, name, payload string, refs ...groupAttachmentRef) media.PutResponse {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	var put media.PutResponse
	u.handle(t, "media", "put", media.PutRequest{FilePath: path}, &put)
	u.handle(t, "media", "unpin", media.PinRequest{CID: put.CID}, &struct{}{})
	attribution, ok := u.store.Media().(repository.MediaAttributionRepository)
	if !ok { t.Fatal("file-backed media store lacks attachment attribution") }
	evidence := make([]repository.MediaAttachmentEvidence, 0, len(refs))
	for _, ref := range refs {
		evidence = append(evidence, repository.MediaAttachmentEvidence{
			ReferenceID: ref.referenceID, CID: put.CID, SHA256: put.SHA256,
			Author: "attachment-author", Tags: append([]string(nil), ref.tags...), CreatedAt: 120,
		})
	}
	if err := attribution.RecordMediaAttachments(context.Background(), evidence); err != nil {
		t.Fatalf("record attachment attribution against held roots: %v", err)
	}
	return put
}

func TestAcceptedGroupFileAccounting_DeduplicatesSharedMediaAcrossMembers(t *testing.T) {
	u, dir := newGroupStorageUser(t, enginetest.NewRecordingNet())
	declareTestAlias(t, u, "media-a18", "media-b18")
	putGroupMedia(t, u, dir, "unique-media-reference.bin", "one-payload", groupAttachmentRef{referenceID: "attachment-one", tags: []string{"media-a18", "media-b18"}}, groupAttachmentRef{referenceID: "attachment-two", tags: []string{"media-b18"}})
	if row := groupRow(t, u, "media-a18", "media-b18"); row.UniqueMediaCount != 1 || row.MediaLogicalBytes != int64(len("one-payload")) {
		t.Fatalf("same media counted once per exact member: %+v", row)
	}
	if exactRow(t, u, "media-b18").UniqueMediaCount != 1 {
		t.Fatal("exact-member media drill-down lost its reference")
	}
}

func TestAcceptedGroupPurge_PartsIdempotencySharedMediaAndEvidence(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u, dir := newGroupStorageUser(t, net)
	groupNote(t, u, "one", []string{"music"})
	groupNote(t, u, "both", []string{"music", "tunes"})
	groupNote(t, u, "other", []string{"other"})
	declaration := declareTestAlias(t, u, "music", "tunes")
	putGroupMedia(t, u, dir, "shared.bin", "unique-shared-payload", groupAttachmentRef{referenceID: "one", tags: []string{"music", "tunes"}}, groupAttachmentRef{referenceID: "other", tags: []string{"other"}})
	key := acceptedgroup.Key([]string{"music", "tunes"})

	u.handle(t, "retention", "interest.set", retention.InterestSetRequest{Tags: []string{"music"}}, &retention.InterestSetResponse{})
	var preview storage.PurgePreviewResponse
	u.handle(t, "storage", "purgePreview", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartDatabase, Tag: "music", GroupKey: key}, &preview)
	if preview.UniqueObjectCount != 2 || preview.UniqueMediaItemCount != 0 {
		t.Fatalf("database-only group preview = %+v", preview)
	}
	if preview.LikelyRefetchObjectCount != 2 || preview.RediscoveryGuaranteed {
		t.Fatalf("group refetch effects were lost or overstated: %+v", preview)
	}
	var attachmentPreview storage.PurgePreviewResponse
	u.handle(t, "storage", "purgePreview", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartMedia, Tag: "music", GroupKey: key, IncludeSharedMedia: true}, &attachmentPreview)
	if attachmentPreview.UniqueMediaItemCount != 1 || attachmentPreview.LikelyRefetchMediaCount != 1 || attachmentPreview.RediscoveryGuaranteed {
		t.Fatalf("eligible shared attachment lost exact-member refetch signal: %+v", attachmentPreview)
	}
	var first storage.PurgeExecuteResponse
	u.handle(t, "storage", "purgeExecute", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartDatabase, Tag: "music", GroupKey: key}, &first)
	if first.UniqueObjectsRemoved != 2 || first.UniqueMediaItemsRemoved != 0 || !first.Complete {
		t.Fatalf("database group purge = %+v", first)
	}
	if got := aliasGroupFor(t, u, "music"); len(got) != 2 {
		t.Fatalf("alias evidence detached by purge: %v", got)
	}
	if _, err := u.store.Ratings().AliasDeclaration(context.Background(), declaration.Alias.EventID); err != nil {
		t.Fatalf("accepted evidence removed: %v", err)
	}

	var second storage.PurgeExecuteResponse
	u.handle(t, "storage", "purgeExecute", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartDatabase, Tag: "music", GroupKey: key}, &second)
	if second.UniqueObjectsRemoved != 0 || second.UniqueMediaItemsRemoved != 0 {
		t.Fatalf("idempotent group purge = %+v", second)
	}
	groupNote(t, u, "refetched-after-group-purge", []string{"music"})
	if _, err := u.store.Notes().Get(context.Background(), "refetched-after-group-purge"); err != nil {
		t.Fatalf("exact group purge authorized member refetch: %v", err)
	}
	var mediaPreview storage.PurgePreviewResponse
	u.handle(t, "storage", "purgePreview", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartMedia, Tag: "music", GroupKey: key}, &mediaPreview)
	if mediaPreview.UniqueObjectCount != 0 || mediaPreview.UniqueMediaItemCount != 0 || mediaPreview.SharedMediaItemCount != 1 {
		t.Fatalf("shared media is protected without dedicated opt-in: %+v", mediaPreview)
	}
	var mediaResult storage.PurgeExecuteResponse
	u.handle(t, "storage", "purgeExecute", storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartMedia, Tag: "music", GroupKey: key, IncludeSharedMedia: true}, &mediaResult)
	if mediaResult.UniqueMediaItemsRemoved != 1 {
		t.Fatalf("explicit shared group media cleanup = %+v", mediaResult)
	}

	stale := storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Tag: "music", GroupKey: key}
	if _, err := u.engine.Handle(context.Background(), "storage", "purgeExecute", mustGroupJSON(t, stale)); err != nil {
		t.Fatalf("unchanged group should still be selectable: %v", err)
	}
	removeSuggestion := rating.AliasPairActionRequest{EventIDs: []string{declaration.Alias.EventID}}
	u.handle(t, "rating", "removeAliases", removeSuggestion, nil)
	if _, err := u.engine.Handle(context.Background(), "storage", "purgePreview", mustGroupJSON(t, stale)); err == nil {
		t.Fatal("stale membership purged after removal rather than demanding a new preview")
	}
	u.handle(t, "rating", "undoRemoveAliases", removeSuggestion, nil)
	if got := aliasGroupFor(t, u, "music"); len(got) != 2 {
		t.Fatalf("regrouped accepted alias did not return: %v", got)
	}
}

func TestAcceptedGroupPurge_BothPartsUniqueObjectsAndSharedChunks(t *testing.T) {
	u, dir := newGroupStorageUser(t, enginetest.NewRecordingNet())
	groupNote(t, u, "combined-a", []string{"combined-a18"})
	groupNote(t, u, "combined-b", []string{"combined-b18"})
	groupNote(t, u, "combined-external", []string{"combined-external"})
	declaration := declareTestAlias(t, u, "combined-a18", "combined-b18")
	putGroupMedia(t, u, dir, "combined-chunked-payload.bin", strings.Repeat("chunk-data-", 50000), groupAttachmentRef{referenceID: "combined-a", tags: []string{"combined-a18", "combined-b18"}}, groupAttachmentRef{referenceID: "combined-external", tags: []string{"combined-external"}})
	request := storage.PurgeRequest{Scope: storage.PurgeScopeAcceptedGroup, Part: storage.PurgePartBoth, Tag: "combined-a18", GroupKey: acceptedgroup.Key([]string{"combined-a18", "combined-b18"})}
	var preview storage.PurgePreviewResponse
	u.handle(t, "storage", "purgePreview", request, &preview)
	if preview.UniqueObjectCount != 2 || preview.SharedMediaItemCount != 1 || preview.UniqueMediaItemCount != 0 {
		t.Fatalf("combined group plan = %+v", preview)
	}
	var result storage.PurgeExecuteResponse
	u.handle(t, "storage", "purgeExecute", request, &result)
	if result.UniqueObjectsRemoved != 2 || result.UniqueMediaItemsRemoved != 0 || !result.Complete {
		t.Fatalf("combined group execution = %+v", result)
	}
	if _, err := u.store.Ratings().AliasDeclaration(context.Background(), declaration.Alias.EventID); err != nil {
		t.Fatalf("combined purge removed accepted alias evidence: %v", err)
	}
	var retry storage.PurgeExecuteResponse
	u.handle(t, "storage", "purgeExecute", request, &retry)
	if retry.UniqueObjectsRemoved != 0 || retry.UniqueMediaItemsRemoved != 0 {
		t.Fatalf("combined purge counted shared content twice: %+v", retry)
	}
}

func mustGroupJSON(t *testing.T, request any) []byte {
	t.Helper()
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestAcceptedGroupLifecycle_DismissalWithdrawalAndBlockedContent(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice, _ := newGroupStorageUser(t, net)
	bob, _ := newGroupStorageUser(t, net)
	declaration := declareTestAlias(t, alice, "go", "golang")
	bob.engine.DeliverEvent(&net.OfKind(rating.KindAlias)[0])
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	var before storage.TagsResponse
	bob.handle(t, "storage", "tags", storage.ReadRequest{}, &before)
	var preview rating.AliasPreviewResponse
	bob.handle(t, "rating", "aliasPreview", rating.AliasPreviewRequest{EventIDs: []string{declaration.Alias.EventID}}, &preview)
	bob.handle(t, "rating", "dismissAliases", rating.AliasPairActionRequest{EventIDs: preview.Groups[0].DeclarationIDs}, nil)
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("dismissed edge formed group: %v", got)
	}
	bob.handle(t, "rating", "undoDismissAlias", rating.AliasPairDismissUndoRequest{TagA: "go", TagB: "golang"}, nil)
	acceptSuggestion(t, bob, []string{declaration.Alias.EventID})
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{declaration.Alias.EventID}}, nil)
	bob.engine.DeliverEvent(&net.OfKind(rating.KindAlias)[0])
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("relay redelivery resurrected locally removed group")
	}
	bob.handle(t, "rating", "undoRemoveAliases", rating.AliasPairActionRequest{EventIDs: []string{declaration.Alias.EventID}}, nil)
	groupNote(t, bob, "accepted", []string{"go"})
	groupNote(t, bob, "second-member", []string{"golang"})
	if row := groupRow(t, bob, "go", "golang"); row.UniqueObjectCount-row.ProtectedObjectCount != 2 {
		t.Fatal("accepted external declaration did not change storage grouping")
	}

	bob.handle(t, "post", "blockTag", post.BlockTagRequest{Tag: "golang"}, nil)
	blocked := network.Note{ID: "blocked-regrouped", Kind: 1, Content: "blocked", Tags: []string{"golang"}, Timestamp: time.Unix(100, 0),
		Author: social.Contact{Node: social.NewNode("blocked-author", "")}}
	if err := bob.store.Notes().Save(context.Background(), blocked); !errors.Is(err, repository.ErrBlockedTag) {
		t.Fatalf("blocked content ingested: %v", err)
	}
	u := bob
	var withdrawal rating.WithdrawAliasResponse
	// Alice's signed withdrawal is delivered over the same relay-redelivery path.
	u = alice
	u.handle(t, "rating", "withdrawAlias", rating.WithdrawAliasRequest{EventID: declaration.Alias.EventID}, &withdrawal)
	for _, event := range net.OfKind(rating.KindAliasWithdrawal) {
		bob.engine.DeliverEvent(&event)
	}
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("withdrawn edge remains accepted: %v", got)
	}
	for _, event := range net.OfKind(rating.KindAliasWithdrawal) {
		bob.engine.DeliverEvent(&event)
	}
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("withdrawal redelivery regrouped accepted evidence: %v", got)
	}
	if err := bob.store.Notes().Save(context.Background(), blocked); !errors.Is(err, repository.ErrBlockedTag) {
		t.Fatalf("group withdrawal resurrected blocked content: %v", err)
	}
	if _, err := bob.store.Ratings().AliasDeclaration(context.Background(), declaration.Alias.EventID); err != nil {
		t.Fatal("signed alias evidence was erased by lifecycle")
	}
}
