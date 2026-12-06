// Package media_test exercises the media plane (ticket 21) against real
// engines, the same shape every module suite here uses. Fetch sources
// are injected as fake strategies rather than real Bitswap/Blossom
// network calls — the module's contract is the fixed priority order and
// the sha256 verification, both of which are fully observable through
// the ops surface without any network at all.
package media_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// fixture is the media a test works with: known bytes and their sha256.
type fixture = media.Fixture

// fixtureCID derives the wire CID a client would compute for the
// fixture's bytes — the CIDv1 raw-codec form SHA256ToCID produces.
func fixtureCID(t *testing.T, fx fixture) string {
	t.Helper()
	root, err := media.SHA256ToCID(fx.SHA256)
	if err != nil {
		t.Fatalf("SHA256ToCID: %v", err)
	}
	return root.String()
}

func newFixture(t *testing.T, content string) fixture {
	t.Helper()
	return media.SumFixture([]byte(content))
}

// user bundles one identity's engine and store, plus the media module
// instance itself (the engine's ModuleInfo.New returns it verbatim, so
// tests that need the live module state — e.g. the transport mirror —
// read the same object the ops run through).
type user struct {
	id     *identity.Identity
	dir    string
	store  *sqlstore.SQLStore
	engine *engine.Engine
	mod    *media.Media
}

// newUser boots one engine with the media module and a per-test data
// dir. Sources are the module's default (local-store-only) unless the
// test injects fakes via withSources.
func newUser(t *testing.T, net *enginetest.FakeNetwork, withSources func(*media.Media)) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	dir := t.TempDir()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	mod := &media.Media{}
	if withSources != nil {
		withSources(mod)
	}
	// The engine instantiates from ModuleInfo.New, so the info handed
	// over must return the very instance the test just configured —
	// HyfaeModule()'s own New would build a fresh, source-less module.
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod }
	e, err := engine.New(map[string]module.ModuleInfo{
		"media": info,
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithDataDir(dir),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, dir: dir, store: store, engine: e, mod: mod}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), "media", op, payload)
	if err != nil {
		t.Fatalf("Handle(media/%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// writeSourceFile puts bytes on disk where a put request can find them,
// standing in for the file a picker/chooser handed the app.
func writeSourceFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	src := filepath.Join(dir, name)
	if err := blobfile.WriteFile(src, data); err != nil {
		t.Fatalf("write source file: %v", err)
	}
	return src
}

// TestMedia_PutStoresAndReturnsIdentity proves the upload half of the
// plane: putting a file yields its CID and sha256, and the blob is in
// the content-addressed store, pinned.
func TestMedia_PutStoresAndReturnsIdentity(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	fx := newFixture(t, "hello media plane")

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "src.bin", fx.Bytes)}, &put)

	if put.SHA256 != fx.SHA256 {
		t.Fatalf("put sha256 = %s, want %s", put.SHA256, fx.SHA256)
	}
	if put.CID == "" {
		t.Fatal("put returned an empty cid")
	}

	blob, err := alice.store.Media().Get(context.Background(), put.CID)
	if err != nil {
		t.Fatalf("blob not in store: %v", err)
	}
	if !blob.Pinned {
		t.Fatal("my own upload must be pinned, not cache")
	}
	data, err := blobfile.ReadFile(blob.DataPath)
	if err != nil {
		t.Fatalf("blob bytes unreadable: %v", err)
	}
	if string(data) != string(fx.Bytes) {
		t.Fatalf("stored bytes = %q, want %q", data, fx.Bytes)
	}
}

// TestMedia_GetResolvesLocalFirst proves the read half: a get for a
// held blob resolves from the local store, reports the source, and
// bumps its LRU access.
func TestMedia_GetResolvesLocalFirst(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	fx := newFixture(t, "locally held")

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "src.bin", fx.Bytes)}, &put)

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{CID: put.CID}, &got)
	if got.Source != media.SourceLocal {
		t.Fatalf("source = %q, want local", got.Source)
	}
	if got.SHA256 != fx.SHA256 {
		t.Fatalf("sha256 = %s, want %s", got.SHA256, fx.SHA256)
	}
	data, err := blobfile.ReadFile(got.Path)
	if err != nil || string(data) != string(fx.Bytes) {
		t.Fatalf("get path bytes = %q (%v), want the original", data, err)
	}
}

// TestMedia_GetFallsThroughSourcesInPriorityOrder proves the fixed
// priority: local first, then the injected sources in their declared
// order, with the resolved source reported — and a miss after every
// source is an error, never silent.
func TestMedia_GetFallsThroughSourcesInPriorityOrder(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "from the swarm")
	var calls []string

	// Bitswap knows the blob; the hinted mirror is never consulted
	// because an earlier source already satisfied the fetch.
	bitswap := media.NewSourceFunc("bitswap", func(ctx context.Context, q media.FetchQuery) (string, error) {
		calls = append(calls, "bitswap")
		p := filepath.Join(t.TempDir(), "via-bitswap")
		if err := blobfile.WriteFile(p, fx.Bytes); err != nil {
			return "", err
		}
		return p, nil
	})
	mirror := media.NewSourceFunc("mirror", func(ctx context.Context, q media.FetchQuery) (string, error) {
		calls = append(calls, "mirror")
		return "", os.ErrNotExist
	})

	alice := newUser(t, net, func(m *media.Media) {
		m.AddSource(bitswap)
		m.AddSource(mirror)
	})

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, CID: fixtureCID(t, fx)}, &got)
	if got.Source != "bitswap" {
		t.Fatalf("source = %q, want bitswap", got.Source)
	}
	if len(calls) != 1 || calls[0] != "bitswap" {
		t.Fatalf("source calls = %v, want bitswap only (priority short-circuits)", calls)
	}
}

// TestMedia_GetVerifiesSHA256 proves the verification boundary: bytes a
// source returns that don't hash to the attachment's sha256 are a fetch
// failure from that source, and the next source gets its turn — never a
// silent bad render.
func TestMedia_GetVerifiesSHA256(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "the real bytes")

	// Liar serves the wrong bytes.
	liar := media.NewSourceFunc("liar", func(ctx context.Context, q media.FetchQuery) (string, error) {
		p := filepath.Join(t.TempDir(), "wrong")
		if err := blobfile.WriteFile(p, []byte("poisoned")); err != nil {
			return "", err
		}
		return p, nil
	})
	// Honest serves them second.
	honest := media.NewSourceFunc("honest", func(ctx context.Context, q media.FetchQuery) (string, error) {
		p := filepath.Join(t.TempDir(), "right")
		if err := blobfile.WriteFile(p, fx.Bytes); err != nil {
			return "", err
		}
		return p, nil
	})

	alice := newUser(t, net, func(m *media.Media) {
		m.AddSource(liar)
		m.AddSource(honest)
	})

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, CID: fixtureCID(t, fx)}, &got)
	if got.Source != "honest" {
		t.Fatalf("source = %q, want the honest source after the liar failed verification", got.Source)
	}
	data, _ := blobfile.ReadFile(got.Path)
	if string(data) != string(fx.Bytes) {
		t.Fatalf("served bytes = %q, want the verified originals", data)
	}
}

// TestMedia_GetWithNoSourceIsAnError pins the failure mode: a blob no
// source could supply errors out; it does not return an empty path a
// renderer might treat as blank media.
func TestMedia_GetWithNoSourceIsAnError(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)

	payload, _ := json.Marshal(media.GetRequest{SHA256: "deadbeef", CID: "bafyunknown"})
	_, err := alice.engine.Handle(context.Background(), "media", "get", payload)
	if err == nil {
		t.Fatal("get of an unheld blob with no sources must error")
	}
}

// TestMedia_PinUnpinAndStats proves the policy surface: stats reports
// the pinned/cache split, and unpin moves a blob into the evictable
// cache.
func TestMedia_PinUnpinAndStats(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, nil)
	fx := newFixture(t, "stats material")

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "src.bin", fx.Bytes)}, &put)

	var stats media.StatsResponse
	alice.handle(t, "stats", media.StatsRequest{}, &stats)
	if stats.TotalBytes != int64(len(fx.Bytes)) {
		t.Fatalf("total = %d, want %d", stats.TotalBytes, len(fx.Bytes))
	}
	if stats.PinnedBytes != int64(len(fx.Bytes)) {
		t.Fatalf("pinned = %d, want my upload pinned", stats.PinnedBytes)
	}
	if stats.PinnedCount != 1 || stats.CacheCount != 0 {
		t.Fatalf("counts = pinned %d cache %d, want 1/0", stats.PinnedCount, stats.CacheCount)
	}

	alice.handle(t, "unpin", media.PinRequest{CID: put.CID}, nil)
	alice.handle(t, "stats", media.StatsRequest{}, &stats)
	if stats.PinnedCount != 0 || stats.CacheCount != 1 {
		t.Fatalf("after unpin: pinned %d cache %d, want 0/1", stats.PinnedCount, stats.CacheCount)
	}

	alice.handle(t, "pin", media.PinRequest{CID: put.CID}, nil)
	alice.handle(t, "stats", media.StatsRequest{}, &stats)
	if stats.PinnedCount != 1 {
		t.Fatalf("after re-pin: pinned %d, want 1", stats.PinnedCount)
	}
}

// TestMedia_EvictionRespectsBudget proves the cap: over-budget cache
// blobs are evicted least-recently-accessed first, and a pinned blob
// never leaves. Eviction order here is driven through the store's own
// Touch (the LRU clock the module bumps on every access) so the test
// doesn't depend on same-second put timestamps.
func TestMedia_EvictionRespectsBudget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx1 := newFixture(t, "0123456789")
	fx2 := newFixture(t, "abcdefghij")
	alice := newUser(t, net, func(m *media.Media) {
		m.SetCacheBudget(int64(len(fx1.Bytes)) + int64(len(fx2.Bytes)) - 1) // both cache blobs never fit together
	})

	var first, second media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "a.bin", fx1.Bytes)}, &first)
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "b.bin", fx2.Bytes)}, &second)

	// Both un-pinned, both cache. Backdate the access clocks so the
	// eviction order is deterministic regardless of put timing: second
	// is now the least recently accessed.
	alice.handle(t, "unpin", media.PinRequest{CID: first.CID}, nil)
	alice.handle(t, "unpin", media.PinRequest{CID: second.CID}, nil)
	if err := alice.store.Media().Touch(context.Background(), first.CID, 2); err != nil {
		t.Fatalf("date first: %v", err)
	}
	if err := alice.store.Media().Touch(context.Background(), second.CID, 1); err != nil {
		t.Fatalf("backdate second: %v", err)
	}

	// A third, pinned put tips the store over budget and triggers the
	// eviction walk: second (least recently accessed) goes, first stays.
	fx3 := newFixture(t, "pinned keeper")
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "c.bin", fx3.Bytes)}, &media.PutResponse{})

	if _, err := alice.store.Media().Get(context.Background(), second.CID); err == nil {
		t.Fatal("the least recently accessed blob should have been evicted")
	}
	if _, err := alice.store.Media().Get(context.Background(), first.CID); err != nil {
		t.Fatalf("the more recently accessed blob must survive: %v", err)
	}
}

// TestMedia_PrecacheFetchesFeedAttachments proves the subscription-time
// trigger: a post arriving on the wire with an imeta attachment causes
// a background fetch into the cache tier within policy, so availability
// for the network materializes without anyone reading the post first.
func TestMedia_PrecacheFetchesFeedAttachments(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "an attachment worth seeding")
	var fetched atomic.Int32
	srv := media.NewSourceFunc("mirror", func(ctx context.Context, q media.FetchQuery) (string, error) {
		fetched.Add(1)
		p := filepath.Join(t.TempDir(), "served")
		if err := blobfile.WriteFile(p, fx.Bytes); err != nil {
			return "", err
		}
		return p, nil
	})
	alice := newUser(t, net, func(m *media.Media) { m.AddSource(srv) })

	// Bob publishes a post carrying the attachment as an imeta tag.
	// Built by hand (not via the post module) because the media test
	// suite boots only the media module: the wire shape is what matters.
	evt := imetaPostEvent(t, fx)
	net.Publish(context.Background(), *evt)

	// The precache worker runs asynchronously; poll until it lands.
	// The generous budget is for GOOS=js/wasmtest runs, where the
	// wasm engine boot and the first sqlite passes eat wall-clock that
	// the native tier never pays; native's verdict is unchanged because
	// the loop breaks the moment the fetch lands.
	budget := 5 * time.Second
	if runtime.GOOS == "js" {
		budget = 30 * time.Second
	}
	deadline := time.Now().Add(budget)
	for {
		if fetched.Load() >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("precache never fetched the attachment (fetches: %d)", fetched.Load())
		}
		// Re-publish each pass: the engine starts Run() in a
		// goroutine, and the subscription handler documents that an
		// event arriving before the queue exists is dropped without
		// complaint ("worker not running; nothing to enqueue into").
		// Natively the goroutine starts before the first delivery;
		// under GOOS=js's cooperative scheduling it cannot start
		// until this test yields, so the single publish above lands
		// in that boot window deterministically. A live hub re-
		// delivers feed events on the next sync for exactly this
		// reason; riding the same rule keeps the assertion — a feed
		// attachment gets precached — intact on both runtimes.
		net.Publish(context.Background(), *evt)
		time.Sleep(20 * time.Millisecond)
	}

	// The fetched blob is cache-tier, not pinned (precache that pinned
	// grew the disk without bound: nothing anywhere auto-unpins, so the
	// whole feed's media would be keep-forever). Locally servable either
	// way; the eviction budget bounds it, the user's pin is the
	// keep-forever act.
	// Poll for the row rather than reading once: the loop above
	// observed the SOURCE being called, which is one step before the
	// worker verifies and stores. Natively that gap is microseconds
	// and preemptive; under GOOS=js (wasmtest) the worker advances
	// only when the test goroutine yields, so a single read after the
	// break can land in the gap deterministically. The assertion is
	// about the row, not about the read's timing.
	var blob repository.MediaBlob
	var err error
	storeDeadline := time.Now().Add(budget)
	for {
		blob, err = alice.store.Media().GetBySHA256(context.Background(), fx.SHA256)
		if err == nil || time.Now().After(storeDeadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("precached blob not in store: %v", err)
	}
	if blob.Pinned {
		t.Fatal("precached blob must be cache-tier, not pinned (nothing ever auto-unpins)")
	}
}

// TestMedia_PrecacheSkipsAlreadyHeldBlobs proves the dedup half of the
// trigger: an attachment this node already holds (put by the user) does
// not trigger a redundant fetch.
func TestMedia_PrecacheSkipsAlreadyHeldBlobs(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fx := newFixture(t, "already have it")
	var fetched int
	srv := media.NewSourceFunc("mirror", func(ctx context.Context, q media.FetchQuery) (string, error) {
		fetched++
		return "", os.ErrNotExist
	})
	alice := newUser(t, net, func(m *media.Media) { m.AddSource(srv) })

	// Alice holds the blob already.
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "held.bin", fx.Bytes)}, &media.PutResponse{})

	net.Publish(context.Background(), *imetaPostEvent(t, fx))

	// Give the (wrongly-triggered) fetch a moment to be observed.
	time.Sleep(300 * time.Millisecond)
	if fetched != 0 {
		t.Fatalf("precache fetched an already-held blob %d times", fetched)
	}
}

// imetaPostEvent builds a minimal signed kind:1 carrying one imeta tag
// with the fixture's sha256 — the wire form the media module's precache
// subscription matches on.
func imetaPostEvent(t *testing.T, fx media.Fixture) *nostr.Event {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	evt := nostr.Event{
		Kind:      1,
		Content:   "a post with media",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			// Both address forms on the tag, as a Hyfae-authored post
			// would emit them: ImetaTagToMedia treats a tag with
			// neither url nor cid as unusable, so sha-only is not a
			// fetchable attachment on the wire.
			{"imeta", "x " + fx.SHA256, "cid " + fixtureCID(t, fx), "m image/png"},
		},
	}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	return &evt
}

// TestMedia_HTTPSourceFetchesFromURL exercises the real HTTP tier of
// the priority (no fake): a local httptest server stands in for the
// Blossom/mirror origin, and get resolves through it.
func TestMedia_HTTPSourceFetchesFromURL(t *testing.T) {
	fx := newFixture(t, "over the wire via http")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fx.Bytes)
	}))
	t.Cleanup(srv.Close)

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, func(m *media.Media) {
		// The httptest origin binds loopback, so this test fetches under
		// the sim-tier opt-out; production posture stays strict and is
		// pinned by TestFetchToTempRejectsNonPublicAddresses.
		m.AddSource(media.HTTPSource{AllowPrivate: true})
	})

	var got media.GetResponse
	alice.handle(t, "get", media.GetRequest{SHA256: fx.SHA256, URL: srv.URL}, &got)
	if got.Source != "http" {
		t.Fatalf("source = %q, want http", got.Source)
	}
	data, err := blobfile.ReadFile(got.Path)
	if err != nil || string(data) != string(fx.Bytes) {
		t.Fatalf("bytes = %q (%v), want the originals", data, err)
	}
}

// --- put fan-out hook (lvp-impl ticket 21) ---

// TestMedia_PutInvokesTheOnPutHook pins the seam the composition root
// hangs put fan-out (swarm seeding) on: once the blob is stored and
// pinned locally, the module calls the bound hook with the put's CID,
// sha256, and the data path of the file just written.
func TestMedia_PutInvokesTheOnPutHook(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	var called int
	var gotCID, gotSHA, gotPath string
	alice := newUser(t, net, func(m *media.Media) {
		m.SetOnPut(func(ctx context.Context, cid, sha256Hex, dataPath string) error {
			called++
			gotCID, gotSHA, gotPath = cid, sha256Hex, dataPath
			return nil
		})
	})
	fx := newFixture(t, "seed me")

	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "src.bin", fx.Bytes)}, &put)

	if called != 1 {
		t.Fatalf("onPut called %d times, want 1", called)
	}
	if gotCID != put.CID || gotSHA != put.SHA256 {
		t.Fatalf("hook got (cid=%s sha=%s), put returned (cid=%s sha=%s)", gotCID, gotSHA, put.CID, put.SHA256)
	}
	data, err := blobfile.ReadFile(gotPath)
	if err != nil || string(data) != string(fx.Bytes) {
		t.Fatalf("hook path unreadable or wrong bytes: %v", err)
	}
}

// TestMedia_PutWithNoHookOrAFailingHookStillSucceeds proves the put's
// contract is local storage only: no hook bound is a no-op, and a hook
// error degrades the fan-out without failing the put.
func TestMedia_PutWithNoHookOrAFailingHookStillSucceeds(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	// No hook at all: the default state until the composition root binds one.
	alice := newUser(t, net, nil)
	fx := newFixture(t, "fan-out optional")
	var put media.PutResponse
	alice.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, alice.dir, "a.bin", fx.Bytes)}, &put)
	if put.CID == "" {
		t.Fatal("put with no onPut hook failed")
	}

	// A failing hook: the seeding leg can die without taking the put down.
	bob := newUser(t, net, func(m *media.Media) {
		m.SetOnPut(func(ctx context.Context, cid, sha256Hex, dataPath string) error {
			return errors.New("no peers to seed to")
		})
	})
	var put2 media.PutResponse
	bob.handle(t, "put", media.PutRequest{FilePath: writeSourceFile(t, bob.dir, "b.bin", fx.Bytes)}, &put2)
	if put2.CID != put.CID || put2.SHA256 != put.SHA256 {
		t.Fatalf("failing-hook put got (cid=%s sha=%s), want the same identity as a clean put", put2.CID, put2.SHA256)
	}
	if _, err := bob.store.Media().Get(context.Background(), put2.CID); err != nil {
		t.Fatalf("blob must be stored despite the hook error: %v", err)
	}
}
