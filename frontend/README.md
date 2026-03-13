# hyfae frontend

Hyfae is a modular Flutter client inspired by mycology networks.

## Architecture goals

- FFI-only integration with Go backend (no sockets).
- Stream-first UI updates via backend event queue.
- Thin frontend: business logic lives in Go, Flutter is presentation layer.
- Modular feature surfaces: `stories`, `twitter`, `reddit`, `wiki`.

## Current structure

- `lib/src/app/` app bootstrap and shell.
- `lib/src/core/contracts/` request/event contracts.
- `lib/src/core/ffi/` loader, bindings, engine, and event bridge.
- `lib/src/module_host/` module registration model.
- `lib/src/modules/*/` module descriptors and actions.
- `native/include/hyfae_api.h` shared C ABI contract for Go <-> Dart.

## FFI contract (initial)

The frontend expects these symbols from the bundled Go library:

- `hy_init`
- `hy_send_json`
- `hy_poll_event_json`
- `hy_free_string`
- `hy_shutdown`

See `native/include/hyfae_api.h` for exact signatures.

## Next steps

1. Implement Go library that exports the ABI and module handlers.
2. Bundle platform-specific native binaries (`.so`, `.dylib`, `.dll`, `.xcframework`).
3. Expand module screens and map events to richer UI projections.
