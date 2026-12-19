import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'circle_models.dart';
import 'circle_providers.dart';

/// The local group editor: a name and a member-key textarea, one
/// 64-hex pubkey per line. Deliberately a simple editor — the member
/// set of a local group is a handful of pasted keys, and the honesty
/// the surface owes is in the validation, not in a roster UI.
class LocalGroupEditorScreen extends ConsumerStatefulWidget {
  const LocalGroupEditorScreen({super.key, this.group});

  /// The group being edited, or null for a create.
  final LocalGroup? group;

  @override
  ConsumerState<LocalGroupEditorScreen> createState() =>
      _LocalGroupEditorScreenState();
}

class _LocalGroupEditorScreenState
    extends ConsumerState<LocalGroupEditorScreen> {
  final _name = TextEditingController();
  final _members = TextEditingController();
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final group = widget.group;
    if (group != null) {
      _name.text = group.name;
      _members.text = group.members.join('\n');
    }
  }

  @override
  void dispose() {
    _name.dispose();
    _members.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final l10n = AppLocalizations.of(context);
    final String name = _name.text.trim();
    if (name.isEmpty) {
      setState(() => _error = l10n.circlesNameLabel);
      return;
    }
    final parsed = parseMemberKeys(_members.text);
    if (parsed.invalid != null) {
      setState(() => _error = l10n.circlesInvalidPubkey(parsed.invalid!));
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
            members: parsed.members,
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
    setState(() {
      _saving = true;
      _error = null;
    });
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
          TextField(
            controller: _members,
            minLines: 4,
            maxLines: 10,
            keyboardType: TextInputType.multiline,
            decoration: InputDecoration(
              labelText: l10n.circlesMembersLabel,
              hintText: l10n.circlesMembersHint,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          if (_error != null) ...[
            CopyableErrorText(_error!),
            const SizedBox(height: HyfaeTokens.space3),
          ],
          FilledButton.icon(
            onPressed: _saving ? null : _submit,
            icon: const Icon(Icons.check),
            label: Text(l10n.circlesSave),
          ),
          if (editing) ...[
            const SizedBox(height: HyfaeTokens.space3),
            OutlinedButton.icon(
              onPressed: _saving ? null : _delete,
              icon: const Icon(Icons.delete_outline),
              label: Text(
                l10n.circlesDelete,
                style: const TextStyle(color: HyfaeTokens.red),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
