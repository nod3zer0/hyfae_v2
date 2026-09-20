abstract final class BackendEndpoints {
  // Post / Feed (the v3 post module)
  static const String twitterFeedGet = 'feed';
  static const String twitterPostCreate = 'create';
  static const String twitterPostRepost = 'repost';
  static const String twitterPostGet = 'get';

  // Wiki (the complete v3 wiki op surface per backend/pkg/v3/API.md — some
  // are not
  // called from the UI yet, but the full set is mirrored here deliberately
  // for ticket 33's contract gate)
  static const String wikiTrending = 'trending';
  static const String wikiSearch = 'search';
  static const String wikiFeed = 'feed';
  static const String wikiPublish = 'publish';
  static const String wikiGet = 'get';
  static const String wikiFork = 'fork';
  static const String wikiListRevisions = 'listRevisions';
  static const String wikiSave = 'save';
  static const String wikiUnsave = 'unsave';
  static const String wikiLibrary = 'library';
  static const String wikiProposeMerge = 'proposeMerge';
  static const String wikiListMergeRequests = 'listMergeRequests';
  static const String wikiRespondMerge = 'respondMerge';
  static const String wikiMergeInbox = 'mergeInbox';
  static const String wikiAcceptVersion = 'acceptVersion';
  static const String wikiSeedFromPost = 'seedFromPost';
  static const String wikiEndorse = 'endorse';
  static const String wikiBacklinks = 'backlinks';
  static const String wikiDag = 'dag';

  // (The old engine's core.tag.create / core.config.* ops are retired —
  // ticket 29: tags are flat and global with no server-side registry, and
  // settings like pinned tags live in device-local storage instead.)

  // Media (the v3 media plane, ticket 21 — the old engine's
  // media.config.get/set Blossom-toggle ops are gone; the plane's source
  // walk is the fixed policy, not a user preference)
  static const String mediaPut = 'put';
  static const String mediaGet = 'get';
  static const String mediaPin = 'pin';
  static const String mediaUnpin = 'unpin';
  static const String mediaStats = 'stats';

  // Swarm / P2P
  static const String swarmStatus = 'status';
  static const String swarmStart = 'start';
  static const String swarmStop = 'stop';
  static const String swarmConfigGet = 'config.get';
  static const String swarmConfigSet = 'config.set';
  static const String swarmStatsLocal = 'stats.local';
  static const String swarmStatsCommunity = 'stats.community';
  static const String swarmMediaCached = 'media.cached';

  // Cross-module (post module's wiki-context pair, ticket 27)
  static const String postAttachWikiContext = 'attachContext';
  static const String postGetWikiContext = 'getContext';

  // Follow
  static const String followList = 'list';
  // Rendezvous / Wantlist (Archive Mode)
  static const String rendezvousWantlistBroadcast = 'wantlist.broadcast';
}
