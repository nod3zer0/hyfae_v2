import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart';
import '../../../shared/widgets/copyable_error_text.dart';
import '../wiki_collaboration_provider.dart';
import '../wiki_diff_screen.dart';
import '../wiki_providers.dart';

/// Git-blame-like provenance for the lines of the displayed immutable revision.
class WikiLineAuthorsView extends ConsumerStatefulWidget {
  const WikiLineAuthorsView({
    super.key,
    required this.revision,
    required this.availableRevisions,
  });

  final WikiRevision revision;
  final List<WikiRevision> availableRevisions;

  @override
  ConsumerState<WikiLineAuthorsView> createState() =>
      _WikiLineAuthorsViewState();
}

class _WikiLineAuthorsViewState extends ConsumerState<WikiLineAuthorsView> {
  final ScrollController _scrollController = ScrollController();

  WikiRevision get revision => widget.revision;
  List<WikiRevision> get availableRevisions => widget.availableRevisions;

  @override
  void didUpdateWidget(covariant WikiLineAuthorsView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.revision.id == widget.revision.id) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && _scrollController.hasClients) {
        _scrollController.jumpTo(0);
      }
    });
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiBlameState state = ref.watch(wikiBlameProvider(revision.id));
    if (state.loading && state.lines.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    if (state.error != null && state.lines.isEmpty) {
      return Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              CopyableErrorText(l10n.wikiBlameLoadFailed(state.error!)),
              const SizedBox(height: HyfaeTokens.space3),
              OutlinedButton.icon(
                onPressed: () => ref.invalidate(wikiBlameProvider(revision.id)),
                icon: const Icon(Icons.refresh),
                label: Text(l10n.commonRetry),
              ),
            ],
          ),
        ),
      );
    }

    return Scrollbar(
      controller: _scrollController,
      child: ListView(
        controller: _scrollController,
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: <Widget>[
          Text(l10n.wikiBlameForRevision(revision.id), style: HyfaeText.bodySmall),
          if (!state.complete) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space3),
            Card(
              color: HyfaeTokens.amberDim,
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const Icon(Icons.history_toggle_off,
                        color: HyfaeTokens.amber),
                    const SizedBox(width: HyfaeTokens.space2),
                    Expanded(
                      child: Text(
                        l10n.wikiBlamePartialHistory,
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
          if (state.error != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space3),
            CopyableErrorText(l10n.wikiBlameLoadFailed(state.error!)),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed: () => ref.invalidate(wikiBlameProvider(revision.id)),
                icon: const Icon(Icons.refresh),
                label: Text(l10n.commonRetry),
              ),
            ),
          ],
          if (state.lines.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space6),
              child: Center(
                child: Text(l10n.wikiBlameEmpty, style: HyfaeText.body),
              ),
            )
          else
            ...state.lines.map(
              (WikiBlameLine line) => _LineAuthorTile(
                line: line,
                displayedRevision: revision,
                origin: _originRevision(line.revisionId),
              ),
            ),
        ],
      ),
    );
  }

  WikiRevision? _originRevision(String revisionId) {
    if (revisionId.isEmpty) return null;
    for (final WikiRevision candidate in availableRevisions) {
      if (candidate.id == revisionId) return candidate;
    }
    return null;
  }
}

class _LineAuthorTile extends StatelessWidget {
  const _LineAuthorTile({
    required this.line,
    required this.displayedRevision,
    required this.origin,
  });

  final WikiBlameLine line;
  final WikiRevision displayedRevision;
  final WikiRevision? origin;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool unknown = line.authorPubkey.isEmpty || line.revisionId.isEmpty;
    final bool canCompare = origin != null && origin!.id != displayedRevision.id;
    return Card(
      margin: const EdgeInsets.only(top: HyfaeTokens.space2),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                SizedBox(
                  width: HyfaeTokens.space6,
                  child: Text('${line.number}', style: HyfaeText.caption),
                ),
                Expanded(
                  child: SelectableText(
                    line.content,
                    style: HyfaeText.body,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            if (unknown)
              Text(l10n.wikiBlameUnknownOrigin, style: HyfaeText.caption)
            else ...<Widget>[
              Text(
                l10n.wikiBlameAttribution(
                  shortPubkey(line.authorPubkey),
                  line.revisionId,
                ),
                style: HyfaeText.caption,
              ),
              if (canCompare)
                Align(
                  alignment: Alignment.centerRight,
                  child: TextButton.icon(
                    onPressed: () => _compare(context),
                    icon: const Icon(Icons.compare_arrows),
                    label: Text(l10n.wikiBlameCompareOrigin),
                  ),
                )
              else if (origin == null)
                Text(l10n.wikiBlameOriginNotHeld, style: HyfaeText.caption)
              else
                Text(l10n.wikiBlameCurrentOrigin, style: HyfaeText.caption),
            ],
          ],
        ),
      ),
    );
  }

  void _compare(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final WikiRevision source = origin!;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => WikiDiffScreen(
          primaryLabel: l10n.wikiBlameOriginLabel(source.id),
          primaryContent: source.content,
          alternateLabel: l10n.wikiBlameCurrentLabel(displayedRevision.id),
          alternateContent: displayedRevision.content,
        ),
      ),
    );
  }
}
