package chunking

import (
	"context"
	"fmt"

	"github.com/ipfs/boxo/ipld/merkledag"
	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
)

// Piece is one independently addressable raw UnixFS leaf. Offset is its
// position in the reassembled file, in the DAG's original link order.
type Piece struct {
	CID    string `json:"cid"`
	Index  int    `json:"index"`
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
}

// Manifest names the canonical chunk layout of one media blob.
type Manifest struct {
	Root   string  `json:"root"`
	SHA256 string  `json:"sha256"`
	Size   int64   `json:"size"`
	Pieces []Piece `json:"pieces"`
}

// BlockGetter is the local-only half of a blockstore used by Plan. An exchange
// must not be hidden behind this interface: answering a peer's chunk claim may
// inspect local possession, not trigger an unbounded retrieval of its own.
type BlockGetter interface {
	Get(context.Context, cid.Cid) (blocks.Block, error)
}

// Plan walks a local UnixFS DAG and returns its raw leaves in file order. Every
// block is checked against its link CID by the blockstore's Get implementation;
// VerifyPiece applies the same check to bytes received over another transport.
// A one-leaf raw file is a valid plan too, so callers need no second swarming
// protocol for small media.
func Plan(ctx context.Context, getter BlockGetter, root cid.Cid) ([]Piece, error) {
	if getter == nil || !root.Defined() {
		return nil, fmt.Errorf("chunking: plan requires a local blockstore and root")
	}
	var pieces []Piece
	var offset int64
	var walk func(cid.Cid) error
	walk = func(c cid.Cid) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		b, err := getter.Get(ctx, c)
		if err != nil {
			return fmt.Errorf("chunking: local block %s: %w", c, err)
		}
		actual, err := c.Prefix().Sum(b.RawData())
		if err != nil || !actual.Equals(c) {
			return fmt.Errorf("chunking: local block %s failed CID verification", c)
		}
		if c.Prefix().Codec == cid.Raw {
			pieces = append(pieces, Piece{
				CID: c.String(), Index: len(pieces), Offset: offset, Size: int64(len(b.RawData())),
			})
			offset += int64(len(b.RawData()))
			return nil
		}
		n, err := merkledag.DecodeProtobufBlock(b)
		if err != nil {
			return fmt.Errorf("chunking: decode UnixFS node %s: %w", c, err)
		}
		for _, link := range n.Links() {
			if err := walk(link.Cid); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if len(pieces) == 0 {
		return nil, fmt.Errorf("chunking: DAG %s contains no raw leaves", root)
	}
	return pieces, nil
}

// VerifyPiece verifies an inbound leaf independently of the eventual whole-file
// check. Its size and position still have to match the Plan chosen by the
// requester; this function establishes the content-addressed identity only.
func VerifyPiece(p Piece, data []byte) error {
	c, err := cid.Decode(p.CID)
	if err != nil {
		return fmt.Errorf("chunking: invalid piece CID: %w", err)
	}
	if c.Prefix().Codec != cid.Raw {
		return fmt.Errorf("chunking: piece %s is not a raw leaf", p.CID)
	}
	if int64(len(data)) != p.Size {
		return fmt.Errorf("chunking: piece %d has %d bytes, expected %d", p.Index, len(data), p.Size)
	}
	actual, err := c.Prefix().Sum(data)
	if err != nil {
		return fmt.Errorf("chunking: hash piece %d: %w", p.Index, err)
	}
	if !actual.Equals(c) {
		return fmt.Errorf("chunking: piece %d hashes to %s, expected %s", p.Index, actual, c)
	}
	return nil
}

// MaxPieces bounds a manifest on a signaling event. Canonical 256 KiB leaves
// can cover the 256 MiB fetch ceiling; the separate 64 KiB event encoding cap
// usually binds first, at roughly 128 MiB. Above that limit the requester keeps
// the existing whole-file compatibility path. The numeric bound also limits
// validation work on an unselected claim before any connection is opened.
const MaxPieces = 512

const DefaultPieceSize = 256 << 10

// MaxManifestBytes caps the wire evidence, not raw block data. The canonical
// piece count above normally binds first, while malformed long CIDs cannot turn
// a have into an oversized relay event.
const MaxManifestBytes = 64 << 10
