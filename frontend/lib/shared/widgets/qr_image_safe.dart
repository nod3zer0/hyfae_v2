import 'package:flutter/material.dart';
import 'package:qr/qr.dart';

/// WASM-safe QR rendering. [QrImageView] (qr_flutter 4.1.x) freezes the
/// WASM build at first paint — the same report the media tier's JS bridge
/// had — so the profile's npub dialog renders from the `qr` encoder qr_flutter
/// already depends on, with a plain CustomPainter over the module matrix.
/// The encoder is pure Dart and runs everywhere the engine does.
class QrImageSafe extends StatelessWidget {
  const QrImageSafe({super.key, required this.data, required this.size});

  final String data;
  final double size;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: Size.square(size),
      painter: _QrMatrixPainter(data: data),
    );
  }
}

class _QrMatrixPainter extends CustomPainter {
  const _QrMatrixPainter({required this.data});

  final String data;

  static const Color _dark = Color(0xFF000000);

  @override
  void paint(Canvas canvas, Size size) {
    // errorCorrectLevel: M is the scannability/robustness middle the spec
    // suggests for text payloads; version is auto-selected from length.
    final qr = QrCode.fromData(
      data: data,
      errorCorrectLevel: QrErrorCorrectLevel.M,
    );
    final QrImage image = QrImage(qr);
    final int modules = image.moduleCount;
    final double cell = size.width / modules;

    final Paint paint = Paint()..color = _dark;
    // White background: the quiet zone IS the scannability requirement —
    // dark modules need a light border or scanners refuse the code.
    canvas.drawRect(Offset.zero & size, Paint()..color = Colors.white);

    for (int y = 0; y < modules; y++) {
      for (int x = 0; x < modules; x++) {
        if (image.isDark(y, x)) {
          canvas.drawRect(
            Rect.fromLTWH(x * cell, y * cell, cell, cell),
            paint,
          );
        }
      }
    }
  }

  @override
  bool shouldRepaint(covariant _QrMatrixPainter oldDelegate) =>
      oldDelegate.data != data;
}
