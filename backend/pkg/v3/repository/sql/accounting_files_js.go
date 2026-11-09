//go:build js

package sql

import "errors"

var errBrowserFilesystemStats = errors.New("browser OPFS/IndexedDB file sizes are not exposed by the active storage driver")

func platformFileMeasurementsSupported() bool { return false }

func platformFileSize(string) (int64, bool, error) {
	return 0, false, errBrowserFilesystemStats
}
