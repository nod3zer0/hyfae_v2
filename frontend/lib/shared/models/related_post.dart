import 'post.dart';

/// A candidate for the related-posts rail, carrying the per-candidate trust
/// score the backend's `max per-tag trust across matched request-side tags`
/// rank produced (shelf-mentions ticket 03). The rail renders `post`; the
/// score is here so the UI's sort stays visible (and so the sorted rail can
/// be tested against the score column rather than only the note list).
class RelatedPost {
  const RelatedPost({required this.post, required this.score});

  final Post post;
  final double score;
}
