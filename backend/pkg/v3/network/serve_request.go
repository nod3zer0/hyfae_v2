package network

import (
	"strings"
	"time"
)

// Resource identifies the held object a requester is asking about. EventID and
// MediaSHA256 are mutually exclusive in ordinary requests; a discovery filter
// may carry only author/tag/kind constraints until candidates are resolved.
type Resource struct {
	EventID      string                `json:"eventId,omitempty"`
	MediaSHA256  string                `json:"mediaSha256,omitempty"`
	MediaCID     string                `json:"mediaCid,omitempty"`
	ThreadID     string                `json:"threadId,omitempty"`
	Author       string                `json:"author,omitempty"`
	Kind         int                   `json:"kind,omitempty"`
	Tags         []string              `json:"tags,omitempty"`
	Bytes        int64                 `json:"bytes,omitempty"`
	AuthoredAt   int64                 `json:"authoredAt,omitempty"`
	Protected    bool                  `json:"protected,omitempty"`
	Attributions []ResourceAttribution `json:"attributions,omitempty"`
}

// ResourceAttribution is one retained post/media authorship context. Shared
// media may match any public attribution instead of losing all but the first.
type ResourceAttribution struct {
	Author     string   `json:"author,omitempty"`
	ThreadID   string   `json:"threadId,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Kind       int      `json:"kind,omitempty"`
	AuthoredAt int64    `json:"authoredAt,omitempty"`
	Protected  bool     `json:"protected,omitempty"`
}

// ID returns the stable object identifier used by activity and policy traces.
func (r Resource) ID() string {
	if r.MediaSHA256 != "" {
		return r.MediaSHA256
	}
	return r.EventID
}

// ResourceFromNote preserves every policy-relevant field already normalized by
// the note ingest path. Protected kinds never enter generic public sharing.
func ResourceFromNote(n Note) Resource {
	threadID := ""
	if n.ReplyTo != nil {
		threadID = n.ReplyTo.ID
	}
	protected := ProtectedResourceKind(n.Kind)
	return Resource{
		EventID: n.ID, ThreadID: threadID, Author: n.Author.Node.Pubkey,
		Kind: n.Kind, Tags: append([]string(nil), n.Tags...),
		Bytes: int64(len(n.Raw)), AuthoredAt: n.Timestamp.Unix(), Protected: protected,
		Attributions: []ResourceAttribution{{
			Author: n.Author.Node.Pubkey, ThreadID: threadID, Tags: append([]string(nil), n.Tags...),
			Kind: n.Kind, AuthoredAt: n.Timestamp.Unix(), Protected: protected,
		}},
	}
}

// ProtectedResourceKind marks ciphertext/private protocol records. They may use
// their specialized delivery paths, but never the generic public serve policy.
func ProtectedResourceKind(kind int) bool {
	switch kind {
	case 8821, 1059, 21012, 21013, 21014, 21015, 21016, 21017, 21018:
		return true
	default:
		return false
	}
}

// ServeRequest is the complete policy question. DecisionRuleID is stamped from
// the Decision before reservation so a later refund cannot be charged to a
// different rule after a live policy edit.
type ServeRequest struct {
	Requester      string       `json:"requester"`
	Class          RequestClass `json:"class"`
	Resource       Resource     `json:"resource"`
	RequestedBytes int64        `json:"requestedBytes,omitempty"`
	DecisionRuleID string       `json:"-"`
	// DecisionTrace lets a transport retain the exact decision made by its gate
	// for later activity recording; it is never part of the wire request.
	DecisionTrace *Decision `json:"-"`
}

// ServeObservation is one completed local transfer fact, not a public telemetry
// payload. Direction is "out" for serving a peer and "in" for a verified fetch.
type ServeObservation struct {
	At        time.Time    `json:"at"`
	Requester string       `json:"requester"`
	Resource  Resource     `json:"resource"`
	Class     RequestClass `json:"class"`
	Direction string       `json:"direction"`
	Items     int          `json:"items"`
	Bytes     int64        `json:"bytes"`
	RuleID    string       `json:"ruleId,omitempty"`
	Reason    string       `json:"reason,omitempty"`
}

// DiscoveryResource projects a broad want into the fields that are unambiguous
// without loading candidates. Multi-value filters stay broad and are checked
// again per candidate before any Have is emitted.
func DiscoveryResource(want WantList) Resource {
	var resource Resource
	if len(want.IDs) == 1 {
		resource.EventID = want.IDs[0]
	}
	if len(want.Authors) == 1 {
		resource.Author = want.Authors[0]
	}
	if len(want.Kinds) == 1 {
		resource.Kind = want.Kinds[0]
	}
	if len(want.Tags) == 1 {
		resource.Tags = []string{want.Tags[0]}
	}
	if len(want.RefEvents) == 1 {
		resource.ThreadID = want.RefEvents[0]
	}
	return resource
}

// BareServeRequest preserves the requester/class-only form used by tests and by
// broad pre-scan decisions. Per-item response paths supply ResourceFromNote or
// the media hash before making their final decision.
func BareServeRequest(requester string, classes ...RequestClass) ServeRequest {
	class := AskContent
	if len(classes) > 0 {
		class = classes[0]
	}
	return ServeRequest{Requester: requester, Class: class}
}

// MediaServeRequest identifies one blob allocation. Bytes is the actual chunk
// or whole-file size being requested, not an advertised upper bound.
func MediaServeRequest(requester, sha256, cid string, bytes int64) ServeRequest {
	return ServeRequest{Requester: requester, Class: AskBlob, RequestedBytes: bytes, Resource: Resource{
		MediaSHA256: strings.ToLower(sha256), MediaCID: cid,
	}}
}
