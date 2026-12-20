package repository

import "context"

// MeasurementState distinguishes a measured value from an honest lack of
// platform support and from a partially measurable inventory.
type MeasurementState string

const (
	MeasurementAvailable   MeasurementState = "available"
	MeasurementPartial     MeasurementState = "partial"
	MeasurementUnavailable MeasurementState = "unavailable"
)

// ByteMeasurement is a measured file/page-derived byte value. A nil Bytes is
// never equivalent to zero. Partial measurements contain the measured subset
// and Missing records how many known files could not be measured.
type ByteMeasurement struct {
	State   MeasurementState `json:"state"`
	Bytes   *int64           `json:"bytes,omitempty"`
	Missing int              `json:"missing,omitempty"`
	Reason  string           `json:"reason,omitempty"`
}

// IntMeasurement is the count-valued counterpart of ByteMeasurement.
type IntMeasurement struct {
	State  MeasurementState `json:"state"`
	Value  *int64           `json:"value,omitempty"`
	Reason string           `json:"reason,omitempty"`
}

// DatabasePhysicalUsage separates SQLite file sizes from page accounting.
type DatabasePhysicalUsage struct {
	FileBytes          ByteMeasurement `json:"fileBytes"`
	WALBytes           ByteMeasurement `json:"walBytes"`
	SHMBytes           ByteMeasurement `json:"shmBytes"`
	TempBytes          ByteMeasurement `json:"tempBytes"`
	PageSize           IntMeasurement  `json:"pageSize"`
	PageCount          IntMeasurement  `json:"pageCount"`
	TableAndOtherPages IntMeasurement  `json:"tableAndOtherPages"`
	IndexPages         IntMeasurement  `json:"indexPages"`
	FreelistPages      IntMeasurement  `json:"freelistPages"`
	FreelistBytes      ByteMeasurement `json:"freelistBytes"`
}

// MediaPhysicalUsage describes actual files, not repository size_bytes sums.
type MediaPhysicalUsage struct {
	PayloadBytes         ByteMeasurement `json:"payloadBytes"`
	PinnedPayloadBytes   ByteMeasurement `json:"pinnedPayloadBytes"`
	UnpinnedPayloadBytes ByteMeasurement `json:"unpinnedPayloadBytes"`
	UnsharedChunkBytes   ByteMeasurement `json:"unsharedChunkBytes"`
	SharedChunkBytes     ByteMeasurement `json:"sharedChunkBytes"`
	ManifestBytes        ByteMeasurement `json:"manifestBytes"`
}

// PhysicalStorageUsage is the unique measured inventory for one active store.
// Attributed person/tag/category media values must never be added to this total.
type PhysicalStorageUsage struct {
	Database            DatabasePhysicalUsage `json:"database"`
	Media               MediaPhysicalUsage    `json:"media"`
	ProtectedFilesBytes ByteMeasurement       `json:"protectedFilesBytes"`
	TotalBytes          ByteMeasurement       `json:"totalBytes"`
	Definition          string                `json:"definition"`
}

// LogicalObject is one unique stored record. ContentBytes excludes indexes,
// relation rows and database bookkeeping. A raw signed event is counted once as
// the stored content when present instead of double-counting decoded columns.
type LogicalObject struct {
	ObjectID string
	Kind     string
	Author   string
	Tags     []string
	// Objects carries the record's object memberships as scope-prefixed
	// values ("url:<normalized link>", "sha256:<hex>") — the objects
	// feature's subscription evidence beside Tags' exact-tag evidence.
	// Populated for notes from the note_urls junction and the media
	// module's attachment evidence; admission and scope selection treat
	// a subscribed object exactly like a subscribed tag.
	Objects      []string
	ContentBytes int64
	Protected    bool
	Rebuildable  bool
	// AuthoredAt is signed event time. LastAccess is used only for eviction
	// priority and never to decide authored-age retention.
	AuthoredAt int64
	LastAccess int64
	// SourceTable/RowID are internal execution locators, not public selectors.
	// They keep deletion on the same unique-object inventory as accounting.
	SourceTable string
	RowID       int64
}

// MediaReference retains the public authorship and exact-tag evidence for an
// attachment after its wrapping note is removed. ReferenceID is internal only.
type MediaReference struct {
	ReferenceID string
	Author      string
	Tags        []string
	AuthoredAt  int64
}

// MediaObject is one unique content-addressed file. ActualBytes refers to its
// real file when available, never to LastAccess or P2P creation timestamps.
type MediaObject struct {
	SHA256      string
	CID         string
	LogicalSize int64
	Pinned      bool
	LastAccess  int64
	ActualBytes *int64
	References  []MediaReference
}

// ProtectedState is one safe inventory row. PhysicalBytes is deliberately
// separate: most protected database records share unallocated table/index pages.
type ProtectedState struct {
	Kind          string
	ObjectCount   int64
	LogicalBytes  int64
	PhysicalBytes ByteMeasurement
	Includes      string
	Reason        string
}

// RebuildableArtifact identifies derived state without claiming a private file
// size for a table that shares SQLite pages with unrelated records.
type RebuildableArtifact struct {
	Kind              string
	ObjectCount       int64
	LogicalBytes      int64
	LogicalBytesKnown bool
	PhysicalBytes     ByteMeasurement
	RebuildSource     string
}

// OrphanAnnotation is a read-side status only. Missing root means no local root
// row, never proof that the network root is absent or that this annotation is
// held or verified anywhere else.
type OrphanAnnotation struct {
	Kind         string
	ReferenceID  string
	Author       string
	LogicalBytes int64
	AuthoredAt   int64
	SourceTable  string
	RowID        int64
	MissingRoot  bool
	RootState    string
	NetworkState string
	Protected    bool
}

// AccountingScope is supplied by the authenticated, active engine instance,
// never decoded from a public operation request.
type AccountingScope struct {
	SelfPubkey string
	DataDir    string
}

// StorageSnapshot is the complete read-side accounting input. Paths used to
// obtain it never cross into these public-safe values.
type StorageSnapshot struct {
	LogicalObjects []LogicalObject
	Media          []MediaObject
	Protected      []ProtectedState
	Rebuildable    []RebuildableArtifact
	Orphans        []OrphanAnnotation
	Physical       PhysicalStorageUsage
}

// StorageAccountingStore is optional so lightweight repository fakes do not
// have to pretend they support physical statistics.
type StorageAccountingStore interface {
	StorageAccounting() StorageAccountingRepository
}

// StorageAccountingRepository performs account-local read queries and physical
// measurements. Implementations must not read secret columns into snapshots.
type StorageAccountingRepository interface {
	Snapshot(ctx context.Context, scope AccountingScope) (StorageSnapshot, error)
}

// MediaAttachmentEvidence is durable attribution independent of note cascades.
type MediaAttachmentEvidence struct {
	ReferenceID string
	CID         string
	SHA256      string
	Author      string
	Tags        []string
	CreatedAt   int64
}

// MediaAttributionRepository is implemented by persistent media repositories.
// It is separate from MediaRepository to keep simple test fakes source-free of
// accounting behavior they cannot truthfully implement.
type MediaAttributionRepository interface {
	RecordMediaAttachments(ctx context.Context, evidence []MediaAttachmentEvidence) error
	// MediaAttributions resolves every retained authorship context for one
	// content hash. Policy uses it instead of guessing from a requester hint.
	MediaAttributions(ctx context.Context, sha256 string) ([]MediaAttachmentEvidence, error)
	RecordChunkReferences(ctx context.Context, rootCID string, chunkCIDs []string) error
	ReleaseChunkReferences(ctx context.Context, rootCID string) error
}
