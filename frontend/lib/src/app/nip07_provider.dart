import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/ffi/identity_mode_seam.dart';

/// Whether this browser can sign through a NIP-07 extension at all, for the
/// account gate's fourth way in (auth-login ticket 03).
///
/// Provider-shaped rather than awaited inside the gate for the same two reasons
/// `accountSlotsProvider` gives: a widget test can pin either answer with an
/// override instead of standing up a browser, and the reading stays one place
/// when a second surface ever needs it.
///
/// autoDispose because "is the extension here" is a question about the page that
/// is loaded right now: installing one means reloading, and the gate that mounts
/// after that reload should ask again rather than serve the answer the previous
/// page gave.
///
/// Nothing renders this while it is still loading. A row that appeared a frame
/// late costs nothing, and a row that appeared and then had to be taken away
/// would be a promise about a key this browser turned out not to reach.
final nip07AvailableProvider = FutureProvider.autoDispose<bool>((Ref ref) {
  return nip07Available();
});
