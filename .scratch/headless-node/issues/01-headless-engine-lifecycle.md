# 01: Reusable headless engine composition and lifecycle

Status: implementing

Use the existing `cmd/hyfae_ffi` composition root through its normal executable
entry point rather than duplicating the network lifecycle. `hyfaed` verifies the
family roster before serving, disables social-authoring operations, and needs no
inbound listener, public IP, domain, or TLS certificate.

Acceptance: independent device identity persists across restarts; missing,
revoked, malformed, or wrong-family rosters refuse service; relay/media resource
workers start and stop cleanly; social post/DM/rating operations are refused;
export and shutdown leave no background workers running.
