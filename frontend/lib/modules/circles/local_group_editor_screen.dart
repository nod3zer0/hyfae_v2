import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/search/search_screen.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'widgets/member_picker_field.dart';

/// Local contact-group editor. Membership is selected through the app's
/// people search; raw pubkeys are only an import/backup representation.
class LocalGroupEditorScreen extends ConsumerStatefulWidget {
  const LocalGroupEditorScreen({super.key, this.group});

  final LocalGroup? group;

  @override
  ConsumerState<LocalGroupEditorScreen> createState() =>
      _LocalGroupEditorScreenState();
}

class _LocalGroupEditorScreenState
    extends ConsumerState<LocalGroupEditorScreen> {
  final _name = TextEditingController();
  final _members = PersonMentionsController();
  final _trustTag = TextEditingController();
  double _minimumTrust = 0.5;
  String _outboundSharing = 'disabled';
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final group = widget.group;
    if (group != null) {
      _name.text = group.name;
      _trustTag.text = group.trustTag;
      _minimumTrust = group.minimumTrust;
      _outboundSharing = group.outboundSharing;
      for (final pubkey in group.members) {
        _members.add(PersonHit(pubkey: pubkey, name: '', avatarUrl: ''));
      }
    }
  }

  @override
  void dispose() {
    _name.dispose();
    _members.dispose();
    _trustTag.dispose();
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
      _saving = true;
      _error = null;
    });
    try {
      final recordId =
          widget.group?.recordId ??
          DateTime.now().microsecondsSinceEpoch.toRadixString(36);
      await ref
          .read(circleServiceProvider)
          .upsertLocalGroup(
            recordId: recordId,
            name: name,
            members: _members.pubkeys,
            trustTag: _trustTag.text.trim().replaceFirst(RegExp(r'^#'), ''),
            minimumTrust: _minimumTrust,
            outboundSharing: _outboundSharing,
            revision: widget.group?.revision,
          );
      ref.invalidate(localGroupsProvider);
      ref.invalidate(localGroupConflictsProvider);
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Future<void> _delete() async {
    final l10n = AppLocalizations.of(context);
    final group = widget.group;
    if (group == null) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.circlesDeleteConfirmTitle),
        content: Text(l10n.circlesDeleteConfirmBody),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.commonCancel),
          ),
          TextButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(
              l10n.circlesDelete,
              style: const TextStyle(color: HyfaeTokens.red),
            ),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    setState(() => _saving = true);
    try {
      await ref
          .read(circleServiceProvider)
          .deleteLocalGroup(recordId: group.recordId);
      ref.invalidate(localGroupsProvider);
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final editing = widget.group != null;
    return Scaffold(
      appBar: AppBar(
        title: Text(editing ? _name.text.trim() : l10n.circlesCreateLocal),
      ),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          TextField(
            controller: _name,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(labelText: l10n.circlesNameLabel),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Text(l10n.circlesMembersLabel, style: HyfaeText.label),
          const SizedBox(height: HyfaeTokens.space2),
          MemberPickerField(controller: _members),
          const SizedBox(height: HyfaeTokens.space4),
          TextField(
            controller: _trustTag,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(
              labelText: l10n.circlesTrustTagLabel,
              hintText: l10n.circlesTrustTagHint,
            ),
          ),
          if (_trustTag.text.trim().isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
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
          ],
          const SizedBox(height: HyfaeTokens.space4),
          DropdownButtonFormField<String>(
            initialValue: _outboundSharing,
            decoration: InputDecoration(labelText: l10n.circlesOutboundTitle),
            items: [
              DropdownMenuItem(
                value: 'disabled',
                child: Text(l10n.circlesOutboundDisabled),
              ),
              DropdownMenuItem(
                value: 'circles',
                child: Text(l10n.circlesOutboundCircles),
              ),
              DropdownMenuItem(
                value: 'public',
                child: Text(l10n.circlesOutboundPublic),
              ),
            ],
            onChanged: (value) {
              if (value != null) {
                setState(() => _outboundSharing = value);
              }
            },
          ),
          const SizedBox(height: HyfaeTokens.space4),
          if (_error != null) ...[
            CopyableErrorText(_error!),
            const SizedBox(height: HyfaeTokens.space3),
          ],
          FilledButton.icon(
            onPressed: _saving ? null : _submit,
            icon: const Icon(Icons.save_outlined),
            label: Text(l10n.circlesSave),
          ),
          if (editing)
            TextButton.icon(
              onPressed: _saving ? null : _delete,
              icon: const Icon(Icons.delete_outline, color: HyfaeTokens.red),
              label: Text(
                l10n.circlesDelete,
                style: const TextStyle(color: HyfaeTokens.red),
              ),
            ),
        ],
      ),
    );
  }
}
