import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// AppResumeObserver calls back when the app returns to the foreground.
///
/// Shared since the sweep's code-quality ticket 13 (M2): the same
/// observer used to be copy-pasted per provider — dm and notifications
/// each carried a private `_ResumeObserver` whose definitions had
/// already drifted (`with` vs `extends` WidgetsBindingObserver). One
/// definition here; providers register through [observeAppResume].
class AppResumeObserver with WidgetsBindingObserver {
  AppResumeObserver({required this.onResumed});

  final void Function() onResumed;

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      onResumed();
    }
  }
}

/// observeAppResume registers an [AppResumeObserver] for the lifetime of
/// `ref` and removes it on dispose. A provider without a WidgetsBinding
/// (a plain unit test) gets no resume-refresh and one debug line —
/// named, never silent — while the engine-event subscription the same
/// provider holds still covers live updates there.
void observeAppResume(Ref ref, void Function() onResumed) {
  try {
    final binding = WidgetsBinding.instance;
    final observer = AppResumeObserver(onResumed: onResumed);
    binding.addObserver(observer);
    ref.onDispose(() => binding.removeObserver(observer));
  } catch (e) {
    debugPrint('app resume observer not attached: $e');
  }
}
