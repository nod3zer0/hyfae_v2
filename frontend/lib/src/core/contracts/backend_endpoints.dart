/// The wire contract's single home on the Dart side (ticket 33's
/// discipline): every `module:` and `operation:` string the app sends over
/// the FFI boundary lives here as a constant. Call sites reference the
/// constants; a conformance test both checks every pair against
/// `frontend/BACKEND_API.json` (the registry-generated manifest) and fails
/// on any literal `module:`/`operation:` string found outside this file —
/// freehand strings are how the old engine's frontend drifted 70 ops from
/// the backend's 46 with both suites green.
///
/// `moduleOps` is the canonical pairing: module ID → every op constant the
/// app can send on it. The conformance test walks it against the manifest;
/// the companion Go test parses it to surface registry ops the UI never
/// wires (the "unused half" — warnings, never failures).
abstract final class BackendEndpoints {
  // ── module IDs ─────────────────────────────────────────────────────────

  static const String postModule = 'post';
  static const String commentModule = 'comment';
  static const String ratingModule = 'rating';
  static const String followModule = 'follow';
  static const String relayModule = 'relay';
  static const String rendezvousModule = 'rendezvous';
  static const String mediaModule = 'media';
  static const String identityModule = 'identity';
  static const String topicModule = 'topic';
  static const String dmModule = 'dm';
  static const String notificationModule = 'notification';
  static const String moderationModule = 'moderation';
  static const String retentionModule = 'retention';
  static const String storageModule = 'storage';
  static const String sharingModule = 'sharing';
  static const String profileModule = 'profile';
  static const String calendarModule = 'calendar';
  static const String circleModule = 'circle';
  static const String syncModule = 'sync';

  // ── post / feed (the v3 post module) ────────────────────────────────────

  static const String postFeedGet = 'feed';
  static const String postGeoFeed = 'geoFeed';

  // ADR 0031 read state: FeedScreen reports cards that stay at least 90%
  // visible for 500ms, batched into one command. The feed then drops
  // already-read posts, with a fallback when the unread pool cannot fill it.
  static const String postMarkRead = 'markRead';

  // The bounded cold-start discovery ring (implicit-endorsement ticket 05):
  // stranger kind:1 posts sampled by the third pump sub, flagged in
  // storage and excluded from every ordinary feed.
  static const String postDiscoveryFeed = 'discoveryFeed';
  static const String postCreate = 'create';
  static const String postRepublish = 'republish';
  static const String postRepost = 'repost';
  // feed-integrity ticket 06: one reposter's boost acts joined back to
  // held notes — the profile's Boosts section read.
  static const String postBoosts = 'boosts';
  static const String postGet = 'get';

  // Mention backlinks for people referenced by held posts.
  static const String postMentions = 'mentions';

  // Tag census (ui-rework ticket 10): every flat tag on held posts with
  // its post count — the tag rail's counts and the tag browser's data.
  static const String postTagCounts = 'tagCounts';
  // The subscription home's new-state input (the sweep's Q3/Q9): the
  // newest held post's timestamp per tag.
  static const String postTagNewest = 'tagNewest';

  // Trending tags (feed tailoring): the census's recency-windowed
  // sibling — which tags the posts this node HOLDS carry inside the
  // window, busiest first. A local truth, never a global trending
  // claim; the surfaces reading it scope their copy to the local view.
  static const String postTrendingTags = 'trendingTags';

  // Objects census (the objects feature): the same recency-windowed
  // read over link objects (r tags) and media hashes (imeta sha256s),
  // busiest first across both kinds. Blocked rows arrive flagged, not
  // dropped.
  static const String postTrendingObjects = 'trendingObjects';
  // Device-local object verdicts (the objects feature, grilling Q10):
  // strike one link or media hash from the census and its feed slice.
  // Lighter than blockTag by design: no purge, no ingest gate.
  static const String postBlockObject = 'blockObject';
  static const String postUnblockObject = 'unblockObject';
  static const String postBlockedObjects = 'blockedObjects';

  // Tag suggestion (tag-suggestion ticket 02): the KNN ranker over the
  // device's own ingested corpus. Answers empty on every model-side
  // absence (no model, OOV draft, empty corpus) — never an error the
  // composer must handle. The suggesthost sibling's storeModel op is
  // deliberately NOT a constant here: the manifest only covers the
  // standard manifest's modules, so the conformance gate cannot see
  // composition-root siblings (the relayhost pattern).
  static const String postSuggestTags = 'suggestTags';

  // Tag block (wayfinder ticket 03): the personal, local-only verdict
  // that never stores content carrying a tag. blockTag purges held
  // content (own posts excepted) and arms the ingest gate; unblockTag
  // removes the verdict, lossily. fetchById is the dead-reference
  // rescue ("fetch it anyway"); tombstone is the read that names the
  // blocked tag behind a missing post.
  static const String postBlockTag = 'blockTag';
  static const String postUnblockTag = 'unblockTag';
  static const String postFetchById = 'fetchById';
  static const String postTombstone = 'tombstone';
  static const String postEditions = 'editions';

  // The block-and-report ticket 03 verdict set (the post options'
  // block/mute sheet): the author block (store tier for a person —
  // purge plus ingest gate), the tag mute (reading tier for a topic —
  // arrivals refused, held rows read-excluded, nothing deleted), and
  // the per-author tag cross of both tiers. blockedAuthorVerdicts and
  // authorTagVerdicts are the hidden log's list reads.
  static const String postBlockAuthor = 'blockAuthor';
  static const String postUnblockAuthor = 'unblockAuthor';
  static const String postBlockedAuthors = 'blockedAuthors';
  static const String postBlockedAuthorVerdicts = 'blockedAuthorVerdicts';
  static const String postMuteTag = 'muteTag';
  static const String postUnmuteTag = 'unmuteTag';
  static const String postMutedTags = 'mutedTags';
  static const String postBlockTagFrom = 'blockTagFrom';
  static const String postUnblockTagFrom = 'unblockTagFrom';
  static const String postMuteTagFrom = 'muteTagFrom';
  static const String postUnmuteTagFrom = 'unmuteTagFrom';
  static const String postAuthorTagVerdicts = 'authorTagVerdicts';

  // Author-initiated delete (post-lifecycle ticket 02): signs and
  // publishes a NIP-09 kind:5 naming the post, then removes it (and its
  // held comment tree, foreign comments included) locally.
  static const String postDelete = 'delete';

  // The pinned-notes ops (pins-and-saves ticket 01): saves and
  // evidence pins, plus the deletion-ask flow the pin protection
  // feeds the notification centre.
  static const String postPinNote = 'pinNote';
  static const String postUnpinNote = 'unpinNote';
  static const String postSavedList = 'savedList';
  static const String postPinState = 'pinState';
  static const String postPinDeletionAsks = 'pinDeletionAsks';
  static const String postAnswerDeletionAsk = 'answerDeletionAsk';
  static const String postPersonContent = 'personContent';

  // kind-0 profile metadata (kind-0-profiles ticket 03): NIP-01 names
  // and avatars, ingested from the standard kind-0 event.
  static const String profileGet = 'get';
  static const String profileSet = 'set';
  static const String profileFetch = 'fetch';

  // ── comment ─────────────────────────────────────────────────────────────

  static const String commentList = 'list';
  static const String commentCreate = 'create';
  static const String commentActiveThreads = 'activeThreads';

  // ── calendar (NIP-52 local events and RSVPs) ────────────────────────────
  static const String calendarCreate = 'create';
  static const String calendarGet = 'get';
  static const String calendarFeed = 'feed';
  static const String calendarAgenda = 'agenda';
  static const String calendarAttendees = 'attendees';
  static const String calendarDelete = 'delete';
  static const String calendarRsvp = 'rsvp';
  static const String calendarProximityAlerts = 'proximityAlerts';
  static const String calendarSetProximityAlert = 'setProximityAlert';
  static const String calendarDeleteProximityAlert = 'deleteProximityAlert';

  static const String circleCreate = 'create';
  static const String circleList = 'list';
  static const String circleInvite = 'invite';
  static const String circleRespondInvitation = 'respondInvitation';
  static const String circleRequestMembership = 'requestMembership';
  static const String circleReviewMembershipRequest = 'reviewMembershipRequest';
  static const String circleMembershipState = 'membershipState';
  static const String circleSetRole = 'setRole';
  static const String circleRemoveMember = 'removeMember';
  static const String circleRequestKey = 'requestKey';
  static const String circleSetOutboundSharing = 'setOutboundSharing';
  static const String circleShare = 'share';
  static const String circlePost = 'post';
  static const String circleComment = 'comment';
  static const String circleBoost = 'boost';
  static const String circleRate = 'rate';
  static const String circleFeed = 'feed';
  static const String circlePutMedia = 'putMedia';
  static const String circleMedia = 'media';

  static const String syncDevice = 'device';
  static const String syncDevices = 'devices';
  static const String syncConflicts = 'conflicts';
  static const String syncConflictReview = 'conflict.review';
  static const String syncUpsert = 'upsert';
  static const String syncList = 'list';

  // ── rating ──────────────────────────────────────────────────────────────

  static const String ratingRate = 'rate';
  static const String ratingGet = 'get';
  static const String ratingFollowedAgreements = 'followedAgreements';
  static const String ratingDispute = 'dispute';
  static const String ratingDisputesFor = 'disputesFor';
  static const String ratingResolveDispute = 'resolveDispute';
  static const String ratingHistory = 'history';

  // trust-surfacing ticket 01: the per-tag author-trust reads. The
  // batched trust lookup behind the profile radar and the post card's
  // tag-chip expertise numbers; followedTrustOf is the own-profile radar
  // (how followed public peers report trusting self).
  static const String ratingTrustForPerson = 'trustForPerson';
  static const String ratingTrust = 'trust';
  static const String ratingSetTrust = 'setTrust';
  static const String ratingFollowedTrustOf = 'followedTrustOf';
  static const String ratingSelfVector = 'selfVector';

  // The trust-breakdown sheet's read (rating.trustBreakdown): the
  // per-sender fan-in rows behind the fused score trustForPerson
  // reports - own cell, per-peer trust weight and discounted
  // contribution, fused total - for the "why this number" map.
  static const String ratingTrustBreakdown = 'trustBreakdown';

  // Shared reversible tag-alias declarations, trust-ranked previews, local
  // acceptance/dismissal/removal, signed own withdrawals, and display choice.
  // aliasesFor remains the raw-declaration compatibility read; management
  // uses aliasOverview so foreign declarations never imply acceptance.
  static const String ratingDeclareAlias = 'declareAlias';
  static const String ratingAliasOverview = 'aliasOverview';
  static const String ratingAliasPreview = 'aliasPreview';
  static const String ratingAcceptAliases = 'acceptAliases';
  static const String ratingDismissAliases = 'dismissAliases';
  static const String ratingUndoDismissAlias = 'undoDismissAlias';
  static const String ratingRemoveAliases = 'removeAliases';
  static const String ratingUndoRemoveAliases = 'undoRemoveAliases';
  static const String ratingWithdrawAlias = 'withdrawAlias';
  static const String ratingSetAliasDisplay = 'setAliasDisplay';

  // ── follow ──────────────────────────────────────────────────────────────

  static const String followList = 'list';
  static const String followAdd = 'add';
  static const String followRemove = 'remove';
  static const String followPerson = 'person';

  // ── relay ───────────────────────────────────────────────────────────────

  static const String relayList = 'list';
  static const String relayMap = 'map';
  static const String relayAdd = 'add';
  static const String relayRemove = 'remove';
  static const String relaySetType = 'set_type';
  static const String relaySetEnabled = 'set_enabled';
  static const String relaySetProfile = 'set_profile';
  static const String relaySetServeCapacity = 'set_serve_capacity';
  static const String relayState = 'state';

  // ── rendezvous / wantlist (archive mode) ────────────────────────────────

  static const String rendezvousCoverageGet = 'coverage.get';
  static const String rendezvousWantlistBroadcast = 'wantlist.broadcast';

  // The visible contribution summary (ticket 05's fn:contribution axis):
  // this node's own served count plus per-peer decayed serving scores.
  // The visibility screens' design rides with that effort; this records
  // the seam so the op is reachable from Dart.
  static const String rendezvousContribution = 'contribution';
  static const String rendezvousPeopleActiveInTag = 'people.activeInTag';
  // People recommendations (follow-suggestions ticket 01): mutual
  // connections and shared-tag activity from local evidence only.
  static const String rendezvousPeopleRecommend = 'people.recommend';

  // The network map's one read (network-map-v2 ticket 01): the people
  // this node knows (follows union trust targets) with names, trust
  // axes, self's own agreement averages, their advertised NIP-65
  // relay edges, and self's own relays.
  static const String rendezvousGraph = 'graph';
  static const String rendezvousStudySnapshot = 'studySnapshot';
  static const String rendezvousStudyCohort = 'studyCohort';

  // The participation snapshot (relays-as-trackers ticket 05): the
  // exchange ratios the serving panel and the queue's classes read. It
  // used to sit in the module-ID block above — an operation among
  // module ids, the exact misfile that made moduleOps miss it.
  static const String participationGet = 'participation';
  // Notice coverage (notification-forwarding / network-view ticket 11):
  // the covered-set gate's verdict as THIS viewer computed it — per
  // covered subject, the qualifying claimants and the relays their
  // notices publish to. A read-only projection of NetworkView memory
  // (claims, presence, trust-gated adoption all live there; nothing
  // persisted), so the answer is honest about being local: "who covers
  // this subject for me, right now" — never a global claim. Empty is a
  // valid day-zero answer, not an error.
  static const String rendezvousNoticeCoverage = 'noticeCoverage';

  // ── search (the unified search surface, user-search ticket 01) ──────────

  // One op over every module's searchable domain: {query, scopes,
  // limit, askNetwork?} -> {people, posts, tags, articles} sections. An
  // explicit ask publishes content wants for the selected post/article scopes;
  // people retain the name-search want via rendezvous.wantlist.broadcast. The
  // wantlist broadcast rides rendezvous.wantlist.broadcast with
  // type "name-search" — same wire op as every other variant.
  static const String searchModule = 'search';

  // Link previews (the objects feature, grilling Q11/Q12): the backend
  // module fetches and caches OG metadata for link objects; the app
  // never fetches the open internet itself.
  static const String previewModule = 'preview';
  static const String previewGet = 'get';
  static const String searchQuery = 'query';

  // The standing-queries read (the search-visibility ticket): the live
  // user-initiated search wants the network layer tracks, each with what
  // it has gathered so far. The requests screen's Search-queries section
  // and its per-row "what it gathered" expansion read through it.
  static const String searchStandingQueries = 'standingQueries';

  // ── media (the v3 media plane, ticket 21 — the old engine's
  // media.config.get/set Blossom-toggle ops are gone; the plane's source
  // walk is the fixed policy, not a user preference) ─────────────────────

  static const String mediaPut = 'put';
  static const String mediaGet = 'get';
  static const String mediaPin = 'pin';
  static const String mediaUnpin = 'unpin';
  static const String mediaStats = 'stats';
  static const String mediaTransportGet = 'transport.get';
  static const String mediaTransportSet = 'transport.set';
  // The upload outbox (wasm-e2e ticket 02's store->respond reorder):
  // the put's mirror fan-out runs in the background; the outbox is the
  // reader's window onto it.
  static const String mediaOutboxList = 'outbox.list';
  static const String mediaOutboxGet = 'outbox.get';
  static const String mediaOutboxRetry = 'outbox.retry';
  static const String mediaOutboxCancel = 'outbox.cancel';

  // ── identity ───────────────────────────────────────────────────────────
  //
  // There is deliberately no create / import / unlock / lock op here: a
  // passphrase is an input to the node existing at all, so those four are
  // `hy_init` config fields (see BootRequest) and the answers arrive as a boot
  // failure's reason. ADR 0037 records why, and why the account sheet's
  // "log out" is engine.shutdown() rather than a call.

  static const String identityWhoami = 'whoami';

  /// The account's own report: pubkey, npub, where its key is held
  /// (`custody`), whether `reveal` can show a phrase, and whether a legacy
  /// plaintext key is still lying around. Never `locked`/`no-account` — a
  /// locked device has no engine to answer this.
  static const String identityState = 'state';

  /// Hands back the recovery phrase of the account that is open. The one
  /// operation on this list that exports something unrecoverable if stolen,
  /// which is why it refuses for an extension identity and is logged as an act.
  static const String identityReveal = 'reveal';

  /// The account key as a NIP-49 `ncryptsec`: the key itself, sealed under a
  /// password the caller chooses at this moment and not under the startup
  /// passphrase (ADR 0040 explains why pinning them together would make every
  /// backup quietly stale the first time the passphrase is changed). Refusals
  /// travel in the payload as `reason`, like changePassword's.
  ///
  /// This is the one op on the list whose request carries a secret, which is why
  /// the log never sees a request payload (see the guard in
  /// test/secret_store_guard_test.dart) and why the password field is obscured.
  static const String identityExportEncrypted = 'exportEncrypted';

  /// Re-seals the device key under a new passphrase. A refusal travels in the
  /// payload (`changed`/`reason`), not as a transport error, so the form can
  /// redden the right field; on the browser tier a success also carries the new
  /// envelope for the host to store.
  static const String identityChangePassword = 'changePassword';

  // ── dm (direct messages, ticket 31 phase 2 / ADR 0025) ────────────────

  static const String dmSend = 'send';
  static const String dmHistory = 'history';
  static const String dmConversations = 'conversations';

  // ── notification (the notification center, lvp-finishing ticket 01) ────

  static const String notificationList = 'list';
  static const String notificationMarkRead = 'markRead';

  /// The frontend's own failure record (the follow-timeout ticket): an
  /// action the UI attempted that failed — the class of event no module
  /// ever sees, because the action never reached a module handler.
  static const String notificationRaise = 'raise';

  // ── moderation (baseline flags, ADR 0022 / backend ticket 14) ──────────
  //
  // report-only surface (ui-rework ticket 06): flag attaches a NIP-32
  // kind:1985 label; postLabels renders the trusted/untrusted split.
  // friendFlags exists on the backend but stays unwired (parked in the
  // ui-rework map) — it prompts a trust decision, which is rating-UI
  // territory the map keeps out of scope.

  static const String moderationFlag = 'flag';
  static const String moderationTagPost = 'tagPost';
  static const String moderationPostLabels = 'postLabels';
  // The card tier's page batch (the sweep's performance H6, ticket 11):
  // one call classifies every card on a page; the per-post read stays
  // the sheets' shape.
  static const String moderationPostLabelsBatch = 'postLabelsBatch';
  static const String moderationFriendFlags = 'friendFlags';

  // ── moderation, wayfinder ticket 02 (the vote tally) ─────────────────────
  //
  // vote answers the middle tier's agree/disagree question: a signed
  // kind:8805 event that applies the label for the voter and moves the
  // flagger's flagging-trust (disagree is the distributed undo).
  // getEffects/setEffects are the acting-effects kill-switch (blur,
  // hide, detach off; badges only).

  static const String moderationVote = 'vote';
  static const String moderationGetEffects = 'getEffects';
  static const String moderationCwSettingsGet = 'cwSettings.get';
  static const String moderationCwCategories = 'cwCategories';
  static const String moderationCwSettingsSet = 'cwSettings.set';
  static const String moderationEffectPrefsGet = 'effectPrefs.get';
  static const String moderationEffectPrefsSet = 'effectPrefs.set';
  static const String moderationSetEffects = 'setEffects';

  // ── moderation, block-and-report ticket 01 (person mute) ────────────────
  //
  // mute/unmute/mutes: the local-authoritative personal hide list. A
  // mute is this device's reading choice, kept locally and never
  // published — the muted person is not told, nothing of theirs is
  // deleted.

  static const String moderationMute = 'mute';
  static const String moderationUnmute = 'unmute';
  static const String moderationMutes = 'mutes';

  // Transparency ticket 01: one read-only log of standing personal
  // verdicts. Its rows name the existing unmute/unblockTag writes;
  // there is deliberately no hidden-log-specific undo endpoint.
  static const String moderationHiddenLog = 'hiddenLog';
  static const String moderationSetLabelSuppression = 'setLabelSuppression';
  static const String moderationUnflag = 'unflag';

  // ── moderation, block-and-report ticket 02 (person labels) ──────────────
  //
  // flagPerson/personFlags: the social verdict on a person — a
  // kind:1985 NIP-32 label whose target is a p tag (the profile-label
  // form), surfaced through the same trust-weighted machinery as
  // post labels. The report is signed and public; the mute above is
  // the personal, silent half.

  static const String moderationFlagPerson = 'flagPerson';
  static const String moderationPersonFlags = 'personFlags';
  static const String moderationPersonFlagInbox = 'personFlagInbox';
  static const String moderationVotePerson = 'votePerson';

  // Connected moderation (ADR 0060): account evidence, curated-list curation
  // over existing reports, local list policies, and custom label definitions.
  static const String moderationNetworkContext = 'networkContext';
  static const String moderationReportDetail = 'reportDetail';
  static const String moderationReportResponse = 'reportResponse';
  static const String moderationCuratedListSave = 'curatedList.save';
  static const String moderationCuratedListIndex = 'curatedList.index';
  static const String moderationCuratedListGet = 'curatedList.get';
  static const String moderationCuratedListPropose = 'curatedList.propose';
  static const String moderationCuratedListDecide = 'curatedList.decide';
  static const String moderationCuratedListSubscribe = 'curatedList.subscribe';
  static const String moderationCuratedListException = 'curatedList.exception';
  static const String moderationLabelDefinitionSave = 'labelDefinition.save';
  static const String moderationLabelDefinitionList = 'labelDefinition.list';

  // moderation-ux tickets 05/06: local hard gates over a labeler's
  // influence, and the viewer-relative roster/detail reads behind them.
  static const String moderationSetFlaggerExclusion = 'setFlaggerExclusion';
  static const String moderationFlaggerRoster = 'flaggerRoster';
  static const String moderationFlaggerDetail = 'flaggerDetail';

  // ── moderation, moderation-standing tickets 04/05 (roles) ───────────────
  //
  // flaggerPolicy.get/set: the device-local role kv, one role today
  // ("excluded") — the private, unpublished switch. setVouches: the
  // published judgment — signs + publishes a kind:11005 vouch edition
  // and upserts the SELF row; whole-set replace, empty = retract-all.
  // realPersonStanding/attestRealPerson: the real-person attestation
  // read and write (badge only, no gates).

  static const String moderationFlaggerPolicyGet = 'flaggerPolicy.get';
  static const String moderationFlaggerPolicySet = 'flaggerPolicy.set';
  static const String moderationSetVouches = 'setVouches';
  static const String moderationVouchesGet = 'vouches.get';
  static const String moderationRealPersonStanding = 'realPersonStanding';
  static const String moderationAttestRealPerson = 'attestRealPerson';

  // media-flags ticket 01: x-targeted NIP-32 labels on one attachment hash.
  static const String moderationFlagMedia = 'flagMedia';
  static const String moderationMediaFlags = 'mediaFlags';
  // The URL half of the objects feature's label leg (grilling Q10):
  // the hash leg above already covers media objects.
  static const String moderationFlagObject = 'flagObject';
  static const String moderationObjectFlags = 'objectFlags';
  static const String moderationMediaTagSuggestions = 'mediaTagSuggestions';

  // ── moderation, key-custody ticket 04/05 (compromise and migration) ─────
  //
  // All three statements are kind:1985 profile labels in the `annotation`
  // namespace (docs/nips/compromise-and-migration.md), so they ride flagPerson's
  // ingest route, its storage table and its trust weighting. What differs is who
  // signs what:
  //
  //   declareCompromised  this key, about itself, and there is no matching
  //                       "all clear" — the attacker holds the same key, so any
  //                       retraction path is his too. Recovery is by migration.
  //   claimMigration      this key saying it continues an older one.
  //   attestMigration     somebody else's key saying they believe that claim;
  //                       its weight is only ever each reader's own trust.
  //   identityStatus      the read, derived per viewer from the signatures this
  //                       device holds plus this device's trust. Never a stored
  //                       verdict, and never supplied by the account described.

  static const String moderationDeclareCompromised = 'declareCompromised';
  static const String moderationClaimMigration = 'claimMigration';
  static const String moderationAttestMigration = 'attestMigration';
  static const String moderationIdentityStatus = 'identityStatus';

  // ── retention (cache budgets, implicit-endorsement ticket 04) ───────────

  static const String retentionGet = 'get';
  static const String retentionSet = 'set';
  static const String retentionRun = 'run';
  static const String retentionPreview = 'preview';
  static const String retentionApply = 'apply';
  static const String retentionCancel = 'cancel';
  static const String retentionDiagnostics = 'diagnostics';
  static const String retentionGroupPolicies = 'groupPolicies';
  static const String retentionInterestGet = 'interest.get';
  static const String retentionInterestSet = 'interest.set';
  static const String retentionInterestTouch = 'interest.touch';

  // Notice-subscription ops (notification-forwarding ticket 03): a
  // subscription per subject — subject is the UI vocabulary
  // (person | tag | thread | thread-content) the subscription ops take;
  // one state, subscribed. Distinct storage scopes from the content
  // kinds (exact-tag-notice vs exact-tag), so a notice subscription
  // never widens what the retention policy keeps.
  static const String retentionSubscriptionSet = 'subscription.set';
  static const String retentionSubscriptionRemove = 'subscription.remove';
  static const String retentionSubscriptionList = 'subscription.list';

  // Active-account storage accounting, scoped local cleanup and compaction.
  static const String storageSummary = 'summary';
  static const String storagePeople = 'people';
  static const String storageTags = 'tags';
  static const String storageCategories = 'categories';
  static const String storageMedia = 'media';
  static const String storageRebuildable = 'rebuildable';
  static const String storageProtected = 'protected';
  static const String storageOrphans = 'orphans';
  static const String storagePurgePreview = 'purgePreview';
  static const String storagePurgeExecute = 'purgeExecute';
  static const String storageCompact = 'compact';

  // Resource-aware sharing policy and the unified operator availability reads.
  static const String sharingPolicyGet = 'policy.get';
  static const String sharingPolicySet = 'policy.set';
  static const String sharingPolicyReset = 'policy.reset';
  static const String sharingPolicySimulate = 'policy.simulate';
  static const String sharingStatusGet = 'status.get';
  static const String sharingContentList = 'content.list';
  static const String sharingActivityList = 'activity.list';
  static const String sharingCreatorGet = 'creator.get';
  static const String sharingDeviceProof = 'device.proof';
  static const String sharingDeviceEnroll = 'device.enroll';
  static const String sharingDeviceRevoke = 'device.revoke';

  // ── topic (relay-routing signals, ticket 20) ────────────────────────────

  static const String topicSignal = 'signal';

  /// The relay candidates trusted peers signalled for a tag, WoT-weighted
  /// (ui-rework ticket 10 wires the read). A count of signalers is entry
  /// into the idea space, never a moderation statement.
  static const String topicCandidates = 'candidates';

  /// Retracts the caller's own signal for one relay+tag (a re-issued
  /// kind:30002 edition without the relay — the same replaceable
  /// coordinate, so it replaces rather than appends).
  static const String topicRetract = 'retract';

  // The auto topic-signal opt-in (network-pooling ticket 03): the
  // background worker that re-publishes per-tag top-relay editions at
  // most once a day, only for tags this node has itself posted under.
  static const String topicAutoSignals = 'autoSignals';

  // (The old engine's core.tag.create / core.config.* ops are retired —
  // ticket 29: tags are flat and global with no server-side registry, and
  // settings like pinned tags live in device-local storage instead.)

  // ── net (relay coordination diagnostics) ────────────────────────────────

  /// Composition-root sibling, same exemption as the storeModel note on
  /// postSuggestTags: the net module is registered by the FFI root
  /// (cmd/hyfae_ffi/netstate_host.go), so the generated manifest cannot see
  /// the pair and moduleOps deliberately must not list it — but every call
  /// site still needs the constant, because the freehand-literal rule does
  /// not exempt siblings.
  ///
  static const String netModule = 'net';

  /// state answers the coordination snapshot (relays-as-trackers ticket
  /// 08): counters, reasons and liveness over reading/serving/index, no
  /// payload - the diagnostics screen's Network section polls it while it
  /// is open, and its copy button pastes the wire truth.
  static const String netState = 'state';
  // The surface legs (the surface-following rendezvous): a screen's
  // realtime REQ, stood when the screen opens and dropped when it
  // closes. The id is the screen's token; a re-stand with the same id
  // replaces the leg.
  static const String netSurfaceStand = 'surfaceStand';
  static const String netSurfaceDrop = 'surfaceDrop';
  // Focus mode's registry introspection: the engine's standing module
  // IDs, consulted once at boot to hide disabled modules' surfaces.
  static const String netModules = 'modules';

  /// cancelRequest abandons one outstanding on-demand request named by
  /// {kind, id} (relays-as-trackers ticket 14) - the standing-requests
  /// screen's "stop waiting on this" action. Same host, same exclusion
  /// from moduleOps as netState above.
  static const String netCancelRequest = 'cancelRequest';

  // The resource policy (data saver): the settings screen's read/write,
  // and the device-condition push — metered/charging/battery arrive
  // from the host, never guessed by the engine. Unknown readings fall
  // open (toward full participation), so a host that cannot report
  // battery state never silently silences a node.
  static const String netDataSaverGet = 'dataSaver.get';
  static const String netDataSaverSet = 'dataSaver.set';
  static const String netHostState = 'hostState';

  // ── client-synthesized event namespaces (not registry pairs) ───────────

  /// The FFI bridge and the mock/wasm tiers synthesize events the UI
  /// routes by module/operation shape: decode errors from the transport
  /// bridge, the mock's engine-ready lifecycle ping. These are not
  /// backend registry pairs — moduleOps deliberately does not list them —
  /// but the freehand-literal rule covers them all the same: one home,
  /// referenced everywhere. The old labels rode the retired `core`
  /// namespace (ticket 14's doc-drift item).
  static const String transportEventsModule = 'transport';
  static const String ffiEventsModule = 'ffi';
  static const String transportEventCallback = 'event_callback';
  static const String ffiInitialize = 'initialize';

  // ── the canonical pairing ──────────────────────────────────────────────

  /// Every (module, operation) pair the app can send, derived from the
  /// constants above. The conformance test checks each against the
  /// generated manifest; keeping this a const map of constant references
  /// (not fresh string literals) means the analyzer ties it to the same
  /// constants call sites use.
  static const Map<String, List<String>> moduleOps = {
    postModule: [
      postFeedGet,
      postGeoFeed,
      postMarkRead,
      postDiscoveryFeed,
      postCreate,
      postRepublish,
      postRepost,
      postBoosts,
      postGet,
      postMentions,
      postTagCounts,
      postTagNewest,
      postTrendingTags,
      postTrendingObjects,
      postBlockObject,
      postUnblockObject,
      postBlockedObjects,
      postSuggestTags,
      postBlockTag,
      postUnblockTag,
      postFetchById,
      postTombstone,
      postEditions,
      postDelete,
      postBlockAuthor,
      postUnblockAuthor,
      postBlockedAuthors,
      postBlockedAuthorVerdicts,
      postMuteTag,
      postUnmuteTag,
      postMutedTags,
      postBlockTagFrom,
      postUnblockTagFrom,
      postMuteTagFrom,
      postUnmuteTagFrom,
      postAuthorTagVerdicts,
      postPinNote,
      postUnpinNote,
      postSavedList,
      postPinState,
      postPinDeletionAsks,
      postAnswerDeletionAsk,
      postPersonContent,
    ],
    commentModule: [commentList, commentCreate, commentActiveThreads],
    calendarModule: [
      calendarCreate,
      calendarGet,
      calendarFeed,
      calendarAgenda,
      calendarAttendees,
      calendarDelete,
      calendarRsvp,
      calendarProximityAlerts,
      calendarSetProximityAlert,
      calendarDeleteProximityAlert,
    ],
    circleModule: [
      circleCreate,
      circleList,
      circleInvite,
      circleRespondInvitation,
      circleRequestMembership,
      circleReviewMembershipRequest,
      circleMembershipState,
      circleSetRole,
      circleRemoveMember,
      circleRequestKey,
      circleSetOutboundSharing,
      circleShare,
      circlePost,
      circleComment,
      circleBoost,
      circleRate,
      circleFeed,
      circlePutMedia,
      circleMedia,
    ],
    syncModule: [
      syncDevice,
      syncDevices,
      syncConflicts,
      syncConflictReview,
      syncUpsert,
      syncList,
    ],
    ratingModule: [
      ratingRate,
      ratingGet,
      ratingFollowedAgreements,
      ratingDispute,
      ratingDisputesFor,
      ratingResolveDispute,
      ratingHistory,
      ratingDeclareAlias,
      ratingAliasOverview,
      ratingAliasPreview,
      ratingAcceptAliases,
      ratingDismissAliases,
      ratingUndoDismissAlias,
      ratingRemoveAliases,
      ratingUndoRemoveAliases,
      ratingWithdrawAlias,
      ratingSetAliasDisplay,
      ratingTrustForPerson,
      ratingTrust,
      ratingSetTrust,
      ratingSelfVector,
      ratingFollowedTrustOf,
      ratingTrustBreakdown,
    ],
    followModule: [followList, followAdd, followRemove, followPerson],
    relayModule: [
      relayList,
      relayMap,
      relayAdd,
      relayRemove,
      relaySetType,
      relaySetEnabled,
      relaySetProfile,
      relaySetServeCapacity,
      relayState,
    ],
    rendezvousModule: [
      rendezvousCoverageGet,
      rendezvousWantlistBroadcast,
      rendezvousContribution,
      rendezvousPeopleActiveInTag,
      rendezvousPeopleRecommend,
      rendezvousGraph,
      rendezvousStudySnapshot,
      rendezvousStudyCohort,
      participationGet,
      rendezvousNoticeCoverage,
    ],
    mediaModule: [
      mediaPut,
      mediaGet,
      mediaPin,
      mediaUnpin,
      mediaStats,
      mediaTransportGet,
      mediaTransportSet,
      mediaOutboxList,
      mediaOutboxGet,
      mediaOutboxRetry,
      mediaOutboxCancel,
    ],
    identityModule: [
      identityWhoami,
      identityState,
      identityReveal,
      identityExportEncrypted,
      identityChangePassword,
    ],
    profileModule: [profileGet, profileSet, profileFetch],
    searchModule: [searchQuery, searchStandingQueries],
    previewModule: [previewGet],
    topicModule: [topicSignal, topicCandidates, topicRetract, topicAutoSignals],
    dmModule: [dmSend, dmHistory, dmConversations],
    notificationModule: [
      notificationList,
      notificationMarkRead,
      notificationRaise,
    ],
    moderationModule: [
      moderationFlag,
      moderationTagPost,
      moderationPostLabels,
      moderationPostLabelsBatch,
      moderationUnflag,
      moderationSetLabelSuppression,
      moderationFriendFlags,
      moderationVote,
      moderationGetEffects,
      moderationSetEffects,
      moderationEffectPrefsGet,
      moderationEffectPrefsSet,
      moderationCwSettingsGet,
      moderationCwSettingsSet,
      moderationCwCategories,
      moderationMute,
      moderationUnmute,
      moderationMutes,
      moderationHiddenLog,
      moderationFlagPerson,
      moderationPersonFlags,
      moderationPersonFlagInbox,
      moderationVotePerson,
      moderationNetworkContext,
      moderationReportDetail,
      moderationReportResponse,
      moderationCuratedListSave,
      moderationCuratedListIndex,
      moderationCuratedListGet,
      moderationCuratedListPropose,
      moderationCuratedListDecide,
      moderationCuratedListSubscribe,
      moderationCuratedListException,
      moderationLabelDefinitionSave,
      moderationLabelDefinitionList,
      moderationSetFlaggerExclusion,
      moderationFlaggerRoster,
      moderationFlaggerDetail,
      moderationFlaggerPolicyGet,
      moderationFlaggerPolicySet,
      moderationSetVouches,
      moderationVouchesGet,
      moderationRealPersonStanding,
      moderationAttestRealPerson,
      moderationFlagMedia,
      moderationMediaFlags,
      moderationFlagObject,
      moderationObjectFlags,
      moderationMediaTagSuggestions,
      moderationDeclareCompromised,
      moderationClaimMigration,
      moderationAttestMigration,
      moderationIdentityStatus,
    ],
    // Composite retention policy. Preview/apply/cancel implement confirmed
    // tightening; active-interest signals are backend-persisted after one-time
    // migration of the legacy SharedPreferences pinned-tag list.
    retentionModule: [
      retentionGet,
      retentionSet,
      retentionPreview,
      retentionApply,
      retentionCancel,
      retentionRun,
      retentionDiagnostics,
      retentionGroupPolicies,
      retentionInterestGet,
      retentionInterestSet,
      retentionInterestTouch,
      retentionSubscriptionSet,
      retentionSubscriptionRemove,
      retentionSubscriptionList,
    ],
    storageModule: <String>[
      storageSummary,
      storagePeople,
      storageTags,
      storageCategories,
      storageMedia,
      storageRebuildable,
      storageProtected,
      storageOrphans,
      storagePurgePreview,
      storagePurgeExecute,
      storageCompact,
    ],
    sharingModule: <String>[
      sharingPolicyGet,
      sharingPolicySet,
      sharingPolicyReset,
      sharingPolicySimulate,
      sharingStatusGet,
      sharingContentList,
      sharingActivityList,
      sharingDeviceProof,
      sharingDeviceEnroll,
      sharingDeviceRevoke,
    ],
  };
}
