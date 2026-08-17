/// Result of a [CompassGrid] drag — the universal two-axis rating used everywhere a
/// post/reply/quote is evaluated: rating a post directly, replying, or quote-reposting.
/// Sent to the backend via `network.trust.evaluate` (x -> agreement, y -> weight).
class TrustCompassResult {
  const TrustCompassResult({
    required this.x,
    required this.y,
    this.contextNote,
  });

  /// Horizontal axis: -1.0 = Disagree, +1.0 = Agree. Maps to trust.evaluate's `agreement`.
  final double x;

  /// Vertical axis: -1.0 = Low quality, +1.0 = High quality. Maps to trust.evaluate's
  /// `weight` (0..1) after rescaling — see callers.
  final double y;

  /// Optional free-text note the user attached to their evaluation.
  final String? contextNote;

  /// Rescales a CompassGrid y value (-1..1) into trust.evaluate's `weight` range (0..1)
  /// — the single source of truth for this conversion, previously duplicated inline
  /// at every call site.
  static double weightFromY(double y) => (y + 1) / 2;

  /// Rescales [y] (-1..1) into trust.evaluate's `weight` range (0..1).
  double get weight => weightFromY(y);

  Map<String, dynamic> toJson() => {
        'x': x,
        'y': y,
        if (contextNote != null && contextNote!.isNotEmpty)
          'contextNote': contextNote,
      };

  @override
  String toString() =>
      'TrustCompassResult(x: ${x.toStringAsFixed(2)}, y: ${y.toStringAsFixed(2)}, note: $contextNote)';
}
