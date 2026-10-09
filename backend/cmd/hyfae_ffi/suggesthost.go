package main

import (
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
// Native tier, and only when the artifact is on disk: the model file
// (DataDir/static-embedding.hyfm, produced by ticket 02's converter)
// is loaded lazily on first Embed — booting an engine whose user has
// never asked for a suggestion pays nothing, and an artifact that
// lands later in the data dir is picked up without a restart.
//
// The browser tier gets no host: its DataDir is nominal ("/opfs" is a
// browser storage location, not a path this process can stat), the
// stat below fails, and the op answers empty until ticket 02's
// bytes-through-an-op delivery lands. No build tag needed — the
// missing file IS the switch, one mechanism for both absent-model
// cases.
type suggestHost struct {
	// path is the artifact location, fixed at registration.
	path string

	loadOnce sync.Once
	model    *embedding.Model
}

// artifactName is the served model's filename inside DataDir.
const artifactName = "static-embedding.hyfm"

func (h *suggestHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "suggesthost", New: func() module.Module { return h }}
}

// Embed implements the post module's suggestModel seam: the artifact
// load rides the first call, so a missing or malformed file costs one
// logged error and a permanent "no suggestion" answer — loud once,
// silent never, and never an error the caller must handle (the op's
// contract makes every model-side absence an empty answer).
func (h *suggestHost) Embed(text string) ([]float32, bool) {
	h.loadOnce.Do(func() {
		data, err := os.ReadFile(h.path)
		if err != nil {
			log.Printf("tag suggestion unavailable: model artifact %s: %v\n", h.path, err)
			return
		}
		m, err := embedding.Load(data)
		if err != nil {
			log.Printf("tag suggestion unavailable: model artifact %s malformed: %v\n", h.path, err)
			return
		}
		h.model = m
	})
	if h.model == nil {
		return nil, false
	}
	return h.model.Embed(text)
}

// newSuggestHost returns the host when the artifact is plausibly
// present (the file exists) and nil otherwise, so an engine without
// a model never registers the seam at all — feature off, exactly the
// module-test shape.
func newSuggestHost(dataDir string) *suggestHost {
	if dataDir == "" {
		return nil
	}
	path := filepath.Join(dataDir, artifactName)
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return &suggestHost{path: path}
}
