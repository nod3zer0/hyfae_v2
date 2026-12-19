# 05: Native link associations and browser media proof

Status: resolved

Done: `hyfae://` custom scheme on Android/iOS, Android HTTPS App Links host/path,
live initial/incoming native link handling, and signing-derived
`.well-known/assetlinks.json` in local and Pages packaging.

Remaining: iOS Universal Links need the Apple team ID, associated-domain
entitlement, and `apple-app-site-association`; no team ID is configured in this
checkout. Browser two-party WebRTC proof is running through the existing
`p2p_two_tabs` harness. The ephemeral CI signing key is documented as test-only;
a stable local signing key is required for durable Android association.
