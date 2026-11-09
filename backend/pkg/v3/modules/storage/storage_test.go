//go:build !js

package storage_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type accountingFixture struct {
	t       *testing.T
	id      *identity.Identity
	store   *sqlstore.SQLStore
	engine  *engine.Engine
	media   *media.Media
	storage *storagepublic.Storage
	dir     string
	now     time.Time
}

func newAccountingFixture(t *testing.T, dsn string, dataDir string, resolver storagepublic.TagGroupResolver) *accountingFixture {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mediaModule := &media.Media{}
	storageModule := &storagepublic.Storage{}
	if resolver != nil {
		storageModule.SetTagGroupResolver(resolver)
	}
	mediaInfo := mediaModule.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaModule }
	storageInfo := storageModule.HyfaeModule()
	storageInfo.New = func() module.Module { return storageModule }
	fixture := &accountingFixture{t: t, id: id, store: store, media: mediaModule, storage: storageModule, dir: dataDir, now: time.Unix(1000, 0)}
	e, err := engine.New(map[string]module.ModuleInfo{"media": mediaInfo, "storage": storageInfo},
		engine.WithSigner(id.Signer), engine.WithStore(store), engine.WithDataDir(dataDir),
		engine.WithNow(func() time.Time { return fixture.now }))
	if err != nil {
		t.Fatal(err)
	}
	fixture.engine = e
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return fixture
}

func (f *accountingFixture) call(moduleID, operation string, request, response any) []byte {
	f.t.Helper()
	payload, err := json.Marshal(request)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := f.engine.Handle(context.Background(), moduleID, operation, payload)
	if err != nil {
		f.t.Fatalf("%s.%s: %v", moduleID, operation, err)
	}
	if response != nil {
		if err := json.Unmarshal(out, response); err != nil {
			f.t.Fatalf("decode %s.%s: %v", moduleID, operation, err)
		}
	}
	return out
}

func (f *accountingFixture) saveNote(id, author string, kind int, tags []string, root string) {
	f.t.Helper()
	note := network.Note{ID: id, Kind: kind, Content: "content-" + id, Timestamp: time.Unix(100, 0), Author: social.Contact{Node: social.NewNode(author, "")}, Tags: tags}
	if root != "" {
		note.ReplyTo = &network.NoteRef{ID: root, Root: root}
	}
	if err := f.store.Notes().Save(context.Background(), note); err != nil {
		f.t.Fatalf("save %s: %v", id, err)
	}
}

func (f *accountingFixture) putMedia(name, content string) media.PutResponse {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
	var put media.PutResponse
	f.call("media", "put", media.PutRequest{FilePath: path}, &put)
	return put
}

func (f *accountingFixture) attach(eventID, author string, tags []string, attachments ...media.PutResponse) {
	f.t.Helper()
	event := &nostr.Event{ID: eventID, PubKey: author, Kind: 1, CreatedAt: nostr.Timestamp(100), Tags: nostr.Tags{}}
	for _, tag := range tags {
		event.Tags = append(event.Tags, nostr.Tag{"t", tag})
	}
	for _, attachment := range attachments {
		event.Tags = append(event.Tags, network.MediaToImetaTag(network.MediaAttachment{SHA256: attachment.SHA256, CID: attachment.CID}))
	}
	if err := f.media.Subscriptions()[0].Handle(module.NewContext(module.ContextParams{Parent: context.Background(), Store: f.store}), event); err != nil {
		f.t.Fatal(err)
	}
}

func person(response storagepublic.PeopleResponse, pubkey string) storagepublic.PersonUsage {
	for _, row := range response.People {
		if row.Pubkey == pubkey {
			return row
		}
	}
	return storagepublic.PersonUsage{}
}

func tag(response storagepublic.TagsResponse, id string) storagepublic.TagUsage {
	for _, row := range response.Tags {
		if row.GroupID == id {
			return row
		}
	}
	return storagepublic.TagUsage{}
}

func category(response storagepublic.CategoriesResponse, id string) storagepublic.CategoryUsage {
	for _, row := range response.Categories {
		if row.Category == id {
			return row
		}
	}
	return storagepublic.CategoryUsage{}
}

func TestStoragePublicOperations_AuthorshipTagsMediaProtectionAndOrphans(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	self := f.id.Signer.Pubkey()
	f.saveNote("self-post", self, 1, []string{"alpha", "beta"}, "")
	if err := f.store.Notes().SaveEmbedding(context.Background(), "self-post", []float32{0.1, 0.2}); err != nil {
		t.Fatal(err)
	}
	f.saveNote("foreign-post-social", "bob", 1, []string{"beta", "gamma"}, "")
	f.saveNote("bob-comment-about-alice", "bob", 1111, []string{"alpha"}, "self-post")
	first := f.putMedia("first-source.bin", "first-media-payload")
	second := f.putMedia("second-source.bin", "second-media-payload-longer")
	f.saveNote("bob-wrapper-one", "bob", 1, []string{"alpha", "beta"}, "")
	f.attach("bob-wrapper-one", "bob", []string{"alpha", "beta"}, first, second)
	f.attach("bob-wrapper-two", "bob", []string{"gamma"}, first)
	// Durable attachment attribution survives wrapping-note removal. No FK is
	// allowed to turn this bookkeeping into a claim that Bob uploaded the bytes.
	if err := f.store.Notes().Delete(context.Background(), "bob-wrapper-one"); err != nil {
		t.Fatal(err)
	}
	f.now = time.Unix(2345, 0)
	var local media.GetResponse
	f.call("media", "get", media.GetRequest{CID: first.CID}, &local)

	var summary storagepublic.SummaryResponse
	summaryJSON := f.call("storage", "summary", map[string]string{"account": "another-account-must-be-ignored", "path": "/must/not/be/opened"}, &summary)
	if summary.Logical.UniqueObjectCount != 3 {
		t.Fatalf("unique logical objects = %d, want 3", summary.Logical.UniqueObjectCount)
	}
	if summary.Logical.ProtectedObjectCount != 1 || summary.Logical.RefetchableObjectCount != 2 {
		t.Fatalf("protected/refetchable = %d/%d, want 1/2", summary.Logical.ProtectedObjectCount, summary.Logical.RefetchableObjectCount)
	}
	if summary.Logical.UniqueMediaCount != 2 || summary.Logical.PinnedMediaCount != 2 {
		t.Fatalf("media totals = unique %d pinned %d, want 2/2", summary.Logical.UniqueMediaCount, summary.Logical.PinnedMediaCount)
	}
	if summary.Physical.Media.PayloadBytes.Bytes == nil || *summary.Physical.Media.PayloadBytes.Bytes != int64(len("first-media-payload")+len("second-media-payload-longer")) {
		t.Fatalf("actual media bytes = %+v", summary.Physical.Media.PayloadBytes)
	}
	if summary.Physical.Database.FileBytes.Bytes != nil || summary.Physical.Database.FileBytes.State != repository.MeasurementUnavailable {
		t.Fatalf("in-memory database file must be unavailable, got %+v", summary.Physical.Database.FileBytes)
	}

	var people storagepublic.PeopleResponse
	peopleJSON := f.call("storage", "people", storagepublic.ReadRequest{}, &people)
	if !people.NonAdditive {
		t.Fatal("person attribution must be marked non-additive")
	}
	if got := person(people, self); got.Usage.UniqueObjectCount != 1 || got.Usage.UniqueMediaCount != 0 {
		t.Fatalf("self row = %+v, own author only; pin is not authorship", got)
	}
	if got := person(people, "bob"); got.Usage.UniqueObjectCount != 2 || got.Usage.UniqueMediaCount != 2 {
		t.Fatalf("bob row = %+v, want two authored notes and two unique attached media", got)
	}
	aliceTargetOnly := person(people, "alice-target-never-authored")
	if aliceTargetOnly.Usage.UniqueObjectCount != 0 {
		t.Fatal("targeting must not create an authorship bucket")
	}

	var tags storagepublic.TagsResponse
	f.call("storage", "tags", storagepublic.ReadRequest{}, &tags)
	if got := tag(tags, "exact:alpha"); got.Usage.UniqueObjectCount != 2 || got.Usage.UniqueMediaCount != 2 {
		t.Fatalf("alpha = %+v, want two notes/two media", got)
	}
	if got := tag(tags, "exact:beta"); got.Usage.UniqueObjectCount != 2 || got.Usage.UniqueMediaCount != 2 {
		t.Fatalf("beta = %+v, want two notes/two media", got)
	}
	if got := tag(tags, "exact:gamma"); got.Usage.UniqueObjectCount != 1 || got.Usage.UniqueMediaCount != 1 {
		t.Fatalf("gamma = %+v, want one note/one media", got)
	}

	var categories storagepublic.CategoriesResponse
	f.call("storage", "categories", storagepublic.ReadRequest{}, &categories)
	if got := category(categories, "timeline"); got.Usage.UniqueObjectCount != 3 {
		t.Fatalf("timeline = %+v", got)
	}
	if got := category(categories, "media"); got.Usage.UniqueMediaCount != 2 {
		t.Fatalf("media category = %+v", got)
	}

	var inventory storagepublic.MediaListResponse
	f.call("storage", "media", storagepublic.MediaListRequest{Limit: 1}, &inventory)
	if inventory.TotalCount != 2 || len(inventory.Items) != 1 {
		t.Fatalf("page returned %d/%d items, total must not be page count", len(inventory.Items), inventory.TotalCount)
	}
	if inventory.Items[0].LastAccessUnix != 2345 || !inventory.Items[0].Pinned || inventory.Items[0].Protection != "protected-explicit-retention-pin" {
		t.Fatalf("media access/pin semantics = %+v", inventory.Items[0])
	}
	if len(inventory.Items[0].Attributions) != 2 {
		t.Fatalf("durable multi-reference attribution = %+v", inventory.Items[0].Attributions)
	}
	var stats media.StatsResponse
	f.call("media", "stats", media.StatsRequest{}, &stats)
	if stats.TotalCount != 2 || stats.LatestLastAccessUnix != 2345 || stats.TotalBytes != int64(len("first-media-payload")+len("second-media-payload-longer")) {
		t.Fatalf("real complete stats = %+v", stats)
	}

	var rebuildable storagepublic.RebuildableResponse
	f.call("storage", "rebuildable", storagepublic.ReadRequest{}, &rebuildable)
	foundEmbedding := false
	for _, row := range rebuildable.Rows {
		if row.Kind == "note-embeddings" {
			foundEmbedding = row.ObjectCount == 1 && row.LogicalBytes != nil && row.PhysicalBytes.State == repository.MeasurementUnavailable
		}
	}
	if !foundEmbedding {
		t.Fatalf("rebuildable logical/shared-page semantics = %+v", rebuildable.Rows)
	}

	var protected storagepublic.ProtectedResponse
	f.call("storage", "protected", storagepublic.ReadRequest{}, &protected)
	foundPinned := false
	for _, row := range protected.Rows {
		if row.Kind == "pinned-media" {
			foundPinned = row.ObjectCount == 2 && row.PhysicalBytes.Bytes != nil
		}
	}
	if !foundPinned {
		t.Fatalf("protected pinned inventory = %+v", protected.Rows)
	}
	var orphans storagepublic.OrphansResponse
	var noOrphans storagepublic.OrphansResponse
	f.call("storage", "orphans", storagepublic.ReadRequest{}, &noOrphans)
	// Add the orphan after the held-root tests above to keep expected counts
	// independent from annotation behavior.
	if err := f.store.Notes().SaveLabel(context.Background(), repository.PostLabel{PostID: "absent-post", LabelerPubkey: "bob", Namespace: "annotation", Value: "orphan", Reason: "not network proof", CreatedAt: 102}); err != nil {
		t.Fatal(err)
	}
	f.call("storage", "orphans", storagepublic.ReadRequest{}, &orphans)
	if len(orphans.Rows) != 1 || !orphans.Rows[0].MissingRoot || orphans.Rows[0].NetworkState != "unknown" {
		t.Fatalf("missing-root status = %+v", orphans.Rows)
	}

	secret := "never-disclose-private-key-or-path"
	for _, raw := range [][]byte{summaryJSON, peopleJSON} {
		text := string(raw)
		if strings.Contains(text, f.dir) || strings.Contains(text, secret) || strings.Contains(text, ".bin") || strings.Contains(text, "DataPath") {
			t.Fatalf("public response disclosed path/secret: %s", text)
		}
	}
}

type acceptedTestResolver struct{}

func (acceptedTestResolver) ResolveTagGroup(exact string) storagepublic.TagScope {
	if exact == "alpha" || exact == "beta" {
		return storagepublic.TagScope{GroupID: "accepted:one", GroupKind: "accepted-alias-group", ExactTags: []string{"alpha", "beta"}}
	}
	return storagepublic.LiteralTagResolver{}.ResolveTagGroup(exact)
}

func TestStorageTagResolver_DeduplicatesMultiMemberObjects(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), acceptedTestResolver{})
	f.saveNote("multi-member", "bob", 1, []string{"alpha", "beta"}, "")
	var response storagepublic.TagsResponse
	f.call("storage", "tags", storagepublic.ReadRequest{}, &response)
	if got := tag(response, "accepted:one"); got.Usage.UniqueObjectCount != 1 || got.GroupKind != "accepted-alias-group" {
		t.Fatalf("accepted resolver seam changed dedup/counting: %+v", got)
	}
}

func TestStoragePublicOperations_AliasChoiceProtectsForeignEvidence(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	declaration := repository.TagAlias{EventID: "foreign-alias-event", TagA: "alpha", TagB: "beta", DeclarerPubkey: "bob", CreatedAt: 100, PublicationStatus: "received"}
	if err := f.store.Ratings().SaveAliasDeclaration(context.Background(), declaration); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Ratings().SetAliasLocalState(context.Background(), declaration.EventID, "accepted"); err != nil {
		t.Fatal(err)
	}
	var summary storagepublic.SummaryResponse
	f.call("storage", "summary", storagepublic.ReadRequest{}, &summary)
	if summary.Logical.UniqueObjectCount != 1 || summary.Logical.ProtectedObjectCount != 1 || summary.Logical.RefetchableObjectCount != 0 {
		t.Fatalf("accepted foreign evidence protection = %+v", summary.Logical)
	}
	var protected storagepublic.ProtectedResponse
	f.call("storage", "protected", storagepublic.ReadRequest{}, &protected)
	foundChoice, foundEvidence := false, false
	for _, row := range protected.Rows {
		if row.Kind == "curated:alias-local-state" && row.ObjectCount == 1 {
			foundChoice = true
		}
		if row.Kind == "protected-record:declaration:alias" && row.ObjectCount == 1 {
			foundEvidence = true
		}
	}
	if !foundChoice || !foundEvidence {
		t.Fatalf("protected alias inventory = %+v", protected.Rows)
	}
}

func TestStoragePublicOperations_ActiveAccountIsolation(t *testing.T) {
	alice := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	bob := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	alice.saveNote("alice-private-record", alice.id.Signer.Pubkey(), 1, []string{"alice-only"}, "")
	bob.saveNote("bob-record", bob.id.Signer.Pubkey(), 1, []string{"bob-only"}, "")
	var aliceSummary, bobSummary storagepublic.SummaryResponse
	alice.call("storage", "summary", storagepublic.ReadRequest{}, &aliceSummary)
	bob.call("storage", "summary", map[string]string{"accountPubkey": alice.id.Signer.Pubkey()}, &bobSummary)
	if aliceSummary.Logical.UniqueObjectCount != 1 || bobSummary.Logical.UniqueObjectCount != 1 {
		t.Fatalf("isolation counts = %d/%d", aliceSummary.Logical.UniqueObjectCount, bobSummary.Logical.UniqueObjectCount)
	}
	var bobTags storagepublic.TagsResponse
	bob.call("storage", "tags", storagepublic.ReadRequest{}, &bobTags)
	if len(bobTags.Tags) != 1 || bobTags.Tags[0].GroupID != "exact:bob-only" {
		t.Fatalf("cross-account data leaked through ignored account selector: %+v", bobTags.Tags)
	}
}

func TestStoragePublicOperations_RealFilesMatchIndependentMeasurementsAndMutations(t *testing.T) {
	dir := t.TempDir()
	databasePath := filepath.Join(dir, "active.sqlite")
	f := newAccountingFixture(t, databasePath, dir, nil)
	self := f.id.Signer.Pubkey()
	slot := self
	if len(slot) > 8 {
		slot = slot[:8]
	}
	if err := os.MkdirAll(filepath.Join(dir, slot), 0o700); err != nil {
		t.Fatal(err)
	}
	secret := "TOP-SECRET-SEALED-ACCOUNT-CONTENTS"
	if err := os.WriteFile(filepath.Join(dir, slot, "identity.sealed.json"), []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, slot, "slot.json"), []byte(`{"label":"active account"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unrelated-account-media"), []byte("other account bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	var before storagepublic.SummaryResponse
	f.call("storage", "summary", storagepublic.ReadRequest{}, &before)
	if before.Physical.Database.FileBytes.Bytes == nil {
		t.Fatalf("file-backed SQLite size unavailable: %+v", before.Physical.Database.FileBytes)
	}
	if stat, err := os.Stat(databasePath); err != nil || stat.Size() != *before.Physical.Database.FileBytes.Bytes {
		t.Fatalf("database stat = %v/%v, public = %+v", stat, err, before.Physical.Database.FileBytes)
	}
	if before.Physical.ProtectedFilesBytes.Bytes == nil || *before.Physical.ProtectedFilesBytes.Bytes != int64(len(secret)+len(`{"label":"active account"}`)) {
		t.Fatalf("protected custody bytes = %+v", before.Physical.ProtectedFilesBytes)
	}
	var protected storagepublic.ProtectedResponse
	rawProtected := f.call("storage", "protected", storagepublic.ReadRequest{}, &protected)
	if strings.Contains(string(rawProtected), secret) || strings.Contains(string(rawProtected), dir) {
		t.Fatalf("protected inventory leaked secret/path: %s", rawProtected)
	}

	connection, err := sql.Open("sqlite3", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	var independentPageSize, independentPageCount int64
	if err := connection.QueryRow(`PRAGMA page_size`).Scan(&independentPageSize); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(`PRAGMA page_count`).Scan(&independentPageCount); err != nil {
		t.Fatal(err)
	}
	if before.Physical.Database.PageSize.Value == nil || *before.Physical.Database.PageSize.Value != independentPageSize || before.Physical.Database.PageCount.Value == nil || *before.Physical.Database.PageCount.Value != independentPageCount {
		t.Fatalf("page measurements differ from independent PRAGMA: %+v", before.Physical.Database)
	}
	if before.Physical.Database.TempBytes.Bytes != nil || before.Physical.Database.TempBytes.State != repository.MeasurementUnavailable {
		t.Fatalf("temp files must not be fabricated as zero: %+v", before.Physical.Database.TempBytes)
	}
	beforePhysical := independentlyMeasuredDBFiles(t, databasePath)
	mediaCID := f.putMedia("real-media-input", "known real file payload").CID
	f.now = time.Unix(7777, 0)
	var got media.GetResponse
	f.call("media", "get", media.GetRequest{CID: mediaCID}, &got)
	for i := range 200 {
		f.saveNote(fmt.Sprintf("real-note-%03d", i), self, 1, []string{"real"}, "")
	}
	var after storagepublic.SummaryResponse
	f.call("storage", "summary", storagepublic.ReadRequest{}, &after)
	if after.Logical.UniqueObjectCount != 200 {
		t.Fatalf("independent logical mutation count = %d", after.Logical.UniqueObjectCount)
	}
	afterPhysical := independentlyMeasuredDBFiles(t, databasePath)
	if afterPhysical <= beforePhysical {
		t.Fatalf("actual DB/WAL bytes did not grow after known mutations: before %d after %d", beforePhysical, afterPhysical)
	}
	if after.Physical.Media.PayloadBytes.Bytes == nil || *after.Physical.Media.PayloadBytes.Bytes != int64(len("known real file payload")) {
		t.Fatalf("real media stat = %+v, want independent payload length", after.Physical.Media.PayloadBytes)
	}
	blob, err := f.store.Media().Get(context.Background(), mediaCID)
	if err != nil {
		t.Fatal(err)
	}
	if stat, err := os.Stat(blob.DataPath); err != nil || stat.Size() != *after.Physical.Media.PayloadBytes.Bytes {
		t.Fatalf("media os.Stat = %v/%v, public = %+v", stat, err, after.Physical.Media.PayloadBytes)
	}
	if blob.LastAccess != 7777 {
		t.Fatalf("last access = %d, want real Touch timestamp 7777", blob.LastAccess)
	}
	if after.Physical.Database.IndexPages.State == repository.MeasurementUnavailable && after.Physical.Database.IndexPages.Reason == "" {
		t.Fatal("unsupported dbstat must carry an explicit reason")
	}
}

func independentlyMeasuredDBFiles(t *testing.T, databasePath string) int64 {
	t.Helper()
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(databasePath + suffix)
		if err == nil {
			total += info.Size()
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return total
}
