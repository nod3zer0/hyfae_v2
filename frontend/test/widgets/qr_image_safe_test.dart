import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/qr_image_safe.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;

// The live-app repro: the npub dialog froze at first paint and the hit
// test later died on a never-sized render box. These tests isolate
// whether the WASM-safe QR painter throws during layout or paint.
void main() {
  const String hex =
      '3f4d2a9c1b8e7f605a4c3d2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a';
  final String npubStr = npub.encodeNpub(hex) ?? '';

  testWidgets('QrImageSafe paints an npub without throwing', (tester) async {
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: Center(child: QrImageSafe(data: npubStr, size: 280)),
      ),
    ));
    await tester.pump();
    expect(tester.takeException(), isNull,
        reason: 'the QR painter must paint without throwing');
    expect(find.byType(QrImageSafe), findsOneWidget);
  });

  testWidgets('the npub dialog shape (LayoutBuilder inside AlertDialog) '
      'lays out and is tappable', (tester) async {
    await tester.pumpWidget(MaterialApp(
      home: Builder(
        builder: (context) {
          return Scaffold(
            body: Center(
              child: TextButton(
                onPressed: () => showDialog<void>(
                  context: context,
                  builder: (_) => AlertDialog(
                    title: const Text('npub'),
                    content: SingleChildScrollView(
                      child: Column(mainAxisSize: MainAxisSize.min, children: [
                        FittedBox(
                          fit: BoxFit.contain,
                          child: Container(
                            padding: const EdgeInsets.all(12),
                            color: Colors.white,
                            child: QrImageSafe(data: npubStr, size: 280),
                          ),
                        ),
                        const SizedBox(height: 8),
                        SelectableText(npubStr),
                      ]),
                    ),
                    actions: [
                      TextButton(
                        onPressed: () {}, // the copy stand-in
                        child: const Text('Copy'),
                      ),
                    ],
                  ),
                ),
                child: const Text('show'),
              ),
            ),
          );
        },
      ),
    ));
    await tester.tap(find.text('show'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull,
        reason: 'the dialog must lay out without throwing');

    // The copy stand-in must be hittable — the live report was that the
    // hit test died on a never-sized render box inside this dialog.
    expect(tester.getTopLeft(find.text('Copy')), isNotNull);
    await tester.tap(find.text('Copy'));
    await tester.pump();
    expect(tester.takeException(), isNull);
  });
}
