# 01: Reusable headless engine composition and lifecycle

Status: resolved

`hyfaed` runs through the existing `cmd/hyfae_ffi` composition root with no
duplicate network lifecycle. Roster verification precedes storage open; revoked,
malformed, and wrong-device rosters are refused. The independently sealed device
persists across restart. Social writes and non-family follows are rejected;
relay/media/retention resource operations remain. The node follows the family,
installs an uncapped exact-person retention scope, and subscribes to its content.

Verified by lifecycle tests, full engine suite, vet, and a real binary
enrollment/configuration/export smoke.
