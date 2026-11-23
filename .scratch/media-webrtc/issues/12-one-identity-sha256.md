# 12: One identity for content — collapse the sha256/CID pair to sha256

Type: refactor
Status: planned (analysis + step list complete; execution next)

## Why there are two names today

- **sha256** (imeta `x`): the whole file's hash — the verification key,
  the Nostr-standard identifier (NIP-92), and the Blossom URL's address
  (`GET /<sha256>`). Both external contracts already speak it.
- **CID**: for files ≤ one chunk (64 KiB) it is literally the sha256
  re-encoded as a raw CIDv1 — the same identity in base32 clothing. For
  larger files it is the UnixFS **DAG root** — the chunk plane's
  address, inherited from the IPFS convention (boxo balanced layout,
  dag building on every put just to name a file).

Why CID cannot be the survivor: for large files the DAG root is not a
hash of the whole file — bytes cannot be verified against it without
walking the DAG — so sha256 must exist anyway for verification, and
CID-as-primary keeps two names plus the DAG machinery. sha256-as-primary
leaves exactly one name and deletes the machinery.

The dual identity is the two-names-for-one-blob defect class (media
ticket 04): adoptBlob's requested-CID preservation, Get-by-CID vs
Get-by-SHA256 double lookups, and every `cid != ""` branch in the ops.

## The collapse (owner directive: no backward compatibility, no users)

One identity = the file's sha256 (hex), everywhere:

1. **pkg/chunking** — `Split(r)` replaces `Layout`+`Plan`: one
   splitter+hash pass returns (sha256, size, pieces); each piece's
   identity is its own sha256 hex (`Piece.Hash` replaces `Piece.CID`);
   `Manifest.Root` deleted; `Plan` and the discard DAGService deleted
   (the DAG existed only to derive and re-walk the root); `VerifyPiece`
   becomes a plain sha256 check. Draft written 2026-11-22 (reverted
   pending execution — consumers must move in the same change).
2. **pkg/v3/chunkstore** — blocks keyed by the piece's sha256 hex
   (today they are keyed by the same hash in CID encoding);
   `SHA256ToCID`/cid.go deleted.
3. **pkg/v3/modules/media** — `addressContent` returns sha256 only (no
   DAG build for the address); the manifest builds from `Split`;
   `GetRequest.CID`, the imeta `cid` tag, and `SHA256ToCID` deleted;
   `resolveLocal`/`heldBy` single-key.
4. **Schema** — `media_blobs` loses the `cid` column (sha256 becomes
   the primary key); sqlc queries regenerated; `MediaBlob.CID` →
   deleted. Stored rows on the owner's devices self-heal: the media
   store's corrupt-row path drops a row whose bytes fail verification
   and re-fetches (no migration to preserve).
5. **Frontend** — `MediaAttachment.cid` and the composer's imeta cid
   tag deleted; ops' `cid` payload keys removed.
6. **erd regen** after the schema change (TestERD_IsUpToDate).

Wire changes inside the swarm signal manifest (`Chunks []Piece`) are
both-sides-rebuilt, per the no-compat directive.

## Sequencing note

Do not start mid-testing-session: the change must land as one complete
unit across chunking/chunkstore/swarm/media/schema/frontend with all
suites green before either device rebuilds.
