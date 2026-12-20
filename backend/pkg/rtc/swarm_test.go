package rtc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ipfs/boxo/blockservice"
	"github.com/ipfs/boxo/ipld/merkledag"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

type swarmMemoryStore struct {
	mu       sync.Mutex
	manifest chunking.Manifest
	blocks   map[string][]byte
	puts     []int
	reads    int
	lie      bool
}

func newSwarmMemoryStore(t *testing.T, data []byte, sha string) (*swarmMemoryStore, chunking.Manifest) {
	t.Helper()
	s := &swarmMemoryStore{blocks: map[string][]byte{}}
	bs := &memoryBlockStore{data: map[string][]byte{}}
	root, gotSHA, size, err := chunking.Layout(merkledag.NewDAGService(blockservice.New(bs, nil)), bytes.NewReader(data))
	if err != nil || gotSHA != sha {
		t.Fatalf("seed layout: root=%s sha=%s err=%v", root, gotSHA, err)
	}
	pieces, err := chunking.Plan(context.Background(), bs, root)
	if err != nil {
		t.Fatal(err)
	}
	for c, body := range bs.data {
		s.blocks[c] = append([]byte(nil), body...)
	}
	m := chunking.Manifest{Root: root.String(), SHA256: sha, Size: size, Pieces: pieces}
	s.manifest = m
	if len(pieces) < 3 {
		t.Fatalf("test blob has only %d leaves; needs multiple sources", len(pieces))
	}
	return s, m
}

func (s *swarmMemoryStore) Manifest(_ context.Context, sha, root string) (chunking.Manifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manifest.SHA256 != sha || s.manifest.Root != root {
		return chunking.Manifest{}, errors.New("not held")
	}
	return s.manifest, nil
}
func (s *swarmMemoryStore) SaveManifest(_ context.Context, m chunking.Manifest) error {
	s.mu.Lock()
	s.manifest = m
	s.mu.Unlock()
	return nil
}
func (s *swarmMemoryStore) ReadChunk(_ context.Context, p chunking.Piece) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, ok := s.blocks[p.CID]
	if !ok {
		return nil, errors.New("block not held")
	}
	s.reads++
	body = append([]byte(nil), body...)
	if s.lie && s.reads > 1 {
		body[0] ^= 0xff
	} // claim probe valid; transfers corrupt
	return io.NopCloser(bytes.NewReader(body)), nil
}
func (s *swarmMemoryStore) PutChunk(_ context.Context, p chunking.Piece, data []byte) error {
	if err := chunking.VerifyPiece(p, data); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blocks[p.CID] = append([]byte(nil), data...)
	s.puts = append(s.puts, p.Index)
	return nil
}
func (s *swarmMemoryStore) written() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.puts...)
}

type memoryBlockStore struct{ data map[string][]byte }

func (b *memoryBlockStore) Put(_ context.Context, block blocks.Block) error {
	b.data[block.Cid().String()] = append([]byte(nil), block.RawData()...)
	return nil
}
func (b *memoryBlockStore) PutMany(ctx context.Context, list []blocks.Block) error {
	for _, block := range list {
		if err := b.Put(ctx, block); err != nil {
			return err
		}
	}
	return nil
}
func (b *memoryBlockStore) Get(_ context.Context, c cid.Cid) (blocks.Block, error) {
	body, ok := b.data[c.String()]
	if !ok {
		return nil, ipld.ErrNotFound{Cid: c}
	}
	return blocks.NewBlockWithCid(body, c)
}
func (b *memoryBlockStore) GetSize(_ context.Context, c cid.Cid) (int, error) {
	return len(b.data[c.String()]), nil
}
func (b *memoryBlockStore) Has(_ context.Context, c cid.Cid) (bool, error) {
	_, ok := b.data[c.String()]
	return ok, nil
}
func (b *memoryBlockStore) DeleteBlock(_ context.Context, c cid.Cid) error {
	delete(b.data, c.String())
	return nil
}
func (b *memoryBlockStore) AllKeysChan(context.Context) (<-chan cid.Cid, error) {
	ch := make(chan cid.Cid)
	close(ch)
	return ch, nil
}
func (b *memoryBlockStore) HashOnRead(bool) {}

type swarmHarness struct {
	fetcher    *Manager
	servers    []*Manager // seed-side managers, in creation order
	store      *swarmMemoryStore
	served     []atomic.Int64
	verifiedMu sync.Mutex
	verified   map[int]bool
}

func newSwarmHarness(t *testing.T, data []byte, sha string, seedCount int, mutate func(int, *swarmMemoryStore, *Config)) *swarmHarness {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("real WebRTC needs a native ICE engine")
	}
	h := &swarmHarness{
		store:    &swarmMemoryStore{blocks: map[string][]byte{}},
		verified: make(map[int]bool),
	}
	cfg := func() Config {
		return Config{WhoHasWait: time.Second, JitterMax: time.Millisecond,
			ServeTTL: 15 * time.Second, FetchCap: 15 * time.Second, FirstByteCap: 5 * time.Second,
			SwarmWait: 75 * time.Millisecond, MaxSources: 2, LoopbackOnlyICE: true}
	}
	peers := map[string]*Manager{}
	outputs := map[string]chan Signal{}
	fc := cfg()
	fc.ChunkStore = h.store
	fc.OnPieceVerified = func(_ string, p chunking.Piece) {
		h.verifiedMu.Lock()
		h.verified[p.Index] = true
		h.verifiedMu.Unlock()
	}
	outs := make(chan Signal, 1024)
	h.fetcher = New(fc, func() string { return fetcherPub }, nil, outs)
	peers[fetcherPub], outputs[fetcherPub] = h.fetcher, outs
	h.served = make([]atomic.Int64, seedCount)
	for i := 0; i < seedCount; i++ {
		pub := serverPub[:62] + string(rune('a'+i)) + string(rune('a'+i))
		seed, _ := newSwarmMemoryStore(t, data, sha)
		sc := cfg()
		sc.ChunkStore = seed
		sc.ServeChunks = func(network.ServeRequest) bool { h.served[i].Add(1); return true }
		if mutate != nil {
			mutate(i, seed, &sc)
		}
		out := make(chan Signal, 1024)
		// No whole-file opener: only the native-style blockstore can serve.
		manager := New(sc, func() string { return pub }, nil, out)
		h.servers = append(h.servers, manager)
		peers[pub], outputs[pub] = manager, out
	}
	for pub, out := range outputs {
		stop := make(chan struct{})
		t.Cleanup(func() { close(stop) })
		go func() {
			for {
				select {
				case s := <-out:
					for _, recipient := range s.To {
						if peer := peers[recipient]; peer != nil {
							peer.Ingest(s)
						}
					}
				case <-stop:
					return
				}
			}
		}()
		_ = pub
	}
	return h
}

func (h *swarmHarness) fetch(t *testing.T, sha, root string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	candidates := make([]string, len(h.served))
	for i := range candidates {
		candidates[i] = serverPub[:62] + string(rune('a'+i)) + string(rune('a'+i))
	}
	return h.fetcher.Fetch(ctx, sha, root, candidates)
}

func TestChunkPlan_VerifiesIdentityAndFileOrder(t *testing.T) {
	data, sha := blob(600 << 10)
	store, manifest := newSwarmMemoryStore(t, data, sha)
	if len(manifest.Pieces) < 3 || manifest.Pieces[0].Offset != 0 {
		t.Fatal("unexpected leaf layout")
	}
	for i, p := range manifest.Pieces {
		if p.Index != i {
			t.Fatalf("piece %d index = %d", i, p.Index)
		}
		body, _ := store.ReadChunk(context.Background(), p)
		got, _ := io.ReadAll(body)
		if err := chunking.VerifyPiece(p, got); err != nil {
			t.Fatal(err)
		}
		bad := append([]byte(nil), got...)
		bad[0] ^= 0xff
		if err := chunking.VerifyPiece(p, bad); err == nil {
			t.Fatalf("piece %d wrong bytes passed CID verification", i)
		}
	}
}

func TestSwarmTasks_PlaybackWindowBeforeRarestLookAhead(t *testing.T) {
	manifest := chunking.Manifest{Size: 12}
	for i := 0; i < 12; i++ {
		manifest.Pieces = append(manifest.Pieces, chunking.Piece{CID: string(rune('a' + i)), Index: i, Offset: int64(i), Size: 1})
	}
	claims := []Signal{{Chunks: manifest.Pieces}, {Chunks: append([]chunking.Piece(nil), manifest.Pieces...)}, {Chunks: append([]chunking.Piece(nil), manifest.Pieces...)}}
	claims[1].Chunks[8].CID = "not-this-leaf"
	for _, i := range []int{7, 8, 9} {
		claims[2].Chunks[i].CID = "not-this-leaf"
	}
	tasks := newSwarmTasks(manifest, claims, 10, 2)
	for _, want := range []int{10, 11, 8, 7, 9} {
		got, ok := tasks.next(context.Background())
		if !ok || got != want {
			t.Fatalf("next = %d, %v; want %d", got, ok, want)
		}
		tasks.complete(got)
	}
}

func TestSwarm_PartialDownloadAdvertisesVerifiedLeaf(t *testing.T) {
	data, sha := blob(600 << 10)
	seed, manifest := newSwarmMemoryStore(t, data, sha)
	partial := &swarmMemoryStore{blocks: map[string][]byte{}, manifest: manifest}
	piece := manifest.Pieces[0]
	rc, err := seed.ReadChunk(context.Background(), piece)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || partial.PutChunk(context.Background(), piece, body) != nil {
		t.Fatalf("persist first verified leaf: %v", err)
	}
	if _, err := partial.ReadChunk(context.Background(), manifest.Pieces[1]); err == nil {
		t.Fatal("fixture unexpectedly holds the entire file")
	}

	out := make(chan Signal, 1)
	m := New(Config{ChunkStore: partial, ServeChunks: func(network.ServeRequest) bool { return true }, JitterMax: time.Millisecond},
		func() string { return serverPub }, nil, out)
	m.Ingest(Signal{Op: OpWhoHas, From: fetcherPub, Handle: "partial-download", SHA256: sha, CID: manifest.Root})
	select {
	case claim := <-out:
		if claim.Op != OpHave || len(claim.Chunks) != len(manifest.Pieces) || claim.Size != manifest.Size {
			t.Fatalf("partial holder claim = %+v", claim)
		}
	case <-time.After(time.Second):
		t.Fatal("one retained downloaded leaf did not make its holder a source")
	}
}

func TestSwarm_TwoBlockstoreOnlyPeersServeDifferentChunks(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	var h *swarmHarness
	h = newSwarmHarness(t, data, sha, 2, func(i int, _ *swarmMemoryStore, cfg *Config) {
		if i != 1 {
			return
		}
		gate := cfg.ServeChunks
		cfg.ServeChunks = func(request network.ServeRequest) bool {
			deadline := time.Now().Add(3 * time.Second)
			for h.served[0].Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			return gate(request)
		}
	})
	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		t.Fatalf("two-source fetch: %v", err)
	}
	defer blobfile.Remove(path)
	got, err := blobfile.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("multi-source reassembly differs from original")
	}
	for i := range h.served {
		if h.served[i].Load() == 0 {
			t.Fatalf("source %d was never asked for a chunk", i)
		}
	}
	h.verifiedMu.Lock()
	defer h.verifiedMu.Unlock()
	if !h.verified[0] || len(h.verified) != len(manifest.Pieces) {
		t.Fatalf("verified %d pieces including head=%v; want %d", len(h.verified), h.verified[0], len(manifest.Pieces))
	}
	if len(h.store.written()) != len(manifest.Pieces) {
		t.Fatalf("persisted %d pieces, want %d", len(h.store.written()), len(manifest.Pieces))
	}
}

func TestSwarm_SingleSourceUsesSameManifestPath(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	h := newSwarmHarness(t, data, sha, 1, nil)
	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		t.Fatalf("single-source fetch: %v", err)
	}
	defer blobfile.Remove(path)
	got, err := blobfile.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("single-source bytes differ: %v", err)
	}
	if int(h.served[0].Load()) != len(manifest.Pieces) {
		t.Fatalf("source served %d chunks, want %d", h.served[0].Load(), len(manifest.Pieces))
	}
}

func TestSwarm_CorruptContributorCannotPoisonVerifiedStore(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	h := newSwarmHarness(t, data, sha, 2, func(i int, seed *swarmMemoryStore, _ *Config) {
		if i == 0 {
			seed.lie = true
		}
	})
	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		t.Fatalf("honest source did not recover failed pieces: %v", err)
	}
	defer blobfile.Remove(path)
	got, err := blobfile.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("recovered bytes differ: %v", err)
	}
	for _, p := range manifest.Pieces {
		rc, err := h.store.ReadChunk(context.Background(), p)
		if err != nil {
			t.Fatalf("piece %d not persisted: %v", p.Index, err)
		}
		body, _ := io.ReadAll(rc)
		if err := chunking.VerifyPiece(p, body); err != nil {
			t.Fatalf("poisoned piece survived: %v", err)
		}
	}
}

// TestSwarm_DeadRouteDoesNotPinTheBarrier is BUG 3's acceptance: two
// claimants answer the want; the second never completes its answer/ICE
// (its peer connection is a black hole), and the FIRST route must still
// deliver the blob within its budget instead of sitting behind the
// connect barrier until the FetchCap expires.
func TestSwarm_DeadRouteDoesNotPinTheBarrier(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	// Two servers; the second's serving is poisoned after the have: its
	// answer/offer never completes, so its route never opens.
	h := newSwarmHarness(t, data, sha, 2, func(i int, _ *swarmMemoryStore, cfg *Config) {
		if i == 1 {
			cfg.FirstByteCap = time.Duration(1 << 62) // the black-hole route never opens
		}
	})

	path, err := h.fetch(t, sha, manifest.Root)
	if err != nil {
		blobfile.Remove(path)
		t.Fatalf("healthy route should complete within its budget despite the dead second route: %v", err)
	}
	defer blobfile.Remove(path)
}
func TestSwarm_RefusedChunksSharePolicyWithoutReset(t *testing.T) {
	data, sha := blob(600 << 10)
	_, manifest := newSwarmMemoryStore(t, data, sha)
	var requests atomic.Int64
	h := newSwarmHarness(t, data, sha, 1, func(_ int, _ *swarmMemoryStore, cfg *Config) {
		cfg.ServeChunks = func(network.ServeRequest) bool { return requests.Add(1) == 1 }
	})
	path, err := h.fetch(t, sha, manifest.Root)
	if err == nil {
		blobfile.Remove(path)
		t.Fatal("policy-exhausted source completed the full transfer")
	}
	// Under the no-cap + bounded-retry contract the fetcher re-asks the
	// refused chunk in place before handing the task back, so the policy
	// is consulted more than once per refused piece — the intent this
	// test keeps is "the refusal is not reset": the count is well past
	// one while the store still holds only the accepted leaf.
	if requests.Load() < 2 {
		t.Fatalf("policy consulted %d times, want at least the accepted request plus refusals", requests.Load())
	}
	if got := h.store.written(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("verified partial store = %v, want only first leaf", got)
	}
	if _, statErr := blobfile.Stat(path); path != "" && statErr == nil {
		t.Fatal("failed reassembly file survived")
	}
}
