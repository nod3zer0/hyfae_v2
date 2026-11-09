// Package storage exposes active-account storage accounting and deliberately
// scoped local cache purge/compaction. No operation accepts cross-account,
// arbitrary-path, moderation, remote-deletion or network-control selectors.
package storage

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func init() { module.Register(&Storage{}) }

type Storage struct {
	accounting  repository.StorageAccountingRepository
	scope       repository.AccountingScope
	resolver    TagGroupResolver
	aliases     acceptedgroup.Resolver
	available   bool
	purger      repository.CachePurgeRepository
	mediaPurger repository.CacheMediaPurger
	compactor   repository.DatabaseCompactionRepository
	retention   repository.RetentionRepository
	purgeMu     sync.Mutex
}

func (*Storage) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "storage", New: func() module.Module { return &Storage{} }}
}

var (
	_ module.Provisioner = (*Storage)(nil)
	_ module.Validator   = (*Storage)(nil)
	_ module.Handler     = (*Storage)(nil)
)

func (s *Storage) Provision(ctx module.Context) error {
	s.scope = repository.AccountingScope{DataDir: ctx.DataDir}
	if ctx.Identity != nil {
		s.scope.SelfPubkey = ctx.Identity.Pubkey()
	}
	if s.resolver == nil {
		s.resolver = LiteralTagResolver{}
	}
	s.accounting = nil
	s.available = false
	if store, ok := any(ctx.Store).(repository.StorageAccountingStore); ok {
		s.accounting = store.StorageAccounting()
		s.available = s.accounting != nil
	}
	s.purger = nil
	s.compactor = nil
	if store, ok := any(ctx.Store).(repository.CachePurgeStore); ok {
		s.purger = store.CachePurge()
		s.compactor = store.DatabaseCompaction()
	}
	s.retention = nil
	if store, ok := any(ctx.Store).(interface {
		Retention() repository.RetentionRepository
	}); ok {
		s.retention = store.Retention()
	}
	s.mediaPurger = nil
	if sibling, resolveErr := ctx.Module("media"); resolveErr == nil {
		s.mediaPurger, _ = sibling.(repository.CacheMediaPurger)
	}
	return nil
}

// SetTagGroupResolver replaces literal exact-tag grouping. Ticket 18 can pass
// accepted/unwithdrawn groups here without changing accounting or dedup logic.
// It is composition-root configuration and must be called before serving reads.
func (s *Storage) SetTagGroupResolver(resolver TagGroupResolver) {
	if resolver == nil {
		resolver = LiteralTagResolver{}
	}
	s.resolver = resolver
}

// SetAliasGroupResolver installs the composition-root's rating resolver.
// Every read resolves current accepted groups; no membership snapshot is
// cached here and display labels never participate in grouping.
func (s *Storage) SetAliasGroupResolver(resolver acceptedgroup.Resolver) {
	s.aliases = resolver
}

func (s *Storage) tagScope(exact string) TagScope {
	if s.aliases != nil {
		group, err := acceptedgroup.Resolve(context.Background(), s.aliases, exact)
		if err != nil {
			return TagScope{GroupID: "exact:" + exact, GroupKind: "exact-tag", ExactTags: []string{exact}, ResolutionState: "alias-unavailable-exact-tag-fallback"}
		}
		if len(group.Members) > 1 {
			return TagScope{GroupID: group.ID, GroupKind: "accepted-group", ExactTags: group.Members}
		}
	}
	return normalizedScope(s.resolver.ResolveTagGroup(exact), exact)
}

func (s *Storage) accountingScopes(exact string) []TagScope {
	scope := s.tagScope(exact)
	if scope.GroupKind != "accepted-group" {
		return []TagScope{scope}
	}
	return []TagScope{scope, normalizedScope(s.resolver.ResolveTagGroup(exact), exact)}
}

// availableForRead reports unsupported storage fakes without manufacturing 0.
func (s *Storage) availableForRead() error {
	if s.scope.SelfPubkey == "" {
		return fmt.Errorf("storage: active authenticated account required")
	}
	if !s.available || s.accounting == nil {
		return fmt.Errorf("storage: accounting is unavailable for this repository")
	}
	return nil
}

func (s *Storage) Validate() error { return s.availableForRead() }

func (s *Storage) Operations() []module.Operation {
	operations := []module.Operation{
		module.Op("summary", s.handleSummary),
		module.Op("people", s.handlePeople),
		module.Op("tags", s.handleTags),
		module.Op("categories", s.handleCategories),
		module.Op("media", s.handleMedia),
		module.Op("rebuildable", s.handleRebuildable),
		module.Op("protected", s.handleProtected),
		module.Op("orphans", s.handleOrphans),
	}
	operations = append(operations, s.purgeOperations()...)
	operations = append(operations, module.Op("compact", s.handleCompact))
	return operations
}

func (s *Storage) snapshot(ctx context.Context) (repository.StorageSnapshot, error) {
	if err := s.availableForRead(); err != nil {
		return repository.StorageSnapshot{}, err
	}
	snapshot, err := s.accounting.Snapshot(ctx, s.scope)
	if err != nil {
		return repository.StorageSnapshot{}, err
	}
	if s.resolver == nil {
		s.resolver = LiteralTagResolver{}
	}
	return snapshot, nil
}

func (s *Storage) handleSummary(ctx context.Context, _ ReadRequest) (SummaryResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return SummaryResponse{}, err
	}
	response := SummaryResponse{
		Physical: snapshot.Physical,
		Includes: "Unique logical signed/decoded content and separately measured database/index/freelist/WAL/SHM/media/chunk/custody inventory; no row sums or nominal payload sizes are used as physical proof.",
	}
	for _, object := range snapshot.LogicalObjects {
		response.Logical.UniqueObjectCount++
		response.Logical.UniqueContentBytes += object.ContentBytes
		if object.Protected {
			response.Logical.ProtectedObjectCount++
			response.Logical.ProtectedContentBytes += object.ContentBytes
		} else {
			response.Logical.RefetchableObjectCount++
			response.Logical.RefetchableContentBytes += object.ContentBytes
		}
	}
	for _, media := range snapshot.Media {
		response.Logical.UniqueMediaCount++
		response.Logical.MediaLogicalBytes += media.LogicalSize
		if media.Pinned {
			response.Logical.PinnedMediaCount++
		}
	}
	return response, nil
}

func (s *Storage) handlePeople(ctx context.Context, _ ReadRequest) (PeopleResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return PeopleResponse{}, err
	}
	rows := map[string]*Usage{}
	for _, object := range snapshot.LogicalObjects {
		usage := usageFor(rows, object.Author)
		usage.addLogical(object)
	}
	addMediaAttribution(snapshot.Media, rows, func(media repository.MediaObject, ref repository.MediaReference) []string {
		return []string{ref.Author}
	})
	response := PeopleResponse{AttributionRows: attributionSemantics("Author is the signer of the logical record or attachment evidence; target pubkeys are not authors, and pins are retention choices rather than authorship."), People: make([]PersonUsage, 0, len(rows))}
	for author, usage := range rows {
		response.People = append(response.People, PersonUsage{Pubkey: author, Usage: *usage})
	}
	sort.Slice(response.People, func(i, j int) bool { return response.People[i].Pubkey < response.People[j].Pubkey })
	return response, nil
}

func (s *Storage) handleTags(ctx context.Context, _ ReadRequest) (TagsResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return TagsResponse{}, err
	}
	type aggregate struct {
		usage   Usage
		scope   TagScope
		members map[string]struct{}
	}
	groups := map[string]*aggregate{}
	for _, object := range snapshot.LogicalObjects {
		seen := map[string]struct{}{}
		for _, exact := range object.Tags {
			for _, scope := range s.accountingScopes(exact) {
				if _, duplicate := seen[scope.GroupID]; duplicate {
					continue
				}
				seen[scope.GroupID] = struct{}{}
				group := groups[scope.GroupID]
				if group == nil {
					group = &aggregate{scope: scope, members: map[string]struct{}{}}
					groups[scope.GroupID] = group
				}
				for _, member := range scope.ExactTags {
					group.members[member] = struct{}{}
				}
				group.usage.addLogical(object)
			}
		}
	}
	// Media attribution is independently deduplicated per group, including a
	// reference carrying two exact members of the same accepted group.
	mediaRows := map[string]*Usage{}
	for _, media := range snapshot.Media {
		seen := map[string]struct{}{}
		for _, ref := range media.References {
			for _, exact := range ref.Tags {
				for _, scope := range s.accountingScopes(exact) {
					if _, duplicate := seen[scope.GroupID]; duplicate {
						continue
					}
					seen[scope.GroupID] = struct{}{}
					addOneMedia(usageFor(mediaRows, scope.GroupID), media)
					group := groups[scope.GroupID]
					if group == nil {
						group = &aggregate{scope: scope, members: map[string]struct{}{}}
						groups[scope.GroupID] = group
					}
					for _, member := range scope.ExactTags {
						group.members[member] = struct{}{}
					}
				}
			}
		}
	}
	for id, row := range mediaRows {
		groups[id].usage.UniqueMediaCount = row.UniqueMediaCount
		groups[id].usage.MediaLogicalBytes = row.MediaLogicalBytes
		groups[id].usage.MediaPhysicalBytes = row.MediaPhysicalBytes
	}
	response := TagsResponse{AttributionRows: attributionSemantics("Accepted-group rows combine current exact members and retain separate exact-tag drill-down rows; object/media IDs are deduplicated within every row and rows remain non-additive."), Tags: make([]TagUsage, 0, len(groups))}
	for _, group := range groups {
		members := make([]string, 0, len(group.members))
		for member := range group.members {
			members = append(members, member)
		}
		sort.Strings(members)
		group.scope.ExactTags = members
		response.Tags = append(response.Tags, TagUsage{Usage: group.usage, GroupID: group.scope.GroupID, GroupKind: group.scope.GroupKind, ExactTags: group.scope.ExactTags, ResolutionState: group.scope.ResolutionState})
	}
	sort.Slice(response.Tags, func(i, j int) bool { return response.Tags[i].GroupID < response.Tags[j].GroupID })
	return response, nil
}

func (s *Storage) handleCategories(ctx context.Context, _ ReadRequest) (CategoriesResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return CategoriesResponse{}, err
	}
	rows := map[string]*Usage{}
	for _, object := range snapshot.LogicalObjects {
		usageFor(rows, objectCategory(object.Kind)).addLogical(object)
	}
	media := usageFor(rows, "media")
	for _, item := range snapshot.Media {
		addOneMedia(media, item)
	}
	response := CategoriesResponse{AttributionRows: attributionSemantics("Categories describe disjoint logical records plus separately content-addressed media. Physical rows remain non-additive because database pages/chunks are shared."), Categories: make([]CategoryUsage, 0, len(rows))}
	for category, usage := range rows {
		response.Categories = append(response.Categories, CategoryUsage{Usage: *usage, Category: category, Includes: categoryIncludes(category)})
	}
	sort.Slice(response.Categories, func(i, j int) bool { return response.Categories[i].Category < response.Categories[j].Category })
	return response, nil
}

func (s *Storage) handleMedia(ctx context.Context, req MediaListRequest) (MediaListResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return MediaListResponse{}, err
	}
	if req.Offset < 0 || req.Limit < 0 {
		return MediaListResponse{}, fmt.Errorf("storage: media limit and offset must be nonnegative")
	}
	media := make([]repository.MediaObject, len(snapshot.Media))
	copy(media, snapshot.Media)
	sort.Slice(media, func(i, j int) bool {
		if media[i].LastAccess != media[j].LastAccess {
			return media[i].LastAccess > media[j].LastAccess
		}
		return media[i].SHA256 < media[j].SHA256
	})
	start := req.Offset
	if start > len(media) {
		start = len(media)
	}
	end := len(media)
	if req.Limit > 0 && start+req.Limit < end {
		end = start + req.Limit
	}
	response := MediaListResponse{Items: make([]MediaInstance, 0, end-start), TotalCount: len(media), Total: snapshot.Physical.Media, NonAdditiveAttribution: true}
	for _, item := range media[start:end] {
		response.Items = append(response.Items, publicMedia(item))
	}
	return response, nil
}

func (s *Storage) handleProtected(ctx context.Context, _ ReadRequest) (ProtectedResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return ProtectedResponse{}, err
	}
	rows := make([]ProtectedInventoryRow, 0, len(snapshot.Protected)+1)
	for _, state := range snapshot.Protected {
		rows = append(rows, ProtectedInventoryRow{Kind: state.Kind, ObjectCount: state.ObjectCount, LogicalBytes: state.LogicalBytes, PhysicalBytes: state.PhysicalBytes, Includes: state.Includes, Reason: "active-account device/curated/read state"})
	}
	own := map[string]*ProtectedInventoryRow{}
	shared := unmeasuredAttributionBytes()
	for _, object := range snapshot.LogicalObjects {
		if !object.Protected {
			continue
		}
		row := own[object.Kind]
		if row == nil {
			row = &ProtectedInventoryRow{Kind: "protected-record:" + object.Kind, PhysicalBytes: shared, Includes: "self-authored or active-account protected logical record", Reason: "authorship/account ownership, not targeting"}
			own[object.Kind] = row
		}
		row.ObjectCount++
		row.LogicalBytes += object.ContentBytes
	}
	for _, row := range own {
		rows = append(rows, *row)
	}
	if len(snapshot.Media) > 0 {
		var pinned int64
		var logical int64
		for _, media := range snapshot.Media {
			if media.Pinned {
				pinned++
				logical += media.LogicalSize
			}
		}
		rows = append(rows, ProtectedInventoryRow{Kind: "pinned-media", ObjectCount: pinned, LogicalBytes: logical, PhysicalBytes: snapshot.Physical.Media.PinnedPayloadBytes, Includes: "explicitly pinned unique media payloads", Reason: "retention choice; not authorship"})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Kind < rows[j].Kind })
	return ProtectedResponse{Rows: rows, MediaPayloadBytes: snapshot.Physical.Media.PinnedPayloadBytes, Semantics: "Physical sizes are per-file only where supported. Protected logical records share SQLite pages and therefore carry unavailable per-row physical attribution, not zero."}, nil
}

func (s *Storage) handleRebuildable(ctx context.Context, _ ReadRequest) (RebuildableResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return RebuildableResponse{}, err
	}
	response := RebuildableResponse{Rows: make([]RebuildableRow, 0, len(snapshot.Rebuildable))}
	for _, artifact := range snapshot.Rebuildable {
		row := RebuildableRow{Kind: artifact.Kind, ObjectCount: artifact.ObjectCount, PhysicalBytes: artifact.PhysicalBytes, RebuildSource: artifact.RebuildSource}
		if artifact.LogicalBytesKnown {
			bytes := artifact.LogicalBytes
			row.LogicalBytes = &bytes
		}
		response.Rows = append(response.Rows, row)
	}
	return response, nil
}

func (s *Storage) handleOrphans(ctx context.Context, _ ReadRequest) (OrphansResponse, error) {
	snapshot, err := s.snapshot(ctx)
	if err != nil {
		return OrphansResponse{}, err
	}
	response := OrphansResponse{Rows: make([]OrphanRow, 0, len(snapshot.Orphans))}
	for _, orphan := range snapshot.Orphans {
		response.Rows = append(response.Rows, OrphanRow{Kind: orphan.Kind, ReferenceID: orphan.ReferenceID, Author: orphan.Author, LogicalBytes: orphan.LogicalBytes, MissingRoot: orphan.MissingRoot, RootState: orphan.RootState, NetworkState: orphan.NetworkState, Protected: orphan.Protected, Interpretation: "The root is not held locally. This is not evidence that the annotation is locally/self rooted, that the network root is absent, or that the foreign root is unavailable."})
	}
	sort.Slice(response.Rows, func(i, j int) bool { return response.Rows[i].ReferenceID < response.Rows[j].ReferenceID })
	return response, nil
}

const usageSemantics = "Non-additive attribution: never sum person/tag/category rows into physical usage. Use storage.summary unique physical measurements instead."

func attributionSemantics(extra string) AttributionRows {
	return AttributionRows{NonAdditive: true, Semantics: usageSemantics + " " + extra}
}

func usageFor(rows map[string]*Usage, key string) *Usage {
	if rows[key] == nil {
		rows[key] = &Usage{MediaPhysicalBytes: unmeasuredAttributionBytes()}
	}
	return rows[key]
}

func addMediaAttribution(media []repository.MediaObject, rows map[string]*Usage, scopes func(repository.MediaObject, repository.MediaReference) []string) {
	for _, item := range media {
		seen := map[string]struct{}{}
		for _, ref := range item.References {
			for _, scope := range scopes(item, ref) {
				if _, exists := seen[scope]; exists {
					continue
				}
				seen[scope] = struct{}{}
				addOneMedia(usageFor(rows, scope), item)
			}
		}
	}
}

func addOneMedia(usage *Usage, media repository.MediaObject) {
	usage.UniqueMediaCount++
	usage.MediaLogicalBytes += media.LogicalSize
	usage.MediaPhysicalBytes = addMeasuredFile(usage.MediaPhysicalBytes, media)
}

func addMeasuredFile(current repository.ByteMeasurement, media repository.MediaObject) repository.ByteMeasurement {
	if media.ActualBytes == nil {
		current.Missing++
		current.State = repository.MeasurementUnavailable
		if current.Bytes != nil {
			current.State = repository.MeasurementPartial
		}
		current.Reason = "one or more attributed media files could not be measured; see unique physical summary"
		return current
	}
	if current.Bytes == nil {
		value := int64(0)
		current.Bytes = &value
	}
	value := *current.Bytes + *media.ActualBytes
	current.Bytes = &value
	current.State = repository.MeasurementAvailable
	current.Reason = ""
	if current.Missing > 0 {
		current.State = repository.MeasurementPartial
		current.Reason = "one or more attributed media files could not be measured"
	}
	return current
}

func normalizedScope(scope TagScope, exact string) TagScope {
	if scope.GroupID == "" {
		scope.GroupID = "exact:" + exact
	}
	if scope.GroupKind == "" {
		scope.GroupKind = "exact-tag"
	}
	if len(scope.ExactTags) == 0 {
		scope.ExactTags = []string{exact}
	}
	return scope
}

func objectCategory(kind string) string {
	if strings.HasPrefix(kind, "note:") {
		return "timeline"
	}
	if strings.HasPrefix(kind, "wiki:") {
		return "wiki"
	}
	if kind == "dm" {
		return "protected-local-state"
	}
	return "foreign-social-evidence"
}

func categoryIncludes(category string) string {
	switch category {
	case "timeline":
		return "unique notes including kind-1 posts, kind-1111 comments and other note-backed records; authored timestamps are not part of byte totals"
	case "wiki":
		return "unique wiki revisions, resolutions, merge records, endorsements and attached contexts"
	case "foreign-social-evidence":
		return "unique ratings, post/person/media labels, tag declarations, reposts, check/flag votes; self-authored records remain protected"
	case "media":
		return "unique content-addressed media files; attribution and chunks are separately deduplicated"
	case "protected-local-state":
		return "account-local direct-message records, protected regardless of sender"
	default:
		return "active-account logical records"
	}
}

func publicMedia(media repository.MediaObject) MediaInstance {
	actual := repository.ByteMeasurement{State: repository.MeasurementUnavailable, Reason: "media file is missing or unsupported on this platform"}
	if media.ActualBytes != nil {
		actual.State = repository.MeasurementAvailable
		actual.Bytes = media.ActualBytes
		actual.Reason = ""
	}
	protection := "refetchable-unpinned-media"
	label := "retained-cache"
	if media.Pinned {
		protection = "protected-explicit-retention-pin"
		label = "explicitly-pinned-retention"
	}
	authorship := "attachment-authorship-from-signed-references"
	if len(media.References) == 0 {
		authorship = "unknown-attribution-pin-does-not-prove-authorship"
	}
	instance := MediaInstance{SHA256: media.SHA256, CID: media.CID, LogicalBytes: media.LogicalSize, ActualBytes: actual, Pinned: media.Pinned, Protection: protection, RetentionLabel: label, AuthorshipLabel: authorship, LastAccessUnix: media.LastAccess, Attributions: make([]MediaAttribution, 0, len(media.References))}
	for _, ref := range media.References {
		tags := append([]string(nil), ref.Tags...)
		sort.Strings(tags)
		instance.Attributions = append(instance.Attributions, MediaAttribution{ReferenceID: ref.ReferenceID, Author: ref.Author, ExactTags: tags})
	}
	sort.Slice(instance.Attributions, func(i, j int) bool {
		return instance.Attributions[i].ReferenceID < instance.Attributions[j].ReferenceID
	})
	return instance
}
