// Package profile puts NIP-01 kind-0 metadata (usernames, avatars)
// on the module surface (kind-0-profiles ticket 03): the standard
// every Nostr client already speaks, so a name or picture set in any
// of them arrives here through this module's subscription and every
// feed this node renders shows it — and the local user can set their
// own, which no screen could before ("Profile editor coming soon").
//
// Storage is the nodes table the repository already carried
// (pubkey-keyed, now with name/avatar columns and a created_at
// guard). The ingest path is deliberately unopinionated: any
// author's kind-0 is stored — a profile is public self-description,
// not a trust statement, so a stranger's name is exactly as real as
// a friend's. Display precedence is the NIP-01 one: display_name
// when present, else name; the wire picture field is the avatar.
package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/nbd-wtf/go-nostr"

	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func init() {
	module.Register(&Profile{})
}

// KindMetadata is the wire kind of profile metadata (NIP-01): a
// replaceable event whose content is a JSON object of profile
// fields. Not a Hyfae extension — the whole point is that every
// standard Nostr client's profiles arrive unmodified.
const KindMetadata = nostr.KindProfileMetadata

// Profile is the module. All state is captured once, at Provision,
// from module.Context — nothing here is constructed or resolved on
// its own.
type Profile struct {
	nodes repository.NodeRepository
	// notes is where the kind-0 events themselves are persisted (id +
	// verbatim Raw bytes), so a peer's name-search answer can be
	// fetched back from this node through the normal Have->fetch
	// handshake (user-search ticket 01): the nodes row carries the
	// parsed metadata for local reads, the note row carries the
	// servable event. A nil notes repo (no store) is tolerated by the
	// ingest path skipping the event write, never the metadata write
	// -- the profile this node renders must not depend on the
	// network-answer half existing.
	notes   repository.NoteRepository
	signer  identity.Signer
	publish messaging.Publisher
	outbox  module.OutboxRecorder
	self    string
	// now is the clock every timestamped write stamps from, the same
	// commit-stamped rule follow's edition carries: never a clock read
	// at send time, or a delayed publish could stamp newer than a later
	// set's and ingest's guard could not tell them apart.
	now func() time.Time
	// conn is the relayhost's ConnectionManager behind profile.fetch,
	// resolved the same way the post module resolves its own routing
	// seam. Nil in an engine without that host — fetch then reports
	// nothing fetched, the same optional-by-design degrade post's
	// feed routing carries.
	conn *network.ConnectionManager
	// view is the same relayhost sibling's NetworkView (network-pooling
	// ticket 10): the profile read surfaces the pubkey's published
	// capabilities — the hyfae-node line. Nil without the host.
	view *network.NetworkView
	// follows and wot feed the EMPTY-request derivation of profile.fetch
	// (network-map-v2 ticket 05). A nil leg degrades the set to the
	// other half, never a boot failure — Validate asks for an identity
	// and a nodes store, nothing more.
	follows repository.FollowRepository
	wot     repository.WoTRepository
	// selfProfileCache fires each time this node learns self's name or
	// avatar — a set from the reader, or a kind-0 of self's arriving
	// over the network — so the composition root can cache it where a
	// locked app can still show it (multi-account ticket 02: the
	// account picker reads its slot records before any engine exists).
	// Nil by default; the hook is a leaf, never consulted back, and a
	// panicking or slow hook is the host's own problem the same way a
	// panicking store Save would be.
	selfProfileCache func(name, avatarURL string)
	// notify is the host's notification sink (ADR 0024): the live
	// profile-updated patch the frontend's shared author-profile cache
	// consumes. Nil in a store-less test shape — the notification is
	// presentation, never load-bearing for the module's own reads.
	notify module.Notifier
}

var (
	_ module.Provisioner = (*Profile)(nil)
	_ module.Validator   = (*Profile)(nil)
	_ module.Handler     = (*Profile)(nil)
	_ module.Subscriber  = (*Profile)(nil)
	_ module.Worker      = (*Profile)(nil)
)

func (*Profile) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "profile",
		New: func() module.Module { return &Profile{} },
	}
}

// AttachSelfProfileCache installs the composition-root half of the
// picker cache: the module cannot know where a locked app's account
// list lives (a directory per slot, a browser store) and must not —
// the engine binary, which owns both halves, wires this to its slot
// records instead.
func (p *Profile) AttachSelfProfileCache(f func(name, avatarURL string)) {
	p.selfProfileCache = f
}

// cacheSelfProfile fires the hook for one known-about self row,
// nil-safe. Called only after the row itself saved, so a cache that
// never fires leaves the truth in the store, not missing.
func (p *Profile) cacheSelfProfile(name, avatarURL string) {
	if p.selfProfileCache != nil {
		p.selfProfileCache(name, avatarURL)
	}
}

func (p *Profile) Provision(ctx module.Context) error {
	p.nodes = nil
	p.notes = nil
	p.follows = nil
	p.wot = nil
	if ctx.Store != nil {
		p.nodes = ctx.Store.Nodes()
		p.notes = ctx.Store.Notes()
		p.follows = ctx.Store.Follows()
		p.wot = ctx.Store.WoT()
	}
	p.signer = ctx.Identity
	p.publish = ctx.Publish
	if sibling, err := ctx.Module("sync"); err == nil {
		p.outbox, _ = sibling.(module.OutboxRecorder)
	}
	p.notify = ctx.Notify
	p.now = ctx.Now
	p.self = ""
	if ctx.Identity != nil {
		p.self = ctx.Identity.Pubkey()
	}
	p.conn = nil
	p.view = nil
	if host, err := ctx.Module(relay.HostID); err == nil {
		if h, ok := host.(relay.Host); ok {
			p.conn = h.Conn()
			p.view = h.View()
		}
	}
	p.backfillSelfMetadataNote(ctx)
	return nil
}

// Run replays current metadata only after every module, including sync, has
// provisioned. Calling RecordOutbox during Provision reaches an uninitialized
// document store and crashes account unlock.
func (p *Profile) Run(ctx context.Context) error {
	if p.outbox != nil {
		if event, ok := p.CurrentMetadata(); ok {
			raw, _ := json.Marshal(event)
			_ = p.outbox.RecordOutbox(ctx, string(raw))
		}
	}
	return nil
}

// backfillSelfMetadataNote repairs the name-search answer half for a
// profile created before profile.set began persisting its own kind-0
// note. The nodes row alone rendered the profile but left
// SearchNodeEventIDs empty, so this node could not tell a searching peer
// which event to fetch even though it was the profile's owner. The
// repair is local-only and deterministic: CurrentMetadata signs the
// stored row at its own UpdatedAt, so repeated boots rebuild the same
// event id and Save is idempotent. A store failure here is a degraded
// search answer, not a failed boot.
func (p *Profile) backfillSelfMetadataNote(ctx module.Context) {
	if p.self == "" || p.signer == nil || p.nodes == nil || p.notes == nil {
		return
	}
	bootCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := p.nodes.Get(bootCtx, p.self); err != nil {
		return // no local profile yet; profile.set owns the first edition
	}
	evt, ok := p.CurrentMetadata()
	if !ok {
		return
	}
	_ = p.notes.Save(bootCtx, network.NoteFromEvent(evt))
}

// Validate rejects a configuration that could never read or write a
// profile, before boot completes.
func (p *Profile) Validate() error {
	if p.self == "" {
		return fmt.Errorf("profile: no identity configured")
	}
	if p.nodes == nil {
		return fmt.Errorf("profile: no store configured")
	}
	return nil
}

// Metadata is the subset of the NIP-01 kind-0 content this module
// ingests. Unknown fields are ignored, exactly as NIP-01's forward
// compatibility demands — a future field this node does not read is
// no reason to drop the profile.
type Metadata struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Picture     string `json:"picture"`
	About       string `json:"about,omitempty"`
	Website     string `json:"website,omitempty"`
	// The avatar's P2P identity (identity-presentation ticket 03's
	// parity fix): the same content-addressed extensions post imeta
	// carries. Standard clients read Picture (the HTTP mirror, when a
	// Blossom server took the upload); Hyfae resolves the avatar
	// through the media plane when Picture is empty and these are set.
	AvatarCID    string `json:"avatar_cid,omitempty"`
	AvatarSHA256 string `json:"avatar_sha256,omitempty"`
}

// GetRequest asks for one author's stored profile.
type GetRequest struct {
	Pubkey string `json:"pubkey"`
}

// GetResponse is what this node knows about the author. Name and
// AvatarURL are empty strings when nothing was ever ingested — the
// caller falls back to the pubkey (rendered as npub), never a
// fabricated name.
type GetResponse struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	About     string `json:"about,omitempty"`
	Website   string `json:"website,omitempty"`
	// The P2P identity (identity-presentation ticket 03): set when
	// the kind-0 carried the extensions and the URL is empty or stale.
	AvatarCID    string `json:"avatarCid,omitempty"`
	AvatarSHA256 string `json:"avatarSha256,omitempty"`
	// Capabilities is the pubkey's published kind-11004 protocol set
	// (network-pooling ticket 10), sorted — the profile's hyfae-node
	// line renders it. Empty = a stock nostr client.
	Capabilities []string `json:"capabilities,omitempty"`
}

// SetRequest sets the *local node's own* profile and publishes the
// kind-0 event. There is no pubkey parameter to get wrong: the
// module always writes self.
type SetRequest struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	About     string `json:"about,omitempty"`
	Website   string `json:"website,omitempty"`
	// The upload fan-out's attachment identity (ticket 03's parity
	// fix): when the Blossom upload did not happen or failed, the URL
	// is empty and these carry the avatar -- P2P resolvable, the same
	// ladder post attachments ride.
	AvatarCID    string `json:"avatarCid,omitempty"`
	AvatarSHA256 string `json:"avatarSha256,omitempty"`
}

// SetResponse echoes the enqueue, the same meaning follow's
// Published carries: true when the kind-0 event was handed to the
// publish path, not a claim about the send's outcome.
type SetResponse struct {
	Published bool `json:"published"`
}

// FetchRequest names authors whose latest kind-0 this node requests;
// known authors are refreshed too, since kind-0 is replaceable. Results land
// through the same ingest parse the subscription uses. An EMPTY
// pubkey list is the people-set convention (network-map-v2 ticket
// 05, the rendezvous relayList.fetch empty-request convention's
// sibling): self + follows ∪ the self trust vector's targets,
// derived in the module so callers — the boot backfill, the
// follow-change hook — never carry a copy of the rule. A trust
// target nobody follows has no other fetch leg, and the map
// rendered such people nameless forever (user report: "too much
// users without name").
type FetchRequest struct {
	Pubkeys []string `json:"pubkeys"`
}

// FetchResponse reports how many distinct author profiles came back
// with a parseable kind-0.
type FetchResponse struct {
	Fetched int `json:"fetched"`
}

func (p *Profile) Operations() []module.Operation {
	return []module.Operation{
		module.Op("get", p.handleGet),
		module.Op("set", p.handleSet),
		module.Op("fetch", p.handleFetch),
	}
}

func (p *Profile) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	if req.Pubkey == "" {
		return GetResponse{}, fmt.Errorf("profile: pubkey is required")
	}
	node, err := p.nodes.Get(ctx, req.Pubkey)
	if err != nil {
		if err == repository.ErrNotFound {
			return GetResponse{}, nil // the null shape: nothing ingested
		}
		return GetResponse{}, err
	}
	var caps []string
	if p.view != nil {
		if published := p.view.PeerCapabilities(req.Pubkey); len(published) > 0 {
			caps = network.SortedProtocolNames(published)
		}
	}
	return GetResponse{
		Name: node.Name, AvatarURL: node.AvatarURL,
		About: node.Description, Website: node.Website,
		AvatarCID: node.AvatarCID, AvatarSHA256: node.AvatarSHA256,
		Capabilities: caps,
	}, nil
}

// handleSet writes self's profile locally first, then signs and
// publishes the kind-0 event on its own goroutine — the enqueue-not-
// send rule follow.publishEditionAsync established (a relay-restricted
// host must not blow the caller's timeout when the local commit has
// already made the change real). The event carries the full metadata
// JSON, NIP-01's shape, so any standard Nostr client renders it.
func (p *Profile) handleSet(ctx context.Context, req SetRequest) (SetResponse, error) {
	name := strings.TrimSpace(req.Name)
	avatar := strings.TrimSpace(req.AvatarURL)
	about := strings.TrimSpace(req.About)
	website := strings.TrimSpace(req.Website)
	if len(about) > 4000 {
		return SetResponse{}, fmt.Errorf("profile: about is limited to 4000 bytes")
	}
	if website != "" {
		parsed, err := url.Parse(website)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || len(website) > 2048 {
			return SetResponse{}, fmt.Errorf("profile: website must be an http(s) URL")
		}
	}
	avatarCID := strings.TrimSpace(req.AvatarCID)
	avatarSHA := strings.TrimSpace(req.AvatarSHA256)
	content, err := json.Marshal(Metadata{
		Name: name, DisplayName: "", Picture: avatar, About: about, Website: website,
		AvatarCID: avatarCID, AvatarSHA256: avatarSHA,
	})
	if err != nil {
		return SetResponse{}, fmt.Errorf("profile: marshal metadata: %w", err)
	}
	createdAt := p.now()
	if err := p.nodes.Save(ctx, social.Node{
		Pubkey:       p.self,
		Description:  about,
		Website:      website,
		Name:         name,
		AvatarURL:    avatar,
		AvatarCID:    avatarCID,
		AvatarSHA256: avatarSHA,
		UpdatedAt:    createdAt.Unix(),
	}); err != nil {
		return SetResponse{}, fmt.Errorf("profile: save own profile: %w", err)
	}
	p.cacheSelfProfile(name, avatar)
	published := p.publishMetadata(ctx, content, createdAt)
	return SetResponse{Published: published}, nil
}

// publishMetadata signs the kind-0 once, persists it as the servable
// note row, then hands that signed event to the publish path on its own
// goroutine. The note row is the name-search answer half: without it a
// peer knows its own name but cannot tell a searcher which kind-0 event
// to fetch. A fresh context carries the publish only; the caller's
// context is still live for the synchronous local persistence.
func (p *Profile) publishMetadata(ctx context.Context, content []byte, createdAt time.Time) bool {
	if p.signer == nil || p.publish == nil {
		return false
	}
	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      KindMetadata,
		Content:   string(content),
		CreatedAt: nostr.Timestamp(createdAt.Unix()),
	}
	if err := p.signer.Sign(&evt); err != nil {
		return false
	}
	if p.notes != nil {
		if err := p.notes.Save(ctx, network.NoteFromEvent(evt)); err != nil {
			return false
		}
	}
	if p.outbox != nil {
		raw, _ := json.Marshal(evt)
		// Account sync is an additional best-effort path; public relay publish
		// below remains authoritative when no sync module is available.
		_ = p.outbox.RecordOutbox(ctx, string(raw))
	}
	go func() {
		// Same best-effort shape as a publish failure: the local
		// edition is already committed, and the next SetProfile call
		// is this edition's retry.
		_ = p.publish.Publish(context.Background(), evt)
	}()
	return true
}

// CurrentMetadata builds the signed kind-0 event for self's stored
// profile, the redelivery state hook's input (relay-robustness ticket
// 06: re-seeding a wiped relay includes the profile, which is
// replaceable and always "current"). The created_at is the stored
// row's own UpdatedAt, so a re-push can never outrank a newer set.
// False when no signer or no stored profile.
func (p *Profile) CurrentMetadata() (nostr.Event, bool) {
	if p.signer == nil || p.nodes == nil {
		return nostr.Event{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	node, err := p.nodes.Get(ctx, p.self)
	if err != nil {
		return nostr.Event{}, false
	}
	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      KindMetadata,
		CreatedAt: nostr.Timestamp(node.UpdatedAt),
	}
	content, err := json.Marshal(Metadata{
		Name: node.Name, DisplayName: "", Picture: node.AvatarURL,
		About: node.Description, Website: node.Website,
		AvatarCID: node.AvatarCID, AvatarSHA256: node.AvatarSHA256,
	})
	if err != nil {
		return nostr.Event{}, false
	}
	evt.Content = string(content)
	if err := p.signer.Sign(&evt); err != nil {
		return nostr.Event{}, false
	}
	return evt, true
}

// handleFetch asks the relays for the latest kind-0 of every named author.
// Stored profiles are refresh candidates, not a reason to skip the query.
// The query opts into the bootstrap fallback (the user's own "benefit of the
// doubt" rule, ticket 01, applied to profiles): a node with no relay
// signals still asks the seeds, because an empty answer here is
// otherwise indistinguishable from "these authors have no profile".
// A kind-0 this node already holds newer is dropped by the ingest
// guard, so a re-fetch is always safe.
func (p *Profile) handleFetch(ctx context.Context, req FetchRequest) (FetchResponse, error) {
	if p.conn == nil {
		return FetchResponse{}, nil
	}
	pubkeys := req.Pubkeys
	if len(pubkeys) == 0 {
		set, err := p.fetchPeopleSet(ctx)
		if err != nil {
			// Best-effort by the same design as the nil-conn branch:
			// a store leg that fails degrades to "nothing fetched",
			// never a failed op — the next boot or follow flip retries.
			return FetchResponse{}, nil
		}
		pubkeys = set
	}
	authors := make([]string, 0, len(pubkeys))
	seen := make(map[string]struct{}, len(pubkeys))
	for _, pk := range pubkeys {
		if pk == "" {
			continue
		}
		if _, duplicate := seen[pk]; duplicate {
			continue
		}
		seen[pk] = struct{}{}
		authors = append(authors, pk)
	}
	if len(authors) == 0 {
		return FetchResponse{}, nil
	}
	notes, err := p.conn.Query(network.Filter{
		Authors:             authors,
		Kinds:               []int{KindMetadata},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
	})
	if err != nil {
		// Best-effort by design: an unreachable network degrades to
		// "nothing fetched", never a failed op the UI must handle.
		return FetchResponse{}, nil
	}
	fetched := 0
	for _, n := range notes {
		if n.Kind != KindMetadata {
			continue
		}
		if err := p.ingestNote(ctx, n); err == nil {
			fetched++
		}
	}
	return FetchResponse{Fetched: fetched}, nil
}

// fetchPeopleSet derives the empty request's author set: self +
// follows ∪ the WoT self vector's targets. That is rendezvous's own
// peopleSet rule (rendezvous.go) with ONE deliberate extra entry —
// self renders as its own node on the map and is excluded there, but
// self's own kind-0 still wants this refresh. A store leg that is
// absent (nil) degrades the set silently; a leg that errors fails the
// whole derivation because a partial set would fetch one half and
// leave the other nameless with no record of the skip. Sorted for a
// deterministic request (and assertable tests).
func (p *Profile) fetchPeopleSet(ctx context.Context) ([]string, error) {
	set := make(map[string]struct{})
	if p.self != "" {
		set[p.self] = struct{}{}
	}
	if p.follows != nil {
		list, err := p.follows.List(ctx, p.self)
		if err != nil {
			return nil, fmt.Errorf("profile: list follows: %w", err)
		}
		for _, pk := range list {
			set[pk] = struct{}{}
		}
	}
	if p.wot != nil {
		vec, err := p.wot.LoadSelfVector(ctx)
		if err != nil {
			return nil, fmt.Errorf("profile: load trust vector: %w", err)
		}
		for _, targets := range vec {
			for target := range targets {
				if target != p.self {
					set[target] = struct{}{}
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for pk := range set {
		out = append(out, pk)
	}
	sort.Strings(out)
	return out, nil
}

// Subscriptions ingests every kind-0 the pump delivers: the public
// half of the wire representation. Any author's metadata is stored
// — a profile is public self-description, not a trust statement.
func (p *Profile) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "profile-metadata",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindMetadata}}
			},
			Handle: p.ingestEvent,
		},
	}
}

// ingestEvent adapts the subscription's event shape onto ingest. Self-authored
// editions are accepted too: another account device is a legitimate writer.
// nodes.Save applies the updated_at guard, so stale echoes cannot roll back a
// newer local commit.
func (p *Profile) ingestEvent(ctx module.Context, evt *nostr.Event) error {
	raw, _ := json.Marshal(evt)
	return p.IngestRawEvent(ctx, string(raw))
}

// IngestRawEvent applies one signed kind-0 while preserving its exact bytes.
// Sync uses the same path as relay ingestion, so a sibling update writes the
// nodes row and fires profile.updated without waiting for a relay echo.
func (p *Profile) IngestRawEvent(ctx module.Context, rawEvent string) error {
	var evt nostr.Event
	if err := json.Unmarshal([]byte(rawEvent), &evt); err != nil {
		return fmt.Errorf("profile: decode kind-0: %w", err)
	}
	if evt.Kind != KindMetadata {
		return fmt.Errorf("profile: event %s has kind %d, want %d", evt.ID, evt.Kind, KindMetadata)
	}
	return p.ingestNote(ctx, network.Note{
		ID:        evt.ID,
		Content:   evt.Content,
		Timestamp: evt.CreatedAt.Time(),
		Author:    social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:      evt.Kind,
		Raw:       []byte(rawEvent),
	})
}

// ingestNote adapts the network note shape (what profile.fetch's relay
// query and a peer fetch both deliver) onto ingest. The note's
// timestamp is the event's created_at, the same guard input the
// subscription path uses.
func (p *Profile) ingestNote(ctx context.Context, n network.Note) error {
	written, err := p.ingest(ctx, n.Author.Node.Pubkey, n.Content, n.Timestamp.Unix())
	if err != nil {
		return err
	}
	// The live patch (identity-presentation ticket 02): a kind-0 that
	// actually wrote a row notifies, and the frontend's shared
	// author-profile cache patches every visible surface in place —
	// the "no reopen to see the name" rule. The notification carries
	// the ingested name/avatar so the reader never re-queries.
	if written && p.notify != nil {
		if node, gerr := p.nodes.Get(ctx, n.Author.Node.Pubkey); gerr == nil {
			_ = p.notify.Notify(ctx, module.Notification{
				Type: "profile.updated",
				For:  p.self,
				Payload: struct {
					Pubkey       string `json:"pubkey"`
					Name         string `json:"name"`
					AvatarURL    string `json:"avatarUrl"`
					AvatarCID    string `json:"avatarCid,omitempty"`
					AvatarSHA256 string `json:"avatarSha256,omitempty"`
				}{Pubkey: node.Pubkey, Name: node.Name, AvatarURL: node.AvatarURL,
					AvatarCID: node.AvatarCID, AvatarSHA256: node.AvatarSHA256},
			})
		}
	}
	// The servable event: persisted only when the metadata row was
	// actually written (ingest returning true), so a note row never
	// exists for an author this node renders no metadata for. A nil
	// notes repo (a store-less test engine) skips the event write --
	// the metadata half above is the profile surface, the event half
	// is the network-answer half, and only the former is load-bearing
	// for this module's own reads.
	if p.notes != nil && n.ID != "" && len(n.Raw) > 0 {
		if err := p.notes.Save(ctx, n); err != nil {
			return fmt.Errorf("profile: persist kind-0 event %s: %w", n.ID, err)
		}
	}
	return nil
}

// ingest parses one kind-0's content and upserts the row. Malformed
// JSON is skipped (returns false, no error): a bad event is one
// author's problem, not this node's.
func (p *Profile) ingest(ctx context.Context, pubkey, content string, updatedAt int64) (bool, error) {
	var meta Metadata
	if err := json.Unmarshal([]byte(content), &meta); err != nil {
		return false, nil
	}
	name := strings.TrimSpace(meta.Name)
	if display := strings.TrimSpace(meta.DisplayName); display != "" {
		name = display // NIP-01 precedence: display_name over name
	}
	about := strings.TrimSpace(meta.About)
	website := strings.TrimSpace(meta.Website)
	if name == "" && strings.TrimSpace(meta.Picture) == "" && about == "" && website == "" {
		return false, nil // nothing this node reads; not worth a row
	}
	if err := p.nodes.Save(ctx, social.Node{
		Pubkey:       pubkey,
		Description:  about,
		Website:      website,
		Name:         name,
		AvatarURL:    strings.TrimSpace(meta.Picture),
		AvatarCID:    strings.TrimSpace(meta.AvatarCID),
		AvatarSHA256: strings.TrimSpace(meta.AvatarSHA256),
		UpdatedAt:    updatedAt,
	}); err != nil {
		return false, fmt.Errorf("profile: ingest kind-0 from %s: %w", pubkey, err)
	}
	if pubkey == p.self {
		p.cacheSelfProfile(name, strings.TrimSpace(meta.Picture))
	}
	return true, nil
}
