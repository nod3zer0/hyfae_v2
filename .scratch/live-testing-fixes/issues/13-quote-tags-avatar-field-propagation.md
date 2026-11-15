# Quote posts, tag repair/alias access, and avatar identity propagation

Status: done (2026-11-15).

Owner reports:

> quote posts are showing in the comments instead of using classic
> quote posts like on other networks. Tag repair on posts is not working
> (it says that the posts does not contain the suggested tag which does
> not make sense as we are sugesting new tag). Also I cant find the tag
> alias UI anywhere. when you set profile picture its set only in
> profile editor, I cannot see it when I check my own profile, posts or
> comments.

## Quote posts

The UI emitted a thread comment. A quote is now an ordinary kind-1
post with NIP-18 `q`: `post.create {content, quoteId, tags}` inherits
the source's author-declared topics and validates the held source. Raw
signed-event rehydration restores `quoteId` without a new DB column.
`QuotedPostBlock` renders one bounded embedded source with author/load/
missing-source states and tap-through navigation; no recursive card
expansion. The quote text field now owns its controller until Flutter
actually destroys it, including exit animations.

Covered by `post.TestPost_CreateQuote*` and `quote_post_test.dart`,
plus the Linux `quote_source.png` render.

## Tag repair

`rating.dispute` intentionally requires a carried tag. The defect was
caller routing based on input provenance. The sheet now routes each
carried tag to `rating.dispute` and every non-carried tag to the existing
`moderation.flag` `annotation:suggest/<tag>` channel. No new wire kind,
no relaxation of trust-penalty semantics, no author's tags edited
implicitly. Covered alongside the original media/community cases.

## Tag aliases

The alias sheet existed but its catalogue had no ordinary entry point.
Tag subscriptions now has a global `Tag aliases` row and, where host
support exists, a per-row `Manage aliases` menu action. Feed and storage
hosts route both to the existing alias editor; long-press routes are
unchanged.

## Avatars

The upload's URL-less CID/SHA identity was dropped at multiple
frontend surfaces. The shared author model/cache now carries it through
fetches, seeds and live profile events. Own-profile and live post/
comment avatar renderers forward it to the existing media plane/avatar
widget. A URL-less partial seed causes at most one forced metadata
backfill per author per engine instance. Concurrent ordinary/forced
profile reads await the same in-flight operation; concurrent renderable
media resolutions share one future. The completion callback explicitly
returns void rather than returning its removed in-flight future (which
prevented the image from settling).

Covered by `avatar_identity_propagation_test.dart` with actual PNG byte
decoding for own profile, post and comment, not constructor checks.

## Verification

- Full frontend suite: **852 tests passing**, including the focused
  quote/tag/avatar and historical menu/navigation/moderation tests.
- All target Dart files analyze without issues.
- Complete backend verification without `-race` succeeded (all v3
  packages), alongside a passing `apic_docgen` conformance check.
- The affected `modules/post` package passes under `-race`. The whole
  backend race run is still red in paths not edited here:
  `demoseed.setClockDay` vs background delivery and relay/libp2p
  concurrency. That is reported as a limitation, not waved away as a
  quote-test failure.

All changes avoid schema migration, credential changes, replayed
secrets, or a migration/key rotation path.
