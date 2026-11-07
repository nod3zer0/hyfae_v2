package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// OpenServe opens a held blob for reading by a serve path outside the
// module's own ops — today the rtc.Manager's BlobOpener (ADR 0038), and
// it is why "share what you fetch" finally means what it says: bytes
// that arrived over HTTP enter the same store, so an HTTP-fetched
// attachment becomes webrtc-serveable the moment it lands.
//
// The posture is handleGet's local-hit rule pointed outward: a store row
// is not a promise. The bytes are hashed before a single one is served —
// a node must never stream a corrupt file to a peer under a sha256 that
// provably does not cover it — and a mismatch drops the row and the
// orphaned file exactly the way the fetch path's local hit does, so the
// rot heals by re-fetch instead of being served forever. The hash runs
// once per call, and one serve session calls twice (once to answer a
// who-has, once on the data channel's OPEN): honest peers pay a double
// read, and the ADR buys that with "never serve bytes you can't vouch
// for" — at cohort blob sizes a full read is cheap against a silent
// corruption story at the far end.
//
// A serve deliberately does NOT touch the LRU clock. handleGet's Touch
// records the owner's access; serving is somebody else asking, and a
// remote peer hammering who-has must not be able to keep this node's
// cache warm — or, via the eviction walk, shape it — from outside.
func (m *Media) OpenServe(ctx context.Context, sha256sum string) (io.ReadCloser, int64, error) {
	if sha256sum == "" || m.store == nil {
		return nil, 0, os.ErrNotExist
	}
	blob, err := m.store.GetBySHA256(ctx, sha256sum)
	if err != nil {
		return nil, 0, os.ErrNotExist
	}
	f, err := blobfile.Open(blob.DataPath)
	if err != nil {
		// Unreadable file under a live row: same verdict as a hash
		// mismatch — drop and let the fetch path heal it.
		m.dropCorrupt(ctx, blob)
		return nil, 0, os.ErrNotExist
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		f.Close()
		m.dropCorrupt(ctx, blob)
		return nil, 0, os.ErrNotExist
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sha256sum {
		f.Close()
		m.dropCorrupt(ctx, blob)
		return nil, 0, os.ErrNotExist
	}
	// The verification read left the cursor at EOF; the server reads
	// from the top.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, 0, os.ErrNotExist
	}
	return f, blob.Size, nil
}

// dropCorrupt is the fetch path's self-heal (handleGet's corrupt local
// hit) factored out for the serve path: the bytes under this row cannot
// be vouched for, so neither the row nor the file survives the
// discovery. Errors are dropped like handleGet's — a row that will not
// delete will equally not serve, and the next OpenServe tries again.
func (m *Media) dropCorrupt(ctx context.Context, blob repository.MediaBlob) {
	_ = blobfile.Remove(blob.DataPath)
	_ = m.store.Delete(ctx, blob.CID)
	if m.chunks != nil {
		m.chunks.Release(ctx, blob.CID)
	}
}
