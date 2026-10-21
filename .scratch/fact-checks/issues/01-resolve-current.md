# 01: wiki.resolveCurrent — per-viewer revision selection

Type: task
Status: done

The wiki module gains a `resolveCurrent` op: given an article
(author pubkey + dTag), return the revision this viewer should see.

Rule (ADR 0034): the newest revision of the article endorsed by at
least one endorser whose overall trust (`wot.Rehydrate` per call, the
dag op's per-read rule) is at or above `trustEndorseFloor` (0.5);
fallback to the globally most-endorsed revision (raw net
endorse minus debunk across all labelers, newest tie-break); if no
endorsements exist at all, the newest revision — today's caller
default, now server-side.

Repository: `WikiRepository` gains a read that returns endorsements
*with labelers* for an article's revisions (today only
`EndorsementCounts(revisionID)` exists — counts without who). One
grouped query over `wiki_endorsements` joined to the article's
`wiki_revisions`, latest verdict per (revision, labeler).

Response carries: the resolved `WikiRevision`, the fallback level used
("trusted-endorsement" / "global-endorsement" / "newest"), and the
full revision list is already available via `listRevisions`.

Tests (wiki_test.go): trusted endorser's older revision wins over a
newer revision with no trusted endorsements; below-floor endorser
counts as no endorsement; fallback picks globally most-endorsed when
no endorser passes the viewer's floor; zero endorsements anywhere
resolves to newest; a debunk-only revision is never resolved.
