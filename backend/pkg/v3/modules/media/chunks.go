package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/ipfs/go-cid"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// ChunkManifest is the media-plane description of a blob's canonical UnixFS
// leaves. Its root and whole-file SHA come from the attachment, and every leaf
// is independently checked before ReadChunk can return it.
type ChunkManifest = chunking.Manifest

// NativeChunks is the composition root's read/write view of the native swarm
// blockstore. Plan is local-only: a WebRTC who-has must never cause a Bitswap
// retrieval. File chunks remain available on the browser, where this is nil.
type NativeChunks interface {
	Plan(context.Context, cid.Cid) ([]chunking.Piece, error)
	Read(context.Context, cid.Cid) ([]byte, error)
	Put(context.Context, cid.Cid, []byte) error
}

// ChunkStore retains verified blocks beside the whole-file media store. A
// downloaded manifest makes pieces serveable immediately; completed and pinned
// files can always regenerate it from their verified bytes. NativeBitswap, when
// installed, supplies existing native blocks without requiring a media row.
type ChunkStore struct {
	media  *Media
	mu     sync.RWMutex
	native NativeChunks
}

func newChunkStore(m *Media) *ChunkStore { return &ChunkStore{media: m} }

// SetNative installs or replaces the native Bitswap bridge. It is safe to call
// while a swarm host is being replaced; each request uses one coherent bridge.
func (s *ChunkStore) SetNative(native NativeChunks) {
	s.mu.Lock()
	s.native = native
	s.mu.Unlock()
}

func (s *ChunkStore) nativeView() NativeChunks {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.native
}

func (s *ChunkStore) dir(root string) string {
	name := root
	if name == "" {
		name = "."
	}
	return filepath.Join(s.media.dataDir, "media", "chunks", name)
}

func (s *ChunkStore) manifestPath(root string) string {
	return filepath.Join(s.dir(root), "manifest.json")
}

// SaveManifest records the negotiation metadata before any leaf arrives. Only
// a locally verified piece can subsequently be read; the metadata is not a
// possession claim for blocks that have not arrived.
func (s *ChunkStore) SaveManifest(ctx context.Context, manifest ChunkManifest) error {
	if err := validateManifest(manifest); err != nil {
		return err
	}
	body, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err := blobfile.MkdirAll(s.dir(manifest.Root)); err != nil {
		return err
	}
	if err := blobfile.WriteFile(s.manifestPath(manifest.Root), body); err != nil {
		return err
	}
	if attribution, ok := s.media.store.(repository.MediaAttributionRepository); ok {
		chunks := make([]string, len(manifest.Pieces))
		for i, piece := range manifest.Pieces {
			chunks[i] = piece.CID
		}
		if err := attribution.RecordChunkReferences(ctx, manifest.Root, chunks); err != nil {
			return fmt.Errorf("media: record chunk references: %w", err)
		}
	}
	return nil
}

func validateManifest(manifest ChunkManifest) error {
	if _, err := cid.Decode(manifest.Root); err != nil {
		return fmt.Errorf("media: invalid chunk root: %w", err)
	}
	if manifest.Size < 0 || len(manifest.Pieces) == 0 || len(manifest.Pieces) > chunking.MaxPieces || manifest.SHA256 == "" {
		return errors.New("media: incomplete chunk manifest")
	}
	var offset, total int64
	for i, p := range manifest.Pieces {
		c, err := cid.Decode(p.CID)
		if err != nil || c.Prefix().Codec != cid.Raw {
			return fmt.Errorf("media: invalid raw chunk CID at %d", i)
		}
		if p.Index != i || p.Offset != offset || p.Size < 0 {
			return fmt.Errorf("media: chunk manifest is not file-ordered at %d", i)
		}
		offset += p.Size
		total += p.Size
		if total > maxChunkBlobBytes {
			return errors.New("media: chunk manifest exceeds transfer limit")
		}
	}
	if total != manifest.Size {
		return fmt.Errorf("media: chunk sizes total %d, not %d", total, manifest.Size)
	}
	return nil
}

const maxChunkBlobBytes = 256 << 20

// Manifest prefers existing native blocks (including a native peer which never
// had a whole-file media row), then a retained partial manifest, and finally a
// verified whole file. Only the last has to derive and retain the DAG.
func (s *ChunkStore) Manifest(ctx context.Context, sha256sum, rootCID string) (ChunkManifest, error) {
	root, err := cid.Decode(rootCID)
	if err != nil {
		return ChunkManifest{}, err
	}
	if native := s.nativeView(); native != nil {
		if pieces, err := native.Plan(ctx, root); err == nil && len(pieces) > 0 {
			var size int64
			for _, p := range pieces {
				size += p.Size
			}
			manifest := ChunkManifest{Root: rootCID, SHA256: sha256sum, Size: size, Pieces: pieces}
			if len(pieces) <= chunking.MaxPieces {
				// A native-only holder still needs the root marker for LRU
				// retention and later local possession checks.
				if err := s.SaveManifest(ctx, manifest); err != nil {
					return ChunkManifest{}, err
				}
			}
			return manifest, nil
		}
	}
	if body, err := blobfile.ReadFile(s.manifestPath(rootCID)); err == nil {
		var manifest ChunkManifest
		if json.Unmarshal(body, &manifest) == nil && manifest.SHA256 == sha256sum && validateManifest(manifest) == nil {
			return manifest, nil
		}
	}
	rc, size, err := s.media.OpenServe(ctx, sha256sum)
	if err != nil {
		return ChunkManifest{}, err
	}
	defer rc.Close()
	if !chunking.Chunked(size) {
		leaf, err := SHA256ToCID(sha256sum)
		if err != nil || (rootCID != "" && leaf.String() != rootCID) {
			return ChunkManifest{}, errors.New("media: small-file CID does not match its bytes")
		}
		return ChunkManifest{Root: rootCID, SHA256: sha256sum, Size: size, Pieces: []chunking.Piece{{CID: leaf.String(), Index: 0, Size: size}}}, nil
	}
	bs := &manifestBlocks{store: s, root: rootCID}
	root, sha, actual, err := chunking.Layout(bs.DAG(), rc)
	if err != nil {
		return ChunkManifest{}, err
	}
	if root.String() != rootCID || sha != sha256sum || actual != size {
		return ChunkManifest{}, errors.New("media: stored file does not match its chunk root")
	}
	pieces, err := chunking.Plan(ctx, localChunkGetter{s: s}, root)
	if err != nil {
		return ChunkManifest{}, err
	}
	manifest := ChunkManifest{Root: rootCID, SHA256: sha256sum, Size: size, Pieces: pieces}
	if err := s.SaveManifest(ctx, manifest); err != nil {
		return ChunkManifest{}, err
	}
	return manifest, nil
}

func (s *ChunkStore) manifestFromLocal(ctx context.Context, rootCID string) (ChunkManifest, error) {
	root, err := cid.Decode(rootCID)
	if err != nil {
		return ChunkManifest{}, err
	}
	pieces, err := chunking.Plan(ctx, localChunkGetter{s: s}, root)
	if err != nil {
		return ChunkManifest{}, err
	}
	body, err := blobfile.ReadFile(s.manifestPath(rootCID))
	if err != nil {
		return ChunkManifest{}, err
	}
	var old ChunkManifest
	if err := json.Unmarshal(body, &old); err != nil {
		return ChunkManifest{}, err
	}
	return ChunkManifest{Root: rootCID, SHA256: old.SHA256, Size: old.Size, Pieces: pieces}, nil
}

// PutChunk persists only an independently verified raw leaf. The CID is
// content-derived, so no root-owner claim is needed to make it available.
func (s *ChunkStore) PutChunk(ctx context.Context, piece chunking.Piece, data []byte) error {
	if err := chunking.VerifyPiece(piece, data); err != nil {
		return err
	}
	if err := blobfile.MkdirAll(filepath.Join(s.media.dataDir, "media", "blocks")); err != nil {
		return err
	}
	if err := blobfile.WriteFile(s.blockPath(piece.CID), data); err != nil {
		return err
	}
	if native := s.nativeView(); native != nil {
		c, _ := cid.Decode(piece.CID)
		if err := native.Put(ctx, c, data); err != nil {
			return err
		}
	}
	return nil
}

func (s *ChunkStore) blockPath(chunkCID string) string {
	return filepath.Join(s.media.dataDir, "media", "blocks", chunkCID)
}

func (s *ChunkStore) ReadChunk(ctx context.Context, piece chunking.Piece) (io.ReadCloser, error) {
	data, err := blobfile.ReadFile(s.blockPath(piece.CID))
	if err != nil {
		if native := s.nativeView(); native != nil {
			c, cerr := cid.Decode(piece.CID)
			if cerr == nil {
				data, err = native.Read(ctx, c)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if err := chunking.VerifyPiece(piece, data); err != nil {
		return nil, err
	}
	return io.NopCloser(&byteReader{data: data}), nil
}

// Release removes the media module's retained blocks when the LRU evicts or
// rejects a root. Identical leaves are shared between content roots, so their
// files stay until the last local manifest lets them go. The native Bitswap
// blockstore has its own pinning and lifetime: evicting a media row must not
// delete blocks that another native root may reference.
func (s *ChunkStore) Release(ctx context.Context, rootCID string) {
	for _, piece := range s.releasedPieces(rootCID) {
		if !s.referencedElsewhere(rootCID, piece.CID) {
			_ = blobfile.Remove(s.blockPath(piece.CID))
		}
	}
	_ = blobfile.Remove(s.manifestPath(rootCID))
	_ = blobfile.Remove(s.dir(rootCID)) // removes native empty root directory too
	if attribution, ok := s.media.store.(repository.MediaAttributionRepository); ok {
		_ = attribution.ReleaseChunkReferences(ctx, rootCID)
	}
}

// ReleaseForPurge is the error-reporting counterpart of best-effort LRU
// eviction. It keeps the root manifest/reference rows after a failure so a
// repeated purge can finish exactly the remaining work. Shared pieces with a
// valid remaining manifest are never removed.
func (s *ChunkStore) ReleaseForPurge(ctx context.Context, rootCID string) error {
	var failures []error
	for _, piece := range s.releasedPieces(rootCID) {
		referenced := s.referencedElsewhere(rootCID, piece.CID)
		if lookup, ok := s.media.store.(repository.ChunkReferenceLookup); ok {
			durable, err := lookup.ChunkReferencedElsewhere(ctx, rootCID, piece.CID)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			referenced = referenced || durable
		}
		if referenced {
			continue
		}
		if err := blobfile.Remove(s.blockPath(piece.CID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failures = append(failures, err)
		}
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	if err := blobfile.Remove(s.manifestPath(rootCID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_ = blobfile.Remove(s.dir(rootCID)) // an empty directory has no measured payload
	if attribution, ok := s.media.store.(repository.MediaAttributionRepository); ok {
		if err := attribution.ReleaseChunkReferences(ctx, rootCID); err != nil {
			return err
		}
	}
	return nil
}

func (s *ChunkStore) releasedPieces(rootCID string) []chunking.Piece {
	body, err := blobfile.ReadFile(s.manifestPath(rootCID))
	if err != nil {
		return nil
	}
	var manifest ChunkManifest
	if err := json.Unmarshal(body, &manifest); err != nil || validateManifest(manifest) != nil {
		return nil
	}
	return manifest.Pieces
}

func (s *ChunkStore) referencedElsewhere(rootCID, blockCID string) bool {
	roots, err := blobfile.ReadDir(filepath.Join(s.media.dataDir, "media", "chunks"))
	if err != nil {
		return false
	}
	for _, root := range roots {
		if !root.IsDir() || root.Name == rootCID {
			continue
		}
		for _, piece := range s.releasedPieces(root.Name) {
			if piece.CID == blockCID {
				return true
			}
		}
	}
	return false
}

type byteReader struct {
	data []byte
	off  int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.off == len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}
