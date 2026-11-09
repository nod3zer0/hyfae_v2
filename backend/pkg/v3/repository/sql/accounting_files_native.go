//go:build !js

package sql

import "os"

func platformFileMeasurementsSupported() bool { return true }

func platformFileSize(path string) (int64, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, true, err
	}
	return info.Size(), true, nil
}
