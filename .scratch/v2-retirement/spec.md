# Spec: retire the pre-v3 tree

Status: resolved (2026-10-30, all five tickets)
Started: 2026-10-29

## Goal

Delete the code the pre-v3 architecture left behind, so that `backend/pkg` holds
only what the v3 engine actually runs. "The migration finished long ago" is a
claim about the *app path*, not about every package outside `pkg/v3`, so this
spec starts from measured imports rather than from directory names.

## What the graph actually says (measured 2026-10-29)

`go list -deps` on the shipped binary (`cmd/hyfae_ffi`) plus `pkg/v3/...`:

    cmd/hyfae_ffi pkg/blobfile pkg/chunking pkg/relay pkg/rtc
    pkg/sealedkey pkg/store pkg/swarm pkg/v3 pkg/yggdrasil

Three tiers fall out of that, and they are not the same decision:

1. **Dead.** Only `cmd/httpapi` reached them. Gone in ticket 01.
2. **Reached only by the pre-v3 testbench.** `pkg/chat`, `pkg/comment`,
   `pkg/friendship`, `pkg/identity`, `pkg/messaging`, `pkg/network`,
   `pkg/rendezvous`, `pkg/router`, `pkg/twitter`, `pkg/wiki`, `pkg/wot`.
   Ticket 02.
3. **Live, but on the wrong side of the seam.** `pkg/swarm`, `pkg/store`,
   `pkg/relay`, `pkg/yggdrasil` — `pkg/v3/modules/swarm/swarm.go` imports
   `oldswarm "…/pkg/swarm"` and opens a dedicated `pkg/store.DB` at
   `DataDir/hyfae.db`. Tickets 03 and 04.

Not v2 at all, despite living outside `pkg/v3`: `pkg/blobfile`, `pkg/chunking`,
`pkg/rtc`, `pkg/sealedkey`, `pkg/erddoc`. The v3 media module and the FFI root
use the first four. They stay.

## Decisions taken

- **2026-10-29, the owner:** port the P2P stack into v3 *first*, then delete the
  old directories. Not "keep it where it is", and not "drop P2P seeding". So
  `pkg/store`'s P2P schema gets a real home behind `repository.Store`, and
  `hyfae.db` retires instead of coexisting with `hyfae_v3.db` forever.
- **2026-10-29, the owner:** trim the harness to v3 rather than keeping the
  legacy feature packages for its sake. Measured since then: the trim is a
  deletion, not a rewrite, because `pkg/hyfsim` — the harness the ADR 0035/0036
  runs went through — imports exactly one testbench package, `localrelay`,
  which touches no legacy code. See ticket 02.

## Order

01 → 02 → 03 → 04 → 05. Only 03 is real engineering; 01, 02 and 04 are
deletions that 03's outcome unblocks. Each ticket is its own `jj` change.

## The trap to not fall into

`pkg/store/db.go` says out loud why it refuses a schema reset: this database
"also holds the user's Yggdrasil identity/peer_id". `p2p_identity` holds the
libp2p private key and the Yggdrasil key. Any port that creates a fresh database
and drops that table silently gives every existing node a new swarm identity —
which breaks routes other peers learned, and looks like a network bug rather
than a migration bug. Ticket 03 carries a copy step for it.
