import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';

class CuratedListEditorSheet extends ConsumerStatefulWidget {
  const CuratedListEditorSheet({super.key, this.existing, this.forkSource});
  final CuratedList? existing;
  final CuratedList? forkSource;

  static Future<void> show(
    BuildContext context, {
    CuratedList? existing,
    CuratedList? forkSource,
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) =>
          CuratedListEditorSheet(existing: existing, forkSource: forkSource),
    );
  }

  @override
  ConsumerState<CuratedListEditorSheet> createState() =>
      _CuratedListEditorSheetState();
}

class _CuratedListEditorSheetState
    extends ConsumerState<CuratedListEditorSheet> {
  late final TextEditingController _name = TextEditingController(
    text:
        widget.existing?.name ??
        (widget.forkSource == null ? '' : '${widget.forkSource!.name} fork'),
  );
  late final TextEditingController _scope = TextEditingController(
    text: widget.existing?.scope ?? widget.forkSource?.scope ?? '',
  );
  late final TextEditingController _policy = TextEditingController(
    text: widget.existing?.policy ?? widget.forkSource?.policy ?? '',
  );
  bool _saving = false;

  @override
  void dispose() {
    _name.dispose();
    _scope.dispose();
    _policy.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (_saving) return;
    setState(() => _saving = true);
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationCuratedListSave,
        payload: {
          if (widget.existing != null) 'listId': widget.existing!.listId,
          if (widget.forkSource != null) ...{
            'forkedAuthor': widget.forkSource!.author,
            'forkedListId': widget.forkSource!.listId,
          },
          'name': _name.text.trim(),
          'scope': _scope.text.trim(),
          'policy': _policy.text.trim(),
        },
      );
      ref.invalidate(curatedListsProvider);
      if (widget.existing != null) {
        ref.invalidate(
          curatedListDetailProvider(
            CuratedListRef(
              author: widget.existing!.author,
              listId: widget.existing!.listId,
            ),
          ),
        );
      }
      if (mounted) Navigator.of(context).pop();
    } catch (error) {
      if (mounted) showConnectedError(context, error);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return SafeArea(
      child: SingleChildScrollView(
        padding: EdgeInsets.only(
          left: HyfaeTokens.space4,
          right: HyfaeTokens.space4,
          bottom: MediaQuery.viewInsetsOf(context).bottom + HyfaeTokens.space4,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              widget.existing != null
                  ? l10n.listEditTitle
                  : widget.forkSource != null
                  ? l10n.listForkTitle
                  : l10n.listCreateTitle,
              style: HyfaeText.title,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            TextField(
              controller: _name,
              decoration: InputDecoration(labelText: l10n.listNameLabel),
              onChanged: (_) => setState(() {}),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _scope,
              minLines: 2,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: l10n.listScopeLabel,
                hintText: l10n.listScopeHint,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _policy,
              minLines: 2,
              maxLines: 5,
              decoration: InputDecoration(
                labelText: l10n.listPolicyLabel,
                hintText: l10n.listPolicyHint,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              l10n.listLocalAuthorityExplainer,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(
              onPressed: _saving || _name.text.trim().isEmpty ? null : _save,
              child: Text(l10n.commonSave),
            ),
          ],
        ),
      ),
    );
  }
}
