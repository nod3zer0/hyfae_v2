# Ports & adapters (hexagonal) core for three deployment targets

`Store`, `Transport`, `BlobProvider`, `Signer`, and `Sealer` are defined as interfaces at the core; adapters (badger/IndexedDB, Yggdrasil/WebRTC, sqlc-over-`database/sql`) are swapped per deployment profile (headless relay / library / browser). sqlc's driver-agnostic `database/sql` survives the native/browser storage swap better than an ORM; hexagonal boundaries are the only way one core serves three deployment shapes without target-specific forks.

**Considered options**: GORM — rejected, it ties the core to a specific ORM and is harder to run against IndexedDB in-browser.
