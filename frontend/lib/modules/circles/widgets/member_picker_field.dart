import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../modules/search/search_screen.dart';
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/person_mention_picker.dart';
import '../../../shared/widgets/person_mentions_bar.dart';

/// Search-and-chips member editor shared by every circle roster surface.
/// Selection comes from the app's people search, never a manual key field.
class MemberPickerField extends ConsumerStatefulWidget {
  const MemberPickerField({
    super.key,
    required this.controller,
    this.maxMembers,
    this.onChanged,
  });

  final PersonMentionsController controller;
  final int? maxMembers;
  final VoidCallback? onChanged;

  @override
  ConsumerState<MemberPickerField> createState() => _MemberPickerFieldState();
}

class _MemberPickerFieldState extends ConsumerState<MemberPickerField> {
  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_changed);
  }

  @override
  void didUpdateWidget(covariant MemberPickerField oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.controller != widget.controller) {
      oldWidget.controller.removeListener(_changed);
      widget.controller.addListener(_changed);
    }
  }

  @override
  void dispose() {
    widget.controller.removeListener(_changed);
    super.dispose();
  }

  void _changed() {
    if (mounted) {
      setState(() {});
      widget.onChanged?.call();
    }
  }

  Future<void> _pick() async {
    final person = await PersonMentionPicker.show(context);
    if (!mounted || person == null) return;
    final max = widget.maxMembers;
    if (max != null && widget.controller.pubkeys.length >= max) return;
    widget.controller.add(person);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final full =
        widget.maxMembers != null &&
        widget.controller.pubkeys.length >= widget.maxMembers!;
    return Wrap(
      spacing: HyfaeTokens.space2,
      runSpacing: HyfaeTokens.space1,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        for (final person in widget.controller.people)
          _MemberChip(
            person: person,
            onDeleted: () => widget.controller.remove(person.pubkey),
          ),
        OutlinedButton.icon(
          onPressed: full ? null : _pick,
          icon: const Icon(Icons.person_search_outlined),
          label: Text(l10n.circlesAddPerson),
        ),
      ],
    );
  }
}

class _MemberChip extends ConsumerWidget {
  const _MemberChip({required this.person, required this.onDeleted});

  final PersonHit person;
  final VoidCallback onDeleted;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final profile = ref.watch(avatarAwareAuthorProvider(person.pubkey));
    final name = profile.name ?? person.name;
    return Chip(
      avatar: AvatarWidget(
        url: profile.avatarUrl ?? person.avatarUrl,
        avatarCid: profile.avatarCid,
        avatarSha256: profile.avatarSha256,
        authorPubkey: person.pubkey,
        radius: 12,
        name: name,
      ),
      label: Text(
        name.isEmpty ? npub.shortPubkey(person.pubkey) : name,
        style: HyfaeText.label,
      ),
      deleteIcon: const Icon(Icons.close, size: 16),
      onDeleted: onDeleted,
    );
  }
}
