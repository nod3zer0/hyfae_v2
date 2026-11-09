package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	transientMediaTTL              = 2 * time.Minute
	transientMediaMaxEntries       = 8
	transientMediaMaxBytes   int64 = 64 * 1024 * 1024
	mediaDenialTTL                 = 5 * time.Minute
)

type transientMedia struct {
	path     string
	sha256   string
	cid      string
	size     int64
	expires  time.Time
	sequence uint64
}

func (m *Media) retentionController() repository.RetentionController {
	if holder, ok := any(m.ownerStore).(repository.RetentionControllerStore); ok {
		return holder.RetentionController()
	}
	return nil
}

func (m *Media) admission(ctx context.Context, req GetRequest, size int64) (repository.AdmissionDecision, error) {
	controller := m.retentionController()
	if controller == nil {
		return repository.AdmissionDecision{Allowed: true}, nil
	}
	purpose := repository.AdmissionExplicit
	if req.Background {
		purpose = repository.AdmissionBackground
	}
	return controller.AdmitMedia(ctx, repository.MediaAdmission{SHA256: req.SHA256, CID: req.CID, Size: size,
		Author: req.Author, Tags: req.Tags, AuthoredAt: req.AuthoredAt, Purpose: purpose})
}

func mediaRequestKey(req GetRequest) string {
	if req.SHA256 != "" {
		return req.SHA256
	}
	return req.CID
}

func (m *Media) backgroundDenied(req GetRequest) bool {
	if !req.Background {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := mediaRequestKey(req)
	until, found := m.denied[key]
	if found && until.After(m.now()) {
		return true
	}
	delete(m.denied, key)
	return false
}

func (m *Media) denyBackground(req GetRequest) {
	if !req.Background {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.denied == nil {
		m.denied = map[string]time.Time{}
	}
	m.denied[mediaRequestKey(req)] = m.now().Add(mediaDenialTTL)
}

func (m *Media) transientGet(req GetRequest) (GetResponse, bool) {
	if req.Background {
		return GetResponse{}, false
	}
	m.mu.Lock()
	var entry *transientMedia
	for _, candidate := range m.transient {
		if (req.SHA256 != "" && candidate.sha256 == req.SHA256) || (req.CID != "" && candidate.cid == req.CID) {
			entry = candidate
			break
		}
	}
	m.mu.Unlock()
	if entry == nil {
		return GetResponse{}, false
	}
	if !entry.expires.After(m.now()) {
		m.mu.Lock()
		delete(m.transient, entry.sha256)
		m.mu.Unlock()
		_ = blobfile.Remove(entry.path)
		return GetResponse{}, false
	}
	if m.verifyPath(entry.path, entry.sha256) != nil {
		m.mu.Lock()
		delete(m.transient, entry.sha256)
		m.mu.Unlock()
		_ = blobfile.Remove(entry.path)
		return GetResponse{}, false
	}
	return GetResponse{Source: "transient", Path: entry.path, SHA256: entry.sha256, CID: entry.cid,
		Kept: false, Transient: true, NotKeptReason: "evictable-media-byte-cap"}, true
}

func (m *Media) adoptTransientBlob(srcPath, requestedCID, sha256Hex string) (string, string, int64, error) {
	f, err := blobfile.Open(srcPath)
	if err != nil {
		return "", "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", "", 0, err
	}
	blobCID := requestedCID
	if blobCID == "" {
		if blobCID, _, _, err = addressContent(f, info.Size()); err != nil {
			return "", "", 0, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", "", 0, err
		}
	}
	dir := filepath.Join(m.dataDir, "transient-media")
	if err := blobfile.MkdirAll(dir); err != nil {
		return "", "", 0, err
	}
	path := filepath.Join(dir, blobCID)
	out, err := blobfile.Create(path)
	if err != nil {
		return "", "", 0, err
	}
	if _, err := io.Copy(out, f); err != nil {
		out.Close()
		_ = blobfile.Remove(path)
		return "", "", 0, err
	}
	if err := out.Close(); err != nil {
		_ = blobfile.Remove(path)
		return "", "", 0, err
	}
	m.mu.Lock()
	if m.transient == nil {
		m.transient = map[string]*transientMedia{}
	}
	entry := &transientMedia{path: path, sha256: sha256Hex, cid: blobCID, size: info.Size(),
		expires: m.now().Add(transientMediaTTL), sequence: uint64(m.now().UnixNano())}
	if previous := m.transient[sha256Hex]; previous != nil {
		_ = blobfile.Remove(previous.path)
	}
	m.transient[sha256Hex] = entry
	m.pruneTransientLocked()
	m.mu.Unlock()
	return path, blobCID, info.Size(), nil
}

// pruneTransientLocked bounds both entry count and ordinary transient bytes.
// A single oversized explicit read is still supported; it occupies the sole
// slot until its fixed expiry rather than being retained as an ordinary blob.
func (m *Media) pruneTransientLocked() {
	now := m.now()
	var total int64
	entries := make([]*transientMedia, 0, len(m.transient))
	for key, entry := range m.transient {
		if !entry.expires.After(now) {
			delete(m.transient, key)
			_ = blobfile.Remove(entry.path)
			continue
		}
		total += entry.size
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].sequence < entries[j].sequence })
	for _, entry := range entries {
		if len(m.transient) <= transientMediaMaxEntries && (total <= transientMediaMaxBytes || len(m.transient) == 1) {
			break
		}
		delete(m.transient, entry.sha256)
		_ = blobfile.Remove(entry.path)
		total -= entry.size
	}
}

func (m *Media) deleteEviction(ctx context.Context, item repository.MediaEviction) (int64, error) {
	blob, err := m.store.Get(ctx, item.CID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	if blob.Pinned {
		return 0, nil
	} // a pin racing a plan always wins
	if err := blobfile.Remove(blob.DataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	if err := m.store.Delete(ctx, blob.CID); err != nil {
		return 0, err
	}
	if m.chunks != nil {
		m.chunks.Release(ctx, blob.CID)
	}
	return blob.Size, nil
}

func (m *Media) makeRoom(ctx context.Context, selected []repository.MediaEviction) error {
	for _, item := range selected {
		if _, err := m.deleteEviction(ctx, item); err != nil {
			return fmt.Errorf("media: pre-admission eviction %s: %w", item.CID, err)
		}
	}
	return nil
}

// enforceRetention is the independent automatic media pass. It uses measured
// snapshot media identities, deletes actual files, and returns bytes whose
// repository rows were actually removed—not an estimate.
func (m *Media) enforceRetention(ctx context.Context) (int64, error) {
	m.purgeMu.Lock()
	defer m.purgeMu.Unlock()
	m.admissionMu.Lock()
	defer m.admissionMu.Unlock()
	controller := m.retentionController()
	if controller == nil {
		return 0, nil
	}
	plan, err := controller.MediaPolicy(ctx)
	if err != nil {
		return 0, err
	}
	var removed int64
	for _, item := range plan.Selected {
		bytes, err := m.deleteEviction(ctx, item)
		if err != nil {
			return removed, err
		}
		removed += bytes
	}
	return removed, nil
}

func (m *Media) purgeMediaTransients() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneTransientLocked()
	for key, expiry := range m.denied {
		if !expiry.After(m.now()) {
			delete(m.denied, key)
		}
	}
}
