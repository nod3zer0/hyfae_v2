import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/trust/rating_source.dart';
import '../../modules/trust/rating_service.dart';
import '../../shared/engine_provider.dart';
import '../../shared/theme/app_theme.dart';

/// This node's own rating history (rating.history, lvp-finishing
/// ticket 03): every compass evaluation self has given, newest first,
/// each row rendered from the excerpt/tags the backend joined in.
class WoTHistoryScreen extends ConsumerStatefulWidget {
  const WoTHistoryScreen({super.key});

  @override
  ConsumerState<WoTHistoryScreen> createState() => _WoTHistoryScreenState();
}

class _WoTHistoryScreenState extends ConsumerState<WoTHistoryScreen> {
  List<RatingHistoryItem> _evaluations = const [];
  bool _loading = true;
  Object? _error;

  @override
  void initState() {
    super.initState();
    _fetchEvaluations();
  }

  Future<void> _fetchEvaluations() async {
    setState(() {
      _loading = true;
      _error = null;
    });

    try {
      final items = await RatingService.history(
        engine: ref.read(engineProvider),
      );
      if (!mounted) return;
      setState(() {
        _evaluations = items;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _loading = false;
      });
    }
  }

  String _formatTimestamp(int? timestamp) {
    if (timestamp == null || timestamp == 0) return '';
    final date = DateTime.fromMillisecondsSinceEpoch(timestamp * 1000);
    final now = DateTime.now();
    final diff = now.difference(date);
    // These are sentences ('5d ago'), not compact glyphs: the localized
    // full relative-time messages, per the i18n sweep spec.
    final AppLocalizations l10n = AppLocalizations.of(context);

    if (diff.inDays > 0) {
      return l10n.wotHistoryDaysAgo(diff.inDays);
    }
    if (diff.inHours > 0) {
      return l10n.wotHistoryHoursAgo(diff.inHours);
    }
    if (diff.inMinutes > 0) {
      return l10n.wotHistoryMinutesAgo(diff.inMinutes);
    }
    return l10n.wotHistoryJustNow;
  }

  Color _getScoreColor(double score) {
    if (score >= 4.0) return HyfaeColors.accent;
    if (score >= 2.5) return HyfaeColors.amber;
    return HyfaeColors.red;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.wotHistoryTitle),
      ),
      body: _loading
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : _error != null
              ? Center(
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      const Icon(
                        Icons.error_outline,
                        size: 48,
                        color: HyfaeColors.red,
                      ),
                      const SizedBox(height: 16),
                      Text(
                        l10n.wotHistoryLoadFailed,
                        style: const TextStyle(color: HyfaeColors.textDim, fontSize: 16),
                      ),
                      const SizedBox(height: 8),
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 32),
                        child: Text(
                          '$_error',
                          textAlign: TextAlign.center,
                          style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
                        ),
                      ),
                      const SizedBox(height: 16),
                      TextButton(
                        onPressed: _fetchEvaluations,
                        child: Text(l10n.commonRetry),
                      ),
                    ],
                  ),
                )
              : _evaluations.isEmpty
                  ? Center(
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Icon(
                            Icons.compass_calibration_outlined,
                            size: 64,
                            color: HyfaeColors.textMuted,
                          ),
                          const SizedBox(height: 16),
                          Text(
                            l10n.profileNoEvaluations,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 16,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Text(
                            l10n.wotHistoryEmptyHint,
                            textAlign: TextAlign.center,
                            style: const TextStyle(
                              color: HyfaeColors.textMuted,
                              fontSize: 12,
                            ),
                          ),
                        ],
                      ),
                    )
                  : ListView.builder(
                      padding: const EdgeInsets.all(12),
                      itemCount: _evaluations.length,
                      itemBuilder: (context, index) {
                        final eval = _evaluations[index];
                        // The badge renders 0-5 stars; quality is 0-1.
                        final double score = eval.quality * 5.0;
                        final String tag = eval.tags.isNotEmpty ? eval.tags.first : 'general';

                        return Container(
                          margin: const EdgeInsets.only(bottom: 12),
                          padding: const EdgeInsets.all(16),
                          decoration: BoxDecoration(
                            color: HyfaeColors.card,
                            borderRadius: BorderRadius.circular(10),
                            border: Border.all(color: HyfaeColors.border, width: 0.5),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                children: [
                                  Expanded(
                                    child: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        Row(
                                          children: [
                                            // Source-aware leading icon
                                            // (implicit-endorsement
                                            // spec Q5): the shared
                                            // ratingSourceIcon so both
                                            // history surfaces render the
                                            // same mapping, tinted by the
                                            // row's score color.
                                            ratingSourceIcon(
                                              source: eval.source,
                                              positive: _getScoreColor(score),
                                              negative: _getScoreColor(score),
                                              quality: eval.quality,
                                            ),
                                            const SizedBox(width: 4),
                                            Text(
                                              '${score.toStringAsFixed(1)} / 5.0',
                                              style: const TextStyle(
                                                color: HyfaeColors.text,
                                                fontSize: 14,
                                                fontWeight: FontWeight.w600,
                                              ),
                                            ),
                                            const SizedBox(width: 10),
                                            // The agreement axis, shown as
                                            // stored: without it the row
                                            // claims left/right was ignored
                                            // (it was only ever omitted).
                                            if (eval.agreement.abs() >= 0.05) ...<Widget>[
                                              Icon(
                                                eval.agreement > 0
                                                    ? Icons.east
                                                    : Icons.west,
                                                size: 12,
                                                color: eval.agreement > 0
                                                    ? HyfaeColors.accent
                                                    : HyfaeColors.red,
                                              ),
                                              const SizedBox(width: 2),
                                              Text(
                                                eval.agreement > 0
                                                    ? l10n.wotHistoryAgree
                                                    : l10n.wotHistoryDisagree,
                                                style: TextStyle(
                                                  color: eval.agreement > 0
                                                      ? HyfaeColors.accent
                                                      : HyfaeColors.red,
                                                  fontSize: 10,
                                                ),
                                              ),
                                            ] else
                                              Text(
                                                l10n.wotHistoryNeutral,
                                                style: const TextStyle(
                                                  color: HyfaeColors.textMuted,
                                                  fontSize: 10,
                                                ),
                                              ),
                                          ],
                                        ),
                                        const SizedBox(height: 4),
                                        Container(
                                          padding: const EdgeInsets.symmetric(
                                            horizontal: 8,
                                            vertical: 2,
                                          ),
                                          decoration: BoxDecoration(
                                            color: HyfaeColors.spore,
                                            borderRadius: BorderRadius.circular(4),
                                            border: Border.all(
                                              color: HyfaeColors.border,
                                              width: 0.5,
                                            ),
                                          ),
                                          child: Text(
                                            '#$tag',
                                            style: const TextStyle(
                                              color: HyfaeColors.accent,
                                              fontSize: 10,
                                              fontFamily: 'monospace',
                                            ),
                                          ),
                                        ),
                                      ],
                                    ),
                                  ),
                                  Text(
                                    _formatTimestamp(eval.createdAt),
                                    style: const TextStyle(
                                      color: HyfaeColors.textMuted,
                                      fontSize: 10,
                                    ),
                                  ),
                                ],
                              ),
                              if (eval.excerpt.isNotEmpty) ...[
                                const SizedBox(height: 12),
                                const Divider(color: HyfaeColors.border),
                                const SizedBox(height: 8),
                                Text(
                                  eval.excerpt.length > 150
                                      ? '${eval.excerpt.substring(0, 150)}...'
                                      : eval.excerpt,
                                  style: const TextStyle(
                                    color: HyfaeColors.textDim,
                                    fontSize: 12,
                                  ),
                                  maxLines: 3,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ],
                              const SizedBox(height: 8),
                              Row(
                                children: [
                                  Icon(
                                    Icons.person_outline,
                                    size: 12,
                                    color: HyfaeColors.textMuted,
                                  ),
                                  const SizedBox(width: 4),
                                  Text(
                                    eval.authorPubkey.length > 8
                                        ? '${eval.authorPubkey.substring(0, 8)}...'
                                        : eval.authorPubkey,
                                    style: const TextStyle(
                                      color: HyfaeColors.textMuted,
                                      fontSize: 10,
                                      fontFamily: 'monospace',
                                    ),
                                  ),
                                ],
                              ),
                            ],
                          ),
                        );
                      },
                    ),
    );
  }
}
