// Package media owns content-addressed local storage and attachment transfer.
// Interchangeable sources are consulted in a fixed priority: local store,
// relay-signaled WebRTC peers, then the author's HTTP mirror and any configured
// Blossom server. Every fetch is verified against the imeta tag's sha256.
// Fetched blobs enter the local store and may be served again, within the
// device's configured retention policy.
//
// This module is deliberately not a CID resolver bolted onto the feed:
// it owns one content-addressed store with one pin flag and one
// eviction rule (pinned = keep, cache = evictable least-recently-
// accessed first), and exposes resolution, upload fan-out, pin
// management, and a minimal stats surface over exactly that.
//
// One rule runs through all of it: the CID a blob is named by must be the
// CID its bytes are actually retrievable by elsewhere in the app — the raw
// leaf of the file's own sha256 below one chunk, and above it the UnixFS
// DAG root: pkg/chunking chunks those bytes into (it owns that
// recipe, so both sides of the name derive it the same way). Two stores
// hold these bytes and peers resolve them by CID: announce a CID only this
// module agrees with and every other node is handed an address nothing was
// ever stored under (ticket 04).
package media

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Media{})
}

// FetchQuery is everything a source may need to locate one blob: the
// hashes (imeta's "x" and the Hyfae "cid" tag) and the address hints
// (imeta's "url" — typically a Blossom server — and the Hyfae
// "fallback" mirror). Sources use whichever they can; the module
// verifies whatever comes back against the sha256.
type FetchQuery struct {
	SHA256    string
	CID       string
	URL       string
	Fallbacks []string
	// Author is the attachment's post author, when the caller knows it.
	// It is a routing hint, not trust: the WebRTC source may ask the
	// author even if no capability document has been observed yet,
	// because the uploader is the one peer most likely to hold the
	// bytes. The hash gate still decides whether its answer is accepted.
	Author string
}

// Source names the ways a blob's bytes can arrive. The module consults
// its sources in the fixed priority order the ticket sets (local store,
// then WebRTC, then the hinted mirror or configured Blossom) after its own
// local-store check; each implementation reports which kind it is so
// media.get can tell the caller where bytes actually came from.
type Source interface {
	// Kind names the source ("webrtc", "mirror", "blossom") for the
	// response's provenance field.
	Kind() string
	// Fetch returns a filesystem path holding the bytes for the query.
	// It must return a non-nil error when it cannot supply the bytes —
	// an empty path with a nil error would short-circuit the priority
	// chain.
	Fetch(ctx context.Context, q FetchQuery) (string, error)
}

// SourceFunc adapts a function into a Source — the seam tests (and any
// composition root that prefers a closure) inject fakes through.
type SourceFunc struct {
	kind  string
	fetch func(ctx context.Context, q FetchQuery) (string, error)
}

// NewSourceFunc builds a Source from a kind name and a fetch function.
func NewSourceFunc(kind string, fetch func(ctx context.Context, q FetchQuery) (string, error)) SourceFunc {
	return SourceFunc{kind: kind, fetch: fetch}
}

func (s SourceFunc) Kind() string { return s.kind }

func (s SourceFunc) Fetch(ctx context.Context, q FetchQuery) (string, error) {
	return s.fetch(ctx, q)
}

// SourceLocal is the provenance of bytes that were already in this
// node's own store — the first priority, checked before any network
// source is consulted.
const SourceLocal = "local"

// Media is the module. Sources are added at composition time (the FFI
// root wires the real WebRTC and HTTP strategies; tests inject
// fakes) — the module itself owns only the store, the priority walk,
// and the verification.
//
// store and dataDir are written exactly once, in Provision, before the
// engine's constructor returns — every later read races nothing, which
// is why they (unlike sources/precache/cacheBudget) sit outside m.mu's
// protection.
type Media struct {
	mu           sync.Mutex
	admissionMu  sync.Mutex
	purgeMu      sync.Mutex
	lifecycleCtx module.Context
	purgeRemove  func(string) error
	store        repository.MediaRepository
	ownerStore   repository.Store
	selfPubkey   string
	dataDir      string
	sources      []Source
	// cacheBudget is the byte cap on unpinned blobs; 0 means unlimited
	// (the default until a policy is applied).
	cacheBudget int64
	// log is the module-context logger Provision captured: the media
	// plane's warnings must reach the app's diagnostics buffer, and
	// slog.Default() is stderr-only on Android (the release build's
	// stderr is /dev/null) — the relay-run session chased a failure the
	// diagnostics could not show for exactly this reason.
	log *slog.Logger
	// now is the module-context clock Provision captured, so timestamp
	// reads (Touch on access) are controllable rather than wall-clock.
	now       func() time.Time
	chunks    *ChunkStore
	transient map[string]*transientMedia
	denied    map[string]time.Time

	// precache queues attachment fetches the subscription enqueues and
	// the Worker drains. Nil until Run starts; the subscription is
	// delivered on the host's DeliverEvent goroutine, so the actual
	// fetching must happen off it — a slow Bitswap fetch inside the
	// handler would stall every event delivery in the engine.
	precache chan GetRequest

	// onPut is the put-time fan-out hook — nil until the composition
	// root binds one via SetOnPut.
	onPut OnPut

	// blossomServer is the configured BUD-02 mirror (media-webrtc
	// tickets 06/07): empty means composer-created attachments carry no
	// HTTP URL and stay P2P-only. The upload itself runs through the
	// identity signer Provision captured.
	blossomServer string
	// identity is the put-time signing port the BUD-02 authorization
	// event goes through — capability shaped, never key material.
	identity identity.Signer
}

// kindPost is the post module's wire kind. Declared here rather than
// imported (modules never import each other's packages) — kind:1 is
// NIP-standard, not post's invention, so a shared constant is a fact
// about the wire, not a dependency on a sibling.
const (
	kindPost    = 1
	kindComment = 1111
)

func (*Media) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "media",
		New: func() module.Module { return &Media{} },
	}
}

var (
	_ module.Provisioner = (*Media)(nil)
	_ module.Validator   = (*Media)(nil)
	_ module.Handler     = (*Media)(nil)
	_ module.Subscriber  = (*Media)(nil)
	_ module.Worker      = (*Media)(nil)
)

// Subscriptions is the subscription-time precache trigger (ticket 21):
// as feed items arrive via normal subscriptions, their imeta
// attachments are scheduled for background fetch into the cache tier,
// per policy cap — availability for the network only materializes if
// the fetch doesn't wait for reads. The handler only enqueues; the
// Worker does the fetching.
func (m *Media) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "precache",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{kindPost, kindComment}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				attachments := network.MediaFromEvent(evt)
				if err := m.recordAttachmentEvidence(ctx, evt, attachments); err != nil {
					return err
				}
				m.mu.Lock()
				q := m.precache
				m.mu.Unlock()
				if q == nil {
					return nil // durable attribution still landed when no worker is running
				}
				for _, att := range attachments {
					if att.SHA256 == "" && att.CID == "" {
						continue // no fetchable address on the tag
					}
					// A held attachment is a skip, not a job: the whole
					// point of precache is availability, and this node
					// already has it.
					if held, _ := m.heldBy(ctx, att.SHA256, att.CID); held {
						continue
					}
					if m.reviewRequired(ctx, att.SHA256) {
						continue // trusted severe accusation: bytes wait for explicit review
					}
					select {
					case q <- GetRequest{CID: att.CID, SHA256: att.SHA256, URL: att.URL, Fallbacks: att.FallbackURLs,
						Author: evt.PubKey, Tags: mediaEventTags(evt), AuthoredAt: int64(evt.CreatedAt), Background: true}:
					default: // queue full: this post's media waits for read-time; dropping is the documented fallback
					}
				}
				return nil
			},
		},
	}
}

// heldBy reports whether the store already indexes this attachment,
// either way it can be named.
func (m *Media) heldBy(ctx context.Context, sha256, cid string) (bool, error) {
	if cid != "" {
		if _, err := m.store.Get(ctx, cid); err == nil {
			return true, nil
		}
	}
	if sha256 != "" {
		if _, err := m.store.GetBySHA256(ctx, sha256); err == nil {
			return true, nil
		}
	}
	return false, nil
}

// Run drains the precache queue: each enqueued attachment is fetched
// through the same priority walk media.get uses. A fetched blob lands
// in the cache tier — unpinned, the same as a direct get's fetch —
// because pinning here would be forever: nothing anywhere auto-unpins
// (the pin flag's own doc: it belongs to SetPinned and the precache
// lifecycle, and consumption has no hook), so a precache that pinned
// grew the disk without bound on ordinary feed browsing. Cache-tier
// blobs still serve the network and the imminent read; the eviction
// budget bounds them, and the user's explicit pin (media.pin) is the
// keep-forever act.
func (m *Media) Run(ctx context.Context) error {
	m.mu.Lock()
	m.precache = make(chan GetRequest, precacheQueueDepth)
	q := m.precache
	m.mu.Unlock()

	if controller := m.retentionController(); controller != nil {
		controller.SetMediaEnforcer(m.enforceRetention)
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			m.mu.Lock()
			m.precache = nil
			m.mu.Unlock()
			return nil
		case <-ticker.C:
			m.purgeMediaTransients()
			if _, err := m.enforceRetention(ctx); err != nil {
				m.warn("media: retention pass", "err", err)
			}
		case req := <-q:
			_, err := m.handleGet(ctx, req)
			if err != nil {
				continue // explicit read-time is the fallback for background misses and cache-limit skips
			}
		}
	}
}

// precacheQueueDepth bounds how many attachment fetches may pile up
// behind the worker before the subscription starts dropping instead —
// a slow network must never turn into unbounded memory.
const precacheQueueDepth = 128

// Provision captures the store and data directory. Sources are not
// resolved here: they arrive via AddSource from the composition root
// (or the test harness) before the engine starts.
func (m *Media) Provision(ctx module.Context) error {
	m.lifecycleCtx = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dataDir = ctx.DataDir
	m.log = ctx.Log
	m.chunks = newChunkStore(m)
	m.transient = map[string]*transientMedia{}
	m.denied = map[string]time.Time{}
	m.store = nil
	m.ownerStore = ctx.Store
	m.selfPubkey = ""
	m.identity = nil
	if ctx.Identity != nil {
		m.selfPubkey = ctx.Identity.Pubkey()
		m.identity = ctx.Identity
	}
	if ctx.Store != nil {
		m.store = ctx.Store.Media()
	}
	m.now = ctx.Now
	return nil
}

// Validate rejects a configuration that could never store a blob.
func (m *Media) Validate() error {
	if m.store == nil {
		return fmt.Errorf("media: no store configured")
	}
	if m.dataDir == "" {
		return fmt.Errorf("media: no data dir configured")
	}
	return nil
}

// SetBlossomServer configures the BUD-02 mirror composer-created
// attachments upload to (media-webrtc tickets 06/07). An empty server
// (the default) leaves puts P2P-only: no HTTP URL in the response, no
// upload attempt. The composition root owns this — it is a deployment
// policy, not a per-put choice.
func (m *Media) SetBlossomServer(server string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blossomServer = server
}

// LiveBlossomServerForTest reports the mirror field the put fan-out
// actually reads — the half a transport.get cannot vouch for, since
// the "off" sentinel is stored verbatim but applied as empty. Tests
// only: production code reads the field through handlePut's own lock.
func (m *Media) LiveBlossomServerForTest() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.blossomServer
}

// AddSource appends a source at the end of the current priority chain.
// Callers establish the full order by the order they add: the local
// store is always first and cannot be reordered.
func (m *Media) AddSource(s Source) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sources = append(m.sources, s)
}

// OnPut is called once per handlePut, after the blob is stored locally
// and indexed: the composition root binds whatever put fan-out policy
// it wants (seed to the swarm blockstore, upload to a configured
// Blossom server, or nothing at all — the metered-mobile policy).
// What fan-out happens, if any, is a device-class policy decision made
// at the root; the module only names the seam. An error from the hook
// degrades the fan-out but never the local put.
type OnPut func(ctx context.Context, cid string, sha256Hex string, dataPath string) error

func (m *Media) SetOnPut(f OnPut) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onPut = f
}

// Chunks is the persistent block inventory for relay-signaled peer transfer.
// It is nil only before Provision.
func (m *Media) Chunks() *ChunkStore {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.chunks
}

// SetCacheBudget caps the unpinned (cache) byte total; every put and
// unpin runs the eviction walk against it.
func (m *Media) SetCacheBudget(bytes int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cacheBudget = bytes
}

// PutRequest stores one attached blob. Exactly one of the two inputs
// names the bytes; both-set and both-empty are caller errors (live-app
// fixes issue 08):
//
//   - FilePath on tiers with a filesystem: the store copy is a streaming
//     pass over the file, no materialization.
//   - DataBase64 on the browser tier, where a picked file has no path the
//     engine can open (image_picker answers blob: URLs, and the blobfile
//     js twin only knows keys the engine wrote itself): the bytes cross
//     base64 in the op payload, stage into a temp blob, and the store
//     copy reads that — identity stays byte-derived either way.
type PutRequest struct {
	FilePath   string `json:"filePath"`
	DataBase64 string `json:"dataBase64"`
}

// PutResponse is the attachment identity the caller folds into a post's
// imeta tag.
type PutResponse struct {
	CID    string `json:"cid"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	// URL is the BUD-02 mirror the bytes were uploaded to (media-webrtc
	// tickets 06/07), when a Blossom server is configured and the upload
	// succeeded — the `url` the composer folds into imeta so a plain
	// Nostr client can still fetch the media. Empty means P2P-only:
	// unconfigured, or the upload failed and the put still succeeded.
	URL string `json:"url,omitempty"`
}

// GetRequest names a blob every way a caller might hold it: by CID
// (the imeta cid tag), by sha256 (the imeta x tag), and by the address
// hints the tag carries (url — typically a Blossom server — and the
// Hyfae fallback mirror). At least one identifier must be set; the
// hints are optional and only consulted by sources that speak HTTP.
type GetRequest struct {
	CID          string   `json:"cid,omitempty"`
	SHA256       string   `json:"sha256,omitempty"`
	URL          string   `json:"url,omitempty"`
	Fallbacks    []string `json:"fallbacks,omitempty"`
	ExpectedSize int64    `json:"expectedSize,omitempty"`
	Author       string   `json:"author,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	AuthoredAt   int64    `json:"authoredAt,omitempty"`
	Background   bool     `json:"background,omitempty"`
	// Ephemeral is an explicit review: resolve and verify bytes without
	// admitting them to the durable media store or retention inventory.
	Ephemeral bool `json:"ephemeral,omitempty"`
}

// GetResponse is a resolved blob: where the bytes came from, where they
// are now, and the verified identity.
type GetResponse struct {
	Source        string `json:"source"`
	Path          string `json:"path"`
	SHA256        string `json:"sha256"`
	CID           string `json:"cid,omitempty"`
	Kept          bool   `json:"kept"`
	Transient     bool   `json:"transient"`
	NotKeptReason string `json:"notKeptReason,omitempty"`
}

// PinRequest names a blob by CID for pin/unpin.
type PinRequest struct {
	CID string `json:"cid"`
}

// StatsRequest is empty; the stats surface is deliberately minimal.
type StatsRequest struct{}

// StatsResponse is the store's footprint and provenance counters.
type StatsResponse struct {
	TotalBytes           int64                         `json:"totalBytes"`
	PinnedBytes          int64                         `json:"pinnedBytes"`
	PinnedCount          int                           `json:"pinnedCount"`
	CacheCount           int                           `json:"cacheCount"`
	TotalCount           int                           `json:"totalCount"`
	LatestLastAccessUnix int64                         `json:"latestLastAccessUnix"`
	Physical             repository.MediaPhysicalUsage `json:"physical"`
	PhysicalSemantics    string                        `json:"physicalSemantics"`
	AuthorshipSemantics  string                        `json:"authorshipSemantics"`
}

func (m *Media) Operations() []module.Operation {
	return []module.Operation{
		module.Op("put", m.handlePut),
		module.Op("get", m.handleGet),
		module.Op("pin", m.handlePin),
		module.Op("unpin", m.handleUnpin),
		module.Op("stats", m.handleStats),
		// The transport settings (turn/blossom defaults ticket): the
		// reader-configurable mirror and TURN relays, persisted in the
		// node's settings table. Blossom applies on the next put; TURN
		// applies on the next boot (the leg's ICE list is built there).
		module.Op("transport.get", m.handleTransportGet),
		module.Op("transport.set", m.handleTransportSet),
		// The upload outbox (wasm-e2e ticket 02's store->respond
		// reorder): the put's mirror fan-out runs in the background;
		// the outbox is the reader's window onto it — list what is
		// pending/failed/done, retry a failed one, cancel one that
		// should not land.
		module.Op("outbox.list", m.handleOutboxList),
		module.Op("outbox.get", m.handleOutboxGet),
		module.Op("outbox.retry", m.handleOutboxRetry),
		module.Op("outbox.enqueue", m.handleOutboxEnqueue),
		module.Op("outbox.cancel", m.handleOutboxCancel),
	}
}

// OutboxListResponse is outbox.list's payload: every row newest-first.
type OutboxListResponse struct {
	Rows         []repository.MediaOutboxRow `json:"rows"`
	PendingCount int                         `json:"pendingCount"`
}

func (m *Media) handleOutboxList(ctx context.Context, req OutboxListRequest) (OutboxListResponse, error) {
	if m.ownerStore == nil {
		return OutboxListResponse{}, nil
	}
	rows, err := m.ownerStore.Media().OutboxList(ctx, req.Limit)
	if err != nil {
		return OutboxListResponse{}, err
	}
	pending, err := m.ownerStore.Media().OutboxCountPending(ctx)
	if err != nil {
		return OutboxListResponse{}, err
	}
	return OutboxListResponse{Rows: rows, PendingCount: pending}, nil
}

// OutboxGetResponse is outbox.get's payload.
type OutboxGetResponse struct {
	Row repository.MediaOutboxRow `json:"row"`
}

func (m *Media) handleOutboxGet(ctx context.Context, req OutboxGetRequest) (OutboxGetResponse, error) {
	if m.ownerStore == nil {
		return OutboxGetResponse{}, repository.ErrNotFound
	}
	row, err := m.ownerStore.Media().OutboxGet(ctx, req.CID)
	if err != nil {
		return OutboxGetResponse{}, err
	}
	return OutboxGetResponse{Row: row}, nil
}

// OutboxGetRequest names one row.
type OutboxGetRequest struct {
	CID string `json:"cid"`
}

// OutboxListRequest caps the listing; 0 means a default page.
type OutboxListRequest struct {
	Limit int `json:"limit"`
}

// handleOutboxEnqueue starts (or resumes) mirroring for a blob the store
// already holds. It never re-stores or rewrites the blob's identity. Uploaded
// and pending rows deduplicate; a failed row resumes with the same upload path
// as retry. This is the availability node's re-mirror primitive.
// EnqueueMirror is the sibling seam used by sharing publication rules. It
// preserves the outbox's existing dedupe and never rewrites blob identity.
func (m *Media) EnqueueMirror(ctx context.Context, cid string) error {
	_, err := m.handleOutboxEnqueue(ctx, OutboxGetRequest{CID: cid})
	return err
}

func (m *Media) handleOutboxEnqueue(ctx context.Context, req OutboxGetRequest) (struct{}, error) {
	if m.ownerStore == nil {
		return struct{}{}, fmt.Errorf("media: outbox needs a store")
	}
	blob, err := m.ownerStore.Media().Get(ctx, req.CID)
	if err != nil {
		return struct{}{}, fmt.Errorf("media: enqueue upload: %w", err)
	}
	row, err := m.ownerStore.Media().OutboxGet(ctx, req.CID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return struct{}{}, err
	}
	if err == nil && (row.State == repository.MediaUploadUploaded || row.State == repository.MediaUploadPending) {
		return struct{}{}, nil
	}
	if err := m.ownerStore.Media().OutboxPut(ctx, req.CID, blob.SHA256, m.nowUnix()); err != nil {
		return struct{}{}, err
	}
	go m.uploadToMirror(req.CID, blob.SHA256, blob.DataPath)
	return struct{}{}, nil
}

// handleOutboxRetry re-queues a failed upload: the state resets to
// pending and the fan-out goroutine starts again. A retry on a row in
// any other state is a request error — cancel is the op for pending
// rows, uploaded rows have nothing to retry.
func (m *Media) handleOutboxRetry(ctx context.Context, req OutboxGetRequest) (struct{}, error) {
	if m.ownerStore == nil {
		return struct{}{}, fmt.Errorf("media: outbox needs a store")
	}
	row, err := m.ownerStore.Media().OutboxGet(ctx, req.CID)
	if err != nil {
		return struct{}{}, err
	}
	if row.State != repository.MediaUploadFailed {
		return struct{}{}, fmt.Errorf("media: cannot retry upload in state %s (only failed)", row.State)
	}
	sha256Hex := row.SHA256
	// Reset to pending; the fan-out's own row writes (uploaded/failed)
	// are all state-guarded on pending, so this ordering is safe.
	if err := m.ownerStore.Media().OutboxPut(ctx, req.CID, sha256Hex, m.nowUnix()); err != nil {
		return struct{}{}, err
	}
	blob, err := m.ownerStore.Media().Get(ctx, req.CID)
	if err != nil {
		return struct{}{}, fmt.Errorf("media: retry upload: %w", err)
	}
	go m.uploadToMirror(req.CID, sha256Hex, blob.DataPath)
	return struct{}{}, nil
}

// handleOutboxCancel marks a pending upload canceled. The fan-out
// goroutine re-reads the row before starting and after landing; a
// canceled row abandons the mirror copy (the local blob is the
// reader's either way).
func (m *Media) handleOutboxCancel(ctx context.Context, req OutboxGetRequest) (struct{}, error) {
	if m.ownerStore == nil {
		return struct{}{}, fmt.Errorf("media: outbox needs a store")
	}
	row, err := m.ownerStore.Media().OutboxGet(ctx, req.CID)
	if err != nil {
		return struct{}{}, err
	}
	if row.State != repository.MediaUploadPending {
		return struct{}{}, fmt.Errorf("media: cannot cancel upload in state %s (only pending)", row.State)
	}
	return struct{}{}, m.ownerStore.Media().OutboxSetCanceled(ctx, req.CID, m.nowUnix())
}

// settings keys the transport configuration persists under.
const (
	settingBlossomServer  = "media.blossomServer"
	settingTurnServersKey = "media.turnServers"
)

// TurnServer is the wire shape of one TURN relay entry — rtc.ICEServer
// verbatim (media already imports rtc for the WebRTC tier; modules do
// not duplicate a type their transport layer owns). The URL carries no
// credentials: the browser's RTCPeerConnection constructor rejects
// turn:user:pass@host outright ("Both username and credential are
// required when the URL scheme is turn") and pion's native
// stun.ParseURI cannot parse the opaque userinfo form — userinfo-in-URL
// is the shape that broke every wasm WebRTC transfer with "unknown pc".
type TurnServer = rtc.ICEServer

// DefaultBlossomServer and DefaultTurnServers are the out-of-the-box
// transport settings the module reports through transport.get and the
// composition root applies when no persisted override exists. They
// live here, not in cmd/hyfae_ffi, because transport.get must answer
// the same values the engine boot would use — the settings screen
// shows what is actually in effect, not blanks that only look empty
// because the default happens to come from a file it cannot see.
// The composition root's own constants (cmd/hyfae_ffi's
// defaultBlossomServer, wire_webrtc.go's defaultTurnServers) are
// DELETED by this change; this module is their one home now.
const DefaultBlossomServer = "https://cdn.hzrd149.com"

// The public metered.ca open relay: published credentials, multi-port
// (media-webrtc ticket 09). A host that runs its own coturn overrides
// via transport.set; relayed third-party media is the trade the
// default makes. Credentials are STRUCTURED fields, not userinfo in
// the URL: the browser's RTCPeerConnection constructor rejects
// turn:user:pass@host ("Both username and credential are required
// when the URL scheme is turn"), and pion's native stun.ParseURI
// cannot parse the opaque userinfo form — the userinfo shape is what
// broke every wasm WebRTC transfer with "unknown pc".
var DefaultTurnServers = []TurnServer{
	{
		URL:      "turn:openrelay.metered.ca:80?transport=udp",
		Username: "openrelayproject", Credential: "openrelayproject",
	},
	{
		URL:      "turn:openrelay.metered.ca:80?transport=tcp",
		Username: "openrelayproject", Credential: "openrelayproject",
	},
	{
		URL:      "turn:openrelay.metered.ca:443?transport=udp",
		Username: "openrelayproject", Credential: "openrelayproject",
	},
	{
		URL:      "turn:openrelay.metered.ca:443?transport=tcp",
		Username: "openrelayproject", Credential: "openrelayproject",
	},
}

// The wire value that turns the mirror off: "off" in transport.set
// (or the boot config) means P2P-only — no upload attempt, no HTTP
// URL in the post's imeta. transport.get reports it verbatim so the
// settings screen can distinguish "an empty field falling back to the
// default" from "deliberately off", which the previous
// stored-values-only answer conflated.
const BlossomOff = "off"

// TransportConfigResponse is what the settings screen reads.
type TransportConfigResponse struct {
	BlossomServer string       `json:"blossomServer"`
	TurnServers   []TurnServer `json:"turnServers"`
}

// TransportSetRequest names the fields the settings screen writes. Nil
// leaves the field alone; an empty string/list clears it back to the
// engine's built-in default. The string "off" turns the mirror off
// entirely (P2P-only puts) — the deliberate-off state transport.get
// reports verbatim, distinct from empty-falls-back-to-default.
type TransportSetRequest struct {
	BlossomServer *string       `json:"blossomServer,omitempty"`
	TurnServers   *[]TurnServer `json:"turnServers,omitempty"`
}

// transportConfigured reads the persisted overrides, resolved against
// the module's defaults: an unset field answers the default (so
// transport.get shows what the engine actually uses, and the settings
// screen's empty-field-save writes nothing surprising), an explicit
// "off" answers "off" verbatim (deliberate P2P-only, not a blank).
// The stored-values-only answer this replaces made the screen show
// blanks that silently meant cdn.hzrd149.com — a default the reader
// could not see or override knowingly.
func (m *Media) transportConfigured(ctx context.Context) (string, []TurnServer, error) {
	if m.ownerStore == nil {
		return DefaultBlossomServer, append([]TurnServer(nil), DefaultTurnServers...), nil
	}
	blossom := ""
	if v, err := m.ownerStore.Settings().Get(ctx, settingBlossomServer); err == nil {
		blossom = strings.TrimSpace(v)
	}
	if blossom == "" {
		blossom = DefaultBlossomServer
	}
	turn, turnSet := ([]TurnServer)(nil), false
	if v, err := m.ownerStore.Settings().Get(ctx, settingTurnServersKey); err == nil && v != "" {
		if err := json.Unmarshal([]byte(v), &turn); err != nil {
			turn = nil
		} else if len(turn) == 0 {
			// An explicitly-stored empty list is the settings screen's
			// "clear" — the same default-falls-back state an unset key
			// is, not a TURN-less configuration the reader built
			// on purpose (deliberate-off is the mirror's "off" sentinel;
			// TURN has no off — the leg always has STUN).
			turn, turnSet = nil, false
		} else {
			turnSet = true
		}
	}
	if !turnSet {
		turn = append([]TurnServer(nil), DefaultTurnServers...)
	}
	return blossom, turn, nil
}

func (m *Media) handleTransportGet(ctx context.Context, _ struct{}) (TransportConfigResponse, error) {
	blossom, turn, err := m.transportConfigured(ctx)
	if err != nil {
		return TransportConfigResponse{}, err
	}
	return TransportConfigResponse{BlossomServer: blossom, TurnServers: turn}, nil
}

// handleTransportSet persists the reader's overrides and applies the
// Blossom mirror live (the put fan-out reads the field on the next
// put). TURN's ICE list is built at engine boot, so it applies on the
// next boot — the settings screen says so. "off" persists verbatim and
// empties the live mirror (P2P-only from the next put); an empty
// string clears the stored override, and the live mirror falls back
// to the module default.
func (m *Media) handleTransportSet(ctx context.Context, req TransportSetRequest) (struct{}, error) {
	if req.BlossomServer != nil {
		v := strings.TrimSpace(*req.BlossomServer)
		if err := m.ownerStore.Settings().Save(ctx, settingBlossomServer, v); err != nil {
			return struct{}{}, err
		}
		if v == BlossomOff {
			v = ""
		} else if v == "" {
			// A cleared field restores the module default live too —
			// the next put would otherwise run P2P-only until reboot,
			// contradicting what transport.get now reports.
			v = DefaultBlossomServer
		}
		m.SetBlossomServer(v)
	}
	if req.TurnServers != nil {
		b, err := json.Marshal(*req.TurnServers)
		if err != nil {
			return struct{}{}, err
		}
		if err := m.ownerStore.Settings().Save(ctx, settingTurnServersKey, string(b)); err != nil {
			return struct{}{}, err
		}
	}
	return struct{}{}, nil
}

// handlePut blockstores a file: derive its identity (sha256 plus the CID the
// bytes are retrievable by), copy the bytes into the content-addressed store,
// and index it pinned — my uploads are mine to keep. Fan-out (seeding to the
// swarm, uploading to a configured Blossom server) is a policy decision layered
// above this op by the composition root; this op guarantees local storage.
//
// Two properties this op had not had before ticket 04, both of them about
// attachments the size of a camera photo rather than a text snippet:
//
//   - The identity is decided before anything is announced. The CID returned
//     here is what the composer folds into the post's imeta tag, so it has to
//     be the CID the fan-out seeds the bytes under — see addressContent for the
//     rule. Getting it wrong is invisible to the uploader (their own view reads
//     the disk, not the name) and total for everybody else.
//   - Nothing buffers the attachment. Hashing, chunking and the store copy are
//     each a streaming pass over the file, so a screen recording costs a
//     chunk-sized buffer rather than its own size in RAM.
func (m *Media) handlePut(ctx context.Context, req PutRequest) (PutResponse, error) {
	if (req.FilePath == "") == (req.DataBase64 == "") {
		return PutResponse{}, fmt.Errorf("media: exactly one of filePath and dataBase64 is required")
	}
	source := req.FilePath
	if req.DataBase64 != "" {
		data, err := base64.StdEncoding.DecodeString(req.DataBase64)
		if err != nil {
			return PutResponse{}, fmt.Errorf("media: dataBase64 is not valid base64: %w", err)
		}
		// Stage the wire bytes into the twin so the rest of the op reads
		// a seekable source exactly as it would a disk file — identity,
		// verify and store see no difference between the two inputs.
		staged, err := blobfile.CreateTemp("", "put-*")
		if err != nil {
			return PutResponse{}, fmt.Errorf("media: stage upload: %w", err)
		}
		if _, err := staged.Write(data); err != nil {
			return PutResponse{}, fmt.Errorf("media: stage upload: %w", err)
		}
		if err := staged.Close(); err != nil {
			return PutResponse{}, fmt.Errorf("media: stage upload: %w", err)
		}
		source = staged.Name()
		defer blobfile.Remove(source)
	}
	src, err := blobfile.Open(source)
	if err != nil {
		return PutResponse{}, fmt.Errorf("media: read file: %w", err)
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return PutResponse{}, fmt.Errorf("media: read file: %w", err)
	}

	rootCID, sha256Hex, size, err := addressContent(src, info.Size())
	if err != nil {
		return PutResponse{}, err
	}

	// addressContent consumed the file to learn what it is; the store copy reads
	// it again. (If the file changed between the two passes, the bytes stored
	// here will fail their own sha256 on the next read and handleGet drops the
	// row like any other corrupt blob — the hash is the backstop, so this does
	// not need a lock on the user's attachment.)
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return PutResponse{}, fmt.Errorf("media: rewind for store: %w", err)
	}
	path, err := m.storeBlob(rootCID, src)
	if err != nil {
		return PutResponse{}, err
	}
	if err := m.store.Put(ctx, repository.MediaBlob{
		CID:      rootCID,
		SHA256:   sha256Hex,
		DataPath: path,
		Size:     size,
		Pinned:   true,
	}); err != nil {
		return PutResponse{}, fmt.Errorf("media: index blob: %w", err)
	}
	if err := m.store.Touch(ctx, rootCID, m.nowUnix()); err != nil {
		return PutResponse{}, err
	}
	m.evictOverBudget(ctx)
	m.mu.Lock()
	onPut := m.onPut
	m.mu.Unlock()
	if onPut != nil {
		// Fan-out is an availability boost layered on top of local
		// storage, which has already happened — a seeding failure never
		// fails the put.
		if err := onPut(ctx, rootCID, sha256Hex, path); err != nil {
			m.warn("media: put fan-out failed", "cid", rootCID, "err", err)
		}
	}
	// The write fan-out's HTTP leg (media-webrtc tickets 06/07) no
	// longer holds the put hostage (wasm-e2e ticket 02's store->respond
	// reorder): the mirror upload — tens of seconds on a slow server —
	// ran inside the put, so a phone photo's post waited for it and the
	// "took really long to post" report was that await. Now the put
	// returns the identity the composer needs the moment the store has
	// it, the post publishes P2P-first (imeta cid+sha is the complete
	// address; the URL is an availability boost, not the identity), and
	// the upload runs here, in the background, tracked in the outbox
	// the reader can watch, retry or cancel.
	if m.ownerStore != nil {
		if err := m.ownerStore.Media().OutboxPut(ctx, rootCID, sha256Hex, m.nowUnix()); err != nil {
			m.warn("media: outbox record failed", "cid", rootCID, "err", err)
		} else {
			go m.uploadToMirror(rootCID, sha256Hex, path)
		}
	}
	return PutResponse{CID: rootCID, SHA256: sha256Hex, Size: size}, nil
}

// uploadToMirror is the background half of the put fan-out: one
// blossomUpload attempt, the outbox row tracking the outcome. Cancel is
// honored by re-reading the row at the start — a reader who canceled
// between the put and this goroutine's first step abandons the mirror
// copy; the local blob is theirs either way. The row's state-guarded
// writes (pending-only) mean a retry racing a slow landing cannot
// double-write.
func (m *Media) uploadToMirror(cid, sha256Hex, dataPath string) {
	ctx, cancel := context.WithTimeout(context.Background(), blossomUploadTimeout)
	defer cancel()
	if m.ownerStore == nil {
		return
	}
	row, err := m.ownerStore.Media().OutboxGet(ctx, cid)
	if err == nil && row.State != repository.MediaUploadPending {
		return // canceled (or retried into a newer attempt) before we ran
	}
	m.mu.Lock()
	blossomServer := m.blossomServer
	signer := m.identity
	m.mu.Unlock()
	if blossomServer == "" || signer == nil {
		return
	}
	url, err := blossomUpload(ctx, signer, blossomServer, sha256Hex, dataPath)
	if err != nil {
		m.warn("media: blossom upload failed", "cid", cid, "err", err)
		_ = m.ownerStore.Media().OutboxSetFailed(ctx, cid, err.Error(), m.nowUnix())
		return
	}
	if err := m.ownerStore.Media().OutboxSetUploaded(ctx, cid, url, m.nowUnix()); err != nil {
		m.warn("media: outbox update failed", "cid", cid, "err", err)
	}
}

// handleGet resolves a blob through the fixed priority: the local
// store, then each added source in order. A source's bytes are
// sha256-verified before they're accepted — a mismatch is that source's
// fetch failure and the walk continues, so a malicious or corrupt
// source can't poison the store, only bore it (per the ticket: hash
// verification replaces any need for WoT-ordered source preference).
// A fetched blob enters the store unpinned (cache) — share-what-you-
// have within the eviction budget.
// warn routes the media plane's warnings through the module logger
// (Provision's capture); nil falls back to the default logger, the
// pre-capture posture.
func (m *Media) warn(msg string, args ...any) {
	if m.log != nil {
		m.log.Warn(msg, args...)
		return
	}
	slog.Default().Warn(msg, args...)
}

func (m *Media) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	if req.CID == "" && req.SHA256 == "" {
		return GetResponse{}, fmt.Errorf("media: cid or sha256 is required")
	}
	if !req.Ephemeral && m.reviewRequired(ctx, req.SHA256) {
		return GetResponse{}, fmt.Errorf("media: automatic retrieval paused pending explicit review")
	}

	// Priority 1: the local store.
	blob, err := m.resolveLocal(ctx, req)
	if err == nil {
		if err := m.verifyPath(blob.DataPath, blob.SHA256); err != nil {
			if blob.Pinned && blobfile.IsVolatilePath(blob.DataPath) {
				// A PINNED row on the browser tier whose bytes are not
				// in this tab's memory is not corruption. The js
				// blobfile twin keeps bytes in a process-lifetime map
				// (ADR 0038): after a reload EVERY row's path is dead —
				// the native corrupt-file posture (drop row, re-fetch
				// heals it) applied here deletes the one durable index
				// of blobs this node owns or holds by identity, with
				// no URL mirror to re-fetch from and self as the only
				// holder. An own upload whose row was dropped was gone
				// for good (live 2026-12-06: avatars vanished every
				// restart). The row stays; the walk below still runs
				// (P2P, then HTTP when the imeta carried a mirror), and
				// a successful source re-lands the bytes under the
				// same path via adoptBlob. Unpinned (cache) rows keep
				// the native drop rule: refetchable by nature.
				m.warn("media: pinned blob bytes not in tab memory (browser tier)", "cid", blob.CID, "sha256", blob.SHA256)
			} else {
				// Corrupt local bytes fall through to the network sources
				// like any other miss — the store row is not a promise. The
				// orphaned file goes too: nothing else will ever claim it,
				// and eviction walks rows, not the filesystem. Both discards
				// are best-effort: a failed Remove/Delete here just leaves
				// the same orphan eviction would have caught anyway, not a
				// correctness problem for this read.
				_ = blobfile.Remove(blob.DataPath)
				_ = m.store.Delete(ctx, blob.CID)
				if m.chunks != nil {
					m.chunks.Release(ctx, blob.CID)
				}
			}
		} else {
			// Best-effort: a failed Touch only means this hit doesn't
			// delay the row's next eviction sweep — the read above it
			// already succeeded regardless.
			_ = m.store.Touch(ctx, blob.CID, m.nowUnix())
			return GetResponse{Source: SourceLocal, Path: blob.DataPath, SHA256: blob.SHA256, CID: blob.CID, Kept: true}, nil
		}
	}

	if response, found := m.transientGet(req); found {
		return response, nil
	}
	if m.backgroundDenied(req) {
		return GetResponse{}, fmt.Errorf("media: recent background retain-skip: %w", repository.ErrRetentionLimit)
	}
	if req.Background && req.ExpectedSize > 0 && m.retentionController() != nil {
		decision, err := m.admission(ctx, req, req.ExpectedSize)
		if err != nil {
			return GetResponse{}, err
		}
		if !decision.Allowed {
			m.denyBackground(req)
			return GetResponse{}, fmt.Errorf("media: %s: %w", decision.Reason, repository.ErrRetentionLimit)
		}
	}

	// An attachment with neither hash has nothing to verify a fetch
	// against — the ticket's own security posture ("a malicious source
	// can't poison you, only bore you") depends on every fetched byte
	// being checked, so unverifiable content is refused outright rather
	// than fetched blind. NIP-92 permits url-only attachments; a client
	// that wants them rendered has the url itself and can fetch outside
	// this plane.
	if req.SHA256 == "" {
		return GetResponse{}, fmt.Errorf("media: refusing unverifiable fetch (no sha256 on the attachment)")
	}

	// A caller-supplied CID becomes a blob key and a filename — decode
	// it before either use. A real CIDv1 base32 string cannot contain
	// path separators or ".." segments, so cid.Decode is the
	// path-traversal gate; a tag carrying "cid ../../evil" dies here.
	requestedCID := ""
	if req.CID != "" {
		if _, err := cid.Decode(req.CID); err != nil {
			return GetResponse{}, fmt.Errorf("media: invalid cid %q", req.CID)
		}
		requestedCID = req.CID
	}

	m.mu.Lock()
	sources := append([]Source{}, m.sources...)
	m.mu.Unlock()

	for _, src := range sources {
		path, err := src.Fetch(ctx, FetchQuery{
			SHA256: req.SHA256, CID: req.CID, URL: req.URL, Fallbacks: network.NormalizeMediaFallbacks(req.Fallbacks),
			Author: req.Author,
		})
		if err != nil || path == "" {
			// A real failure (not the silent ErrNotExist decline) must
			// reach the diagnostics: on Android the release build's
			// stderr is /dev/null, and a webrtc tier failure invisible
			// there cost the relay-run session its diagnosis.
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				// The attr key must be exactly "error": the log sink
				// forwards the message plus the first error-named attr
				// and drops the rest — "err" vanished from the
				// diagnostics on the phone (2026-11-23) and cost the
				// session its error text.
				m.warn("media: source failed", "kind", src.Kind(), "sha256", req.SHA256, "error", err)
			}
			continue
		}
		if err := m.verifyPath(path, req.SHA256); err != nil {
			blobfile.Remove(path) // wrong bytes; not even the temp copy stays
			continue              // try the next source
		}
		if req.Ephemeral {
			stored, blobCID, _, transientErr := m.adoptTransientBlob(path, requestedCID, req.SHA256)
			blobfile.Remove(path)
			if transientErr != nil {
				continue
			}
			return GetResponse{Source: src.Kind(), Path: stored, SHA256: req.SHA256, CID: blobCID,
				Kept: false, Transient: true, NotKeptReason: "explicit-review"}, nil
		}
		file, statErr := blobfile.Open(path)
		if statErr != nil {
			blobfile.Remove(path)
			continue
		}
		info, statErr := file.Stat()
		file.Close()
		if statErr != nil {
			blobfile.Remove(path)
			continue
		}
		m.admissionMu.Lock()
		decision, admissionErr := m.admission(ctx, req, info.Size())
		if admissionErr != nil {
			m.admissionMu.Unlock()
			blobfile.Remove(path)
			return GetResponse{}, admissionErr
		}
		if !decision.Allowed {
			if req.Background {
				m.admissionMu.Unlock()
				blobfile.Remove(path)
				m.denyBackground(req)
				return GetResponse{}, fmt.Errorf("media: %s: %w", decision.Reason, repository.ErrRetentionLimit)
			}
			stored, blobCID, _, transientErr := m.adoptTransientBlob(path, requestedCID, req.SHA256)
			m.admissionMu.Unlock()
			blobfile.Remove(path)
			if transientErr != nil {
				continue
			}
			return GetResponse{Source: src.Kind(), Path: stored, SHA256: req.SHA256, CID: blobCID,
				Kept: false, Transient: true, NotKeptReason: decision.Reason}, nil
		}
		if err := m.makeRoom(ctx, decision.SelectedMedia); err != nil {
			m.admissionMu.Unlock()
			blobfile.Remove(path)
			return GetResponse{}, err
		}
		stored, blobCID, size, adoptErr := m.adoptBlob(path, requestedCID)
		blobfile.Remove(path)
		if adoptErr != nil {
			m.admissionMu.Unlock()
			continue
		}
		if err := m.store.Put(ctx, repository.MediaBlob{
			CID: blobCID, SHA256: req.SHA256, DataPath: stored, Size: size,
		}); err != nil {
			m.admissionMu.Unlock()
			_ = blobfile.Remove(stored)
			continue
		}
		_ = m.store.Touch(ctx, blobCID, m.nowUnix())
		controlled := m.retentionController() != nil
		m.admissionMu.Unlock()
		if !controlled {
			m.evictOverBudget(ctx)
		}
		return GetResponse{Source: src.Kind(), Path: stored, SHA256: req.SHA256, CID: blobCID, Kept: true}, nil
	}
	// The HTTP tier is silent by contract, so a full walk would otherwise
	// leave only the WebRTC warning above. One line here says whether a
	// mirror address existed at all: no URL means "P2P-only content", not
	// "the mirror failed".
	m.warn(
		"media: no source supplied blob",
		"cid", req.CID,
		"sha256", req.SHA256,
		"hasURL", req.URL != "",
		"fallbacks", len(req.Fallbacks),
	)
	return GetResponse{}, fmt.Errorf("media: no source could supply %s", req.CID)
}

// adoptBlob moves a source's verified temp file into this node's store and
// reports where it landed, the CID it is indexed under, and its size.
//
// The CID is the caller's when the imeta tag carried one — that is the address
// the network is already using — and otherwise whatever the bytes themselves
// produce, through the same rule handlePut applies. The second half matters
// more than it looks: an attachment named only by url and sha256 (NIP-92 allows
// it, other clients emit it) would otherwise be indexed under the raw leaf for
// a file whose blocks live under a DAG root, so this node's own later lookup by
// the announced CID would miss and re-fetch a blob it already holds — the same
// two-names-for-one-blob defect as ticket 04, one layer down.
func (m *Media) adoptBlob(srcPath, requestedCID string) (storedPath, blobCID string, size int64, err error) {
	f, err := blobfile.Open(srcPath)
	if err != nil {
		return "", "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", "", 0, err
	}

	blobCID = requestedCID
	if blobCID == "" {
		if blobCID, _, _, err = addressContent(f, info.Size()); err != nil {
			return "", "", 0, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", "", 0, err
		}
	}

	storedPath, err = m.storeBlob(blobCID, f)
	if err != nil {
		return "", "", 0, err
	}
	return storedPath, blobCID, info.Size(), nil
}

// PinResponse acknowledges a pin or unpin.
type PinResponse struct {
	Pinned bool `json:"pinned"`
}

func (m *Media) handlePin(ctx context.Context, req PinRequest) (PinResponse, error) {
	if req.CID == "" {
		return PinResponse{}, fmt.Errorf("media: cid is required")
	}
	if err := m.store.SetPinned(ctx, req.CID, true); err != nil {
		return PinResponse{}, err
	}
	return PinResponse{Pinned: true}, nil
}

func (m *Media) handleUnpin(ctx context.Context, req PinRequest) (PinResponse, error) {
	if req.CID == "" {
		return PinResponse{}, fmt.Errorf("media: cid is required")
	}
	if err := m.store.SetPinned(ctx, req.CID, false); err != nil {
		return PinResponse{}, err
	}
	m.evictOverBudget(ctx)
	return PinResponse{Pinned: false}, nil
}

func (m *Media) handleStats(ctx context.Context, _ StatsRequest) (StatsResponse, error) {
	stats, err := m.store.SizeStats(ctx)
	if err != nil {
		return StatsResponse{}, err
	}
	pinned, err := m.store.ListPinned(ctx)
	if err != nil {
		return StatsResponse{}, err
	}
	evictable, err := m.store.ListEvictable(ctx)
	if err != nil {
		return StatsResponse{}, err
	}
	response := StatsResponse{
		TotalBytes:          stats.Total,
		PinnedBytes:         stats.Pinned,
		PinnedCount:         len(pinned),
		CacheCount:          len(evictable),
		TotalCount:          len(pinned) + len(evictable),
		PhysicalSemantics:   "Physical fields measure actual unique files, not size_bytes sums or a returned media page.",
		AuthorshipSemantics: "Pinned is an explicit retention flag and does not prove local authorship; use signed attachment attribution separately.",
	}
	unavailable := repository.ByteMeasurement{State: repository.MeasurementUnavailable, Reason: "physical accounting is unavailable for this media repository"}
	response.Physical = repository.MediaPhysicalUsage{
		PayloadBytes: unavailable, PinnedPayloadBytes: unavailable, UnpinnedPayloadBytes: unavailable,
		UnsharedChunkBytes: unavailable, SharedChunkBytes: unavailable, ManifestBytes: unavailable,
	}
	if snapshot, ok, err := m.accountingSnapshot(ctx); err != nil {
		return StatsResponse{}, err
	} else if ok {
		response.Physical = snapshot.Physical.Media
		for _, media := range snapshot.Media {
			if media.LastAccess > response.LatestLastAccessUnix {
				response.LatestLastAccessUnix = media.LastAccess
			}
		}
	}
	return response, nil
}

// resolveLocal finds a held blob by either key, preferring the CID. A
// request may carry a CID this node never derived (a UnixFS-DAG root
// from a swarm-put client, say) while the blob is indexed under its
// sha256 — one-key lookup would miss it and re-fetch over the network,
// so both are consulted, exactly like heldBy's dedup check.
//
// A row whose path names the shipped demo artifact's runtime key
// (/opfs/<p8>/media/<cid> — the js blobfile twin's in-RAM key, written
// by the ship tool because the artifact is tier-agnostic) resolves on
// native to this tier's own media dir: the dataDir this engine booted
// with. The rewrite is read-side, not a row fix — the artifact's rows
// stay exactly as shipped, one string everywhere, and each tier's
// storage answers it under its own layout.
//
// On js the rewrite must NOT happen: there dataDir is "/opfs" (the
// root every slot lives under), and the staged bytes sit keyed under
// the SLOT's own /opfs/<p8>/media/<cid> — the exact string the row
// carries. Rewriting to dataDir/media would point the read at
// /opfs/media/<cid>, which was never staged. Only the native tier
// needs the row's canonical key mapped onto its os layout; the js
// twin's RAM store answers the row's own key directly.
func (m *Media) resolveLocal(ctx context.Context, req GetRequest) (repository.MediaBlob, error) {
	blob, err := m.resolveLocalRow(ctx, req)
	if err != nil {
		return blob, err
	}
	blob.DataPath = m.effectiveMediaPath(blob.DataPath)
	return blob, nil
}

// effectiveMediaPath maps the shipped artifact's canonical media key
// onto this tier's own layout: on native, the dataDir the engine
// booted with; on js, the key itself (the in-RAM store is keyed by it).
// A row whose path does not name the shipped key (every blob this
// node wrote itself) passes through unchanged.
func (m *Media) effectiveMediaPath(path string) string {
	if !strings.HasPrefix(path, "/opfs/") {
		return path
	}
	return effectiveMediaPathForTier(path, m.dataDir)
}

func (m *Media) resolveLocalRow(ctx context.Context, req GetRequest) (repository.MediaBlob, error) {
	if req.CID != "" {
		b, err := m.store.Get(ctx, req.CID)
		if err == nil {
			return b, nil
		}
		if !errors.Is(err, repository.ErrNotFound) && !errors.Is(err, os.ErrNotExist) {
			return repository.MediaBlob{}, err
		}
	}
	if req.SHA256 != "" {
		return m.store.GetBySHA256(ctx, req.SHA256)
	}
	return repository.MediaBlob{}, os.ErrNotExist
}

// verifyPath hashes the file at path and compares. The one boundary
// every byte crossing into this node passes through — callers never
// invoke it without a hash (unverifiable fetches are refused earlier
// in handleGet), so an empty wantSHA256 here is a programming error
// treated as a verification failure, not trusted.
func (m *Media) verifyPath(path, wantSHA256 string) error {
	return verifyPathSHA256(path, wantSHA256)
}

func verifyPathSHA256(path, wantSHA256 string) error {
	if wantSHA256 == "" {
		return fmt.Errorf("media: verify with no expected sha256")
	}
	f, err := blobfile.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != wantSHA256 {
		return fmt.Errorf("media: sha256 mismatch: want %s got %s", wantSHA256, got)
	}
	return nil
}

// storeBlob writes the bytes read from src into the content-addressed store
// directory under cidStr and returns their path, copying rather than taking a
// buffer so a large blob never has to exist in memory to be stored.
//
// cidStr must already have passed cid.Decode (the handleGet gate) — that check
// is what makes it safe as a filename. A partial write (a full disk, a killed
// process) is removed rather than left behind: eviction walks store rows, not
// the filesystem, so an orphan here would be an orphan forever — and a
// half-written blob at the right path would be handed to the next reader, whose
// sha256 check would drop the row anyway.
func (m *Media) storeBlob(cidStr string, src io.Reader) (string, error) {
	dir := filepath.Join(m.dataDir, "media")
	if err := blobfile.MkdirAll(dir); err != nil {
		return "", fmt.Errorf("media: create store dir: %w", err)
	}
	path := filepath.Join(dir, cidStr)
	f, err := blobfile.Create(path)
	if err != nil {
		return "", fmt.Errorf("media: write blob: %w", err)
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		blobfile.Remove(path)
		return "", fmt.Errorf("media: write blob: %w", err)
	}
	if err := f.Close(); err != nil {
		blobfile.Remove(path)
		return "", fmt.Errorf("media: write blob: %w", err)
	}
	return path, nil
}

// evictOverBudget walks the evictable list, oldest-accessed first,
// deleting blobs until the cache fits the budget. Pinned blobs are
// never on the list, so no budget can ever claim them.
func (m *Media) evictOverBudget(ctx context.Context) {
	if m.retentionController() != nil {
		if _, err := m.enforceRetention(ctx); err != nil {
			m.warn("media: retention enforcement", "err", err)
		}
		return
	}
	m.purgeMu.Lock()
	defer m.purgeMu.Unlock()
	m.mu.Lock()
	budget := m.cacheBudget
	m.mu.Unlock()
	if budget <= 0 {
		return
	}
	evictable, err := m.store.ListEvictable(ctx)
	if err != nil {
		return
	}
	var held int64
	for _, b := range evictable {
		held += b.Size
	}
	for _, b := range evictable {
		if held <= budget {
			return
		}
		if err := blobfile.Remove(b.DataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			continue
		}
		_ = m.store.Delete(ctx, b.CID)
		if m.chunks != nil {
			m.chunks.Release(ctx, b.CID)
		}
		held -= b.Size
	}
}

// SHA256ToCID derives the raw-leaf CIDv1 for a sha256 hex digest — the same
// content addressing established at the pre-v3 pkg/swarm cutover (ADR 0012): CIDv1, SHA2-256
// multihash, raw codec.
//
// That is the whole file's address exactly when the file is one block: a
// single-chunk UnixFS DAG collapses to a lone raw leaf, so for those sizes this
// and a chunked put agree by construction. It is NOT the address of anything
// larger — a multi-chunk file roots at a dag-pb node over its chunks, which no
// hash of the whole file produces. Ticket 04 was exactly that mistake, made
// here and believed because the sentence this comment used to carry ended at
// "matches what a chunked put of the same bytes would root at" without saying
// how small "small-file" had to be. Anything that has to cope with a real
// camera roll names its blobs through addressContent instead.
func SHA256ToCID(hexHash string) (cid.Cid, error) {
	hashBytes, err := hex.DecodeString(hexHash)
	if err != nil {
		return cid.Undef, fmt.Errorf("invalid hex hash: %w", err)
	}
	if len(hashBytes) != 32 {
		return cid.Undef, fmt.Errorf("expected 32 bytes for SHA256, got %d", len(hashBytes))
	}
	mh, err := multihash.Encode(hashBytes, multihash.SHA2_256)
	if err != nil {
		return cid.Undef, fmt.Errorf("multihash encode: %w", err)
	}
	return cid.NewCidV1(cid.Raw, mh), nil
}

// addressContent is the module's naming rule, in one place: it consumes r and
// reports the sha256 of the whole file, the CID a peer can retrieve those bytes
// by, and how many bytes were read.
//
// Below one chunk the answer is the raw leaf, hashed directly. Above it the
// bytes go through pkg/chunking — the same splitter, link cap, raw-leaf setting
// and balanced layout the chunkstore's PutFileChunked (the pre-v3 pkg/swarm home is retired) uses when it seeds this file to
// the swarm — and the DAG root is the name. The DAG is built over a service that
// discards the blocks because this store keeps whole files: the chunks are worth
// computing and not worth keeping.
//
// sizeHint is not a convenience: the branch has to be chosen before the bytes
// are read, and a file's recorded size is what a Stat costs. The returned size
// is what this pass actually read, so the identity, the row and the blob on disk
// all describe the same bytes.
//
// pkg/chunking holds the recipe so that this and the swarm's seeding cannot
// drift. That drift is what ticket 04 was: the module announcing a raw-leaf CID
// while the bytes were seeded under a DAG root, which reads to the uploader as a
// successful upload and to every other node as a blob that does not exist.
func addressContent(r io.Reader, sizeHint int64) (rootCID, sha256Hex string, size int64, err error) {
	if !chunking.Chunked(sizeHint) {
		h := sha256.New()
		size, err = io.Copy(h, r)
		if err != nil {
			return "", "", 0, fmt.Errorf("media: hash file: %w", err)
		}
		sha256Hex = hex.EncodeToString(h.Sum(nil))
		root, err := SHA256ToCID(sha256Hex)
		if err != nil {
			return "", "", 0, fmt.Errorf("media: derive cid: %w", err)
		}
		return root.String(), sha256Hex, size, nil
	}

	root, gotSHA, gotSize, err := chunking.Layout(chunking.DiscardDAGService(), r)
	if err != nil {
		return "", "", 0, fmt.Errorf("media: chunk file: %w", err)
	}
	return root.String(), gotSHA, gotSize, nil
}

// Fixture is the test-visible twin of the put path's hashing: known
// bytes plus the sha256 identity the module must derive for them. Lives
// here (not in the test package) so the fixture and the module can
// never disagree on how identity is derived.
type Fixture struct {
	Bytes  []byte
	SHA256 string
}

// SumFixture derives a Fixture for known bytes.
func SumFixture(data []byte) Fixture {
	sum := sha256.Sum256(data)
	return Fixture{Bytes: data, SHA256: hex.EncodeToString(sum[:])}
}

// nowUnix is the module-clock accessor behind every Touch — the
// context's own Now, falling back to wall time only if this instance
// was never provisioned (a zero Media built directly by a test double).
func (m *Media) nowUnix() int64 {
	if m.now != nil {
		return m.now().Unix()
	}
	return time.Now().Unix()
}
