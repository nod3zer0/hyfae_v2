package storage

import (
	"context"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// CompactRequest deliberately has no database/path selector. Compaction always
// targets the authenticated engine's active store and is never invoked by purge.
type CompactRequest struct{}

// CompactProgress reports completed/unsupported/failed stages, not a fabricated
// byte percentage. SQLite provides no truthful portable VACUUM percentage.
type CompactProgress struct {
	Stage string `json:"stage"`
	State string `json:"state"`
}

// CompactResponse reports capability, WAL safety, working-space needs and real
// before/after files independently. Failed compaction can therefore report any
// actual partial filesystem change without claiming completed savings.
type CompactResponse struct {
	Supported              bool                            `json:"supported"`
	State                  string                          `json:"state"`
	Progress               []CompactProgress               `json:"progress"`
	WorkingSpaceEstimate   repository.ByteMeasurement      `json:"workingSpaceEstimate"`
	WorkingSpaceSemantics  string                          `json:"workingSpaceSemantics"`
	WALCheckpointed        bool                            `json:"walCheckpointed"`
	PhysicalBefore         repository.PhysicalStorageUsage `json:"physicalBefore"`
	PhysicalAfter          repository.PhysicalStorageUsage `json:"physicalAfter"`
	PhysicalBytesReclaimed repository.ByteMeasurement      `json:"physicalBytesReclaimed"`
	ReducedPhysicalUsage   bool                            `json:"reducedPhysicalUsage"`
	Errors                 []PurgeOperationError           `json:"errors"`
	AutomaticallyTriggered bool                            `json:"automaticallyTriggered"`
}

func compactWorkingSpace(before repository.StorageSnapshot) repository.ByteMeasurement {
	file := before.Physical.Database.FileBytes
	if file.State != repository.MeasurementAvailable || file.Bytes == nil {
		return unavailableDelta("additional working space is unknown because the main database file is not measurable on this platform")
	}
	estimate := *file.Bytes
	return repository.ByteMeasurement{State: repository.MeasurementAvailable, Bytes: &estimate, Reason: "approximate additional working space, not a guarantee or preallocation"}
}

func (s *Storage) handleCompact(ctx context.Context, _ CompactRequest) (CompactResponse, error) {
	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()
	before, err := s.snapshot(ctx)
	if err != nil {
		return CompactResponse{}, errors.New("storage: active-account compaction manifest unavailable")
	}
	response := CompactResponse{
		State: "running", Progress: []CompactProgress{},
		WorkingSpaceEstimate:  compactWorkingSpace(before),
		WorkingSpaceSemantics: "VACUUM may temporarily require approximately the current main database size in additional free space plus SQLite journal/WAL overhead; a full-disk failure is reported and measured rather than hidden.",
		PhysicalBefore:        before.Physical, Errors: []PurgeOperationError{}, AutomaticallyTriggered: false,
	}
	if s.compactor == nil {
		response.State = "unsupported"
		response.Progress = append(response.Progress, CompactProgress{Stage: "support-check", State: "unsupported"})
		response.PhysicalBytesReclaimed = unavailableDelta("compaction is unsupported")
		response.Errors = append(response.Errors, PurgeOperationError{Scope: "compact", Code: "unsupported-platform", Message: "the active repository does not provide explicit SQLite compaction"})
		response.PhysicalAfter = before.Physical
		return response, nil
	}
	compactErr := s.compactor.Compact(ctx, func(progress repository.CompactionProgress) {
		state := "completed"
		if progress.Stage == "unsupported" {
			state = "unsupported"
		}
		response.Progress = append(response.Progress, CompactProgress{Stage: progress.Stage, State: state})
		if progress.Stage == "checkpoint-wal" && state == "completed" {
			response.WALCheckpointed = true
		}
	})
	switch {
	case compactErr == nil:
		response.Supported = true
		response.State = "completed"
	case errors.Is(compactErr, repository.ErrCompactionUnsupported):
		response.State = "unsupported"
		if len(response.Progress) == 0 {
			response.Progress = append(response.Progress, CompactProgress{Stage: "support-check", State: "unsupported"})
		}
		response.Errors = append(response.Errors, publicPurgeError("compact", compactErr))
	default:
		response.Supported = true
		response.State = "failed"
		response.Progress = append(response.Progress, CompactProgress{Stage: "operation", State: "failed"})
		response.Errors = append(response.Errors, publicPurgeError("compact", compactErr))
	}
	if after, measurementErr := s.snapshot(ctx); measurementErr == nil {
		response.PhysicalAfter = after.Physical
		response.PhysicalBytesReclaimed = measuredReclaimed(response.PhysicalBefore.TotalBytes, response.PhysicalAfter.TotalBytes)
		response.ReducedPhysicalUsage = response.PhysicalBytesReclaimed.Bytes != nil && *response.PhysicalBytesReclaimed.Bytes > 0
	} else {
		response.PhysicalBytesReclaimed = unavailableDelta("post-compaction physical measurement failed")
		response.Errors = append(response.Errors, PurgeOperationError{Scope: "measurement", Code: "measurement-failed", Message: "post-compaction physical measurements are unavailable"})
		if response.State == "completed" {
			response.State = "partial"
		}
	}
	return response, nil
}
