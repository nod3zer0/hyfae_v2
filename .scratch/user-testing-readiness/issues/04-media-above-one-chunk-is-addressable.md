# 04: A 300 KB attachment must be retrievable by another node

Type: task
Status: open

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
