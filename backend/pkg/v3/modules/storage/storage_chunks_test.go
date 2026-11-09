//go:build !js

package storage_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	storagepublic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/storage"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestStoragePublicOperations_SharedChunksAreMeasuredOnce(t *testing.T) {
	f := newAccountingFixture(t, ":memory:", t.TempDir(), nil)
	first := f.putMedia("chunk-root-one", "first whole payload")
	second := f.putMedia("chunk-root-two", "second whole payload")
	shared := []byte("one independently measured shared leaf")
	manifest := mediaManifestForTest(first.CID, first.SHA256, int64(len(shared)), first.CID)
	if err := f.media.Chunks().SaveManifest(context.Background(), manifest); err != nil {
		t.Fatal(err)
	}
	other := mediaManifestForTest(second.CID, second.SHA256, int64(len(shared)), first.CID)
	if err := f.media.Chunks().SaveManifest(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	sharedPath := filepath.Join(f.dir, "media", "blocks", first.CID)
	if err := os.MkdirAll(filepath.Dir(sharedPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedPath, shared, 0o600); err != nil {
		t.Fatal(err)
	}
	var response storagepublic.SummaryResponse
	f.call("storage", "summary", storagepublic.ReadRequest{}, &response)
	physical := response.Physical.Media.SharedChunkBytes
	if physical.State != repository.MeasurementAvailable || physical.Bytes == nil || *physical.Bytes != int64(len(shared)) {
		t.Fatalf("two roots sharing one leaf measured %+v, want exactly %d unique bytes", physical, len(shared))
	}
	var independentTotal int64
	for _, root := range []string{first.CID, second.CID} {
		info, err := os.Stat(filepath.Join(f.dir, "media", "chunks", root, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		independentTotal += info.Size()
	}
	if response.Physical.Media.ManifestBytes.Bytes == nil || *response.Physical.Media.ManifestBytes.Bytes != independentTotal {
		t.Fatalf("manifest sizes = %+v, want independent os.Stat total %d", response.Physical.Media.ManifestBytes, independentTotal)
	}
}

func mediaManifestForTest(root, sha string, size int64, chunkCID string) chunking.Manifest {
	return chunking.Manifest{Root: root, SHA256: sha, Size: size, Pieces: []chunking.Piece{{CID: chunkCID, Index: 0, Size: size}}}
}
