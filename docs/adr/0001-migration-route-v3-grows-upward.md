# Migration route: v3 grows upward, module by module

`pkg/v3` (network, wot, social, repository) grows its own engine/router/module layer and supersedes the live tree module by module — friendship, then twitter, comment, and wiki — rather than the live engine's internals being re-pointed at v3's substrate. The live tree stays intact as a working reference until each module it covers has been ported, then is retired. Chosen over re-pointing because the actual reason v3 exists is the absence of shared substrate (network layer, signing, common objects) that live modules could build on — re-pointing the old engine at v3 would keep every module hand-rolling against `db.Q` with no shared primitives, preserving exactly what the rewrite exists to escape.

**Exception**: `pkg/swarm` (Yggdrasil, libp2p, Bitswap, CID) is excluded from supersession — it is real, working infrastructure with nothing in v3 to replace it, unlike `pkg/network`/`pkg/relay`/`pkg/rendezvous`, which are superseded because their live implementations were reported broken (rendezvous never converged, WoT couldn't compute anything).

No routing shim bridges old and new engines during migration — a hard cutover once all four slices are ported, since no live deployment needs protecting during the transition.
