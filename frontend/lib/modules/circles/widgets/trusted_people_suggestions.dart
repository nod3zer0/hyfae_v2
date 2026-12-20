import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/copyable_error_text.dart';
import '../../search/search_screen.dart';
import '../circle_providers.dart';

/// Ranked invitation candidates from the viewer's multi-tag trust union.
/// Selecting a person only adds an invite draft; it never adds a member.
class TrustedPeopleSuggestions extends ConsumerWidget {
  const TrustedPeopleSuggestions({
    super.key,
    required this.tags,
    required this.minimumTrust,
    required this.onSelected,
    this.selectedPubkeys = const {},
  });

  final List<String> tags;
  final double minimumTrust;
  final ValueChanged<PersonHit> onSelected;
  final Set<String> selectedPubkeys;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (tags.isEmpty) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    final candidates = ref.watch(
      trustedCandidatesProvider(
        TrustedPeopleQuery(tags: tags, minimumTrust: minimumTrust),
      ),
    );
    return candidates.when(
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (error, _) => CopyableErrorText(error.toString()),
      data: (rows) {
        final visible = rows
            .where((row) => !selectedPubkeys.contains(row.person.pubkey))
            .take(10)
            .toList(growable: false);
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(l10n.circlesTrustSuggestions, style: HyfaeText.label),
            if (visible.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(
                  vertical: HyfaeTokens.space2,
                ),
                child: Text(
                  l10n.circlesTrustNoSuggestions,
                  style: HyfaeText.caption,
                ),
              )
            else
              for (final row in visible)
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: AvatarWidget(
                    radius: 14,
                    url: row.person.avatarUrl,
                    authorPubkey: row.person.pubkey,
                    name: row.person.name,
                  ),
                  title: Text(
                    row.person.name?.isNotEmpty == true
                        ? row.person.name!
                        : npub.shortPubkey(row.person.pubkey),
                  ),
                  subtitle: Text(
                    l10n.circlesTrustPercent((row.trust * 100).round()),
                  ),
                  trailing: IconButton(
                    tooltip: l10n.circlesAddPerson,
                    onPressed: () => onSelected(
                      PersonHit(
                        pubkey: row.person.pubkey,
                        name: row.person.name ?? '',
                        avatarUrl: row.person.avatarUrl ?? '',
                        trust: row.trust,
                      ),
                    ),
                    icon: const Icon(Icons.person_add_alt_outlined),
                  ),
                ),
          ],
        );
      },
    );
  }
}
