# Quote edit preserves its original q-target

Status: done (2026-11-15), limited to the reported reference loss. The
separate replacement-model question remains pending an intelligible
owner answer; this fix deliberately does not select either model.

## Problem and fix

Editing a quoted post lost the original reference because
`twitter_feed_provider.createPost` bundled content, tags, media, and
language translation but never carried `quoteId`.

`createPost` now accepts nullable `quoteId`, preserves it in its
immediate local-first model, and includes it in `post.create`.
Composition passes `widget.translateOf?.quoteId ?? widget.editOf?.quoteId`
alongside the existing `translateOf` source-version link. Both remain
independent: `translateOf` names this edited version's lineage, `quoteId`
is the NIP-18 original being quoted. No comment event or new protocol
shape is involved.

## Verification

`quote_edit_preserves_reference_test.dart` drives the real composer's
Sprout action with a q-carrying original edit and asserts:

- content and existing translateOf remain;
- original quoteId is retained in the emitted post.create payload;
- nothing is emitted as a thread comment.

Existing tweet edit and quote-flow tests also pass.
