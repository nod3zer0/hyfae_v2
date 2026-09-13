// Package friendship is the first real module on the new substrate (ticket
// 06): a bilateral friend request/accept/reject flow, delivered end-to-end
// through the Sealer (NIP-59 gift wrap) and persisted through
// repository.FriendshipRepository. It exercises identity, network,
// storage, encrypted delivery, and notification through nothing but the
// module contract.
package friendship

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Friendship{})
}

// Kind is the rumor kind carried inside every friendship gift wrap. It
// never appears on the wire unwrapped (NIP-59 only exposes the outer gift
// wrap's own kind, nostr.KindGiftWrap), but it still must be unique across
// every module in this process that uses Sealer: every such module shares
// the same outer kind+p-tag filter (see Subscriptions below) and relies on
// the inner rumor's Kind alone to tell its own messages apart from another
// module's sealed content addressed to the same node. Nothing currently
// enforces that uniqueness across modules — picking a colliding Kind is a
// silent hazard, not a caught error.
const Kind = 30117

// Action names what a friendship message asks the recipient to do.
type Action string

const (
	ActionRequest Action = "request"
	ActionAccept  Action = "accept"
	ActionReject  Action = "reject"
)

// wireMessage is the rumor content: the entire friendship wire protocol.
type wireMessage struct {
	Action Action `json:"action"`
}

// Friendship is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Friendship struct {
	seal        messaging.Sealer
	friendships repository.FriendshipRepository
	self        string
}

func (*Friendship) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "friendship",
		New: func() module.Module { return &Friendship{} },
	}
}

var (
	_ module.Provisioner = (*Friendship)(nil)
	_ module.Validator   = (*Friendship)(nil)
	_ module.Handler     = (*Friendship)(nil)
	_ module.Subscriber  = (*Friendship)(nil)
)

func (f *Friendship) Provision(ctx module.Context) error {
	f.seal = ctx.Seal
	f.friendships = nil
	if ctx.Store != nil {
		f.friendships = ctx.Store.Friendship()
	}
	f.self = ""
	if ctx.Identity != nil {
		f.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually send or
// persist a friend request, before any module's background work begins —
// a module with a nil seal/store/identity would otherwise fail confusingly
// on first use instead of at boot.
func (f *Friendship) Validate() error {
	if f.self == "" {
		return fmt.Errorf("friendship: no identity configured")
	}
	if f.friendships == nil {
		return fmt.Errorf("friendship: no store configured")
	}
	if f.seal == nil {
		return fmt.Errorf("friendship: no sealer configured (signer and publisher both required)")
	}
	return nil
}

// RequestRequest asks to befriend PeerPubkey.
type RequestRequest struct {
	PeerPubkey string `json:"peerPubkey"`
}

// RequestResponse echoes the persisted local state of the request.
type RequestResponse struct {
	Friendship repository.Friendship `json:"friendship"`
}

// RespondRequest answers a pending incoming request from PeerPubkey.
type RespondRequest struct {
	PeerPubkey string `json:"peerPubkey"`
	Accept     bool   `json:"accept"`
}

// RespondResponse echoes the persisted local state after responding.
type RespondResponse struct {
	Friendship repository.Friendship `json:"friendship"`
}

// GetRequest looks up the friendship record for one peer.
type GetRequest struct {
	PeerPubkey string `json:"peerPubkey"`
}

// GetResponse carries the looked-up record.
type GetResponse struct {
	Friendship repository.Friendship `json:"friendship"`
}

// ListResponse carries every friendship record this node holds.
type ListResponse struct {
	Friendships []repository.Friendship `json:"friendships"`
}

func (f *Friendship) Operations() []module.Operation {
	return []module.Operation{
		module.Op("request", f.handleRequest),
		module.Op("respond", f.handleRespond),
		module.Op("get", f.handleGet),
		module.Op("list", func(ctx context.Context, _ struct{}) (ListResponse, error) {
			all, err := f.friendships.List(ctx)
			if err != nil {
				return ListResponse{}, err
			}
			return ListResponse{Friendships: all}, nil
		}),
	}
}

// handleRequest persists our own intent before sending anything: a send
// that fails (or crashes mid-flight) after we've already recorded the
// outgoing pending request leaves us with an accurate, retryable local
// record. Sending first and persisting after would risk the opposite —
// the peer believing something happened while our own store has no record
// it was ever asked to.
func (f *Friendship) handleRequest(ctx context.Context, req RequestRequest) (RequestResponse, error) {
	if req.PeerPubkey == "" {
		return RequestResponse{}, fmt.Errorf("friendship: peerPubkey is required")
	}
	rec := repository.Friendship{
		PeerPubkey: req.PeerPubkey,
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipPending,
		UpdatedAt:  time.Now().Unix(),
	}
	if err := f.friendships.Upsert(ctx, rec); err != nil {
		return RequestResponse{}, err
	}
	if err := f.send(ctx, req.PeerPubkey, ActionRequest); err != nil {
		return RequestResponse{}, err
	}
	return RequestResponse{Friendship: rec}, nil
}

func (f *Friendship) handleRespond(ctx context.Context, req RespondRequest) (RespondResponse, error) {
	existing, err := f.friendships.Get(ctx, req.PeerPubkey)
	if err != nil {
		return RespondResponse{}, fmt.Errorf("friendship: no pending request from %q: %w", req.PeerPubkey, err)
	}
	if existing.Direction != repository.FriendshipIncoming || existing.Status != repository.FriendshipPending {
		return RespondResponse{}, fmt.Errorf("friendship: no pending incoming request from %q (direction=%q status=%q)",
			req.PeerPubkey, existing.Direction, existing.Status)
	}

	action := ActionReject
	status := repository.FriendshipRejected
	if req.Accept {
		action = ActionAccept
		status = repository.FriendshipAccepted
	}
	// Persist our own decision before sending it, for the same reason
	// handleRequest does: our local record must reflect our own committed
	// decision regardless of whether the send that follows succeeds, so we
	// never end up able to "respond" twice to the same request.
	rec := repository.Friendship{
		PeerPubkey: req.PeerPubkey,
		Direction:  repository.FriendshipIncoming,
		Status:     status,
		UpdatedAt:  time.Now().Unix(),
	}
	if err := f.friendships.Upsert(ctx, rec); err != nil {
		return RespondResponse{}, err
	}
	if err := f.send(ctx, req.PeerPubkey, action); err != nil {
		return RespondResponse{}, err
	}
	return RespondResponse{Friendship: rec}, nil
}

func (f *Friendship) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	rec, err := f.friendships.Get(ctx, req.PeerPubkey)
	if err != nil {
		return GetResponse{}, err
	}
	return GetResponse{Friendship: rec}, nil
}

// send seals and publishes a friendship action to peer via the captured
// Sealer — the only place this module talks to the network.
func (f *Friendship) send(ctx context.Context, peer string, action Action) error {
	payload, err := json.Marshal(wireMessage{Action: action})
	if err != nil {
		return fmt.Errorf("friendship: marshal message: %w", err)
	}
	rumor := nostr.Event{Kind: Kind, Content: string(payload)}
	if err := f.seal.Seal(ctx, peer, rumor); err != nil {
		return fmt.Errorf("friendship: seal: %w", err)
	}
	return nil
}

func (f *Friendship) Subscriptions() []module.Subscription {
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
				// Any module using Sealer shares this same outer filter
				// (kind + our own p-tag); the inner rumor kind is what
				// tells friendship messages apart from some other
				// module's sealed content addressed to the same node.
				if rumor.Kind != Kind {
					return nil
				}
				var msg wireMessage
				if err := json.Unmarshal([]byte(rumor.Content), &msg); err != nil {
					ctx.Log.Error("malformed friendship message", "error", err)
					return err
				}
				return handleIncoming(ctx, rumor.PubKey, msg.Action)
			},
		},
	}
}

// handleIncoming applies a peer's friendship message to local state and
// fires the notification appropriate to it. peer is the message's
// authenticated sender (rumor.PubKey, restored from the signed seal layer
// by GiftUnwrap) — never taken from application-layer content.
//
// A peer sending a "request" while we already hold any other record for
// them (e.g. a simultaneous mutual request, or a stale resend) simply
// overwrites via Upsert's own last-write-wins-by-timestamp semantics;
// reconciling a genuinely simultaneous bilateral request is deliberately
// left unhandled here — narrow, golden-path scope for this ticket.
func handleIncoming(ctx module.Context, peer string, action Action) error {
	friendships := ctx.Store.Friendship()
	now := ctx.Now().Unix()

	var (
		rec              repository.Friendship
		notificationType string
	)
	switch action {
	case ActionRequest:
		rec = repository.Friendship{PeerPubkey: peer, Direction: repository.FriendshipIncoming, Status: repository.FriendshipPending, UpdatedAt: now}
		notificationType = "friendship.request.received"
	case ActionAccept:
		rec = repository.Friendship{PeerPubkey: peer, Direction: repository.FriendshipOutgoing, Status: repository.FriendshipAccepted, UpdatedAt: now}
		notificationType = "friendship.request.accepted"
	case ActionReject:
		rec = repository.Friendship{PeerPubkey: peer, Direction: repository.FriendshipOutgoing, Status: repository.FriendshipRejected, UpdatedAt: now}
		notificationType = "friendship.request.rejected"
	default:
		return fmt.Errorf("friendship: unknown action %q from %s", action, peer)
	}

	if err := friendships.Upsert(ctx, rec); err != nil {
		return fmt.Errorf("friendship: persist incoming %s from %s: %w", action, peer, err)
	}
	return ctx.Notify.Notify(ctx, module.Notification{
		Type: notificationType,
		For:  ctx.Identity.Pubkey(),
		Payload: struct {
			Peer string `json:"peer"`
		}{Peer: peer},
	})
}
