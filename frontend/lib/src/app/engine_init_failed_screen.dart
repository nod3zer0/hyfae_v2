import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../core/ffi/hyfae_engine.dart';

/// The screen for a node that LOADED and refused to BOOT.
///
/// It exists because until user-testing ticket 01 the engine's own boot
/// failure called `log.Fatalf` inside the library the app had already loaded:
/// the process carrying the Flutter view exited, so a full data directory or
/// an unreadable key closed the window with no message anywhere. The engine
/// now reports the failure instead, and this screen is the other half - a
/// nonzero boot is stated, in the locale the app runs in, with the one action
/// that is real (try again) and the text a report needs.
///
/// Deliberately NOT [EmptyStatePlaceholder]: that widget is a list's "nothing
/// here yet" (icon plus one dim line, no actions), and a node that will not
/// start is neither empty nor waiting. Nor is this the mock-engine banner
/// (app.dart) - a banner over a working-looking app is what this failure must
/// not become.
///
/// The red rides the icon, never the sentences: red words fail contrast at
/// text weight, and the words are the part that has to be read (design
/// doctrine, the map pass's fourth class).
class EngineInitFailedScreen extends StatelessWidget {
  const EngineInitFailedScreen({
    super.key,
    required this.failure,
    required this.onRetry,
    this.retrying = false,
  });

  /// What the engine reported, verbatim: the stage word it named and its own
  /// message. Either can be empty on an engine build predating
  /// `hy_last_error_json`, which is why the copy is written for an unknown
  /// cause rather than a guessed one.
  final EngineInitException failure;

  /// Re-runs the whole boot. Not optional and not a no-op: the shell owns the
  /// engine object, so a retry has to go through it (see `HyfaeApp`), and a
  /// button that re-displayed the same error would be the disabled look on a
  /// control that is not disabled.
  final Future<void> Function() onRetry;

  /// True while a retry is in flight. The button disables and renames itself;
  /// a boot is fast but not instant, and an unresponsive primary action is
  /// indistinguishable from a second failure.
  final bool retrying;

  /// The stage word is the engine's own vocabulary (cmd/hyfae_ffi/engine.go),
  /// so the mapping lives next to the sentences it picks. Anything else -
  /// including "" from an older library - gets the unknown branch: naming a
  /// cause the engine did not report would be copy lying about behavior.
  String _explanation(AppLocalizations l10n) => switch (failure.stage) {
    'identity' => l10n.engineFailedIdentity,
    'store' => l10n.engineFailedStore,
    'engine' => l10n.engineFailedEngine,
    _ => l10n.engineFailedUnknown,
  };

  /// The clipboard payload: the engine's verbatim line, because it is the
  /// diagnostic and translating it would break the match against a Go error
  /// string. The stage leads when there is no line at all.
  String get _reportText {
    final String stage = failure.stage.isEmpty ? 'unknown' : failure.stage;
    if (failure.message.isEmpty) return 'hy_init failed (stage: $stage)';
    return failure.message;
  }

  void _copyReport(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    Clipboard.setData(ClipboardData(text: _reportText));
    // The app's one "copied" string (debugCopiedToClipboard), reused rather
    // than duplicated: a second key with the same text is how two copies of
    // one sentence start disagreeing in the Czech table.
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(l10n.debugCopiedToClipboard)));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space5,
              vertical: HyfaeTokens.space6,
            ),
            // The cap keeps the reading measure short on a desktop window -
            // this screen is read once, in a bad moment, and it should not
            // require scanning a wall of text.
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 520),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // No semanticLabel: the title line follows immediately, and
                  // a screen reader would read the same sentence twice.
                  const Icon(
                    Icons.error_outline,
                    size: 32,
                    color: HyfaeTokens.red,
                  ),
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(l10n.engineFailedTitle, style: HyfaeText.display),
                  const SizedBox(height: HyfaeTokens.space3),
                  Text(_explanation(l10n), style: HyfaeText.body),
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(
                    l10n.engineFailedNonDestructive,
                    style: HyfaeText.bodySmall,
                  ),
                  const SizedBox(height: HyfaeTokens.space5),
                  Row(
                    children: <Widget>[
                      FilledButton(
                        onPressed: retrying ? null : () => onRetry(),
                        child: Text(
                          retrying
                              ? l10n.engineFailedRetrying
                              : l10n.engineFailedRetry,
                        ),
                      ),
                      const SizedBox(width: HyfaeTokens.space2),
                      TextButton(
                        onPressed: () => _copyReport(context),
                        child: Text(l10n.engineFailedCopy),
                      ),
                    ],
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(
                    kIsWeb
                        ? l10n.engineFailedReloadHint
                        : l10n.engineFailedRestartHint,
                    style: HyfaeText.caption,
                  ),
                  if (failure.message.isNotEmpty) ...<Widget>[
                    const SizedBox(height: HyfaeTokens.space5),
                    Container(
                      width: double.infinity,
                      padding: const EdgeInsets.all(HyfaeTokens.space3),
                      decoration: BoxDecoration(
                        color: HyfaeTokens.surfaceHigh,
                        borderRadius: BorderRadius.circular(
                          HyfaeTokens.radiusSm,
                        ),
                        // Full hairline, never one accent side (house rule).
                        border: Border.all(
                          color: HyfaeTokens.outline,
                          width: 0.5,
                        ),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          // w500 for structure, content tier for legibility:
                          // accent would make a technical overline the
                          // loudest thing in the box.
                          Text(
                            l10n.engineFailedDetails,
                            style: HyfaeText.label.copyWith(
                              color: HyfaeTokens.textSecondary,
                            ),
                          ),
                          const SizedBox(height: HyfaeTokens.space2),
                          // Selectable as well as copyable: the line is the
                          // thing a report needs, and a reader who wants part
                          // of it should get that part.
                          SelectableText(
                            failure.message,
                            style: HyfaeText.bodySmall,
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
