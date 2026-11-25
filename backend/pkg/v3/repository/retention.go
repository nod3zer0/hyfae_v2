package repository

import (
	"context"
	"errors"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// ErrRetentionLimit is a refusal to durably retain an object under the active
// account's confirmed cache policy. It is deliberately separate from a
// moderation verdict: it creates no tombstone, block, mute, or network request.
var ErrRetentionLimit = errors.New("durable retention refused by cache limit")

// RetainSkipError carries typed public reason/status through an explicit read
// without serializing a storage implementation detail.
type RetainSkipError struct {
	Reason, Scope string
	Transient     bool
}

func (e *RetainSkipError) Error() string { return "retain-skip: " + e.Reason }
func (e *RetainSkipError) Unwrap() error { return ErrRetentionLimit }

// IsRetainSkip identifies an expected background-ingestion skip without
// confusing it with the user's standing moderation verdicts.
func IsRetainSkip(err error) bool { return errors.Is(err, ErrRetentionLimit) }

// IsIngestSkip is the common subscriber gate for expected local policy skips.
func IsIngestSkip(err error) bool { return IsStandingVerdict(err) || IsRetainSkip(err) }

const (
	RetentionDefaultPerPerson        = 100
	RetentionDefaultPerTag           = 200
	RetentionDefaultMediaBytes int64 = 2 * 1024 * 1024 * 1024
)

// RetentionLimits uses pointers because nil (inherit/unlimited, depending on
// scope) and an explicit zero are different policy choices. Age is expressed
// in signed/authored-event seconds, never download or last-viewed time.
type RetentionLimits struct {
	MaxAuthoredAgeSeconds  *int64 `json:"maxAuthoredAgeSeconds,omitempty"`
	MaxUniqueItems         *int   `json:"maxUniqueItems,omitempty"`
	MaxEvictableMediaBytes *int64 `json:"maxEvictableMediaBytes,omitempty"`
}

// GroupLineage records how exact-member settings relate to a regrouped
// membership. Sources remain inspectable after the old group disappears.
type GroupLineage struct {
	InheritedFromScopes []string `json:"inheritedFromScopes,omitempty"`
	ConflictingScopes   []string `json:"conflictingScopes,omitempty"`
	Reason              string   `json:"reason,omitempty"`
}

// RetentionConfig is persisted by the retention module. PerFriend and PerTag
// retain the existing public/default vocabulary; the typed defaults and scopes
// add global, exact-person and exact-tag age/count/media policy.
type RetentionConfig struct {
	PerFriend      int                        `json:"perFriend"`
	PerTag         int                        `json:"perTag"`
	Global         RetentionLimits            `json:"global"`
	PersonDefaults RetentionLimits            `json:"personDefaults"`
	TagDefaults    RetentionLimits            `json:"tagDefaults"`
	Scopes         map[string]RetentionLimits `json:"scopes,omitempty"`
	GroupLineage   map[string]GroupLineage    `json:"groupLineage,omitempty"`
}

func DefaultRetentionConfig() RetentionConfig {
	person, tag := RetentionDefaultPerPerson, RetentionDefaultPerTag
	media := RetentionDefaultMediaBytes
	return RetentionConfig{
		PerFriend: person, PerTag: tag,
		Global:         RetentionLimits{MaxEvictableMediaBytes: &media},
		PersonDefaults: RetentionLimits{MaxUniqueItems: &person},
		TagDefaults:    RetentionLimits{MaxUniqueItems: &tag},
		Scopes:         map[string]RetentionLimits{},
		GroupLineage:   map[string]GroupLineage{},
	}
}

// NormalizeRetentionConfig applies only installation defaults. Explicit zero
// in any typed limit remains zero. Legacy nonpositive perFriend/perTag values
// retain their old fallback behavior.
func NormalizeRetentionConfig(c RetentionConfig) RetentionConfig {
	d := DefaultRetentionConfig()
	if c.GroupLineage == nil {
		c.GroupLineage = map[string]GroupLineage{}
	}
	if c.PerFriend <= 0 {
		c.PerFriend = d.PerFriend
	}
	if c.PerTag <= 0 {
		c.PerTag = d.PerTag
	}
	if c.Global.MaxEvictableMediaBytes == nil {
		c.Global.MaxEvictableMediaBytes = d.Global.MaxEvictableMediaBytes
	}
	if c.PersonDefaults.MaxUniqueItems == nil {
		c.PersonDefaults.MaxUniqueItems = &c.PerFriend
	}
	if c.TagDefaults.MaxUniqueItems == nil {
		c.TagDefaults.MaxUniqueItems = &c.PerTag
	}
	if c.Scopes == nil {
		c.Scopes = map[string]RetentionLimits{}
	}
	return c
}

// AdmissionPurpose distinguishes automatic ingestion from one explicit read.
type AdmissionPurpose string

const (
	AdmissionBackground AdmissionPurpose = "background"
	AdmissionExplicit   AdmissionPurpose = "explicit"
)

type RetainSkip struct {
	ObjectID string `json:"objectId"`
	Kind     string `json:"kind"`
	Reason   string `json:"reason"`
	Scope    string `json:"scope,omitempty"`
	Status   string `json:"status"`
	NotKept  bool   `json:"notKept"`
}

type AdmissionDecision struct {
	Allowed       bool            `json:"allowed"`
	Transient     bool            `json:"transient"`
	Reason        string          `json:"reason,omitempty"`
	Scope         string          `json:"scope,omitempty"`
	SelectedMedia []MediaEviction `json:"selectedMedia,omitempty"`
}

type MediaAdmission struct {
	SHA256     string
	CID        string
	Size       int64
	Author     string
	Tags       []string
	AuthoredAt int64
	Purpose    AdmissionPurpose
}

type MediaEviction struct {
	CID    string `json:"cid"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	Tier   string `json:"tier"`
	Scope  string `json:"scope,omitempty"`
}

type MediaPolicyPlan struct {
	CurrentUniqueBytes int64           `json:"currentUniqueBytes"`
	TargetUniqueBytes  int64           `json:"targetUniqueBytes"`
	ExcessUniqueBytes  int64           `json:"excessUniqueBytes"`
	Selected           []MediaEviction `json:"selected"`
}

type RetentionDiagnostic struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	ObjectID  string `json:"objectId"`
	Scope     string `json:"scope,omitempty"`
	Reason    string `json:"reason"`
	Detail    string `json:"detail,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

type ActiveInterest struct {
	Scope      string `json:"scope"`
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	Subscribed bool   `json:"subscribed"`
	// NotifyOnly is the per-subscription notify-only vs fetch-everything
	// distinction (notification-forwarding ticket 03). Meaningful only on the
	// notice scope kinds (person-notice, exact-tag-notice, thread); the
	// content kinds always read false.
	NotifyOnly   bool  `json:"notifyOnly"`
	UpdatedAt    int64 `json:"updatedAt"`
	LastActivity int64 `json:"lastActivity"`
}

// NoticeSubscription is one notice-scope subscription the backend records in
// retention_active_interests (notification-forwarding ticket 03). Kind is one
// of the network.NoticeScope* kinds — person-notice, exact-tag-notice,
// thread — and Value the subject: an author pubkey, an exact tag, or a thread
// root event ID (Note.ReplyTo.Root).
type NoticeSubscription struct {
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	NotifyOnly bool   `json:"notifyOnly"`
}

type EvictionExecution struct {
	LogicalRemoved     int64    `json:"logicalRemoved"`
	OrphansRemoved     int64    `json:"orphansRemoved"`
	RebuildableRemoved int64    `json:"rebuildableRemoved"`
	SkippedProtected   int64    `json:"skippedProtected"`
	RemovedObjectIDs   []string `json:"removedObjectIds,omitempty"`
	SkippedObjectIDs   []string `json:"skippedObjectIds,omitempty"`
}

// RetentionRepository contains only account-local enforcement, diagnostics,
// and active-interest persistence. It is optional on lightweight stores.
type RetentionRepository interface {
	ReplaceExactTagInterests(ctx context.Context, tags []string, at int64) error
	// ReplaceObjectInterests replaces the subscribed object set (the
	// objects feature): the url and sha256 kinds are each replaced
	// wholesale from the request — unsubscribed rows keep their
	// last-activity history, the same semantics ReplaceExactTagInterests
	// applies to tags.
	ReplaceObjectInterests(ctx context.Context, objects []ObjectRef, at int64) error
	ListActiveInterests(ctx context.Context) ([]ActiveInterest, error)
	TouchActiveInterest(ctx context.Context, scope string, at int64) error
	// SubscribeNoticeInterest upserts one notice-scope subscription
	// (notification-forwarding ticket 03): scope = kind:value, subscribed=1,
	// notify_only per the subscription. Distinct scopes from the content
	// kinds (person:<pk> vs person-notice:<pk>), so a notice subscription
	// never widens what the retention policy keeps.
	SubscribeNoticeInterest(ctx context.Context, sub NoticeSubscription, at int64) error
	// UnsubscribeNoticeInterest removes the notice-scope row outright —
	// unlike the exact-tag registry's subscribed=0 soft-off, thread roots
	// are unbounded, so dead subscription rows are not kept. The want
	// ledger row outlives the interest row on purpose: Backfill reads the
	// orphan there and supersedes its handle with a Retracted edition
	// before clearing it.
	UnsubscribeNoticeInterest(ctx context.Context, kind, value string) error
	ApplyEvictions(ctx context.Context, self string, objects []LogicalObject, orphans []OrphanAnnotation, rebuildable []string) (EvictionExecution, error)
	RecordDiagnostic(ctx context.Context, diagnostic RetentionDiagnostic) error
	ListDiagnostics(ctx context.Context, limit int) ([]RetentionDiagnostic, error)
}

// RetentionController is the backend-resident enforcement seam shared by note
// ingestion, explicit reads and the media module. Transient entries are fixed-
// TTL, bounded read results; they never become durable retained notes.
type RetentionController interface {
	AdmitNote(ctx context.Context, note network.Note, purpose AdmissionPurpose) (AdmissionDecision, error)
	AdmitWikiRevision(ctx context.Context, revision WikiRevision, purpose AdmissionPurpose) (AdmissionDecision, error)
	AdmitMedia(ctx context.Context, admission MediaAdmission) (AdmissionDecision, error)
	MediaPolicy(ctx context.Context) (MediaPolicyPlan, error)
	StoreTransientNote(note network.Note, reason string) bool
	TransientNote(id string) (network.Note, string, bool)
	RecordRetentionDiagnostic(ctx context.Context, diagnostic RetentionDiagnostic)
	SetMediaEnforcer(func(context.Context) (int64, error))
}

// RetentionControllerStore is installed at composition/provisioning time; no
// public operation accepts a repository, account, DSN, or filesystem path.
type RetentionControllerStore interface {
	SetRetentionController(RetentionController)
	RetentionController() RetentionController
}

// TransientNoteExpiry is shared by controller implementations and tests.
const TransientNoteExpiry = 2 * time.Minute
