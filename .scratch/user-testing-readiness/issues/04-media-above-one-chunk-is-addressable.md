# 04: A 300 KB attachment must be retrievable by another node

Type: task
Status: resolved

Already known and recorded, not a new discovery:
`lvp-implementation/issues/21-media-plane.md` lists under *Deliberate
deferrals* — "**DAG chunking for >256KiB attachments** … `handlePut` reads the
whole file and derives the raw-leaf CID … a v3-put large file announced by cid
in imeta won't resolve cross-node — bounded in practice because photos/clips
this client attaches are well under 256KiB... **they aren't.**"

`pkg/v3/modules/media/media.go:367` is still that code: `os.ReadFile` then
`SHA256ToCID(sha256Hex)` — one raw leaf, no chunker. The put-side fan-out
already calls `host.BS.PutFileChunked`, so multi-block roots exist inside the
swarm blockstore while the v3 store and the imeta announcement name a raw-leaf
CID. The fetch side is fine (the source walk verifies the reconstructed whole
file's sha256). So the defect is exactly one hand-off: the CID a peer is told
about is not the CID the bytes are addressable by.

This is a test-cohort item because camera photos and screen recordings are the
first thing a new user attaches, and the failure is invisible to the uploader:
their own view always works.

## Do

- Stream above the threshold instead of `ReadFile`: at/over 256 KiB run the
  bytes through the same chunker `PutFileChunked` uses, store the DAG root as
  the CID, keep `SHA256` as the whole-file digest (the fetch verifier already
  reads it), and keep sub-threshold files on the raw leaf so ordinary text-
  sized attachments are unaffected.
- Make store, imeta announcement and fan-out agree on one root — that agreement
  is the whole ticket.
- If the imeta event already went out with the raw-leaf CID for something big,
  do not paper over it: the put path must decide the CID *before* announcing.

## Tests

- Round-trip across two nodes: node A puts a >256 KiB file, node B resolves it
  by the announced CID and the sha256 verifies. Fails today; that failing test
  is the ticket's before-figure.
- A sub-threshold regression case proving small attachments keep their existing
  CID (so no already-stored reference silently changes meaning).

## Answer

**The defect, stated exactly.** `handlePut` hashed the whole file and announced
`SHA256ToCID(sha256Hex)`: a CIDv1 raw leaf whose block is the file's bytes. Below one
chunker block that is also what the swarm stores, so the name was right. Above it, the
bytes are stored as a UnixFS DAG — raw-leaf chunks under a dag-pb root — and the root is
a hash of the *tree*, not of the file, so no whole-file hash can produce it. The fan-out
seeded those blocks under the root while the imeta tag named the leaf. Bitswap answers
wants by CID, so a peer asking for the announced block was asking for a block that does
not exist anywhere, and the uploader saw nothing: their own `media.get` reads their disk,
not the name they published.

**One recipe, so agreement is structural.** The ticket could have been closed by making
`handlePut` reproduce `PutFileChunked`'s layout, which is two hand-written copies of a
boxo pipeline kept in step by hoping. Instead the layout now lives once, in
`pkg/chunking`:

- `chunking.Layout(dagserv, r) (root cid.Cid, sha256Hex string, size int64, err error)` —
  sha256 the stream as it is consumed, split it with `chunker.DefaultSplitter`, lay it out
  balanced with raw leaves over whatever DAG service it is given.
- `chunking.Chunked(size)` — `size > chunker.DefaultBlockSize`.
- `chunking.DiscardDAGService()` — a DAG service that drops blocks, for the side that only
  needs the address.

The seeder (`pkg/swarm/blockstore.go`'s `PutFileChunked`, now three lines of layout plus
metadata) calls it with a real blockstore; the announcer (`media.addressContent`) calls it
with the discarding one. Same code, same constants, so the two CIDs cannot drift without
the recipe itself having come apart.

**Where the line sits, and why nothing had to be migrated.** The switch is at the chunker
block size (256 KiB), which is not an arbitrary choice but the point where
`balanced.Layout` stops collapsing to a lone leaf: a file of up to and *including* one full
chunk roots at a single raw leaf whose CID is exactly `SHA256ToCID` of the file — verified
empirically at 1 B, 1 KiB, blockSize−1 and exactly blockSize (`pkg/chunking`). So
sub-threshold attachments keep the identical CID they have always had, down to the byte
where the two paths would still agree, and the new path takes over exactly where they stop
agreeing. No existing row, and no already-published tag for an ordinary attachment,
changes meaning.

**`handlePut` order.** Address the content (`addressContent`: cheap hash path under the
threshold, chunking path above), rewind, stream the blob to disk under that CID, index the
row, then hand the CID back — the imeta tag is built from what put returned, so the name is
fixed before anything is announced, which was the ticket's third demand. `os.ReadFile` is
gone; the file is streamed twice off the same fd (`io.Copy`, then `storeBlob`), so peak
memory no longer scales with the attachment.

**The same rule on the fetch side.** `adoptBlob` indexes a fetched blob under the tag's CID
when it carried one, and otherwise under what the bytes produce through the same
`addressContent`. NIP-92 allows an attachment named only by `url`+`sha256`, other clients
emit it, and a big blob fetched that way used to be stored under a raw leaf — so the node's
own later lookup by the CID somebody announced missed and re-downloaded bytes it already
held, into a second row under a second name. One name per blob, both directions.

**A self-check where the two sides meet.** `cmd/hyfae_ffi/wire_swarm.go`'s fan-out hook used
to discard what `PutFileChunked` returned. It now compares the seeded root and the seeded
sha256 against the announcement and logs a warning on mismatch (a seeding failure still
never fails a local put). Given the shared recipe a mismatch means the recipe broke — and
that log line is the only place such a break would ever surface, since every local view
stays green either way.

**Tests.** `pkg/chunking/chunking_test.go`:
`TestLayout_SingleBlockFileCollapsesToTheRawLeaf`,
`TestLayout_OneExactlyFullChunkStillCollapses`,
`TestLayout_AboveTheBlockSizeIsAMultiBlockDag`,
`TestChunkedTracksTheChunkerBlockSize`,
`TestLayout_ReadsTheStreamOnceWithoutBufferingIt`.
`pkg/swarm/blockstore_test.go`:
`TestPutFileChunked_RootIsWhatTheMediaModuleAnnounces` (seeded root == announced root at
1 KiB, exactly one block, 600 KiB). `pkg/v3/modules/media/large_attachment_test.go`:
`TestMedia_PutOfALargeFileAnnouncesTheChunkedRoot`,
`TestMedia_PutOfASubThresholdFileKeepsTheRawLeafCID` (32 B, 64 KiB, exactly one block — the
regression case), `TestMedia_PutJustOverOneChunkIsAlreadyChunked` (blockSize+1),
`TestMedia_PutStoresTheWholeFileWithoutTheOldReadAll`,
`TestMedia_GetByNamelessAttachmentIndexesItByTheChunkedRoot`.
`pkg/v3/modules/media/bitswap_e2e_test.go`:
`TestMedia_LargePutIsRetrievableByAnotherNode` — node A runs a real `media.put` with the
production fan-out shape, node B resolves `put.CID` over a mocknet Bitswap exchange and the
sha256 verifies; it also asserts the before-figure cheaply (`blockstore.Has(rawLeaf)` is
false on the node holding the file) rather than sitting out a fetch timeout. The pre-existing
`TestMedia_BitswapSourceFetchesFromAnotherNodeEndToEnd` stayed green throughout, which is
the point: it hand-seeds and never consults the announcement, which is why it could not see
this.

**Before-figure, measured.** With the threshold check temporarily forced to the old
always-hash path, four of the new tests fail: the cross-node fetch reports `no source could
supply bafkreiemmtl…`; the 600 KiB announcement reports `bafkreielnby…` where the chunked
root is `QmNMHPYi…`; blockSize+1 likewise; and the nameless fetch indexes under
`bafkreibgsz…` instead of `QmYBJkQX…`. Restored, all green.

**Verification.** `go build ./...`; `go vet ./pkg/chunking ./pkg/swarm
./pkg/v3/modules/media ./cmd/hyfae_ffi`; `GOOS=js GOARCH=wasm go vet -tags nop2p
./pkg/chunking ./pkg/v3/modules/media ./cmd/hyfae_ffi`; `go test -count=1` on those four
packages (chunking 0.07s, swarm 13.2s, media 1.09s, hyfae_ffi 2.32s), plus
`go test -count=3` on media and chunking to check the new fixtures for flakes.

**What this does not fix, stated plainly.** (1) The browser tier builds `nop2p`, whose swarm
stub wires no fan-out at all: a WASM node now announces a CID that is at least globally
meaningful, but nothing seeds the blocks, so a large attachment there is correctly
addressed and still unserved. That is the stub's gap, not this ticket's, and it is the
larger half of the media story for the primary tier. (2) Nothing repairs tags already
published before this change: a large file announced by its raw leaf stays unresolvable by
`cid` from a peer, though a reader holding the tag's `url` still gets it by `sha256`, and
from now on lands it under the right name. (3) Addressing costs one extra pass over the
file's bytes per put — read, not buffered, so it is time and not memory. (4) The live
two-node flow (`TestLiveE2E_SwarmMediaBlobCrossNode`) keeps its sub-threshold blob, since
it hand-seeds after the hosts come up and so runs before the fan-out hook exists; what was
wrong there was its comment claiming the fan-out still deferred, and it now also asserts
that the blockstore's root for those bytes equals `put.CID` and fetches by `put.CID` —
compile-checked here, exercised only on a live-relay run.
