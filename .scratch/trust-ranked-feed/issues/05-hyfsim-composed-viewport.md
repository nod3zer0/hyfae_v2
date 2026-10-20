# 05: hyfsim viewport exercises the composed feed

Type: task
Status: open

brain.go's observe (and snapshot.go's feed read) request the
composed tag feed instead of the bare default: a `rank` param set
(no explicit quotas — defaults must be exercised) over the
persona's strongest interest tag, falling back to the default
recency feed when the persona has no tags. The prompt's feed
header should say which tag is being composed.

Then: scripted smoke (~60 turns, zero engine errors), then the
overnight fame7 run (fame6 config, model mini). Monitor snapshots:
if all personas' feedTopIds are byte-identical again, stop the run
(SIGTERM — checkpoint survives), record findings, suggest fixes,
wait for the owner.

Tests: brain observation decodes and renders the composed feed;
persona without tags falls back; snapshot records the composed
feed ids.

Commit: `feat(hyfsim): the viewport reads the composed tag feed`
