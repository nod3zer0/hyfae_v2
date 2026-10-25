import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/diagnostics/diagnostics_store.dart';
import '../../shared/theme/app_theme.dart';

/// User-testing ticket 07: the app's [ErrorWidget.builder]. A widget that
/// throws during build, layout, or paint must not leave a blank gap (the
/// default release-mode ErrorWidget paints nothing) — the reader should see
/// a small honest state instead, and the failure must land in the
/// diagnostics buffer, because a tester's "there was an empty space for a
/// moment" needs an artifact behind it.
///
/// Recording happens IN the builder, not in 'FlutterError.onError': every
/// path that shows this surface went through onError first (main.dart's
/// handler), so exactly one of the two recording points would double-count —
/// and onError is where tests do not reach. One record per built surface,
/// no matter who asked for it.
Widget hyfaeErrorWidget(FlutterErrorDetails details) {
  DiagnosticsStore.instance.recordRenderError(
    message: safeFirstLine(details.exceptionAsString()),
    detail:
        '${details.exception.runtimeType}${stackHead(details.stack)}',
  );
  return HyfaeRenderErrorSurface(details: details);
}

/// The first line of an exception's text, trimmed. A full exception text is
/// NOT recorded: several Dart exception types (FormatException is the known
/// case) embed the offending input after the first newline, and the input
/// was often a remote author's text. The first line is the human message;
/// everything below it is unvetted.
String safeFirstLine(String text) {
  final int newline = text.indexOf('\n');
  final String first = (newline < 0 ? text : text.substring(0, newline)).trim();
  return first.isEmpty ? '(empty exception message)' : first;
}

/// The first stack line, for the entry's detail. Stack frames name code,
/// not content; the first own-package frame is the useful bit and this
/// keeps the entry short.
String stackHead(StackTrace? stack) {
  if (stack == null) return '';
  final List<String> lines = stack.toString().split('\n');
  for (final String line in lines) {
    final String trimmed = line.trim();
    if (trimmed.isNotEmpty) return '\n$trimmed';
  }
  return '';
}

/// The replacement for the default ErrorWidget: a small honest state in the
/// app's own type and color, sized defensively so it cannot itself overflow
/// in the narrow corner it usually lands in (an error inside an error is
/// the failure this whole ticket exists to prevent).
class HyfaeRenderErrorSurface extends StatelessWidget {
  const HyfaeRenderErrorSurface({super.key, required this.details});

  final FlutterErrorDetails details;

  // English fallbacks for the vanishing case that the erroring widget sits
  // ABOVE the localizations delegate (an error in the app root itself was
  // what one guardless version of this surface would then rethrow).
  static const String _fallbackTitle = 'Something here failed to draw';
  static const String _fallbackBody =
      'The rest of the app keeps working. The failure was written to '
      'Settings - Diagnostics.';
  static const String _fallbackCopy = 'Copy diagnostics';

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        // A thrown widget inside a chip or a list tile gets a few dozen
        // dp of room. A full sentence there would overflow and throw
        // again, so small boxes get only the mark; the diagnostics entry
        // (already recorded) says the rest on any screen that has room.
        if (constraints.maxWidth < 200 || constraints.maxHeight < 120) {
          return const Center(
            child: Icon(
              Icons.error_outline,
              size: 20,
              color: HyfaeTokens.red,
            ),
          );
        }
        AppLocalizations? l10n;
        try {
          l10n = AppLocalizations.of(context);
        } catch (_) {
          l10n = null;
        }
        final String title = l10n?.errorRenderTitle ?? _fallbackTitle;
        final String body = l10n?.errorRenderBody ?? _fallbackBody;
        final String copyLabel = l10n?.diagnosticsCopyAction ?? _fallbackCopy;

        return Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                const Icon(
                  Icons.error_outline,
                  size: 32,
                  color: HyfaeTokens.red,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                Text(title, style: HyfaeText.heading, textAlign: TextAlign.center),
                const SizedBox(height: HyfaeTokens.space2),
                Text(body, style: HyfaeText.bodySmall, textAlign: TextAlign.center),
                if (kDebugMode) ...<Widget>[
                  const SizedBox(height: HyfaeTokens.space2),
                  // Debug builds are the developer moment: the exception's
                  // first line on screen saves a trip to the console. Never
                  // in release — the same first-line rule as the buffer.
                  Text(
                    safeFirstLine(details.exceptionAsString()),
                    style: HyfaeText.caption,
                    textAlign: TextAlign.center,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
                const SizedBox(height: HyfaeTokens.space3),
                TextButton.icon(
                  icon: const Icon(Icons.copy_outlined, size: 16),
                  label: Text(copyLabel),
                  onPressed: () {
                    unawaited(_copyBundle(context));
                  },
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  /// Copies the whole diagnostics bundle, not just this failure: a tester
  /// reporting "something flashed red" cannot know which entry matters, and
  /// a ring of 256 last failures is small enough to always ask for all of.
  Future<void> _copyBundle(BuildContext context) async {
    await Clipboard.setData(
      ClipboardData(text: DiagnosticsStore.instance.exportText()),
    );
    if (!context.mounted) return;
    AppLocalizations? l10n;
    try {
      l10n = AppLocalizations.of(context);
    } catch (_) {
      l10n = null;
    }
    // A snackbar needs a Scaffold below the messenger, and an error widget
    // is exactly the surface that can land without one (an error in the
    // home route's own scaffold). Copy still happened; the confirmation is
    // the part that is optional.
    final ScaffoldMessengerState? messenger = ScaffoldMessenger.maybeOf(context);
    if (messenger == null || Scaffold.maybeOf(context) == null) return;
    messenger.showSnackBar(
      SnackBar(
        content: Text(l10n?.diagnosticsCopiedReport ?? 'Diagnostics copied.'),
      ),
    );
  }
}
