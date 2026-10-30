# 02: Discovery ring ingest: begin tx: context deadline exceeded

Status: open
Blocked by: none

## Question

`discoverySink.ingest` (cmd/hyfae_ffi/engine.go) uses a 5 s ctx and dies at
`begin tx`, repeatedly, every ~5 s. The store pool blocks writers when
another handle holds the single connection beyond the budget. Who holds it
that long — an ingestion path with a long outer `WithTx`, a slow read, or
post-port write pressure from the p2p tables now sharing hyfae_v3.db?
