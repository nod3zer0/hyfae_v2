package wiki

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

const (
	KindWikiArticle      = 30818 // NIP-54 addressable wiki article
	KindWikiEndorsement  = 1985  // NIP-32 label (shared kind, own namespace)
	KindWikiMergeRequest = 818   // NIP-54 merge request: propose a revision as an update to another author's article
	KindReaction         = 7     // NIP-25 reaction (shared kind), used for merge-request accept/reject

	// WikiEndorsementNamespace scopes our endorse/debunk labels within kind 1985,
	// which is also used by pkg/twitter's postTagRepair under a different namespace
	// ("hyfae/tag-repair") — the namespace check in ParseWikiEndorsement is what keeps
	// the two from cross-parsing each other's events.
	WikiEndorsementNamespace = "hyfae/wiki-endorsement"
)

// EventCoordinate identifies one author's revision lineage under a d-tag — used for
// NIP-54's fork/defer "a" tags, which reference a coordinate rather than a specific
// event_id so the reference survives the author publishing a newer revision.
type EventCoordinate struct {
	EventID   string
	AuthorPub string
	DTag      string
}

func (c EventCoordinate) String() string {
	return fmt.Sprintf("%d:%s:%s", KindWikiArticle, c.AuthorPub, c.DTag)
}

// ParseCoordinate parses a NAIP-19-style "kind:pubkey:d" coordinate string, as found in
// an "a" tag.
func ParseCoordinate(s string) (EventCoordinate, error) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) != 3 {
		return EventCoordinate{}, fmt.Errorf("malformed coordinate %q", s)
	}
	if parts[0] != fmt.Sprintf("%d", KindWikiArticle) {
		return EventCoordinate{}, fmt.Errorf("coordinate %q is not a wiki article (kind %s, want %d)", s, parts[0], KindWikiArticle)
	}
	return EventCoordinate{AuthorPub: parts[1], DTag: parts[2]}, nil
}

// WikiArticle is the parsed/build form of a kind-30818 NIP-54 wiki article revision.
type WikiArticle struct {
	DTag    string
	Title   string
	Content string // Markdown, not the spec's AsciiDoc — see package doc for the tradeoff

	ForkOf  *EventCoordinate
	DeferOf *EventCoordinate

	// SourcePostID is a non-spec "source_post" tag recording which post (if any)
	// create_wiki_from_post derived this article from.
	SourcePostID string

	AuthorPub string
	EventID   string
	CreatedAt int64
}

// BuildWikiArticle creates an unsigned kind-30818 event. Callers are responsible for
// signing (evt.Sign) before publishing.
func BuildWikiArticle(a WikiArticle) nostr.Event {
	tags := nostr.Tags{{"d", a.DTag}}
	if a.Title != "" {
		tags = append(tags, nostr.Tag{"title", a.Title})
	}
	if a.ForkOf != nil {
		tags = append(tags,
			nostr.Tag{"e", a.ForkOf.EventID, "", "fork"},
			nostr.Tag{"a", a.ForkOf.String(), "", "fork"},
		)
	}
	if a.DeferOf != nil {
		tags = append(tags,
			nostr.Tag{"e", a.DeferOf.EventID, "", "defer"},
			nostr.Tag{"a", a.DeferOf.String(), "", "defer"},
		)
	}
	if a.SourcePostID != "" {
		tags = append(tags, nostr.Tag{"source_post", a.SourcePostID})
	}
	return nostr.Event{
		Kind:      KindWikiArticle,
		CreatedAt: nostr.Now(),
		Tags:      tags,
		Content:   a.Content,
	}
}

// ParseWikiArticle extracts a WikiArticle from a kind-30818 event.
func ParseWikiArticle(ev *nostr.Event) (*WikiArticle, error) {
	if ev.Kind != KindWikiArticle {
		return nil, fmt.Errorf("expected kind %d, got %d", KindWikiArticle, ev.Kind)
	}

	a := &WikiArticle{
		Content:   ev.Content,
		AuthorPub: ev.PubKey,
		EventID:   ev.ID,
		CreatedAt: int64(ev.CreatedAt),
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			a.DTag = tag[1]
		case "title":
			a.Title = tag[1]
		case "source_post":
			a.SourcePostID = tag[1]
		case "e":
			if len(tag) >= 4 {
				switch tag[3] {
				case "fork":
					if a.ForkOf == nil {
						a.ForkOf = &EventCoordinate{}
					}
					a.ForkOf.EventID = tag[1]
				case "defer":
					if a.DeferOf == nil {
						a.DeferOf = &EventCoordinate{}
					}
					a.DeferOf.EventID = tag[1]
				}
			}
		case "a":
			if len(tag) >= 4 {
				coord, err := ParseCoordinate(tag[1])
				if err != nil {
					continue // ignore malformed/foreign coordinates rather than failing the whole parse
				}
				switch tag[3] {
				case "fork":
					if a.ForkOf == nil {
						a.ForkOf = &EventCoordinate{}
					}
					a.ForkOf.AuthorPub, a.ForkOf.DTag = coord.AuthorPub, coord.DTag
				case "defer":
					if a.DeferOf == nil {
						a.DeferOf = &EventCoordinate{}
					}
					a.DeferOf.AuthorPub, a.DeferOf.DTag = coord.AuthorPub, coord.DTag
				}
			}
		}
	}

	if a.DTag == "" {
		return nil, fmt.Errorf("wiki article missing required d tag")
	}

	return a, nil
}

var (
	slugNonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	slugTrimDash = regexp.MustCompile(`^-+|-+$`)
)

// NormalizeSlug derives a NIP-54 d-tag from a human title: lowercased, runs of
// non-alphanumeric characters (across any script) collapsed to a single '-', leading/
// trailing dashes trimmed. Non-ASCII letters/digits (CJK, Cyrillic, etc.) pass through
// untouched rather than being stripped.
func NormalizeSlug(input string) string {
	lowered := strings.ToLower(strings.TrimSpace(input))
	collapsed := slugNonAlnum.ReplaceAllString(lowered, "-")
	return slugTrimDash.ReplaceAllString(collapsed, "")
}

// WikiLabelValue is the "l" tag value of a wiki endorsement label.
type WikiLabelValue string

const (
	WikiEndorse WikiLabelValue = "endorse"
	WikiDebunk  WikiLabelValue = "debunk"
)

// WikiEndorsement is the parsed/build form of a kind-1985 NIP-32 label expressing an
// endorse/debunk verdict on a specific wiki article revision.
type WikiEndorsement struct {
	TargetEventID    string
	TargetCoordinate string // optional "a" tag — lets the label survive the target author publishing a newer head
	Value            WikiLabelValue
	Reason           string

	LabelerPub string
	EventID    string
	CreatedAt  int64
}

// BuildWikiEndorsement creates an unsigned kind-1985 event, mirroring
// pkg/twitter/twitter.go's postTagRepair L/l tag pattern.
func BuildWikiEndorsement(e WikiEndorsement) nostr.Event {
	tags := nostr.Tags{
		{"e", e.TargetEventID},
		{"L", WikiEndorsementNamespace},
		{"l", string(e.Value), WikiEndorsementNamespace},
	}
	if e.TargetCoordinate != "" {
		tags = append(tags, nostr.Tag{"a", e.TargetCoordinate})
	}
	return nostr.Event{
		Kind:      KindWikiEndorsement,
		CreatedAt: nostr.Now(),
		Tags:      tags,
		Content:   e.Reason,
	}
}

// ParseWikiEndorsement extracts a WikiEndorsement from a kind-1985 event, validating
// the L namespace so it never misparses an unrelated kind-1985 label (e.g.
// postTagRepair's "hyfae/tag-repair" namespace) as a wiki endorsement.
func ParseWikiEndorsement(ev *nostr.Event) (*WikiEndorsement, error) {
	if ev.Kind != KindWikiEndorsement {
		return nil, fmt.Errorf("expected kind %d, got %d", KindWikiEndorsement, ev.Kind)
	}

	e := &WikiEndorsement{
		Reason:     ev.Content,
		LabelerPub: ev.PubKey,
		EventID:    ev.ID,
		CreatedAt:  int64(ev.CreatedAt),
	}

	var namespace string
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "e":
			e.TargetEventID = tag[1]
		case "a":
			e.TargetCoordinate = tag[1]
		case "L":
			namespace = tag[1]
		case "l":
			e.Value = WikiLabelValue(tag[1])
		}
	}

	if namespace != WikiEndorsementNamespace {
		return nil, fmt.Errorf("not a wiki endorsement: L namespace %q, want %q", namespace, WikiEndorsementNamespace)
	}
	if e.TargetEventID == "" {
		return nil, fmt.Errorf("wiki endorsement missing e (target) tag")
	}
	if e.Value != WikiEndorse && e.Value != WikiDebunk {
		return nil, fmt.Errorf("wiki endorsement has invalid l value %q", e.Value)
	}

	return e, nil
}

// WikiMergeRequest is the parsed/build form of a kind-818 NIP-54 merge request: a
// proposal that TargetCoordinate's author adopt ProposedEventID (one of the proposer's
// own published revisions) as an update, built on top of BaseEventID (the revision the
// proposer originally forked from). This is the "publish back" primitive — a fork
// (WikiArticle.ForkOf) is unconditional and immediate; a merge request is the optional,
// reviewable follow-up asking the original author to adopt it.
type WikiMergeRequest struct {
	TargetCoordinate EventCoordinate
	BaseEventID      string
	ProposedEventID  string
	Message          string

	ProposerPub string
	EventID     string
	CreatedAt   int64
}

// BuildWikiMergeRequest creates an unsigned kind-818 event. Callers are responsible for
// signing (evt.Sign) before publishing. The "root"/"source" e-tag markers distinguish the
// base version from the proposed version, per NIP-54's kind:818 definition.
func BuildWikiMergeRequest(m WikiMergeRequest) nostr.Event {
	tags := nostr.Tags{
		{"a", m.TargetCoordinate.String()},
		{"e", m.BaseEventID, "", "root"},
		{"e", m.ProposedEventID, "", "source"},
		{"p", m.TargetCoordinate.AuthorPub},
	}
	return nostr.Event{
		Kind:      KindWikiMergeRequest,
		CreatedAt: nostr.Now(),
		Tags:      tags,
		Content:   m.Message,
	}
}

// ParseWikiMergeRequest extracts a WikiMergeRequest from a kind-818 event.
func ParseWikiMergeRequest(ev *nostr.Event) (*WikiMergeRequest, error) {
	if ev.Kind != KindWikiMergeRequest {
		return nil, fmt.Errorf("expected kind %d, got %d", KindWikiMergeRequest, ev.Kind)
	}

	m := &WikiMergeRequest{
		Message:     ev.Content,
		ProposerPub: ev.PubKey,
		EventID:     ev.ID,
		CreatedAt:   int64(ev.CreatedAt),
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "a":
			coord, err := ParseCoordinate(tag[1])
			if err != nil {
				continue // ignore malformed/foreign coordinates rather than failing the whole parse
			}
			m.TargetCoordinate = coord
		case "e":
			if len(tag) >= 4 {
				switch tag[3] {
				case "root":
					m.BaseEventID = tag[1]
				case "source":
					m.ProposedEventID = tag[1]
				}
			}
		}
	}

	if m.TargetCoordinate.DTag == "" || m.TargetCoordinate.AuthorPub == "" {
		return nil, fmt.Errorf("wiki merge request missing target a tag")
	}
	if m.BaseEventID == "" || m.ProposedEventID == "" {
		return nil, fmt.Errorf("wiki merge request missing base/proposed e tags")
	}

	return m, nil
}

// WikiMergeResponse is the parsed form of a NIP-25 kind-7 reaction accepting or
// rejecting a specific merge request. Deliberately mirrors pkg/twitter's postLike
// reaction shape (e-tag + p-tag + "+"/"-" content) rather than inventing new semantics —
// see ParseWikiMergeResponse for how that ambiguity is resolved on the read side.
type WikiMergeResponse struct {
	MrEventID    string
	Verdict      string // "accept" | "reject"
	ResponderPub string
	EventID      string
	CreatedAt    int64
}

// BuildWikiMergeResponse creates an unsigned kind-7 reaction. Callers are responsible
// for signing (evt.Sign) before publishing.
func BuildWikiMergeResponse(mrEventID, proposerPub string, accept bool) nostr.Event {
	content := "-"
	if accept {
		content = "+"
	}
	return nostr.Event{
		Kind:      KindReaction,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", mrEventID},
			{"p", proposerPub},
		},
		Content: content,
	}
}

// ParseWikiMergeResponse extracts a WikiMergeResponse from a kind-7 event. It does not
// (and cannot, from the event's shape alone) know whether this reaction is actually
// about a merge request rather than an ordinary post like — pkg/twitter's postLike uses
// the identical e-tag/p-tag/+-content shape. Callers must additionally confirm the
// e-tagged event is a known wiki_merge_request before treating this as a real response
// (see storeWikiMergeResponse in sync.go).
func ParseWikiMergeResponse(ev *nostr.Event) (*WikiMergeResponse, error) {
	if ev.Kind != KindReaction {
		return nil, fmt.Errorf("expected kind %d, got %d", KindReaction, ev.Kind)
	}

	r := &WikiMergeResponse{ResponderPub: ev.PubKey, EventID: ev.ID, CreatedAt: int64(ev.CreatedAt)}
	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		if tag[0] == "e" {
			r.MrEventID = tag[1]
		}
	}

	switch ev.Content {
	case "+":
		r.Verdict = "accept"
	case "-":
		r.Verdict = "reject"
	default:
		return nil, fmt.Errorf("wiki merge response has unrecognized reaction content %q", ev.Content)
	}
	if r.MrEventID == "" {
		return nil, fmt.Errorf("wiki merge response missing e (target) tag")
	}

	return r, nil
}
