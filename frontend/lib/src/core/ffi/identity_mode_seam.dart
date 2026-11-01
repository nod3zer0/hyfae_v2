// The NIP-07 seam (ADR 0027): what this browser can reach for, and the ask
// that keeps it from reaching for it uninvited. The real bodies live in
// identity_mode_web.dart (the js_interop calls into hyfaeWorkerBridge) and
// identity_mode_none.dart (native/test tier: never available, nothing to
// hold). Do not import the implementations directly — this file is the
// conditional import, the engine_factory pattern.
//
// What used to live here, `readIdentityMode`/`writeIdentityMode`, is gone:
// auth-login ticket 03 moved the choice of which key opens a browser onto the
// account gate, where it is one boot input among the others (BootRequest's
// extensionAccount), and the persisted mode became a record the web glue writes
// after a boot that succeeded rather than a setting somebody flips for whichever
// launch comes next. There is nothing left for the app to read or write.
import 'identity_mode_none.dart'
    if (dart.library.js_interop) 'identity_mode_web.dart' as impl;

/// Whether a NIP-07 provider (nos2x et al.) is present on this page.
///
/// The gate's input for whether to offer the extension's key as a way in at all
/// (auth-login ticket 03): false means the row is absent, not greyed out — a
/// disabled row can be explained, an enabled verb that cannot be honoured is a
/// lie. The gate reads it through `nip07AvailableProvider` rather than calling
/// this directly, so a widget test can hold either answer.
Future<bool> nip07Available() => impl.nip07Available();

/// Log out asks this browser to keep the gate shut until somebody answers it
/// (auth-login ticket 01). Nothing on the native tier needs asking — a
/// credential-less boot there already refuses with `locked`, which is what put
/// the gate on screen in the first place; the hole this closes is the web
/// tier's, where the stored identity used to answer the ask itself.
///
/// A variable holding the function rather than a function of its own, for the
/// reason `platformLanguageCode` in `locale_provider.dart` gives: the call site
/// is the thing a test has to be able to see, and the body below is a no-op on
/// the tier tests run on. Assign a recorder, restore the original afterwards.
Future<void> Function() holdSession = impl.holdSession;
