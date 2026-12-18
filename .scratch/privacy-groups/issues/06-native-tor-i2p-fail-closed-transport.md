# 06: Native Tor/I2P transport with fail-closed network planes

Status: proposed
Type: design
Blocked by: 01, 02

## Goal

Use the existing network `Dialer` boundary to provide real source-IP
protection for users who need it, without allowing another network plane to
bypass the selected anonymity transport.

## Required design

- Define native Tor connectivity for WSS relays and HTTP/Blossom, then native
  I2P connectivity through SAM. Prefer onion/eepsite endpoints where
  available; do not assume volunteer I2P outproxies provide always-available
  clearnet access.
- Make protected mode fail closed. Relay, HTTP, preview, mirror-upload,
  media, telemetry, and other clients must use the selected route or remain
  offline/disabled; no silent direct fallback.
- Replace local pre-resolution on protected requests with proxy-aware name
  resolution. `.onion`/`.i2p` names must not require public DNS, and SSRF
  checks must remain effective at the actual dial/redirect boundary.
- Disable direct WebRTC for hidden-IP operation until a separately verified
  path exists. TURN-only candidates are not sufficient by themselves: TURN
  sees the source address and is not automatically reached through Tor/I2P.
- Define stream/session isolation for identified and anonymous personas.
  Avoid per-want I2P session churn; a stable anonymous transport destination
  can itself correlate requests and that limitation must be visible.
- State browser and mobile guarantees separately. Browser WASM requires an
  audited helper/gateway and must not inherit native claims implicitly.
- Keep TLS/endpoint authentication requirements clear for clearnet access
  through exits/outproxies.

## Acceptance

- Forced Tor/I2P failure produces no direct relay, DNS, HTTP, preview, media,
  STUN/TURN, or WebRTC connection in the protected test configuration.
- Onion/eepsite and clearnet-via-proxy cases have explicit support/failure
  behavior and no local hidden-service DNS lookup.
- The supported-platform matrix identifies native, Android, and browser
  behavior without overstating any of them.
- Documentation distinguishes source-IP protection from public-pseudonym,
  query, timing, and global-adversary anonymity.
