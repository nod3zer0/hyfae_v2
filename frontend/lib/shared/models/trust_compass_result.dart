import 'wot_rating.dart';

/// Result returned by [TrustCompassSheet] when the user submits an evaluation.
///
/// Backend hook: send this to `POST /wot/evaluate` with the post ID.
/// Example payload:
/// ```json
/// {
///   "postId": "...",
///   "x": 0.3,
///   "y": -0.8,
///   "contextNote": "This misrepresents the original study."
/// }
/// ```
class TrustCompassResult {
  const TrustCompassResult({
    required this.x,
    required this.y,
    this.contextNote,
  });

  /// Horizontal axis: -1.0 = Playful, +1.0 = Serious.
  final double x;

  /// Vertical axis: -1.0 = Destructive, +1.0 = Constructive.
  final double y;

  /// Optional free-text note the user attached to their evaluation.
  final String? contextNote;

  /// True when the evaluation represents an emergency / sever-connection report.
  bool get isEmergency => y <= -0.95;

  /// Helper to convert the 2D grid's Y value back into the legacy 1D WotRatingValue
  /// that is used by most parts of the app's older modules.
  WotRatingValue get asWotRating {
    if (y < -0.6) return WotRatingValue.spam;
    if (y < -0.2) return WotRatingValue.wrong;
    if (y < 0.2) return WotRatingValue.unverified;
    if (y < 0.6) return WotRatingValue.correct;
    return WotRatingValue.insightful;
  }

  /// Helper for screens that directly read the integer score string.
  int get score => asWotRating.score;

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
