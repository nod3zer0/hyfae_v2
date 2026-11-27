# 06 — Label reference kind for URLs

`Type: task` `Status: resolved`

Label machinery: allow a URL reference beside sha256 (labels already key
media hashes). Validation + tests.

## Answer

Done. `labels.TargetURL` + `BuildForURL` (r tag target, Parse's
last-target-wins rule extended), `url_labels` table + repo methods,
`moderation.flagObject`/`objectFlags` ops, subscription route with the
same resurrect guard. Tests: labels round-trip.
