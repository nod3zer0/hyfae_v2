import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'l10n/generated/app_localizations.dart';
import 'modules/bazaar/bazaar_home_screen.dart';
import 'modules/dm/dm_home_screen.dart';
import 'modules/profile/profile_screen.dart';
import 'modules/twitter/twitter_feed_screen.dart';
import 'modules/wiki/wiki_home_screen.dart';
import 'shared/engine_provider.dart';
import 'shared/l10n/locale_provider.dart';
import 'shared/theme/app_theme.dart';
import 'src/app/bootstrap.dart';
import 'src/app/engine_init_failed_screen.dart';
import 'src/app/onboarding_screen.dart';
import 'src/core/ffi/hyfae_engine.dart';
import 'src/core/identity/identity_provider.dart';

class HyfaeApp extends ConsumerStatefulWidget {
  const HyfaeApp({
    super.key,
    required this.engine,
    this.usingMockEngine = false,
    this.initFailure,
  });

  final HyfaeEngine engine;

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
  late bool _usingMockEngine;
  EngineInitException? _initFailure;
  bool _retrying = false;

  @override
  void initState() {
    super.initState();
    _engine = widget.engine;
    _usingMockEngine = widget.usingMockEngine;
    _initFailure = widget.initFailure;
  }

  /// The failure screen's "Try again": a whole fresh boot, not a second tap
  /// at `initialize()`. It goes through here because the engine object is
  /// this widget's state, and it REPLACES it: the browser glue tears a failed
  /// Worker down (hyfae_bridge.js) so the next boot is a clean one, and a
  /// reused handle would re-display one error forever.
  Future<void> _retry() async {
    if (_retrying) return;
    setState(() => _retrying = true);
    final AppBootstrap next;
    try {
      next = await bootstrapApp();
    } on Object catch (err) {
      // bootstrapApp swallows every engine failure inside itself, so anything
      // escaping it is a bug in the retry path. The honest surface is the
      // failure already on screen, not a button stuck on "trying".
      debugPrint('hyfae: engine re-boot threw unexpectedly: $err');
      if (mounted) setState(() => _retrying = false);
      return;
    }
    if (!mounted) return;
    setState(() {
      _engine = next.engine;
      _usingMockEngine = next.usingMockEngine;
      _initFailure = next.initFailure;
      _retrying = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    return ProviderScope(
      // Keyed by the engine instance: ProviderScope reads `overrides` when it
      // first builds and ignores a changed one on rebuild (the locale probe's
      // lesson), so a retry that swapped the engine must rebuild the scope -
      // otherwise every provider keeps talking to the node that died.
      key: ValueKey<HyfaeEngine>(_engine),
      overrides: [engineProvider.overrideWithValue(_engine)],
      child: _HyfaeMaterialApp(
        usingMockEngine: _usingMockEngine,
        initFailure: _initFailure,
        retrying: _retrying,
        onRetry: _retry,
      ),
    );
  }
}

class _HyfaeMaterialApp extends ConsumerWidget {
  const _HyfaeMaterialApp({
    this.usingMockEngine = false,
    this.initFailure,
    this.retrying = false,
    required this.onRetry,
  });

  final bool usingMockEngine;

  /// Non-null blocks the app: nothing under it is a working node.
  final EngineInitException? initFailure;
  final bool retrying;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final identityState = ref.watch(identityProvider);
    // One locale mechanism, deliberately: `locale:` is driven by the provider
    // (System → platform language when we ship strings for it, else English)
    // and there is NO `localeResolutionCallback`. Setting both would make the
    // System case readable in only one of the two places a reader would look.
    final Locale locale = ref.watch(effectiveLocaleProvider);

    return MaterialApp(
      title: 'hyfae',
      locale: locale,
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
      // The blocking gate (user-testing ticket 01): a node that loaded and
      // refused to boot has no feed to render and no identity to load, and
      // its one real affordance (re-boot) lives above this widget - so the
      // failure screen replaces the app instead of a shell that would look,
      // for a moment, like a working node.
      home: initFailure != null
          ? EngineInitFailedScreen(
              failure: initFailure!,
              onRetry: onRetry,
              retrying: retrying,
            )
          : identityState.when(
              data: (identity) => const _NavigationShell(),
              loading: () => const OnboardingScreen(),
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

class _NavigationShell extends StatefulWidget {
  const _NavigationShell();

  @override
  State<_NavigationShell> createState() => _NavigationShellState();
}

class _NavigationShellState extends State<_NavigationShell> {
  int _currentIndex = 0;

  final List<Widget> _screens = const <Widget>[
    TwitterFeedScreen(),
    WikiHomeScreen(),
    BazaarHomeScreen(),
    DmHomeScreen(),
    ProfileScreen(),
  ];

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
          icon: const Icon(Icons.menu_book_outlined),
          selectedIcon: const Icon(Icons.menu_book),
          label: l10n.navTabWiki,
        ),
        NavigationDestination(
          icon: const Icon(Icons.handshake_outlined),
          selectedIcon: const Icon(Icons.handshake),
          label: l10n.navTabBazaar,
        ),
        NavigationDestination(
          icon: const Icon(Icons.chat_bubble_outline),
          selectedIcon: const Icon(Icons.chat_bubble),
          label: l10n.navTabChat,
        ),
        NavigationDestination(
          icon: const Icon(Icons.person_outline),
          selectedIcon: const Icon(Icons.person),
          label: l10n.navTabProfile,
        ),
      ];

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        final bool desktop = constraints.maxWidth >= 900;
        final List<NavigationDestination> destinations = _destinations(
          AppLocalizations.of(context),
        );
        if (!desktop) {
          return Scaffold(
            body: IndexedStack(index: _currentIndex, children: _screens),
            bottomNavigationBar: NavigationBar(
              selectedIndex: _currentIndex,
              onDestinationSelected: (int index) {
                setState(() {
                  _currentIndex = index;
                });
              },
              destinations: destinations,
            ),
          );
        }

        return Scaffold(
          body: Row(
            children: <Widget>[
              NavigationRail(
                selectedIndex: _currentIndex,
                onDestinationSelected: (int index) {
                  setState(() {
                    _currentIndex = index;
                  });
                },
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
                child: IndexedStack(index: _currentIndex, children: _screens),
              ),
            ],
          ),
        );
      },
    );
  }
}
