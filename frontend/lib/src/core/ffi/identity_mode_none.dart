// The NIP-07 seam's native/test body (ADR 0027): window.nostr does not exist
// off the browser, so the extension's key is never offered and there is never a
// browser to ask to stay closed. This is also the tier every widget test runs
// on, which is why the gate's extension row is absent by default there and a
// test that wants it has to override the provider that reads this.
library;

Future<bool> nip07Available() async => false;

// Nothing to hold (auth-login ticket 01): there is no browser behind this
// tier's engine, and the log out that already works here works because the
// next credential-less boot is refused by the key store, not because anything
// remembered the ask.
Future<void> holdSession() async {}
