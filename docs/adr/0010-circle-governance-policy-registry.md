# Circle governance via pluggable policy registry

A Circle's governance/module-set/relay/moderation/membership behavior is configured through a `CirclePolicy` registry (parallel to `KindRegistry`) that modules register implementations against, rather than a fixed settings struct; votes are on-chain events with deterministic, member-verifiable tallies that mutate a signed, versioned `CircleConfig`. This keeps the core from being touched every time a new governance style (`OwnerOnly`/`Majority`/`Quorum`/`WoTWeighted`) or policy type is added.
