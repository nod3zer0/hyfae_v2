import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:http/http.dart' as http;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/telemetry/telemetry_service.dart';
import '../../shared/theme/app_theme.dart';

/// The report flow (product-insights ticket 02, the sweep's grilling
/// 2026-11-20): the reader reports something that is not working -
/// the current screen is captured, the reader draws over the still
/// (freehand, one color), describes what happened, picks a category,
/// and the whole thing POSTs to the ingester with automatic context
/// attached (app version, screen, the recent telemetry tail - counters
/// and durations, never content).
///
/// Custody and privacy posture (the grilling's Q5/Q7):
/// - the entry point lives in the drawer, which opens from the feed -
///   the DM surface has no report affordance, so a DM can never ride a
///   report by accident;
/// - the send step shows a check-the-screenshot line before anything
///   leaves the device;
/// - the automatic context is counters and durations, never posts.
///
/// `REPORT_URL` can override the ingester's base. Otherwise the flow uses the
/// TELEMETRY_URL origin, so a study build needs only one collector setting.
/// With neither configured, the sheet still composes but reports the missing
/// endpoint instead of failing silently.
class ReportIssueSheet extends ConsumerStatefulWidget {
  const ReportIssueSheet({super.key, required this.screenName});

  /// The shell's capture boundary. The app shell mounts one
  /// RepaintBoundary under [reportCaptureKey] so any screen beneath a
  /// route can be captured when the report opens.
  static final GlobalKey reportCaptureKey = GlobalKey(
    debugLabel: 'report-capture',
  );

  /// The screen the report opens from - the automatic context's
  /// location half.
  final String screenName;

  static Future<void> show(BuildContext context, String screenName) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: HyfaeColors.card,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
      builder: (_) => ReportIssueSheet(screenName: screenName),
    );
  }

  @override
  ConsumerState<ReportIssueSheet> createState() => _ReportIssueSheetState();
}

class _ReportIssueSheetState extends ConsumerState<ReportIssueSheet> {
  final TextEditingController _description = TextEditingController();
  String _category = 'bug';
  ui.Image? _captured;
  final List<Offset?> _strokes = <Offset?>[];
  bool _sending = false;
  String? _error;

  static const List<(String, String)> _categories = <(String, String)>[
    ('bug', 'Bug'),
    ('improvement', 'Improvement'),
    ('ux', 'UX'),
    ('performance', 'Performance'),
    ('other', 'Other'),
  ];

  @override
  void initState() {
    super.initState();
    _capture();
  }

  Future<void> _capture() async {
    final RenderRepaintBoundary? boundary =
        ReportIssueSheet.reportCaptureKey.currentContext?.findRenderObject()
            as RenderRepaintBoundary?;
    if (boundary == null) return;
    try {
      final ui.Image image = await boundary.toImage(pixelRatio: 2.0);
      if (mounted) setState(() => _captured = image);
    } on Object {
      // No capture (the boundary is not painted on this tier yet): the
      // report continues text-only - a report without a screenshot is
      // still a report.
    }
  }

  Future<void> _send() async {
    if (_sending) return;
    const String configuredUrl = String.fromEnvironment('REPORT_URL');
    final String url = configuredUrl.isNotEmpty
        ? configuredUrl
        : TelemetryService.instance.reportBaseUrl;
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (_description.text.trim().isEmpty) {
      setState(() => _error = l10n.reportDescriptionRequired);
      return;
    }
    if (url.isEmpty) {
      setState(() => _error = l10n.reportNoEndpoint);
      return;
    }
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final PackageInfo info = await PackageInfo.fromPlatform();
      final tail = TelemetryService.instance.pendingSnapshot
          .skip(
            (TelemetryService.instance.pendingCount - 20).clamp(
              0,
              TelemetryService.instance.pendingCount,
            ),
          )
          .toList(growable: false);
      final body = http.MultipartRequest('POST', Uri.parse('$url/v1/report'))
        ..headers.addAll(TelemetryService.instance.collectorAuthHeaders)
        ..fields['description'] = _description.text.trim()
        ..fields['category'] = _category
        ..fields['context'] =
            '{"appVersion":"${info.version}",'
            '"screen":"${widget.screenName}",'
            '"telemetryTail":${_tailJson(tail)}}';
      final ui.Image? shot = _captured;
      if (shot != null) {
        final ByteData? bytes = await shot.toByteData(
          format: ui.ImageByteFormat.png,
        );
        if (bytes != null) {
          body.files.add(
            http.MultipartFile.fromBytes(
              'screenshot',
              bytes.buffer.asUint8List(),
              filename: 'screenshot.png',
            ),
          );
        }
      }
      final http.Client client = http.Client();
      try {
        final http.StreamedResponse response = await client
            .send(body)
            .timeout(const Duration(seconds: 30));
        if (response.statusCode < 200 || response.statusCode >= 300) {
          throw Exception('ingester answered ${response.statusCode}');
        }
      } finally {
        client.close();
      }
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.reportSent)));
      }
    } on Object {
      if (mounted) setState(() => _error = l10n.reportSendFailed);
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  String _tailJson(List<String> lines) {
    final StringBuffer sb = StringBuffer('[');
    for (int i = 0; i < lines.length; i++) {
      if (i > 0) sb.write(',');
      sb.write(lines[i]);
    }
    return '$sb]';
  }

  @override
  void dispose() {
    _description.dispose();
    _captured?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(
              l10n.reportTitle,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 16,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            // The captured still with the freehand annotation layer -
            // one color, one width, clear-all. The circle covers the
            // "point at the broken thing" job (the sweep's Q6).
            _AnnotateCanvas(
              captured: _captured,
              strokes: _strokes,
              // The tick repaints DURING the drag: without it the
              // strokes list mutates silently and the canvas only
              // repaints at pan end — the reader draws blind and the
              // line pops in when the finger lifts.
              onStrokeTick: () => setState(() {}),
              onStrokeEnd: () => setState(() {}),
            ),
            Row(
              children: <Widget>[
                TextButton(
                  onPressed: () => setState(() => _strokes.clear()),
                  child: Text(l10n.reportClearDrawing),
                ),
                Expanded(
                  child: Text(
                    l10n.reportDrawHint,
                    textAlign: TextAlign.right,
                    style: const TextStyle(
                      color: HyfaeTokens.textSecondary,
                      fontSize: 12,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            // The category chips (the sweep's "filter bugs,
            // improvements, UX issues" ask).
            Wrap(
              spacing: HyfaeTokens.space1,
              children: <Widget>[
                for (final (String value, String label) in _categories)
                  ChoiceChip(
                    label: Text(label),
                    selected: _category == value,
                    onSelected: (selected) {
                      if (selected) setState(() => _category = value);
                    },
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            TextField(
              controller: _description,
              maxLines: 4,
              decoration: InputDecoration(
                hintText: l10n.reportDescriptionHint,
                border: const OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            // The pre-send check (the grilling's Q5 posture): the
            // screenshot may carry private content the reader did not
            // mean to share - the send step says so, every time.
            Text(
              l10n.reportPrivacyCheck,
              style: const TextStyle(
                color: HyfaeTokens.textSecondary,
                fontSize: 12,
              ),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                child: Text(
                  _error!,
                  style: const TextStyle(color: HyfaeColors.red, fontSize: 12),
                ),
              ),
            const SizedBox(height: HyfaeTokens.space2),
            FilledButton(
              onPressed: _sending ? null : _send,
              child: Text(_sending ? l10n.reportSending : l10n.reportSend),
            ),
          ],
        ),
      ),
    );
  }
}

/// The freehand annotation layer over the captured still: one accent
/// color, one width, strokes collected as point runs; a null point
/// starts a new run.
class _AnnotateCanvas extends StatelessWidget {
  const _AnnotateCanvas({
    required this.captured,
    required this.strokes,
    required this.onStrokeTick,
    required this.onStrokeEnd,
  });

  final ui.Image? captured;
  final List<Offset?> strokes;
  final VoidCallback onStrokeTick;
  final VoidCallback onStrokeEnd;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (captured == null) {
      return Container(
        height: 120,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          border: Border.all(color: HyfaeTokens.outline),
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        ),
        child: Text(
          l10n.reportNoCapture,
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
        ),
      );
    }
    return GestureDetector(
      onPanStart: (DragStartDetails details) {
        strokes.add(details.localPosition);
        onStrokeTick();
      },
      onPanUpdate: (DragUpdateDetails details) {
        strokes.add(details.localPosition);
        onStrokeTick();
      },
      onPanEnd: (DragEndDetails details) => strokes.add(null),
      child: AspectRatio(
        aspectRatio: 0.55,
        child: CustomPaint(
          foregroundPainter: _StrokePainter(strokes: strokes),
          child: RawImage(image: captured, fit: BoxFit.contain),
        ),
      ),
    );
  }
}

class _StrokePainter extends CustomPainter {
  const _StrokePainter({required this.strokes});

  final List<Offset?> strokes;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint paint = Paint()
      ..color = HyfaeColors.accent
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3
      ..strokeCap = StrokeCap.round;
    for (int i = 0; i < strokes.length; i++) {
      final Offset? point = strokes[i];
      if (point == null) continue;
      final Offset? next = i + 1 < strokes.length ? strokes[i + 1] : null;
      if (next != null) {
        canvas.drawLine(point, next, paint);
      } else {
        canvas.drawCircle(point, 1.5, paint);
      }
    }
  }

  @override
  bool shouldRepaint(_StrokePainter oldDelegate) => true;
}
