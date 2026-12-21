import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_format.dart';

class SharingContentScreen extends ConsumerStatefulWidget {
  const SharingContentScreen({super.key});

  @override
  ConsumerState<SharingContentScreen> createState() =>
      _SharingContentScreenState();
}

class _SharingContentScreenState extends ConsumerState<SharingContentScreen> {
  final _tag = TextEditingController();
  String _filter = '';
  String _queryTag = '';

  @override
  void dispose() {
    _tag.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final query = ContentQuery(tag: _queryTag, filter: _filter);
    final content = ref.watch(sharingContentProvider(query));
    return Column(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.sharingContentIntro, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space3),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space2,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  SizedBox(
                    width: 220,
                    child: TextField(
                      controller: _tag,
                      decoration: InputDecoration(
                        labelText: l10n.sharingContentTag,
                        prefixIcon: const Icon(Icons.tag),
                        isDense: true,
                      ),
                      onSubmitted: (_) =>
                          setState(() => _queryTag = _tag.text.trim()),
                    ),
                  ),
                  SizedBox(
                    width: 240,
                    child: DropdownButtonFormField<String>(
                      initialValue: _filter,
                      isExpanded: true,
                      decoration: InputDecoration(
                        labelText: l10n.sharingFilter,
                        isDense: true,
                      ),
                      items: <DropdownMenuItem<String>>[
                        DropdownMenuItem(
                          value: '',
                          child: Text(l10n.sharingFilterAll),
                        ),
                        DropdownMenuItem(
                          value: 'missing',
                          child: Text(l10n.sharingFilterMissing),
                        ),
                        DropdownMenuItem(
                          value: 'not-shareable',
                          child: Text(l10n.sharingFilterNotShareable),
                        ),
                        DropdownMenuItem(
                          value: 'seeding',
                          child: Text(l10n.sharingFilterSeeding),
                        ),
                        DropdownMenuItem(
                          value: 'active',
                          child: Text(l10n.sharingFilterActive),
                        ),
                        DropdownMenuItem(
                          value: 'mirror-failed',
                          child: Text(l10n.sharingFilterMirrorFailed),
                        ),
                        DropdownMenuItem(
                          value: 'protected',
                          child: Text(l10n.sharingFilterProtected),
                        ),
                      ],
                      onChanged: (value) =>
                          setState(() => _filter = value ?? ''),
                    ),
                  ),
                  FilledButton.icon(
                    icon: const Icon(Icons.filter_alt_outlined),
                    label: Text(l10n.sharingContentApplyFilter),
                    onPressed: () =>
                        setState(() => _queryTag = _tag.text.trim()),
                  ),
                ],
              ),
            ],
          ),
        ),
        Expanded(
          child: content.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (error, _) => Center(
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Text(
                      l10n.sharingError(error.toString()),
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: HyfaeTokens.space3),
                    FilledButton(
                      onPressed: () =>
                          ref.invalidate(sharingContentProvider(query)),
                      child: Text(l10n.sharingRetry),
                    ),
                  ],
                ),
              ),
            ),
            data: (items) => RefreshIndicator(
              onRefresh: () async =>
                  ref.invalidate(sharingContentProvider(query)),
              child: items.isEmpty
                  ? ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      children: <Widget>[
                        Padding(
                          padding: const EdgeInsets.all(HyfaeTokens.space5),
                          child: Text(
                            l10n.sharingContentEmpty,
                            textAlign: TextAlign.center,
                          ),
                        ),
                      ],
                    )
                  : ListView.builder(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(
                        HyfaeTokens.space4,
                        0,
                        HyfaeTokens.space4,
                        HyfaeTokens.space4,
                      ),
                      itemCount: items.length,
                      itemBuilder: (context, index) =>
                          _ContentCard(item: items[index]),
                    ),
            ),
          ),
        ),
      ],
    );
  }
}

class _ContentCard extends StatelessWidget {
  const _ContentCard({required this.item});
  final ContentItem item;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final states = <String>[
      item.retained ? l10n.sharingRetained : l10n.sharingNotRetained,
      item.shareable ? l10n.sharingShareable : l10n.sharingNotShareable,
      if (item.seeding) l10n.sharingSeeding,
      if (item.resource.protected) l10n.sharingProtected,
      if (item.activeSessions > 0) l10n.sharingActiveCount(item.activeSessions),
    ];
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(
                  item.plane == 'media'
                      ? Icons.perm_media_outlined
                      : Icons.article_outlined,
                  color: HyfaeTokens.accent,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Text(
                  item.plane == 'media' ? l10n.sharingMedia : l10n.sharingEvent,
                  style: HyfaeText.label,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    _shortId(item.resource.id),
                    style: HyfaeText.body,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ),
            if (item.resource.author.isNotEmpty)
              Text(_shortId(item.resource.author), style: HyfaeText.bodySmall),
            if (item.resource.tags.isNotEmpty)
              Text(
                item.resource.tags.map((tag) => '#$tag').join(' '),
                style: HyfaeText.bodySmall,
              ),
            const SizedBox(height: HyfaeTokens.space2),
            Text(states.join(' · '), style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              '${l10n.sharingBytesServed(formatSharingBytes(item.bytesServed))} · '
              '${l10n.sharingLastServed(sharingTime(l10n, item.lastServedAt))}',
              style: HyfaeText.caption,
            ),
            if (item.mirrorState.isNotEmpty)
              Text(
                l10n.sharingMirrorState(
                  sharingStateLabel(l10n, item.mirrorState),
                ),
                style: HyfaeText.caption,
              ),
          ],
        ),
      ),
    );
  }
}

String _shortId(String value) {
  if (value.length <= 20) return value;
  return '${value.substring(0, 10)}…${value.substring(value.length - 8)}';
}
