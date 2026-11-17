import 'package:fast_language_detector/fast_language_detector.dart';

import '../../shared/models/post.dart';

/// Whether the post's feed row itself says it belongs to a
/// language-edition group (a non-empty editionRoot) — the wire fact
/// that gates the card's lazy post.editions side-load. A monolingual
/// post never asks: the feed's payload is the whole group it has.
/// Null and empty both mean monolingual (the serializer decodes
/// absent/empty as null, never a claim).
bool hasEditionRoot(Post post) {
  final String? root = post.editionRoot;
  return root != null && root.isNotEmpty;
}

/// Whether a post's declared language is unspecified — both the
/// absent and the empty spellings. Every consumer that branches on
/// "did the author say" goes through this one helper rather than
/// re-paying the null-or-empty dance at each call site.
bool isLangUnspecified(Post post) => post.lang == null || post.lang!.isEmpty;

/// Minimum detector confidence accepted for an undeclared post. The
/// package's own "reliable" flag cuts at a nominal 0.50 but a real top
/// candidate can land just under it (the Czech fixture scores 0.495),
/// so this uses a slightly lower explicit floor: above it, a wrong
/// family is unlikely; below it, the row stays unknown.
const double _minDetectionScore = 0.45;

/// The post's language as the reader should see it: the author's
/// declared NIP-32 label when one exists, otherwise an on-device
/// detection over the post content.
///
/// Detection is deliberately conservative. The author's label stays
/// authoritative — a detection never overrides it — and a short or
/// ambiguous body (numbers, emoji, "ok") stays null rather than
/// guessing: null is "unknown", not a claim. The reader-visible chip
/// and the understood-language filter both share this one answer.
String? effectivePostLanguage(Post post) {
  if (!isLangUnspecified(post)) {
    return post.lang;
  }
  final DetectionResult? detected = LanguageDetector.detect(post.content);
  if (detected == null || detected.score < _minDetectionScore) {
    return null;
  }
  return detected.code.toLowerCase();
}

/// Picks the edition a card should render out of a language-edition
/// group (i18n ticket 06, spec decision 9 — the grouping layer's one
/// piece of real logic, kept a pure function so everything else is
/// plumbing).
///
/// Precedence ladder:
/// 1. the edition matching the viewer's resolved UI locale — exact tag
///    first, then primary-subtag (a reader in `cs-CZ` reads `cs`);
/// 2. else the group's newest member (the author's latest correction —
///    same-language editions are edits, post-lifecycle ticket 01, and
///    the newest publication of the thought is the corrected one).
///
/// Within a rung the NEWEST member wins: an edit publishes a new
/// edition into the same group, and the reader should see the
/// correction, not the original typo. Editions of editions resolve to
/// one group either way.
///
/// There is deliberately no "author's declared default language" rung:
/// the wire carries no such marker on any note, so inventing a client
/// guess would violate the honesty rule (a chip claiming a language
/// the author never marked). Recorded as a deviation in the ticket
/// file. A member with no declared lang never satisfies the locale
/// rungs — an unspecified label is "the author didn't say", not a
/// wildcard match.
Post pickDisplayEdition(List<Post> group, {required String viewerLocaleTag}) {
  assert(group.isNotEmpty, 'pickDisplayEdition: empty group');
  // Exact hit first, so 'cs' vs 'cs-CZ' both work but a full match wins
  // over a subtag match when both exist. Newst-wins within the rung
  // (the edit-correction rule): ties on timestamp keep the later list
  // position, which the backend's oldest-first walk order makes the
  // newer sibling anyway.
  final String viewerTag = viewerLocaleTag.toLowerCase();
  Post? exact;
  for (final Post member in group) {
    if (isLangUnspecified(member)) continue;
    if (member.lang!.toLowerCase() != viewerTag) continue;
    if (exact == null || !member.timestamp.isBefore(exact.timestamp)) {
      exact = member;
    }
  }
  if (exact != null) return exact;
  final String viewerPrimary = viewerTag.split('-').first;
  Post? primary;
  for (final Post member in group) {
    if (isLangUnspecified(member)) continue;
    if (member.lang!.toLowerCase().split('-').first != viewerPrimary) {
      continue;
    }
    if (primary == null || !member.timestamp.isBefore(primary.timestamp)) {
      primary = member;
    }
  }
  if (primary != null) return primary;
  // No locale rung hit: the group's newest member overall — the
  // author's latest correction of whatever language the group holds.
  // The group arrives oldest-first from the backend's EditionGroup
  // walk, but this function does not depend on that — ingestion
  // order is not guaranteed anywhere else in the pipeline, so the
  // pick is local.
  Post newest = group.first;
  for (final Post member in group.skip(1)) {
    if (!member.timestamp.isBefore(newest.timestamp)) {
      newest = member;
    }
  }
  return newest;
}

/// Filters a feed page down to posts the reader can read (i18n
/// ticket 07, seam 3, with automatic recognition): a post passes when
/// its effective language's primary subtag is one of [understood]
/// (case-insensitive). The effective language is the author's declared
/// label when one exists; an undeclared post is judged by the
/// on-device detection. A body the detector cannot judge confidently
/// stays unknown and passes — a confident recognition may filter it,
/// but a guess never does.
///
/// An empty [understood] passes everything — the filter only engages
/// when the reader opted in, because a hard filter hides content the
/// user might want (the spec's own warning against the feature,
/// honoured by making it consent-shaped).
/// The judgement is deliberately per-post over the flat page, run
/// BEFORE groupEditions: a group the reader understands no member of
/// loses every member (no card), and a mixed group keeps its
/// understood members, which the collapse then folds into the one
/// card whose display edition picks the understood language. Per-post
/// keeps the filter group-unaware — no side-load, no O(n²) sibling
/// scan, and a member that arrives alone (the group not yet held)
/// judges exactly as it will once its siblings land.
List<Post> filterByUnderstoodLanguages(
  List<Post> posts,
  List<String> understood,
) {
  if (understood.isEmpty) return posts;
  final Set<String> wanted = <String>{
    for (final String l in understood) l.toLowerCase().split('-').first,
  };
  return posts.where((Post post) {
    final String? language = effectivePostLanguage(post);
    if (language == null || language.isEmpty) return true;
    final String primary = language.toLowerCase().split('-').first;
    return wanted.contains(primary);
  }).toList();
}

/// Collapses a feed page's posts into one entry per edition group
/// (i18n ticket 06, seam 2): posts sharing an editionRoot (the feed's
/// grouping key, ticket 04) keep exactly one card — the first-seen
/// member, in the feed's own order — and every other member is
/// dropped from the rendered list. The kept card's lazy post.editions
/// side-load re-fetches the whole group, so no edition is lost to the
/// collapse: the switcher lists them all and the precedence pick
/// (not arrival order) decides which one renders.
///
/// Pure and order-independent by construction: the second edition of
/// a post arriving later (backfill order) collapses exactly like one
/// that arrived first, because the pass runs over whatever the feed
/// currently holds — the test that proves ingestion order does not
/// matter. Posts without an editionRoot (the monolingual majority)
/// pass through untouched.
List<Post> groupEditions(List<Post> posts) {
  final Set<String> seenRoots = <String>{};
  final List<Post> grouped = <Post>[];
  for (final Post post in posts) {
    final String? root = post.editionRoot;
    if (root == null || root.isEmpty) {
      grouped.add(post);
      continue;
    }
    if (seenRoots.contains(root)) continue;
    seenRoots.add(root);
    grouped.add(post);
  }
  return grouped;
}
