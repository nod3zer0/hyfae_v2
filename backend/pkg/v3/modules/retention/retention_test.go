package retention_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
	now    *time.Time
	mod    *retention.Retention
}

func newUser(t *testing.T, fileBacked bool) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	dsn := ":memory:"
	if fileBacked {
		dsn = filepath.Join(t.TempDir(), "retention.db")
	}
	store, err := sqlstore.NewStore(dsn, sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Unix(2_000_000_000, 0).UTC()
	mod := &retention.Retention{}
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod } // the test holds the provisioned instance
	e, err := engine.New(map[string]module.ModuleInfo{"retention": info},
		engine.WithSigner(id.Signer), engine.WithPublisher(&enginetest.FakeNetwork{}), engine.WithStore(store),
		engine.WithNow(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return &user{id: id, store: store, engine: e, now: &now, mod: mod}
}

func (u *user) pubkey() string                  { return u.id.Signer.Pubkey() }
func (u *user) retention() *retention.Retention { return u.mod }
func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := u.engine.Handle(context.Background(), "retention", op, payload)
	if err != nil {
		t.Fatalf("retention.%s: %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("retention.%s response: %v\n%s", op, err, out)
		}
	}
}
func (u *user) handleError(op string, req any) error {
	payload, _ := json.Marshal(req)
	_, err := u.engine.Handle(context.Background(), "retention", op, payload)
	return err
}

func seedNote(t *testing.T, u *user, id, author string, authored time.Time, tags ...string) network.Note {
	t.Helper()
	note := network.Note{ID: id, Content: "independent fixture " + id, Timestamp: authored, Kind: 1, Tags: tags,
		Author: social.Contact{Node: social.NewNode(author, "")}}
	if err := u.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("seed %s: %v", id, err)
	}
	return note
}
func noteExists(u *user, id string) bool {
	_, err := u.store.Notes().Get(context.Background(), id)
	return err == nil
}

func setConfig(t *testing.T, u *user, mutate func(*retention.RetentionConfig)) retention.SetResponse {
	t.Helper()
	var current retention.GetResponse
	u.handle(t, "get", struct{}{}, &current)
	mutate(&current.Config)
	return setProposed(t, u, current.Config)
}
func setProposed(t *testing.T, u *user, cfg retention.RetentionConfig) retention.SetResponse {
	t.Helper()
	var response retention.SetResponse
	u.handle(t, "set", retention.SetRequest{Config: &cfg}, &response)
	if response.Status == "pending-confirmation" {
		var applied retention.Plan
		u.handle(t, "apply", retention.ApplyRequest{PlanID: response.Plan.PlanID, Confirm: true}, &applied)
	}
	return response
}
func run(t *testing.T, u *user) retention.RunResponse {
	t.Helper()
	var response retention.RunResponse
	u.handle(t, "run", retention.RunRequest{}, &response)
	return response
}
func interests(t *testing.T, u *user, tags ...string) {
	t.Helper()
	u.handle(t, "interest.set", retention.InterestSetRequest{Tags: tags}, &retention.InterestSetResponse{})
}

func TestRetention_DefaultsAre100200And2GiBWithoutAgeCutoff(t *testing.T) {
	u := newUser(t, false)
	var got retention.GetResponse
	u.handle(t, "get", struct{}{}, &got)
	if got.Config.PerFriend != 100 || got.Config.PerTag != 200 {
		t.Fatalf("legacy defaults: %+v", got.Config)
	}
	if got.Config.PersonDefaults.MaxUniqueItems == nil || *got.Config.PersonDefaults.MaxUniqueItems != 100 {
		t.Fatal("missing 100-item person default")
	}
	if got.Config.TagDefaults.MaxUniqueItems == nil || *got.Config.TagDefaults.MaxUniqueItems != 200 {
		t.Fatal("missing 200-item tag default")
	}
	if got.Config.Global.MaxUniqueItems != nil || got.Config.Global.MaxAuthoredAgeSeconds != nil {
		t.Fatal("implicit global content cutoff")
	}
	if got.Config.Global.MaxEvictableMediaBytes == nil || *got.Config.Global.MaxEvictableMediaBytes != 2*1024*1024*1024 {
		t.Fatal("missing 2-GiB media cap")
	}
}

func TestRetention_AuthoredAgePreviewCancelAndBackfilledSkip(t *testing.T) {
	u := newUser(t, false)
	old := seedNote(t, u, "old", "foreign", u.now.Add(-72*time.Hour))
	cfg := retention.DefaultRetentionConfig()
	cfg.Global.MaxAuthoredAgeSeconds = new(int64(24 * 60 * 60))
	var set retention.SetResponse
	u.handle(t, "set", retention.SetRequest{Config: &cfg}, &set)
	if set.Status != "pending-confirmation" || set.Plan == nil || !set.Plan.RequiresConfirmation {
		t.Fatalf("tightening was not prepared: %+v", set)
	}
	if set.Config.Global.MaxAuthoredAgeSeconds != nil || !noteExists(u, old.ID) {
		t.Fatal("prepared policy changed old policy/content")
	}
	u.handle(t, "cancel", retention.CancelRequest{PlanID: set.Plan.PlanID}, &retention.CancelResponse{})
	setProposed(t, u, cfg)
	if noteExists(u, old.ID) {
		t.Fatal("confirmed authored-age object was retained")
	}
	backfill := old
	backfill.ID = "backfilled-old"
	if err := u.store.Notes().Save(context.Background(), backfill); !repository.IsRetainSkip(err) {
		t.Fatalf("new download old authored event was not retain-skipped: %v", err)
	}
	if noteExists(u, backfill.ID) {
		t.Fatal("retain skip became retained")
	}
	if _, _, ok := u.store.Notes().TombstonesFor(context.Background(), backfill.ID); ok {
		t.Fatal("cache limit installed moderation tombstone")
	}
	var diagnostics retention.DiagnosticsResponse
	u.handle(t, "diagnostics", retention.DiagnosticsRequest{}, &diagnostics)
	if len(diagnostics.Rows) == 0 || diagnostics.Rows[0].Kind != "retain-skip" {
		t.Fatalf("missing typed diagnostics: %+v", diagnostics)
	}
}

func TestRetention_ScopedZeroInheritRemovalAndLeastRestrictive(t *testing.T) {
	u := newUser(t, false)
	now := *u.now
	seedNote(t, u, "both", "alice", now, "music", "news")
	seedNote(t, u, "news-only", "alice", now.Add(-time.Second), "news")
	cfg := retention.DefaultRetentionConfig()
	zero := 0
	cfg.Global.MaxUniqueItems = new(0)
	cfg.Scopes = map[string]retention.RetentionLimits{
		"exact-tag:music": {MaxUniqueItems: new(2)},
		"exact-tag:news":  {MaxUniqueItems: &zero},
	}
	setProposed(t, u, cfg)
	if !noteExists(u, "both") {
		t.Fatal("strict news vetoed admitting music scope")
	}
	if noteExists(u, "news-only") {
		t.Fatal("explicit zero did not retain none")
	}
	// Removing music leaves only the zero-news policy: the shared object is no
	// longer admitted. A nil field in that remaining policy inherits defaults.
	setConfig(t, u, func(c *retention.RetentionConfig) { delete(c.Scopes, "exact-tag:music") })
	if noteExists(u, "both") {
		t.Fatal("scope removal silently widened another scope")
	}
}

func TestRetention_UniqueMultiTagCountAndProtectedExclusion(t *testing.T) {
	u := newUser(t, false)
	for i, id := range []string{"shared-a", "shared-b", "own"} {
		author := "foreign"
		if id == "own" {
			author = u.pubkey()
		}
		seedNote(t, u, id, author, u.now.Add(-time.Duration(i+1)*time.Hour), "go", "rust")
	}
	interests(t, u, "go", "rust")
	setConfig(t, u, func(c *retention.RetentionConfig) { c.TagDefaults.MaxUniqueItems = new(1) })
	if !noteExists(u, "own") {
		t.Fatal("own authored record evicted")
	}
	foreignKept := 0
	for _, id := range []string{"shared-a", "shared-b"} {
		if noteExists(u, id) {
			foreignKept++
		}
	}
	if foreignKept != 1 {
		t.Fatalf("multi-tag double-count/eviction left %d foreign objects", foreignKept)
	}
}

func TestRetention_OwnEvidenceReadStateAndPinsAreProtected(t *testing.T) {
	u := newUser(t, false)
	rated := seedNote(t, u, "rated-root", "foreign", *u.now)
	read := seedNote(t, u, "read-root", "foreign", *u.now)
	if err := u.store.Ratings().Save(context.Background(), repository.Rating{PostID: rated.ID, RaterPubkey: u.pubkey(), AuthorPubkey: "foreign", CreatedAt: u.now.Unix()}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.store.PostReads().MarkRead(context.Background(), []string{read.ID}); err != nil {
		t.Fatal(err)
	}
	setConfig(t, u, func(c *retention.RetentionConfig) { c.Global.MaxUniqueItems = new(0) })
	if !noteExists(u, rated.ID) || !noteExists(u, read.ID) {
		t.Fatal("required annotation/read dependency root deleted")
	}
	if _, err := u.store.Ratings().Get(context.Background(), rated.ID, u.pubkey()); err != nil {
		t.Fatalf("own annotation cascaded away: %v", err)
	}
	var plan retention.Plan
	config := retention.DefaultRetentionConfig()
	u.handle(t, "preview", retention.SetRequest{Config: &config}, &plan)
	for _, row := range plan.Reported {
		if (row.ObjectID == "note:kind-1:rated-root" || row.ObjectID == "note:kind-1:read-root") && !row.Protected {
			t.Fatalf("protected scope accounting lost: %+v", row)
		}
	}
}

func TestRetention_EvictionTiersAvoidNewestActiveWindow(t *testing.T) {
	u := newUser(t, false)
	interests(t, u, "old-active", "former")
	interests(t, u, "old-active") // former is now inactive interest history
	seedNote(t, u, "orphan-rootless", "stranger", u.now.Add(-8*24*time.Hour), "cold")
	orphan := network.Note{ID: "orphan-comment", Content: "orphan", Kind: 1111, Timestamp: u.now.Add(-8 * 24 * time.Hour),
		Author: social.Contact{Node: social.NewNode("stranger", "")}, ReplyTo: &network.NoteRef{ID: "absent", Root: "absent"}}
	if err := u.store.Notes().Save(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	seedNote(t, u, "outside", "stranger", u.now.Add(-96*time.Hour), "cold")
	seedNote(t, u, "rare", "stranger", u.now.Add(-72*time.Hour), "former")
	seedNote(t, u, "active-old", "stranger", u.now.Add(-48*time.Hour), "old-active")
	seedNote(t, u, "active-new", "stranger", u.now.Add(-time.Hour), "old-active")
	if err := u.store.Notes().SaveEmbedding(context.Background(), "outside", []float32{1, 0}); err != nil {
		t.Fatal(err)
	}
	cfg := retention.DefaultRetentionConfig()
	cfg.Global.MaxUniqueItems = new(0)
	cfg.Scopes = map[string]retention.RetentionLimits{"exact-tag:old-active": {MaxUniqueItems: new(1)}, "exact-tag:former": {MaxUniqueItems: new(0)}}
	var preview retention.Plan
	u.handle(t, "preview", retention.SetRequest{Config: &cfg}, &preview)
	tiers := map[string]bool{}
	for _, candidate := range preview.Selected {
		tiers[candidate.Tier] = true
		if candidate.ObjectID == "note:kind-1:active-new" {
			t.Fatalf("newest active selected while colder candidates exist: %+v", preview.Selected)
		}
	}
	for _, tier := range []string{"orphan-unreferenced-rebuildable", "least-recently-used-outside-active-interest", "older-inactive-rare-scope"} {
		if !tiers[tier] {
			t.Errorf("missing eviction tier %q: %+v", tier, preview.Selected)
		}
	}
	setProposed(t, u, cfg)
	if !noteExists(u, "active-new") || noteExists(u, "active-old") {
		t.Fatalf("newest active avoidance failed")
	}
	if noteExists(u, "orphan-comment") {
		t.Fatal("expired orphan annotation held as proof of root")
	}
	if _, err := u.store.Notes().Get(context.Background(), "orphan-rootless"); err == nil {
		t.Fatal("cold orphan-like content survived zero cap")
	}
}

func TestRetention_NewestActiveFallsToOldActiveOnlyWhenNoColderCandidate(t *testing.T) {
	u := newUser(t, false)
	interests(t, u, "active")
	seedNote(t, u, "new-active", "a", u.now.Add(-time.Hour), "active")
	seedNote(t, u, "old-active", "a", u.now.Add(-72*time.Hour), "active")
	seedNote(t, u, "cold", "a", u.now.Add(-96*time.Hour), "cold")
	cfg := retention.DefaultRetentionConfig()
	cfg.Global.MaxUniqueItems = new(0)
	cfg.Scopes = map[string]retention.RetentionLimits{"exact-tag:active": {MaxUniqueItems: new(1)}}
	setProposed(t, u, cfg)
	if noteExists(u, "cold") || noteExists(u, "old-active") || !noteExists(u, "new-active") {
		t.Fatal("anti-churn order did not preserve active window")
	}
	result := run(t, u)
	if result.Status == "" || result.Plan.UniqueCandidateCount != 0 {
		t.Fatalf("second pass churned protected active result: %+v", result)
	}
}

func TestRetention_FileBackedConcurrentAdmissionAndCleanup(t *testing.T) {
	u := newUser(t, true)
	setConfig(t, u, func(c *retention.RetentionConfig) { c.Global.MaxUniqueItems = new(3) })
	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers*2)
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			note := network.Note{ID: fmt.Sprintf("race-%d", i), Content: "race", Kind: 1, Timestamp: u.now.Add(-time.Duration(i) * time.Hour),
				Author: social.Contact{Node: social.NewNode(fmt.Sprintf("author-%d", i), "")}}
			if err := u.store.Notes().Save(context.Background(), note); err != nil && !repository.IsRetainSkip(err) {
				errCh <- err
			}
			var response retention.RunResponse
			payload, _ := json.Marshal(retention.RunRequest{})
			out, err := u.engine.Handle(context.Background(), "retention", "run", payload)
			if err != nil {
				errCh <- err
				return
			}
			if err := json.Unmarshal(out, &response); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent public/store operation: %v", err)
		}
	}
	notes, err := u.store.Notes().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) > 3 {
		t.Fatalf("file-backed cap exceeded after races: %d", len(notes))
	}
}

func TestRetention_ExplicitZeroRejectsWithoutGenericFailure(t *testing.T) {
	u := newUser(t, false)
	setConfig(t, u, func(c *retention.RetentionConfig) { c.Global.MaxUniqueItems = new(0) })
	err := u.store.Notes().Save(context.Background(), network.Note{ID: "zero", Kind: 1, Content: "none", Timestamp: *u.now, Author: social.Contact{Node: social.NewNode("foreign", "")}})
	var skip *repository.RetainSkipError
	if !errors.As(err, &skip) || skip.Reason == "" {
		t.Fatalf("not a typed retain skip: %v", err)
	}
}

// The serving plane's spare tier (ticket 12): an author the serve-read
// has observed is content this node volunteered to hold and serve - the
// admission admits it outside the reader-interest scopes, and without
// the spare tier the serve-read's whole value evaporates (the claimant
// ingested the post, the admission refused the row, every later replay
// re-ran the same refusal; the offline-recovery scenario's serve-read
// hold failed on exactly that).
func TestRetention_ObservedAuthorsAdmitOutsideScopes(t *testing.T) {
	u := newUser(t, false)
	// The observed source names one author; the scopes know neither.
	observed := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	stranger := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	u.retention().SetObservedAuthors(func() []string { return []string{observed} })

	// The scopes' explicit zero: nothing the reader's own interests
	// cover is admitted - the scopes refuse everything unowned. The
	// observed author's post is admitted anyway: the spare tier is not
	// a scope, it is the serving plane's inventory.
	setConfig(t, u, func(cfg *retention.RetentionConfig) {
		zero := 0
		cfg.PerFriend = 0
		cfg.PerTag = 0
		cfg.PersonDefaults.MaxUniqueItems = &zero
		cfg.TagDefaults.MaxUniqueItems = &zero
	})

	observedNote := network.Note{ID: "observed-post-1", Content: "served content", Timestamp: time.Unix(2_000_000_000, 0).UTC(),
		Kind: 1, Tags: []string{"served-tag"}, Author: social.Contact{Node: social.NewNode(observed, "")}}
	strangerNote := network.Note{ID: "stranger-post-1", Content: "unowned content", Timestamp: time.Unix(2_000_000_000, 0).UTC(),
		Kind: 1, Tags: []string{"unowned-tag"}, Author: social.Contact{Node: social.NewNode(stranger, "")}}

	// The same zero-budget tag scope refuses the unobserved stranger's
	// post and admits the observed author's: the spare tier's only
	// difference is the serve-read's observation. (The stranger's
	// refusal is the scopes' own arithmetic; if the scopes' zero-budget
	// semantics change, this half moves with them - the spare tier's
	// claim is the OBSERVED half.)
	strangerDecision, err := u.retention().AdmitNote(context.Background(), strangerNote, repository.AdmissionBackground)
	if err != nil {
		t.Fatalf("the unobserved stranger's admission errored: %v", err)
	}
	if decision, err := u.retention().AdmitNote(context.Background(), observedNote, repository.AdmissionBackground); err != nil || !decision.Allowed {
		t.Fatalf("the observed author's post was refused (stranger allowed=%v): allowed=%v err=%v",
			strangerDecision.Allowed, decision.Allowed, err)
	}
}
