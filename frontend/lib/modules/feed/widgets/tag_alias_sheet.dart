import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/providers/aliases_provider.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../settings/storage_scope_screen.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;

/// Full alias management, also reachable by the retained compose long-press.
/// Every mutation is explicit: acceptance publishes nothing, own declaration
/// and withdrawal are separate signed actions, and merged trust is read-only.
class TagAliasSheet extends ConsumerStatefulWidget {
  const TagAliasSheet({super.key, required this.seedTag});

  /// Empty opens the complete catalogue from the tag browser. A non-empty tag
  /// scopes the overview and enables the public declaration form.
  final String seedTag;

  static Future<void> show(BuildContext context, {required String seedTag}) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: HyfaeTokens.surface,
      builder: (_) => FractionallySizedBox(
        heightFactor: 0.94,
        child: TagAliasSheet(seedTag: seedTag),
      ),
    );
  }

  @override
  ConsumerState<TagAliasSheet> createState() => _TagAliasSheetState();
}

class _TagAliasSheetState extends ConsumerState<TagAliasSheet> {
  late final TextEditingController _baseController = TextEditingController(
    text: widget.seedTag,
  );
  final TextEditingController _otherController = TextEditingController();
  final TextEditingController _personController = TextEditingController();
  bool _busy = false;
  bool _declaring = false;
  String? _error;

  @override
  void dispose() {
    _baseController.dispose();
    _otherController.dispose();
    _personController.dispose();
    super.dispose();
  }

  void _refresh() {
    ref
      ..invalidate(aliasOverviewProvider)
      ..invalidate(aliasPreviewProvider)
      ..invalidate(aliasGroupTrustProvider);
  }

  void _tell(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  Future<void> _run(Future<String> Function() action) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final String feedback = await action();
      _refresh();
      _tell(feedback);
    } catch (error) {
      if (mounted) {
        final String message = AppLocalizations.of(
          context,
        ).tagAliasActionFailed(error.toString());
        setState(() => _error = message);
        _tell(message);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _declare() async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String other = _otherController.text
        .trim()
        .replaceFirst(RegExp(r'^#'), '')
        .toLowerCase();
    final String seed = _baseController.text
        .trim()
        .replaceFirst(RegExp(r'^#'), '')
        .toLowerCase();
    if (other.isEmpty || seed.isEmpty || other == seed) {
      _tell(l10n.tagAliasNameOtherSpelling);
      return;
    }
    setState(() => _declaring = true);
    try {
      await _run(() async {
        final AliasMutationReceipt receipt = await declareAlias(
          ref.read(engineProvider),
          seed,
          other,
        );
        _otherController.clear();
        if (widget.seedTag.isEmpty) _baseController.clear();
        return receipt.published == true
            ? l10n.tagAliasDeclaredPublished
            : l10n.tagAliasSavedUnpublished;
      });
    } finally {
      if (mounted) setState(() => _declaring = false);
    }
  }

  Future<void> _accept(AliasSuggestion suggestion, AliasPreview preview) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      final AliasAcceptanceResult result = await acceptAliasDeclarations(
        ref.read(engineProvider),
        eventIds: suggestion.declarationIds,
        pinnedTags: ref.read(pinnedTagsProvider),
        confirmGroupKey: preview.key,
      );
      if (!result.accepted) {
        throw StateError(l10n.tagAliasConflictPending);
      }
      return l10n.tagAliasAcceptedFeedback;
    });
  }

  Future<void> _dismiss(AliasSuggestion suggestion) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      await dismissAliasDeclarations(
        ref.read(engineProvider),
        suggestion.declarationIds,
      );
      return l10n.tagAliasDismissedFeedback;
    });
  }

  Future<void> _undismiss(AliasSuggestion suggestion) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      await undismissAliasPair(
        ref.read(engineProvider),
        suggestion.tagA,
        suggestion.tagB,
      );
      return l10n.tagAliasRestored;
    });
  }

  Future<void> _remove(AliasDeclaration declaration) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      await removeAliasDeclarations(ref.read(engineProvider), <String>[
        declaration.eventId,
      ]);
      return l10n.tagAliasRemovedLocally;
    });
  }

  Future<void> _restore(AliasDeclaration declaration) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      await restoreAliasDeclarations(ref.read(engineProvider), <String>[
        declaration.eventId,
      ]);
      return l10n.tagAliasRestored;
    });
  }

  Future<void> _withdraw(AliasDeclaration declaration) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String pair = _tags(<String>[declaration.tagA, declaration.tagB]);
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(l10n.tagAliasWithdrawConfirmTitle(pair)),
        content: Text(l10n.tagAliasWithdrawConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.tagAliasWithdrawOwn),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    await _run(() async {
      final AliasMutationReceipt receipt = await withdrawAliasDeclaration(
        ref.read(engineProvider),
        declaration.eventId,
      );
      return receipt.published == true
          ? l10n.tagAliasWithdrawnPublished
          : l10n.tagAliasWithdrawalUnpublished;
    });
  }

  Future<void> _setDisplay(AliasGroup group, String displayTag) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      await setAliasDisplay(
        ref.read(engineProvider),
        group.members,
        displayTag,
      );
      return l10n.tagAliasDisplaySaved;
    });
  }

  Future<void> _resolveConflict(AliasConflict conflict) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      if (conflict.kind == 'block' || conflict.kind == 'blocked') {
        final bool changed = await ref
            .read(blockedTagsProvider.notifier)
            .unblockTag(conflict.tag);
        if (!changed) throw StateError(conflict.tag);
      } else {
        final bool changed = await ref
            .read(pinnedTagsProvider.notifier)
            .unpinTag(conflict.tag);
        if (!changed) throw StateError(conflict.tag);
      }
      return l10n.tagAliasRestored;
    });
  }

  Future<void> _changeGroup(AliasGroup group, _GroupControl control) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String members = _tags(group.members);
    final String title = switch (control) {
      _GroupControl.pin => l10n.tagAliasPinConfirmTitle(members),
      _GroupControl.unpin => l10n.tagAliasUnpinConfirmTitle(members),
      _GroupControl.block => l10n.tagAliasBlockConfirmTitle(members),
      _GroupControl.unblock => l10n.tagAliasUnblockConfirmTitle(members),
    };
    final String body = switch (control) {
      _GroupControl.pin => l10n.tagAliasPinConfirmBody,
      _GroupControl.unpin => l10n.tagAliasUnpinConfirmBody,
      _GroupControl.block => l10n.tagAliasBlockConfirmBody,
      _GroupControl.unblock => l10n.tagAliasUnblockConfirmBody,
    };
    final String action = switch (control) {
      _GroupControl.pin => l10n.tagAliasPinAll,
      _GroupControl.unpin => l10n.tagAliasUnpinAll,
      _GroupControl.block => l10n.tagAliasBlockAll,
      _GroupControl.unblock => l10n.tagAliasUnblockAll,
    };
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialogContext) => AlertDialog(
        title: Text(title),
        content: Text(body),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            style: control == _GroupControl.block
                ? FilledButton.styleFrom(
                    backgroundColor: HyfaeTokens.red,
                    foregroundColor: HyfaeTokens.textPrimary,
                  )
                : null,
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(action),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    await _run(() async {
      for (final String member in group.members) {
        switch (control) {
          case _GroupControl.pin:
            if (!await ref.read(pinnedTagsProvider.notifier).pinTag(member)) {
              throw StateError(member);
            }
          case _GroupControl.unpin:
            if (!await ref.read(pinnedTagsProvider.notifier).unpinTag(member)) {
              throw StateError(member);
            }
          case _GroupControl.block:
            final bool changed = await ref
                .read(blockedTagsProvider.notifier)
                .blockTag(member);
            if (!changed) throw StateError(member);
            if (!await ref.read(pinnedTagsProvider.notifier).unpinTag(member)) {
              throw StateError(member);
            }
          case _GroupControl.unblock:
            final bool changed = await ref
                .read(blockedTagsProvider.notifier)
                .unblockTag(member);
            if (!changed) throw StateError(member);
        }
      }
      return l10n.tagAliasControlsSaved;
    });
  }

  Future<void> _changeMemberPin(String member, bool pin) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    await _run(() async {
      if (pin) {
        if (!await ref.read(pinnedTagsProvider.notifier).pinTag(member)) {
          throw StateError(member);
        }
      } else {
        if (!await ref.read(pinnedTagsProvider.notifier).unpinTag(member)) {
          throw StateError(member);
        }
      }
      return l10n.tagAliasControlsSaved;
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<AliasOverview> overview = ref.watch(
      aliasOverviewProvider(widget.seedTag),
    );
    Widget loadFailure(Object error) {
      final String message = l10n.tagAliasLoadFailed(error.toString());
      return Semantics(
        container: true,
        liveRegion: true,
        label: message,
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(message, style: HyfaeText.body),
              const SizedBox(height: HyfaeTokens.space3),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  onPressed: () =>
                      ref.invalidate(aliasOverviewProvider(widget.seedTag)),
                  icon: const Icon(Icons.refresh, size: 16),
                  label: Text(l10n.commonRetry),
                ),
              ),
            ],
          ),
        ),
      );
    }

    return Column(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            HyfaeTokens.space4,
            HyfaeTokens.space3,
            HyfaeTokens.space2,
            HyfaeTokens.space2,
          ),
          child: Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  widget.seedTag.isEmpty
                      ? l10n.tagAliasAllTitle
                      : l10n.tagAliasManageTitle(widget.seedTag),
                  style: HyfaeText.title,
                ),
              ),
              IconButton(
                tooltip: MaterialLocalizations.of(context).closeButtonTooltip,
                onPressed: _busy ? null : () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close),
              ),
            ],
          ),
        ),
        if (_busy) const LinearProgressIndicator(minHeight: 2),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space4,
              vertical: HyfaeTokens.space2,
            ),
            child: Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
            ),
          ),
        Expanded(
          child: overview.hasError
              ? loadFailure(overview.error!)
              : overview.when(
                  loading: () => Center(
                    child: Semantics(
                      liveRegion: true,
                      child: const CircularProgressIndicator(),
                    ),
                  ),
                  error: (Object error, StackTrace _) => loadFailure(error),
                  data: (AliasOverview data) => _buildOverview(l10n, data),
                ),
        ),
      ],
    );
  }

  Widget _buildOverview(AppLocalizations l10n, AliasOverview data) {
    final Set<String> pinned = ref.watch(pinnedTagsProvider).toSet();
    return CustomScrollView(
      key: const PageStorageKey<String>('tag-alias-overview-scroll'),
      restorationId: 'tag-alias-overview-scroll',
      slivers: <Widget>[
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(
            HyfaeTokens.space4,
            0,
            HyfaeTokens.space4,
            HyfaeTokens.space6,
          ),
          sliver: SliverList(
            delegate: SliverChildListDelegate(<Widget>[
              Text(l10n.tagAliasSummary, style: HyfaeText.bodySmall),
              if (widget.seedTag.isNotEmpty)
                Card(
                  margin: const EdgeInsets.only(top: HyfaeTokens.space3),
                  child: ListTile(
                    leading: const Icon(
                      Icons.storage_outlined,
                      color: HyfaeTokens.accent,
                    ),
                    title: Text(l10n.storageExactTagControl),
                    subtitle: Text(l10n.storageExactTagControlHint),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        settings: RouteSettings(
                          name: 'storage-tag-${widget.seedTag}',
                        ),
                        builder: (_) => StorageScopeScreen.tag(widget.seedTag),
                      ),
                    ),
                  ),
                ),
              if (data.isEmpty) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space4),
                Text(l10n.tagAliasEmpty, style: HyfaeText.body),
              ],
              if (data.pending.isNotEmpty) ...<Widget>[
                _SectionTitle(l10n.tagAliasPendingHeader),
                for (final AliasSuggestion suggestion in data.pending)
                  _AliasSuggestionCard(
                    suggestion: suggestion,
                    busy: _busy,
                    onAccept: _accept,
                    onDismiss: _dismiss,
                    onResolve: _resolveConflict,
                  ),
              ],
              if (data.dismissed.isNotEmpty) ...<Widget>[
                _SectionTitle(l10n.tagAliasDismissedHeader),
                for (final AliasSuggestion suggestion in data.dismissed)
                  _AliasSuggestionCard(
                    suggestion: suggestion,
                    busy: _busy,
                    dismissed: true,
                    onAccept: _accept,
                    onDismiss: _dismiss,
                    onUndismiss: _undismiss,
                    onResolve: _resolveConflict,
                  ),
              ],
              _SectionTitle(l10n.tagAliasGroupsHeader),
              if (data.groups.isEmpty)
                Text(l10n.tagAliasNoGroups, style: HyfaeText.bodySmall),
              if (data.groups.isNotEmpty) ...<Widget>[
                TextField(
                  key: const PageStorageKey<String>(
                    'tag-alias-trust-person-input',
                  ),
                  controller: _personController,
                  onChanged: (_) => setState(() {}),
                  style: HyfaeText.body,
                  decoration: InputDecoration(
                    labelText: l10n.tagAliasTrustPersonLabel,
                    hintText: l10n.tagAliasTrustPersonHint,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                for (final AliasGroup group in data.groups)
                  _AliasGroupCard(
                    group: group,
                    overview: data,
                    pinned: pinned,
                    person: _personController.text.trim(),
                    busy: _busy,
                    onDisplay: _setDisplay,
                    onControl: _changeGroup,
                    onMemberPin: _changeMemberPin,
                    onRemove: _remove,
                    onRestore: _restore,
                    onWithdraw: _withdraw,
                  ),
              ],
              if (data.declarations.isNotEmpty) ...<Widget>[
                _SectionTitle(l10n.tagAliasHistoryHeader),
                for (final AliasDeclaration declaration in data.declarations)
                  _AliasDeclarationCard(
                    declaration: declaration,
                    withdrawal: _withdrawalFor(data, declaration),
                    busy: _busy,
                    onRemove: _remove,
                    onRestore: _restore,
                    onWithdraw: _withdraw,
                  ),
              ],
              // The catalogue was a dead end for creation: a tag-specific
              // seed used to be the only way to reach this existing form.
              // Offer it here too, with the first tag supplied by the user.
              _SectionTitle(l10n.tagAliasDeclareButton),
              Text(l10n.tagAliasDeclareExplainer, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              if (widget.seedTag.isEmpty) ...<Widget>[
                TextField(
                  controller: _baseController,
                  enabled: !_busy,
                  onSubmitted: (_) => _busy ? null : _declare(),
                  style: HyfaeText.body,
                  decoration: InputDecoration(
                    hintText: l10n.tagAliasBaseSpellingHint,
                    prefixText: '#',
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
              ],
              TextField(
                controller: _otherController,
                enabled: !_busy,
                onSubmitted: (_) => _busy ? null : _declare(),
                style: HyfaeText.body,
                decoration: InputDecoration(
                  hintText: l10n.tagAliasOtherSpellingHint,
                  prefixText: '#',
                ),
              ),
              const SizedBox(height: HyfaeTokens.space3),
              Align(
                alignment: Alignment.centerLeft,
                child: FilledButton.icon(
                  onPressed: _busy ? null : _declare,
                  icon: _declaring
                      ? const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.public, size: 18),
                  label: Text(
                    _declaring
                        ? l10n.tagAliasDeclaring
                        : l10n.tagAliasDeclareButton,
                  ),
                ),
              ),
            ]),
          ),
        ),
      ],
    );
  }
}

/// The single inline interruption allowed in a relevant tag feed. It opens the
/// management preview rather than accepting blind or notifying per declarer.
class TagAliasSuggestionCard extends ConsumerWidget {
  const TagAliasSuggestionCard({super.key, required this.tag});

  final String tag;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ref
        .watch(aliasOverviewProvider(tag))
        .when(
          loading: () => const SizedBox.shrink(),
          error: (_, _) => const SizedBox.shrink(),
          data: (AliasOverview overview) {
            if (overview.pending.isEmpty) return const SizedBox.shrink();
            final AliasSuggestion suggestion = overview.pending.first;
            final String pair = _tags(<String>[
              suggestion.tagA,
              suggestion.tagB,
            ]);
            return Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space4,
                HyfaeTokens.space2,
                HyfaeTokens.space4,
                0,
              ),
              child: Semantics(
                container: true,
                label: l10n.tagAliasInlineSuggestion(
                  suggestion.declarerCount,
                  pair,
                ),
                child: Container(
                  padding: const EdgeInsets.all(HyfaeTokens.space3),
                  decoration: BoxDecoration(
                    color: HyfaeTokens.surfaceHigh,
                    border: Border.all(color: HyfaeTokens.outline),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
                  ),
                  child: Wrap(
                    spacing: HyfaeTokens.space2,
                    runSpacing: HyfaeTokens.space2,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: <Widget>[
                      const Icon(
                        Icons.link,
                        size: 18,
                        color: HyfaeTokens.accent,
                      ),
                      Text(
                        l10n.tagAliasInlineSuggestion(
                          suggestion.declarerCount,
                          pair,
                        ),
                        style: HyfaeText.bodySmall,
                      ),
                      TextButton(
                        onPressed: () =>
                            TagAliasSheet.show(context, seedTag: tag),
                        child: Text(l10n.tagAliasManageEntry),
                      ),
                    ],
                  ),
                ),
              ),
            );
          },
        );
  }
}

class _AliasSuggestionCard extends ConsumerWidget {
  const _AliasSuggestionCard({
    required this.suggestion,
    required this.busy,
    required this.onAccept,
    required this.onDismiss,
    required this.onResolve,
    this.dismissed = false,
    this.onUndismiss,
  });

  final AliasSuggestion suggestion;
  final bool busy;
  final bool dismissed;
  final Future<void> Function(AliasSuggestion, AliasPreview) onAccept;
  final Future<void> Function(AliasSuggestion) onDismiss;
  final Future<void> Function(AliasSuggestion)? onUndismiss;
  final Future<void> Function(AliasConflict) onResolve;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String pair = _tags(<String>[suggestion.tagA, suggestion.tagB]);
    if (dismissed) {
      return _AliasCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(pair, style: HyfaeText.heading),
            Text(
              l10n.tagAliasDeclarers(suggestion.declarerCount),
              style: HyfaeText.caption,
            ),
            _DeclarationList(declarations: suggestion.declarations),
            Align(
              alignment: Alignment.centerLeft,
              child: OutlinedButton(
                onPressed: busy || onUndismiss == null
                    ? null
                    : () => onUndismiss!(suggestion),
                child: Text(l10n.tagAliasUndoDismiss),
              ),
            ),
          ],
        ),
      );
    }
    final AliasPreviewQuery query = AliasPreviewQuery(
      declarationIds: suggestion.declarationIds,
      pinnedTags: ref.watch(pinnedTagsProvider),
    );
    final AsyncValue<AliasPreview> preview = ref.watch(
      aliasPreviewProvider(query),
    );
    return _AliasCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.tagAliasPairQuestion(pair), style: HyfaeText.heading),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            '${l10n.tagAliasDeclarers(suggestion.declarerCount)} · '
            '${DateFormat.yMMMd(Localizations.localeOf(context).toLanguageTag()).format(suggestion.latestAt.toLocal())}',
            style: HyfaeText.caption,
          ),
          Text(
            l10n.tagAliasStrongestScore(_score(suggestion.strongestScore)),
            style: HyfaeText.bodySmall,
          ),
          preview.when(
            loading: () => const Padding(
              padding: EdgeInsets.all(HyfaeTokens.space3),
              child: LinearProgressIndicator(),
            ),
            error: (Object error, StackTrace _) => Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  l10n.tagAliasLoadFailed(error.toString()),
                  style: HyfaeText.bodySmall,
                ),
                TextButton(
                  onPressed: () => ref.invalidate(aliasPreviewProvider(query)),
                  child: Text(l10n.commonRetry),
                ),
              ],
            ),
            data: (AliasPreview data) =>
                _Preview(preview: data, busy: busy, onResolve: onResolve),
          ),
          _DeclarationList(declarations: suggestion.declarations),
          const SizedBox(height: HyfaeTokens.space2),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: <Widget>[
              FilledButton(
                onPressed:
                    busy ||
                        preview.value == null ||
                        preview.value!.conflicts.isNotEmpty
                    ? null
                    : () => onAccept(suggestion, preview.value!),
                child: Text(l10n.tagAliasAccept),
              ),
              OutlinedButton(
                onPressed: busy ? null : () => onDismiss(suggestion),
                child: Text(l10n.tagAliasDismiss),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Preview extends StatelessWidget {
  const _Preview({
    required this.preview,
    required this.busy,
    required this.onResolve,
  });

  final AliasPreview preview;
  final bool busy;
  final Future<void> Function(AliasConflict) onResolve;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.tagAliasResultingGroup, style: HyfaeText.label),
          for (final AliasGroup group in preview.groups)
            _ExpandableMembers(
              members: group.members,
              displayTag: group.displayTag,
            ),
          Text(
            l10n.tagAliasWantExpansion(_tags(preview.wantTags)),
            style: HyfaeText.bodySmall,
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.tagAliasAppliedEffects, style: HyfaeText.bodySmall),
          if (preview.conflicts.isNotEmpty) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.tagAliasConflictsHeader, style: HyfaeText.label),
            Text(l10n.tagAliasConflictPending, style: HyfaeText.bodySmall),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space2,
              children: <Widget>[
                for (final AliasConflict conflict in preview.conflicts)
                  OutlinedButton.icon(
                    onPressed: busy ? null : () => onResolve(conflict),
                    icon: const Icon(Icons.settings_outlined, size: 16),
                    label: Text(
                      conflict.kind == 'block' || conflict.kind == 'blocked'
                          ? l10n.tagAliasUnblockMember(conflict.tag)
                          : l10n.tagAliasUnpinMember(conflict.tag),
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _AliasGroupCard extends StatelessWidget {
  const _AliasGroupCard({
    required this.group,
    required this.overview,
    required this.pinned,
    required this.person,
    required this.busy,
    required this.onDisplay,
    required this.onControl,
    required this.onMemberPin,
    required this.onRemove,
    required this.onRestore,
    required this.onWithdraw,
  });

  final AliasGroup group;
  final AliasOverview overview;
  final Set<String> pinned;
  final String person;
  final bool busy;
  final Future<void> Function(AliasGroup, String) onDisplay;
  final Future<void> Function(AliasGroup, _GroupControl) onControl;
  final Future<void> Function(String, bool) onMemberPin;
  final Future<void> Function(AliasDeclaration) onRemove;
  final Future<void> Function(AliasDeclaration) onRestore;
  final Future<void> Function(AliasDeclaration) onWithdraw;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool anyBlocked = group.blockedTags.isNotEmpty;
    final bool allPinned = group.members.every(pinned.contains);
    return _AliasCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          _ExpandableMembers(
            members: group.members,
            displayTag: group.displayTag,
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Text(l10n.tagAliasOriginalSpellings, style: HyfaeText.bodySmall),
          Text(
            l10n.tagAliasWantExpansion(_tags(group.members)),
            style: HyfaeText.bodySmall,
          ),
          Text(l10n.tagAliasModerationApplies, style: HyfaeText.bodySmall),
          Card(
            margin: const EdgeInsets.symmetric(vertical: HyfaeTokens.space2),
            child: ListTile(
              key: PageStorageKey<String>(
                'accepted-group-storage-${group.key}',
              ),
              leading: const Icon(
                Icons.storage_outlined,
                color: HyfaeTokens.accent,
              ),
              title: Text(l10n.storageAcceptedGroupControl),
              subtitle: Text(l10n.storageAcceptedGroupControlHint),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  settings: RouteSettings(name: 'storage-group-${group.key}'),
                  builder: (_) => StorageScopeScreen.group(
                    group.key,
                    group.members,
                    displayTag: group.displayTag,
                  ),
                ),
              ),
            ),
          ),
          // Same Material-in-decoration reason as _ExpandableMembers:
          // the ink needs a Material to paint on inside _AliasCard.
          Material(
            type: MaterialType.transparency,
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              title: Text(l10n.tagAliasHistoryHeader, style: HyfaeText.body),
              children: _declarationsForGroup(overview, group)
                  .map(
                    (AliasDeclaration declaration) => _AliasDeclarationCard(
                      declaration: declaration,
                      withdrawal: _withdrawalFor(overview, declaration),
                      busy: busy,
                      onRemove: onRemove,
                      onRestore: onRestore,
                      onWithdraw: onWithdraw,
                      nested: true,
                    ),
                  )
                  .toList(growable: false),
            ),
          ),
          Text(l10n.tagAliasDisplayExplanation, style: HyfaeText.bodySmall),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: <Widget>[
              for (final String member in group.members)
                ChoiceChip(
                  label: Text(l10n.tagAliasDisplayChoice(member)),
                  selected: group.displayTag == member,
                  onSelected: busy
                      ? null
                      : (bool selected) {
                          if (selected) onDisplay(group, member);
                        },
                ),
              if (group.displayTag?.isNotEmpty == true)
                ActionChip(
                  label: Text(l10n.tagAliasResetDisplay),
                  onPressed: busy ? null : () => onDisplay(group, ''),
                ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Text(l10n.subscriptionsTagsHeader, style: HyfaeText.label),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: <Widget>[
              for (final String member in group.members)
                FilterChip(
                  label: Text('#$member'),
                  selected: pinned.contains(member),
                  onSelected: group.blockedTags.contains(member) || busy
                      ? null
                      : (bool selected) => onMemberPin(member, selected),
                ),
            ],
          ),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: <Widget>[
              OutlinedButton.icon(
                onPressed: busy
                    ? null
                    : () => onControl(
                        group,
                        allPinned ? _GroupControl.unpin : _GroupControl.pin,
                      ),
                icon: const Icon(Icons.push_pin_outlined, size: 16),
                label: Text(
                  allPinned ? l10n.tagAliasUnpinAll : l10n.tagAliasPinAll,
                ),
              ),
              OutlinedButton.icon(
                onPressed: busy
                    ? null
                    : () => onControl(
                        group,
                        anyBlocked
                            ? _GroupControl.unblock
                            : _GroupControl.block,
                      ),
                icon: Icon(
                  anyBlocked ? Icons.lock_open : Icons.block,
                  size: 16,
                ),
                label: Text(
                  anyBlocked ? l10n.tagAliasUnblockAll : l10n.tagAliasBlockAll,
                ),
              ),
              OutlinedButton.icon(
                onPressed: busy || person.isEmpty
                    ? null
                    : () => showModalBottomSheet<void>(
                        context: context,
                        isScrollControlled: true,
                        useSafeArea: true,
                        builder: (_) => _AliasTrustSheet(
                          person: person,
                          members: group.members,
                        ),
                      ),
                icon: const Icon(Icons.query_stats, size: 16),
                label: Text(l10n.tagAliasTrustAction),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _AliasDeclarationCard extends StatelessWidget {
  const _AliasDeclarationCard({
    required this.declaration,
    required this.busy,
    required this.onRemove,
    required this.onRestore,
    required this.onWithdraw,
    this.withdrawal,
    this.nested = false,
  });

  final AliasDeclaration declaration;
  final AliasWithdrawal? withdrawal;
  final bool busy;
  final Future<void> Function(AliasDeclaration) onRemove;
  final Future<void> Function(AliasDeclaration) onRestore;
  final Future<void> Function(AliasDeclaration) onWithdraw;
  final bool nested;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String localState = _localStateLabel(l10n, declaration.localState);
    final String publication = _publicationLabel(
      l10n,
      declaration.publicationStatus,
    );
    final String date = DateFormat.yMMMd(
      Localizations.localeOf(context).toLanguageTag(),
    ).format(declaration.createdAt.toLocal());
    final Widget content = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          _tags(<String>[declaration.tagA, declaration.tagB]),
          style: HyfaeText.body,
        ),
        Text(
          l10n.tagAliasDeclaredBy(
            npub.shortPubkey(declaration.declarerPubkey),
            date,
          ),
          style: HyfaeText.caption,
        ),
        SelectableText(
          l10n.tagAliasOriginalEvent(declaration.eventId),
          style: HyfaeText.caption,
        ),
        Text('$localState · $publication', style: HyfaeText.bodySmall),
        if (declaration.withdrawn)
          Text(l10n.tagAliasWithdrawnState, style: HyfaeText.bodySmall),
        if (withdrawal != null) ...<Widget>[
          Text(
            l10n.tagAliasWithdrawnByOn(
              npub.shortPubkey(withdrawal!.withdrawerPubkey),
              DateFormat.yMMMd(
                Localizations.localeOf(context).toLanguageTag(),
              ).format(withdrawal!.createdAt.toLocal()),
            ),
            style: HyfaeText.caption,
          ),
          Text(
            _withdrawalPublication(l10n, withdrawal!.publicationStatus),
            style: HyfaeText.bodySmall,
          ),
        ],
        Text(
          l10n.tagAliasAliasingExpertise(_score(declaration.aliasingScore)),
          style: HyfaeText.bodySmall,
        ),
        Wrap(
          spacing: HyfaeTokens.space2,
          children: <Widget>[
            for (final MapEntry<String, double> endpoint
                in declaration.endpointScores.entries)
              Text(
                l10n.tagAliasEndpointExpertise(
                  endpoint.key,
                  _score(endpoint.value),
                ),
                style: HyfaeText.caption,
              ),
          ],
        ),
        Wrap(
          spacing: HyfaeTokens.space2,
          runSpacing: HyfaeTokens.space2,
          children: <Widget>[
            TextButton(
              onPressed: busy
                  ? null
                  : () => declaration.removed
                        ? onRestore(declaration)
                        : onRemove(declaration),
              child: Text(
                declaration.removed
                    ? l10n.tagAliasUndoRemoval
                    : l10n.tagAliasRemoveLocally,
              ),
            ),
            if (declaration.own && !declaration.withdrawn)
              TextButton(
                onPressed: busy ? null : () => onWithdraw(declaration),
                child: Text(l10n.tagAliasWithdrawOwn),
              ),
          ],
        ),
      ],
    );
    return nested ? content : _AliasCard(child: content);
  }
}

class _AliasTrustSheet extends ConsumerStatefulWidget {
  const _AliasTrustSheet({required this.person, required this.members});

  final String person;
  final List<String> members;

  @override
  ConsumerState<_AliasTrustSheet> createState() => _AliasTrustSheetState();
}

class _AliasTrustSheetState extends ConsumerState<_AliasTrustSheet> {
  final Map<String, double> _draft = <String, double>{};
  String? _saving;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AliasGroupTrustQuery query = AliasGroupTrustQuery(
      person: widget.person,
      members: widget.members,
    );
    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: SingleChildScrollView(
        key: const PageStorageKey<String>('tag-alias-trust-scroll'),
        restorationId: 'tag-alias-trust-scroll',
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              l10n.tagAliasTrustTitle(npub.shortPubkey(widget.person)),
              style: HyfaeText.title,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            ref
                .watch(aliasGroupTrustProvider(query))
                .when(
                  loading: () =>
                      const Center(child: CircularProgressIndicator()),
                  error: (Object error, StackTrace _) => Column(
                    children: <Widget>[
                      Text(l10n.tagAliasLoadFailed(error.toString())),
                      TextButton(
                        onPressed: () =>
                            ref.invalidate(aliasGroupTrustProvider(query)),
                        child: Text(l10n.commonRetry),
                      ),
                    ],
                  ),
                  data: (AliasGroupTrust trust) => Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        trust.aggregateFound
                            ? l10n.tagAliasAggregateTrust(
                                _score(trust.aggregateScore),
                              )
                            : l10n.tagAliasAggregateMissing,
                        style: HyfaeText.body,
                      ),
                      const SizedBox(height: HyfaeTokens.space2),
                      Text(
                        l10n.tagAliasAggregateReadOnly,
                        style: HyfaeText.bodySmall,
                      ),
                      for (final AliasLiteralTrust member
                          in trust.members) ...<Widget>[
                        const SizedBox(height: HyfaeTokens.space3),
                        Text(
                          member.score == null
                              ? l10n.tagAliasLiteralMissing(member.tag)
                              : l10n.tagAliasLiteralTrust(
                                  member.tag,
                                  _score(member.score!),
                                ),
                          style: HyfaeText.body,
                        ),
                        Semantics(
                          label: l10n.tagAliasSetExactTrust(member.tag),
                          child: Slider(
                            value: _draft[member.tag] ?? member.score ?? 0.5,
                            divisions: 100,
                            label: _score(
                              _draft[member.tag] ?? member.score ?? 0.5,
                            ),
                            onChanged: _saving == null
                                ? (double value) =>
                                      setState(() => _draft[member.tag] = value)
                                : null,
                          ),
                        ),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: OutlinedButton(
                            onPressed: _saving == null
                                ? () => _save(query, member.tag)
                                : null,
                            child: Text(
                              _saving == member.tag
                                  ? l10n.tagAliasSavingTrust
                                  : l10n.tagAliasSaveTrust(member.tag),
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
          ],
        ),
      ),
    );
  }

  Future<void> _save(AliasGroupTrustQuery query, String tag) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _saving = tag);
    try {
      await setLiteralAliasTrust(
        ref.read(engineProvider),
        person: widget.person,
        tag: tag,
        score: _draft[tag] ?? 0.5,
      );
      ref.invalidate(aliasGroupTrustProvider(query));
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.tagAliasTrustSaved(tag))));
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.tagAliasActionFailed(error.toString()))),
        );
      }
    } finally {
      if (mounted) setState(() => _saving = null);
    }
  }
}

class _ExpandableMembers extends StatelessWidget {
  const _ExpandableMembers({required this.members, this.displayTag});

  final List<String> members;
  final String? displayTag;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String label = compactAliasLabel(members, displayTag: displayTag);
    if (members.length <= 2 || displayTag?.isNotEmpty == true) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(label, style: HyfaeText.heading),
          if (displayTag?.isNotEmpty == true)
            Text(_tags(members), style: HyfaeText.caption),
        ],
      );
    }
    // A transparent Material between this tile and _AliasCard's
    // DecoratedBox: ListTile paints its ink on the nearest Material, and
    // the card's decoration would otherwise swallow the splash (the
    // framework's "ListTile background color or ink splashes may be
    // invisible" assertion fires in tests otherwise).
    return Material(
      type: MaterialType.transparency,
      child: ExpansionTile(
        tilePadding: EdgeInsets.zero,
        title: Text(label, style: HyfaeText.heading),
        subtitle: Text(
          l10n.tagAliasAllMembers(members.length),
          style: HyfaeText.caption,
        ),
        children: <Widget>[
          Align(
            alignment: Alignment.centerLeft,
            child: Padding(
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
              child: Text(_tags(members), style: HyfaeText.bodySmall),
            ),
          ),
        ],
      ),
    );
  }
}

class _DeclarationList extends StatelessWidget {
  const _DeclarationList({required this.declarations});

  final List<AliasDeclaration> declarations;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Same Material-in-decoration reason as _ExpandableMembers: the ink
    // needs a Material to paint on when this sits inside _AliasCard.
    return Material(
      type: MaterialType.transparency,
      child: ExpansionTile(
        tilePadding: EdgeInsets.zero,
        title: Text(l10n.tagAliasHistoryHeader, style: HyfaeText.body),
        children: declarations
            .map(
              (AliasDeclaration declaration) => Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                child: _DeclarationEvidence(declaration: declaration),
              ),
            )
            .toList(growable: false),
      ),
    );
  }
}

class _DeclarationEvidence extends StatelessWidget {
  const _DeclarationEvidence({required this.declaration});

  final AliasDeclaration declaration;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          '${_tags(<String>[declaration.tagA, declaration.tagB])} · '
          '${_localStateLabel(l10n, declaration.localState)} · '
          '${_publicationLabel(l10n, declaration.publicationStatus)}',
          style: HyfaeText.bodySmall,
        ),
        SelectableText(
          l10n.tagAliasOriginalEvent(declaration.eventId),
          style: HyfaeText.caption,
        ),
        Text(
          '${npub.shortPubkey(declaration.declarerPubkey)} · '
          '${l10n.tagAliasAliasingExpertise(_score(declaration.aliasingScore))}',
          style: HyfaeText.caption,
        ),
        if (declaration.withdrawn)
          Text(l10n.tagAliasWithdrawnState, style: HyfaeText.bodySmall),
      ],
    );
  }
}

class _AliasCard extends StatelessWidget {
  const _AliasCard({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        border: Border.all(color: HyfaeTokens.outline),
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
      ),
      child: child,
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.title);

  final String title;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(
      top: HyfaeTokens.space5,
      bottom: HyfaeTokens.space2,
    ),
    child: Text(title, style: HyfaeText.heading),
  );
}

enum _GroupControl { pin, unpin, block, unblock }

List<AliasDeclaration> _declarationsForGroup(
  AliasOverview overview,
  AliasGroup group,
) {
  final Set<String> ids = group.declarationIds.toSet();
  return overview.declarations
      .where(
        (AliasDeclaration declaration) => ids.contains(declaration.eventId),
      )
      .toList(growable: false);
}

String _localStateLabel(AppLocalizations l10n, String state) => switch (state) {
  'accepted' => l10n.tagAliasStateAccepted,
  'dismissed' => l10n.tagAliasStateDismissed,
  'removed' => l10n.tagAliasStateRemoved,
  _ => l10n.tagAliasStatePending,
};

String _publicationLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'published' => l10n.tagAliasPublicationPublished,
      'unpublished' => l10n.tagAliasPublicationUnpublished,
      _ => l10n.tagAliasPublicationReceived,
    };

AliasWithdrawal? _withdrawalFor(
  AliasOverview overview,
  AliasDeclaration declaration,
) {
  for (final AliasWithdrawal withdrawal in overview.withdrawals) {
    if (withdrawal.originalEventId == declaration.eventId) return withdrawal;
  }
  return null;
}

String _withdrawalPublication(AppLocalizations l10n, String status) =>
    switch (status) {
      'published' => l10n.tagAliasWithdrawalPublished,
      'unpublished' => l10n.tagAliasWithdrawalSavedLocally,
      _ => l10n.tagAliasWithdrawalReceived,
    };

String _tags(List<String> tags) => tags.map((String tag) => '#$tag').join(', ');

String _score(double value) => value.toStringAsFixed(2);
