import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../src/core/identity/identity_provider.dart';
import '../theme/app_theme.dart';

/// The independent kinds of explicit actions that publish a want-list.
enum NetworkAskAction { shelf, comments, search, wiki, tag }

/// One in-memory grant, bound to both the signed-in identity and action type.
@immutable
class NetworkAskConsentGrant {
  const NetworkAskConsentGrant({
    required this.identityPubkey,
    required this.action,
  });

  final String identityPubkey;
  final NetworkAskAction action;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is NetworkAskConsentGrant &&
          identityPubkey == other.identityPubkey &&
          action == other.action;

  @override
  int get hashCode => Object.hash(identityPubkey, action);
}

/// Session-local authorization for explicit actions that publish a want-list.
///
/// The state deliberately has no persistence or asynchronous load. A new app
/// process starts empty, and the legacy network_ask_consent_given preference is
/// never imported as consent. Cancelling stores no refusal or approval.
final networkAskConsentProvider =
    NotifierProvider<NetworkAskConsentController, Set<NetworkAskConsentGrant>>(
      NetworkAskConsentController.new,
    );

class NetworkAskConsentController
    extends Notifier<Set<NetworkAskConsentGrant>> {
  @override
  Set<NetworkAskConsentGrant> build() => const <NetworkAskConsentGrant>{};

  bool isGranted({
    required String identityPubkey,
    required NetworkAskAction action,
  }) {
    if (identityPubkey.trim().isEmpty) return false;
    return state.contains(
      NetworkAskConsentGrant(identityPubkey: identityPubkey, action: action),
    );
  }

  void accept({
    required String identityPubkey,
    required NetworkAskAction action,
  }) {
    if (identityPubkey.trim().isEmpty) return;
    final NetworkAskConsentGrant grant = NetworkAskConsentGrant(
      identityPubkey: identityPubkey,
      action: action,
    );
    if (state.contains(grant)) return;
    state = Set<NetworkAskConsentGrant>.unmodifiable(<NetworkAskConsentGrant>{
      ...state,
      grant,
    });
  }
}

Future<String?> _signedInIdentityPubkey(WidgetRef ref) async {
  try {
    final Map<String, dynamic> identity = await ref.read(
      identityProvider.future,
    );
    final Object? pubkey = identity['pubkey'];
    if (pubkey is! String || pubkey.trim().isEmpty) return null;
    return pubkey;
  } on Exception catch (error) {
    // An unknown identity must never inherit another account's authorization.
    debugPrint('network-ask consent identity resolution failed: $error');
    return null;
  }
}

/// Confirms an explicit, user-initiated network ask before its caller changes
/// loading state or publishes anything. Approval skips later dialogs only for
/// the same action type, signed-in identity, and app session. Every other
/// answer, including dismissal and identity resolution failure, returns false.
///
/// [action] defaults to Shelf so the existing two-argument Shelf call remains
/// source-compatible. Other callers name their action explicitly.
Future<bool> confirmNetworkAsk(
  BuildContext context,
  WidgetRef ref, {
  NetworkAskAction action = NetworkAskAction.shelf,
}) async {
  final NetworkAskConsentController controller = ref.read(
    networkAskConsentProvider.notifier,
  );
  final String? identityPubkey = await _signedInIdentityPubkey(ref);
  if (!context.mounted || identityPubkey == null) return false;
  if (controller.isGranted(identityPubkey: identityPubkey, action: action)) {
    return true;
  }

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
  if (!accepted || !context.mounted) return false;

  // Approval belongs to the identity that opened the dialog. If the account
  // changed while it was open, discard that answer rather than letting the new
  // account publish under the old account's consent.
  final String? confirmedIdentityPubkey = await _signedInIdentityPubkey(ref);
  if (!context.mounted || confirmedIdentityPubkey != identityPubkey) {
    return false;
  }
  controller.accept(identityPubkey: identityPubkey, action: action);
  return true;
}
