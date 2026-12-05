import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';

/// The QR scan screen: the camera half of the verified handoff (the
/// profile's QR dialog shows your key; this one reads someone else's).
/// A scanned or gallery-decoded payload is handed back to the caller as
/// raw text — the follow sheet normalizes npub/nostr: spellings.
///
/// The camera is Android/iOS only (mobile_scanner's native tiers): the
/// entry point hides on desktop and web rather than offering a control
/// that cannot work.
class QrScanScreen extends StatefulWidget {
  const QrScanScreen({super.key});

  @override
  State<QrScanScreen> createState() => _QrScanScreenState();
}

class _QrScanScreenState extends State<QrScanScreen> {
  final MobileScannerController _controller = MobileScannerController(
    // A QR of a 63-character npub is small and usually held close:
    // continuous autofocus hunting wastes battery for nothing.
    autoStart: true,
    formats: const <BarcodeFormat>[BarcodeFormat.qrCode],
  );
  bool _decodingGallery = false;
  Object? _galleryError;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _handOff(String? raw) {
    if (raw == null || raw.isEmpty) return;
    if (!mounted) return;
    Navigator.of(context).pop(raw);
  }

  Future<void> _scanFromGallery() async {
    if (_decodingGallery) return;
    setState(() {
      _decodingGallery = true;
      _galleryError = null;
    });
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      final XFile? picked = await openFile(
        acceptedTypeGroups: <XTypeGroup>[
          XTypeGroup(
            label: l10n.qrScanImageTypeGroup,
            extensions: <String>['png', 'jpg', 'jpeg', 'webp'],
          ),
        ],
      );
      if (picked == null) {
        if (mounted) setState(() => _decodingGallery = false);
        return;
      }
      // analyzeImage decodes a static file through the same barcode
      // pipeline the camera feeds — one read, no live session needed.
      final BarcodeCapture? capture = await _controller.analyzeImage(picked.path);
      final String? value = capture?.barcodes
          .map((Barcode b) => b.rawValue)
          .where((String? v) => v != null && v.isNotEmpty)
          .cast<String>()
          .firstOrNull;
      if (!mounted) return;
      setState(() => _decodingGallery = false);
      if (value == null) {
        setState(() => _galleryError = 'no QR code found in that image');
        return;
      }
      _handOff(value);
    } on Object catch (e) {
      if (!mounted) return;
      setState(() {
        _decodingGallery = false;
        _galleryError = e;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.qrScanTitle),
        actions: <Widget>[
          IconButton(
            icon: const Icon(Icons.photo_library_outlined),
            tooltip: l10n.qrScanFromImage,
            onPressed: _decodingGallery ? null : _scanFromGallery,
          ),
        ],
      ),
      body: Column(
        children: <Widget>[
          Expanded(
            child: Stack(
              children: <Widget>[
                MobileScanner(
                  controller: _controller,
                  onDetect: (BarcodeCapture capture) {
                    final String? value = capture.barcodes
                        .map((Barcode b) => b.rawValue)
                        .where((String? v) => v != null && v.isNotEmpty)
                        .cast<String>()
                        .firstOrNull;
                    _handOff(value);
                  },
                ),
                // The framing hint: a reader holds the other device's
                // screen roughly centered — say so, don't imply the
                // camera knows where to look.
                Align(
                  alignment: Alignment.bottomCenter,
                  child: Padding(
                    padding: const EdgeInsets.all(HyfaeTokens.space4),
                    child: Text(
                      l10n.qrScanHint,
                      style: const TextStyle(
                        color: Colors.white,
                        fontSize: 13,
                        shadows: <Shadow>[
                          Shadow(blurRadius: 4, color: Colors.black54),
                        ],
                      ),
                      textAlign: TextAlign.center,
                    ),
                  ),
                ),
              ],
            ),
          ),
          if (_galleryError != null)
            Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              child: Text(
                '$_galleryError',
                style: const TextStyle(color: HyfaeColors.red),
                textAlign: TextAlign.center,
              ),
            ),
        ],
      ),
    );
  }
}
