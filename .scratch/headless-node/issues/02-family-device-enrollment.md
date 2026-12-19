# 02: Family device enrollment and revocation

Status: resolved

Implemented `backend/pkg/v3/family`: independently keyed device proofs,
master-signed versioned rosters, replay-safe application, one-active-family-per-
device, revocation with retained history, and resource-kind verification.
`backend/cmd/hyffamily` moves proof/roster JSON without secrets in argv.

ADR 0057 registers kinds 11007 and 21011 and the social/resource boundary.

Verified: forged claims rejected, social posts cannot receive service proof,
revocation blocks new service, replay cannot restore membership, second devices
do not duplicate membership, cross-family activity is refused, and the CLI
proof -> enroll -> verify -> revoke flow passes.
