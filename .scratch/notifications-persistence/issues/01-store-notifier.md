# 01: Store-backed notifier at persona boot

Type: task
Status: done

world.go's engine.New gains `engine.WithNotifier(storeNotifier{...})`
over the persona's own store: the FFI sinkNotifier's For-check,
content-derived sha256 row id, and best-effort persistence (a failed
save is logged, never returned — a badge row must not fail the
emitting module's ingest), without the Dart eventSink forward.

Tests: bob comments on alice's post; alice's store holds a
`post.commented` notification for her pubkey (bob's store holds none
— the For check). Before the fix the row count is zero.

Commit: `fix(hyfsim): persist module notifications into the persona store`
