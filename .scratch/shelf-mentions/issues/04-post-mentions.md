# 04: Post — mention on create + ingest + backlinks (`mentions` op)

**Status:** DONE

## What shipped

`CreateRequest` gained `MentionsPostID`. When the client names one, `handleCreate`
resolves it through the note repository before anything is signed (must be held
locally, must not be the caller's own post — a self-mention is a hard request
error), then appends to the event about to be signed:

- `["e", <id>, "mention"]` — the NIP-10 marker that fixes the edge
- `["p", <mentionedPost.author>]` — the p-tag that folds the mention into the
  standard note `Recipients()` / inbox-relay routing, so the mention reaches
  the mentioned author through the delivery code that already exists

and, after `Save`, writes the local edge with `SaveMention(ctx, myID, targetID)`
and fires `post.mentioned` on the notifier (`For: <mentioned author>`, payload
`{postId, by, excerpt, onPostId}`).

On ingest, the `posts` subscription's `Handle` now walks every `e` tag and, upon
a `mention` marker — accepted **at index 2 for the bare 3-elem form and at index 3
with an optional relay-hint at index 2**, per NIP-10's optional `["e", id, hint,
marker]` — persists an edge into `post_mentions` against the locally-held target
(`break`s after the first: v1 is one mention per post) and fires the same
`post.mentioned` notification. An unhold target simply skips the branch (backfill
order is unpredictable); the edge materializes the moment the target arrives.

The new `post.mentions` op is the read side: `MentionsRequest{PostID}` returns the
posts that mention PostID, each `attachEngagement`-enriched, most-recent first.

The notifier seam is new: `Post` grew a `notify module.Notifier` field captured in
`Provision` (`ctx.Notify`), keeping `WithNotifier` on the engine the only setup.

## A bug that the new tests caught

The subscription handler originally matched `tag[2] == "mention"` on every tag —
true for the 3-elem marker that `handleCreate` itself emits, false for the
4-elem `["e", id, hint, "mention"]` form every other Nostr client produces per
NIP-10 (the relay-hint sits between id and marker). The create-side test passed
because it only ever saw the bare form; the ingest-side test's four-tag fixture
exposed the off-by-one. Fixed by accepting the marker at index 2, or at index 3
when a hint occupier is present at index 2 (see the subscription in
`post.go`). The NIP-10 rule: two tag layouts mark a mention — the code now
handles both.

## Testing decisions honored

- create: the edge lands on `ListMentionsOf`, the signed event carries the
  `e`-marker + `p`-tag (`Raw` inspected), the mentioned author's notifier fires
  with `For` = their pubkey — one test covers the whole happy path, including
  cross-engine FakeNetwork delivery
- ingest: a signed kind:1 carrying a NIP-10 4-elem tag delivered into the
  holder engine persists the edge + notifies, the mentions op backlists it
- invalid: mentioning an unknown post is a request error; a self-mention is a
  request error
- backlinks: `mentions` returns every held mentioning post, most-recent first

## Open questions

- The `For` on the ingest side is the mentioned post's author, but the
  notification is recorded in the holder's own `MemoryNotifier` — whether the
  frontend actually routes the notification to the local user's UI under the
  mentioned-author key is a wire-up question for the frontend ticket

## Verification

`go test ./...` green across the backend after the NIP-10 fix; apidoc regen'd
for both surfaces (`backend/pkg/v3/API.md`, `frontend/BACKEND_API.{md,json}`);
`TestAPIDoc_IsUpToDate` and `TestOpsManifest_IsUpToDate` both green.
