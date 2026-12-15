//go:build !js

package media

import "path/filepath"

// effectiveMediaPathForTier on native: the shipped artifact's
// /opfs/<p8>/media/<cid> key maps to this tier's own media dir under
// the engine's dataDir. Every other path (the node's own uploads) is
// already an absolute native path and passes through unchanged.
func effectiveMediaPathForTier(path, dataDir string) string {
	return filepath.Join(dataDir, "media", filepath.Base(path))
}
