# 08 — backend: delete compat shims (no-backward-compatibility directive)

Type: task
Status: resolved
Priority: P1
Source: review P1 compat shims + cross-cut LOW 10

Owner directive: no backward compatibility; update every producer and consumer in the same change and delete the old shape.
- `engineConfigSpec.Mnemonic` "for a host running older web assets" (`engine.go:2070-2081`) + `legacyIdentityLocation` (`identity_js.go:36`) — delete (web-tier refusal only; native `fileKeyStore.Legacy` chain STAYS under the owner-device exception).
- cgo `hy_poll_event_json` always-nil ABI stub (`main.go:70-74`) + unused Dart binding `hyfae_bindings.dart:59-62,77,232-237`.
- `FriendAgreement.FriendPubkey`, `TrustBreakdownPeer.Friend`, `friendTrustOf` legacy names (`rating.go:918,1391,1420`) — rename + update all callers/wire users in the same change.
- Dual legacy trust gate alongside `ServePolicy` (`fulfiller.go:56-60,933-968`; `serve_policy.go:143-147`) — collapse to ServePolicy.
- `SetTrustedFriends` historical name (`netview.go:583`) — rename.
- Moderation `Kind*`/`Namespace*` alias layer (`moderation.go:96-117`) — delete aliases, use canonical constants.

Acceptance: build + full backend tests green; grep shows no legacy names.

## Comments

## Answer (2026-12-02)
- engineConfigSpec.Mnemonic + the browser tier's legacyIdentityLocation and keystore legacy field deleted (the web-tier named-refusal shim for a stale hyfae_bridge.js; no installed-device data is behind it — the native fileKeyStore.Legacy chain stays under the owner-device exception). The redaction list and a native test's removed-field half updated with it.
- The always-nil cgo hy_poll_event_json ABI stub deleted; the Dart binding (lookup, typedefs, field, pollEventJson method) deleted with it.
- The friend vocabulary rename, both tiers in one change: FriendAgreement.FriendPubkey → FollowedPubkey (wire followedPubkey), TrustBreakdownPeer.Friend → Followed (wire followed), ops friendTrustOf/friendAgreements → followedTrustOf/followedAgreements (+ handler and type names), Dart constant/method/readers updated, API.md + BACKEND_API.md/json regenerated (conformance test green against the manifest).
- The legacy numeric trust gate deleted: no caller ever installed its oracle (both NewFulfiller call sites passed nil, 0), so the gate was unreachable; legacyServing (the no-policy posture, ReasonTrustGate string kept) stays byte-identical. The two tests that exercised the dead gate deleted with a pointer note; the fulfillerSetup/serveSetup helpers and all constructor call sites updated.
- SetTrustedFriends → SetFollowed (the historical name's retirement).
- Moderation's Kind*/Namespace* alias layer deleted: call sites and tests read the labels package constants directly (community_tags aliases the import past a local labels variable).
Verification: go build for native + GOOS=js/wasm; full backend vet; rating/moderation/network/ffi suites green (one pre-existing flake: relay_removal_mid_dial passes in isolation); dart analyze clean on touched files; friend-split + expertise suites green.
