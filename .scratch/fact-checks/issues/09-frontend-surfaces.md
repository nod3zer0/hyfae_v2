# 09: frontend surfaces

Type: task
Status: todo
Blocked by: 02, 03, 05, 06, 07

Flutter wiring on wire fields that all already exist by this point:

- Article screen: `wiki.resolveCurrent` replaces the hardcoded newest
  default; changed-since-last-read badge on the card (links to the
  existing diff screen).
- DAG screen: resolutions overlay — who honors which revision
  (kind 8822 data).
- Article detail: the two mute toggles (mute revisions, hide
  attachments).
- Post context list: check tier markers, vote affordances (agree /
  disagree on a note or attachment).
- Feed card: the attached-check marker (ticket 07's field).
- Notification center: render `wiki.revised` rows.

No new backend work in this ticket; anything the UI needs that is
missing on the wire is a bug in 01-07, not added here.
