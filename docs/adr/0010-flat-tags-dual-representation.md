# Tags: flat, dual wire representation, no generic edge table

Tags are flat, not hierarchical. Nobody can own a taxonomy in an admin-less network, users would fragment one community across disagreeing paths, and the inheritance a tree would give is already recovered because a rating credits every tag a post carries — co-tagging does what parent-walking was for. Relatedness between tags comes from co-occurrence, never declared structure.

A tag is both a filter and a place, using two wire mechanisms for different jobs: `t` tags on `kind:1` for ordinary membership and feed filtering (readable by every stock Nostr client via plain NIP-12 `REQ`), and NIP-73 `I`-tag addressing only where something must reference a tag as an object (a wiki topic page, a tag-repair label). Near-duplicate tags are resolved socially — search-time similarity plus manual aliasing, the same pattern as tag-repair — rather than by a mechanical normalization rule beyond basic case/whitespace handling.

A generic topic-node-plus-signed-edge-table substrate (unifying `REPLY_TO`/`CITES`/`FORK`/`REVISE`/`TAGGED` into one model) is explicitly not built at this stage — a substrate refactor with no near-term user-visible payoff. Wiki articles are tagged like any other content; a tag never defines or owns an article, whose identity is its title/slug.
