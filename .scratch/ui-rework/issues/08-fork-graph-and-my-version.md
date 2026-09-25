# 08: Fork graph, revisions, and choose-my-version

Type: task
Status: resolved
Blocked by: 01, 02, 04

The fork/revision board from the sketch (Penpot comment 4): the article's
fork history, normally auto-merged; revisions color-coded for big
disagreement or removal; per-revision actions — diff view, fork from
there, and select-which-is-my-version; articles public by default with a
private switch. ADR 0026 is the policy substrate (optimistic WoT
automerge, per-reader current version); the wiki module already exposes
fork/listRevisions/acceptVersion/dag/mergeInbox/respondMerge wired in the
frontend — much of the data plumbing exists.

## Scope

- Fork/revision graph rendered with `graphview` (already a dependency):
  nodes = revisions, edges = fork/merge lineage, color-coding for
  high-disagreement and removed revisions. `agreedment 70%`-style branch
  comparison (mean stated Agreement over viewer's WoT raters, n shown)
  lives here — it's a wiki branch-comparison quantity (map decision Q5).
- Per-revision sheet: diff view against any prior revision, fork from
  this revision, set as my version.
- My-version pinning: per-reader canonical revision state (ADR 0026's
  "never a claim about what the network believes"), persisted locally.
- Public/private switch on articles: default public, private toggle —
  backend support needs checking (does the wiki module have visibility?
  If not, record in map Fog as backend work).
- Automerge policy applied per ADR 0026: WoT-sourced edits merge into the
  reader's view without merge requests, outside-WoT edits keep the merge
  request flow.

## Done when

The fork graph renders with color-coding, diff/fork/set-my-version work
per revision, branch comparison shows agreement stats, public/private
switch works (or is parked with backend gap recorded), automerge policy
from ADR 0026 is the displayed default behavior.

## Answer

**Much of the ticket was already built** — the DAG screen (graphview,
trust-color, endorsement-size, ghost fetch nodes), the diff screen with
cherry-pick, per-node compare/use/fork actions, and the merge-request
flow all predate this ticket. What was genuinely missing and what landed:

**Landed (frontend only, all 110 tests pass, APK builds):**

- **High-disagreement color-coding** (`wiki_dag_style.dart`
  `isHighDisagreement`): debunks currently outweighing endorsements ring
  the node red and thick, regardless of author trust — a trusted author's
  debunked revision is exactly what the reader most needs flagged. The
  "removed revisions" half of the sketch comment has **no analog and never
  will**: revisions are immutable and nothing is ever deleted (ADR
  0016/0022's permanent architecture), so there is no removed state to
  color-code. Legend row added to the DAG screen.
- **`agreedment` branch comparison** (`agreementShare`): the share of
  current endorse/debunk verdicts that are endorsements, with n, shown in
  the node action sheet header and the revision picker ("agreement 70%
  (n 10)"); "unrated" when nobody verdicted, never a fabricated 0%.
  **Honest deviation from Q5's wording** ("mean stated Agreement over the
  viewer's WoT raters"): agreement ratings root at posts only
  (`rating.rate`), and the wiki repository exposes endorsement *counts*
  only — no per-labeler rows to WoT-weight — so the unweighted verdict
  share is the real stated-aggregate quantity the wiki domain has. The
  WoT-weighted form is a backend gap (per-labeler endorsement listing),
  recorded in map Fog.
- **Diff against any prior revision**: "Compare with any revision" opens
  a revision picker (current selection leading) before the diff screen —
  previously only vs-current was possible.
- **My-version pinning** (`wiki_my_version_provider.dart`): per-article
  pinned revision id in SharedPreferences — device-local personal state
  (ADR 0026: "never a claim about what the network believes"), consulted
  by the article provider on refresh so a pin survives autoDispose and
  restarts, beating latest-by-default; "use this version" now pins (both
  in the DAG sheet and the alternate-versions sheet); a stale pin for a
  missing revision degrades to latest, tested. `unpin` exists for API
  completeness (no surface calls it yet — the version sheets always
  pin-on-use; a "reset to latest" affordance is trivially added when a
  surface wants it).
- **Ticket 04's stats-row gap closed**: the article screen's
  endorse/debunk counts now read live from `wiki.dag` via the DAG
  provider instead of the hardcoded 0.

**Automerge policy — nothing to build, and that's the finding.** ADR
0026's own text settles it: "the safety valve for what an automerge lets
through is visibility, not gating". Latest-by-default (already the
article provider's behavior) IS the optimistic automerge; outside-WoT
edits keep the merge-request flow (also already wired). What the ticket
adds is the visibility half — the color-coding, diff-any, and pinning
above.

**Public/private switch — parked with backend gap recorded** (the
ticket's own fallback): the wiki module has no visibility concept
anywhere (no op, no repository field, no wire field), and in a
kind:8818-relay world "private" has no obvious mechanism — a
non-published revision is local-only but nothing fetches it on another
node either. Recorded in map Fog as backend work if the user wants it.
