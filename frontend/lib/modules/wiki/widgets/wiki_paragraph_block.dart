import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../models/wiki_block.dart';
import 'wot_badge.dart';

class WikiParagraphBlock extends StatefulWidget {
  const WikiParagraphBlock({
    super.key,
    required this.block,
    required this.onTap,
  });

  final WikiBlock block;
  final VoidCallback onTap;

  @override
  State<WikiParagraphBlock> createState() => _WikiParagraphBlockState();
}

class _WikiParagraphBlockState extends State<WikiParagraphBlock> {
  bool _isRating = false;
  double _currentRating = 3.0;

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
                          // In a real app, this would dispatch a network rating update
                          setState(() {
                            _isRating = false;
                          });
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                                content: Text(
                                    l10n.wikiRatedBlockStars(value.round()))),
                          );
                        },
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
}
