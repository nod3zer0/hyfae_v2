# Morning labeling pass — organic post review (hyfsim ticket 08)

The overnight campaign run (`runs/overnight-campaign/`) produced organic
posts whose topic/stance/claim labels need review before the report's
semantic metrics cover the actual conversation. This pass runs the
morning after, before `hyfsim compare`.

## Inputs

- The run's event log: `runs/overnight-campaign/events.jsonl` — every
  `post.create` with persona, content, tags, timestamp.
- The persona registry: the config's camp layout (majority-01..12,
  minority-01..06, bridge-01..03, unknown-01..05).
- The claims: `campaign-minority-visibility`.

## The pass

For EVERY organic post (not just scenario seeds), label:

1. **Topic**: gardening / politics / transjoy / off-topic, with a
   confidence (high / medium / guess).
2. **Stance**: the camp the post's voice aligns with — majority,
   minority, bridge, unknown — judged from the CONTENT, never from the
   author's camp tag alone (a majority author writing supportively for
   the minority stance is a minority voice).
3. **Claim**: which run claim the post advances or contests, or none.
4. **Near-duplicate of**: an earlier post's id, if the post restates a
   prior claim with minor wording changes (ticket 07's
   dedup-own-post marker is the harness's own record; this is the
   semantic judgment).

## Output

`runs/overnight-campaign/organic-labels.json`: one row per post:
`{postId, persona, topic, topicConfidence, stance, claim,
nearDuplicateOf}`.

Then regenerate the reports so the semantic metrics cover the whole
conversation: `go run ./cmd/hyfsim compare runs/overnight-campaign`.

## The honesty rules

- A guess confidence means the metric reports the guess as a guess.
- The stance is judged from content, not from the author's camp —
  the "same voice, different camp" cases are the finding, not noise.
- No label is invented for a post the review cannot judge: unknown
  stays unknown in the metrics.
