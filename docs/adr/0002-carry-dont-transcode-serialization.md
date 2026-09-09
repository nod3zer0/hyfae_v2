# Carry-don't-transcode serialization

JSON remains canonical for anything touching Nostr relays (NIP-01 requires canonical JSON for signatures); protobuf is used only for local/P2P transport, and existing signed Nostr events are wrapped verbatim in proto frames rather than re-serialized. Re-serializing a signed event risks invalidating its signature; wrapping keeps wire format and transport envelope independent.
