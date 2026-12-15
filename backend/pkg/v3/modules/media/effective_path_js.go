//go:build js

package media

// effectiveMediaPathForTier on js: the row's canonical key IS the
// blobfile twin's store key — the staged bytes sit under /opfs/<p8>/
// media/<cid>, and the RAM store answers it verbatim. Never rewrite
// to dataDir/media here: on this tier dataDir is "/opfs", and the
// slot's own subdir is the only key that was ever staged.
func effectiveMediaPathForTier(path, _ string) string {
	return path
}
