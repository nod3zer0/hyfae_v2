import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/storage_models.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/storage_provider.dart';
import '../../shared/theme/app_theme.dart';

String formatStorageBytes(int bytes, String languageCode) {
  final format = NumberFormat('0.##', languageCode);
  if (bytes.abs() < 1024) {
    return '${NumberFormat.decimalPattern(languageCode).format(bytes)} B';
  }
  if (bytes.abs() < 1024 * 1024) return '${format.format(bytes / 1024)} KiB';
  if (bytes.abs() < 1024 * 1024 * 1024) {
    return '${format.format(bytes / (1024 * 1024))} MiB';
  }
  return '${format.format(bytes / (1024 * 1024 * 1024))} GiB';
}

String measurementText(
  ByteMeasurement measurement,
  AppLocalizations l10n,
  String languageCode,
) {
  final bytes = measurement.bytes;
  if (bytes == null) return l10n.storageMeasurementUnavailable;
  final value = formatStorageBytes(bytes, languageCode);
  if (measurement.partial) {
    return l10n.storageMeasurementPartial(value, measurement.missing);
  }
  return value;
}

class StorageSection extends StatelessWidget {
  const StorageSection({
    super.key,
    required this.title,
    this.subtitle,
    required this.children,
  });
  final String title;
  final String? subtitle;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        HyfaeTokens.space4,
        0,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(title, style: HyfaeText.title),
          if (subtitle != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(subtitle!, style: HyfaeText.bodySmall),
          ],
          const SizedBox(height: HyfaeTokens.space2),
          ...children,
        ],
      ),
    );
  }
}

class StorageErrorPanel extends StatelessWidget {
  const StorageErrorPanel({
    super.key,
    required this.message,
    required this.onRetry,
  });
  final String message;
  final VoidCallback onRetry;
  @override
  Widget build(BuildContext context) {
    return Semantics(
      liveRegion: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            message,
            style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          OutlinedButton.icon(
            onPressed: onRetry,
            icon: const Icon(Icons.refresh, size: 18),
            label: Text(AppLocalizations.of(context).commonRetry),
          ),
        ],
      ),
    );
  }
}

class StorageLoading extends StatelessWidget {
  const StorageLoading({super.key, required this.label});
  final String label;
  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    label: label,
    child: const Padding(
      padding: EdgeInsets.all(HyfaeTokens.space3),
      child: Center(
        child: SizedBox(
          width: 24,
          height: 24,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
      ),
    ),
  );
}

Future<PurgeResult?> showStoragePurgeDialog(
  BuildContext context, {
  required PurgeRequest request,
  bool allowSharedMedia = false,
  bool allowPinnedMedia = false,
  VoidCallback? onManageSubscriptions,
}) async {
  final result = await showDialog<PurgeResult>(
    context: context,
    barrierDismissible: false,
    builder: (_) => _PurgeDialog(
      request: request,
      allowSharedMedia: allowSharedMedia,
      allowPinnedMedia: allowPinnedMedia,
      onManageSubscriptions: onManageSubscriptions,
    ),
  );
  if (context.mounted) {
    invalidateStorage(ProviderScope.containerOf(context));
  }
  return result;
}

class _PurgeDialog extends ConsumerStatefulWidget {
  const _PurgeDialog({
    required this.request,
    required this.allowSharedMedia,
    required this.allowPinnedMedia,
    this.onManageSubscriptions,
  });
  final PurgeRequest request;
  final bool allowSharedMedia;
  final bool allowPinnedMedia;
  final VoidCallback? onManageSubscriptions;

  @override
  ConsumerState<_PurgeDialog> createState() => _PurgeDialogState();
}

class _PurgeDialogState extends ConsumerState<_PurgeDialog> {
  late bool _includeShared = widget.request.includeSharedMedia;
  late bool _deletePinned = widget.request.deletePinnedMedia;
  PurgePreview? _preview;
  Object? _error;
  bool _loading = true;
  bool _executing = false;

  PurgeRequest get _request => PurgeRequest(
    scope: widget.request.scope,
    part: widget.request.part,
    pubkey: widget.request.pubkey,
    tag: widget.request.tag,
    groupKey: widget.request.groupKey,
    displayTag: widget.request.displayTag,
    cid: widget.request.cid,
    sha256: widget.request.sha256,
    includeSharedMedia: _includeShared,
    deletePinnedMedia: _deletePinned,
  );

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final preview = await ref
          .read(storageServiceProvider)
          .previewPurge(_request);
      if (mounted) setState(() => _preview = preview);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _execute() async {
    setState(() => _executing = true);
    try {
      final result = await ref
          .read(storageServiceProvider)
          .executePurge(_request);
      if (mounted) Navigator.of(context).pop(result);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _executing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final preview = _preview;
    return AlertDialog(
      scrollable: true,
      title: Text(l10n.storagePurgePreviewTitle),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              if (widget.request.scope == 'accepted-group')
                Padding(
                  padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                  child: Semantics(
                    label: l10n.storageAcceptedGroupPreviewScope(
                      widget.request.displayTag ?? widget.request.tag ?? '',
                    ),
                    child: Text(
                      l10n.storageAcceptedGroupPreviewScope(
                        widget.request.displayTag ?? widget.request.tag ?? '',
                      ),
                      style: HyfaeText.body,
                    ),
                  ),
                ),
              Text(l10n.storagePurgeLocalOnly, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              if (widget.allowSharedMedia)
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.storageIncludeSharedMedia),
                  subtitle: Text(l10n.storageIncludeSharedMediaHint),
                  value: _includeShared,
                  onChanged: _executing
                      ? null
                      : (bool value) {
                          _includeShared = value;
                          _load();
                        },
                ),
              if (widget.allowPinnedMedia)
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.storageDeletePinnedMedia),
                  subtitle: Text(l10n.storageDeletePinnedMediaHint),
                  value: _deletePinned,
                  onChanged: _executing
                      ? null
                      : (bool value) {
                          _deletePinned = value;
                          _load();
                        },
                ),
              if (_loading)
                StorageLoading(label: l10n.storagePreviewLoading)
              else if (_error != null)
                StorageErrorPanel(
                  message: l10n.storageActionFailed(_error.toString()),
                  onRetry: _executing ? () {} : _load,
                )
              else if (preview != null) ...<Widget>[
                _measure(l10n.storagePurgePart(preview.scope, preview.part)),
                _measure(l10n.storageUniqueObjects(preview.uniqueObjectCount)),
                _measure(
                  l10n.storageLogicalBytes(
                    formatStorageBytes(
                      preview.uniqueLogicalContentBytes,
                      l10n.localeName,
                    ),
                  ),
                ),
                _measure(l10n.storageUniqueMedia(preview.uniqueMediaItemCount)),
                _measure(
                  l10n.storageMediaLogicalBytes(
                    formatStorageBytes(
                      preview.uniqueMediaLogicalBytes,
                      l10n.localeName,
                    ),
                  ),
                ),
                if (preview.multiTagObjectCount > 0)
                  _notice(
                    Icons.sell_outlined,
                    l10n.storageMultiTagEffects(preview.multiTagObjectCount),
                  ),
                if (preview.sharedMediaItemCount > 0)
                  _notice(
                    Icons.link,
                    l10n.storageSharedEffects(
                      preview.sharedMediaItemCount,
                      formatStorageBytes(
                        preview.sharedMediaLogicalBytes,
                        l10n.localeName,
                      ),
                    ),
                  ),
                if (preview.likelyRefetchObjectCount +
                        preview.likelyRefetchMediaCount >
                    0)
                  _notice(
                    Icons.sync,
                    l10n.storageLikelyRefetch(
                      preview.likelyRefetchObjectCount +
                          preview.likelyRefetchMediaCount,
                    ),
                  ),
                if (widget.onManageSubscriptions != null &&
                    preview.likelyRefetchObjectCount +
                            preview.likelyRefetchMediaCount >
                        0)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: TextButton.icon(
                      onPressed: widget.onManageSubscriptions,
                      icon: const Icon(Icons.subscriptions_outlined, size: 18),
                      label: Text(l10n.storageManageSubscriptions),
                    ),
                  ),
                if (preview.protectedExclusions.isNotEmpty) ...<Widget>[
                  Text(l10n.storageProtectedExclusions, style: HyfaeText.label),
                  for (final exclusion in preview.protectedExclusions)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                      child: Text(
                        l10n.storageExclusionRow(
                          exclusion.kind,
                          exclusion.reason,
                          exclusion.objectCount + exclusion.mediaItemCount,
                        ),
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                ],
                const SizedBox(height: HyfaeTokens.space2),
                Text(
                  l10n.storageRefetchNotGuaranteed,
                  style: HyfaeText.bodySmall,
                ),
                if (!preview.hasSelection)
                  Padding(
                    padding: const EdgeInsets.only(top: HyfaeTokens.space3),
                    child: Text(
                      l10n.storageNothingEligible,
                      style: HyfaeText.body,
                    ),
                  ),
              ],
            ],
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: _executing ? null : () => Navigator.of(context).pop(),
          child: Text(preview == null ? l10n.commonClose : l10n.commonCancel),
        ),
        if (!_loading && preview?.hasSelection == true)
          FilledButton.icon(
            style: FilledButton.styleFrom(
              backgroundColor: HyfaeTokens.red,
              foregroundColor: HyfaeTokens.textPrimary,
            ),
            onPressed: _executing ? null : _execute,
            icon: _executing
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.delete_outline, size: 18),
            label: Text(
              _executing ? l10n.storagePurging : l10n.storageConfirmPurge,
            ),
          ),
      ],
    );
  }

  Widget _measure(String text) => Padding(
    padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
    child: Text(text, style: HyfaeText.body),
  );

  Widget _notice(IconData icon, String text) => Padding(
    padding: const EdgeInsets.only(top: HyfaeTokens.space3),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Icon(icon, size: 18, color: HyfaeTokens.amber),
        const SizedBox(width: HyfaeTokens.space2),
        Expanded(child: Text(text, style: HyfaeText.bodySmall)),
      ],
    ),
  );
}

class PurgeResultPanel extends StatelessWidget {
  const PurgeResultPanel({super.key, required this.result});
  final PurgeResult result;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              result.partial
                  ? l10n.storagePartialResult
                  : l10n.storageCompleteResult,
              style: HyfaeText.label,
            ),
            Text(l10n.storageLogicalRemoved(result.uniqueObjectsRemoved)),
            Text(l10n.storageMediaRemoved(result.uniqueMediaItemsRemoved)),
            Text(
              l10n.storageLogicalBytesRemoved(
                formatStorageBytes(
                  result.logicalContentBytesRemoved +
                      result.mediaLogicalBytesRemoved,
                  l10n.localeName,
                ),
              ),
            ),
            Text(l10n.storageReusablePages(result.databasePagesNewlyReusable)),
            Text(
              l10n.storageActualDiskReduction(
                measurementText(
                  result.physicalBytesReclaimed,
                  l10n,
                  l10n.localeName,
                ),
              ),
            ),
            Text(l10n.storageNoAutomaticCompact, style: HyfaeText.bodySmall),
            for (final error in result.errors)
              Text(
                l10n.storagePartialError(
                  error.scope,
                  error.code,
                  error.message,
                ),
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
          ],
        ),
      ),
    );
  }
}

Future<RetentionPlan?> showRetentionLimitsDialog(
  BuildContext context, {
  String? scope,
  RetentionDefaultKind? defaultKind,
  RetentionLimits? current,
  required String title,
  VoidCallback? onManageSubscriptions,
  bool ageOnly = false,
  bool totalOnly = false,
}) {
  assert(!ageOnly || !totalOnly);
  return showDialog<RetentionPlan>(
    context: context,
    barrierDismissible: false,
    builder: (_) => _RetentionLimitsDialog(
      scope: scope,
      defaultKind: defaultKind,
      current: current,
      title: title,
      onManageSubscriptions: onManageSubscriptions,
      ageOnly: ageOnly,
      totalOnly: totalOnly,
    ),
  );
}

class _RetentionLimitsDialog extends ConsumerStatefulWidget {
  const _RetentionLimitsDialog({
    this.scope,
    this.defaultKind,
    this.current,
    required this.title,
    this.onManageSubscriptions,
    this.ageOnly = false,
    this.totalOnly = false,
  });
  final String? scope;
  final RetentionDefaultKind? defaultKind;
  final RetentionLimits? current;
  final String title;
  final VoidCallback? onManageSubscriptions;
  final bool ageOnly;
  final bool totalOnly;
  @override
  ConsumerState<_RetentionLimitsDialog> createState() =>
      _RetentionLimitsDialogState();
}

class _RetentionLimitsDialogState
    extends ConsumerState<_RetentionLimitsDialog> {
  late final TextEditingController _days = TextEditingController(
    text: widget.current?.maxAuthoredAgeSeconds == null
        ? ''
        : '${widget.current!.maxAuthoredAgeSeconds! ~/ 86400}',
  );
  late final TextEditingController _items = TextEditingController(
    text: widget.current?.maxUniqueItems?.toString() ?? '',
  );
  late final TextEditingController _media = TextEditingController(
    text: widget.current?.maxEvictableMediaBytes == null
        ? ''
        : '${widget.current!.maxEvictableMediaBytes! ~/ (1024 * 1024)}',
  );
  late final TextEditingController _total = TextEditingController(
    text: widget.current?.maxEvictableBytes == null
        ? ''
        : '${widget.current!.maxEvictableBytes! ~/ (1024 * 1024)}',
  );
  RetentionSetResult? _prepared;
  RetentionPlan? _result;
  Object? _error;
  bool _busy = false;
  bool _removeOverride = false;
  bool _setPending = false;

  @override
  void dispose() {
    _days.dispose();
    _items.dispose();
    _media.dispose();
    _total.dispose();
    super.dispose();
  }

  RetentionLimits? get _inheritedCurrent {
    final config = ref.read(retentionProvider).value;
    return switch (widget.defaultKind) {
      RetentionDefaultKind.global => config?.global,
      RetentionDefaultKind.person => config?.personDefaults,
      RetentionDefaultKind.tag => config?.tagDefaults,
      null =>
        widget.scope?.startsWith('person:') == true
            ? config?.personDefaults
            : config?.tagDefaults,
    };
  }

  bool get _showTotal =>
      widget.totalOnly || widget.defaultKind == RetentionDefaultKind.global;

  RetentionLimits get _limits => RetentionLimits(
    maxAuthoredAgeSeconds: _days.text.trim().isEmpty
        ? null
        : (int.tryParse(_days.text.trim()) ?? -1) * 86400,
    maxUniqueItems: _items.text.trim().isEmpty
        ? null
        : int.tryParse(_items.text.trim()) ?? -1,
    maxEvictableMediaBytes: _media.text.trim().isEmpty
        ? null
        : (int.tryParse(_media.text.trim()) ?? -1) * 1024 * 1024,
    maxEvictableBytes: !_showTotal
        ? widget.current?.maxEvictableBytes
        : _total.text.trim().isEmpty
        ? null
        : (int.tryParse(_total.text.trim()) ?? -1) * 1024 * 1024,
  );

  Future<void> _prepare() async {
    final l10n = AppLocalizations.of(context);
    final limits = _limits;
    final invalid =
        (limits.maxAuthoredAgeSeconds ?? 0) < 0 ||
        (limits.maxUniqueItems ?? 0) < 0 ||
        (limits.maxEvictableMediaBytes ?? 0) < 0 ||
        (limits.maxEvictableBytes ?? 0) < 0;
    if (invalid) {
      setState(() => _error = l10n.storageInvalidLimit);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final update = widget.scope != null
          ? RetentionUpdate(
              scope: widget.scope,
              limits: limits,
              removeScope: _removeOverride,
            )
          : RetentionUpdate(defaultKind: widget.defaultKind, limits: limits);
      final plan = await ref
          .read(retentionProvider.notifier)
          .previewRetentionPolicy(update);
      if (!mounted) return;
      setState(
        () => _prepared = RetentionSetResult(
          status: 'preview',
          config: plan.proposedConfig,
          plan: plan,
        ),
      );
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _cancelPrepared() async {
    // A normal preview is read-only. Only after set has prepared a pending
    // plan (or apply failed after that write) is backend cancellation needed.
    if (_setPending) {
      setState(() => _busy = true);
      try {
        final planId = _prepared?.plan?.planId ?? '';
        if (planId.isNotEmpty) {
          await ref.read(retentionProvider.notifier).cancel(planId);
        }
      } catch (error) {
        if (mounted) setState(() => _error = error);
        return;
      } finally {
        if (mounted) setState(() => _busy = false);
      }
    }
    if (mounted) Navigator.of(context).pop();
  }

  Future<void> _apply() async {
    final preview = _prepared?.plan;
    if (preview == null) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final update = widget.scope != null
        ? RetentionUpdate(
            scope: widget.scope,
            limits: _limits,
            removeScope: _removeOverride,
          )
        : RetentionUpdate(defaultKind: widget.defaultKind, limits: _limits);
    try {
      final prepared = await ref
          .read(retentionProvider.notifier)
          .updateRetentionPolicy(update);
      RetentionPlan? result = prepared.plan;
      if (prepared.status == 'pending-confirmation') {
        _setPending = true;
        final planId = result?.planId ?? '';
        if (planId.isEmpty) {
          throw StateError('retention.set returned no plan id');
        }
        result = await ref.read(retentionProvider.notifier).apply(planId);
      }
      if (result == null) throw StateError('retention.set returned no plan');
      if (mounted) setState(() => _result = result);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final plan = _prepared?.plan;
    return AlertDialog(
      scrollable: true,
      title: Text(widget.title),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: _result != null
              ? _ResultPlan(plan: _result!)
              : plan != null
              ? _PlanPreview(
                  plan: plan,
                  current: widget.current ?? _inheritedCurrent,
                  scope: widget.scope,
                  defaultKind: widget.defaultKind,
                  onManageSubscriptions: widget.onManageSubscriptions,
                )
              : Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    Text(
                      widget.ageOnly
                          ? l10n.sharingStorageAgeHelp
                          : widget.totalOnly
                          ? l10n.sharingStorageTotalHelp
                          : l10n.storageLimitsHelp,
                      style: HyfaeText.bodySmall,
                    ),
                    const SizedBox(height: HyfaeTokens.space3),
                    if (!widget.totalOnly)
                      _field(_days, l10n.storageAgeDays, l10n.storageAgeHint),
                    if (!widget.ageOnly && !widget.totalOnly)
                      _field(
                        _items,
                        l10n.storageUniqueItemLimit,
                        l10n.storageCountHint,
                      ),
                    if (!widget.ageOnly && !widget.totalOnly)
                      _field(
                        _media,
                        l10n.storageMediaLimitMiB,
                        l10n.storageMediaLimitHint,
                      ),
                    if (_showTotal)
                      _field(
                        _total,
                        l10n.sharingStorageTotalField,
                        widget.totalOnly ? '' : l10n.sharingStorageTotalHelp,
                      ),
                    if (widget.scope != null)
                      CheckboxListTile(
                        contentPadding: EdgeInsets.zero,
                        controlAffinity: ListTileControlAffinity.leading,
                        title: Text(l10n.storageRemoveOverride),
                        value: _removeOverride,
                        onChanged: _busy
                            ? null
                            : (bool? value) => setState(
                                () => _removeOverride = value ?? false,
                              ),
                      ),
                    if (!widget.totalOnly)
                      Text(
                        l10n.storageLeastRestrictive,
                        style: HyfaeText.bodySmall,
                      ),
                  ],
                ),
        ),
      ),
      actions: <Widget>[
        if (_result == null)
          TextButton(
            onPressed: _busy
                ? null
                : (plan == null
                      ? () => Navigator.of(context).pop()
                      : _cancelPrepared),
            child: Text(l10n.commonCancel),
          ),
        if (_error != null)
          Flexible(
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: HyfaeTokens.space2,
              ),
              child: Semantics(
                liveRegion: true,
                child: Text(
                  _error is String
                      ? _error.toString()
                      : l10n.storageActionFailed(_error.toString()),
                  style: HyfaeText.caption.copyWith(color: HyfaeTokens.red),
                ),
              ),
            ),
          ),
        if (_result != null)
          FilledButton(
            onPressed: () => Navigator.of(context).pop(_result),
            child: Text(l10n.commonClose),
          )
        else if (plan != null)
          FilledButton.icon(
            onPressed: _busy ? null : _apply,
            icon: _busy
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.check, size: 18),
            label: Text(_busy ? l10n.storageApplying : l10n.storageApplyLimits),
          )
        else
          FilledButton.icon(
            onPressed: _busy ? null : _prepare,
            icon: const Icon(Icons.preview_outlined, size: 18),
            label: Text(
              _busy ? l10n.storagePreviewLoading : l10n.storageReviewChanges,
            ),
          ),
      ],
    );
  }

  Widget _field(TextEditingController controller, String label, String hint) =>
      Padding(
        padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
        child: TextField(
          controller: controller,
          enabled: !_busy && !_removeOverride,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(
            labelText: label,
            helperText: hint,
            border: const OutlineInputBorder(),
          ),
        ),
      );
}

class _PlanPreview extends StatelessWidget {
  const _PlanPreview({
    required this.plan,
    this.current,
    this.scope,
    this.defaultKind,
    this.onManageSubscriptions,
  });
  final RetentionPlan plan;
  final RetentionLimits? current;
  final String? scope;
  final RetentionDefaultKind? defaultKind;
  final VoidCallback? onManageSubscriptions;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final proposed = widgetLimit(plan);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Text(
          l10n.storageCurrentProposed(
            _limitsText(current, l10n),
            _limitsText(proposed, l10n),
          ),
          style: HyfaeText.bodySmall,
        ),
        const SizedBox(height: HyfaeTokens.space3),
        Text(l10n.storageSelectedUnique(plan.uniqueCandidateCount)),
        Text(l10n.storageExcessItems(plan.excessUniqueItems)),
        Text(
          l10n.storageMediaCapChange(
            formatStorageBytes(
              plan.currentEvictableMediaBytes,
              l10n.localeName,
            ),
            formatStorageBytes(plan.targetEvictableMediaBytes, l10n.localeName),
          ),
        ),
        if (plan.mediaState == 'unavailable')
          Text(
            l10n.storageMediaMeasurementUnavailable,
            style: HyfaeText.bodySmall,
          ),
        Text(
          l10n.storageProtectedNotDeleted(
            plan.protectedCount + plan.execution.skippedProtected,
          ),
        ),
        if (plan.likelyRefetchCount > 0)
          Text(l10n.storageLikelyRefetch(plan.likelyRefetchCount)),
        if (plan.likelyRefetchCount > 0 && onManageSubscriptions != null)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: onManageSubscriptions,
              icon: const Icon(Icons.subscriptions_outlined, size: 18),
              label: Text(l10n.storageManageSubscriptions),
            ),
          ),
        Text(l10n.storageRefetchNotGuaranteed, style: HyfaeText.bodySmall),
        for (final scope in plan.scopes)
          Text(
            l10n.storageControllingScope(
              scope.scope,
              scope.explicit ? 'true' : 'false',
            ),
            style: HyfaeText.bodySmall,
          ),
      ],
    );
  }

  RetentionLimits widgetLimit(RetentionPlan plan) {
    final selectedScope = scope;
    if (selectedScope != null) {
      return plan.proposedConfig.scopes[selectedScope] ??
          const RetentionLimits();
    }
    return switch (defaultKind) {
      RetentionDefaultKind.person => plan.proposedConfig.personDefaults,
      RetentionDefaultKind.tag => plan.proposedConfig.tagDefaults,
      RetentionDefaultKind.global || null => plan.proposedConfig.global,
    };
  }

  String _limitsText(RetentionLimits? limits, AppLocalizations l10n) {
    if (limits == null) return l10n.storageInherited;
    return l10n.storageLimitsSummary(
      limits.maxAuthoredAgeSeconds == null
          ? l10n.storageInherited
          : '${limits.maxAuthoredAgeSeconds! ~/ 86400}',
      limits.maxUniqueItems?.toString() ?? l10n.storageInherited,
      limits.maxEvictableMediaBytes == null
          ? l10n.storageInherited
          : formatStorageBytes(limits.maxEvictableMediaBytes!, l10n.localeName),
    );
  }
}

class _ResultPlan extends StatelessWidget {
  const _ResultPlan({required this.plan});
  final RetentionPlan plan;
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Text(
          plan.partial ? l10n.storagePartialResult : l10n.storageLimitsApplied,
          style: HyfaeText.label,
        ),
        Text(l10n.storageLogicalRemoved(plan.execution.logicalRemoved)),
        Text(l10n.storageProtectedNotDeleted(plan.execution.skippedProtected)),
        Text(
          l10n.storageMediaBytesRemoved(
            formatStorageBytes(plan.mediaRemovedBytes, l10n.localeName),
          ),
        ),
        Text(l10n.storagePhysicalSavingsNotClaimed, style: HyfaeText.bodySmall),
        for (final error in plan.execution.partialFailures)
          Text(
            error,
            style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
          ),
      ],
    );
  }
}

Future<CompactResult?> showStorageCompactDialog(BuildContext context) async {
  final result = await showDialog<CompactResult>(
    context: context,
    barrierDismissible: false,
    builder: (_) => const _CompactDialog(),
  );
  if (context.mounted) {
    invalidateStorage(ProviderScope.containerOf(context));
  }
  return result;
}

class _CompactDialog extends ConsumerStatefulWidget {
  const _CompactDialog();
  @override
  ConsumerState<_CompactDialog> createState() => _CompactDialogState();
}

class _CompactDialogState extends ConsumerState<_CompactDialog> {
  CompactResult? _result;
  Object? _error;
  bool _running = false;

  Future<void> _run() async {
    setState(() {
      _running = true;
      _error = null;
    });
    try {
      final result = await ref.read(storageServiceProvider).compact();
      if (mounted) setState(() => _result = result);
    } catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _running = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final result = _result;
    return AlertDialog(
      scrollable: true,
      title: Text(l10n.storageCompactTitle),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.storageCompactWarning, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            if (_running) ...<Widget>[
              const LinearProgressIndicator(),
              const SizedBox(height: HyfaeTokens.space2),
              Semantics(
                liveRegion: true,
                child: Text(l10n.storageCompactRunning),
              ),
            ],
            if (_error != null)
              Text(
                l10n.storageActionFailed(_error.toString()),
                style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
              ),
            if (result != null) ...<Widget>[
              Text(
                l10n.storageCompactState(result.state),
                style: HyfaeText.label,
              ),
              Text(
                l10n.storageWorkingSpace(
                  measurementText(
                    result.workingSpaceEstimate,
                    l10n,
                    l10n.localeName,
                  ),
                ),
              ),
              for (final progress in result.progress)
                Text(
                  l10n.storageCompactProgress(progress.stage, progress.state),
                ),
              Text(
                l10n.storageActualDiskReduction(
                  measurementText(
                    result.physicalBytesReclaimed,
                    l10n,
                    l10n.localeName,
                  ),
                ),
              ),
              Text(
                l10n.storageCompactEqualityWarning,
                style: HyfaeText.bodySmall,
              ),
              for (final error in result.errors)
                Text(
                  l10n.storagePartialError(
                    error.scope,
                    error.code,
                    error.message,
                  ),
                  style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.red),
                ),
            ],
          ],
        ),
      ),
      actions: <Widget>[
        if (!_running)
          TextButton(
            onPressed: () => Navigator.of(context).pop(result),
            child: Text(result == null ? l10n.commonCancel : l10n.commonClose),
          ),
        if (result == null)
          FilledButton.icon(
            onPressed: _running ? null : _run,
            icon: const Icon(Icons.compress, size: 18),
            label: Text(
              _running ? l10n.storageCompactRunning : l10n.storageCompactStart,
            ),
          ),
      ],
    );
  }
}
