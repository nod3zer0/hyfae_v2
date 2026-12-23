import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';
import 'copyable_error_text.dart';

/// One loading/error/empty/data contract for the read-backed screens.
///
/// Before this widget every screen hand-rolled its own async body: a
/// spinner here, an error sentence there, a retry button on one screen
/// and a pull-to-refresh on the next — and the screens that skipped the
/// error branch showed an eternal spinner whenever the engine read
/// starved (the whack-a-mole the 2026-12-11 feature pass kept stepping
/// on: thread, saved posts, network map, evaluations, each fixed alone).
/// This widget is the contract in one place: a read either resolves to
/// data, to a visible failure with a Retry affordance, or to an honest
/// empty state. A screen that adopts it cannot ship the
/// spinner-forever shape by omission.
///
/// The timeout sentence is separate on purpose: a TimeoutException is
/// the engine read starving, not the feature failing — the map's own
/// copy (network-map-v2 ticket 02) made that distinction first and this
/// widget inherits it. Callers with a domain-specific sentence pass
/// [errorBuilder]; the default renders the raw error as selectable text
/// with the copy affordance a bug report needs.
class AsyncScreenView<T> extends StatelessWidget {
  const AsyncScreenView({
    super.key,
    required this.value,
    required this.data,
    this.onRetry,
    this.emptyMessage,
    this.emptyIcon,
    this.errorBuilder,
  });

  /// The async value the screen watches — the three states a provider
  /// read can be in, carried by [AsyncViewValue].
  final AsyncViewValue<T> value;

  /// Builds the screen body from settled data.
  final Widget Function(BuildContext context, T data) data;

  /// Invoked by the Retry affordance. Null means the caller owns
  /// retry elsewhere and the failure renders without a button (a
  /// surface whose retry is pull-to-refresh, say).
  final VoidCallback? onRetry;

  /// The empty state's sentence; null renders [data] even for an empty
  /// list — the caller decides what "empty" means for its shape.
  final String? emptyMessage;

  final IconData? emptyIcon;

  /// A domain-specific failure sentence builder. Receives the raw
  /// error; returns null to fall through to the default rendering.
  final String? Function(BuildContext context, Object error)? errorBuilder;

  @override
  Widget build(BuildContext context) {
    if (value.isLoading) {
      return const Center(child: CircularProgressIndicator());
    }
    final Object? error = value.error;
    if (error != null) {
      final String? specific = errorBuilder?.call(context, error);
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              const Icon(
                Icons.error_outline,
                size: 40,
                color: HyfaeColors.textDim,
              ),
              const SizedBox(height: HyfaeTokens.space3),
              Flexible(child: CopyableErrorText(specific ?? '$error')),
              if (onRetry != null) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space3),
                TextButton.icon(
                  onPressed: onRetry,
                  icon: const Icon(
                    Icons.refresh,
                    size: 18,
                    color: HyfaeColors.accent,
                  ),
                  label: Text(
                    AppLocalizations.of(context).commonRetry,
                    style: const TextStyle(color: HyfaeColors.accent),
                  ),
                ),
              ],
            ],
          ),
        ),
      );
    }
    final T settled = value.data as T;
    if (emptyMessage != null && settled is List && settled.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          child: Text(
            emptyMessage!,
            textAlign: TextAlign.center,
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
          ),
        ),
      );
    }
    return data(context, settled);
  }
}

/// The three states a provider read can be in, carried without a
/// riverpod import so the widget itself stays testable with plain
/// constructors. An adapter for `AsyncValue<T>` lives at the call
/// sites (three lines: loading → loading, error → error, value → data).
class AsyncViewValue<T> {
  const AsyncViewValue.loading()
    : isLoading = true,
      _error = null,
      _data = null;

  const AsyncViewValue.error(this._error) : isLoading = false, _data = null;

  const AsyncViewValue.data(T this._data) : isLoading = false, _error = null;

  final bool isLoading;
  final Object? _error;
  final T? _data;

  Object? get error => _error;
  T? get data => _data;
}

/// The riverpod-side adapter: a one-expression projection from
/// `AsyncValue<T>` onto the widget's own value type. Lives in this
/// file (not on riverpod's types) so the widget's contract stays one
/// import away from every adopting screen.
extension AsyncValueViewX<T> on AsyncValue<T> {
  AsyncViewValue<T> toViewValue() {
    // A refresh error with a held value must not replace that value with a
    // full-screen error. Only an initial failure has no data left to render.
    if (hasValue) return AsyncViewValue<T>.data(requireValue);
    return switch (this) {
      AsyncLoading<T>() => const AsyncViewValue.loading(),
      AsyncError<T>(:final error) => AsyncViewValue.error(error),
      AsyncData<T>(:final value) => AsyncViewValue.data(value),
    };
  }
}
