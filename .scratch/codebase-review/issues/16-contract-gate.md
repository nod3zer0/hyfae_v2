# 16 — Dart contract gate: implement the promised literal-scan test, complete moduleOps

Type: task
Status: open
Priority: P0
Source: review P0 #22 (cross-cut HIGH 4)

`backend_endpoints.dart:5-9` promises a conformance test failing on any literal `module:`/`operation:` outside the file — none exists. Implement it (pattern: `design_doctrine_guard_test.dart:186-193`), add the 8 missing wired pairs to `moduleOps` (`post.detachContext`, `rendezvous.graph`, `rendezvous.participation` — fix `participationGet` misfiled among module IDs at `:24`, `moderation.postLabelsBatch`, `moderation.unflag`, `moderation.setLabelSuppression`, `moderation.effectPrefs.get/set`), and rewrite the freehand literal sites (`trust_screens.dart:37-38,67-68`, `media_transport_screen.dart:49-50,89-90`, `keys_security_screen.dart`).

Acceptance: literal-scan test fails on a deliberately introduced literal; `unused_ops_test.go` false warnings gone.

## Comments
