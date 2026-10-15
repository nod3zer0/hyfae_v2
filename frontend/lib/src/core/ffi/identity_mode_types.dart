// Shared shape of the identity-mode seam's implementations
// (identity_mode_seam.dart's conditional import selects between them).

/// The identity mode values (ADR 0027): "local" is the mnemonic (or
/// DataDir-file) identity, "extension" is the NIP-07 browser-extension
/// identity (window.nostr on the wasm tier).
library;

const String identityModeLocal = 'local';
const String identityModeExtension = 'extension';
