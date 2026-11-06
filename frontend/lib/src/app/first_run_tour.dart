import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/twitter/widgets/interest_picker_sheet.dart';
import '../../shared/providers/first_run_tour_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The first-run tour (user-testing ticket 06): the things about this app that
/// a new reader otherwise arrives at wrong, one page each, ending on an act.
///
/// The wrong models it is written against, in the order the tour answers them:
/// that an account is an email address with a reset link; that searches and
/// requests on a public peer network are private; that a server of ours is in
/// the loop when content arrives; and that two people on the same relay seeing
/// different pages is a bug. Without the tour, every piece of
/// feedback from a tester arrives filtered through those three, which is the
/// ticket's argument for its existence - the interesting failures never get
/// reported because nobody knew to expect them.
///
/// Two ways in, and the difference is only where page one is:
///
/// * the create flow puts the reader here AFTER the recovery-phrase screen,
///   which is itself page one of this tour (ticket 05's screen, and the reason
///   this file has no "save your key" page of its own - [phrasePageShown] drops
///   the key page so the same minute does not spend two screens on one idea);
/// * the menu's Settings → "Replay the intro" pushes this as a route, for a
///   tester who skipped it or handed the phone over mid-tour. There the phrase
///   was dealt with some time ago, so the key page is back.
///
/// It mounts two ways for the same reason: as the app's `home` on a first run
/// (nothing to pop, and [FirstRunTourController.markSeen] is what replaces it),
/// and as a pushed route from Settings (where the flag is already set and
/// popping is what ends it). `_finish` handles both without either caller
/// passing a callback down.
class FirstRunTour extends ConsumerStatefulWidget {
  const FirstRunTour({super.key, this.phrasePageShown = false});

  /// True when this run already showed the create flow's recovery-phrase
  /// screen, which is the tour's first page. See the class comment.
  final bool phrasePageShown;

  @override
  ConsumerState<FirstRunTour> createState() => _FirstRunTourState();
}

class _FirstRunTourState extends ConsumerState<FirstRunTour> {
  int _page = 0;

  /// The pages, in order, for this visit. Built per call because the copy comes
  /// from the active locale, and a locale change mid-tour should re-write the
  /// page the reader is standing on rather than keep English under Czech.
  List<_TourPage> _pages(AppLocalizations l10n) => <_TourPage>[
    if (!widget.phrasePageShown)
      _TourPage(
        icon: Icons.vpn_key_outlined,
        title: l10n.firstRunTourKeyTitle,
        body: l10n.firstRunTourKeyBody,
      ),
    _TourPage(
      icon: Icons.public,
      title: l10n.firstRunTourPublicTitle,
      body: l10n.firstRunTourPublicBody,
    ),
    _TourPage(
      icon: Icons.hub_outlined,
      title: l10n.firstRunTourRelayTitle,
      body: l10n.firstRunTourRelayBody,
    ),
    _TourPage(
      icon: Icons.tune,
      title: l10n.firstRunTourFeedTitle,
      body: l10n.firstRunTourFeedBody,
    ),
    _TourPage(
      icon: Icons.label_outline,
      title: l10n.firstRunTourTagsTitle,
      body: l10n.firstRunTourTagsBody,
    ),
  ];

  void _finish() {
    // Not awaited: the flag write is a SharedPreferences round trip, and the
    // reader has already decided. The controller flips its state synchronously
    // before it writes, so the tour is gone from `home` on this frame either
    // way.
    unawaited(ref.read(firstRunTourProvider.notifier).markSeen());
    if (!mounted) return;
    // The pushed visit (the Settings row) has to be popped as a route; the
    // first-run visit IS the home route, where `canPop` is false and the flag
    // above is what swaps the shell in.
    final NavigatorState navigator = Navigator.of(context);
    if (navigator.canPop()) navigator.pop();
  }

  /// The last page's act: the standing interest picker, the same sheet the empty
  /// feed and the tag browser offer. There is deliberately no second picker
  /// here - pinning through this row reaches `pinnedTagsProvider` the way every
  /// other pin does, and it is the sheet that marks itself answered.
  Future<void> _openPicker() async {
    await showModalBottomSheet<void>(
      context: context,
      // The surface tier, not surfaceHigh: the ladder this app draws is page <
      // sheet < card/field, and a sheet wearing the card tier flattens the two
      // and puts its own caption copy a tier too low (the tag browser's defect,
      // recorded in the design doctrine).
      backgroundColor: HyfaeTokens.surface,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      builder: (_) => const InterestPickerSheet(),
    );
    // Either way the sheet went away - Save, Skip, or the scrim - the tour is
    // over: its last page has been acted on, and holding a reader on a page
    // they have already answered is the nag this ticket says not to build.
    if (!mounted) return;
    _finish();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<_TourPage> pages = _pages(l10n);
    // A locale change cannot change the page count mid-visit, but a future page
    // list could; clamping is one line and the alternative is a range error on
    // the screen whose job is to be the friendliest in the app.
    final int page = _page.clamp(0, pages.length - 1);
    final _TourPage current = pages[page];
    final bool last = page == pages.length - 1;

    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space5,
              vertical: HyfaeTokens.space5,
            ),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 560),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // One idea per page, one focal point per page: the icon is the
                  // idea's mark and the display-size title is the sentence the
                  // reader is meant to leave with (non-negotiable 4). The accent
                  // glyph is 32px, well over the 3:1 a meaningful graphic owes on
                  // this fill.
                  Icon(current.icon, size: 32, color: HyfaeTokens.accent),
                  const SizedBox(height: HyfaeTokens.space4),
                  Text(current.title, style: HyfaeText.display),
                  const SizedBox(height: HyfaeTokens.space3),
                  // The body tier is the reading tier on this fill; the page's
                  // one sentence is the least expendable line on it, so it never
                  // wears the caption tier (the notification preview's defect).
                  Text(current.body, style: HyfaeText.body),
                  const SizedBox(height: HyfaeTokens.space5),
                  _dots(pages.length, page, l10n),
                  const SizedBox(height: HyfaeTokens.space5),
                  Row(
                    children: <Widget>[
                      // Skip is on every page including the last: "I have heard
                      // enough" is a complete answer at any point in a tour, and
                      // it ends the same flag the last page's act does.
                      TextButton(
                        onPressed: _finish,
                        child: Text(l10n.firstRunTourSkip),
                      ),
                      const Spacer(),
                      FilledButton(
                        onPressed: last ? _openPicker : _next,
                        child: Text(
                          last
                              ? l10n.firstRunTourTagsAction
                              : l10n.firstRunTourNext,
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  void _next() {
    setState(() => _page++);
  }

  /// Position, said twice: the dots carry it for the eye (the current one is
  /// bigger as well as brighter, so it is not colour alone) and the label carries
  /// it for a screen reader, which would otherwise hear identical boxes.
  Widget _dots(int total, int page, AppLocalizations l10n) => Semantics(
    label: l10n.firstRunTourPageIndicator(page + 1, total),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        for (int i = 0; i < total; i++) ...<Widget>[
          Container(
            width: i == page ? 10 : 6,
            height: i == page ? 10 : 6,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: i == page ? HyfaeTokens.accent : HyfaeTokens.textTertiary,
            ),
          ),
          if (i != total - 1) const SizedBox(width: HyfaeTokens.space2),
        ],
      ],
    ),
  );
}

/// One page of the tour: a mark, a title, one sentence. Deliberately no action
/// of its own - the actions belong to the widget that owns the sequence, so the
/// last page cannot grow a button that forgets to end the tour.
class _TourPage {
  const _TourPage({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;
}
