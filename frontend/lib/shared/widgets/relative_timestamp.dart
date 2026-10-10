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
  const RelativeTimestamp({super.key, required this.when, this.style});

  final DateTime when;
  final TextStyle? style;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Text(
      formatRelative(
        when,
        languageCode: ref.watch(effectiveLocaleProvider).languageCode,
      ),
      style: style,
    );
  }
}
