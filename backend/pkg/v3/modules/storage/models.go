package storage

import "nod3zer0/hyfae-v2/backend/pkg/v3/repository"

// ReadRequest deliberately has no account, key, DSN or path selector. Every
// operation uses only the active authenticated engine's own repository.
type ReadRequest struct{}

type LogicalSummary struct {
	UniqueObjectCount       int64 `json:"uniqueObjectCount"`
	UniqueContentBytes      int64 `json:"uniqueContentBytes"`
	ProtectedObjectCount    int64 `json:"protectedObjectCount"`
	ProtectedContentBytes   int64 `json:"protectedContentBytes"`
	RefetchableObjectCount  int64 `json:"refetchableObjectCount"`
	RefetchableContentBytes int64 `json:"refetchableContentBytes"`
	UniqueMediaCount        int64 `json:"uniqueMediaCount"`
	MediaLogicalBytes       int64 `json:"mediaLogicalBytes"`
	PinnedMediaCount        int64 `json:"pinnedMediaCount"`
}

type SummaryResponse struct {
	Logical  LogicalSummary                  `json:"logical"`
	Physical repository.PhysicalStorageUsage `json:"physical"`
	Includes string                          `json:"includes"`
}

// AttributionRows are explicitly NON-ADDITIVE. A multi-tag object, a shared
// media object, or several references from one author appears in every matching
// row but only once in SummaryResponse.Logical/Physical.
type AttributionRows struct {
	NonAdditive bool   `json:"nonAdditive"`
	Semantics   string `json:"semantics"`
}

type Usage struct {
	UniqueObjectCount    int64                      `json:"uniqueObjectCount"`
	LogicalContentBytes  int64                      `json:"logicalContentBytes"`
	ProtectedObjectCount int64                      `json:"protectedObjectCount"`
	UniqueMediaCount     int64                      `json:"uniqueMediaCount"`
	MediaLogicalBytes    int64                      `json:"mediaLogicalBytes"`
	MediaPhysicalBytes   repository.ByteMeasurement `json:"mediaPhysicalBytes"`
}

func (u *Usage) addLogical(object repository.LogicalObject) {
	u.UniqueObjectCount++
	u.LogicalContentBytes += object.ContentBytes
	if object.Protected {
		u.ProtectedObjectCount++
	}
}

// MeasuredGlobally means these values cannot be represented as exact globally
// unique totals by adding rows. Per-row file lengths are not physical file
// measurements; only actual stat results are marked available.
func unmeasuredAttributionBytes() repository.ByteMeasurement {
	return repository.ByteMeasurement{State: repository.MeasurementUnavailable, Reason: "physical page allocation cannot be attributed additively to logical person/tag/category rows; see summary physical usage"}
}

type PersonUsage struct {
	Pubkey string `json:"pubkey"`
	Usage  Usage  `json:"usage"`
}

type PeopleResponse struct {
	AttributionRows
	People []PersonUsage `json:"people"`
}

// TagScope is the only grouping decision accepted-group integration replaces.
// The default resolver returns one literal group per exact tag.
type TagScope struct {
	GroupID         string
	GroupKind       string
	ExactTags       []string
	ResolutionState string
}

type TagGroupResolver interface {
	ResolveTagGroup(exactTag string) TagScope
}

type LiteralTagResolver struct{}

func (LiteralTagResolver) ResolveTagGroup(exactTag string) TagScope {
	return TagScope{GroupID: "exact:" + exactTag, GroupKind: "exact-tag", ExactTags: []string{exactTag}}
}

type TagUsage struct {
	Usage
	GroupID         string   `json:"groupId"`
	GroupKind       string   `json:"groupKind"`
	ExactTags       []string `json:"exactTags"`
	ResolutionState string   `json:"resolutionState,omitempty"`
}

type TagsResponse struct {
	AttributionRows
	Tags []TagUsage `json:"tags"`
}

type CategoryUsage struct {
	Usage
	Category string `json:"category"`
	Includes string `json:"includes"`
}

type CategoriesResponse struct {
	AttributionRows
	Categories []CategoryUsage `json:"categories"`
}

type MediaAttribution struct {
	ReferenceID string   `json:"referenceId"`
	Author      string   `json:"author"`
	ExactTags   []string `json:"exactTags"`
}

type MediaInstance struct {
	SHA256          string                     `json:"sha256"`
	CID             string                     `json:"cid"`
	LogicalBytes    int64                      `json:"logicalBytes"`
	ActualBytes     repository.ByteMeasurement `json:"actualBytes"`
	Pinned          bool                       `json:"pinned"`
	Protection      string                     `json:"protection"`
	RetentionLabel  string                     `json:"retentionLabel"`
	AuthorshipLabel string                     `json:"authorshipLabel"`
	LastAccessUnix  int64                      `json:"lastAccessUnix"`
	Attributions    []MediaAttribution         `json:"attributions"`
}

type MediaListRequest struct {
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

type MediaListResponse struct {
	Items                  []MediaInstance               `json:"items"`
	TotalCount             int                           `json:"totalCount"`
	Total                  repository.MediaPhysicalUsage `json:"total"`
	NonAdditiveAttribution bool                          `json:"nonAdditiveAttribution"`
}

type ProtectedInventoryRow struct {
	Kind          string                     `json:"kind"`
	ObjectCount   int64                      `json:"objectCount"`
	LogicalBytes  int64                      `json:"logicalBytes"`
	PhysicalBytes repository.ByteMeasurement `json:"physicalBytes"`
	Includes      string                     `json:"includes"`
	Reason        string                     `json:"reason"`
}

type ProtectedResponse struct {
	Rows              []ProtectedInventoryRow    `json:"rows"`
	MediaPayloadBytes repository.ByteMeasurement `json:"mediaPayloadBytes"`
	Semantics         string                     `json:"semantics"`
}

type RebuildableRow struct {
	Kind          string                     `json:"kind"`
	ObjectCount   int64                      `json:"objectCount"`
	LogicalBytes  *int64                     `json:"logicalBytes,omitempty"`
	PhysicalBytes repository.ByteMeasurement `json:"physicalBytes"`
	RebuildSource string                     `json:"rebuildSource"`
}

type RebuildableResponse struct {
	Rows []RebuildableRow `json:"rows"`
}

type OrphanRow struct {
	Kind           string `json:"kind"`
	ReferenceID    string `json:"referenceId"`
	Author         string `json:"author"`
	LogicalBytes   int64  `json:"logicalBytes"`
	MissingRoot    bool   `json:"missingRoot"`
	RootState      string `json:"rootState"`
	NetworkState   string `json:"networkState"`
	Protected      bool   `json:"protected"`
	Interpretation string `json:"interpretation"`
}

type OrphansResponse struct {
	Rows []OrphanRow `json:"rows"`
}
