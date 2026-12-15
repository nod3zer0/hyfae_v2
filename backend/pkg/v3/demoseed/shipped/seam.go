//go:build !js

package shipped

import (
	"os"
	"path/filepath"
)

// mediaStat answers whether the media plane will find a blob's bytes
// on this tier, under the runtime key the shipped rows name.
//
// Native: the media module normalizes a /opfs/<p8>/media/<cid> row
// path to its own DataDir's media dir (resolveLocal's shipped-path
// rewrite), so the effective file is <mediaDir>/<cid> — the directory
// Materialize wrote. The row path itself names nothing on an os
// filesystem, and that is fine: it is a KEY, not a path, on this tier.
func mediaStat(runtimeKey, mediaDir, cid string) error {
	_, err := os.Stat(filepath.Join(mediaDir, cid))
	return err
}
