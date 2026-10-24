# 02: Day zero must not depend on three third-party relays

Type: task
Status: open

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
