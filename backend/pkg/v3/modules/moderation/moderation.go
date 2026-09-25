// Package moderation implements baseline moderation (ticket 14): one
// flagging mechanism on kind:1985 NIP-32 labels, weighted by whoever's
// doing the flagging the same way any other trust signal is — flags from
// people you trust affect what you see, flags from strangers don't.
//
// There is deliberately no separate track for "illegal" content with
// special handling, and no "report to operator" path: relay operators
// are not moderators here (ADR 0022). A flag only ever filters or
// collapses content in a viewer's own feed; nothing in this package
// deletes a post, and no mechanism anywhere makes a removal apply
// network-wide — a permanent architectural boundary, not a scope
// decision. The intended real enforcement is a user choosing to reduce
// their own trust in someone acting badly, which the friend-flags
// surface exists to prompt.
//
// The namespace is the severity (ADR 0022 as amended by the
// tracker-reconciliation review): "ugc" for warnings, "annotation" for
// neutral content notes (the cw-* starter set), "appreciation" for
// positive signals. Consumers subscribe to and render the namespaces
// they support; the label-value vocabulary under each is a starter set,
// open to extension — an unknown value under a known namespace is valid
// and renders generically, per ADR 0010's accept-and-normalise posture.
package moderation

import (
	"context"
	"errors"
	"fmt"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Moderation{})
}

// KindLabel is NIP-32's label kind — shared, like all NIP-32 usage,
// with any other label consumer, disambiguated by the L namespace tag.
// Deliberately reused rather than a custom kind (ADR 0011's
// reuse-by-default): a flag is a label, and standard clients can render
// it as one.
const KindLabel = 1985

// The three namespaces a flag carries (the mechanism-level severity,
// ADR 0022 as amended): a warning, a neutral note, or a positive
// signal. Exactly these three — the namespace is a closed set, unlike
// the values under it.
const (
	NamespaceUGC          = "ugc"
	NamespaceAnnotation   = "annotation"
	NamespaceAppreciation = "appreciation"
)

func validNamespace(ns string) bool {
	return ns == NamespaceUGC || ns == NamespaceAnnotation || ns == NamespaceAppreciation
}

// flagThreshold is the trust score at and above which a labeler's flag
// counts as trusted for this node's reads: the same 0.1 the WoT engine
// itself uses to prune negligible edges (wot.DefaultConfig's Threshold),
// so a flag from someone the engine already considers noise is noise
// here too.
const flagThreshold = 0.1

// Moderation is the module. All state is captured once, at Provision,
// from module.Context — nothing here is constructed or resolved on its
// own.
type Moderation struct {
	identity identity.Signer
	publish  messaging.Publisher
	notes    repository.NoteRepository
	friend   repository.FriendshipRepository
	wotStore repository.WoTRepository
	// wiki backs the revision-rooted half of the flag lookup (ui-rework
	// ticket 09's whole-article labels): a wiki revision lives in the
	// wiki store, never in notes, so a flag against it must be resolved
	// there or the op fails "post not found" on a perfectly real target.
	// Nil in an engine that provisions moderation without the wiki
	// module; revision-rooted flags then fail the same way they did
	// before the bridge existed.
	wiki repository.WikiRepository
	self string
}

func (*Moderation) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "moderation",
		New: func() module.Module { return &Moderation{} },
	}
}

var (
	_ module.Provisioner = (*Moderation)(nil)
	_ module.Validator   = (*Moderation)(nil)
	_ module.Handler     = (*Moderation)(nil)
	_ module.Subscriber  = (*Moderation)(nil)
)

// wikiKindRevision mirrors wiki.KindRevision (8818) — see the field
// comment on Moderation.wiki for why this is a constant here rather
// than an import.
const wikiKindRevision = 8818

func (m *Moderation) Provision(ctx module.Context) error {
	m.publish = ctx.Publish
	m.notes, m.friend, m.wotStore, m.wiki = nil, nil, nil, nil
	if ctx.Store != nil {
		m.notes = ctx.Store.Notes()
		m.friend = ctx.Store.Friendship()
		m.wotStore = ctx.Store.WoT()
		m.wiki = ctx.Store.Wiki()
	}
	m.identity = ctx.Identity
	m.self = ""
	if ctx.Identity != nil {
		m.self = ctx.Identity.Pubkey()
	}
	return nil
}

// Validate rejects a configuration that could never actually flag a
// post, before any module's background work begins.
func (m *Moderation) Validate() error {
	if m.self == "" {
		return fmt.Errorf("moderation: no identity configured")
	}
	if m.notes == nil {
		return fmt.Errorf("moderation: no store configured")
	}
	if m.publish == nil {
		return fmt.Errorf("moderation: no publisher configured")
	}
	return nil
}

// FlagRequest labels one post (ticket 14). Namespace is exactly one of
// "ugc", "annotation", "appreciation" (the severity); Value is
// open-vocabulary — any string is valid under a known namespace, with
// the documented starter set (spam, cw-violence, well-sourced, ...) as
// the interoperable core. Reason is optional prose.
type FlagRequest struct {
	PostID string `json:"postId"`
	// Namespace is "ugc", "annotation", or "appreciation".
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
}

// FlagResponse echoes the persisted label and whether it reached the
// wire — the standard successful-but-unpublished result every write op
// here carries when the network send fails.
type FlagResponse struct {
	Label     repository.PostLabel `json:"label"`
	Published bool                 `json:"published"`
}

// PostLabelsRequest asks how this node should see one post's labels:
// which count for this viewer (trusted) and which don't (untrusted).
type PostLabelsRequest struct {
	PostID string `json:"postId"`
}

// TrustedLabel is one label as this viewer sees it: the label itself
// plus the flagger's trust score that decided which side of the line it
// lands on (0 for a stranger — never negative, trust is not blame).
type TrustedLabel struct {
	repository.PostLabel
	// FlaggerTrust is this node's overall trust in the labeler at read
	// time, 0 when unrated.
	FlaggerTrust float64 `json:"flaggerTrust"`
}

// PostLabelsResponse splits one post's labels by whether the viewer
// trusts the labeler: filter-or-collapse decisions consume Trusted,
// ignore Untrusted. Which posts get collapsed is the frontend's call —
// this module never hides anything on its own.
type PostLabelsResponse struct {
	Trusted   []TrustedLabel `json:"trusted"`
	Untrusted []TrustedLabel `json:"untrusted"`
}

// FriendFlagsRequest asks which direct friends have been flagged by
// people this node trusts — the surface that prompts the user's own
// trust decision (ADR 0022: enforcement is personal responsibility).
type FriendFlagsRequest struct{}

// FriendFlag is one trusted flag against one direct friend's post.
type FriendFlag struct {
	FriendPubkey string `json:"friendPubkey"`
	// LabelerPubkey is who flagged — a person this node trusts, whose
	// flag the user is being prompted to act on.
	LabelerPubkey string               `json:"labelerPubkey"`
	Label         repository.PostLabel `json:"label"`
}

// FriendFlagsResponse lists every current flag on a direct friend's
// posts by labelers this node trusts.
type FriendFlagsResponse struct {
	Flags []FriendFlag `json:"flags"`
}

func (m *Moderation) Operations() []module.Operation {
	return []module.Operation{
		module.Op("flag", m.handleFlag),
		module.Op("postLabels", m.handlePostLabels),
		module.Op("friendFlags", m.handleFriendFlags),
	}
}

// handleFlag signs and publishes a kind:1985 NIP-32 label — one
// flagging mechanism, never a local-only action, never a removal. The
// L tag carries the namespace, the l tag the (value, namespace) pair,
// the e tag the flagged post, per NIP-32's labelled-event shape.
func (m *Moderation) handleFlag(ctx context.Context, req FlagRequest) (FlagResponse, error) {
	if req.PostID == "" {
		return FlagResponse{}, fmt.Errorf("moderation: postId is required")
	}
	if !validNamespace(req.Namespace) {
		return FlagResponse{}, fmt.Errorf("moderation: namespace must be ugc, annotation, or appreciation, got %q", req.Namespace)
	}
	if req.Value == "" {
		return FlagResponse{}, fmt.Errorf("moderation: value is required (open vocabulary: any string is valid)")
	}
	if err := m.rootExists(ctx, req.PostID); err != nil {
		return FlagResponse{}, err
	}

	evt := nostr.Event{
		PubKey:    m.self,
		Kind:      KindLabel,
		Content:   req.Reason,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", req.PostID},
			{"L", req.Namespace},
			{"l", req.Value, req.Namespace},
		},
	}
	if err := m.identity.Sign(&evt); err != nil {
		return FlagResponse{}, fmt.Errorf("moderation: sign: %w", err)
	}

	label := labelFromEvent(evt)
	if err := m.notes.SaveLabel(ctx, label); err != nil {
		return FlagResponse{}, fmt.Errorf("moderation: save label: %w", err)
	}
	if err := m.publish.Publish(ctx, evt); err != nil {
		return FlagResponse{Label: label, Published: false}, nil
	}
	return FlagResponse{Label: label, Published: true}, nil
}

// rootExists proves the flagged target is real before anything is
// signed: a note first (a post, a comment, anything the notes store
// holds), then — the wiki bridge comment's own resolveRoot inspired — a
// wiki revision by event id, since revisions live in their own store.
// Whole-article labels (ticket 09) flag the revision id the reader is
// viewing; without this half, that flag fails as "post not found" on a
// perfectly real target.
func (m *Moderation) rootExists(ctx context.Context, postID string) error {
	if _, err := m.notes.Get(ctx, postID); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("moderation: look up post %q: %w", postID, err)
	}
	if m.wiki != nil {
		if _, err := m.wiki.GetRevision(ctx, postID); err == nil {
			return nil
		} else if !errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("moderation: look up revision %q: %w", postID, err)
		}
	}
	return fmt.Errorf("moderation: look up post %q: %w", postID, repository.ErrNotFound)
}

// handlePostLabels is the read that makes a flag's effect WoT-weighted:
// each labeler's flag lands on the trusted or untrusted side of the
// line by this node's own overall trust in them, so a stranger's flag
// has no effect on what this viewer sees. Trust comes from a freshly
// rehydrated engine (the topic module's per-read rule): a trust change
// takes effect on the next read, no invalidation plumbing.
func (m *Moderation) handlePostLabels(ctx context.Context, req PostLabelsRequest) (PostLabelsResponse, error) {
	if req.PostID == "" {
		return PostLabelsResponse{}, fmt.Errorf("moderation: postId is required")
	}
	labels, err := m.notes.ListLabels(ctx, req.PostID)
	if err != nil {
		return PostLabelsResponse{}, err
	}

	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return PostLabelsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}

	out := PostLabelsResponse{Trusted: []TrustedLabel{}, Untrusted: []TrustedLabel{}}
	for _, l := range labels {
		// This node's own labels are trusted outright: the WoT engine
		// tracks trust in others, never a self-edge, and the viewer's own
		// flags are by definition inputs to their own filtering.
		var score float64
		if l.LabelerPubkey != m.self {
			score, _ = engine.GetScore("", l.LabelerPubkey)
		} else {
			score = 1
		}
		tl := TrustedLabel{PostLabel: l, FlaggerTrust: score}
		if score >= flagThreshold {
			out.Trusted = append(out.Trusted, tl)
		} else {
			out.Untrusted = append(out.Untrusted, tl)
		}
	}
	return out, nil
}

// handleFriendFlags lists flags on direct friends' posts by labelers
// this node trusts — ADR 0022's prompt surface: the intended real
// enforcement is the user choosing to reduce their own trust in
// whoever vouches for or posts bad content, and this is what surfaces
// that choice. Per-friend iteration over the label table (the
// no-IN-list idiom), trust-weighted in Go, never in SQL.
func (m *Moderation) handleFriendFlags(ctx context.Context, req FriendFlagsRequest) (FriendFlagsResponse, error) {
	friends, err := m.friend.ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil {
		return FriendFlagsResponse{}, err
	}
	if len(friends) == 0 {
		return FriendFlagsResponse{Flags: []FriendFlag{}}, nil
	}

	engine, err := wot.Rehydrate(ctx, m.wotStore)
	if err != nil {
		return FriendFlagsResponse{}, fmt.Errorf("moderation: rehydrate trust graph: %w", err)
	}

	out := FriendFlagsResponse{Flags: []FriendFlag{}}
	// One labels-by-post-author lookup per friend (the no-IN-list
	// idiom), trust-weighted here rather than in SQL: a friend's
	// labelled-post set is small by construction — a label exists only
	// for posts a labeler this node has heard from bothered to flag.
	for _, f := range friends {
		labels, err := m.notes.ListLabelsByPostAuthor(ctx, f.PeerPubkey)
		if err != nil {
			return FriendFlagsResponse{}, err
		}
		for _, l := range labels {
			// No self-labeler special-case here, unlike handlePostLabels:
			// this surface exists to prompt a trust decision the viewer
			// hasn't made yet, and their own flag is a decision they
			// already made — it prompts nothing.
			if l.LabelerPubkey == m.self {
				continue
			}
			score, found := engine.GetScore("", l.LabelerPubkey)
			if !found || score < flagThreshold {
				continue // a stranger's or distrusted labeler's flag never surfaces here
			}
			out.Flags = append(out.Flags, FriendFlag{
				FriendPubkey:  f.PeerPubkey,
				LabelerPubkey: l.LabelerPubkey,
				Label:         l,
			})
		}
	}
	return out, nil
}

// Subscriptions ingests every kind:1985 label this node's engine sees —
// its own (echoed back, redundantly with handleFlag's own save, which
// SaveLabel's created_at guard makes harmless) and everyone else's —
// into local storage, latest-per-(post, labeler).
//
// Known, deliberately deferred limitation, the same one carried by
// every broad-kind ingestion in this substrate (post's kind:1,
// comment's kind:1111, wiki's kind:8818): no trust/volume gate exists
// yet — see those modules' own doc comments for why building one here
// would preempt the project's dedicated WoT/anti-amplification work
// rather than extend it. The WoT weighting is applied on read
// (handlePostLabels), never on ingest, so an untrusted flood costs
// storage but never affects what anyone sees.
func (m *Moderation) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "moderation-labels",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindLabel}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				label := labelFromEvent(*evt)
				if label.PostID == "" || label.LabelerPubkey == "" || !validNamespace(label.Namespace) || label.Value == "" {
					return nil // malformed or foreign-shaped label, nothing usable to record
				}
				return ctx.Store.Notes().SaveLabel(ctx, label)
			},
		},
	}
}

// labelFromEvent builds the local storage representation of a signed
// kind:1985 NIP-32 label — the one place a nostr.Event becomes a
// repository.PostLabel, shared by handleFlag (this node's own) and
// Subscriptions' Handle (everyone else's), so the two paths can never
// drift apart on how a field or tag is derived. Resolved via a full
// loop rather than nostr.Tags.Find: a third-party client's event could
// carry more than one occurrence of a tag, and Find would silently take
// the first rather than the last.
func labelFromEvent(evt nostr.Event) repository.PostLabel {
	var postID, namespace, value string
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			postID = tag[1]
		case "L":
			namespace = tag[1]
		case "l":
			// A bare l value without its namespace annotation still names
			// a label; the L tag decides which namespace it belongs to.
			// Unconditional assignment, not a first-write-wins guard, so
			// a repeated l tag resolves the same last-wins way the e and L
			// branches above do.
			value = tag[1]
		}
	}
	return repository.PostLabel{
		PostID:        postID,
		LabelerPubkey: evt.PubKey,
		Namespace:     namespace,
		Value:         value,
		Reason:        evt.Content,
		CreatedAt:     int64(evt.CreatedAt),
	}
}
