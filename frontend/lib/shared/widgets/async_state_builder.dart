import 'package:flutter/material.dart';
import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';

/// Consistent async state handling widget
///
/// Provides standard loading/error/data rendering across the app
class AsyncStateBuilder<T> extends StatelessWidget {
  final bool isLoading;
  final String? error;
  final T? data;
  final Widget Function(T data) builder;
  final Widget? loadingWidget;
  final Widget Function(String error)? errorBuilder;

  const AsyncStateBuilder({
    super.key,
    required this.isLoading,
    required this.builder,
    this.error,
    this.data,
    this.loadingWidget,
    this.errorBuilder,
  });

  @override
  Widget build(BuildContext context) {
    if (isLoading && data == null) {
      return loadingWidget ??
          const Center(
            child: CircularProgressIndicator(color: HyfaeColors.accent),
          );
    }

    if (error != null) {
      return errorBuilder?.call(error!) ??
          Center(
            child: Text(
              AppLocalizations.of(context).genericError(error!),
              style: const TextStyle(color: HyfaeColors.red),
            ),
          );
    }

    if (data == null) {
      return const SizedBox.shrink();
    }

    return builder(data!);
  }
}
