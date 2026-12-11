// Package notification is the read side of the notification center
// (lvp-finishing ticket 01). The write side is not a module: it is the
// host's storing notifier (cmd/hyfae_ffi's persistingNotifier chaining
// the sink), which persists every module notification the sink already
// forwards — one place covers every emitting module, present and
// future, with no per-module wiring to forget. This module only lists
// and marks what lands there: the center's list, the badge's unread
// count, and mark-read.
package notification

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Notification{})
}

// Notification is the module.
type Notification struct {
	self     string
	nots     repository.NotificationRepository
	notes    repository.NoteRepository
	wiki     repository.WikiRepository
	wotStore repository.WoTRepository
	// wotCache is the shared trust engine (ticket 16) behind the impact
	// digest's read: one rehydrate per (trust-write epoch, UTC day).
	wotCache *wot.CachedEngine
	// contributions feeds the resource-serving digest (media-webrtc
	// ticket 10): the same ledger the contribution summary folds, read
	// — never written — by the digest.
	contributions repository.ContributionRepository
	now           func() time.Time
	digestMu      sync.Mutex
}

func (*Notification) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "notification",
		New: func() module.Module { return &Notification{} },
	}
}

var (
	_ module.Provisioner = (*Notification)(nil)
	_ module.Validator   = (*Notification)(nil)
	_ module.Handler     = (*Notification)(nil)
	_ module.Worker      = (*Notification)(nil)
)

func (n *Notification) Provision(ctx module.Context) error {
	n.self = ""
	if ctx.Identity != nil {
		n.self = ctx.Identity.Pubkey()
	}
	n.nots = nil
	n.notes = nil
	n.wiki = nil
	n.wotStore = nil
	n.contributions = nil
	if ctx.Store != nil {
		n.nots = ctx.Store.Notifications()
		n.notes = ctx.Store.Notes()
		n.wiki = ctx.Store.Wiki()
		n.wotStore = ctx.Store.WoT()
		n.wotCache = wot.NewCachedEngine()
		n.contributions = ctx.Store.Contributions()
	}
	n.now = ctx.Now
	if n.now == nil {
		n.now = time.Now
	}
	return nil
}

// Validate rejects a configuration that could never answer a list.
func (n *Notification) Validate() error {
	if n.self == "" {
		return fmt.Errorf("notification: no identity configured")
	}
	if n.nots == nil {
		return fmt.Errorf("notification: no store configured")
	}
	return nil
}

// ListRequest asks for the notification center's list. UnreadOnly is
// the badge-consistent narrow view; Limit defaults to 100 and is capped
// at 500 so a long-lived node cannot make the center unbounded.
type ListRequest struct {
	UnreadOnly bool `json:"unreadOnly"`
	Limit      int  `json:"limit"`
}

// ListItem is one rendered notification. Payload is the emitting
// module's JSON payload, passed through verbatim as a JSON object so
// the Dart side decodes it the same way the live event carried it.
type ListItem struct {
	ID        string          `json:"id"`
	Module    string          `json:"module"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt int64           `json:"createdAt"`
	Read      bool            `json:"read"`
}

// ListResponse carries the list plus the unread count (the badge), so
// one call refreshes both the center and the bell.
type ListResponse struct {
	Items       []ListItem `json:"items"`
	UnreadCount int        `json:"unreadCount"`
}

// MarkReadRequest marks notifications read. Empty IDs means all.
type MarkReadRequest struct {
	IDs []string `json:"ids"`
}

// MarkReadResponse confirms the new unread count.
type MarkReadResponse struct {
	UnreadCount int `json:"unreadCount"`
}

// RaiseRequest files one locally-raised notification: the frontend's
// record of an action IT attempted that failed (an optimistic follow
// whose command errored, a publish that timed out) — the class of
// event no module ever sees, because the action never reached one.
// Type is the caller's own vocabulary (e.g. "action.failed"); Payload
// is passed through verbatim.
type RaiseRequest struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// RaiseResponse confirms the stored row's id, so the caller can key on
// it if it ever wants to clear its own record.
type RaiseResponse struct {
	ID string `json:"id"`
}

func (n *Notification) Operations() []module.Operation {
	return []module.Operation{
		module.Op("list", n.handleList),
		module.Op("markRead", n.handleMarkRead),
		module.Op("raise", n.handleRaise),
		module.Op("refreshImpact", n.refreshImpact),
		module.Op("refreshContribution", n.refreshContribution),
	}
}

func (n *Notification) handleList(ctx context.Context, req ListRequest) (ListResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := n.nots.List(ctx, n.self, req.UnreadOnly, limit)
	if err != nil {
		return ListResponse{}, err
	}
	items := make([]ListItem, len(rows))
	for i, row := range rows {
		items[i] = ListItem{
			ID:        row.ID,
			Module:    row.Module,
			Type:      row.Type,
			Payload:   json.RawMessage(row.Payload),
			CreatedAt: row.CreatedAt,
			Read:      row.ReadAt != 0,
		}
	}
	unread, err := n.nots.UnreadCount(ctx, n.self)
	if err != nil {
		return ListResponse{}, err
	}
	return ListResponse{Items: items, UnreadCount: unread}, nil
}

func (n *Notification) handleMarkRead(ctx context.Context, req MarkReadRequest) (MarkReadResponse, error) {
	if err := n.nots.MarkRead(ctx, n.self, req.IDs); err != nil {
		return MarkReadResponse{}, err
	}
	unread, err := n.nots.UnreadCount(ctx, n.self)
	if err != nil {
		return MarkReadResponse{}, err
	}
	return MarkReadResponse{UnreadCount: unread}, nil
}

// handleRaise stores one locally-raised notification. The row is
// addressed to self (the user whose action failed is the one who needs
// to know) and its payload is the caller's own JSON, stored verbatim
// the way the center's renderer expects to read it (the module
// notifications' inner payload — see the FFI's sinkNotifier, whose
// rows carry the module's payload directly too). Idempotent by the
// same content-derived id the sink notifier uses, so a retry of the
// raise cannot double-file.
func (n *Notification) handleRaise(ctx context.Context, req RaiseRequest) (RaiseResponse, error) {
	if req.Type == "" {
		return RaiseResponse{}, fmt.Errorf("notification: raise requires a type")
	}
	// Stored verbatim (the module notifications' own payload shape), with
	// a non-null fallback so the row still parses as a JSON object on the
	// Dart side even when the caller raised with no payload.
	payload := string(req.Payload)
	if payload == "" || payload == "null" {
		payload = "{}"
	}
	// The same digest scheme the FFI's sinkNotifier applies: module +
	// type + payload bytes, one row no matter how many times the same
	// failure is filed.
	digest := sha256.Sum256([]byte("notification" + "\x00" + req.Type + "\x00" + payload))
	id := hex.EncodeToString(digest[:])
	// The freshness half of Save's verdict is deliberately unread here:
	// handleRaise is the user's own retry-shaped op (the same failure
	// re-raised must not file a second row, but the raise's response is
	// the row id either way) — there is no push stream to gate.
	if _, err := n.nots.Save(ctx, repository.StoredNotification{
		ID:        id,
		Module:    "notification",
		Type:      req.Type,
		ForPubkey: n.self,
		Payload:   string(payload),
		CreatedAt: n.now().Unix(),
	}); err != nil {
		return RaiseResponse{}, err
	}
	return RaiseResponse{ID: id}, nil
}
