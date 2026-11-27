import 'package:flutter/material.dart';
import '../theme/app_theme.dart';

/// One object chip (the objects feature): the "More in network"
/// affordance on a card carrying a link or media object. The tag
/// chip's visual sibling — spore fill, hairline border, 12sp label —
/// so the chip row reads as one vocabulary, with a link/image glyph
/// where the tag's `#` sits.
class ObjectChip extends StatelessWidget {
  const ObjectChip({
    super.key,
    required this.isLink,
    required this.label,
    this.tooltip,
    this.onTap,
  });

  /// True for a link object, false for a media-hash object — the glyph
  /// follows the kind, the label's shape is the caller's choice.
  final bool isLink;

  /// The short label the chip carries: a link's host, a hash's head.
  /// Full identity is the slice's job; the chip's job is the doorway.
  final String label;

  /// The action the tap performs, spoken to assistive tech and shown
  /// on long-press: the label alone names the object, never the
  /// doorway it opens.
  final String? tooltip;

  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final Widget chip = Semantics(
      button: onTap != null,
      label: label,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(4),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
          decoration: BoxDecoration(
            color: HyfaeColors.spore,
            borderRadius: BorderRadius.circular(4),
            border: Border.all(color: HyfaeColors.border, width: 0.5),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Icon(
                isLink ? Icons.link : Icons.image_outlined,
                size: 12,
                color: HyfaeColors.textMuted,
              ),
              const SizedBox(width: 3),
              Text(
                label,
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeColors.textDim,
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (tooltip == null) {
      return chip;
    }
    return Tooltip(
      message: tooltip,
      child: chip,
    );
  }
}
