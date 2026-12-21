package retention

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() { module.Register(&Retention{}) }

const (
	settingsDefaults      = "retention.defaults"
	settingsOverrides     = "retention.overrides" // legacy count-only migration input
	settingsPending       = "retention.pending.v2"
	postKind              = 1
	commentKind           = 1111
	OrphanRelevanceFloor  = 0.5
	OrphanMinimumAge      = 7 * 24 * time.Hour
	ActiveInterestWindow  = 24 * time.Hour
	scheduledPassInterval = 15 * time.Minute
	maxTransientNotes     = 32
)

type RetentionConfig = repository.RetentionConfig
type RetentionLimits = repository.RetentionLimits

var DefaultPerFriend = repository.RetentionDefaultPerPerson
var DefaultPerTag = repository.RetentionDefaultPerTag
var DefaultEvictableMediaBytes = repository.RetentionDefaultMediaBytes

func DefaultRetentionConfig() RetentionConfig { return repository.DefaultRetentionConfig() }
func defaultConfig() RetentionConfig          { return DefaultRetentionConfig() }

// Retention owns confirmed cache retention only. It never owns subscriptions,
// publishes deletion, blocks a tag/person, or treats a retain skip as a
// moderation verdict. Its object inventory is repository.StorageSnapshot.
type Retention struct {
	notes          repository.NoteRepository
	follows        repository.FollowRepository
	ratings        repository.RatingRepository
	reposts        repository.RepostRepository
	settings       repository.SettingsRepository
	wotStore       repository.WoTRepository
	store          repository.Store
	retentionStore repository.RetentionRepository
	self           string

	// hooksMu guards the interests-changed listeners (network-pooling
	// ticket 11's consumer): the composition root registers its pump
	// replan hook before the engine is built, while interest.set fires
	// from op goroutines. The same mutex guards subscriptionHooks —
	// the notice-subscription change listeners (notification-forwarding
	// ticket 03's want projection) fired by the subscription ops.
	hooksMu           sync.Mutex
	interestHooks     []func()
	subscriptionHooks []func()

	// observedAuthors is the serve-read's claim source (ticket 12): the
	// authors this node's volunteered firehose has observed. The
	// storage plane's admission spares them - a claimant that
	// volunteered to serve an author's content must hold it, or the
	// serve-read's whole value evaporates the first time the
	// retention's scopes fail to name the served author. Nil keeps the
	// scopes-only admission (hosts without a forwarder).
	observedMu    sync.Mutex
	observedReads func() []string
	dataDir       string
	now           func() time.Time

	admissionMu    sync.Mutex
	planMu         sync.Mutex
	transientMu    sync.Mutex
	transient      map[string]transientNote
	diagnosticMu   sync.Mutex
	diagnostics    []repository.RetentionDiagnostic
	diagnosticKeys map[string]time.Time
	mediaMu        sync.RWMutex
	mediaEnforcer  func(context.Context) (int64, error)
	aliases        acceptedgroup.Resolver
	groupMu        sync.Mutex

	// backgroundGate reports whether background derived work (the
	// replan goroutines the set/remove ops spawn) must keep waiting:
	// true while a foreground engine op is in flight or inside the
	// quiet window after the last one. Wired by the composition root
	// to the engine's foreground-op counter; nil (tests, non-wasm
	// tiers) runs the work immediately — the gate is a scheduling
	// courtesy, never a correctness dependency.
	backgroundGate func() bool
}

// SetBackgroundGate wires the foreground-first predicate the replan
// goroutines wait on before taking the store. The composition root
// calls it once at construction; the field stays unexported so the
// gate cannot be swapped under a running replan.
func (r *Retention) SetBackgroundGate(fn func() bool) {
	r.backgroundGate = fn
}

// waitBackgroundGate blocks until the background gate opens, bounded:
// after backgroundGateWaitBound the work runs regardless — a bounded
// fight beats a permanently starved replan (the same policy the pool
// drain's stand-down uses).
func (r *Retention) waitBackgroundGate() {
	if r.backgroundGate == nil {
		return
	}
	deadline := time.Now().Add(backgroundGateWaitBound)
	for r.backgroundGate() {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

const backgroundGateWaitBound = 2 * time.Second

type transientNote struct {
	note     network.Note
	reason   string
	expires  time.Time
	sequence uint64
}

func (*Retention) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "retention", New: func() module.Module { return &Retention{} }}
}

var _ module.Provisioner = (*Retention)(nil)
var _ module.Handler = (*Retention)(nil)
var _ module.Worker = (*Retention)(nil)

var (
	_ repository.RetentionController = (*Retention)(nil)
)

func (r *Retention) Provision(ctx module.Context) error {
	r.notes, r.follows, r.ratings, r.reposts, r.settings, r.wotStore, r.store = nil, nil, nil, nil, nil, nil, ctx.Store
	r.retentionStore = nil
	if ctx.Store != nil {
		r.notes, r.follows, r.ratings, r.reposts = ctx.Store.Notes(), ctx.Store.Follows(), ctx.Store.Ratings(), ctx.Store.Reposts()
		r.settings, r.wotStore = ctx.Store.Settings(), ctx.Store.WoT()
		if holder, ok := any(ctx.Store).(interface {
			Retention() repository.RetentionRepository
		}); ok {
			r.retentionStore = holder.Retention()
		}
	}
	r.self, r.dataDir, r.now = "", ctx.DataDir, ctx.Now
	if ctx.Identity != nil {
		r.self = ctx.Identity.Pubkey()
	}
	if r.now == nil {
		r.now = time.Now
	}
	r.transient = map[string]transientNote{}
	r.diagnosticKeys = map[string]time.Time{}
	if holder, ok := any(ctx.Store).(repository.RetentionControllerStore); ok {
		holder.SetRetentionController(r)
	}
	return nil
}

func (r *Retention) Operations() []module.Operation {
	return []module.Operation{
		module.Op("get", r.handleGet), module.Op("set", r.handleSet),
		module.Op("preview", r.handlePreview), module.Op("apply", r.handleApply),
		module.Op("cancel", r.handleCancel), module.Op("run", r.handleRun),
		module.Op("diagnostics", r.handleDiagnostics), module.Op("groupPolicies", r.handleGroupPolicies),
		module.Op("interest.get", r.handleInterestGet),
		module.Op("interest.set", r.handleInterestSet),
		module.Op("interest.touch", r.handleInterestTouch),
		module.Op("subscription.set", r.handleSubscriptionSet),
		module.Op("subscription.remove", r.handleSubscriptionRemove),
		module.Op("subscription.list", r.handleSubscriptionList),
	}
}

type ScopeStatus struct {
	Scope               string          `json:"scope"`
	Kind                string          `json:"kind"`
	Explicit            bool            `json:"explicit"`
	UniqueItems         int             `json:"uniqueItems"`
	EligibleItems       int             `json:"eligibleItems"`
	RetainedItems       int             `json:"retainedItems"`
	EvictableMediaBytes *int64          `json:"evictableMediaBytes,omitempty"`
	MediaAttribution    string          `json:"mediaAttribution"`
	Limits              RetentionLimits `json:"limits"`
	Status              string          `json:"status"`
	OutOfCap            bool            `json:"outOfCap"`
}

type Candidate struct {
	ObjectID          string   `json:"objectId"`
	Kind              string   `json:"kind"`
	Author            string   `json:"author,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	AuthoredAt        int64    `json:"authoredAt"`
	Status            string   `json:"status"`
	ControllingScopes []string `json:"controllingScopes,omitempty"`
	Reason            string   `json:"reason,omitempty"`
	Tier              string   `json:"tier"`
	LikelyRefetch     bool     `json:"likelyRefetch"`
	Protected         bool     `json:"protected"`
	Bytes             int64    `json:"bytes,omitempty"`
}

type Plan struct {
	PlanID                     string                       `json:"planId"`
	Status                     string                       `json:"status"`
	PreparedAt                 int64                        `json:"preparedAt"`
	ProposedConfig             RetentionConfig              `json:"proposedConfig"`
	RequiresConfirmation       bool                         `json:"requiresConfirmation"`
	Selected                   []Candidate                  `json:"selected"`
	Removed                    []Candidate                  `json:"removed"`
	Reported                   []Candidate                  `json:"reported"`
	RetainSkips                []repository.RetainSkip      `json:"retainSkips"`
	Scopes                     []ScopeStatus                `json:"scopes"`
	UniqueCandidateCount       int                          `json:"uniqueCandidateCount"`
	ExcessUniqueItems          int                          `json:"excessUniqueItems"`
	CurrentEvictableMediaBytes int64                        `json:"currentEvictableMediaBytes"`
	TargetEvictableMediaBytes  int64                        `json:"targetEvictableMediaBytes"`
	ExcessEvictableMediaBytes  int64                        `json:"excessEvictableMediaBytes"`
	MediaSelected              []repository.MediaEviction   `json:"mediaSelected"`
	MediaState                 string                       `json:"mediaState"`
	Execution                  repository.EvictionExecution `json:"execution"`
	MediaRemovedBytes          int64                        `json:"mediaRemovedBytes"`
}

type GetResponse struct {
	Config             RetentionConfig             `json:"config"`
	StoredPosts        int                         `json:"storedPosts"`
	Pending            *Plan                       `json:"pending,omitempty"`
	ActiveInterests    []repository.ActiveInterest `json:"activeInterests"`
	GroupPolicies      []GroupPolicyStatus         `json:"groupPolicies"`
	GroupPoliciesError string                      `json:"groupPoliciesError,omitempty"`
}

func (r *Retention) handleGet(ctx context.Context, _ struct{}) (GetResponse, error) {
	if r.notes == nil {
		return GetResponse{}, fmt.Errorf("retention: no store configured")
	}
	notes, err := r.notes.List(ctx)
	if err != nil {
		return GetResponse{}, fmt.Errorf("retention: count notes: %w", err)
	}
	response := GetResponse{Config: r.config(ctx), StoredPosts: len(notes)}
	if r.retentionStore != nil {
		response.ActiveInterests, err = r.retentionStore.ListActiveInterests(ctx)
		if err != nil {
			return GetResponse{}, fmt.Errorf("retention: list interests: %w", err)
		}
	}
	if policies, err := r.groupPolicies(ctx, response.Config); err == nil {
		response.GroupPolicies = policies
	} else {
		response.GroupPolicies = []GroupPolicyStatus{}
		response.GroupPoliciesError = err.Error()
	}
	if pending, ok, err := r.pending(ctx); err != nil {
		return GetResponse{}, err
	} else if ok {
		plan, err := r.buildPlan(ctx, pending.Config, pending.PlanID)
		if err != nil {
			return GetResponse{}, err
		}
		response.Pending = &plan
	}
	return response, nil
}

type SetRequest struct {
	Config      *RetentionConfig `json:"config,omitempty"`
	Scope       string           `json:"scope,omitempty"`
	Count       int              `json:"count,omitempty"`
	Limits      *RetentionLimits `json:"limits,omitempty"`
	RemoveScope bool             `json:"removeScope,omitempty"`
	PlanID      string           `json:"planId,omitempty"`
	Confirm     bool             `json:"confirm,omitempty"`
}

type SetResponse struct {
	Status string          `json:"status"`
	Config RetentionConfig `json:"config"`
	Plan   *Plan           `json:"plan,omitempty"`
}

func (r *Retention) proposedConfig(ctx context.Context, req SetRequest) RetentionConfig {
	current := r.config(ctx)
	if req.Config != nil {
		incoming := repository.NormalizeRetentionConfig(*req.Config)
		current.PerFriend, current.PerTag = incoming.PerFriend, incoming.PerTag
		if hasRetentionLimits(req.Config.Global) {
			current.Global = incoming.Global
		}
		if hasRetentionLimits(req.Config.PersonDefaults) {
			current.PersonDefaults = incoming.PersonDefaults
		} else {
			current.PersonDefaults.MaxUniqueItems = &current.PerFriend
		}
		if hasRetentionLimits(req.Config.TagDefaults) {
			current.TagDefaults = incoming.TagDefaults
		} else {
			current.TagDefaults.MaxUniqueItems = &current.PerTag
		}
		if req.Config.Scopes != nil {
			current.Scopes = incoming.Scopes
		}
	}
	current = repository.NormalizeRetentionConfig(current)
	if req.Scope != "" {
		scope := normalizeScope(req.Scope)
		if current.Scopes == nil {
			current.Scopes = map[string]RetentionLimits{}
		}
		if req.RemoveScope || (req.Limits == nil && req.Count < 0) {
			delete(current.Scopes, scope)
		} else if req.Limits != nil {
			current.Scopes[scope] = *req.Limits
		} else {
			count := req.Count
			current.Scopes[scope] = RetentionLimits{MaxUniqueItems: &count}
		}
	}
	return repository.NormalizeRetentionConfig(current)
}

func hasRetentionLimits(limits RetentionLimits) bool {
	return limits.MaxAuthoredAgeSeconds != nil || limits.MaxUniqueItems != nil ||
		limits.MaxEvictableMediaBytes != nil || limits.MaxEvictableBytes != nil
}

func normalizeScope(scope string) string {
	if strings.HasPrefix(scope, "friend:") {
		return "person:" + strings.TrimPrefix(scope, "friend:")
	}
	if strings.HasPrefix(scope, "tag:") {
		return "exact-tag:" + strings.TrimPrefix(scope, "tag:")
	}
	return scope
}

func validScope(scope string) bool {
	return (strings.HasPrefix(scope, "person:") || strings.HasPrefix(scope, "exact-tag:") ||
		strings.HasPrefix(scope, "url:") || strings.HasPrefix(scope, "sha256:") ||
		strings.HasPrefix(scope, "group:")) && strings.Contains(scope[1:], ":") && !strings.HasSuffix(scope, ":")
}

func (r *Retention) handlePreview(ctx context.Context, req SetRequest) (Plan, error) {
	if req.Scope != "" && !validScope(normalizeScope(req.Scope)) {
		return Plan{}, fmt.Errorf("retention: scope must be person:<pubkey> or exact-tag:<tag>")
	}
	return r.buildPlan(ctx, r.proposedConfig(ctx, req), "")
}

func (r *Retention) handleSet(ctx context.Context, req SetRequest) (SetResponse, error) {
	if req.Scope != "" && !validScope(normalizeScope(req.Scope)) {
		return SetResponse{}, fmt.Errorf("retention: scope must be person:<pubkey> or exact-tag:<tag>")
	}
	proposed := r.proposedConfig(ctx, req)
	if req.Confirm && req.PlanID != "" {
		return SetResponse{}, fmt.Errorf("retention: use apply with the prepared plan id")
	}
	plan, err := r.buildPlan(ctx, proposed, "")
	if err != nil {
		return SetResponse{}, err
	}
	if plan.RequiresConfirmation {
		if err := r.savePending(ctx, pendingConfig{PlanID: plan.PlanID, Config: proposed}); err != nil {
			return SetResponse{}, err
		}
		plan.Status = "prepared-but-unapplied"
		return SetResponse{Status: "pending-confirmation", Config: r.config(ctx), Plan: &plan}, nil
	}
	if err := r.saveConfig(ctx, proposed); err != nil {
		return SetResponse{}, err
	}
	plan.Status = "applied"
	return SetResponse{Status: "applied", Config: proposed, Plan: &plan}, nil
}

type ApplyRequest struct {
	PlanID  string `json:"planId"`
	Confirm bool   `json:"confirm"`
}
type CancelRequest struct {
	PlanID string `json:"planId"`
}
type CancelResponse struct {
	Cancelled bool            `json:"cancelled"`
	Config    RetentionConfig `json:"config"`
}

func (r *Retention) handleApply(ctx context.Context, req ApplyRequest) (Plan, error) {
	if !req.Confirm || req.PlanID == "" {
		return Plan{}, fmt.Errorf("retention: explicit confirmation and planId required")
	}
	pending, ok, err := r.pending(ctx)
	if err != nil {
		return Plan{}, err
	}
	if !ok || pending.PlanID != req.PlanID {
		return Plan{}, fmt.Errorf("retention: prepared plan is absent or superseded")
	}
	if err := r.saveConfig(ctx, pending.Config); err != nil {
		return Plan{}, err
	}
	plan, err := r.executeCurrent(ctx)
	if err != nil {
		return Plan{}, fmt.Errorf("retention: applied policy with incomplete cleanup: %w", err)
	}
	plan.PlanID = req.PlanID
	if err := r.settings.Save(ctx, settingsPending, ""); err != nil {
		return Plan{}, fmt.Errorf("retention: clear applied plan: %w", err)
	}
	return plan, nil
}

func (r *Retention) handleCancel(ctx context.Context, req CancelRequest) (CancelResponse, error) {
	pending, ok, err := r.pending(ctx)
	if err != nil {
		return CancelResponse{}, err
	}
	if !ok || (req.PlanID != "" && pending.PlanID != req.PlanID) {
		return CancelResponse{Cancelled: false, Config: r.config(ctx)}, nil
	}
	if err := r.settings.Save(ctx, settingsPending, ""); err != nil {
		return CancelResponse{}, err
	}
	return CancelResponse{Cancelled: true, Config: r.config(ctx)}, nil
}

type RunRequest struct {
	SubscribedTags []string `json:"subscribedTags,omitempty"`
}
type RunResponse struct {
	Evicted           int64  `json:"evicted"`
	MediaBytesRemoved int64  `json:"mediaBytesRemoved"`
	Status            string `json:"status"`
	Plan              Plan   `json:"plan"`
}

func (r *Retention) handleRun(ctx context.Context, req RunRequest) (RunResponse, error) {
	if r.notes == nil {
		return RunResponse{}, fmt.Errorf("retention: no store configured")
	}
	// Legacy callers migrate their flat list into the backend-owned registry;
	// omitting the field leaves the registry untouched.
	if req.SubscribedTags != nil && r.retentionStore != nil {
		if err := r.retentionStore.ReplaceExactTagInterests(ctx, req.SubscribedTags, r.now().Unix()); err != nil {
			return RunResponse{}, err
		}
	}
	plan, err := r.executeCurrent(ctx)
	if err != nil {
		return RunResponse{}, err
	}
	return RunResponse{Evicted: plan.Execution.LogicalRemoved + plan.Execution.OrphansRemoved, MediaBytesRemoved: plan.MediaRemovedBytes, Status: plan.Status, Plan: plan}, nil
}

// SetObservedAuthors installs the serve-read's claim source for the
// admission plane: the authors the forwarder observed. Composition time,
// like the other installers.
func (r *Retention) SetObservedAuthors(reads func() []string) {
	r.observedMu.Lock()
	r.observedReads = reads
	r.observedMu.Unlock()
}

// observedSet snapshots the observed authors as a set for the admission's
// membership test. Nil source, empty set.
func (r *Retention) observedSet() map[string]struct{} {
	r.observedMu.Lock()
	reads := r.observedReads
	r.observedMu.Unlock()
	out := make(map[string]struct{}, 16)
	if reads == nil {
		return out
	}
	for _, a := range reads() {
		if a != "" {
			out[a] = struct{}{}
		}
	}
	return out
}

// Run executes required age/count/orphan passes and automatic media policy.
func (r *Retention) Run(ctx context.Context) error {
	_, _ = r.executeCurrent(ctx)
	ticker := time.NewTicker(scheduledPassInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			r.purgeTransient(r.now())
			_, _ = r.executeCurrent(ctx)
		}
	}
}

type DiagnosticsRequest struct {
	Limit int `json:"limit,omitempty"`
}
type DiagnosticsResponse struct {
	Rows      []repository.RetentionDiagnostic `json:"rows"`
	Semantics string                           `json:"semantics"`
}

func (r *Retention) handleDiagnostics(ctx context.Context, req DiagnosticsRequest) (DiagnosticsResponse, error) {
	rows := r.localDiagnostics(req.Limit)
	if r.retentionStore != nil {
		persisted, err := r.retentionStore.ListDiagnostics(ctx, req.Limit)
		if err == nil {
			rows = mergeDiagnostics(persisted, rows, req.Limit)
		}
	}
	return DiagnosticsResponse{Rows: rows, Semantics: "retain-skip is cache policy, never a moderation verdict; transient means explicitly readable but not durably kept"}, nil
}

type InterestGetResponse struct {
	Rows    []repository.ActiveInterest `json:"rows"`
	Sources string                      `json:"sources"`
}

func (r *Retention) handleInterestGet(ctx context.Context, _ struct{}) (InterestGetResponse, error) {
	if r.retentionStore == nil {
		return InterestGetResponse{}, fmt.Errorf("retention: active-interest store unavailable")
	}
	rows, err := r.retentionStore.ListActiveInterests(ctx)
	return InterestGetResponse{Rows: rows, Sources: "backend exact-tag registry plus live followed-author edges"}, err
}

type InterestSetRequest struct {
	Tags []string `json:"tags"`
	// Objects replaces the subscribed object set (the objects feature):
	// url and sha256 refs, each kind replaced wholesale. Nil (absent)
	// leaves the object subscriptions untouched, so a tags-only call
	// from the tag controller never clobbers them — the field is the
	// presence switch, empty slice means "unsubscribe all".
	Objects []repository.ObjectRef `json:"objects"`
}
type InterestSetResponse struct {
	Tags    []string               `json:"tags,omitempty"`
	Objects []repository.ObjectRef `json:"objects,omitempty"`
	PlanID  string                 `json:"planId,omitempty"`
}

// SubscribedTags reads the persisted exact-tag interests and returns
// the subscribed tag values — the ingestion pump's tags REQ reads this
// set at replan time (network-pooling ticket 11's consumer). Empty
// when no store is wired.
func (r *Retention) SubscribedTags() []string {
	if r.retentionStore == nil {
		return nil
	}
	rows, err := r.retentionStore.ListActiveInterests(context.Background())
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Kind == "exact-tag" && row.Subscribed && row.Value != "" {
			out = append(out, row.Value)
		}
	}
	return out
}

// NoticeInterests lists the node's active notice-scope subscriptions as
// subject values (post-notice forwarding ticket 07's notifier-surfacing
// match source): the person, tag and thread subjects whose notices are
// news for this node. Every subscription is resolved-content — the want
// projection pulls the content, not just the announcement.
// Empty when no store is wired; a read error is not a match failure, it
// surfaces nothing this round and the next notice retries.
func (r *Retention) NoticeInterests(ctx context.Context) ([]network.SubscriptionWant, error) {
	if r.retentionStore == nil {
		return nil, nil
	}
	rows, err := r.retentionStore.ListActiveInterests(ctx)
	if err != nil {
		return nil, fmt.Errorf("retention: list notice interests: %w", err)
	}
	out := make([]network.SubscriptionWant, 0, len(rows))
	for _, row := range rows {
		if !row.Subscribed || row.Value == "" {
			continue
		}
		switch row.Kind {
		case network.NoticeScopePerson, network.NoticeScopeTag, network.NoticeScopeThread, network.WatchScopeThread:
			out = append(out, network.SubscriptionWant{Kind: row.Kind, Value: row.Value})
		}
	}
	return out, nil
}

// OnInterestsChanged registers a listener fired after the subscribed
// exact-tag set changes (network-pooling ticket 11's consumer: the
// ingestion pump's tags-scoped REQ reads this set at replan time, so a
// tag follow must re-plan it — the follow module's OnFollowsChanged
// contract, applied to the other half of the feed's delivery scope).
func (r *Retention) OnInterestsChanged(fn func()) (unregister func()) {
	r.hooksMu.Lock()
	defer r.hooksMu.Unlock()
	r.interestHooks = append(r.interestHooks, fn)
	return func() {}
}

func (r *Retention) fireInterestsChanged() {
	r.hooksMu.Lock()
	hooks := append([]func(){}, r.interestHooks...)
	r.hooksMu.Unlock()
	for _, fn := range hooks {
		fn()
	}
}

// Notice-subscription ops (notification-forwarding ticket 03, resolved by
// the thread-content cutover). A subscription is an active interest of a
// notice scope kind — person-notice, exact-tag-notice, thread or the
// durable thread-content watch — so it extends the single active-interest
// mechanism, never a parallel one. What the ops add over interest.set is
// the notice-specific shape: the subject vocabulary, and the change hook
// the composition root wires to Backfill's want projection so a
// subscription change publishes — or retracts — its want once, immediately.

// subscriptionSubjects maps the ops' subject vocabulary onto the notice-scope
// kinds. The UI subscribes to subjects, not to storage kind strings.
var subscriptionSubjects = map[string]string{
	"person":         network.NoticeScopePerson,
	"tag":            network.NoticeScopeTag,
	"thread":         network.NoticeScopeThread,
	"thread-content": network.WatchScopeThread,
	"circle":         network.NoticeScopeCircle,
	"circle-replies": network.NoticeScopeCircleReplies,
	"circle-off":     network.NoticeScopeCircleOff,
}

func noticeKindForSubject(subject string) (string, error) {
	kind, ok := subscriptionSubjects[strings.TrimSpace(subject)]
	if !ok {
		return "", fmt.Errorf("retention: subscription subject must be person, tag, thread or thread-content")
	}
	return kind, nil
}

// normalizeSubscriptionValue trims the subject value the way each kind's
// sibling content path already does — tags lose their leading # and
// whitespace exactly like ReplaceExactTagInterests — and rejects empties.
func normalizeSubscriptionValue(kind, value string) string {
	value = strings.TrimSpace(value)
	if kind == network.NoticeScopeTag {
		value = strings.TrimSpace(strings.TrimPrefix(value, "#"))
	}
	return value
}

func isNoticeKind(kind string) bool {
	switch kind {
	case network.NoticeScopePerson, network.NoticeScopeTag, network.NoticeScopeThread, network.WatchScopeThread,
		network.NoticeScopeCircle, network.NoticeScopeCircleReplies, network.NoticeScopeCircleOff:
		return true
	default:
		return false
	}
}

type SubscriptionSetRequest struct {
	Subject string `json:"subject"`
	Value   string `json:"value"`
}

type SubscriptionSetResponse struct {
	Scope string `json:"scope"`
	Kind  string `json:"kind"`
}

type SubscriptionRemoveRequest struct {
	Subject string `json:"subject"`
	Value   string `json:"value"`
}

type SubscriptionRemoveResponse struct {
	Scope string `json:"scope"`
}

type SubscriptionListResponse struct {
	Rows []repository.NoticeSubscription `json:"rows"`
}

func (r *Retention) handleSubscriptionSet(ctx context.Context, req SubscriptionSetRequest) (SubscriptionSetResponse, error) {
	kind, err := noticeKindForSubject(req.Subject)
	if err != nil {
		return SubscriptionSetResponse{}, err
	}
	value := normalizeSubscriptionValue(kind, req.Value)
	if value == "" {
		return SubscriptionSetResponse{}, fmt.Errorf("retention: subscription value required")
	}
	if r.retentionStore == nil {
		return SubscriptionSetResponse{}, fmt.Errorf("retention: active-interest store unavailable")
	}
	if err := r.retentionStore.SubscribeNoticeInterest(ctx, repository.NoticeSubscription{Kind: kind, Value: value}, r.now().Unix()); err != nil {
		return SubscriptionSetResponse{}, err
	}
	// The want projection publishes (or retracts) once per change, here and
	// now — never on the next sweep tick. FIRED OFF the op path (the
	// 23:38 live run's lesson from interest.set): the reconcile signs
	// and enqueues want notes on the single connection, and a burst of
	// subscription writes must not serialize the caller behind each
	// other's reconcile. The row is persisted above; the projection
	// catches up on its own goroutine.
	//
	// But "off the op path" is not "off the connection": the replan
	// goroutines still take the single wasm connection for their
	// multi-second scans, and an ungated replan landing mid-burn is the
	// 00:52 log's remaining storm (setPlan burning its ladder while
	// the previous join's replan holds the store). backgroundGate —
	// wired by the composition root to the engine's foreground-op
	// counter — makes every spawned replan wait the same quiet window
	// the pool drain uses: foreground first, derived work after.
	go func() {
		r.waitBackgroundGate()
		r.fireSubscriptionsChanged()
	}()
	return SubscriptionSetResponse{Scope: kind + ":" + value, Kind: kind}, nil
}

func (r *Retention) handleSubscriptionRemove(ctx context.Context, req SubscriptionRemoveRequest) (SubscriptionRemoveResponse, error) {
	kind, err := noticeKindForSubject(req.Subject)
	if err != nil {
		return SubscriptionRemoveResponse{}, err
	}
	value := normalizeSubscriptionValue(kind, req.Value)
	if value == "" {
		return SubscriptionRemoveResponse{}, fmt.Errorf("retention: subscription value required")
	}
	if r.retentionStore == nil {
		return SubscriptionRemoveResponse{}, fmt.Errorf("retention: active-interest store unavailable")
	}
	if err := r.retentionStore.UnsubscribeNoticeInterest(ctx, kind, value); err != nil {
		return SubscriptionRemoveResponse{}, err
	}
	// Off the op path, same as set's: the retraction reconcile signs and
	// enqueues on the single connection — behind the same background
	// gate, so a burst of writes does not serialize the caller against
	// a replan that holds the store.
	go func() {
		r.waitBackgroundGate()
		r.fireSubscriptionsChanged()
	}()
	return SubscriptionRemoveResponse{Scope: kind + ":" + value}, nil
}

func (r *Retention) handleSubscriptionList(ctx context.Context, _ struct{}) (SubscriptionListResponse, error) {
	if r.retentionStore == nil {
		return SubscriptionListResponse{}, fmt.Errorf("retention: active-interest store unavailable")
	}
	rows, err := r.retentionStore.ListActiveInterests(ctx)
	if err != nil {
		return SubscriptionListResponse{}, err
	}
	out := []repository.NoticeSubscription{}
	for _, row := range rows {
		if !row.Subscribed || !isNoticeKind(row.Kind) {
			continue
		}
		out = append(out, repository.NoticeSubscription{Kind: row.Kind, Value: row.Value})
	}
	return SubscriptionListResponse{Rows: out}, nil
}

// OnSubscriptionsChanged registers a listener fired after a notice
// subscription changes (the composition root wires it to Backfill's
// RefreshSubscriptionWants). Deliberately a separate listener set from
// OnInterestsChanged: a subscription change does not alter the pump's
// delivery scope — its tags REQ reads exact-tag interests only — so
// piggybacking here would re-plan the pump for nothing.
func (r *Retention) OnSubscriptionsChanged(fn func()) (unregister func()) {
	r.hooksMu.Lock()
	defer r.hooksMu.Unlock()
	r.subscriptionHooks = append(r.subscriptionHooks, fn)
	slot := len(r.subscriptionHooks) - 1
	return func() {
		r.hooksMu.Lock()
		defer r.hooksMu.Unlock()
		if slot < len(r.subscriptionHooks) {
			r.subscriptionHooks[slot] = nil
		}
	}
}

func (r *Retention) fireSubscriptionsChanged() {
	r.hooksMu.Lock()
	hooks := append([]func(){}, r.subscriptionHooks...)
	r.hooksMu.Unlock()
	for _, fn := range hooks {
		if fn != nil {
			fn()
		}
	}
}

func (r *Retention) handleInterestSet(ctx context.Context, req InterestSetRequest) (InterestSetResponse, error) {
	if r.retentionStore == nil {
		return InterestSetResponse{}, fmt.Errorf("retention: active-interest store unavailable")
	}
	if req.Tags != nil {
		if err := r.retentionStore.ReplaceExactTagInterests(ctx, req.Tags, r.now().Unix()); err != nil {
			return InterestSetResponse{}, err
		}
	}
	if req.Objects != nil {
		if err := r.retentionStore.ReplaceObjectInterests(ctx, req.Objects, r.now().Unix()); err != nil {
			return InterestSetResponse{}, err
		}
	}
	if req.Tags == nil && req.Objects == nil {
		return InterestSetResponse{}, fmt.Errorf("retention: interest.set requires tags or objects")
	}
	// The replan no longer rides this op (the 23:38 live run's root):
	// executeCurrent evaluates the FULL storage-accounting snapshot
	// (every logical object, its scopes and activity), and the pump
	// replan + tag-history hooks run synchronously inside
	// fireInterestsChanged — on the wasm tier that was seconds of the
	// single connection per join, past the engine helper's whole 4s
	// deadline, so the join's write "timed out" without the handler
	// ever erroring and the subscription never existed. The interest
	// rows are persisted above; the replan is the derived consequence
	// and runs on a background goroutine, behind the background gate —
	// foreground ops first, derived work after (the pinAll burst
	// leaves N replans queued; each waits out the UI, not the other
	// way around). The plan is NOT included in this response — the
	// caller asked for the interest set, not for an eviction pass.
	go func() {
		r.waitBackgroundGate()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := r.executeCurrent(ctx); err != nil {
			log.Printf("retention: background replan after interest.set: %v", err)
		}
		log.Printf("retention: background replan finished")
		r.fireInterestsChanged()
	}()
	return InterestSetResponse{Tags: req.Tags, Objects: req.Objects}, nil
}

type InterestTouchRequest struct {
	Scope string `json:"scope"`
}

func (r *Retention) handleInterestTouch(ctx context.Context, req InterestTouchRequest) (struct{}, error) {
	if r.retentionStore == nil || !validScope(normalizeScope(req.Scope)) {
		return struct{}{}, fmt.Errorf("retention: valid active-interest scope required")
	}
	return struct{}{}, r.retentionStore.TouchActiveInterest(ctx, normalizeScope(req.Scope), r.now().Unix())
}

type pendingConfig struct {
	PlanID string          `json:"planId"`
	Config RetentionConfig `json:"config"`
}

func (r *Retention) pending(ctx context.Context) (pendingConfig, bool, error) {
	raw, err := r.settings.Get(ctx, settingsPending)
	if err != nil || raw == "" {
		return pendingConfig{}, false, nil
	}
	var pending pendingConfig
	if err := json.Unmarshal([]byte(raw), &pending); err != nil {
		return pendingConfig{}, false, fmt.Errorf("retention: decode pending plan: %w", err)
	}
	return pending, true, nil
}
func (r *Retention) savePending(ctx context.Context, pending pendingConfig) error {
	raw, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	return r.settings.Save(ctx, settingsPending, string(raw))
}

func (r *Retention) config(ctx context.Context) RetentionConfig {
	cfg := defaultConfig()
	if raw, err := r.settings.Get(ctx, settingsDefaults); err == nil && raw != "" {
		var stored RetentionConfig
		if json.Unmarshal([]byte(raw), &stored) == nil {
			cfg = repository.NormalizeRetentionConfig(stored)
		}
	}
	// Migrate the old standalone count override map only when no typed scopes
	// exist. Once typed scopes are saved they are the sole source of truth.
	if len(cfg.Scopes) == 0 {
		if raw, err := r.settings.Get(ctx, settingsOverrides); err == nil {
			var legacy map[string]int
			if json.Unmarshal([]byte(raw), &legacy) == nil {
				for scope, count := range legacy {
					if count >= 0 {
						n := count
						cfg.Scopes[normalizeScope(scope)] = RetentionLimits{MaxUniqueItems: &n}
					}
				}
			}
		}
	}
	return cfg
}

func (r *Retention) saveConfig(ctx context.Context, cfg RetentionConfig) error {
	raw, err := json.Marshal(repository.NormalizeRetentionConfig(cfg))
	if err != nil {
		return fmt.Errorf("retention: marshal config: %w", err)
	}
	if err := r.settings.Save(ctx, settingsDefaults, string(raw)); err != nil {
		return fmt.Errorf("retention: save config: %w", err)
	}
	// Remove the migration input so it can never shadow typed scopes later.
	return r.settings.Save(ctx, settingsOverrides, "{}")
}

func planID(cfg RetentionConfig) string {
	raw, _ := json.Marshal(cfg)
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:8])
}
