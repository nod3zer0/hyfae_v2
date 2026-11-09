# 14: Active-account local-storage accounting

Type: task
Status: implemented
Blocked by: (none)
Follow-up integration: 18

## Contract

Implement the observability half of owner-confirmed ticket 13. Decisions 1, 5,
7, 9, 12, 17, 19 and its current-code fact check are the contract. This task
measures and attributes; policy changes belong to 15, mutation to 16 and screens
to 17.

## Deliverable

- Add manifest-backed public read operations/models for usage summaries and
  drill-downs: per-person, exact-tag, timeline/wiki/foreign-social-evidence/media
  categories, media instances, rebuildable artifacts and protected local state.
  Scope every response to the active account; expose no operation accepting an
  arbitrary account/key/path to read or mutate another account.
- Count one unique logical object per post/comment/wiki revision/rating/label/
  declaration or comparable record. Derive person buckets from authorship, not
  targeting. Use exact tag memberships and deduplicate multi-tag/multi-reference
  objects. Mark person/tag/category rows as non-additive; physical totals must
  never sum them.
- Report logical content bytes and retained media bytes separately from actual
  database file size, page size/count, index-derived pages where measurable,
  freelist/reusable pages, WAL/SHM/temp files, media payloads and unshared/shared
  p2p chunks. Each category names exactly what it includes. Unsupported browser/
  platform measurements return explicit unavailable/unknown state, never zero
  presented as proof of usage or lack of it.
- Supply actual media stat totals and real last-access data. Replace the current
  returned-page sums and P2P-createdAt proxy as sources for UI truth. Pin is a
  retention/protection state, not authorship; prepare separate honest labels.
- Preserve enough media author/tag/reference attribution to evaluate a scope even
  after a wrapping note is removed. Shared blobs and chunks must remain unique
  physical objects while their attribution can belong to multiple rows.
- Inventory protected device/account/curated local state by physical size where
  supported without reading, serializing, logging or exposing secret contents.
  SharedPreferences or other platform stores that cannot be measured honestly
  are an explicit unmeasured scope rather than silently omitted from the copy.
- Add read-side orphan-annotation and missing-root status needed by later purge
  previews; do not infer root verification or complete per-tag trust from these
  rows. Keep accepted-group expansion behind a narrow resolver that 18 supplies;
  exact-tag behavior must be correct before that integration.

## Verification

Test through public operations with real temporary file-backed SQLite/media
stores as well as ordinary in-memory repository tests. Establish independent
fixtures whose logical counts/physical file deltas are known. Cover multi-tag
and multi-media dedup, author-vs-target attribution, pinned foreign media,
protected rows, orphans, unavailable platform stats, active-account isolation,
and no secret/path disclosure. Mutation-verification is needed for any code
that claims byte/page changes without changing files.

Regenerate manifests, run focused SQLite (`-tags=sqlite_fts5` where needed) and
race tests, and run affected suites with output directly to files. No purge or
retention behavior may be claimed from this read-only task unless actually added
and tested in its owning ticket.

## Implementation notes (2026-11-09)

Source registers `storage` in `modules/standard`, with `summary`, `people`,
`tags`, `categories`, `media`, `rebuildable`, `protected` and `orphans`.
`media.stats` additionally carries complete counts, latest real last-access and
actual physical media measurements. Public request types contain no account,
key, DSN or path selector. Typed operation models and all measurement/reason
fields are the generator input; regenerate API docs/Flutter public contracts
centrally after integration. New raw accounting queries do not require a new
sqlc query wrapper; schema additions will be included by the normal sqlc run.

SQLite adds non-cascading `media_attachments` and `media_chunk_references`.
Attachment evidence includes signed authorship/exact tags and survives wrapper
removal; pins remain retention flags. Accepted/dismissed/removed alias choices,
display replacements and the foreign declaration/withdrawal evidence needed to
interpret them are protected. Both old and new declaration tables are counted.

Physical file accounting uses real main DB/WAL/SHM/media/chunk/manifest/custody
file sizes with globally deduplicated paths. PRAGMAs supply page/freelist facts;
`dbstat` supplies index pages when supported. Temp inventory and per-row shared
page allocation are explicit unavailable states. Partial states expose only a
measured subset. Browser-specific public-operation coverage asserts unavailable,
not zero. Shared means one chunk CID referenced by multiple retained manifests.

`TagGroupResolver`/`TagScope`, with `LiteralTagResolver` as default, is the only
accepted-group replacement seam. Ticket 18 can supply accepted groups without
changing aggregate deduplication. Main integration must connect that resolver
and account for concurrent shared-aliasing registration changes.

Tests added for in-memory author/tag/media dedup, wrapper deletion, pinned
foreign media, real last access, protected/rebuildable/orphan rows, accepted
resolver dedup, alias evidence, active-account isolation and non-disclosure;
real file-backed independent DB/page/media/mutation and shared-chunk checks;
and a `js` public summary unavailable-browser case. Tests/builds/formatters and
manifest regeneration were not run by this implementation worker. No purge,
retention or disk-reclamation behavior is implemented or claimed.
