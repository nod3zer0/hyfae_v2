# Ticket 04 - HTTP media fetch hardening (security M3)

- scheme allowlist: http/https only
- reject loopback/private/link-local CIDR targets (SSRF)
- byte cap on the streamed body before hashing (128 MiB)

Status: implemented - plus the sim-tier HTTPSource.AllowPrivate opt-out
(loopback stand-in origins); tests in http_gate_test.go.
