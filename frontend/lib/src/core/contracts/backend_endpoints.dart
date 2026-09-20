abstract final class BackendEndpoints {
  // Post / Feed (the v3 post module)
  static const String twitterFeedGet = 'feed';
  static const String twitterPostCreate = 'create';
  static const String twitterPostRepost = 'repost';
  static const String twitterPostGet = 'get';

  // Wiki
  static const String wikiArticlesTrending = 'articles.trending';
  static const String wikiArticlesSearch = 'articles.search';
  static const String wikiArticleEdit = 'article.edit';
  static const String wikiArticleGet = 'article.get';
  static const String wikiArticleFork = 'article.fork';
  static const String wikiAcceptVersion = 'accept_wiki_version';
  static const String wikiCreateFromPost = 'create_wiki_from_post';
  static const String wikiGetVersions = 'get_wiki_versions';
  static const String wikiGetDag = 'wiki.get_dag';
  static const String wikiGetPostContext = 'get_post_wiki_context';
  static const String wikiProposeMerge = 'wiki.propose_merge';
  static const String wikiListMergeRequests = 'wiki.list_merge_requests';
  static const String wikiRespondMerge = 'wiki.respond_merge';
  static const String wikiSaveArticle = 'wiki.save_article';
  static const String wikiUnsaveArticle = 'wiki.unsave_article';
  static const String wikiListLibrary = 'wiki.list_library';
  static const String wikiGetBacklinks = 'wiki.get_backlinks';

  // Tags
  static const String coreTagCreate = 'tag.create';
  static const String coreConfigSet = 'config.set';
  static const String coreConfigGetPrefix = 'config.get_prefix';

  // Media
  static const String mediaConfigGet = 'config.get';
  static const String mediaConfigSet = 'config.set';

  // Swarm / P2P
  static const String swarmStatus = 'status';
  static const String swarmStart = 'start';
  static const String swarmStop = 'stop';
  static const String swarmConfigGet = 'config.get';
  static const String swarmConfigSet = 'config.set';
  static const String swarmStatsLocal = 'stats.local';
  static const String swarmStatsCommunity = 'stats.community';
  static const String swarmMediaCached = 'media.cached';

  // Cross-module
  static const String postAttachWikiContext = 'attach_wiki_context';
  static const String coreGetTopicTree = 'get_topic_tree';

  // Follow
  static const String followList = 'list';
  // Rendezvous / Wantlist (Archive Mode)
  static const String rendezvousWantlistBroadcast = 'wantlist.broadcast';
}
