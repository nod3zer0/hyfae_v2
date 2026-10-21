# 03: wiki read state and the changed-since-last-read signal

Type: task
Status: done
Blocked by: 01

A `wiki_reads` row per (viewer, article) records the last-read
revision and read-at — the `post_reads` precedent applied to articles
(ADR 0031's shape: viewer-local attention, never federated).

Marking: `wiki.get` on a revision marks that revision read (a resolve
alone must NOT mark — the badge would erase itself before anyone sees
it). `resolveCurrent` reports `changedSinceRead` and
`lastReadRevisionID` by comparing the resolved revision against the
read row; the existing diff screen (`wiki_diff_screen`) already
answers who changed what, when.

Tests: get marks read; resolve on an unchanged article reports
changed=false; a new revision landing then resolving reports
changed=true with the last-read id; the reader's own re-read of the
new revision clears the flag.
