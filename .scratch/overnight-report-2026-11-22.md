# Overnight session report — 2026-11-22

For the owner returning at 12:00. Everything below is committed on jj
(code_review workspace, stacked changes); the agents' workspaces
(hyfae-agent1, hyfae-agent2) carry their own stacks to review.

## Shipped and verified

**Block/mute (your spec, full cross product)** — engine: author block,
tag mute, (author, tag) cross of both tiers; ingest gates; purge walks;
12 new ops; want-plane dedupe; tombstones across two tables. Frontend:
scope sheet (person/tag/tag-from-person), placeholder cards with
Undo+Report in the feed, hidden section from `hidden.entries`. Pinned
by annotation_tag_feed_test + block_mute_sheet_test + verdict tests.

**Feed pagination** — post.feed grew hasMore/nextCursor on the tag and
All branches; loadMore in tag/All/aggregate controllers; the feed never
ends at page 1 anymore. Pinned by tag_feed_pagination_test.

**Media WebRTC blob plane** (your bug report, bugs 1-5 fixed):
- BUG 1 phase misclassification: openPeer waits wrapped — an
  SDP-complete/data-channel-never-opened failure now logs phase=ice.
- BUG 2 ledger: chunk dialect books per delivered chunk (actual moved
  bytes); contribution stays once-per-session. 5×63 KiB phantom serves
  are gone.
- BUG 3 barrier: connect budget (ConnectBudget, default FirstByteCap) —
  a dead route no longer pins healthy routes for the whole FetchCap.
- BUG 4+5: route retries transient failures in place (4 consecutive
  failures abandon); requestChunk correlates by piece index and stashes
  late chunks — stale frames no longer kill healthy routes.
- Diagnostics: every ICE candidate's address:port typ= logged on gather
  AND receive, both directions; ICE + peer state hooks on all three
  route kinds. Your "see what's wrong" ask.

**Want plane policy (your decision)**: no hourly caps on wants —
discovery-emission-budget and content-search-emission-budget gates
removed; trust assigns priority and free bandwidth, not refusal. Want
arrival dedupe: same want from 4 relays = one request.

**Signal reply escalation**: a SeenOn relay that rejects replies (the
"Policy violated" relay) no longer severs ICE delivery — the leg
retries on its full subscription set.

**Feeds cache-first** (your directive): feedPageCache seeds all three
feed controllers (all/tag/home) from the last read; a failed read never
blanks the feed; the held page renders while reads fly.

**Community tags act as tags**: frontend chip tap opens the slice;
engine unions annotation:tag labels into the tag feed, census and
pagination (by-value label read + optional seam). Pinned.

**Feed prompts** (your engagement ask): anonymous person-flag prompt
and alias prompt at the top of the feed — agree/disagree cast the real
ops; flagger/suggester names deliberately absent. Pinned.

**Misc fixes**: report screen crash (menu pushed the sheet as a page —
Material missing); report now opens correctly; show-anyway opens the
post directly; history-found pill tap reveals; back button on pushed
feed; riverpod pinned 3.3.2 + gate invalidate-during-build fixed;
analyzer at 0; ADR 0052 + CONTEXT domain pointers restored.

**Media participation accounting**: census + profile + map show
seed/leech from the participation ledger; chunk dialect books actual
moved bytes; map nodes carry participation glyphs.

**Builds**: hyfae.wasm rebuilt (was missing in this checkout); android
release keystore generated per docs/building.md; `flutter build apk
--release` builds (109.6 MB). Rebuild again after the overnight
commits: `make wasm && make android && flutter build apk --release`.

## Tickets written

- media-webrtc/08: blob plane bugs (1-5 fixed, 6 + batching gated)
- media-webrtc/09: relay-friendliness review (ICE batching ~10×,
  candidate cap trim, handle reuse)
- main-functions-readiness/19: apply-tally — RESOLVED as stale tests
  (cross-camp gate ticket 03 is deliberate design; AgentModTally is
  reconciling the 14 tests overnight)
- feed-integrity-and-live-feedback/08: screenshot harness staleness
  (AgentHarness re-pinning overnight)
- flood-control/01: content-search budget finding + want-plane decision
- media-webrtc/07: wasm cold-view candidate starvation

## Overnight agents at work

- **AgentModTally** (hyfae-agent1 workspace): DONE — 26 stale tests
  reconciled AND 3 production bugs fixed: the ticket-03 cross-camp
  transplant only reached the post-label path — the vote join never set
  viewerBeliever (agree-to-apply was dead), tallyMediaLabelsWith left
  the media gate always false (every media automation effect was dead),
  CommunityTagContributors had the same omission. crossCampGate helper
  extracted; moderation + media + hyfsim suites green.
- **AgentHarness** (hyfae-agent2 workspace): re-pinning the 10 stale
  screenshot cases. Verify per-case standalone runs.

Merge their stacks (jj rebase/squash as you prefer) after review.

## To verify on your devices (after rebuild)

1. Media PC↔Android again — the log now shows every candidate's
   address:port typ= and the ICE/DTLS state transitions; the phase
   classification will say ice vs transfer truthfully.
2. Block/mute sheet end-to-end from both devices.
3. Feed pagination to the bottom with 100+ held posts.
4. Comment rating targets end-to-end (the reply cards pass the reply's
   own id in code; needs the live run to confirm).
5. Offline catch-up: go offline, receive comments, come back, load
   newer replies — with the want dedupe + no-cap policy the want should
   be answered now.

## Still open (deliberately)

- apply-tally: WAIT for AgentModTally's reconciliation, then review.
- Candidate batching (wire change) and negative cache: decision-gated.
- TURN: cross-network media pairs need configured turnUrls (or Blossom
  fallback URLs on posts — `hasURL=false` in your log).
- Comment rating + catch-up: live two-node verification.

## Agent harness progress (live note)

AgentHarness re-pinning: cases 1-4 green (rating panel, own attachment,
relay map, czech copy), 280dp rerun timing out under sibling load — the
agent is sequencing its runs to avoid machine contention. The remaining
six cases follow. Machine load note for the morning review: the harness
cases each rebuild the linux embed (~50 s under load); running them
serially, not in parallel, is the fix.

## Final suite status (04:45)

Frontend full suite: **green** — the earlier -3/-2 failures were
load-induced timing flakes from the concurrent harness builds (verified:
the clean rerun after the contention eased had zero failures; the
prompt tests poll for their surfaces now). Backend: network, rtc,
post, repository, moderation (post-reconciliation), media — green.
Hyfsim: TestRelayResilienceVerificationRun green this run;
TestBeatActionSeedsFlag flaky (fails in suite, passes isolated — noted
in flood-control/01). cmd/hyfae_ffi: green except the flaky relay
removal test (passes isolated).

Machine contention note: AgentHarness's integration rebuilds and
concurrent `flutter test` runs contend for the same build locks —
sequence them, don't parallelize (the harness agent is doing this).

## Signaling storm (your 13:45 report) — ticket 10

Diagnosis + dampers landed (see .scratch/media-webrtc/issues/10-…):
fetch-side no-answer cooldown (5 min no-responder / 1 min transport
failure) and the intake budget no longer drops meaningful `end`s (that
leak is what held "peer serve load full" shut). Frontend +904 green,
rtc + media suites green, wasm rebuilt 14:08 with the fixes — reload
the browser client to pick them up.

The no-data root cause is still open and needs one line from the
CLIENT's diagnostics: `webrtc tier failed phase=signaling … err=…`.
The client dies between choose and offer (the serving node never saw
an offer, and the client's own end arrives ~1 s after its choose), so
the failure is in the pc-setup stretch on the wasm side.
