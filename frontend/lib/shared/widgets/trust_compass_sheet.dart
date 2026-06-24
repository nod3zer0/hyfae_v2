import 'dart:math' as math;
import 'package:flutter/material.dart';

import '../models/trust_compass_result.dart';
import '../theme/app_theme.dart';
import 'compass_grid.dart';

/// A 2D evaluation grid bottom sheet — the "Trust Compass".
///
/// The user drags a marker on a coordinate plane to rate content:
///   Y-axis: Constructive (+1) ↔ Destructive (-1)
///   X-axis: Playful (-1) ↔ Serious (+1)
///
/// Usage:
/// ```dart
/// final result = await TrustCompassSheet.show(
///   context,
///   targetId: post.id,
///   targetNickname: post.author.nickname ?? 'anon',
///   showContextField: true,
/// );
/// if (result != null) {
///   // TODO: POST /wot/evaluate with result.toJson()
/// }
/// ```
class TrustCompassSheet extends StatefulWidget {
  const TrustCompassSheet({
    super.key,
    required this.targetId,
    required this.targetNickname,
    required this.onSubmit,
    this.showContextField = true,
  });

  final String targetId;
  final String targetNickname;
  final void Function(TrustCompassResult? result) onSubmit;
  final bool showContextField;

  static Future<TrustCompassResult?> show(
    BuildContext context, {
    required String targetId,
    required String targetNickname,
    bool showContextField = true,
  }) {
    return showModalBottomSheet<TrustCompassResult?>(
      context: context,
      isScrollControlled: true,
      enableDrag: true,
      builder: (builderContext) => TrustCompassSheet(
        targetId: targetId,
        targetNickname: targetNickname,
        showContextField: showContextField,
        onSubmit: (result) {
          // Use the builder context which is guaranteed to be valid
          if (builderContext.mounted) {
            Navigator.of(builderContext).pop(result);
          }
        },
      ),
    );
  }

  @override
  State<TrustCompassSheet> createState() => _TrustCompassSheetState();
}

class _TrustCompassSheetState extends State<TrustCompassSheet> {
  // Normalised position: x, y in [-1.0, 1.0]. Starts at centre.
  double _x = 0.0;
  double _y = 0.0;

  final TextEditingController _noteController = TextEditingController();

  bool get _isEmergency => _y <= -0.95;

  @override
  void dispose() {
    _noteController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final bool emergency = _isEmergency;

    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(
          left: 16,
          right: 16,
          top: 8,
          bottom: MediaQuery.of(context).viewInsets.bottom + 16,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            // Title
            Text(
              'Evaluate "${widget.targetNickname}"',
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 12),

            // ── 2D Grid ──────────────────────────────────────────────────
            CompassGrid(
              size: 240,
              x: _x,
              y: _y,
              onPositionChanged: (double nx, double ny) {
                setState(() {
                  _x = nx;
                  _y = ny;
                });
              },
            ),

            const SizedBox(height: 12),

            // Quadrant label readout
            Text(
              _quadrantLabel(_x, _y),
              style: TextStyle(
                color: _quadrantColor(_x, _y),
                fontSize: 11,
                fontWeight: FontWeight.w500,
              ),
            ),

            const SizedBox(height: 12),

            if (widget.showContextField) ...[
              // Context note field
              TextField(
                controller: _noteController,
                style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
                maxLines: 2,
                decoration: const InputDecoration(
                  hintText: 'Add Context (Optional)',
                ),
              ),
              const SizedBox(height: 16),
            ],

            // Action buttons
            Row(
              children: <Widget>[
                // Cancel
                Expanded(
                  child: OutlinedButton(
                    onPressed: () => widget.onSubmit(null),
                    child: const Text('Cancel'),
                  ),
                ),
                const SizedBox(width: 10),
                // Submit / Report
                Expanded(
                  flex: 2,
                  child: AnimatedContainer(
                    duration: const Duration(milliseconds: 250),
                    child: FilledButton(
                      onPressed: () {
                        widget.onSubmit(
                          TrustCompassResult(
                            x: _x,
                            y: _y,
                            contextNote: (widget.showContextField && _noteController.text.trim().isNotEmpty)
                                ? _noteController.text.trim()
                                : null,
                          ),
                        );
                      },
                      style: FilledButton.styleFrom(
                        backgroundColor:
                            emergency ? HyfaeColors.red : HyfaeColors.accentDim,
                        foregroundColor:
                            emergency ? Colors.white : HyfaeColors.accent,
                        side: BorderSide(
                          color: emergency
                              ? HyfaeColors.red
                              : HyfaeColors.accent,
                          width: 0.5,
                        ),
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(8),
                        ),
                      ),
                      child: Text(
                        emergency ? 'Report & Sever Connection' : 'Submit',
                        style: const TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  String _quadrantLabel(double x, double y) {
    if (y.abs() < 0.1 && x.abs() < 0.1) return '◎ Centre — Neutral';
    final String vert = y >= 0 ? 'Constructive' : 'Destructive';
    final String horiz = x >= 0 ? 'Serious' : 'Playful';
    return '$vert · $horiz';
  }

  Color _quadrantColor(double x, double y) {
    if (y < -0.6) return HyfaeColors.red;
    if (y < 0) return HyfaeColors.amber;
    return HyfaeColors.accent;
  }
}
