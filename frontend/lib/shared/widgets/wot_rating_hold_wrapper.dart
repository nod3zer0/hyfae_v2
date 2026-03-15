import 'dart:async';
import 'package:flutter/material.dart';
import '../models/wot_rating.dart';
import '../theme/app_theme.dart';

class WotRatingHoldWrapper extends StatefulWidget {
  const WotRatingHoldWrapper({
    super.key,
    required this.child,
    required this.onRatingSelected,
  });

  final Widget child;
  final void Function(WotRatingValue rating) onRatingSelected;

  @override
  State<WotRatingHoldWrapper> createState() => _WotRatingHoldWrapperState();
}

class _WotRatingHoldWrapperState extends State<WotRatingHoldWrapper> {
  OverlayEntry? _overlayEntry;
  WotRatingValue _currentValue = WotRatingValue.unverified;

  void _showOverlay(BuildContext context) {
    final RenderBox renderBox = context.findRenderObject() as RenderBox;
    final Offset offset = renderBox.localToGlobal(Offset.zero);

    _overlayEntry = OverlayEntry(
      builder: (context) => Stack(
        children: [
          Positioned.fill(
            child: GestureDetector(
              onTap: _hideOverlay,
              behavior: HitTestBehavior.opaque,
              child: Container(color: Colors.transparent),
            ),
          ),
          Positioned(
            left: offset.dx,
            top: offset.dy - 80,
            child: Material(
              color: Colors.transparent,
              child: _RatingSlider(
                initialValue: _currentValue,
                onChanged: (value) {
                  setState(() => _currentValue = value);
                },
                onRelease: (value) {
                  widget.onRatingSelected(value);
                  _hideOverlay();
                },
                onCancel: _hideOverlay,
              ),
            ),
          ),
        ],
      ),
    );

    Overlay.of(context).insert(_overlayEntry!);
  }

  void _hideOverlay() {
    _overlayEntry?.remove();
    _overlayEntry = null;
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onLongPress: () => _showOverlay(context),
      child: widget.child,
    );
  }
}

class _RatingSlider extends StatefulWidget {
  const _RatingSlider({
    required this.initialValue,
    required this.onChanged,
    required this.onRelease,
    required this.onCancel,
  });

  final WotRatingValue initialValue;
  final ValueChanged<WotRatingValue> onChanged;
  final ValueChanged<WotRatingValue> onRelease;
  final VoidCallback onCancel;

  @override
  State<_RatingSlider> createState() => _RatingSliderState();
}

class _RatingSliderState extends State<_RatingSlider> {
  late WotRatingValue _value;

  @override
  void initState() {
    super.initState();
    _value = widget.initialValue;
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: HyfaeColors.accent, width: 1),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.5),
            blurRadius: 10,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            '${_value.icon} ${_value.label.toLowerCase()}',
            style: const TextStyle(
              color: HyfaeColors.accent,
              fontSize: 11,
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 4),
          SizedBox(
            width: 160,
            child: SliderTheme(
              data: SliderTheme.of(context).copyWith(
                activeTrackColor: HyfaeColors.accent,
                inactiveTrackColor: HyfaeColors.border,
                thumbColor: HyfaeColors.accent,
                overlayColor: HyfaeColors.accent.withValues(alpha: 0.2),
                valueIndicatorColor: HyfaeColors.accent,
                trackHeight: 2,
              ),
              child: Slider(
                value: _value.score.toDouble(),
                min: 1,
                max: 5,
                divisions: 4,
                onChanged: (val) {
                  final newValue = WotRatingValue.values.firstWhere(
                    (v) => v.score == val.round(),
                    orElse: () => WotRatingValue.unverified,
                  );
                  setState(() => _value = newValue);
                  widget.onChanged(newValue);
                },
                onChangeEnd: (val) {
                  widget.onRelease(_value);
                },
              ),
            ),
          ),
        ],
      ),
    );
  }
}
