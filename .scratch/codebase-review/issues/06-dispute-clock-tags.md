# 06 — rating dispute path: clock seam + tag normalization

Type: task
Status: open
Priority: P0
Source: review P0 #23

`rating.go:1595,1584` stamp wall-clock `time.Now()`/`nostr.Now()` instead of the rebindable `Now()` seam; `rating.go:1577` compares `req.Tag` against stored lowercase tags exactly and stores the raw t-tag (`:2195`), splitting one logical tag into multiple dispute keys. Fix: `Now().Unix()` + `normalizeTag` on both paths.

Acceptance: fake-clock test for dispute ordering; case-insensitive dispute test.

## Comments
