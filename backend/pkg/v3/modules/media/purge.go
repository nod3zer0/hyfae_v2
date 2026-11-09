package media

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"syscall"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func publicMediaErrorCode(err error) string {
	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, fs.ErrPermission) || strings.Contains(lower, "permission denied"):
		return "permission-denied"
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EFBIG),
		strings.Contains(lower, "disk is full"), strings.Contains(lower, "file too large"):
		return "disk-full"
	default:
		return "operation-failed"
	}
}

func mediaFailureDetail(code string) string {
	switch code {
	case "permission-denied":
		return "the operating system denied local media deletion"
	case "disk-full":
		return "the filesystem did not have enough working space to finish media deletion"
	default:
		return "local media deletion failed; remaining files and catalog rows were measured"
	}
}

// SetPurgeFileRemover replaces only the payload-removal primitive. It is a
// composition/fault-injection seam for hosts and tests and must be configured
// before serving requests. Nil restores the real platform implementation;
// chunk manifests, catalog rows, policy checks and measurements still use their
// ordinary production paths.
func (m *Media) SetPurgeFileRemover(remove func(string) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeRemove = remove
}

func (m *Media) removePurgePayload(path string) error {
	m.mu.Lock()
	remove := m.purgeRemove
	m.mu.Unlock()
	if remove == nil {
		remove = blobfile.Remove
	}
	return remove(path)
}

// PurgeCacheMedia is local-only and idempotent. The payload is removed before
// the catalog row, but a failed chunk or row write leaves retryable evidence;
// only a fully completed item increments UniqueMediaItemsRemoved.
func (m *Media) PurgeCacheMedia(ctx context.Context, request repository.MediaPurgeRequest) (execution repository.MediaPurgeExecution) {
	m.purgeMu.Lock()
	defer m.purgeMu.Unlock()
	var snapshot repository.StorageSnapshot
	var snapshotAvailable bool
	needsInventory := request.RequireUnreferenced || request.DedicatedSelection && !request.IncludeSharedMedia
	if needsInventory {
		var inventoryErr error
		snapshot, snapshotAvailable, inventoryErr = m.accountingSnapshot(ctx)
		if inventoryErr != nil || !snapshotAvailable {
			execution.Errors = append(execution.Errors, repository.MediaPurgeError{Code: "inventory-failed", Detail: "live media reference state was unavailable; potentially shared or referenced media was not deleted"})
			return execution
		}
	}
	heldRoots := map[string]bool{}
	sharedReferences := map[string]int{}
	heldReferences := map[string]int{}
	if snapshotAvailable {
		for _, object := range snapshot.LogicalObjects {
			if object.SourceTable != "notes" && object.SourceTable != "wiki_revisions" {
				continue
			}
			index := strings.LastIndex(object.ObjectID, ":")
			if index >= 0 && index < len(object.ObjectID)-1 {
				heldRoots[object.ObjectID[index+1:]] = true
			}
		}
		for _, media := range snapshot.Media {
			seenEvidence := map[string]bool{}
			heldEvidence := map[string]bool{}
			for _, reference := range media.References {
				seenEvidence[reference.ReferenceID] = true
				if heldRoots[reference.ReferenceID] {
					heldEvidence[reference.ReferenceID] = true
				}
			}
			sharedReferences[media.CID] = len(seenEvidence)
			heldReferences[media.CID] = len(heldEvidence)
		}
	}
	seen := map[string]bool{}
	for _, item := range request.Items {
		blob, err := m.resolveLocal(ctx, GetRequest{CID: item.CID, SHA256: item.SHA256})
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
				continue // absent, or an earlier parallel caller already reclaimed it
			}
			code := publicMediaErrorCode(err)
			execution.Errors = append(execution.Errors, repository.MediaPurgeError{CID: item.CID, Code: code, Detail: mediaFailureDetail(code)})
			continue
		}
		if seen[blob.CID] {
			continue
		}
		seen[blob.CID] = true
		if blob.Pinned && !(request.TargetedItems && request.DeletePinnedMedia) {
			execution.ProtectedItemsSkipped++
			continue
		}
		if request.RequireUnreferenced && snapshotAvailable && heldReferences[blob.CID] > 0 {
			execution.ProtectedItemsSkipped++
			continue
		}
		if request.DedicatedSelection && !request.IncludeSharedMedia && snapshotAvailable && sharedReferences[blob.CID] > 1 {
			execution.ProtectedItemsSkipped++
			continue
		}
		failure := false
		if removeErr := m.removePurgePayload(blob.DataPath); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			execution.Errors = append(execution.Errors, repository.MediaPurgeError{CID: blob.CID, Code: publicMediaErrorCode(removeErr), Detail: mediaFailureDetail(publicMediaErrorCode(removeErr))})
			continue
		}
		if m.chunks != nil {
			if releaseErr := m.chunks.ReleaseForPurge(ctx, blob.CID); releaseErr != nil {
				code := publicMediaErrorCode(releaseErr)
				execution.Errors = append(execution.Errors, repository.MediaPurgeError{CID: blob.CID, Code: code, Detail: mediaFailureDetail(code)})
				failure = true
			}
		}
		if failure {
			continue
		}
		if deleteErr := m.store.Delete(ctx, blob.CID); deleteErr != nil {
			code := publicMediaErrorCode(deleteErr)
			execution.Errors = append(execution.Errors, repository.MediaPurgeError{CID: blob.CID, Code: code, Detail: mediaFailureDetail(code)})
			continue
		}
		execution.UniqueMediaItemsRemoved++
		execution.MediaLogicalBytesRemoved += blob.Size
	}
	return execution
}
