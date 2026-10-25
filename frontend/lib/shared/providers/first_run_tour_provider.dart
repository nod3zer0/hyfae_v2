import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Whether this device has been through the first-run tour (user-testing
/// ticket 06).
///
/// Three answers, not two, and the third one is the reason this provider exists:
/// the stored flag is read asynchronously, and a `bool` whose default is
/// `false` means every returning reader is shown the tour for the frames it
/// takes storage to answer. This provider therefore starts at `null` - "the
/// store has not answered yet" - and `app.dart` keeps the boot gate up while it
/// is null. Every other preference provider here can afford a wrong-for-one-
/// frame default because nothing it backs is a full-screen gate; this one is.
///
/// Device-local like the other markers here: whether THIS handset has had the
/// explanation is a fact about the handset, not about the account, so restoring
/// an identity onto a new device legitimately shows the tour again.
final NotifierProvider<FirstRunTourController, bool?> firstRunTourProvider =
    NotifierProvider<FirstRunTourController, bool?>(FirstRunTourController.new);

class FirstRunTourController extends Notifier<bool?> {
  static const String _storageKey = 'first_run_tour_done';

  /// How many answers have been given by hand, checked against when the pending
  /// read started - the race guard every preference provider here carries (a
  /// read landing after the reader finished the tour must not put it back).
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
      // A store that will not answer is read as "never shown", which is the
      // mild half of the mistake: the reader sees an explanation they have seen
      // before. The alternative - holding the boot gate open on a question
      // storage will not answer - strands them outside the app entirely.
      debugPrint('first-run tour flag load failed: $e');
      if (answersAtStart != _answers) return;
      state = false;
    }
  }

  /// Records that the tour is over, however it ended: finished, skipped, or
  /// closed by the last page's action. One flag for all three because the
  /// promise the tour makes is "we do not show this twice", and a skipped tour
  /// that came back tomorrow would break it just as well as a finished one.
  Future<void> markSeen() async {
    _answers++;
    state = true;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setBool(_storageKey, true);
    } on Exception catch (e) {
      // The in-memory answer stands for this run; only the restart memory is
      // lost, which costs a repeat of four screens and nothing else.
      debugPrint('first-run tour flag persist failed: $e');
    }
  }
}
