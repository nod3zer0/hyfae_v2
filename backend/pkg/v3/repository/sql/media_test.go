package sql_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newMediaStore(t *testing.T) repository.MediaRepository {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s.Media()
}

func TestMediaRepo_PutGetRoundTrip(t *testing.T) {
	r := newMediaStore(t)
	ctx := context.Background()

	require.NoError(t, r.Put(ctx, repository.MediaBlob{
		CID:      "bafybeigd",
		SHA256:   "aabbcc",
		DataPath: "/tmp/blocks/bafybeigd",
		Size:     1024,
		Pinned:   true,
	}))

	got, err := r.Get(ctx, "bafybeigd")
	require.NoError(t, err)
	assert.Equal(t, "bafybeigd", got.CID)
	assert.Equal(t, "aabbcc", got.SHA256)
	assert.True(t, got.Pinned)
	assert.Equal(t, int64(1024), got.Size)
}

func TestMediaRepo_GetBySHA256(t *testing.T) {
	r := newMediaStore(t)
	ctx := context.Background()

	require.NoError(t, r.Put(ctx, repository.MediaBlob{
		CID:      "bafybeigd",
		SHA256:   "aabbcc",
		DataPath: "/tmp/blocks/bafybeigd",
		Size:     1024,
	}))

	_, err := r.GetBySHA256(ctx, "aabbcc")
	require.NoError(t, err)
	_, err = r.GetBySHA256(ctx, "ffddee")
	assert.Error(t, err, "unknown sha256 should not resolve")
}

func TestMediaRepo_PinUnpinAndListPinned(t *testing.T) {
	r := newMediaStore(t)
	ctx := context.Background()

	for _, cid := range []string{"cid1", "cid2"} {
		require.NoError(t, r.Put(ctx, repository.MediaBlob{
			CID: cid, SHA256: "sha-" + cid, DataPath: "/tmp/" + cid, Size: 1,
		}))
	}

	pinned, err := r.ListPinned(ctx)
	require.NoError(t, err)
	assert.Empty(t, pinned, "freshly-put blobs are cache by default")

	require.NoError(t, r.SetPinned(ctx, "cid1", true))
	require.NoError(t, r.SetPinned(ctx, "cid2", true))
	pinned, err = r.ListPinned(ctx)
	require.NoError(t, err)
	assert.Len(t, pinned, 2)

	require.NoError(t, r.SetPinned(ctx, "cid2", false))
	pinned, err = r.ListPinned(ctx)
	require.NoError(t, err)
	assert.Len(t, pinned, 1)
	assert.Equal(t, "cid1", pinned[0].CID, "oldest pin first for deterministic eviction order")
}

func TestMediaRepo_EvictionCandidatesFavorLeastRecentlyAccessed(t *testing.T) {
	r := newMediaStore(t)
	ctx := context.Background()

	// Three cache blobs; a and c were accessed later than b.
	for _, m := range []repository.MediaBlob{
		{CID: "a", SHA256: "sha-a", DataPath: "/tmp/a", Size: 1},
		{CID: "b", SHA256: "sha-b", DataPath: "/tmp/b", Size: 1},
		{CID: "c", SHA256: "sha-c", DataPath: "/tmp/c", Size: 1},
		{CID: "p", SHA256: "sha-p", DataPath: "/tmp/p", Size: 1, Pinned: true},
	} {
		require.NoError(t, r.Put(ctx, m))
	}
	require.NoError(t, r.Touch(ctx, "a", 300))
	require.NoError(t, r.Touch(ctx, "b", 100))
	require.NoError(t, r.Touch(ctx, "c", 300))

	// Fingerprinting the pinned blob must make its access time newer
	// without ever making it evictable.
	require.NoError(t, r.Touch(ctx, "p", 999))

	candidates, err := r.ListEvictable(ctx)
	require.NoError(t, err)
	require.Len(t, candidates, 3)
	assert.Equal(t, "b", candidates[0].CID, "least recently accessed first")
}

func TestMediaRepo_TotalAndPinnedSize(t *testing.T) {
	r := newMediaStore(t)
	ctx := context.Background()

	for _, m := range []repository.MediaBlob{
		{CID: "a", SHA256: "sha-a", DataPath: "/tmp/a", Size: 100, Pinned: true},
		{CID: "b", SHA256: "sha-b", DataPath: "/tmp/b", Size: 50},
	} {
		require.NoError(t, r.Put(ctx, m))
	}

	stats, err := r.SizeStats(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(150), stats.Total)
	assert.Equal(t, int64(100), stats.Pinned)
}

// TestMediaRepo_PinnedSetSurvivesReopen is ticket 21's restart-survival
// criterion pinned at the store layer: a media store opened on one file,
// closed, and reopened on the same file still serves every pinned blob —
// the composition root guarantees one DataDir per identity, and this test
// proves the store half of that story (the FFI root passing the same dir
// twice is the trivially-true other half). Cache-flag blobs survive too —
// eviction is the only thing allowed to drop a blob, never an app restart.
func TestMediaRepo_PinnedSetSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	dsn := dir + "/media.db"
	ctx := context.Background()

	s1, err := sqlstore.NewStore(dsn)
	require.NoError(t, err)
	require.NoError(t, s1.Media().Put(ctx, repository.MediaBlob{
		CID: "bafy-pinned", SHA256: "sha-1", DataPath: "/data/1", Size: 10, Pinned: true,
	}))
	require.NoError(t, s1.Media().Put(ctx, repository.MediaBlob{
		CID: "bafy-cached", SHA256: "sha-2", DataPath: "/data/2", Size: 20,
	}))
	require.NoError(t, s1.Close())

	s2, err := sqlstore.NewStore(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s2.Close() })

	pinned, err := s2.Media().Get(ctx, "bafy-pinned")
	require.NoError(t, err)
	assert.True(t, pinned.Pinned)

	cached, err := s2.Media().Get(ctx, "bafy-cached")
	require.NoError(t, err)
	assert.False(t, cached.Pinned)

	stats, err := s2.Media().SizeStats(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(30), stats.Total)
	assert.Equal(t, int64(10), stats.Pinned)
}
