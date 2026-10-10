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
        return Column(
          children: <Widget>[
            Material(
              color: Colors.deepOrange.shade900,
              child: const Padding(
                padding: EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                child: Row(
                  children: <Widget>[
                    Icon(Icons.warning_amber_rounded, color: Colors.white, size: 18),
                    SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'MOCK ENGINE: native library failed to load — '
                        'nothing works in this build',
                        style: TextStyle(color: Colors.white, fontSize: 12),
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
        error: (err, st) => Scaffold(
          backgroundColor: Colors.black,
          body: Center(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  'Error loading identity:\n$err',
                  style: const TextStyle(color: Colors.redAccent),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 16),
                OutlinedButton(
                  onPressed: () => ref.invalidate(identityProvider),
                  child: const Text('Retry', style: TextStyle(color: Colors.white)),
                ),
              ],
            ),
          ),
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

  static const List<NavigationDestination> _destinations =
      <NavigationDestination>[
    NavigationDestination(
      icon: Icon(Icons.dynamic_feed_outlined),
      selectedIcon: Icon(Icons.dynamic_feed),
      label: 'feed',
    ),
    NavigationDestination(
      icon: Icon(Icons.menu_book_outlined),
      selectedIcon: Icon(Icons.menu_book),
      label: 'wiki',
    ),
    NavigationDestination(
      icon: Icon(Icons.handshake_outlined),
      selectedIcon: Icon(Icons.handshake),
      label: 'bazaar',
    ),
    NavigationDestination(
      icon: Icon(Icons.chat_bubble_outline),
      selectedIcon: Icon(Icons.chat_bubble),
      label: 'chat',
    ),
    NavigationDestination(
      icon: Icon(Icons.person_outline),
      selectedIcon: Icon(Icons.person),
      label: 'profile',
    ),
  ];

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        final bool desktop = constraints.maxWidth >= 900;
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
              destinations: _destinations,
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
                destinations: _destinations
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
