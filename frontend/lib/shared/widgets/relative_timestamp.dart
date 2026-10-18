import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../l10n/locale_provider.dart';
import '../l10n/relative_time.dart';

/// A timestamp rendered as "5 minutes ago", in the language the app is showing.
///
/// A widget rather than a call each call site writes: the whole value of
/// [formatRelative] is that it is passed the active language, and a call site
/// that reads the provider itself is one refactor away from dropping it.
/// Rendering the pair together means the only way to use it is the correct way
/// — and it is what lets the locale-reached-the-formatter claim be tested by
/// pumping a widget instead of grepping a source file.
class RelativeTimestamp extends ConsumerWidget {
  const RelativeTimestamp({
    super.key,
    required this.when,
    this.style,
    this.compact = false,
  });

  final DateTime when;
  final TextStyle? style;

  /// The terse register (`290d` / `290 dní`) for dense rows — a post
  /// card's header, a wiki teaser's revision line. Still localized:
  /// compactness is the reason a call site used to hand-roll English
  /// `290d ago`, and [formatRelativeCompact] is the seam that answers it
  /// without leaving the locale.
  final bool compact;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String languageCode = ref.watch(effectiveLocaleProvider).languageCode;
    return Text(
      compact
          ? formatRelativeCompact(when, languageCode: languageCode)
          : formatRelative(when, languageCode: languageCode),
      style: style,
    );
  }
}
