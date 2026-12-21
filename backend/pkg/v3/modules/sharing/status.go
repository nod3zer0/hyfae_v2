package sharing

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/family"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	activitySettingsKey = "sharing.activity.v1"
	activityCap         = 500
	verificationTTL     = 5 * time.Minute
	maxContentItems     = 1000
	maxOutboxRows       = 10000
)

// RuntimeStatus supplies live composition-root facts that the module cannot
// own: relay connections, data-saver posture, and WebRTC sessions. Every field
// is optional; absent measurements remain unknown rather than fabricated zero.
type RuntimeStatus struct {
	ServingAllowed      func() bool
	Posture             func() string
	UsedBytes           func() int64
	DailyCapBytes       func() int64
	ConnectedRelays     func() int
	KnownRelays         func() int
	FulfillerAvailable  func() bool
	WebRTCAvailable     func() bool
	ServeCapacity       func() int
	ActiveEventServes   func() int
	ActiveBlobResources func() map[string]int
	VerifyMedia         func(context.Context, string) (int64, bool)
	Capabilities        func() []string
}

type mediaVerification struct {
	at   time.Time
	size int64
	ok   bool
}

// Status is the module's bounded local observation store and snapshot builder.
type Status struct {
	mu       sync.RWMutex
	store    repository.Store
	settings repository.SettingsRepository
	policy   *Policy
	self     string
	familyID string
	roster   *family.DeviceList
	runtime  RuntimeStatus
	now      func() time.Time

	activity  []network.ServeObservation
	lastSaved time.Time
	verified  map[string]mediaVerification
	remote    map[string]nostr.Event
}

func newStatus(store repository.Store, policy *Policy, self string, now func() time.Time) *Status {
	if now == nil {
		now = time.Now
	}
	s := &Status{
		store: store, policy: policy, self: self, familyID: self, now: now,
		verified: map[string]mediaVerification{}, remote: map[string]nostr.Event{},
	}
	if store != nil {
		s.settings = store.Settings()
		if raw, err := s.settings.Get(context.Background(), activitySettingsKey); err == nil && raw != "" {
			_ = json.Unmarshal([]byte(raw), &s.activity)
		}
	}
	return s
}

func (s *Status) setAvailability(list *family.DeviceList) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roster = list
	if list != nil {
		s.familyID = list.Family
	}
}

func (s *Status) setRuntime(runtime RuntimeStatus) {
	s.mu.Lock()
	s.runtime = runtime
	s.mu.Unlock()
}

// Record appends one local-only observation and keeps a bounded rolling log.
func (s *Status) Record(observation network.ServeObservation) {
	if observation.Resource.ID() == "" || observation.Bytes < -1 {
		return
	}
	if observation.At.IsZero() {
		observation.At = s.now()
	}
	s.mu.Lock()
	s.activity = append(s.activity, observation)
	if len(s.activity) > activityCap {
		s.activity = append([]network.ServeObservation(nil), s.activity[len(s.activity)-activityCap:]...)
	}
	s.checkpointLocked(false)
	s.mu.Unlock()
}

func (s *Status) checkpointLocked(force bool) {
	if s.settings == nil || (!force && !s.lastSaved.IsZero() && s.now().Sub(s.lastSaved) < checkpointInterval) {
		return
	}
	raw, err := json.Marshal(s.activity)
	if err == nil {
		_ = s.settings.Save(context.Background(), activitySettingsKey, string(raw))
	}
	s.lastSaved = s.now()
}

func (s *Status) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkpointLocked(true)
}

func (s *Status) Activity(_ context.Context, req ActivityListRequest) ActivityListResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	limit := req.Limit
	if limit <= 0 || limit > activityCap {
		limit = 100
	}
	out := ActivityListResponse{Observations: []network.ServeObservation{}}
	for i := len(s.activity) - 1; i >= 0 && len(out.Observations) < limit; i-- {
		observation := s.activity[i]
		if req.Direction != "" && observation.Direction != req.Direction {
			continue
		}
		out.Observations = append(out.Observations, observation)
	}
	return out
}

func (s *Status) lastSuccess(class network.RequestClass, direction string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := len(s.activity) - 1; i >= 0; i-- {
		observation := s.activity[i]
		if observation.Class == class && observation.Direction == direction {
			return observation.At.Unix()
		}
	}
	return 0
}

func (s *Status) Snapshot(ctx context.Context) (AvailabilitySnapshot, error) {
	s.mu.RLock()
	runtime, policy, familyID, roster := s.runtime, s.policy, s.familyID, s.roster
	s.mu.RUnlock()
	now := s.now()
	snapshot := AvailabilitySnapshot{
		ObservedAt: now.Unix(), SelfPubkey: s.self, FamilyID: familyID,
		UsedBytes: -1, DailyCapBytes: -1, Devices: []DeviceStatus{},
	}
	if runtime.Posture != nil {
		snapshot.Posture = runtime.Posture()
	}
	if runtime.UsedBytes != nil {
		snapshot.UsedBytes = runtime.UsedBytes()
	}
	if runtime.DailyCapBytes != nil {
		snapshot.DailyCapBytes = runtime.DailyCapBytes()
	}
	if runtime.ConnectedRelays != nil {
		snapshot.ConnectedRelays = runtime.ConnectedRelays()
	}
	if runtime.KnownRelays != nil {
		snapshot.KnownRelays = runtime.KnownRelays()
	}
	if runtime.ServeCapacity != nil {
		snapshot.ServeCapacity = runtime.ServeCapacity()
	}
	servingAllowed, policyEnabled := true, true
	if runtime.ServingAllowed != nil {
		servingAllowed = runtime.ServingAllowed()
	}
	if policy != nil {
		policyEnabled = policy.Config().Enabled
	}
	fulfillerAvailable, webrtcAvailable := false, false
	if runtime.FulfillerAvailable != nil {
		fulfillerAvailable = runtime.FulfillerAvailable()
	}
	if runtime.WebRTCAvailable != nil {
		webrtcAvailable = runtime.WebRTCAvailable()
	}
	activeBlobs := map[string]int{}
	if runtime.ActiveBlobResources != nil {
		activeBlobs = runtime.ActiveBlobResources()
	}
	activeBlobSessions := 0
	for _, count := range activeBlobs {
		activeBlobSessions += count
	}
	activeEvents := 0
	if runtime.ActiveEventServes != nil {
		activeEvents = runtime.ActiveEventServes()
	}
	snapshot.Events = s.planeState(network.AskContent, servingAllowed && policyEnabled, fulfillerAvailable, snapshot.ConnectedRelays, activeEvents)
	snapshot.Events.LastSuccessAt = s.lastSuccess(network.AskContent, "out")
	snapshot.Media = s.planeState(network.AskBlob, servingAllowed && policyEnabled, webrtcAvailable, snapshot.ConnectedRelays, activeBlobSessions)
	snapshot.Media.LastSuccessAt = s.lastSuccess(network.AskBlob, "out")
	snapshot.Sync = PlaneStatus{Plane: "sync", State: "serving", LastSuccessAt: s.lastSuccess(network.AskContent, "in")}
	if snapshot.ConnectedRelays == 0 {
		snapshot.Sync.State = "degraded"
		snapshot.Sync.Reason = "no connected relay"
	}
	snapshot.Serving = snapshot.Events.State == "serving" || snapshot.Media.State == "serving"
	for _, reason := range []string{snapshot.Events.Reason, snapshot.Media.Reason, snapshot.Sync.Reason} {
		if reason != "" {
			snapshot.Reason = reason
			break
		}
	}
	if roster != nil {
		snapshot.RosterVersion = roster.Version
		var capabilities []string
		if runtime.Capabilities != nil {
			capabilities = runtime.Capabilities()
		}
		for pubkey, member := range roster.Members {
			device := DeviceStatus{Pubkey: pubkey, DeviceID: member.DeviceID, Revoked: member.Revoked, RosterVersion: roster.Version}
			if pubkey == s.self {
				device.Capabilities = capabilities
				if snapshot.Serving {
					device.PresenceAt = snapshot.ObservedAt
				}
			}
			snapshot.Devices = append(snapshot.Devices, device)
		}
		sort.Slice(snapshot.Devices, func(i, j int) bool { return snapshot.Devices[i].DeviceID < snapshot.Devices[j].DeviceID })
	}
	mirror, err := s.mirrorStatus(ctx)
	if err != nil {
		return AvailabilitySnapshot{}, err
	}
	snapshot.Mirror = mirror
	coverage, err := s.coverage(ctx, familyID)
	if err != nil {
		return AvailabilitySnapshot{}, err
	}
	snapshot.Coverage = coverage
	return snapshot, nil
}

func (s *Status) planeState(class network.RequestClass, allowed, transport bool, relays, active int) PlaneStatus {
	plane := "events"
	if class == network.AskBlob {
		plane = "media"
	}
	state := PlaneStatus{Plane: plane, State: "serving", Active: active}
	if s.policy != nil && !s.policy.hasServeRule(class) {
		state.State = "off"
		state.Reason = "no enabled rule serves this plane"
		return state
	}
	if !allowed {
		state.State = "paused"
		state.Reason = "sharing or device serving is paused"
		return state
	}
	if !transport {
		state.State = "off"
		state.Reason = "transport is not running"
		return state
	}
	if relays == 0 {
		state.State = "degraded"
		state.Reason = "no connected relay"
	}
	return state
}

func (p *Policy) hasServeRule(class network.RequestClass) bool {
	config := p.Config()
	if !config.Enabled {
		return false
	}
	for _, rule := range config.Rules {
		if !rule.Enabled || !rule.Serve {
			continue
		}
		if class == network.AskBlob && rule.Resource.Plane == "events" || class != network.AskBlob && rule.Resource.Plane == "media" {
			continue
		}
		return true
	}
	return false
}

func (s *Status) mirrorStatus(ctx context.Context) (MirrorStatus, error) {
	out := MirrorStatus{State: "off"}
	if s.store == nil {
		return out, nil
	}
	rows, err := s.store.Media().OutboxList(ctx, maxOutboxRows)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		switch row.State {
		case repository.MediaUploadPending:
			out.Pending++
		case repository.MediaUploadUploaded:
			out.Uploaded++
		case repository.MediaUploadFailed:
			out.Failed++
			if out.LastError == "" {
				out.LastError = row.LastError
			}
		case repository.MediaUploadCanceled:
			out.Canceled++
		}
	}
	switch {
	case out.Failed > 0:
		out.State = "degraded"
	case out.Pending > 0:
		out.State = "active"
	case out.Uploaded > 0:
		out.State = "mirrored"
	}
	return out, nil
}

func verifiedSignedEvent(note network.Note) bool {
	if len(note.Raw) == 0 {
		return false
	}
	var event nostr.Event
	if err := json.Unmarshal(note.Raw, &event); err != nil || !event.CheckID() {
		return false
	}
	valid, err := event.CheckSignature()
	return err == nil && valid && event.ID == note.ID && event.PubKey == note.Author.Node.Pubkey && event.Kind == note.Kind
}

func (s *Status) coverage(ctx context.Context, familyID string) (Coverage, error) {
	coverage := Coverage{FamilyID: familyID, Completeness: "discovered", TargetEvents: -1}
	if s.store == nil || familyID == "" {
		return coverage, nil
	}
	notes, err := s.store.Notes().ListByAuthor(ctx, familyID)
	if err != nil {
		return coverage, err
	}
	media := map[string]bool{}
	for _, note := range notes {
		if network.ProtectedResourceKind(note.Kind) || !verifiedSignedEvent(note) {
			continue
		}
		coverage.DiscoveredEvents++
		coverage.HeldEvents++
		if note.Timestamp.Unix() > coverage.LatestEventAt {
			coverage.LatestEventAt = note.Timestamp.Unix()
		}
		for _, attachment := range note.Media {
			if attachment.SHA256 != "" {
				media[attachment.SHA256] = true
			}
		}
	}
	coverage.ReferencedMedia = len(media)
	for sha := range media {
		size, ok := s.verifyMedia(ctx, sha)
		if !ok {
			continue
		}
		coverage.HeldMedia++
		coverage.MediaBytes += size
		if blob, err := s.store.Media().GetBySHA256(ctx, sha); err == nil && blob.Pinned {
			coverage.PinnedMedia++
		}
	}
	return coverage, nil
}

func (s *Status) verifyMedia(ctx context.Context, sha string) (int64, bool) {
	s.mu.RLock()
	cached, ok := s.verified[sha]
	runtime := s.runtime
	s.mu.RUnlock()
	if ok && s.now().Sub(cached.at) < verificationTTL {
		return cached.size, cached.ok
	}
	verification := mediaVerification{at: s.now()}
	if runtime.VerifyMedia != nil {
		verification.size, verification.ok = runtime.VerifyMedia(ctx, sha)
	}
	s.mu.Lock()
	s.verified[sha] = verification
	s.mu.Unlock()
	return verification.size, verification.ok
}

type resourceActivity struct {
	at    int64
	bytes int64
}

func (s *Status) activityByResource() map[string]resourceActivity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]resourceActivity{}
	for _, observation := range s.activity {
		if observation.Direction != "out" {
			continue
		}
		id := observation.Resource.ID()
		entry := out[id]
		entry.bytes += observation.Bytes
		if at := observation.At.Unix(); at > entry.at {
			entry.at = at
		}
		out[id] = entry
	}
	return out
}

func (s *Status) Content(ctx context.Context, req ContentListRequest) (ContentListResponse, error) {
	if s.store == nil {
		return ContentListResponse{Items: []ContentItem{}}, nil
	}
	s.mu.RLock()
	familyID, runtime := s.familyID, s.runtime
	s.mu.RUnlock()
	author := req.Author
	if author == "" {
		author = familyID
	}
	snapshot, err := s.Snapshot(ctx)
	if err != nil {
		return ContentListResponse{}, err
	}
	notes, err := s.store.Notes().ListByAuthor(ctx, author)
	if err != nil {
		return ContentListResponse{}, err
	}
	activity := s.activityByResource()
	activeBlobs := map[string]int{}
	if runtime.ActiveBlobResources != nil {
		activeBlobs = runtime.ActiveBlobResources()
	}
	outbox := map[string]repository.MediaUploadState{}
	if rows, err := s.store.Media().OutboxList(ctx, maxOutboxRows); err == nil {
		for _, row := range rows {
			outbox[row.CID] = row.State
		}
	}
	items := make([]ContentItem, 0, len(notes))
	media := map[string]ContentItem{}
	for _, note := range notes {
		if req.Tag != "" && !hasExactTag(note.Tags, req.Tag) {
			continue
		}
		resource := network.ResourceFromNote(note)
		shareable := s.policy.Shareable(network.ServeRequest{Class: network.AskContent, Resource: resource})
		eventServing := snapshot.Events.State == "serving"
		verified := verifiedSignedEvent(note)
		items = append(items, ContentItem{
			Resource: resource, Plane: "events", Retained: verified, Shareable: shareable,
			Seeding: verified && shareable && eventServing, LastServedAt: activity[resource.ID()].at,
			BytesServed: activity[resource.ID()].bytes,
		})
		for _, attachment := range note.Media {
			if attachment.SHA256 == "" {
				continue
			}
			if _, exists := media[attachment.SHA256]; exists {
				continue
			}
			resource := network.Resource{
				MediaSHA256: attachment.SHA256, MediaCID: attachment.CID, Author: note.Author.Node.Pubkey,
				Tags: append([]string(nil), note.Tags...), Kind: note.Kind, AuthoredAt: note.Timestamp.Unix(),
				Protected: network.ProtectedResourceKind(note.Kind),
			}
			if note.ReplyTo != nil {
				resource.ThreadID = note.ReplyTo.ID
			}
			media[attachment.SHA256] = ContentItem{Resource: resource, Plane: "media"}
		}
	}
	for sha, item := range media {
		size, retained := s.verifyMedia(ctx, sha)
		item.Retained = retained
		item.Resource.Bytes = size
		if blob, err := s.store.Media().GetBySHA256(ctx, sha); err == nil {
			item.Pinned = blob.Pinned
			item.Resource.MediaCID = blob.CID
		}
		request := network.MediaServeRequest("", sha, item.Resource.MediaCID, 0)
		request.Resource = item.Resource
		item.Shareable = s.policy.Shareable(request)
		mediaServing := snapshot.Media.State == "serving"
		item.Seeding = retained && item.Shareable && mediaServing
		item.ActiveSessions = activeBlobs[sha]
		item.MirrorState = string(outbox[item.Resource.MediaCID])
		item.LastServedAt = activity[sha].at
		item.BytesServed = activity[sha].bytes
		items = append(items, item)
	}
	filtered := items[:0]
	for _, item := range items {
		if contentFilterMatches(req.Filter, item) {
			filtered = append(filtered, item)
		}
	}
	items = filtered
	sort.Slice(items, func(i, j int) bool {
		if items[i].Resource.AuthoredAt != items[j].Resource.AuthoredAt {
			return items[i].Resource.AuthoredAt > items[j].Resource.AuthoredAt
		}
		return items[i].Resource.ID() < items[j].Resource.ID()
	})
	response := ContentListResponse{Total: len(items), Items: []ContentItem{}}
	limit := req.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > maxContentItems {
		limit = maxContentItems
	}
	if len(items) > limit {
		items = items[:limit]
	}
	response.Items = items
	return response, nil
}

func contentFilterMatches(filter string, item ContentItem) bool {
	switch filter {
	case "", "all":
		return true
	case "missing":
		return !item.Retained
	case "not-shareable":
		return !item.Shareable
	case "seeding":
		return item.Seeding
	case "active":
		return item.ActiveSessions > 0
	case "mirror-failed":
		return item.MirrorState == string(repository.MediaUploadFailed)
	case "protected":
		return item.Resource.Protected
	default:
		return false
	}
}

func hasExactTag(tags []string, wanted string) bool {
	for _, tag := range tags {
		if strings.EqualFold(tag, wanted) {
			return true
		}
	}
	return false
}

func (s *Status) validate() error {
	if s.policy == nil {
		return fmt.Errorf("sharing: status needs a policy")
	}
	return nil
}
