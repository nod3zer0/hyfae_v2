import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import 'connected_models.dart';

class ConnectedSection extends StatelessWidget {
  const ConnectedSection({
    super.key,
    required this.title,
    this.subtitle,
    this.onTap,
    required this.children,
  });
  final String title;
  final String? subtitle;
  final VoidCallback? onTap;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final padding = Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(child: Text(title, style: HyfaeText.heading)),
              if (onTap != null)
                Icon(
                  Icons.chevron_right,
                  color: HyfaeTokens.textSecondary,
                  size: 20,
                ),
            ],
          ),
          if (subtitle != null) ...[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              subtitle!,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ],
          ...children,
        ],
      ),
    );
    return SizedBox(
      width: double.infinity,
      child: Material(
        color: HyfaeTokens.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          side: BorderSide(color: HyfaeColors.border),
        ),
        child: onTap == null
            ? padding
            : InkWell(
                borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
                onTap: onTap,
                child: padding,
              ),
      ),
    );
  }
}

class ConnectedPersonName extends ConsumerWidget {
  const ConnectedPersonName({
    super.key,
    required this.person,
    this.showDistance = false,
  });
  final NetworkPerson person;
  final bool showDistance;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final profile = ref.watch(authorProfileProvider(person.pubkey));
    final l10n = AppLocalizations.of(context);
    final name = profile.hasName ? profile.name! : shortPubkey(person.pubkey);
    if (!showDistance) return Text(name, style: HyfaeText.bodySmall);
    return Text(
      '$name · ${l10n.networkContextDistance(person.distance)}',
      style: HyfaeText.bodySmall,
    );
  }
}

class ConnectedPersonKey extends ConsumerWidget {
  const ConnectedPersonKey({super.key, required this.pubkey});
  final String pubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) =>
      ConnectedPersonName(person: NetworkPerson(pubkey: pubkey, distance: 0));
}

void showConnectedError(BuildContext context, Object error) {
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(
      content: Text(
        AppLocalizations.of(context).connectedActionFailed(error.toString()),
      ),
      backgroundColor: HyfaeColors.red,
    ),
  );
}
