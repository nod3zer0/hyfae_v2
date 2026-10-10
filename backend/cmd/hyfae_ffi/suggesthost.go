package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/v3/embedding"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// suggestHost is the tag-suggestion model host (tag-suggestion ticket
// 01), registered under the post module's "suggesthost" sibling ID
// like relayhost: a pseudo-module carrying one seam (Embed) that the
// post module resolves at Provision, satisfying post's private
// suggestModel interface structurally.
//
// Two model sources, one host. Native tier: the model file
// (DataDir/static-embedding.hyfm, produced by the converter) is
// loaded lazily on first Embed — booting an engine whose user has
// never asked for a suggestion pays nothing, and an artifact that
// lands later in the data dir is picked up without a restart. Browser
// tier (tag-suggestion ticket 02): the bytes arrive through the
// storeModel op — its DataDir is nominal ("/opfs" is a browser
// storage location, not a path this process can read), so the
// artifact is delivered over the wire by the worker glue and
// persisted there by the host's native tier only where a real
// filesystem exists (on js, the persist step is a no-op and the
// worker's own OPFS copy is the persistence). No build tag needed —
// the missing file IS the switch for the disk path, and the op is
// the switch for the delivered path.
type suggestHost struct {
	// path is the artifact location, fixed at registration.
	path string

	// mu guards model across Ingest (writer) and Embed (reader); the
	// ticket-01 sync.Once could not absorb a model arriving after a
	// failed first load.
	mu    sync.RWMutex
	model *embedding.Model
}

// artifactName is the served model's filename inside DataDir.
const artifactName = "static-embedding.hyfm"

func (h *suggestHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "suggesthost", New: func() module.Module { return h }}
}

// Embed implements the post module's suggestModel seam: a missing or
// malformed artifact costs one logged error and a permanent "no
// suggestion" answer — loud once, silent never, and never an error
// the caller must handle (the op's contract makes every model-side
// absence an empty answer).
func (h *suggestHost) Embed(text string) ([]float32, bool) {
	h.mu.RLock()
	m := h.model
	h.mu.RUnlock()
	if m == nil {
		// Lazily try the disk path — absent on the browser tier, and
		// on native this is where the shipped artifact first loads.
		h.loadFromDisk()
		h.mu.RLock()
		m = h.model
		h.mu.RUnlock()
		if m == nil {
			return nil, false
		}
	}
	return m.Embed(text)
}

// loadFromDisk loads the artifact at h.path if the model is not yet
// resident and the file exists. The malformed/missing cases log once
// per call attempt but never return errors: the contract is
// empty-answer, not failure.
func (h *suggestHost) loadFromDisk() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.model != nil {
		return
	}
	data, err := os.ReadFile(h.path)
	if err != nil {
		// Absent file is the ordinary off state, not worth a log per
		// Embed call; the ticket-01 once-only loud log moved into
		// Ingest's failure path, which is the delivery that can act
		// on it.
		return
	}
	m, err := embedding.Load(data)
	if err != nil {
		log.Printf("tag suggestion unavailable: model artifact %s malformed: %v\n", h.path, err)
		return
	}
	h.model = m
}

// Ingest validates and installs model bytes delivered through the
// storeModel op (browser tier: downloaded on the main thread, handed
// over the wire). Unlike Embed, this fails loud — a user-initiated
// download that lands as garbage is an error worth surfacing, not an
// empty answer. On a tier with a real filesystem the bytes are also
// persisted to the artifact path, so the next boot's disk path finds
// them (on js the write fails silently and the worker's own OPFS
// copy is the persistence instead).
func (h *suggestHost) Ingest(data []byte) error {
	m, err := embedding.Load(data)
	if err != nil {
		return fmt.Errorf("model artifact malformed: %w", err)
	}
	h.mu.Lock()
	h.model = m
	h.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err == nil {
		// Write-then-rename so a crash mid-write never leaves a
		// truncated artifact for the next boot to load.
		tmp := h.path + ".tmp"
		if err := os.WriteFile(tmp, data, 0o644); err == nil {
			_ = os.Rename(tmp, h.path)
		}
	}
	return nil
}

// storeModelRequest is the storeModel op's payload: the artifact as
// base64 (one-shot ~12MB, a user-initiated download, so the JSON
// inflation is accepted over a chunking protocol).
type storeModelRequest struct {
	DataBase64 string `json:"dataBase64"`
}

// storeModelResponse carries back what the caller needs to know:
// whether the model is live now.
type storeModelResponse struct {
	Loaded bool `json:"loaded"`
}

// Operations implements module.Handler: the storeModel op is the
// browser tier's artifact delivery path (bytes through an op, the
// spec's delivery shape — the Go side cannot stat OPFS, so the bytes
// must cross the wire contract).
func (h *suggestHost) Operations() []module.Operation {
	return []module.Operation{
		module.Op("storeModel", h.handleStoreModel),
	}
}

func (h *suggestHost) handleStoreModel(_ context.Context, req storeModelRequest) (storeModelResponse, error) {
	data, err := base64.StdEncoding.DecodeString(req.DataBase64)
	if err != nil {
		return storeModelResponse{}, fmt.Errorf("storeModel: base64: %w", err)
	}
	if err := h.Ingest(data); err != nil {
		return storeModelResponse{}, fmt.Errorf("storeModel: %w", err)
	}
	return storeModelResponse{Loaded: true}, nil
}

// newSuggestHost returns the host. Unlike ticket 01, the host is
// always constructed (registered): the storeModel op must exist for
// the browser tier's delivery even when no artifact is on disk, and
// Embed's own lazy disk path keeps the native tier's cost at zero
// until the first suggestion. The return is never nil now; the
// signature keeps the pointer for engine.go's registration shape.
func newSuggestHost(dataDir string) *suggestHost {
	if dataDir == "" {
		return &suggestHost{}
	}
	return &suggestHost{path: filepath.Join(dataDir, artifactName)}
}
