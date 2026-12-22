package network

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type Note struct {
	ID        string
	Content   string
	Timestamp time.Time
	Author    social.Contact
	Kind      int

	// ReplyTo points at the note this one answers, or nil for a top-level post.
	// Its presence is what makes a note a thread reply; nothing branches on Kind.
	ReplyTo *NoteRef
	// Mentions are pubkeys this note explicitly addresses (p-tags). Together with
	// ReplyTo.Author they form the note's recipient set for inbox delivery.
	Mentions []string
	// Tags are topic hashtags (the Nostr "t" tag), e.g. "nostr", "golang". They
	// drive topical relay selection: a note is published to the relays where its
	// tags are most active, and reading a tag queries those same relays.
	Tags []string

	// DTag is the "d" tag of a parameterized-replaceable event — the stable
	// identifier addressing one article/channel/etc. across its author's
	// revisions (e.g. a NIP-54 wiki article). The (kind, DTag, author) triple
	// is how a peer asks for a revision it doesn't hold, so WantList's d-tag
	// search matches against that field.
	DTag string

	// ExtraTags carries the note's full Nostr tag array beyond the
	// fields above (everything that is not a t-tag or the d-tag) —
	// the raw, ordered pairs exactly as received or as built. It is
	// transient like SeenOn: populated at conversion and never a wire
	// field of its own, but unlike SeenOn it round-trips through
	// SignNote, because the coordination family's filterable
	// projection rides it (a want-list's k/e/p/t/i/since/until/
	// limit/handle tags — the grammar a generic relay client can
	// filter on without understanding the content JSON,
	// relays-as-trackers ticket 25).
	ExtraTags nostr.Tags

	// SeenOn records the relay IDs where the client received the note. It is
	// transient provenance — populated on ingest, never serialized on the wire —
	// and lets a reply be delivered back to the relay the parent lives on.
	SeenOn []string

	// ArrivedAt is the node's own arrival clock for this note (the value
	// notes.ingested_at stores). Transient, never a wire field: nil means
	// "stamp the store's now" (the overwhelmingly common case), a value
	// set by a caller overrides it — the backfill's re-ingest paths use
	// the original arrival when they know it, and the harnesses use it
	// to observe the gather's arrival bound directly.
	ArrivedAt *time.Time

	// Raw is the original signed wire form of the note, exactly as received. When
	// present it is the canonical form republished verbatim when mirroring, so the
	// author's signature is preserved rather than re-derived from these fields.
	// Like SeenOn it is transient (populated on receipt, never a wire field of its
	// own) and is retained by the NoteStore; a locally-authored note leaves it
	// empty until the wire layer signs and fills it.
	Raw []byte

	// Media attachments carried by this note (NIP-92 imeta), Hyfae P2P
	// extensions (CID, FallbackURLs) included. Populated on ingest from the
	// event's imeta tags, and stamped back onto the event by the post module
	// when authoring — the two directions can never drift because they
	// share the same conversion in the module.
	Media []MediaAttachment

	// ContentWarnings carries the author's NIP-36 categories without the cw-
	// prefix. It is signed post metadata, not a community label or vote.
	ContentWarnings []string

	// URLs are the link objects the note declares (the objects feature,
	// .scratch/objects/spec.md): absolute http(s) URLs extracted from the
	// body at compose time and stamped as "r" tags, light-normalized so
	// two spellings of one resource are one object. Populated on ingest
	// from the event's r tags and re-derived from Raw on repository reads
	// (Media's own rule); the census and the object feed slices read the
	// same values from the note_urls junction, which the store writes at
	// save from this field.
	URLs []string `json:"urls,omitempty"`

	// Anchor is the comment's text-span anchor (quote/prefix/suffix) when
	// it discusses a span of its root's text rather than the whole root —
	// the ui-rework context-note model. Populated from the event's anchor
	// tags at ingest and re-derived from Raw on repository reads, exactly
	// Media's own rule. Nil on ordinary freeform comments and on any note
	// that isn't a comment at all.
	Anchor *Anchor `json:"anchor,omitempty"`

	// QuoteID is the original event named by NIP-18's `q` tag.
	// It is independent of ReplyTo: quote commentary is an ordinary
	// kind-1 post in feeds, never a comment on the original.
	QuoteID string `json:"quoteId,omitempty"`

	// EventCoordinate is the NIP-52 calendar address referenced by an `a`
	// tag, used when an ordinary post mentions an event.
	EventCoordinate string `json:"eventCoordinate,omitempty"`
	// Geohash is the author's explicit approximate location (`g` tag).
	Geohash string `json:"g,omitempty"`
	// Lang is the note's self-reported language (NIP-32 label, the
	// i18n spec's ticket 03): empty means unspecified — never
	// "English". Populated from the event's l tags at ingest and
	// re-derived from Raw on repository reads, Anchor's own rule.
	// Normalized to lowercase on both paths, so exactly one spelling
	// of a language ever reaches a caller.
	Lang string `json:"lang,omitempty"`
}

// MediaAttachment is one attachment on a note. NIP-92 imeta tags give the
// interoperable core (URL, MIMEType, SHA256, dimensions, blurhash); Hyfae
// adds its content-addressed CID and an ordered list of direct-file mirrors.
type MediaAttachment struct {
	URL          string   `json:"url,omitempty"`
	CID          string   `json:"cid,omitempty"`
	FallbackURLs []string `json:"fallbackUrls,omitempty"`
	SHA256       string   `json:"sha256,omitempty"`
	MIMEType     string   `json:"mimeType,omitempty"`
	Width        int      `json:"width,omitempty"`
	Height       int      `json:"height,omitempty"`
	Blurhash     string   `json:"blurhash,omitempty"`
}

// ValidGeohash reports whether value is a lowercase standard geohash of at
// most 12 characters, the NIP-52 `g` tag's interoperable form.
func ValidGeohash(value string) bool {
	if value == "" || len(value) > 12 {
		return false
	}
	for _, r := range value {
		if !strings.ContainsRune("0123456789bcdefghjkmnpqrstuvwxyz", r) {
			return false
		}
	}
	return true
}

// NoteFromEvent builds the storage representation of a signed kind:1
// event, tags normalized — the one place a nostr.Event becomes a Note
// outside a module. The post module's own noteFromEvent mirrors this
// shape (it predates the shared copy; both normalize identically so
// rows can never drift by origin). Added for the implicit-endorsement
// path: a kind:6 repost embeds the original event in its content, and
// materializing that original needs the same normalization any other
// ingested note gets.
// PersonMentionsFromEvent returns unique lowercase pubkeys named by lowercase
// p tags. Uppercase P is NIP-22 context, not a person mention.
func PersonMentionsFromEvent(evt *nostr.Event) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, tag := range evt.Tags {
		if len(tag) < 2 || tag[0] != "p" || tag[1] == "" {
			continue
		}
		pubkey := strings.ToLower(tag[1])
		if _, ok := seen[pubkey]; ok {
			continue
		}
		seen[pubkey] = struct{}{}
		out = append(out, pubkey)
	}
	return out
}

func NoteFromEvent(evt nostr.Event) Note {
	var tags []string
	for tag := range evt.Tags.FindAll("t") {
		tags = append(tags, tag[1])
	}
	raw, _ := json.Marshal(evt)
	n := Note{
		ID:              evt.ID,
		Content:         evt.Content,
		Timestamp:       evt.CreatedAt.Time(),
		Author:          social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:            evt.Kind,
		Tags:            normalizeTags(tags),
		ExtraTags:       evt.Tags,
		Raw:             raw,
		Media:           MediaFromEvent(&evt),
		ContentWarnings: ContentWarningsFromEvent(&evt),
		URLs:            URLsFromEvent(&evt),
		Mentions:        PersonMentionsFromEvent(&evt),
	}
	if d := evt.Tags.GetD(); d != "" {
		n.DTag = d // the parameterized-replaceable address (watermark's ISO week, wiki articles)
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "a":
			if strings.HasPrefix(tag[1], "31923:") {
				n.EventCoordinate = tag[1]
			}
		case "g":
			if ValidGeohash(tag[1]) {
				n.Geohash = tag[1]
			}
		}
	}
	n.Lang = LangFromEvent(&evt)
	n.QuoteID = QuoteIDFromEvent(&evt)
	return n
}

// NoteFromRaw converts a stored wire event into a Note with ONE
// json.Unmarshal. The per-field helpers (MediaFromNoteRaw,
// URLsFromNoteRaw, LangFromNoteRaw, QuoteIDFromNoteRaw) each re-parse
// the same bytes; on the wasm tier every parse is a synchronous call
// holding the worker, and the materialized feed pools' rebuild — which
// runs over the whole recent-notes table every debounce window — was
// paying five parses per row (~7000 unmarshals across a 1430-note
// replay): seconds of captive worker per rebuild, every two seconds,
// stretching every ingest and timing out every racing UI op. One parse
// per row is the fix's whole shape.
func NoteFromRaw(raw []byte) (Note, bool) {
	if len(raw) == 0 {
		return Note{}, false
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return Note{}, false
	}
	return NoteFromEvent(evt), true
}

// NoteRef points at another note in a thread (NIP-10). RelayHints record where
// the referenced note was seen so a reply can be delivered back to the thread.
type NoteRef struct {
	ID         string   // the note being replied to (e-tag)
	Root       string   // thread root id
	Author     string   // pubkey being replied to
	RelayHints []string // relays where the referenced note was seen
}

// NewReply builds a reply to parent. Its RelayHints are seeded from where the
// parent was seen (parent.SeenOn), so GetPublishRelays delivers the reply back to
// the relays the thread already lives on. The thread root is carried forward so
// deep replies still point at the original.
func NewReply(parent Note, author social.Contact, content string) Note {
	root := parent.ID
	if parent.ReplyTo != nil && parent.ReplyTo.Root != "" {
		root = parent.ReplyTo.Root
	}
	return Note{
		Author:    author,
		Content:   content,
		Kind:      parent.Kind,
		Timestamp: time.Now(),
		ReplyTo: &NoteRef{
			ID:         parent.ID,
			Root:       root,
			Author:     parent.Author.Node.Pubkey,
			RelayHints: parent.SeenOn,
		},
	}
}

// Recipients returns the pubkeys a note addresses: the author it replies to plus
// any explicit mentions. Empty for a top-level post. This is the set whose inbox
// relays a reply must reach, and it lets relay selection stay branch-free.
func (n Note) Recipients() []string {
	var out []string
	if n.ReplyTo != nil && n.ReplyTo.Author != "" {
		out = append(out, n.ReplyTo.Author)
	}
	out = append(out, n.Mentions...)
	return out
}

// AppendPersonMentionTags validates selected pubkeys (hex or npub), canonicalizes
// them to lowercase hex, and appends p tags only for people not already named
// by a p/P tag or in alreadyAddressed. Existing tags retain their order.
func AppendPersonMentionTags(tags nostr.Tags, pubkeys []string, alreadyAddressed ...string) (nostr.Tags, error) {
	if len(pubkeys) == 0 {
		return tags, nil
	}
	seen := make(map[string]struct{}, len(tags)+len(pubkeys))
	for _, tag := range tags {
		if len(tag) >= 2 && (tag[0] == "p" || tag[0] == "P") {
			seen[strings.ToLower(tag[1])] = struct{}{}
		}
	}
	for _, pubkey := range alreadyAddressed {
		seen[strings.ToLower(pubkey)] = struct{}{}
	}
	for _, raw := range pubkeys {
		pubkey := strings.TrimSpace(raw)
		if strings.HasPrefix(pubkey, "npub1") {
			_, decoded, err := nip19.Decode(pubkey)
			if err != nil {
				return nil, errors.New("invalid person mention public key")
			}
			var ok bool
			pubkey, ok = decoded.(string)
			if !ok {
				return nil, errors.New("invalid person mention public key")
			}
		}
		decoded, err := hex.DecodeString(pubkey)
		if err != nil || len(decoded) != 32 {
			return nil, errors.New("invalid person mention public key")
		}
		pubkey = strings.ToLower(pubkey)
		if _, ok := seen[pubkey]; ok {
			continue
		}
		seen[pubkey] = struct{}{}
		tags = append(tags, nostr.Tag{"p", pubkey})
	}
	return tags, nil
}

// normalizeTags normalizes every tag, drops empties, and dedupes while
// preserving first-occurrence order — the same "basic normalization"
// (trim + lowercase) ADR 0010 sanctions and the post module's own
// normalizeTags applies. Duplicated here because the network package
// cannot import the module that consumes it.
func normalizeTags(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		t := strings.ToLower(strings.TrimSpace(s))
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
