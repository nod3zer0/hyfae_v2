# 04 — Interest kinds url / media-hash

`Type: task` `Status: resolved`

Retention module: interest kinds `url` and `media-hash` beside
`exact-tag`; subscribe/unsubscribe/get round-trip; retention
prioritization counts them; Home union accepts them (frontend side).

## Answer

Done. `RetentionRepository.ReplaceObjectInterests` (url/sha256 kinds
each replaced wholesale), `interest.set` extended with `objects`
(presence-switched so the tag controller never clobbers), policy reads
`subscribedObjects` into `objectTier`/`scopesFor`, media policy
protects a subscribed hash's blob, `AdmitNote` passes object scopes,
SQL inventory attaches url/sha256 scopes. Tests:
`policy_objects_internal_test.go`.

## Home union (same session)

The frontend home provider gained the objects branch: subscribed
objects ride one union read (no widen, no relay query exists), merged
and deduplicated into Home beside the follows and tags branches. The
provider's family key became `HomeFeedKey` (tags + objects, structural
equality on both). Test: `twitter_home_feed_provider_test.dart`
("home unions subscribed objects as a third branch").
