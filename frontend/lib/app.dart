import 'dart:async';

import 'package:app_links/app_links.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'l10n/generated/app_localizations.dart';
import 'modules/dm/dm_home_screen.dart';
import 'modules/feed/feed_screen.dart';
import 'modules/feed/shared_post_screen.dart';
import 'modules/feed/post_screen.dart';
import 'modules/profile/network_provider.dart';
import 'shared/diagnostics/diagnostics_store.dart';
import 'shared/telemetry/graph_telemetry_bridge.dart';
import 'shared/telemetry/telemetry_service.dart';
import 'shared/engine_provider.dart';
import 'shared/l10n/locale_provider.dart';
import 'shared/providers/first_run_tour_provider.dart';
import 'shared/providers/device_condition_bridge.dart';
import 'shared/theme/app_theme.dart';
import 'src/app/account_gate.dart';
import 'src/app/account_slots_provider.dart';
import 'src/app/account_name_screen.dart';
import 'src/app/app_control.dart';
import 'src/app/boot_waiting_screen.dart';
import 'src/app/bootstrap.dart';
import 'src/app/engine_init_failed_screen.dart';
import 'src/app/first_run_tour.dart';
import 'src/app/recovery_phrase_screen.dart';
import 'src/core/contracts/account_reasons.dart';
import 'src/core/contracts/backend_contracts.dart';
import 'src/core/contracts/backend_endpoints.dart';
import 'src/core/ffi/account_store_seam.dart';
import 'src/core/ffi/account_store_session.dart';
import 'shared/engine/engine_helper.dart';
import 'src/core/ffi/hyfae_engine.dart';
import 'src/core/ffi/identity_mode_seam.dart';
import 'src/core/identity/identity_provider.dart';
import 'src/core/modules/active_modules_provider.dart';
import 'shared/feedback/report_flow.dart';
import 'shared/utils/nostr_event_link.dart';
import 'shared/utils/shared_event_uri.dart';

/// The process's one nav observer (ticket 08). It holds no state, so one
/// instance outliving every Navigator is exactly right.
final NavigatorObserver _telemetryNavObserver = TelemetryNavObserver();

class HyfaeApp extends ConsumerStatefulWidget {
  const HyfaeApp({
    super.key,
    required this.engine,
    this.usingMockEngine = false,
    this.initFailure,
    this.createdAccount = false,
    this.initialSharedLink,
  });

  final HyfaeEngine engine;

  final NostrEventLink? initialSharedLink;

  /// True when the boot that produced [engine] created this device's account
  /// (ticket 05). Passed through from `main()`, which learns it from
  /// [AppBootstrap.createdAccount].
  final bool createdAccount;

  /// True when the native library failed to load (bootstrap.dart): the
  /// shell prefixes a banner so the degraded mode is visible instead of
  /// a confusing stream of failed module calls (ticket 35).
  final bool usingMockEngine;

  /// The engine loaded but refused to boot (user-testing ticket 01): a
  /// blocking screen rather than a banner, retried through the state below
  /// because a fresh boot yields a NEW engine object that the ProviderScope
  /// has to be rebuilt around.
  final EngineInitException? initFailure;

  @override
  ConsumerState<HyfaeApp> createState() => _HyfaeAppState();
}

class _HyfaeAppState extends ConsumerState<HyfaeApp> {
  // Copied out of the widget in initState rather than in the field
  // initializers, which cannot read `widget` at all: main() hands these in
  // once, and a retry then replaces the copy, not the widget.
  late HyfaeEngine _engine;
  late NostrEventLink? _sharedLink = widget.initialSharedLink;
  late bool _usingMockEngine;
  StreamSubscription<Uri>? _nativeLinkSubscription;
  EngineInitException? _initFailure;
  bool _retrying = false;

  /// Set by a boot that created this device's account, and cleared by any other
  /// boot. It drives the one-time recovery-phrase screen: the phrase is shown
  /// unprompted once, at the moment it was created, and never again on its own
  /// initiative (ticket 05).
  bool _createdAccount = false;

  /// Cleared by the name step that follows a recovery-phrase
  /// acknowledgement. A created account has no kind-0 anywhere
  /// yet, which is the one moment a name prompt can never overwrite an older
  /// public name the reader simply has not fetched - so it is the one moment
  /// the app asks. The step, and the rule for who meets it, live in
  /// account_name_screen.dart.
  bool _awaitingName = false;

  @override
  void initState() {
    super.initState();
    _engine = widget.engine;
    _usingMockEngine = widget.usingMockEngine;
    _initFailure = widget.initFailure;
    _createdAccount = widget.createdAccount;
    _followEngine(_engine, _initFailure);
    _attachNativeLinks();
  }

  /// User-testing ticket 07: once the engine exists, its backend log lines
  /// (the Go sink's "log" events) are diagnoses too, and a boot that failed
  /// is the most invisible kind of failure of all — the failure screen shows
  /// it, but the buffer is what survives the app restart. Re-attaching is
  /// the subscription swap DiagnosticsStore documents; attaching to the inert
  /// placeholder of a failed boot costs nothing (it emits no events).
  static void _followEngine(HyfaeEngine engine, EngineInitException? failure) {
    DiagnosticsStore.instance.attachEngine(engine);
    if (failure != null && !AccountReasons.isGateReason(failure.reason)) {
      DiagnosticsStore.instance.recordBootError(
        stage: failure.stage,
        message:
            failure.message +
            (failure.reason.isEmpty ? '' : ' (${failure.reason})'),
      );
    }
  }

  void _attachNativeLinks() {
    if (kIsWeb) return;
    final links = AppLinks();
    unawaited(() async {
      final initial = await links.getInitialLink();
      if (initial != null) _acceptNativeLink(initial);
    }());
    _nativeLinkSubscription = links.uriLinkStream.listen(_acceptNativeLink);
  }

  void _acceptNativeLink(Uri uri) {
    final target = sharedEventFromUri(uri);
    if (target == null || !mounted) return;
    setState(() => _sharedLink = target);
  }

  void _closeNativeLink() => setState(() => _sharedLink = null);

  @override
  void dispose() {
    unawaited(_nativeLinkSubscription?.cancel());
    super.dispose();
  }

  /// One boot of the app's engine, with or without credentials.
  ///
  /// It backs both the failure screen's "Try again" (no arguments: the same
  /// probe the app started with) and every answer the account gate gives, which
  /// is the whole of ADR 0037's user-facing lifecycle. It goes through here
  /// because the engine object is this widget's state and a boot REPLACES it:
  /// the browser glue tears a failed Worker down (hyfae_bridge.js) so the next
  /// boot is a clean one, and a reused handle would re-display one error
  /// forever.
  /// Answers whether an account opened, which is the one fact a boot's caller
  /// cannot reconstruct for itself: a refusal arrives three frames away as a new
  /// [EngineInitException], and a refusal whose reason is empty - the browser
  /// extension that stayed quiet, or that the reader just refused - looks, from
  /// the gate, exactly like the success that unmounted it. Everything else a
  /// caller could want is already on the screen (auth-login ticket 03).
  Future<bool> _boot({BootRequest account = BootRequest.unlockExisting}) async {
    if (_retrying) return false;
    setState(() => _retrying = true);
    AppBootstrap next;
    try {
      next = await bootstrapApp(account: account);
    } on Object catch (err) {
      // bootstrapApp swallows every engine failure inside itself, so anything
      // escaping it is a bug in the retry path. The honest surface is the
      // failure already on screen, not a button stuck on "trying".
      debugPrint('hyfae: engine re-boot threw unexpectedly: $err');
      if (mounted) setState(() => _retrying = false);
      return false;
    }
    // The credential-less probe hit a sealed key: before showing the gate,
    // try the enrolled sign-in (ADR 0044's native sibling). A stale row —
    // the passphrase changed since it was wrapped — is dropped so the gate,
    // not a failing retry loop, asks next.
    if (next.initFailure?.reason == AccountReasons.locked &&
        account.passphrase.isEmpty) {
      final String? last = await resumeLastPubkey8();
      final String? saved = last == null ? null : await resumePassphrase(last);
      if (saved != null && saved.isNotEmpty) {
        // The boot wants the full pubkey; the row keys by its 8-char slot.
        final List<AccountSlot> slots = await listAccountSlots();
        final String pubkey = slots
            .firstWhere(
              (AccountSlot slot) => slot.pubkey.startsWith(last!),
              orElse: () => AccountSlot(pubkey: '', mode: ''),
            )
            .pubkey;
        try {
          next = await bootstrapApp(
            account: BootRequest(
              passphrase: saved,
              accountPubkey: pubkey,
              keepSignedIn: true,
            ),
          );
        } on Object {
          debugPrint('hyfae: resumed sign-in boot threw unexpectedly');
          if (mounted) setState(() => _retrying = false);
          return false;
        }
        if (next.initFailure?.reason == AccountReasons.locked) {
          await forgetResume(last!);
        }
      }
    }
    if (!mounted) return false;
    setState(() {
      // A boot that failed AGAIN keeps the inert placeholder already installed
      // rather than installing a new one. The ProviderScope below is keyed by
      // the engine object, so a fresh placeholder per refusal would rebuild the
      // subtree the account gate lives in - and throw away the passphrase that
      // was just mistyped, which is the one thing that screen must not do. The
      // placeholder only has to exist while [_initFailure] blocks the app;
      // nothing downstream reads from a blocked node.
      _engine = next.initFailure == null ? next.engine : _engine;
      _usingMockEngine = next.usingMockEngine;
      _initFailure = next.initFailure;
      _createdAccount = next.createdAccount;
      if (next.initFailure == null && !account.anonymous) {
        _sharedLink = null;
      }
      _retrying = false;
    });
    if (next.initFailure == null &&
        !next.usingMockEngine &&
        account.keepSignedIn &&
        account.passphrase.isNotEmpty) {
      try {
        final evt = await next.engine.request(
          module: BackendEndpoints.identityModule,
          operation: BackendEndpoints.identityWhoami,
          type: EngineOperationType.query,
          payload: <String, Object?>{},
        );
        final String pubkey = (evt.payload['pubkey'] ?? '').toString();
        if (pubkey.isNotEmpty) {
          await rememberResume(pubkey.substring(0, 8), account.passphrase);
        }
      } on Object {
        // Enrollment that cannot land costs only the convenience.
      }
    }
    // Which object deserves the buffer's attention mirrors the assignment
    // above: a successful boot's new engine, otherwise the kept placeholder.
    _followEngine(
      next.initFailure == null ? next.engine : _engine,
      next.initFailure,
    );
    return next.initFailure == null;
  }

  /// Closes the account and puts the app back in front of the gate.
  ///
  /// `hy_shutdown` IS the log out under ADR 0037: there is no session token to
  /// drop and no server to tell, so ending the run of the node is the whole of
  /// it. The re-boot that follows is the ordinary credential-less probe, which
  /// answers `locked` and lands the reader on the unlock screen with their key
  /// still sealed on this device. Nothing here touches stored data: a log out
  /// that removed the key would remove the account.
  Future<void> _logOut() async {
    // The explicit logout is the boundary the enrolled sign-in honors:
    // "logged out" asks again, so the rows go before the node does.
    unawaited(forgetAllResume());
    try {
      await _engine.shutdown();
    } on Object catch (err) {
      // A node that will not stop is still a node the reader asked to close.
      // The re-boot below replaces the engine object either way, so refusing to
      // continue would strand them in an app that looks unlocked.
      debugPrint('hyfae: engine shutdown during log-out threw: $err');
    }
    await _boot();
  }

  /// Deletes one account's local artifacts. Session revocation and engine
  /// teardown precede storage deletion; either outcome returns to a fresh gate,
  /// where a failure leaves the account visible for another attempt.
  Future<void> _deleteAccount(String pubkey) async {
    await holdSession();
    unawaited(forgetAllResume());
    try {
      await _engine.shutdown();
    } on Object catch (err) {
      debugPrint('hyfae: engine shutdown during account deletion threw: $err');
    }
    try {
      await deleteAccountSlot(pubkey);
      ref.read(accountDeletionFailedProvider.notifier).setFailed(false);
    } on Object catch (err) {
      debugPrint('hyfae: account deletion failed: $err');
      ref.read(accountDeletionFailedProvider.notifier).setFailed(true);
    }
    await _boot();
  }

  Future<void> _anonymousBoot(BootRequest account) async {
    try {
      await _engine.shutdown();
    } on Object catch (err) {
      debugPrint('hyfae: anonymous engine shutdown threw: $err');
    }
    await _boot(account: account);
  }

  @override
  Widget build(BuildContext context) {
    return ProviderScope(
      // Keyed by the engine instance: ProviderScope reads `overrides` when it
      // first builds and ignores a changed one on rebuild (the locale probe's
      // lesson), so a retry that swapped the engine must rebuild the scope -
      // otherwise every provider keeps talking to the node that died.
      key: ValueKey<HyfaeEngine>(_engine),
      overrides: [
        engineProvider.overrideWithValue(_engine),
        // The one scope that owns an engine hands the log-out action to whatever
        // screen is deep enough not to have it: the account sheet, three levels
        // below here, is the only caller.
        appControlProvider.overrideWithValue(_AppControl(this)),
      ],
      child: _HyfaeMaterialApp(
        usingMockEngine: _usingMockEngine,
        initFailure: _initFailure,
        createdAccount: _createdAccount,
        awaitingName: _awaitingName,
        retrying: _retrying,
        sharedLink: _sharedLink,
        onAnonymousBoot: _anonymousBoot,
        onNativeLinkClosed: _closeNativeLink,
        // The bug screen's retry is the same probe the app booted with: no
        // credentials, because that screen speaks about a node that refused for
        // a reason the reader cannot type an answer to.
        onRetry: () => _boot(),
        onBoot: (BootRequest account) => _boot(account: account),
        // The acknowledgement ends the phrase screen and hands the reader to
        // the name step, whose own ending starts the first-run tour - which
        // does not repeat the phrase page it follows (ticket 06).
        onRecoveryAcknowledged: () => setState(() {
          _createdAccount = false;
          _awaitingName = true;
        }),
        onNamed: () => setState(() => _awaitingName = false),
      ),
    );
  }
}

/// The app-level actions, bound to the state that owns the engine.
///
/// A class rather than a tear-off so `logOut` reads as the operation it is and
/// the state stays private to this file.
class _AppControl implements AppControl {
  const _AppControl(this._state);
  final _HyfaeAppState _state;

  @override
  Future<void> logOut() => _state._logOut();

  @override
  Future<void> deleteAccount(String pubkey) => _state._deleteAccount(pubkey);
}

class _HyfaeMaterialApp extends ConsumerWidget {
  const _HyfaeMaterialApp({
    this.usingMockEngine = false,
    this.initFailure,
    this.createdAccount = false,
    this.awaitingName = false,
    this.retrying = false,
    this.sharedLink,
    this.onAnonymousBoot,
    this.onNativeLinkClosed,
    required this.onRetry,
    required this.onBoot,
    required this.onRecoveryAcknowledged,
    required this.onNamed,
  });

  final bool usingMockEngine;

  /// Non-null blocks the app: nothing under it is a working node.
  final EngineInitException? initFailure;

  /// True when the boot that produced the engine created this device's account;
  /// see [HyfaeApp.createdAccount].
  final bool createdAccount;

  /// True between the phrase screen's acknowledgement and the name step's own
  /// ending (saved or skipped). Clone of the state flag that owns that flow.
  final bool awaitingName;
  final bool retrying;
  final NostrEventLink? sharedLink;
  final Future<void> Function(BootRequest account)? onAnonymousBoot;
  final VoidCallback? onNativeLinkClosed;
  final Future<void> Function() onRetry;

  /// The account gate's way out: boot with what the reader typed. Distinct from
  /// [onRetry] because a gate answer carries credentials, and calling the plain
  /// probe again would answer the question nobody asked.
  ///
  /// Resolves to whether an account opened. Every refusal but one moves the gate
  /// to a state that explains itself, through [initFailure]'s reason; the
  /// exception is a browser extension that stayed quiet or was refused, which is
  /// no new state of the device and so names no reason - and a gate that offers a
  /// verb whose failure shows nothing has shipped the complaint "I tapped it and
  /// nothing happened" (auth-login ticket 01's own report, in a new place).
  final Future<bool> Function(BootRequest account) onBoot;

  /// Ends the one-time recovery-phrase screen. Called by its "I have it saved"
  /// action and by nothing else: the phrase is shown unprompted exactly once,
  /// when it was created, and an acknowledgement the reader never gave is the
  /// difference between that and a screen that reappears forever (ticket 05).
  final VoidCallback onRecoveryAcknowledged;

  /// Ends the one-time name step, saved or skipped: either answer is a whole
  /// answer, and neither one sets the account's name on the reader's behalf
  /// later (account_name_screen.dart says why skipping is a real option).
  final VoidCallback onNamed;

  /// The screen that replaces the app while [initFailure] blocks it.
  ///
  /// Two very different refusals arrive here and only one of them is a bug. A
  /// refusal that names the account (`no-account`, `locked`, and the rest of
  /// [AccountReasons.gateReasons]) is a state of this device with something the
  /// reader can do about it, so it gets the form; everything else is a node that
  /// failed for a reason nobody types an answer to, and gets the bug screen with
  /// the engine's own message. Sorting them by the reason the engine chose,
  /// rather than by guessing at a device state of our own, is what keeps the two
  /// screens from ever disagreeing about the same device.
  Widget _blockedScreen() {
    final EngineInitException failure = initFailure!;
    if (AccountReasons.isGateReason(failure.reason)) {
      return AccountGate(failure: failure, onBoot: onBoot, busy: retrying);
    }
    return EngineInitFailedScreen(
      failure: failure,
      onRetry: onRetry,
      retrying: retrying,
    );
  }

  /// What a running node shows: the first-run tour the first time this device
  /// uses it (user-testing ticket 06), the shell every time after.
  ///
  /// The order is not interchangeable, and this line is the whole reason the tour
  /// is not mounted above the identity read: its last page asks the reader to pin
  /// two tags, and the picker's options come from a live node. A reader met by
  /// the tour while the node was still booting would be handed an empty
  /// questionnaire.
  ///
  /// The `null` case is why [firstRunTourProvider] carries three answers rather
  /// than two: the stored flag lands a frame or two after this builds, and reading
  /// "the store has not answered" as "never shown" would flash the tour in front
  /// of every returning reader on the way in.
  Widget _afterIdentity(WidgetRef ref) {
    TelemetryService.instance.markAccountReady();
    final bool? tourSeen = ref.watch(firstRunTourProvider);
    if (tourSeen == null) return const BootWaitingScreen();
    if (tourSeen) return const _NavigationShell();
    return const FirstRunTour();
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // A failed real engine is backed only by an inert mock. Do not ask it
    // for an identity while the blocking boot gate decides what the user
    // must do next; doing so produces bogus no-data diagnostics.
    final identityState = initFailure == null
        ? ref.watch(identityProvider)
        : null;
    // The live refresh bridge (the staleness report): mounts the one
    // stream listener that turns the follow module's `follows.changed`
    // presentation notifications into invalidations of the follow
    // list, the network map's graph, and relay coverage — a new follow
    // shows on every surface without a logout/login cycle. Kept alive
    // here at the root so it lives as long as the engine does, not as
    // long as whichever screen happened to be open.
    if (initFailure == null && sharedLink == null) {
      ref.watch(followsChangedBridgeProvider);
      // Opt-in researcher-view snapshots: aliases, graph structure, relay
      // hosts, trust tags, and counts only. Root lifetime matches the engine.
      ref.watch(graphTelemetryBridgeProvider);
      // The device-condition bridge (the data-saver spec's push
      // contract, now wired): the host's own battery/connectivity
      // readings push through net.hostState on change and on resume,
      // so the battery rule and the metered profile fire on the
      // platforms whose readings exist. Same lifetime rule as the
      // follows bridge: as long as the engine does.
      ref.watch(deviceConditionBridgeProvider);
    }
    // One locale mechanism, deliberately: `locale:` is driven by the provider
    // (System → platform language when we ship strings for it, else English)
    // and there is NO `localeResolutionCallback`. Setting both would make the
    // System case readable in only one of the two places a reader would look.
    final Locale locale = ref.watch(effectiveLocaleProvider);

    return MaterialApp(
      title: 'hyfae',
      locale: locale,
      // Ticket 08: records the pushes whose routes carry a name (see
      // TelemetryNavObserver); unnamed dialogs and sheets stay invisible.
      navigatorObservers: <NavigatorObserver>[_telemetryNavObserver],
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
        AppLocalizations.delegate,
        // Material/Cupertino/Widgets own the strings inside framework widgets
        // (date pickers, "Select all", semantic labels). Without these the app
        // strings translate while the chrome around them stays English.
        //
        // `delegates` (plural) rather than listing the three by hand: it is the
        // framework's own const list, so Cupertino cannot be forgotten — a
        // missing Cupertino delegate under `cs` is a runtime warning Flutter
        // raises as an error under test, which is how a hand-written copy of
        // this list failed the locale probe test on its first run.
        ...GlobalMaterialLocalizations.delegates,
      ],
      theme: AppTheme.darkTheme,
      darkTheme: AppTheme.darkTheme,
      themeMode: ThemeMode.dark,
      builder: (BuildContext context, Widget? child) {
        // The init-failure case is exempt from the banner on purpose: the
        // screen filling the app already names the real cause, and a strip
        // over it saying "mock engine" would replace that cause with a
        // different, wrong one.
        if (!usingMockEngine || initFailure != null) {
          return child ?? const SizedBox.shrink();
        }
        // MaterialApp builds `builder` below its Localizations widget, so the
        // banner can look its text up directly — no extra Builder needed.
        final AppLocalizations l10n = AppLocalizations.of(context);
        return Column(
          children: <Widget>[
            Material(
              color: Colors.deepOrange.shade900,
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 12,
                  vertical: 6,
                ),
                child: Row(
                  children: <Widget>[
                    const Icon(
                      Icons.warning_amber_rounded,
                      color: Colors.white,
                      size: 18,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        l10n.mockEngineBanner,
                        style: const TextStyle(
                          color: Colors.white,
                          fontSize: 12,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
            Expanded(child: child ?? const SizedBox.shrink()),
          ],
        );
      },
      // The blocking gate (user-testing tickets 01 and 05): a node that loaded
      // and refused to boot has no feed to render and no identity to load, and
      // its one real affordance lives above this widget - so whatever screen
      // speaks for the refusal replaces the app, rather than a shell that would
      // look, for a moment, like a working node.
      home: initFailure != null
          ? _blockedScreen()
          // The one-time recovery phrase (ticket 05), between a working node and
          // the feed: the account now exists, and the words that would rebuild it
          // somewhere else have never been shown. It replaces the shell rather
          // than opening over it, and it ends on "I have it saved" alone - a
          // back gesture that dismissed it would be the app forgetting on the
          // reader's behalf.
          : createdAccount
          ? RecoveryPhraseScreen(onDone: onRecoveryAcknowledged)
          // The one-time name step (live report 2026-10-29), between the phrase
          // and the tour: the account has no public name yet and the restoring
          // of one is a deliberate act here, not something a back gesture can
          // stand in for. Same one-time rule as the phrase, one exception -
          // skipping is a real answer, because a name is changeable where the
          // phrase is not.
          : awaitingName
          ? AccountNameScreen(onDone: onNamed)
          : identityState!.when(
              data: (identity) {
                if (sharedLink != null) {
                  if (identity['anonymous'] == true) {
                    return SharedPostScreen(
                      target: sharedLink!,
                      onCreateAccount: () => onAnonymousBoot?.call(
                        const BootRequest(createAccount: true),
                      ),
                      onLogin: () =>
                          onAnonymousBoot?.call(BootRequest.unlockExisting),
                    );
                  }
                  return PostScreen(
                    postId: sharedLink!.id,
                    relayHints: sharedLink!.relays,
                    onClose: onNativeLinkClosed,
                  );
                }
                return _afterIdentity(ref);
              },
              loading: () => const BootWaitingScreen(),
              error: (err, st) => Builder(
                builder: (BuildContext context) {
                  // Captured before the identity retry callback runs; the error
                  // builder context is below MaterialApp so the lookup is valid.
                  final AppLocalizations l10n = AppLocalizations.of(context);
                  return Scaffold(
                    backgroundColor: Colors.black,
                    body: Center(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            l10n.identityLoadError('$err'),
                            style: const TextStyle(color: Colors.redAccent),
                            textAlign: TextAlign.center,
                          ),
                          const SizedBox(height: 16),
                          OutlinedButton(
                            onPressed: () => ref.invalidate(identityProvider),
                            child: Text(
                              l10n.commonRetry,
                              style: const TextStyle(color: Colors.white),
                            ),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
            ),
    );
  }
}

class _NavigationShell extends ConsumerStatefulWidget {
  const _NavigationShell();

  @override
  ConsumerState<_NavigationShell> createState() => _NavigationShellState();
}

class _NavigationShellState extends ConsumerState<_NavigationShell> {
  int _currentIndex = 0;
  // The visible (post-focus-filter) telemetry names, kept index-aligned
  // with the shown destinations; _select reads this, not the full list,
  // so a hidden wiki tab cannot mis-attribute the tab switch.
  List<String> _visibleTabNames = <String>['feed', 'chat'];

  // Focus mode (focus-mode spec): each tab carries the module that
  // backs it; the registry's activeModules answer filters the disabled
  // ones. feed→post and profile→profile are engine-standing modules
  // the gate cannot drop, so they always show. The index-aligned lists
  // are derived in one place (_visibleTabs) so the screens, tab names,
  // and destinations can never disagree.
  static const List<String> _tabModules = <String>['post', 'dm'];
  final List<Widget> _screens = const <Widget>[FeedScreen(), DmHomeScreen()];

  /// Tab names for telemetry (ticket 08), index-aligned with [_screens].
  /// The words on the wire; renaming one is renaming analytics vocabulary.
  static const List<String> _tabNames = <String>['feed', 'chat'];

  /// The one tab-switch path for bar and rail alike: record the move, then
  /// rebuild. A same-tab re-tap records nothing - a reader hammering the
  /// feed tab in the UI is not five screen visits.
  void _select(int index) {
    if (index != _currentIndex) {
      if (_currentIndex < _visibleTabNames.length &&
          index < _visibleTabNames.length) {
        TelemetryService.instance.recordNav(
          _visibleTabNames[_currentIndex],
          enter: false,
        );
        TelemetryService.instance.recordNav(
          _visibleTabNames[index],
          enter: true,
        );
      }
    }
    setState(() {
      _currentIndex = index;
    });
  }

  /// The bottom-bar/rail destinations with labels for the active locale.
  /// Was a static const list with literal labels; the sweep rebuilt it as a
  /// method taking l10n (spec: labels are built at call time from l10n).
  List<NavigationDestination> _destinations(AppLocalizations l10n) =>
      <NavigationDestination>[
        NavigationDestination(
          icon: const Icon(Icons.dynamic_feed_outlined),
          selectedIcon: const Icon(Icons.dynamic_feed),
          label: l10n.navTabFeed,
        ),
        NavigationDestination(
          icon: const Icon(Icons.chat_bubble_outline),
          selectedIcon: const Icon(Icons.chat_bubble),
          label: l10n.navTabChat,
        ),
      ];

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        final bool desktop = constraints.maxWidth >= 900;
        final ModuleVisibility visibility = ref.watch(moduleVisibilityProvider);
        // The disabled tabs, filtered with their screens and telemetry
        // names kept index-aligned. With every core tab visible (the
        // common case and the registry-unknown fail-open) this is a
        // no-op copy — focus mode hides only what the engine dropped.
        final List<int> keep = <int>[
          for (int i = 0; i < _screens.length; i++)
            if (visibility.visible(_tabModules[i])) i,
        ];
        final List<Widget> screens = <Widget>[
          for (final int i in keep) _screens[i],
        ];
        if (_currentIndex >= keep.length) {
          _currentIndex = keep.isEmpty ? 0 : keep.length - 1;
        }
        _visibleTabNames = <String>[for (final int i in keep) _tabNames[i]];
        final List<NavigationDestination> destinations =
            <NavigationDestination>[
              for (final int i in keep)
                _destinations(AppLocalizations.of(context))[i],
            ];
        if (!desktop) {
          return Scaffold(
            // The capture boundary (product-insights ticket 02): the
            // report flow photographs whatever is on screen through
            // this key - the boundary wraps the tab content, so the
            // drawer and the report sheet itself stay out of the shot.
            body: RepaintBoundary(
              key: ReportIssueSheet.reportCaptureKey,
              child: IndexedStack(index: _currentIndex, children: screens),
            ),
            bottomNavigationBar: NavigationBar(
              selectedIndex: _currentIndex,
              onDestinationSelected: _select,
              destinations: destinations,
            ),
          );
        }

        return Scaffold(
          body: Row(
            children: <Widget>[
              NavigationRail(
                selectedIndex: _currentIndex,
                onDestinationSelected: _select,
                labelType: NavigationRailLabelType.all,
                destinations: destinations
                    .map(
                      (NavigationDestination d) => NavigationRailDestination(
                        icon: d.icon,
                        selectedIcon: d.selectedIcon,
                        label: Text(d.label),
                      ),
                    )
                    .toList(growable: false),
              ),
              const VerticalDivider(width: 1),
              Expanded(
                child: RepaintBoundary(
                  key: ReportIssueSheet.reportCaptureKey,
                  child: IndexedStack(index: _currentIndex, children: screens),
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
