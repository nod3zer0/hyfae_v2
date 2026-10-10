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
import 'src/app/onboarding_screen.dart';
import 'src/core/ffi/hyfae_engine.dart';
import 'src/core/identity/identity_provider.dart';

class HyfaeApp extends ConsumerWidget {
  const HyfaeApp({super.key, required this.engine, this.usingMockEngine = false});

  final HyfaeEngine engine;

  /// True when the native library failed to load (bootstrap.dart): the
  /// shell prefixes a banner so the degraded mode is visible instead of
  /// a confusing stream of failed module calls (ticket 35).
  final bool usingMockEngine;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return ProviderScope(
      overrides: [engineProvider.overrideWithValue(engine)],
      child: _HyfaeMaterialApp(usingMockEngine: usingMockEngine),
    );
  }
}

class _HyfaeMaterialApp extends ConsumerWidget {
  const _HyfaeMaterialApp({this.usingMockEngine = false});

  final bool usingMockEngine;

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
        if (!usingMockEngine) {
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
                padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                child: Row(
                  children: <Widget>[
                    const Icon(Icons.warning_amber_rounded, color: Colors.white, size: 18),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        l10n.mockEngineBanner,
                        style: const TextStyle(color: Colors.white, fontSize: 12),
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
      home: identityState.when(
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
                      child: Text(l10n.commonRetry, style: const TextStyle(color: Colors.white)),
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
        final List<NavigationDestination> destinations =
            _destinations(AppLocalizations.of(context));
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
