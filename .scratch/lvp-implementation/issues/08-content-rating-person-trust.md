# 08: Content rating and person-trust

**What to build:** Rating a post on two independent axes — agreement (do I agree with this) and quality (how well-made is this, independent of agreement) — and deriving a person's per-tag trust from the ratings their content receives. A person's trust in a tag is not set only by aggregation: a user can also directly override their trust in someone for a given tag (needed so a new, unrated person isn't invisible). Rating a post that carries multiple tags credits the author in every one of those tags — there's no mechanical splitting of credit across tags, and no relay-level enforcement against tag-spam; correction of a wrongly-applied tag happens socially (a trusted member of a tag can dispute the tag, and wrongly disputing one costs the disputer trust in that tag).

Trust is strictly per-tag. There is no single global reputation number for a person.

**Blocked by:** 07

**Status:** ready-for-agent

- [x] A post can be rated on agreement (signed: agree/disagree) and quality (unsigned: how well-made) independently.
- [x] Rating a post updates the author's derived per-tag trust for every tag the post carries.
- [x] A user can directly set their trust in another person for a specific tag, overriding whatever the derived aggregate would otherwise be.
- [x] A person's trust value differs by tag — there is no single number representing their trust "overall."
- [x] A trusted member of a tag can dispute an irrelevant tag on a post; if the dispute is later shown to be wrong, the disputer's own trust in that tag decreases.

## Done

Added `pkg/v3/modules/rating`: `rate` signs and publishes a plain kind:8801 event (agreement + quality) tagged with the rated post/author/post's own tags, then recomputes the author's trust under every one of those tags as the average of every quality rating this rater has given that author under it — per ADR 0009, **only quality feeds trust**; agreement is stored and shown but never aggregated, not even locally, not even one hop. `setTrust` is the direct override (cold-start escape hatch); `trust` reads the per-tag score; `dispute`/`resolveDispute` implement tag-repair, with a resolved-invalid verdict halving the disputer's trust in that tag. This ticket is deliberately local-only — trust lives in the existing `wot.WoTEngine`'s self vector only; gossiping it to peers (the engine's peerMatrix half) is ticket 09's job.

Storage: `ratings` (one row per rater+post) and `tag_disputes` (one row per post+tag+disputer) tables, plus a `ratings`/`note_tags` join query for the per-tag quality average.

Code review found 7 issues; resolved:

- **A real Restart-vs-concurrent-Handle data race**: `Engine.Restart` doesn't serialize against in-flight `Handle` calls, so `Provision` nilling-then-repopulating the module's fields directly could hand a concurrent `rate`/`trust` call a torn mix of old and new dependencies, or a nil field. Fixed by bundling all of Provision's output into one `state` struct, assembled fully before being swapped in atomically under a mutex; every handler reads one consistent snapshot via `r.snapshot()` instead of touching fields directly.
- **A resolved dispute could be resolved again**: nothing stopped calling `resolveDispute` twice, compounding the trust penalty, or flipping an already-applied verdict without reversing it. Fixed by making `Resolve` a single atomic `UPDATE ... WHERE status = 'pending'`, returning a new `repository.ErrAlreadyResolved` when no row matched — resolution is now a one-way, terminal transition enforced by the database, not by callers remembering to check first.
- **Disputing a tag never on the post**: `dispute` never verified `Tag` was actually one of the post's tags. Fixed by looking the post up and rejecting the request otherwise.
- **A check-then-act lost-update race in `rate`**: reading the current average and writing the new trust value were two unsynchronized steps, so concurrent ratings could clobber each other. Fixed with a mutex serializing every trust-mutating operation (rate's per-tag recompute, setTrust, the dispute penalty) — not a hot path, so coarse serialization costs nothing that matters.
- **A dead index and an unnecessary join**: `AverageQualityForAuthorTag` joined `notes` just to filter on author, when `ratings` already stores `author_pubkey` directly, and the index that existed didn't match the query's actual filter (`rater_pubkey`) at all. Fixed by filtering on `ratings`' own columns and replacing the index with one on `(rater_pubkey, author_pubkey)`.
- **One `RecalculateScores()` per tag instead of once per rating**: a multi-tag post's `rate` call paid the engine's full O(self-vector-size) recalculation once per tag for no benefit. Fixed by recalculating once, after every tag's value has been set.
- **No range validation**: `quality`/`agreement`/a manual trust `score` accepted any float64, silently corrupting the engine's `[0,1]` assumption or being pruned as "not found" with no signal to the caller. Fixed with explicit range checks returning a clear error.

Along the way, fixing the review's own suggested concurrency regression test surfaced two more real, previously-latent bugs, both fixed and covered:

- **A genuine sqlc code-generation bug**: a SQL comment containing an em-dash (multi-byte UTF-8) caused sqlc to miscompute the query string's byte length and silently truncate two generated queries mid-token (`'pendin` instead of `'pending'`, cutting the query off entirely) — caught immediately by the new repository tests failing with SQL parse errors, not silently. Fixed by using plain ASCII in SQL comments; confirmed no other query file has the same character.
- **`NewStore` was unsafe under real concurrent access**: a bare `:memory:` DSN creates a separate, empty database for every new pooled connection unless explicitly shared, so genuine concurrent load (exactly what the new concurrency regression test exercises) could silently hit a connection with no schema at all. Fixed with `pool.SetMaxOpenConns(1)`, matching the pre-v3 engine's own already-proven convention (SQLite allows only one writer at a time regardless) — confirmed no regression across the full repository suite.

Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), and `pkg/v3` is fully race-clean except the two tests already documented as tripping a pre-existing upstream go-nostr race (ticket 04, unrelated to this ticket).
