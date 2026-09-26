// Package community implements the community-note improve flow on
// posts (sketch-gaps ticket 01): a first-class per-person annotation
// shown inline on a post card, anchored to a selected span of the
// post's text. Distinct from the comment module's kind:1111 — that is
// threaded discussion, this is one annotation per person per post,
// replaceable by its own author.
//
// The wire shape is a NIP-33 parameterized replaceable event (ADR 0023's
// registry: kind 30005, "one user's community note on one post"): the d
// tag is the annotated post's id, so the (kind, pubkey, d) address
// itself enforces "one note per person, updated if the author updates
// it" — relays replace by address, and this module's storage keeps the
// latest-per-(post, author) row under a created_at guard, so a stale
// replay cannot flip a newer note back either. The anchor rides the
// event's quote/prefix/suffix tags exactly the way a comment's does
// (W3C Web Annotation style), so any client can re-anchor from text
// alone without this backend.
package community

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() {
	module.Register(&Community{})
}

// KindCommunityNote is the parameterized replaceable kind one community
// note rides (NIP-33, ADR 0023's registry). 30005 sits in NIP-33's
// 30000-39999 parameterized range, in the same neighborhood as
// friendship's 30117 rumor kind but public, never gift-wrapped: a
// community note is a broadcast annotation, readable by any client.
const KindCommunityNote = 30005

// Community is the module. All state is captured once, at Provision,
// from module.Context — nothing here is constructed or resolved on its
// own.
type Community struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	self     string
}

func (*Community) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "community",
		New: func() module.Module { return &Community{} },
	}
}

var (
	_ module.Provisioner = (*Community)(nil)
	_ module.Validator   = (*Community)(nil)
	_ module.Handler     = (*Community)(nil)
	_ module.Subscriber  = (*Community)(nil)
)

func (c *Community) Provision(ctx module.Context) error {
	c.publish = ctx.Publish
	c.notes = nil
	if ctx.Store != nil {
		c.notes = ctx.Store.Notes()
	}
	c.identity = ctx.Identity
	c.self = ""
	if ctx.Identity != nil {
		c.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually write or
// read a community note, before any module's background work begins.
func (c *Community) Validate() error {
	if c.self == "" {
		return fmt.Errorf("community: no identity configured")
	}
	if c.notes == nil {
		return fmt.Errorf("community: no store configured")
	}
	if c.publish == nil {
		return fmt.Errorf("community: no publisher configured")
	}
	return nil
}

// CreateRequest attaches (or, by address, replaces) the caller's one
// community note on PostID. Quote/Prefix/Suffix carry the anchor
// triple when the note is anchored to a selected span of the post's
// text; all-empty means a whole-post note.
type CreateRequest struct {
	PostID  string `json:"postId"`
	Content string `json:"content"`
	Quote   string `json:"quote"`
	Prefix  string `json:"prefix"`
	Suffix  string `json:"suffix"`
}

// CreateResponse echoes the persisted note and whether it reached the
// wire — the standard successful-but-unpublished result every write op
// here carries when the network send fails.
type CreateResponse struct {
	Note     repository.CommunityNote `json:"note"`
	Published bool                     `json:"published"`
}

// ListRequest asks for every author's current note on one post.
type ListRequest struct {
	PostID string `json:"postId"`
}

// ListResponse carries the post's notes, oldest first.
type ListResponse struct {
	Notes []repository.CommunityNote `json:"notes"`
}

func (c *Community) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", c.handleCreate),
		module.Op("list", c.handleList),
	}
}

// handleCreate signs and publishes a kind:30005 parameterized
// replaceable event — d tag the annotated post's id, e tag the post,
// anchor tags the span — then persists the latest-per-(post, author)
// row. An author re-noting the same post replaces their previous note
// by address: the wire event does (NIP-33), and the local row does
// (the upsert's created_at guard).
func (c *Community) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	if req.PostID == "" {
		return CreateResponse{}, fmt.Errorf("community: postId is required")
	}
	if req.Content == "" {
		return CreateResponse{}, fmt.Errorf("community: content is required")
	}
	// The annotated post must be one this node holds — the same rule
	// comment.create applies to its root. Without it, a caller could
	// mint notes onto post ids it invented, rows that would surface on
	// a post that never existed here.
	if _, err := c.notes.Get(ctx, req.PostID); err != nil {
		return CreateResponse{}, fmt.Errorf("community: look up post %q: %w", req.PostID, err)
	}

	evt := nostr.Event{
		PubKey:    c.self,
		Kind:      KindCommunityNote,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			// The NIP-33 address: d = post id, so one note per person
			// per post is the wire's own semantics, not this module's.
			{"d", req.PostID},
			{"e", req.PostID},
		},
	}
	// Anchor tags ride the wire event, the comment module's own rule:
	// any client can re-anchor from the text alone. A quote without a
	// prefix/suffix is valid; prefix/suffix without a quote anchors
	// nothing and are dropped rather than half-carried.
	if req.Quote != "" {
		evt.Tags = append(evt.Tags, nostr.Tag{"quote", req.Quote})
		if req.Prefix != "" {
			evt.Tags = append(evt.Tags, nostr.Tag{"prefix", req.Prefix})
		}
		if req.Suffix != "" {
			evt.Tags = append(evt.Tags, nostr.Tag{"suffix", req.Suffix})
		}
	}
	if err := c.identity.Sign(&evt); err != nil {
		return CreateResponse{}, fmt.Errorf("community: sign: %w", err)
	}

	note := noteFromEvent(evt)
	if err := c.notes.SaveCommunityNote(ctx, note); err != nil {
		return CreateResponse{}, fmt.Errorf("community: save note: %w", err)
	}
	if err := c.publish.Publish(ctx, evt); err != nil {
		return CreateResponse{Note: note, Published: false}, nil
	}
	return CreateResponse{Note: note, Published: true}, nil
}

// handleList is the post card's inline read: every author's current
// note on one post, oldest first.
func (c *Community) handleList(ctx context.Context, req ListRequest) (ListResponse, error) {
	if req.PostID == "" {
		return ListResponse{}, fmt.Errorf("community: postId is required")
	}
	notes, err := c.notes.ListCommunityNotes(ctx, req.PostID)
	if err != nil {
		return ListResponse{}, err
	}
	return ListResponse{Notes: notes}, nil
}

// Subscriptions ingests kind:30005 community notes this node's engine
// sees — their authors' (echoed back, redundantly with handleCreate's
// own save, which the upsert's created_at guard makes harmless) and
// everyone else's — into local storage, latest-per-(post, author).
// A note whose post this node doesn't hold locally is still stored
// (the table is deliberately FK-less for exactly that backfill
// ordering) but never surfaces: list joins nothing, it filters by the
// post id the caller already holds.
//
// Known, deliberately deferred limitation, the same one carried by
// every broad-kind ingestion in this substrate (post's kind:1,
// comment's kind:1111, moderation's kind:1985): no trust/volume gate
// exists yet — see those modules' own doc comments for why building
// one here would preempt the project's dedicated WoT/anti-amplification
// work rather than extend it.
func (c *Community) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "community-notes",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindCommunityNote}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				note := noteFromEvent(*evt)
				if note.PostID == "" || note.AuthorPubkey == "" || note.Content == "" {
					return nil // malformed, nothing to record
				}
				return ctx.Store.Notes().SaveCommunityNote(ctx, note)
			},
		},
	}
}

// noteFromEvent builds the local storage representation of a signed
// kind:30005 event — the one place a nostr.Event becomes a
// repository.CommunityNote, shared by handleCreate (this node's own
// note) and the subscription's Handle (everyone else's), so the two
// paths can never drift apart on how a field is derived. Resolved via
// a full loop rather than nostr.Tags.Find for the same reason
// moderation's labelFromEvent is: a third-party client's event could
// carry more than one occurrence of a tag.
func noteFromEvent(evt nostr.Event) repository.CommunityNote {
	var postID string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			postID = tag[1]
		}
	}
	return repository.CommunityNote{
		PostID:       postID,
		AuthorPubkey: evt.PubKey,
		Content:      evt.Content,
		Anchor:       network.AnchorFromEvent(&evt),
		RawEvent:     mustMarshal(evt),
		CreatedAt:    int64(evt.CreatedAt),
	}
}

// mustMarshal re-marshals the signed event for storage. A nostr
// event's signature is computed over its structured fields, not any
// particular JSON byte layout, so this is valid, verifiable wire bytes
// for serving this note to a peer later — the same reasoning
// noteFromCommentEvent carries.
func mustMarshal(evt nostr.Event) []byte {
	raw, _ := json.Marshal(evt)
	return raw
}
