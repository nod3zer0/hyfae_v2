import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/comment_thread_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/comment_thread_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'wiki_diff_screen.dart';
import 'wiki_edit_screen.dart';
import 'wiki_providers.dart';

/// Incoming/outgoing kind:8819 merge requests — the review surface for
/// the "publish this fork back to the original author" loop. Incoming:
/// proposals other authors have sent asking you to adopt their fork as your
/// article's new head. Outgoing: proposals you've sent to other authors, and
/// whether they've responded. The screen is article-scoped when [article] is
/// given; without it (opened from outside an article), it lists the whole inbox.
class WikiMergeRequestsScreen extends StatelessWidget {
  const WikiMergeRequestsScreen({super.key, this.article});

  final WikiArticleRef? article;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.wikiMergeRequestsTitle),
          bottom: TabBar(
            tabs: <Widget>[
              Tab(text: l10n.wikiMergeTabIncoming),
              Tab(text: l10n.wikiMergeTabOutgoing),
            ],
          ),
        ),
        body: TabBarView(
          children: <Widget>[
            _MergeRequestList(
              article: article,
              direction: WikiMergeDirection.incoming,
            ),
            _MergeRequestList(
              article: article,
              direction: WikiMergeDirection.outgoing,
            ),
          ],
        ),
      ),
    );
  }
}

class _MergeRequestList extends ConsumerWidget {
  const _MergeRequestList({required this.article, required this.direction});

  final WikiArticleRef? article;
  final WikiMergeDirection direction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<WikiMergeRequest> all = ref.watch(
      wikiMergeRequestsProvider(direction),
    );
    final WikiMergeRequestsController controller = ref.read(
      wikiMergeRequestsProvider(direction).notifier,
    );
    final List<WikiMergeRequest> items = article == null
        ? all
        : all
              .where(
                (WikiMergeRequest mr) =>
                    mr.targetDTag == article!.dTag &&
                    mr.targetAuthorPub == article!.authorPubkey,
              )
              .toList(growable: false);

    if (items.isEmpty) {
      // Pull-to-refresh even on empty: a failed mergeInbox query reads
      // as empty (the provider's documented degrade), and this list is
      // the only retry control the screen has.
      return RefreshIndicator(
        onRefresh: () =>
            ref.read(wikiMergeRequestsProvider(direction).notifier).refresh(),
        child: ListView(
          children: <Widget>[
            SizedBox(
              height: MediaQuery.of(context).size.height * 0.6,
              child: Center(
                child: Text(
                  direction == WikiMergeDirection.incoming
                      ? l10n.wikiMergeEmptyIncoming
                      : l10n.wikiMergeEmptyOutgoing,
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 12,
                  ),
                  textAlign: TextAlign.center,
                ),
              ),
            ),
            if (controller.hasMore)
              OutlinedButton(
                onPressed: controller.loadMore,
                child: Text(l10n.wikiLoadMore),
              ),
          ],
        ),
      );
    }

    return RefreshIndicator(
      onRefresh: () =>
          ref.read(wikiMergeRequestsProvider(direction).notifier).refresh(),
      child: ListView.builder(
        padding: const EdgeInsets.all(10),
        itemCount: items.length + (controller.hasMore ? 1 : 0),
        itemBuilder: (BuildContext context, int index) {
          if (index == items.length) {
            return OutlinedButton(
              onPressed: controller.loadMore,
              child: Text(l10n.wikiLoadMore),
            );
          }
          final WikiMergeRequest mr = items[index];
          return _MergeRequestCard(
            mr: mr,
            direction: direction,
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) =>
                    _MergeRequestDetailScreen(mr: mr, direction: direction),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _MergeRequestCard extends StatelessWidget {
  const _MergeRequestCard({
    required this.mr,
    required this.direction,
    required this.onTap,
  });

  final WikiMergeRequest mr;
  final WikiMergeDirection direction;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String counterparty = direction == WikiMergeDirection.incoming
        ? mr.proposerPub
        : mr.targetAuthorPub;

    return GestureDetector(
      onTap: onTap,
      child: Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    direction == WikiMergeDirection.incoming
                        ? l10n.wikiProposedBy(_shorten(counterparty))
                        : l10n.wikiProposedTo(_shorten(counterparty)),
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                      fontWeight: FontWeight.w500,
                    ),
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                _VerdictChip(verdict: mr.verdict),
              ],
            ),
            if (mr.message.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                mr.message,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 11,
                  height: 1.4,
                ),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
              ),
            ],
          ],
        ),
      ),
    );
  }

  String _shorten(String pub) =>
      pub.length <= 12 ? pub : '${pub.substring(0, 8)}…';
}

class _VerdictChip extends StatelessWidget {
  const _VerdictChip({required this.verdict});

  final String verdict;

  @override
  Widget build(BuildContext context) {
    final Color color = switch (verdict) {
      'accept' => HyfaeColors.accent,
      'reject' => HyfaeColors.red,
      _ => HyfaeColors.amber,
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color, width: 0.5),
      ),
      child: Text(
        verdict,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _MergeRequestDetailScreen extends ConsumerWidget {
  const _MergeRequestDetailScreen({required this.mr, required this.direction});

  final WikiMergeRequest mr;
  final WikiMergeDirection direction;

  /// A merge response is a published event the user believes happened - a
  /// silent failure would leave the request looking untouched. Red snackbar
  /// on error (the house pattern from 22).
  Future<void> _respond(
    BuildContext context,
    WidgetRef ref,
    String eventId, {
    required bool accept,
    bool adopt = false,
  }) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(wikiMergeRequestsProvider(WikiMergeDirection.incoming).notifier)
          .respond(eventId, accept: accept, adopt: adopt);
    } on Exception catch (e) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.wikiRespondFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool canRespond =
        direction == WikiMergeDirection.incoming && mr.verdict == 'pending';
    final bool canApply =
        direction == WikiMergeDirection.incoming && mr.verdict == 'accept';

    return Scaffold(
      appBar: AppBar(title: Text(l10n.wikiProposedUpdateTitle)),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            if (mr.message.isNotEmpty) ...<Widget>[
              Text(
                mr.message,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 13,
                  height: 1.5,
                ),
              ),
              const SizedBox(height: 16),
            ],
            OutlinedButton.icon(
              onPressed: () async {
                final String? resolved = await Navigator.of(context)
                    .push<String>(
                      MaterialPageRoute<String>(
                        builder: (_) => WikiDiffScreen(
                          primaryLabel: l10n.wikiMergeDiffOriginal,
                          primaryContent: mr.baseContent ?? '',
                          alternateLabel: l10n.wikiMergeDiffProposed,
                          alternateContent: mr.proposedContent ?? '',
                        ),
                      ),
                    );
                // Only the target author, after accepting, can actually publish a
                // resolution - a pending/outgoing view is comparison-only.
                if (resolved == null || !canApply || !context.mounted) return;
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => WikiEditScreen(
                      article: WikiArticleRef(
                        authorPubkey: mr.targetAuthorPub,
                        dTag: mr.targetDTag,
                      ),
                      initialTitle: mr.proposedTitle,
                      initialContent: resolved,
                    ),
                  ),
                );
              },
              icon: const Icon(Icons.compare_arrows),
              label: Text(l10n.wikiMergeViewDiff),
            ),
            const SizedBox(height: 24),
            if (canRespond)
              Row(
                children: <Widget>[
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () =>
                          _respond(context, ref, mr.eventId, accept: false),
                      child: Text(l10n.wikiMergeReject),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: FilledButton(
                      // Adopt: the verdict and the "apply" step in one — the
                      // proposed revision's content is published as the
                      // target author's own next revision.
                      onPressed: () => _respond(
                        context,
                        ref,
                        mr.eventId,
                        accept: true,
                        adopt: true,
                      ),
                      child: Text(l10n.wikiMergeAcceptAndAdopt),
                    ),
                  ),
                ],
              ),
            const SizedBox(height: 24),
            const Divider(color: HyfaeColors.border),
            const SizedBox(height: 8),
            // rootAuthorPub is the merge request's own author (the proposer, who
            // signed the kind:8819 event), not the target author.
            CommentThreadWidget(
              root: CommentRoot(
                eventId: mr.eventId,
                kind: 8819,
                authorPub: mr.proposerPub,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
