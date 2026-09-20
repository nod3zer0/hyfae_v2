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
	"encoding/json"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Notification{})
}

// Notification is the module.
type Notification struct {
	self string
	nots repository.NotificationRepository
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
)

func (n *Notification) Provision(ctx module.Context) error {
	n.self = ""
	if ctx.Identity != nil {
		n.self = ctx.Identity.Pubkey()
	}
	n.nots = nil
	if ctx.Store != nil {
		n.nots = ctx.Store.Notifications()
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

func (n *Notification) Operations() []module.Operation {
	return []module.Operation{
		module.Op("list", n.handleList),
		module.Op("markRead", n.handleMarkRead),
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
