# 02: kind 8822 resolution events make the honored version public

Type: task
Status: todo
Blocked by: 01

When `resolveCurrent` lands on a different revision than the viewer's
last published resolution for that article, the module publishes a
kind 8822 event (e-tag the revision, p-tag the article author, d-tag
the article) and upserts the local row. Re-resolving to the same
revision publishes nothing — only changes publish (ADR 0034).

Storage: new `wiki_resolutions` table — latest row per
(viewer, author, dTag) with revision id and resolved-at; a
subscription ingests foreign kind 8822 events into the same table so
the store holds everyone's honored versions.

Read side: `dag` gains a resolutions field listing each resolver's
current revision for the article — the "graph of what others trust",
renderable as an overlay on the existing DAG screen later (frontend
ticket 09).

Tests: first resolve publishes one event; second resolve to the same
revision publishes none; resolving to a new revision publishes again;
ingest stores a foreign resolution; dag exposes ingested resolutions.
