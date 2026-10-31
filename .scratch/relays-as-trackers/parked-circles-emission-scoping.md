# Parked: circles — scoping what a node emits to whom

Status: parked (explicitly *not* part of the relays-as-trackers spec)
Recorded: 2026-10-31, from the grilling (spec decision 6)

## The decision it defers

Want-list asks are visible to every peer on every hub we are subscribed
to: "who is author X these days?" and "give me X's events since T" are
interest disclosures, and the relays-as-trackers design makes them more
frequent and more legible than ordinary subscriptions were. The spec
deliberately does **nothing** about that — this is a public social
network today, the exposure class is unchanged in kind from the
subscription traffic relays already see, and emission-scoping by
"who's listening" costs exactly the coverage that sparse mobile networks
need most.

## What to build when it is unparked

RetroShare-style **circles**: user-defined, overlapping trust groups
(better-friends / friends / acquaintances) layered over the follow graph,
which then scope:

- **emission** — a want (or at least a directory ask for a specific
  author) goes only to relays where circle members are known to sit,
  reusing ticket 03's usefulness signals as the routing filter rather
  than inventing a new one;
- **serving** — ticket 05's `ServePolicy` grows a circle clause where it
  currently has follows/ledger/WoT, which is why the policy returns a
  `Decision` with a reason string instead of a bool;
- **referrals** — who may be told where a person is (spec decision 2
  gates on trust today; a circle gate is strictly narrower and slots into
  the same call).

## Explicitly not doing now

No speculative wire fields for circles (spec Code shape rule 6). No
onion-style relay hop chain either — that was the alternative floated for
the same problem, it is a separate design with its own latency cost, and
nobody has asked for it yet.
