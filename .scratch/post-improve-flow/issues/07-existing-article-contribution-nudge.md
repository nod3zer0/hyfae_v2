# 07: Recommend contributing to an existing article for the same post

Type: task
Status: open
Blocked by: (none)

## Prerequisite

The owner resolved main-functions-readiness ticket 07 on 2026-11-08. Preserve
post-improve-flow's settled parallel-article model, direct-fork-only merge
proposals, target-author merge acceptance, and reader-local resolution. This is
not a canonical-article or semantic-duplicate feature.

## Deliverable

- When a user selects Create from a post and the existing public
  `post.getContext` result already contains candidate articles, show a concise
  interstitial before opening a fresh editor: an article already exists for this
  post. Recommend contributing to an existing article, while always offering
  Create an independent article anyway.
- Let the user inspect/select an existing article through the current Improve,
  revision/fork, editor, and optional upstream-proposal flows. Do not invent a
  cross-article merge or an official/global winner.
- Preserve Create anyway: retain the established seed-from-post prefill and
  visible attach-back choices. An independent article remains a legitimate
  parallel context, not a second-class or hidden result.
- With no existing candidates, keep the current create path directly. Loading,
  empty, and failed candidate reads must not falsely claim that no article
  exists or trap the user behind the nudge; independent creation remains
  reachable.
- Use explicit shared-root attachments only. No semantic-overlap detection,
  forced merge, canonical flag, or independently rooted merge extension.
- Update `docs/ui-ux-principles.md` to supersede the old claim/moment-marker
  proposal: the owner rejected that taxonomy and heuristic filtering. Tags
  distinguish subjects, and quality can assess wording, images, enjoyment, or
  craft for experiential posts without creating a scrutiny class. Do not change
  the existing mentioned-post intent Compass.
- Localize English/Czech copy and preserve design tokens, accessible semantics,
  and stable viewing behavior.

## Verification

Through the public ImproveSheet/context/editor seams with a fake engine, cover
zero, one, and multiple candidate articles; inspect/contribute; Create anyway;
cancel; loading/failure; prefill/attach-back preservation; and the reader-local
parallel result. Verify no new merge/canonical operation or post-classification
field is introduced. Inspect rendered narrow layouts, then run focused analysis,
focused tests, and the full Flutter suite.

Existing Improve, merge-lineage, and wiki behavior need regression tests only
where this change reaches it. Do not claim backend or live-relay coverage from
fake-engine widgets alone.
