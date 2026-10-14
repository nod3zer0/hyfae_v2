# Feature-gap analysis: wiki and twitter modules vs. mainstream platforms

Status: **discussion document — nothing here is implemented, nothing here is a
commitment.** Written as input for deciding what (if anything) to build next.
The left column is what the code does today (verified against the tree, not
taken on faith); the right column is what the mainstream counterpart offers.
Each gap is marked **[design]** (the "missing" feature conflicts with a
deliberate architectural decision — worth discussing whether the decision or
the gap should win), **[real]** (plainly missing, no decision blocks it), or
**[asked]** (you already asked for it).

---

## 1. Wiki module vs. MediaWiki/Wikipedia

The reference point is what a reader/author of Wikipedia experiences; where it
matters I also note Obsidian, because the article graph (wikilinks + forks +
per-author versions) is much closer to Obsidian's model than to Wikipedia's
single-consensus-page model.

### Reading experience

| Mainstream wikis have | hyfae today | Verdict |
|---|---|---|
| Table of contents (auto-generated from headings) | Not present. Long articles render as one scrolling `MarkdownBody`. | **[real]** — cheap to add: the markdown is already structured, the anchor/highlight machinery already walks the parsed AST. |
| Red/blue link distinction (uncreated pages look different) | Unresolvable wikilinks open the by-d-tag search screen's empty state; no distinct visual state on the link itself. | **[real]** — a `wiki.link.resolved` local check at render time. |
| External links open in a browser | External links render but are **not navigable at all** — `onTapLink` handles only `wiki://` hrefs; no `url_launcher` in the module. | **[real]** — this is arguably a bug, not a feature gap. |
| Images/video in articles | Nothing. No `imageBuilder` override anywhere in the repo; the media module exists (posts use it) but the wiki prose never resolves `![](cid)` to it. | **[real]** — the content-addressed media plane is already there for posts; wiring it into wiki prose is mostly plumbing. |
| Infoboxes, templates, citations/ref tags, footnotes, tables, redirects | Not present. | **[real]** but low priority — all of these presuppose an editorial monoculture; the fork model substitutes for some of it (a competing revision *is* the "disputed info" state). |
| Print/export (PDF, book creator) | Not present. | **[real]**, low priority. |

### Organization & navigation

| Mainstream wikis have | hyfae today | Verdict |
|---|---|---|
| Categories (every page filed into a taxonomy) | Only free-form `t` tags on revisions — which the editor **never lets you type** (`submitEdit` defaults `tags: const []`; tags arrive only by fork inheritance). No tag pages, no hierarchy. | **[asked]** — you asked for tags. The backend, wire, and model layers are complete; only the edit screen input and article-screen display are missing. The smallest complete version is: chips input in the editor + chip row on the article + tap-through to the existing `wiki.feed` tag list (the screen already exists for feed slices). |
| Namespaces (Talk:, File:, User:) | Not present; discussion lives in the comment module rooted at revision ids (kind 1111) with quote-anchored spans. | **[design]** — the anchored-notes model is arguably *better* than talk pages for this app (notes attach to exact passages and re-anchor across revisions; talk pages are per-article, not per-passage). Recommend keeping, not porting. |
| Author pages (User: pages listing their contributions) | Only the local user's library ("My articles" / "Saved"). Other authors are raw shortened pubkeys on the article screen; the profile module has no wiki surface. | **[real]** — a "view author's articles" is just `wiki.listRevisions` filtered by author + a `byDTag`-style list; the harder half is making the article screen resolve pubkeys to profile names. |
| Disambiguation pages | Not present, but the by-d-tag search screen (every locally-held article under a title, pick one) *is* the disambiguation flow — just one tap deeper than a dedicated page. | **[design]** — fine as-is; the multiverse model makes "which article did you mean" a first-class question by necessity. |

### Editing & collaboration

| Mainstream wikis have | hyfae today | Verdict |
|---|---|---|
| Edit any page directly | Anyone can *publish a revision of their own copy*; the original author's article stays theirs. Changes reach the original only via fork → evolve → proposeMerge → accept+adopt. | **[design]** — this is the core ADR 0016 thesis (the "multiverse"), not a gap. But see the selection item below for the UX gap *around* it. |
| Select a passage and edit/fix it | The selection context menu offers only "attach context" (anchored note). The fork pipeline exists and is wire-proven, but there is no "suggest a fix for this passage" entry point from a selection. | **[asked]** — you asked for exactly this. Feasible shape: selection menu gains "suggest a fix" → opens the editor as a fork of the current revision, selection pre-scrolled/highlighted; the existing "also propose to author" checkbox already chains the merge proposal. The note-anchor machinery (`wiki_anchors.dart`) can carry the selection into the draft for highlighting. |
| Visual editor (rich text, not markup) | Plain TextField + markdown toolbar (its own TODO admits first-pass). No table/footnote/image buttons, no templates, no cite dialog. | **[real]** — incremental toolbar work; a full visual editor is a project of its own. |
| Edit summary (the commit message of a revision) | Not present — revisions carry no "what changed and why" field beyond the diff itself. | **[real]** — cheap on the wire? (kind 8818 would need a new tag or the summary rides in content front-matter; needs a decision). Valuable for the merge-review screen, where the reviewer currently sees only the diff. |
| Watchlist (notify me when a page changes) | Nothing. Library save is local-only and silent; only the merge workflow emits notifications. No notification for new revisions, endorsements, or comments on a saved article. | **[real]** — the notification center + engine subscriptions exist; this is a new subscription surface, mostly backend wiring. |
| Page history with diff + blame | Revisions (immutable, listable, diffable via cherry-pick screen), alternate-versions sheet, and the trust-colored revision DAG. No per-line blame. | mostly **have** — history/diff is a strength; blame is **[real]** but hard (each revision is a full snapshot, so blame requires computing diffs across the chain). |
| Recent changes / new-pages patrol feed | `wiki.feed` exists on the wire (tag feed) but has **no UI call site**; `wiki.trending` surfaces hot articles. No chronological "everything new" surface. | **[real]** — one of the four orphaned ops (wikiGet, wikiFeed, wikiListMergeRequests, wikiSeedFromPost are all registered but never called from the UI — recorded in commit febf22c). Wiring wikiFeed to a screen is cheap. |
| Protection/admin structures | By design impossible — nobody can be prevented from publishing. The substitutes are endorse/debunk verdicts, trust-weighted labels, and the WoT-colored DAG. | **[design]** — core to the thesis; not a gap. |

### Search

| Mainstream wikis have | hyfae today | Verdict |
|---|---|---|
| Full-text ranked search | Substring LIKE over title+content, deduped per article, plus network widen on thin results (asks discovered relays, reports consulted relays). FTS5 was considered and rejected (reason recorded in `wiki.sql`). | **[design-ish]** — deliberate, with the rationale in the query file. The widen behavior is something mainstream wikis don't have at all. Ranking could be layered on later without changing the contract. |
| Search suggestions/autocomplete | Not present (must submit the query). | **[real]**, cosmetic. |

---

## 2. Twitter module vs. Twitter/X, Mastodon, Bluesky

### Posting

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Character limit (280 / 500) | None — posts clamp to 8 lines with "show more". | **[design]** — long posts are a feature here (they feed the wiki-escalation story). |
| Polls | Not present anywhere (grep-clean). | **[real]**. |
| Threads (author-chained posts) | Reply tree (kind 1111) and one-post id-mentions exist; no "continue thread" affordance in the composer. | **[real]** — partially substitutable: a thread is just self-replies; the composer could pre-fill the reply target. |
| Emoji picker | Not present; reactions are the compass instead. | **[design]** — the two-axis rating *replaces* like/react; adding emoji would undercut the thesis. |
| @-user mentions | Not present — mentions are post-id based (one per post), not handle-based. | **[real]** — needs NIP-08-style p-tags plus profile resolution; medium effort. |
| Edit post / delete post | Neither exists; posts are immutable. Language editions are the sanctioned versioning mechanism. | **[design]** — immutability is what makes the rating/compass data trustworthy (a rating always refers to the same bytes). Nostr itself has kind:5 deletions though — a delete-that-asks-relays could exist without breaking the model; worth discussing. |
| Content warnings | Present via self-labels (nsfw, cw-*, spoiler) with blur/hide and a kill-switch. | **have**. |

### Feed

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Algorithmic "For you" | The tag-feed rank builder: sliding window, quality rank, pools, quota interleave, author-spread. Dials exposed in the filter sheet. Friends/discovery deliberately unranked. | **have**, and more transparent than any of the reference platforms. |
| Chronological toggle | No explicit toggle; rank applies to tag feeds only. | **[real]**, trivial (the dials almost expose it already). |
| Lists (curated people-feeds) | Not present — the analogue is named multi-tag aggregates (any-of/all-of/exclude), which are tag-based, not people-based. | **[real]** — a people-list is a new backend concept (a stored set of pubkeys feeding the friends-feed shape). |
| Hashtag following | Tag subscriptions, pinned tags, aggregates — present and richer than Twitter's. | **have**. |
| Trending topics | Tag census rail only; no ranked trends. Wiki trending exists for articles. | **[real]** — the census data already exists (`post.tagCounts`); ranking it is the missing half. |

### Interactions

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Likes | Deliberately none — replaced by the compass (agreement + quality) and repost counts. | **[design]** — core differentiator. |
| Quote posts | Approximated: the "quote" dialog sends text as a kind 1111 comment, because reposts carry no commentary. | **[real]** — a true quote-with-commentary is a commentary post that embeds the original id; smallish. |
| DMs | 1:1 gift-wrapped, plain text only. No group DMs, no DM media. | **[real]** for both; group DMs especially are a large lift (NIP-29-ish or a new rumor kind). |
| Follow notifications | Not emitted (follows are silent; friendship requests/accepts do notify). | **[real]** — small: the follow ingest already exists, emitting an event into the existing notification center is wiring. |

### Profiles

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Bio, banner, location, website, pinned post, follower/following counts | Profile is NIP-01 name + avatar URL (typed as a URL — no upload). None of the rest. | **[real]** — bio is the notable one; it's one more field on kind:0 plus a text box. Follower counts are philosophically at odds with no-global-reputation (each node sees only its graph). |
| Author pages over their content | The profile's Posts/Corrections/Reputation tabs — but no wiki-articles tab (same gap as the wiki side). | **[real]** — one query + one tab, once the wiki module exposes a by-author listing op (it can be built on listRevisions, but a dedicated list-by-author query avoids pulling all revisions). |

### Search & discovery

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Full-text post search | **Not present.** Search has people/tags/articles scopes; posts-by-content was an explicit day-one decision (recorded in `search.go`: FTS-style content search rejected). | **[design]** — recorded decision; worth revisiting only if the backend FTS rationale changed. |
| Saved searches | Not present. | **[real]**, small (persist a query list). |

### Notifications & moderation

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Notification types for follow/repost/favorite | Only commented/rated/mentioned/DM/friendship/merge + action.failed. No follow, repost, or favorite notifications. | **[real]** — follow and repost notifications are wiring into the existing center; "favorite" doesn't exist by design. |
| Block user / mute user | Not present at all. The functional analogues: block tags, reduce personal trust, reject friendship. | **[real], and worth discussing** — in a WoT-mediated feed, "set trust to minimum" is nearly a mute, but there is no hard hide-this-person-everywhere switch, and no way to stop *them* from seeing *you* (a decentralized block can only be advisory anyway). |
| Community notes | Present, but per-person anchored annotations rather than X's bridged consensus algorithm — arguably the more honest mechanism, and the thesis's answer. | **have** (different shape). |
| Report flows / centralized moderation | Distributed labels with trust-weighted three-tier display, dispute/repair flows with penalties, alias declarations. | **have** (different shape). |

### Misc

| Mainstream has | hyfae today | Verdict |
|---|---|---|
| Bookmarks/saved posts | Not present (wiki has library save; posts don't). | **[real]** — node-local, no wire change, small. |
| Link previews (OpenGraph cards) | Not present. | **[real]** — needs a fetch+parse surface; on a P2P app there's a privacy question (fetching arbitrary URLs leaks reads) worth discussing first. |
| View counts / impressions | Not present. | **[design]** — impossible to do globally without a central counter; local-only counts would be misleading. Recommend not. |
| Audio attachments | Images + video only, no audio picker. | **[real]**, small. |

---

## 3. The four orphaned wiki ops (from commit febf22c, still true)

`wikiGet`, `wikiFeed`, `wikiListMergeRequests`, and `wikiSeedFromPost` are
registered in the backend and never called from the UI. Wiring any of them is
a cheap win: wikiFeed is a recent-changes/tag feed screen; wikiSeedFromPost
is the designed escalation prefill (the frontend re-implements it manually in
`submitFromPost`); wikiGet enables immutable-by-id reads.

## 4. Summary of the genuinely smallest high-value items (for discussion, not a plan)

1. **Wiki tags UI** — backend done, editor input + article display + tap-through missing. **[asked]**
2. **Select → suggest a fix** — fork pipeline done, selection-menu entry point missing. **[asked]**
3. **External links in wiki articles navigable** — currently dead on tap. Nearly a bug.
4. **Edit summary on revisions** — helps merge review most.
5. **Wiki article images via the existing media plane** — plumbing only.
6. **Author's-articles page / profile wiki tab.**
7. **Watchlist notifications for saved articles.**
8. **Quote-with-commentary as a real post shape.**
9. **Post bookmarks (node-local).**
10. **Follow/repost notifications.**
