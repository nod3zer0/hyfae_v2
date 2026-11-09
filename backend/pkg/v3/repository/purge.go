package repository

import (
	"context"
	"errors"
)

// ErrCompactionUnsupported distinguishes an honest lack of physical-file or
// SQLite support from a successful compaction that reclaimed zero bytes.
var ErrCompactionUnsupported = errors.New("database compaction unsupported")

// LogicalPurgeExecution is measured against the rows actually deleted by one
// transaction. Reusable page counts are PRAGMA freelist facts, not payload-size
// estimates; purging never VACUUMs the database.
type LogicalPurgeExecution struct {
	UniqueObjectsRemoved       int64
	LogicalContentBytesRemoved int64
	ProtectedObjectsSkipped    int64
	ReusablePagesBefore        int64
	ReusablePagesAfter         int64
}

// CachePurgeRepository executes the already selected unique-object manifest.
// Implementations recheck authorship and protected dependency roots at write
// time. SourceTable is compared against an internal allowlist before use.
type CachePurgeRepository interface {
	DeleteLogicalObjects(ctx context.Context, selfPubkey string, objects []LogicalObject, includeRebuildableArtifacts bool) (LogicalPurgeExecution, error)
}

// MediaPurgeItem uses a content identity selected by the active-account storage
// manifest. It never carries a filesystem path.
type MediaPurgeItem struct {
	CID    string
	SHA256 string
}

// MediaPurgeRequest is resolved against live rows, so pinning an item between
// preview and execute protects it unless this was an explicit targeted choice.
type MediaPurgeRequest struct {
	Items               []MediaPurgeItem
	TargetedItems       bool
	DedicatedSelection  bool
	RequireUnreferenced bool
	IncludeSharedMedia  bool
	DeletePinnedMedia   bool
}

// MediaPurgeError is safe for a public result. Code is a stable coarse reason;
// implementations must not put paths or underlying private payloads in Detail.
type MediaPurgeError struct {
	CID    string
	Code   string
	Detail string
}

// MediaPurgeExecution counts a catalog object only after its payload/chunk
// cleanup and row deletion all complete. A retry finishes partially deleted
// items without counting them twice.
type MediaPurgeExecution struct {
	UniqueMediaItemsRemoved  int64
	MediaLogicalBytesRemoved int64
	ProtectedItemsSkipped    int64
	Errors                   []MediaPurgeError
}

// CacheMediaPurger is implemented by the media module and resolved through the
// module context. Storage never imports its sibling module.
type CacheMediaPurger interface {
	PurgeCacheMedia(ctx context.Context, request MediaPurgeRequest) MediaPurgeExecution
}

// ChunkReferenceLookup is the durable counterpart to sibling manifest scans.
// Strict purge fails closed when it cannot prove that a chunk is unreferenced.
type ChunkReferenceLookup interface {
	ChunkReferencedElsewhere(ctx context.Context, rootCID, chunkCID string) (bool, error)
}

// CompactionProgress contains only public stage names, never paths or SQL/DSN
// details. A checkpoint precedes VACUUM, and integrity is checked afterward.
type CompactionProgress struct {
	Stage string
}

// DatabaseCompactionRepository performs explicit compaction only.
type DatabaseCompactionRepository interface {
	Compact(ctx context.Context, progress func(CompactionProgress)) error
}

// CachePurgeStore is an optional composition seam for stores that can execute
// manifest-selected writes and explicit SQLite compaction.
type CachePurgeStore interface {
	CachePurge() CachePurgeRepository
	DatabaseCompaction() DatabaseCompactionRepository
}
