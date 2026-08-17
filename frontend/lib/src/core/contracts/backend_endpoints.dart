abstract final class BackendEndpoints {
  // Twitter / Feed
  static const String twitterFeedGet = 'feed.get';
  static const String twitterPostCreate = 'post.create';
  static const String twitterPostLike = 'post.like';
  static const String twitterPostRepost = 'post.repost';
  static const String twitterPostReply = 'post.reply';
  static const String twitterPostGet = 'post.get';
  static const String twitterPostGetReplies = 'post.get_replies';
  static const String twitterPostContext = 'post.context';

  // Reddit / Boards
  static const String redditCommunitiesList = 'communities.list';
  static const String redditFeedGet = 'feed.get';
  static const String redditPostVote = 'post.vote';
  static const String redditPostComment = 'post.comment';

  // Stories
  static const String storiesList = 'stories.list';
  static const String storyReact = 'story.react';
  static const String storyReply = 'story.reply';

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
  static const String wikiEndorse = 'wiki.endorse';
  static const String wikiGetPostContext = 'get_post_wiki_context';
  static const String wikiProposeMerge = 'wiki.propose_merge';
  static const String wikiListMergeRequests = 'wiki.list_merge_requests';
  static const String wikiRespondMerge = 'wiki.respond_merge';
  static const String wikiSaveArticle = 'wiki.save_article';
  static const String wikiUnsaveArticle = 'wiki.unsave_article';
  static const String wikiListLibrary = 'wiki.list_library';
  static const String wikiGetBacklinks = 'wiki.get_backlinks';

  // Comments (generic, any root event - see pkg/comment)
  static const String commentAdd = 'comment.add';
  static const String commentList = 'comment.list';

  // Tags
  static const String twitterFeedByTag = 'feed.by_tag';
  static const String twitterPostTagRepair = 'post.tag_repair';
  static const String twitterPostGetTagRepairs = 'post.get_tag_repairs';
  static const String twitterPostDebug = 'post.debug';
  static const String coreTagCreate = 'tag.create';
  static const String coreTagSearch = 'tag.search';
  static const String coreConfigSet = 'config.set';
  static const String coreConfigGetPrefix = 'config.get_prefix';

  // Media
  static const String mediaUpload = 'upload';
  static const String mediaConfigGet = 'config.get';
  static const String mediaConfigSet = 'config.set';

  // Swarm / P2P
  static const String swarmStatus = 'status';
  static const String swarmStart = 'start';
  static const String swarmStop = 'stop';
  static const String swarmConfigGet = 'config.get';
  static const String swarmConfigSet = 'config.set';
  static const String swarmPeersList = 'peers.list';
  static const String swarmStatsLocal = 'stats.local';
  static const String swarmStatsCommunity = 'stats.community';
  static const String swarmMediaCached = 'media.cached';
  static const String swarmVolunteerStart = 'volunteer.start';
  static const String swarmUploadRequest = 'upload.request';
  static const String swarmUploadsList = 'uploads.list';

  // Cross-module
  static const String postAttachWikiContext = 'attach_wiki_context';
  static const String coreGetTopicTree = 'get_topic_tree';

  // Market
  static const String marketOrderComplete = 'order.complete';

  // Network / Profile
  static const String networkGraphGet = 'graph.get';

  // Relay
  static const String relayBootstrap = 'bootstrap';

  // Rendezvous / Wantlist (Archive Mode)
  static const String rendezvousWantlistBroadcast = 'wantlist.broadcast';

  // Event Push Types
  static const String eventNew = 'event.new';
  static const String relayNegotiationUpdate = 'relay.negotiation.update';

  // Legacy/unused endpoints remaining from before (kept for compat)
  static const String storiesRefresh = 'feed.refresh';
  static const String storiesPublish = 'story.publish';
  static const String storiesUploadVideo = 'story.video.attach';
  static const String twitterRefresh = 'feed.refresh';
  static const String twitterProfileOpen = 'profile.open';
  static const String twitterPostByTag = 'post.publish.by_tag';
  static const String twitterFollowTag = 'tag.follow';
  static const String redditRefresh = 'feed.refresh';
  static const String redditThreadOpen = 'thread.open';
  static const String redditForumAdd = 'forum.add';
  static const String redditForumSubscribe = 'forum.subscribe';
  static const String redditForumSearch = 'forum.search';
  static const String redditPostCreate = 'post.create';
  static const String wikiSearch = 'page.search'; // replaced by articles.search
  static const String wikiEdit = 'page.edit'; // replaced by article.edit
  static const String wikiCreate = 'page.create'; // replaced by create_wiki_from_post
  static const String wikiHistory = 'page.history';
}
