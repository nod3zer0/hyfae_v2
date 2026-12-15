//go:build js

package shipped

import blobfile "nod3zer0/hyfae-v2/backend/pkg/blobfile"

// mediaStat on js: the runtime key IS the blobfile twin's in-RAM store
// key — the write above registered exactly that string, and the media
// plane reads through the same seam. Stat answers the twin directly.
func mediaStat(runtimeKey, _, _ string) error {
	_, err := blobfile.Stat(runtimeKey)
	return err
}
