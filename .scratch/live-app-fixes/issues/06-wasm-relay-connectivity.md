# 06: wasm build: no desktop posts, every wss dial fails

Status: open
Blocked by: none

## Question

Browser session logs `WebSocket connection to 'wss://...' failed` for every
relay (offchain.pub, nrl.ceskar.xyz, relay.nostr.net), and no desktop posts
arrive — yet discovery is NOT empty, so some read path works. Determine what
dialer the wasm tier uses (driver_js-era: js WebSocket), what's failing
(mixed content? relay rejecting non-nostr Origin? the gojs valueNew path?),
and whether it's environmental (relays down at that moment) or a real
browser-tier channel break.
