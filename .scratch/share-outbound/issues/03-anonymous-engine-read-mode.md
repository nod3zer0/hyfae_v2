# 03: Anonymous engine read mode

Status: resolved

A boot with `anonymous: true` generates a session-only signer, forces `:memory:`
storage, leaves account custody nil, and enforces an explicit public-read
operation allowlist. The browser bridge bypasses IndexedDB slots, sealed keys,
OPFS account handles, and resume state. The signer keeps public relay and media
requests signed; it does not authorize social writes.

Verified: native full FFI suite; anonymous tests under Node/wasm; supplied account
DSN remains unopened; post creation is rejected while public fetch and media get
remain available.
