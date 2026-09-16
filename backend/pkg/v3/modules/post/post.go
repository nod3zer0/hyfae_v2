// Package post implements tagged posts and the tag feed (ticket 07): a
// post can carry any number of flat tags (ADR 0010 — no hierarchy, no
// parent/child), published as ordinary "t" tags on a standard kind:1 note
// so any Nostr client can already find and filter on them, with a feed
// query backed by real indexed storage rather than a client-side filter
// over an already-loaded general timeline.
package post

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func init() {
	module.Register(&Post{})
}

// Kind is the standard Nostr short text note kind (NIP-01). A post's tags
// ride as ordinary "t" tags on this same kind — no dedicated kind or
// wrapper of our own, exactly what makes them readable by any standard,
// non-Hyfae Nostr client via a plain NIP-12 filter.
const Kind = 1

// Post is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Post struct {
	publish  messaging.Publisher
	notes    repository.NoteRepository
	identity identity.Signer
	self     string
}

func (*Post) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "post",
		New: func() module.Module { return &Post{} },
	}
}

var (
	_ module.Provisioner = (*Post)(nil)
	_ module.Validator   = (*Post)(nil)
	_ module.Handler     = (*Post)(nil)
	_ module.Subscriber  = (*Post)(nil)
)

func (p *Post) Provision(ctx module.Context) error {
	p.publish = ctx.Publish
	p.notes = nil
	if ctx.Store != nil {
		p.notes = ctx.Store.Notes()
	}
	p.identity = ctx.Identity
	p.self = ""
	if ctx.Identity != nil {
		p.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually create or
// find a post, before any module's background work begins.
func (p *Post) Validate() error {
	if p.self == "" {
		return fmt.Errorf("post: no identity configured")
	}
	if p.notes == nil {
		return fmt.Errorf("post: no store configured")
	}
	if p.publish == nil {
		return fmt.Errorf("post: no publisher configured")
	}
	return nil
}

// CreateRequest asks to publish a new post.
type CreateRequest struct {
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
}

// CreateResponse echoes the persisted, tag-normalized post.
type CreateResponse struct {
	Note network.Note `json:"note"`
	// Published is false when the post was saved locally but the network
	// send failed — the caller still gets the created note back (it
	// already exists and already surfaces in List/feed either way), with
	// an explicit signal of whether it actually reached the network,
	// rather than an opaque error that would discard the note entirely:
	// module.Op never delivers a response payload alongside an error.
	Published bool `json:"published"`
}

// FeedRequest asks for the feed of posts carrying Tag.
type FeedRequest struct {
	Tag string `json:"tag"`
}

// FeedResponse carries every post found for the requested tag, most
// recent first.
type FeedResponse struct {
	Notes []network.Note `json:"notes"`
}

func (p *Post) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", p.handleCreate),
		module.Op("feed", p.handleFeed),
	}
}

// handleCreate signs and publishes a plain (unencrypted) kind:1 event
// carrying req.Tags as ordinary "t" tags, then persists it locally under
// the same normalized tags a feed query matches against. Persisted before
// publish, matching the friendship module's own lesson: our own record of
// what we posted must be authoritative regardless of whether the network
// send that follows succeeds.
//
// A Save failure is a genuine create failure and is returned as an error.
// A Publish failure after Save has already succeeded is not: the post
// already exists locally and already surfaces in List/feed regardless, so
// treating it as a failed create would tell the caller nothing was
// created when something was — the response reports it as an
// unpublished, not uncreated, post instead.
func (p *Post) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	tags := normalizeTags(req.Tags)

	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      Kind,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
	}
	for _, tag := range tags {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := p.identity.Sign(&evt); err != nil {
		return CreateResponse{}, fmt.Errorf("post: sign: %w", err)
	}

	note := noteFromEvent(evt)
	if err := p.notes.Save(ctx, note); err != nil {
		return CreateResponse{}, fmt.Errorf("post: save: %w", err)
	}
	if err := p.publish.Publish(ctx, evt); err != nil {
		return CreateResponse{Note: note, Published: false}, nil
	}
	return CreateResponse{Note: note, Published: true}, nil
}

// handleFeed is the tag feed: a real, indexed storage query
// (repository.NoteRepository.ListByTag), not a filter over an
// already-loaded general timeline.
//
// Scoped to Kind (posts only) at the repository layer: a comment (ticket
// 11) inherits its root's tags too, purely so the existing rating
// mechanism can credit it exactly like a post (ADR 0008 — "a comment is
// now a first-class tag-credit target"), which would otherwise also
// surface every comment on every tagged post here alongside the posts
// themselves.
func (p *Post) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	notes, err := p.notes.ListByTag(ctx, normalizeTag(req.Tag), Kind)
	if err != nil {
		return FeedResponse{}, err
	}
	return FeedResponse{Notes: notes}, nil
}

// Subscriptions ingests kind:1 posts this node's engine sees that carry at
// least one tag — its own (echoed back by the network, redundantly with
// handleCreate's own save, which Save's upsert makes harmless) and
// everyone else's — into local storage under the same normalized tags, so
// the feed can find a post regardless of which client authored it or how
// it cased its tags. An untagged kind:1 event is dropped rather than
// stored: it can never surface in any tag feed, so persisting it would be
// pure waste.
//
// Known, deliberately deferred limitation: this filter still ingests any
// tagged kind:1 event from anywhere on the network, not just from this
// node's own social graph — unlike friendship's subscription, which scopes
// to events addressed to this node specifically. Bounding that (by trust,
// by follow graph, by volume) is exactly what this project's WoT
// integration and NIP-HR anti-amplification work is for (see the trust
// propagation and topic-relay-discovery tickets); building an ad hoc cap
// here would preempt and likely conflict with that dedicated design, so
// it's left undone rather than half-solved.
func (p *Post) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "posts",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{Kind}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				note := noteFromEvent(*evt)
				if len(note.Tags) == 0 {
					return nil
				}
				return ctx.Store.Notes().Save(ctx, note)
			},
		},
	}
}

// noteFromEvent builds the local storage representation of a signed kind:1
// event, tags normalized. The one place a nostr.Event becomes a
// network.Note in this module, shared by handleCreate (our own new post)
// and Subscriptions' Handle (everyone else's), so the two paths can never
// drift apart on how a field or a tag is derived.
func noteFromEvent(evt nostr.Event) network.Note {
	var tags []string
	for tag := range evt.Tags.FindAll("t") {
		tags = append(tags, tag[1])
	}
	// Raw is a plain re-marshal, not necessarily the exact bytes originally
	// received over any wire: a nostr event's signature is computed over
	// its structured fields, not any particular JSON byte layout, so this
	// is still valid, verifiable wire bytes for serving this post to a
	// peer later (ticket 13).
	raw, _ := json.Marshal(evt)
	return network.Note{
		ID:        evt.ID,
		Content:   evt.Content,
		Timestamp: evt.CreatedAt.Time(),
		Author:    social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:      evt.Kind,
		Tags:      normalizeTags(tags),
		Raw:       raw,
	}
}

// normalizeTag applies the "basic normalization" ADR 0010 sanctions —
// trim + lowercase — and nothing more: near-duplicate tags beyond that
// (differently-cased or trivially misspelled) are a separate, later,
// socially-resolved concern, not a mechanical merge rule here.
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// normalizeTags normalizes every tag, drops empties, and dedupes while
// preserving first-occurrence order.
func normalizeTags(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		t := normalizeTag(s)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}
