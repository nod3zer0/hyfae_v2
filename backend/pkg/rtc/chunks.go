package rtc

import (
	"context"
	"io"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

const maxSignaledPieces = chunking.MaxPieces

// ChunkStore is the blob plane's persistent, locally verified block inventory.
// Implementations may bridge the native Bitswap blockstore, but Plan and Read
// are local-only operations; a request from a remote peer never triggers a new
// network retrieval. SaveManifest describes what is being fetched, not what is
// possessed: Read must still find and verify the individual block.
type ChunkStore interface {
	Manifest(context.Context, string, string) (chunking.Manifest, error)
	SaveManifest(context.Context, chunking.Manifest) error
	ReadChunk(context.Context, chunking.Piece) (io.ReadCloser, error)
	PutChunk(context.Context, chunking.Piece, []byte) error
}

// ServeChunks returns false when policy denies this particular request. Bytes
// are the actual requested leaf size; implementations share their unknown-peer
// allowance with relay content serving rather than replenishing it per chunk.
type ServeChunks func(request network.ServeRequest) bool

// PieceVerified observes committed leaves as parallel transfers finish. Requests
// are chosen in playback order, but completion callbacks can arrive out of order.
// Consumers can read a persisted leaf at Piece.Offset before the full file exists;
// Fetch still returns only after the whole blob passes its SHA-256 check.
type PieceVerified func(root string, piece chunking.Piece)

// chunkSequence is the whole-file compatibility view of a native block
// inventory. Each leaf is verified before it reaches the old DATA/END dialect;
// no peer request is allowed to turn this local reader into a Bitswap fetch.
type chunkSequence struct {
	ctx    context.Context
	store  ChunkStore
	pieces []chunking.Piece
	index  int
	rc     io.ReadCloser
}

func (r *chunkSequence) Close() error {
	if r.rc == nil {
		return nil
	}
	err := r.rc.Close()
	r.rc = nil
	return err
}

func (r *chunkSequence) Read(p []byte) (int, error) {
	for {
		if r.rc == nil {
			if r.index >= len(r.pieces) {
				return 0, io.EOF
			}
			rc, err := r.store.ReadChunk(r.ctx, r.pieces[r.index])
			if err != nil {
				return 0, err
			}
			r.index++
			r.rc = rc
		}
		n, err := r.rc.Read(p)
		if err == io.EOF {
			closeErr := r.rc.Close()
			r.rc = nil
			if closeErr != nil {
				return n, closeErr
			}
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}
