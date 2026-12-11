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
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

func init() {
	module.Register(&Post{})
}

// Kind is the standard Nostr short text note kind (NIP-01). A post's tags
// ride as ordinary "t" tags on this same kind — no dedicated kind or
// wrapper of our own, exactly what makes them readable by any standard,
// non-Hyfae Nostr client via a plain NIP-12 filter.
const Kind = 1

// KindRepost is the NIP-18 repost kind: a lightweight "X reposted this"
// wrapper — the reposted event itself is embedded in Content as JSON, so
// consumers can render it without re-fetching. NIP-18 restricts the shape
// to kind:1 targets, which is exactly this module's own Kind.
const KindRepost = 6

// KindContextAttach is the parameterized replaceable kind one attached
// wiki context rides (NIP-33, ADR 0023's registry, ADR 0035): the d tag
// is the annotated post's id, so (kind, attacher, post) addresses one
// attacher's current context on one post — which is exactly the store's
// latest-per-(post, attacher) PK, put on the wire. An attacher
// re-attaching a different article replaces their previous attachment by
// address — the same NIP-33 shape kind:30005 community notes used
// before ticket 11 retired them.
const KindContextAttach = 30007

// Ticket 20's thin-feed routing reports tag-activity relays capped at
// BudgetTagRelays — read at the call site, never re-literalised here, so
// the reported set and the set the planner actually dials cannot disagree
// (the ratchet's two-names-for-one-number failure, now fused).

// Post is the module. All state is captured once, at Provision, from
// module.Context — nothing here is constructed or resolved on its own.
type Post struct {
	publish    messaging.Publisher
	notify     module.Notifier
	notes      repository.NoteRepository
	ownerStore repository.Store
	reposts    repository.RepostRepository
	ratings    repository.RatingRepository
	// profiles is the nodes table behind the author name/avatar
	// enrichment (kind-0-profiles ticket 03): the profile module
	// writes it, this read side only reads. Nil in the storeless test
	// shape — enrichment then degrades to the pubkey, exactly the
	// pre-ticket rendering.
	profiles repository.NodeRepository
	identity identity.Signer
	self     string
	// wotStore backs the wiki-context read's per-attacher scores
	// (ticket 27): rehydrated per call, the topic module's per-read
	// rule, so a trust change takes effect on the next read without
	// invalidation plumbing.
	wotStore repository.WoTRepository
	// emission is flood-control ticket 01's ingestion-side budget:
	// ADR 0035 names context-attach as an open abuse surface (anyone
	// may attach to anyone's post, stored by every node) — an
	// unknown-trust attacher is now capped per EmissionWindow.
	emission *network.EmissionLimiter
	// wiki backs attachContext's revision lookup (ticket 27): the
	// reference must name a revision this node actually holds and that
	// belongs to the named article. Optional — an engine with no wiki
	// store skips the check and records the reference as given (the
	// module-test setups that provision post without wiki).
	wiki repository.WikiRepository
	// conn/view are the network handles behind ticket 20's thin-feed
	// routing, resolved from the relayhost pseudo-module like the relay
	// and topic modules do it. Nil in an engine without that host —
	// feed routing then degrades to purely local reads, exactly the
	// pre-ticket-20 behaviour, rather than failing provisioning.
	conn *network.ConnectionManager
	view *network.NetworkView
	// follows is the related rail's (shelf-mentions) follow graph, resolved
	// from a relayhost carrying social.FollowGraph the way conn/view are.
	// Nil in an engine without such a host — related then returns empty,
	// the same optional-by-design degrade conn's own nil carries.
	follows *social.FollowGraph
	// ingestSignalMu/lastIngestSignal throttle the live-ingest
	// notification (the "optimistic feed" ask): one signal per window
	// no matter how many events the burst delivers, the window being
	// the gap a reader's re-read needs to actually land. Guarded by
	// the mutex because the posts subscription handler runs per event
	// on the engine's dispatch.
	ingestSignalMu   sync.Mutex
	lastIngestSignal time.Time
	// backfillHost is the relayhost pseudo-module itself, resolved the
	// same optional way as follows. The backfill it exposes is read
	// per ask, not snapshotted: the host face exists at Provision but
	// the sim's catchup builds the backfill after the engine boots
	// (the FFI root's relayHost reads its package var per call — the
	// same live indirection). Nil in an engine without that host —
	// the single-author feed's AskNetwork then has nothing to call
	// and degrades to its pre-ticket-21 widen-only behavior.
	backfillHost any
	// forget is the local-loss recovery seam (noteForgetHost): a row
	// deletion calls it so the delivery-side dedup entries (the pump's
	// seen map, the netNotes cache) forget the deleted event too. Nil
	// in a host without the seam — the delete's forget is then a no-op,
	// the pre-seam behavior.
	forget func(eventID string)
	// aliases is the related rail's other optional seam: the rating
	// module's alias query, resolved at Provision the same way (the wiki
	// module's TrustApplier pattern). Nil in an engine without rating —
	// related then matches literal tags only, never an error.
	aliases aliasQuerier
	// mutes backs the follow feed's author exclusion
	// (block-and-report ticket 01): ListByAuthor is deliberately
	// unfiltered at the repository layer (the profile page of a
	// deliberately-opened author must keep rendering), so the feed
	// boundary filters here. Nil in an engine without a store —
	// isMuted then answers false, the pre-ticket behavior.
	mutes repository.MuteRepository
	// verdictStore is the ticket-03 verdict set (author blocks, tag
	// mutes, the per-author tag cross), resolved with mutes. Nil in an
	// engine without a store — the verdict ops then answer with an
	// error rather than pretending a verdict was taken.
	verdictStore repository.VerdictRepository
	// reads is the per-viewer read state (ADR 0031): what this user has
	// already read, written only by the markRead op's impression
	// reports and consulted by every feed branch's pre-cap pass. The
	// interface is the repository's PostReadRepository narrowed to the
	// two methods the module uses; nil only in a directly-constructed
	// test shape, where the feed degrades to unfiltered (the isMuted
	// fail-open precedent) and markRead errors honestly.
	reads postReadStore
	// detacher is the moderation seam behind wayfinder ticket 02's
	// off-topic effect: an applied-tier off-topic/<tag> label detaches
	// the tag from the labelled post at read time, so the post leaves
	// that tag's feed. Resolved at Provision like aliases (the same
	// optional-by-design pattern — post never imports moderation's
	// package); nil in an engine without moderation, where tag feeds
	// render exactly as before.
	detacher labelDetacher
	// The inline-embed burst window (perf-hardening ticket 07): how
	// many notes the subscription loop embedded since the window
	// opened, so a catch-up flood defers to the backfill worker past
	// the threshold.
	embedBurstOpen  time.Time
	embedBurstCount int
	// checks is the community seam behind ADR 0034's check votes: the
	// per-viewer tally and tier of each attached-article check on a
	// post, so getContext can drop hidden-tier attachments and order
	// the rest by support. All basic types in the interface — the
	// labelDetacher rule: post never imports the community package.
	// Nil in an engine without community; attachments then render
	// exactly as before.
	checks checkTallier
	// effects is the moderation seam's full per-viewer verdict (hide,
	// blur, detach in one weighted pass — ADR 0030's honored flags):
	// resolved from the same moderation sibling as detacher, nil in an
	// engine without moderation, where feeds render exactly as before.
	// When present it subsumes detacher's detach-only answer, and the
	// feed passes resolve one verdict per note, never two passes.
	effects feedEffectsProvider
	// effectsBatch is the optional per-page verdict seam (ticket 16's
	// M8): moderation's FeedEffectsBatch, one rehydrate per page.
	effectsBatch interface {
		FeedEffectsBatch(ctx context.Context, postIDs []string) (map[string]bool, map[string]bool, map[string]map[string]bool)
	}
	// mediaEffects is the tag-scoped attachment-label leg. One call per feed
	// pass batches all hashes on the page; unlike FeedEffects its spam verdict
	// never hides an untagged profile or an opened thread.
	mediaEffects mediaTagEffectsProvider
	// communityTags is a read-only enrichment. Moderation batches the page's
	// e-targeted tag labels; the author's stored Note.Tags remain untouched.
	communityTags communityTagProvider
	// annotationTags is the label-side read behind the community tag
	// union (feature-gap ticket 04): the tag feed's held posts carrying
	// a standing annotation:tag/<name> label. Nil degrades to literal
	// tag rows only.
	annotationTags annotationTagSource
	// authors is the author leg of the same moderation seam: of the
	// authors a feed is about to show, the ones this viewer holds a
	// compromise alarm about, whose notes therefore leave this viewer's
	// feed (ADR 0041). Resolved from the same sibling as effects, nil in
	// an engine without moderation — and, like effects, it carries its
	// own kill-switch answer, so "badges only" restores the whole feed.
	authors authorQuarantine
	// suggester is the tag-suggestion embedding seam (tag-suggestion
	// ticket 01): resolved from the suggesthost sibling (the
	// relayhost pattern), nil in an engine without one — suggestTags
	// then answers empty and create skips embedding, never a
	// provisioning failure. The composition root decides per tier
	// how the model loads (native: DataDir file; browser: bytes via
	// an op, ticket 02).
	suggester suggestModel
	// log is the module-tagged logger from Provision, for the
	// best-effort paths whose failures must be loud without
	// aborting the operation they ride on.
	log *slog.Logger
	// QueuedWiden is the staleness widen's background task (the
	// priority doctrine: reads never network). Wired by the
	// composition root (engine.go); Provision defaults it so
	// hand-built module graphs — the contract tests — run the same
	// background shape instead of silently networking inline.
	QueuedWiden *QueuedWidenState

	// wotCache is the shared rehydrated trust engine for every read
	// that needs one (engagement batches, getContext, related, the
	// structural emission gate). The per-call wot.Rehydrate was two
	// full graph scans plus two score recomputes — on the wasm tier
	// that is seconds of the single connection per read, and the feed
	// page ran several per screen (the 12:5x live run: post.feed
	// 5.7s, twenty getContext at 500ms each, every scroll a timeout
	// storm). Validated by TrustEpoch — the store's newest
	// materialization stamp — so a trust write between reads rebuilds
	// before the next read serves it (the write-after-read shape the
	// tests pin); wotCacheMinTTL only bounds the probe's frequency.
	// Nil-answer (a failed load or probe) falls back to the
	// neutral-trust paths without a per-read retry.
	// wotShared is the package-level shared cache (ticket 16): the
	// (trust-write epoch, UTC day) validation lives in wot.CachedEngine,
	// shared by every module; Post's hand-rolled fields are gone with
	// this swap.
	wotShared *wot.CachedEngine
}

// labelDetacher is the moderation module's read-time detach surface,
// resolved as a sibling so post never imports the moderation package
// (the aliasQuerier seam's pattern, itself the wiki module's
// TrustApplier pattern).
type labelDetacher interface {
	DetachedTags(ctx context.Context, postID string) map[string]bool
}

// checkTallier is the community module's per-viewer check-verdict
// surface (ADR 0034): per-article tallies and tiers for one post's
// attached-article checks, keyed by the article coordinates.
// repository types, not community ones, so no feature-module import —
// the labelDetacher rule.
type checkTallier interface {
	AttachmentVerdicts(ctx context.Context, postID string) (map[repository.ArticleRef]float64, map[repository.ArticleRef]string, error)
	// AttachmentVerdictsForPosts is the batched form the feed-card
	// marker reads — one trust-graph rehydrate for the whole page.
	// Engine rides the request-scoped thread (the sweep's performance
	// M4, ticket 12): the feed read rehydrates once and hands the
	// engine down; nil rehydrates here, the pre-threading shape.
	AttachmentVerdictsForPosts(ctx context.Context, postIDs []string, engine *wot.WoTEngine) (map[string]map[repository.ArticleRef]float64, map[string]map[repository.ArticleRef]string, error)
	// AttachmentSelfVotes is post-improve-flow ticket 02: the viewer's
	// own latest attachment verdicts for one post, keyed the same way,
	// so a getContext row can render a cast vote as cast.
	AttachmentSelfVotes(ctx context.Context, postID string) (map[repository.ArticleRef]bool, error)
}

// feedEffectsProvider is the widened moderation seam (ADR 0030): the
// per-viewer effect verdict for one post — hidden from this viewer's
// feeds, blurred in them, and the tags read-time assembly must detach.
// Declared with plain return types for the same sibling-seam reason as
// labelDetacher (no cross-module import); moderation's FeedEffects is
// the implementation, and it returns the detach set the legacy seam
// already answered with, so an engine whose moderation carries the
// full method never pays for two passes per note.
type feedEffectsProvider interface {
	FeedEffects(ctx context.Context, postID string) (hidden, blurred bool, detached map[string]bool)
}

// authorQuarantine is the author leg of the same moderation seam (ADR 0041):
// given the authors one page of a feed is about to show, which of them this
// viewer holds a self-signed compromise alarm about, and whose notes therefore
// leave this viewer's feed. Declared locally for the labelDetacher reason —
// post never imports moderation's package.
//
// Batch rather than per-note because the verdict is a property of an author and
// a page is a handful of authors spread over hundreds of notes; one call per
// feed pass answers the whole page, and moderation answers it with one read.
type authorQuarantine interface {
	FeedAuthorsHidden(ctx context.Context, pubkeys []string) map[string]bool
	// FeedAuthorsFlagBlocked is the person-flag leg (the owner's
	// "flag that blocks users for people who agree"): persons whose
	// acting-value person labels (harassment, spam, bot, impersonation)
	// tallied to the applied tier under THIS viewer's trust. Same
	// batch, same fail-open, same never-self rule.
	FeedAuthorsFlagBlocked(ctx context.Context, pubkeys []string) map[string]bool
}

// mediaTagEffectsProvider is the attachment-label leg of the moderation seam.
// It returns post IDs excluded from every tag feed by applied spam labels and
// per-post tag sets detached by applied off-topic labels. Inputs are notes, not
// hash lists, so post never reconstructs media rows or imports moderation.
type mediaTagEffectsProvider interface {
	MediaTagEffects(ctx context.Context, notes []network.Note) (spam map[string]bool, detached map[string]map[string]bool)
}

// communityTagProvider returns one tag -> strongest contributor map per post.
// It stays basic-typed so post does not import moderation for an optional badge.
type communityTagProvider interface {
	CommunityTagContributors(ctx context.Context, notes []network.Note, engine *wot.WoTEngine) map[string]map[string]string
}

// annotationTagSource is the tag feed's label-side read (feature-gap
// ticket 04): held posts carrying a standing annotation:tag/<name>
// label naming one of the tag set's members. Optional like the
// communityTagProvider seam — a build without moderation unions
// nothing, and the feed stays what its literal tag rows say.
type annotationTagSource interface {
	HeldNotesWithAnnotationTags(ctx context.Context, tags []string) ([]network.Note, error)
}

// postReadStore is the feed's slice of the repository's PostRead
// repository (ADR 0031): record impressions, ask which of these ids
// were already read. Narrow and local like every other module-side
// seam declaration.
type postReadStore interface {
	MarkRead(ctx context.Context, noteIDs []string) (int, error)
	ReadSet(ctx context.Context, noteIDs []string) (map[string]bool, error)
	// ActivitySinceRead is ADR 0032's resurfacing input: the read posts
	// whose comments are newer than the viewer's last attention.
	ActivitySinceRead(ctx context.Context) ([]repository.ReadActivity, error)
}

// followsHost is the optional widening of relay.Host the related rail
// needs: a relayhost that can also name this node's follow graph. Kept
// as a narrow private interface rather than a method added to relay.Host
// itself, so every existing fake host (feedHost in post/wiki/topic
// tests) satisfies the assertion exactly as it does today and only a
// production-flavoured host (the FFI root's relayHost) opts in.
type followsHost interface {
	Follows() *social.FollowGraph
}

// backfillHost is another such narrow widening: a relayhost that can
// also hand back the on-demand two-phase want-list path (relays-as-
// trackers ticket 21), the same opt-in shape followsHost uses so every
// existing fake host in this module's tests keeps satisfying relay.Host
// without growing a method it has no backfill to return.
type backfillHost interface {
	Backfill() *network.Backfill
}

// backfillNow resolves the host's live backfill at ask time. The FFI
// root's relayHost reads its package var per call (engine.go), so a
// backfill that stands after Provision is still visible here; a
// snapshot taken at Provision would freeze the pre-boot nil forever —
// the sim's catchup stands after engine boot (the negentropy A500
// wedge's root cause).
func (p *Post) backfillNow() *network.Backfill {
	if bh, ok := p.backfillHost.(backfillHost); ok {
		return bh.Backfill()
	}
	return nil
}

// noteForgetHost is the local-loss recovery seam's module side (the
// relay-amnesia scenario's sim proof): a row deletion must clear the
// delivery-side dedup entries with it — the pump's seen map and the
// netNotes delivery cache — or a replay of the deleted note is skipped
// forever and re-fetching the deleted note is impossible by
// construction. The same opt-in widening shape followsHost uses: a
// host without the method keeps satisfying the existing interfaces,
// and the delete handler's forget is a no-op absent the seam.
type noteForgetHost interface {
	ForgetIngestDedup(eventID string)
}

func (p *Post) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID: "post",
		// New returns the RECEIVER: the composition root (and the
		// widen queue's tests) pre-build the instance to hold state
		// (the QueuedWidenState, the engine-wired backgroundGate) — a
		// fresh &Post{} here made the engine provision a DIFFERENT
		// object than the one holding that state, so every pre-wired
		// field was silently nil on the instance the handlers ran on
		// (the 02:4x probe: p.conn nil in the queue's goroutine, the
		// widen a silent no-op). The pre-made-instance pattern the
		// retention and follow modules use requires this; modules
		// without pre-built state are unaffected by the receiver.
		New: func() module.Module { return p },
	}
}

var (
	_ module.Provisioner = (*Post)(nil)
	_ module.Validator   = (*Post)(nil)
	_ module.Handler     = (*Post)(nil)
	_ module.Subscriber  = (*Post)(nil)
	_ module.Worker      = (*Post)(nil)
)

func (p *Post) Provision(ctx module.Context) error {
	p.publish = ctx.Publish
	p.notify = ctx.Notify
	p.ownerStore = ctx.Store
	// The staleness widen's queue: every Provisioned module widens off
	// the read path (the priority doctrine). A composition root may
	// pre-set its own state (engine.go); the default here keeps
	// hand-built module graphs (the tests) on the same background
	// shape instead of silently running the fetch inline.
	if p.QueuedWiden == nil {
		p.QueuedWiden = &QueuedWidenState{
			Pending:  make(map[string][]WidenJob),
			Inflight: make(map[string]bool),
			LastDone: make(map[string]time.Time),
		}
	}
	p.wotShared = wot.NewCachedEngine()
	p.notes = nil
	p.reposts = nil
	p.ratings = nil
	p.mutes = nil
	p.verdictStore = nil
	p.reads = nil
	if ctx.Store != nil {
		p.notes = ctx.Store.Notes()
		p.reposts = ctx.Store.Reposts()
		p.ratings = ctx.Store.Ratings()
		p.wotStore = ctx.Store.WoT()
		p.wiki = ctx.Store.Wiki()
		p.profiles = ctx.Store.Nodes()
		p.mutes = ctx.Store.Mutes()
		p.verdictStore = ctx.Store.Verdicts()
		p.reads = ctx.Store.PostReads()
	}
	p.identity = ctx.Identity
	p.self = ""
	if ctx.Identity != nil {
		p.self = ctx.Identity.Pubkey()
	}
	p.emission = network.NewEmissionLimiter(nil)
	// Ticket 20's feed routing is optional-by-design: resolve the
	// relayhost pseudo-module's ConnectionManager when the host is
	// registered, and leave conn nil otherwise (an engine without the
	// network host — the module-test setups — gets the exact
	// pre-ticket-20 local-only feed rather than a provisioning failure).
	// ErrNotRegistered-style absence is not an error here; only a
	// registered host with the wrong shape is.
	p.conn, p.view = nil, nil
	p.follows = nil
	p.backfillHost = nil
	p.forget = nil
	if host, err := ctx.Module(relay.HostID); err == nil {
		// The forget seam resolves independently of relay.Host: a test
		// host can stand for the dedup alone without implementing the
		// full host face (Conn/View), the same opt-in isolation.
		if fh2, ok := host.(noteForgetHost); ok {
			p.forget = fh2.ForgetIngestDedup
		}
		if h, ok := host.(relay.Host); ok {
			p.conn = h.Conn()
			p.view = h.View()
			if fh, ok := host.(followsHost); ok {
				p.follows = fh.Follows()
			}
			if _, ok := host.(backfillHost); ok {
				// The widening is satisfied; the backfill itself is read
				// per ask through backfillNow — the sim's catchup stands
				// it after this Provision runs.
				p.backfillHost = host
			}
			if fh2, ok := host.(noteForgetHost); ok {
				p.forget = fh2.ForgetIngestDedup
			}
		}
	}
	// The alias query seam, resolved the same way the wiki module
	// resolves rating's TrustApplier: optional-by-design, asserted to a
	// locally-declared interface, post never imports rating's package.
	p.aliases = nil
	if anyMod, err := ctx.Module("rating"); err == nil {
		if q, ok := anyMod.(aliasQuerier); ok {
			p.aliases = q
		}
	}
	// The off-topic detach seam, the full per-viewer effect seam (ADR 0030)
	// and the author quarantine leg of it (ADR 0041), all resolved the same
	// way from moderation: whichever shape the sibling answers with, the feed
	// uses the widest one it gets and never pays twice per note (see
	// noteEffects). authors is asked per feed pass rather than per note, so
	// it is resolved even in an engine whose moderation answers only this leg.
	p.detacher, p.effects, p.mediaEffects, p.communityTags, p.authors = nil, nil, nil, nil, nil
	p.annotationTags = nil
	if anyMod, err := ctx.Module("moderation"); err == nil {
		if d, ok := anyMod.(labelDetacher); ok {
			p.detacher = d
		}
		if e, ok := anyMod.(feedEffectsProvider); ok {
			p.effects = e
		}
		// The per-page batch seam (moderation-ux ticket 16's M8): an
		// engine whose moderation answers the batch pays one rehydrate +
		// one exclusion load per feed page instead of one per note.
		if e, ok := anyMod.(interface {
			FeedEffectsBatch(ctx context.Context, postIDs []string) (map[string]bool, map[string]bool, map[string]map[string]bool)
		}); ok {
			p.effectsBatch = e
		}
		if media, ok := anyMod.(mediaTagEffectsProvider); ok {
			p.mediaEffects = media
		}
		if ats, ok := anyMod.(annotationTagSource); ok {
			p.annotationTags = ats
		}
		if community, ok := anyMod.(communityTagProvider); ok {
			p.communityTags = community
		}
		if a, ok := anyMod.(authorQuarantine); ok {
			p.authors = a
		}
	}
	// The check-vote seam (ADR 0034): community's per-viewer verdicts
	// on attached-article checks, so getContext can drop hidden-tier
	// attachments and order the rest by support. Nil in an engine
	// without community — the attachments then render exactly as
	// before, the same optional-by-design degrade.
	p.checks = nil
	if anyMod, err := ctx.Module("community"); err == nil {
		if ck, ok := anyMod.(checkTallier); ok {
			p.checks = ck
		}
	}
	// The tag-suggestion embedding seam (tag-suggestion ticket 01),
	// resolved the same way from the suggesthost sibling: the model
	// when the host carries one, nil (feature off, empty answers)
	// otherwise.
	p.suggester = nil
	if anyMod, err := ctx.Module(suggestHostID); err == nil {
		if m, ok := anyMod.(suggestModel); ok {
			p.suggester = m
		}
	}
	p.log = ctx.Log
	return nil
}

// Validate rejects a configuration that could never actually create,
// repost, rate-summarize, or find a post, before any module's background
// work begins. All three repository handles are required for the compass
// + repost counts on feed (ticket 18) to be meaningful rather than
// silently empty.
func (p *Post) Validate() error {
	if p.self == "" {
		return fmt.Errorf("post: no identity configured")
	}
	if p.notes == nil {
		return fmt.Errorf("post: no store configured")
	}
	if p.reposts == nil {
		return fmt.Errorf("post: no repost store configured")
	}
	if p.ratings == nil {
		return fmt.Errorf("post: no rating store configured")
	}
	if p.publish == nil {
		return fmt.Errorf("post: no publisher configured")
	}
	return nil
}

// CreateRequest asks to publish a new post.
type CreateRequest struct {
	Content string `json:"content"`
	// Tags carries the post's topics — at least one is required
	// (ADR 0029). Tags are normalized (trimmed, lowercased, deduped,
	// empties dropped), so the requirement is about surviving
	// normalization: a request whose only tag is punctuation is a
	// tagless request and the create fails.
	Tags  []string                  `json:"tags"`
	Media []network.MediaAttachment `json:"media"`
	// MentionsPostID optionally names one post this post references
	// (shelf-mentions): a plain, no-stance post-to-post reference carried
	// as a ["e", id, "mention"] NIP-10 marker plus a ["p", author] tag for
	// the mentioned post's author (so the reference routes to their inbox
	// relays and notifies them through the standard delivery path, with
	// no new kind). v1 is exactly one mention per post; the author of the
	// mentioned post must be resolvable locally (we must hold the post).
	MentionsPostID string `json:"mentionsPostId"`
	// MentionPubkeys optionally selects people this post addresses with p tags;
	// unlike MentionsPostID, this mentions identities rather than another post.
	MentionPubkeys []string `json:"mentionPubkeys,omitempty"`
	// Lang optionally declares the post's language (i18n ticket 03), a
	// BCP-47 tag carried as the NIP-32 pair ["L","lang"] ["l",code,"lang"].
	// Empty — the default — means unspecified, deliberately never
	// "English": an absent label is an honest "the author didn't say",
	// not a claim. NormalizeLang lowercases and validates; junk is
	// dropped as unspecified rather than failing the create (a label
	// is metadata, not a gate).
	Lang string `json:"lang"`
	// TranslateOf optionally names the post this one translates (i18n
	// ticket 04): carried as an ["e", id, "", "i18n"] tag, so an
	// edition remains an ordinary kind:1 post a stock client renders
	// as one. The referenced post must be held locally — the same rule
	// MentionsPostID follows — because an edition pointing at bytes
	// this node has never seen is an edge no reader can follow. An
	// edition by a different author than the original is a translation
	// by someone else, which is legitimate; "same author" is not an
	// invariant.
	TranslateOf string `json:"translateOf"`
	// QuoteID names the held original this post quotes. It emits
	// NIP-18's `q` tag on an ordinary kind-1 post, never a comment
	// kind:1111 or a thread root/parent reference.
	QuoteID string `json:"quoteId"`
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

// FeedRequest asks for a feed of posts. Either half can scope it: Tag
// alone is the tag feed; Authors alone (any order, empty/absent = no
// filter) is the follow feed's query — posts by the followed set. Both
// set is the intersection. The post module deliberately does not know
// what a follow is: the caller resolves the author list itself (ticket
// 25's decision — the same Follow/Friend conflation the glossary
// rejects stays rejected at op level too), so this op stays a dumb
// author-set filter with no social-graph import.
type FeedRequest struct {
	Tag string `json:"tag"`
	// Authors filters to posts authored by any of these pubkeys.
	Authors []string `json:"authors"`
	// Limit caps the response length after sorting; 0 or negative means
	// one default page (DefaultFeedLimit), never uncapped. The feed is
	// rendered newest-first through a UI viewport of a dozen cards, and
	// the whole list crosses the FFI boundary as one JSON payload — a
	// 24k-post "All" feed answers with megabytes of JSON and freezes
	// the app while the UI thread decodes it (observed as the PC build
	// locking up seconds after start), which is why an omitted limit is
	// a default page rather than "everything this node holds".
	Limit int `json:"limit"`
	// Tags scopes the tag feed to a SET of tags instead of the single
	// Tag field — day-one the set holds one tag, but the shape is the
	// multitab request (main-functions ticket 04's answer 8): pinned
	// tabs like "#tech #go minus #pokemon" are tag sets, so the
	// request carries the set from the start rather than growing a
	// list field later. MatchAll selects the matching mode: false
	// (default) is any-of (a post carrying any set member matches),
	// true is all-of (a post must carry every member). Both modes are
	// delivered because people can utilize a tag feed to its fullest
	// with either — the user's own addition. When both Tag and Tags
	// are sent, Tag is appended to the set.
	Tags []string `json:"tags"`
	// Exclude drops any post carrying one of these tags from the
	// result, applied after the set matching — the "minus #pokemon"
	// half of the multitab shape.
	Exclude []string `json:"exclude"`
	// Objects scopes the feed to an object slice (the objects feature,
	// .scratch/objects/spec.md): posts carrying any of the referenced
	// links (r tags) or media hashes (imeta sha256s), newest first.
	// Union semantics — the one-object case a chip tap sends is exactly
	// one member. An object slice is its own read: combining objects
	// with authors or tags is rejected rather than silently narrowed,
	// because no surface asks for that intersection yet and a silent
	// narrowing would be a wire lie.
	Objects []repository.ObjectRef `json:"objects"`
	// MatchAll selects the tag set's matching mode: false (default)
	// is any-of, true is all-of.
	MatchAll bool `json:"matchAll"`
	// Rank turns on the feed builder (main-functions ticket 04):
	// absent/nil is the recency contract every existing consumer
	// holds (the backfill-merge path passes no rank params and must
	// keep receiving newest-first); present, the tag feed is COMPOSED
	// — window + quality rank + benefit-of-the-doubt pools + quota
	// interleave — instead of recency-stacked. Tag feeds only: the
	// friends feed is curated at follow time and the discovery ring
	// is a bounded stranger sample; neither is the builder's subject
	// (the ticket's answer 5).
	Rank *FeedRankParams `json:"rank"`
	// Widen forces the thin-feed network widen past the staleness
	// gate (the reopen gesture: the user re-entering a tag asks for
	// whatever the relays hold past the newest local note, exactly
	// like reloading a feed on a centralized platform — "I lot of
	// time refresh page to get the newest"). Absent/false, the widen
	// fires only when the newest local note is older than the
	// staleness window; the dial-move re-requests never set it, so a
	// composition change alone cannot reopen the query flood.
	Widen bool `json:"widen"`
	// IncludeRead asks for the pre-ADR-0031 feed: already-read posts
	// reappear interleaved by their normal ranking. The default
	// (false) drops them, with a fallback — profile-style surfaces
	// and other "show me everything by this author" consumers opt
	// in here rather than the filter growing per-branch exceptions.
	IncludeRead bool `json:"includeRead"`
	// AskNetwork fires an on-demand backfill ask (RequestProfile,
	// relays-as-trackers ticket 21) for this author's older history when
	// Authors names exactly one author (the profile-screen shape) — the
	// explicit "ask network"/"load more" affordance, sent only when the
	// client's own view looks exhausted and the user taps it. Unlike
	// Widen (a one-shot direct relay query, unchanged by this field),
	// this is the two-phase want-list path peers can answer even when
	// relays hold nothing — the worst-case recovery leg. Ignored for a
	// multi-author feed (home/tag feeds): there is no single "whose
	// profile is this" subject for RequestProfile to chase.
	AskNetwork bool `json:"askNetwork"`
	// Before is an older-page boundary for the author-filtered Shelf read.
	// Its timestamp alone is not a cursor: events sharing a second are
	// tie-broken by event ID, so moving older never skips that cohort.
	Before *FeedCursor `json:"before,omitempty"`
}

// FeedCursor identifies the last post in a held page. The read is ordered by
// timestamp descending, then event ID descending, so the same pair also forms
// an exclusive and stable lower boundary when newer content arrives.
type FeedCursor struct {
	CreatedAt int64  `json:"createdAt"`
	EventID   string `json:"eventId"`
	// Served is the composed continuation: post ids already emitted, grouped
	// by their pool at serve time. It is not a recency fallback boundary.
	Served map[string][]string `json:"served,omitempty"`
	// Asks is the already-served ask set. Resolution removes a stored ask;
	// this set covers a still-open ask once it has consumed its one page slot.
	Asks []string `json:"asks,omitempty"`
}

// FeedRankParams is the feed builder's composition config
// (main-functions ticket 04, answer 4: the dials re-meant). Every
// field is a composition parameter, not a sort weight — a pure sort
// stratifies (ten unknowns in a row, a wall of agreeing posts), and
// the builder exists to MIX. The struct is deliberately typed and
// additive: a new pool axis plugs in as a new field plus its quota,
// never a redesign (the user's extendability requirement, answer 7).
type FeedRankParams struct {
	// Depth is the read horizon into each materialized pool's ranked rows
	// (default 150). Recency loosens or tightens stored depth at read time;
	// it never triggers projection maintenance and is not a display sort.
	Depth int `json:"depth"`
	// QualityFloor is the soft floor on avgQuality (default 0.4, the
	// ticket's answer 4): a below-floor post enters the batch only
	// when the pools above the floor cannot fill it. Absolute value
	// first; a relative/percentile floor mode is a typed extension
	// point for later (explicitly rejected as the default: "you
	// don't want 5 0 and 5 100 quality posts").
	QualityFloor float64 `json:"qualityFloor"`
	// Quotas are the composition's target shares per pool. Zero
	// means the default split (below-floor excluded, the rest split
	// between rated and BoD by BoDShare). Quotas are TARGETS, not
	// gates: when a pool cannot fill its share the builder
	// backfills from the richest pool and the batch stays full —
	// full feed beats pure composition (answer 3).
	Quotas map[string]float64 `json:"quotas"`
	// BoDShare is the share of the batch reserved for unrated
	// in-graph authors' posts (benefit of the doubt, default 0.3):
	// the tag feed's ranking exists to FEED THE RATING SYSTEM, so an
	// unrated post from someone inside the trust graph rides high
	// enough to get rated. A stranger's unrated post sits at the
	// bottom until rated — BoD is the graph's unknowns, not
	// everyone's; the stranger's path to visibility is the
	// discovery ring.
	BoDShare float64 `json:"bodShare"`
	// TrustShare is how much the viewer's trust in the post's author
	// weighs into the within-pool rank (ADR 0033, default 0.3):
	// score = (1-trustShare)*avgQuality + trustShare*trustInAuthor, so
	// trust in the author and the post's ratings COMBINE instead of the
	// ratings standing alone. The unrated pools order by author trust
	// desc — trust is the only signal they carry. An author absent
	// from the graph is neutral (0.5), never a lying zero, so a
	// stranger's recency order survives.
	TrustShare float64 `json:"trustShare"`
	// DistrustFloor is the author-trust level below which the author's
	// posts are demoted to backfill-only (ADR 0033, default 0.15 when
	// zero/negative): a `distrusted` pool with no default quota, the
	// same soft posture as ratedBad under the quality floor — low trust
	// costs the author feed slots without anyone having to file a flag,
	// but a starved batch still backfills from the pool rather than
	// going short. Authors absent from the graph are neutral (0.5) and
	// never fall through this floor; only the graph's own low entries
	// do.
	DistrustFloor float64 `json:"distrustFloor"`
	// AgreeSplit is the agreement-axis target between more-agreeing
	// and more-disagreeing rated posts (default 0.5 = balanced): the
	// user's example — 0.5 means the next batch of ten has ~5
	// agreeing and ~5 disagreeing, so a pure consensus wall never
	// forms.
	AgreeSplit float64 `json:"agreeSplit"`
	// TagWeights is the caller's per-tag interest profile (feed
	// tailoring): a 0..1 weight per tag the reader cares about. The
	// builder reorders WITHIN its pools by these weights — a post
	// carrying a high-weight tag rides up its pool — but the pool
	// quotas (disagreeing share, BoD share) are structurally
	// untouched: tailoring must never thin opposing views or the
	// graph's unknowns, the composition exists to feed the rating
	// system (the echo-chamber guardrail the whole design stands on).
	// Empty map or unknown tags are exact no-ops. Device-local by
	// design: the caller computes its own profile; the node never
	// derives one for anyone.
	TagWeights map[string]float64 `json:"tagWeights"`
}

// TagNewestRequest asks for the newest held post's timestamp per tag
// (the sweep's subscriptions grilling, Q3/Q9): the subscription home's
// qualitative new-state input. The map carries unix seconds; a tag
// with no held posts is absent.
type TagNewestRequest struct{}

// TagNewestResponse carries one entry per held tag.
type TagNewestResponse struct {
	Newest map[string]int64 `json:"newest"`
}

// handleTagNewest reads the newest-per-tag map for the subscription
// home's rows.
func (p *Post) handleTagNewest(ctx context.Context, _ TagNewestRequest) (TagNewestResponse, error) {
	newest, err := p.notes.NewestPostPerTag(ctx)
	if err != nil {
		return TagNewestResponse{}, fmt.Errorf("post: tag newest: %w", err)
	}
	return TagNewestResponse{Newest: newest}, nil
}

// TagCountsRequest asks for the tag census (ui-rework ticket 10): every
// flat tag on held kind-1 posts with how many posts carry each, most
// used first — the data behind the feed's tag rail and the tag
// browser. Prefix optionally filters (the browser's search box);
// empty means all tags.
type TagCountsRequest struct {
	Prefix string `json:"prefix"`
}

// TagCountsResponse carries the census. A count is a count of held
// notes, never a moderation statement or a popularity ranking the
// backend enforces — the rail renders it as entry into the idea space
// (the map's own rule) and nothing more. Blocked marks each row the
// user's own tag-block verdict shadows (wayfinder ticket 03) — the
// census carries the flag so every consumer (rail, tag browser,
// search) can exclude or strike the row from one read; the verdict
// itself is post.blockTag's, stored and enforced at the ingest gate.
type TagCountsResponse struct {
	Tags []repository.TagCount `json:"tags"`
	// Blocked is every currently-blocked tag, most recently blocked
	// first — including tags with no held posts. A blocked tag's census
	// count is USUALLY zero (the gate refuses new blocked content), but
	// the own-content exception survives the purge, so the user's own
	// posts carrying the tag can still count. The browser needs the row
	// either way, to offer undo.
	Blocked []string `json:"blocked"`
}

// FeedResponse carries every post found for the requested tag, most
// recent first — with each post's engagement state (repost count, reposted-
// by-self, compass aggregates) already attached, so the frontend renders a
// card from this one response (ticket 18).
type FeedResponse struct {
	Posts []PostWithEngagement `json:"posts"`
	// ConsultedRelays lists the discovered relays ticket 20's routing
	// asked for this tag when local results were thin — the routing
	// decision made wire-observable. Empty when the feed answered from
	// local storage alone (which is the case for every feed until a
	// trusted kind:30002 signal adopts a relay for the tag).
	ConsultedRelays []string `json:"consultedRelays"`
	// Pending reports the bounded local content wait for a Shelf ask, not
	// peer receipt or remote exhaustion. QueryID is the discovery handle the
	// notification center observes. AskIssued distinguishes a new queue
	// acceptance from an immediate duplicate that reused an outstanding ask.
	Pending   bool   `json:"pending"`
	QueryID   string `json:"queryId,omitempty"`
	AskIssued bool   `json:"askIssued"`
	// Hidden accounts for this local read's standing mute and blocked-tag
	// exclusions. It never claims knowledge of unheld remote content.
	Hidden FeedHidden `json:"hidden"`
	// HasMore reports another held page in the current Shelf scope, not an
	// exhaustion claim about any peer or relay. NextCursor is its lower bound.
	HasMore    bool        `json:"hasMore"`
	NextCursor *FeedCursor `json:"nextCursor,omitempty"`
	// Ask is at most one currently-eligible typed request served early in
	// this composed page. NextCursor.Asks prevents re-serving it.
	Ask *repository.FeedAsk `json:"ask,omitempty"`
}

// TrendingTagsRequest scopes the trending read (feed tailoring): how
// far back the activity window reaches (hours; 0/negative = the 48h
// default) and how many rows to return at most (0/negative = 20).
type TrendingTagsRequest struct {
	WindowHours int `json:"windowHours"`
	Limit       int `json:"limit"`
}

// TrendingTagsResponse is the recency-windowed census: which tags the
// posts THIS NODE HOLDS carry inside the window, busiest first. Local
// truth by architecture — the node has no global view, and the window
// widens naturally as relay convergence and backfill ingest more — so
// consumers must scope their copy to the local view, never a global
// trending claim. Like the census, a count is entry into the idea
// space, never a moderation statement. Blocked tags are NOT shadowed
// here: the verdict already refuses new blocked content at the ingest
// gate, so a blocked row's count is the user's own surviving posts at
// most — the consumer filters rows it already knows are blocked.
type TrendingTagsResponse struct {
	Tags []repository.TagCount `json:"tags"`
}

// PostWithEngagement is one post plus everything the render needs to
// place it on a card: the note itself, the NIP-18 repost count and
// whether the caller already reposted it, and the compass aggregates out
// of rating (ticket 08) that stand in for the like-count semantic ticket
// 18 originally described (the app's compass-centric — there is no kind:7
// like signal anywhere in the v3 engine).
type PostWithEngagement struct {
	Note          network.Note   `json:"note"`
	CommunityTags []CommunityTag `json:"communityTags"`
	// RepostCount is the number of distinct reposters this node has seen
	// repost the post. A post nobody reposted is 0, not absent.
	RepostCount    int  `json:"repostCount"`
	RepostedBySelf bool `json:"repostedBySelf"`
	// CommentCount is how many comments this node has seen on the post
	// (ADR 0032): the discussion size a feed card surfaces next to the
	// compass. A post with no comments (or a store whose batched count
	// failed — a fail-open read) is 0.
	CommentCount int `json:"commentCount"`
	// Compass aggregates over every rating this node has actually seen for
	// the post. NumRaters == 0 means "no ratings yet" — with no
	// distinction between zero-raters and "raters exist but this node
	// hasn't fetched them yet" (both look identical until backfill runs).
	NumRaters    int     `json:"numRaters"`
	AvgQuality   float64 `json:"avgQuality"`
	AvgAgreement float64 `json:"avgAgreement"`
	// WeightedQuality / WeightedRaters are the viewer-specific
	// confidence-weighted projection (subjective-logic ticket 15):
	// what the feed's ORDER ranks on, alongside the crowd mean above —
	// two named answers, never silently interchanged. WeightedQuality
	// 0.5 with WeightedRaters 0 is the honest "no qualified evidence"
	// state (unknown raters are unqualified, not distrusted); nil
	// engine (no trust store) omits both and the crowd mean is the
	// whole answer, the pre-ticket behavior.
	WeightedQuality *float64 `json:"weightedQuality,omitempty"`
	WeightedRaters  *int     `json:"weightedRaters,omitempty"`
	// AuthorTrust is this node's materialised trust in the post's
	// author, per tag the post carries — the expertise read the tag
	// chips render next to each tag and the feed filter's trust axis
	// ranks on. A tag the viewer never rated the author under is
	// absent, never a lying zero. Nil only when no trust graph is
	// configured (the storeless test shape).
	AuthorTrust map[string]float64 `json:"authorTrust,omitempty"`
	// EditionRoot is the id of the group's oldest member when this post
	// belongs to a language-edition group (i18n ticket 04), empty when
	// it does not — the grouping key ticket 06's reducer needs on every
	// feed row without an editions op call per card. Computed by the
	// same connected-component walk the editions op answers with.
	EditionRoot string `json:"editionRoot,omitempty"`
	// Blurred is this viewer's moderation render flag (ADR 0030): an
	// applied-tier cw-* warning makes the card's content a tap-to-reveal
	// blur, the engine's per-viewer verdict replacing the frontend's
	// local value→effect guess where the two overlap. Hidden verdicts
	// never reach this list at all (the feed drops them before the
	// cap), so Blurred true means "visible to you, warned" — and a
	// false here is a real "no warning", not a shrug: an engine without
	// moderation leaves every card false.
	Blurred bool `json:"blurred"`
	// Read marks this card as one the viewer has already read (ADR
	// 0031) — it appears here only through the feed's fallback, when
	// the unread pool could not fill the requested page, so the UI can
	// render it as a seen post rather than new content. A false is a
	// real "unread", not a shrug: an engine whose feed ran with
	// IncludeRead stamps nothing. ADR 0032 adds one more way back in:
	// the resurfaced slot below.
	Read bool `json:"read"`
	// Resurfaced marks a read post that came back because its
	// discussion moved on (ADR 0032): comments newer than the viewer's
	// last attention crossed the resurfacing threshold. NewComments is
	// how many arrived. Read is true on the same card — it IS a
	// re-run, one with something new to show.
	Resurfaced  bool `json:"resurfaced"`
	NewComments int  `json:"newComments"`
	// AttachedCheck is the compact attached-check marker (ADR 0034):
	// the top attachment's article coordinates, this viewer's verdict
	// tier for it, and the article's latest known revision time — the
	// shape behind a card line like "atlas - revised 2h ago", so the
	// verdict reaches people who never open the post and the
	// composition engine gains a ranking signal. Nil when the post
	// carries no attachment. Tier is empty when no community tally is
	// available: attachment presence is a store fact, the verdict is
	// not, and the marker degrades rather than disappears.
	AttachedCheck *AttachedCheckSummary `json:"attachedCheck,omitempty"`
}

// CommunityTag is an applied e-targeted annotation:tag/<name> label. Tag is
// deliberately separate from Note.Tags (the author's claim); AddedBy names the
// strongest contributor for the provenance affordance.
type CommunityTag struct {
	Tag     string `json:"tag"`
	AddedBy string `json:"addedBy"`
}

// AttachedCheckSummary is one feed card's attached-check marker: the
// top check (highest viewer tally) among the post's attachments.
type AttachedCheckSummary struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	// Tier is one of "hidden", "plain", "prominent" — this viewer's
	// verdict (ADR 0034), empty when no tally was available.
	Tier string `json:"tier,omitempty"`
	// RevisedAt is the article's latest known revision time, unix
	// seconds; 0 when this node holds no revision of the article.
	RevisedAt int64 `json:"revisedAt,omitempty"`
}

// MarkReadRequest reports full-view impressions (ADR 0031): the ids of
// posts the client actually rendered for this user. Recording is
// idempotent — first impression wins — and the feed consults the
// result to drop already-read posts. Deliberately NOT a side effect of
// feed delivery: the FFI boot warm-up reads a feed no human ever saw,
// so "served" can never imply "read".
type MarkReadRequest struct {
	PostIDs []string `json:"postIds"`
}

// MarkReadResponse confirms how many of the reported ids were newly
// recorded. Zero on a full re-report: re-seeing what you already read
// is an idempotent no-op, not a second read.
type MarkReadResponse struct {
	Marked int `json:"marked"`
}

// GetRequest asks for one post by event id — the single-post read behind
// re-fetching a card's engagement state after the caller has rated or
// reposted it themselves, without paying for a full-feed reload.
type GetRequest struct {
	PostID string `json:"postId"`
}

// GetResponse is the same per-post engagement summary feed returns, for
// exactly one post.
type GetResponse struct {
	Post PostWithEngagement `json:"post"`
}

// AttachContextRequest names a wiki article as context on one of the
// caller's own posts (ticket 27): the article is identified by its ADR
// 0016 identity pair (AuthorPubkey, DTag), and RevisionID pins which
// revision the attacher is endorsing as context — a later revision of
// the article never silently changes what the post's context card
// shows. The op lives under post because it modifies a post, the
// ticket's own call; the wire request names no key (the engine signs
// as itself).
type AttachContextRequest struct {
	PostID       string `json:"postId"`
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	RevisionID   string `json:"revisionId"`
}

type AttachContextResponse struct {
	Attached bool `json:"attached"`
	// Published is false when the row was saved locally but the event
	// could not be published — the attachment exists here, and will
	// reach other nodes on a later publish, exactly the kind:1 create
	// shape.
	Published bool `json:"published"`
}

// DetachContextRequest removes this signer's context on a post. The
// address is derived from signer and post: the caller must not choose a
// community member whose attachment should disappear.
type DetachContextRequest struct {
	PostID string `json:"postId"`
}

type DetachContextResponse struct {
	Detached bool `json:"detached"`
	// Published reports whether the NIP-09 request was sent. The local
	// removal survives a failed send; other nodes may retain the row.
	Published bool `json:"published"`
}

// GetContextRequest asks for a post's attached wiki articles (ticket
// 27) — the cheap read behind post cards: one keyed list plus this
// node's overall WoT score for each attacher, so a reader can weight
// whose context recommendation they see. No tag walk, no DAG.
type GetContextRequest struct {
	PostID string `json:"postId"`
}

// ContextEntry is one attached article on a post: the reference itself
// plus this node's trust in the attacher (0 when unrated), and the
// joined revision when this node holds it (nil when it holds only the
// reference — backfill ordering).
type ContextEntry struct {
	Context repository.PostWikiContext `json:"context"`
	// WotScore is this node's overall (empty-tag) trust in the
	// attacher, 0 when the attacher is unrated.
	WotScore float64 `json:"wotScore"`
	// The viewer's check-vote verdict on this article (ADR 0034), the
	// facts of the row: Tally is 0 when nobody this viewer trusts voted
	// either way, Tier is omitted when unvoted, and MyVote is omitted
	// when the viewer never voted on this attachment — their latest
	// verdict otherwise (8823 is latest-per-voter).
	Tally  float64 `json:"tally"`
	Tier   string  `json:"tier,omitempty"`
	MyVote *bool   `json:"myVote,omitempty"`
	// AttachedByViewer remains true even when one-card-per-article
	// collapsing chooses another attendee as the visible recommender.
	// Unlike AttacherPubkey, it authorizes the viewer's own removal UI.
	AttachedByViewer bool `json:"attachedByViewer"`
}

type GetContextResponse struct {
	Contexts []ContextEntry `json:"contexts"`
}

// RepostRequest asks to repost a post — NIP-18 kind:6, idempotent per
// (post, self) pair: reposting a post you already reposted is a no-op
// that still returns the previously-created state, never a second row
// in the count.
type RepostRequest struct {
	PostID string `json:"postId"`
}

// RepostResponse echoes the persisted repost row.
type RepostResponse struct {
	Repost repository.Repost `json:"repost"`
	// Published is false when the repost was saved locally but the
	// network send failed — the repost already exists and already counts
	// locally, with an explicit signal of whether it actually reached the
	// network. Unlike CreateResponse.Published's note, the failed kind:6's
	// signed bytes are NOT retained anywhere servable: the reposts table
	// keeps only the event's id, so this node cannot re-serve an
	// unpublished repost to a backfilling peer the way RawEvents lets it
	// re-serve an unpublished post.
	Published bool `json:"published"`
}

func (p *Post) Operations() []module.Operation {
	return []module.Operation{
		module.Op("create", p.handleCreate),
		module.Op("feed", p.handleFeed),
		module.Op("markRead", p.handleMarkRead),
		module.Op("discoveryFeed", p.handleDiscoveryFeed),
		module.Op("tagCounts", p.handleTagCounts),
		module.Op("tagNewest", p.handleTagNewest),
		module.Op("trendingTags", p.handleTrendingTags),
		module.Op("trendingObjects", p.handleTrendingObjects),
		module.Op("blockObject", p.handleBlockObject),
		module.Op("unblockObject", p.handleUnblockObject),
		module.Op("blockedObjects", p.handleBlockedObjects),
		module.Op("blockTag", p.handleBlockTag),
		module.Op("unblockTag", p.handleUnblockTag),
		// The ticket-03 verdict set: the author block, the tag mute,
		// and the per-author tag cross of both tiers — the block/mute
		// sheet's store side.
		module.Op("blockAuthor", p.handleBlockAuthor),
		module.Op("unblockAuthor", p.handleUnblockAuthor),
		module.Op("blockedAuthors", p.handleBlockedAuthors),
		module.Op("blockedAuthorVerdicts", p.handleBlockedAuthorVerdicts),
		module.Op("muteTag", p.handleMuteTag),
		module.Op("unmuteTag", p.handleUnmuteTag),
		module.Op("mutedTags", p.handleMutedTags),
		module.Op("blockTagFrom", p.handleBlockTagFrom),
		module.Op("unblockTagFrom", p.handleUnblockTagFrom),
		module.Op("muteTagFrom", p.handleMuteTagFrom),
		module.Op("unmuteTagFrom", p.handleUnmuteTagFrom),
		module.Op("authorTagVerdicts", p.handleAuthorTagVerdicts),
		module.Op("fetchById", p.handleFetchById),
		module.Op("tombstone", p.handleTombstone),
		module.Op("get", p.handleGet),
		module.Op("repost", p.handleRepost),
		module.Op("boosts", p.handleBoosts),
		module.Op("attachContext", p.handleAttachContext),
		module.Op("detachContext", p.handleDetachContext),
		module.Op("getContext", p.handleGetContext),
		module.Op("shelf", p.handleShelf),
		module.Op("related", p.handleRelated),
		module.Op("mentions", p.handleMentions),
		module.Op("editions", p.handleEditions),
		module.Op("delete", p.handleDelete),
		module.Op("suggestTags", p.handleSuggestTags),
		// The pinned-notes ops (pins-and-saves ticket 01): saves,
		// evidence pins, and the deletion-ask flow the pin protection
		// feeds.
		module.Op("pinNote", p.handlePin),
		module.Op("unpinNote", p.handleUnpin),
		module.Op("savedList", p.handleSavedList),
		module.Op("pinState", p.handlePinState),
		module.Op("personContent", p.handlePersonContent),
		module.Op("pinDeletionAsks", p.handleDeletionAsks),
		module.Op("answerDeletionAsk", p.handleAnswerDeletionAsk),
	}
}

// handleCreate signs and publishes a plain (unencrypted) kind:1 event
// carrying req.Tags as ordinary "t" tags, then persists it locally under
// the same normalized tags a feed query matches against. Persisted before
// publish: our own record of
// what we posted must be authoritative regardless of whether the network
// send that follows succeeds.
//
// A Save failure is a genuine create failure and is returned as an error.
// A Publish failure after Save has already succeeded is not: the post
// already exists locally and already surfaces in List/feed regardless, so
// treating it as a failed create would tell the caller nothing was
// created when something was — the response reports it as an
// unpublished, not uncreated, post instead.
// A mention is resolved against local storage before anything is signed:
// the reference is only meaningful when this node actually holds the
// mentioned post (its author becomes a "p" tag for inbox routing, and the
// edge feeds the backlinks panel), so mentioning an unknown post is a
// request error rather than an event no reader can follow back.
func (p *Post) handleCreate(ctx context.Context, req CreateRequest) (CreateResponse, error) {
	tags := normalizeTags(req.Tags)
	// Every post must carry at least one tag (ADR 0029). Tags are what
	// the tag feed, the moderation tallies and community tagging hang
	// off; an untagged post is invisible to all of them while still
	// consuming the follow feed's slots — the free-riding shape the
	// trust system exists to make visible. Checked after normalization,
	// because tags that normalize away were never tags.
	if len(tags) == 0 {
		return CreateResponse{}, fmt.Errorf("post: at least one tag is required")
	}

	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      Kind,
		Content:   req.Content,
		CreatedAt: nostr.Now(),
	}
	for _, tag := range tags {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	// Link objects (the objects feature, .scratch/objects/spec.md):
	// absolute http(s) URLs extracted from the body at compose time,
	// light-normalized, stamped as r tags — the census and object feed
	// slices count and filter exactly like t tags, so the extraction
	// must happen here, at the only moment the author's own words and
	// the object index can be stamped together. Media attachments'
	// hashes are already objects via imeta; nothing extra runs for them.
	for _, link := range network.ExtractURLs(req.Content) {
		evt.Tags = append(evt.Tags, nostr.Tag{"r", link})
	}
	for _, m := range req.Media {
		evt.Tags = append(evt.Tags, network.MediaToImetaTag(m))
	}
	// The declared language rides the same wire: NIP-32 labels, single-
	// letter l because NIP-01 relay-indexes single-letter tags (so
	// {"#l": ["cs"]} works on an unmodified relay). NormalizeLang
	// rejects junk as the empty string, so the pair is emitted only
	// for a real declaration — LangTagsFor returns nil otherwise.
	if lang := network.NormalizeLang(req.Lang); lang != "" {
		evt.Tags = append(evt.Tags, network.LangTagsFor(lang)...)
	}

	mentioned, hasMention, err := p.resolveMention(ctx, req.MentionsPostID)
	if err != nil {
		return CreateResponse{}, err
	}
	if hasMention {
		evt.Tags = append(evt.Tags,
			nostr.Tag{"e", mentioned.ID, "mention"},
			nostr.Tag{"p", mentioned.Author.Node.Pubkey},
		)
	}

	// The edition link (i18n ticket 04): the e tag with marker i18n,
	// the one thing in this design that is ours. Same existence rule
	// as the mention — the reference is only meaningful when this
	// node holds the target — but deliberately no "p" tag and no
	// self-mention check: an edition of your own post is the normal
	// case (the author translating their own words), and the original's
	// author must NOT be inbox-notified (that would make every
	// translation a phantom notification).
	translated, hasEdition, err := p.resolveEdition(ctx, req.TranslateOf)
	if err != nil {
		return CreateResponse{}, err
	}
	if hasEdition {
		evt.Tags = append(evt.Tags, nostr.Tag{"e", translated.ID, "", "i18n"})
	}

	// Quote references must point to a held post: otherwise this would
	// publish an edge the writer's own feed cannot render. The target is
	// an ordinary post rather than a root/parent reply, and no comment
	// rows or thread notifications participate.
	if req.QuoteID != "" {
		original, err := p.notes.Get(ctx, req.QuoteID)
		if err != nil {
			return CreateResponse{}, fmt.Errorf("post: look up quoted post %q: %w", req.QuoteID, err)
		}
		if original.Kind != Kind {
			return CreateResponse{}, fmt.Errorf("post: quoted event %q is not a post", req.QuoteID)
		}
		evt.Tags = append(evt.Tags, nostr.Tag{"q", original.ID})
	}

	evt.Tags, err = network.AppendPersonMentionTags(evt.Tags, req.MentionPubkeys)
	if err != nil {
		return CreateResponse{}, fmt.Errorf("post: person mentions: %w", err)
	}
	if err := p.identity.Sign(&evt); err != nil {
		return CreateResponse{}, fmt.Errorf("post: sign: %w", err)
	}

	note := noteFromEvent(evt)
	if err := p.notes.Save(ctx, note); err != nil {
		return CreateResponse{}, fmt.Errorf("post: save: %w", err)
	}
	// The own-write presentation push (the staleness report): self's
	// own create reaches the running app as a live-only notification,
	// the follow module's follows.changed pattern — the frontend
	// bridge invalidates the author-feed families so the own profile's
	// Posts tab shows the just-published post immediately, without
	// waiting for a tag-slice pass to surface it. Live-only by shape:
	// you authored it, it is not news. A publish failure is not a
	// create failure — the post stands.
	if p.notify != nil {
		if err := p.notify.Notify(ctx, module.Notification{
			Type: "post.created",
			For:  p.self,
			Payload: struct {
				PostID string `json:"postId"`
			}{PostID: note.ID},
		}); err != nil && p.log != nil {
			p.log.Error("post: notify own create", "err", err)
		}
	}
	// Tag-suggestion ticket 01: embed the new note into the KNN
	// corpus on create. Best-effort by design — the post stands on
	// its own, and a failed embed only means this one note never
	// votes in a suggestion (the on-demand path or a re-create
	// backfills it; SaveEmbedding upserts).
	p.embedNoteLive(ctx, note)
	// A p-tag is a direct person mention (NIP-01): notify each named
	// reader the same way a shelf-mention does, without a repeated row
	// for self or duplicate p tags (AppendPersonMentionTags dedupes).
	// A shelf-mention already carries its target's p tag and its own
	// post.mentioned row, so this pass must not double-notify it.
	if !hasMention {
		for _, mentionedPubkey := range note.Mentions {
			if mentionedPubkey == p.self || p.notify == nil {
				continue
			}
			if err := p.notify.Notify(ctx, module.Notification{
				Type: "post.personMentioned",
				For:  mentionedPubkey,
				Payload: struct {
					PostID  string `json:"postId"`
					By      string `json:"by"`
					Excerpt string `json:"excerpt"`
				}{PostID: note.ID, By: p.self, Excerpt: excerptOf(note.Content)},
			}); err != nil {
				if p.log != nil {
					p.log.Error("post: notify person mention", "err", err)
				}
			}
		}
	}
	if hasMention {
		// Persist the mention edge before anything else consumes the post,
		// then notify the mentioned author locally. A notification failure
		// is not a create failure: the post and its edge already stand,
		// exactly the create path's rule about ordered writes.
		if err := p.notes.SaveMention(ctx, note.ID, mentioned.ID); err != nil {
			return CreateResponse{}, fmt.Errorf("post: save mention edge: %w", err)
		}
		if p.notify != nil {
			if err := p.notify.Notify(ctx, module.Notification{
				Type: "post.mentioned",
				For:  mentioned.Author.Node.Pubkey,
				Payload: struct {
					PostID   string `json:"postId"`
					By       string `json:"by"`
					Excerpt  string `json:"excerpt"`
					OnPostID string `json:"onPostId"`
				}{PostID: note.ID, By: p.self, Excerpt: excerptOf(note.Content), OnPostID: mentioned.ID},
			}); err != nil {
				// A notification failure is not a create failure (see
				// above): the post and its mention edge already stand.
				// Logged, not silently dropped, so a persisted-notifier
				// failure doesn't vanish without a trace.
				if p.log != nil {
					p.log.Error("post: notify mention", "err", err)
				}
			}
		}
	}
	if hasEdition {
		// The edition edge persists like the mention edge, but no
		// notification fires: the group read is pull-based, and
		// translating someone is not an event their inbox cares about.
		if err := p.notes.SaveEdition(ctx, note.ID, translated.ID); err != nil {
			return CreateResponse{}, fmt.Errorf("post: save edition edge: %w", err)
		}
	}
	if err := p.publish.Publish(ctx, evt); err != nil {
		return CreateResponse{Note: note, Published: false}, nil
	}
	return CreateResponse{Note: note, Published: true}, nil
}

// resolveMention loads the post a create-req mentions, if any. Returns
// hasMention=false for an empty request field; an error names why the
// mention cannot stand (unknown post, or a self-mention).
func (p *Post) resolveMention(ctx context.Context, mentionsPostID string) (network.Note, bool, error) {
	if mentionsPostID == "" {
		return network.Note{}, false, nil
	}
	mentioned, err := p.notes.Get(ctx, mentionsPostID)
	if err != nil {
		return network.Note{}, false, fmt.Errorf("post: look up mentioned post %q: %w", mentionsPostID, err)
	}
	if mentioned.Author.Node.Pubkey == p.self {
		return network.Note{}, false, fmt.Errorf("post: cannot mention your own post %q", mentionsPostID)
	}
	return mentioned, true, nil
}

// resolveEdition loads the post a create-req translates, if any. Same
// existence rule as resolveMention — an edge pointing at bytes this
// node has never seen is an edge no reader can follow — minus the
// self-check, because translating your own post is the normal case,
// and anyone may translate anyone (the group is a component, not a
// tree the author owns).
func (p *Post) resolveEdition(ctx context.Context, translateOf string) (network.Note, bool, error) {
	if translateOf == "" {
		return network.Note{}, false, nil
	}
	original, err := p.notes.Get(ctx, translateOf)
	if err != nil {
		return network.Note{}, false, fmt.Errorf("post: look up translated post %q: %w", translateOf, err)
	}
	return original, true, nil
}

// excerptOf truncates a post's content to the first 140 characters (the
// notification's preview, mirroring rating history's excerpt rule).
func excerptOf(content string) string {
	runes := []rune(content)
	if len(runes) <= 140 {
		return content
	}
	return string(runes[:140])
}

// handleGet returns one post with its engagement state — the single-fetch
// entry point for refreshing a card after the caller has reposted, rated,
// or dispute-resolved against it, without paying for a full feed reload.
func (p *Post) handleGet(ctx context.Context, req GetRequest) (GetResponse, error) {
	note, err := p.notes.Get(ctx, req.PostID)
	if err != nil {
		return GetResponse{}, fmt.Errorf("post: look up post %q: %w", req.PostID, err)
	}
	engaged, err := p.attachEngagement(ctx, []network.Note{note})
	if err != nil {
		return GetResponse{}, err
	}
	return GetResponse{Post: engaged[0]}, nil
}

// handleRepost publishes a NIP-18 kind:6 wrapper carrying the target
// post's original Raw bytes as its content — the repost is self-contained
// on the wire, anyone receiving it can render the reposted note without
// re-fetching. NIP-18 restricts the wrapper to kind:1 targets; anything
// else (e.g. trying to repost a comment) is a request error, not a
// silently-misfiled event.
//
// Idempotent per (post, self): a second repost by the same self upserts
// to the same repository row and returns it without publishing again, so
// double-tapping repost can never double-count.
func (p *Post) handleRepost(ctx context.Context, req RepostRequest) (RepostResponse, error) {
	target, err := p.notes.Get(ctx, req.PostID)
	if err != nil {
		return RepostResponse{}, fmt.Errorf("post: look up repost target %q: %w", req.PostID, err)
	}
	if target.Kind != Kind {
		return RepostResponse{}, fmt.Errorf("post: can only repost a kind:%d note, got kind %d", Kind, target.Kind)
	}

	existing, err := p.reposts.RepostedBy(ctx, []string{target.ID}, p.self)
	if err != nil {
		return RepostResponse{}, fmt.Errorf("post: check existing repost: %w", err)
	}
	if existing[target.ID] {
		// Already reposted by self — return the existing row without
		// re-publishing. This is the "reposting twice doesn't double-count"
		// half of ticket 18's idempotence criterion; nothing (including the
		// previously-published repost event) changes on the wire.
		row, err := p.reposts.Get(ctx, target.ID, p.self)
		if err != nil {
			return RepostResponse{}, fmt.Errorf("post: load repost row: %w", err)
		}
		return RepostResponse{Repost: row, Published: true}, nil
	}

	// The reposted event's Raw is what a NIP-18 repost embeds in its own
	// Content. A repost target that predates RawEvents landing here (or
	// was seeded into the store some other way) can never be republished
	// verifiably — refuse rather than emit an unsigned, unverifiable
	// shell.
	if len(target.Raw) == 0 {
		return RepostResponse{}, fmt.Errorf("post: cannot repost %q — its signed wire form was never persisted (predates RawEvents or seeded directly)", req.PostID)
	}

	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      KindRepost,
		Content:   string(target.Raw),
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", target.ID},
			{"p", target.Author.Node.Pubkey},
		},
	}
	if err := p.identity.Sign(&evt); err != nil {
		return RepostResponse{}, fmt.Errorf("post: sign repost: %w", err)
	}

	row := repository.Repost{
		PostID:         target.ID,
		ReposterPubkey: p.self,
		RepostEventID:  evt.ID,
		CreatedAt:      int64(evt.CreatedAt),
	}
	if err := p.reposts.Save(ctx, row); err != nil {
		return RepostResponse{}, fmt.Errorf("post: save repost: %w", err)
	}
	if err := p.publish.Publish(ctx, evt); err != nil {
		return RepostResponse{Repost: row, Published: false}, nil
	}
	return RepostResponse{Repost: row, Published: true}, nil
}

// DeleteRequest is the author-initiated withdrawal (post-lifecycle
// ticket 02): sign and publish a NIP-09 kind:5 deletion request naming
// one of this node's own posts, then apply it locally. The id must
// name a held note authored by this device's identity — deleting
// someone else's post is not this op's to do (the ingest path applies
// the same author-match rule to kind:5 events from the network).
type DeleteRequest struct {
	ID string `json:"id"`
}

// DeleteResponse reports the local outcome. Published false means the
// kind:5 went out but no relay accepted it (or there is no publisher
// wired) — the local deletion stands either way, the same
// successful-but-unpublished contract create and repost carry: what
// this node holds is authoritative regardless of the wire's answer.
type DeleteResponse struct {
	Deleted   bool `json:"deleted"`
	NotesGone int  `json:"notesGone"`
	Published bool `json:"published"`
}

func (p *Post) handleDelete(ctx context.Context, req DeleteRequest) (DeleteResponse, error) {
	if strings.TrimSpace(req.ID) == "" {
		return DeleteResponse{}, fmt.Errorf("post: delete: id is required")
	}
	target, err := p.notes.Get(ctx, req.ID)
	if err != nil {
		return DeleteResponse{}, fmt.Errorf("post: look up delete target %q: %w", req.ID, err)
	}
	if target.Author.Node.Pubkey != p.self {
		return DeleteResponse{}, fmt.Errorf("post: cannot delete %q — authored by %s, not this identity", req.ID, target.Author.Node.Pubkey)
	}

	// The NIP-09 request: kind:5, one e-tag naming the target. Relays
	// and peers are ASKED to forget; nothing here can make them.
	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", target.ID}},
	}
	if err := p.identity.Sign(&evt); err != nil {
		return DeleteResponse{}, fmt.Errorf("post: sign deletion: %w", err)
	}

	// Local first, publish second — the create/repost lesson: our own
	// record of what we withdrew must be authoritative regardless of
	// whether the network send succeeds.
	gone, err := p.notes.DeleteForAuthor(ctx, target.ID, p.self)
	if err != nil {
		return DeleteResponse{}, fmt.Errorf("post: delete note: %w", err)
	}
	// The local-loss recovery seam (noteForgetHost): the row is gone,
	// so the delivery-side dedup entries must forget the event too —
	// without this, a replay of the deleted note is skipped forever
	// and re-fetching it after a local loss is impossible by
	// construction (the relay-amnesia scenario's sim proof). A no-op
	// absent the seam (the pre-seam behavior).
	if p.forget != nil {
		p.forget(target.ID)
	}

	published := false
	if p.publish != nil {
		if err := p.publish.Publish(ctx, evt); err == nil {
			published = true
		}
	}
	return DeleteResponse{Deleted: true, NotesGone: gone, Published: published}, nil
}

// handleFeed is the tag feed: a real, indexed storage query
// (repository.NoteRepository.ListByTag) enriched per-post with its
// engagement state (ticket 18), not a filter over an already-loaded
// general timeline.
//
// Scoped to Kind (posts only) at the repository layer: a comment (ticket
// 11) inherits its root's tags too, purely so the existing rating
// mechanism can credit it exactly like a post (ADR 0008 — "a comment is
// now a first-class tag-credit target"), which would otherwise also
// surface every comment on every tagged post here alongside the posts
// themselves.
// handleAttachContext signs and publishes a kind:30007 attachment of a
// wiki article to a post (ADR 0035), then persists the
// latest-per-(post, attacher) row — the wire event and the local row
// carry the same created_at, so the attacher's own echo meets the
// upsert's attached_at guard and changes nothing.
//
// The v2 op's reasoning survives federation intact: a context card is
// the attacher's own view of what supports the post, weightable by each
// reader's WoT, not a broadcast claim — anyone may attach context to
// anyone's post, which is exactly what makes weighting necessary. What
// the local-only era quietly broke is the "each reader" half: a row
// that never left the attacher's node renders for no one else, so the
// annotation now rides the wire like every other claim the protocol
// makes about a post.
//
// Both endpoints of the reference must exist locally: the post (a note
// this node holds) and the article's revision, so a bogus revision id
// can't mint an orphan reference from local input — orphans on other
// nodes only ever come from backfill ordering, never from a fresh attach.
func (p *Post) handleAttachContext(ctx context.Context, req AttachContextRequest) (AttachContextResponse, error) {
	if req.PostID == "" || req.AuthorPubkey == "" || req.DTag == "" || req.RevisionID == "" {
		return AttachContextResponse{}, fmt.Errorf("post: postId, authorPubkey, dTag, and revisionId are all required")
	}
	if _, err := p.notes.Get(ctx, req.PostID); err != nil {
		return AttachContextResponse{}, fmt.Errorf("post: look up post %q: %w", req.PostID, err)
	}
	if p.wiki != nil {
		rev, err := p.wiki.GetRevision(ctx, req.RevisionID)
		if err != nil {
			return AttachContextResponse{}, fmt.Errorf("post: look up revision %q: %w", req.RevisionID, err)
		}
		// The referenced revision must actually belong to the named
		// article — otherwise the (author, dTag) shown next to a card
		// could name an article the pinned revision has nothing to do
		// with.
		if rev.AuthorPubkey != req.AuthorPubkey || rev.DTag != req.DTag {
			return AttachContextResponse{}, fmt.Errorf("post: revision %q belongs to (%s, %s), not the named article (%s, %s)",
				req.RevisionID, rev.AuthorPubkey, rev.DTag, req.AuthorPubkey, req.DTag)
		}
	}
	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      KindContextAttach,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			// The NIP-33 address: d = post id, so one attachment per
			// person per post is the wire's own semantics — the store's
			// PK, put on the wire.
			{"d", req.PostID},
			{"e", req.PostID},
			// The pinned article reference as one triple: revision id,
			// article author, d-tag. Revision id alone would be the
			// NIP-10 shape, but the card renders the (author, dTag)
			// identity even on a node that does not (yet) hold the
			// revision, and the check-vote tier addresses the article
			// by that pair — so the pair rides the wire, not just the
			// local row.
			{"context", req.RevisionID, req.AuthorPubkey, req.DTag},
			{"p", req.AuthorPubkey},
		},
	}
	if err := p.identity.Sign(&evt); err != nil {
		return AttachContextResponse{}, fmt.Errorf("post: sign: %w", err)
	}
	if err := p.notes.SavePostContext(ctx, repository.PostWikiContext{
		PostID:         req.PostID,
		AttacherPubkey: p.self,
		AuthorPubkey:   req.AuthorPubkey,
		DTag:           req.DTag,
		RevisionID:     req.RevisionID,
		AttachedAt:     int64(evt.CreatedAt),
	}); err != nil {
		return AttachContextResponse{}, fmt.Errorf("post: save context: %w", err)
	}
	if err := p.publish.Publish(ctx, evt); err != nil {
		return AttachContextResponse{Attached: true, Published: false}, nil
	}
	return AttachContextResponse{Attached: true, Published: true}, nil
}

// handleDetachContext removes this signer's attachment using its NIP-33
// address. No event id needs to survive in SQL: NIP-09 supports deleting
// a parameterized-replaceable event by its a address. Only the a and k
// tags belong in this request: an e tag for the post would mean deleting
// the post itself too, for a signer who authored both.
func (p *Post) handleDetachContext(ctx context.Context, req DetachContextRequest) (DetachContextResponse, error) {
	if req.PostID == "" {
		return DetachContextResponse{}, fmt.Errorf("post: postId is required")
	}
	contexts, err := p.notes.ListPostContext(ctx, req.PostID)
	if err != nil {
		return DetachContextResponse{}, fmt.Errorf("post: list context: %w", err)
	}
	held := false
	for _, c := range contexts {
		if c.AttacherPubkey == p.self && p.self != "" {
			held = true
			break
		}
	}
	if !held {
		return DetachContextResponse{}, fmt.Errorf("post: no attachment by this signer on %q", req.PostID)
	}
	evt := nostr.Event{
		PubKey:    p.self,
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"a", contextAttachmentAddress(p.self, req.PostID)},
			{"k", strconv.Itoa(KindContextAttach)},
		},
	}
	if err := p.identity.Sign(&evt); err != nil {
		return DetachContextResponse{}, fmt.Errorf("post: sign: %w", err)
	}
	detached, err := p.notes.DeletePostContext(ctx, req.PostID, p.self, int64(evt.CreatedAt))
	if err != nil {
		return DetachContextResponse{}, fmt.Errorf("post: delete context: %w", err)
	}
	if err := p.publish.Publish(ctx, evt); err != nil {
		return DetachContextResponse{Detached: detached, Published: false}, nil
	}
	return DetachContextResponse{Detached: detached, Published: true}, nil
}

func contextAttachmentAddress(attacherPubkey, postID string) string {
	return fmt.Sprintf("%d:%s:%s", KindContextAttach, attacherPubkey, postID)
}

// contextDeletionTarget accepts only kind:30007 NIP-33 addresses. The
// caller still checks the signed author against the addressed attacher;
// parsing alone never authorizes somebody to remove another person's row.
func contextDeletionTarget(address string) (postID, attacherPubkey string, ok bool) {
	parts := strings.Split(address, ":")
	if len(parts) != 3 || parts[0] != strconv.Itoa(KindContextAttach) || parts[1] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[2], parts[1], true
}

// attachContextFromEvent is the one place a kind:30007 event becomes a
// PostWikiContext row — the attacher is the event's author by
// construction, so a stored attachment can never claim to be someone
// else's recommendation. ok is false on a malformed event (missing
// address or article triple), which both the subscription and any
// future reader treat as "nothing to record".
func attachContextFromEvent(evt nostr.Event) (repository.PostWikiContext, bool) {
	c := repository.PostWikiContext{
		AttacherPubkey: evt.PubKey,
		AttachedAt:     int64(evt.CreatedAt),
	}
	for _, tag := range evt.Tags {
		switch {
		case len(tag) == 2 && tag[0] == "d":
			c.PostID = tag[1]
		case len(tag) >= 4 && tag[0] == "context":
			c.RevisionID, c.AuthorPubkey, c.DTag = tag[1], tag[2], tag[3]
		}
	}
	return c, c.PostID != "" && c.RevisionID != "" && c.AuthorPubkey != "" && c.DTag != ""
}

// handleGetContext is the cheap read behind post cards: the post's
// attached articles plus this node's overall trust in each attacher.
// wot.Rehydrate per call is the topic module's cold-path shape — a
// bounded read buying live trust without invalidation state.
func (p *Post) handleGetContext(ctx context.Context, req GetContextRequest) (GetContextResponse, error) {
	if req.PostID == "" {
		return GetContextResponse{}, fmt.Errorf("post: postId is required")
	}
	contexts, err := p.notes.ListPostContext(ctx, req.PostID)
	if err != nil {
		return GetContextResponse{}, err
	}

	// The hide-attachments half of the article mute (ADR 0034): drop
	// the muted teasers BEFORE any ordering or trust work runs — the
	// WotScore rescale below then sees only the surviving set, exactly
	// as it did pre-mute. Fail-open on a store error (the isMuted
	// precedent): a read must not break over a preference table.
	if p.wiki != nil && len(contexts) > 0 {
		hidden, err := p.wiki.ListHiddenAttachmentMutes(ctx)
		if err == nil && len(hidden) > 0 {
			hide := make(map[repository.ArticleRef]struct{}, len(hidden))
			for _, m := range hidden {
				hide[repository.ArticleRef{AuthorPubkey: m.AuthorPubkey, DTag: m.DTag}] = struct{}{}
			}
			kept := contexts[:0]
			for _, c := range contexts {
				if _, muted := hide[repository.ArticleRef{AuthorPubkey: c.AuthorPubkey, DTag: c.DTag}]; !muted {
					kept = append(kept, c)
				}
			}
			contexts = kept
		}
	}

	// The check-vote half (ADR 0034): this viewer's verdict on each
	// attached-article check. Hidden-tier attachments drop (FOR THIS
	// VIEWER — the vote is never a global judgment), and the survivors
	// order by the viewer's tally, most supported first; equal tallies
	// keep the store's order. The maps outlive the filter: the entries
	// below carry each surviving row's verdict state (post-improve-flow
	// ticket 02). Fail-open on a seam error (the isMuted precedent): a
	// read must not break over the verdict table.
	var tallies map[repository.ArticleRef]float64
	var tiers map[repository.ArticleRef]string
	var selfVotes map[repository.ArticleRef]bool
	if p.checks != nil && len(contexts) > 0 {
		tallies, tiers, _ = p.checks.AttachmentVerdicts(ctx, req.PostID)
		if len(tallies) > 0 {
			kept := make([]repository.PostWikiContext, 0, len(contexts))
			for _, c := range contexts {
				if tiers[repository.ArticleRef{AuthorPubkey: c.AuthorPubkey, DTag: c.DTag}] != "hidden" {
					kept = append(kept, c)
				}
			}
			sort.SliceStable(kept, func(i, j int) bool {
				return tallies[repository.ArticleRef{AuthorPubkey: kept[i].AuthorPubkey, DTag: kept[i].DTag}] >
					tallies[repository.ArticleRef{AuthorPubkey: kept[j].AuthorPubkey, DTag: kept[j].DTag}]
			})
			contexts = kept
		} else {
			tallies, tiers = nil, nil
		}
		selfVotes, _ = p.checks.AttachmentSelfVotes(ctx, req.PostID)
	}

	var engine *wot.WoTEngine
	if p.wotStore != nil {
		engine = p.sharedWot(ctx)
	}
	attacherScores := map[string]float64{}
	out := make([]ContextEntry, 0, len(contexts))
	for _, c := range contexts {
		score, seen := attacherScores[c.AttacherPubkey]
		if !seen && engine != nil {
			score, _ = engine.GetScore("", c.AttacherPubkey)
		}
		attacherScores[c.AttacherPubkey] = score
		ref := repository.ArticleRef{AuthorPubkey: c.AuthorPubkey, DTag: c.DTag}
		entry := ContextEntry{
			Context: c, WotScore: score, Tally: tallies[ref], Tier: tiers[ref],
			AttachedByViewer: p.self != "" && c.AttacherPubkey == p.self,
		}
		// The verdict is per-article; the attacher is provenance only,
		// so the dedupe below picks freely among the row's copies.
		if agree, voted := selfVotes[ref]; voted {
			entry.MyVote = &agree
		}
		out = append(out, entry)
	}

	// One card per article (ADR 0035): federation means several people
	// can attach the same article to the same post, and the viewer
	// meets it once — recommended by whichever attacher they trust
	// most, kept at that article's position in the tally-ordered page.
	// The per-attacher rows all survive in the store; what collapses is
	// the rendering, because the same teaser three times reads as a
	// bug, not as three endorsements.
	best := make(map[repository.ArticleRef]int, len(out))
	for i, e := range out {
		ref := repository.ArticleRef{AuthorPubkey: e.Context.AuthorPubkey, DTag: e.Context.DTag}
		j, seen := best[ref]
		if !seen || e.WotScore > out[j].WotScore {
			best[ref] = i
		}
	}
	// Resolve the representative first; overwriting the earlier winner's
	// flag in the selection loop would lose ownership precisely when a
	// lower-trusted own attachment precedes the more-trusted one. Aggregate
	// the independent ownership fact only after all candidates are known.
	for _, e := range out {
		if !e.AttachedByViewer {
			continue
		}
		ref := repository.ArticleRef{AuthorPubkey: e.Context.AuthorPubkey, DTag: e.Context.DTag}
		out[best[ref]].AttachedByViewer = true
	}
	if len(best) < len(out) {
		kept := make([]ContextEntry, 0, len(best))
		for i, e := range out {
			if best[repository.ArticleRef{AuthorPubkey: e.Context.AuthorPubkey, DTag: e.Context.DTag}] == i {
				kept = append(kept, e)
			}
		}
		out = kept
	}
	return GetContextResponse{Contexts: out}, nil
}

// handleTagCounts is the tag census (ui-rework ticket 10): one indexed
// GROUP BY over the note_tags junction, kind-scoped to posts for the
// same reason handleFeed is (comments carry their root's tags for
// rating credit and would otherwise inflate every count a discussion
// touches).
func (p *Post) handleTagCounts(ctx context.Context, req TagCountsRequest) (TagCountsResponse, error) {
	tags, err := p.notes.CountPostsPerTag(ctx, Kind, strings.TrimSpace(req.Prefix))
	if err != nil {
		return TagCountsResponse{}, fmt.Errorf("post: tag census: %w", err)
	}
	// The label-applied half (feature-gap ticket 04): an applied tag
	// acts as any other tag, so its census row counts the held posts
	// its labels put there — merged into the matching row (the tag or
	// any alias member) or appended when no literal row exists. All
	// standing labels count here; the trust-weighted read owns what
	// renders inside the tag's feed.
	if p.annotationTags != nil {
		labeled, err := p.notes.CountAnnotationTagPosts(ctx)
		if err != nil {
			return TagCountsResponse{}, fmt.Errorf("post: tag census: annotation counts: %w", err)
		}
		for _, lc := range labeled {
			if needle := strings.ToLower(strings.TrimSpace(req.Prefix)); needle != "" && !strings.Contains(strings.ToLower(lc.Tag), needle) {
				continue
			}
			merged := false
			for i := range tags {
				if tags[i].Tag == lc.Tag {
					tags[i].Count += lc.Count
					merged = true
					break
				}
				mergedMember := false
				for _, member := range tags[i].Members {
					if member == lc.Tag {
						tags[i].Count += lc.Count
						mergedMember = true
						break
					}
				}
				if mergedMember {
					merged = true
					break
				}
			}
			if !merged {
				tags = append(tags, repository.TagCount{Tag: lc.Tag, Count: lc.Count})
			}
		}
	}
	tags, err = p.mergeAcceptedTagCounts(ctx, tags)
	if err != nil {
		return TagCountsResponse{}, fmt.Errorf("post: accepted tag groups: %w", err)
	}
	blocked, err := p.notes.ListBlockedTags(ctx)
	if err != nil {
		return TagCountsResponse{}, fmt.Errorf("post: tag census: read blocked tags: %w", err)
	}
	// A blocked tag is shadowed on the census row (the frontend
	// strikes the row); it stays listed even with a zero count so the
	// browser can offer undo. The map's size is the blocked list's.
	blockedSet := make(map[string]struct{}, len(blocked))
	for _, t := range blocked {
		blockedSet[t] = struct{}{}
	}
	for i := range tags {
		if _, ok := blockedSet[tags[i].Tag]; ok {
			tags[i].Blocked = true
		}
		for _, member := range tags[i].Members {
			if _, ok := blockedSet[member]; ok {
				tags[i].Blocked = true
			}
		}
	}
	return TagCountsResponse{Tags: tags, Blocked: blocked}, nil
}

// defaultTrendingWindow is the trending read's activity window: 48
// hours — long enough that a quiet tag's afternoon still counts, short
// enough that "what is being talked about now" stays honest on a node
// whose whole history may be a week old.
const defaultTrendingWindow = 48 * time.Hour

// defaultTrendingRows caps the trending list: the read feeds an
// "active now" rail and in-feed activity cards, both of which degrade
// past a couple dozen rows into noise.
const defaultTrendingRows = 20

// handleTrendingTags is the recency-windowed census (feed tailoring):
// which tags the posts this node holds carry inside the window,
// busiest first. One indexed query over the same junction the census
// reads; a node with no recent posts answers empty, and that empty is
// honest (cold start is the discovery ring's and the census's problem,
// not a reason to widen the window into a lie).
func (p *Post) handleTrendingTags(ctx context.Context, req TrendingTagsRequest) (TrendingTagsResponse, error) {
	window := defaultTrendingWindow
	if req.WindowHours > 0 {
		window = time.Duration(req.WindowHours) * time.Hour
	}
	limit := defaultTrendingRows
	if req.Limit > 0 {
		limit = req.Limit
	}
	since := time.Now().Add(-window).Unix()
	tags, err := p.notes.TrendingPostsPerTag(ctx, Kind, since, limit)
	if err != nil {
		return TrendingTagsResponse{}, fmt.Errorf("post: trending tags: %w", err)
	}
	return TrendingTagsResponse{Tags: tags}, nil
}

// TrendingObjectsRequest scopes the objects census (the objects
// feature, grilling Q1-Q3): the same window and row-count knobs the
// tag census takes.
type TrendingObjectsRequest struct {
	WindowHours int `json:"windowHours"`
	Limit       int `json:"limit"`
}

// TrendingObjectsResponse is the recency-windowed object census: which
// links and media hashes the posts THIS NODE HOLDS carry inside the
// window, busiest first across both kinds. The same local-truth and
// no-moderation-statement contracts the tag census keeps; Blocked
// flags each row the user's own object-block verdict shadows, so every
// consumer strikes from one read.
type TrendingObjectsResponse struct {
	Objects []repository.ObjectCount `json:"objects"`
}

// handleTrendingObjects reads the object census for the feed's trend
// cards and the Objects screen.
func (p *Post) handleTrendingObjects(ctx context.Context, req TrendingObjectsRequest) (TrendingObjectsResponse, error) {
	window := defaultTrendingWindow
	if req.WindowHours > 0 {
		window = time.Duration(req.WindowHours) * time.Hour
	}
	limit := defaultTrendingRows
	if req.Limit > 0 {
		limit = req.Limit
	}
	since := time.Now().Add(-window).Unix()
	objects, err := p.notes.TrendingObjects(ctx, Kind, since, limit)
	if err != nil {
		return TrendingObjectsResponse{}, fmt.Errorf("post: trending objects: %w", err)
	}
	return TrendingObjectsResponse{Objects: objects}, nil
}

// BlockTagRequest is the personal tag-block verdict (wayfinder ticket
// 03). One verb, strong semantics: blocking removes the tag's content
// from everywhere (the storage-level gate rejects any note carrying
// the tag from any ingest path, and the purge deletes what is already
// held — comment trees included, this user's own content excepted),
// and unpins the tag on the frontend side (pinning and blocking are
// mutually exclusive; the pinned-tag list is a frontend-local store,
// so the frontend's own caller is responsible for that half of the
// exclusion).
type BlockTagRequest struct {
	Tag string `json:"tag"`
}

// BlockTagResponse reports the purge the verdict triggered: how many
// notes (posts and comments) the block deleted from this store.
type BlockTagResponse struct {
	Purged int `json:"purged"`
}

// UnblockTagRequest removes the verdict (wayfinder ticket 03). Lossy
// by decision: nothing carrying the tag was stored during the block,
// so the tag starts cold and refills through the ordinary
// wantlist/backfill machinery when visited — no retroactive catch-up.
type UnblockTagRequest struct {
	Tag string `json:"tag"`
}

// FetchByIdRequest is the dead-reference rescue (wayfinder ticket 03):
// a blocked-tag post can still be referenced (a reply notification, a
// repost, a pasted id), and this op is the "fetch it anyway" leg of
// the dialog. Fetches the note over the standing relay connections and
// stores it — the explicit user request outranks the standing verdict
// — plus its comment tree, and clears the tombstone the gate wrote.
// The "unblock and fetch" leg of the dialog is unblockTag followed by
// this same op.
type FetchByIdRequest struct {
	ID string `json:"id"`
}

// FetchByIdResponse carries the fetched note when the network had it.
// Found false (id empty, nothing answered, or a transport with no
// connections) is not an error: the caller renders the honest
// "nothing came back" state, the same shape a cold wantlist read has.
type FetchByIdResponse struct {
	Note          network.Note `json:"note"`
	Found         bool         `json:"found"`
	Kept          bool         `json:"kept"`
	Transient     bool         `json:"transient"`
	NotKeptReason string       `json:"notKeptReason,omitempty"`
}

func (p *Post) handleBlockTag(ctx context.Context, req BlockTagRequest) (BlockTagResponse, error) {
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return BlockTagResponse{}, fmt.Errorf("post: block tag: tag is required")
	}
	group, err := p.acceptedAliases(ctx, tag)
	if err != nil {
		return BlockTagResponse{}, err
	}
	purged := 0
	for _, member := range group {
		count, err := p.notes.BlockTag(ctx, member)
		if err != nil {
			return BlockTagResponse{}, fmt.Errorf("post: block tag %q: %w", member, err)
		}
		purged += count
	}
	return BlockTagResponse{Purged: purged}, nil
}

func (p *Post) handleUnblockTag(ctx context.Context, req UnblockTagRequest) (UnblockTagResponse, error) {
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return UnblockTagResponse{}, fmt.Errorf("post: unblock tag: tag is required")
	}
	// Block and unblock are inverses over the same alias group:
	// handleBlockTag resolves acceptedAliases and blocks every member, so
	// unblocking only the literal spelling would leave the alias
	// spellings blocked with no UI-visible connection between them.
	group, err := p.acceptedAliases(ctx, tag)
	if err != nil {
		return UnblockTagResponse{}, err
	}
	for _, member := range group {
		if err := p.notes.UnblockTag(ctx, member); err != nil {
			return UnblockTagResponse{}, fmt.Errorf("post: unblock tag %q: %w", member, err)
		}
	}
	return UnblockTagResponse{}, nil
}

// UnblockTagResponse is empty today — unblocking's visible effect is
// the tag's absence from the blocked list — but the op keeps a typed
// response so a future need (e.g. reporting how much the tag refilled)
// does not change the wire shape.
type UnblockTagResponse struct{}

// BlockObjectRequest is the device-local object verdict (the objects
// feature, grilling Q10): strike one link or media hash from the
// census and from its feed slice. Deliberately lighter than
// blockTag: no purge, no ingest gate, no tombstones — a blocked
// object is a reference verdict, not a topic verdict, and the posts
// carrying it stay governed by their own post-level verdicts.
type BlockObjectRequest struct {
	// Kind is "url" or "sha256"; Value is the normalized URL or the
	// attachment's hex SHA256 exactly as the census carried it.
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type BlockObjectResponse struct{}

// UnblockObjectRequest removes the verdict. Lossy like unblockTag by
// the same reasoning: nothing was deleted, so nothing needs
// restoring — the census row simply counts again.
type UnblockObjectRequest struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type UnblockObjectResponse struct{}

// BlockedObjectsResponse carries every blocked object, most recently
// blocked first — the Objects screen's blocked rows and the census's
// strike list.
type BlockedObjectsResponse struct {
	Objects []repository.BlockedObject `json:"objects"`
}

func (p *Post) handleBlockObject(ctx context.Context, req BlockObjectRequest) (BlockObjectResponse, error) {
	obj := repository.ObjectRef{Kind: req.Kind, Value: strings.TrimSpace(req.Value)}
	if !obj.Valid() {
		return BlockObjectResponse{}, fmt.Errorf("post: block object: kind must be url or sha256 with a non-empty value")
	}
	if err := p.notes.BlockObject(ctx, obj); err != nil {
		return BlockObjectResponse{}, fmt.Errorf("post: block object: %w", err)
	}
	return BlockObjectResponse{}, nil
}

func (p *Post) handleUnblockObject(ctx context.Context, req UnblockObjectRequest) (UnblockObjectResponse, error) {
	obj := repository.ObjectRef{Kind: req.Kind, Value: strings.TrimSpace(req.Value)}
	if !obj.Valid() {
		return UnblockObjectResponse{}, fmt.Errorf("post: unblock object: kind must be url or sha256 with a non-empty value")
	}
	if err := p.notes.UnblockObject(ctx, obj); err != nil {
		return UnblockObjectResponse{}, fmt.Errorf("post: unblock object: %w", err)
	}
	return UnblockObjectResponse{}, nil
}

func (p *Post) handleBlockedObjects(ctx context.Context, _ struct{}) (BlockedObjectsResponse, error) {
	objects, err := p.notes.ListBlockedObjects(ctx)
	if err != nil {
		return BlockedObjectsResponse{}, fmt.Errorf("post: blocked objects: %w", err)
	}
	return BlockedObjectsResponse{Objects: objects}, nil
}

// TombstoneRequest asks why a note id is absent from this store
// (wayfinder ticket 03): the dead-reference read behind the rescue
// dialog. A tombstone names the blocked tag that kept the note out,
// which is exactly the fact the dialog renders ("this post is under
// the blocked tag #x").
type TombstoneRequest struct {
	ID string `json:"id"`
}

// TombstoneResponse carries the verdict's shadow on one note id. Found
// false means no tombstone — the id was never gated out, so the caller
// renders its ordinary not-found (or fetch) treatment instead of the
// blocked-reference dialog.
type TombstoneResponse struct {
	Found bool `json:"found"`
	// Kind names the verdict that kept the note out: "tag" (the plain
	// blocked-tag verdict, Tag names it), "author" (the author block,
	// Author names it), or "author_tag" (the cross, both name it).
	// Empty on older stores — the caller treats empty as "tag".
	Kind   string `json:"kind,omitempty"`
	Tag    string `json:"tag"`
	Author string `json:"author,omitempty"`
	// StillBlocked reports whether the tag is blocked right now: an
	// unblock clears tombstones wholesale, so a found tombstone whose
	// tag is no longer blocked is a stale row the caller can treat as
	// not-found (the fetch-anyway path needs no dialog then).
	StillBlocked bool `json:"stillBlocked"`
}

func (p *Post) handleTombstone(ctx context.Context, req TombstoneRequest) (TombstoneResponse, error) {
	if strings.TrimSpace(req.ID) == "" {
		return TombstoneResponse{}, fmt.Errorf("post: tombstone: id is required")
	}
	// The ticket-03 read spans both tombstone tables: the plain
	// blocked-tag verdict, and the author / author-tag verdicts a
	// person-scoped block wrote. A note is tombstoned in exactly one of
	// the two, so the first hit is the note's one explanation.
	if reader, ok := any(p.notes).(repository.VerdictTombstoneRepository); ok {
		tombstone, found := reader.VerdictTombstonesFor(ctx, req.ID)
		if !found {
			return TombstoneResponse{Found: false}, nil
		}
		return TombstoneResponse{
			Found:        true,
			Kind:         tombstone.Kind,
			Tag:          tombstone.Tag,
			Author:       tombstone.Author,
			StillBlocked: tombstone.StillBlocked,
		}, nil
	}
	tag, still, ok := p.notes.TombstonesFor(ctx, req.ID)
	if !ok {
		return TombstoneResponse{Found: false}, nil
	}
	return TombstoneResponse{Found: true, Kind: "tag", Tag: tag, StillBlocked: still}, nil
}

func (p *Post) retentionController() repository.RetentionController {
	if holder, ok := any(p.ownerStore).(repository.RetentionControllerStore); ok {
		return holder.RetentionController()
	}
	return nil
}

func (p *Post) handleFetchById(ctx context.Context, req FetchByIdRequest) (FetchByIdResponse, error) {
	if strings.TrimSpace(req.ID) == "" {
		return FetchByIdResponse{}, fmt.Errorf("post: fetch by id: id is required")
	}
	if note, err := p.notes.Get(ctx, req.ID); err == nil {
		return FetchByIdResponse{Note: note, Found: true, Kept: true}, nil
	}
	if controller := p.retentionController(); controller != nil {
		if note, reason, found := controller.TransientNote(req.ID); found {
			return FetchByIdResponse{Note: note, Found: true, Kept: false, Transient: true, NotKeptReason: reason}, nil
		}
	}
	// No local connection manager (the module-test setups): the honest
	// not-found, never a failed op.
	if p.conn == nil {
		return FetchByIdResponse{Found: false}, nil
	}
	// The ask joins the on-demand ledger (the owner's "one registry"):
	// this fetch is a public request the user explicitly sent — the
	// same class the notice resolver's RequestByID covers — so it
	// shows on the Network requests screen's Outstanding list until
	// the note lands or the TTL elapses, instead of being invisible
	// for its whole flight. IsPending clears the mark lazily: a
	// successful query below leaves the store holding the note, and
	// the ledger entry expires on its own when the ask failed.
	if b := p.backfillNow(); b != nil {
		b.RequestByID(req.ID)
	}
	notes, err := p.conn.Query(network.Filter{
		IDs:                 []string{req.ID},
		Mode:                network.QueryHistorical,
		FallbackToBootstrap: true,
	})
	if err != nil || len(notes) == 0 {
		return FetchByIdResponse{Found: false}, nil
	}
	note := notes[0]
	// Re-parse Raw through the module's own event->note conversion, the
	// same normalization the subscription path applies, so the stored
	// note matches a subscribed one bit for bit.
	if len(note.Raw) > 0 {
		var evt nostr.Event
		if err := json.Unmarshal(note.Raw, &evt); err == nil {
			note = noteFromEvent(evt)
		}
	} else {
		// A fetched note without a signed wire form can never be
		// re-served or reposted verifiably (handleRepost refuses
		// Raw-less targets), and saving it produced the "Raw Event:
		// (no raw event stored)" debug screen the owner reported.
		// An unverifiable fetch is an honest failure: report it
		// instead of holding a half-note.
		return FetchByIdResponse{}, fmt.Errorf("post: fetch by id %q: the fetched event carries no signed wire form — the source cannot be verified", req.ID)
	}
	// The explicit fetch outranks the standing verdict: SaveIgnoringBlock
	// stores the note past the gate (the user asked for it by name),
	// and the tombstone the gate wrote for it is dropped — the note IS
	// held now. A later re-ingest of the same note is gated again
	// unless it is still held (Save's upsert), and a re-block purges it
	// like any other non-own content: the fetch exception does not
	// outlive the stored copy.
	if err := p.notes.SaveIgnoringBlock(ctx, note); err != nil {
		if repository.IsRetainSkip(err) {
			reason := "cache-limit"
			var skip *repository.RetainSkipError
			if errors.As(err, &skip) && skip.Reason != "" {
				reason = skip.Reason
			}
			if controller := p.retentionController(); controller != nil {
				controller.StoreTransientNote(note, reason)
			}
			return FetchByIdResponse{Note: note, Found: true, Kept: false, Transient: true, NotKeptReason: reason}, nil
		}
		return FetchByIdResponse{}, fmt.Errorf("post: fetch by id: store note: %w", err)
	}
	if err := p.notes.ClearTombstone(ctx, note.ID); err != nil {
		// A failed tombstone clear only degrades the next dead-reference
		// dialog for this id (it would offer a fetch the note already
		// answered); the fetched note itself stands.
		_ = err
	}
	// The comment tree, fetched the same way: the dialog's promise is
	// "the post and its comment tree are stored". Replies name their
	// root, but a one-shot IDs query cannot list what this node does
	// know to ask for — the ordinary RequestReplies/wantlist machinery
	// owns that once the root is held (its gap detection now sees the
	// root's dangling parent references). Deliberately not duplicated
	// here: a tree walk over the network is a wantlist query, not a
	// point fetch.
	return FetchByIdResponse{Note: note, Found: true, Kept: true}, nil
}

// maxFeedLimit is the hard ceiling on any feed request's limit
// (implicit-endorsement spec Q13): the frontend computes page sizes
// from its viewport, and this clamp is what makes "the frontend asks
// reasonably" a structural guarantee rather than a convention — no
// caller, present or future, can resurrect the all-posts payload the
// original freeze was.
const maxFeedLimit = 100

// DefaultFeedLimit is what an omitted or non-positive limit means. A
// caller sending limit 0 or negative used to get every stored note back
// (the exact freeze payload Q13's ceiling exists to make impossible);
// an absent limit is a caller that never thought about paging, and the
// safest reading of "never thought about paging" is one default page,
// not unbounded. Exported: the frontend's defaultFeedPageSize mirrors
// it so both sides of the FFI boundary agree on what "no limit" means.
const DefaultFeedLimit = 15

// feedLimit is the normalized page size every limit-bearing feed path
// agrees on: 0/negative is one default page, above the ceiling is the
// ceiling.
func feedLimit(limit int) int {
	if limit <= 0 {
		return DefaultFeedLimit
	}
	if limit > maxFeedLimit {
		return maxFeedLimit
	}
	return limit
}

// ADR 0032's traction knobs. hotWindow is how long engagement keeps
// earning a post slots (a discussion older than the window is settled,
// not hot); hotFloor is the traction a post needs before the weave ever
// moves it (one rating alone never makes a post hot — that is also what
// keeps the pre-0032 order-pinning tests pinned); hotLimit bounds the
// hot lists the repository returns. resurfacedPerPage caps how many
// read posts a single page may give slots to, and
// minLimitForResurfacing is the page size below which no slot is ever
// given away (a page of five or less is a glance, not a browse).
const (
	hotWindow              = 72 * time.Hour
	hotFloor               = 2
	hotLimit               = 50
	resurfacedPerPage      = 2
	minLimitForResurfacing = 6
)

// capFeed applies req.Limit after sorting, not in SQL: every feed path
// already sorts newest-first in Go, and the limit is a payload bound
// (FFI JSON size), not a query semantic — the same reasoning wiki's
// trending limit uses.
func capFeed(notes []network.Note, limit int) []network.Note {
	limit = feedLimit(limit)
	if len(notes) <= limit {
		return notes
	}
	return notes[:limit]
}

// traction is ADR 0032's engagement census: comments + ratings +
// reposts per post inside the hot window, via three grouped queries —
// one per axis, never a per-id loop (an overnight sim store holds a
// thousand posts; a feed call must not become a thousand COUNTs). Each
// axis fails open: a broken engagement read degrades the feed to pure
// newest-first, never a failed feed.
func (p *Post) traction(ctx context.Context) map[string]int {
	out := map[string]int{}
	since := time.Now().Add(-hotWindow).Unix()
	add := func(counts []repository.EngagementCount, err error) {
		if err != nil {
			if p.log != nil {
				p.log.Warn("post: hot-list read failed, axis skipped", "err", err)
			}
			return
		}
		for _, c := range counts {
			out[c.PostID] += c.Count
		}
	}
	if p.notes != nil {
		add(p.notes.HotCommented(ctx, since, hotFloor, hotLimit))
	}
	if p.ratings != nil {
		add(p.ratings.HotRated(ctx, since, hotFloor, hotLimit))
	}
	if p.reposts != nil {
		add(p.reposts.HotReposted(ctx, since, hotFloor, hotLimit))
	}
	return out
}

// orderFeed is ADR 0032's blend: the newest-first pool interleaved with
// the hot list, two fresh posts then one hot one, so a reader can be
// early (fresh posts keep the head slots) AND see the discussion
// (active posts earn slots past their recency moment). The hot list is
// intersected with THIS branch's pool in Go, so tag filters, Exclude,
// mutes, the moderation verdicts, and discovery exclusion all hold
// with zero extra query work. Nothing hot — or a pool too small to
// weave — degrades to the exact input order.
func (p *Post) orderFeed(ctx context.Context, notes []network.Note) []network.Note {
	tr := p.traction(ctx)
	if len(tr) == 0 || len(notes) < 3 {
		return notes
	}
	type hotCand struct {
		n     network.Note
		count int
	}
	var hot []hotCand
	for _, n := range notes {
		if c := tr[n.ID]; c >= hotFloor {
			hot = append(hot, hotCand{n, c})
		}
	}
	if len(hot) == 0 {
		return notes
	}
	// Hottest first, newest as the tiebreak.
	sort.Slice(hot, func(i, j int) bool {
		if hot[i].count != hot[j].count {
			return hot[i].count > hot[j].count
		}
		return hot[i].n.Timestamp.After(hot[j].n.Timestamp)
	})
	used := make(map[string]bool, len(notes))
	out := make([]network.Note, 0, len(notes))
	take := func(n network.Note) {
		used[n.ID] = true
		out = append(out, n)
	}
	fi, hi := 0, 0
	for len(out) < len(notes) {
		progress := false
		// Two fresh posts... (a hot-injected post the cursor walks over
		// does not consume a fresh slot)
		taken := 0
		for taken < 2 && fi < len(notes) {
			if used[notes[fi].ID] {
				fi++
				continue
			}
			take(notes[fi])
			fi++
			taken++
			progress = true
		}
		// ...then one hot one, if any remain.
		if hi < len(hot) {
			if !used[hot[hi].n.ID] {
				take(hot[hi].n)
				progress = true
			}
			hi++
		}
		if !progress {
			break
		}
	}
	// Safety remainder: whatever the weave left behind keeps the input
	// order (unreachable in practice — the fresh cursor walks the whole
	// pool — but a weave bug must never drop posts).
	for _, n := range notes {
		if !used[n.ID] {
			take(n)
		}
	}
	return out
}

// readPass is the feed's read-state pass (ADR 0031, extended by 0032),
// still at the same pre-cap seam as the per-viewer moderation drops:
// unread posts fill the page first, read posts come back behind them
// when the unread pool cannot fill it (0031's fallback), and a read
// post whose discussion moved on RESURFACES (0032) — it re-enters the
// page behind the unread block and ahead of the plain fallback when
// comments newer than its read_at crossed the threshold. Returns the
// filtered pool, the read set (the response-stamping input, nil
// whenever nothing was filtered), and the resurfaced map (postID to
// new comment count, nil whenever nothing resurfaced). Fail-open on
// every store error — a feed read degrades to the unfiltered feed,
// never a failed feed (the isMuted precedent).
func (p *Post) readPass(ctx context.Context, notes []network.Note, limit int, includeRead bool) ([]network.Note, map[string]bool, map[string]int) {
	if includeRead || p.reads == nil || len(notes) == 0 {
		return notes, nil, nil
	}
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	readSet, err := p.reads.ReadSet(ctx, ids)
	if err != nil {
		if p.log != nil {
			p.log.Warn("post: read-set lookup failed, feed left unfiltered", "err", err)
		}
		return notes, nil, nil
	}
	if len(readSet) == 0 {
		return notes, nil, nil
	}
	unread := make([]network.Note, 0, len(notes))
	var read []network.Note
	for _, n := range notes {
		if readSet[n.ID] {
			read = append(read, n)
		} else {
			unread = append(unread, n)
		}
	}
	lim := feedLimit(limit)
	resurfaced, back := p.resurfacing(ctx, notes, read, readSet, lim)
	if len(back) == 0 {
		if len(unread) >= lim {
			return unread, readSet, nil
		}
		// The 0031 fallback: not enough unread posts to fill the page,
		// so the read ones return behind them — a full page of mixed
		// read state beats an empty feed, and the Read flag tells the
		// two apart.
		return append(unread, read...), readSet, nil
	}
	if len(unread) >= lim {
		// The unread block fills the page on its own: up to
		// resurfacedPerPage tail slots are reserved for the posts whose
		// discussion moved on (ADR 0032's bounded relaxation of "a read
		// post never spends a visible slot ahead of an unread one").
		keep := lim - len(back)
		return append(unread[:keep], back...), readSet, resurfaced
	}
	// Unread short of the page: resurfaced posts sit between them and
	// the plain read fallback, and the cap decides the final cut.
	return append(append(append([]network.Note{}, unread...), back...), read...), readSet, resurfaced
}

// resurfacing picks ADR 0032's shortlist: read posts of this branch's
// pool whose comments-since-read crossed the threshold — one new
// comment if this viewer interacted with the post, two otherwise —
// most new discussion first, at most resurfacedPerPage. Returns the
// counts map (nil when nothing qualifies) and the posts themselves in
// shortlist order. Interaction checks are point lookups on the
// shortlist walk only, never a sweep.
func (p *Post) resurfacing(ctx context.Context, pool, read []network.Note, readSet map[string]bool, lim int) (map[string]int, []network.Note) {
	if lim < minLimitForResurfacing {
		return nil, nil
	}
	acts, err := p.reads.ActivitySinceRead(ctx)
	if err != nil {
		if p.log != nil {
			p.log.Warn("post: activity-since-read failed, no resurfacing this read", "err", err)
		}
		return nil, nil
	}
	if len(acts) == 0 {
		return nil, nil
	}
	// Most new comments first, then the newest discussion, then a
	// stable id order so two equal posts never swap between reads.
	sort.Slice(acts, func(i, j int) bool {
		if acts[i].NewComments != acts[j].NewComments {
			return acts[i].NewComments > acts[j].NewComments
		}
		if acts[i].LastCommentAt != acts[j].LastCommentAt {
			return acts[i].LastCommentAt > acts[j].LastCommentAt
		}
		return acts[i].PostID < acts[j].PostID
	})
	poolSet := make(map[string]bool, len(pool))
	for _, n := range pool {
		poolSet[n.ID] = true
	}
	byID := make(map[string]network.Note, len(read))
	for _, n := range read {
		byID[n.ID] = n
	}
	counts := map[string]int{}
	var out []network.Note
	for _, a := range acts {
		if len(out) >= resurfacedPerPage {
			break
		}
		// Only read posts of this branch's pool resurface: a followed
		// feed resurfaces what it serves, not the whole store.
		if !readSet[a.PostID] || !poolSet[a.PostID] {
			continue
		}
		need := 2
		if p.interacted(ctx, a.PostID) {
			need = 1
		}
		if a.NewComments < need {
			continue
		}
		counts[a.PostID] = a.NewComments
		out = append(out, byID[a.PostID])
	}
	if len(out) == 0 {
		return nil, nil
	}
	return counts, out
}

// interacted reports whether this viewer ever rated or commented on the
// post — the bias that lowers a post's resurfacing threshold (ADR
// 0032): a post you took part in needs less new activity to earn your
// attention again than one you only glanced at. Point lookups,
// fail-open false (a broken check never resurfaces MORE posts).
func (p *Post) interacted(ctx context.Context, postID string) bool {
	if p.self == "" {
		return false
	}
	if p.ratings != nil {
		if _, err := p.ratings.Get(ctx, postID, p.self); err == nil {
			return true
		}
	}
	if p.notes != nil {
		if n, err := p.notes.CountCommentsByRootAuthor(ctx, postID, p.self); err == nil && n > 0 {
			return true
		}
	}
	return false
}

// isMuted reports whether the follow feed should skip this author
// (the mute-set read, block-and-report ticket 01). Fail-open on a
// store error — a feed read degrades to pre-mute rendering, never to
// a failed feed — and always false for self and the no-store shape.
func (p *Post) isMuted(ctx context.Context, author string) bool {
	if p.mutes == nil || author == "" || author == p.self {
		return false
	}
	muted, err := p.mutes.IsMuted(ctx, author)
	return err == nil && muted
}

// listAuthorFeedNotes lists every kind-Kind post by an unmuted member of
// authors, tag-filtered when tag is non-empty, newest first. The event ID
// tie-break keeps a same-second cohort stable across older-page reads.
// limit is the feed's page bound (perf-hardening ticket 01): the
// per-author read fetches each author's newest `limit` kind-scoped notes
// in SQL, plus one overflow row — the overflow is what the cursor
// pagination reads (hasMore and the older-page boundary live on seeing a
// row past the page), the same shape pulling everything gave the
// module, bounded. The merged sort keeps the newest globally, so an
// author's contribution to any page that size is fully covered.
func (p *Post) listAuthorFeedNotes(ctx context.Context, authors map[string]struct{}, tag string, limit int, before *FeedCursor) (repository.ObservedNotes, error) {
	var observed repository.ObservedNotes
	group := []string{tag}
	if tag != "" {
		var err error
		group, err = p.acceptedAliases(ctx, tag)
		if err != nil {
			return repository.ObservedNotes{}, err
		}
	}
	for author := range authors {
		muted := p.isMuted(ctx, author)
		// The page bound is `limit`+1 per read: the overflow row is what
		// the cursor pagination reads (hasMore and the older-page
		// boundary live on seeing a row past the page). The tagged path
		// rides the note_tags join in SQL (ticket 01: a Go-side tag
		// filter could starve a bounded page when the newest rows carry
		// other tags); the untagged path scopes kind only. The Before
		// cursor rides the same SQL (the older-page read fetches only
		// rows past the boundary instead of re-reading and filtering).
		fetch := feedLimit(limit) + 1
		beforeTS := int64(0)
		beforeID := ""
		if before != nil {
			beforeTS = before.CreatedAt
			beforeID = before.EventID
		}
		kindRead := func() ([]network.Note, error) {
			if before != nil {
				return p.notes.ListByAuthorKindLimitedBefore(ctx, author, Kind, fetch, beforeTS, beforeID)
			}
			return p.notes.ListByAuthorKindLimited(ctx, author, Kind, fetch)
		}
		tagRead := func(member string) ([]network.Note, error) {
			if before != nil {
				return p.notes.ListByAuthorTagLimitedBefore(ctx, author, member, Kind, fetch, beforeTS, beforeID)
			}
			return p.notes.ListByAuthorTagLimited(ctx, author, member, Kind, fetch)
		}
		if tag == "" {
			written, err := kindRead()
			if err != nil {
				return repository.ObservedNotes{}, err
			}
			for _, note := range written {
				if muted {
					observed.MutedNotes = append(observed.MutedNotes, note)
					continue
				}
				observed.Notes = append(observed.Notes, note)
			}
			continue
		}
		seen := map[string]bool{}
		for _, member := range group {
			found, err := tagRead(member)
			if err != nil {
				return repository.ObservedNotes{}, err
			}
			for _, note := range found {
				if seen[note.ID] {
					continue
				}
				seen[note.ID] = true
				if muted {
					observed.MutedNotes = append(observed.MutedNotes, note)
					continue
				}
				observed.Notes = append(observed.Notes, note)
			}
		}
	}
	sort.Slice(observed.Notes, func(i, j int) bool {
		if observed.Notes[i].Timestamp.Equal(observed.Notes[j].Timestamp) {
			return observed.Notes[i].ID > observed.Notes[j].ID
		}
		return observed.Notes[i].Timestamp.After(observed.Notes[j].Timestamp)
	})
	return observed, nil
}

// capAndCursor caps the held page to the request's limit and derives the
// next-page cursor from the last surviving row. Shared by every non-composed
// feed path: the author, tag, multi-tag, and object slices all end the same
// way, and a drift between them would mean one slice reports hasMore or a
// cursor boundary another doesn't.
func capAndCursor(notes []network.Note, limit int) ([]network.Note, bool, *FeedCursor) {
	hasMore := len(notes) > feedLimit(limit)
	notes = capFeed(notes, limit)
	var nextCursor *FeedCursor
	if hasMore && len(notes) > 0 {
		last := notes[len(notes)-1]
		nextCursor = &FeedCursor{CreatedAt: last.Timestamp.Unix(), EventID: last.ID}
	}
	return notes, hasMore, nextCursor
}

// cutBeforeCursor filters notes to those strictly older than the cursor —
// the (timestamp, event-ID) tuple that forms the exclusive lower boundary
// of the held page. Shared by every feed path that paginates with a
// FeedCursor: the author, tag, multi-tag, and object slices all make the
// same cut, and a drift between them would mean one slice skips or
// duplicates rows another doesn't.
func cutBeforeCursor(notes []network.Note, before *FeedCursor) []network.Note {
	if before == nil {
		return notes
	}
	if before.EventID == "" {
		return notes // an empty-ID cursor is validated by the caller
	}
	boundary := time.Unix(before.CreatedAt, 0)
	older := make([]network.Note, 0, len(notes))
	for _, note := range notes {
		if note.Timestamp.Before(boundary) ||
			(note.Timestamp.Equal(boundary) && note.ID < before.EventID) {
			older = append(older, note)
		}
	}
	return older
}

func (p *Post) handleFeed(ctx context.Context, req FeedRequest) (FeedResponse, error) {
	// The author-filtered path: posts by the requested author set, tag
	// still applied when present (the intersection case). Notes carries
	// every kind this node ingested, so the kind scope below keeps
	// comments out of a follow feed exactly like it keeps them out of a
	// tag feed.
	if len(req.Authors) > 0 {
		// Deduplicated set: a repeated author would fetch and append
		// their notes twice otherwise.
		authors := make(map[string]struct{}, len(req.Authors))
		for _, a := range req.Authors {
			authors[a] = struct{}{}
		}
		tag := normalizeTag(req.Tag)
		hiddenTags := []string(nil)
		if tag != "" {
			resolved, resolveErr := p.acceptedAliases(ctx, tag)
			if resolveErr != nil {
				return FeedResponse{}, resolveErr
			}
			hiddenTags = resolved
		}
		hidden, err := p.newFeedHidden(ctx, hiddenTags)
		if err != nil {
			return FeedResponse{}, err
		}
		// ListByAuthor is deliberately NOT muted-filtered (it backs
		// the profile page of a deliberately-opened author, where held
		// posts must still show — the unmute lives on that page), so
		// the mute exclusion happens HERE, at the feed boundary: a
		// muted author's posts leave the follow feed while their
		// profile keeps rendering (block-and-report ticket 01).
		observed, err := p.listAuthorFeedNotes(ctx, authors, tag, req.Limit, req.Before)
		if err != nil {
			return FeedResponse{}, err
		}
		hidden.add(observed)
		notes := observed.Notes

		// The authors feed's own widen gate (user report: "the home
		// feed is empty although I have some friends in follows"):
		// the pump's live tail only ever sees posts published after
		// startup, and the Backfill only pages OLDER history from
		// notes already held — day zero holds nothing by a followed
		// author, so the friends feed stayed empty forever and the
		// empty copy ("follow people to see their posts") was a lie
		// about a user who had. The tag feed's own staleness
		// discipline (tagStalenessWiden), applied to authors: a feed
		// empty or stale for the set asks the network — the planner
		// reads the authors' outbox relays, the bootstrap fallback
		// covers day zero — and ingests what comes back through the
		// same noteFromEvent the subscription path uses, so a fetched
		// post lands exactly where a pumped one would. Best-effort:
		// a failed query leaves the local feed as-is, never an error
		// the UI must handle for a read that was always
		// local-first.
		// Same doctrine as the tag path: reads never network. A stale
		// author feed enqueues its widen; an explicit Widen runs it
		// inline. A completed background widen's relay report rides
		// the re-read, keyed by the same shape the job was stored
		// under (authors + tag).
		var consulted []string
		if p.QueuedWiden != nil {
			p.QueuedWiden.mu.Lock()
			authorList := make([]string, 0, len(authors))
			for a := range authors {
				authorList = append(authorList, a)
			}
			sort.Strings(authorList)
			key := WidenKey(WidenJob{Tags: []string{tag}, Authors: authorList})
			consulted = p.QueuedWiden.LastConsulted[key]
			delete(p.QueuedWiden.LastConsulted, key)
			p.QueuedWiden.mu.Unlock()
		}
		if req.Widen || p.tagFeedIsStale(notes) {
			authorList := make([]string, 0, len(authors))
			for a := range authors {
				authorList = append(authorList, a)
			}
			// Same escape as the tag path — and the reopen flag rides
			// it too (ticket 13): the flag only forces the ask past
			// the staleness gate; the widen's network work never runs
			// inside the read's own goroutine.
			time.AfterFunc(0, func() { p.queueWidenAuthors(authorList, tag) })
		}

		// Re-read after the fetch, exactly like the tag path: ingested
		// notes land in storage, so the feed below is one query over
		// the merged local+ingested set, not a splice of two lists.
		if len(consulted) > 0 {
			if observed, err = p.listAuthorFeedNotes(ctx, authors, tag, req.Limit, req.Before); err != nil {
				return FeedResponse{}, err
			}
			hidden.add(observed)
			notes = observed.Notes
		}
		notes, blurred, verdictHidden := p.detachOffTopic(ctx, notes, tag)
		hidden.addVerdicts(verdictHidden)
		if req.Before != nil && req.Before.EventID == "" {
			return FeedResponse{}, fmt.Errorf("post: older-page cursor requires an event ID")
		}
		notes = cutBeforeCursor(notes, req.Before)
		// The composed (Rank) path on the author feeds too (user report:
		// "Rank by trust disabled in most feeds"): the same trust-tilted
		// composition the tag feeds run, over the author-matched set.
		if req.Rank != nil {
			notes, readSet, resurfaced := p.readPass(ctx, notes, req.Limit, req.IncludeRead)
			tagSet := hiddenTags
			if len(tagSet) == 0 {
				tagSet = nil
			}
			page, err := p.composedFeed(ctx, notes, *req.Rank, tagSet, authors, req.Before, req.Limit)
			if err != nil {
				return FeedResponse{}, err
			}
			engaged, err := p.attachEngagement(ctx, page.notes)
			if err != nil {
				return FeedResponse{}, err
			}
			markBlurred(engaged, blurred)
			stampRead(engaged, readSet)
			stampResurfaced(engaged, resurfaced)
			return FeedResponse{
				Posts: engaged, ConsultedRelays: []string{}, Hidden: hidden.response(),
				HasMore: page.hasMore, NextCursor: page.cursor, Ask: page.ask,
			}, nil
		}
		// A single-author full-history Shelf keeps the chronological ordering
		// supplied by listAuthorFeedNotes: hot-post interleaving would move a
		// row across the tuple cursor and could skip it on the next page. Other
		// author feeds retain ADR 0032's blend and ADR 0031's read filtering.
		if len(authors) != 1 || !req.IncludeRead {
			notes = p.orderFeed(ctx, notes)
		}
		// The anti-astroturf spread (the anti-abuse ticket): the All
		// feed's composed order yields a slot to a distinct voice
		// before a campaign wall of fresh accounts fills the page.
		notes = spreadByCampaign(notes)
		notes, readSet, resurfaced := p.readPass(ctx, notes, req.Limit, req.IncludeRead)
		notes, hasMore, nextCursor := capAndCursor(notes, req.Limit)
		engaged, err := p.attachEngagement(ctx, notes)
		if err != nil {
			return FeedResponse{}, err
		}
		markBlurred(engaged, blurred)
		stampRead(engaged, readSet)
		stampResurfaced(engaged, resurfaced)

		// An explicit Shelf ask is a scoped retrieval action. The ordinary
		// held-page read never becomes a discovery ask, and a same-second
		// duplicate retains the original handle and immutable content baseline.
		var ask network.ShelfHistoryStatus
		if b := p.backfillNow(); b != nil && len(req.Authors) == 1 {
			author := req.Authors[0]
			if req.AskNetwork {
				var until time.Time
				if req.Before != nil {
					until = time.Unix(req.Before.CreatedAt, 0)
				}
				ask = b.RequestShelfHistory(author, req.Tag, until)
			} else {
				ask = b.ShelfStatus(author, req.Tag)
			}
			ask.Pending = b.IsShelfPending(author, req.Tag)
		}
		return FeedResponse{
			Posts: engaged, ConsultedRelays: consulted, Pending: ask.Pending,
			QueryID: ask.QueryID, AskIssued: ask.Issued,
			Hidden: hidden.response(), HasMore: hasMore, NextCursor: nextCursor,
		}, nil
	}

	// The object slice (the objects feature, .scratch/objects/spec.md):
	// posts carrying any of the requested objects, newest first, with
	// the same hidden-evidence, read-filter, page-bound and engagement
	// attachments the tag path runs. Its own read: objects compose with
	// neither authors nor tags — the error is the honest contract until
	// a surface actually asks for that intersection, because a silent
	// narrowing would be a wire lie.
	if len(req.Objects) > 0 {
		if len(req.Authors) > 0 || len(req.Tags) > 0 || req.Tag != "" {
			return FeedResponse{}, fmt.Errorf("post: an object feed cannot combine with author or tag filters")
		}
		hidden, err := p.newFeedHidden(ctx, nil)
		if err != nil {
			return FeedResponse{}, err
		}
		observed, err := p.notesByObjectSet(ctx, req.Objects)
		if err != nil {
			return FeedResponse{}, err
		}
		hidden.add(observed)
		notes := observed.Notes
		// The object slice's per-viewer pass: the same verdicts every
		// other feed branch applies, applied here too — an image
		// object's slice is exactly where a hash's spam verdict must
		// bite (the objects feature keeps the trust system untouched;
		// these are the post-level verdicts it already runs).
		notes, blurred, verdictHidden := p.moderateObjectSlice(ctx, notes)
		hidden.addVerdicts(verdictHidden)
		// No network widen on an object slice: relays are queried by
		// tag and author, and no object-scoped query exists — the slice
		// is honestly local, like the census behind it.
		notes = p.orderFeed(ctx, notes)
		notes, readSet, resurfaced := p.readPass(ctx, notes, req.Limit, req.IncludeRead)
		notes, hasMore, nextCursor := capAndCursor(notes, req.Limit)
		engaged, err := p.attachEngagement(ctx, notes)
		if err != nil {
			return FeedResponse{}, err
		}
		markBlurred(engaged, blurred)
		stampRead(engaged, readSet)
		stampResurfaced(engaged, resurfaced)
		return FeedResponse{
			Posts: engaged, ConsultedRelays: []string{}, Hidden: hidden.response(),
			HasMore: hasMore, NextCursor: nextCursor,
		}, nil
	}

	// The tag set (main-functions ticket 04's answer 8): Tag alone is
	// the day-one shape; Tags extends it into the multitab request.
	// Both fields compose — Tag is just a one-member set.
	tagSet := normalizeTags(append(req.Tags, req.Tag))
	// The unscoped "All" read is gone (materialized-pools spec, owner
	// decision 2026-12-02): an unfiltered firehose of every held post
	// was a cold-start crutch, not a product surface. A request naming
	// no authors and no tags is a caller error — the honest answer is
	// the error, never every held post. Deep history stays reachable
	// per-tag (the pool cursor) and per-author (the Shelf).
	if len(tagSet) == 0 {
		return FeedResponse{}, fmt.Errorf("post: a feed request needs a tag, a tag set, or an author set")
	}
	hidden, err := p.newFeedHidden(ctx, tagSet)
	if err != nil {
		return FeedResponse{}, err
	}
	exclude := make(map[string]struct{}, len(req.Exclude))
	for _, e := range req.Exclude {
		if e := normalizeTag(e); e != "" {
			exclude[e] = struct{}{}
		}
	}
	observed, err := p.notesByTagSet(ctx, tagSet, req.MatchAll, exclude)
	if err != nil {
		return FeedResponse{}, err
	}
	println("post: feed read tags=", len(tagSet), "local=", len(observed.Notes), "muted=", len(observed.MutedNotes))
	hidden.add(observed)
	notes := observed.Notes
	// A thin set feed widens over EVERY member (the single-tag day-one
	// case is one member): widening on only the first would leave a
	// multitab set whose first member is locally empty — but whose
	// others have content elsewhere — asking the network for the first
	// tag only, the same spillover-in-reverse the detach rule guards
	// against. Consulted relays union across members so the routing
	// observable stays one report.
	//
	// The widen gate is STALENESS, not emptiness: a tag whose local
	// feed holds nothing OR only notes older than the staleness
	// window widens. The user's report: a cold tag ingests its first
	// capped fetch (maxFeedLimit = 100) and then freezes — the feed
	// is never empty again, the event pump's kind:1 sub is
	// follow-scoped so no stranger's tag posts arrive by
	// subscription, and the feed stops loading new ones forever.
	// Widening on staleness keeps the tail moving: the newest local
	// note is the fetch's freshness high-water mark. A fresh local
	// feed (a post younger than the window) never widens — the
	// follow-scoped pump owns fresh posts from followed authors, and
	// re-asking relays for a tag whose head is fresh would be a
	// query-per-read flood.
	//
	// The per-read cap (the 01:4x live run's home-feed starvation): a
	// home feed spanning six stale tags paid six serial relay consults
	// INSIDE the handler — with an unhealthy relay set that was tens
	// of seconds past the read's own ladder, data already held
	// locally. A read widens at most widenPerRead tags, and only ones
	// that are themselves stale; the rest stay local until a later
	// read widens them (the staleness gate keeps re-firing per tag,
	// the cooldown does not). The feed answers inside its ladder in
	// every case; freshness converges over the following reads.
	// Reads NEVER network (the priority doctrine, 2026-12-11, and
	// ticket 13's completion of it): the read answers purely from
	// local data. An empty-or-stale set enqueues the widen; the
	// explicit reopen flag enqueues it too — it only forces the ask
	// past the staleness gate, never brings the network into the
	// read's own goroutine. Whatever the fetched batch lands, the
	// throttled post.ingested signal fires and the feed's quiet
	// re-read fills the screen while the user reads.
	stale := p.tagFeedIsStale(notes)
	var consulted []string
	// A completed background widen's relay report: this read of the
	// same set carries it (see LastConsulted's doc).
	if p.QueuedWiden != nil {
		p.QueuedWiden.mu.Lock()
		key := WidenKey(WidenJob{Tags: tagSet})
		consulted = p.QueuedWiden.LastConsulted[key]
		delete(p.QueuedWiden.LastConsulted, key)
		p.QueuedWiden.mu.Unlock()
	}
	if req.Widen || stale || len(notes) == 0 {
		// The widen NEVER runs inside the read — not the staleness
		// one (already escaped), and not the explicit reopen flag
		// either. The flag's inline path was the last violation of
		// the reads-never-network doctrine (the 13:4x live run: the
		// tag slice's every fresh-controller open sent widen:true,
		// the read then waited out its own relay fetch — dials
		// bounded only by the AnswerBudget — plus the ingest of the
		// fetch's whole batch, ON the single connection; the gaming
		// slice's posts were held and the slice still showed
		// nothing, the read burned its ladder behind its own
		// widen). AfterFunc(0) hands the job to the queue worker:
		// the read answers from local data inside its ladder, the
		// fetched posts land through the throttled signal, and the
		// feed's quiet re-read fills the screen. The cooldown keeps
		// the reopen gesture's cadence honest (the staleness gate
		// would skip it; the flag is what forces the ask).
		time.AfterFunc(0, func() { p.queueWiden(tagSet) })
	}
	// Re-read after the fetch: ingested notes land in storage, so the
	// feed below is one query over the merged local+ingested set, not a
	// splice of two result lists assembled by hand.
	if len(consulted) > 0 {
		if observed, err = p.notesByTagSet(ctx, tagSet, req.MatchAll, exclude); err != nil {
			return FeedResponse{}, err
		}
		hidden.add(observed)
		notes = observed.Notes
	}
	// The label-applied union (feature-gap ticket 04): held posts
	// carrying a standing annotation:tag/<member> label join the
	// literal note_tags rows, so an applied tag acts as any other tag —
	// its slice, its counts and its pagination all include what the
	// label put there. Dedupe by id against the literal read; the union
	// rides the same cursor, detach, order and cap as everything else.
	if p.annotationTags != nil && len(tagSet) > 0 {
		labeled, err := p.annotationTags.HeldNotesWithAnnotationTags(ctx, tagSet)
		if err != nil {
			return FeedResponse{}, fmt.Errorf("post: annotation tag union: %w", err)
		}
		seenNotes := make(map[string]struct{}, len(notes))
		for _, n := range notes {
			seenNotes[n.ID] = struct{}{}
		}
		for _, n := range labeled {
			if _, dup := seenNotes[n.ID]; dup {
				continue
			}
			seenNotes[n.ID] = struct{}{}
			notes = append(notes, n)
		}
	}
	// The older-page cursor (the tag feed's pagination, the Shelf
	// read's own contract): rows at or past the boundary leave this
	// page, the same client-side cut the author branch applies to its
	// fetched set. The tag read is unbounded by shape, so the cut is
	// client-side here the way it is there; the page bound itself stays
	// capFeed's.
	if req.Before != nil && req.Before.EventID == "" {
		return FeedResponse{}, fmt.Errorf("post: older-page cursor requires an event ID")
	}
	// The scroll's history fill (the session-budget's other half, the
	// 16:0x live run: a thin tag loaded its widen batch, one scroll,
	// then stopped — the widen cooldown is the STALENESS cadence and
	// has no re-queue for the older page the reader just asked for).
	// A load-more read re-enqueues the fetch past its own cursor, off
	// the read path like every widen: the cooldown still serializes
	// the worker, the breath still paces the saves, and the next page
	// lands through the same throttled signal. Per (tag, cursor): a
	// slow scroller gets each page, a fast one waits out one fetch.
	if req.Before != nil && len(tagSet) > 0 {
		key := tagSet[0] + "|" + req.Before.EventID
		if p.QueuedWiden != nil {
			p.QueuedWiden.mu.Lock()
			fresh := time.Since(p.QueuedWiden.LastDone["hist:"+key]) > queuedWidenCooldown
			p.QueuedWiden.mu.Unlock()
			if fresh {
				time.AfterFunc(0, func() {
					if p.QueuedWiden == nil {
						return
					}
					p.QueuedWiden.mu.Lock()
					if p.QueuedWiden.LastDone == nil {
						p.QueuedWiden.LastDone = make(map[string]time.Time)
					}
					p.QueuedWiden.LastDone["hist:"+key] = time.Now()
					p.QueuedWiden.mu.Unlock()
					p.queueWiden(tagSet)
				})
			}
		}
	}
	notes = cutBeforeCursor(notes, req.Before)
	// The off-topic detach (wayfinder ticket 02): an applied-tier
	// off-topic/<tag> label removes the post from this tag's feed at
	// read time — the post keeps existing, keeps its stored tags, stays
	// in every other feed; only this tag's assembly skips it. Noop in an
	// engine without moderation or with the effects kill-switch off.
	// A tag set respects the set's own matching mode: all-of detaches
	// on any member revoked (the note's whole membership is the match),
	// any-of keeps the note as long as one member it matched still
	// stands (detaching #a must not evict the note from #b's slice too).
	expandedTagSet, err := p.expandAcceptedTagSet(ctx, tagSet)
	if err != nil {
		return FeedResponse{}, err
	}
	notes, blurred, verdictHidden := p.detachOffTopicSet(ctx, notes, expandedTagSet, req.MatchAll)
	hidden.addVerdicts(verdictHidden)
	// ADR 0032's blend rides the same seam, but only on the default
	// (recency) path: a Rank request asks the builder for the composed
	// experience, whose own window/pool/quota ordering is the point —
	// the two rankings never stack. Then the read filter (ADR 0031),
	// one call covering both the composed and the recency tag paths:
	// the pool the builder composes over is already read-filtered, and
	// the fallback's re-admitted posts carry the Read flag through
	// either cap.
	if req.Rank == nil {
		notes = p.orderFeed(ctx, notes)
		// The anti-astroturf spread on the recency path too: the wall
		// yields a slot to a distinct voice before it fills the page
		// (the composed path's builder carries the same spread).
		notes = spreadByCampaign(notes)
	}
	notes, readSet, resurfaced := p.readPass(ctx, notes, req.Limit, req.IncludeRead)
	if req.Rank != nil {
		page, err := p.composedFeed(ctx, notes, *req.Rank, expandedTagSet, nil, req.Before, req.Limit)
		if err != nil {
			return FeedResponse{}, err
		}
		engaged, err := p.attachEngagement(ctx, page.notes)
		if err != nil {
			return FeedResponse{}, err
		}
		markBlurred(engaged, blurred)
		stampRead(engaged, readSet)
		stampResurfaced(engaged, resurfaced)
		if consulted == nil {
			consulted = []string{} // wire shape: always a JSON array
		}
		return FeedResponse{Posts: engaged, ConsultedRelays: consulted, Hidden: hidden.response(),
			HasMore: page.hasMore, NextCursor: page.cursor, Ask: page.ask}, nil
	}
	// The page bound and its cursor (the Shelf read's own shape): one
	// row past the page says another held page exists, and the last
	// row of THIS page is the next read's lower bound. The composed
	// (Rank) path above returns without them — pagination through a
	// composed pool is its own design, and a client that sees no
	// hasMore falls back to the network ask it always did.
	notes, hasMore, nextCursor := capAndCursor(notes, req.Limit)
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return FeedResponse{}, err
	}
	markBlurred(engaged, blurred)
	stampRead(engaged, readSet)
	stampResurfaced(engaged, resurfaced)
	if consulted == nil {
		consulted = []string{} // wire shape: always a JSON array
	}
	return FeedResponse{
		Posts: engaged, ConsultedRelays: consulted, Hidden: hidden.response(),
		HasMore: hasMore, NextCursor: nextCursor,
	}, nil
}

// handleMarkRead records full-view impressions (ADR 0031): the ids of
// posts the client actually rendered. An empty id list is a no-op —
// impressions are explicit lists, unlike notification.markRead's
// empty-means-all (clearing a badge and reporting what was seen are
// different acts). Unknown ids are the repository's accepted shape
// (the table deliberately carries no FK to notes).
func (p *Post) handleMarkRead(ctx context.Context, req MarkReadRequest) (MarkReadResponse, error) {
	if len(req.PostIDs) == 0 {
		return MarkReadResponse{Marked: 0}, nil
	}
	if p.reads == nil {
		return MarkReadResponse{}, fmt.Errorf("post: no store configured")
	}
	marked, err := p.reads.MarkRead(ctx, req.PostIDs)
	if err != nil {
		return MarkReadResponse{}, err
	}
	return MarkReadResponse{Marked: marked}, nil
}

// noteEffects resolves one note's per-viewer moderation verdict,
// preferring the full FeedEffects seam and falling back to the legacy
// detach-only seam — an engine whose moderation answers both never
// pays for two weighted passes over the same labels, and an engine
// with neither gets the zero verdict (every feed renders as before).
//
// feedVerdicts is the shared plumbing behind detachOffTopic and
// detachOffTopicSet: the kill-switch guard, one media-verdict batch,
// and the exclusion batch seam (ticket 16's M8: one rehydrate + one
// exclusion load per page when the engine answers the batch). The two
// callers keep their own detachment decision loops — single-tag
// resolves the alias group (one logical tag: any member revoked
// evicts), the set mode re-derives what each note actually carries
// (all-of vs any-of arithmetic) — but the per-note hidden/blur/
// detached lookup was copy-pasted between them, and this is the seam
// where drift actually bit.
type feedVerdicts struct {
	p             *Post
	mediaSpam     map[string]bool
	mediaDetached map[string]map[string]bool
	hiddenByID    map[string]bool
	blurredByID   map[string]bool
	detachedByID  map[string]map[string]bool
}

// loadFeedVerdicts returns nil when the effects seams are all absent
// (the kill-switch posture) or the page is empty — the callers treat
// nil as "nothing to detach, keep everything". Callers drop frozen
// authors themselves: the single-tag path must resolve its alias
// group AFTER the drop, and the set path's guard is on tagSet length
// rather than note count.
func (p *Post) loadFeedVerdicts(ctx context.Context, notes []network.Note) *feedVerdicts {
	if (p.effects == nil && p.detacher == nil && p.mediaEffects == nil) || len(notes) == 0 {
		return nil
	}
	mediaSpam, mediaDetached := p.mediaTagVerdicts(ctx, notes)
	ids := make([]string, 0, len(notes))
	for _, n := range notes {
		ids = append(ids, n.ID)
	}
	v := &feedVerdicts{p: p, mediaSpam: mediaSpam, mediaDetached: mediaDetached}
	if p.effectsBatch != nil {
		v.hiddenByID, v.blurredByID, v.detachedByID = p.effectsBatch.FeedEffectsBatch(ctx, ids)
	}
	return v
}

// lookup resolves one note's hidden/blur/detached through the batch
// when the engine answered it, falling back to the per-note call.
func (v *feedVerdicts) lookup(ctx context.Context, n network.Note) (hidden, blur bool, detached map[string]bool) {
	if v.hiddenByID != nil {
		return v.hiddenByID[n.ID], v.blurredByID[n.ID], v.detachedByID[n.ID]
	}
	return v.p.noteEffects(ctx, n.ID)
}

func (p *Post) noteEffects(ctx context.Context, id string) (hidden, blurred bool, detached map[string]bool) {
	if p.effects != nil {
		return p.effects.FeedEffects(ctx, id)
	}
	if p.detacher != nil {
		return false, false, p.detacher.DetachedTags(ctx, id)
	}
	return false, false, nil
}

// mediaTagVerdicts answers empty maps without a provider or an input page, so
// media exclusion composes with noteEffects without a second nil branch at
// every loop. Moderation performs one hash batch per invocation.
func (p *Post) mediaTagVerdicts(ctx context.Context, notes []network.Note) (map[string]bool, map[string]map[string]bool) {
	if p.mediaEffects == nil || len(notes) == 0 {
		return nil, nil
	}
	return p.mediaEffects.MediaTagEffects(ctx, notes)
}

// dropFrozenAuthors removes the notes of authors this viewer holds a
// compromise alarm about (ADR 0041) — the reach half of a quarantine whose
// other half is rating's frozen vouching weight. It runs before the per-note
// effect pass and before every cap, so a flagged author spends no visible slot
// either; the notes themselves are untouched, and every other viewer's feed
// carries them, because the alarm is a label in this viewer's store and not a
// bit on the wire.
//
// One batched call per pass rather than one per note: the verdict follows the
// author, so a page of hundreds of notes asks once per distinct author. An
// engine without moderation, or whose moderation answers only the post-shaped
// leg, gets the notes back whole (the same optional-by-design degrade as every
// other seam here); the effects kill-switch is moderation's to apply and it
// answers empty, which falls out as "show everything".
func (p *Post) dropFrozenAuthors(ctx context.Context, notes []network.Note) []network.Note {
	if p.authors == nil || len(notes) == 0 {
		return notes
	}
	seen := make(map[string]bool, len(notes))
	authors := make([]string, 0, 16)
	for _, n := range notes {
		if pk := n.Author.Node.Pubkey; pk != "" && !seen[pk] {
			seen[pk] = true
			authors = append(authors, pk)
		}
	}
	frozen := p.authors.FeedAuthorsHidden(ctx, authors)
	// The person-flag leg rides the same pass (the owner's "flag that
	// blocks users for people who agree with the flag"): moderation's
	// trust-weighted person verdict, batched on the same author list —
	// two reasons to drop an author, one seam, one pass.
	flagBlocked := p.authors.FeedAuthorsFlagBlocked(ctx, authors)
	if len(frozen) == 0 && len(flagBlocked) == 0 {
		return notes
	}
	out := notes[:0]
	for _, n := range notes {
		if frozen[n.Author.Node.Pubkey] || flagBlocked[n.Author.Node.Pubkey] {
			continue
		}
		out = append(out, n)
	}
	return out
}

// markBlurred stamps the cards of the blurred ids with the render flag,
// after engagement attachment turned the kept notes into wire cards.
func markBlurred(posts []PostWithEngagement, blurred map[string]bool) {
	for i := range posts {
		if blurred[posts[i].Note.ID] {
			posts[i].Blurred = true
		}
	}
}

// stampRead marks the cards of already-read ids with the seen flag
// (ADR 0031), after engagement attachment — the fallback's honesty
// device: a post that returned only because the unread pool ran short
// is visibly a re-run, not new content.
func stampRead(posts []PostWithEngagement, readSet map[string]bool) {
	if readSet == nil {
		return
	}
	for i := range posts {
		if readSet[posts[i].Note.ID] {
			posts[i].Read = true
		}
	}
}

// stampResurfaced marks the cards of posts that came back because
// their discussion moved on (ADR 0032) — a re-run WITH something new
// to show, how many new comments on the card so the UI (and the sim's
// viewport) can say so.
func stampResurfaced(posts []PostWithEngagement, resurfaced map[string]int) {
	if resurfaced == nil {
		return
	}
	for i := range posts {
		if n, ok := resurfaced[posts[i].Note.ID]; ok {
			posts[i].Resurfaced = true
			posts[i].NewComments = n
		}
	}
}

// moderateUntagged is the per-viewer effect pass for the feeds that
// carry no tag semantics — the "All" list, the discovery sample, the
// follow feed without a tag filter: hide verdicts drop the note before
// the cap (a hidden post must not spend a visible slot — that absence,
// per viewer, is reach decay happening), blur verdicts pass through
// flagged. Detach needs a tag to revoke and is meaningless here.
// The third return lists the ids an applied-tier verdict dropped from
// this pass — transparency ticket 12's feed-hidden verdict count, so a
// trust-applied hide is counted like every other hiding action instead
// of vanishing silently.
func (p *Post) moderateUntagged(ctx context.Context, notes []network.Note) ([]network.Note, map[string]bool, []string) {
	blurred := map[string]bool{}
	verdictHidden := []string{}
	// The author leg first, and deliberately before the guard: an engine whose
	// moderation answers the quarantine but not the per-post verdict still
	// honours the alarms it holds.
	notes = p.dropFrozenAuthors(ctx, notes)
	if p.effects == nil || len(notes) == 0 {
		return notes, blurred, verdictHidden
	}
	// The batched read (the sweep's performance H2, ticket 07): the
	// untagged feeds — "All" and Discovery — paid one full moderation
	// read (a WoT rehydrate plus an exclusion load) per note, the same
	// shape the tag feeds' detachOffTopic already routes through
	// FeedEffectsBatch. One batched read per page replaces the per-note
	// walk; the per-note fallback stays for an effects receiver without
	// the batch seam.
	if p.effectsBatch != nil {
		ids := make([]string, 0, len(notes))
		for _, n := range notes {
			ids = append(ids, n.ID)
		}
		hiddenByID, blurredByID, _ := p.effectsBatch.FeedEffectsBatch(ctx, ids)
		out := notes[:0]
		for _, n := range notes {
			hidden := hiddenByID != nil && hiddenByID[n.ID]
			blur := blurredByID != nil && blurredByID[n.ID]
			if hidden {
				verdictHidden = append(verdictHidden, n.ID)
				continue
			}
			if blur {
				blurred[n.ID] = true
			}
			out = append(out, n)
		}
		return out, blurred, verdictHidden
	}
	out := notes[:0]
	for _, n := range notes {
		hidden, blur, _ := p.effects.FeedEffects(ctx, n.ID)
		if hidden {
			verdictHidden = append(verdictHidden, n.ID)
			continue
		}
		if blur {
			blurred[n.ID] = true
		}
		out = append(out, n)
	}
	return out, blurred, verdictHidden
}

// detachOffTopic is the single-tag feed's per-viewer pass: hide drops,
// blur flags, and an applied-tier off-topic/<tag> label detaches the
// feed's own tag — the post keeps existing, keeps its stored tags,
// stays in every other feed; only this tag's assembly skips it. Noop
// in an engine without moderation or with the effects kill-switch off.
// One verdict call per note (the no-IN-list idiom the detach seam
// established) — a tag feed is capped small by construction.
func (p *Post) detachOffTopic(ctx context.Context, notes []network.Note, tag string) ([]network.Note, map[string]bool, []string) {
	blurred := map[string]bool{}
	verdictHidden := []string{}
	notes = p.dropFrozenAuthors(ctx, notes) // author leg, ahead of the guard
	v := p.loadFeedVerdicts(ctx, notes)
	if v == nil {
		return notes, blurred, verdictHidden
	}
	group := []string{tag}
	if tag != "" {
		if resolved, err := p.acceptedAliases(ctx, tag); err == nil {
			group = resolved
		}
	}
	out := notes[:0]
	for _, n := range notes {
		hidden, blur, detached := v.lookup(ctx, n)
		if hidden || v.mediaSpam[n.ID] {
			if hidden {
				verdictHidden = append(verdictHidden, n.ID)
			}
			continue
		}
		detachedFromFeed := false
		for _, member := range group {
			detachedFromFeed = detachedFromFeed || detached[member] || v.mediaDetached[n.ID][member]
		}
		if tag != "" && detachedFromFeed {
			continue
		}
		if blur {
			blurred[n.ID] = true
		}
		out = append(out, n)
	}
	return out, blurred, verdictHidden
}

// detachOffTopicSet is detachOffTopic for a tag set, respecting the
// set's matching mode: all-of drops a note when any member's
// membership was revoked (the whole-membership match is what put it
// in the feed); any-of keeps the note while at least one member it
// actually carries still stands — evicting a note from #b's slice
// because #a was detached would let one off-topic verdict spill into
// every other member's feed, the exact spillover the single-tag rule
// ("only this tag's assembly skips it") exists to prevent. Hide and
// blur apply regardless of the tag arithmetic: a hidden note matched
// no member worth listing.
func (p *Post) detachOffTopicSet(ctx context.Context, notes []network.Note, tagSet []string, matchAll bool) ([]network.Note, map[string]bool, []string) {
	blurred := map[string]bool{}
	verdictHidden := []string{}
	notes = p.dropFrozenAuthors(ctx, notes) // author leg, ahead of the guard
	if len(tagSet) == 0 {
		return notes, blurred, verdictHidden
	}
	v := p.loadFeedVerdicts(ctx, notes)
	if v == nil {
		return notes, blurred, verdictHidden
	}
	out := notes[:0]
	for _, n := range notes {
		hidden, blur, detached := v.lookup(ctx, n)
		if hidden || v.mediaSpam[n.ID] {
			if hidden {
				verdictHidden = append(verdictHidden, n.ID)
			}
			continue
		}
		// The members this note actually carries (an any-of match may
		// ride on a subset of the set), compared normalized — the
		// exclude filter's own rule.
		carried := make(map[string]struct{})
		for _, t := range n.Tags {
			t = normalizeTag(t)
			for _, tag := range tagSet {
				if t == tag {
					carried[tag] = struct{}{}
				}
			}
		}
		if len(carried) == 0 {
			// The note matched through no carried member at all (an
			// empty tag set never reaches here; defensive): keep it.
			if blur {
				blurred[n.ID] = true
			}
			out = append(out, n)
			continue
		}
		revoked := 0
		for tag := range carried {
			if detached[tag] || v.mediaDetached[n.ID][tag] {
				revoked++
			}
		}
		if matchAll {
			if revoked > 0 {
				continue // all-of: one revoked member breaks the match
			}
		} else if revoked >= len(carried) {
			continue // any-of: every carried member revoked, nothing left to match on
		}
		if blur {
			blurred[n.ID] = true
		}
		out = append(out, n)
	}
	return out, blurred, verdictHidden
}

// notesByTagSet assembles the tag-set feed: any-of unions each
// member's ListByTag result (the day-one one-tag case is exactly the
// old ListByTag call); all-of keeps only notes matching EVERY
// member. Exclusions drop any note carrying an excluded tag
// (normalized comparison, the matcher's own rule), applied after
// matching. The result is newest-first — every member's list is
// newest-first and the merged set is re-sorted here, because a union
// of separately-sorted lists is not sorted.
func (p *Post) notesByTagSet(ctx context.Context, tagSet []string, matchAll bool, exclude map[string]struct{}) (repository.ObservedNotes, error) {
	var observed repository.ObservedNotes
	seenVisible := map[string]struct{}{}
	seenMuted := map[string]struct{}{}
	counts := map[string]int{}
	merge := func(notes []network.Note, dst *[]network.Note, seen map[string]struct{}) {
		for _, n := range notes {
			// Count before the dedupe: all-of needs one count per member,
			// and a note carrying two set members appears in both reads.
			counts[n.ID]++
			if _, dup := seen[n.ID]; dup {
				continue
			}
			seen[n.ID] = struct{}{}
			*dst = append(*dst, n)
		}
	}
	for _, tag := range tagSet {
		group, err := p.acceptedAliases(ctx, tag)
		if err != nil {
			return repository.ObservedNotes{}, err
		}
		// One requested tag contributes at most one all-of match even when a
		// post carries several accepted spellings. Union members per concept;
		// deduplicate event ids globally while retaining original tags.
		groupVisible, groupMuted := map[string]network.Note{}, map[string]network.Note{}
		for _, member := range group {
			matched, err := p.listByTagObserved(ctx, member, Kind)
			if err != nil {
				return repository.ObservedNotes{}, err
			}
			for _, n := range matched.Notes {
				groupVisible[n.ID] = n
			}
			for _, n := range matched.MutedNotes {
				groupMuted[n.ID] = n
			}
		}
		visible := make([]network.Note, 0, len(groupVisible))
		for _, n := range groupVisible {
			visible = append(visible, n)
		}
		muted := make([]network.Note, 0, len(groupMuted))
		for _, n := range groupMuted {
			muted = append(muted, n)
		}
		merge(visible, &observed.Notes, seenVisible)
		merge(muted, &observed.MutedNotes, seenMuted)
	}
	filter := func(notes []network.Note) []network.Note {
		out := notes[:0]
		for _, n := range notes {
			if matchAll && counts[n.ID] != len(tagSet) {
				continue
			}
			dropped := false
			for _, t := range n.Tags {
				if _, bad := exclude[normalizeTag(t)]; bad {
					dropped = true
					break
				}
			}
			if !dropped {
				out = append(out, n)
			}
		}
		return out
	}
	// Hidden evidence goes through exactly the same feed predicates as
	// visible rows: a mute on a subset member is not an all-of match, and
	// an excluded note is not hidden by this query at all.
	observed.Notes = filter(observed.Notes)
	observed.MutedNotes = filter(observed.MutedNotes)
	// The cursor contract (FeedCursor): timestamp descending, then event
	// ID descending — without the ID tiebreak a same-second cohort can
	// skip or duplicate rows across pages. Same comparator the author
	// and object feeds use.
	sort.Slice(observed.Notes, func(i, j int) bool {
		if observed.Notes[i].Timestamp.Equal(observed.Notes[j].Timestamp) {
			return observed.Notes[i].ID > observed.Notes[j].ID
		}
		return observed.Notes[i].Timestamp.After(observed.Notes[j].Timestamp)
	})
	return observed, nil
}

// notesByObjectSet assembles the object feed slice (the objects
// feature, .scratch/objects/spec.md): any-of union of each object's
// ListByObjectObserved result, deduplicated by event id, newest first.
// A blocked object contributes nothing — the block verdict's teeth are
// the census strike and this empty slice, and its posts stay governed
// by their own post-level verdicts.
func (p *Post) notesByObjectSet(ctx context.Context, objects []repository.ObjectRef) (repository.ObservedNotes, error) {
	deduped := make([]repository.ObjectRef, 0, len(objects))
	seenRefs := make(map[repository.ObjectRef]struct{}, len(objects))
	for _, obj := range objects {
		ref := repository.ObjectRef{Kind: obj.Kind, Value: strings.TrimSpace(obj.Value)}
		if !ref.Valid() {
			return repository.ObservedNotes{}, fmt.Errorf("post: object slice: kind must be url or sha256 with a non-empty value")
		}
		if _, dup := seenRefs[ref]; dup {
			continue
		}
		seenRefs[ref] = struct{}{}
		deduped = append(deduped, ref)
	}
	// The block verdict's teeth live in ListByObjectObserved itself (the
	// census flags the row, the slice read empties) — one enforcement
	// point, so this union needs no second opinion.
	var observed repository.ObservedNotes
	seenNotes := map[string]struct{}{}
	merge := func(notes []network.Note, dst *[]network.Note) {
		for _, n := range notes {
			if _, dup := seenNotes[n.ID]; dup {
				continue
			}
			seenNotes[n.ID] = struct{}{}
			*dst = append(*dst, n)
		}
	}
	for _, ref := range deduped {
		matched, err := p.notes.ListByObjectObserved(ctx, Kind, ref)
		if err != nil {
			return repository.ObservedNotes{}, fmt.Errorf("post: object slice %s %q: %w", ref.Kind, ref.Value, err)
		}
		merge(matched.Notes, &observed.Notes)
		merge(matched.MutedNotes, &observed.MutedNotes)
	}
	sort.Slice(observed.Notes, func(i, j int) bool {
		if observed.Notes[i].Timestamp.Equal(observed.Notes[j].Timestamp) {
			return observed.Notes[i].ID > observed.Notes[j].ID
		}
		return observed.Notes[i].Timestamp.After(observed.Notes[j].Timestamp)
	})
	return observed, nil
}

// moderateObjectSlice is the object feed's per-viewer pass: the
// frozen-author and per-post effect legs every untagged feed runs,
// plus the media verdicts the tag paths apply — an image object's
// slice is exactly where a hash's spam verdict must bite. The trust
// system itself stays untouched (the objects spec's Q4); these are the
// post-level verdicts the feeds already run.
func (p *Post) moderateObjectSlice(ctx context.Context, notes []network.Note) ([]network.Note, map[string]bool, []string) {
	notes, blurred, verdictHidden := p.moderateUntagged(ctx, notes)
	if p.mediaEffects == nil || len(notes) == 0 {
		return notes, blurred, verdictHidden
	}
	mediaSpam, _ := p.mediaTagVerdicts(ctx, notes)
	out := notes[:0]
	for _, n := range notes {
		if mediaSpam[n.ID] {
			verdictHidden = append(verdictHidden, n.ID)
			continue
		}
		out = append(out, n)
	}
	return out, blurred, verdictHidden
}

// DiscoveryFeedRequest asks for the bounded cold-start sample
// (implicit-endorsement spec Q20): stranger kind:1 posts the discovery
// sub has sampled into the ring, newest first. The same Limit contract
// as FeedRequest — omitted or non-positive means one default page, the
// hard ceiling above applies — because the ring is capped at ~150
// rows but the payload still crosses the FFI boundary as one JSON
// document and the spec's "bounded chunks" rule is the same one.
//
// Offset pages through the ring for the feed's scroll (the user's
// report: "when I scroll down it's not updated with new posts"): the
// ring keeps growing in the background while the tab is open, and a
// head-only limit meant the scroll could never reach past the first
// page. Offset is applied to the newest-first list, so offset 0 is
// the head page a fresh fetch returns and a growing offset walks the
// ring toward older posts.
type DiscoveryFeedRequest struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// handleDiscoveryFeed is the discovery tab's read: the ring, newest
// first, enriched with exactly the engagement readouts an ordinary
// feed card carries (spec Q22 — discovery posts live in the notes
// table, so the compass aggregates and repost counts the card renders
// work identically; a stranger may already be rated by friends through
// the global ratings sub). No local-feed exclusion applies here:
// exclusion is the ordinary feeds' rule (Q21), and this op is the one
// place the sample is meant to surface.
func (p *Post) handleDiscoveryFeed(ctx context.Context, req DiscoveryFeedRequest) (FeedResponse, error) {
	hidden, err := p.newFeedHidden(ctx, nil)
	if err != nil {
		return FeedResponse{}, err
	}
	observed, err := p.listDiscoveryNotesObserved(ctx)
	if err != nil {
		return FeedResponse{}, err
	}
	hidden.add(observed)
	notes := observed.Notes
	// Offset before the cap: capFeed bounds the payload, the offset is
	// the scroll cursor. A negative or past-the-end offset yields the
	// empty page the frontend reads as "no more to load".
	if req.Offset > 0 {
		if req.Offset >= len(notes) {
			notes = nil
		} else {
			notes = notes[req.Offset:]
		}
	}
	// The per-viewer effect pass, same rule as the All feed (ADR 0030):
	// "no local-feed exclusion" is the stranger-surfacing rule, not a
	// moderation exemption — a flag this viewer honors hides the post
	// from discovery for them too.
	notes, blurred, verdictHidden := p.moderateUntagged(ctx, notes)
	hidden.addVerdicts(verdictHidden)
	notes = capFeed(notes, req.Limit)
	engaged, err := p.attachEngagement(ctx, notes)
	if err != nil {
		return FeedResponse{}, err
	}
	markBlurred(engaged, blurred)
	return FeedResponse{Posts: engaged, ConsultedRelays: []string{}, Hidden: hidden.response()}, nil
}

// widenThinTagFeed is ticket 20's routing half: a tag feed that came back
// empty locally asks the relays adopted from trusted peers' kind:30002
// signals (ticket 10's discovered surface, consulted via the relayhost's
// ConnectionManager whose Rendezvous planner unions them into every
// tag-scoped read) for the tag's posts, and ingests whatever comes back
// through the module's own event→note conversion — the same one the
// subscription path uses, so a fetched post lands exactly where a
// subscribed one would.
//
// Best-effort by design: a fetch that fails entirely returns the relays
// it *tried* (the routing decision is the observable, not the outcome)
// and leaves the feed as local storage holds it — this ticket can never
// make a feed worse than the status quo, only wider. Nothing happens
// without a host-registered ConnectionManager; a tag nobody signalled
// about falls back to the bootstrap seeds (the user's call: "unknown
// users should have benefit of the doubt" — a freshly pinned tag with
// no peer signals must still ask the network, not stay empty until
// someone you know posts under it).
// sharedWot answers the module's cached trust engine through the
// package-level shared cache (ticket 16): one rehydrate per
// (trust-write epoch, UTC day), the same mechanism every other module
// runs. A failed load answers nil — the neutral-trust fallback —
// without caching the failure.
func (p *Post) sharedWot(ctx context.Context) *wot.WoTEngine {
	if p.wotStore == nil {
		return nil
	}
	engine, err := p.wotShared.Get(ctx, p.wotStore)
	if err != nil {
		return nil
	}
	return engine
}

// WidenForTest drives the widen entry point synchronously. Test-only:
// the queue's contract tests pin the widen's behavior (the relays it
// consults, the merge into the next read); production widen arrives
// through the queue, and reads never call this.
func (p *Post) ResetWotCacheForTest() {
	p.wotShared.Invalidate()
}

// WidenForTest drives the widen entry point synchronously. Test-only:
// the queue's contract tests pin the widen's behavior (the relays it
// consults, the merge into the next read); production widen arrives
// through the queue, and reads never call this.
func (p *Post) WidenForTest(tag string) ([]string, error) {
	return p.widenThinLiteralTagFeed(context.Background(), tag, nil, true)
}

// tagStalenessWiden is how old the newest local note of a tag feed can
// be before a read widens to the network again: the thin-feed gate is
// staleness, not emptiness, so a cold tag's feed keeps moving past its
// first capped fetch instead of freezing at it.
const tagStalenessWiden = 15 * time.Minute

// QueuedWidenState is the staleness widen's background task (the
// priority doctrine: reads never network). One worker widens queued
// sets on its own cadence — each fetch bounded, its save loop yielding
// to foreground ops — and fires the throttled post.ingested signal on
// completion so the feed's quiet re-read fills the screen.
//
//	LastDone — per-tag completion stamp, the re-enqueue cooldown: a
//	           relay outage would otherwise requeue the same stale set
//	           every read and burn the budget against dead relays in a
//	           loop; after a completed widen the tag cools down before
//	           it may widen again (the staleness gate still applies on
//	           top of this).
type QueuedWidenState struct {
	mu       sync.Mutex
	Pending  map[string][]WidenJob
	Inflight map[string]bool
	LastDone map[string]time.Time
	worker   bool
	// LastConsulted holds, per set key, the relays the completed widen
	// consulted: the read that enqueued has already answered WITHOUT
	// the report (its answer predates the fetch), so the NEXT read of
	// the same set picks the report up and carries it to the UI — the
	// routing observable stays faithful to what was asked, one read
	// late. Cleared by the reading read.
	LastConsulted map[string][]string
}

// WidenJob is one queued task: a tag set (the home feed's union) or an
// author set (a stale shelf/profile), exactly as the read measured it.
type WidenJob struct {
	Tags    []string
	Authors []string
	// Consulted is the relay report the enqueueing read's planner
	// computed for this widen (plannedRelayIDs / consultedRelayIDs at
	// enqueue time). The completed widen stores it back under the
	// job's key, and the re-reading read carries it — the routing
	// observable stays faithful without a second Plan round.
	Consulted []string
}

// queuedWidenCooldown is how long a completed widen keeps its tags
// from re-enqueueing. Long enough that an outage cannot burn the
// budget in a tight loop; short enough that a feed whose relays start
// answering widens within a couple of reads.
const queuedWidenCooldown = 5 * time.Minute

// queuedWidenFetchBound caps one queued job's whole widen: the relay
// set's AnswerBudget covers the fan-in, this bounds the job (a dead
// plan must not hold the queue slot forever).
const queuedWidenFetchBound = 30 * time.Second

func (p *Post) queueWiden(tagSet []string) {
	p.enqueueWiden(WidenJob{Tags: tagSet})
}

// queueWidenForce enqueues past the per-tag cooldown: the caller's
// gate is the event that asked (a fresh subscription, an explicit
// reopen), not the staleness clock. The worker's own serialization —
// one job at a time, every fetch budgeted — is unchanged.
func (p *Post) queueWidenForce(tagSet []string) {
	p.enqueueWidenForce(WidenJob{Tags: tagSet})
}

// enqueueWidenForce is enqueueWiden without the cooldown gate; the
// in-flight dedup stays (two forces for the same set collapse).
func (p *Post) enqueueWidenForce(job WidenJob) {
	if p.QueuedWiden == nil || p.conn == nil {
		return
	}
	p.QueuedWiden.mu.Lock()
	key := WidenKey(job)
	if p.QueuedWiden.Inflight[key] {
		p.QueuedWiden.mu.Unlock()
		return
	}
	if p.QueuedWiden.Pending == nil {
		p.QueuedWiden.Pending = make(map[string][]WidenJob)
	}
	p.QueuedWiden.Pending[key] = append(p.QueuedWiden.Pending[key], job)
	p.QueuedWiden.mu.Unlock()
	p.drainQueuedWiden()
}

func (p *Post) queueWidenAuthors(authors []string, tag string) {
	// Sorted: the re-reading lookup builds its key from the same list
	// sorted, so the report's key matches the job's. The consulted
	// report is the planner's own plan for the author widen (the same
	// filter the worker will run).
	sorted := append([]string(nil), authors...)
	sort.Strings(sorted)
	authorSet := make(map[string]struct{}, len(sorted))
	for _, a := range sorted {
		authorSet[a] = struct{}{}
	}
	plan := plannedRelayIDsFor(p, network.Filter{
		Authors:             sorted,
		Kinds:               []int{Kind},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
	})
	p.enqueueWiden(WidenJob{Authors: sorted, Tags: []string{tag}, Consulted: plan})
}

// plannedRelayIDsFor is plannedRelayIDs without the receiver's state
// assumptions — the enqueueing read's report of what its planner would
// have dialed.
func plannedRelayIDsFor(p *Post, filter network.Filter) []string {
	out := []string{}
	if p.view == nil || p.conn == nil {
		return out
	}
	for _, ep := range p.conn.Plan(filter) {
		out = append(out, ep.Relay.ID)
	}
	return out
}

// enqueueWiden records the job and starts the worker. The cooldown
// check is per-tag: any member still cooling blocks the whole job (the
// union read re-fires for it in seconds — after the cooldown — and the
// staleness gate is what keeps the cadence honest).
func (p *Post) enqueueWiden(job WidenJob) {
	if p.QueuedWiden == nil || p.conn == nil {
		return
	}
	now := time.Now()
	p.QueuedWiden.mu.Lock()
	for _, tag := range job.Tags {
		if d, ok := p.QueuedWiden.LastDone[tag]; ok && now.Sub(d) < queuedWidenCooldown {
			p.QueuedWiden.mu.Unlock()
			return
		}
	}
	key := WidenKey(job)
	if p.QueuedWiden.Inflight[key] {
		p.QueuedWiden.mu.Unlock()
		return
	}
	if p.QueuedWiden.Pending == nil {
		p.QueuedWiden.Pending = make(map[string][]WidenJob)
	}
	p.QueuedWiden.Pending[key] = append(p.QueuedWiden.Pending[key], job)
	p.QueuedWiden.mu.Unlock()
	p.drainQueuedWiden()
}

func WidenKey(job WidenJob) string {
	return strings.Join(job.Tags, "\x00") + "|" + strings.Join(job.Authors, "\x00")
}

// drainQueuedWiden starts the single worker if none is running. One
// worker: the total concurrent network asks stays at one, the save
// burst it drives never overlaps another widen's, and the pool's
// connection sees the bursts serially.
func (p *Post) drainQueuedWiden() {
	p.QueuedWiden.mu.Lock()
	if len(p.QueuedWiden.Pending) == 0 || p.QueuedWiden.worker {
		p.QueuedWiden.mu.Unlock()
		return
	}
	var key string
	var job WidenJob
	for k, jobs := range p.QueuedWiden.Pending {
		key, job = k, jobs[len(jobs)-1]
		break
	}
	delete(p.QueuedWiden.Pending, key)
	p.QueuedWiden.Inflight[key] = true
	p.QueuedWiden.worker = true
	p.QueuedWiden.mu.Unlock()

	go func() {
		failed := false
		defer func() {
			p.QueuedWiden.mu.Lock()
			delete(p.QueuedWiden.Inflight, key)
			p.QueuedWiden.worker = false
			// The cooldown stamp only for COMPLETED jobs: a failed
			// widen's tags stay eligible for the next enqueue
			// immediately (see the failure mark in the loop below).
			if !failed {
				done := time.Now()
				for _, tag := range job.Tags {
					p.QueuedWiden.LastDone[tag] = done
				}
			}
			p.QueuedWiden.mu.Unlock()
			// The fetched material fires the throttled post.ingested
			// signal (noteArrived — the same emit the subscription
			// path uses), so the home feed's quiet re-read picks the
			// posts up without the user touching anything. A zero
			// module.Context is safe: noteArrived reads only p.notify
			// and its own throttle window.
			p.noteArrived(module.Context{})
			p.drainQueuedWiden() // next queued set, if any
		}()
		// The worker's own deadline: a fetch whose relay set never
		// answers must not hold the queue slot forever (the dialer's
		// own AnswerBudget covers the fan-in, this covers everything).
		ctx, cancel := context.WithTimeout(context.Background(), queuedWidenFetchBound)
		defer cancel()
		consulted := []string{}
		for _, tag := range job.Tags {
			// The background flag is the 21:31 storm fix's path: the
			// save loop yields to foreground ops and breathes between
			// saves.
			ids, err := p.widenThinLiteralTagFeed(ctx, tag, nil, true)
			if err != nil {
				// A failed member marks the JOB failed: the defer
				// below skips its cooldown stamp, so the next
				// enqueue for the tag runs immediately instead of
				// the stamp blocking it for five minutes (the 16:3x
				// Linux run: news's widen died on the storage lock
				// mid-burst and the tag stayed empty through the
				// cooldown with the queue reporting "queued" each
				// time).
				failed = true
				p.log.Warn("post: queued widen", "tag", tag, "err", err)
			}
			consulted = append(consulted, ids...)
		}
		// The relay report rides to the NEXT read of this set (the
		// enqueuing read already answered without it). The job's own
		// enqueue-time plan is the primary source (deterministic); the
		// worker's widen outputs join it. Deduped: two members
		// reaching the same relay report it once — the union is a
		// set, the same rule the inline path's seen-map keeps.
		all := append(append([]string{}, job.Consulted...), consulted...)
		seenRelay := make(map[string]struct{}, len(all))
		deduped := all[:0]
		for _, id := range all {
			if _, dup := seenRelay[id]; dup {
				continue
			}
			seenRelay[id] = struct{}{}
			deduped = append(deduped, id)
		}
		p.QueuedWiden.mu.Lock()
		if p.QueuedWiden.LastConsulted == nil {
			p.QueuedWiden.LastConsulted = make(map[string][]string)
		}
		p.QueuedWiden.LastConsulted[WidenKey(job)] = deduped
		p.QueuedWiden.mu.Unlock()
		if len(job.Authors) > 0 {
			authorSet := make(map[string]struct{}, len(job.Authors))
			for _, a := range job.Authors {
				authorSet[a] = struct{}{}
			}
			// The author widen's consulted relays join the same report
			// the tags' ride-along carries (the author path's own
			// planner decision stays observable).
			consulted = append(consulted, p.widenAuthorFeed(ctx, authorSet, job.Tags[0])...)
		}
	}()
}

// TestFlushQueuedWiden runs the queue to completion. Test-only:
// contract tests assert on a widen's eventual effects (the fetch
// landed, a second read finds it), so they flush between the read
// that enqueued and the read that verifies.
func (p *Post) TestFlushQueuedWiden() {
	if p.QueuedWiden == nil {
		return
	}
	for {
		p.QueuedWiden.mu.Lock()
		pending := len(p.QueuedWiden.Pending)
		worker := p.QueuedWiden.worker
		p.QueuedWiden.mu.Unlock()
		if pending == 0 && !worker {
			return
		}
		p.drainQueuedWiden()
		time.Sleep(10 * time.Millisecond)
	}
}

// tagFeedIsStale reports whether the newest note in the (newest-first)
// feed is older than the staleness window. An empty feed is stale (the
// caller's own empty case).
func (p *Post) tagFeedIsStale(notes []network.Note) bool {
	if len(notes) == 0 {
		return true
	}
	return time.Since(notes[0].Timestamp) > tagStalenessWiden
}

// ForegroundYield is the engine's injection point for the
// foreground-wait primitive (cmd/hyfae_ffi's maybeYieldForForeground),
// with a use the widen loops can safely adopt: the tag-history
// BACKFILL runs on its own goroutine (never inside a foreground
// handler), so a yield there waits on genuinely OTHER ops and cannot
// deadlock against its own count — the shape that killed the
// foreground widen variant. The engine wires it at init; nil (tests)
// keeps the loop un-yielded. The foreground widen loops must NOT call
// this — only the backfill path does (yieldBackfill's nil-guard makes
// the distinction explicit at the call site).
var ForegroundYield func()

// yieldBackfill pauses the background backfill's save loop while a
// foreground op is in flight — the firehose fix's per-note window,
// applied to the backfill: a pinned tag's fetch can drop hundreds of
// notes back-to-back, and without the window every UI read queues
// behind the burst. No-op when the engine hasn't wired the hook.
func yieldBackfill() {
	if ForegroundYield != nil {
		ForegroundYield()
	}
}

// backfillSem serializes tag-history backfills: the multi-pin picker
// fires one per newly pinned tag, and five concurrent fetch+save
// bursts each holding the single connection for seconds starved every
// UI op behind them (the user's 21:31 session: pin 5 tags at 21:31:42,
// then EVERY screen — feed, profile, network coverage, alias prompt —
// timed out at 4s through the burst). One at a time; a queued tag's
// fetch starts when the previous finishes, and the UI has long since
// gotten its answer.
var backfillSem = make(chan struct{}, 1)

// backfillSaveBreath is the pause between the backfill's saves: long
// enough that a queued UI read wins the pool between two of them
// (100 saves x 10ms = 1s of added spread across a full fetch, against
// a fetch whose only deadline is its own), short enough that the
// backfill still lands its page in seconds.
const backfillSaveBreath = 10 * time.Millisecond

// BackfillTagHistory fetches the tag's existing posts from the relays
// its activity map names and ingests them — the subscription-time
// history pull (the owner's 2026-12-10 decision): the pump's
// since-cutoff means a standing tags REQ never backfills pre-existing
// content (the "a relay streams its whole database at boot" guard),
// so without this a freshly pinned tag's feed stays empty until the
// user opens it and the feed's own widen runs. This is that widen's
// bounded fetch, driven by the engine root's interests-changed hook:
// one relay round per tag, maxFeedLimit capped, per-relay
// AnswerBudget-bounded, saves through the ordinary Save (ring rows
// promote). Serialized by backfillSem and called on a goroutine by
// the composition root — it must never run inside a foreground
// handler, both for the relay wait and for the save burst it drives.
// Returns the consulted relays; a best-effort read, never a failure
// the pin depends on.
func (p *Post) BackfillTagHistory(ctx context.Context, tag string) ([]string, error) {
	if tag == "" {
		return nil, nil
	}
	// The enqueue, not the wire (the 16:18 Linux log: the subscription
	// hook fired all seven tags in one instant, each fetching ran raw
	// against backfillSem's one slot, six took the non-blocking
	// abandon and reported "fetched (consulted [])" — silently skipped
	// for the whole session, and the hook never re-fires for them).
	// The widen queue's Pending map IS the retry structure: jobs wait
	// for the single worker, deduped by key, every fetch budgeted 5s,
	// every save breathed. The subscription IS this backfill's gate —
	// the hook fires only on newly added tags — so the widen cooldown
	// must not swallow the first ask for a tag the user just pinned;
	// the job carries a force marker past it.
	p.queueWidenForce([]string{tag})
	return nil, nil
}

func (p *Post) widenThinTagFeed(ctx context.Context, tag string, local []network.Note) ([]string, error) {
	group, err := p.acceptedAliases(ctx, tag)
	if err != nil {
		return nil, err
	}
	consulted := []string{}
	seen := map[string]bool{}
	for _, member := range group {
		ids, err := p.widenThinLiteralTagFeed(ctx, member, local, false)
		if err != nil {
			return consulted, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				consulted = append(consulted, id)
			}
		}
	}
	return consulted, nil
}

func (p *Post) widenThinLiteralTagFeed(ctx context.Context, tag string, local []network.Note, background bool) ([]string, error) {
	// The gate was checked by the caller (empty, forced, or stale) —
	// re-deriving it here would drop the forced-reopen path, whose
	// whole point is widening a feed that is fresh.
	if p.conn == nil || tag == "" {
		return nil, nil
	}
	consulted := p.consultedRelayIDs(tag)
	if p.view != nil && len(p.view.RelaysByTagActivity(tag, 1)) > 0 {
		// The planner's set is non-empty (observed tag activity): the
		// routing decision is the local observation, which a trusted
		// signal may extend — reported below — but bootstrap never is.
		// Keeping the report in lockstep with GetOptimalRelays matters
		// because the plan itself never consults the seeds in this
		// case, and reporting relays the query did not ask would make
		// the routing observable say something the routing didn't do.
		for _, r := range p.view.RelaysByTagActivity(tag, network.BudgetTagRelays) {
			consulted = append(consulted, r.ID)
		}
	}
	if len(consulted) == 0 {
		// Day-zero ignition, the same fallback Publish already uses: a
		// tag nobody signalled about is still worth asking the bootstrap
		// relays for. The consulted IDs stay reportable so the routing
		// decision remains observable, exactly as with signalled relays.
		for _, r := range network.DefaultBootstrapRelays {
			consulted = append(consulted, r.ID)
		}
	}
	// The in-handler bound, hardened (the 01:4x live run's home-feed
	// starvation): this fetch runs INSIDE the post.feed handler,
	// serially per tag — a non-empty relay plan gets no seed budget,
	// so each silent relay cost its full dialer ceiling (10s) and five
	// tags cost tens of seconds of in-handler network wait: the feed
	// request could not answer inside any deadline, and every retry
	// re-widened. Three bounds now: the AnswerBudget abandons a silent
	// relay and reports it (as before); the 1.5s cap keeps one tag's
	// whole consult inside the read's own ladder even with the budget
	// split across relays; and backfillSem serializes widens
	// GLOBALLY — a read that arrives while another widen (another
	// screen's stale feed, a subscription backfill) is on the wire
	// takes the semaphore's turn or abandons with the local feed
	// standing, instead of queueing behind every other reader's fetch.
	// The read still returns whatever answered.
	select {
	case backfillSem <- struct{}{}:
		defer func() { <-backfillSem }()
	default:
		// Another widen owns the line (another screen's stale feed, a
		// subscription backfill): the read answers from local data
		// instead of queueing behind someone else's fetch.
		return nil, nil
	}
	notes, err := p.conn.Query(network.Filter{
		Tags:                []string{tag},
		Kinds:               []int{Kind},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
		// A bounded chunk, not the relay's whole tag history — the
		// user's report: "if I open new tag it seems to have once again
		// that issue where it loads everything". The Nostr limit returns
		// the most recent N, so this is the same shape as every other
		// read: one page now, the scroll's wantlist backfill asks for
		// older ranges on demand. Fan-in across the three seeds merges
		// and dedupes, so the worst case is 3x this, still bounded.
		// The tier's ingest budget, not the raw 100 (the owner's
		// 2026-12-11 direction): the wasm session holds the newest
		// batch per tag and fills older history through the scroll's
		// wantlist backfill.
		Limit: ingestSessionBudget,
		// The seeds' own 5s patience, not the foreground-handler's
		// 1.5s: the widen runs on the queue worker OFF the read path
		// (the job's own 10s bound is the ceiling), and a cold tag's
		// query pays a fresh handshake plus a stored-history page
		// before EOSE — the 16:1x live run's `consulted []` was five
		// dials each given a window shorter than the handshake on a
		// degraded relay set, every round abandoned before the first
		// event landed.
		AnswerBudget: 5 * time.Second,
	})
	if err != nil {
		// A failed fan-in still dialed: report the attempted relays so
		// the routing decision stays observable, and let the local
		// (empty) feed stand.
		return consulted, nil
	}
	for i := range notes {
		if notes[i].Kind != Kind {
			continue
		}
		// The background backfill's pacing (the 21:31 storm fix): a
		// pinned tag's fetch can deliver maxFeedLimit notes, and
		// back-to-back saves on the single connection starved every UI
		// read behind the burst. Two bounds, only on the background
		// path — the foreground widen loops keep their old shape (a
		// yield there would wait on their own op count, the deadlock
		// the evening-log fix removed): yieldBackfill pauses the loop
		// while a foreground op runs (the firehose window), and the
		// breath between saves keeps the pool handing over even when
		// nothing foreground is counted.
		if background {
			yieldBackfill()
			time.Sleep(backfillSaveBreath)
		}
		// Re-parse Raw through the module's own event→note conversion —
		// the same one the subscription path uses — rather than saving
		// the network-layer Note as-is: that is what normalizes tags the
		// way ListByTag matches and keeps a fetched post bit-identical
		// to a subscribed one in storage. A note without Raw (a fake or
		// a legacy source) is saved as-is; its tags already came through
		// toNostrFilter's mirror of this normalization.
		//
		// Both branches surface a failed ingest the same way: a note
		// fetched but unsaved would silently vanish from the feed the
		// caller was told was widened.
		if len(notes[i].Raw) > 0 {
			var evt nostr.Event
			if err := json.Unmarshal(notes[i].Raw, &evt); err != nil {
				continue // not a wire event we can re-derive; skip
			}
			if err := p.notes.Save(ctx, noteFromEvent(evt)); err != nil {
				if repository.IsIngestSkip(err) {
					continue // the user's standing verdict, not a feed failure
				}
				return nil, fmt.Errorf("post: ingest fetched tag feed: %w", err)
			}
			continue
		}
		if err := p.notes.Save(ctx, notes[i]); err != nil {
			if repository.IsIngestSkip(err) {
				continue // the user's standing verdict, not a feed failure
			}
			return nil, fmt.Errorf("post: ingest fetched tag feed: %w", err)
		}
	}
	// Nothing came back is still a consultation worth reporting: the
	// relays were asked and simply held nothing, which is different from
	// never having been asked at all.
	return consulted, nil
}

// widenAuthorFeed is the authors feed's widen, widenThinTagFeed's own
// discipline applied to the follow feed (user report: "the home feed
// is empty although I have some friends in follows"). The pump's live
// tail only sees posts published after startup, and the Backfill only
// pages older from what is held — day zero holds nothing by a followed
// author, so without this the friends feed is empty until someone
// happens to publish mid-session. One recent-mode query over the
// author set (the planner reads their outbox relays; the bootstrap
// fallback carries day zero), ingested through the same Raw
// re-parse the tag widen uses so a fetched post lands exactly where a
// pumped one would. Best-effort: a failed query returns the attempted
// relays (the routing decision is the observable) and leaves the
// local feed standing.
func (p *Post) widenAuthorFeed(ctx context.Context, authors map[string]struct{}, tag string) []string {
	if p.conn == nil || len(authors) == 0 {
		return nil
	}
	// The widen line's semaphore (the tag widen's third bound): another
	// screen's stale feed or a backfill owning the wire makes this read
	// answer local data instead of queueing behind someone else's
	// fetch.
	select {
	case backfillSem <- struct{}{}:
		defer func() { <-backfillSem }()
	default:
		return nil
	}
	authorList := make([]string, 0, len(authors))
	for a := range authors {
		authorList = append(authorList, a)
	}
	filter := network.Filter{
		Authors:             authorList,
		Kinds:               []int{Kind},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
		// A bounded chunk, the tag widen's own rule: one page now, the
		// scroll's wantlist backfill asks for older ranges on demand.
		Limit: maxFeedLimit,
		// The tag widen's in-handler bound: same reasoning, same shape,
		// and the same 1.5s cap so one author set's consult stays
		// inside the read's own ladder.
		AnswerBudget: 5 * time.Second,
	}
	if tag != "" {
		group, err := p.acceptedAliases(ctx, tag)
		if err == nil {
			filter.Tags = group
		} else {
			// Literal fallback is explicit rather than silently broadening or
			// aborting the ordinary author feed on an unavailable resolver.
			filter.Tags = []string{tag}
		}
	}
	notes, err := p.conn.Query(filter)
	if err != nil {
		// A failed fan-in still dialed: report the attempted relays so
		// the routing decision stays observable, and let the local
		// feed stand.
		return p.plannedRelayIDs(filter)
	}
	for i := range notes {
		if notes[i].Kind != Kind {
			continue
		}
		// The same Raw re-parse discipline as widenThinTagFeed: a
		// fetched post is ingested through the module's own
		// event->note conversion so it lands bit-identical to a
		// subscribed one, and a blocked tag is the user's standing
		// verdict, not a feed failure.
		if len(notes[i].Raw) > 0 {
			var evt nostr.Event
			if err := json.Unmarshal(notes[i].Raw, &evt); err != nil {
				continue // not a wire event we can re-derive; skip
			}
			if err := p.notes.Save(ctx, noteFromEvent(evt)); err != nil {
				if repository.IsIngestSkip(err) {
					continue
				}
				// The tag widen's own discipline: a storage failure is
				// logged, not swallowed and not returned — the re-read
				// gate below keys off a non-empty return, and a bare
				// nil here would skip the re-read over what DID land,
				// handing the user a stale feed with no trace of why.
				slog.Error("post: ingest fetched author feed", "error", err)
				continue
			}
			continue
		}
		if err := p.notes.Save(ctx, notes[i]); err != nil {
			if repository.IsIngestSkip(err) {
				continue
			}
			slog.Error("post: ingest fetched author feed", "error", err)
			continue
		}
	}
	return p.plannedRelayIDs(filter)
}

// plannedRelayIDs reports what the ConnectionManager's planner would
// (or did) dial for filter — the authors feed's routing observable,
// consultedRelayIDs' role for the author path. The view-less module
// (no relayhost) returns an empty list, never nil: the wire shape is
// always a JSON array.
func (p *Post) plannedRelayIDs(filter network.Filter) []string {
	out := []string{}
	if p.view == nil || p.conn == nil {
		return out
	}
	for _, ep := range p.conn.Plan(filter) {
		out = append(out, ep.Relay.ID)
	}
	return out
}

// consultedRelayIDs lists the discovered relays adopted for tag — what
// the routing asked (or would ask), most-trusted first, exactly as the
// topic module wrote the set.
func (p *Post) consultedRelayIDs(tag string) []string {
	// An explicit empty slice, not nil: the wire shape must always be a
	// JSON array (attachEngagement's own rule for posts) so the frontend
	// never has to distinguish nil from empty.
	out := []string{}
	if p.view == nil {
		return out
	}
	for _, r := range p.view.DiscoveredRelaysByTag(tag, network.BudgetTagRelays) {
		out = append(out, r.ID)
	}
	return out
}

// attachEngagement batches the per-post lookups (repost count, reposted-
// by-self, compass aggregates) that feed/get share: each of the three
// repositories is queried once for the whole batch (per-id inside, by
// this store's own deliberate no-IN-list idiom — see CountForPosts'
// comment), never once per note from this loop.
// engagementBatch is attachEngagement's page-wide prefetch: everything
// looked up once for the whole page rather than once per note. Split out
// (code-quality review 2026-11-04) so attachEngagement reads as "load the
// batch, then assemble each row" instead of one 190-line function mixing
// both.
type engagementBatch struct {
	counts        map[string]int
	self          map[string]bool
	summaries     map[string]repository.RatingSummary
	ratingsByID   map[string][]repository.QualityRating
	comments      map[string]int
	engine        *wot.WoTEngine
	profiles      map[string]social.Node
	attachments   map[string][]repository.PostWikiContext
	talliesByPost map[string]map[repository.ArticleRef]float64
	tiersByPost   map[string]map[repository.ArticleRef]string
	communityTags map[string]map[string]string
}

// loadEngagementBatch runs every page-wide query attachEngagement needs,
// failing only on the reads a feed cannot be honest without (repost
// counts/self-repost/rating summaries); the rest are fail-open exactly as
// before the split — a broken comment count, profile, or attachment read
// degrades that one field rather than the whole feed.
func (p *Post) loadEngagementBatch(ctx context.Context, notes []network.Note, ids []string) (engagementBatch, error) {
	var b engagementBatch
	var err error

	b.counts, err = p.reposts.CountForPosts(ctx, ids)
	if err != nil {
		return engagementBatch{}, fmt.Errorf("post: count reposts: %w", err)
	}
	b.self, err = p.reposts.RepostedBy(ctx, ids, p.self)
	if err != nil {
		return engagementBatch{}, fmt.Errorf("post: check own reposts: %w", err)
	}
	b.summaries, err = p.ratings.SummaryForPosts(ctx, ids)
	if err != nil {
		return engagementBatch{}, fmt.Errorf("post: load rating summaries: %w", err)
	}
	// The per-rater rows pre-load once for the page (the sweep's
	// performance M1, ticket 12): the projection below used to fire one
	// RatingsForPost per rated note. Rated posts are the minority, but
	// the batch is one grouped read either way. Fail-open like every
	// other enrichment here: a broken read renders the weighted fields
	// absent, never a feed that was fine without them.
	b.ratingsByID = map[string][]repository.QualityRating{}
	if p.ratings != nil {
		if b.ratingsByID, err = p.ratings.RatingsForPosts(ctx, ids); err != nil {
			if p.log != nil {
				p.log.Warn("post: page ratings failed, weighted fields rendered absent", "err", err)
			}
			b.ratingsByID = map[string][]repository.QualityRating{}
		}
	}
	// The request-scoped engine (the sweep's performance M4, ticket
	// 12): ONE rehydrate for the whole engagement batch, threaded
	// through every moderation-plane seam this read touches -
	// community tags, attachment verdicts, and b.engine's author-trust
	// walk. The pre-threading shape rehydrated three times per page.
	var engine *wot.WoTEngine
	if p.wotStore != nil {
		engine = p.sharedWot(ctx)
		if engine == nil {
			return engagementBatch{}, fmt.Errorf("post: rehydrate trust graph")
		}
	}

	// Community tags are best-effort enrichment, one batched label read and
	// trust rehydration for the page. Note.Tags is never modified here.
	b.communityTags = map[string]map[string]string{}
	if p.communityTags != nil {
		b.communityTags = p.communityTags.CommunityTagContributors(ctx, notes, engine)
	}

	// Comment counts (ADR 0032) are fail-open, unlike the counts above:
	// the batched read runs raw json_each over the pool, so it is
	// feed-path-only by construction, and a broken count renders as
	// absent (0) rather than failing a feed that was fine without it.
	b.comments = map[string]int{}
	if p.notes != nil {
		if b.comments, err = p.notes.CommentCounts(ctx, ids); err != nil {
			if p.log != nil {
				p.log.Warn("post: comment counts failed, rendered as zero", "err", err)
			}
			b.comments = map[string]int{}
		}
	}

	// The author-trust walk (trust-surfacing ticket 01): the batch's
	// engine rides the request-scoped rehydrate above, then one
	// GetScore per distinct (author, tag) — the per-author memo means
	// a multi-post, multi-tag feed never re-queries an author's tag
	// twice.
	b.engine = engine

	// The author-profile walk (kind-0-profiles ticket 03): one
	// nodes.Get per distinct author — the per-author memo the trust
	// walk above uses, applied to a point lookup — filling Name and
	// AvatarURL on the note's own author shape so every feed carrying
	// PostWithEngagement renders real names with no frontend protocol
	// work. A missing row leaves the fields empty and the frontend
	// falls back to npub; enrichment never fails the feed.
	b.profiles = map[string]social.Node{}
	if p.profiles != nil {
		for _, n := range notes {
			pk := n.Author.Node.Pubkey
			if pk == "" {
				continue
			}
			if _, memoed := b.profiles[pk]; memoed {
				continue
			}
			node, err := p.profiles.Get(ctx, pk)
			if err != nil {
				if err != repository.ErrNotFound {
					return engagementBatch{}, fmt.Errorf("post: load author profile: %w", err)
				}
				node = social.Node{Pubkey: pk} // absent: fields stay empty
			}
			b.profiles[pk] = node
		}
	}

	// The attached-check marker (ADR 0034), the same fail-open
	// contract the comment counts carry: one grouped attachment read
	// for the page, tiers from the community seam when it is present,
	// and a per-article revision memo. Every failure here renders as
	// an absent marker or a degraded tier, never a failed feed.
	b.attachments = map[string][]repository.PostWikiContext{}
	if p.notes != nil {
		if cs, err := p.notes.PostContextsForPosts(ctx, ids); err != nil {
			if p.log != nil {
				p.log.Warn("post: attachment contexts failed, markers omitted", "err", err)
			}
		} else {
			b.attachments = cs
		}
	}
	b.talliesByPost = map[string]map[repository.ArticleRef]float64{}
	b.tiersByPost = map[string]map[repository.ArticleRef]string{}
	if p.checks != nil && len(b.attachments) > 0 {
		b.talliesByPost, b.tiersByPost, err = p.checks.AttachmentVerdictsForPosts(ctx, ids, engine)
		if err != nil {
			if p.log != nil {
				p.log.Warn("post: attachment verdicts failed, markers degrade to tierless", "err", err)
			}
			b.talliesByPost = map[string]map[repository.ArticleRef]float64{}
			b.tiersByPost = map[string]map[repository.ArticleRef]string{}
		}
	}
	return b, nil
}

// assembleEngagement builds one note's PostWithEngagement from the page's
// batch plus the per-call memos that fill in as the page's notes are
// walked (authorMemo, rootMemo, revisedMemo) — these three stay memos
// rather than batch fields because they are keyed by things only known
// while walking (distinct author, distinct edition group), not by a query
// that can run ahead of the loop.
func (p *Post) assembleEngagement(
	ctx context.Context,
	n network.Note,
	b engagementBatch,
	authorMemo map[string]map[string]*float64,
	rootMemo map[string]string,
	revisedMemo map[repository.ArticleRef]int64,
) PostWithEngagement {
	// The profile enrichment's per-post copy: the note's own author
	// shape carries the name/avatar, so the wire (and the cached
	// note the caller may keep) never sees another author's row.
	if node, ok := b.profiles[n.Author.Node.Pubkey]; ok && (node.Name != "" || node.AvatarURL != "") {
		if n.Author.Node.Name == "" {
			n.Author.Node.Name = node.Name
		}
		if n.Author.Node.AvatarURL == "" {
			n.Author.Node.AvatarURL = node.AvatarURL
		}
	}
	eng := PostWithEngagement{
		Note:           n,
		CommunityTags:  []CommunityTag{},
		RepostCount:    b.counts[n.ID],   // missing key reads as 0
		RepostedBySelf: b.self[n.ID],     // same
		CommentCount:   b.comments[n.ID], // and the same for comments
	}
	for tag, addedBy := range b.communityTags[n.ID] {
		eng.CommunityTags = append(eng.CommunityTags, CommunityTag{Tag: tag, AddedBy: addedBy})
	}
	sort.Slice(eng.CommunityTags, func(i, j int) bool { return eng.CommunityTags[i].Tag < eng.CommunityTags[j].Tag })
	if s, ok := b.summaries[n.ID]; ok {
		eng.NumRaters = s.NumRaters
		eng.AvgQuality = s.AvgQuality
		eng.AvgAgreement = s.AvgAgreement
		// Subjective-logic ticket 15: the viewer's confidence-weighted
		// projection beside the crowd mean — the order's quality term,
		// surfaced so the chip's crowd number and the feed's ordering
		// can never silently disagree. The post's own tags are the
		// relevant topic here (the engagement walk's convention, not
		// the feed's queried set); the batch's engine is nil without a
		// trust store and both fields stay absent.
		if b.engine != nil && p.ratings != nil {
			if rows := b.ratingsByID[n.ID]; rows != nil {
				if proj := projectQuality(rows, b.engine, n.Tags, n.Author.Node.Pubkey); proj.Qualified {
					weighted := proj.P
					raters := proj.Raters
					eng.WeightedQuality = &weighted
					eng.WeightedRaters = &raters
				}
			}
		}
	}
	if b.engine != nil && len(n.Tags) > 0 {
		pk := n.Author.Node.Pubkey
		trust := authorMemo[pk]
		if trust == nil {
			trust = make(map[string]*float64)
			authorMemo[pk] = trust
		}
		for _, tag := range n.Tags {
			score, memoed := trust[tag]
			if !memoed {
				if value, found := b.engine.GetScore(tag, pk); found {
					score = &value
				}
				trust[tag] = score // nil also memoizes an honest absence
			}
			if score != nil {
				// Per-post copy: every post carries only its own tags,
				// including tags first encountered on another post by
				// this author.
				if eng.AuthorTrust == nil {
					eng.AuthorTrust = make(map[string]float64, len(n.Tags))
				}
				eng.AuthorTrust[tag] = *score
			}
		}
	}
	// The edition-root stamp (i18n ticket 04): the grouping key
	// ticket 06's reducer needs on every feed row, computed with
	// one group walk per distinct edition-carrying post. Memoized
	// because a feed page rarely carries more than one member of
	// any group, and the walk is otherwise per-note.
	if _, memoed := rootMemo[n.ID]; !memoed {
		group, err := p.notes.EditionGroup(ctx, n.ID)
		if err == nil && len(group) > 1 {
			// Oldest first is the walk's own order; the root is
			// the first member.
			for _, member := range group {
				rootMemo[member.ID] = group[0].ID
			}
		} else {
			rootMemo[n.ID] = ""
		}
	}
	eng.EditionRoot = rootMemo[n.ID]
	if cs, ok := b.attachments[n.ID]; ok && len(cs) > 0 {
		// The marker shows regardless of mute or tier: attachment
		// presence is a store fact, only the verdict is a
		// per-viewer judgement (ADR 0034).
		eng.AttachedCheck = p.attachedCheckSummary(ctx, cs,
			b.talliesByPost[n.ID], b.tiersByPost[n.ID], revisedMemo)
	}
	return eng
}

func (p *Post) attachEngagement(ctx context.Context, notes []network.Note) ([]PostWithEngagement, error) {
	if len(notes) == 0 {
		// An explicit empty slice, not nil: the wire shape must always be
		// a JSON array so the frontend never has to distinguish nil from
		// empty.
		return []PostWithEngagement{}, nil
	}
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	batch, err := p.loadEngagementBatch(ctx, notes, ids)
	if err != nil {
		return nil, err
	}

	authorMemo := map[string]map[string]*float64{}
	rootMemo := map[string]string{}
	revisedMemo := map[repository.ArticleRef]int64{}

	out := make([]PostWithEngagement, len(notes))
	for i, n := range notes {
		out[i] = p.assembleEngagement(ctx, n, batch, authorMemo, rootMemo, revisedMemo)
	}
	return out, nil
}

// attachedCheckSummary folds one post's attachment rows into the
// feed-card marker: the top check is the highest-tally article (ties
// fall to the first attached row, the read's own order), RevisedAt
// comes from a memoized latest-revision lookup so a page with several
// posts on one article walks it once, and a tier-less call renders
// the marker degraded (presence without a verdict) rather than
// dropping it.
func (p *Post) attachedCheckSummary(ctx context.Context, contexts []repository.PostWikiContext,
	tallies map[repository.ArticleRef]float64, tiers map[repository.ArticleRef]string,
	revisedMemo map[repository.ArticleRef]int64) *AttachedCheckSummary {
	var top repository.PostWikiContext
	best := math.Inf(-1) // below any real tally, including a zero one
	for _, c := range contexts {
		ref := repository.ArticleRef{AuthorPubkey: c.AuthorPubkey, DTag: c.DTag}
		tally, ok := tallies[ref]
		if !ok {
			tally = 0
		}
		// Strict >: an absent tally ties with a real zero tally and
		// the earlier attached row wins both.
		if tally > best {
			best = tally
			top = c
		}
	}
	ref := repository.ArticleRef{AuthorPubkey: top.AuthorPubkey, DTag: top.DTag}
	revised, memoed := revisedMemo[ref]
	if !memoed {
		if p.wiki != nil {
			rev, err := p.wiki.LatestRevision(ctx, ref.AuthorPubkey, ref.DTag)
			if err == nil {
				revised = rev.CreatedAt
			} else if err != repository.ErrNotFound && p.log != nil {
				p.log.Warn("post: latest revision lookup failed, marker omits revisedAt", "err", err)
			}
		}
		revisedMemo[ref] = revised
	}
	return &AttachedCheckSummary{
		AuthorPubkey: top.AuthorPubkey,
		DTag:         top.DTag,
		Tier:         tiers[ref],
		RevisedAt:    revised,
	}
}

// Subscriptions ingests kind:1 posts this node's engine sees — its own
// (echoed back by the network, redundantly with handleCreate's own save,
// which Save's upsert makes harmless) and everyone else's — into local
// storage under the same normalized tags, so the feed can find a post
// regardless of which client authored it or how it cased its tags.
// Untagged posts are stored too (ticket 25): the follow feed's authors
// filter surfaces them, so the pre-25 "no tag feed can ever show it"
// argument for dropping them no longer holds.
//
// The formerly deferred limitation is resolved at the sender-standing
// level: the filter still hears the whole network (the newcomer
// envelope — an unknown sender admits, or joining starves), but an
// author this node's trust holds an acting person block on stops
// landing here at all (the Handle below). Volume bounding rides the
// emission limiter's per-(pubkey, kind) budget and the node-wide
// aggregate, which kind:1 delivery pays like every other kind.
// noteArrivedSignalWindow is the live-ingest notification's minimum
// spacing: one "new bytes landed" signal per window no matter how many
// events arrived inside it. The window is the gap a reader's re-read
// needs to actually run (the store's single pooled connection serves
// the re-read between burst events, so a faster re-signal would only
// queue identical refreshes behind each other), and it keeps a
// 500-event backfill burst from refreshing the feed 500 times.
const noteArrivedSignalWindow = 3 * time.Second

// noteArrived emits the throttled live-ingest notification. Best-effort
// by construction: a nil notifier (test shapes), a nil context Notify,
// or an emission error all degrade to "no signal" — the next window
// retries, and the feed's pull-to-refresh never depended on this.
func (p *Post) noteArrived(ctx module.Context) {
	if p.notify == nil {
		return
	}
	p.ingestSignalMu.Lock()
	now := time.Now()
	if !p.lastIngestSignal.IsZero() && now.Sub(p.lastIngestSignal) < noteArrivedSignalWindow {
		p.ingestSignalMu.Unlock()
		return
	}
	p.lastIngestSignal = now
	p.ingestSignalMu.Unlock()
	if err := p.notify.Notify(ctx, module.Notification{
		Type: "post.ingested",
		For:  p.self,
		Payload: struct {
			PostID string `json:"postId"`
		}{PostID: ""}, // no single post: the signal names the landing, not one row
	}); err != nil && p.log != nil {
		p.log.Error("post: notify ingest signal", "err", err)
	}
}

func (p *Post) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "posts",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{Kind}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// The sender-standing gate (the anti-abuse ticket):
				// an author this node holds an acting person block on
				// (bot, spam, impersonation, harassment — tallied under
				// THIS viewer's trust) stops landing here at all. The
				// newcomer envelope stays wide: an unknown, unflagged
				// sender admits unconditionally (joining and
				// participating is easy), and the removal is fast and
				// reversible — one trusted flagger's bot label collapses
				// the account on this node, retracting it reopens
				// admission. Per-node, never a network-wide ban: each
				// node that holds the verdict stops carrying; the rest
				// of the network is untouched. Errors fail open (an
				// unreadable predicate must not silence the network).
				if p.authors != nil && evt != nil && evt.PubKey != p.self {
					if p.authors.FeedAuthorsFlagBlocked(ctx, []string{evt.PubKey})[evt.PubKey] {
						return nil
					}
				}
				note := noteFromEvent(*evt)
				if err := ctx.Store.Notes().Save(ctx, note); err != nil {
					// A blocked tag is the user's standing verdict, not
					// an ingest failure (wayfinder ticket 03): the gate
					// already recorded the tombstone. Returning the
					// error would log it as a handler error on every
					// delivery of a gated post.
					if repository.IsIngestSkip(err) {
						return nil
					}
					return err
				}
				// The live-ingest signal (the "optimistic feed" ask):
				// reads answer from the local store, so the moment new
				// bytes LAND is the moment the open feed may have more
				// to show. The handler emits a throttled live-only
				// notification — at most one per window, NOT one per
				// event (a 500-event backfill burst would otherwise
				// refresh the feed 500 times) — and the UI's listener
				// re-reads the store, which is where the ingest just
				// landed. Live-only: a row refresh, never a bell.
				p.noteArrived(ctx)
				// Grow the suggestion corpus with every ingested post,
				// same best-effort shape as create's own embed.
				p.embedNote(ctx, note)
				// A p-tag person mention from another client is an inbox
				// event too. Skip reply-shaped events: NIP-10 uses p tags
				// for reply participants, and treating every participant
				// as mentioned would flood the bell. A bare post (or a
				// quote) with p tags is the mention shape. A shelf-mention
				// is handled by its own e-marker leg below and already
				// carries the target author's p tag, so it must not also
				// produce a person-mention row.
				if !hasReplyMarkers(evt.Tags) && !hasShelfMentionMarker(evt.Tags) {
					for _, mentionedPubkey := range note.Mentions {
						if mentionedPubkey == evt.PubKey || ctx.Notify == nil {
							continue
						}
						if err := ctx.Notify.Notify(ctx, module.Notification{
							Type: "post.personMentioned",
							For:  mentionedPubkey,
							Payload: struct {
								PostID  string `json:"postId"`
								By      string `json:"by"`
								Excerpt string `json:"excerpt"`
							}{PostID: evt.ID, By: evt.PubKey, Excerpt: excerptOf(note.Content)},
						}); err != nil {
							if p.log != nil {
								p.log.Error("post: notify incoming person mention", "err", err)
							}
						}
					}
				}
				// A ["e", id, "mention"] marker (NIP-10) is the wire shape
				// of a shelf-mention: persist the edge when this node also
				// holds the mentioned post (backfill ordering means it may
				// not yet — an edge whose target we never ingest simply
				// stays out, the backlinks list is over held notes). The
				// marker sits at index 2 on a bare tag and at index 3 once a
				// relay-hint lands between id and marker (NIP-10's optional
				// ["e", id, hint, marker] form), so both are honored.
				for _, tag := range evt.Tags {
					if len(tag) >= 3 && tag[0] == "e" && (tag[2] == "mention" || (len(tag) >= 4 && tag[3] == "mention")) {
						target := tag[1]
						mentioned, err := ctx.Store.Notes().Get(ctx, target)
						if err == nil {
							if err := ctx.Store.Notes().SaveMention(ctx, evt.ID, target); err != nil {
								return fmt.Errorf("post: persist incoming mention: %w", err)
							}
							if ctx.Notify != nil {
								if err := ctx.Notify.Notify(ctx, module.Notification{
									Type: "post.mentioned",
									For:  mentioned.Author.Node.Pubkey,
									Payload: struct {
										PostID   string `json:"postId"`
										By       string `json:"by"`
										Excerpt  string `json:"excerpt"`
										OnPostID string `json:"onPostId"`
									}{PostID: evt.ID, By: evt.PubKey, Excerpt: excerptOf(note.Content), OnPostID: target},
								}); err != nil {
									// A notification failure is not an
									// ingest failure: the edge above already
									// stands. Logged, not silently dropped.
									if p.log != nil {
										p.log.Error("post: notify incoming mention", "err", err)
									}
								}
							}
						}
						// v1 honors at most one mention per post (spec); a
						// second marker on the same event is ignored, not
						// half-recorded.
						break
					}
				}
				// The i18n edition marker (i18n ticket 04): the same
				// e-tag shape, a different marker, a different edge
				// table. Persisted when we hold the target (the same
				// backfill-ordering rule as mentions: "target not held
				// yet" is not an error, the edge simply stays out and
				// the group is over held notes), and deliberately NO
				// notification — translating someone is not an inbox
				// event. This must not read an edition as a reply:
				// NoteFromEvent never reads e tags (ReplyTo is only set
				// by NewReply for locally-authored replies), and any
				// future change that populates ReplyTo from e tags would
				// silently turn every edition into a reply — the
				// editions_test pins the invariant.
				//
				// Every i18n e tag is walked, not just the first: the
				// schema's own comment on EditionPointsAt promises an
				// edition naming two originals is two rows and the
				// group read follows both — stopping at the first
				// marker would make that promise unreachable, and a
				// re-published edition under a second original would
				// silently strand its members apart.
				for _, tag := range evt.Tags {
					if !network.IsEditionTag(tag) {
						continue
					}
					target := tag[1]
					if _, err := ctx.Store.Notes().Get(ctx, target); err == nil {
						if err := ctx.Store.Notes().SaveEdition(ctx, evt.ID, target); err != nil {
							return fmt.Errorf("post: persist incoming edition edge: %w", err)
						}
					}
				}
				return nil
			},
		},
		{
			// Another party's NIP-18 repost counts toward the local
			// repostCount the same way our own does — the repository row is
			// keyed by (post, reposter), so our own repost echoed back from
			// a relay is a harmless no-op re-save of the row handleRepost
			// already wrote. Malformed wrappers (no e tag, or one pointing
			// at something that isn't a stored kind:1 note yet) are dropped:
			// the counter table is bookkeeping for posts we already know,
			// not a repost index in its own right.
			Name: "reposts",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindRepost}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				targetTag := evt.Tags.Find("e")
				if len(targetTag) < 2 {
					return nil
				}
				targetID := targetTag[1]
				if _, err := ctx.Store.Notes().Get(ctx, targetID); err != nil {
					return nil // not a post we know about; ignore
				}
				return ctx.Store.Reposts().Save(ctx, repository.Repost{
					PostID:         targetID,
					ReposterPubkey: evt.PubKey,
					RepostEventID:  evt.ID,
					CreatedAt:      int64(evt.CreatedAt),
				})
			},
		},
		{
			// A NIP-09 kind:5 deletion request (post-lifecycle ticket
			// 02). Applied only when the deleter IS the target's author:
			// the deletion event is signed by the deleter, not the
			// target's author, so honoring a stranger's kind:5 would
			// let anyone delete anyone's posts locally — the rating
			// module's ingestDeletion checks the same author-match on
			// its derived rows for exactly this reason. A deletion for
			// a note this node does not hold is a no-op, not an error
			// (backfill ordering: the note may arrive after; standing
			// deletions are deliberately out of scope, NIP-09's own
			// best-effort honesty).
			Name: "deletions",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{nostr.KindDeletion}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				// The e-tag cap (the sweep's security H2): a hostile
				// kind:5 with ~400k e tags would otherwise drive one DB
				// query per tag inside a synchronous DeliverEvent. NIP-09
				// splits across events in practice; 256 is generous.
				etagCount := 0
				for _, tag := range evt.Tags {
					if len(tag) < 2 {
						continue
					}
					if tag[0] == "e" {
						etagCount++
						if etagCount > 256 {
							break
						}
					}
					if tag[0] == "a" {
						// The kind:30007 address already identifies the
						// attacher and post, so no attachment event id needs
						// storing. The signed deletion author must be the
						// addressed attacher, and no other attendee's row
						// is in scope. Unheld targets stay best-effort
						// no-ops, matching kind:1 deletion above.
						postID, attacher, ok := contextDeletionTarget(tag[1])
						if !ok || attacher != evt.PubKey {
							continue
						}
						if _, err := ctx.Store.Notes().DeletePostContext(ctx, postID, attacher, int64(evt.CreatedAt)); err != nil {
							return fmt.Errorf("post: apply context deletion %q: %w", evt.ID, err)
						}
						continue
					}
					if tag[0] != "e" {
						continue
					}
					target, err := ctx.Store.Notes().Get(ctx, tag[1])
					if err != nil {
						continue // not held; nothing to apply
					}
					if target.Author.Node.Pubkey != evt.PubKey {
						continue // not theirs to delete
					}
					// The pin protection (pins-and-saves ticket 01): a
					// note this node pinned - as the user's save or as
					// flagged evidence - is not silently deletable by
					// its author. Pinned tree nodes stay held and
					// served; one ask per pinned note goes to the
					// notification centre and the user decides keep or
					// delete; unanswered means keep. The local user's
					// own deletion echo skips the protection: they just
					// deleted it deliberately through the op.
					if evt.PubKey != p.self {
						treeIDs, err := ctx.Store.Notes().TreeIDs(ctx, target.ID)
						if err != nil {
							return fmt.Errorf("post: deletion tree %q: %w", target.ID, err)
						}
						skip, err := p.holdDeletionForPins(ctx, treeIDs, evt.ID, evt.PubKey, int64(evt.CreatedAt))
						if err != nil {
							return fmt.Errorf("post: pin protection %q: %w", target.ID, err)
						}
						if len(skip) > 0 {
							if _, err := ctx.Store.Notes().DeleteForAuthorExcept(ctx, target.ID, p.self, skip); err != nil {
								return fmt.Errorf("post: apply deletion %q: %w", evt.ID, err)
							}
							continue
						}
					}
					// The own-comment exception runs with THIS
					// device's key (spec D3), not the deleter's:
					// the exception protects the local user's own
					// words under someone else's deleted root —
					// "my comment survives their deleted post".
					// Passing evt.PubKey here would invert the rule
					// on ingest (the remote deleter's comments
					// survive while the local user's die), which
					// the op path never sees because there the
					// deleter and the local user are the same key.
					if _, err := ctx.Store.Notes().DeleteForAuthor(ctx, target.ID, p.self); err != nil {
						return fmt.Errorf("post: apply deletion %q: %w", evt.ID, err)
					}
				}
				return nil
			},
		},
		{
			// Attached wiki context (ADR 0035): every kind:30007 this
			// node sees becomes a local attachment row, so a reader
			// finally meets the checks other people attached — the read
			// side is unchanged, it just now has rows to read, weighted
			// by this node's WoT over the attacher exactly as before.
			// The attacher's own echo meets the upsert's attached_at
			// guard and changes nothing, the community-note shape. An
			// attachment naming a revision this node holds but not the
			// article that revision belongs to is a forged triple and
			// drops; naming a revision not (yet) held is the usual
			// backfill ordering and stores — the read's join renders no
			// card without a consistent revision.
			//
			// Volume-gated on the emitter side (flood-control ticket
			// 01): an unknown-trust attacher is capped per
			// EmissionWindow before a row is ever stored — the fix for
			// the open abuse surface ADR 0035's own Consequences
			// section names (anyone may attach to anyone's post, and
			// every node stores it).
			Name: "attached-context",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindContextAttach}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				if p.emission != nil && p.wotStore != nil {
					engine := p.sharedWot(ctx)
					if engine == nil {
						return nil // trust unavailable: allow, the budget gates elsewhere
					}
					score, _, known := engine.GetOpinion("", evt.PubKey)
					if !p.emission.Allow(evt.PubKey, evt.Kind, network.ClassifyTrust(score, known), network.EmissionBudgetStructural) {
						return nil // over budget
					}
				}
				c, ok := attachContextFromEvent(*evt)
				if !ok {
					return nil // malformed, nothing to record
				}
				if p.wiki != nil {
					if rev, err := p.wiki.GetRevision(ctx, c.RevisionID); err == nil &&
						(rev.AuthorPubkey != c.AuthorPubkey || rev.DTag != c.DTag) {
						return nil // triple does not match the held revision
					}
				}
				return ctx.Store.Notes().SavePostContext(ctx, c)
			},
		},
	}
}

// noteFromEvent builds the local storage representation of a signed kind:1
// event, tags normalized. The one place a nostr.Event becomes a
// network.Note in this module, shared by handleCreate (our own new post)
// and Subscriptions' Handle (everyone else's), so the two paths can never
// drift apart on how a field or a tag is derived.
// hasReplyMarkers reports whether a kind-1 event is shaped as a reply
// under NIP-10's marker form (and the common positional fallback). Its
// only job is to keep reply participants' p tags out of the person-
// mention bell: a reply is a thread event, not a fresh mention of every
// participant.
func hasReplyMarkers(tags nostr.Tags) bool {
	for _, tag := range tags {
		if len(tag) < 2 || tag[0] != "e" {
			continue
		}
		if len(tag) >= 4 && (tag[3] == "reply" || tag[3] == "root") {
			return true
		}
		if len(tag) == 3 && (tag[2] == "reply" || tag[2] == "root") {
			return true
		}
	}
	return false
}

// hasShelfMentionMarker reports the e-tag shape the shelf-mention leg
// owns. Its p tag is part of that same reference, so the person-mention
// leg must skip it to avoid a duplicate bell row.
func hasShelfMentionMarker(tags nostr.Tags) bool {
	for _, tag := range tags {
		if len(tag) >= 3 && tag[0] == "e" &&
			(tag[2] == "mention" || (len(tag) >= 4 && tag[3] == "mention")) {
			return true
		}
	}
	return false
}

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
		Media:     network.MediaFromEvent(&evt),
		URLs:      network.URLsFromEvent(&evt),
		Lang:      network.LangFromEvent(&evt),
		QuoteID:   network.QuoteIDFromEvent(&evt),
		Mentions:  network.PersonMentionsFromEvent(&evt),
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
