# Trust-weighted fact checks and per-viewer wiki resolution

Date: 2026-10-21
Status: accepted

## Context

The owner's requirements, verbatim in substance: fact checks should be
voted the same way flags are, because fact-checking is a transferable
skill; when you open a post you should see the attached articles;
anyone can start an article or suggest a new version of an existing
one; the system should automatically honor the newest version of an
article from people you trust, while visually notifying you that there
were changes since you last checked, showing who added what and when;
which version your client honors should be public, so others can see
the graph of what you trust; and articles need a mute.

What exists today, verified in the code:

1. The attach-context surface is complete. A post card offers
   "Improve"/"Add Context": a quick note (`community`, kind 30005,
   free text, no votes, no status), an existing article, or a new
   article. `post.attachContext` pins the exact revision; the read
   side (`post.getContext`) rescales the node's overall trust in the
   attacher into stars.
2. The wiki has immutable revisions (ADR 0016), a fork → proposeMerge
   → respondMerge collaboration flow, and per-revision
   endorse/debunk verdicts (kind 8820, latest verdict per labeler
   wins). But endorsements are raw counts, presented to the reader —
   nobody weights a labeler by the reader's trust of them anywhere.
3. ADR 0016 made "the current revision" the caller's job; v3 serves
   raw lists and every caller (frontend and harness alike) defaults
   to newest. Legacy v2 had exactly the missing piece — `Synthesize`,
   ranking each author's head revision by reader trust plus clamped
   net endorsements — and v3 dropped it.
4. Nothing tracks whether a wiki article changed since a viewer last
   read it (`post_reads` exists for posts; articles have no read
   state), and the wiki emits only two notification types
   (merge request/response received).
5. The moderation machinery this should reuse is general and
   battle-tested: a carrier-weighted tally with per-viewer tiers,
   votes that accrue skill on `flag`-family axes and move the
   flagger's trust, agree-votes that make the voter a carrier
   (ADR 0030). The wot engine already has the functional-expertise
   axis pattern (`fn:contribution`, rendezvous) — `ExpertiseTags` +
   `Blend` at 0.7 — a drop-in shape for `fn:fact-checking`.

## Decision

**The wiki module ships a default resolver.** A new `wiki.resolveCurrent`
op answers "which revision of this article should *I* see": the newest
revision of the article that at least one currently-trusted endorser
has endorsed, falling back to the globally most-endorsed revision (raw
net endorse counts, newest as tie-break) when no endorsement reaches
the viewer's trust floor. Trusted means the viewer's overall wot score
for the endorser is at or above a named dial (`trustEndorseFloor`,
0.5), computed from a freshly rehydrated engine per call — the DAG
op's own per-read rule, so a trust change takes effect on the next
resolve without invalidation plumbing. ADR 0016's caller-choice stands
unchanged: the module offers a good default instead of every caller
inventing "newest" again. Resolution stays within one article
(author pubkey + dTag); choosing between forks of the multiverse
remains `byDTag` + the DAG.

**The honored version is public.** When a viewer's resolved revision
for an article changes (a resolve that lands on a different revision
than the last one published), the module publishes a lightweight
kind 8822 resolution event — e-tag to the revision, p-tag the
article's author, d-tag the article — and stores the latest row per
(viewer, article). The graph of what everyone trusts is then exact
public data, not a reconstruction: the DAG gains each participant's
resolutions, and any future consumer can replay what any viewer saw.
No per-render chatter: only changes publish.

**Revision notifications go to stakeholders, not readers.** Ingesting
a revision notifies the local user when they have a stake in the
article: they saved it to their library, authored a revision or merge
request on it, commented on it, or attached it to a post.
Endorsement deliberately does not subscribe — it is an upvote, not a
relationship. One notification row per revision, content-derived
idempotent id, mute-suppressible.

**Wiki read state mirrors post_reads.** A `wiki_reads` row per
(viewer, article) records the last-read revision; the article read
paths surface "changed since you last read" by comparing it to the
resolved revision, and the existing diff screen answers who changed
what, when.

**Article mute is two independent switches.** Mute-revisions
(suppress `wiki.revised` notifications) and hide-attachments (stop
rendering this article's teaser on post cards you see) are separate
per-article, node-local options in the wiki's own idiom — personal
surface hygiene, never a social signal, never federated.

**Fact checks are voteable context, never post moderation.** Both
kinds of check — quick notes and attached articles — become voteable,
and the vote answers exactly one question: should this check be
connected to this post? A new community-module vote event (kind 8823,
e-tag the post, p-tag the check's author, plus the attachment
coordinates when the check is an article) runs the ADR 0030 tally
shape with its own carrier weight: the viewer's
`fn:fact-checking` expertise score (`fn:fact-checking` blended with
`fn:fact-checking:<tag>` at 0.7, the rendezvous precedent), never a
new formula. Visibility is per-viewer — a low-tally check is below
threshold *for you*, not deleted for everyone — with the same
hidden / plain / prominent tier ladder flags use. Agreeing voters
become carriers, votes accrue the voter's `fn:fact-checking` axes and
move the check author's, all through the rating module's
`ApplyTaggedTrust` seam. Two signals stay separate by design: a wiki
endorsement judges the article's content; a connection vote judges
the fit between article and post. A great article badly matched to a
post ranks low as context without harming the article.

**No post-level effect.** Fact-check votes never hide, blur, detach,
or badge the post itself. Flags (ADR 0022/0030) remain the one
post-visibility concept; fact-checking changes what *context* you
see, never whether you see the claim.

**Feed cards carry an attachment marker.** The post card's wire shape
gains a compact attached-check summary (attachment, verdict, revised
recency) so the composition engine can later rank on it — the
verdict's whole point is reaching people who never open the post.

## Consequences

- Kinds 8822 (resolution) and 8823 (check vote) are added to ADR
  0023's registry table; both are public, non-replaceable, in the
  `88xx` block.
- New tables: `wiki_resolutions`, `wiki_reads`, `wiki_mutes`, and the
  check-vote store; one new repository read (endorsements per article
  with labelers, not just counts). All additive — no migration of
  existing rows.
- The community module grows the tally and becomes the second
  consumer of the ADR 0030 tier machinery's *shape* (not its code:
  the tally is reimplemented against its own vote store, the same
  way moderation owns its own). The post module's `getContext`
  filters and orders attachments through a local interface resolved
  at Provision — the relayhost pattern, never a package import.
- The frontend's article screen switches its hardcoded newest default
  to `resolveCurrent`; the changed-since badge, the two mute toggles,
  the vote affordances, and the card marker are frontend follow-ups
  on wire fields that are all optional.
- hyfsim's debunker personas gain real machinery to drive (write
  notes, attach articles, vote on checks), and the report measures
  check reach and per-viewer verdict divergence alongside
  honoredFlags — the same fame-run invariants.
- Fact-checking stays non-censorial end to end: no label value, no
  namespace, no `effectFor` case is added anywhere. The thesis can
  state the separation plainly — flags moderate posts, fact checks
  curate context.
