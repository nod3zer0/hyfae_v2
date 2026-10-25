/// Which tree this binary came from (user-testing ticket 09).
///
/// The `--dart-define=BUILD_STAMP=...` value baked in by `make testbuild`,
/// shown on Settings → About under the version, so "which build were you
/// on?" stops being an unanswerable question during a test session: the
/// tester reads one line off the screen. The stamp is jj's
/// `<change-id>+<commit-id>` - the change id names the unit of work in a
/// form the build log and `jj log` both speak, and the commit id changes
/// with every snapshot, which is what stops a stale artifact from wearing
/// a current stamp.
///
/// Empty (the default: debug runs, tests, any build not made by the
/// script) means "this is not a shipped build" and displays as `dev`.
/// This is deliberately a compile-time const with no test seam: a stamp a
/// running app could rewrite would answer exactly the question it exists
/// to answer with a lie.
class AppStamp {
  /// The compile-time stamp; set only by the build script.
  static const String stamp = String.fromEnvironment('BUILD_STAMP');

  /// What the About screen shows.
  static String get display => stamp.isEmpty ? 'dev' : stamp;
}
