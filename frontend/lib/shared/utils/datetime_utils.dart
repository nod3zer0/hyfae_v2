/// Utilities for formatting and manipulating DateTimes
class DateTimeUtils {
  /// Formats a timestamp as a human-readable time-ago string
  ///
  /// Examples:
  /// - Less than 1 minute: "now"
  /// - Less than 1 hour: "5 min ago"
  /// - Less than 1 day: "3 hr ago"
  /// - 1+ days: "2d ago"
  static String timeAgo(DateTime timestamp) {
    final Duration difference = DateTime.now().difference(timestamp);

    if (difference.inMinutes < 1) {
      return 'now';
    }

    if (difference.inHours < 1) {
      return '${difference.inMinutes} min ago';
    }

    if (difference.inDays < 1) {
      return '${difference.inHours} hr ago';
    }

    return '${difference.inDays}d ago';
  }
}
