import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../profile/profile_service.dart';

/// The feed's kind-0 profile backfill (kind-0-profiles ticket 03, live-
/// app-fixes ticket 05): an author whose nickname came back as the npub
/// fallback (no ingested kind-0) is worth one network ask per session.
/// Best-effort and off the critical path (the backend's boot-time fetch
/// covers followed authors; this one catches the discovery ring's
/// strangers and tag feeds' one-off authors).
///
/// The ask used to be fire-and-forget, so whatever it ingested rendered
/// only after a restart or a lucky manual refresh: the caller re-reads
/// its feed once the fetch command acks, and the asked-set it passes
/// breaks the loop that would otherwise create (re-read -> still-npub
/// stranger -> ask again): one network ask plus one extra feed read per
/// missing author per session.
Future<void> backfillFeedProfiles(
  Ref ref,
  List<Post> posts,
  Set<String> asked,
  Future<void> Function() reread,
) async {
  final Set<String> missing = <String>{};
  for (final Post post in posts) {
    // The serializer's fallback marks an unnamed author: its pubkey
    // renders as the short npub form. Asking for every author's kind-0
    // would re-query the whole feed every refresh.
    if (post.author.nickname == null ||
        post.author.nickname!.startsWith('npub1')) {
      if (post.author.pubkey.isNotEmpty &&
          !post.author.pubkey.startsWith('hyfae:') &&
          !asked.contains(post.author.pubkey)) {
        missing.add(post.author.pubkey);
      }
    }
  }
  if (missing.isEmpty) {
    return;
  }
  asked.addAll(missing);
  await ProfileService.fetchMissing(
    engine: ref.read(engineProvider),
    pubkeys: missing.toList(growable: false),
  );
  await reread();
}
