# 06 — rating dispute path: clock seam + tag normalization

Type: task
Status: resolved
Priority: P0
Source: review P0 #23

`rating.go:1595,1584` stamp wall-clock `time.Now()`/`nostr.Now()` instead of the rebindable `Now()` seam; `rating.go:1577` compares `req.Tag` against stored lowercase tags exactly and stores the raw t-tag (`:2195`), splitting one logical tag into multiple dispute keys. Fix: `Now().Unix()` + `normalizeTag` on both paths.

Acceptance: fake-clock test for dispute ordering; case-insensitive dispute test.

## Comments

## Answer (2026-12-01)
Dispute path now routes through the rebindable Now() seam (event CreatedAt = nostr.Timestamp(Now().Unix()), row CreatedAt = Now().Unix()) and normalizes tags per ADR 0010 at three boundaries: handleDispute entry, handleResolveDispute entry, and remote-dispute ingestion. Added the rating-local normalizeTag (same trim+lowercase rule as post/topic). One logical tag = one dispute key; a "Golang" dispute finds a "golang" post tag.
Tests: TestRating_DisputeTimestampsFollowTheClockSeam (10 fake-seconds apart, newest first), TestRating_DisputeTagIsNormalizedCaseInsensitively (dispute + resolve across casings, penalty arithmetic pinned).
