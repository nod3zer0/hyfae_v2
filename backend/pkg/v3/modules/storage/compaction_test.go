//go:build !js

package storage_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func compact(t *testing.T, f *accountingFixture) storagepublic.CompactResponse {
	t.Helper()
	var response storagepublic.CompactResponse
	f.call("storage", "compact", storagepublic.CompactRequest{}, &response)
	return response
}

func TestPurgePagesAndCompactWALSafePhysicalSavings(t *testing.T) {
	dir := t.TempDir()
	databasePath := filepath.Join(dir, "active.sqlite")
	f := newAccountingFixture(t, databasePath, dir, nil)
	for i := range 160 {
		f.saveNote(fmt.Sprintf("large-note-%03d", i), "alice", 1, []string{"compact"}, "")
	}
	f.saveNote("committed-survivor", "bob", 1, []string{"keep"}, "")
	var before storagepublic.PurgePreviewResponse
	before = purgePreview(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "compact"})
	if before.UniqueObjectCount != 160 {
		t.Fatalf("file-backed preview count = %d", before.UniqueObjectCount)
	}
	purged := purgeExecute(t, f, storagepublic.PurgeRequest{Scope: storagepublic.PurgeScopeExactTag, Tag: "compact"})
	if purged.UniqueObjectsRemoved != 160 || len(purged.Errors) != 0 || purged.AutoCompacted {
		t.Fatalf("file-backed purge auto-compacted or mismatched: %+v", purged)
	}
	if purged.DatabaseReusablePagesAfter < purged.DatabaseReusablePagesBefore || purged.DatabasePagesNewlyReusable == 0 {
		t.Fatalf("known large deletion created no exact reusable-page delta: %+v", purged)
	}
	if got := purged.DatabaseReusablePagesAfter - purged.DatabaseReusablePagesBefore; got != purged.DatabasePagesNewlyReusable {
		t.Fatalf("reusable-page accounting mismatch = %d vs %d", got, purged.DatabasePagesNewlyReusable)
	}
	if purged.LogicalContentBytesRemoved <= 0 || purged.PhysicalBefore.TotalBytes.Bytes == nil || purged.PhysicalAfter.TotalBytes.Bytes == nil {
		t.Fatalf("logical/physical results not measured independently: %+v", purged)
	}

	var summary storagepublic.SummaryResponse
	f.call("storage", "summary", storagepublic.ReadRequest{}, &summary)
	if summary.Physical.Database.FreelistPages.Value == nil || *summary.Physical.Database.FreelistPages.Value != purged.DatabaseReusablePagesAfter {
		t.Fatalf("post-purge reusable pages differ from independent accounting: response %d summary %+v", purged.DatabaseReusablePagesAfter, summary.Physical.Database.FreelistPages)
	}

	compacted := compact(t, f)
	if !compacted.Supported || compacted.State != "completed" || len(compacted.Errors) != 0 {
		t.Fatalf("compaction did not complete: %+v", compacted)
	}
	if !compacted.WALCheckpointed || compacted.WorkingSpaceEstimate.Bytes == nil || compacted.WorkingSpaceEstimate.Bytes != nil && *compacted.WorkingSpaceEstimate.Bytes <= 0 {
		t.Fatalf("compaction omitted WAL or working-space facts: %+v", compacted)
	}
	if compacted.PhysicalBytesReclaimed.Bytes == nil || *compacted.PhysicalBytesReclaimed.Bytes <= 0 {
		t.Fatalf("reusable pages were not converted into measured physical savings: %+v", compacted.PhysicalBytesReclaimed)
	}
	if compacted.PhysicalBefore.TotalBytes.Bytes == nil || compacted.PhysicalAfter.TotalBytes.Bytes == nil || *compacted.PhysicalAfter.TotalBytes.Bytes >= *compacted.PhysicalBefore.TotalBytes.Bytes {
		t.Fatalf("main/WAL/SHM physical files did not shrink: before %+v after %+v", compacted.PhysicalBefore, compacted.PhysicalAfter)
	}
	if _, err := f.store.Notes().Get(context.Background(), "committed-survivor"); err != nil {
		t.Fatalf("WAL-safe compaction lost a committed row: %v", err)
	}
	second := compact(t, f)
	if !second.ReducedPhysicalUsage {
		// A second VACUUM can change container/WAL overhead either way; it must
		// report the real measurement rather than repeat the first savings claim.
		if second.PhysicalBytesReclaimed.Bytes == nil {
			t.Fatalf("idempotent compaction reported unknown savings on a measured native database: %+v", second)
		}
	}
	encoded, err := json.Marshal(compacted)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), dir) {
		t.Fatalf("compaction response disclosed private path: %s", encoded)
	}
}

func TestCompactInMemoryDatabaseReportsUnsupportedRatherThanZeroSavings(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	f.saveNote("still-here", "alice", 1, []string{"compact"}, "")
	response := compact(t, f)
	if response.Supported || response.State != "unsupported" || response.PhysicalBytesReclaimed.Bytes != nil || response.PhysicalBytesReclaimed.Reason == "" {
		t.Fatalf("opaque/in-memory compaction fabricated support or savings: %+v", response)
	}
	if response.WorkingSpaceEstimate.State != repository.MeasurementUnavailable {
		t.Fatalf("unknown working space was reported as zero: %+v", response.WorkingSpaceEstimate)
	}
	if _, err := f.store.Notes().Get(context.Background(), "still-here"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "active.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("unsupported compact unexpectedly created an automatic database file: %v", err)
	}
}
