abstract final class BackendEndpoints {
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

  static const String wikiSearch = 'page.search';
  static const String wikiEdit = 'page.edit';
  static const String wikiCreate = 'page.create';
  static const String wikiHistory = 'page.history';
}
