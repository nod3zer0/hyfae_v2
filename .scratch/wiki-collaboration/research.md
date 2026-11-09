# Wiki collaboration research (2026-11-09)

## Purpose
Ground the requested changes—debate, line authorship, meaningful endorsements, and removal of irrelevant compass/context actions—in observable wiki and distributed-wiki behavior. Facts below come from the linked primary sources; recommendations are a Hyfae adaptation, not claims that another system implements the same WoT semantics.

## Source findings

| System | Verified primary-source behavior | Useful lesson for Hyfae |
|---|---|---|
| Wikipedia / MediaWiki | Talk pages are distinct from the article namespace. Discussion Tools supports starting a topic and replying to comments in visual and wikitext modes. Wikipedia explicitly frames discussion as support for improving the article, not a court deciding truth by popularity. ([Help:Talk pages](https://www.mediawiki.org/wiki/Help:Talk_pages)) | Give debate a distinct destination and real reply threading. Do not force every debate comment to become an edit or a rating. |
| MediaWiki history | Revision history and diffs are first-class ways to inspect changes rather than an opaque latest-state replacement. ([Help:History](https://www.mediawiki.org/wiki/Revision_history), [Help:Diff](https://www.mediawiki.org/wiki/Help:Diff)) | Version identity and comparison belong beside article reading. Line attribution is an additional inspection view, not a replacement for diff/history. |
| GitHub blame | Blame presents the file line-by-line grouped by commit, with author, commit description, and date. It supports navigating to the prior revision and inspecting the relevant commit. ([Viewing and understanding files](https://docs.github.com/en/repositories/working-with-files/using-files/viewing-and-understanding-files)) | Show contributor + originating revision alongside each line, grouped by provenance. A line-level view needs an escape to the revision/diff view. |
| Federated Wiki | The project explicitly separates a server managing page storage/peer collaboration from a client presenting and modifying that state. The founding source frames federation as a reason to support a diverse creative community rather than a single centralized winner. ([Smallest Federated Wiki goals](https://raw.githubusercontent.com/WardCunningham/Smallest-Federated-Wiki/master/ReadMe.md), [current node package](https://github.com/fedwiki/wiki)) | Preserve author/revision identity and viewpoint instead of collapsing the network into one canonical author or invisible overwrite. This source review did not verify a particular current FedWiki UI layout; do not invent one. |
| Ibis | Its official README documents edit history, conflict handling for concurrent edits, and article discussion pages with nested comments over ActivityPub. ([Ibis project README](https://github.com/Nutomic/ibis)) | Nested article discussion, history, and competing edits are compatible with a federated wiki; these features do not require a global score. |
| LessWrong source code | The agreement-vote tooltip explicitly asks how much the reader disagrees with a claim separately from whether it is a good comment. ([AgreementVoteAxis.tsx change](https://github.com/ForumMagnum/ForumMagnum/commit/eafabb0f9743b27d60016767395487294eb499a4)) | Agreement, confidence, qualitative judgment, and contributor credit are different axes. Do not overload one verdict to mean all of them. This is not a claim that LessWrong implements Hyfae's uncertainty model or a particular inline-comment layout. |

An Ibis diff page was also attempted but returned HTTP 502; no UI claim above depends on that unavailable page.

## Proposed Hyfae mapping

### Separate primary workspaces
- **Read**: the selected immutable revision, including which version the reader is actually viewing.
- **Debate**: ordinary comments and threaded replies rooted at the displayed revision's existing public event ID. A comment is not implicitly an endorsement.
- **Line authors / history**: line provenance plus the existing revision graph and diff controls.

This mirrors the useful separation in MediaWiki/Ibis while retaining Hyfae's signed immutable revisions. Discussion attached to a frozen revision remains understandable even when the current article view later changes; anchored text may still be marked stale rather than silently moved.

### Attribution
- Derive line attribution from `ForkOf` plus the already-defined same-author revision chain.
- Unchanged lines retain the earlier contributor's identity. Insertions and replacements belong to the editor who made them; removed lines disappear.
- Return the actual originating revision ID for every line. Expose local history incompleteness explicitly; do not invent author names for unavailable ancestry.
- Treat attribution as evidence for contribution inspection and scoped trust, not as a popularity ranking or proof that a statement is true. It is a git-blame-like derivation, not byte-for-byte Git move/rename detection.

### Endorse and improve, without detached debunk buttons
- A whole-version endorsement applies to the displayed immutable revision and may influence revision selection using the existing trusted mechanism.
- A passage endorsement names a real selected line range within that same revision. It must not masquerade as whole-version approval or elect another version.
- Contributor trust goes to people who contributed the selected lines, bounded per judgment; do not grant the full unit to every participant or assign all prior work to the latest editor.
- "Improve" opens the existing fork/edit/proposal path. Silence is simply no action: it need not manufacture negative trust, a downvote, a dismissal event, or a hidden local verdict.

### Small-screen interaction
Use existing Material selection and editing controls rather than broad tap/long-press gestures with invisible state mutations. Preserve explicit selected passage and version caption, inline errors that are selectable/copyable, and full revision IDs when users inspect provenance. Existing theme tokens govern color, type, and spacing in both locales; there is no new palette or separate visual branch based on perceived truth.

## Deliberately not copied
- Unweighted raw vote totals as a proxy for truth or accepted consensus.
- A single positive/negative reaction that simultaneously means agreement, quality, certainty, and author reputation.
- A wiki-reader attach-context dialog: attaching wiki explanations belongs to a post, not to reading a wiki article.
- A rating compass or hidden long-press slider for attached-context validation. That interaction uses the existing binary `community.vote` Valid/Invalid path.
- Replacing signed debate with local-only fake thread state, discarding partial ancestry silently, or generating seeded posts that all read as fact-check disputes instead of an ordinary social feed.

## Current implementation constraint
These are recommendations only. They require public-engine/provider tests and real widget-navigation verification before being described as delivered, especially shared trust math after the user-requested neutral-rating correction.
