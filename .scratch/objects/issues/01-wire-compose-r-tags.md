# 01 — Wire + compose: r tags on the note

`Type: task` `Status: resolved`

- `network/note.go`: note tag vocabulary gains `r` (URL references), parsed
  on ingest and stamped on publish like `t`.
- Post module publish: extract absolute http(s) URLs from body, light-normalize
  (lowercase scheme+host, drop default port, drop trailing empty slash), stamp
  as `r` tags.
- Go tests for normalization + round-trip.

## Comments

## Answer

## Answer

Done. `network/urls.go` (`ExtractURLs`, `NormalizeURL`, `URLsFromEvent`,
`URLsFromNoteRaw`), `Note.URLs` on both conversion paths, `r` stamping in
`handleCreate`, the `note_urls` junction written at both save sites,
repository re-derivation from `raw_event`. Tests:
`network/urls_test.go`, `modules/post/objects_test.go`
(TestObjects_CreateStampsRTags).
