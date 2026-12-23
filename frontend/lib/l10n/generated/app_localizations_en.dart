// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get settingsTitle => 'Settings';

  @override
  String get mediaTransportTitle => 'Media transport';

  @override
  String get mediaTransportBlossomTitle => 'Blossom mirror';

  @override
  String get mediaTransportBlossomHint =>
      'Attachments upload to this mirror (NIP-98 signed). Empty uses the built-in default server (cdn.hzrd149.com); \"off\" turns the mirror off (P2P-only).';

  @override
  String get mediaTransportBlossomOff =>
      'Mirror is off — attachments publish P2P only.';

  @override
  String get mediaTransportTurnTitle => 'TURN relays';

  @override
  String get mediaTransportTurnHint =>
      'One relay per line; used when a direct connection fails. Empty uses the built-in default list (metered.ca open relay).';

  @override
  String get mediaTransportTurnUser => 'TURN username';

  @override
  String get mediaTransportTurnPass => 'TURN password';

  @override
  String get mediaTransportTurnPassReveal => 'Show or hide the TURN password';

  @override
  String get mediaTransportSave => 'Save';

  @override
  String get mediaTransportSaving => 'Saving…';

  @override
  String get mediaTransportSaved => 'Saved at';

  @override
  String get mediaTransportTurnNextBoot => 'applies after restart';

  @override
  String get uploadOutboxTitle => 'Uploads';

  @override
  String get uploadOutboxEmpty =>
      'Nothing uploading. Attachments upload in the background; this list tracks the mirror copies.';

  @override
  String get uploadOutboxStatePending => 'Uploading…';

  @override
  String get uploadOutboxStateUploaded => 'Mirrored';

  @override
  String get uploadOutboxStateFailed => 'Failed';

  @override
  String get uploadOutboxStateCanceled => 'Canceled';

  @override
  String get uploadOutboxRetry => 'Retry upload';

  @override
  String get uploadOutboxCancel => 'Cancel upload';

  @override
  String get settingsMediaTransportTitle => 'Media transport';

  @override
  String get settingsMediaTransportSubtitle =>
      'Blossom mirror and TURN relays for attachments';

  @override
  String get keysSecurityRevealTitle => 'Recovery phrase';

  @override
  String get keysSecurityRevealAction => 'Reveal recovery phrase';

  @override
  String get keysSecurityRevealWarn =>
      'Anyone with these 24 words controls the account. Reveal only where nobody is watching.';

  @override
  String get keysSecurityRevealConsentTitle => 'Reveal recovery phrase';

  @override
  String get keysSecurityRevealConsentBody =>
      'Somebody seeing these words can post as you, take the account, and there is no revocation. The phrase is the account.';

  @override
  String get keysSecurityRevealConsentConfirm => 'I am alone, reveal';

  @override
  String get keysSecurityExportTitle => 'Encrypted backup';

  @override
  String get keysSecurityExportAction => 'Export encrypted backup (NIP-49)';

  @override
  String get keysSecurityExportWarn =>
      'Exports the encrypted key; restore by words instead where possible';

  @override
  String get keysSecurityBackupPasswordHint =>
      'A new password for this backup file only — never your account passphrase';

  @override
  String get keysSecurityBackupPassword => 'Backup password';

  @override
  String get keysSecurityExportDone => 'Copied to clipboard and written to';

  @override
  String get keysSecurityPasswordTitle => 'Change passphrase';

  @override
  String get keysSecurityOldPassword => 'Current passphrase';

  @override
  String get keysSecurityNewPassword => 'New passphrase';

  @override
  String get keysSecurityNewPassword2 => 'New passphrase, again';

  @override
  String get keysSecurityChangeAction => 'Change passphrase';

  @override
  String get keysSecurityChanging => 'Changing…';

  @override
  String get keysSecurityPasswordsDiffer => 'The new passphrases differ';

  @override
  String get keysSecurityPasswordChanged => 'Passphrase changed';

  @override
  String get settingsSectionAppearance => 'Appearance';

  @override
  String get settingsHiddenContentSubtitle =>
      'Muted authors and blocked tags, with one-tap undo';

  @override
  String get hiddenContentLogTitle => 'Hidden content';

  @override
  String get hiddenContentLogIntro =>
      'Your decisions hide this content on this device. Mute counts describe held posts removed from a read; tag counts describe purged or refused posts with tombstones. Neither counts remote posts this device never received.';

  @override
  String get hiddenContentMutedAuthors => 'Muted authors';

  @override
  String get hiddenContentBlockedTags => 'Blocked tags';

  @override
  String get hiddenContentNoMutedAuthors => 'No authors are muted.';

  @override
  String get hiddenContentNoBlockedTags => 'No tags are blocked.';

  @override
  String get hiddenContentMutedAuthorReason =>
      'Hidden by your mute. Their held posts stay stored but leave filtered feed reads.';

  @override
  String hiddenContentBlockedTagReason(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count post tombstones are kept out by your block.',
      one: '1 post tombstone is kept out by your block.',
      zero: 'No post tombstones remain.',
    );
    return '$_temp0';
  }

  @override
  String get hiddenContentUnblockTag => 'Unblock';

  @override
  String get hiddenContentUndoFailed =>
      'The verdict could not be changed. Try again.';

  @override
  String hiddenFeedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts hidden',
      one: '1 post hidden',
    );
    return '$_temp0';
  }

  @override
  String hiddenFeedMutedSummary(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Muted authors: $count held posts',
      one: 'Muted authors: 1 held post',
    );
    return '$_temp0';
  }

  @override
  String hiddenFeedTagSummary(String tag, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count post tombstones',
      one: '1 post tombstone',
    );
    return '#$tag: $_temp0';
  }

  @override
  String get hiddenFeedLocalExplanation =>
      'Local evidence only. Content rejected before storage cannot be counted as a held post.';

  @override
  String get hiddenFeedOpenLog => 'Review hidden content';

  @override
  String get settingsLanguageTitle => 'App language';

  @override
  String get settingsLanguageSubtitle =>
      'Choose which language this app shows its own labels in. Post content is never translated.';

  @override
  String get settingsLanguageSystem => 'Follow system';

  @override
  String get settingsLanguageEnglish => 'English';

  @override
  String get settingsLanguageCzech => 'Čeština';

  @override
  String get settingsUnderstoodLanguagesTitle => 'Languages you understand';

  @override
  String get settingsUnderstoodLanguagesSubtitle =>
      'The feed hides posts in languages you cannot read. Empty means every language is shown.';

  @override
  String get commonSave => 'Save';

  @override
  String get storageTitle => 'Storage';

  @override
  String get storageIntro =>
      'How many posts this node keeps cached. Older posts beyond the budget are removed; your own posts and posts you have rated or commented on are always kept.';

  @override
  String get storagePerFriendLabel => 'Notes per followed author';

  @override
  String get storagePerFriendHint =>
      'Newest posts and comments kept per follow';

  @override
  String get storagePerTagLabel => 'Posts per subscribed tag';

  @override
  String get storagePerTagHint => 'Newest posts kept per tag you follow';

  @override
  String storageCachedPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '1 post',
    );
    return 'Currently cached: $_temp0';
  }

  @override
  String get storageBudgetsSaved => 'Storage budgets saved';

  @override
  String storageSaveFailed(String error) {
    return 'Failed to save budgets: $error';
  }

  @override
  String storageLoadFailed(String error) {
    return 'Could not load storage settings: $error';
  }

  @override
  String get mockEngineBanner =>
      'MOCK ENGINE: native library failed to load — nothing works in this build';

  @override
  String identityLoadError(String error) {
    return 'Error loading identity:\n$error';
  }

  @override
  String get commonRetry => 'Retry';

  @override
  String get authoredSending => 'Sending…';

  @override
  String get authoredRetrying => 'Retrying…';

  @override
  String get authoredSent => 'Sent';

  @override
  String get authoredNotSent => 'Not sent';

  @override
  String get authoredPublicationFailed =>
      'Saved on this device, but publication failed.';

  @override
  String get navTabFeed => 'feed';

  @override
  String get navTabWiki => 'wiki';

  @override
  String get navTabBazaar => 'bazaar';

  @override
  String get navTabChat => 'chat';

  @override
  String get navTabProfile => 'profile';

  @override
  String get menuNotifications => 'notifications';

  @override
  String get menuTrustHistory => 'trust history';

  @override
  String get menuSettings => 'settings';

  @override
  String get menuNodeStatus => 'node status';

  @override
  String get menuNetworkDiagnostics => 'network & diagnostics';

  @override
  String get menuNetworkMap => 'network map';

  @override
  String get relayMapTitle => 'network map';

  @override
  String get relayMapScopeNote =>
      'what this node knows about the Nostr network';

  @override
  String get relayMapEmpty =>
      'Nothing known yet — relays appear as this node observes or adopts them.';

  @override
  String get relayMapRefresh => 'Refresh map';

  @override
  String get relayMapError => 'The map query failed.';

  @override
  String get relayMapAllTags => 'all';

  @override
  String relayMapCanvasLabel(int count) {
    return 'Network map: $count relays shown';
  }

  @override
  String get relayMapState => 'state';

  @override
  String get relayMapStateConnected => 'connected';

  @override
  String get relayMapStateAlive => 'alive, not connected';

  @override
  String get relayMapStateCongested => 'congested';

  @override
  String get relayMapStateWiped => 'wiped this content';

  @override
  String get relayMapStateUnknown => 'unknown';

  @override
  String get relayMapRelayType => 'role';

  @override
  String get relayMapTypeInbox => 'inbox';

  @override
  String get relayMapTypeOutbox => 'outbox';

  @override
  String get relayMapTypeTemp => 'temporary';

  @override
  String get relayMapLatency => 'latency';

  @override
  String get relayMapSubCount => 'subscriptions';

  @override
  String get relayMapPinned => 'pinned by you';

  @override
  String get relayMapMaxSubscriptions => 'subscription cap';

  @override
  String get relayMapPaymentRequired => 'payment required';

  @override
  String get relayMapAuthRequired => 'auth required';

  @override
  String get relayMapVerdictsTitle => 'peer verdicts';

  @override
  String get relayMapVerdictScope =>
      'each verdict is that reporter\'s own observation — never a global claim';

  @override
  String get relayMapVerdictDead => 'dead';

  @override
  String get relayMapVerdictWipedContent => 'wiped content';

  @override
  String get relayMapVerdictWipedIdentity => 'wiped identity events';

  @override
  String get relayMapMonitorTopics => 'monitor topics';

  @override
  String get improveSheetTitle => 'Improve this post';

  @override
  String get improveCommunitySection => 'The community\'s contexts';

  @override
  String get improveCommunityEmpty =>
      'No one has attached context to this post yet.';

  @override
  String get improveYoursSection => 'Yours';

  @override
  String get improveYoursEmpty =>
      'You have not attached an article to this post yet.';

  @override
  String get improveReplaceSentence =>
      'This replaces the article you attached before.';

  @override
  String get improveSearchMineHint => 'Search your articles';

  @override
  String get improveNoMine => 'None of your articles match.';

  @override
  String get improveAttach => 'Attach';

  @override
  String get improveFork => 'Improve';

  @override
  String get improveForkUnavailable =>
      'This revision is not on your node yet, so it cannot be improved here.';

  @override
  String get improveNewFromPost => 'Write a new article from this post';

  @override
  String improveDraftFailed(String error) {
    return 'Could not draft from this post: $error';
  }

  @override
  String improveRowMeta(String author, String attacher) {
    return 'article by $author, attached by $attacher';
  }

  @override
  String get improveUnnamedRevision => 'untitled revision';

  @override
  String contextLinkedAs(String title) {
    return 'Linked \"$title\" as context';
  }

  @override
  String contextNotLinked(String error) {
    return 'Context not linked: $error';
  }

  @override
  String get compassAxisHighQuality => 'High quality';

  @override
  String get compassAxisLowQuality => 'Low quality';

  @override
  String get compassAxisDisagree => 'Disagree';

  @override
  String get compassAxisAgree => 'Agree';

  @override
  String get compassToggleRated => 'Rated';

  @override
  String get compassToggleRate => 'Rate this post';

  @override
  String get rateThisContent => 'Rate this content';

  @override
  String get ratingHonesty =>
      'This judgment is public on the network. Quality contributes topic-scoped trust evidence; Agreement remains your stated position.';

  @override
  String get compassEducationAgreement => 'Agreement: did they convince you?';

  @override
  String get compassEducationQuality => 'Quality: was it well made?';

  @override
  String get compassEducationExample =>
      'A careful argument can be high Quality even when you disagree with it.';

  @override
  String get compassEducationDismiss => 'Got it';

  @override
  String get submitRating => 'Submit Rating';

  @override
  String get ratingConfirmed => 'Rated';

  @override
  String ratingTrustUpdated(String author, String tags) {
    return 'Updated your trust in $author under $tags';
  }

  @override
  String get notificationsImpactAdopted => 'Your contribution was adopted';

  @override
  String notificationsImpactAdopters(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count people you trust made the same contribution',
      one: 'One person you trust made the same contribution',
    );
    return '$_temp0';
  }

  @override
  String get notificationsContributionServed => 'Your sharing this week';

  @override
  String notificationsContributionServedLine(
    int servedPeers,
    int servedItems,
    int servedByPeers,
    int servedByItems,
  ) {
    return 'You served $servedPeers peers ($servedItems); $servedByPeers peers served you ($servedByItems)';
  }

  @override
  String get feedTagPeopleEmpty => 'No one known here yet — try widening';

  @override
  String get ratingNudgeLowQualityDisagree => 'Low quality & disagree';

  @override
  String get ratingNudgeLowQuality => 'Rated low quality';

  @override
  String get ratingNudgeDisagree => 'Rated disagree';

  @override
  String get ratingNudgeImprove => 'Improve';

  @override
  String get ratingNudgeReply => 'Reply';

  @override
  String ratingSubmitFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String get friendSplitThin => 'Nobody you follow has rated this yet';

  @override
  String get friendSplitConsensus =>
      'People you follow lean one way on this post';

  @override
  String get friendSplitSplit => 'People you follow disagree on this post';

  @override
  String friendSplitDissenterApproves(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count people you follow who usually disagree with you agree with you here',
      one:
          'One person you follow who usually disagrees with you agrees with you here',
    );
    return '$_temp0';
  }

  @override
  String get quoteDialogTitle => 'Quote Post';

  @override
  String get quoteCommentaryHint => 'Add your commentary (optional)';

  @override
  String get quoteTagHint => 'Tag this quote (required)';

  @override
  String get quoteTagMissing => 'Add at least one tag to quote';

  @override
  String get quoteBoost => 'Boost';

  @override
  String get quoteSubmit => 'Quote';

  @override
  String get quotedSourceUnavailable =>
      'Original post is not available on this device.';

  @override
  String get quotedSourceRequest => 'Request';

  @override
  String repostFailed(String error) {
    return 'Failed to repost: $error';
  }

  @override
  String discussionCount(int count) {
    return 'Discussion ($count)';
  }

  @override
  String get discussionEmpty => 'No comments yet - start the discussion.';

  @override
  String get replyingToComment => 'Replying to comment';

  @override
  String get commentComposerHint => 'Add a comment…';

  @override
  String get commentReplyAction => 'Reply';

  @override
  String relatedLookupFailed(String error) {
    return 'related lookup failed: $error';
  }

  @override
  String get relatedRailHeader =>
      'people you follow already posted about this:';

  @override
  String get wotScoreUnrated => 'unrated';

  @override
  String mentionedByCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '1 post',
    );
    return 'mentioned by $_temp0';
  }

  @override
  String get attachedContextTitle => 'Attached Context:';

  @override
  String get backfillQuerying => 'Querying network...';

  @override
  String backfillQueryingFound(int count) {
    return 'Querying network... ($count found)';
  }

  @override
  String backfillHistoryFound(int count) {
    return 'History found ($count)';
  }

  @override
  String backfillHistoryFoundMore(int count) {
    return 'History found ($count+)';
  }

  @override
  String get backfillEndOfHistory => 'End of available network history';

  @override
  String get backfillStillFetching =>
      'Still fetching in the background — new items appear as they arrive';

  @override
  String get welcomeTitle => 'Welcome to Hyfae';

  @override
  String get commonCancel => 'Cancel';

  @override
  String get commonDelete => 'Delete';

  @override
  String get postShowMore => 'show more';

  @override
  String get postLocalityNear => 'Near you';

  @override
  String get postLocalityWider => 'Wider network';

  @override
  String get postLocalityExplore => 'New to you';

  @override
  String get postShowLess => 'show less';

  @override
  String get postAddContextMenuItem => 'add context';

  @override
  String get postMediaP2pAddressable => 'P2P addressable';

  @override
  String postBoostedBy(String name) {
    return '↻ $name boosted';
  }

  @override
  String postBoostedByOthers(String name, int count) {
    return '↻ $name and $count others boosted';
  }

  @override
  String get postActionRate => 'Rate';

  @override
  String postActionRateCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Rate ($count raters)',
      one: 'Rate (1 rater)',
    );
    return '$_temp0';
  }

  @override
  String postActionThread(int count) {
    return 'Thread ($count)';
  }

  @override
  String get postActionImprove => 'Improve';

  @override
  String get postActionTags => 'Tags';

  @override
  String get postOptionsReport => 'Report';

  @override
  String get postOptionsSuggestCommunityTag => 'Suggest a community tag';

  @override
  String get communityTagTitle => 'Suggest a tag';

  @override
  String get communityTagHint => 'Tag name';

  @override
  String get communityTagSubmit => 'Suggest tag';

  @override
  String get communityTagSubmitted => 'Community tag suggested';

  @override
  String communityTagFailed(String error) {
    return 'Community tag not submitted: $error';
  }

  @override
  String communityTagAddedBy(String tag, String name) {
    return '#$tag added by $name';
  }

  @override
  String get postOptionsViewRawEvent => 'View raw event';

  @override
  String blockTagConfirmTitle(String tag) {
    return 'Block #$tag?';
  }

  @override
  String get blockTagConfirmBody =>
      'Nothing carrying a blocked tag is stored on this device. Held posts with the tag are deleted (your own survive). Unblock anytime from the tag browser - the tag starts empty again.';

  @override
  String get blockTagConfirmAction => 'Block';

  @override
  String blockTagBlocked(String tag) {
    return '#$tag blocked';
  }

  @override
  String get blockTagFailed => 'Could not block the tag - try again';

  @override
  String postHiddenFlaggedAsSpam(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count people',
      one: '1 person',
    );
    return 'Hidden — flagged as spam by $_temp0 you see';
  }

  @override
  String get postHiddenShowAnyway => 'Show anyway';

  @override
  String postFlagPrompt(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count flags',
      one: '1 flag',
    );
    return 'Someone flagged this as \"$value\" ($_temp0). Agree?';
  }

  @override
  String postFlagPromptDisputed(String value, int count, int disagrees) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count flags',
      one: '1 flag',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagrees,
      locale: localeName,
      other: '$disagrees viewers disagree',
      one: '1 viewer disagrees',
    );
    return 'Someone flagged this as \"$value\" ($_temp0); $_temp1. Your call?';
  }

  @override
  String postFlagPromptBudgetSummary(int count, String flagger) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count more flagged posts from $flagger',
      one: '1 more flagged post from $flagger',
    );
    return '$_temp0 — review in the flag roster';
  }

  @override
  String get postFlagAgree => 'Agree';

  @override
  String get postFlagDisagree => 'Disagree';

  @override
  String get postFlagReview => 'Review flag';

  @override
  String postFlagReviewCounts(int agree, int disagree) {
    String _temp0 = intl.Intl.pluralLogic(
      agree,
      locale: localeName,
      other: '$agree agree',
      one: '1 agree',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagree,
      locale: localeName,
      other: '$disagree disagree',
      one: '1 disagree',
    );
    return '$_temp0 · $_temp1';
  }

  @override
  String get postFlagStopInfluence =>
      'Disagree to lower this person\'s flagging trust and stop their flags from affecting your feed.';

  @override
  String postFlagReviewTitle(String value) {
    return '$value flag';
  }

  @override
  String get postFlagReviewExplainer =>
      'Signed votes are append-only. Your latest verdict is the one used here.';

  @override
  String postFlagReviewTally(String tally) {
    return 'Current label tally $tally';
  }

  @override
  String postFlagVoteFailed(String error) {
    return 'Vote not saved: $error';
  }

  @override
  String postFlagLoadFailed(String error) {
    return 'Flag details not loaded: $error';
  }

  @override
  String get postFlagNoEligibleCarrier =>
      'No flagger verdict is available to change.';

  @override
  String get postMediaResolving => 'resolving…';

  @override
  String get postMediaUnavailable => 'unavailable';

  @override
  String get authorTrustOverallScore => 'Overall Trust Score';

  @override
  String get authorTrustNoData => 'No trust data yet';

  @override
  String get authorTrustViewProfile => 'View Profile';

  @override
  String get trustBreakdownWhyEntry => 'Why this score';

  @override
  String get trustBreakdownTitle => 'Why this trust score';

  @override
  String trustBreakdownNoEvidence(String tag, String author) {
    return 'Nothing to explain under #$tag yet - you have not rated $author, and nobody you trust has reported about them.';
  }

  @override
  String trustBreakdownOwnOnly(String tag, String author) {
    return 'Under #$tag, this score is your own ratings of $author, nothing else.';
  }

  @override
  String trustBreakdownPeersOnly(String tag, String author) {
    return 'Under #$tag, this score is built only from people you trust - you have not rated $author directly.';
  }

  @override
  String trustBreakdownBothCertain(String tag, String score, String raw) {
    return 'Under #$tag, your own ratings and reported voices together give $score / 5 (raw cell: $raw).';
  }

  @override
  String trustBreakdownBothUncertain(String tag, String score, String raw) {
    return 'Under #$tag, your own ratings and reported voices together give $score / 5 (raw cell: $raw) - still uncertain, the pot is thin.';
  }

  @override
  String trustBreakdownPeerRow(String trust, String verdict) {
    return 'you trust $trust - says $verdict';
  }

  @override
  String trustBreakdownPeerShare(String share) {
    return '$share counted';
  }

  @override
  String get trustBreakdownHowItWorks =>
      'Your trust in a person decides how much of their view reaches the score. Edge width is weight - a voice you barely trust arrives thin.';

  @override
  String get trustBreakdownError => 'The breakdown could not be loaded.';

  @override
  String get trustBreakdownUncertain => 'uncertain';

  @override
  String get trustBreakdownLegendTooltip => 'How to read the map';

  @override
  String get trustBreakdownLegendFormula =>
      'A voices reported evidence R+W is projected by your trust in it; the counted share is what reached the score. Scores print on the cards /5 scale, with the raw fused cell underneath.';

  @override
  String get trustBreakdownLegendTitle => 'Reading the map';

  @override
  String get trustBreakdownLegendYouRow =>
      'you - your trust starts here and flows right';

  @override
  String get trustBreakdownLegendTrustEdgeRow =>
      'the weight you give this person - wider means you trust them more';

  @override
  String get trustBreakdownLegendSupportRow =>
      'their supportive report, arriving at the weight you gave it';

  @override
  String get trustBreakdownLegendDistrustRow =>
      'their negative report, arriving at the weight you gave it';

  @override
  String get trustBreakdownLegendMutedRow =>
      'a voice your trust nearly muted - it reached you, at almost no weight';

  @override
  String get trustBreakdownLegendOwnRow =>
      'your own ratings, reaching the score directly';

  @override
  String get moderationReportPerson => 'Report person';

  @override
  String moderationFlagPersonIntro(String nickname) {
    return 'Flag $nickname as a person. This publishes a signed label proposal; each reader\'s trust and settings decide its presentation. It never deletes content network-wide or notifies the subject.';
  }

  @override
  String get profileReportPerson => 'Report';

  @override
  String get personFlagsTrustedHeading => 'Trusted reports about this person';

  @override
  String get moderationReportPost => 'Report post';

  @override
  String moderationFlagIntro(String nickname) {
    return 'Flag $nickname\'s post. This publishes a signed label proposal; each reader\'s trust and settings decide whether it badges, blurs, hides, or detaches. Nothing is deleted network-wide.';
  }

  @override
  String get moderationTargetAuthor => 'Author';

  @override
  String get moderationTargetPost => 'Post';

  @override
  String get moderationTargetMedia => 'Media';

  @override
  String moderationAttachmentLabel(int index) {
    return 'Attachment $index';
  }

  @override
  String get moderationPickMedia => 'Choose at least one attachment to report.';

  @override
  String mediaContentWarning(String value) {
    return 'Content warning: $value. Show attachment';
  }

  @override
  String get moderationGroupWarnings => 'Warnings';

  @override
  String get moderationGroupNotes => 'Notes';

  @override
  String get moderationGroupPositive => 'Positive';

  @override
  String get moderationReasonSpam => 'Spam';

  @override
  String get moderationReasonHarassment => 'Harassment';

  @override
  String get moderationReasonMisinformation => 'Misinformation';

  @override
  String get moderationReasonIllegal => 'Illegal content';

  @override
  String get moderationReasonOffTopic => 'Off-topic (picks a tag)';

  @override
  String get moderationReasonNsfw => 'NSFW (self-label allowed)';

  @override
  String get moderationReasonAiGenerated => 'AI-generated';

  @override
  String get moderationReasonMissingSource => 'Missing source';

  @override
  String get moderationReasonOutdated => 'Outdated';

  @override
  String get moderationReasonCwViolence => 'Violence';

  @override
  String get moderationReasonCwGore => 'Gore';

  @override
  String get moderationReasonCwSexual => 'Sexual content';

  @override
  String get moderationGroupSafety => 'Safety & abuse';

  @override
  String get moderationGroupDeception => 'Deception & manipulation';

  @override
  String get moderationReasonHate => 'Hate or discrimination';

  @override
  String get moderationReasonThreat => 'Threat or incitement';

  @override
  String get moderationReasonDoxxing => 'Doxxing / private information';

  @override
  String get moderationReasonScam => 'Scam or fraud';

  @override
  String get moderationReasonMalware => 'Malware or phishing';

  @override
  String get moderationReasonNonconsensualSexualContent =>
      'Non-consensual sexual content';

  @override
  String get moderationReasonCsam => 'Child sexual abuse material';

  @override
  String get moderationReasonManipulatedMedia => 'Manipulated media';

  @override
  String get moderationReasonCwNudity => 'Nudity';

  @override
  String get moderationReasonCwPorn => 'Explicit sexual media';

  @override
  String get moderationReasonCwSexualViolence => 'Sexual violence';

  @override
  String get moderationReasonCwWar => 'War';

  @override
  String get moderationReasonCwDeath => 'Death';

  @override
  String get moderationReasonCwAnimalAbuse => 'Animal abuse';

  @override
  String get moderationReasonCwSelfHarm => 'Self-harm';

  @override
  String get moderationReasonCwSuicide => 'Suicide';

  @override
  String get moderationReasonCwEatingDisorder => 'Eating disorders';

  @override
  String get moderationReasonCwSubstanceUse => 'Substance use';

  @override
  String get moderationReasonCwFlashing => 'Flashing lights';

  @override
  String get moderationReasonCwSpoilers => 'Spoilers';

  @override
  String get moderationReasonCwUnspecified => 'Unspecified sensitive content';

  @override
  String get cwGroupSexual => 'Sexual content & nudity';

  @override
  String get cwGroupViolence => 'Violence & distress';

  @override
  String get cwGroupHealth => 'Mental & physical health';

  @override
  String get cwGroupAccessibility => 'Accessibility';

  @override
  String get cwGroupEntertainment => 'Entertainment';

  @override
  String get moderationCwSelectCategory => 'Choose a warning category to add';

  @override
  String get moderationCwSeenSection => 'Seen or custom on this device';

  @override
  String get settingsCwPolicyTitle => 'Content-warning responses';

  @override
  String get settingsCwPolicySubtitle =>
      'Choose what each warning does for you. Synonyms share the canonical category\'s response and are selected canonically when you compose.';

  @override
  String get settingsCwDefaultLabel =>
      'Default for categories you have not configured';

  @override
  String get settingsCwShow => 'Show';

  @override
  String get settingsCwBlur => 'Blur';

  @override
  String get settingsCwHide => 'Hide';

  @override
  String get settingsCwSetGroup => 'Set every category in this group';

  @override
  String get settingsCwSynonymsTitle => 'Warning synonyms';

  @override
  String get settingsCwSynonymsSubtitle =>
      'Local only. For example, map strobe to flashing; signed events are never rewritten.';

  @override
  String get settingsCwSynonymAliasLabel => 'Alias';

  @override
  String get settingsCwSynonymCanonicalLabel => 'Canonical category';

  @override
  String get settingsCwSynonymAdd => 'Add warning synonym';

  @override
  String get settingsCwSynonymRemove => 'Remove warning synonym';

  @override
  String settingsCwSynonymPair(String alias, String canonical) {
    return '$alias → $canonical';
  }

  @override
  String postHiddenAuthorWarning(String value) {
    return 'Hidden by the author warning: $value. Review remains available.';
  }

  @override
  String postHiddenReportedAs(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count people',
      one: '1 person',
    );
    return 'Hidden — reported as $value by $_temp0 you see. Review remains available.';
  }

  @override
  String get mediaReviewRequired => 'Review reported media without saving it';

  @override
  String postNativeContentWarning(String category) {
    return 'Author warning: $category';
  }

  @override
  String get moderationReasonWellSourced => 'Well sourced';

  @override
  String get moderationReasonGoodFaith => 'Good faith';

  @override
  String get moderationOffTopicForWhichTag => 'Off-topic for which tag?';

  @override
  String get moderationCwSection => 'Content warning category';

  @override
  String get moderationCwAdd => 'Add custom warning';

  @override
  String get moderationCwCustomHint => 'New category (spaces become dashes)';

  @override
  String get moderationCustomValueHint =>
      'Custom value (optional, open vocabulary)';

  @override
  String get profileEditorAvatarUploadNoUrl =>
      'Upload returned no mirror URL — picture not set';

  @override
  String profileEditorAvatarUploadFailed(String error) {
    return 'Avatar upload failed: $error';
  }

  @override
  String get moderationReasonHint => 'Reason (optional)';

  @override
  String get moderationBlockTagSection => 'Block a tag';

  @override
  String get moderationBlockTagExplanation =>
      'Never store anything carrying a blocked tag on this device. Your own posts survive it.';

  @override
  String get moderationSubmitReport => 'Submit report';

  @override
  String get moderationCwTitle => 'Add content warning';

  @override
  String get moderationCwIntro =>
      'Attach a signed warning proposal. Your response settings and each reader\'s trust decide whether it badges, blurs, or hides; nothing is deleted network-wide.';

  @override
  String get moderationCwSubmit => 'Attach warning';

  @override
  String get moderationPickOffTopicTag =>
      'Pick which tag the post is off-topic for';

  @override
  String get moderationReportSubmitted => 'Report submitted';

  @override
  String moderationReportFailed(String error) {
    return 'Report not submitted: $error';
  }

  @override
  String get tagAliasNameOtherSpelling =>
      'name the OTHER spelling of the same tag';

  @override
  String get tagAliasDeclared => 'alias declared';

  @override
  String tagAliasDeclareFailed(String error) {
    return 'declare failed: $error';
  }

  @override
  String get tagAliasAllTitle => 'Tag aliases';

  @override
  String tagAliasManageTitle(String tag) {
    return 'Aliases for #$tag';
  }

  @override
  String get tagAliasManageEntry => 'Manage aliases';

  @override
  String get tagAliasSummary =>
      'Accept or dismiss attributable declarations locally. Accepted groups affect feeds, search, related posts, trust, moderation, and tag requests. Public declaration is a separate action.';

  @override
  String get tagAliasPendingHeader => 'Pending suggestions';

  @override
  String get tagAliasDismissedHeader => 'Dismissed';

  @override
  String get tagAliasGroupsHeader => 'Accepted groups';

  @override
  String get tagAliasHistoryHeader => 'Declaration history';

  @override
  String get tagAliasEmpty =>
      'No declarations or accepted groups for this tag yet. You can make a separate public declaration below.';

  @override
  String tagAliasLoadFailed(String error) {
    return 'Could not load aliases: $error';
  }

  @override
  String aliasVerdictActionFailed(String error) {
    return 'Verdict not saved: $error';
  }

  @override
  String tagAliasActionFailed(String error) {
    return 'Alias action failed: $error';
  }

  @override
  String tagAliasDeclarers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count declarers',
      many: '$count declarers',
      few: '$count declarers',
      one: '$count declarer',
    );
    return '$_temp0';
  }

  @override
  String tagAliasInlineSuggestion(int count, String pair) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count declarers suggest $pair name the same topic.',
      one: 'One declaration suggests $pair name the same topic.',
    );
    return '$_temp0';
  }

  @override
  String tagAliasPairQuestion(String pair) {
    return 'Do $pair name the same topic?';
  }

  @override
  String tagAliasStrongestScore(String score) {
    return 'Strongest declarer aliasing expertise: $score. Declarer scores are never added together.';
  }

  @override
  String get tagAliasReview => 'Review alias';

  @override
  String get tagAliasAccept => 'Accept presented declarations';

  @override
  String get tagAliasDismiss => 'Dismiss pair';

  @override
  String get tagAliasUndoDismiss => 'Undo dismissal';

  @override
  String get tagAliasAcceptedFeedback =>
      'Presented declarations accepted locally. Nothing was published.';

  @override
  String get tagAliasDismissedFeedback =>
      'Pair dismissed locally until you undo it. Nothing was published.';

  @override
  String get tagAliasConflictPending =>
      'Resolve every moderation and pin conflict before accepting. Accepting never erases these controls.';

  @override
  String get tagAliasConflictsHeader => 'Conflicts to resolve';

  @override
  String tagAliasUnblockMember(String tag) {
    return 'Unblock #$tag';
  }

  @override
  String tagAliasUnpinMember(String tag) {
    return 'Unpin #$tag';
  }

  @override
  String get tagAliasResultingGroup => 'Resulting transitive group';

  @override
  String tagAliasWantExpansion(String tags) {
    return 'Every tag-scoped request for a member will also ask for: $tags';
  }

  @override
  String get tagAliasAppliedEffects =>
      'Feeds, search, related discovery, merged trust evidence, and local moderation use only accepted groups. Existing post spellings stay signed and unchanged.';

  @override
  String get tagAliasNoGroups => 'No accepted groups yet.';

  @override
  String tagAliasAllMembers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Show all $count members',
      one: 'Show the member',
    );
    return '$_temp0';
  }

  @override
  String get tagAliasOriginalSpellings =>
      'Posts keep their original spellings unless you explicitly choose a local replacement below.';

  @override
  String get tagAliasDisplayExplanation =>
      'A replacement changes presentation only on this device. It never rewrites signed posts.';

  @override
  String tagAliasDisplayChoice(String tag) {
    return 'Display #$tag everywhere';
  }

  @override
  String get tagAliasResetDisplay =>
      'Use combined labels and original spellings';

  @override
  String get tagAliasDisplaySaved => 'Display choice saved locally.';

  @override
  String get tagAliasControlsSaved => 'Member settings saved on this device.';

  @override
  String get tagAliasDeclareExplainer =>
      'Declare two spellings publicly. Your own declaration is accepted locally immediately; accepting or dismissing other declarations never publishes expertise.';

  @override
  String get tagAliasDeclaring => 'Publishing declaration';

  @override
  String get tagAliasDeclaredPublished =>
      'Declaration signed and published. It is accepted locally.';

  @override
  String get tagAliasSavedUnpublished =>
      'Declaration signed and accepted locally, but publication failed. It remains marked unpublished.';

  @override
  String get tagAliasStateAccepted => 'Accepted locally';

  @override
  String get tagAliasStatePending => 'Pending local decision';

  @override
  String get tagAliasStateDismissed => 'Dismissed locally';

  @override
  String get tagAliasStateRemoved =>
      'Removed locally; raw declaration retained';

  @override
  String get tagAliasPublicationPublished => 'Declaration published';

  @override
  String get tagAliasPublicationUnpublished =>
      'Saved locally; declaration publication failed';

  @override
  String get tagAliasPublicationReceived => 'Received from signed declaration';

  @override
  String tagAliasDeclaredBy(String person, String date) {
    return 'Declared by $person on $date';
  }

  @override
  String tagAliasOriginalEvent(String eventId) {
    return 'Original event: $eventId';
  }

  @override
  String tagAliasAliasingExpertise(String score) {
    return 'Blended aliasing expertise at the lower endpoint: $score';
  }

  @override
  String tagAliasEndpointExpertise(String tag, String score) {
    return '#$tag: $score';
  }

  @override
  String get tagAliasRemoveLocally => 'Remove this declaration locally';

  @override
  String get tagAliasUndoRemoval => 'Undo local removal';

  @override
  String get tagAliasRemovedLocally =>
      'Declaration removed locally. Its signed history remains.';

  @override
  String get tagAliasRestored => 'Local removal undone.';

  @override
  String get tagAliasWithdrawOwn => 'Withdraw my declaration';

  @override
  String tagAliasWithdrawConfirmTitle(String pair) {
    return 'Withdraw $pair?';
  }

  @override
  String get tagAliasWithdrawConfirmBody =>
      'This signs a new withdrawal referring to your original declaration event. Raw history is retained. Other declarers are unaffected.';

  @override
  String get tagAliasWithdrawnPublished =>
      'Withdrawal signed and published. Your declaration remains in history.';

  @override
  String get tagAliasWithdrawalUnpublished =>
      'Withdrawal saved locally, but publication failed. Raw history and the unpublished state remain visible.';

  @override
  String get tagAliasWithdrawnState => 'Withdrawn by the original declarer';

  @override
  String tagAliasWithdrawnByOn(String person, String date) {
    return 'Withdrawn by $person on $date';
  }

  @override
  String get tagAliasWithdrawalPublished => 'Withdrawal published';

  @override
  String get tagAliasWithdrawalSavedLocally =>
      'Withdrawal saved locally; publication failed';

  @override
  String get tagAliasWithdrawalReceived => 'Signed withdrawal received';

  @override
  String get tagAliasPinAll => 'Pin and subscribe to all members';

  @override
  String get tagAliasUnpinAll => 'Unpin all members';

  @override
  String get tagAliasBlockAll => 'Block the whole group';

  @override
  String get tagAliasUnblockAll => 'Unblock all members';

  @override
  String tagAliasPinConfirmTitle(String tags) {
    return 'Pin and subscribe to $tags?';
  }

  @override
  String get tagAliasPinConfirmBody =>
      'Each listed literal member will be pinned and subscribed. No other settings change.';

  @override
  String tagAliasUnpinConfirmTitle(String tags) {
    return 'Unpin $tags?';
  }

  @override
  String get tagAliasUnpinConfirmBody =>
      'Each listed literal member will be unpinned. Accepted aliases are unchanged, so a later split retains the remaining member settings.';

  @override
  String tagAliasBlockConfirmTitle(String tags) {
    return 'Block $tags?';
  }

  @override
  String get tagAliasBlockConfirmBody =>
      'Blocking any accepted member blocks the whole group. This blocks each listed member and unpins any pinned members as part of this explicit change.';

  @override
  String tagAliasUnblockConfirmTitle(String tags) {
    return 'Unblock $tags?';
  }

  @override
  String get tagAliasUnblockConfirmBody =>
      'Each listed literal member will be unblocked. Nothing is pinned automatically.';

  @override
  String get tagAliasModerationApplies =>
      'A block on any accepted member applies to the whole group. Member settings remain individually editable here and survive later splits.';

  @override
  String get tagAliasTrustPersonLabel =>
      'Person public key for trust drill-down';

  @override
  String get tagAliasTrustPersonHint => 'hex public key';

  @override
  String get tagAliasTrustAction => 'Inspect member trust';

  @override
  String tagAliasTrustTitle(String person) {
    return 'Member trust for $person';
  }

  @override
  String tagAliasAggregateTrust(String score) {
    return 'Merged aggregate read: $score';
  }

  @override
  String get tagAliasAggregateMissing =>
      'No merged aggregate trust is available for this person.';

  @override
  String get tagAliasAggregateReadOnly =>
      'The aggregate is read-only. Saving a slider writes only its exact literal member tag and never copies a rating across the group.';

  @override
  String tagAliasLiteralTrust(String tag, String score) {
    return '#$tag: $score';
  }

  @override
  String tagAliasLiteralMissing(String tag) {
    return '#$tag: no literal trust evidence';
  }

  @override
  String tagAliasSetExactTrust(String tag) {
    return 'Set exact trust for #$tag';
  }

  @override
  String tagAliasSaveTrust(String tag) {
    return 'Save trust for #$tag';
  }

  @override
  String get tagAliasSavingTrust => 'Saving trust locally';

  @override
  String tagAliasTrustSaved(String tag) {
    return 'Trust saved for exact member #$tag.';
  }

  @override
  String tagAliasOtherSpellingsOf(String tag) {
    return 'other spellings of #$tag';
  }

  @override
  String get tagAliasRailExplanation =>
      'the related-posts rail folds the two spellings together for discovery ranking';

  @override
  String get tagAliasNoneYet =>
      'no declared aliases yet — be the first to pin one';

  @override
  String get tagAliasBaseSpellingHint => 'one existing tag or spelling';

  @override
  String get tagAliasOtherSpellingHint => 'another spelling, e.g. dune-herbert';

  @override
  String get tagAliasDeclareButton => 'Declare publicly';

  @override
  String get tagRepairTitle => 'Suggest Tag Repair';

  @override
  String get tagRepairCurrentTags => 'Current tags:';

  @override
  String get tagRepairSuggestedTags => 'Suggested tags:';

  @override
  String get tagRepairCommunitySuggestions => 'From trusted attachment flags:';

  @override
  String tagRepairAcceptCommunitySuggestion(String tag) {
    return 'Accept community suggestion #$tag';
  }

  @override
  String get tagRepairSearchHint => 'Search tags...';

  @override
  String get tagRepairAddTag => 'Add tag';

  @override
  String get tagRepairSubmit => 'Submit Repair';

  @override
  String get tagRepairSubmitted => 'Tag repair submitted';

  @override
  String tagRepairFailed(String error) {
    return 'Tag repair not submitted: $error';
  }

  @override
  String get settingsSectionNetwork => 'Network';

  @override
  String get settingsRelaysPeersTitle => 'Relays & Peers';

  @override
  String get settingsRelaysPeersSubtitle => 'Manage connected relay peers';

  @override
  String get settingsDataSyncTitle => 'Data Sync';

  @override
  String get settingsDataSyncSubtitle => 'Configure background sync intervals';

  @override
  String get settingsDataSyncComingSoon => 'Data Sync settings coming soon';

  @override
  String get settingsP2pSwarmSubtitle => 'Store and provide local media';

  @override
  String get settingsSectionMedia => 'Media';

  @override
  String get settingsCachedMediaSubtitle =>
      'What this node stores and serves to peers';

  @override
  String get settingsStorageSubtitle =>
      'Cache budgets for notes from followed authors and tags';

  @override
  String get settingsSectionIdentity => 'Identity';

  @override
  String get settingsKeysSecurityTitle => 'Keys & Security';

  @override
  String get settingsKeysSecuritySubtitle =>
      'Manage your cryptographic identity';

  @override
  String get settingsKeysComingSoon => 'Key management coming soon';

  @override
  String get settingsProfileDetailsTitle => 'Profile Details';

  @override
  String get settingsProfileDetailsSubtitle => 'Update nickname and avatar';

  @override
  String get settingsSectionWot => 'Web of Trust (WoT)';

  @override
  String get settingsTrustThresholdsTitle => 'Trust Thresholds';

  @override
  String get trustRemoveSetting => 'Remove this trust setting';

  @override
  String get trustedContactsPerTagToggle => 'Per-tag trust';

  @override
  String get trustSearchNoMatch => 'Nothing matches that search.';

  @override
  String get trustSearchHint => 'Search by name, npub or tag';

  @override
  String get trustAxisOverall => 'Overall';

  @override
  String get trustedContactsEmpty => 'Nobody vouched for yet.';

  @override
  String get trustThresholdsEmpty =>
      'No trust settings yet. Trust is set from a post card\'s tag chips or the trust radar.';

  @override
  String get settingsTrustThresholdsSubtitle =>
      'Filter content by minimum network accuracy';

  @override
  String get settingsTrustThresholdsComingSoon =>
      'Trust threshold settings coming soon';

  @override
  String get settingsTrustedContactsTitle => 'Trusted Contacts';

  @override
  String get settingsTrustedContactsSubtitle =>
      'Manage your direct trust graph';

  @override
  String get settingsTrustedContactsComingSoon =>
      'Trusted contacts management coming soon';

  @override
  String get settingsSectionAbout => 'About';

  @override
  String get settingsVersionTitle => 'Hyfae version';

  @override
  String settingsBuildStamp(String stamp) {
    return 'Build $stamp';
  }

  @override
  String get settingsRelayTitle => 'Relay budget';

  @override
  String get settingsRelayProfileLabel =>
      'How hard should the app work on relays?';

  @override
  String get settingsRelayProfileDefault => 'Default (the app manages this)';

  @override
  String get settingsRelayProfileForeground =>
      'Full speed — connect to every relay the plan picks';

  @override
  String get settingsRelayProfileBackground =>
      'Bare minimum — pinned relays only';

  @override
  String settingsRelayProfileDefaultNote(Object budget) {
    return 'Default right now: full speed (up to $budget relays). The app switches to bare minimum on its own when it goes to the background.';
  }

  @override
  String settingsRelayProfileDefaultNoteBackground(Object budget) {
    return 'Default right now: bare minimum (pinned relays plus up to $budget). The app switches postures on its own when it goes to the background.';
  }

  @override
  String get settingsRelayCapacityLabel =>
      'How many posts can others fetch from me at once?';

  @override
  String settingsRelayCapacityHint(Object count) {
    return 'The app’s default is $count';
  }

  @override
  String get settingsRelayApply => 'Apply';

  @override
  String get settingsRelayCapacitySaved => 'Relay settings applied';

  @override
  String get settingsAutoSignalsTitle => 'Auto relay signals';

  @override
  String get settingsAutoSignalsSubtitle =>
      'Publish your top relays for tags you post in, automatically — at most one refresh a day per tag, and only for tags you have posted under yourself.';

  @override
  String get settingsLabelEffectsTitle => 'Label effects';

  @override
  String get settingsLabelEffectsSubtitle =>
      'Let trusted flags blur, hide, or detach content. Off: badges only';

  @override
  String get cachedMediaTitle => 'Cached Media';

  @override
  String get nodeStatusTitle => 'Node Status';

  @override
  String get nodeStatusConnectedRelays => 'Relay reachability';

  @override
  String get nodeStatusRelayIntelligence => 'Relay Intelligence';

  @override
  String get nodeStatusNoRelays => 'No connected relays found natively.';

  @override
  String get nodeStatusPinnedRelay => 'Pinned relay';

  @override
  String get nodeStatusPinnedDisabled => 'Pinned - disabled';

  @override
  String get nodeStatusFallbackRelay => 'Bootstrap fallback relay';

  @override
  String get nodeStatusFallbackDisabled => 'Bootstrap fallback - disabled';

  @override
  String get nodeStatusDiscoveredRelay => 'Discovered relay';

  @override
  String get nodeStatusDiscoveredDisabled => 'Discovered - disabled';

  @override
  String get nodeStatusEnable => 'Enable';

  @override
  String get nodeStatusDisable => 'Disable';

  @override
  String get nodeStatusTypeGeneral => 'General';

  @override
  String get nodeStatusTypeInbox => 'Inbox (read)';

  @override
  String get nodeStatusTypeOutbox => 'Outbox (write)';

  @override
  String get nodeStatusRemove => 'Remove';

  @override
  String get nodeStatusActionAddRelay => 'add relay';

  @override
  String get nodeStatusActionRemoveRelay => 'remove relay';

  @override
  String get nodeStatusActionEnableRelay => 'enable relay';

  @override
  String get nodeStatusActionDisableRelay => 'disable relay';

  @override
  String get nodeStatusActionSetRelayType => 'set relay type';

  @override
  String nodeStatusMutateFailed(String action, String error) {
    return 'Could not $action: $error';
  }

  @override
  String get nodeStatusCoverageEmpty => 'Follow people to see relay coverage.';

  @override
  String nodeStatusReachableFollows(int reachable, int total, String percent) {
    String _temp0 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total follows',
      one: '1 follow',
    );
    return 'Reachable: $reachable/$_temp0 ($percent%)';
  }

  @override
  String get nodeStatusRefresh => 'Refresh';

  @override
  String nodeStatusRelayCovers(int covered, int unique) {
    String _temp0 = intl.Intl.pluralLogic(
      covered,
      locale: localeName,
      other: '$covered covers',
      one: '1 cover',
    );
    return '$_temp0 ($unique unique)';
  }

  @override
  String nodeStatusCoverageUnavailable(String error) {
    return 'Coverage unavailable: $error';
  }

  @override
  String get nodeStatusRetry => 'Retry';

  @override
  String nodeStatusLoadError(String error) {
    return 'Error: $error';
  }

  @override
  String get cachedMediaEmpty =>
      'Nothing cached yet. Media stored on this device will show up here.';

  @override
  String get cachedMediaItems => 'Items';

  @override
  String get cachedMediaOwnUploads => 'Own uploads';

  @override
  String get cachedMediaFromPeers => 'From peers';

  @override
  String get cachedMediaTotal => 'Total';

  @override
  String get cachedMediaMineBadge => 'MINE';

  @override
  String get cachedMediaBadge => 'CACHED';

  @override
  String get wikiLoadMore => 'Load more';

  @override
  String get commonFollow => 'Follow';

  @override
  String get commonUnfollow => 'Unfollow';

  @override
  String commonFollowFailed(String error) {
    return 'Follow failed: $error';
  }

  @override
  String commonUnfollowFailed(String error) {
    return 'Unfollow failed: $error';
  }

  @override
  String get profileTitle => 'profile';

  @override
  String get creatorAvailabilityLoading => 'Checking creator availability…';

  @override
  String get creatorAvailabilityPresent => 'Availability node recently present';

  @override
  String get creatorAvailabilityUnknown => 'Creator availability unknown';

  @override
  String get creatorAvailabilityEvents => 'Event sync advertised';

  @override
  String get creatorAvailabilityMedia => 'Media seeding advertised';

  @override
  String creatorAvailabilityLastSuccess(String date) {
    return 'Last successful retrieval: $date';
  }

  @override
  String get creatorAvailabilityNoSuccess =>
      'No successful retrieval observed on this device';

  @override
  String get creatorAvailabilityPresenceOnly =>
      'Recent presence is not a delivery guarantee.';

  @override
  String get profileTabPosts => 'Posts';

  @override
  String get profileBoostsTitle => 'Boosts';

  @override
  String get profileBoostsLoadFailed => 'Could not load boosts.';

  @override
  String get profileBoostsLoadingOlder => 'Loading older boosts…';

  @override
  String get profileTabReputation => 'Reputation';

  @override
  String get profileTabActivity => 'Activity';

  @override
  String get profileFollowingLabel => 'Following';

  @override
  String get profileFollowersLabel => 'Followers';

  @override
  String get profileMutualsLabel => 'Mutual';

  @override
  String get profileRecentPostsLabel => 'Recent posts';

  @override
  String get profileRecentRepliesLabel => 'Recent replies';

  @override
  String get profileActivityScope =>
      'Public relationships and activity stored on this device. Recent activity shows up to 50 posts and 50 replies.';

  @override
  String profileActivityLoadFailed(String error) {
    return 'Could not load this person\'s activity: $error';
  }

  @override
  String get profileNoFollowers => 'No followers are known on this device.';

  @override
  String get profileNoReplies =>
      'No replies from this person are stored on this device.';

  @override
  String profileFollowsLoadFailed(String error) {
    return 'Failed to load follows: $error';
  }

  @override
  String get profileExtendNetworkTitle => 'Extend the Network';

  @override
  String get profileExtendNetworkBody =>
      'Connect with another node to grow your local Web of Trust. You need their public identifier (npub).';

  @override
  String get profileTargetNodeIdentifier => 'Target Node Identifier (npub)';

  @override
  String get profileNoLocalIdentity => 'No Local Identity found';

  @override
  String get profileInvalidPubkey => 'Not a valid pubkey or npub';

  @override
  String get profileOwnKeyNotAFollow =>
      'That is your own key — following yourself is not a follow';

  @override
  String get profileFollowedQueued =>
      'Followed. Contact list broadcast queued.';

  @override
  String get profileUnfollowed => 'Unfollowed';

  @override
  String get profileMute => 'Mute';

  @override
  String get profileUnmute => 'Unmute';

  @override
  String get profileMuteConfirmTitle => 'Mute this person?';

  @override
  String get profileMuteConfirmBody =>
      'Their posts, comments and messages stop appearing on this device (older comments can still show inside threads you open). Nothing of theirs is deleted, they are not told, and unmuting brings everything back.';

  @override
  String get profileMuteConfirmAction => 'Mute';

  @override
  String get profileMuted => 'Muted';

  @override
  String get profileUnmuted => 'Unmuted';

  @override
  String profileMuteFailed(Object error) {
    return 'Could not mute: $error';
  }

  @override
  String get profileKeyCopied => 'Public key copied to clipboard';

  @override
  String get profileFollowsSection => 'Follows';

  @override
  String get profileNoConnections => 'No direct connections yet.';

  @override
  String get profileNetworkMapEntry => 'Network map';

  @override
  String get networkMapTitle => 'Network map';

  @override
  String get networkMapViewMap => 'Map';

  @override
  String get networkMapViewExpertise => 'Expertise';

  @override
  String get networkMapViewRelays => 'Relays';

  @override
  String get expertiseMatrixPersonColumn => 'person';

  @override
  String get expertiseMatrixEmpty =>
      'No per-tag trust to chart yet - once you trust someone under a tag, the matrix fills in.';

  @override
  String get networkMapYou => 'You';

  @override
  String get networkMapEmpty =>
      'Nobody you know yet.\nFollow people or rate their posts and the map grows from what this node actually holds.';

  @override
  String networkMapLoadFailed(Object error) {
    return 'Could not load the network map: $error';
  }

  @override
  String get networkMapLoadTimedOut =>
      'The network map took too long to answer. Pull down to retry.';

  @override
  String networkMapPeopleCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count people',
      one: '1 person',
    );
    return '$_temp0';
  }

  @override
  String get networkMapFilterTooltip => 'Filter the map';

  @override
  String get networkMapFilterTitle => 'Filter map';

  @override
  String get networkMapSearchHint => 'Search people or public keys';

  @override
  String get networkMapFilterTrust => 'Minimum trust';

  @override
  String get networkMapFilterUntrusted => 'Show people with no trust set';

  @override
  String get networkMapFilterAgreement => 'Minimum agreement';

  @override
  String get networkMapFilterUnrated => 'Show people never rated';

  @override
  String get networkMapFilterTags => 'Tags';

  @override
  String get networkMapFilterRelationship => 'Relationship';

  @override
  String get networkMapFilterFollowed => 'Only people I follow';

  @override
  String get networkMapFilterFollower => 'Only people following me';

  @override
  String get networkMapFilterRelayKinds => 'Relay kinds';

  @override
  String get networkMapFilterInbox => 'Show inbox relays';

  @override
  String get networkMapFilterOutbox => 'Show outbox relays';

  @override
  String networkMapShowingCount(num shown, num total) {
    String _temp0 = intl.Intl.pluralLogic(
      shown,
      locale: localeName,
      other: '$shown people',
      one: 'one person',
      zero: 'no people',
    );
    String _temp1 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total people',
      one: '1 person',
    );
    return 'Showing $_temp0 of $_temp1';
  }

  @override
  String get networkMapFilteredEmpty =>
      'The filters hide everyone.\nLoosen them and the map comes back.';

  @override
  String get profileYou => 'you';

  @override
  String get profileExternalNode => 'external node';

  @override
  String get profileLocalNode => 'local node';

  @override
  String get profileTrustReputation => 'Trust Reputation';

  @override
  String get profileViewMyEvaluations => 'View My Evaluations';

  @override
  String get profileReputationIntroOther =>
      'Your own view: how you have rated this author\'s posts, per tag. Never an objective reputation.';

  @override
  String get profileReputationIntroSelf =>
      'Your trust evaluations across different topics.';

  @override
  String get profileTrustInAuthorTitle => 'Your trust in this author';

  @override
  String get profileTrustInAuthorSubtitle =>
      'How much you trust them per tag, from your own ratings and public peers\' shared trust. No objective reputation is shown.';

  @override
  String get profileFriendsTrustTitle => 'How public peers trust you';

  @override
  String get profileFriendsTrustSubtitle =>
      'Averaged from public peers\' trust shares admitted by this node, per tag.';

  @override
  String get profileEvaluationsLoadFailed => 'Could not load evaluations';

  @override
  String get profileNoEvaluations => 'No evaluations yet';

  @override
  String get profileNoEvaluationsHint =>
      'Rate posts using the Trust Compass and your history shows up here.';

  @override
  String get profileNoContent => '(no content)';

  @override
  String profilePostsInTag(String tag) {
    return 'posts in #$tag';
  }

  @override
  String get profileClearFilter => 'clear';

  @override
  String get profilePostsSearchHint => 'Search these posts';

  @override
  String profileNoPostsInTag(String tag) {
    return '— no posts in #$tag yet —';
  }

  @override
  String get profileNoPostsYet => '— no posts yet —';

  @override
  String get profileNoPostsFromNode => '— no posts from this node yet —';

  @override
  String get networkLoadOlderPosts => 'Load older posts';

  @override
  String get networkAskingOlderPosts => 'Asking for older posts';

  @override
  String get networkShelfArrived => 'New matching posts arrived';

  @override
  String get networkAskFailed =>
      'Network request could not be started. Try again.';

  @override
  String get networkAskRetry => 'Try again';

  @override
  String get networkNoResultYet =>
      'Nothing new arrived from the network yet; try again later';

  @override
  String get networkLoadNewerReplies => 'Load newer replies';

  @override
  String get networkAskingNewerReplies => 'Asking for newer replies';

  @override
  String get networkRepliesStillRunning =>
      'The earlier network request is still running; no new request was sent';

  @override
  String get networkRepliesArrived => 'New matching replies arrived';

  @override
  String get profileMessageTooltip => 'Message';

  @override
  String profileRatingsLoadFailed(String error) {
    return 'Could not load your ratings for this author: $error';
  }

  @override
  String get profileNotRatedYet => 'You have not rated this author yet';

  @override
  String get profileNotRatedYetHint =>
      'Expertise here is your own view: rate this author\'s posts with the Trust Compass and your per-tag evaluations appear here.';

  @override
  String profileTagChipSemantics(String tag, String score, int count) {
    return '#$tag: $score out of 5, $count rated by you';
  }

  @override
  String get profileRestOfTags => 'rest tags';

  @override
  String profileRadarTopTags(int shown, int total) {
    String _temp0 = intl.Intl.pluralLogic(
      shown,
      locale: localeName,
      other: '$shown of $total tags charted; the cloud below lists all',
      one: '1 of $total tags charted; the cloud below lists all',
    );
    return '$_temp0';
  }

  @override
  String get profileEditorTitle => 'Edit Profile';

  @override
  String get profileEditorNicknameLabel => 'Nickname';

  @override
  String get profileEditorNicknameHint => 'The name other users see';

  @override
  String get profileEditorAvatarLabel => 'Avatar URL';

  @override
  String get profileEditorAvatarUrlHint => 'https://example.com/me.png';

  @override
  String get profileEditorAboutLabel => 'About';

  @override
  String get profileTabMedia => 'Media';

  @override
  String get profileMediaEmpty => 'No media posts held for this author.';

  @override
  String get profileEditorAboutHint =>
      'Your work, places, or what people can ask you about';

  @override
  String get profileEditorWebsiteLabel => 'Website';

  @override
  String get profileEditorWebsiteHint => 'https://your-site.example';

  @override
  String get profileEditorKind0Note =>
      'Your profile is published as a standard Nostr kind-0 event — any Nostr client will show it.';

  @override
  String get profileEditorSaved => 'Profile saved and published';

  @override
  String profileEditorLoadFailed(String error) {
    return 'Could not load current profile: $error';
  }

  @override
  String profileEditorSaveFailed(String error) {
    return 'Save failed: $error';
  }

  @override
  String get dmHomeTitle => 'chat';

  @override
  String dmListLoadFailed(String error) {
    return 'Error: $error';
  }

  @override
  String get dmNoConversations =>
      'No conversations yet.\nStart one from a profile.';

  @override
  String get dmNoMessages => 'No messages yet — say hi.';

  @override
  String get postOptionsShare => 'Send / share…';

  @override
  String get postShareSendDm => 'Send in a Hyfae message';

  @override
  String get postShareCopyLink => 'Copy post link';

  @override
  String get postShareCopyAuthor => 'Copy author npub';

  @override
  String get postShareSystem => 'Share to another app';

  @override
  String get postShareTextOnlyNotice =>
      'Text and a Nostr link; media stays in Hyfae unless you save it.';

  @override
  String get postShareCopied => 'Copied';

  @override
  String postShareSaveMedia(int index) {
    return 'Save media $index';
  }

  @override
  String get sharedPostTitle => 'Shared post';

  @override
  String get sharedPostReadOnly =>
      'You are reading public content without an account. Create an account or log in to rate, reply, and message.';

  @override
  String get sharedPostCreateAccount => 'Create account';

  @override
  String get sharedPostLogin => 'Log in';

  @override
  String get sharedPostNotFound =>
      'The relays answered, but this post was not found. It may be unavailable rather than deleted.';

  @override
  String sharedPostFetchFailed(String error) {
    return 'Fetching the shared post failed: $error';
  }

  @override
  String get dmSharedPost => 'Shared a post';

  @override
  String composeMediaMirrorsLabel(int index) {
    return 'Direct-file mirrors for media $index (optional)';
  }

  @override
  String get composeMediaMirrorsHint =>
      'https://my.site/art.jpg, https://mirror.example/art.jpg';

  @override
  String get composeMediaMirrorsInvalid =>
      'Use at most four valid http(s) direct-file mirror URLs per attachment.';

  @override
  String get dmRemoveAttachment => 'Remove attached post';

  @override
  String get dmInvalidReference => 'This attached post reference is invalid.';

  @override
  String get dmMessageHint => 'Message...';

  @override
  String dmSendFailed(String error) {
    return 'Message not sent: $error';
  }

  @override
  String commentPostFailed(String error) {
    return 'Comment not posted: $error';
  }

  @override
  String get searchTitle => 'Search';

  @override
  String get searchFieldHint => 'People, posts, tags, articles...';

  @override
  String get searchScopePeople => 'People';

  @override
  String get searchScopePosts => 'Content';

  @override
  String get searchScopeTags => 'Tags';

  @override
  String get searchScopeArticles => 'Articles';

  @override
  String searchFailed(String error) {
    return 'Search failed: $error';
  }

  @override
  String get searchEmptyHint =>
      'Search people, posts, tags and articles you hold.';

  @override
  String get searchNothingFound => 'Nothing found in your held data.';

  @override
  String get searchAskNetwork => 'Ask the network';

  @override
  String get searchAskingPeers =>
      'Request sent to reachable peers. Answers may arrive later; refresh local results to check.';

  @override
  String get searchNetworkRefresh => 'Refresh local results';

  @override
  String get networkAskConsentTitle => 'Send this public request?';

  @override
  String get networkAskConsentBody =>
      'Peers can see the request, including its search text, author, tag, or event identifier. Only peers holding a match can answer, and answers are not guaranteed.';

  @override
  String get networkAskConsentYes => 'Yes';

  @override
  String get networkAskConsentNo => 'No';

  @override
  String searchHeldPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count held posts',
      one: '1 held post',
    );
    return '$_temp0';
  }

  @override
  String searchArticleBy(String author) {
    return 'by $author';
  }

  @override
  String get searchFollowing => 'Following';

  @override
  String searchFollowFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String get bazaarTitle => 'Mycelial Bazaar';

  @override
  String get bazaarTabAvailable => 'Available';

  @override
  String get bazaarTabNeeded => 'Needed';

  @override
  String bazaarLoadFailed(String error) {
    return 'Failed to load mycelial network: \n$error';
  }

  @override
  String get bazaarListingToolUnavailable =>
      'Listing tool FFI skeleton not attached yet.';

  @override
  String get bazaarAddResource => 'Add Resource';

  @override
  String get bazaarQuietHere => 'The mycelial network is quiet here.';

  @override
  String bazaarTrustBadge(int percent) {
    return '$percent% trust';
  }

  @override
  String bazaarOwner(String owner) {
    return 'Owner: $owner';
  }

  @override
  String get notificationsTitle => 'Notifications';

  @override
  String get eventsTitle => 'Events';

  @override
  String get drawerEvents => 'Events';

  @override
  String get eventsPlaceHint => 'City or area, e.g. Prague';

  @override
  String get eventsApplyPlace => 'Show events in this area';

  @override
  String get eventsEmpty => 'No upcoming events held here yet.';

  @override
  String get eventFromNetwork => 'From your trusted network';

  @override
  String get eventFriendsAttending => 'Friends are attending';

  @override
  String get eventFriendBoosted => 'Boosted by someone you follow';

  @override
  String get eventsUseMyLocation => 'Use my location';

  @override
  String get eventsChooseLocation => 'Choose on map';

  @override
  String get eventsRadiusLabel => 'Proximity radius';

  @override
  String eventsRadiusKm(int km) {
    return 'Within $km km';
  }

  @override
  String eventsDistance(Object distance) {
    return '$distance away';
  }

  @override
  String get eventsCreateProximityAlert => 'Create proximity alert';

  @override
  String get eventsProximityAlerts => 'Proximity alerts';

  @override
  String get eventsNoProximityAlerts =>
      'No proximity alerts yet. Create one from an event location filter.';

  @override
  String get eventsAlertNameLabel => 'Alert name (optional)';

  @override
  String get eventsAlertLocationRequired => 'Choose a location first.';

  @override
  String get notificationsEventNearby => 'New event near your alert';

  @override
  String get eventsAttendingLabel => 'attending';

  @override
  String get eventsTentativeLabel => 'tentative';

  @override
  String get eventsJoin => 'Join';

  @override
  String get eventsInterested => 'Interested';

  @override
  String get eventsJoined => 'Joined';

  @override
  String get eventDetailsTitle => 'Event details';

  @override
  String get eventCreateTitle => 'Create event';

  @override
  String get eventCreated => 'Event created';

  @override
  String get eventTitleLabel => 'Title';

  @override
  String get eventDescriptionLabel => 'Description';

  @override
  String get eventLocationLabel => 'Venue or meeting link';

  @override
  String get eventPlaceTagLabel => 'City or area tag';

  @override
  String get eventTagsLabel => 'Topics (comma separated)';

  @override
  String get eventStart => 'Starts';

  @override
  String get eventEnd => 'Ends';

  @override
  String get eventClearEnd => 'No end time';

  @override
  String get eventPublish => 'Publish event';

  @override
  String get eventRequiredFields => 'Title and place tag are required';

  @override
  String get eventEndBeforeStart => 'End must be later than start';

  @override
  String get eventUseGps => 'Use current location';

  @override
  String get eventChooseMap => 'Choose on map';

  @override
  String get eventApproximate => 'Approximate area';

  @override
  String get eventPrecise => 'Precise venue';

  @override
  String geohashLabel(String geohash) {
    return 'Geohash: $geohash';
  }

  @override
  String eventGeohashPrecision(String geohash, String precision) {
    return 'Geohash: $geohash ($precision)';
  }

  @override
  String get eventConfirmLocation => 'Use this location';

  @override
  String get eventLocationFailed =>
      'Could not read your location. Choose a point on the map or enter the area manually.';

  @override
  String get composeMentionEvent => 'Mention event';

  @override
  String get composePlaceRequired => 'Enter a city or area for this post';

  @override
  String get eventEditTitle => 'Edit event';

  @override
  String get eventSave => 'Save event';

  @override
  String get eventOrganizing => 'Organizing';

  @override
  String get agendaEmpty => 'No own or joined events yet.';

  @override
  String get postsMapTitle => 'Post map';

  @override
  String get postsMapEmpty => 'No geolocated posts held here yet.';

  @override
  String get eventsMapEmpty => 'No mappable events held here yet.';

  @override
  String get eventsDiscover => 'Discover';

  @override
  String get eventsAgenda => 'Agenda';

  @override
  String get eventsCalendar => 'Calendar';

  @override
  String get eventsPreviousMonth => 'Previous month';

  @override
  String get eventsNextMonth => 'Next month';

  @override
  String get eventsToday => 'Today';

  @override
  String get eventsMap => 'Map';

  @override
  String get eventsAttendees => 'Attendees';

  @override
  String get eventsNoAttendees => 'No accepted or tentative attendees yet.';

  @override
  String get eventDeleteTitle => 'Delete event';

  @override
  String eventDeleteConfirm(String title) {
    return 'Delete “$title”? This cannot be undone on this device.';
  }

  @override
  String get notificationsEventAccepted => 'Someone joined your event';

  @override
  String get notificationsEventTentative =>
      'Someone is interested in your event';

  @override
  String get notificationsEventDeclined => 'Someone declined your event';

  @override
  String get notificationsActiveThreads => 'Active discussions';

  @override
  String get notificationsActiveThreadsScope =>
      'Watched posts with comments in the last 7 days';

  @override
  String get notificationsReplyToYourComment => 'Reply to your comment';

  @override
  String get notificationsPostQuoted => 'Your post was quoted';

  @override
  String get notificationsPostReposted => 'Your post was reposted';

  @override
  String get notificationsBellTooltip => 'notifications';

  @override
  String get notificationsMarkAllRead => 'mark all read';

  @override
  String get notificationsEmpty =>
      'nothing yet — notifications for what your node ingests appear here';

  @override
  String get notificationsFollowReceived => 'followed you';

  @override
  String get flaggerRosterTitle => 'Flagging influence';

  @override
  String get flaggerRosterSubtitle =>
      'Choose whose labels can affect what you see';

  @override
  String get flaggerRosterEmpty =>
      'No flags from other people are held on this device.';

  @override
  String flaggerTrustOverall(String trust) {
    return 'overall trust $trust';
  }

  @override
  String flaggerTrustFlagging(String trust) {
    return 'flagging standing $trust';
  }

  @override
  String get flaggerActingImpact => 'Acting on your view';

  @override
  String get flaggerManage => 'Manage';

  @override
  String get flaggerDetails => 'Details';

  @override
  String get flaggerDetailTitle => 'Flagger details';

  @override
  String get flaggerInfluenceEverywhere => 'Flagging influence everywhere';

  @override
  String flaggerInfluenceTag(String tag) {
    return 'Influence in #$tag';
  }

  @override
  String get flaggerNoScopedExclusions => 'No tag-scoped exclusions.';

  @override
  String get flaggerTagScopes => 'Tag scopes';

  @override
  String get flaggerNoFlags =>
      'This person\'s flags are not held on this device.';

  @override
  String get flaggerActingIncomplete =>
      'Some acting states could not be determined. This list may be incomplete.';

  @override
  String flaggerExclusionFailed(String error) {
    return 'Flagging influence not updated: $error';
  }

  @override
  String get flaggerKindPost => 'Post';

  @override
  String get flaggerKindPerson => 'Person';

  @override
  String get flaggerKindMedia => 'Media';

  @override
  String get flaggerVoteAgree => 'Your vote: agree';

  @override
  String get flaggerVoteDisagree => 'Your vote: disagree';

  @override
  String get flaggerVoteNone => 'Your vote: none';

  @override
  String get flaggerEffectHide => 'Hidden';

  @override
  String get flaggerEffectBlur => 'Blurred';

  @override
  String get flaggerEffectDetach => 'Detached from feeds';

  @override
  String get flaggerEffectBadge => 'Badge only';

  @override
  String get flaggerEffectExcluded => 'Excluded by your settings';

  @override
  String get flaggerEffectInert => 'No effect';

  @override
  String flaggerContributionWeight(String weight) {
    return 'contribution $weight';
  }

  @override
  String get profileTabModeration => 'Moderation';

  @override
  String get notificationFlagsSection => 'Flags';

  @override
  String get personFlagInboxEmpty => 'No person flags on this device.';

  @override
  String get personFlagYourVoteAgree => 'your vote: agree';

  @override
  String get personFlagYourVoteDisagree => 'your vote: disagree';

  @override
  String get personFlagInboxExcluded => 'their influence is switched off';

  @override
  String get personFlagAnchorMissing =>
      'Re-ingest this flag before voting on it.';

  @override
  String personFlagInboxActionFailed(String error) {
    return 'Flag decision not saved: $error';
  }

  @override
  String get personFlagInboxLoadFailed => 'Could not load the flag inbox.';

  @override
  String get notificationsHistorySection => 'history';

  @override
  String get notificationsFetchingSection => 'fetching';

  @override
  String notificationsFetchingTagRange(String tag) {
    return 'fetching posts tagged #$tag from the network';
  }

  @override
  String get notificationsFetchingAuthorRange =>
      'fetching an author\'s history from the network';

  @override
  String get notificationsFetchingArticleRevision =>
      'fetching a wiki article revision from the network';

  @override
  String get notificationsFetchingEvent =>
      'fetching a missing event from the network';

  @override
  String notificationsQueryingNetwork(String queryId) {
    return 'querying the network ($queryId)';
  }

  @override
  String notificationsNetworkSection(int connected, int total) {
    return 'network ($connected/$total connected)';
  }

  @override
  String get notificationsRelayOff => 'off';

  @override
  String get notificationsDmTitle => 'direct message';

  @override
  String get notificationsCommentOnYourPost => 'comment on your post';

  @override
  String get notificationsRatingOnYourPost => 'rating on your post';

  @override
  String notificationsQuality(int quality) {
    return 'quality $quality%';
  }

  @override
  String get notificationsPostMentionsYours => 'post mentions yours';

  @override
  String get notificationsPersonMentionsYou => 'person mentions you';

  @override
  String get notificationsSubscriptionPost => 'new post from a subscription';

  @override
  String get notificationsWikiMergeRequest => 'wiki merge request';

  @override
  String notificationsActionFailed(String action) {
    return '$action failed';
  }

  @override
  String notificationsActionFailedTarget(String action, String target) {
    return '$action failed — $target';
  }

  @override
  String get wotHistoryTitle => 'My Evaluations';

  @override
  String get wotHistoryLoadFailed => 'Could not load evaluations';

  @override
  String get wotHistoryEmptyHint =>
      'Rate posts using the Trust Compass\nto see your evaluation history here.';

  @override
  String get wotHistoryAgree => 'agree';

  @override
  String get wotHistoryDisagree => 'disagree';

  @override
  String get wotHistoryNeutral => 'neutral';

  @override
  String wotHistoryDaysAgo(int days) {
    String _temp0 = intl.Intl.pluralLogic(
      days,
      locale: localeName,
      other: '$days days ago',
      one: '1 day ago',
    );
    return '$_temp0';
  }

  @override
  String wotHistoryHoursAgo(int hours) {
    String _temp0 = intl.Intl.pluralLogic(
      hours,
      locale: localeName,
      other: '$hours hours ago',
      one: '1 hour ago',
    );
    return '$_temp0';
  }

  @override
  String wotHistoryMinutesAgo(int minutes) {
    String _temp0 = intl.Intl.pluralLogic(
      minutes,
      locale: localeName,
      other: '$minutes minutes ago',
      one: '1 minute ago',
    );
    return '$_temp0';
  }

  @override
  String get wotHistoryJustNow => 'just now';

  @override
  String get communityAddNoteTitle => 'Add a community note';

  @override
  String get communityUpdateNoteTitle => 'Update your community note';

  @override
  String communityOneNotePerPerson(String author) {
    return 'One note per person: this replaces your current note on $author\'s post.';
  }

  @override
  String get communityAnchoredToSpan => 'anchored to span';

  @override
  String get communityNoteHint => 'What context does this post need?';

  @override
  String get communityAddNoteButton => 'Add note';

  @override
  String get communityUpdateNoteButton => 'Update note';

  @override
  String get communityNoteAdded => 'Community note added';

  @override
  String get communityNoteUpdated => 'Community note updated';

  @override
  String communityNoteSaveFailed(String error) {
    return 'Note not saved: $error';
  }

  @override
  String communityNoteCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'community notes',
      one: 'community note',
    );
    return '$_temp0';
  }

  @override
  String get communityStaleAnchor => 'anchored text no longer in this post';

  @override
  String debugLoadError(String error) {
    return 'Error: $error';
  }

  @override
  String get feedSearchArticlesTooltip => 'Search articles';

  @override
  String get feedMenuTooltip => 'Menu';

  @override
  String get feedFilterTooltip => 'Filter feed';

  @override
  String get feedFilteredTooltip => 'Feed filtered - tap to adjust';

  @override
  String get feedComposeTooltip => 'Compose';

  @override
  String get feedEmptyAll => 'No posts yet. Tap + to post.';

  @override
  String get feedEmptyFriends =>
      'No posts from follows yet.\nFollow people to see their posts.';

  @override
  String get feedEmptyDiscovery =>
      'Nothing sampled yet.\nThe discovery ring fills as relays stream.';

  @override
  String feedEmptyTag(String tag) {
    return 'No posts in #$tag yet.\nBe the first to post here.';
  }

  @override
  String feedBlockTagTitle(String tag) {
    return 'Block #$tag?';
  }

  @override
  String get feedBlockTagBody =>
      'Nothing carrying a blocked tag is stored on this device. Held posts with the tag are deleted (your own survive). Unblock anytime from the tag browser - the tag starts empty again.';

  @override
  String get feedBlockTagConfirm => 'Block';

  @override
  String get feedBlockTagFailed => 'Could not block the tag - try again';

  @override
  String get feedDiscoverPeopleTitle => 'Discover people';

  @override
  String get feedDiscoverPeopleBody =>
      'Browse posts from the wider network to find people worth following.';

  @override
  String get feedRailFriends => 'Friends';

  @override
  String get feedRailDiscover => 'Discover';

  @override
  String get feedRailHome => 'Home';

  @override
  String get feedRailSubscriptions => 'Subscriptions';

  @override
  String get feedSubscribedStripTitle => 'YOUR TAGS';

  @override
  String feedSubscribedStripMore(int count) {
    return '+$count more';
  }

  @override
  String get feedSubscribedStripEmpty =>
      'Subscribe to tags and they surface here, busiest first.';

  @override
  String feedEmptyAggregate(String name) {
    return 'Nothing here yet - posts carrying any of the $name tags will gather here.';
  }

  @override
  String get tagBrowserTitle => 'Browse tags';

  @override
  String get tagBrowserSearchHint => 'Search tags...';

  @override
  String tagBrowserDiscoveryFailed(String error) {
    return 'Tag discovery failed: $error';
  }

  @override
  String tagBrowserPinTag(String tag) {
    return 'Pin #$tag';
  }

  @override
  String tagBrowserPostCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '1 post',
    );
    return '$_temp0';
  }

  @override
  String get subscriptionsTitle => 'Subscriptions';

  @override
  String get subscriptionsTagsHeader => 'Tags you follow';

  @override
  String get subscriptionsAggregatesHeader => 'Aggregates';

  @override
  String get subscriptionsEmptyHint =>
      'Nothing pinned yet. Use the + next to the feed to find and pin tags.';

  @override
  String subscriptionsPostCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '$count post',
    );
    return '$_temp0';
  }

  @override
  String get subscriptionsOpenTag => 'Open';

  @override
  String get subscriptionsUnpin => 'Unpin';

  @override
  String get subscriptionsBlock => 'Block';

  @override
  String get subscriptionsTagSettingsTooltip => 'Tag settings';

  @override
  String get subscriptionsNewAggregate => 'New aggregate';

  @override
  String get subscriptionsBrowseTags => 'Browse tags';

  @override
  String get subscriptionsEditAggregate => 'Edit aggregate';

  @override
  String get subscriptionsDeleteAggregate => 'Delete aggregate';

  @override
  String get subscriptionsAggregateNameHint => 'Name (e.g. tech)';

  @override
  String get subscriptionsAddTagHint => 'Add tag…';

  @override
  String get subscriptionsInvalidTag => 'Not a valid tag';

  @override
  String get subscriptionsSave => 'Save';

  @override
  String get subscriptionsCancel => 'Cancel';

  @override
  String subscriptionsBlockConfirmTitle(Object tag) {
    return 'Block #$tag?';
  }

  @override
  String get subscriptionsBlockConfirmBody =>
      'Blocking a tag removes its content from this device and stops it from being stored. This cannot be undone from the feed — only from the tag browser.';

  @override
  String get tagBrowserJoin => 'Join';

  @override
  String get tagBrowserGoTo => 'Go to';

  @override
  String get tagBrowserLeave => 'Leave';

  @override
  String get tagBrowserBlockedHeader => 'Blocked';

  @override
  String get tagBrowserBlockedSubtitle =>
      'Blocked - nothing carrying it is stored';

  @override
  String get tagBrowserUnblock => 'Unblock';

  @override
  String tagBrowserRoutedViaTrustedSignals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'routed via $count trusted signals',
      one: 'routed via 1 trusted signal',
    );
    return '$_temp0';
  }

  @override
  String tagBrowserSignalers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count signalers',
      one: '1 signaler',
    );
    return '$_temp0';
  }

  @override
  String get threadTitle => 'Thread';

  @override
  String get threadReplySent => 'Reply sent';

  @override
  String threadReplyFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String threadBlockedTagTitle(String tag) {
    return 'This post is under the blocked tag #$tag';
  }

  @override
  String threadBlockedTagBody(String tag) {
    return 'You blocked #$tag. The post was never stored. Fetch it for this one look, or unblock the tag and fetch.';
  }

  @override
  String get threadFetchAnyway => 'Fetch it anyway';

  @override
  String threadUnblockTagAndFetch(String tag) {
    return 'Unblock #$tag and fetch';
  }

  @override
  String get threadTagRepairTitle => 'Tag Repair Suggestions';

  @override
  String get threadDisputeResolveValid => 'Valid repair';

  @override
  String get threadDisputeResolveInvalid => 'Wrong repair';

  @override
  String get threadDisputeResolveHint =>
      'You are the posts author: judging a repair claim costs or spares the disputers trust in this tag.';

  @override
  String get threadDisputesWord => ' disputes ';

  @override
  String get threadSuggestTagRepair => 'Suggest tag repair';

  @override
  String get threadNoReplies => 'No replies yet. Be the first!';

  @override
  String get threadAskNetwork => 'Ask network';

  @override
  String get threadAskingNetwork => 'Asking the network for replies…';

  @override
  String get commentAgreementPositive => 'agrees with parent';

  @override
  String get commentAgreementNegative => 'disagrees with parent';

  @override
  String get commentAgreementNeutral => 'neutral about parent';

  @override
  String commentReplyAgreementMean(String value) {
    return 'mean reply agreement: $value';
  }

  @override
  String get peoplePickerTitle => 'Mention someone';

  @override
  String get peoplePickerSearchHint => 'name or npub';

  @override
  String get peoplePickerFollowed => 'followed people';

  @override
  String get peoplePickerResults => 'search results';

  @override
  String get peoplePickerNoResults => 'No known people match';

  @override
  String peoplePickerSearchFailed(String error) {
    return 'Search failed: $error';
  }

  @override
  String get threadRateThisPost => 'Rate this post';

  @override
  String threadReplyingTo(String name) {
    return 'Replying to @$name';
  }

  @override
  String get threadReplyHint => 'Post your reply';

  @override
  String get threadReplyButton => 'Reply';

  @override
  String get composeTitle => 'compose';

  @override
  String get composeEmptyWarning => 'Write something or attach media';

  @override
  String get composeTagWarning =>
      'Add at least one tag - tags are how readers find posts';

  @override
  String composeFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String get composeContentHint => 'What\'s growing?';

  @override
  String get composeGalleryButton => 'Gallery';

  @override
  String get composeCameraButton => 'Camera';

  @override
  String get composeVideoButton => 'Video';

  @override
  String composeAttachedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count attached',
      one: '1 attached',
    );
    return '$_temp0';
  }

  @override
  String get composeTagSearchHint => 'Search or create tag...';

  @override
  String get suggestedTagsLabel => 'Suggested tags';

  @override
  String get modelDownloadTitle => 'Tag suggestions';

  @override
  String get modelDownloadBody =>
      'Download a small (~9 MB) language model once to get tag suggestions while writing posts. It stays on this device.';

  @override
  String get modelDownloadNow => 'Download now';

  @override
  String get modelDownloadSkip => 'Not now';

  @override
  String get modelDownloadFailed => 'Download failed. Try again?';

  @override
  String suggestedTagAddSemantics(String tag) {
    return 'Add suggested tag $tag';
  }

  @override
  String composeAddTag(String tag) {
    return 'Add #$tag';
  }

  @override
  String get composeAddTagsButton => 'Add tags';

  @override
  String get composeAddPlace => 'Add place';

  @override
  String get composePlaceHint => 'City, region, or place';

  @override
  String get composeMentionSet => 'Mention set';

  @override
  String get composeMentionAPost => 'Mention a post';

  @override
  String get composeMentionIdHint => 'paste the post ID to mention…';

  @override
  String get composeIntentSet => 'Intent set';

  @override
  String get composeAddIntent => 'Add intent';

  @override
  String get composeIntentCaption =>
      'Signal your intent: playful/serious, constructive/destructive';

  @override
  String get composeUploading => 'Uploading...';

  @override
  String get composeSprout => 'Sprout';

  @override
  String get debugCopiedToClipboard => 'Copied to clipboard';

  @override
  String get debugRawEventTitle => 'Raw Event';

  @override
  String get debugNoRawEventStored => '(no raw event stored for this note)';

  @override
  String get debugNostrEventSection => 'Nostr Event';

  @override
  String get debugInfoSection => 'Debug Info';

  @override
  String get debugKindLabel => 'Kind';

  @override
  String get debugAuthorLabel => 'Author';

  @override
  String get debugTagsLabel => 'Tags';

  @override
  String get debugMediaSection => 'Media';

  @override
  String get debugDimensionsLabel => 'dimensions';

  @override
  String get debugFallbackLabel => 'fallback';

  @override
  String mediaSavedTo(String path) {
    return 'Saved to $path';
  }

  @override
  String get mediaDownloadFailed => 'Download failed';

  @override
  String mediaDownloadFailedWithReason(String error) {
    return 'Download failed: $error';
  }

  @override
  String mediaPickerFailed(String error) {
    return 'Could not open the file picker: $error';
  }

  @override
  String get filterFeedTitle => 'Filter feed';

  @override
  String get filterReset => 'Reset';

  @override
  String get filterDialQuality => 'Quality';

  @override
  String get filterDialAgreement => 'Agreement';

  @override
  String get filterDialTrust => 'Trust';

  @override
  String get filterDialRecency => 'Recency';

  @override
  String get filterPresetsHeader => 'presets';

  @override
  String get filterPresetNameHint => 'Preset name…';

  @override
  String get filterSavePreset => 'save';

  @override
  String get filterDone => 'Done';

  @override
  String get filterMediaOnly => 'Media posts only';

  @override
  String get filterFeedReach => 'Feed reach';

  @override
  String get filterReachNear => 'Mostly near you';

  @override
  String get filterReachBalanced => 'Balanced near and wider';

  @override
  String get filterReachWider => 'Mostly wider network';

  @override
  String get feedSparseNear =>
      'Not enough nearby posts; wider results filled this page.';

  @override
  String get feedSparseWider =>
      'Not enough wider-network posts; nearby results filled this page.';

  @override
  String get feedSparseExplore =>
      'Few new or uncertain authors were available for this page.';

  @override
  String get filterLanguagesTitle => 'Languages you understand';

  @override
  String get filterLanguagesAddHint => 'Add language code…';

  @override
  String get filterLanguagesInvalidCode => 'Not a valid language code';

  @override
  String get filterLanguagesAdd => 'add';

  @override
  String get wikiArticleTab => 'Article';

  @override
  String get wikiDebateTab => 'Debate';

  @override
  String get wikiLineAuthorsTab => 'Line authors';

  @override
  String get wikiSelectRevisionForDebate =>
      'Select a revision to read its debate.';

  @override
  String get wikiSelectRevisionForBlame =>
      'Select a revision to inspect its line authors.';

  @override
  String wikiDebateForRevision(String revisionId) {
    return 'Ordinary comments and replies rooted at revision $revisionId';
  }

  @override
  String get wikiUnknownAuthor => 'Unknown author';

  @override
  String get wikiCommentPosted => 'Comment posted';

  @override
  String wikiCommentPostFailed(String error) {
    return 'Comment was not posted: $error';
  }

  @override
  String wikiDebateLoadFailed(String error) {
    return 'Could not load this revision\'s debate: $error';
  }

  @override
  String get wikiDebateEmpty =>
      'No comments on this revision yet. Start the debate with a top-level comment.';

  @override
  String wikiReplyingTo(String commentId) {
    return 'Replying to comment $commentId';
  }

  @override
  String get wikiCancelReply => 'Cancel reply';

  @override
  String get wikiDebateComposerHint => 'Comment on this immutable revision…';

  @override
  String get wikiReplyComposerHint => 'Write a reply…';

  @override
  String wikiBlameForRevision(String revisionId) {
    return 'Content and origin for every line in revision $revisionId';
  }

  @override
  String wikiBlameLoadFailed(String error) {
    return 'Could not load line authors: $error';
  }

  @override
  String get wikiBlamePartialHistory =>
      'Local history is incomplete. Some lines may have an earlier origin that this node cannot resolve, so this is not complete attribution.';

  @override
  String get wikiBlameEmpty =>
      'The backend returned no line attribution for this revision.';

  @override
  String get wikiBlameUnknownOrigin =>
      'Origin unknown from the locally available history.';

  @override
  String wikiBlameAttribution(String author, String revisionId) {
    return '$author introduced this line in revision $revisionId';
  }

  @override
  String get wikiBlameCompareOrigin => 'Compare with current';

  @override
  String get wikiBlameOriginNotHeld =>
      'The origin revision is not available locally for comparison.';

  @override
  String get wikiBlameCurrentOrigin =>
      'This line originated in the displayed revision.';

  @override
  String wikiBlameOriginLabel(String revisionId) {
    return 'Origin revision $revisionId';
  }

  @override
  String wikiBlameCurrentLabel(String revisionId) {
    return 'Displayed revision $revisionId';
  }

  @override
  String get wikiExactRevisionApproval =>
      'Approval applies only to this immutable revision';

  @override
  String get wikiEndorseWholeRevision => 'Endorse this revision';

  @override
  String get wikiImproveRevision => 'Improve';

  @override
  String get wikiOwnVerdictLoading => 'Loading your recorded verdict…';

  @override
  String wikiOwnVerdictLoadFailed(String error) {
    return 'Could not load your recorded verdict: $error';
  }

  @override
  String get wikiOwnVerdictNone =>
      'You have no recorded verdict on this immutable revision. Doing nothing records nothing.';

  @override
  String wikiOwnWholeVerdict(String verdict) {
    return 'Your recorded whole-revision verdict: $verdict';
  }

  @override
  String wikiOwnRangeVerdict(String verdict, int startLine, int endLine) {
    return 'Your recorded verdict on lines $startLine–$endLine: $verdict';
  }

  @override
  String get wikiEndorseSelectedPassage => 'Endorse this exact passage?';

  @override
  String wikiEndorseLineScope(int startLine, int endLine) {
    return 'Inclusive lines $startLine–$endLine in the immutable revision below';
  }

  @override
  String get wikiConfirmPassageEndorsement => 'Endorse selected lines';

  @override
  String get wikiPassageEndorsed => 'Passage endorsement submitted';

  @override
  String get wikiSelectionUnavailable =>
      'The selected text could not be mapped to lines in this immutable revision. No endorsement was sent.';

  @override
  String get wikiRevisionHistoryTooltip => 'Revision history';

  @override
  String get wikiLocalGraphTooltip => 'Local graph';

  @override
  String get wikiSaveToLibraryTooltip => 'Save to library';

  @override
  String get wikiSavedToLibrary => 'Saved to your library';

  @override
  String wikiSaveFailed(String error) {
    return 'Failed to save: $error';
  }

  @override
  String get wikiMergeRequestsTooltip => 'Merge requests';

  @override
  String get wikiEditArticleTooltip => 'Edit article';

  @override
  String wikiLoadFailed(String error) {
    return 'Failed to load: $error';
  }

  @override
  String wikiAuthorCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count authors',
      one: '1 author',
    );
    return '$_temp0';
  }

  @override
  String wikiRevisionCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count revisions',
      one: '1 revision',
    );
    return '$_temp0';
  }

  @override
  String get wikiNoRevisionsYet =>
      'No revisions yet. Be the first to write this article.';

  @override
  String get wikiTryAgainReachable => 'Try again once the node is reachable.';

  @override
  String get wikiSubjectiveView => 'subjective view';

  @override
  String get wikiNoRevisionSelected => 'no revision selected';

  @override
  String wikiEndorsedBy(int endorseCount, int debunkCount, String revisionId) {
    return 'endorsed by $endorseCount · debunked by $debunkCount · viewing revision $revisionId';
  }

  @override
  String wikiSwitchVersionFailed(String error) {
    return 'Failed to switch version: $error';
  }

  @override
  String wikiNowShowingVersion(String author) {
    return 'Now showing $author\'s version';
  }

  @override
  String get wikiYourCurrentVersion => 'your current version';

  @override
  String get wikiSelectionMenuEndorse => 'endorse selected lines';

  @override
  String get wikiSelectionMenuSuggestFix => 'Improve';

  @override
  String get wikiVerdictEndorse => 'endorse';

  @override
  String get wikiVerdictDebunk => 'debunk';

  @override
  String get wikiRevisionEndorsed => 'Revision endorsement submitted';

  @override
  String get wikiRevisionDebunked => 'revision debunk';

  @override
  String wikiVerdictFailed(String error) {
    return 'Failed: $error';
  }

  @override
  String wikiTagSearchFailed(String error) {
    return 'Search failed: $error';
  }

  @override
  String wikiNoLocalArticleForTag(String dTag) {
    return 'No local article for \"$dTag\" yet.';
  }

  @override
  String get wikiTagsHint => 'Add tag';

  @override
  String wikiTagFeedEmpty(String tag) {
    return 'No local articles tagged \"$tag\" yet.';
  }

  @override
  String wikiTagFeedFailed(String error) {
    return 'Tag feed failed: $error';
  }

  @override
  String wikiByAuthor(String name) {
    return 'by $name';
  }

  @override
  String get wikiEditArticleTitle => 'Edit article';

  @override
  String wikiProposalFailed(String error) {
    return 'Published, but the merge proposal failed: $error';
  }

  @override
  String wikiPublishFailed(String error) {
    return 'Failed to publish: $error';
  }

  @override
  String wikiPendingVersionsFromNetwork(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count pending versions from your network',
      one: '1 pending version from your network',
    );
    return '$_temp0';
  }

  @override
  String wikiPendingCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count pending',
      one: '1 pending',
    );
    return '$_temp0';
  }

  @override
  String get wikiArticleTitleHint => 'Article title';

  @override
  String wikiContributorsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count contributors',
      one: '1 contributor',
    );
    return '$_temp0';
  }

  @override
  String wikiBoundToPost(String postId) {
    return 'Bound to post: $postId';
  }

  @override
  String get wikiSourcePost => 'Source post';

  @override
  String get wikiAlsoProposeToAuthor =>
      'Also propose this as an update to the original author';

  @override
  String get wikiAttachBackToPost => 'Attach as my context on the post';

  @override
  String get wikiAttachBackToPostReplacing =>
      'Attach as my context on the post (replaces my previous one)';

  @override
  String wikiAttachBackFailed(String error) {
    return 'Published, but attaching it back to the post failed: $error';
  }

  @override
  String get wikiEditMode => 'Edit';

  @override
  String get wikiPreviewMode => 'Preview';

  @override
  String wikiToolbarHeading(int level) {
    return 'Heading $level';
  }

  @override
  String get wikiToolbarBold => 'Bold';

  @override
  String get wikiToolbarItalic => 'Italic';

  @override
  String get wikiToolbarLink => 'Link';

  @override
  String get wikiToolbarBulletList => 'Bullet list';

  @override
  String get wikiToolbarBlockquote => 'Blockquote';

  @override
  String get wikiToolbarCode => 'Code';

  @override
  String get wikiPreviewEmpty => '(no content yet)';

  @override
  String get wikiMarkdownHint => 'Markdown content…\n\nTip: use # for sections';

  @override
  String get wikiPublishAndPropose => 'Publish & propose to author';

  @override
  String get wikiPublishFork => 'Publish fork';

  @override
  String get wikiPublishArticle => 'Publish article';

  @override
  String get wikiSaveEdit => 'Save edit';

  @override
  String get wikiNewArticle => 'New article';

  @override
  String get wikiCreate => 'Create';

  @override
  String get wikiHomeTitle => 'wiki';

  @override
  String get wikiTabDiscover => 'Discover';

  @override
  String get wikiTabMyArticles => 'My Articles';

  @override
  String get wikiTabSaved => 'Saved';

  @override
  String get wikiSearchArticlesHint => 'Search articles';

  @override
  String get wikiDiscoverEmpty =>
      'No articles yet.\nPublish one with the + button.';

  @override
  String get wikiLibraryEmptyAuthored =>
      'You haven\'t written any articles yet.';

  @override
  String get wikiLibraryEmptySaved =>
      'Save an article to build your reading library.';

  @override
  String wikiRemoveFromLibraryFailed(String error) {
    return 'Failed to remove from library: $error';
  }

  @override
  String get wikiRemoveFromLibrary => 'Remove from library';

  @override
  String get wikiNetworkAccuracy => 'network accuracy';

  @override
  String get wikiUnrated => 'unrated';

  @override
  String wikiRevisionsFor(int count, String dTag) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count revisions for $dTag',
      one: '1 revision for $dTag',
    );
    return '$_temp0';
  }

  @override
  String wikiDagLoadFailed(String error) {
    return 'Failed to load the revision graph: $error';
  }

  @override
  String get wikiNoRevisionsYetShort => 'No revisions yet.';

  @override
  String get wikiDagLegendTrust => '● trust (green/amber/red)';

  @override
  String get wikiDagLegendSize => 'Node size = net endorsements';

  @override
  String get wikiDagLegendDebunked => '◯ red ring = debunked';

  @override
  String get wikiCompareWithAnyRevision => 'Compare with any revision';

  @override
  String get wikiUseThisVersion => 'Use this version';

  @override
  String get wikiForkFromHere => 'Fork from here';

  @override
  String wikiCurrentLabel(String author) {
    return '$author (current)';
  }

  @override
  String wikiAgreement(int percent, int n) {
    return 'agreement $percent% (n $n)';
  }

  @override
  String get wikiCurrentTrailing => 'current';

  @override
  String get wikiFetchGhostNode => 'Fetch';

  @override
  String get wikiCompareRevisionsTitle => 'Compare revisions';

  @override
  String wikiDiffCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count diffs',
      one: '1 diff',
    );
    return '$_temp0';
  }

  @override
  String get wikiUseThisResolution => 'Use this resolution';

  @override
  String wikiDiffKeepLabel(String label) {
    return 'Keep $label';
  }

  @override
  String wikiDiffTakeLabel(String label) {
    return 'Take $label';
  }

  @override
  String get wikiDiffKeepBoth => 'Keep both';

  @override
  String get wikiLocalGraphTitle => 'Local graph';

  @override
  String get wikiGraphNoLinksYet =>
      'No links yet - use [[Article Title]] in the body to connect articles.';

  @override
  String get wikiMergeRequestsTitle => 'Merge requests';

  @override
  String get wikiMergeTabIncoming => 'Incoming';

  @override
  String get wikiMergeTabOutgoing => 'Outgoing';

  @override
  String get wikiMergeEmptyIncoming =>
      'No one has proposed an update to this article yet.';

  @override
  String get wikiMergeEmptyOutgoing =>
      'You haven\'t proposed any updates to this article.';

  @override
  String wikiProposedBy(String name) {
    return 'Proposed by $name';
  }

  @override
  String wikiProposedTo(String name) {
    return 'Proposed to $name';
  }

  @override
  String wikiRespondFailed(String error) {
    return 'Failed to respond: $error';
  }

  @override
  String get wikiProposedUpdateTitle => 'Proposed update';

  @override
  String get wikiMergeDiffOriginal => 'original';

  @override
  String get wikiMergeDiffProposed => 'proposed';

  @override
  String get wikiMergeViewDiff => 'View diff (base vs. proposed)';

  @override
  String get wikiMergeReject => 'Reject';

  @override
  String get wikiMergeAcceptAndAdopt => 'Accept & adopt';

  @override
  String wikiLinkedFrom(int count) {
    return 'Linked from ($count)';
  }

  @override
  String get wikiAlternateVersionsTitle => 'Alternate Versions';

  @override
  String get wikiAlternateVersionsIntro =>
      'The network contains multiple subjective views of this article. Use a version to make it your primary, or fork it to write your own take.';

  @override
  String get wikiNoAlternateVersions => 'No alternate versions found';

  @override
  String wikiLastUpdated(String date) {
    return 'Last updated: $date';
  }

  @override
  String get wikiCompareWithCurrent => 'Compare with current';

  @override
  String get wikiRatingScaleHarmful => '1 - Harmful';

  @override
  String get wikiRatingScaleExcellent => '5 - Excellent';

  @override
  String wikiUnanchoredNotes(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'unanchored notes ($count)',
      one: 'unanchored note (1)',
    );
    return '$_temp0';
  }

  @override
  String get composerLanguageLabel => 'Language';

  @override
  String get composeAddTranslation => 'add translation';

  @override
  String get composerLanguageUnspecified => 'Not specified';

  @override
  String postLanguageSemantics(String language) {
    return 'Written in $language';
  }

  @override
  String postLanguageDetectedSemantics(String language) {
    return 'Detected language: $language';
  }

  @override
  String get postLanguageNotSpecified => 'No language specified';

  @override
  String get postSwitchLanguage => 'Available languages';

  @override
  String postEditionsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count editions',
      one: '1 edition',
    );
    return '$_temp0';
  }

  @override
  String get postOptionsTranslate => 'Translate this post';

  @override
  String get postOptionsEdit => 'Edit';

  @override
  String get postOptionsDelete => 'Delete';

  @override
  String get postDeleteConfirmTitle => 'Delete this post?';

  @override
  String get postDeleteConfirmBody =>
      'This removes the post and the comments it holds from your device, and asks relays to forget it. This cannot be undone.';

  @override
  String get postDeleteConfirmAction => 'Delete';

  @override
  String get postDeleted => 'Post deleted';

  @override
  String get postDeleteFailed => 'Could not delete the post';

  @override
  String get postDetachContext => 'Remove my attachment';

  @override
  String get postDetachContextConfirmTitle => 'Remove my attachment?';

  @override
  String get postDetachContextConfirmBody =>
      'This removes only your connection between this post and the article. The post, the article, and other people\'s attachments remain. Relays that receive the deletion request may remove their copies too.';

  @override
  String get postDetachContextConfirmAction => 'Remove my attachment';

  @override
  String get postDetachContextPublished =>
      'Your attachment was removed and its deletion request was published.';

  @override
  String get postDetachContextLocalOnly =>
      'Your attachment was removed on this device, but the deletion request was not published.';

  @override
  String get postDetachContextFailed => 'Could not remove your attachment';

  @override
  String get postDetachContextNotDetached =>
      'No older attachment was removed. The displayed context has been refreshed.';

  @override
  String get wikiAutocompleteHeading => 'Link to an article';

  @override
  String get wikiAutocompleteEmpty =>
      'No local articles match — keep typing, or close the brackets for a title link.';

  @override
  String get checkTierPlain => 'noted';

  @override
  String get checkTierHidden => 'low support';

  @override
  String get checkVoteQuestion => 'Is this a valid check of this post?';

  @override
  String get checkVoteValid => 'Valid';

  @override
  String get checkVoteInvalid => 'Invalid';

  @override
  String get checkVoteRecordedValid =>
      'Your verdict was recorded — valid check';

  @override
  String get checkVoteRecordedInvalid =>
      'Your verdict was recorded — invalid check';

  @override
  String checkDissentersApproving(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count people who usually disagree with you back this check',
      one: 'One person who usually disagrees with you backs this check',
    );
    return '$_temp0';
  }

  @override
  String checkVoteFailed(String error) {
    return 'Could not record your verdict: $error';
  }

  @override
  String get wikiChangedSinceRead =>
      'This article changed since you last read it';

  @override
  String get wikiChangedSinceReadAction => 'See changes';

  @override
  String get wikiLastReadLabel => 'what you last read';

  @override
  String get wikiResolveBasisTrusted =>
      'current revision by trusted endorsement';

  @override
  String get wikiResolveBasisGlobal =>
      'current revision by strongest endorsement';

  @override
  String get wikiResolveBasisNewest => 'current revision is the newest';

  @override
  String get wikiResolveBasisContested =>
      'Sources you trust disagree between these two revisions';

  @override
  String get wikiMuteTooltip => 'Mute this article';

  @override
  String get wikiMuteTitle => 'Article settings';

  @override
  String get wikiMuteRevisions => 'Mute revision notifications';

  @override
  String get wikiMuteHideAttachments =>
      'Hide attachments of this article on posts';

  @override
  String wikiMuteFailed(String error) {
    return 'Could not save the setting: $error';
  }

  @override
  String get wikiDagLegendResolutions =>
      'check badge: your current; count below a node: readers honoring it';

  @override
  String wikiDagHonoredBy(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'honored by $count readers',
      one: 'honored by 1 reader',
    );
    return '$_temp0';
  }

  @override
  String wikiDagHonoredByCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count honor',
      one: '1 honors',
    );
    return '$_temp0';
  }

  @override
  String get notificationsWikiRevised => 'an article you follow was revised';

  @override
  String get notificationsProfileReady => 'the profile you asked for is ready';

  @override
  String get notificationsRepliesReady => 'new replies are ready';

  @override
  String get notificationsShelfReady => 'new Shelf posts are ready';

  @override
  String notificationsReadyQuery(String queryId) {
    return 'Request $queryId';
  }

  @override
  String notificationsSearchAnswered(String query) {
    return 'Someone is answering: $query';
  }

  @override
  String get notificationsSearchAnsweredGeneric =>
      'Someone is answering your search';

  @override
  String get compassDragHint =>
      'Drag the dot to where this post sits for you, then release to submit.';

  @override
  String get networkMapFollowing => 'Following';

  @override
  String get networkMapNotFollowed => 'Not followed';

  @override
  String networkMapFollowedVia(Object people) {
    return 'Via $people';
  }

  @override
  String get networkMapLegendFollowEdgeRow =>
      'A real direct or second-hop follow';

  @override
  String get networkMapLegendTooltip => 'What the marks mean';

  @override
  String get networkMapLegendTitle => 'Map legend';

  @override
  String get networkMapLegendYouRow => 'You — this node';

  @override
  String get networkMapLegendTrustedRow =>
      'A person you hold trust about; the tint deepens with it';

  @override
  String get networkMapLegendFollowRow => 'You follow them';

  @override
  String get networkMapLegendFollowerRow => 'They follow you';

  @override
  String get networkMapLegendInboxRow => 'Inbox relay — they read from it';

  @override
  String get networkMapLegendOutboxRow => 'Outbox relay — they write to it';

  @override
  String get networkMapLegendDisabledRow => 'A relay of yours, switched off';

  @override
  String radarAxisFriendCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count peers',
      one: '$count peer',
    );
    return '$_temp0';
  }

  @override
  String get profileAuthorActionsTooltip => 'Author actions';

  @override
  String get radarLegendNetworkTrust => 'your network';

  @override
  String get radarLegendOwnQuality => 'your ratings';

  @override
  String profileTagChipCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count rated',
      one: '$count rated',
    );
    return '$_temp0';
  }

  @override
  String get feedRailLeaveTag => 'Back to Home';

  @override
  String get feedTagSliceReading => 'Reading tag';

  @override
  String tagAskTitle(String tag) {
    return 'No posts under #$tag yet';
  }

  @override
  String tagAskRelayPlan(int count, String relay) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Checking $count relays via $relay',
      one: 'Checking 1 relay via $relay',
    );
    return '$_temp0';
  }

  @override
  String tagAskAction(String tag) {
    return 'Ask the network for #$tag';
  }

  @override
  String get tagAskSent => 'Ask sent; waiting for peers';

  @override
  String get tagAskNoResult => 'Nothing new arrived from the network yet';

  @override
  String get feedGatheringTitle => 'Gathering posts';

  @override
  String feedGatheringRelays(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Asking $count relays',
      one: 'Asking 1 relay',
    );
    return '$_temp0';
  }

  @override
  String get feedGatheringConnecting => 'Connecting to relay seeds…';

  @override
  String get peopleRecommendTitle => 'People you might follow';

  @override
  String peopleRecommendMutuals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count mutual connections',
      one: '1 mutual connection',
    );
    return '$_temp0';
  }

  @override
  String peopleRecommendTags(String tags) {
    return 'posts in $tags';
  }

  @override
  String peopleRecommendVouches(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count vouches',
      one: '1 vouch',
    );
    return '$_temp0';
  }

  @override
  String personSearchVouches(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count vouches',
      one: '1 vouch',
    );
    return '$_temp0';
  }

  @override
  String personSearchMutuals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count in your network',
      one: '1 in your network',
    );
    return '$_temp0';
  }

  @override
  String get composeSuggestTagsPrompt =>
      'Tags help the network find this post.';

  @override
  String get composeSuggestTagsAction => 'Suggest new tags?';

  @override
  String get tagRepairSuggestFromContent => 'Suggest tags from the post';

  @override
  String get feedAddTagTooltip => 'Add a tag to follow';

  @override
  String get subscriptionsAggregatesEmptyHint =>
      'None yet. An aggregate groups several tags so you can follow them together.';

  @override
  String get subscriptionsNewDot => 'Something new here since you last looked';

  @override
  String get wikiArticleLoadFailed => 'The article could not be loaded.';

  @override
  String get feedActivityCardOverline => 'Active tag';

  @override
  String feedActivityCardCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count recent posts in your network',
      one: '1 recent post in your network',
    );
    return '$_temp0';
  }

  @override
  String feedActivityCardSemanticLabel(String tag, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count recent posts',
      one: '1 recent post',
    );
    return '#$tag: $_temp0 in your network. Opens the tag.';
  }

  @override
  String get interestPickerTitle => 'What do you care about?';

  @override
  String get interestPickerBody =>
      'Pick a few tags to shape your Home feed. You can change them anytime - the list is yours to edit.';

  @override
  String get interestPickerSkip => 'Skip';

  @override
  String interestPickerSave(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Follow $count tags',
      one: 'Follow 1 tag',
    );
    return '$_temp0';
  }

  @override
  String get feedInterestPickerCardTitle => 'Shape your feed';

  @override
  String get feedInterestPickerCardBody =>
      'Pick tags you care about and your Home feed gathers them for you.';

  @override
  String get feedInterestPickerCardAction => 'Pick interests';

  @override
  String get feedEmptyHome =>
      'Nothing here yet. Posts from tags you follow will gather here.';

  @override
  String feedTuningSubscribeBody(String tag) {
    return 'You keep coming back to #$tag. Add it to Home?';
  }

  @override
  String feedTuningLessBody(String tag) {
    return 'You have rated several posts tagged #$tag low. Rank it lower in Home? Nothing gets hidden.';
  }

  @override
  String get feedTuningAddToHome => 'Add to Home';

  @override
  String get feedTuningShowLess => 'Show less';

  @override
  String get feedTuningNotNow => 'Not now';

  @override
  String get tagBrowserActiveNowHeader => 'Active now';

  @override
  String get tagBrowserActiveNowSubtitle =>
      'Recent posts among what this device holds';

  @override
  String get tagBrowserMostPostsHeader => 'Most posts';

  @override
  String get tagBrowserPickInterests => 'Pick interests';

  @override
  String get engineFailedTitle => 'Hyphae could not start';

  @override
  String get engineFailedStore =>
      'The data this node keeps on this device could not be opened. That is usually a storage folder that is full, read-only, or already holding another hyphae window.';

  @override
  String get engineFailedIdentity =>
      'hyphae could not read the key it signs as you, and it did not create a new one. Nothing was published, and the key you already have is untouched.';

  @override
  String get engineFailedEngine =>
      'The node did not finish setting itself up. That looks like a bug in this build; the details below are exactly what a report needs.';

  @override
  String get engineFailedUnknown =>
      'The engine stopped before it finished starting and gave no reason. In a build straight from a developer this is usually an engine library older than the app; rebuilding it makes room for the real reason here.';

  @override
  String get engineFailedNonDestructive =>
      'Trying again never deletes your data or your key.';

  @override
  String get engineFailedRetry => 'Try again';

  @override
  String get engineFailedRetrying => 'Starting again';

  @override
  String get engineFailedCopy => 'Copy details';

  @override
  String get engineFailedDetails => 'Technical details';

  @override
  String get engineFailedRestartHint =>
      'If it keeps failing, close the app and open it again.';

  @override
  String get engineFailedReloadHint => 'If it keeps failing, reload this page.';

  @override
  String get accountGateCreateTitle => 'Create your account';

  @override
  String get accountGateCreateBody =>
      'This device has no Hyphae account yet. Your key will live here and nowhere else, and the passphrase below is what locks it. Choose one you will still know next year, because nobody can reset it for you.';

  @override
  String get accountGatePassphraseLabel => 'Passphrase';

  @override
  String get accountGatePassphraseConfirmLabel => 'Repeat passphrase';

  @override
  String accountGatePassphraseRule(int min) {
    return '$min characters or more. It locks the key on this device; it is not a name, an email, or a passphrase you use anywhere else.';
  }

  @override
  String get accountGateActionCreate => 'Create account';

  @override
  String get accountGateActionHavePhrase => 'I have a recovery phrase instead';

  @override
  String get accountGateActionCreateInstead => 'Create a new account instead';

  @override
  String get accountGateActionHaveBackup =>
      'I have an encrypted backup instead';

  @override
  String get accountGateImportTitle => 'Open an encrypted backup';

  @override
  String get accountGateImportBody =>
      'Paste the encrypted account key you saved, with the password you chose for it. That key becomes this device\'s account, sealed under a passphrase you choose here. A backup holds the key and none of its words, so after this the device cannot show you a recovery phrase.';

  @override
  String get accountGateBackupLabel => 'Encrypted account key';

  @override
  String get accountGateBackupHelper =>
      'The text you saved, from ncryptsec1 to the end. The contents of the saved file are the same text.';

  @override
  String get accountGateBackupPasswordLabel => 'Password for the backup';

  @override
  String get accountGateBackupPasswordRule =>
      'The password chosen when the backup was made. It is not the passphrase below, which locks this device and can be changed later.';

  @override
  String get accountGateActionImport => 'Open the backup';

  @override
  String get accountGateErrorBackupMissing =>
      'Paste the encrypted key first. It starts with ncryptsec1.';

  @override
  String get accountGateErrorBackupPasswordMissing =>
      'Type the password for the backup. Without it the key cannot be opened.';

  @override
  String get accountGateErrorWrongExportPassword =>
      'That password does not open the backup. Nothing was changed; try again.';

  @override
  String get accountGateErrorBackupUnreadable =>
      'That backup cannot be read. Check that the whole key is pasted, from ncryptsec1 to the end.';

  @override
  String get accountGateUnlockTitle => 'Unlock your account';

  @override
  String get accountGateUnlockBody =>
      'Your key is on this device, sealed. Type the passphrase that opens it. The app cannot read it back, and nobody can hand you a new one.';

  @override
  String get accountGateActionUnlock => 'Unlock';

  @override
  String get accountGateNoRecovery =>
      'If the passphrase is gone, the key is gone. A recovery phrase is the way back, on a device you set up with it.';

  @override
  String get accountGateRestoreTitle => 'Restore from a recovery phrase';

  @override
  String get accountGateRestoreBody =>
      'Type the words in the order you wrote them, then choose a passphrase to seal the key with on this device.';

  @override
  String get accountGateRecoveryPhraseLabel => 'Recovery phrase';

  @override
  String get accountGateRecoveryPhraseHelper =>
      'Usually 12 words, sometimes 24, separated by spaces and in the original order.';

  @override
  String get accountGateActionRestore => 'Restore account';

  @override
  String get accountGateLegacyTitle => 'This browser holds an older key';

  @override
  String get accountGateLegacyBody =>
      'Before accounts were sealed, this app kept the key in the browser in plain text. That copy cannot be used as it is. Restore the account from its recovery phrase and seal it with a passphrase of your own.';

  @override
  String get accountGateActionUseStoredKey =>
      'Use the phrase this browser holds';

  @override
  String get accountGateErrorWrongPassphrase =>
      'That passphrase does not open this key. Nothing was changed; try again.';

  @override
  String accountGateErrorWeakPassphrase(int min) {
    return 'Use at least $min characters.';
  }

  @override
  String get accountGateErrorBadMnemonic =>
      'Those words are not a recovery phrase. Check the spelling and the order.';

  @override
  String get accountGateErrorAccountExists =>
      'This device already has an account. Unlock it instead.';

  @override
  String get accountGateErrorCorruptKey =>
      'The key stored here cannot be read. Restoring from your recovery phrase can replace it.';

  @override
  String get accountGateErrorStorage =>
      'The browser refused to store the key. Check that this site is allowed to keep data, then try again.';

  @override
  String get accountGateErrorPassphrasesDiffer =>
      'The two passphrases do not match.';

  @override
  String get accountGateWorking => 'Working';

  @override
  String get accountGateShowPassphrase => 'Show passphrase';

  @override
  String get accountGateHidePassphrase => 'Hide passphrase';

  @override
  String get accountGatePickerTitle => 'This device\'s accounts';

  @override
  String get accountGatePickerBody =>
      'Every account this device holds is listed here. Tap one to open it; the rest stay sealed.';

  @override
  String get accountGatePickerExtensionNote =>
      'Signed by your browser extension; this device holds no key.';

  @override
  String get accountGateAddAccount => 'Add an account';

  @override
  String get accountGateAddAccountHint =>
      'a new key, a recovery phrase, or an encrypted backup';

  @override
  String get accountGateBackToAccounts => 'All accounts';

  @override
  String get accountGateCreateAnotherTitle => 'Add another account';

  @override
  String get accountGateCreateAnotherBody =>
      'This account gets its own key, sealed under the passphrase below. The other accounts on this device stay exactly as they are.';

  @override
  String get accountGateActionSignWithExtension =>
      'I sign with my browser extension instead';

  @override
  String get accountGateExtensionRow =>
      'Add the account in your browser extension';

  @override
  String get accountGateErrorExtensionRefused =>
      'Your browser extension did not answer, so nothing opened. Allow the connection in the extension and try again.';

  @override
  String get accountGateDemoRow => 'Try the demo';

  @override
  String get accountGateDemoOpenNote =>
      'A scripted account for looking around: posts with checks, labels, reposts, and a trust-ordered feed. Nothing of yours is touched.';

  @override
  String get accountGateDemoSeeding =>
      'Preparing the demo account. This can take a moment.';

  @override
  String get accountGateDemoFailed =>
      'The demo account could not be prepared. None of your accounts were touched; try again in a moment.';

  @override
  String get accountGateDemoResetTitle => 'Reset the demo account?';

  @override
  String get accountGateDemoResetBody =>
      'This deletes the demo account\'s data on this device and prepares a fresh scripted copy. Your own accounts are not touched.';

  @override
  String get accountGateDemoResetAction => 'Reset';

  @override
  String get accountGateKeepSignedIn => 'Keep me signed in on this browser';

  @override
  String get accountGateKeepSignedInNote =>
      'Anyone using this browser could then open this account without asking you. Logging out ends that.';

  @override
  String get accountGateErrorResumeFailed =>
      'This browser could not open the sign-in it had saved, so it needs the passphrase again. Nothing about your account has changed.';

  @override
  String get recoveryTitle => 'Your recovery phrase';

  @override
  String get recoveryBody =>
      'These words are your account. Anyone who reads them can post as you, and if you lose them nobody can send them back.';

  @override
  String get recoveryPaperHeading => 'On paper';

  @override
  String get recoveryPaperBody =>
      'Write them down somewhere that is not this device.';

  @override
  String get recoveryKeepHeading => 'Or keep a copy you can paste back';

  @override
  String get recoverySaveKeyAction => 'Save the account key';

  @override
  String get recoveryDownloadKeyAction => 'Download the backup file';

  @override
  String get recoveryCopyKeyAction => 'Copy the encrypted key';

  @override
  String get recoveryKeyPromptTitle => 'A password for this backup';

  @override
  String get recoveryKeyPromptBody =>
      'This is the account key itself, encrypted. Whoever has it and this password can post as you, from anywhere, and nobody can undo it afterwards: not this app, not the people whose trust you carry. Do not use the passphrase you type to open this app. The backup stays valid when that one changes, and a shared password would go quietly stale on you. Hyfae cannot send this password back.';

  @override
  String get recoveryKeyPasswordField => 'Password for the backup';

  @override
  String get recoveryPromptAction => 'Keep it';

  @override
  String get recoveryPromptRepeatField => 'Type it again';

  @override
  String get recoveryVaultKept => 'Kept in this device\'s vault.';

  @override
  String get recoveryVaultRefused =>
      'This device\'s vault would not take it. Nothing was saved.';

  @override
  String get recoveryVaultUnconfirmed =>
      'The vault did not confirm that it kept that. Assume nothing was saved.';

  @override
  String get recoveryKeyDownloaded =>
      'Your browser should ask where to put the file. Look for it before you close this screen.';

  @override
  String get recoveryKeyCopied =>
      'The encrypted key is on the clipboard. Paste it wherever you keep secrets, then copy something else over it.';

  @override
  String get recoveryKeyFailed =>
      'The account key could not be made, and nothing was saved.';

  @override
  String get recoverySavePassphraseAction => 'Save the startup passphrase';

  @override
  String get recoveryPassphrasePromptTitle =>
      'The passphrase that opens this app';

  @override
  String get recoveryPassphrasePromptBody =>
      'This one unlocks the key that is already on this device. It is worth nothing on another one, so it is not a backup of your account. Type it exactly as you type it when the app asks for it. Hyfae never keeps it, so it cannot check that this is the right one.';

  @override
  String get recoveryPassphraseField => 'The passphrase you type at startup';

  @override
  String get recoveryVaultUnavailable =>
      'This device has no vault this app can write to. The paper copy is the way left, or paste the encrypted key yourself wherever you keep secrets.';

  @override
  String get recoveryDownloadRefused =>
      'The browser would not start the download. Nothing was saved.';

  @override
  String recoveryVaultKeyLabel(String account) {
    return 'Hyfae account key $account';
  }

  @override
  String recoveryVaultPassphraseLabel(String account) {
    return 'Hyfae startup passphrase $account';
  }

  @override
  String get recoveryPasskeySaveAction => 'Save the account key to a passkey';

  @override
  String get recoveryPasskeyKept =>
      'Kept in a passkey. It travels with that passkey\'s own backup, and opens on any device the passkey does.';

  @override
  String get recoveryPasskeyRefused =>
      'The passkey prompt was closed without saving. Nothing was kept.';

  @override
  String get accountGateBackupFromPasskey =>
      'Use the backup this browser\'s passkey holds';

  @override
  String get recoveryCopy => 'Copy phrase';

  @override
  String get recoveryConfirm => 'I have it saved';

  @override
  String get recoveryClipboardNote =>
      'Copying them for right now is fine. A clipboard is not a place to keep these: the next thing you copy takes their place, and anything that reads the clipboard can see them.';

  @override
  String get recoveryNotPersisted =>
      'This browser sealed the key and then would not keep it. This account exists only in this tab, so save the words above before you close it, and do not clear this site\'s data.';

  @override
  String get accountNameTitle => 'What should people call you?';

  @override
  String get accountNameBody =>
      'A name makes you easier to find than a long key. Publishing it is public, changeable later in Settings, and optional: until you set one, people see you as your npub.';

  @override
  String get accountNameActionSave => 'Publish name';

  @override
  String get accountNameActionSkip => 'Skip for now';

  @override
  String get accountTitle => 'Account';

  @override
  String get accountLoading => 'Asking this node about its key';

  @override
  String get accountStateFailed => 'This node would not describe its own key.';

  @override
  String get accountNpubLabel => 'Your npub';

  @override
  String get accountCustodyLocal =>
      'The key lives on this device, sealed behind your passphrase.';

  @override
  String get accountCustodyExtension =>
      'Your browser extension signs for you. This device holds no key, so there is no passphrase here to change and no words here to write down.';

  @override
  String get accountRecoveryRow => 'Recovery phrase';

  @override
  String get accountRecoveryRowBody =>
      'Show the words that would rebuild this account somewhere else.';

  @override
  String get accountChangeTitle => 'Change passphrase';

  @override
  String get accountChangeBody =>
      'This re-seals the key on this device. Your account stays the same, and a wrong current passphrase changes nothing.';

  @override
  String get accountChangeCurrentLabel => 'Current passphrase';

  @override
  String get accountChangeNewLabel => 'New passphrase';

  @override
  String get accountChangeRepeatLabel => 'Repeat new passphrase';

  @override
  String get accountChangeAction => 'Save new passphrase';

  @override
  String get accountChangeDone => 'The key is sealed with the new passphrase.';

  @override
  String get accountChangeFailed => 'The passphrase was not changed.';

  @override
  String get accountLogOutRow => 'Log out';

  @override
  String get accountLogOutConfirmTitle => 'Log out of this account?';

  @override
  String get accountLogOutConfirmBody =>
      'The node stops and the app goes back to the unlock screen. Your key stays on this device, sealed. Nothing is deleted, and you unlock it again the same way you do now.';

  @override
  String get accountLoggingOut => 'Closing the node';

  @override
  String get accountDeleteRow => 'Delete account';

  @override
  String get accountDeleteConfirmTitle => 'Delete account from this device?';

  @override
  String accountDeleteConfirmBody(String account) {
    return '$account will be removed from this device. Its sealed key, local database, cached media, and saved sign-in will be deleted. Published events and any key held by a browser extension are not changed. Without a recovery phrase or backup, the account cannot be restored here.';
  }

  @override
  String get accountDeleteWorking => 'Deleting account…';

  @override
  String get accountDeleteFailed =>
      'Account deletion did not complete. Check storage access and try again.';

  @override
  String threadHiddenReplies(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count replies are hidden by your moderation filters',
      one: '1 reply is hidden by your moderation filters',
    );
    return '$_temp0';
  }

  @override
  String get accountLegacyRow => 'This browser still holds an unsealed key';

  @override
  String accountLegacyRowBody(String store) {
    return 'The key in $store is older than sealed accounts and is still plain text there. This version will not sign with it, and it will not delete it: once you have your recovery phrase saved, removing that entry is yours to do.';
  }

  @override
  String get firstRunGuideTitle => 'Start with something you care about';

  @override
  String get firstRunGuideBody =>
      'Follow #movies, #science, #football or #cooking; share notes and photos; discuss posts; or organize a local event. Every post needs at least one tag so other people can find it.';

  @override
  String get firstRunGuideVisibility =>
      'Ratings and moderation shape your view, not network-wide verdicts. Public posts, follows, ratings and many flags are visible to others. Members-only circles encrypt group posts.';

  @override
  String get firstRunGuidePickTopics => 'Choose topics';

  @override
  String get firstRunGuideSharingAction => 'What is shared?';

  @override
  String get firstRunGuideDismiss => 'Not now';

  @override
  String get guideTitle => 'Using Hyfae';

  @override
  String get guideIntro =>
      'Hyfae is a Nostr client for topic-based discussion, local events and small-group conversations. Relays carry signed events; your device applies your trust, feed and moderation settings.';

  @override
  String get guideReadTitle => 'Read and discover';

  @override
  String get guideReadBody =>
      'Choose tags to fill Home, browse Discover for people outside your follows, and follow people for the Friends feed. Tags collect posts by subject; a subscription concerns content, while a follow concerns a person.';

  @override
  String get guidePostTitle => 'Post to an audience';

  @override
  String get guidePostBody =>
      'Use + to write or add photos. Every public post needs at least one tag. Choose Public for everyone, or a writable circle when you want its membership and visibility rules.';

  @override
  String get guideDiscussTitle => 'Discuss and rate';

  @override
  String get guideDiscussBody =>
      'Open a post to comment or quote it. Quality means well-made; Agreement means whether you share the position. A careful argument can be high Quality even when you disagree. Quality contributes topic-scoped trust evidence; Agreement is not turned into a group opinion.';

  @override
  String get guideEventsTitle => 'Meet and keep an agenda';

  @override
  String get guideEventsBody =>
      'Create an event, RSVP, check your Agenda, or save a proximity alert. Approximate-area location is the default; precise venue location is your explicit choice.';

  @override
  String get guideGroupsTitle => 'Circles and chat';

  @override
  String get guideGroupsBody =>
      'Local groups filter public posts without publishing a roster. Shared circles have membership; members-only circles encrypt posts and media. Chat encrypts message bodies, but metadata remains visible and direct messages are still experimental.';

  @override
  String get guideControlTitle => 'Control your own view';

  @override
  String get guideControlBody =>
      'Mute or block locally, inspect hidden content, and choose how flags affect your view. Flags and votes are moderation evidence, not network-wide deletion.';

  @override
  String get guideSharingTitle => 'What is shared?';

  @override
  String get guideSharingPublicTitle => 'Public activity';

  @override
  String get guideSharingPublicBody =>
      'Ordinary posts and comments, your public profile and follows, public ratings and trust shares, many flags and votes, and public events and RSVPs are signed public activity.';

  @override
  String get guideSharingLimitedTitle => 'Limited audiences';

  @override
  String get guideSharingLimitedBody =>
      'Members-only circle content is encrypted for members. Current members can retrieve circle history; content already downloaded cannot be revoked. Direct-message bodies are encrypted for the recipient, but their routing and timing metadata are not hidden.';

  @override
  String get guideSharingLocalTitle => 'Personal and local state';

  @override
  String get guideSharingLocalBody =>
      'Mutes, blocks, hidden-content history, local search, feed and sharing settings, and transfer observations are not public posts. Local group definitions sync only across your own devices.';

  @override
  String get guideSharingResourcesTitle => 'Storage and bandwidth';

  @override
  String get guideSharingResourcesBody =>
      'Your device may retain and serve cached event or media bytes allowed by Sharing & availability rules. Those rules control storage and bandwidth; they do not change a post\'s audience or publish your private settings.';

  @override
  String get guidePrivacyNote =>
      'Hyfae is not anonymous: relays, peers, TURN and media hosts can observe network metadata. The content database is not application-layer encrypted; use your device\'s protection for cached private history.';

  @override
  String get settingsFirstRunTitle => 'Guide to Hyfae';

  @override
  String get settingsFirstRunSubtitle =>
      'Post, follow topics, rate, join events, and understand what is shared.';

  @override
  String get settingsDiagnosticsTitle => 'Diagnostics';

  @override
  String get settingsDiagnosticsSubtitle =>
      'When something fails, it is written down here - with copy, for a report.';

  @override
  String get settingsStandingRequestsTitle => 'Network requests';

  @override
  String get settingsStandingRequestsSubtitle =>
      'What you asked the network for, and what it is still chasing on its own.';

  @override
  String get standingRequestsTitle => 'Network requests';

  @override
  String get standingRequestsIntro =>
      'This is what this device is still waiting on: content you asked the network for, and gaps the app noticed and is quietly trying to fill on its own. Relays can lose things - this is how you get them back, as long as someone else on the network still has a copy.';

  @override
  String get standingRequestsSectionUserCreated => 'You asked for this';

  @override
  String get standingRequestsSectionAutomatic => 'The app is chasing this';

  @override
  String get standingRequestsEmpty =>
      'Nothing outstanding right now - everything you have opened is up to date.';

  @override
  String get standingRequestsKindProfile => 'Profile';

  @override
  String get standingRequestsKindReplies => 'Replies';

  @override
  String get standingRequestsKindPost => 'Post';

  @override
  String get standingRequestsKindWanted => 'Missing post';

  @override
  String get standingRequestsKindSavedArticle => 'Saved article';

  @override
  String get standingRequestsCancel => 'Stop waiting';

  @override
  String get standingRequestsCancelled => 'Stopped waiting for this.';

  @override
  String get standingRequestsOutstandingTab => 'Outstanding';

  @override
  String get standingRequestsHistoryTab => 'History';

  @override
  String get standingRequestsHistoryEmpty => 'No completed requests yet.';

  @override
  String get standingRequestsRequested => 'Requested';

  @override
  String get standingRequestsSatisfied => 'Satisfied';

  @override
  String get standingRequestsSearchQueriesHeader => 'Search queries';

  @override
  String get standingRequestsSearchQueriesIntro =>
      'Searches you asked the whole network for. They stay out for a while so peers that come online later can still answer; cancelling tells the network you no longer want an answer.';

  @override
  String standingRequestsSearchResponders(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count peers answered',
      one: '1 peer answered',
      zero: 'No answers yet',
    );
    return '$_temp0';
  }

  @override
  String standingRequestsSearchGathered(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count new posts',
      one: '1 new post',
      zero: 'Nothing gathered yet',
    );
    return '$_temp0';
  }

  @override
  String get standingRequestsSearchShowGathered => 'What it gathered';

  @override
  String get standingRequestsSearchGatheredEmpty =>
      'No matching posts have arrived yet. The ask is still out - check again later.';

  @override
  String get diagnosticsTitle => 'Diagnostics';

  @override
  String get diagnosticsIntro =>
      'When something in this app fails - a request the engine never answered, a warning the engine logged, a screen that failed to draw - it is written down here. This list carries no post text and no messages, and whether it is shared with the developers is yours to decide with the switch below. If you hit a problem, copy these entries into your report: they are the fastest route to a fix.';

  @override
  String get diagnosticsEmpty => 'Nothing has failed in this session yet.';

  @override
  String get diagnosticsCopyAction => 'Copy diagnostics';

  @override
  String get diagnosticsCopiedReport =>
      'Diagnostics copied - paste them into your report.';

  @override
  String get diagnosticsReportAction => 'Report a problem';

  @override
  String get diagnosticsReportMailSubject => 'Hyfae problem report';

  @override
  String get diagnosticsKindOpError => 'The engine answered with an error';

  @override
  String get diagnosticsKindOpTimeout => 'The engine did not answer in time';

  @override
  String get diagnosticsKindOpRefused => 'The engine refused the request';

  @override
  String get diagnosticsKindOpNoData => 'The engine answered with no data';

  @override
  String get diagnosticsKindEngineLog => 'Engine warning';

  @override
  String get diagnosticsKindRenderError => 'A screen failed to draw';

  @override
  String get diagnosticsKindBootError => 'Startup failed';

  @override
  String get diagnosticsVerboseWarning =>
      'Verbose logging is on. The lines below can contain private content, so do not share this screen. The copied report does not include them.';

  @override
  String diagnosticsVerboseTitle(int count) {
    return 'Verbose engine lines (newest $count)';
  }

  @override
  String get errorRenderTitle => 'This screen failed to draw';

  @override
  String get errorRenderBody =>
      'The rest of the app keeps working. The failure was written to Settings - Diagnostics.';

  @override
  String get diagnosticsShareTitle => 'Share diagnostics with the developers';

  @override
  String get diagnosticsShareOnNote =>
      'On - entries go out in batches about once a minute.';

  @override
  String get diagnosticsShareOffNote =>
      'Off - no telemetry is sent or queued. The local diagnostics below stay on this device.';

  @override
  String diagnosticsSharePending(int pending) {
    return '$pending events are stored on this device; no successful upload yet.';
  }

  @override
  String diagnosticsShareHealthy(String time, int pending) {
    return 'Last upload succeeded $time; $pending events are stored on this device.';
  }

  @override
  String diagnosticsShareRetry(int pending, String time) {
    return 'Collector unavailable. $pending events are stored on this device; next retry $time.';
  }

  @override
  String diagnosticsShareRejected(int count) {
    return 'The last accepted batch had $count rejected lines.';
  }

  @override
  String get diagnosticsCollectTitle => 'What sharing includes';

  @override
  String get diagnosticsWhatWeCollect =>
      'Which screens you opened, operation outcomes and latency, page sizes, capped engine error lines, a random per-install identifier, pseudonymous graph structure, and relay health: public relay hostnames (IP literals and Nostr-identity hostnames become categories), connection state, latency, last-response/publish times, and classified error reasons. The named first-cohort view also includes your display name, pubkey, follows, post, comment, repost, and calendar-event text and IDs, repost targets, calendar title/time/location, tags, and relay provenance. Never: searches, DM text, or private keys.';

  @override
  String get diagnosticsStudyTitle => 'Help the study';

  @override
  String get diagnosticsStudyIntro =>
      'You took part in the Hyfae study. Answer a few questions about your experience - it opens in your browser and connects to the telemetry of this install by its random identifier only.';

  @override
  String get diagnosticsStudyOpen => 'Open the survey';

  @override
  String get accountCompromisedRow => 'My account is compromised';

  @override
  String get accountCompromisedRowBody =>
      'Signs a notice that this account\'s key was copied. Nothing here takes it back afterwards.';

  @override
  String get accountCompromisedConfirmTitle =>
      'Say this account was taken over?';

  @override
  String get accountCompromisedConfirmBody =>
      'You are signing a notice with this account\'s own key, saying the key was copied. Three things it does not do: it does not take back anything already delivered, it does not stop this key from working, and other apps do not read it, so only people running Hyfae will see it. It cannot be un-signed, because whoever holds your key could un-sign it too. What clears it is a new account that the people who know you can recognise.';

  @override
  String get accountCompromisedConfirmAction => 'Sign the notice';

  @override
  String get accountCompromisedSent =>
      'Signed and handed to your relays. People running Hyfae who trust that key will see the warning.';

  @override
  String get accountCompromisedStoredNotPublished =>
      'Signed and kept on this device, but no relay took it. Until one does, nobody else can see it. Try again where you have a network.';

  @override
  String get accountCompromisedLive =>
      'You have said this account\'s key was copied. The account stays readable, and everything it posted is still there. If you moved to a new account, sign that from the row below.';

  @override
  String get accountContinueOldRow => 'This account continues an older one';

  @override
  String get accountContinueOldRowBody =>
      'Signs a public notice that this key belongs to the same person as an older account, so the people who knew that one can find you.';

  @override
  String get accountContinueOldField =>
      'The npub of the account this one continues';

  @override
  String get accountContinueOldAction => 'Sign the claim';

  @override
  String get accountContinueOldConfirmTitle =>
      'Say these two accounts are you?';

  @override
  String get accountContinueOldConfirmBody =>
      'This is a public signature from this account and it cannot be deleted: anyone who ever sees it can read that these two accounts are yours. It does not win back a taken-over account. It says where you went next, and the people who knew you decide whether to follow.';

  @override
  String get accountContinueOldSent =>
      'Signed. Anyone holding this notice will see your old profile point here.';

  @override
  String get accountMigrationFailed => 'Nothing was signed.';

  @override
  String get accountBadNpub =>
      'That is not an npub. Copy it from the old account\'s own profile page.';

  @override
  String get profileHyfaeNode => 'hyfae node';

  @override
  String get profileCompromisedTitle => 'This account says its key was copied';

  @override
  String get profileCompromisedBody =>
      'You see this because this device holds a notice signed by that key itself. The profile stays readable on purpose: a blank page cannot tell you the difference between a warning and an outage. Nothing already posted here is taken back, and other apps do not read this notice.';

  @override
  String get profileCompromisedFeedNote =>
      'Its posts are left out of your feed. This page stays open so you can still reach whoever is behind it.';

  @override
  String get profileMigrationFrom => 'Says it continues another account';

  @override
  String get profileMigrationTo => 'Says it moved on to another account';

  @override
  String profileMigrationPair(String oldAccount, String newAccount) {
    return 'From $oldAccount to $newAccount';
  }

  @override
  String get profileMigrationUnclaimed =>
      'Nothing from the new account was signed for this. It is a claim somebody else published.';

  @override
  String get profileMigrationOldKeySilent =>
      'The older account has not confirmed this, and nothing it signed would count here anyway: a key cannot vouch for its own successor.';

  @override
  String get profileMigrationFlight =>
      'The account it says it continues has reported its key copied.';

  @override
  String profileVouchFailed(String error) {
    return 'Nothing was signed: $error';
  }

  @override
  String profileMigrationTally(int trusted, int total) {
    String _temp0 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total people',
      one: '$total person',
    );
    return 'You trust $trusted of the $_temp0 who signed for it.';
  }

  @override
  String get profileMigrationNone => 'Nobody else has signed for it yet.';

  @override
  String get profileVouchAction => 'I know this person';

  @override
  String get profileVouchConfirmTitle => 'Say you know this account?';

  @override
  String get profileVouchConfirmBody =>
      'This signs a public notice with your own key, saying you recognise this account as the same person as the older one. It cannot be deleted, and anyone who ever sees it can read it. You are not deciding anything for anyone else: it carries weight only for the people who trust you.';

  @override
  String get profileVouchSent =>
      'Signed. Only the people who trust you will count it, and they will see it as your signature.';

  @override
  String get diagnosticsNetworkTitle => 'Network';

  @override
  String get diagnosticsNetworkIntro =>
      'What this node reads, serves and holds right now. Not a health score - a state reading you can copy to a friend.';

  @override
  String get diagnosticsNetworkCopyAction => 'Copy network state';

  @override
  String get diagnosticsNetworkCopied =>
      'Network state copied to the clipboard.';

  @override
  String get diagnosticsNetworkReading => 'Reading';

  @override
  String get diagnosticsNetworkNoRelays => 'No relays known yet.';

  @override
  String diagnosticsNetworkPending(int wanted, int fetching) {
    String _temp0 = intl.Intl.pluralLogic(
      wanted,
      locale: localeName,
      other: '$wanted wanted events',
      one: '1 wanted event',
    );
    String _temp1 = intl.Intl.pluralLogic(
      fetching,
      locale: localeName,
      other: '$fetching fetches',
      one: '1 fetch',
    );
    return 'Pending: $_temp0, $_temp1 in flight.';
  }

  @override
  String get diagnosticsNetworkServing => 'Serving';

  @override
  String diagnosticsNetworkCounts(int received, int answered, int served) {
    String _temp0 = intl.Intl.pluralLogic(
      received,
      locale: localeName,
      other: '$received wants received',
      one: '1 want received',
      zero: 'No wants received',
    );
    String _temp1 = intl.Intl.pluralLogic(
      answered,
      locale: localeName,
      other: '$answered answered',
      one: '1 answered',
      zero: 'nothing answered',
    );
    String _temp2 = intl.Intl.pluralLogic(
      served,
      locale: localeName,
      other: '$served items served',
      one: '1 item served',
      zero: 'nothing served',
    );
    return '$_temp0, $_temp1, $_temp2.';
  }

  @override
  String get diagnosticsNetworkDeclinedHeader => 'Declined:';

  @override
  String diagnosticsNetworkDeclinedLine(String reason, int count) {
    return '$reason: $count';
  }

  @override
  String diagnosticsNetworkWelcomeLine(int items, String pk, String end) {
    String _temp0 = intl.Intl.pluralLogic(
      items,
      locale: localeName,
      other: '$items items',
      one: '1 item',
    );
    return '$_temp0 to $pk, window ends $end';
  }

  @override
  String diagnosticsNetworkSearches(
    int nameHits,
    int nameSearches,
    int dTagHits,
    int dTagSearches,
  ) {
    return 'Searches answered: $nameHits of $nameSearches names, $dTagHits of $dTagSearches tags.';
  }

  @override
  String get diagnosticsNetworkIndex => 'Index';

  @override
  String diagnosticsNetworkDirectory(int rows, int holders) {
    String _temp0 = intl.Intl.pluralLogic(
      rows,
      locale: localeName,
      other: '$rows relays',
      one: '1 relay',
    );
    String _temp1 = intl.Intl.pluralLogic(
      holders,
      locale: localeName,
      other: '$holders lists',
      one: '1 list',
      zero: 'no lists',
    );
    return '$_temp0 in the directory from $_temp1.';
  }

  @override
  String diagnosticsNetworkOwnList(int relays, String when) {
    String _temp0 = intl.Intl.pluralLogic(
      relays,
      locale: localeName,
      other: '$relays relays',
      one: '1 relay',
    );
    return 'Own list: $_temp0, published $when.';
  }

  @override
  String get diagnosticsNetworkOwnListNone => 'Own list: not published yet.';

  @override
  String diagnosticsNetworkHeld(int authors) {
    String _temp0 = intl.Intl.pluralLogic(
      authors,
      locale: localeName,
      other: '$authors authors held',
      one: '1 author held',
      zero: 'No authors held',
    );
    return '$_temp0.';
  }

  @override
  String diagnosticsNetworkError(String err) {
    return 'Network state unavailable: $err';
  }

  @override
  String get diagnosticsNetworkStatusConnected => 'responding';

  @override
  String get diagnosticsNetworkStatusOffline => 'not responding';

  @override
  String get diagnosticsNetworkStatusDisabled => 'disabled by you';

  @override
  String get diagnosticsNetworkStatusWiped => 'relay forgot you';

  @override
  String diagnosticsNetworkSubs(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count subscriptions',
      one: '1 subscription',
      zero: 'no subscriptions',
    );
    return '$_temp0';
  }

  @override
  String diagnosticsNetworkRelayError(String err) {
    return 'last error: $err';
  }

  @override
  String get commonClose => 'Close';

  @override
  String get storageMeasurementUnavailable => 'Not measured on this platform';

  @override
  String storageMeasurementPartial(String value, int missing) {
    return '$value (partial; $missing files cannot be measured)';
  }

  @override
  String get storagePurgePreviewTitle => 'Preview local cleanup';

  @override
  String get storagePurgeLocalOnly =>
      'Removes only eligible local cache in the active account. It does not unfollow, unsubscribe, block, unalias, delete public events, or change relays.';

  @override
  String get storageIncludeSharedMedia => 'Include shared media';

  @override
  String get storageIncludeSharedMediaHint =>
      'Shared payloads referenced by more than one object are excluded unless deliberately selected.';

  @override
  String get storageDeletePinnedMedia => 'Delete selected pinned media';

  @override
  String get storageDeletePinnedMediaHint =>
      'This targeted action deletes media even though its pin protects it from automatic eviction and broad cleanup.';

  @override
  String get storagePreviewLoading => 'Preparing an exact preview…';

  @override
  String storageActionFailed(String error) {
    return 'Storage action failed: $error';
  }

  @override
  String storagePurgePart(String scope, String part) {
    return 'Scope: $scope; selected part: $part';
  }

  @override
  String storageUniqueObjects(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count unique objects selected',
      one: '$count unique object selected',
    );
    return '$_temp0';
  }

  @override
  String storageLogicalBytes(String value) {
    return 'Logical content: $value';
  }

  @override
  String storageUniqueMedia(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count unique media items selected',
      one: '$count unique media item selected',
    );
    return '$_temp0';
  }

  @override
  String storageMediaLogicalBytes(String value) {
    return 'Media payload size: $value';
  }

  @override
  String storageMultiTagEffects(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count objects carry multiple tags. Removing them affects every local tag view that contains them.',
      one:
          '$count object carries multiple tags. Removing it affects every local tag view that contains it.',
    );
    return '$_temp0';
  }

  @override
  String storageSharedEffects(int count, String bytes) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count shared media items ($bytes). Shared objects are counted once and protected references remain intact.',
      one:
          '$count shared media item ($bytes). Shared objects are counted once and protected references remain intact.',
    );
    return '$_temp0';
  }

  @override
  String storageLikelyRefetch(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count selected items are linked to active interests and are likely to be fetched again. Check subscriptions if you do not want them back.',
      one:
          '$count selected item is linked to active interests and is likely to be fetched again. Check subscriptions if you do not want it back.',
    );
    return '$_temp0';
  }

  @override
  String get storageManageSubscriptions => 'Manage tag subscriptions';

  @override
  String get storageProtectedExclusions => 'Protected exclusions';

  @override
  String storageExclusionRow(String kind, String reason, int count) {
    return '$kind: $reason: $count excluded';
  }

  @override
  String get storageRefetchNotGuaranteed =>
      'Subscriptions, backfill, or media precache may repopulate eligible data. Rediscovery and recovery of complete old history are not guaranteed.';

  @override
  String get storageNothingEligible =>
      'Nothing is eligible under this selection. Protected and shared content remains unchanged.';

  @override
  String get storagePurging => 'Removing local cache…';

  @override
  String get storageConfirmPurge => 'Remove local cache';

  @override
  String get storagePartialResult => 'Completed with partial failures';

  @override
  String get storageCompleteResult => 'Local cleanup completed';

  @override
  String storageLogicalRemoved(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count logical objects removed',
      one: '$count logical object removed',
    );
    return '$_temp0';
  }

  @override
  String storageMediaRemoved(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count unique media items removed',
      one: '$count unique media item removed',
    );
    return '$_temp0';
  }

  @override
  String storageLogicalBytesRemoved(String value) {
    return 'Logical payload removed: $value';
  }

  @override
  String storageReusablePages(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count database pages became reusable',
      one: '$count database page became reusable',
    );
    return '$_temp0';
  }

  @override
  String storageActualDiskReduction(String value) {
    return 'Measured total disk reduction: $value';
  }

  @override
  String get storageNoAutomaticCompact =>
      'Reusable pages are not physical savings. Purge never compacts automatically.';

  @override
  String storagePartialError(String scope, String code, String message) {
    return '$scope / $code: $message';
  }

  @override
  String get storageLimitsHelp =>
      'Leave a field blank to inherit or leave it unlimited. Zero is an explicit limit. New limits are previewed before cleanup.';

  @override
  String get storageInvalidLimit => 'Use whole, non-negative numbers.';

  @override
  String get storageAgeDays => 'Maximum authored age (days)';

  @override
  String get storageAgeHint => 'Uses signed/authored time, not last access.';

  @override
  String get storageUniqueItemLimit => 'Maximum unique objects';

  @override
  String get storageCountHint => 'Multi-tag objects count once per scope.';

  @override
  String get storageMediaLimitMiB => 'Evictable media cap (MiB)';

  @override
  String get storageMediaLimitHint =>
      'Applies to unpinned media only; pinned files are reported separately.';

  @override
  String get storageRemoveOverride =>
      'Remove this scoped override and inherit defaults';

  @override
  String get storageLeastRestrictive =>
      'Across explicit person/tag scopes, any admitting explicit scope retains an object. An unspecified scope does not veto another choice.';

  @override
  String get storageApplying => 'Applying limits…';

  @override
  String get storageApplyLimits => 'Apply limits and clean up';

  @override
  String get storageReviewChanges => 'Review changes';

  @override
  String storageCurrentProposed(String current, String proposed) {
    return 'Current: $current\nProposed: $proposed';
  }

  @override
  String storageSelectedUnique(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count unique objects selected for initial cleanup',
      one: '$count unique object selected for initial cleanup',
    );
    return '$_temp0';
  }

  @override
  String storageExcessItems(int count) {
    return 'Excess unique objects: $count';
  }

  @override
  String storageMediaCapChange(String current, String proposed) {
    return 'Evictable media: $current → $proposed';
  }

  @override
  String get storageMediaMeasurementUnavailable =>
      'Media usage is not currently measurable; no physical savings are inferred.';

  @override
  String storageProtectedNotDeleted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count protected items excluded',
      one: '$count protected item excluded',
    );
    return '$_temp0';
  }

  @override
  String storageControllingScope(String scope, String explicit) {
    String _temp0 = intl.Intl.selectLogic(explicit, {
      'true': 'explicit',
      'other': 'default/global',
    });
    return 'Controlling scope: $scope ($_temp0)';
  }

  @override
  String get storageInherited => 'inherited';

  @override
  String storageLimitsSummary(String days, String count, String media) {
    return 'age $days days, count $count, media $media';
  }

  @override
  String get storageLimitsApplied =>
      'Limits applied and initial cleanup finished';

  @override
  String storageMediaBytesRemoved(String value) {
    return 'Media payload removed: $value';
  }

  @override
  String get storagePhysicalSavingsNotClaimed =>
      'These logical removals do not claim measured physical disk savings.';

  @override
  String get storageCompactTitle => 'Compact database';

  @override
  String get storageCompactWarning =>
      'SQLite may temporarily need about the current database size in additional free space plus journal/WAL overhead. Keep the app open; there is no truthful portable percentage or cancellation claim.';

  @override
  String get storageCompactRunning =>
      'Compaction is running. Leaving this screen does not mean it was cancelled.';

  @override
  String storageCompactState(String state) {
    return 'Compaction state: $state';
  }

  @override
  String storageWorkingSpace(String value) {
    return 'Reported additional working-space estimate: $value';
  }

  @override
  String storageCompactProgress(String stage, String state) {
    return '$stage: $state';
  }

  @override
  String get storageCompactEqualityWarning =>
      'Logical bytes, reusable pages, and measured disk reduction are different quantities.';

  @override
  String get storageCompactStart => 'Start compaction';

  @override
  String get storageActiveAccount => 'Active account only';

  @override
  String get storagePhysicalUsage => 'Measured physical usage';

  @override
  String get storageLogicalUsage => 'Unique logical content';

  @override
  String get storageProtectedUsage =>
      'Protected content stays separate from cleanup budgets.';

  @override
  String get storageRefetchableUsage => 'Refetchable unique objects';

  @override
  String get storageMediaUsage => 'Retained media';

  @override
  String get storageOverviewIntro =>
      'Unique active-account usage. Logical payload, reusable database pages, and measured files are shown separately.';

  @override
  String get storageRefreshTooltip => 'Refresh storage inventory';

  @override
  String get storagePeople => 'People';

  @override
  String get storageTags => 'Exact tags';

  @override
  String get storageCategories => 'Categories';

  @override
  String get storageNonAdditive =>
      'Rows overlap and are non-additive. Never sum people, tag, or category rows into physical usage.';

  @override
  String storageObjectsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count unique objects',
      one: '$count unique object',
    );
    return '$_temp0';
  }

  @override
  String storageProtectedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count protected',
      one: '$count protected',
    );
    return '$_temp0';
  }

  @override
  String storageMediaCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count media items',
      one: '$count media item',
    );
    return '$_temp0';
  }

  @override
  String get storageEmptyPeople => 'No authored cached objects to attribute.';

  @override
  String get storageEmptyTags => 'No exact-tag storage to attribute.';

  @override
  String get storageEmptyCategories => 'No cached categories found.';

  @override
  String get storageGlobalLimits => 'Global media and age defaults';

  @override
  String get storagePersonDefaultLimits => 'Default person limits';

  @override
  String get storageTagDefaultLimits => 'Default exact-tag limits';

  @override
  String get storageLimits => 'Age, count, and media limits';

  @override
  String get storageEditLimits => 'Edit limits';

  @override
  String get storagePurgeDatabase => 'Clean up database content';

  @override
  String get storagePurgeMedia => 'Clean up media';

  @override
  String get storagePurgeBoth => 'Clean up database and media';

  @override
  String get storagePurgeAll => 'Clean up all refetchable cache';

  @override
  String get storageCachedMediaLink => 'Open Cached Media';

  @override
  String get storageCompactLink => 'Compact database separately';

  @override
  String storagePersonStorageTitle(String person) {
    return 'Local data: $person';
  }

  @override
  String storageTagStorageTitle(String tag) {
    return 'Storage for #$tag';
  }

  @override
  String storageCategoryStorageTitle(String category) {
    return 'Storage: $category';
  }

  @override
  String get storageScopeInherited =>
      'No explicit override. Global/default policy controls this scope.';

  @override
  String get storageScopeExplicit => 'An explicit scoped override is set.';

  @override
  String get storageOwnProtected =>
      'Your authored usage is visible but protected from generic cache cleanup.';

  @override
  String get storageProfileLocalData => 'Local data';

  @override
  String get storageProfileLocalDataSubtitle =>
      'Author-attributed usage, person limits, and local cleanup';

  @override
  String get storageNoPersonUsage =>
      'No authorship-attributed usage was returned for this person.';

  @override
  String get storageAttributionByAuthorship =>
      'Person totals follow authorship, not whom a record targets. They are non-additive and cannot be allocated from incomplete pages.';

  @override
  String get storagePhysicalAttributionUnavailable =>
      'Per-row physical media measurement unavailable; see the global measured inventory.';

  @override
  String get storageLastAccessed => 'Last media access';

  @override
  String get storageNeverAccessed => 'No real access timestamp';

  @override
  String get storagePinned => 'Pinned: protected from automatic eviction';

  @override
  String get storageUnpinned => 'Unpinned: eligible under media policy';

  @override
  String get storagePinProvenance =>
      'A pin is a retention flag, not proof of local authorship. Attribution below comes from signed attachment references.';

  @override
  String get storagePinnedCount => 'Pinned media';

  @override
  String get storageUnpinnedCount => 'Unpinned media';

  @override
  String get storageActualPayloadUsage => 'Actual unique media payload files';

  @override
  String get storageUniqueLogicalMedia => 'Unique media items';

  @override
  String get storageDeleteMediaItem => 'Delete this media item';

  @override
  String get storageUnpinAction => 'Unpin';

  @override
  String get storagePinAction => 'Pin';

  @override
  String get storagePinChanged => 'Media retention pin updated.';

  @override
  String get storageMediaCacheSettings => 'Cached media limits';

  @override
  String get storageAttachmentAttributions => 'Signed attachment attribution';

  @override
  String get storageNoAttributions =>
      'No signed attachment attribution retained.';

  @override
  String get storageExactTagControl => 'Storage and limits';

  @override
  String get storageExactTagControlHint =>
      'Exact tag only. Accepted groups are not included.';

  @override
  String get storageAcceptedGroupControl => 'Accepted group storage';

  @override
  String get storageAcceptedGroupControlHint =>
      'All currently accepted members, separate exact-tag controls, and shared cleanup previews.';

  @override
  String storageAcceptedGroupTitle(String label) {
    return '$label storage';
  }

  @override
  String get storageExactMemberDetails =>
      'Exact members and their own settings';

  @override
  String get storageDisplayIdentityOnly =>
      'The display choice changes presentation only. Member settings stay attached to exact tags; group settings use the exact current membership.';

  @override
  String get storageAcceptedGroupFallback =>
      'Accepted-group resolution was unavailable for an exact tag. Its literal storage row is shown instead; no alias group was assumed.';

  @override
  String storageAcceptedGroupPolicyError(String error) {
    return 'Accepted-group policy could not be loaded: $error';
  }

  @override
  String get storageAcceptedGroupInherited =>
      'Inherited from an exact-membership predecessor. Source settings remain inspectable; edit this group to choose explicitly.';

  @override
  String get storageAcceptedGroupConflict =>
      'Predecessor groups left conflicting limits. No lexical winner was chosen. Exact-tag settings still apply; review the inherited scopes before choosing a group limit.';

  @override
  String storageAcceptedGroupPreviewScope(String label) {
    return 'Accepted group: $label. Cleanup covers its exact current members; the label does not change scope.';
  }

  @override
  String get storageAcceptedGroupStale =>
      'This exact group is no longer current. Cleanup requires a fresh membership preview; its previous settings remain available for review.';

  @override
  String get storageNotKept =>
      'Shown temporarily, not kept: over your cache limit. This does not change a block or subscription.';

  @override
  String get storageRefreshAfterResult =>
      'Local inventory refreshed. Ordinary refetch paths may still restore eligible content.';

  @override
  String get hiddenContentAppliedTitle => 'Hidden by flagged verdicts';

  @override
  String get hiddenContentNoApplied =>
      'No post is currently hidden by flag verdicts.';

  @override
  String hiddenContentAppliedRow(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count carriers',
      one: '1 carrier',
    );
    return '\"$value\" — hides this post ($_temp0)';
  }

  @override
  String get hiddenContentAppliedReason =>
      'Your trusted flaggers verdict, applied by the tally.';

  @override
  String get hiddenContentDetails => 'Details';

  @override
  String hiddenContentDetailsTitle(Object value) {
    return 'Why \"$value\" hides this post';
  }

  @override
  String get hiddenContentDetailsCarriers => 'Who carries this verdict';

  @override
  String get hiddenContentDetailsNoCarriers =>
      'No carrier rows are held right now — the tally stands on votes only.';

  @override
  String get hiddenContentSuppressedTitle => 'Shown anyway';

  @override
  String get hiddenContentNoSuppressions =>
      'No verdict is currently suppressed.';

  @override
  String hiddenContentSuppressedRow(String value) {
    return '\"$value\" — not acting for you';
  }

  @override
  String get hiddenContentSuppressedReason =>
      'Your show-anyaway verdict; the tally itself is untouched.';

  @override
  String get hiddenContentRestoreVerdict => 'Restore';

  @override
  String hiddenFeedVerdictsSummary(int count) {
    return '$count hidden by flagged verdicts';
  }

  @override
  String get moderationRetractFlag => 'Retract your flag';

  @override
  String get moderationOwnFlagHint => 'Your own flag - you can retract it.';

  @override
  String get settingsEffectPrefsTitle => 'What verdicts do';

  @override
  String get settingsEffectPrefsSubtitle =>
      'Per value: hide, blur, or nothing. The cw selection still steers warning blurs.';

  @override
  String get settingsEffectPrefsHide => 'Hide';

  @override
  String get settingsEffectPrefsBlur => 'Blur';

  @override
  String get settingsEffectPrefsNone => 'Nothing';

  @override
  String get settingsEffectPrefsDefault => 'Default';

  @override
  String personFlagInboxVoteSplit(int agreed, int disagreed) {
    String _temp0 = intl.Intl.pluralLogic(
      agreed,
      locale: localeName,
      other: '$agreed agreed',
      one: '1 agreed',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagreed,
      locale: localeName,
      other: '$disagreed disagreed',
      one: '1 disagreed',
    );
    return '$_temp0 · $_temp1';
  }

  @override
  String get diagnosticsNetworkStatusDegraded => 'unhealthy';

  @override
  String get diagnosticsNetworkStatusDemoted =>
      'replaced; retained for recovery';

  @override
  String get diagnosticsNetworkStatusTemporary => 'temporary fallback';

  @override
  String get diagnosticsNetworkParticipation => 'Participation';

  @override
  String diagnosticsNetworkParticipationSelf(
    int served,
    String servedBytes,
    int taken,
    String takenBytes,
    String ratio,
    String classification,
  ) {
    return 'You: $served served ($servedBytes), $taken taken ($takenBytes), ratio $ratio$classification';
  }

  @override
  String diagnosticsNetworkParticipationPeer(
    String pubkey,
    int served,
    String servedBytes,
    int taken,
    String takenBytes,
    String ratio,
    String classification,
  ) {
    return '$pubkey: $served served ($servedBytes), $taken taken ($takenBytes), ratio $ratio$classification';
  }

  @override
  String get diagnosticsNetworkParticipationEmpty =>
      'No exchanges observed yet.';

  @override
  String get diagnosticsNetworkClassificationSeed => 'seed';

  @override
  String get diagnosticsNetworkClassificationBalanced => 'balanced';

  @override
  String get diagnosticsNetworkClassificationLeech => 'leech';

  @override
  String get postOptionsSave => 'Save post';

  @override
  String get postOptionsUnsave => 'Remove from saved';

  @override
  String get postSaveFailed => 'Saving the post failed';

  @override
  String get postUnsaveFailed => 'Removing the post from saved failed';

  @override
  String pinDeletionAskTitle(String author) {
    return '$author asked to delete a post you pinned';
  }

  @override
  String get pinDeletionAskKeep => 'Keep pinned';

  @override
  String get pinDeletionAskView => 'View post';

  @override
  String get pinDeletionAskDelete => 'Delete';

  @override
  String get pinDeletionAskKept =>
      'Kept pinned - the deletion attempt by the author is recorded.';

  @override
  String get pinDeletionAskDeleted =>
      'Deleted - the pin records that the author removed it.';

  @override
  String get pinDeletionAskFailed =>
      'Recording the answer failed; the ask stays pending';

  @override
  String get evidencePickerTitle => 'Select what it concerns';

  @override
  String evidencePickerCount(int count) {
    return '$count selected';
  }

  @override
  String evidencePickerLoadFailed(String error) {
    return 'Loading the held posts failed: $error';
  }

  @override
  String get evidencePickerEmpty =>
      'Nothing held from this author locally - the flag fires without evidence.';

  @override
  String get evidencePickerKindPost => 'post';

  @override
  String get evidencePickerKindComment => 'comment';

  @override
  String evidencePickerDone(int count) {
    return 'Select ($count)';
  }

  @override
  String get evidencePickerAffordance => 'Select what it concerns';

  @override
  String evidencePickerSelected(int count) {
    return '$count items selected as evidence';
  }

  @override
  String get moderationReasonRequired =>
      'A reason is required when flagging a person';

  @override
  String get drawerProfileSubtitle => 'Your identity on this node';

  @override
  String get drawerSaved => 'Saved';

  @override
  String get drawerTags => 'Tags';

  @override
  String drawerTagsCount(int count) {
    return '$count tags held';
  }

  @override
  String get savedScreenTitle => 'Saved';

  @override
  String get savedScreenEmpty =>
      'Nothing saved yet - the bookmark on any post or event keeps it here.';

  @override
  String savedScreenLoadFailed(String error) {
    return 'Loading saved posts failed: $error';
  }

  @override
  String get tagsScreenEmpty =>
      'No tags held yet - posts you read carry the tags this list grows from.';

  @override
  String tagCountPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '1 post',
    );
    return '$_temp0';
  }

  @override
  String get networkIssueLabel => 'network issue';

  @override
  String get tagsSubscribedSection => 'Subscribed';

  @override
  String get tagsAllSection => 'All held tags';

  @override
  String tagsNewSince(String when) {
    return 'new posts since $when';
  }

  @override
  String tagHeldPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count held',
      one: '1 held',
    );
    return '$_temp0';
  }

  @override
  String get tagsSubscribeTooltip =>
      'Subscribe: adds to your subscriptions, shows in Home, asks relays';

  @override
  String get tagsUnsubscribeTooltip => 'Unsubscribe';

  @override
  String get tagsSubscribedEffects =>
      'Subscribed: in your subscriptions, shows in Home, relays asked for this tag';

  @override
  String get tagsUnsubscribedEffects =>
      'Unsubscribed: removed from your subscriptions and Home, relay plan released';

  @override
  String get tagsSubscribeFailed => 'Not subscribed - the node did not answer.';

  @override
  String get tagsUnsubscribeFailed =>
      'Still subscribed - the node did not answer.';

  @override
  String get tagsNoticeOnlyUnsubscribed =>
      'Unsubscribed: the notice subscription for this tag is released.';

  @override
  String get tagsWatchedThreadsSection => 'Watched threads';

  @override
  String get tagsThreadRootNotHeld => 'Thread root not held yet';

  @override
  String get threadWatchAction => 'Watch this thread';

  @override
  String get threadWatchingLabel => 'Watching this thread';

  @override
  String get threadWatchedSnackbar =>
      'Watching: you will hear about new replies; content is fetched when you open them.';

  @override
  String get threadUnwatchedSnackbar =>
      'No longer watching; the relay plan for this thread is released.';

  @override
  String get threadWatchFailed => 'Not watching - the node did not answer.';

  @override
  String get threadUnwatchFailed => 'Still watching - the node did not answer.';

  @override
  String get settingsTelemetryTitle => 'Share usage data';

  @override
  String get settingsTelemetrySubtitle =>
      'Study builds start on: load times, feature usage, diagnostics, pseudonymous graph structure, and relay health. Public relay hosts are shared; IP and identity hostnames become categories. No names, pubkeys, post or DM bodies. Turn off to stop all sending.';

  @override
  String get reportTitle => 'Report an issue';

  @override
  String get reportNoEndpoint =>
      'No report endpoint is configured in this build';

  @override
  String get reportSent => 'Report sent - thank you';

  @override
  String get reportSendFailed => 'Sending the report failed - try again';

  @override
  String get reportClearDrawing => 'Clear drawing';

  @override
  String get reportDrawHint => 'Draw on the screenshot to point at the problem';

  @override
  String get reportDescriptionHint => 'What happened?';

  @override
  String get reportPrivacyCheck =>
      'Check the screenshot: make sure it carries nothing private before sending.';

  @override
  String get reportSending => 'Sending...';

  @override
  String get reportSend => 'Send report';

  @override
  String get reportDescriptionRequired => 'Describe what happened first';

  @override
  String get postOptionsBlock => 'Block...';

  @override
  String get postOptionsMute => 'Mute...';

  @override
  String get blockSheetTitle => 'Block';

  @override
  String get muteSheetTitle => 'Mute';

  @override
  String blockPersonScope(String name) {
    return 'Block $name';
  }

  @override
  String mutePersonScope(String name) {
    return 'Mute $name';
  }

  @override
  String blockTagScope(String tag) {
    return 'Block #$tag';
  }

  @override
  String muteTagScope(String tag) {
    return 'Mute #$tag';
  }

  @override
  String blockTagFromScope(String name, String tag) {
    return 'Block #$tag from $name';
  }

  @override
  String muteTagFromScope(String name, String tag) {
    return 'Mute #$tag from $name';
  }

  @override
  String get verdictBlockConfirmTitle => 'Take this block?';

  @override
  String get verdictBlockConfirmBody =>
      'Blocked content is deleted from this device and never stored again. Mutes only hide; blocks delete. Undo lives on the placeholder card.';

  @override
  String get verdictBlockConfirmAction => 'Block';

  @override
  String get verdictTakenBlocked => 'Blocked';

  @override
  String get verdictTakenMuted => 'Muted';

  @override
  String get verdictFailed => 'That did not take effect';

  @override
  String get placeholderBlockedTitle => 'Post blocked';

  @override
  String get placeholderMutedTitle => 'Post muted';

  @override
  String get placeholderUndo => 'Undo';

  @override
  String get placeholderReport => 'Report';

  @override
  String placeholderReasonPerson(String name) {
    return 'from $name';
  }

  @override
  String placeholderReasonTag(String tag) {
    return 'tag #$tag';
  }

  @override
  String placeholderReasonCross(String name, String tag) {
    return '#$tag from $name';
  }

  @override
  String get hiddenByVerdictsTitle => 'Hidden by your verdicts';

  @override
  String get reportNoCapture => 'No screenshot available on this surface';

  @override
  String personFlagFeedPrompt(String name, String value) {
    return 'Someone flagged $name as \"$value\". Agree?';
  }

  @override
  String get threadRateYourReply =>
      'Rate the reply you are writing (it publishes with the reply):';

  @override
  String feedAliasPrompt(String a, String b) {
    return 'Someone suggested #$a and #$b name the same community. Agree?';
  }

  @override
  String get networkMapHint =>
      'Trust tints the nodes. Tap a person for their profile; pan and pinch to move. Legend in the menu above.';

  @override
  String get networkMapHintDismiss => 'Got it';

  @override
  String get menuNetworkCoverage => 'network coverage';

  @override
  String get networkCoverageTitle => 'Network coverage';

  @override
  String get networkCoverageScope =>
      'What this node holds: the relays it is connected to, who you follow, and who covers your subjects for you right now. Nothing here is a claim about the network at large.';

  @override
  String get networkCoverageMapCaption =>
      'who serves what, as this node sees it';

  @override
  String get networkCoverageMapSemantics =>
      'Coverage map: relay hubs along the top, people you follow below left, covered subjects below right. Lines connect people to the relays they advertise, and forwarders to the subjects they cover for you.';

  @override
  String get networkCoverageMapEmpty =>
      'Nothing to map yet: no relays held and nobody followed.';

  @override
  String networkCoverageMapLimited(int count) {
    return 'Bounded map summary; $count more nodes remain in the evidence lists below.';
  }

  @override
  String networkCoverageShowMore(int remaining) {
    return 'Show more ($remaining)';
  }

  @override
  String get networkCoverageLegendTooltip => 'How to read the coverage map';

  @override
  String get networkCoverageLegendTitle => 'How to read the coverage map';

  @override
  String get networkCoverageLegendRelayServing => 'responding and serving';

  @override
  String get networkCoverageLegendRelayDegraded =>
      'unhealthy: repeated dial failures';

  @override
  String get networkCoverageLegendRelayIdle => 'known, not responding';

  @override
  String get networkCoverageLegendRelayOff => 'switched off by you';

  @override
  String get networkCoverageLegendPerson =>
      'a person this node knows; a forwarder shows the age of their latest presence';

  @override
  String get networkCoverageLegendSubject =>
      'a subject forwarders cover for you: a tag, an author, or a thread';

  @override
  String get networkCoverageLegendEdgeOutbox =>
      'this person advertises this relay';

  @override
  String get networkCoverageLegendEdgeForward =>
      'this forwarder covers this subject for you';

  @override
  String get networkCoverageRelaysTitle => 'Relays held';

  @override
  String get networkCoverageRelaysIntro =>
      'The standing connections this node holds right now, with how much of your follow list each one carries.';

  @override
  String networkCoverageRelayCovers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'covers $count of your follows',
      one: 'covers 1 of your follows',
    );
    return '$_temp0';
  }

  @override
  String get networkCoverageRelayEmpty =>
      'No relays held yet. Add one in settings and this node has somewhere to read and publish.';

  @override
  String get networkCoverageAuthorsTitle => 'Followed authors';

  @override
  String get networkCoverageAuthorsIntro =>
      'Which relays each author you follow advertises.';

  @override
  String networkCoverageAuthorVia(String relays) {
    return 'advertises $relays';
  }

  @override
  String get networkCoverageAuthorNoOutbox => 'no relay advertised yet';

  @override
  String get networkCoverageAuthorsEmpty =>
      'Nobody followed yet. Follow an author and where their posts land shows up here.';

  @override
  String get networkCoverageSubjectsTitle => 'Covered subjects';

  @override
  String get networkCoverageSubjectsIntro =>
      'A subject is covered when at least two forwarders this node trusts claim it and their presence is fresh. This list is what your node counted just now, not a network-wide fact.';

  @override
  String networkCoverageSubjectForwarders(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count forwarders',
      one: '1 forwarder',
      zero: 'no forwarders',
    );
    return '$_temp0';
  }

  @override
  String networkCoverageClaimantRelays(String relays) {
    return 'notices via $relays';
  }

  @override
  String get networkCoverageSubjectsEmpty =>
      'No forwarder coverage yet. Subjects appear here once trusted forwarders claim them and their presence is fresh.';

  @override
  String networkCoverageThreadFallback(String id) {
    return 'thread $id';
  }

  @override
  String get networkCoverageTagsTitle => 'Tag evidence';

  @override
  String get networkCoverageTagsIntro =>
      'Where this node has seen each tag, and how it learned that: observed on the relay\'s own traffic, or adopted from a peer signal.';

  @override
  String get networkCoverageTagObserved => 'observed';

  @override
  String networkCoverageTagAdopted(String via) {
    return 'adopted via $via';
  }

  @override
  String get networkCoverageTagsEmpty =>
      'No tag evidence yet. Tags this node watches fill this in as relays carry them.';

  @override
  String networkCoverageLoadFailed(String error) {
    return 'Could not load: $error';
  }

  @override
  String get networkCoverageLoadTimedOut =>
      'The read took too long to answer. Pull down to retry.';

  @override
  String trustedContactsScore(double score) {
    return 'trust $score';
  }

  @override
  String storagePostedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count posts',
      one: '1 post',
    );
    return '$_temp0';
  }

  @override
  String get storageOpenProfile => 'Open profile';

  @override
  String get profileNpubQrTitle => 'Public key QR';

  @override
  String get commonCopy => 'Copy';

  @override
  String get qrScanTitle => 'Scan a QR code';

  @override
  String get qrScanFromImage => 'Scan from an image';

  @override
  String get qrScanImageTypeGroup => 'images';

  @override
  String get qrScanHint =>
      'Hold the other device\'s QR in view — it opens the follow right here.';

  @override
  String get qrScanCameraError => 'Camera unavailable';

  @override
  String urlShapeInvalid(Object line) {
    return 'Not a valid URL shape: $line';
  }

  @override
  String get urlPingTooltip => 'Check reachability';

  @override
  String urlReachable(Object ms) {
    return 'reachable in $ms ms';
  }

  @override
  String urlUnreachable(Object error) {
    return 'unreachable ($error)';
  }

  @override
  String urlProbeUnavailable(Object error) {
    return 'not probeable from this browser ($error)';
  }

  @override
  String get feedObjectCardOverline => 'Being shared in your network';

  @override
  String feedObjectCardCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count recent posts in your network',
      one: '1 recent post in your network',
    );
    return '$_temp0';
  }

  @override
  String get drawerObjects => 'Objects';

  @override
  String get objectsScreenEmpty =>
      'No objects held yet - links and images in the posts you read grow this list.';

  @override
  String get objectsSubscribedSection => 'Subscribed';

  @override
  String get objectsAllSection => 'All held objects';

  @override
  String get objectsBlockedSection => 'Blocked';

  @override
  String objectHeldPosts(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count held posts',
      one: '1 held post',
    );
    return '$_temp0';
  }

  @override
  String get objectsSubscribeTooltip =>
      'Subscribe: adds to your subscriptions, shows in Home';

  @override
  String get objectsUnsubscribeTooltip => 'Unsubscribe';

  @override
  String get objectsSubscribedEffects =>
      'Subscribed: in your subscriptions, shows in Home';

  @override
  String get objectsUnsubscribedEffects =>
      'Unsubscribed: removed from your subscriptions and Home';

  @override
  String get objectBlockedEffects =>
      'Blocked: struck from Objects and the trend cards';

  @override
  String get objectUnblockedEffects => 'Unblocked: counts again';

  @override
  String get feedObjectSliceReading => 'Reading object';

  @override
  String get moreInNetwork => 'More in network';

  @override
  String feedEmptyObject(String object) {
    return 'No held posts carry $object yet - what this node holds, not what the network knows.';
  }

  @override
  String get mediaObjectsSection => 'Media';

  @override
  String get linkObjectsSection => 'Links';

  @override
  String get commonCopyFailed => 'Copy failed';

  @override
  String get relayDetailTitle => 'Relay details';

  @override
  String relayDetailLoadError(String err) {
    return 'Relay details unavailable: $err';
  }

  @override
  String get relayDetailNotFound => 'This relay is not in the map right now.';

  @override
  String get relayDetailStatus => 'Status';

  @override
  String get relayDetailBadgePinned => 'pinned';

  @override
  String get relayDetailPressure => 'Request pressure';

  @override
  String relayDetailPressureHealthy(String rate) {
    return 'no backoff: $rate requests/s allowed';
  }

  @override
  String relayDetailPressureBacking(String rate, int failures) {
    return 'backing off: $rate requests/s after $failures failures';
  }

  @override
  String get relayDetailCoverage => 'Coverage';

  @override
  String relayDetailCoverageUnique(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count of them reachable only here',
      one: '1 of them reachable only here',
    );
    return '$_temp0';
  }

  @override
  String get relayDetailFacts => 'Relay facts (NIP-11)';

  @override
  String get relayDetailFactsMissing =>
      'not fetched yet - limits unknown is not limits absent';

  @override
  String relayDetailMaxLimit(int count) {
    return 'largest page returned: $count';
  }

  @override
  String relayDetailMaxSubs(int count) {
    return 'max subscriptions: $count';
  }

  @override
  String relayDetailNips(String list) {
    return 'supports NIPs: $list';
  }

  @override
  String get relayDetailAuth => 'auth required';

  @override
  String get relayDetailPayment => 'payment required';

  @override
  String get relayDetailTags => 'Tags active on this relay';

  @override
  String get relayDetailTagsEmpty => 'no tags observed on this relay yet';

  @override
  String get relayDetailTagObserved => 'observed';

  @override
  String get relayDetailTagAdopted => 'adopted';

  @override
  String get relayDetailVerdicts => 'Peer verdicts';

  @override
  String get relayDetailVerdictsEmpty => 'no peer reports yet';

  @override
  String relayDetailLastSeen(String when) {
    return 'last attempt $when';
  }

  @override
  String relayDetailLastAlive(String when) {
    return 'last success $when';
  }

  @override
  String get surfaceGatheringTitle => 'Gathering content for this view';

  @override
  String get surfaceGatheringHint =>
      'New posts and replies arrive as the node finds them. It can take a moment - the view keeps loading while you\'re here.';

  @override
  String get dataSaverTitle => 'Data & battery';

  @override
  String get dataSaverIntro =>
      'The node spends this device\'s battery and data plan on background work. Choose how much it may use: serving other people from what you already hold is cheap and keeps the network alive; fetching ahead is the expensive part.';

  @override
  String get dataSaverMeteredTitle => 'On a metered network';

  @override
  String get dataSaverMeteredSubtitle =>
      'Mobile data and hotspots you pay by the byte for.';

  @override
  String get dataSaverPostureFull => 'Full';

  @override
  String get dataSaverPostureServeOnly => 'Serve only';

  @override
  String get dataSaverPostureQuiet => 'Quiet';

  @override
  String get dataSaverBatteryTitle => 'On battery';

  @override
  String get dataSaverBatterySubtitle =>
      'When the phone is not charging and the level drops to the threshold, the node steps down. Charging returns it to full.';

  @override
  String get dataSaverBatteryRule => 'Step down on low battery';

  @override
  String dataSaverBatteryThreshold(int pct) {
    return 'Threshold: $pct%';
  }

  @override
  String get dataSaverCapTitle => 'Daily data cap';

  @override
  String get dataSaverCapSubtitle =>
      'Once today\'s wire traffic reaches the cap, background fetching pauses until midnight. Leave empty for no cap.';

  @override
  String get dataSaverCapHint => 'No cap';

  @override
  String get dataSaverUsageToday => 'Today:';

  @override
  String get dataSaverNoCap => 'No daily cap is set.';

  @override
  String get resourceManagementTitle => 'Resource management';

  @override
  String get resourceManagementSubtitle =>
      'Data usage, storage, relay connections, and sharing limits.';

  @override
  String get dataSaverUsageLast24 => 'Last 24 hours';

  @override
  String get dataSaverUsageScope =>
      'Received and successfully published signed events. Media and relay protocol overhead are not included.';

  @override
  String dataSaverUsageChartSemantic(String total) {
    return 'Hourly event traffic for the last 24 hours, $total';
  }

  @override
  String get resourceRelayCapacityTitle => 'Concurrent relay connections';

  @override
  String get resourceRelayCapacitySubtitle =>
      'Limits admitted relay leases. Automatic uses the platform default; lowering it can reduce coverage.';

  @override
  String get resourceRelayCapacityAutomatic => 'Automatic';

  @override
  String resourceRelayCapacityCurrent(int active, int limit) {
    return '$active active of $limit allowed';
  }

  @override
  String get resourceRelayCapacityReduced =>
      'Reduced after sustained connection pressure.';

  @override
  String get dataSaverServeTitle => 'Serve other people';

  @override
  String get dataSaverServeSubtitle =>
      'Answer other people\'s content requests from what this device holds. Off stops that entirely - the network loses this node as a source.';

  @override
  String get dataSaverUnavailable =>
      'Data-saver settings are not available on this tier.';

  @override
  String get standingVouchAction => 'Vouch';

  @override
  String get standingStopVouching => 'Stop vouching';

  @override
  String get standingVouchNote =>
      'Your vouch is published: their flags will always count for you.';

  @override
  String get standingExcludeAction => 'Exclude';

  @override
  String get standingBlockAction => 'Block';

  @override
  String get standingUnblockAction => 'Unblock';

  @override
  String get standingStopExcluding => 'Stop excluding';

  @override
  String get standingExcludeNote =>
      'Exclusion is private to this device: their labels count for nothing here.';

  @override
  String standingRealPersonBadge(int p, int m) {
    return 'Attested by $p of $m people you trust';
  }

  @override
  String get standingRoleVouched => 'Vouched';

  @override
  String get standingRoleStandard => 'Standard';

  @override
  String get standingRoleExcluded => 'Excluded';

  @override
  String get standingSettingsTitle => 'Standing';

  @override
  String get standingSettingsRoster => 'Flagging influence';

  @override
  String get standingSettingsRosterSubtitle =>
      'Vouch for or exclude the labelers you know';

  @override
  String get settingsFollowListListening => 'listening';

  @override
  String get profileFollowBadgeVouched => 'vouched';

  @override
  String standingActionFailed(String error) {
    return 'Standing change failed: $error';
  }

  @override
  String get standingStandardNote =>
      'Their flags count like anyone else you follow.';

  @override
  String get quotePosted => 'Quote posted';

  @override
  String get boostDone => 'Boosted';

  @override
  String get boostQueuedOffline =>
      'Boosted (offline — will publish when back online)';

  @override
  String get searchStandingQueriesTitle => 'Standing queries';

  @override
  String get searchStandingQueriesOtherTitle => 'Other searches still standing';

  @override
  String get settingsSectionModeration => 'Moderation & safety';

  @override
  String get moderationPageTitle => 'Moderation';

  @override
  String get moderationPageSubtitle =>
      'Verdicts, warnings, standing and the hidden log on one surface';

  @override
  String get postOptionsAddCw => 'Add content warning';

  @override
  String get moderationReasonBot => 'Bot';

  @override
  String get moderationReasonImpersonation => 'Impersonation';

  @override
  String get accountGateCreateConfirmTitle => 'Create another account?';

  @override
  String accountGateCreateConfirmBody(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count accounts',
      one: 'one account',
    );
    return 'This device already holds $_temp0. A new one starts empty and will appear in the list alongside them.';
  }

  @override
  String get accountGateCreateConfirmAction => 'Create it';

  @override
  String get circlesTitle => 'Circles';

  @override
  String get circlesSectionLocal => 'Local groups';

  @override
  String get circlesSectionShared => 'Shared circles';

  @override
  String get circlesLocalEmpty =>
      'No local groups yet. A group is a private address book of keys, kept in step across your devices.';

  @override
  String get circlesSharedEmpty =>
      'No shared circles yet. Create one to share encrypted posts with the keys you add.';

  @override
  String get circlesCreateLocal => 'New local group';

  @override
  String get circlesCreateShared => 'New shared circle';

  @override
  String get circlesNameLabel => 'Name';

  @override
  String get circlesMembersLabel => 'Members';

  @override
  String get circlesAddPerson => 'Add person';

  @override
  String get circlesTrustTagLabel =>
      'Also include people I trust in these tags';

  @override
  String get circlesTrustTagHint => 'e.g. gardening (optional)';

  @override
  String circlesTrustThreshold(int percent) {
    return 'Minimum tag trust: $percent%';
  }

  @override
  String circlesSmartGroupSummary(Object tag, int percent) {
    return '+ people trusted in #$tag at $percent% or more';
  }

  @override
  String get circlesGroupFilterLabel => 'Restrict this tag to a group';

  @override
  String get circlesNoGroupFilter => 'Everyone in this tag';

  @override
  String circlesEffectiveMemberCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count effective members',
      one: '1 effective member',
    );
    return '$_temp0';
  }

  @override
  String get circlesOpenGroup => 'Open group';

  @override
  String get circlesFilterByGroup => 'Filter this tag by group';

  @override
  String circlesMemberCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count members',
      one: '1 member',
    );
    return '$_temp0';
  }

  @override
  String get circlesMembersHint => 'One 64-hex pubkey per line';

  @override
  String circlesInvalidPubkey(Object key) {
    return 'Not a 64-hex pubkey: $key';
  }

  @override
  String circlesDuplicatePubkey(Object key) {
    return '$key is already in the list';
  }

  @override
  String get circlesSave => 'Save';

  @override
  String get circlesDelete => 'Delete group';

  @override
  String get circlesDeleteConfirmTitle => 'Delete this group?';

  @override
  String get circlesDeleteConfirmBody =>
      'The group and its member list are removed on this device and on your other devices. Posts already delivered to members are not recalled.';

  @override
  String circlesConflictsWarning(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count conflicting records could not be applied.',
      one: 'One conflicting record could not be applied.',
    );
    return '$_temp0';
  }

  @override
  String get circlesLensTab => 'From group';

  @override
  String get circlesLensEmpty => 'No public posts from these members.';

  @override
  String get circlesAll => 'All circles';

  @override
  String get circlesBackToAll => 'All circles';

  @override
  String get circlesNoActivity => 'No circle activity yet.';

  @override
  String circlesUnreadCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count new interactions',
      one: '1 new interaction',
    );
    return '$_temp0';
  }

  @override
  String circlesCommentsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count comments',
      one: '1 comment',
    );
    return '$_temp0';
  }

  @override
  String get circlesLastVisited => 'Last visited';

  @override
  String get circlesSubscriptionsSection => 'Circle subscriptions';

  @override
  String get circlesNotifyMode => 'Notifications';

  @override
  String get circlesNotifyOff => 'Off';

  @override
  String get circlesNotifyDigest => 'Home digest';

  @override
  String get circlesNotifyReplies => 'Replies and mentions';

  @override
  String get circlesAudience => 'Audience';

  @override
  String get circlesAudiencePublic => 'Public';

  @override
  String get circlesAudiencePublicHint => 'Anyone can read this post.';

  @override
  String get circlesAudiencePrivateHint =>
      'Only members of this circle can read its content.';

  @override
  String get circlesShareToCircle => 'Share to circle';

  @override
  String get circlesShareToPublic => 'Share publicly';

  @override
  String get circlesOutboundTitle => 'Outbound sharing';

  @override
  String get circlesOutboundDisabled => 'Not allowed';

  @override
  String get circlesOutboundCircles => 'Other circles';

  @override
  String get circlesOutboundPublic => 'Other circles and public feeds';

  @override
  String get circlesShareConfirmPublicTitle => 'Make this post public?';

  @override
  String get circlesShareConfirmPublicBody =>
      'Text and media will be public. Circle name, roster, comments, ratings and encryption metadata are not included.';

  @override
  String get circlesShareNoPermission =>
      'This circle does not allow outside sharing.';

  @override
  String get circlesShareDestination => 'Destination circle';

  @override
  String get circlesShared => 'Shared';

  @override
  String get circlesShareOffline =>
      'Saved locally; relay publication is still pending.';

  @override
  String circlesNotificationComment(Object circle) {
    return 'commented in $circle';
  }

  @override
  String circlesNotificationMention(Object circle) {
    return 'mentioned you in $circle';
  }

  @override
  String get circlesMembersTitle => 'Members';

  @override
  String circlesEpochsLabel(Object keyEpoch, Object membershipEpoch) {
    return 'Membership epoch $membershipEpoch · key epoch $keyEpoch';
  }

  @override
  String get circlesPublicMailboxOn => 'Public mailbox on';

  @override
  String get circlesPublicMailboxOff => 'Public mailbox off';

  @override
  String get circlesAddMember => 'Add member';

  @override
  String get circlesRemoveMember => 'Remove';

  @override
  String get circlesMemberAdded => 'Member added.';

  @override
  String get circlesMemberRemoved => 'Member removed.';

  @override
  String get circlesPostTab => 'Posts';

  @override
  String get circlesFeedEmpty => 'No posts in this circle yet.';

  @override
  String get circlesPostToCircle => 'Post to circle';

  @override
  String get circlesCreateTitle => 'New shared circle';

  @override
  String get circlesCreateAction => 'Create circle';

  @override
  String get circlesVisibilityLabel => 'Who can read';

  @override
  String get circlesVisibilityPrivate => 'Members only';

  @override
  String get circlesVisibilityPublic => 'Everyone (public)';

  @override
  String get circlesPublicReadHint =>
      'Anyone can read. Only approved members can post and comment.';

  @override
  String get circlesInviteRole => 'Role after acceptance';

  @override
  String get circlesRoleManager => 'Membership manager';

  @override
  String get circlesRoleWriter => 'Writer';

  @override
  String get circlesRoleReader => 'Reader';

  @override
  String get circlesMembershipTitle => 'Invitations & membership requests';

  @override
  String get circlesAccept => 'Accept';

  @override
  String get circlesDecline => 'Decline';

  @override
  String get circlesApprove => 'Approve';

  @override
  String get circlesInviteAction => 'Invite person';

  @override
  String get circlesInviteSent => 'Invitation sent.';

  @override
  String get circlesRequestMembership => 'Request to participate';

  @override
  String get circlesRequestSent => 'Membership request sent.';

  @override
  String get circlesNotMember => 'You are not a member of this private circle.';

  @override
  String get circlesStatusPending => 'pending';

  @override
  String get circlesStatusAccepted => 'accepted';

  @override
  String get circlesStatusDeclined => 'declined';

  @override
  String get circlesStatusCompleted => 'completed';

  @override
  String get circlesTrustSuggestions => 'People you trust in these tags';

  @override
  String get circlesTrustNoSuggestions => 'No candidates meet this threshold.';

  @override
  String circlesTrustPercent(int value) {
    return '$value% trust';
  }

  @override
  String get circlesPublicMailboxLabel => 'Public mailbox';

  @override
  String get circlesPublicMailboxHint =>
      'On: faster recovery of missed encrypted posts, but relays can link the author, circle, timing and ciphertext, so membership may be inferred. Off: no public archive—better privacy, but slower offline catch-up through member delivery.';

  @override
  String get circlesCommentTitle => 'Comment privately';

  @override
  String get circlesReply => 'Reply';

  @override
  String get circlesBoost => 'Boost';

  @override
  String get circlesQuote => 'Quote';

  @override
  String get circlesRate => 'Rate privately';

  @override
  String get circlesBoosted => 'Boosted in this circle';

  @override
  String get circlesQuoted => 'Quoted in this circle';

  @override
  String circlesRatingsSummary(int count, Object quality, Object agreement) {
    return '$count private ratings · quality $quality · agreement $agreement';
  }

  @override
  String circlesComposeAudienceShared(Object name) {
    return 'To $name';
  }

  @override
  String get circlesMediaDecrypting => 'Decrypting…';

  @override
  String get circlesMediaUnavailable => 'Cannot decrypt this attachment.';

  @override
  String get devicesTitle => 'Devices & sync';

  @override
  String get devicesSameAccountTitle => 'One account on every device';

  @override
  String get devicesSameAccountBody =>
      'Restore the same recovery phrase or encrypted backup on each device. Each device seals the social key with its own passphrase and can post offline.';

  @override
  String get devicesNoRemoteSigner =>
      'No master device is required for signing.';

  @override
  String get devicesSyncTitle => 'Best-effort synchronization';

  @override
  String get devicesSyncBody =>
      'Public posts sync through relays. Drafts, outbox events, subscriptions, settings, and local groups use self-encrypted envelopes. Delivery is eventual, not instant.';

  @override
  String get devicesThisDevice => 'This device';

  @override
  String get devicesAccountDevicesTitle => 'Account devices';

  @override
  String get devicesDiscoveryBody =>
      'Devices appear after their first accepted sync record. Last seen is sync activity, not online presence.';

  @override
  String get devicesRecentSync => 'Recent sync';

  @override
  String get devicesStaleSync => 'Stale sync';

  @override
  String get devicesSyncAttention => 'Sync conflicts need review';

  @override
  String get devicesRegistered => 'Registered; no sync yet';

  @override
  String get devicesLastSync => 'Last sync:';

  @override
  String get devicesNoSyncYet => 'No sync records yet';

  @override
  String devicesLastRecord(String stream, int revision) {
    return '$stream · revision $revision';
  }

  @override
  String devicesConflictCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count conflicts',
      one: '$count conflict',
    );
    return '$_temp0';
  }

  @override
  String get devicesReviewConflicts => 'Review sync conflicts';

  @override
  String get devicesConflictIntro =>
      'A conflict is another revision for the same stream and record. It is evidence, not automatically a current failure. Compare the records; marking reviewed only clears the warning on this device.';

  @override
  String get devicesNoConflicts => 'No sync conflicts.';

  @override
  String get devicesReviewed => 'Reviewed';

  @override
  String devicesConflictRevision(String device, int revision) {
    return '$device · revision $revision';
  }

  @override
  String get devicesCanonicalRecord => 'Current canonical record';

  @override
  String get devicesConflictingRecord => 'Conflicting record';

  @override
  String get devicesMarkReviewed => 'Mark reviewed';

  @override
  String get devicesNoCanonical => 'No canonical record is stored.';

  @override
  String get devicesConflictDeleted => 'Tombstone revision';

  @override
  String get devicesIdLabel => 'Sync installation ID';

  @override
  String get devicesKeyTransferAction => 'Open key transfer';

  @override
  String get devicesCirclesAction => 'Manage circles';

  @override
  String get devicesLossTitle => 'Lost or compromised device';

  @override
  String get devicesInteractiveLossBody =>
      'An interactive device holds the social key. If it may be compromised, rotate the social account and future circle keys. Roster revocation alone cannot stop its copied key.';

  @override
  String get devicesHeadlessLossBody =>
      'An availability node has only an independent resource key. Revoking its roster entry blocks future family service without rotating the social account.';

  @override
  String get devicesLoading => 'Loading device information…';

  @override
  String get devicesLoadFailed => 'Could not load device information.';

  @override
  String get devicesShowQrAction => 'Show device QR';

  @override
  String get deviceQrTitle => 'Device enrollment QR';

  @override
  String get deviceQrPasswordBody =>
      'Choose a password for the encrypted backup. It never leaves this device in the QR — the other device asks for it separately.';

  @override
  String get deviceQrPasswordHelper =>
      'Not the passphrase on this device. You will type it again on the other device.';

  @override
  String get deviceQrShowAction => 'Show QR';

  @override
  String get deviceQrHideAction => 'Enter a new password';

  @override
  String get deviceQrInstructionsTitle => 'On the other device';

  @override
  String get deviceQrInstructionsBody =>
      'Install the app, then at the account screen choose Import encrypted backup, tap Scan QR, and point the camera at this code. Enter the backup password and choose a passphrase for that device.';

  @override
  String get deviceQrWarning =>
      'The QR contains the encrypted account key. Anyone who scans it and knows the password can take over the account — show it only to your own device.';

  @override
  String get accountGateScanQrAction => 'Scan QR';

  @override
  String connectedActionFailed(Object error) {
    return 'Action failed: $error';
  }

  @override
  String get connectedModerationSettings => 'Connected moderation';

  @override
  String get networkContextTitle => 'Network context';

  @override
  String get networkContextOpen => 'Inspect the evidence and who supplied it';

  @override
  String get networkContextNone => 'No trusted connections observed';

  @override
  String networkContextFollows(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count trusted follows',
      one: '$count trusted follow',
    );
    return '$_temp0';
  }

  @override
  String networkContextVouches(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count flagging-judgment vouches',
      one: '$count flagging-judgment vouch',
    );
    return '$_temp0';
  }

  @override
  String networkContextAttestations(Object observed, Object trusted) {
    return 'Real-person attestation: $trusted trusted / $observed observed';
  }

  @override
  String networkContextReports(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count direct trusted reports',
      one: '$count direct trusted report',
    );
    return '$_temp0';
  }

  @override
  String networkContextDisagreements(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count disagreements',
      one: '$count disagreement',
    );
    return '$_temp0';
  }

  @override
  String networkContextLists(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Included in $count curated lists you follow',
      one: 'Included in $count curated list you follow',
    );
    return '$_temp0';
  }

  @override
  String networkContextDistance(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count follow hops',
      two: 'Two follow hops',
      one: 'Direct follow',
      zero: 'Trusted outside the follow graph',
    );
    return '$_temp0';
  }

  @override
  String get networkPositiveConnections => 'Positive connections';

  @override
  String networkContextFirstSeen(Object date) {
    return 'First observed on this device: $date';
  }

  @override
  String get networkContextFirstSeenUnknown =>
      'First observed on this device: unknown';

  @override
  String get networkDirectReports => 'Direct reports';

  @override
  String get networkReportsNotEndorsements =>
      'Reports and their evidence, independent of list curation';

  @override
  String get networkNoTrustedReports => 'No trusted direct reports observed';

  @override
  String networkReportVotes(Object agree, Object disagree) {
    return '$agree agree · $disagree disagree';
  }

  @override
  String get networkListEndorsements => 'Curator endorsements';

  @override
  String get networkEndorsementsSeparate =>
      'List inclusion is curation, not another independent report';

  @override
  String get networkNoListEndorsements => 'No curated-list entries observed';

  @override
  String get networkListSubscribed => 'subscribed';

  @override
  String get networkListObserved => 'observed';

  @override
  String get networkLocalListRules => 'Local list rules';

  @override
  String get networkListException => 'Exclude this account from list effects';

  @override
  String get networkListExceptionExplainer =>
      'Reports and list entries remain visible as evidence; only their local presentation effects stop.';

  @override
  String get reportDetailTitle => 'Report and evidence';

  @override
  String reportDetailVotes(Object agree, Object disagree) {
    return '$agree agree · $disagree disagree';
  }

  @override
  String get reportAgree => 'Agree';

  @override
  String get reportDisagree => 'Disagree';

  @override
  String get reportProposeToList => 'Propose to list';

  @override
  String get reportAddEvidence => 'Add evidence';

  @override
  String get reportRespond => 'Respond as reported account';

  @override
  String get reportResponseTitle => 'Public subject response';

  @override
  String get reportResponseHint => 'Explain your response to this report';

  @override
  String get reportEvidenceTitle => 'Evidence';

  @override
  String get reportEvidenceEmpty =>
      'No held evidence posts are linked to this report.';

  @override
  String get reportResponsesTitle => 'Subject responses';

  @override
  String get reportResponsesEmpty => 'No subject responses observed.';

  @override
  String get reportListCitations => 'Curated-list citations';

  @override
  String get reportListCitationsEmpty =>
      'No current curated list references this report.';

  @override
  String get reportListProposals => 'List proposals';

  @override
  String get labelChangeResponse => 'Change my response';

  @override
  String get labelDefinitionTitle => 'Custom label definition';

  @override
  String get labelDefinitionExplainer =>
      'Describe a behavioral claim and recommend a local response. Reporters keep using the ordinary signed label and evidence flow.';

  @override
  String get labelValueLabel => 'Wire value';

  @override
  String get labelValueHint => 'vatnik';

  @override
  String get labelDisplayNameLabel => 'Display name';

  @override
  String get labelDescriptionLabel => 'Precise meaning';

  @override
  String get labelDescriptionHint =>
      'Describe observable behavior, not nationality or disagreement';

  @override
  String get labelEvidenceGuidanceLabel => 'Evidence guidance';

  @override
  String get labelEvidenceGuidanceHint => 'What should a reporter demonstrate?';

  @override
  String get labelTargetsLabel => 'Valid targets';

  @override
  String labelTargetName(String target) {
    String _temp0 = intl.Intl.selectLogic(target, {
      'person': 'Account',
      'post': 'Post',
      'media': 'Media',
      'object': 'Link object',
      'other': '$target',
    });
    return '$_temp0';
  }

  @override
  String get labelRecommendedEffect => 'Recommended response';

  @override
  String get labelTagScopesLabel => 'Tag scopes';

  @override
  String get labelTagScopesHint => 'politics, news (empty means everywhere)';

  @override
  String get labelEffectPreviewTitle => 'Effect preview';

  @override
  String get labelRecommendationWarning =>
      'This is a recommendation, never a command. Other readers keep their own settings, trust thresholds, and overrides. It cannot block storage or purge content.';

  @override
  String get labelEffectBadge => 'Badge only';

  @override
  String get labelEffectBlur => 'Blur';

  @override
  String get labelEffectCollapse => 'Collapse';

  @override
  String get labelEffectHide => 'Hide matching content';

  @override
  String get labelEffectHideAuthor => 'Hide author\'s posts';

  @override
  String get labelEffectHideAuthorTag => 'Hide author in selected tags';

  @override
  String get labelEffectDetach => 'Remove from selected tag feeds';

  @override
  String get labelEffectEverywhere => 'all feeds';

  @override
  String get labelPreviewBadge =>
      'The label renders as evidence only; no content is hidden or blurred.';

  @override
  String labelPreviewBlur(Object scope) {
    return 'Matching content is blurred until revealed. Scope: $scope.';
  }

  @override
  String labelPreviewCollapse(Object scope) {
    return 'Matching rows stay in place behind a reveal control. Scope: $scope.';
  }

  @override
  String labelPreviewHide(Object scope) {
    return 'Matching content leaves ordinary feeds but remains directly retrievable and logged. Scope: $scope.';
  }

  @override
  String labelPreviewHideAuthor(Object scope) {
    return 'The reported account\'s posts leave ordinary feeds; the profile and report thread remain accessible. Scope: $scope.';
  }

  @override
  String labelPreviewHideAuthorTag(Object scope) {
    return 'The reported account\'s posts leave only the selected tag feeds: $scope.';
  }

  @override
  String labelPreviewDetach(Object scope) {
    return 'Matching content leaves only the selected tag feeds: $scope.';
  }

  @override
  String labelResponseTitle(Object value) {
    return 'My response to $value';
  }

  @override
  String get labelResponseExplainer =>
      'Your override always wins over the label authors or curators recommendation. Reports and evidence do not change.';

  @override
  String get labelEditDefinition => 'Edit definition';

  @override
  String get labelMyResponse => 'My response';

  @override
  String get labelUseRecommendation => 'Use recommendation';

  @override
  String get labelResponseDefaultPreview =>
      'A single unambiguous trusted recommendation applies. Unknown or conflicting recommendations stay badge-only.';

  @override
  String get labelResponsesSettingsTitle => 'Custom label responses';

  @override
  String get labelResponsesSettingsSubtitle =>
      'Review definitions, adopt recommendations, or choose your own reversible effect.';

  @override
  String get labelResponsesEmpty => 'No custom label definitions observed yet.';

  @override
  String get curatedListsTitle => 'Curated moderation lists';

  @override
  String get curatedListsSettingsSubtitle =>
      'Accountable curation over the same public reports and evidence';

  @override
  String get curatedListsEmpty => 'No curated lists observed';

  @override
  String get curatedListsEmptyExplainer =>
      'Create a list to review existing account reports. Other people can propose entries, fork it, and choose their own local response.';

  @override
  String curatedListEntriesCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count listed reports',
      one: '$count listed report',
    );
    return '$_temp0';
  }

  @override
  String curatedListSubscription(Object policy) {
    return 'Local policy: $policy';
  }

  @override
  String get listCreateTitle => 'Create curated list';

  @override
  String get listEditTitle => 'Edit curated list';

  @override
  String get listForkTitle => 'Fork curated list';

  @override
  String get listNameLabel => 'List name';

  @override
  String get listScopeLabel => 'Declared scope';

  @override
  String get listScopeHint =>
      'For example: documented coordinated spam, not disliked opinions';

  @override
  String get listPolicyLabel => 'Review policy';

  @override
  String get listPolicyHint =>
      'What evidence is required for inclusion and removal?';

  @override
  String get listLocalAuthorityExplainer =>
      'The list is a signed editorial view. Subscribers choose annotation, collapse, hide, or evidence-only locally; nobody gains network-wide removal authority.';

  @override
  String get listPickerTitle => 'Propose report to lists';

  @override
  String get listPickerEmpty =>
      'No lists are available yet. Create or fetch a curated list first.';

  @override
  String get curatedListDetailTitle => 'Curated list';

  @override
  String get curatedListForkedFrom => 'Forked from';

  @override
  String get curatedListLocalPolicy => 'My policy for this list';

  @override
  String get curatedListLocalPolicyExplainer =>
      'Personal verdicts and target exceptions override list effects.';

  @override
  String get listPolicyOff => 'Not subscribed';

  @override
  String get listPolicyEvidence => 'Evidence only';

  @override
  String get listPolicyAnnotate => 'Annotate';

  @override
  String get listPolicyCollapse => 'Collapse';

  @override
  String get listPolicyHide => 'Hide';

  @override
  String get listAddAccount => 'Report and propose account';

  @override
  String get listAddAccountTitle => 'Account to report';

  @override
  String get listAddAccountHint => 'Paste npub or hex pubkey';

  @override
  String get listForkAction => 'Fork';

  @override
  String get listEditAction => 'Edit';

  @override
  String get curatedListEntriesEmpty =>
      'No accepted entries. Reports can still exist independently and be proposed below.';

  @override
  String get curatedListOpenReport => 'Open report';

  @override
  String get curatedListProposeRemoval => 'Propose removal';

  @override
  String curatedListPendingProposals(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count pending proposals',
      one: '$count pending proposal',
    );
    return '$_temp0';
  }

  @override
  String get curatedListNoPending => 'No pending proposals.';

  @override
  String get curatedListAccept => 'Accept';

  @override
  String get curatedListReject => 'Reject';

  @override
  String get curatedListDecisions => 'Decisions';

  @override
  String get curatedListAccepted => 'Accepted';

  @override
  String get curatedListRejected => 'Rejected; report remains independent';

  @override
  String get curatedListRevisionHistory => 'Revision history';

  @override
  String curatedListRevisionDiff(Object added, Object removed) {
    return '+$added / -$removed entries';
  }

  @override
  String get curatedListMetadataOnly =>
      'Metadata-only revision; entry membership is unchanged.';

  @override
  String get moderationProposeLists => 'Also propose to curated lists';

  @override
  String moderationProposeListsSelected(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Propose to $count lists after reporting',
      one: 'Propose to $count list after reporting',
    );
    return '$_temp0';
  }

  @override
  String get moderationProposeListsExplainer =>
      'The report is public either way. List acceptance is a separate curator decision.';

  @override
  String moderationReportProposalFailed(Object error) {
    return 'Report published, but list proposal failed: $error';
  }

  @override
  String get postCollapsedByPolicy =>
      'Collapsed by your moderation settings. The post is still held and can be revealed.';

  @override
  String get profileActivityAll => 'All activity';

  @override
  String profileActivityFilterTooltip(Object label) {
    return 'Show only $label';
  }

  @override
  String get profileNoMutuals => 'No mutual connections stored on this device.';

  @override
  String get profileNoPosts => 'No recent posts stored on this device.';

  @override
  String get sharingTitle => 'Sharing & availability';

  @override
  String get sharingSettingsSubtitle =>
      'Retention, storage, network budgets, and availability';

  @override
  String get sharingOverviewIntro =>
      'Serve cached events and media to others under your storage and bandwidth rules. This does not change who can read your posts or publish your private settings.';

  @override
  String get sharingTabOverview => 'Overview';

  @override
  String get sharingTabStorage => 'Storage';

  @override
  String get sharingTabNetwork => 'Network';

  @override
  String get sharingStorageTitle => 'Retention & storage';

  @override
  String get sharingStorageIntro =>
      'Choose how long cached posts stay and the combined size of cached event content and evictable media. Your own and protected content is excluded.';

  @override
  String get sharingStorageTotalLimit => 'Total evictable cache limit';

  @override
  String get sharingStorageOverrides => 'Per-person and per-tag overrides';

  @override
  String get sharingNoLimit => 'No limit';

  @override
  String sharingRetentionDays(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count days',
      one: '$count day',
    );
    return '$_temp0';
  }

  @override
  String get sharingStorageAgeHelp =>
      'Keep posts up to this age. For about four months, use 120 days. Blank applies no age limit; existing item limits still apply.';

  @override
  String get sharingStorageTotalField => 'Total evictable cache (MiB)';

  @override
  String get sharingStorageTotalHelp =>
      'Combined signed-event content and evictable media in MiB. Blank means unlimited. Own/protected content, indexes, and database overhead are excluded, so this is a logical cache budget rather than a hard physical disk-size cap.';

  @override
  String get sharingBandwidthTitle => 'Sharing bandwidth';

  @override
  String get sharingUploadRateHint =>
      'Blank = unmanaged. Limits uploads to peers; the total daily traffic cap below still applies.';

  @override
  String get sharingUploadRateKb => 'Upload limit (KiB/s)';

  @override
  String get sharingUploadRateInvalid =>
      'Enter a non-negative whole number, or leave blank.';

  @override
  String get sharingSaveBandwidth => 'Save bandwidth';

  @override
  String get sharingResetDefaults => 'Reset sharing defaults';

  @override
  String get sharingResetConfirmation =>
      'Replace sharing rules and upload bandwidth with defaults? Retention, storage, daily traffic, and metered settings are unchanged.';

  @override
  String get sharingResetDone => 'Sharing defaults restored.';

  @override
  String get sharingTabRules => 'Rules';

  @override
  String get sharingTabContent => 'Content';

  @override
  String get sharingTabActivity => 'Activity';

  @override
  String get sharingTabDevices => 'Devices';

  @override
  String get sharingRefresh => 'Refresh sharing status';

  @override
  String get sharingRetry => 'Retry';

  @override
  String sharingError(String error) {
    return 'Sharing data could not be loaded: $error';
  }

  @override
  String get sharingServing => 'Serving';

  @override
  String get sharingPaused => 'Serving paused';

  @override
  String sharingPosture(String posture) {
    return 'Device posture: $posture';
  }

  @override
  String sharingRelayCount(int connected, int known) {
    return 'Relays: $connected connected / $known known';
  }

  @override
  String sharingDailyUsage(String used, String cap) {
    return 'Usage today: $used / $cap';
  }

  @override
  String sharingQueueUsage(int active, int capacity) {
    return 'Active transfers: $active / $capacity';
  }

  @override
  String get sharingPlaneEvents => 'Events';

  @override
  String get sharingPlaneMedia => 'Media';

  @override
  String get sharingPlaneSync => 'Synchronization';

  @override
  String get sharingPlaneMirror => 'Public mirrors';

  @override
  String get sharingPlaneAll => 'Events + media';

  @override
  String sharingMirrorCounts(int pending, int uploaded, int failed) {
    return '$pending pending · $uploaded uploaded · $failed failed';
  }

  @override
  String sharingActiveCount(int count) {
    return '$count active';
  }

  @override
  String sharingLastSuccess(String time) {
    return 'last success $time';
  }

  @override
  String get sharingNever => 'never';

  @override
  String get sharingCoverageTitle => 'Archive coverage';

  @override
  String sharingCoverageDiscovered(int count) {
    return '$count verified events held (locally discovered archive)';
  }

  @override
  String sharingCoverageCheckpoint(int held, int target) {
    return '$held / $target checkpoint events held';
  }

  @override
  String sharingMediaHeld(int held, int referenced, String bytes) {
    return 'Media: $held / $referenced referenced objects verified · $bytes';
  }

  @override
  String sharingMediaPinned(int count) {
    return '$count media objects pinned';
  }

  @override
  String get sharingStateServing => 'serving';

  @override
  String get sharingStateDegraded => 'degraded';

  @override
  String get sharingStatePaused => 'paused';

  @override
  String get sharingStateStarting => 'starting';

  @override
  String get sharingStateOff => 'off';

  @override
  String get sharingStateActive => 'active';

  @override
  String get sharingStateMirrored => 'mirrored';

  @override
  String get sharingStateUnknown => 'unknown';

  @override
  String get sharingClassDiscovery => 'Discovery';

  @override
  String get sharingClassEvents => 'Event bytes';

  @override
  String get sharingClassMedia => 'Media bytes';

  @override
  String get sharingRulesIntro =>
      'Rules are evaluated top to bottom. The first matching resource and audience wins. Global device and data-saver limits still apply.';

  @override
  String get sharingSimple => 'Simple';

  @override
  String get sharingAdvanced => 'Advanced';

  @override
  String get sharingPresets => 'Safe starting points';

  @override
  String get sharingPresetPersonal => 'Personal archive + family devices';

  @override
  String get sharingPresetKnown => 'Known peers only';

  @override
  String get sharingPresetDiscovery => 'Discovery only';

  @override
  String get sharingPolicyEnabled => 'Enable sharing rules';

  @override
  String get sharingGlobalLimits => 'Global serving limits';

  @override
  String get sharingMaxConcurrent => 'Max concurrent transfers';

  @override
  String get sharingPerPeerConcurrent => 'Max per requester';

  @override
  String get sharingUploadRate => 'Upload MiB/s (0 = unmanaged)';

  @override
  String get sharingAddRule => 'Add rule';

  @override
  String get sharingEditRule => 'Edit rule';

  @override
  String get sharingDeleteRule => 'Delete rule';

  @override
  String get sharingMoveUp => 'Move rule up';

  @override
  String get sharingMoveDown => 'Move rule down';

  @override
  String get sharingSavePolicy => 'Save policy';

  @override
  String get sharingSaving => 'Saving…';

  @override
  String get sharingPolicySaved => 'Sharing policy saved.';

  @override
  String sharingPolicySaveFailed(String error) {
    return 'Policy could not be saved: $error';
  }

  @override
  String get sharingNoRules =>
      'No sharing rules. No content bytes will be served until you add one or apply a preset.';

  @override
  String get sharingSimulator => 'Policy simulator';

  @override
  String get sharingSimulate => 'Simulate';

  @override
  String get sharingSimulationResult => 'Effective decision';

  @override
  String get sharingRequester => 'Requester pubkey';

  @override
  String get sharingRequestClass => 'Request class';

  @override
  String get sharingResourceAuthor => 'Resource author (optional)';

  @override
  String get sharingResourceTag => 'Resource tag (optional)';

  @override
  String get sharingResourceBytes => 'Object / requested bytes (optional)';

  @override
  String sharingDecisionReason(String reason) {
    return 'Reason: $reason';
  }

  @override
  String get sharingNoMatchedRule =>
      'No rule matched; content bytes are denied.';

  @override
  String sharingDecisionAllowance(int items, String bytes) {
    return 'Allowance: $items items, $bytes';
  }

  @override
  String sharingDiscoverAllowed(bool allowed) {
    return 'Discovery allowed: $allowed';
  }

  @override
  String get sharingRuleId => 'Rule ID';

  @override
  String get sharingResourceScope => 'Resource scope';

  @override
  String get sharingResourceValue => 'Resource value';

  @override
  String get sharingResourcePlane => 'Resource plane';

  @override
  String get sharingMaxAgeDays => 'Maximum age in days (optional)';

  @override
  String get sharingMaxObjectMb => 'Maximum object MiB (optional)';

  @override
  String get sharingAudienceKind => 'Audience';

  @override
  String get sharingAudienceValue => 'Audience ID';

  @override
  String get sharingAudiencePeople => 'Pubkeys, comma-separated';

  @override
  String get sharingTrustedTag => 'Trust topic tag';

  @override
  String get sharingTrustThreshold => 'Minimum trust percent (1–100)';

  @override
  String get sharingDiscover => 'Allow discovery / Have responses';

  @override
  String get sharingServe => 'Serve content bytes';

  @override
  String get sharingMirror => 'Mirror matching public media';

  @override
  String get sharingMirrorWarning =>
      'Public mirrors are not limited by this rule\'s audience. Only peer serving uses that audience.';

  @override
  String get sharingKeep => 'Retain this scope indefinitely';

  @override
  String get sharingSubscribe => 'Acquire new content in this scope';

  @override
  String sharingCollectionFailed(String error) {
    return 'Sharing rule was edited, but retention/subscription setup failed: $error';
  }

  @override
  String get sharingLimits => 'Rolling allowance';

  @override
  String get sharingLimitItems => 'Items per window (optional)';

  @override
  String get sharingLimitBytesMb => 'MiB per window (optional)';

  @override
  String get sharingLimitWindowHours => 'Window hours';

  @override
  String get sharingPerRequester => 'Apply allowance per requester/family';

  @override
  String get sharingPoolItems => 'Shared-pool items (optional)';

  @override
  String get sharingPoolBytesMb => 'Shared-pool MiB (optional)';

  @override
  String get sharingPoolWindowHours => 'Shared-pool window hours';

  @override
  String sharingInvalidForm(String error) {
    return 'Check the rule settings: $error';
  }

  @override
  String get sharingCancel => 'Cancel';

  @override
  String get sharingApply => 'Apply';

  @override
  String get sharingContentIntro =>
      'Retained, shareable, seeding, actively served, and mirrored are different states. Missing media includes referenced objects whose bytes are absent or corrupt.';

  @override
  String get sharingContentTag => 'Filter by tag (optional)';

  @override
  String get sharingFilter => 'Content state';

  @override
  String get sharingFilterAll => 'All content';

  @override
  String get sharingFilterMissing => 'Missing bytes';

  @override
  String get sharingFilterNotShareable => 'Not shareable';

  @override
  String get sharingFilterSeeding => 'Seeding';

  @override
  String get sharingFilterActive => 'Actively serving';

  @override
  String get sharingFilterMirrorFailed => 'Mirror failed';

  @override
  String get sharingFilterProtected => 'Protected / specialized';

  @override
  String get sharingContentApplyFilter => 'Apply filters';

  @override
  String get sharingContentEmpty => 'No content matches this view.';

  @override
  String get sharingRetained => 'retained';

  @override
  String get sharingNotRetained => 'not retained';

  @override
  String get sharingShareable => 'shareable';

  @override
  String get sharingNotShareable => 'not shareable';

  @override
  String get sharingSeeding => 'seeding';

  @override
  String get sharingProtected => 'protected / specialized';

  @override
  String get sharingMedia => 'Media';

  @override
  String get sharingEvent => 'Event';

  @override
  String sharingBytesServed(String bytes) {
    return 'served $bytes';
  }

  @override
  String sharingLastServed(String time) {
    return 'last served $time';
  }

  @override
  String sharingMirrorState(String state) {
    return 'mirror: $state';
  }

  @override
  String get sharingActivityIntro =>
      'Local observations only. No requester history or transfer log is published.';

  @override
  String get sharingDirectionAll => 'Both directions';

  @override
  String get sharingDirectionOut => 'Serving others';

  @override
  String get sharingDirectionIn => 'Fetched from others';

  @override
  String get sharingActivityEmpty => 'No transfer observations yet.';

  @override
  String sharingActivityRule(String rule) {
    return 'rule: $rule';
  }

  @override
  String sharingActivityItems(int count) {
    return '$count items';
  }

  @override
  String get sharingDevicesIntro =>
      'Availability devices use independent keys enrolled by your social identity. Presence is evidence, not a service-level guarantee.';

  @override
  String get sharingAddDevice => 'Add availability device';

  @override
  String get sharingDevicePairingIntro =>
      'Run the proof command on hyfaed, then paste its JSON here. The first run creates ./hyfaed-data and asks for a new device password. The app signs the roster with your social key; no master recovery phrase is needed.';

  @override
  String get sharingDeviceId => 'Device label';

  @override
  String get sharingDeviceProofCommand => '1. Run on hyfaed';

  @override
  String get sharingDeviceProofPaste => '2. Paste device proof JSON';

  @override
  String get sharingEnrollDevice => 'Sign & enroll';

  @override
  String sharingDeviceActionFailed(String error) {
    return 'Device update failed: $error';
  }

  @override
  String get sharingRevokeDevice => 'Revoke device';

  @override
  String sharingRevokeConfirmation(String device) {
    return 'Revoke $device? It will stop serving for this family. Copy the new roster to every remaining node.';
  }

  @override
  String get sharingRosterHandoff => 'Update hyfaed roster';

  @override
  String get sharingRosterInstructions =>
      'The signed roster is published. Replace availability.roster in each hyfaed config with this complete JSON object, then restart the daemon.';

  @override
  String get sharingRosterCopy => 'Copy roster JSON';

  @override
  String get sharingRosterCopied => 'Roster JSON copied.';

  @override
  String get sharingRosterCopyFailed => 'Could not copy roster JSON.';

  @override
  String get sharingNoDevices => 'No availability devices enrolled.';

  @override
  String sharingRosterVersion(int version) {
    return 'Roster version: $version';
  }

  @override
  String get sharingDeviceRevoked => 'revoked';

  @override
  String sharingDeviceCapabilities(String capabilities) {
    return 'Capabilities: $capabilities';
  }

  @override
  String sharingDevicePresence(String time) {
    return 'Presence: $time';
  }

  @override
  String sharingDeviceLastSuccess(String time) {
    return 'Last successful transfer: $time';
  }

  @override
  String get sharingEventId => 'Event ID (optional)';

  @override
  String get sharingMediaId => 'Media SHA-256 (optional)';
}
