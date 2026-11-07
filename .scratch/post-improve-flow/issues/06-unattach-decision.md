# 06: Unattach of my own context - the delete-semantics decision

Type: task
Status: resolved
Blocked by: 03
ADR: 0035 (kind 30007 is parameterized-replaceable; what does "this
post has no context from me" look like on the wire?)

## Question

01's yours-section deliberately omitted unattach: replacing is covered
by the 30007 replace rule, but REMOVING my attachment outright has no
op today, and the honest options differ in what strangers' nodes will
show:

1. **NIP-09 deletion request** (kind 5 naming my attach event): relays
   drop the row everywhere; local nodes that missed the request keep
   the row until resync. The "delete is a hint" nostr story, exactly
   as the post module's other deletes do or do not honor it (check
   what the post module's own delete does before choosing its shape).
2. **An empty-marker replacement** (a 30007 with the same d and no
   context tag): latest-wins everywhere relays already enforce, and
   ingest treats it as the row's tombstone. Deterministic, at the
   price of a tombstone event shape nothing else in the kind uses -
   and ingest (attachContextFromEvent) currently REJECTS triple-less
   events as malformed, which would need to learn the tombstone.
3. **No unattach at all** (replace-only forever): the YAGNI branch;
   removing is what mute does for MY view, and my attachment stays for
   others. Needs an explicit owner call because the replace sentence
   otherwise quietly promises a way out that does not exist.

➡️ Recommendation: (1), one `post.detachContext` op that signs a
deletion request and drops the local row with a staleness rule the
same as the notes' delete precedence, IF the post module's existing
deletes already follow NIP-09; (2) if they do not. Decide with the
delete-precedence answer in hand, not before.

## Comments

## Answer

Chosen option 1: `post.detachContext` signs a NIP-09 kind-5 deletion
request for the signer's own NIP-33 address,
`30007:<attacher-pubkey>:<post-id>`, with `k=30007`. It has no `e` tag,
so it cannot delete the underlying post. The operation takes only the
post ID; the attacher is always the signer, never a caller-supplied or
collapsed-card pubkey. No attachment-event-ID storage or schema
migration is needed.

Local removal and remote deletion ingestion use the same
author-and-timestamp-guarded repository operation. A foreign signer
cannot remove another attacher's row, an older deletion cannot remove a
newer replacement, and an unknown or unheld address is a best-effort
no-op. The result distinguishes `detached` from `published`: local
removal succeeding while publication fails is reported honestly, not as
remote success.

The backend chooses each one-card-per-article representative by trust,
then propagates the aggregated `attachedByViewer` ownership fact to that
representative. The frontend carries this flag through the wire model
and `copyWith`. It offers removal for the viewer's own slot even when
the visible card credits another, more-trusted attacher; another
person's attachment alone never exposes the control.

The confirmation states that the post, article, and other people's
attachments remain. English and Czech copy cover the result and the
local-only case. Outcome feedback is an inline live region inside the
modal: a page SnackBar was present in the widget tree but hidden behind
the modal in the first real render, so it was not sufficient feedback.

Verification:

- Focused Go regression tests cover ownership, deletion authorization,
  timestamps, preservation of the post and other attendees, collapsed
  attribution, unheld targets, and failed publication.
- `go test -tags=sqlite_fts5` passes for `pkg/v3/modules/post`,
  `pkg/v3/repository`, and `pkg/v3/repository/sql`. The repository's SQLC
  output was regenerated from an ASCII-only deletion query.
- The focused frontend run passes all 56 tests across the Improve sheet,
  context decoding, design-doctrine guard, and theme-contrast suites.
  Focused analysis of the seven changed Dart source/test paths reports
  no issues.
- `flutter test integration_test/screenshot_test.dart -d linux
  --plain-name 'interaction state: own attachment removal'` passes. The
  three inspected desktop PNGs show a readable removal control and
  confirmation without overflow, then the empty own slot together with
  the visible message "Your attachment was removed on this device, but
  the deletion request was not published."
- Native rendering used a job-local libsecret development root, without
  installing system packages or changing dependency manifests. Its
  isolated build demoted only the bundled secure-storage header's
  deprecated-literal-operator warning.

NIP-09 remains a deletion request, not guaranteed erasure: relays and
nodes that miss it may retain remote copies. There is no standing
tombstone or promised global garbage collection.

There is no `map.md` at the top of `.scratch/post-improve-flow/`, so this
ticket holds the complete decision record; no map link was invented.
