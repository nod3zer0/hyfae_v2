import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../shared/widgets/tag_selection_field.dart';
import 'circle_providers.dart';
import 'circle_models.dart';
import 'widgets/member_picker_field.dart';
import 'widgets/trusted_people_suggestions.dart';

/// Shared-circle creation: visibility, invited roles, optional trust-assisted
/// discovery, and the private encrypted mailbox. Initial contacts are invited,
/// never silently added.
class CircleCreateScreen extends ConsumerStatefulWidget {
  const CircleCreateScreen({super.key});

  @override
  ConsumerState<CircleCreateScreen> createState() => _CircleCreateScreenState();
}

class _CircleCreateScreenState extends ConsumerState<CircleCreateScreen> {
  final _name = TextEditingController();
  final _members = PersonMentionsController();
  String _visibility = 'private';
  String _inviteRole = 'writer';
  final List<String> _trustTags = [];
  double _minimumTrust = 0.5;
  bool _publicMailbox = true;
  bool _creating = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    _members.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final l10n = AppLocalizations.of(context);
    final name = _name.text.trim();
    if (name.isEmpty) {
      setState(() => _error = l10n.circlesNameLabel);
      return;
    }
    setState(() {
      _creating = true;
      _error = null;
    });
    try {
      await ref
          .read(circleServiceProvider)
          .create(
            name: name,
            visibility: _visibility,
            invites: [
              for (final pubkey in _members.pubkeys)
                MemberGrant(pubkey: pubkey, role: _inviteRole),
            ],
            publicMailbox: _publicMailbox,
          );
      ref.invalidate(circlesProvider);
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _creating = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.circlesCreateTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          TextField(
            controller: _name,
            decoration: InputDecoration(labelText: l10n.circlesNameLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          DropdownButtonFormField<String>(
            initialValue: _visibility,
            decoration: InputDecoration(labelText: l10n.circlesVisibilityLabel),
            items: [
              DropdownMenuItem(
                value: 'private',
                child: Text(l10n.circlesVisibilityPrivate),
              ),
              DropdownMenuItem(
                value: 'public',
                child: Text(l10n.circlesVisibilityPublic),
              ),
            ],
            onChanged: (value) {
              if (value != null) setState(() => _visibility = value);
            },
          ),
          const SizedBox(height: HyfaeTokens.space3),
          DropdownButtonFormField<String>(
            initialValue: _inviteRole,
            decoration: InputDecoration(labelText: l10n.circlesInviteRole),
            items: [
              DropdownMenuItem(
                value: 'reader',
                child: Text(l10n.circlesRoleReader),
              ),
              DropdownMenuItem(
                value: 'writer',
                child: Text(l10n.circlesRoleWriter),
              ),
              DropdownMenuItem(
                value: 'manager',
                child: Text(l10n.circlesRoleManager),
              ),
            ],
            onChanged: (value) {
              if (value != null) setState(() => _inviteRole = value);
            },
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Text(l10n.circlesMembersLabel, style: HyfaeText.label),
          const SizedBox(height: HyfaeTokens.space2),
          MemberPickerField(controller: _members),
          const SizedBox(height: HyfaeTokens.space3),
          TagSelectionField(
            selectedTags: _trustTags,
            onChanged: (tags) => setState(() {
              _trustTags
                ..clear()
                ..addAll(tags);
            }),
            addButtonLabel: l10n.composeAddTagsButton,
            searchHint: l10n.composeTagSearchHint,
          ),
          if (_trustTags.isNotEmpty) ...[
            Text(
              l10n.circlesTrustThreshold((_minimumTrust * 100).round()),
              style: HyfaeText.bodySmall,
            ),
            Slider(
              value: _minimumTrust,
              min: 0.05,
              max: 1,
              divisions: 19,
              onChanged: (value) => setState(() => _minimumTrust = value),
            ),
            TrustedPeopleSuggestions(
              tags: _trustTags,
              minimumTrust: _minimumTrust,
              selectedPubkeys: _members.pubkeys.toSet(),
              onSelected: (person) => setState(() => _members.add(person)),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space3),
          if (_visibility == 'private')
            CheckboxListTile(
              contentPadding: EdgeInsets.zero,
              value: _publicMailbox,
              onChanged: (value) =>
                  setState(() => _publicMailbox = value ?? false),
              title: Text(l10n.circlesPublicMailboxLabel),
              subtitle: Text(
                l10n.circlesPublicMailboxHint,
                style: HyfaeText.bodySmall,
              ),
            ),
          const SizedBox(height: HyfaeTokens.space3),
          if (_error != null) ...[
            CopyableErrorText(_error!),
            const SizedBox(height: HyfaeTokens.space3),
          ],
          FilledButton.icon(
            onPressed: _creating ? null : _submit,
            icon: const Icon(Icons.group_add),
            label: Text(l10n.circlesCreateAction),
          ),
        ],
      ),
    );
  }
}
