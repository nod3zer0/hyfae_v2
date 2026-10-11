# 04: Network map — relay lists never arrived (the history leg)

Status: done

Blocked by: 01

## Problem

User report (2026-10-12, first session on the shipped map): "Seems
like we arent downloading info abbout what realays are used by our
follows as its not displayed on the graph."

Diagnosis: the relay-list subscription (ticket 01) is correct but
can only ever see the live tail. The FFI pump's standing
subscriptions carry `since = now - 1 minute` (the startup cutoff —
everything older is history the backfill owns), and a NIP-65
kind-10002 is a replaceable event published rarely. A follow's
relay list was published long before this session; it never arrives
on the wire leg, so the map renders people with no relay edges,
forever — the exact failure the user saw.

This is the same gap the profile backfill solved for kind-0s
("the pump's live tail only sees kind-0s published after startup,
so everyone else's stored profile is history the fetch owns").

## What was done

1. **`rendezvous.relayList.fetch`** (the profile module's `fetch`
   shape): a recent-mode query with the bootstrap fallback over the
   network's `ConnectionManager`, results fed through the same
   `ingestRelayList` the subscription uses — the updated_at guard
   makes a re-fetch always safe. An EMPTY request means "the map's
   people set" (follows ∪ trust targets, `handleGraph`'s derivation
   verbatim, self excluded) — callers need no author list that can
   drift out of sync. Best-effort errors (an unreachable network
   degrades to "nothing fetched", never a failed op). The rendezvous
   module now holds the relay host's `Conn()` handle.
   - `ingestRelayList` changed from `module.Context` to
     `context.Context` (the op path hands a bare context; the
     subscription site wraps) — it never used the module half.
2. **Boot-time backfill** (the FFI root, next to the profile
   backfill): one `relayList.fetch` per boot on its own goroutine,
   off the request path, best-effort.
3. **Follow-change hook**: the follow flip (which already replans
   the pump and clears discovery) also fires the fetch — a newly
   followed person's relays land without waiting for the next boot.
4. **Tests**: `TestGraph_RelayListFetch` (a serving dialer answers
   the query plan with alice's kind-10002; the empty request
   derives the people set; the list lands in store + view + the
   graph read's relay edges) and `TestGraph_RelayListFetch_EmptyIsNoop`
   (day zero: nothing to fetch is an empty response, never an error).

## Acceptance

- The map's relay edges populate on boot from history, and on a
  follow flip for the new person.
- Full Go tree green; wasm tier builds; API docs regenerated.

## Comments

- `relayList.fetch` could also be exposed to the frontend later (a
  pull-to-refresh that wants relay edges NOW rather than next boot);
  the map's pull-to-refresh currently only re-reads `graph`. Not
  done here — the boot leg already closes the user-visible gap.
