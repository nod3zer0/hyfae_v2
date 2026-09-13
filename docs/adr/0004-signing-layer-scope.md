# Signing layer: LocalSigner now, RemoteSigner deferred

`Signer` is the port; only `LocalSigner` (holds the private key directly) ships with the friendship slice. `RemoteSigner` (NIP-46-style delegation to another device) is deferred — it only matters for cross-device signing, which is bigger than the least-viable product needs, since testers are expected to run one device each. Building remote delegation now would solve a problem not yet in scope.

This deferral is deliberately consistent with deferring `DeviceLink` (cross-device delegation generally) in the P2P layer: both wait on the same trigger — multi-device becoming a real, near-term need rather than a future one.
