import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import 'circle_providers.dart';
import 'widgets/member_picker_field.dart';

/// Shared-circle creation: name, searched members, and the optional
/// encrypted public mailbox. Founding members receive an epoch-0 key.
class CircleCreateScreen extends ConsumerStatefulWidget {
  const CircleCreateScreen({super.key});

  @override
  ConsumerState<CircleCreateScreen> createState() => _CircleCreateScreenState();
}

class _CircleCreateScreenState extends ConsumerState<CircleCreateScreen> {
  final _name = TextEditingController();
  final _members = PersonMentionsController();
  bool _publicMailbox = false;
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
            members: _members.pubkeys,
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
          Text(l10n.circlesMembersLabel, style: HyfaeText.label),
          const SizedBox(height: HyfaeTokens.space2),
          MemberPickerField(controller: _members),
          const SizedBox(height: HyfaeTokens.space3),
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
