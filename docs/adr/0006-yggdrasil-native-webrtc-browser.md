# Yggdrasil for native transport, WebRTC/libp2p+gateway for browser

Native-tier nodes use Yggdrasil (self-certifying IPv6 overlay, no hole-punch dependency); browser-tier nodes use WebRTC/libp2p and reach the mesh via a native node acting as a gateway (proxying, NIP-46-style delegation). Yggdrasil validated as more NAT-reliable than libp2p's hole-punching (~70-80% success, fails on symmetric NAT) for native, but browsers can't open TUN/raw sockets so can't join Yggdrasil directly.

**Considered options**: libp2p-only — rejected for the native tier due to worse NAT traversal.
