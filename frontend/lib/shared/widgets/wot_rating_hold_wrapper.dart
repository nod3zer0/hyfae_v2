import 'package:flutter/material.dart';
import '../models/trust_compass_result.dart';
import '../theme/app_theme.dart';
import 'compass_grid.dart';

class WotRatingHoldWrapper extends StatefulWidget {
  const WotRatingHoldWrapper({
    super.key,
    required this.child,
    required this.onRatingSelected,
  });

  final Widget child;
  final void Function(TrustCompassResult result) onRatingSelected;

  @override
  State<WotRatingHoldWrapper> createState() => _WotRatingHoldWrapperState();
}

class _WotRatingHoldWrapperState extends State<WotRatingHoldWrapper> {
  OverlayEntry? _overlayEntry;
  final ValueNotifier<Offset> _dragNotifier = ValueNotifier(Offset.zero);
  bool _movedDuringHold = false;
  Offset _compassCenter = Offset.zero;

  void _showOverlay(BuildContext context, Offset globalPos) {
    _movedDuringHold = false;
    _dragNotifier.value = Offset.zero;

    final RenderBox renderBox = context.findRenderObject() as RenderBox;
    final Offset offset = renderBox.localToGlobal(Offset.zero);

    final double left = (offset.dx - 90).clamp(16.0, MediaQuery.of(context).size.width - 200.0);
    final double top = offset.dy - 220;
    _compassCenter = Offset(left + 92, top + 115);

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
            left: left,
            top: top,
            child: Material(
              color: Colors.transparent,
              child: _InlineCompass(
                dragNotifier: _dragNotifier,
                onRelease: (result) {
                  widget.onRatingSelected(result);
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

  void _handleUpdate(Offset globalPos) {
    if (_overlayEntry == null) return;
    _movedDuringHold = true;
    final Offset delta = globalPos - _compassCenter;
    final double nx = (delta.dx / 80).clamp(-1.0, 1.0);
    final double ny = (delta.dy / 80).clamp(-1.0, 1.0);
    _dragNotifier.value = Offset(nx, ny);
  }

  void _handleEnd() {
    if (_movedDuringHold && _overlayEntry != null) {
      widget.onRatingSelected(
          TrustCompassResult(x: _dragNotifier.value.dx, y: _dragNotifier.value.dy, contextNote: null));
      _hideOverlay();
    }
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onLongPressStart: (details) => _showOverlay(context, details.globalPosition),
      onLongPressMoveUpdate: (details) => _handleUpdate(details.globalPosition),
      onLongPressEnd: (details) => _handleEnd(),
      onLongPressCancel: () => _handleEnd(),
      child: widget.child,
    );
  }
}

class _InlineCompass extends StatefulWidget {
  const _InlineCompass({
    required this.onRelease,
    required this.onCancel,
    this.dragNotifier,
  });

  final ValueChanged<TrustCompassResult> onRelease;
  final VoidCallback onCancel;
  final ValueNotifier<Offset>? dragNotifier;

  @override
  State<_InlineCompass> createState() => _InlineCompassState();
}

class _InlineCompassState extends State<_InlineCompass> {
  double _x = 0.0;
  double _y = 0.0;

  @override
  void initState() {
    super.initState();
    widget.dragNotifier?.addListener(_syncNotifier);
  }

  @override
  void dispose() {
    widget.dragNotifier?.removeListener(_syncNotifier);
    super.dispose();
  }

  void _syncNotifier() {
    if (widget.dragNotifier != null) {
      setState(() {
        _x = widget.dragNotifier!.value.dx;
        _y = widget.dragNotifier!.value.dy;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: HyfaeColors.accent, width: 1),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withOpacity(0.5),
            blurRadius: 10,
            offset: const Offset(0, 4),
          ),
        ],
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Text(
            'Quick Evaluate',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 11,
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 8),
          CompassGrid(
            size: 160,
            x: _x,
            y: _y,
            onPositionChanged: (nx, ny) {
              setState(() {
                _x = nx;
                _y = ny;
              });
            },
            onDragEnd: () {
              widget.onRelease(TrustCompassResult(x: _x, y: _y, contextNote: null));
            },
          ),
        ],
      ),
    );
  }
}
