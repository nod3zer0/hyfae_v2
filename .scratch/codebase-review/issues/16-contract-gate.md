# 16 — Dart contract gate: implement the promised literal-scan test, complete moduleOps

Type: task
Status: resolved
Priority: P0
Source: review P0 #22 (cross-cut HIGH 4)

`backend_endpoints.dart:5-9` promises a conformance test failing on any literal `module:`/`operation:` outside the file — none exists. Implement it (pattern: `design_doctrine_guard_test.dart:186-193`), add the 8 missing wired pairs to `moduleOps` (`post.detachContext`, `rendezvous.graph`, `rendezvous.participation` — fix `participationGet` misfiled among module IDs at `:24`, `moderation.postLabelsBatch`, `moderation.unflag`, `moderation.setLabelSuppression`, `moderation.effectPrefs.get/set`), and rewrite the freehand literal sites (`trust_screens.dart:37-38,67-68`, `media_transport_screen.dart:49-50,89-90`, `keys_security_screen.dart`).

Acceptance: literal-scan test fails on a deliberately introduced literal; `unused_ops_test.go` false warnings gone.

## Comments

## Answer (2026-12-02)
- The promised literal-scan test exists: test/backend_contract_literals_test.dart scans lib/**.dart (contract file excluded) for `module:`/`operation:` named-arg string literals, fails with the offending sites, and carries one reasoned allowlist entry (diagnostics_store's `operation: 'log'` — a RECEIVED-op label, not a sent request).
- The 8 missing pairs joined moduleOps: postDetachWikiContext; rendezvousGraph + participationGet (the const moved out of the module-ID block where it sat as an operation among module ids); moderationPostLabelsBatch, moderationUnflag, moderationSetLabelSuppression; moderationEffectPrefsGet/Set.
- New constants for previously freehand ops: mediaTransportGet/Set, ratingSelfVector — all confirmed present in the registry manifest by the conformance test.
- The freehand sites now send constants: trust_screens (rating.selfVector/setTrust), media_transport_screen (media.transport.get/set), keys_security_screen (identity module + reveal/exportEncrypted/changePassword).
- The three client-synthesized event namespaces renamed off the retired `core`: decode_error events → transportEventsModule/transportEventCallback ('transport'/'event_callback'), the mock's engine_ready → ffiEventsModule/ffiInitialize ('ffi'/'initialize') — constants in the contract, exempt from moduleOps with the same reasoning netState carries.
Verification: literals test green; backend_contract_conformance_test green (every pair in the manifest); backend pkg/v3 unused-ops companion test green.
