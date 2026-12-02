# 05: Gather everything obtainable when a profile opens

Type: task
Status: open

## Change

Opening an author profile automatically starts an explicit archival gather. The first recent page remains responsive; direct relay pagination and an author-scoped content want then run in the background without waiting for another Ask Network tap.

Remove the 100-item/four-page/seven-day stopping rules from this explicit operation. Continue until every declared relay/peer source is exhausted or reports a named failure. Persist per-author pagination, want/delivery state, source errors, and progress so navigation and process restart resume rather than restart or duplicate work. Reopening an active profile joins the same gather.

Ordinary follow-pool maintenance stays bounded; this user action intentionally upgrades that author to an archive. Completion says which sources were covered—the protocol cannot prove content absent from every available source.

Progress visible after leaving the screen and completion notification follow the existing request-ready pattern, but do not confuse “some new posts arrived” with archival completion.

## Acceptance

- A profile with several pages/weeks of history obtains the exact union available from the declared serving sources, including peer-only holes.
- More than 100 items and a boundary crossing Monday/restart do not truncate the gather.
- Navigate away/return, reopen, and duplicate live/Have/replay arrivals are single-flight/idempotent.
- Eight days offline resumes rather than applying the ordinary pump catch-up cap.
- Unreachable and permanently failing sources are named; no success state claims an unknowable global archive.
