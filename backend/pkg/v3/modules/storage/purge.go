package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"syscall"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// PurgeScope identifies only the owner-confirmed cache categories. Selectors
// are public content identities; no request contains an account directory, DSN,
// private key, filesystem path or cross-account account selector.
type PurgeScope string

const (
	PurgeScopePerson                PurgeScope = "person"
	PurgeScopeExactTag              PurgeScope = "exact-tag"
	PurgeScopeAcceptedGroup         PurgeScope = "accepted-group"
	PurgeScopeTimeline              PurgeScope = "timeline"
	PurgeScopeWiki                  PurgeScope = "wiki"
	PurgeScopeForeignSocialEvidence PurgeScope = "foreign-social-evidence"
	PurgeScopeMedia                 PurgeScope = "media"
	PurgeScopeMediaItem             PurgeScope = "media-item"
	PurgeScopeAllRefetchable        PurgeScope = "all-refetchable-cache"
)

// PurgePart selects logical database objects, attributed media, or both for
// person/exact-tag purges. Empty retains the original combined behavior.
type PurgePart string

const (
	PurgePartDatabase PurgePart = "database"
	PurgePartMedia    PurgePart = "media"
	PurgePartBoth     PurgePart = "both"
)

// PurgeRequest is used by both preview and execute. Execute deliberately takes
// no preview token or counts: it re-reads the live active-account manifest and
// rechecks every eligibility rule.
type PurgeRequest struct {
	Scope              PurgeScope `json:"scope"`
	Part               PurgePart  `json:"part,omitempty"`
	Pubkey             string     `json:"pubkey,omitempty"`
	Tag                string     `json:"tag,omitempty"`
	GroupKey           string     `json:"groupKey,omitempty"`
	DisplayTag         string     `json:"displayTag,omitempty"`
	CID                string     `json:"cid,omitempty"`
	SHA256             string     `json:"sha256,omitempty"`
	IncludeSharedMedia bool       `json:"includeSharedMedia,omitempty"`
	DeletePinnedMedia  bool       `json:"deletePinnedMedia,omitempty"`
}

// PurgeObjectPreview is one unique logical object from StorageSnapshot. It
// exposes signed/public metadata only, never note contents or raw events.
type PurgeObjectPreview struct {
	ObjectID      string   `json:"objectId"`
	Kind          string   `json:"kind"`
	Author        string   `json:"author"`
	LogicalBytes  int64    `json:"logicalBytes"`
	ExactTags     []string `json:"exactTags,omitempty"`
	MultiTag      bool     `json:"multiTag"`
	LikelyRefetch bool     `json:"likelyRefetch"`
}

// PurgeMediaPreview is one content-addressed physical payload, deduplicated
// across every note/tag/person reference.
type PurgeMediaPreview struct {
	CID                     string `json:"cid"`
	SHA256                  string `json:"sha256"`
	LogicalBytes            int64  `json:"logicalBytes"`
	Shared                  bool   `json:"shared"`
	RemainingHeldReferences int    `json:"remainingHeldReferences"`
	LikelyRefetch           bool   `json:"likelyRefetch"`
}

// PurgeExclusion is an aggregate, stable safe reason. Counts and logical bytes
// explain protected/shared effects without serializing protected payloads.
type PurgeExclusion struct {
	Kind           string `json:"kind"`
	Reason         string `json:"reason"`
	ObjectCount    int64  `json:"objectCount,omitempty"`
	MediaItemCount int64  `json:"mediaItemCount,omitempty"`
	LogicalBytes   int64  `json:"logicalBytes"`
}

// PurgePreviewResponse separates unique eligible objects from non-additive
// shared effects and protected exclusions.
type PurgePreviewResponse struct {
	Scope                     PurgeScope           `json:"scope"`
	Part                      PurgePart            `json:"part"`
	ActiveAccountRechecked    bool                 `json:"activeAccountRechecked"`
	Objects                   []PurgeObjectPreview `json:"objects"`
	Media                     []PurgeMediaPreview  `json:"media"`
	UniqueObjectCount         int64                `json:"uniqueObjectCount"`
	UniqueLogicalContentBytes int64                `json:"uniqueLogicalContentBytes"`
	UniqueMediaItemCount      int64                `json:"uniqueMediaItemCount"`
	UniqueMediaLogicalBytes   int64                `json:"uniqueMediaLogicalBytes"`
	MultiTagObjectCount       int64                `json:"multiTagObjectCount"`
	SharedMediaItemCount      int64                `json:"sharedMediaItemCount"`
	SharedMediaLogicalBytes   int64                `json:"sharedMediaLogicalBytes"`
	ProtectedExclusions       []PurgeExclusion     `json:"protectedExclusions"`
	LikelyRefetchObjectCount  int64                `json:"likelyRefetchObjectCount"`
	LikelyRefetchMediaCount   int64                `json:"likelyRefetchMediaCount"`
	RediscoveryGuaranteed     bool                 `json:"rediscoveryGuaranteed"`
	RediscoverySemantics      string               `json:"rediscoverySemantics"`
}

const rediscoverySemantics = "Local deletion does not block explicit retrieval, subscriptions, backfill or media precache. They may repopulate eligible data; rediscovery and old-history completeness are not guaranteed, and a zero-held author may require explicit retrieval."

// PurgeOperationError reports a failed component of the selected scope. Its
// message is intentionally coarse so filesystem and database errors cannot
// leak private paths, DSNs or payload content.
type PurgeOperationError struct {
	Scope   string `json:"scope"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PurgeExecuteResponse measures actual removals and files before/after. A
// negative PhysicalBytesReclaimed value is honest physical growth; logical
// payload deletion is never substituted for file reclamation.
type PurgeExecuteResponse struct {
	ActiveAccountRechecked      bool                            `json:"activeAccountRechecked"`
	Complete                    bool                            `json:"complete"`
	Partial                     bool                            `json:"partial"`
	UniqueObjectsRemoved        int64                           `json:"uniqueObjectsRemoved"`
	LogicalContentBytesRemoved  int64                           `json:"logicalContentBytesRemoved"`
	UniqueMediaItemsRemoved     int64                           `json:"uniqueMediaItemsRemoved"`
	MediaLogicalBytesRemoved    int64                           `json:"mediaLogicalBytesRemoved"`
	DatabaseReusablePagesBefore int64                           `json:"databaseReusablePagesBefore"`
	DatabaseReusablePagesAfter  int64                           `json:"databaseReusablePagesAfter"`
	DatabasePagesNewlyReusable  int64                           `json:"databasePagesNewlyReusable"`
	PhysicalBefore              repository.PhysicalStorageUsage `json:"physicalBefore"`
	PhysicalAfter               repository.PhysicalStorageUsage `json:"physicalAfter"`
	PhysicalBytesReclaimed      repository.ByteMeasurement      `json:"physicalBytesReclaimed"`
	Errors                      []PurgeOperationError           `json:"errors"`
	AutoCompacted               bool                            `json:"autoCompacted"`
	RediscoveryGuaranteed       bool                            `json:"rediscoveryGuaranteed"`
	RediscoverySemantics        string                          `json:"rediscoverySemantics"`
}

type purgePlan struct {
	request         PurgeRequest
	snapshot        repository.StorageSnapshot
	logical         []repository.LogicalObject
	media           []repository.MediaObject
	preview         PurgePreviewResponse
	selectedRootIDs map[string]bool
}

type purgeExclusionKey struct {
	kind   string
	reason string
}

func requestedPurgePart(request PurgeRequest) PurgePart {
	if request.Part == "" {
		return PurgePartBoth
	}
	return request.Part
}

func scopeSupportsPartSelection(scope PurgeScope) bool {
	return scope == PurgeScopePerson || scope == PurgeScopeExactTag || scope == PurgeScopeAcceptedGroup
}

func scopedMediaOnly(request PurgeRequest) bool {
	return scopeSupportsPartSelection(request.Scope) && requestedPurgePart(request) == PurgePartMedia
}

func validatePurgeRequest(request PurgeRequest) error {
	switch request.Scope {
	case PurgeScopePerson:
		if request.Pubkey == "" {
			return errors.New("person pubkey is required")
		}
	case PurgeScopeExactTag:
		if request.Tag == "" {
			return errors.New("tag is required")
		}
	case PurgeScopeAcceptedGroup:
		if request.GroupKey == "" || request.Tag == "" {
			return errors.New("groupKey and a current exact member tag are required")
		}
	case PurgeScopeMediaItem:
		if request.CID == "" && request.SHA256 == "" {
			return errors.New("media item CID or SHA256 is required")
		}
	case PurgeScopeTimeline, PurgeScopeWiki, PurgeScopeForeignSocialEvidence, PurgeScopeMedia, PurgeScopeAllRefetchable:
	default:
		return errors.New("unknown purge scope")
	}
	part := requestedPurgePart(request)
	if part != PurgePartDatabase && part != PurgePartMedia && part != PurgePartBoth {
		return errors.New("unknown purge part")
	}
	if !scopeSupportsPartSelection(request.Scope) && part != PurgePartBoth {
		return errors.New("part selection applies only to person or exact-tag purge")
	}
	return nil
}

func publicPurgeError(scope string, err error) PurgeOperationError {
	code := "operation-failed"
	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, fs.ErrPermission) || strings.Contains(lower, "permission denied"):
		code = "permission-denied"
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EFBIG),
		strings.Contains(lower, "disk is full"), strings.Contains(lower, "file too large"):
		code = "disk-full"
	case errors.Is(err, repository.ErrCompactionUnsupported):
		code = "unsupported-platform"
	}
	messages := map[string]string{
		"permission-denied":    "the operating system denied the requested local storage operation",
		"disk-full":            "the filesystem did not have enough working space",
		"unsupported-platform": "this storage platform does not support the requested operation",
		"operation-failed":     "the local storage operation failed; no remote or curated state was changed",
	}
	return PurgeOperationError{Scope: scope, Code: code, Message: messages[code]}
}

func publicPurgeRequestError(err error) error {
	// Validation errors contain only fixed operation vocabulary, not payload.
	return fmt.Errorf("storage: invalid purge request: %s", err)
}

func hasExactTag(tags []string, wanted string) bool {
	for _, tag := range tags {
		if tag == wanted {
			return true
		}
	}
	return false
}

func logicalMatches(request PurgeRequest, members map[string]bool, object repository.LogicalObject) bool {
	switch request.Scope {
	case PurgeScopePerson:
		return object.Author == request.Pubkey
	case PurgeScopeExactTag:
		return hasExactTag(object.Tags, request.Tag)
	case PurgeScopeAcceptedGroup:
		for _, tag := range object.Tags {
			if members[tag] {
				return true
			}
		}
		return false
	case PurgeScopeTimeline:
		return objectCategory(object.Kind) == "timeline"
	case PurgeScopeWiki:
		return objectCategory(object.Kind) == "wiki"
	case PurgeScopeForeignSocialEvidence:
		return objectCategory(object.Kind) == "foreign-social-evidence"
	case PurgeScopeAllRefetchable:
		return true
	default:
		return false
	}
}

func objectProtectionReason(self string, object repository.LogicalObject) string {
	if object.Kind == "dm" {
		return "protected-private-local-state"
	}
	if object.Author == self {
		return "self-authored-record"
	}
	if strings.HasPrefix(object.Kind, "declaration:alias") {
		return "curated-alias-choice-evidence"
	}
	return "protected-state-or-dependency-root"
}

func uniqueReferenceCount(media repository.MediaObject) int {
	seen := map[string]bool{}
	for _, reference := range media.References {
		seen[reference.ReferenceID] = true
	}
	return len(seen)
}

func objectReferenceID(object repository.LogicalObject) string {
	if object.SourceTable != "notes" && object.SourceTable != "wiki_revisions" {
		return ""
	}
	index := strings.LastIndex(object.ObjectID, ":")
	if index < 0 || index == len(object.ObjectID)-1 {
		return ""
	}
	return object.ObjectID[index+1:]
}

func mediaMatchesRequest(request PurgeRequest, members map[string]bool, media repository.MediaObject) bool {
	if request.Scope == PurgeScopeMediaItem {
		return request.CID != "" && media.CID == request.CID || request.SHA256 != "" && media.SHA256 == request.SHA256
	}
	for _, reference := range media.References {
		switch request.Scope {
		case PurgeScopePerson:
			if reference.Author == request.Pubkey {
				return true
			}
		case PurgeScopeExactTag:
			if hasExactTag(reference.Tags, request.Tag) {
				return true
			}
		case PurgeScopeAcceptedGroup:
			for _, tag := range reference.Tags {
				if members[tag] {
					return true
				}
			}
		case PurgeScopeAllRefetchable:
			return true
		}
	}
	return false
}

func likelyLogicalRefetch(object repository.LogicalObject, interests []repository.ActiveInterest) bool {
	for _, interest := range interests {
		if !interest.Subscribed {
			continue
		}
		switch interest.Kind {
		case "exact-tag":
			if hasExactTag(object.Tags, interest.Value) {
				return true
			}
		case "person", "author", "follow":
			if object.Author == interest.Value {
				return true
			}
		}
	}
	return false
}

func likelyMediaRefetch(media repository.MediaObject, interests []repository.ActiveInterest) bool {
	for _, reference := range media.References {
		for _, interest := range interests {
			if !interest.Subscribed {
				continue
			}
			if interest.Kind == "exact-tag" && hasExactTag(reference.Tags, interest.Value) ||
				(interest.Kind == "person" || interest.Kind == "author" || interest.Kind == "follow") && reference.Author == interest.Value {
				return true
			}
		}
	}
	return false
}

func (s *Storage) buildPurgePlan(ctx context.Context, request PurgeRequest) (purgePlan, error) {
	var plan purgePlan
	if err := validatePurgeRequest(request); err != nil {
		return plan, publicPurgeRequestError(err)
	}
	snapshot, err := s.snapshot(ctx) // active authenticated account recheck
	if err != nil {
		return plan, errors.New("active-account storage manifest unavailable")
	}
	plan.request = request
	plan.snapshot = snapshot
	members := map[string]bool{}
	if request.Scope == PurgeScopeAcceptedGroup {
		if s.aliases == nil {
			return plan, errors.New("accepted-group data is unavailable; exact-tag purge remains available")
		}
		group, resolveErr := acceptedgroup.Resolve(ctx, s.aliases, request.Tag)
		if resolveErr != nil {
			return plan, errors.New("accepted-group data could not be resolved; exact-tag purge remains available")
		}
		if group.ID != request.GroupKey || len(group.Members) < 2 {
			return plan, errors.New("accepted-group membership changed; review a fresh preview instead of purging stale membership")
		}
		for _, member := range group.Members {
			members[member] = true
		}
	}
	plan.selectedRootIDs = map[string]bool{}
	plan.preview = PurgePreviewResponse{
		Scope: request.Scope, Part: requestedPurgePart(request), ActiveAccountRechecked: true,
		Objects: []PurgeObjectPreview{}, Media: []PurgeMediaPreview{}, ProtectedExclusions: []PurgeExclusion{},
		RediscoveryGuaranteed: false, RediscoverySemantics: rediscoverySemantics,
	}
	interests := []repository.ActiveInterest{}
	if s.retention != nil {
		interests, err = s.retention.ListActiveInterests(ctx)
		if err != nil {
			return plan, errors.New("active-interest manifest unavailable")
		}
	}
	exclusions := map[purgeExclusionKey]*PurgeExclusion{}
	exclude := func(kind, reason string, bytes int64, logical, media bool) {
		key := purgeExclusionKey{kind: kind, reason: reason}
		row := exclusions[key]
		if row == nil {
			row = &PurgeExclusion{Kind: kind, Reason: reason}
			exclusions[key] = row
		}
		if logical {
			row.ObjectCount++
		}
		if media {
			row.MediaItemCount++
		}
		row.LogicalBytes += bytes
	}

	heldRoots := map[string]bool{}
	for _, object := range snapshot.LogicalObjects {
		if referenceID := objectReferenceID(object); referenceID != "" {
			heldRoots[referenceID] = true
		}
	}
	if request.Scope != PurgeScopeMedia && request.Scope != PurgeScopeMediaItem && !scopedMediaOnly(request) {
		for _, object := range snapshot.LogicalObjects {
			if !logicalMatches(request, members, object) {
				continue
			}
			if object.Protected {
				exclude(object.Kind, objectProtectionReason(s.scope.SelfPubkey, object), object.ContentBytes, true, false)
				continue
			}
			plan.logical = append(plan.logical, object)
			if referenceID := objectReferenceID(object); referenceID != "" {
				plan.selectedRootIDs[referenceID] = true
			}
			likely := likelyLogicalRefetch(object, interests)
			multiTag := len(object.Tags) > 1
			plan.preview.Objects = append(plan.preview.Objects, PurgeObjectPreview{
				ObjectID: object.ObjectID, Kind: object.Kind, Author: object.Author,
				LogicalBytes: object.ContentBytes, ExactTags: append([]string(nil), object.Tags...),
				MultiTag: multiTag, LikelyRefetch: likely,
			})
			plan.preview.UniqueObjectCount++
			plan.preview.UniqueLogicalContentBytes += object.ContentBytes
			if multiTag {
				plan.preview.MultiTagObjectCount++
			}
			if likely {
				plan.preview.LikelyRefetchObjectCount++
			}
		}
	}

	dedicatedMediaSelection := request.Scope == PurgeScopeMedia || request.Scope == PurgeScopeMediaItem || scopedMediaOnly(request)
	seenMedia := map[string]bool{}
	for _, media := range snapshot.Media {
		if scopeSupportsPartSelection(request.Scope) && requestedPurgePart(request) == PurgePartDatabase {
			continue
		}
		identity := media.CID + "\x00" + media.SHA256
		if seenMedia[identity] {
			continue
		}
		seenMedia[identity] = true
		shared := uniqueReferenceCount(media) > 1
		matches := request.Scope == PurgeScopeMedia || request.Scope == PurgeScopeAllRefetchable || mediaMatchesRequest(request, members, media)
		selectedReference := false
		remaining := map[string]bool{}
		for _, reference := range media.References {
			if plan.selectedRootIDs[reference.ReferenceID] {
				selectedReference = true
			}
			if heldRoots[reference.ReferenceID] && !plan.selectedRootIDs[reference.ReferenceID] {
				remaining[reference.ReferenceID] = true
			}
			if request.Scope == PurgeScopeTimeline || request.Scope == PurgeScopeWiki || request.Scope == PurgeScopeForeignSocialEvidence {
				if plan.selectedRootIDs[reference.ReferenceID] {
					matches = true
				}
			}
		}
		if !matches && !selectedReference {
			continue
		}
		remainingHeld := len(remaining)
		if shared {
			plan.preview.SharedMediaItemCount++
			plan.preview.SharedMediaLogicalBytes += media.LogicalSize
		}
		if remainingHeld > 0 && !dedicatedMediaSelection {
			exclude("media", "valid-held-reference-remains", media.LogicalSize, false, true)
			continue
		}
		selfAuthored := false
		for _, reference := range media.References {
			selfAuthored = selfAuthored || reference.Author == s.scope.SelfPubkey
		}
		if selfAuthored && request.Scope != PurgeScopeMediaItem {
			exclude("media", "self-authored-media", media.LogicalSize, false, true)
			continue
		}
		if media.Pinned && !(request.Scope == PurgeScopeMediaItem && request.DeletePinnedMedia) {
			exclude("media", "explicitly-pinned-media", media.LogicalSize, false, true)
			continue
		}
		if shared && !request.IncludeSharedMedia && dedicatedMediaSelection {
			exclude("media", "shared-media-dedicated-opt-in-required", media.LogicalSize, false, true)
			continue
		}
		likely := likelyMediaRefetch(media, interests)
		plan.media = append(plan.media, media)
		plan.preview.Media = append(plan.preview.Media, PurgeMediaPreview{
			CID: media.CID, SHA256: media.SHA256, LogicalBytes: media.LogicalSize,
			Shared: shared, RemainingHeldReferences: remainingHeld, LikelyRefetch: likely,
		})
		plan.preview.UniqueMediaItemCount++
		plan.preview.UniqueMediaLogicalBytes += media.LogicalSize
		if likely {
			plan.preview.LikelyRefetchMediaCount++
		}
	}

	for _, row := range exclusions {
		plan.preview.ProtectedExclusions = append(plan.preview.ProtectedExclusions, *row)
	}
	sort.Slice(plan.preview.ProtectedExclusions, func(i, j int) bool {
		if plan.preview.ProtectedExclusions[i].Kind != plan.preview.ProtectedExclusions[j].Kind {
			return plan.preview.ProtectedExclusions[i].Kind < plan.preview.ProtectedExclusions[j].Kind
		}
		return plan.preview.ProtectedExclusions[i].Reason < plan.preview.ProtectedExclusions[j].Reason
	})
	sort.Slice(plan.preview.Objects, func(i, j int) bool { return plan.preview.Objects[i].ObjectID < plan.preview.Objects[j].ObjectID })
	sort.Slice(plan.preview.Media, func(i, j int) bool { return plan.preview.Media[i].CID < plan.preview.Media[j].CID })
	return plan, nil
}

func (s *Storage) handlePurgePreview(ctx context.Context, request PurgeRequest) (PurgePreviewResponse, error) {
	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()
	plan, err := s.buildPurgePlan(ctx, request)
	if err != nil {
		return PurgePreviewResponse{}, err
	}
	return plan.preview, nil
}

func unavailableDelta(reason string) repository.ByteMeasurement {
	return repository.ByteMeasurement{State: repository.MeasurementUnavailable, Reason: reason}
}

func measuredReclaimed(before, after repository.ByteMeasurement) repository.ByteMeasurement {
	if before.Bytes == nil || after.Bytes == nil {
		return unavailableDelta("physical reclamation is unavailable because before/after filesystem inventories were unsupported")
	}
	value := *before.Bytes - *after.Bytes
	state := repository.MeasurementAvailable
	reason := ""
	if before.State != repository.MeasurementAvailable || after.State != repository.MeasurementAvailable {
		state = repository.MeasurementPartial
		reason = "delta covers measured files only; unsupported temp/unknown components are not claimed as zero or as savings"
	}
	return repository.ByteMeasurement{State: state, Bytes: &value, Reason: reason}
}

func (s *Storage) handlePurgeExecute(ctx context.Context, request PurgeRequest) (PurgeExecuteResponse, error) {
	// One plan/write/measure critical section makes repeated and parallel public
	// calls idempotent within an active engine. Repository and media write-time
	// checks provide the same invariant across engine instances.
	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()
	plan, err := s.buildPurgePlan(ctx, request)
	if err != nil {
		return PurgeExecuteResponse{}, err
	}
	result := PurgeExecuteResponse{
		ActiveAccountRechecked: true, Complete: true, PhysicalBefore: plan.snapshot.Physical,
		Errors: []PurgeOperationError{}, AutoCompacted: false,
		RediscoveryGuaranteed: false, RediscoverySemantics: rediscoverySemantics,
	}
	needsLogicalWrite := len(plan.logical) > 0 || request.Scope == PurgeScopeAllRefetchable
	logicalSucceeded := !needsLogicalWrite
	if needsLogicalWrite {
		if s.purger == nil {
			result.Errors = append(result.Errors, PurgeOperationError{Scope: "logical", Code: "unsupported-platform", Message: "the active repository cannot execute manifest-selected cache deletion"})
		} else {
			execution, deleteErr := s.purger.DeleteLogicalObjects(ctx, s.scope.SelfPubkey, plan.logical, request.Scope == PurgeScopeAllRefetchable)
			if deleteErr != nil {
				result.Errors = append(result.Errors, publicPurgeError("logical", deleteErr))
			} else {
				logicalSucceeded = true
				result.UniqueObjectsRemoved = execution.UniqueObjectsRemoved
				result.LogicalContentBytesRemoved = execution.LogicalContentBytesRemoved
				result.DatabaseReusablePagesBefore = execution.ReusablePagesBefore
				result.DatabaseReusablePagesAfter = execution.ReusablePagesAfter
				result.DatabasePagesNewlyReusable = execution.ReusablePagesAfter - execution.ReusablePagesBefore
			}
		}
	}
	if len(plan.media) > 0 {
		directMedia := request.Scope == PurgeScopeMedia || request.Scope == PurgeScopeMediaItem || scopedMediaOnly(request)
		if !logicalSucceeded && !directMedia {
			result.Errors = append(result.Errors, PurgeOperationError{Scope: "media", Code: "dependency-failed", Message: "media cleanup was deferred because logical object deletion did not complete"})
		} else if s.mediaPurger == nil {
			result.Errors = append(result.Errors, PurgeOperationError{Scope: "media", Code: "unsupported-platform", Message: "the active media plane cannot delete selected local media"})
		} else {
			items := make([]repository.MediaPurgeItem, 0, len(plan.media))
			for _, media := range plan.media {
				items = append(items, repository.MediaPurgeItem{CID: media.CID, SHA256: media.SHA256})
			}
			execution := s.mediaPurger.PurgeCacheMedia(ctx, repository.MediaPurgeRequest{
				Items: items, TargetedItems: request.Scope == PurgeScopeMediaItem,
				DedicatedSelection: directMedia, RequireUnreferenced: !directMedia,
				IncludeSharedMedia: request.IncludeSharedMedia,
				DeletePinnedMedia:  request.Scope == PurgeScopeMediaItem && request.DeletePinnedMedia,
			})
			result.UniqueMediaItemsRemoved = execution.UniqueMediaItemsRemoved
			result.MediaLogicalBytesRemoved = execution.MediaLogicalBytesRemoved
			for _, mediaErr := range execution.Errors {
				result.Errors = append(result.Errors, PurgeOperationError{Scope: "media", Code: mediaErr.Code, Message: mediaErr.Detail})
			}
		}
	}
	after, measurementErr := s.snapshot(ctx)
	if measurementErr != nil {
		result.Errors = append(result.Errors, PurgeOperationError{Scope: "measurement", Code: "measurement-failed", Message: "post-purge physical measurements are unavailable"})
		result.PhysicalBytesReclaimed = unavailableDelta("post-purge snapshot failed")
	} else {
		result.PhysicalAfter = after.Physical
		result.PhysicalBytesReclaimed = measuredReclaimed(result.PhysicalBefore.TotalBytes, result.PhysicalAfter.TotalBytes)
	}
	result.Partial = len(result.Errors) > 0
	result.Complete = len(result.Errors) == 0
	return result, nil
}

func (s *Storage) purgeOperations() []module.Operation {
	return []module.Operation{
		module.Op("purgePreview", s.handlePurgePreview),
		module.Op("purgeExecute", s.handlePurgeExecute),
	}
}
