import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/widgets/moderation_sheet.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'curated_list_editor_sheet.dart';
import 'curated_list_picker.dart';
import 'report_detail_screen.dart';

class CuratedListDetailScreen extends ConsumerWidget {
  const CuratedListDetailScreen({super.key, required this.listRef});
  final CuratedListRef listRef;

  Future<void> _subscribe(
    BuildContext context,
    WidgetRef ref,
    String policy,
  ) async {
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationCuratedListSubscribe,
        payload: {
          'author': listRef.author,
          'listId': listRef.listId,
          'policy': policy,
        },
      );
      ref.invalidate(curatedListDetailProvider(listRef));
      ref.invalidate(curatedListsProvider);
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _decide(
    BuildContext context,
    WidgetRef ref,
    ModerationProposal proposal,
    bool accept,
  ) async {
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationCuratedListDecide,
        payload: {
          'proposalEventId': proposal.eventId,
          'accept': accept,
          'note': '',
        },
      );
      ref.invalidate(curatedListDetailProvider(listRef));
      ref.invalidate(reportDetailProvider(proposal.reportEventId));
      ref.invalidate(networkContextProvider(proposal.subjectPubkey));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _proposeRemoval(
    BuildContext context,
    WidgetRef ref,
    CuratedListEntry entry,
  ) async {
    try {
      await proposeReportToLists(
        ref,
        reportEventId: entry.reportEventId,
        lists: {listRef},
        action: 'remove',
      );
      ref.invalidate(curatedListDetailProvider(listRef));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _addAccount(BuildContext context) async {
    final controller = TextEditingController();
    final pubkey = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(AppLocalizations.of(dialogContext).listAddAccountTitle),
        content: TextField(
          controller: controller,
          autofocus: true,
          decoration: InputDecoration(
            hintText: AppLocalizations.of(dialogContext).listAddAccountHint,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(),
            child: Text(AppLocalizations.of(dialogContext).commonCancel),
          ),
          FilledButton(
            onPressed: () =>
                Navigator.of(dialogContext).pop(controller.text.trim()),
            child: Text(AppLocalizations.of(dialogContext).commonSave),
          ),
        ],
      ),
    );
    if (pubkey == null || pubkey.isEmpty || !context.mounted) return;
    await ModerationSheet.show(
      context,
      subjectPubkey: pubkey,
      authorNickname: shortPubkey(pubkey),
      proposalList: listRef,
    );
  }

  CuratedListRef? _parseCoordinate(String coordinate) {
    final parts = coordinate.split(':');
    if (parts.length != 3 || parts[0] != '30012') return null;
    return CuratedListRef(author: parts[1], listId: parts[2]);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final async = ref.watch(curatedListDetailProvider(listRef));
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.curatedListDetailTitle)),
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: TextButton(
            onPressed: () => ref.invalidate(curatedListDetailProvider(listRef)),
            child: Text(l10n.commonRetry),
          ),
        ),
        data: (detail) {
          final list = detail.list;
          final pending = detail.proposals
              .where((row) => row.decision == null)
              .toList(growable: false);
          final decided = detail.proposals
              .where((row) => row.decision != null)
              .toList(growable: false);
          return ListView(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            children: [
              ConnectedSection(
                title: list.name,
                subtitle: list.scope,
                children: [
                  if (list.policy.isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(list.policy, style: HyfaeText.bodySmall),
                    ),
                  if (list.forkedFrom.isNotEmpty)
                    TextButton.icon(
                      onPressed: () {
                        final source = _parseCoordinate(list.forkedFrom);
                        if (source == null) return;
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) =>
                                CuratedListDetailScreen(listRef: source),
                          ),
                        );
                      },
                      icon: const Icon(Icons.fork_left),
                      label: Text(l10n.curatedListForkedFrom),
                    ),
                  const SizedBox(height: HyfaeTokens.space2),
                  DropdownButtonFormField<String>(
                    isExpanded: true,
                    initialValue: list.subscription,
                    decoration: InputDecoration(
                      labelText: l10n.curatedListLocalPolicy,
                      helperText: l10n.curatedListLocalPolicyExplainer,
                      helperMaxLines: 2,
                    ),
                    items: [
                      DropdownMenuItem(
                        value: '',
                        child: Text(l10n.listPolicyOff),
                      ),
                      DropdownMenuItem(
                        value: 'evidence',
                        child: Text(l10n.listPolicyEvidence),
                      ),
                      DropdownMenuItem(
                        value: 'annotate',
                        child: Text(l10n.listPolicyAnnotate),
                      ),
                      DropdownMenuItem(
                        value: 'collapse',
                        child: Text(l10n.listPolicyCollapse),
                      ),
                      DropdownMenuItem(
                        value: 'hide',
                        child: Text(l10n.listPolicyHide),
                      ),
                    ],
                    onChanged: (value) => _subscribe(context, ref, value ?? ''),
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Wrap(
                    spacing: HyfaeTokens.space2,
                    runSpacing: HyfaeTokens.space2,
                    children: [
                      FilledButton.icon(
                        onPressed: () => _addAccount(context),
                        icon: const Icon(Icons.person_add),
                        label: Text(l10n.listAddAccount),
                      ),
                      OutlinedButton.icon(
                        onPressed: () => CuratedListEditorSheet.show(
                          context,
                          forkSource: list,
                        ),
                        icon: const Icon(Icons.fork_left),
                        label: Text(l10n.listForkAction),
                      ),
                      if (self == list.author)
                        OutlinedButton.icon(
                          onPressed: () => CuratedListEditorSheet.show(
                            context,
                            existing: list,
                          ),
                          icon: const Icon(Icons.edit),
                          label: Text(l10n.listEditAction),
                        ),
                    ],
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.curatedListEntriesCount(list.entries.length),
                children: [
                  if (list.entries.isEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(l10n.curatedListEntriesEmpty),
                    ),
                  for (final entry in list.entries)
                    SizedBox(
                      width: double.infinity,
                      child: Card(
                        elevation: 0,
                        color: HyfaeTokens.surface,
                        child: Padding(
                          padding: const EdgeInsets.all(HyfaeTokens.space2),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(entry.value, style: HyfaeText.heading),
                              ConnectedPersonKey(pubkey: entry.subjectPubkey),
                              if (entry.note.isNotEmpty) Text(entry.note),
                              Wrap(
                                spacing: HyfaeTokens.space2,
                                children: [
                                  TextButton(
                                    onPressed: () => Navigator.of(context).push(
                                      MaterialPageRoute<void>(
                                        builder: (_) => ReportDetailScreen(
                                          reportEventId: entry.reportEventId,
                                        ),
                                      ),
                                    ),
                                    child: Text(l10n.curatedListOpenReport),
                                  ),
                                  TextButton(
                                    onPressed: () =>
                                        _proposeRemoval(context, ref, entry),
                                    child: Text(l10n.curatedListProposeRemoval),
                                  ),
                                ],
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.curatedListPendingProposals(pending.length),
                children: [
                  if (pending.isEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(l10n.curatedListNoPending),
                    ),
                  for (final row in pending) ...[
                    _ProposalRow(
                      row: row,
                      onOpen: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => ReportDetailScreen(
                            reportEventId: row.proposal.reportEventId,
                          ),
                        ),
                      ),
                    ),
                    if (self == list.author)
                      Wrap(
                        spacing: HyfaeTokens.space2,
                        children: [
                          FilledButton.tonal(
                            onPressed: () =>
                                _decide(context, ref, row.proposal, true),
                            child: Text(l10n.curatedListAccept),
                          ),
                          OutlinedButton(
                            onPressed: () =>
                                _decide(context, ref, row.proposal, false),
                            child: Text(l10n.curatedListReject),
                          ),
                        ],
                      ),
                  ],
                ],
              ),
              if (decided.isNotEmpty) ...[
                const SizedBox(height: HyfaeTokens.space3),
                ConnectedSection(
                  title: l10n.curatedListDecisions,
                  children: [
                    for (final row in decided)
                      _ProposalRow(
                        row: row,
                        onOpen: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => ReportDetailScreen(
                              reportEventId: row.proposal.reportEventId,
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ],
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.curatedListRevisionHistory,
                children: [
                  for (var i = detail.revisions.length - 1; i >= 0; i--)
                    _RevisionDiff(revisions: detail.revisions, index: i),
                ],
              ),
            ],
          );
        },
      ),
    );
  }
}

class _ProposalRow extends StatelessWidget {
  const _ProposalRow({required this.row, required this.onOpen});
  final CuratedListProposal row;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final decision = row.decision;
    return ListTile(
      contentPadding: EdgeInsets.zero,
      title: Text('${row.proposal.action} · ${row.proposal.reason}'),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ConnectedPersonKey(pubkey: row.proposal.author),
          if (decision != null)
            Text(
              decision.accept
                  ? l10n.curatedListAccepted
                  : l10n.curatedListRejected,
            ),
        ],
      ),
      trailing: const Icon(Icons.chevron_right),
      onTap: onOpen,
    );
  }
}

class _RevisionDiff extends StatelessWidget {
  const _RevisionDiff({required this.revisions, required this.index});
  final List<CuratedListRevision> revisions;
  final int index;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final revision = revisions[index];
    final previous = index > 0
        ? revisions[index - 1].entries
        : <CuratedListEntry>[];
    final currentIds = revision.entries.map((row) => row.reportEventId).toSet();
    final previousIds = previous.map((row) => row.reportEventId).toSet();
    final added = currentIds.difference(previousIds).toList()..sort();
    final removed = previousIds.difference(currentIds).toList()..sort();
    return ExpansionTile(
      tilePadding: EdgeInsets.zero,
      title: Text(
        MaterialLocalizations.of(context).formatMediumDate(
          DateTime.fromMillisecondsSinceEpoch(revision.createdAt * 1000),
        ),
      ),
      subtitle: Text(
        l10n.curatedListRevisionDiff(added.length, removed.length),
      ),
      children: [
        for (final id in added)
          Align(
            alignment: Alignment.centerLeft,
            child: Text('+ ${shortPubkey(id)}', style: HyfaeText.caption),
          ),
        for (final id in removed)
          Align(
            alignment: Alignment.centerLeft,
            child: Text('- ${shortPubkey(id)}', style: HyfaeText.caption),
          ),
        if (added.isEmpty && removed.isEmpty)
          Align(
            alignment: Alignment.centerLeft,
            child: Text(l10n.curatedListMetadataOnly),
          ),
      ],
    );
  }
}
