
## Answer (2026-12-02)
- lib/modules/twitter/ → lib/modules/feed/ (directory rename).
- 11 twitter_* files → feed-neutral names (compose_screen, feed_screen, feed_provider, discovery_feed_provider, home_feed_provider, friends_feed_provider, multi_tag_feed_provider, object_feed_provider, tag_feed_provider, post_screen, widgets/post_card).
- 16 Twitter* class names → Feed-neutral names (FeedScreen, FeedState, FeedController, ComposeScreen, PostScreen, PostCard, etc.).
- 7 twitter*Provider variables → feed-neutral names.
- twitterFeedGet/PostCreate/PostRepost/PostGet constants → postFeedGet/PostCreate/PostRepost/PostGet (the wire values were already neutral — 'feed', 'create', 'repost', 'get').
- 11 test files renamed; import paths fixed across 79 files; debug strings cleaned.
- Zero Twitter/twitter references remain in lib/ or test/ (the only survivors are the wire strings 'feed'/'create'/'repost'/'get' which were already NIP-neutral, and one theme comment about "hand-fixed twitter sheets" which is historical context).
- dart analyze lib/ + test/: 0 errors, 0 warnings. All 37 feed module tests green.
