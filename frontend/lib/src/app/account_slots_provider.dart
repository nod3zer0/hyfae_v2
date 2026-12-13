import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/ffi/account_store_seam.dart';

/// The accounts this device holds, for the locked gate's picker
/// (multi-account ticket 04).
///
/// Provider-shaped rather than read once inside the gate for two testable
/// reasons: a widget test can pin the list with an override instead of
/// standing up the tier's real storage, and a `no-such-account` refusal (the
/// gate was handed a stale name) can re-ask by invalidating what the picker
/// already built.
///
/// autoDispose because the list answers "who is on this device", and that
/// question has a new answer after every boot that creates or adopts an
/// account: a plain provider would still be holding yesterday's answer when
/// the gate next mounts after logging out of an account it created this
/// session.
final accountSlotsProvider = FutureProvider.autoDispose<List<AccountSlot>>((
  Ref ref,
) {
  return listAccountSlots();
});

/// Whether the most recent deletion failed before the account left the list.
/// Kept beside the picker data so active-account deletion can report the
/// outcome after the app has returned to the locked gate.
class AccountDeletionFailed extends Notifier<bool> {
  @override
  bool build() => false;

  void setFailed(bool value) => state = value;
}

final accountDeletionFailedProvider =
    NotifierProvider<AccountDeletionFailed, bool>(AccountDeletionFailed.new);
