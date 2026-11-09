//go:build !js

package storage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	chunker "github.com/ipfs/boxo/chunker"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func purgePreview(t *testing.T, f *accountingFixture, request storagepublic.PurgeRequest) storagepublic.PurgePreviewResponse {
	t.Helper()
	var response storagepublic.PurgePreviewResponse
	f.call("storage", "purgePreview", request, &response)
	if !response.ActiveAccountRechecked {
		t.Fatal("preview did not recheck the authenticated active account")
	}
	if response.RediscoveryGuaranteed {
		t.Fatal("cache purge must never guarantee rediscovery")
	}
	return response
}

func purgeExecute(t *testing.T, f *accountingFixture, request storagepublic.PurgeRequest) storagepublic.PurgeExecuteResponse {
	t.Helper()
	var response storagepublic.PurgeExecuteResponse
	f.call("storage", "purgeExecute", request, &response)
	return response
}

func unpinPurgeFixture(t *testing.T, f *accountingFixture, cid string) {
	t.Helper()
	var response struct{}
	f.call("media", "unpin", media.PinRequest{CID: cid}, &response)
}

func TestPurgeExactTagWholeObjectSharedMediaAndIdempotency(t *testing.T) {
	dir := t.TempDir()
	f := newAccountingFixture(t, filepath.Join(dir, "active.sqlite"), dir, nil)
	f.saveNote("multi-tag-root", "alice", 1, []string{"music", "guitar"}, "")
	f.saveNote("other-author-root", "bob", 1, []string{"guitar"}, "")
	shared := f.putMedia("shared-input", "shared-media-payload")
	unpinPurgeFixture(t, f, shared.CID)
	f.attach("multi-tag-root", "alice", []string{"music", "guitar"}, shared)
	f.attach("other-author-root", "bob", []string{"guitar"}, shared)

	preview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "music"})
	if preview.UniqueObjectCount != 1 || preview.MultiTagObjectCount != 1 || preview.SharedMediaItemCount != 1 {
		t.Fatalf("multi-tag/shared preview = %+v", preview)
	}
	if preview.UniqueMediaItemCount != 0 {
		t.Fatalf("shared media with a valid remaining reference is not newly orphaned: %+v", preview)
	}

	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "music"})
	if len(result.Errors) != 0 || result.UniqueObjectsRemoved != 1 || result.UniqueMediaItemsRemoved != 0 {
		t.Fatalf("first scoped purge = %+v", result)
	}
	if _, err := f.store.Notes().Get(context.Background(), "multi-tag-root"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("whole multi-tag object was not removed: %v", err)
	}
	if remaining, err := f.store.Notes().ListByTag(context.Background(), "music", 1); err != nil || len(remaining) != 0 {
		t.Fatalf("removed object remains in another tag view: %v %+v", err, remaining)
	}
	if _, err := f.store.Media().Get(context.Background(), shared.CID); err != nil {
		t.Fatalf("shared media must survive Bob's valid reference: %v", err)
	}

	second := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "music"})
	if second.UniqueObjectsRemoved != 0 || second.UniqueMediaItemsRemoved != 0 || second.LogicalContentBytesRemoved != 0 {
		t.Fatalf("absent-object deletion was counted twice: %+v", second)
	}

	personPreview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "bob"})
	if personPreview.UniqueMediaItemCount != 1 {
		t.Fatalf("last-reference media cleanup not previewed: %+v", personPreview)
	}
	personResult := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "bob"})
	if personResult.UniqueMediaItemsRemoved != 1 {
		t.Fatalf("newly unreferenced media was not reclaimed once: %+v", personResult)
	}
	again := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "bob"})
	if again.UniqueMediaItemsRemoved != 0 || again.MediaLogicalBytesRemoved != 0 {
		t.Fatalf("media deletion was counted twice: %+v", again)
	}
}

func TestPurgePersonAndExactTagPartSelection(t *testing.T) {
	for _, scope := range []storagepublic.PurgeScope{storagepublic.PurgeScopePerson, storagepublic.PurgeScopeExactTag} {
		for _, part := range []storagepublic.PurgePart{storagepublic.PurgePartDatabase, storagepublic.PurgePartMedia, storagepublic.PurgePartBoth} {
			t.Run(fmt.Sprintf("%s/%s", scope, part), func(t *testing.T) {
				f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
				f.saveNote("target-root", "alice", 1, []string{"alpha"}, "")
				f.saveNote("other-root", "bob", 1, []string{"other"}, "")
				sharedContent := "part-shared-payload"
				if part == storagepublic.PurgePartDatabase {
					sharedContent = strings.Repeat("x", int(chunker.DefaultBlockSize*2))
				}
				shared := f.putMedia("part-shared-input", sharedContent)
				unpinPurgeFixture(t, f, shared.CID)
				f.attach("target-root", "alice", []string{"alpha"}, shared)
				f.attach("other-root", "bob", []string{"other"}, shared)
				sharedManifestPath := ""
				if part == storagepublic.PurgePartDatabase {
					if _, err := f.media.Chunks().Manifest(context.Background(), shared.SHA256, shared.CID); err != nil {
						t.Fatalf("create database-part retained chunks: %v", err)
					}
					sharedManifestPath = filepath.Join(f.dir, "media", "chunks", shared.CID, "manifest.json")
				}
				pinned := f.putMedia("part-pinned-input", "part-pinned-payload")
				f.attach("target-root", "alice", []string{"alpha"}, pinned)
				request := storagepublic.PurgeRequest{Scope: scope, Part: part, Pubkey: "alice", Tag: "alpha"}
				preview := purgePreview(t, f, request)
				if preview.Part != part {
					t.Fatalf("effective part = %q, want %q", preview.Part, part)
				}
				switch part {
				case storagepublic.PurgePartDatabase:
					if preview.UniqueObjectCount != 1 || preview.UniqueMediaItemCount != 0 || preview.SharedMediaItemCount != 0 {
						t.Fatalf("database-only preview crossed media boundary: %+v", preview)
					}
					request.IncludeSharedMedia = true
					request.DeletePinnedMedia = true
					result := purgeExecute(t, f, request)
					if result.UniqueObjectsRemoved != 1 || result.UniqueMediaItemsRemoved != 0 || len(result.Errors) != 0 {
						t.Fatalf("database-only execution = %+v", result)
					}
					if _, err := f.store.Notes().Get(context.Background(), "target-root"); !errors.Is(err, repository.ErrNotFound) {
						t.Fatalf("database part did not remove its logical root: %v", err)
					}
					for _, held := range []media.PutResponse{shared, pinned} {
						blob, err := f.store.Media().Get(context.Background(), held.CID)
						if err != nil {
							t.Fatalf("database part changed media catalog: %v", err)
						}
						if _, err := os.Stat(blob.DataPath); err != nil {
							t.Fatalf("database part removed a media payload: %v", err)
						}
					}
					if _, err := os.Stat(sharedManifestPath); err != nil {
						t.Fatalf("database part removed retained chunk state: %v", err)
					}
				case storagepublic.PurgePartMedia:
					if preview.UniqueObjectCount != 0 || preview.UniqueMediaItemCount != 0 || len(preview.ProtectedExclusions) < 2 {
						t.Fatalf("media-only preview did not preserve shared/pin protection: %+v", preview)
					}
					blocked := purgeExecute(t, f, request)
					if blocked.UniqueObjectsRemoved != 0 || blocked.UniqueMediaItemsRemoved != 0 || len(blocked.Errors) != 0 {
						t.Fatalf("media-only silently included shared media: %+v", blocked)
					}
					request.IncludeSharedMedia = true
					request.DeletePinnedMedia = true // broad media scope must not bypass pin protection
					included := purgePreview(t, f, request)
					if included.UniqueObjectCount != 0 || included.UniqueMediaItemCount != 1 {
						t.Fatalf("media-only shared opt-in preview = %+v", included)
					}
					result := purgeExecute(t, f, request)
					if result.UniqueObjectsRemoved != 0 || result.UniqueMediaItemsRemoved != 1 || len(result.Errors) != 0 {
						t.Fatalf("media-only execution = %+v", result)
					}
					for _, id := range []string{"target-root", "other-root"} {
						if _, err := f.store.Notes().Get(context.Background(), id); err != nil {
							t.Fatalf("media-only changed logical record %s: %v", id, err)
						}
					}
					if _, err := f.store.Media().Get(context.Background(), shared.CID); !errors.Is(err, repository.ErrNotFound) {
						t.Fatalf("explicit shared media was not removed: %v", err)
					}
					retry := purgeExecute(t, f, request)
					if retry.UniqueObjectsRemoved != 0 || retry.UniqueMediaItemsRemoved != 0 || len(retry.Errors) != 0 {
						t.Fatalf("repeated scoped media purge counted absent media again: %+v", retry)
					}
					if _, err := f.store.Media().Get(context.Background(), pinned.CID); err != nil {
						t.Fatalf("media-only broad scope removed pinned media: %v", err)
					}
				case storagepublic.PurgePartBoth:
					if preview.UniqueObjectCount != 1 || preview.UniqueMediaItemCount != 0 || preview.SharedMediaItemCount != 1 || len(preview.ProtectedExclusions) < 2 {
						t.Fatalf("combined preview lost shared/protected effects: %+v", preview)
					}
					defaultRequest := request
					defaultRequest.Part = ""
					defaultPreview := purgePreview(t, f, defaultRequest)
					if defaultPreview.Part != storagepublic.PurgePartBoth || defaultPreview.UniqueObjectCount != preview.UniqueObjectCount || defaultPreview.UniqueMediaItemCount != preview.UniqueMediaItemCount {
						t.Fatalf("omitted part changed combined behavior: explicit %+v default %+v", preview, defaultPreview)
					}
					request.IncludeSharedMedia = true
					request.DeletePinnedMedia = true
					result := purgeExecute(t, f, request)
					if result.UniqueObjectsRemoved != 1 || result.UniqueMediaItemsRemoved != 0 || len(result.Errors) != 0 {
						t.Fatalf("combined execution crossed surviving-reference/pin protection: %+v", result)
					}
					for _, held := range []media.PutResponse{shared, pinned} {
						if _, err := f.store.Media().Get(context.Background(), held.CID); err != nil {
							t.Fatalf("combined purge deleted protected or still-referenced media: %v", err)
						}
					}
				}
			})
		}
	}
}

func TestPurgeTimelineWikiAndForeignSocialEvidenceScopes(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	f.saveNote("timeline-root", "alice", 1, []string{"category"}, "")
	if err := f.store.Wiki().SaveRevision(context.Background(), repository.WikiRevision{ID: "foreign-revision", DTag: "article", AuthorPubkey: "alice", Title: "cached", Content: "foreign wiki", CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Ratings().Save(context.Background(), repository.Rating{PostID: "timeline-root", RaterPubkey: "bob", AuthorPubkey: "alice", Agreement: 1, Quality: 0.5, CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}
	timeline := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeTimeline})
	if timeline.UniqueObjectCount != 1 || timeline.Objects[0].ObjectID != "note:kind-1:timeline-root" {
		t.Fatalf("timeline preview mixed categories: %+v", timeline)
	}
	if result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeTimeline}); result.UniqueObjectsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("timeline execution = %+v", result)
	}
	if _, err := f.store.Ratings().Get(context.Background(), "timeline-root", "bob"); err != nil {
		t.Fatalf("timeline root deletion cascaded foreign evidence: %v", err)
	}
	wiki := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeWiki})
	if wiki.UniqueObjectCount != 1 || wiki.Objects[0].ObjectID != "wiki:revision:foreign-revision" {
		t.Fatalf("wiki preview mixed categories: %+v", wiki)
	}
	if result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeWiki}); result.UniqueObjectsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("wiki execution = %+v", result)
	}
	evidence := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeForeignSocialEvidence})
	if evidence.UniqueObjectCount != 1 {
		t.Fatalf("foreign social evidence preview = %+v", evidence)
	}
	if result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeForeignSocialEvidence}); result.UniqueObjectsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("foreign social evidence execution = %+v", result)
	}
}

func TestPurgeAuthorshipProtectedAnnotationsAndOrphanSurvival(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	self := f.id.Signer.Pubkey()
	f.saveNote("alice-root", "alice", 1, []string{"topic"}, "")
	f.saveNote("foreign-comment", "carol", 1111, []string{"topic"}, "alice-root")
	if err := f.store.Ratings().Save(context.Background(), repository.Rating{PostID: "alice-root", RaterPubkey: "bob", AuthorPubkey: "alice", Agreement: 1, Quality: 0.8, CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Notes().SaveLabel(context.Background(), repository.PostLabel{PostID: "alice-root", LabelerPubkey: "bob", Namespace: "annotation", Value: "evidence", CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}

	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "alice"})
	if result.UniqueObjectsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("author purge = %+v", result)
	}
	if _, err := f.store.Notes().Get(context.Background(), "foreign-comment"); err != nil {
		t.Fatalf("Carol's annotation about Alice is not Alice's bucket: %v", err)
	}
	if _, err := f.store.Ratings().Get(context.Background(), "alice-root", "bob"); err != nil {
		t.Fatalf("foreign rating must survive as bounded orphan evidence: %v", err)
	}
	labels, err := f.store.Notes().ListLabelsForPosts(context.Background(), []string{"alice-root"})
	if err != nil || len(labels) != 1 {
		t.Fatalf("foreign annotation did not survive root purge: %v %+v", err, labels)
	}
	var orphans storagepublic.OrphansResponse
	f.call("storage", "orphans", storagepublic.ReadRequest{}, &orphans)
	if len(orphans.Rows) < 3 {
		t.Fatalf("orphan annotations are not explicit missing-root evidence: %+v", orphans.Rows)
	}
	for _, row := range orphans.Rows {
		if !row.MissingRoot || row.NetworkState != "unknown" {
			t.Fatalf("orphan masquerades as held/verified network evidence: %+v", row)
		}
	}

	f.saveNote("own-dependency-root", "alice", 1, []string{"topic"}, "")
	if err := f.store.Ratings().Save(context.Background(), repository.Rating{PostID: "own-dependency-root", RaterPubkey: self, AuthorPubkey: "alice", Agreement: 1, Quality: 1, CreatedAt: 101}); err != nil {
		t.Fatal(err)
	}
	f.saveNote("own-dispute-root", "alice", 1, []string{"topic"}, "")
	if err := f.store.Disputes().Save(context.Background(), repository.TagDispute{PostID: "own-dispute-root", Tag: "topic", DisputerPubkey: self, Status: repository.DisputePending, CreatedAt: 101}); err != nil {
		t.Fatal(err)
	}
	ownPreview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "alice"})
	if ownPreview.UniqueObjectCount != 0 || len(ownPreview.ProtectedExclusions) == 0 {
		t.Fatalf("own annotation's dependency root was not protected in preview: %+v", ownPreview)
	}
	ownResult := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "alice"})
	if ownResult.UniqueObjectsRemoved != 0 {
		t.Fatalf("protected dependency root was deleted: %+v", ownResult)
	}
	if _, err := f.store.Ratings().Get(context.Background(), "own-dependency-root", self); err != nil {
		t.Fatalf("own protected annotation was lost: %v", err)
	}
	if _, err := f.store.Disputes().Get(context.Background(), "own-dispute-root", "topic", self); err != nil {
		t.Fatalf("own tag-repair dependency was lost: %v", err)
	}

	f.saveNote("own-root", self, 1, []string{"topic"}, "")
	selfPreview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeAllRefetchable})
	for _, object := range selfPreview.Objects {
		if object.Author == self || object.Kind == "dm" {
			t.Fatalf("own/private object was eligible: %+v", object)
		}
	}
	if len(selfPreview.ProtectedExclusions) == 0 {
		t.Fatal("preview omitted protected classes")
	}

	annotationPurge := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopePerson, Pubkey: "bob"})
	if annotationPurge.UniqueObjectsRemoved != 2 {
		t.Fatalf("annotation's own author/category scope did not remove exactly its rows: %+v", annotationPurge)
	}
	if _, err := f.store.Notes().Get(context.Background(), "own-dependency-root"); err != nil {
		t.Fatalf("annotation author purge removed the target root: %v", err)
	}
}

func TestPurgeDedicatedMediaSharedAndPinnedTargetedRules(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	item := f.putMedia("dedicated-input", "dedicated-payload")
	unpinPurgeFixture(t, f, item.CID)
	f.attach("root-a", "alice", []string{"a"}, item)
	f.attach("root-b", "bob", []string{"b"}, item)

	sharedExcluded := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMedia, CID: item.CID})
	if sharedExcluded.UniqueMediaItemCount != 0 || sharedExcluded.SharedMediaItemCount != 1 || len(sharedExcluded.ProtectedExclusions) == 0 {
		t.Fatalf("shared media exclusion preview = %+v", sharedExcluded)
	}
	included := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMedia, IncludeSharedMedia: true})
	if included.UniqueMediaItemCount != 1 {
		t.Fatalf("dedicated media scope did not explicitly include shared media: %+v", included)
	}
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMedia, IncludeSharedMedia: true})
	if result.UniqueMediaItemsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("dedicated shared media purge = %+v", result)
	}

	pinned := f.putMedia("pinned-input", "pinned-payload")
	var pinResponse struct{}
	f.call("media", "pin", map[string]string{"cid": pinned.CID}, &pinResponse)
	pinnedPreview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMediaItem, CID: pinned.CID})
	if pinnedPreview.UniqueMediaItemCount != 0 || len(pinnedPreview.ProtectedExclusions) == 0 {
		t.Fatalf("pinned media was eligible or its protection was hidden: %+v", pinnedPreview)
	}
	broad := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeAllRefetchable, DeletePinnedMedia: true})
	if broad.UniqueMediaItemsRemoved != 0 {
		t.Fatalf("broad purge bypassed pin protection: %+v", broad)
	}
	if _, err := f.store.Media().Get(context.Background(), pinned.CID); err != nil {
		t.Fatalf("broad purge deleted pinned media: %v", err)
	}
	targeted := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMediaItem, CID: pinned.CID, DeletePinnedMedia: true, IncludeSharedMedia: true})
	if targeted.UniqueMediaItemsRemoved != 1 || len(targeted.Errors) != 0 {
		t.Fatalf("explicit targeted pinned deletion = %+v", targeted)
	}
}

func TestPurgeMediaPreservesChunksReferencedByRemainingManifest(t *testing.T) {
	dir := t.TempDir()
	f := newAccountingFixture(t, filepath.Join(dir, "active.sqlite"), dir, nil)
	blockSize := int(chunker.DefaultBlockSize)
	common := strings.Repeat("x", blockSize)
	first := f.putMedia("first-chunked", common+strings.Repeat("a", blockSize))
	second := f.putMedia("second-chunked", common+strings.Repeat("b", blockSize))
	for _, item := range []media.PutResponse{first, second} {
		unpinPurgeFixture(t, f, item.CID)
		if _, err := f.media.Chunks().Manifest(context.Background(), item.SHA256, item.CID); err != nil {
			t.Fatalf("create retained chunk manifest: %v", err)
		}
	}
	readManifest := func(root string) media.ChunkManifest {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(dir, "media", "chunks", root, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		var manifest media.ChunkManifest
		if err := json.Unmarshal(body, &manifest); err != nil {
			t.Fatal(err)
		}
		return manifest
	}
	firstManifest := readManifest(first.CID)
	secondManifest := readManifest(second.CID)
	if len(firstManifest.Pieces) < 2 || len(secondManifest.Pieces) < 2 || firstManifest.Pieces[0].CID != secondManifest.Pieces[0].CID {
		t.Fatalf("independent fixture did not create a shared chunk: %+v %+v", firstManifest, secondManifest)
	}
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMediaItem, CID: first.CID, IncludeSharedMedia: true})
	if result.UniqueMediaItemsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("chunked media purge = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "media", "chunks", second.CID, "manifest.json")); err != nil {
		t.Fatalf("remaining valid manifest was deleted: %v", err)
	}
	for _, piece := range secondManifest.Pieces {
		if _, err := os.Stat(filepath.Join(dir, "media", "blocks", piece.CID)); err != nil {
			t.Fatalf("remaining manifest's chunk %s was deleted: %v", piece.CID, err)
		}
	}
	if _, err := f.store.Media().Get(context.Background(), second.CID); err != nil {
		t.Fatalf("remaining media catalog row was deleted: %v", err)
	}
}

func TestPurgeParallelCallsHaveOneWinnerAndMeasuredPhysicalResults(t *testing.T) {
	dir := t.TempDir()
	f := newAccountingFixture(t, filepath.Join(dir, "active.sqlite"), dir, nil)
	for i := range 20 {
		f.saveNote(fmt.Sprintf("parallel-%02d", i), "alice", 1, []string{"parallel"}, strings.Repeat("root", 1))
	}
	request := storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "parallel"}
	const callers = 6
	responses := make([]storagepublic.PurgeExecuteResponse, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload, _ := json.Marshal(request)
			raw, err := f.engine.Handle(context.Background(), "storage", "purgeExecute", payload)
			errs[i] = err
			if err == nil {
				errs[i] = json.Unmarshal(raw, &responses[i])
			}
		}(i)
	}
	wg.Wait()
	var removed int64
	for i := range responses {
		if errs[i] != nil {
			t.Fatalf("parallel call %d: %v", i, errs[i])
		}
		if len(responses[i].Errors) != 0 {
			t.Fatalf("parallel response %d: %+v", i, responses[i].Errors)
		}
		removed += responses[i].UniqueObjectsRemoved
		if responses[i].PhysicalBefore.TotalBytes.Bytes == nil || responses[i].PhysicalAfter.TotalBytes.Bytes == nil {
			t.Fatalf("parallel response %d lacks actual before/after measurements: %+v", i, responses[i])
		}
	}
	if removed != 20 {
		t.Fatalf("parallel idempotent winners = %d, want 20", removed)
	}
}

func TestPurgePreservesCuratedNetworkStateAndAllowsOrdinaryRefetch(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	self := f.id.Signer.Pubkey()
	if err := f.store.Follows().ReplaceAll(context.Background(), self, []string{"alice"}, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Notes().BlockTag(context.Background(), "blocked"); err != nil {
		t.Fatal(err)
	}
	f.saveNote("refetchable", "alice", 1, []string{"subscribed"}, "")
	if interests, ok := any(f.store).(interface {
		Retention() repository.RetentionRepository
	}); ok {
		if err := interests.Retention().ReplaceExactTagInterests(context.Background(), []string{"subscribed"}, 100); err != nil {
			t.Fatal(err)
		}
	}
	preview := purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "subscribed"})
	if preview.LikelyRefetchObjectCount != 1 || preview.RediscoveryGuaranteed {
		t.Fatalf("interest-based refetch signal = %+v", preview)
	}
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "subscribed"})
	if result.RediscoveryGuaranteed || len(result.Errors) != 0 {
		t.Fatalf("refetch semantics = %+v", result)
	}
	follows, err := f.store.Follows().List(context.Background(), self)
	if err != nil || len(follows) != 1 || follows[0] != "alice" {
		t.Fatalf("purge unfollowed an interest: %v %+v", err, follows)
	}
	blocked, err := f.store.Notes().ListBlockedTags(context.Background())
	if err != nil || len(blocked) != 1 || blocked[0] != "blocked" {
		t.Fatalf("purge changed moderation state: %v %+v", err, blocked)
	}
	f.saveNote("refetchable", "alice", 1, []string{"subscribed"}, "")
	if _, err := f.store.Notes().Get(context.Background(), "refetchable"); err != nil {
		t.Fatalf("ordinary re-ingestion/refetch was prevented: %v", err)
	}
}

func TestPurgeAllProtectsReadDiscoveryAliasOwnWikiSettingsAndCuratedEvidence(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	self := f.id.Signer.Pubkey()
	f.saveNote("read-root", "alice", 1, []string{"cache"}, "")
	if _, err := f.store.PostReads().MarkRead(context.Background(), []string{"read-root"}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Notes().SaveDiscoveryNote(context.Background(), network.Note{ID: "discovery-root", Author: social.Contact{Node: social.NewNode("alice", "")}, Kind: 1, Content: "explicitly retrieved navigation state", Timestamp: time.Unix(101, 0), Tags: []string{"cache"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Wiki().SaveRevision(context.Background(), repository.WikiRevision{ID: "own-revision", DTag: "owned", AuthorPubkey: self, Title: "protected", Content: "own authored history", CreatedAt: 101}); err != nil {
		t.Fatal(err)
	}
	for _, choice := range []string{"accepted", "dismissed"} {
		declaration := repository.TagAlias{EventID: "choice-" + choice, TagA: "a" + choice, TagB: "b" + choice, DeclarerPubkey: "alice", CreatedAt: 101, PublicationStatus: "received"}
		if err := f.store.Ratings().SaveAliasDeclaration(context.Background(), declaration); err != nil {
			t.Fatal(err)
		}
		if err := f.store.Ratings().SetAliasLocalState(context.Background(), declaration.EventID, choice); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.Settings().Save(context.Background(), "retention.test", "private-setting-value"); err != nil {
		t.Fatal(err)
	}
	f.saveNote("eligible", "bob", 1, []string{"cache"}, "")
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeAllRefetchable})
	if result.UniqueObjectsRemoved != 1 || len(result.Errors) != 0 {
		t.Fatalf("all-cache protected purge = %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-setting-value") || strings.Contains(string(encoded), f.dir) {
		t.Fatalf("purge exposed protected payload or private path: %s", encoded)
	}
	for _, id := range []string{"read-root", "discovery-root"} {
		if _, err := f.store.Notes().Get(context.Background(), id); err != nil {
			t.Fatalf("read/navigation dependency %s was purged: %v", id, err)
		}
	}
	if _, err := f.store.Wiki().GetRevision(context.Background(), "own-revision"); err != nil {
		t.Fatalf("own wiki history was purged: %v", err)
	}
	for _, choice := range []string{"accepted", "dismissed"} {
		if _, err := f.store.Ratings().AliasDeclaration(context.Background(), "choice-"+choice); err != nil {
			t.Fatalf("protected %s alias evidence was purged: %v", choice, err)
		}
	}
	value, err := f.store.Settings().Get(context.Background(), "retention.test")
	if err != nil || value != "private-setting-value" {
		t.Fatalf("settings were changed by cache purge: %v %q", err, value)
	}
}

func TestPurgeAllClearsRebuildableDerivedArtifacts(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	f.saveNote("derived-root", "alice", 1, []string{"derived"}, "")
	if err := f.store.Notes().SaveEmbedding(context.Background(), "derived-root", []float32{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	for _, rater := range []string{"bob", "carol"} {
		if err := f.store.Ratings().Save(context.Background(), repository.Rating{PostID: "derived-root", RaterPubkey: rater, AuthorPubkey: "alice", Agreement: 1, Quality: 0.5, CreatedAt: 100}); err != nil {
			t.Fatal(err)
		}
	}
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeAllRefetchable})
	if result.UniqueObjectsRemoved != 3 || len(result.Errors) != 0 {
		t.Fatalf("all-cache derived purge = %+v", result)
	}
	var rebuildable storagepublic.RebuildableResponse
	f.call("storage", "rebuildable", storagepublic.ReadRequest{}, &rebuildable)
	for _, row := range rebuildable.Rows {
		if row.ObjectCount != 0 {
			t.Fatalf("rebuildable artifact survived all-cache purge: %+v", row)
		}
	}
}

func TestPurgePermissionFailureIsPartialMeasuredAndPathFree(t *testing.T) {
	dir := t.TempDir()
	f := newAccountingFixture(t, filepath.Join(dir, "active.sqlite"), dir, nil)
	item := f.putMedia("permission-input", "permission-payload")
	unpinPurgeFixture(t, f, item.CID)
	blob, err := f.store.Media().Get(context.Background(), item.CID)
	if err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		f.media.SetPurgeFileRemover(func(path string) error {
			return &os.PathError{Op: "remove", Path: path, Err: os.ErrPermission}
		})
		t.Cleanup(func() { f.media.SetPurgeFileRemover(nil) })
	} else {
		if err := os.Chmod(filepath.Dir(blob.DataPath), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(blob.DataPath), 0o700) })
	}
	result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeMediaItem, CID: item.CID, IncludeSharedMedia: true})
	if !result.Partial || len(result.Errors) == 0 || result.Errors[0].Code != "permission-denied" {
		t.Fatalf("permission failure was flattened or misclassified: %+v", result)
	}
	if result.PhysicalAfter.TotalBytes.Bytes == nil {
		t.Fatal("partial failure did not return actual post-operation measurements")
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), dir) || strings.Contains(string(encoded), blob.DataPath) {
		t.Fatalf("failure disclosed a private path: %s", encoded)
	}
}
