# Final submission sweep

## Notes

Goal: verify the user-facing application, backend correctness, generated and hand-written documentation, and application build artifacts without weakening existing behavior or hiding environment limits. The thesis directory is excluded: the owner is editing it, and no thesis source was changed by this sweep.

## UI surface checklist

- [x] Feed, Home, tag and discovery slices; scroll, filters, pagination, media and empty states
- [x] Compose, edit, quote, repost, thread/reply/rating, raw event and post moderation controls
- [x] Profile posts/boosts/follows/tags, profile edit, network maps and person actions
- [x] Objects, saved posts, search, notifications and notification navigation
- [x] Account create/unlock/restore, account picker, burger identity and logout
- [x] Settings, storage/retention, moderation, cached media/upload outbox and data saver
- [x] Relay/network diagnostics, node status, relay details and standing requests
- [x] DM list/chat and person mentions
- [x] Sheets: interest picker, subscriptions, block/mute, moderation, aliases, repair, tag browser, moderation vote, feed filter, trust breakdown and network-map filter
- [x] Narrow layout, Czech localization, accessibility labels, design tokens and contrast

## Backend and generated-contract checklist

- [x] `cmd/...` tests, including follow replan, mid-dial shutdown, backfill and relay-list editions
- [x] `pkg/v3/network` tests
- [x] All non-`hyfsim` backend package tests
- [x] `hyfsim` named shards plus focused reruns of every observed failure
- [x] `noticeforward` claim/ack emission passed 20 consecutive reruns
- [x] ERD regenerated; stale wiki entities removed; freshness tests pass
- [x] API.md and BACKEND_API.json regenerated; freshness tests pass
- [x] Native and JS vet, JS engine build, and Node-WASM contract tests
- [x] Real-WASM interactions and delayed-feed profile

## Documentation and submission checklist

- [x] Interactive scheduler documented in `docs/request-scheduler.md`
- [x] Root/developer docs checked against current behavior and counts
- [x] Rendered integration scenarios run and screenshots reviewed
- [x] Signed Android APKs (arm64-v8a and x86_64), Linux and web releases built and stamp-verified
- [x] Final jj change description and remaining limitations

## Decisions and final evidence

- `identity_gate_test`: fixed test-state leakage with `feedPageCache.clear`; all four cases pass. Production navigation cache unchanged.
- Follow test: correlate responses by request ID instead of accepting an unrelated notification.
- Backfill test host: implement the current `Backfill()` method and assert `rendezvous.Host`.
- Home anchors: plan changes serialize separately; dials no longer hold `homeMu`; disconnect during dial is detected by epoch.
- Engine shutdown: the drain is bounded because relay dialers are not context-aware; background cleanup still completes.
- Relay-list telemetry: install before `engine.New` starts the rendezvous worker, so boot publication is counted.
- Edition test: isolate the publication log and wait for the boot edition before the pin.
- ERD/API: regenerated from the current schema/module registry rather than hand-editing generated output.
- Simulator fixtures: the two feed reads name their seeded `intro` tag; Carol follows both stance authors so the expected 50/50 perspective metric has the required inputs. All three corrected tests pass.
- World scale: the isolated gate passes with 1,002 held authors, 100 tags, 100 ledger scopes and 100 health rows in 63.72s. An earlier sharded run missed nine want publications inside its 60s drain window under load.
- Screenshot assertion: scoped the subscribed-tag texts to `TagSubscriptionsSheet` instead of counting matching tags behind the modal. The corrected combined scenario passes; all screenshot panels were reviewed.
- Flutter analysis reports no issues. Native/JS vet and all Node-WASM contract packages pass.
- Real-WASM interactions pass: two accounts, follow delivery, comment, rating, repost, quote/raw event, own-profile reads and person flagging.
- Delayed-feed profile: 300 seeded posts, 100ms relay delay; 30 visible posts, 324 frames, p50 16.7ms, p95/p99 16.8ms, one 50.1ms frame and one 58ms long task. The browser screenshot was reviewed.
- Android toolchain: NDK `28.2.13676358` cross-compiled both engine ABIs. Gradle 8.14, AGP 8.11.1 and Kotlin 2.2.20 are the coherent minimum set accepted by the installed Flutter; `flutter analyze --suggestions` reports them compatible.
- Stamped artifacts: `dist/testbuild-yqmznslk+d4e323b0/` contains signed arm64-v8a and x86_64 APKs plus Linux and web bundles. All four Flutter snapshots pass `tool/verify_stamp.sh`; both APK signatures and every native/WASM engine's embedded stamp were also verified, including the nested Linux CMake engine build.
- Full local gate: `make ci` passes all backend packages (including the 885s hyfsim package), JS/WASM vet/build and Node contracts, Flutter analysis with no issues, and 918 Flutter tests with five skips.
- Rendered integration: all 40 screenshot scenarios pass and the regenerated network-map images were reviewed at phone, narrow, and desktop sizes. `demo_walk_test.dart` passes independently and `relay_media_test.dart` reports its documented Linux skip. Two directory-mode runs both failed only when launching those latter targets after the screenshot handoff (“log reader stopped”); this is a launcher limitation, not an assertion failure.
- Relay resilience: `TestRelayResilienceVerificationRun` passes after degraded transitions were wired to standing-subscription replans and healthy pooled fallbacks were admitted to degraded read plans.
- Removal/reconnect: releasing a Home anchor now cancels an in-flight replacement instead of waiting on its dial; ten mid-dial removal runs passed. Degraded self-outboxes remain publish recovery targets, and twenty repeated stop/restart plus dead-home runs passed after the full network package went green.
- Notice verification: the interactive scenario now isolates its churn and adversary subjects from legitimate replacement claimants; the full K=2 lifecycle passes with the original coverage-close assertions intact.
- Agents: all delegated reviews failed at the service rate limit before producing findings; the sweep was completed by the primary agent.

## Fog / claims not to make without more evidence

- Android/iOS runtime behavior is not verified by Linux widget tests, engine cross-compilation or browser E2E. Signed Android APKs were produced and signature-verified, but not installed or run on a device.
- Provider tests alone do not prove rendered controls; this sweep also ran rendered scenarios, reviewed screenshots and exercised real WASM.
- Green package shards and hermetic relay flows do not prove every external relay is currently reachable.
- The thesis is owner-edited and excluded; this sweep makes no thesis readiness claim.
