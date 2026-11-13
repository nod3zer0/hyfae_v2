import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../profile/profile_screen.dart';
import '../tag_people_provider.dart';

/// The people section atop a tag feed (people-discovery ticket 01):
/// peers observed active in the tag, most active first, tapping one
/// opens their profile. The settled surface decision — a cold tag with
/// a visible community converts "dead tag" into "follow these people".
///
/// Quiet by design on loading and error: a people row that flashes or
/// shows a broken state is worse than one that arrives, and the
/// honest empty state below is content, not an error. The empty text
/// is the grilling's own line — no one is fabricated from thin
/// evidence, and widening the read is the actual next step.
class TagPeopleHeader extends ConsumerWidget {
  const TagPeopleHeader({super.key, required this.tag});

  final String tag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final people = ref.watch(tagPeopleProvider(tag));
    return people.when(
      data: (tagPeople) {
        if (tagPeople.people.isEmpty) {
          return Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space2),
            child: Text(
              AppLocalizations.of(context).feedTagPeopleEmpty,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          );
        }
        return SizedBox(
          height: 84,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.all(HyfaeTokens.space2),
            itemCount: tagPeople.people.length,
            separatorBuilder: (_, _) => const SizedBox(width: 12),
            itemBuilder: (context, i) {
              final person = tagPeople.people[i];
              return _PersonChip(person: person);
            },
          ),
        );
      },
      // Quiet halves: the section arrives or it does not; neither the
      // spinner nor an error row earns a cold tag's attention.
      loading: () => const SizedBox.shrink(),
      error: (_, _) => const SizedBox.shrink(),
    );
  }
}

class _PersonChip extends StatelessWidget {
  const _PersonChip({required this.person});

  final ActivePerson person;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(24),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ProfileScreen(authorPubkey: person.pubkey),
        ),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          AvatarWidget(url: person.avatarUrl, name: person.name, radius: 20),
          const SizedBox(height: 4),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 72),
            child: Text(
              person.name ?? person.pubkey,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.caption,
            ),
          ),
        ],
      ),
    );
  }
}
