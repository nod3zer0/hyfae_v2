import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/diagnostics/diagnostics_store.dart';
import '../../shared/providers/net_state_provider.dart';
import '../../shared/telemetry/telemetry_service.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/relay_tier_badge.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/utils/wiki_link_opener.dart' show openExternalLink;
import '../../shared/providers/participation_provider.dart';

/// How many verbose engine lines the diagnostics screen draws, newest first.
///
/// The buffer holds [DiagnosticsStore.verboseCapacity]; the screen shows the
/// newest slice and says so in its header. A verbose session produces an Info
/// line per engine step, so the full list would be thousands of eagerly built
/// children in a fixed-children list - and the reader scrolls for the last few
/// minutes either way.
const int _verboseRenderLimit = 50;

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
          // Newest first like the failures, and capped: this is a trace buffer
          // of up to DiagnosticsStore.verboseCapacity entries, and the list
          // below is a fixed-children ListView, so rendering every verbose
          // line would build thousands of widgets to show a screenful. The
          // section header says "newest N", so the cap is on the screen
          // instead of being a window that presents itself as the whole list.
          final List<VerboseLogEntry> verbose = store.verboseEntries.reversed
              .take(_verboseRenderLimit)
              .toList(growable: false);
          final AsyncValue<NetStateSnapshot> netStateAsync = ref.watch(
            netStateProvider,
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
              // The field-study survey link, in the same card rhythm as the
              // share switch above it: a participant reading "what gets
              // shared" meets the study's ask right after it. Absent without
              // a collector URL, which _StudySection collapses itself.
              const _StudySection(),
              const SizedBox(height: HyfaeTokens.space3),
              // The standing verbose warning (relays-as-trackers ticket 08).
              // It sits above the copy buttons rather than beside the lines it
              // warns about because the act it has to interrupt is copying:
              // the bundle the button produces excludes those lines, and the
              // warning says so, but only a reader who got here first knows
              // that. Renders only while a hyfdebug build has actually been
              // forwarding verbose records, so a normal session never sees it.
              if (store.verboseSeen) ...<Widget>[
                const _VerboseWarning(),
                const SizedBox(height: HyfaeTokens.space3),
              ],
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
                  // Ticket 08's snapshot copy, beside the two bundle actions
                  // it is the shareable sibling of: disabled until a reading
                  // exists, honest rather than silently empty (non-negotiable
                  // 3 - a no-op button would copy stale or nothing).
                  TextButton.icon(
                    icon: const Icon(Icons.sensors_outlined, size: 16),
                    label: Text(l10n.diagnosticsNetworkCopyAction),
                    onPressed: netStateAsync.value == null
                        ? null
                        : () => _copyNetworkState(
                            context,
                            netStateAsync.value!,
                            l10n,
                          ),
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
              // Ticket 08's Network section, UNDER the failure ring the
              // screen is about and above the verbose tail: a reader asking
              // "what is wrong" meets the failures first, a reader asking
              // "what is my node doing" scrolls once - and the fold order
              // is itself the focal-point decision, kept in the tests.
              const SizedBox(height: HyfaeTokens.space4),
              _NetworkSection(stateAsync: netStateAsync),
              if (verbose.isNotEmpty) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space4),
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space1,
                  ),
                  child: Text(
                    l10n.diagnosticsVerboseTitle(verbose.length),
                    style: HyfaeText.bodySmall,
                  ),
                ),
                const SizedBox(height: HyfaeTokens.space2),
                for (final VerboseLogEntry entry in verbose)
                  _VerboseEntryTile(entry: entry),
              ],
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

  /// The "copy snapshot" affordance ticket 08's Network section carries:
  /// the payload exactly as `net.state` answered it (the provider keeps the
  /// raw JSON for this), so the paste is the wire truth rather than a
  /// re-serialisation of the rows the screen happens to render.
  Future<void> _copyNetworkState(
    BuildContext context,
    NetStateSnapshot snapshot,
    AppLocalizations l10n,
  ) async {
    await Clipboard.setData(ClipboardData(text: snapshot.rawJson));
    if (!context.mounted) return;
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(l10n.diagnosticsNetworkCopied)));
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
              Text(_stampOf(entry.at), style: HyfaeText.caption),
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
}

/// Absolute to the second, local: a report asking "when did it fail" must be
/// readable the next morning, so it is never the relative-time copy the feed
/// uses. Shared by both tile kinds on this screen - one clock face, or the two
/// halves of the buffer would read as two different days.
String _stampOf(DateTime at) {
  final DateTime local = at.toLocal();
  String two(int v) => v.toString().padLeft(2, '0');
  return '${two(local.hour)}:${two(local.minute)}:${two(local.second)}';
}

/// The standing verbose warning (relays-as-trackers ticket 08, decision 11).
///
/// A hyfdebug build with the switch on forwards every engine log record, attrs
/// and all, into a buffer that may therefore contain post text, search terms or
/// recipients. The line exists so the buffer is never read as shareable by
/// accident, and it says the one thing the copy button's reader needs: the
/// bundle that button puts on the clipboard does not contain these lines,
/// because [VerboseLogEntry] has no serializer at all.
class _VerboseWarning extends StatelessWidget {
  const _VerboseWarning();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline, width: 0.5),
      ),
      // Status by icon plus text, never by the hue alone (house rule), and in
      // the body tier rather than the caption tier: this is the one line on the
      // screen a reader has to actually read.
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const Icon(
            Icons.warning_amber_rounded,
            size: 16,
            color: HyfaeTokens.amber,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Text(l10n.diagnosticsVerboseWarning, style: HyfaeText.body),
          ),
        ],
      ),
    );
  }
}

/// One verbose engine line. Deliberately not a [_DiagnosticsEntryTile] with a
/// flag: the two entry types have different fields (level word, attrs) and
/// different privacy status, and a tile that renders both is where a future
/// edit would start treating them alike.
class _VerboseEntryTile extends StatelessWidget {
  const _VerboseEntryTile({required this.entry});

  final VerboseLogEntry entry;

  @override
  Widget build(BuildContext context) {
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
                Icons.terminal_outlined,
                size: 16,
                color: _colorFor(entry.level),
              ),
              const SizedBox(width: HyfaeTokens.space2),
              // The engine's own level word, untranslated: it is the wire
              // vocabulary the Go sink writes, the same reason the vetted
              // engine-log entry prints "warn: ..." rather than a localised
              // kind label.
              Expanded(child: Text(entry.level, style: HyfaeText.bodySmall)),
              Text(_stampOf(entry.at), style: HyfaeText.caption),
            ],
          ),
          if (entry.module != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(entry.module!, style: HyfaeText.caption),
          ],
          const SizedBox(height: HyfaeTokens.space1),
          Text(entry.message, style: HyfaeText.bodySmall),
          if (entry.error != null) ...<Widget>[
            const SizedBox(height: HyfaeTokens.space1),
            Text(entry.error!, style: HyfaeText.bodySmall),
          ],
          // The attrs are why this line exists, so they sit in the readable
          // tier rather than the metadata one: a debug attr a reader cannot
          // read is a worse trade than a dense card.
          if (entry.attrs != null)
            for (final MapEntry<String, String> attr in entry.attrs!.entries)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                child: Text(
                  '${attr.key}: ${attr.value}',
                  style: HyfaeText.bodySmall,
                ),
              ),
        ],
      ),
    );
  }

  // The same ladder the failure tiles use: red for the reader's own
  // obstruction, amber for "answered, but not as asked", the text tier for a
  // line that only says what happened.
  static Color _colorFor(String level) => switch (level) {
    'error' => HyfaeTokens.red,
    'warn' => HyfaeTokens.amber,
    _ => HyfaeTokens.textSecondary,
  };
}

String _collectorStatus(TelemetryService telemetry, AppLocalizations l10n) {
  final DateTime? retry = telemetry.retryNotBefore;
  if (telemetry.retryWaiting && retry != null) {
    return l10n.diagnosticsShareRetry(telemetry.pendingCount, _stampOf(retry));
  }
  final DateTime? success = telemetry.lastUploadSuccessAt;
  if (success != null) {
    return l10n.diagnosticsShareHealthy(
      _stampOf(success),
      telemetry.pendingCount,
    );
  }
  return l10n.diagnosticsSharePending(telemetry.pendingCount);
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
              if (on) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  _collectorStatus(telemetry, l10n),
                  style: HyfaeText.caption,
                ),
                if (telemetry.lastRejectedLines > 0)
                  Text(
                    l10n.diagnosticsShareRejected(telemetry.lastRejectedLines),
                    style: HyfaeText.caption.copyWith(color: HyfaeTokens.amber),
                  ),
              ],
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

/// The field-study spec's survey section: the link to the collector's
/// survey page with this install's id in it. Renders only when a collector
/// URL is compiled in ([TelemetryService.surveyUrl] is null otherwise, so a
/// dev or CI build offers nothing rather than a dead link) - and the link
/// carries the random install id, the same pseudonym the telemetry already
/// uses, which is the spec's whole linkage story: survey answers join the
/// event log under the one id, never under an npub.
class _StudySection extends StatelessWidget {
  const _StudySection();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final Uri? survey = TelemetryService.instance.surveyUrl;
    if (survey == null) return const SizedBox.shrink();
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
          Text(
            l10n.diagnosticsStudyTitle,
            style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            l10n.diagnosticsStudyIntro,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space2),
          FilledButton.icon(
            icon: const Icon(Icons.assignment_outlined, size: 16),
            label: Text(l10n.diagnosticsStudyOpen),
            onPressed: () => openExternalLink(survey),
          ),
        ],
      ),
    );
  }
}

/// Ticket 08's Network section: the shareable state reading beside the
/// failure ring - what this node reads, serves and holds, as the one
/// NetState counts it. The empty reading is a true statement rather than a
/// complaint ("no relays known yet" is a finding), and the load error keeps
/// its words on the text tier with a way back, the same contract every
/// state card on this screen signs.
class _NetworkSection extends ConsumerWidget {
  const _NetworkSection({required this.stateAsync});

  final AsyncValue<NetStateSnapshot> stateAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextStyle line = HyfaeText.caption.copyWith(
      color: HyfaeTokens.textSecondary,
    );
    final TextStyle sub = HyfaeText.bodySmall.copyWith(
      color: HyfaeTokens.textPrimary,
    );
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
          Text(
            l10n.diagnosticsNetworkTitle,
            style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            l10n.diagnosticsNetworkIntro,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          stateAsync.when(
            data: (NetStateSnapshot snap) => Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.diagnosticsNetworkReading, style: sub),
                const SizedBox(height: HyfaeTokens.space1),
                if (snap.relays.isEmpty)
                  Text(l10n.diagnosticsNetworkNoRelays, style: line)
                else
                  for (final NetStateRelay relay in snap.relays)
                    _NetworkRelayRow(relay: relay),
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  l10n.diagnosticsNetworkPending(
                    snap.wantedIds,
                    snap.inFlightFetches,
                  ),
                  style: line,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                _ParticipationSection(line: line, sub: sub),
                const SizedBox(height: HyfaeTokens.space3),
                Text(l10n.diagnosticsNetworkServing, style: sub),
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  l10n.diagnosticsNetworkCounts(
                    snap.receivedTotal,
                    snap.answeredTotal,
                    snap.servedItems,
                  ),
                  style: line,
                ),
                if (snap.declined.isNotEmpty) ...<Widget>[
                  Text(l10n.diagnosticsNetworkDeclinedHeader, style: line),
                  for (final MapEntry<String, int> entry
                      in snap.declined.entries)
                    Text(
                      l10n.diagnosticsNetworkDeclinedLine(
                        entry.key,
                        entry.value,
                      ),
                      style: line,
                    ),
                ],
                for (final NetStateWelcome w in snap.welcome)
                  Text(
                    l10n.diagnosticsNetworkWelcomeLine(
                      w.itemsUsed,
                      npub.shortPubkey(w.pubkey),
                      w.windowEndsAt == null ? '' : _stampOf(w.windowEndsAt!),
                    ),
                    style: line,
                  ),
                Text(
                  l10n.diagnosticsNetworkSearches(
                    snap.nameSearchHits,
                    snap.nameSearches,
                    snap.dTagSearchHits,
                    snap.dTagSearches,
                  ),
                  style: line,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                Text(l10n.diagnosticsNetworkIndex, style: sub),
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  l10n.diagnosticsNetworkDirectory(
                    snap.nodeRelayRows,
                    snap.nodeRelayHolders,
                  ),
                  style: line,
                ),
                Text(
                  snap.ownListPublished
                      ? l10n.diagnosticsNetworkOwnList(
                          snap.ownListRelays.length,
                          snap.ownListPublishedAt == null
                              ? ''
                              : _stampOf(snap.ownListPublishedAt!),
                        )
                      : l10n.diagnosticsNetworkOwnListNone,
                  style: line,
                ),
                Text(
                  l10n.diagnosticsNetworkHeld(snap.heldAuthors),
                  style: line,
                ),
              ],
            ),
            loading: () => const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            ),
            error: (Object err, StackTrace? st) => Row(
              children: <Widget>[
                const Icon(
                  Icons.error_outline,
                  color: HyfaeTokens.red,
                  size: 16,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    l10n.diagnosticsNetworkError('$err'),
                    style: line,
                  ),
                ),
                TextButton(
                  // The next read is a fresh ask, not a retry of a dead
                  // stream: invalidating re-runs the provider.
                  onPressed: () => ref.invalidate(netStateProvider),
                  child: Text(l10n.nodeStatusRetry),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// One relay row in the Network section: the identity as the view reports
/// it, then the state words. Status rides on icon plus text, never the hue
/// alone; a failing relay's error is content (the reason the reader came),
/// so it takes the text tier rather than the red the icon earns.
/// The participation section (relays-as-trackers ticket 08): what this
/// node and its peers give and take, read off the ledger's 7d window.
/// The backend's empty shape is a valid answer — a fresh account reads as
/// no exchanges observed, not as an error — and the section renders that
/// honestly. Every value is local; the section publishes nothing.
class _ParticipationSection extends ConsumerWidget {
  const _ParticipationSection({required this.line, required this.sub});

  final TextStyle line;
  final TextStyle sub;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<ParticipationSnapshot> state = ref.watch(
      participationProvider,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        // The header renders in every state: a section the reader can
        // scroll to must be findable before its data arrives, or the
        // scroll helper that looks for it never stops dragging.
        Text(l10n.diagnosticsNetworkParticipation, style: sub),
        const SizedBox(height: HyfaeTokens.space1),
        state.when(
          data: (ParticipationSnapshot snap) =>
              _participationRows(context, l10n, snap),
          loading: () => const SizedBox.shrink(),
          error: (Object err, StackTrace? st) => const SizedBox.shrink(),
        ),
      ],
    );
  }

  Widget _participationRows(
    BuildContext context,
    AppLocalizations l10n,
    ParticipationSnapshot snap,
  ) {
    String classificationWord(String classification) {
      switch (classification) {
        case 'seed':
          return l10n.diagnosticsNetworkClassificationSeed;
        case 'leech':
          return l10n.diagnosticsNetworkClassificationLeech;
        case 'balanced':
          return l10n.diagnosticsNetworkClassificationBalanced;
        default:
          return '';
      }
    }

    final List<Widget> rows = <Widget>[];
    if (snap.peers.isEmpty &&
        snap.self.day.out.items == 0 &&
        snap.self.day.inbound.items == 0) {
      rows.add(Text(l10n.diagnosticsNetworkParticipationEmpty, style: line));
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: rows,
      );
    }
    // The self line rides the week window (the score's widest input), so
    // the line stays stable across a day of churn.
    final ParticipationWindow week = snap.self.week;
    final String selfClass = classificationWord(snap.self.classification);
    rows.add(
      Text(
        l10n.diagnosticsNetworkParticipationSelf(
          week.out.items,
          _byteWord(week.out.bytes),
          week.inbound.items,
          _byteWord(week.inbound.bytes),
          _ratioWord(week.exchangeRatio),
          selfClass.isEmpty ? '' : ' · $selfClass',
        ),
        style: line,
      ),
    );
    for (final ParticipationPeer peer in snap.peers) {
      final ParticipationWindow w = peer.week;
      final String cls = classificationWord(peer.classification);
      rows.add(
        Text(
          l10n.diagnosticsNetworkParticipationPeer(
            npub.shortPubkey(peer.pubkey),
            w.out.items,
            _byteWord(w.out.bytes),
            w.inbound.items,
            _byteWord(w.inbound.bytes),
            _ratioWord(w.exchangeRatio),
            cls.isEmpty ? '' : ' · $cls',
          ),
          style: line,
        ),
      );
    }
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: rows);
  }

  /// The exchange ratio as a percentage word: "100%", "42%", or "—"
  /// when neither side moved anything (the backend's -1 sentinel). The
  /// spec's display names the exchange ratio (out / in), not the
  /// served share — the number a seeder reads as their giving.
  String _ratioWord(double servedRatio) {
    if (servedRatio < 0) {
      return '-';
    }
    return '${(servedRatio * 100).round()}%';
  }

  /// A byte volume rounded the spec's way: "0 B", "64 KiB", "3 MiB".
  String _byteWord(int bytes) {
    if (bytes <= 0) {
      return '0 B';
    }
    if (bytes < 1024) {
      return '$bytes B';
    }
    if (bytes < 1024 * 1024) {
      return '${(bytes / 1024).round()} KiB';
    }
    return '${(bytes / (1024 * 1024)).round()} MiB';
  }
}

class _NetworkRelayRow extends StatelessWidget {
  const _NetworkRelayRow({required this.relay});

  final NetStateRelay relay;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextStyle line = HyfaeText.caption.copyWith(
      color: HyfaeTokens.textSecondary,
    );
    final bool ok = relay.connected && relay.alive;
    final String statusWord = relay.userDisabled
        ? l10n.diagnosticsNetworkStatusDisabled
        : ok
        ? l10n.diagnosticsNetworkStatusConnected
        : l10n.diagnosticsNetworkStatusOffline;
    final List<String> parts = <String>[
      statusWord,
      l10n.diagnosticsNetworkSubs(relay.subscriptions),
      'usefulness ${relay.usefulness.toStringAsFixed(1)}',
      if (relay.connected) '${relay.latencyMs} ms',
      if (relay.wipedForMe) l10n.diagnosticsNetworkStatusWiped,
      if (relay.degraded) l10n.diagnosticsNetworkStatusDegraded,
      if (relay.demoted) l10n.diagnosticsNetworkStatusDemoted,
      if (relay.temporary) l10n.diagnosticsNetworkStatusTemporary,
    ];
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(
            ok ? Icons.cloud_done_outlined : Icons.cloud_off_outlined,
            size: 16,
            // Red belongs to a relay that promised and failed. A relay the
            // reader switched off themselves is quiet by definition - the
            // status word says whose act it was, the icon must not shout.
            color: ok
                ? HyfaeTokens.accent
                : !relay.userDisabled &&
                      (relay.lastError != null || relay.wipedForMe)
                ? HyfaeTokens.red
                : HyfaeTokens.textSecondary,
          ),
          const SizedBox(width: HyfaeTokens.space2),
          RelayTierBadge(relayType: relay.relayType),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  relay.id,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textPrimary,
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                Text(parts.join(' · '), style: line),
                if (relay.lastError != null)
                  Text(
                    l10n.diagnosticsNetworkRelayError(relay.lastError!),
                    style: line,
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
