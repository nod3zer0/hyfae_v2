# 02: Local signing

**What to build:** A signing port with one implementation for this effort — a local signer that holds a device's private key directly and can sign and verify events on request. Any module that needs to publish a signed event goes through this port rather than handling key material itself. Identity generation/bootstrap (creating a new keypair, or restoring one) produces a signer a module can be handed.

Remote signing (delegating to another device) is explicitly not built here — the port should be shaped so it could be added later without changing callers, but no second implementation is required for this ticket.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] A new identity can be generated, producing a usable local signer.
- [ ] An existing identity can be restored (from whatever recovery material the identity system already supports) and produces a signer bound to the same public key as before.
- [ ] A module is handed a signer through the module contract (ticket 01) rather than reaching into key storage directly.
- [ ] An event signed by the local signer verifies correctly against its own public key.
- [ ] The signing port's shape does not hardcode "the key is always local" into its callers — a second implementation could be added later without changing how a module asks to sign something.
