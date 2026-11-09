//go:build linux && !js

package storage_test

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"

	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
)

func TestCompactDiskFullFailureIsHonest(t *testing.T) {
	if os.Getenv("HYFAE_COMPACT_DISK_FULL_HELPER") == "1" {
		signal.Ignore(syscall.SIGXFSZ)
		f := newAccountingFixture(t, filepath.Join(t.TempDir(), "active.sqlite"), t.TempDir(), nil)
		for i := range 80 {
			f.saveNote(fmt.Sprintf("disk-full-%02d", i), "alice", 1, []string{"compact"}, "")
		}
		if result := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "compact"}); len(result.Errors) != 0 {
			t.Fatalf("seed purge failed: %+v", result)
		}
		limit := &syscall.Rlimit{Cur: 16 << 10, Max: 16 << 10}
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, limit); err != nil {
			t.Fatal(err)
		}
		response := compact(t, f)
		if !response.Supported || response.State != "failed" || len(response.Errors) == 0 || response.Errors[0].Code != "disk-full" {
			t.Fatalf("disk-full compaction was not reported honestly: %+v", response)
		}
		if response.PhysicalBytesReclaimed.Bytes == nil {
			t.Fatalf("failed disk-full compaction omitted actual before/after measurements: %+v", response)
		}
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestCompactDiskFullFailureIsHonest$")
	command.Env = append(os.Environ(), "HYFAE_COMPACT_DISK_FULL_HELPER=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("disk-full helper: %v\n%s", err, output)
	}
}
