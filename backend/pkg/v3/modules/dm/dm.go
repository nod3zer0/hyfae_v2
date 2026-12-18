// Package dm is the direct-message module (ticket 31 phase 2, ADR
// 0025): one gift-wrapped, append-only message between two identities,
// sent and received through the same Sealer path a friend request
// uses. Every message this node knows about — its own sends and
// ingested gift wraps alike — lands in one dm_messages table keyed by
// the rumor's content-derived id, and a conversation is a query over
// that table, never a stored thread entity (the client-derived rule).
package dm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&DM{})
}

// Kind is the rumor kind carried inside every DM gift wrap. It never
// appears on the wire unwrapped (NIP-59 only exposes the outer gift
// wrap's own kind) and distinguishes DMs from any other Sealer traffic
// sharing the outer kind+p-tag filter. See ADR 0023's sealed-message table.
const Kind = 8821

// DM is the module. All state is captured once, at Provision, from
// module.Context.
type DM struct {
	dm   repository.DMRepository
	seal messaging.Sealer
	self string
	now  func() time.Time
	// emission meters unknown-trust senders per EmissionWindow (the
	// sweep's security M1, ticket 02) and wotStore supplies the verdict
	// the gate classifies against. Nil in a store-less test/degraded
	// shape: the gate is then absent, matching every other module's
	// nil-gate posture.
	emission *network.EmissionLimiter
	wotStore repository.WoTRepository
	// wotCache is the shared trust engine (ticket 16): one rehydrate per
	// (trust-write epoch, UTC day) for the ingest gate's point reads.
	wotCache *wot.CachedEngine
}

func (*DM) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "dm",
		New: func() module.Module { return &DM{} },
	}
}

var (
	_ module.Provisioner = (*DM)(nil)
	_ module.Validator   = (*DM)(nil)
	_ module.Handler     = (*DM)(nil)
	_ module.Subscriber  = (*DM)(nil)
)

func (m *DM) Provision(ctx module.Context) error {
	m.dm = nil
	if ctx.Store != nil {
		m.dm = ctx.Store.DMs()
		// The ingest gate's inputs (the sweep's security M1, ticket 02):
		// the limiter and the WoT store the verdict reads. Nil-safe at
		// the gate itself, so a degraded shape degrades to the old
		// ungated behavior rather than refusing every DM.
		m.wotStore = ctx.Store.WoT()
		m.wotCache = wot.NewCachedEngine()
	}
	m.seal = ctx.Seal
	m.self = ""
	if ctx.Identity != nil {
		m.self = ctx.Identity.Pubkey()
	}
	m.now = ctx.Now
	m.emission = network.NewEmissionLimiter(func() time.Time { return m.now() })
	return nil
}

// Validate rejects a configuration that could never actually send or
// persist a message, before any module's background work begins.
func (m *DM) Validate() error {
	if m.self == "" {
		return fmt.Errorf("dm: no identity configured")
	}
	if m.dm == nil {
		return fmt.Errorf("dm: no store configured")
	}
	if m.seal == nil {
		return fmt.Errorf("dm: no sealer configured (signer and publisher both required)")
	}
	return nil
}

// SendRequest sends one message to PeerPubkey.
type SendRequest struct {
	PeerPubkey string   `json:"peerPubkey"`
	Content    string   `json:"content"`
	Refs       []string `json:"refs,omitempty"`
}

// SendResponse echoes the persisted local state of the message.
type SendResponse struct {
	Message repository.DM `json:"message"`
}

// HistoryRequest asks for every message with one peer.
type HistoryRequest struct {
	PeerPubkey string `json:"peerPubkey"`
}

// HistoryResponse carries the messages, oldest first.
type HistoryResponse struct {
	Messages []repository.DM `json:"messages"`
}

// ConversationsResponse carries the latest message of every
// conversation, most recent first.
type ConversationsResponse struct {
	Conversations []repository.DM `json:"conversations"`
}

func (m *DM) Operations() []module.Operation {
	return []module.Operation{
		module.Op("send", m.handleSend),
		module.Op("history", m.handleHistory),
		module.Op("conversations", func(ctx context.Context, _ struct{}) (ConversationsResponse, error) {
			convs, err := m.dm.Conversations(ctx)
			if err != nil {
				return ConversationsResponse{}, err
			}
			return ConversationsResponse{Conversations: convs}, nil
		}),
	}
}

// handleSend persists our own message before sealing and publishing it:
// a send that
// fails after the local record exists leaves an accurate, retryable
// state, while the reverse would let a peer receive a message our own
// store has no record of ever being sent. The rumor's id (recomputed
// by the sealer path from the rumor's content) is what the row keys
// on, so the local copy and any later echo of the same message on the
// wire collapse into one row by construction.
//
// The rumor's author is the seal's pubkey (ours), authenticated by the
// seal's signature inside the unwrap — the recipient never trusts an
// application-layer sender field, and none exists to forge.
func (m *DM) handleSend(ctx context.Context, req SendRequest) (SendResponse, error) {
	if req.PeerPubkey == "" {
		return SendResponse{}, fmt.Errorf("dm: peerPubkey is required")
	}
	if req.Content == "" {
		return SendResponse{}, fmt.Errorf("dm: content is required")
	}
	refs, err := normalizeRefs(req.Refs)
	if err != nil {
		return SendResponse{}, err
	}
	rumor := nostr.Event{Kind: Kind, Content: req.Content, CreatedAt: nostr.Timestamp(m.now().Unix())}
	for _, ref := range refs {
		rumor.Tags = append(rumor.Tags, nostr.Tag{"hyfae-ref", ref})
	}
	// The id must match what GiftUnwrap recomputes on the other side:
	// it sets the rumor's pubkey from the seal's (authenticated) pubkey
	// before hashing, so we do the same with our own — hashing with an
	// empty pubkey would mint a different id than every recipient
	// stores, and the local row would never collapse with an echo of
	// our own message.
	rumor.PubKey = m.self
	rumor.ID = rumor.GetID()

	rec := repository.DM{
		ID:        rumor.ID,
		Author:    m.self,
		Peer:      req.PeerPubkey,
		Content:   req.Content,
		Refs:      refs,
		CreatedAt: int64(rumor.CreatedAt),
	}
	if err := m.dm.Save(ctx, rec); err != nil {
		// The muted-peer refusal is loud on purpose (ticket 01), but
		// the repository's sentinel names a note ("note is from a
		// muted author") — wrong noun for a chat. The UI surfaces
		// this string verbatim, so it is re-worded for the flow.
		if errors.Is(err, repository.ErrMutedAuthor) {
			return SendResponse{}, fmt.Errorf("dm: peer is muted (unmute to talk)")
		}
		return SendResponse{}, err
	}
	if err := m.seal.Seal(ctx, req.PeerPubkey, rumor); err != nil {
		return SendResponse{}, err
	}
	return SendResponse{Message: rec}, nil
}

func (m *DM) handleHistory(ctx context.Context, req HistoryRequest) (HistoryResponse, error) {
	if req.PeerPubkey == "" {
		return HistoryResponse{}, fmt.Errorf("dm: peerPubkey is required")
	}
	msgs, err := m.dm.History(ctx, req.PeerPubkey)
	if err != nil {
		return HistoryResponse{}, err
	}
	return HistoryResponse{Messages: msgs}, nil
}

// gateIngest is the DM ingest gate (the sweep's security M1, ticket
// 02). It classifies the sender against the WoT projection — the same
// ClassifyTrust vocabulary every other gated module uses — and meters
// unknown-trust senders against the social-signal budget, both
// per-sender and node-wide (EmissionLimiter.AllowAggregate, the M4
// ceiling). Nil inputs degrade to allow: a store-less test shape has
// no gate inputs, matching every other module's nil-gate posture.
// The rehydrate cost rides the same path the moderation module's gate
// uses; a flood pays it only for messages the per-sender window would
// accept, and the perf batch's request-scoped trust engine work covers
// the global cost.
func (m *DM) gateIngest(ctx module.Context, sender string) bool {
	if m.emission == nil || m.wotStore == nil {
		return true
	}
	engine, err := m.wotCacheOrInit().Get(ctx, m.wotStore)
	if err != nil {
		// A failed trust read must not become a DM black hole: degrade
		// to allow rather than refusing mail on an infra hiccup.
		return true
	}
	score, _, known := engine.GetOpinion("", sender)
	verdict := network.ClassifyTrust(score, known)
	if !m.emission.Allow(sender, Kind, verdict, network.EmissionBudgetSocialSignal) {
		return false
	}
	return m.emission.AllowAggregate(Kind, verdict, network.BudgetAggregateIngest)
}

func (m *DM) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "gift-wraps",
			Filter: func(ctx module.Context) nostr.Filter {
				return nostr.Filter{
					Kinds: []int{nostr.KindGiftWrap},
					Tags:  nostr.TagMap{"p": []string{ctx.Identity.Pubkey()}},
				}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				rumor, err := ctx.Seal.Open(*evt)
				if err != nil {
					ctx.Log.Error("failed to open a gift wrap addressed to us", "error", err)
					return err
				}
				// The inner rumor kind distinguishes DMs from any other
				// Sealer traffic sharing this outer filter.
				if rumor.Kind != Kind {
					return nil
				}
				// The ingest gate (the sweep's security M1, ticket 02): a
				// gift wrap addressed to our pubkey is a durable row plus
				// a notification, and nothing before this point bounded
				// how many a sender may add. Unknown-trust senders are
				// metered per EmissionWindow; a muted sender is refused
				// first by the store, below. A refusal is a silent drop,
				// not an error: the wire would otherwise re-deliver on
				// every delivery attempt.
				if !m.gateIngest(ctx, rumor.PubKey) {
					return nil
				}
				return handleIncoming(ctx, rumor)
			},
		},
	}
}

// handleIncoming stores a peer's message and fires the notification for
// it. The sender is rumor.PubKey — restored from the signed seal layer
// by GiftUnwrap, never taken from application-layer content.
func handleIncoming(ctx module.Context, rumor nostr.Event) error {
	// First-seen record (moderation-standing ticket 01, ADR 0055
	// section 1): the DM unwrap is the sender-observation line for the
	// dm plane; the row is merged monotonically, so a repeat delivery
	// is safe. A recording failure never blocks the message itself.
	if ctx.Store != nil {
		if err := ctx.Store.FirstSeen().RecordObservation(ctx, rumor.PubKey, int64(rumor.Kind), time.Now()); err != nil {
			ctx.Log.Error("dm: record first-seen", "sender", rumor.PubKey, "error", err)
		}
	}
	dms := ctx.Store.DMs()
	refs, err := normalizeRefs(refsFromTags(rumor.Tags))
	if err != nil {
		return fmt.Errorf("dm: invalid reference: %w", err)
	}
	rec := repository.DM{
		ID:        rumor.ID,
		Author:    rumor.PubKey,
		Peer:      rumor.PubKey,
		Content:   rumor.Content,
		Refs:      refs,
		CreatedAt: int64(rumor.CreatedAt),
	}
	if err := dms.Save(ctx, rec); err != nil {
		// A muted sender is the user's standing verdict, not an
		// ingest failure (block-and-report ticket 01): the gate
		// refused the row, and no notification should fire for a
		// muted peer's words. Returning the error would log it as a
		// handler error on every delivery of a muted peer's message.
		if errors.Is(err, repository.ErrMutedAuthor) {
			return nil
		}
		return fmt.Errorf("dm: persist incoming message: %w", err)
	}
	if rumor.PubKey == ctx.Identity.Pubkey() {
		// Our own message echoed back over the wire: Save's
		// idempotence already collapsed it into the row handleSend
		// wrote, and the sender needs no notification for their own
		// words (ADR 0024's emission discipline).
		return nil
	}
	return ctx.Notify.Notify(ctx, module.Notification{
		Type: "dm.message.received",
		For:  ctx.Identity.Pubkey(),
		Payload: struct {
			From    string `json:"from"`
			Content string `json:"content"`
		}{From: rumor.PubKey, Content: rumor.Content},
	})
}

// mWotCache lazy-inits the shared trust engine for hand-built
// module graphs (the contract tests) that skip Provision: first use
// constructs it, so the (epoch, day) validation applies everywhere.
func (m *DM) wotCacheOrInit() *wot.CachedEngine {
	if m.wotCache == nil {
		m.wotCache = wot.NewCachedEngine()
	}
	return m.wotCache
}
