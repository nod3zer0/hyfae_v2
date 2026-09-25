package network

import (
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"time"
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
	// search matches against this field.
	DTag string

	// SeenOn records the relay IDs where this client received the note. It is
	// transient provenance — populated on ingest, never serialised to the wire —
	// and is what lets a reply be delivered back to the relay the parent lives on.
	SeenOn []string

	// Raw is the original signed wire form of the note, exactly as received. When
	// present it is the canonical form republished verbatim when mirroring, so the
	// author's signature is preserved rather than re-derived from these fields.
	// Like SeenOn it is transient (populated on receipt, never a wire field of its
	// own) and is retained by the NoteStore; a locally-authored note leaves it
	// empty until the wire layer signs and fills it.
	Raw []byte

	// Media attachments carried by this note (NIP-92 imeta), Hyfae P2P
	// extensions (CID, FallbackURL) included. Populated on ingest from the
	// event's imeta tags, and stamped back onto the event by the post module
	// when authoring — the two directions can never drift because they
	// share the same conversion in the module.
	Media []MediaAttachment

	// Anchor is the comment's text-span anchor (quote/prefix/suffix) when
	// it discusses a span of its root's text rather than the whole root —
	// the ui-rework context-note model. Populated from the event's anchor
	// tags at ingest and re-derived from Raw on repository reads, exactly
	// Media's own rule. Nil on ordinary freeform comments and on any note
	// that isn't a comment at all.
	Anchor *Anchor `json:"anchor,omitempty"`

}

// MediaAttachment is one attachment on a note. NIP-92 imeta tags give the
// interoperable core (URL, MIMEType, SHA256, dimensions, blurhash); Hyfae
// extends it with the P2P fields a swarm-enabled client needs to fetch
// the blob off-relay (CID for Bitswap, FallbackURL for a Yggdrasil-served
// mirror).
type MediaAttachment struct {
	URL         string `json:"url,omitempty"`
	CID         string `json:"cid,omitempty"`
	FallbackURL string `json:"fallbackUrl,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Blurhash    string `json:"blurhash,omitempty"`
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
