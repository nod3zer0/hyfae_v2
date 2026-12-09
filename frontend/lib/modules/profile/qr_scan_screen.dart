import 'package:file_selector/file_selector.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';

/// The QR scan screen: the camera half of the verified handoff (the
/// profile's QR dialog shows your key; this one reads someone else's).
/// A scanned or gallery-decoded payload is handed back to the caller as
/// raw text — the follow sheet normalizes npub/nostr: spellings.
///
/// The camera runs on Android/iOS (mobile_scanner's native tiers) and
/// on the web tier (the browser's BarcodeDetector API, or the package's
/// zxing-wasm reader on browsers without it). Only the desktop tiers
/// lack it, and the entry point there stays hidden. Gallery decoding
/// rides `analyzeImage`, which has no web implementation — that path is
/// native-only and its button disappears on web.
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

  /// Gallery decoding needs `analyzeImage`, which the web
  /// implementation throws UnsupportedError for — the picker path is
  /// native-tier only.
  bool get _gallerySupported => !kIsWeb;

  @override
  void dispose() {
    // The controller's own dispose stops the camera session on every
    // tier; on the web that teardown is what ends the live stream (and
    // with it the browser's recording indicator).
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
            onPressed: _gallerySupported && !_decodingGallery
                ? _scanFromGallery
                : null,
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
                  // The camera can fail to come up at all: the user
                  // declines the permission prompt, the page is not a
                  // secure context (getUserMedia is HTTPS/localhost
                  // only), the browser holds no camera. Say what
                  // happened and why — an opaque empty black square
                  // reads as a frozen app, and the back gesture is not
                  // an error message.
                  errorBuilder: (BuildContext context, Object error) {
                    return _ScanErrorView(error: error, l10n: l10n);
                  },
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

/// The camera-unavailable explanation: the platform exception's own
/// message first (it carries the browser's NotAllowedError text or the
/// mobile OS's), then the permission/HTTPS hint that covers most of the
/// web-tier cases.
class _ScanErrorView extends StatelessWidget {
  const _ScanErrorView({required this.error, required this.l10n});

  final Object error;
  final AppLocalizations l10n;

  String get _detail {
    if (error is MobileScannerException) {
      final MobileScannerException e = error as MobileScannerException;
      final String? message = e.errorDetails?.message;
      if (message != null && message.isNotEmpty) return message;
      return e.errorCode.message;
    }
    final String s = error.toString();
    if (s.isNotEmpty) return s;
    return l10n.qrScanCameraError;
  }

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space5),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            const Icon(
              Icons.no_photography_outlined,
              color: Colors.white70,
              size: 40,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              l10n.qrScanCameraError,
              style: const TextStyle(color: Colors.white),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: HyfaeTokens.space2),
            Text(
              _detail,
              style: const TextStyle(color: Colors.white70, fontSize: 12),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }
}
