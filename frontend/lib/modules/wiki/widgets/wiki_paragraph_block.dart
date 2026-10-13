import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/engine_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../shared/engine/engine_helper.dart';
import '../models/wiki_block.dart';
import 'wot_badge.dart';

class WikiParagraphBlock extends ConsumerStatefulWidget {
  const WikiParagraphBlock({
    super.key,
    required this.block,
    required this.onTap,
  });

  final WikiBlock block;
  final VoidCallback onTap;

  @override
  ConsumerState<WikiParagraphBlock> createState() =>
      _WikiParagraphBlockState();
}

class _WikiParagraphBlockState extends ConsumerState<WikiParagraphBlock> {
  bool _isRating = false;
  double _currentRating = 3.0;
  bool _submitting = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return GestureDetector(
      onTap: () {
        if (_isRating) {
          setState(() => _isRating = false);
        } else {
          widget.onTap();
        }
      },
      onLongPress: () {
        setState(() {
          _isRating = true;
          _currentRating = widget.block.wotScore.clamp(1.0, 5.0);
        });
      },
      child: Container(
        margin: const EdgeInsets.only(bottom: 12),
        decoration: BoxDecoration(
          color: HyfaeColors.surface,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: HyfaeColors.border,
            width: _isRating ? 1.0 : 0.5,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.all(12),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Expanded(
                    child: Text(
                      widget.block.content,
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 14,
                        height: 1.5,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  WotBadge(score: widget.block.wotScore),
                ],
              ),
            ),
            if (_isRating)
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                decoration: const BoxDecoration(
                  color: HyfaeColors.bg,
                  borderRadius: BorderRadius.only(
                    bottomLeft: Radius.circular(8),
                    bottomRight: Radius.circular(8),
                  ),
                ),
                child: Column(
                  children: <Widget>[
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: <Widget>[
                        Text(l10n.wikiRatingScaleHarmful, style: const TextStyle(color: HyfaeColors.red, fontSize: 10)),
                        Text(l10n.wikiRatingScaleExcellent, style: const TextStyle(color: HyfaeColors.accent, fontSize: 10)),
                      ],
                    ),
                    SliderTheme(
                      data: SliderTheme.of(context).copyWith(
                        activeTrackColor: HyfaeColors.accent,
                        inactiveTrackColor: HyfaeColors.border,
                        thumbColor: HyfaeColors.accent,
                        overlayColor: HyfaeColors.accentGlow,
                      ),
                      child: AbsorbPointer(
                        absorbing: _submitting,
                        child: Slider(
                          value: _currentRating,
                          min: 1,
                          max: 5,
                          divisions: 4,
                          label: _currentRating.round().toString(),
                          onChanged: (double value) {
                            setState(() {
                              _currentRating = value;
                            });
                          },
                          onChangeEnd: (double value) {
                            _submitVerdict(value.round());
                          },
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            if (!_isRating)
              Padding(
                padding: const EdgeInsets.only(left: 12, bottom: 8),
                child: Text(
                  '~ ${widget.block.author}',
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 10,
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// The block slider's verdict, dispatched to wiki.endorse — the
  /// revision-rating op the wiki screen's own verdict buttons use.
  /// Stars map around the neutral midpoint: 4-5 endorse, 1-2 debunk,
  /// 3 says nothing (no verdict is sent; the honest abstain — the
  /// backend's two-verdict wire has no slot for lukewarm).
  Future<void> _submitVerdict(int stars) async {
    setState(() => _submitting = true);
    final String? verdict =
        stars >= 4 ? 'endorse' : (stars <= 2 ? 'debunk' : null);
    if (verdict == null) {
      setState(() {
        _isRating = false;
        _submitting = false;
      });
      return;
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiEndorse,
        payload: <String, Object?>{
          'revisionId': widget.block.id,
          'verdict': verdict,
          'reason': '',
        },
      );
      if (mounted) {
        setState(() {
          _isRating = false;
          _submitting = false;
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(verdict == 'endorse'
                ? l10n.wikiRevisionEndorsed
                : l10n.wikiRevisionDebunked),
          ),
        );
      }
    } on Exception catch (e) {
      if (mounted) {
        setState(() => _submitting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.wikiVerdictFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }
}
