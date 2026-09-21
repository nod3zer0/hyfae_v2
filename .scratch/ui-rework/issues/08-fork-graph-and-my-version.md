# 08: Fork graph, revisions, and choose-my-version

Type: task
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
