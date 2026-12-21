import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_format.dart';

class SharingActivityScreen extends ConsumerStatefulWidget {
  const SharingActivityScreen({super.key});

  @override
  ConsumerState<SharingActivityScreen> createState() =>
      _SharingActivityScreenState();
}

class _SharingActivityScreenState extends ConsumerState<SharingActivityScreen> {
  String _direction = '';

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final activity = ref.watch(sharingActivityProvider(_direction));
    return Column(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  l10n.sharingActivityIntro,
                  style: HyfaeText.bodySmall,
                ),
              ),
              const SizedBox(width: HyfaeTokens.space3),
              DropdownButton<String>(
                value: _direction,
                items: <DropdownMenuItem<String>>[
                  DropdownMenuItem(
                    value: '',
                    child: Text(l10n.sharingDirectionAll),
                  ),
                  DropdownMenuItem(
                    value: 'out',
                    child: Text(l10n.sharingDirectionOut),
                  ),
                  DropdownMenuItem(
                    value: 'in',
                    child: Text(l10n.sharingDirectionIn),
                  ),
                ],
                onChanged: (value) => setState(() => _direction = value ?? ''),
              ),
            ],
          ),
        ),
        Expanded(
          child: activity.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (error, _) => Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  Text(l10n.sharingError(error.toString())),
                  const SizedBox(height: HyfaeTokens.space3),
                  FilledButton(
                    onPressed: () =>
                        ref.invalidate(sharingActivityProvider(_direction)),
                    child: Text(l10n.sharingRetry),
                  ),
                ],
              ),
            ),
            data: (observations) => RefreshIndicator(
              onRefresh: () async =>
                  ref.invalidate(sharingActivityProvider(_direction)),
              child: observations.isEmpty
                  ? ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      children: <Widget>[
                        Padding(
                          padding: const EdgeInsets.all(HyfaeTokens.space5),
                          child: Text(
                            l10n.sharingActivityEmpty,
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
                      itemCount: observations.length,
                      itemBuilder: (context, index) =>
                          _ObservationCard(observation: observations[index]),
                    ),
            ),
          ),
        ),
      ],
    );
  }
}

class _ObservationCard extends StatelessWidget {
  const _ObservationCard({required this.observation});
  final ServeObservation observation;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final outgoing = observation.direction == 'out';
    return Card(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: ListTile(
        leading: Icon(
          outgoing ? Icons.arrow_upward : Icons.arrow_downward,
          color: outgoing ? HyfaeTokens.accent : HyfaeTokens.amber,
        ),
        title: Text(
          '${outgoing ? l10n.sharingDirectionOut : l10n.sharingDirectionIn} · '
          '${_shortPeer(observation.requester)}',
        ),
        subtitle: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              '${sharingRequestClassLabel(l10n, observation.requestClass)} · '
              '${_shortPeer(observation.resource.id)}',
            ),
            if (observation.ruleId.isNotEmpty)
              Text(l10n.sharingActivityRule(observation.ruleId)),
            if (observation.reason.isNotEmpty) Text(observation.reason),
            Text(
              '${l10n.sharingActivityItems(observation.items)} · '
              '${l10n.sharingBytesServed(formatSharingBytes(observation.bytes))} · '
              '${sharingTime(l10n, observation.at)}',
            ),
          ],
        ),
        isThreeLine: true,
      ),
    );
  }
}

String _shortPeer(String value) {
  if (value.length <= 18) return value;
  return '${value.substring(0, 8)}…${value.substring(value.length - 6)}';
}
