import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/diagnostics/diagnostics_store.dart';
import '../../shared/telemetry/telemetry_service.dart';
import '../../shared/theme/app_theme.dart';

/// Settings → Diagnostics (user-testing ticket 07): the readable end of
/// "nothing fails invisibly". Everything EngineHelper, the error widget,
/// boot, and the backend's log sink recordings goes here, newest first,
/// with a copy button because the entry's reader is usually a tester who
/// wants to paste it into a report, not decode it.
///
/// The screen COLLECTS nothing new — it reads DiagnosticsStore, a device-local
/// ring that starts at every launch. Ticket 08 landed the one thing that
/// moves entries off-device, and it lives here in the same card as the list
/// they belong to: the share switch, its immediate-effect caption, and the
/// what-we-collect list in the reader's own language.
class DiagnosticsScreen extends ConsumerWidget {
  const DiagnosticsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final DiagnosticsStore store = ref.watch(diagnosticsStoreProvider);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      appBar: AppBar(title: Text(l10n.diagnosticsTitle)),
      body: ListenableBuilder(
        listenable: store,
        builder: (BuildContext context, _) {
          final List<DiagnosticsEntry> entries = store.entries.reversed.toList(
            growable: false,
          );
          return ListView(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            children: <Widget>[
              // What this screen is, said in user language before any data:
              // the privacy-focused app's error screen is exactly the place
              // a reader would assume the app phones home, so the opposite
              // has to be stated where they are looking.
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: HyfaeTokens.space1,
                ),
                child: Text(l10n.diagnosticsIntro, style: HyfaeText.bodySmall),
              ),
              const SizedBox(height: HyfaeTokens.space3),
              // Ticket 08's opt-out switch, above the buffer it governs and
              // above the actions: the decision reads before the data does,
              // and the what-we-collect list sits with it, not behind a
              // "learn more" a tester would never tap.
              const _ShareSection(),
              const SizedBox(height: HyfaeTokens.space3),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space2,
                children: <Widget>[
                  FilledButton.icon(
                    icon: const Icon(Icons.copy_outlined, size: 16),
                    label: Text(l10n.diagnosticsCopyAction),
                    onPressed: () => _copyBundle(context, l10n),
                  ),
                  TextButton.icon(
                    icon: const Icon(Icons.mail_outline, size: 16),
                    label: Text(l10n.diagnosticsReportAction),
                    onPressed: () => _report(context, l10n),
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space4),
              if (entries.isEmpty)
                Padding(
                  // An empty buffer is GOOD NEWS here, so the empty state
                  // names itself a check, not a search field - the same
                  // read the tour's key page makes about the mnemonic.
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space1,
                    vertical: HyfaeTokens.space6,
                  ),
                  child: Column(
                    children: <Widget>[
                      const Icon(
                        Icons.check_circle_outline,
                        size: 32,
                        color: HyfaeTokens.accent,
                      ),
                      const SizedBox(height: HyfaeTokens.space3),
                      Text(l10n.diagnosticsEmpty, style: HyfaeText.body),
                    ],
                  ),
                )
              else
                for (final DiagnosticsEntry entry in entries)
                  _DiagnosticsEntryTile(entry: entry, l10n: l10n),
            ],
          );
        },
      ),
    );
  }

  Future<void> _copyBundle(BuildContext context, AppLocalizations l10n) async {
    await Clipboard.setData(
      ClipboardData(text: DiagnosticsStore.instance.exportText()),
    );
    if (!context.mounted) return;
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(l10n.diagnosticsCopiedReport)));
  }

  /// The ticket 07 affordance: copy first (the clipboard is the payload),
  /// then offer the mail composer with only the SUBJECT pre-filled - a
  /// mailto body would hit URL length limits on some platforms with a
  /// 256-entry bundle inside, and the address is deliberately left to the
  /// tester (no hardcoded recipient until the owner names one - ticket 08
  /// covers the in-app send).
  Future<void> _report(BuildContext context, AppLocalizations l10n) async {
    await Clipboard.setData(
      ClipboardData(text: DiagnosticsStore.instance.exportText()),
    );
    final Uri mailto = Uri(
      scheme: 'mailto',
      queryParameters: <String, String>{
        'subject': l10n.diagnosticsReportMailSubject,
      },
    );
    try {
      await launchUrl(mailto);
    } catch (_) {
      // No mail client registered (fresh WASM tab, headless desktop): the
      // bundle is already on the clipboard, which is the part that matters.
    }
    if (!context.mounted) return;
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(l10n.diagnosticsCopiedReport)));
  }
}

/// One buffer entry as a card: kind and module names the op that failed,
/// the message says what it said, the timestamp is absolute because "2h
/// ago" is useless in a report taken a day later.
class _DiagnosticsEntryTile extends StatelessWidget {
  const _DiagnosticsEntryTile({required this.entry, required this.l10n});

  final DiagnosticsEntry entry;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    final String kindLabel = switch (entry.kind) {
      DiagnosticsKind.opError => l10n.diagnosticsKindOpError,
      DiagnosticsKind.opTimeout => l10n.diagnosticsKindOpTimeout,
      DiagnosticsKind.opRefused => l10n.diagnosticsKindOpRefused,
      DiagnosticsKind.opNoData => l10n.diagnosticsKindOpNoData,
      DiagnosticsKind.engineLog => l10n.diagnosticsKindEngineLog,
      DiagnosticsKind.renderError => l10n.diagnosticsKindRenderError,
      DiagnosticsKind.bootError => l10n.diagnosticsKindBootError,
    };
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Icon(
                _iconFor(entry.kind),
                size: 16,
                color: _colorFor(entry.kind),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              Expanded(child: Text(kindLabel, style: HyfaeText.bodySmall)),
              // Absolute to the minute: a report asking "when did it fail"
              // must be readable the next morning, so it is never the
              // relative-time copy the feed uses.
              Text(_stamp(entry.at), style: HyfaeText.caption),
            ],
          ),
          if (entry.module != null || entry.operation != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              <String>[
                if (entry.module != null) entry.module!,
                if (entry.operation != null) entry.operation!,
              ].join('.'),
              style: HyfaeText.caption,
            ),
          ],
          const SizedBox(height: HyfaeTokens.space1),
          Text(entry.message, style: HyfaeText.bodySmall),
          if (entry.detail != null && entry.detail!.isNotEmpty) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(entry.detail!, style: HyfaeText.caption),
          ],
          if (entry.latencyMs != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text('${entry.latencyMs} ms', style: HyfaeText.caption),
          ],
        ],
      ),
    );
  }

  static IconData _iconFor(DiagnosticsKind kind) => switch (kind) {
    DiagnosticsKind.opError => Icons.error_outline,
    DiagnosticsKind.opTimeout => Icons.timer_off_outlined,
    DiagnosticsKind.opRefused => Icons.block,
    DiagnosticsKind.opNoData => Icons.inbox_outlined,
    DiagnosticsKind.engineLog => Icons.terminal_outlined,
    DiagnosticsKind.renderError => Icons.broken_image_outlined,
    DiagnosticsKind.bootError => Icons.power_off_outlined,
  };

  // Red is for the reader's own obstruction (a refusal, an unchecked error);
  // amber for "the engine answered, just not with what was asked" - the
  // glyph is information, never decoration, so it earns the signal colors.
  // Everything else stays in the text tier.
  static Color _colorFor(DiagnosticsKind kind) => switch (kind) {
    DiagnosticsKind.opError => HyfaeTokens.red,
    DiagnosticsKind.opRefused => HyfaeTokens.red,
    DiagnosticsKind.bootError => HyfaeTokens.red,
    DiagnosticsKind.opTimeout => HyfaeTokens.amber,
    DiagnosticsKind.opNoData => HyfaeTokens.amber,
    DiagnosticsKind.engineLog => HyfaeTokens.textSecondary,
    DiagnosticsKind.renderError => HyfaeTokens.textSecondary,
  };

  static String _stamp(DateTime at) {
    final DateTime local = at.toLocal();
    String two(int v) => v.toString().padLeft(2, '0');
    return '${two(local.hour)}:${two(local.minute)}:${two(local.second)}';
  }
}

/// Ticket 08's half of this screen: the opt-out switch, the caption that
/// states its immediate effect in both positions, and the what-we-collect
/// list. On by default is the owner's decision for the closed test (opt-out,
/// not opt-in) - which is exactly why the list and the effect sentence are
/// this close to the switch: the default needs to be explainable where it is
/// being changed.
class _ShareSection extends StatelessWidget {
  const _ShareSection();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TelemetryService telemetry = TelemetryService.instance;
    return ListenableBuilder(
      listenable: telemetry,
      builder: (BuildContext context, _) {
        final bool on = telemetry.shareEnabled;
        return Container(
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          decoration: BoxDecoration(
            color: HyfaeTokens.surfaceHigh,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
            border: Border.all(color: HyfaeTokens.outline, width: 0.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              MergeSemantics(
                child: Row(
                  children: <Widget>[
                    Expanded(
                      child: Text(
                        l10n.diagnosticsShareTitle,
                        style: HyfaeText.body,
                      ),
                    ),
                    Switch(
                      value: on,
                      // Immediate by contract: the service drops the pending
                      // batch inside this call, the caption below says so.
                      onChanged: (bool value) =>
                          unawaited(telemetry.setShareEnabled(value)),
                    ),
                  ],
                ),
              ),
              // The effect line flips with the switch - the ticket asks the
              // off position to SAY that the held batch is gone, not to be
              // trusted to remember it.
              Text(
                on ? l10n.diagnosticsShareOnNote : l10n.diagnosticsShareOffNote,
                style: HyfaeText.caption,
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(l10n.diagnosticsCollectTitle, style: HyfaeText.bodySmall),
              const SizedBox(height: HyfaeTokens.space1),
              Text(l10n.diagnosticsWhatWeCollect, style: HyfaeText.caption),
            ],
          ),
        );
      },
    );
  }
}
