# 08: hyfsim drives fact checks and measures them

Type: task
Status: todo
Blocked by: 01, 02, 04, 06

The sim's debunker personas (macink, hana, jana) gain real machinery:
prompt examples for `community.create` (quick note), `post.attachContext`
(article check), and `community.vote`; the observe path renders a
post's context list with per-check tier markers so the model can see
what its trust graph honors; `wiki.resolveCurrent` replaces the
hardcoded newest in any wiki-reading path.

Report metrics alongside honoredFlags: check reach (share of a
claim's feed appearances where a visible check was attached),
per-viewer verdict divergence (same checks, different tiers by trust
graph — the fame7 divergence test applied to fact checks), and
wiki.revised notification counts (the first real measurement of the
notification center after the storeNotifier fix).

Tests: a scripted persona's note + votes move a check's tier for one
viewer and not another (two trust graphs); the report renders the new
metrics from a scripted run's artifacts.
