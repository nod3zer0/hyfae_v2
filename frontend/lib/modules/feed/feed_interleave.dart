import '../../shared/models/post.dart';
import 'feed_tuning_provider.dart';
import 'trending_objects_provider.dart';
import 'trending_tags_provider.dart';

/// One row of the feed's interleaved list. A post is one entry kind
/// among three (feed tailoring): the synthetic activity and tuning
/// cards ride the same SliverList, distinguished by type — never by a
/// flag on the post card.
sealed class FeedEntry {
  const FeedEntry();
}

class FeedPostEntry extends FeedEntry {
  const FeedPostEntry(this.post);
  final Post post;
}

class FeedActivityEntry extends FeedEntry {
  const FeedActivityEntry(this.active);
  final TrendingTagView active;
}

/// An object trend card's row (the objects feature): the link/media
/// census's eligible rows ride the same interleaved list as the tag
/// activity cards — the feed tailors with every addressable thing the
/// network is discussing, not tags alone.
class FeedObjectEntry extends FeedEntry {
  const FeedObjectEntry(this.active);
  final TrendingObjectView active;
}

class FeedTuningEntry extends FeedEntry {
  const FeedTuningEntry(this.prompt);
  final FeedTuningPrompt prompt;
}

/// The feed-tailoring interleave, PURE on purpose (feed tailoring): the
/// screen wires providers, this decides what interleaves where. Every
/// rule the tests must pin lives here —
///
/// * eligibility: an active tag is >= 2 recent held posts (one post is
///   a post, not a signal), NOT already subscribed (an activity card
///   for a tag you follow is noise), NOT blocked;
/// * cadence: after every 6 posts the next eligible row, at most one
///   prompt per page placed early (position 3) so the question is
///   skimmable rather than buried, and a short page still gets its one
///   question at the end;
/// * silence: empty trending or no prompt renders nothing extra —
///   never a stuck section, never a placeholder.
///
/// Deterministic like everything the builder feeds: the same inputs
/// always yield the same page.
List<FeedEntry> interleaveFeedItems({
  required List<Post> posts,
  required List<TrendingTagView> trending,
  required Set<String> subscribed,
  required Set<String> blocked,
  FeedTuningPrompt? prompt,
  // The objects feature's half: eligible link/media census rows ride
  // the same cadence cursor as the tag cards — tags first (the day-one
  // behavior is unchanged when the object list is empty), objects
  // after. An object card for a subscribed object is noise, the same
  // rule the tag card keeps; a blocked row is struck before it
  // arrives.
  List<TrendingObjectView> objects = const <TrendingObjectView>[],
  Set<ObjectRef> subscribedObjects = const <ObjectRef>{},
}) {
  final List<TrendingTagView> eligible = trending
      .where(
        (TrendingTagView t) =>
            t.count >= 2 &&
            !subscribed.contains(t.tag) &&
            !blocked.contains(t.tag),
      )
      .toList(growable: false);
  final List<FeedEntry> objectRows = objects
      .where(
        (TrendingObjectView o) =>
            o.count >= 2 &&
            !o.blocked &&
            !subscribedObjects.contains(o.ref),
      )
      .map((TrendingObjectView o) => FeedObjectEntry(o) as FeedEntry)
      .toList(growable: false);
  final List<FeedEntry> eligibleMixed = <FeedEntry>[
    ...eligible.map((TrendingTagView t) => FeedActivityEntry(t)),
    ...objectRows,
  ];

  final List<FeedEntry> out = <FeedEntry>[];
  int activityCursor = 0;
  bool promptPlaced = false;
  for (int i = 0; i < posts.length; i++) {
    out.add(FeedPostEntry(posts[i]));
    if (prompt != null && !promptPlaced && i == 2) {
      out.add(FeedTuningEntry(prompt));
      promptPlaced = true;
    }
    if ((i + 1) % 6 == 0 && activityCursor < eligibleMixed.length) {
      out.add(eligibleMixed[activityCursor++]);
    }
  }
  if (prompt != null && !promptPlaced) {
    out.add(FeedTuningEntry(prompt));
  }
  return out;
}
