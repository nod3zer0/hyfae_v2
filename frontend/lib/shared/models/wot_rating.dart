enum WotAction { like, repost, comment, reply }

enum WotRatingValue {
  spam(1, '🗑', 'Spam'),
  wrong(2, '✗', 'Wrong'),
  unverified(3, '?', 'Unverified'),
  correct(4, '✓', 'Correct'),
  insightful(5, '★', 'Insightful');

  const WotRatingValue(this.score, this.icon, this.label);

  final int score;
  final String icon;
  final String label;
}

class WotRating {
  const WotRating({
    required this.targetEventId,
    required this.action,
    this.value,
  });

  final String targetEventId;
  final WotAction action;
  final WotRatingValue? value;
}
