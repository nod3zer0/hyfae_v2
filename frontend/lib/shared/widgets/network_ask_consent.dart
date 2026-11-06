import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';

/// Device-local authorization for explicit actions that publish a want-list.
///
/// Null means the preference is still loading, not that the reader consented.
/// Only an affirmative answer is persisted: cancelling publishes nothing and
/// the next explicit action asks again rather than treating an earlier refusal
/// as either consent or a permanent refusal.
final networkAskConsentProvider =
    NotifierProvider<NetworkAskConsentController, bool?>(
      NetworkAskConsentController.new,
    );

class NetworkAskConsentController extends Notifier<bool?> {
  static const String _storageKey = 'network_ask_consent_given';

  int _answers = 0;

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
      // A preference-store failure must not silently authorize a public query.
      debugPrint('network-ask consent load failed: $e');
      if (answersAtStart != _answers) return;
      state = false;
    }
  }

  void accept() {
    _answers++;
    state = true;
    _persist();
  }

  Future<void> _persist() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setBool(_storageKey, true);
    } on Exception catch (e) {
      // The in-memory answer remains valid for this run. A failed write only
      // means the reader is asked once more after a restart.
      debugPrint('network-ask consent persist failed: $e');
    }
  }
}

/// Confirms an explicit, user-initiated network ask before its caller changes
/// loading state or publishes anything. A stored affirmative answer skips the
/// dialog. Every other answer, including dismissal and pref-load failure,
/// returns false without authorizing the action.
Future<bool> confirmNetworkAsk(BuildContext context, WidgetRef ref) async {
  final NetworkAskConsentController controller = ref.read(
    networkAskConsentProvider.notifier,
  );
  await controller.pendingLoad;
  if (!context.mounted) return false;
  if (ref.read(networkAskConsentProvider) == true) return true;

  final AppLocalizations l10n = AppLocalizations.of(context);
  final bool accepted =
      await showDialog<bool>(
        context: context,
        builder: (BuildContext dialogContext) => AlertDialog(
          backgroundColor: HyfaeTokens.surfaceHigh,
          icon: const Icon(Icons.public, color: HyfaeTokens.accent),
          title: Text(l10n.networkAskConsentTitle),
          content: Text(l10n.networkAskConsentBody),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: Text(l10n.networkAskConsentNo),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: Text(l10n.networkAskConsentYes),
            ),
          ],
        ),
      ) ??
      false;
  if (!accepted) return false;
  controller.accept();
  return true;
}
