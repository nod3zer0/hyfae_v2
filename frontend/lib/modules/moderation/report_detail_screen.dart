import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/post_screen.dart';
import '../feed/widgets/moderation_evidence_picker.dart';
import 'connected_models.dart';
import 'connected_providers.dart';
import 'connected_widgets.dart';
import 'curated_list_detail_screen.dart';
import 'curated_list_picker.dart';
import 'label_response_sheet.dart';

class ReportDetailScreen extends ConsumerWidget {
  const ReportDetailScreen({super.key, required this.reportEventId});
  final String reportEventId;

  Future<void> _propose(BuildContext context, WidgetRef ref) async {
    final lists = await showCuratedListPicker(context);
    if (lists.isEmpty || !context.mounted) return;
    try {
      await proposeReportToLists(
        ref,
        reportEventId: reportEventId,
        lists: lists,
      );
      ref.invalidate(reportDetailProvider(reportEventId));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _vote(
    BuildContext context,
    WidgetRef ref,
    PersonReportLabel label,
    bool agree,
  ) async {
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationVotePerson,
        payload: {
          'labelEventId': label.eventId,
          'labeler': label.labelerPubkey,
          'namespace': label.namespace,
          'value': label.value,
          'agree': agree,
        },
      );
      ref.invalidate(reportDetailProvider(reportEventId));
      ref.invalidate(networkContextProvider(label.subjectPubkey));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _respond(
    BuildContext context,
    WidgetRef ref,
    PersonReportLabel label,
  ) async {
    final controller = TextEditingController();
    final text = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(AppLocalizations.of(dialogContext).reportResponseTitle),
        content: TextField(
          controller: controller,
          autofocus: true,
          minLines: 3,
          maxLines: 6,
          decoration: InputDecoration(
            hintText: AppLocalizations.of(dialogContext).reportResponseHint,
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
    if (text == null || text.isEmpty || !context.mounted) return;
    try {
      await connectedModerationCommand(
        ref,
        operation: BackendEndpoints.moderationReportResponse,
        payload: {'reportEventId': reportEventId, 'reason': text},
      );
      ref.invalidate(reportDetailProvider(reportEventId));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  Future<void> _addEvidence(
    BuildContext context,
    WidgetRef ref,
    PersonReportLabel label,
  ) async {
    final selected = await EvidencePickerSheet.show(
      context,
      label.subjectPubkey,
    );
    if (selected.isEmpty || !context.mounted) return;
    try {
      for (final noteId in selected) {
        await connectedModerationCommand(
          ref,
          operation: BackendEndpoints.moderationFlag,
          payload: {
            'postId': noteId,
            'namespace': label.namespace,
            'value': label.value,
            'reason': label.reason,
          },
        );
        await pinEvidence(
          ref.read(engineProvider),
          noteId: noteId,
          value: label.value,
        );
      }
      ref.invalidate(reportDetailProvider(reportEventId));
    } catch (error) {
      if (context.mounted) showConnectedError(context, error);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final async = ref.watch(reportDetailProvider(reportEventId));
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.reportDetailTitle)),
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: TextButton(
            onPressed: () =>
                ref.invalidate(reportDetailProvider(reportEventId)),
            child: Text(l10n.commonRetry),
          ),
        ),
        data: (detail) {
          final label = detail.label;
          return ListView(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            children: [
              ConnectedSection(
                title: label.value,
                subtitle: label.reason,
                children: [
                  const SizedBox(height: HyfaeTokens.space2),
                  ConnectedPersonName(
                    person: NetworkPerson(
                      pubkey: label.labelerPubkey,
                      distance: 0,
                    ),
                  ),
                  Text(
                    l10n.reportDetailVotes(
                      detail.agreeVoters.length,
                      detail.disagreeVoters.length,
                    ),
                    style: HyfaeText.bodySmall,
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Wrap(
                    spacing: HyfaeTokens.space2,
                    runSpacing: HyfaeTokens.space2,
                    children: [
                      if (self != label.labelerPubkey) ...[
                        FilledButton.tonalIcon(
                          onPressed: () => _vote(context, ref, label, true),
                          icon: const Icon(Icons.check),
                          label: Text(l10n.reportAgree),
                        ),
                        OutlinedButton.icon(
                          onPressed: () => _vote(context, ref, label, false),
                          icon: const Icon(Icons.close),
                          label: Text(l10n.reportDisagree),
                        ),
                      ],
                      OutlinedButton.icon(
                        onPressed: () => _propose(context, ref),
                        icon: const Icon(Icons.playlist_add),
                        label: Text(l10n.reportProposeToList),
                      ),
                      OutlinedButton.icon(
                        onPressed: () => _addEvidence(context, ref, label),
                        icon: const Icon(Icons.attach_file),
                        label: Text(l10n.reportAddEvidence),
                      ),
                      if (self == label.subjectPubkey)
                        OutlinedButton.icon(
                          onPressed: () => _respond(context, ref, label),
                          icon: const Icon(Icons.reply),
                          label: Text(l10n.reportRespond),
                        ),
                      TextButton.icon(
                        onPressed: () => LabelResponseSheet.show(
                          context,
                          value: label.value,
                          target: 'person',
                        ),
                        icon: const Icon(Icons.tune),
                        label: Text(l10n.labelChangeResponse),
                      ),
                    ],
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.reportEvidenceTitle,
                children: [
                  if (detail.evidence.isEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(l10n.reportEvidenceEmpty),
                    ),
                  for (final evidence in detail.evidence)
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      leading: const Icon(Icons.description_outlined),
                      title: Text(shortPubkey(evidence.postId)),
                      trailing: const Icon(Icons.chevron_right),
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => PostScreen(postId: evidence.postId),
                        ),
                      ),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.reportResponsesTitle,
                children: [
                  if (detail.responses.isEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(l10n.reportResponsesEmpty),
                    ),
                  for (final response in detail.responses)
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(response.reason),
                      subtitle: ConnectedPersonKey(pubkey: response.author),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space3),
              ConnectedSection(
                title: l10n.reportListCitations,
                children: [
                  if (detail.citations.isEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                      child: Text(l10n.reportListCitationsEmpty),
                    ),
                  for (final citation in detail.citations)
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      leading: const Icon(Icons.playlist_play),
                      title: Text(citation.listId),
                      subtitle: Text(citation.note),
                      trailing: const Icon(Icons.chevron_right),
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => CuratedListDetailScreen(
                            listRef: CuratedListRef(
                              author: citation.author,
                              listId: citation.listId,
                            ),
                          ),
                        ),
                      ),
                    ),
                ],
              ),
              if (detail.proposals.isNotEmpty) ...[
                const SizedBox(height: HyfaeTokens.space3),
                ConnectedSection(
                  title: l10n.reportListProposals,
                  children: [
                    for (final proposal in detail.proposals)
                      ListTile(
                        contentPadding: EdgeInsets.zero,
                        title: Text('${proposal.action} · ${proposal.listId}'),
                        subtitle: Text(proposal.reason),
                        onTap: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => CuratedListDetailScreen(
                              listRef: CuratedListRef(
                                author: proposal.listAuthor,
                                listId: proposal.listId,
                              ),
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ],
            ],
          );
        },
      ),
    );
  }
}
