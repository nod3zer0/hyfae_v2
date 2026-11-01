import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/ffi/account_store_seam.dart';

/// Whether this browser could keep the reader signed in at all, for the account
/// gate's checkbox beside the passphrase (ADR 0044).
///
/// Provider-shaped for the reason `nip07AvailableProvider` gives one file over: a
/// widget test can pin either answer with an override instead of standing up a
/// browser. Unlike that one it is not a Future, because the question is answered
/// by looking at two globals rather than by asking a third program anything.
///
/// False on the tier every widget test runs on, which is the whole reason the
/// gate's checkbox is absent in a test by default: an offer with nobody behind
/// it is the lie this rule exists to stop, and a test that wants the box has to
/// say so out loud.
final keepSignedInProvider = Provider<bool>((Ref ref) => canKeepSignedIn());
