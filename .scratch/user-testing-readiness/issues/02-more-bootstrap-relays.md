# 02: Day zero must not depend on three third-party relays

Type: task
Status: resolved

`pkg/v3/network/bootstrap.go:8-10` is the whole cold-start network:
`wss://relay.damus.io`, `wss://nos.lol`, `wss://relay.nostr.band`. All three are
third-party public relays we do not operate, do not monitor, and cannot ask to
keep the app's custom kinds (ADR 0023: 8801/8802, 8818-8824, 30005-30007,
21000-21002) whitelisted. The project's own live-test relay
(`wss://nrl.ceskar.xyz`, referenced as `defaultLiveRelay` in
`cmd/hyfae_ffi/live_e2e_test.go:87`) is not in the set and answered no NIP-11
document when checked.

Two independent costs follow. Availability: if the seeds rate-limit or drop
custom kinds, a fresh node sees an empty app and concludes the app is broken.
Latency: `connection_manager.go:58-73` records that one cold query over the
bootstrap set costs ~21 s, most of it waiting — a wider seed set has to be
picked with that number in mind, not padded reflexively.

## Do

- Add the project's own relay to the seeds (bring its NIP-11 document up first,
  so the addition is a documented relay and not a bare socket), plus at least
  one more independent public seed, each with a short comment saying *why it is
  in the list* — an unknown host earns its place by answering custom kinds.
- Probe before trusting: record per-seed connect/answer outcomes in the
  diagnostics the app already gathers (ticket 08), so a cohort whose seeds are
  all down is visible from the collector rather than inferred from silence.
- Report the cold-query cost for the new set, not the old one, wherever the
  ~21 s figure is quoted.

## Tests

- An existing-fallback test (day-zero graph lands on pins + bootstrap) still
  passes with the enlarged set.
- A scripted probe test that a seed which never answers is reported as such
  rather than hanging the first query.

## Answer

The seed set is now five hosts, each in the list because a REQ for the app's own
kinds came back from it, and the list carries the reasoning that put them there.

**The instrument first**, because everything below is its output:
`go run ./cmd/relayprobe` dials each host and asks it for kinds 30007, 30005,
8801 and 21000 (one per family: annotation, wiki revision, relay module,
wantlist), separately from a kind:1 control REQ, and reports per host: NIP-11
document, dial time, whether each REQ was answered (EOSE) and with how many
events, plus any NOTICE. It reads only — it publishes nothing to a server nobody
here owns — and it is a human instrument, not a CI step: relays rate-limit
repeat handshakes per IP, and `relay.damus.io` refused the upgrade twice between
runs while answering either side of them. The numbers quoted below are from
2026-10-24; a seed list is a claim about other people's servers and goes stale.

| host | NIP-11 | kind:1 | own kinds | in the set |
| --- | --- | --- | --- | --- |
| relay.damus.io | ok | 180 ms | 188 ms | kept |
| nos.lol | ok | 44 ms | 37 ms | kept |
| relay.nostr.band | none | unreachable | unreachable | **dropped** |
| relay.primal.net | ok | 59 ms | 66 ms | **added** |
| relay.nostr.net | ok | 78 ms | 91 ms | **added** |
| offchain.pub | ok | 147 ms | 294 ms | **added** |
| relay.snort.social | ok | 60 ms | 178 ms | out: in-memory relay, `idle_timeout: 10` |
| nostr.bitcoiner.social | ok | 199 ms | 381 ms | out: same relay pubkey as offchain.pub, i.e. same operator |
| nostr.wine | 403 | 75 ms | 84 ms | out: `payment_required`, `restricted_writes` |
| nostr21.com | ok | 137 ms | 142 ms | out: `payment_required` |

`relay.nostr.band` was dropped rather than kept in doubt: no NIP-11 document, no
websocket handshake, from either of two networks this tree has measured from —
the same observation `connection_manager.go`'s fan-out comment had already
recorded. The two paid hosts matter more than their latencies suggest, because
the seed set is `Publish`'s day-zero fallback too: a relay that charges for
admission is a node whose first post silently goes nowhere.

**The project's own relay could not be added, and that is an open item for the
owner, not a decision made here.** `wss://nrl.ceskar.xyz` answered nothing at
all: the HTTPS request for its NIP-11 document timed out and the websocket
handshake failed, so there is neither a listener to name as a seed nor a document
to bring "up first" as this ticket asked. (For the record, since the ticket's own
text blurs them: that host is `defaultLiveRelay` in
`cmd/hyfae_ffi/live_e2e_test.go:87` — the live e2e suite's target, reached only
when `HYFAE_LIVE_RELAY` is set. It has never been in the app's seed set.) Once it
serves a document and answers the probe, adding it is one line — and it is also
the only way out of the monoculture noted below.

**The second ask — probe before trusting — turned out to be a latency bug, not a
reporting one.** The ticket asked that a seed which never answers be "reported as
such rather than hanging the first query", and the reason it could not be was that
a silent seed produced no error anywhere: `dialAll` fans out concurrently, but
`Query` then ran its read round trips in a serial loop, so a relay that handshakes
and stays quiet costs the transport's whole 10 s budget, added to every other
relay's, and the app waits. Now:

- `queryAll` fans the read phase out the way the dials already were, and
  `queryOne` abandons a round trip after `SeedAnswerBudget`
  (`defaultSeedAnswerBudget`, 5 s: twenty-five times the slowest seed measured,
  half the transport's own ceiling), recording it as `"<relay> gave no answer
  within 5s"`. Historical reads keep the long budget on purpose — a slow relay
  there may be the only holder of what backfill is looking for, and that path is
  not in front of a first paint.
- `RelayHealth.LastErr` is new: the reason behind `Alive`, cleared on a success.
  `Alive=false` says a relay is not reachable; this says what "not" was.
- `ConnectionManager.SeedReport()` returns the per-seed verdicts in seed-list
  order — `{relay, attempted, alive, lastSeen, reason}` — with `attempted` kept
  distinct from `alive` because "we never asked" and "we asked and got nothing"
  are different findings for a cohort readout.

Nothing calls `SeedReport()` yet, deliberately: the network layer has no logging
and no telemetry of its own, and building a second reporting path here would put
a route around ticket 08's opt-out switch. It is the seam that ticket sends.

**The third ask, the number.** The `~21 s` figure is still in
`connection_manager.go`, now attributed to the three-host set it was measured
against, next to the current one: dial plus an answered REQ for the app's own
kinds is 0.19-0.69 s per seed, so a cold read over all five costs about 0.7 s —
the slowest relay, not the sum — and one unreachable host lifts the floor to the
3 s dial bound rather than adding to it.

**Tests** (`pkg/v3/network/bootstrap_seeds_test.go`, five): a seed that never
answers is abandoned at the budget and reported (the test would hang rather than
fail without the bound; it passes in 0.08 s with an 80 ms budget), slow seeds
overlap instead of queueing (0.34 s for five 300 ms relays), a historical read is
not cut short by the seed budget (the 250 ms relay's note survives a 50 ms
budget), `SeedReport` lists every seed in order and distinguishes never-tried
from failed, and the set itself holds the two invariants `bootstrap.go` claims
about it (at most `dialConcurrency` so a day-zero read is one wave, at least four
hosts, one WSS address per seed with `ID == Addr`, `RelayTemp` so Convergence may
leave). The pre-existing day-zero fallback tests
(`TestPublish_NoEndpointsFallsBackToBootstrapRelays`,
`TestSubscribe_EmptyPlanFallsBackToBootstrapRelays`, the convergence fallback
cases) pass unchanged against the enlarged set.

**What this does not fix, said plainly:**

- All five seeds run strfry. A strfry-wide difference in handling the app's kinds
  would hit every seed at once; the only exit is a relay this project operates.
- The probe reads, so *"answers the app's kinds"* is evidence about the read path
  only. Whether each relay **accepts a write** of kind 30007 was not tested,
  because testing it means publishing test events to servers that belong to other
  people. That gap is what a relay under the project's own name closes.
- The set is verified from one network. A test user behind a different ISP or a
  censor may see a different subset; `SeedReport` is what makes that visible from
  the collector instead of inferred from a quiet cohort, which is why it exists
  before the collector does.
