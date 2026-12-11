import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/theme/hyfae_tokens.dart';
import 'relay_detail_provider.dart';

/// One relay's detail page, reached by tapping a relay row in the network
/// view. The readout composes the two ops the view already exposes (see
/// [relayDetailProvider]); the screen only renders and refetches.
class RelayDetailScreen extends ConsumerWidget {
  const RelayDetailScreen({super.key, required this.relayId});

  final String relayId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<RelayDetailModel?> detailAsync = ref.watch(
      relayDetailProvider(relayId),
    );

    return Scaffold(
      appBar: AppBar(title: Text(l10n.relayDetailTitle)),
      body: RefreshIndicator(
        onRefresh: () async => ref.invalidate(relayDetailProvider(relayId)),
        child: detailAsync.when(
          loading: () => const Center(
            child: CircularProgressIndicator(color: HyfaeTokens.accent),
          ),
          error: (Object err, StackTrace _) => ListView(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            children: <Widget>[
              Text(
                l10n.relayDetailLoadError(err.toString()),
                // The sentence, not the hue: red clears the 3:1 a
                // graphic owes, never the 4.5 a word does (the map's
                // measurement note). The failure's icon carries the
                // color; the words stay readable.
                style: HyfaeText.body.copyWith(color: HyfaeTokens.textPrimary),
              ),
              const SizedBox(height: HyfaeTokens.space3),
              TextButton.icon(
                onPressed: () => ref.invalidate(relayDetailProvider(relayId)),
                icon: const Icon(
                  Icons.refresh,
                  size: 18,
                  color: HyfaeTokens.accent,
                ),
                label: Text(
                  l10n.commonRetry,
                  style: const TextStyle(color: HyfaeTokens.accent),
                ),
              ),
            ],
          ),
          data: (RelayDetailModel? model) {
            if (model == null) {
              return ListView(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                children: <Widget>[
                  Text(
                    l10n.relayDetailNotFound,
                    style: HyfaeText.body.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                ],
              );
            }
            return ListView(
              padding: const EdgeInsets.all(HyfaeTokens.space4),
              children: <Widget>[
                _IdentitySection(model: model, l10n: l10n),
                _LabeledRow(
                  label: l10n.relayDetailStatus,
                  value: _statusWord(model, l10n),
                  icon: _statusIcon(model),
                  l10n: l10n,
                ),
                if (model.lastError != null)
                  _LabeledRow(
                    label: l10n.diagnosticsNetworkRelayError(model.lastError!),
                    value: '',
                    l10n: l10n,
                  ),
                if (model.lastSeen != null)
                  _LabeledRow(
                    label: l10n.relayDetailLastSeen(
                      formatRelative(
                        model.lastSeen!,
                        languageCode: l10n.localeName,
                      ),
                    ),
                    value: '',
                    l10n: l10n,
                  ),
                if (model.lastAlive != null)
                  _LabeledRow(
                    label: l10n.relayDetailLastAlive(
                      formatRelative(
                        model.lastAlive!,
                        languageCode: l10n.localeName,
                      ),
                    ),
                    value: '',
                    l10n: l10n,
                  ),
                if (model.pressureReqPerSec != null)
                  _PressureSection(model: model, l10n: l10n),
                if (model.coveredFollows != null)
                  _CoverageSection(model: model, l10n: l10n),
                _FactsSection(model: model, l10n: l10n),
                _TagsSection(model: model, l10n: l10n),
                _VerdictsSection(model: model, l10n: l10n),
              ],
            );
          },
        ),
      ),
    );
  }

  static String _statusWord(RelayDetailModel model, AppLocalizations l10n) {
    if (model.userDisabled) return l10n.diagnosticsNetworkStatusDisabled;
    if (model.temporary) return l10n.diagnosticsNetworkStatusTemporary;
    if (model.degraded) return l10n.diagnosticsNetworkStatusDegraded;
    if (model.connected && model.alive) {
      return l10n.diagnosticsNetworkStatusConnected;
    }
    return l10n.diagnosticsNetworkStatusOffline;
  }

  static IconData _statusIcon(RelayDetailModel model) {
    final bool ok = model.connected && model.alive;
    return ok ? Icons.cloud_done_outlined : Icons.cloud_off_outlined;
  }
}

class _IdentitySection extends StatelessWidget {
  const _IdentitySection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final List<String> badges = <String>[
      if (model.pinned) l10n.relayDetailBadgePinned,
      if (model.temporary) l10n.diagnosticsNetworkStatusTemporary,
      if (model.type != null) model.type!,
    ];
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            model.url,
            style: HyfaeText.title.copyWith(color: HyfaeTokens.textPrimary),
          ),
          if (badges.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space1),
              child: Text(
                badges.join(' · '),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// One "label: value" line with an optional status icon. Status rides icon
/// plus text, never color alone (the house rule).
class _LabeledRow extends StatelessWidget {
  const _LabeledRow({
    required this.label,
    required this.value,
    required this.l10n,
    this.icon,
  });

  final String label;
  final String value;
  final AppLocalizations l10n;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          if (icon != null) ...<Widget>[
            Icon(icon, size: 16, color: HyfaeTokens.accent),
            const SizedBox(width: HyfaeTokens.space2),
          ],
          Expanded(
            child: Text(
              value.isEmpty ? label : '$label: $value',
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeTokens.textPrimary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PressureSection extends StatelessWidget {
  const _PressureSection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final String text = model.pressurePunished
        ? l10n.relayDetailPressureBacking(
            model.pressureReqPerSec!.toStringAsFixed(2),
            model.pressureFailures,
          )
        : l10n.relayDetailPressureHealthy(
            model.pressureReqPerSec!.toStringAsFixed(2),
          );
    return _Section(
      title: l10n.relayDetailPressure,
      child: _LabeledRow(label: text, value: '', icon: Icons.speed, l10n: l10n),
    );
  }
}

class _CoverageSection extends StatelessWidget {
  const _CoverageSection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final int covered = model.coveredFollows ?? 0;
    final int unique = model.uniqueFollows ?? 0;
    return _Section(
      title: l10n.relayDetailCoverage,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          _LabeledRow(
            label: l10n.networkCoverageRelayCovers(covered),
            value: '',
            l10n: l10n,
          ),
          if (unique > 0)
            _LabeledRow(
              label: l10n.relayDetailCoverageUnique(unique),
              value: '',
              l10n: l10n,
            ),
        ],
      ),
    );
  }
}

class _FactsSection extends StatelessWidget {
  const _FactsSection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final bool fetched = model.maxLimit != null;
    return _Section(
      title: l10n.relayDetailFacts,
      child: fetched
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                _LabeledRow(
                  label: l10n.relayDetailMaxLimit(model.maxLimit!),
                  value: '',
                  l10n: l10n,
                ),
                if (model.maxSubscriptions != null)
                  _LabeledRow(
                    label: l10n.relayDetailMaxSubs(model.maxSubscriptions!),
                    value: '',
                    l10n: l10n,
                  ),
                if (model.supportedNIPs.isNotEmpty)
                  _LabeledRow(
                    label: l10n.relayDetailNips(model.supportedNIPs.join(', ')),
                    value: '',
                    l10n: l10n,
                  ),
                if (model.authRequired)
                  _LabeledRow(
                    label: l10n.relayDetailAuth,
                    value: '',
                    l10n: l10n,
                  ),
                if (model.paymentRequired)
                  _LabeledRow(
                    label: l10n.relayDetailPayment,
                    value: '',
                    l10n: l10n,
                  ),
              ],
            )
          : _LabeledRow(
              label: l10n.relayDetailFactsMissing,
              value: '',
              l10n: l10n,
            ),
    );
  }
}

class _TagsSection extends StatelessWidget {
  const _TagsSection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    return _Section(
      title: l10n.relayDetailTags,
      child: model.tags.isEmpty
          ? _LabeledRow(label: l10n.relayDetailTagsEmpty, value: '', l10n: l10n)
          : Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                for (final RelayTagSource t in model.tags)
                  _LabeledRow(
                    label: t.tag,
                    value: t.kind == 'adopted'
                        ? l10n.relayDetailTagAdopted
                        : l10n.relayDetailTagObserved,
                    l10n: l10n,
                  ),
              ],
            ),
    );
  }
}

class _VerdictsSection extends StatelessWidget {
  const _VerdictsSection({required this.model, required this.l10n});

  final RelayDetailModel model;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final List<MapEntry<String, String>> entries = model.peerVerdicts.entries
        .toList();
    return _Section(
      title: l10n.relayDetailVerdicts,
      child: entries.isEmpty
          ? _LabeledRow(
              label: l10n.relayDetailVerdictsEmpty,
              value: '',
              l10n: l10n,
            )
          : Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                for (final MapEntry<String, String> e in entries)
                  _LabeledRow(label: e.key, value: e.value, l10n: l10n),
              ],
            ),
    );
  }
}

/// The card header the other detail sections share: a small title above a
/// surface block, the network view's own section idiom.
class _Section extends StatelessWidget {
  const _Section({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            title,
            style: HyfaeText.bodySmall.copyWith(
              color: HyfaeTokens.textSecondary,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            decoration: BoxDecoration(
              color: HyfaeTokens.surface,
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
              // Full hairline, never a one-sided accent border (the house
              // rule: status rides icon plus text, not an edge).
              border: Border.all(color: HyfaeTokens.outline, width: 0.5),
            ),
            child: child,
          ),
        ],
      ),
    );
  }
}
