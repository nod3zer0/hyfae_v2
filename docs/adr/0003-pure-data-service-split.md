# Pure-data/service split with reference-by-id

Data types (`Note`, `Contact`, `Circle`/`CircleConfig`) hold only pure constructors/builders and reference other entities by id, never by pointer; all network I/O and crypto lives on services (`Sender`, `Fetcher`, `Sealer`), wired together by a `Session` facade at the composition root. This keeps leaf types free of transport/store imports and lets primitives be reused headless / as a library / in-browser without dragging in I/O.

`Note` moves out of `pkg/v3/network` into `pkg/v3/social` (the thin common-objects home) as part of the substrate work — its previous location coupled every module's core domain type to the transport package, directly contradicting this split. A move, not a redesign.

**Amendment (2026-09-19, tracker-reconciliation review):** the "moves out of `pkg/v3/network` into `pkg/v3/social`" sentence above is rescinded. The pure-data/service principle this ADR exists for is intact and load-bearing — `Note` holds no I/O, everything references by id — but the FFI bridge (ADR 0020) pins `network.Note`'s Go wire shape as the public frontend contract, and every post/comment consumer imports it from `pkg/v3/network`. Moving the type would churn a now-stable boundary for a directory-layout preference, not a behavioural one. `Note` stays where it is.
