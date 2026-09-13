# Pure-data/service split with reference-by-id

Data types (`Note`, `Contact`, `Circle`/`CircleConfig`) hold only pure constructors/builders and reference other entities by id, never by pointer; all network I/O and crypto lives on services (`Sender`, `Fetcher`, `Sealer`), wired together by a `Session` facade at the composition root. This keeps leaf types free of transport/store imports and lets primitives be reused headless / as a library / in-browser without dragging in I/O.

`Note` moves out of `pkg/v3/network` into `pkg/v3/social` (the thin common-objects home) as part of the substrate work — its previous location coupled every module's core domain type to the transport package, directly contradicting this split. A move, not a redesign.
