# Comments as the refinement mechanism

Type: grilling
Status: resolved

## Question

Refinement has been described as "comment sections that can be started on any object" — which `pkg/comment` (NIP-22 annotate-any-event, live, 410 LOC) already implements. That collapses the three-tier product model into two surfaces plus a relation.

Confirm and pin: is NIP-22 commenting the *whole* refinement mechanism, or does refinement need structure an ordinary comment lacks — a stance tag, a required source, a for/against split?

Note the tension: `docs/ui-ux-principles.md` §5 argues that without a visible structural difference, users cannot tell which tier they are in, and `docs/swot-analysis.md` risk #2 says the same — that flat comments rarely produce durable synthesis. Decide whether that concern survives the collapse, or whether it was an artifact of the three-tier framing.

Outcome rewrites ADR 0015 and the tier sections of `docs/product-vision.md`.

## Answer

**Refinement is commenting, with no extra structure required at write time.** Confirmed: nothing about a comment needs a stance tag, a required source, or a for/against split. The `docs/ui-ux-principles.md` §5 / `docs/swot-analysis.md` risk #2 concern — that flat comments never produce durable synthesis — is answered by the *escalation* step, not the comment schema: a debate thread can be turned into a wiki article, and that downstream exit is what Reddit/CMV never had. Forcing structure into every reply would reintroduce the "courtroom" friction `docs/ui-ux-principles.md` §1 warns against, for the common case where a reply is a quick reaction, not an argument.

**Escalation is free synthesis with no structural carry-over.** When a thread is turned into a wiki article, the human author gets the raw thread as a pre-filled draft (already identified in `docs/ui-ux-principles.md` §4 as the single highest-leverage UI change) and freely writes the synthesis. The system does not attempt to retroactively classify which comments were "for" and which were "against" — that would require solving sentiment classification to recover structure deliberately not captured at write time.

### Correction that reframed the ticket mid-session

The audit found **three parallel, non-interoperating reply mechanisms**, not the two the map assumed:

- `pkg/comment` (NIP-22, kind 1111) — freeform text + root/parent pointers, attaches to any event kind, but lives in its own `comment` table entirely outside `post`/`post_tag`. `RecordPostRating` calls `GetPostById` first, so **rating a comment fails outright today** — it is structurally invisible to the WoT/tag pipeline just designed in [The WoT model](02-wot-model.md) and [What a tag is, globally](03-what-is-a-tag.md).
- `pkg/twitter`'s own reply system — a second, independent implementation: plain kind-1 NIP-10 events stored as ordinary `post` rows with a separate `post_reply` lineage table. Because it's an ordinary post, it already flows through tagging and WoT.
- `pkg/v3/network.Note.ReplyTo` — backfill/relay-hint bookkeeping only, not user-facing, irrelevant to this decision.

**Resolved: unify on `pkg/comment` as the one reply primitive everywhere, including today's twitter replies, and extend `post_tag`/`RecordPostRating` to address comments as well as posts.** The alternative (build refinement on the twitter-style path instead) gets tagging for free but loses "any object" — today it only replies to posts, not wiki articles — and keeping two reply implementations is exactly the kind of duplication [What a module author needs](11-module-author-research.md) already priced at real cost. Extending `post_tag` to stop assuming its target is a `post` is a schema change, not a design problem.

### Consequences

- `pkg/twitter`'s bespoke NIP-10 reply path (`postReply`, `post_reply` table) is superseded by `pkg/comment` and is not ported in the migration.
- A comment now needs to be a first-class tag-credit target: it can be tagged, rated, and can carry trust the same way a post can.
- ADR 0015 is superseded: there is no third surface. The product is two surfaces (posts, wiki) plus one relation (comments-on-anything), with tags cutting across both.
