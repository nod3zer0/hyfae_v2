# 08 — backend: delete compat shims (no-backward-compatibility directive)

Type: task
Status: open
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
