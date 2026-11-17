# 01 — Tag follows populate the home feed

Status: resolved

## Problem (user report, 2026-11-16)

Home and all feed surfaces are empty when the user has no follows. But the user DOES follow tags (the interest picker / tag slices) — and following a tag should mean the feed gets posts from those tags, even from unknown people. Priority ordering: followed people first, then tag-derived content from interested-in tags. Unknown rating is the benefit of the doubt — a stranger's post from a followed tag is not excluded for being unrated.

## Design direction

The followed-tags source already exists (pinned tags / tag slices / interest profile). The feed pipeline (backend post.feed + the multi-tag family on the frontend) currently composes around authors (self + follows). It must additionally include tag-scoped reads: posts carrying the user's followed tags from ANY author, ranked below followed-author posts (follows have priority), with unknown-rating treated as the benefit of the doubt (no rating floor for tag-derived rows — the WoT prior already ranks, never gates, per ui-ux-principles "WoT is signal not gate").

## Acceptance

- A fresh node with zero follows but followed tags shows posts on Home from those tags.
- Followed-author posts outrank tag-derived posts when both exist.
- Tag-derived posts from unrated strangers appear (benefit of the doubt), ranked by the existing trust weighting (not excluded).
- The discovery ring is not the delivery path for these — tag posts are first-class feed rows.

## Open questions (investigate before implementing)

- Which backend read exists for tag-scoped, author-unfiltered posts (post.feed with tags? ListNotesByTag? the thin-tag widening path in post.go)?
- Where does the frontend's interest profile (followed tags) reach the home feed request?
- Does the feed builder's ranking already have a tier where tag-derived rows slot below follows?

## Comments (implemented 2026-11-16 — option B)

The delivery-layer fix: the pump stands a **tags-scoped REQ** (`Kinds: [1], #t: subscribedTags`) beside the posts REQ — strangers' posts carrying a followed tag land in the store as ORDINARY rows (the discovery-sub detection now requires an unconstrained filter, so the ring never sees them). The subscribed set reads fresh at each replan from `retention_active_interests` (exact-tag && subscribed), and the retention module gained `OnInterestsChanged` → `replanNetPump` (the follow-module's contract, applied to the feed's other delivery scope). The tags REQ is watermark'd as its own stream and rides the tags leg of the plan (atlas relays, pins/bootstrap at day zero).

Home's tags read stays local-first; its build-time request widens (the tag slice's own cold-start fallback) and refresh() never widens — the standing tags REQ is the continuous source afterwards. Unknown-rating rows rank via the existing WoT prior (benefit of the doubt — no rating floor on tag-derived rows).

Tests: `pump_tags_test.go` — the tags REQ stands (kinds/tag/no-authors/since) and a stranger's tagged post routes to the ENGINE as ordinary input (never the ring). All green.

Recorded: the discovery ring remains a separate bounded sample (option C deferred — its own decision).

## Comments (2026-11-17 — sim campaign, first smoke results)

**Scenario 1 (spread) PASSES** — `np-spread.yaml` + the sim-pump tags REQ (`startSimPump` mirrored from the app's pump: subscribed tags read via `Retention.SubscribedTags()`, re-stands on the retention hook). Verified: every reader on every hub holds all three seeded strangers' tagged posts as ordinary rows; the redeliverer mirrors the pre-expansion post to newly added outboxes. Two harness additions: `{hubN}`/`{myhub}` URL placeholders in scripted requests (runtime-assigned loopback ports can't be hardcoded); the fabric has no inter-relay gossip by design (TestRelayFabric_CrossRelayDelivery) — multi-hub publishing via outbox expansion IS the propagation path.

**Scenario 2 (moderation) — smoke findings, two blockers recorded**:
1. The victim's `flagPerson` beat is SKIPPED by a driver guard (the events show post.create → relay.add → mute, then nothing; flagPerson never dispatches — `votesOwnCheck` or the shape guards misread the resolved target). Driver-level, needs the guard's resolution traced.
2. Person labels DON'T cross relays when the flagger publishes to one hub: the label landed on hub 0 (curator+victim see it), the abuser/bystander on hub 1 see nothing. Same shape as spread: the flagger's outbox must span the fabric (the victim's script now adds the other hub — the redeliverer mirrors — but the label published BEFORE the expansion in this staging; the flag must come after the outbox beats, or publish to both).
3. The abuser's comments never landed either — the comment.create with a rootId referencing a post on another hub failed (the abuser's hub doesn't hold the parent; the thread-mismatch retry dropped the parentId, landing nothing).

These three are the moderation scenario's actual findings: propagation needs multi-hub publishing, and the comment reference needs the parent held locally. Filed as the scenario's open items.

## Comments (2026-11-17 — scenario 4 smoke: partial delivery is the finding)

**Scenario 4 (failing relays) ran end-to-end** — partition, isolate, heal all fired. Result: the watcher (hub 1) holds posts two and three (published after the author's outbox expansion, delivered by the tags REQ even DURING the partition — the REQ rides hub 1 and hub 1 held them). It does NOT hold post one (published before the expansion, mirrored to hub 1 by the redeliverer AFTER the watcher's tags sub stood — the since-cutoff misses it). The late node (hub 2, isolated at boot) holds nothing.

The finding: **the tags REQ's since-cutoff misses pre-subscription content** — exactly the gap the feed's staleness widening (widenThinTagFeed) covers in the app. The tags REQ is the continuous source; widen is the pre-subscription catch-up. In the sim, the watcher's feed beat ran before the widen could fire. The fix is the app's own two-layer design working as intended: continuous REQ + widen fallback — the sim scenario just needs a widen beat (post.feed with widen: true) after heal.

The khatru panic in one run was transient (leftover state from the prior crashed binary); the clean rerun passed all faults and healed.

## Comments (2026-11-17 — scenario 6 smoke: bias/oversensitive flagging)

**Scenario 6 (`np-bias.yaml`) written and smoke-run** — the trust-weighted moderation test: camp-a and camp-b debate housing policy legitimately; camp-a's supporter mass-flags camp-b's arguments as "harassment"; the trusted curator flags the one genuine violation. The reader follows both camps' leads and rates the biased flagger at 0.2, the curator at 0.9.

Findings from the smoke:
1. The biased-flagger's script STALLS after 2 acts (relay.add with the substituted hub URL works, the first follow works, then no more dispatches — the flag beats never run). Driver-level stall, needs debugging. The {hubN} URL substitution itself WORKS (the events show the real hub URL).
2. The labels question is ready once the stall is fixed: the labels publish via the moderation module's `flag` op (kind-1985 on the post), land in the flagger's store, and propagate via the outbox spans (the relay.add beats are already in the script). The reader's `postLabels` read then splits them by trust — the trust-weighted suppression test is the backend machinery, ready to verify once the script stall clears.
3. The reader's feed shows both camps' posts (follows delivered via the posts REQ) — the discussion surface works.
