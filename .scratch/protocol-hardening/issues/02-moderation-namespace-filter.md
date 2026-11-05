# 02: filter moderation's kind:1985 subscription by namespace

Type: task
Status: open

## Context

A protocol-design review (2026-11-04) found that moderation's flag/label
mechanism reuses the standard NIP-32 label kind (`kind:1985`) with three
custom namespaces (`ugc`/`annotation`/`appreciation`), but its subscription
filter (`backend/pkg/v3/modules/moderation/moderation.go`, `Subscriptions()`)
filters only on `Kinds: []int{KindLabel}` — no `L`/`l` tag filter. This pulls
down every kind:1985 event from any app on the relay, relying entirely on an
in-process `validNamespace(label.Namespace)` check after ingestion to decide
relevance.

Since the namespace strings are generic English words rather than a
reverse-domain or app-scoped identifier, a collision is plausible: a foreign
app independently using the literal string "ugc"/"annotation"/"appreciation"
as its own NIP-32 namespace would have its unrelated labels silently
absorbed into hyfae's moderation tallies, and conversely hyfae's own flags
are visible and potentially confusing to any generic NIP-32-aware client
subscribing broadly on the same relay.

## Decision

Add an `L`/`l` tag filter to the subscription itself (relay-side filtering,
not just the in-process post-hoc check), scoped to hyfae's actual namespace
set. This doesn't eliminate the collision risk at the namespace-string level
(another app could still pick the same literal strings) but it does stop
hyfae from *processing* every kind:1985 event on the relay regardless of
namespace, cutting the ingestion-side cost of the collision risk even if the
label-value risk itself isn't fully closed here.

## Scope

- `backend/pkg/v3/modules/moderation/moderation.go`: add `L`/`l` tag
  constraints to the `Subscriptions()` filter for `KindLabel`.
- Check whether the underlying relay query/filter plumbing
  (`backend/pkg/v3/network/`) already supports tag-value filtering on a
  standard Nostr `Filter` (it should, per NIP-01's `#L`/`#l` filter tags) —
  this is likely a filter-construction change only, not new transport work.
- Leave `validNamespace`'s in-process check in place as defense in depth —
  don't remove it just because the relay-side filter narrows the stream.

## Out of scope

- Renaming the namespace strings to something less collision-prone (e.g. a
  reverse-domain identifier) — a real option, but a separate, larger
  decision (breaking change to already-published labels) not bundled into
  this ticket.

## Testing

The subscription filter sent to a relay includes the namespace constraint.
A kind:1985 event with a non-hyfae namespace is excluded by the relay-side
filter (verifiable in a test harness that can inspect the outgoing filter),
not just dropped after being fetched.
