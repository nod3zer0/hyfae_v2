import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'sync_conflicts_provider.dart';

class SyncConflictsScreen extends ConsumerWidget {
  const SyncConflictsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final conflicts = ref.watch(syncConflictsProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.devicesReviewConflicts)),
      body: conflicts.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: Text(l10n.devicesLoadFailed)),
        data: (items) => ListView(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(l10n.devicesConflictIntro, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            if (items.isEmpty)
              Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space5),
                child: Text(l10n.devicesNoConflicts),
              )
            else
              for (final conflict in items) _ConflictCard(conflict: conflict),
          ],
        ),
      ),
    );
  }
}

class _ConflictCard extends ConsumerStatefulWidget {
  const _ConflictCard({required this.conflict});

  final SyncConflictView conflict;

  @override
  ConsumerState<_ConflictCard> createState() => _ConflictCardState();
}

class _ConflictCardState extends ConsumerState<_ConflictCard> {
  bool _busy = false;

  Future<void> _review() async {
    setState(() => _busy = true);
    try {
      await reviewSyncConflict(ref, widget.conflict);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final conflict = widget.conflict;
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: ExpansionTile(
        title: Text('${conflict.stream} / ${conflict.recordId}'),
        subtitle: Text(
          conflict.reviewed
              ? l10n.devicesReviewed
              : l10n.devicesConflictRevision(
                  conflict.conflicting.deviceId,
                  conflict.conflicting.revision,
                ),
        ),
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                _RecordComparison(
                  title: l10n.devicesCanonicalRecord,
                  record: conflict.canonical,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                _RecordComparison(
                  title: l10n.devicesConflictingRecord,
                  record: conflict.conflicting,
                ),
                if (!conflict.reviewed) ...<Widget>[
                  const SizedBox(height: HyfaeTokens.space3),
                  FilledButton.icon(
                    onPressed: _busy ? null : _review,
                    icon: const Icon(Icons.check),
                    label: Text(l10n.devicesMarkReviewed),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _RecordComparison extends StatelessWidget {
  const _RecordComparison({required this.title, required this.record});

  final String title;
  final SyncRecordView? record;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final current = record;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(title, style: HyfaeText.label),
        if (current == null)
          Text(l10n.devicesNoCanonical, style: HyfaeText.bodySmall)
        else ...<Widget>[
          SelectableText(
            l10n.devicesConflictRevision(current.deviceId, current.revision),
            style: HyfaeText.bodySmall,
          ),
          if (current.deleted)
            Text(l10n.devicesConflictDeleted, style: HyfaeText.bodySmall),
          const SizedBox(height: HyfaeTokens.space2),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            color: HyfaeColors.card,
            child: SelectableText(
              _recordPayload(current),
              style: HyfaeText.bodySmall.copyWith(fontFamily: 'monospace'),
            ),
          ),
        ],
      ],
    );
  }
}

String _recordPayload(SyncRecordView record) {
  final value = record.rawEvent.isNotEmpty
      ? _decode(record.rawEvent)
      : record.payload;
  return const JsonEncoder.withIndent('  ').convert(value);
}

Object? _decode(String raw) {
  try {
    return jsonDecode(raw);
  } catch (_) {
    return raw;
  }
}
