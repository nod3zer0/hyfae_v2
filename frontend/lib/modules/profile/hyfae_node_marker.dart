import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/theme/app_theme.dart';
import '../profile/profile_service.dart' show ProfileService;

/// Network-pooling ticket 10 (consumer 2): the profile's hyfae-node line.
/// A pubkey with a published kind-11004 capabilities document is a hyfae
/// node — this marks it, and names the protocols it speaks. The document
/// is the marker's whole truth: a pubkey that never published stays a
/// stock nostr client and renders nothing.
class HyfaeNodeMarker extends ConsumerWidget {
  const HyfaeNodeMarker({super.key, required this.authorPubkey});

  /// The key being looked at, hex.
  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return FutureBuilder<Profile>(
      future: ProfileService.get(
        engine: ref.read(engineProvider),
        pubkey: authorPubkey,
      ),
      builder: (context, snapshot) {
        final caps = snapshot.data?.capabilities;
        if (caps == null || caps.isEmpty) {
          return const SizedBox.shrink();
        }
        return Padding(
          padding: const EdgeInsets.symmetric(horizontal: HyfaeTokens.space4),
          child: Semantics(
            label: l10n.profileHyfaeNode,
            child: Row(
              children: <Widget>[
                const Icon(Icons.hub_outlined,
                    size: 16, color: HyfaeColors.accent),
                const SizedBox(width: HyfaeTokens.space2),
                Text(l10n.profileHyfaeNode, style: HyfaeText.bodySmall),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    caps.join(', '),
                    style: HyfaeText.bodySmall
                        .copyWith(color: HyfaeColors.textMuted),
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}
