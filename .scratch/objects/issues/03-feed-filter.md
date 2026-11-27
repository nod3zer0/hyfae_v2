# 03 — Feed slice by object

`Type: task` `Status: resolved`

Feed request gains an object filter dimension (kind + value set, union
semantics matching the tag set filter): posts carrying the `r` tag value or
the imeta sha256. Query + request/response wire + tests.

## Answer

Done. `FeedRequest.Objects` (repository.ObjectRef, union semantics,
refuses composition with authors/tags), `notesByObjectSet` +
`moderateObjectSlice` in the post module, `ListByObjectObserved` with
the mute-filter evidence. Tests: sql + post module objects tests.
