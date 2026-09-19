# 18: Post engagement primitives (like, repost, media)

**What to build:** The v3 `post` module currently exposes only `create` and `feed` — content and tags, nothing else. The pre-v3 Flutter app's feed also supports liking a post, reposting it, and attaching media, none of which exist anywhere in v3 (reply is *not* part of this gap — ticket 11 already unified replies into the generic `comment` module; the Flutter side just needs to call that instead of a bespoke post-reply path). This ticket adds the missing engagement primitives so ticket 17 Phase B's frontend cutover doesn't have to visibly remove liking/reposting from the app.

**Blocked by:** 07, 08

**Status:** done — with one scope renegotiation, recorded below.

- [x] ~~A post can be liked~~ → **renegotiated**: the app is compass-centric, so no kind:7 like signal is exposed. Instead the per-post read (feed/get) carries the compass aggregates derived from `rating.rate` ratings — `numRaters`, `avgQuality`, `avgAgreement` — visible everywhere a post is read. See "Scope renegotiation" below.
- [x] A post can be reposted (NIP-18 kind:6 "X reposted this" wrapper, not a full duplicate note — the reposted event's signed Raw bytes are embedded in the wrapper's content); the repost count is visible on every read (`feed`/`get`).
- [x] Reposting is idempotent per (post, actor) pair — reposting twice returns the previously-persisted repost and does not double-count. (Unlike/by-undo is _not_ implemented: dropping the like signal also dropped its undo mechanism; if unrepost is ever needed the repo already has `DeleteRepost` as the seam.)
- [x] A post can carry one or more media attachments (NIP-92 imeta tags carrying `url`, `m`, `x` (sha256), `dim`, `blurhash`, plus Hyfae P2P extensions `cid` and `fallback`) set at creation time, round-tripped through `feed`/`get` — the storage layer re-derives `Media` from the persisted signed Raw on every read, so a media-carrying post never loses its attachments across a repository round-trip.
- [x] `pkg/v3/API.md` documents every new operation via the existing `apidoc` generator — no hand-maintained doc drift; `TestAPIDoc_IsUpToDate` is the enforcement mechanism.

## Scope renegotiation (recorded 2026-09-19)

Ticket's original first criterion ("like count visible") was removed after the user's call: the app is compass-centric, the `rating` module's quality/agreement signal is what the frontend already renders, and exposing a third parallel "this post is good" axis (kind:7 like) on top of rating.quality and repost-count would have been indistinguishable to users. The compass aggregates (`numRaters`, `avgQuality`, `avgAgreement`) are derived from the existing `ratings` table via a new `RatingRepository.SummaryForPosts` — no new kind, no new subscription, no new trust logic. `AverageQualityForAuthorTag`'s semantic (trust-relevant, per-tag, per-author) is deliberately preserved; the new per-post summary is read-side only, never feeding back into trust.

## What was actually built

**Wire forms (NIP-first, ADR 0011).** Media: NIP-92 `imeta` tags on kind:1 (URL, MIME, sha256, dim, blurhash) plus Hyfae P2P extensions (`cid` for Bitswap, `fallback` for Yggdrasil-served mirrors — the user explicitly asked both be carried). Repost: NIP-18 kind:6, restricted to kind:1 targets per the NIP.

> ⚠️ The `cid`/`fallback` extensions this ticket ships are **metadata only** — nothing in v3 can resolve a `cid` to bytes yet. The transfer plane was cut from this ticket's original scope during renegotiation and is now ticket 21 (`issues/21-media-plane.md`), queued after ticket 10 per the tracker-reconciliation review.

**New repository surface.**
- `repository.Repost` + `RepostRepository{Save, Get, CountForPosts, RepostedBy}` (`repository/repost.go`). SQL implementation in `repository/sql/reposts.go` with a new `post_reposts` table — deliberately **without** `REFERENCES notes(id)` so a kind:6 arriving before its target can still be stored (orphan rows are harmless; only posts that surface in a feed ever get their count queried).
- `RatingRepository.SummaryForPosts(ctx, ids) map[postID]RatingSummary{NumRaters, AvgQuality, AvgAgreement}` — one-shot batch for feed.
- `RatingSummary` struct documented to be a raw-table aggregate, never trust-derived.

**`network.Note.Media []MediaAttachment`.** The wire form lives only in the note's signed `Raw` — the storage layer re-derives it on every read via `network.MediaFromNoteRaw` (`pkg/v3/network/media.go`, shared by the post module's own `noteFromEvent` and by `repository.sql.noteFromRow`). No new DB column, no schema migration, and tickets 13's RawEvents-everywhere invariant is what makes it sound.

**Post module surface.**
- `post.create` accepts `media []MediaAttachment` → stamps imeta tags.
- `post.repost {postId}` → NIP-18 kind:6, embeds target's Raw, idempotent per (post, self): a repeated repost returns the existing row without republishing. Refuses a kind:≠1 target and a target with no persisted Raw (an unsigned shell could never be served verifiably). The `Repository.Repost` row is stored before publish; `Published=false` on network failure mirrors `post.create`'s shape.
- `post.get {postId}` → single-post engagement summary (refresh-after-action entry point).
- `post.feed` response becomes `posts: []PostWithEngagement` carrying `{note, repostCount, repostedBySelf, numRaters, avgQuality, avgAgreement}` — the frontend renders a card from one call.
- New subscription `KindRepost`: ingests other parties' kind:6 into the local repost table (skipped silently when the target isn't a known post yet — counter-row is bookkeeping, not a repost index).

**Tests.** 12 new tests across media round-trip (network), repost idempotence, distinct-reposters counting, unknown-target dropped, compass aggregates visible on feed, zero-raters vs zero-average distinguished, get-with-engagement, kind-≠1-repost refused, unsigned-target repost refused. Total 23/23 in `pkg/v3/modules/post`, plus matching storage-layer tests for `RepostRepository` and `RatingRepository.SummaryForPosts`. `pkg/v3/modules/standard`'s round-trip test updated to the new `{"posts":[]}` wire shape.

**Validation tightening.** `Post.Validate` now rejects missing repost/rating repos (previously only Notes + Identity + Publisher) — the new operations can't be silently half-provisioned.

**Deliberately not built.** kind:7 like; kind:5 unrepost (the `DeleteRepost` SQL seam exists and is implemented, but no module operation exposes it); `post.get` for an engagement-only diff (re-fetching the whole note is cheap and simpler than a separate shape); batch reposting; any change to how `rating.rate` itself works.

## Notes for whoever picks this up

Discovered while scoping ticket 17 Phase B (the Flutter cutover): the old, pre-v3 engine's `twitter` module supported `post.like`, `post.repost`, and media on `post.create`, all backed by the old (deleted-in-v3) engine's own storage. None of that was ported when `pkg/v3/modules/post` was built (ticket 07), because ticket 07's scope was flat tags/feed only. The Flutter app's `twitter_post_card.dart`/`twitter_compose_screen.dart` still assume these exist and can't be pointed at the new engine until they do.

Consider whether "like" should route through the existing `rating` module (ticket 08) instead of a new counter — a like is arguably just `rating.rate` with quality=1 and no agreement axis — before building a second, parallel engagement-counting mechanism.
