import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Whether this device has dismissed the inline first-run guide.
///
/// Three answers, not two: the stored flag is read asynchronously, and a
/// `bool` whose default is `false` would briefly show the card to returning
/// readers. The feed hides the card while the answer is null but never blocks
/// app startup on it.
///
/// Device-local like the other markers here: whether THIS handset has had the
/// explanation is a fact about the handset, not about the account, so restoring
/// an identity onto a new device legitimately shows the card again.
final NotifierProvider<FirstRunTourController, bool?> firstRunTourProvider =
    NotifierProvider<FirstRunTourController, bool?>(FirstRunTourController.new);

class FirstRunTourController extends Notifier<bool?> {
  static const String _storageKey = 'first_run_tour_done';

  /// How many answers have been given by hand, checked against when the pending
  /// read started - the race guard every preference provider here carries (a
  /// read landing after the reader dismissed the card must not put it back).
  int _answers = 0;

  /// The read kicked off by the most recent [build]; only a test awaits it.
  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  bool? build() {
    pendingLoad = _load();
    return null;
  }

  Future<void> _load() async {
    final int answersAtStart = _answers;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (answersAtStart != _answers) return;
      state = prefs.getBool(_storageKey) ?? false;
    } on Exception catch (e) {
      // A store that will not answer is read as "not dismissed": the card may
      // repeat on a later visit, but it never prevents the app from opening.
      debugPrint('first-run guide flag load failed: $e');
      if (answersAtStart != _answers) return;
      state = false;
    }
  }

  /// Records the reader's answer to the inline card. Dismissal and completed
  /// topic selection share one flag so neither path brings the card back.
  Future<void> markSeen() async {
    _answers++;
    state = true;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setBool(_storageKey, true);
    } on Exception catch (e) {
      // The in-memory answer stands for this run; only the restart memory is
      // lost, which costs one repeated card and no blocked navigation.
      debugPrint('first-run guide flag persist failed: $e');
    }
  }
}
