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
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&DM{})
}

// Kind is the rumor kind carried inside every DM gift wrap. Like
// friendship's 30117, it never appears on the wire unwrapped (NIP-59
// only exposes the outer gift wrap's own kind) but must stay unique
// across every Sealer-using module in this process: they all share the
// same outer kind+p-tag filter and tell their messages apart by the
// inner rumor's Kind alone. See ADR 0023's sealed-message table.
const Kind = 8821

// DM is the module. All state is captured once, at Provision, from
// module.Context.
type DM struct {
	dm   repository.DMRepository
	seal messaging.Sealer
	self string
	now  func() time.Time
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
	}
	m.seal = ctx.Seal
	m.self = ""
	if ctx.Identity != nil {
		m.self = ctx.Identity.Pubkey()
	}
	m.now = ctx.Now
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
	PeerPubkey string `json:"peerPubkey"`
	Content    string `json:"content"`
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

// handleSend persists our own message before sealing and publishing it,
// for the same reason friendship's handleRequest does: a send that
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
	rumor := nostr.Event{Kind: Kind, Content: req.Content, CreatedAt: nostr.Timestamp(m.now().Unix())}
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
				// Every Sealer-using module shares this same outer
				// filter; the inner rumor kind is what tells a DM apart
				// from a friendship action or a trust share addressed
				// to the same node.
				if rumor.Kind != Kind {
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
	dms := ctx.Store.DMs()
	rec := repository.DM{
		ID:        rumor.ID,
		Author:    rumor.PubKey,
		Peer:      rumor.PubKey,
		Content:   rumor.Content,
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
