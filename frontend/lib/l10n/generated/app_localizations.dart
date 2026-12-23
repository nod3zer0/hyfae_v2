import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_cs.dart';
import 'app_localizations_en.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'generated/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations)!;
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('cs'),
    Locale('en'),
  ];

  /// Title of the app-wide settings screen, shown in its app bar.
  ///
  /// In en, this message translates to:
  /// **'Settings'**
  String get settingsTitle;

  /// No description provided for @mediaTransportTitle.
  ///
  /// In en, this message translates to:
  /// **'Media transport'**
  String get mediaTransportTitle;

  /// No description provided for @mediaTransportBlossomTitle.
  ///
  /// In en, this message translates to:
  /// **'Blossom mirror'**
  String get mediaTransportBlossomTitle;

  /// No description provided for @mediaTransportBlossomHint.
  ///
  /// In en, this message translates to:
  /// **'Attachments upload to this mirror (NIP-98 signed). Empty uses the built-in default server (cdn.hzrd149.com); \"off\" turns the mirror off (P2P-only).'**
  String get mediaTransportBlossomHint;

  /// No description provided for @mediaTransportBlossomOff.
  ///
  /// In en, this message translates to:
  /// **'Mirror is off — attachments publish P2P only.'**
  String get mediaTransportBlossomOff;

  /// No description provided for @mediaTransportTurnTitle.
  ///
  /// In en, this message translates to:
  /// **'TURN relays'**
  String get mediaTransportTurnTitle;

  /// No description provided for @mediaTransportTurnHint.
  ///
  /// In en, this message translates to:
  /// **'One relay per line; used when a direct connection fails. Empty uses the built-in default list (metered.ca open relay).'**
  String get mediaTransportTurnHint;

  /// No description provided for @mediaTransportTurnUser.
  ///
  /// In en, this message translates to:
  /// **'TURN username'**
  String get mediaTransportTurnUser;

  /// No description provided for @mediaTransportTurnPass.
  ///
  /// In en, this message translates to:
  /// **'TURN password'**
  String get mediaTransportTurnPass;

  /// No description provided for @mediaTransportTurnPassReveal.
  ///
  /// In en, this message translates to:
  /// **'Show or hide the TURN password'**
  String get mediaTransportTurnPassReveal;

  /// No description provided for @mediaTransportSave.
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get mediaTransportSave;

  /// No description provided for @mediaTransportSaving.
  ///
  /// In en, this message translates to:
  /// **'Saving…'**
  String get mediaTransportSaving;

  /// No description provided for @mediaTransportSaved.
  ///
  /// In en, this message translates to:
  /// **'Saved at'**
  String get mediaTransportSaved;

  /// No description provided for @mediaTransportTurnNextBoot.
  ///
  /// In en, this message translates to:
  /// **'applies after restart'**
  String get mediaTransportTurnNextBoot;

  /// No description provided for @uploadOutboxTitle.
  ///
  /// In en, this message translates to:
  /// **'Uploads'**
  String get uploadOutboxTitle;

  /// No description provided for @uploadOutboxEmpty.
  ///
  /// In en, this message translates to:
  /// **'Nothing uploading. Attachments upload in the background; this list tracks the mirror copies.'**
  String get uploadOutboxEmpty;

  /// No description provided for @uploadOutboxStatePending.
  ///
  /// In en, this message translates to:
  /// **'Uploading…'**
  String get uploadOutboxStatePending;

  /// No description provided for @uploadOutboxStateUploaded.
  ///
  /// In en, this message translates to:
  /// **'Mirrored'**
  String get uploadOutboxStateUploaded;

  /// No description provided for @uploadOutboxStateFailed.
  ///
  /// In en, this message translates to:
  /// **'Failed'**
  String get uploadOutboxStateFailed;

  /// No description provided for @uploadOutboxStateCanceled.
  ///
  /// In en, this message translates to:
  /// **'Canceled'**
  String get uploadOutboxStateCanceled;

  /// No description provided for @uploadOutboxRetry.
  ///
  /// In en, this message translates to:
  /// **'Retry upload'**
  String get uploadOutboxRetry;

  /// No description provided for @uploadOutboxCancel.
  ///
  /// In en, this message translates to:
  /// **'Cancel upload'**
  String get uploadOutboxCancel;

  /// No description provided for @settingsMediaTransportTitle.
  ///
  /// In en, this message translates to:
  /// **'Media transport'**
  String get settingsMediaTransportTitle;

  /// No description provided for @settingsMediaTransportSubtitle.
  ///
  /// In en, this message translates to:
  /// **'Blossom mirror and TURN relays for attachments'**
  String get settingsMediaTransportSubtitle;

  /// Recovery phrase
  ///
  /// In en, this message translates to:
  /// **'Recovery phrase'**
  String get keysSecurityRevealTitle;

  /// Reveal recovery phrase
  ///
  /// In en, this message translates to:
  /// **'Reveal recovery phrase'**
  String get keysSecurityRevealAction;

  /// warning text
  ///
  /// In en, this message translates to:
  /// **'Anyone with these 24 words controls the account. Reveal only where nobody is watching.'**
  String get keysSecurityRevealWarn;

  /// dialog title
  ///
  /// In en, this message translates to:
  /// **'Reveal recovery phrase'**
  String get keysSecurityRevealConsentTitle;

  /// consent body
  ///
  /// In en, this message translates to:
  /// **'Somebody seeing these words can post as you, take the account, and there is no revocation. The phrase is the account.'**
  String get keysSecurityRevealConsentBody;

  /// confirm button
  ///
  /// In en, this message translates to:
  /// **'I am alone, reveal'**
  String get keysSecurityRevealConsentConfirm;

  /// backup section
  ///
  /// In en, this message translates to:
  /// **'Encrypted backup'**
  String get keysSecurityExportTitle;

  /// export button
  ///
  /// In en, this message translates to:
  /// **'Export encrypted backup (NIP-49)'**
  String get keysSecurityExportAction;

  /// export warning
  ///
  /// In en, this message translates to:
  /// **'Exports the encrypted key; restore by words instead where possible'**
  String get keysSecurityExportWarn;

  /// why it differs from the account passphrase
  ///
  /// In en, this message translates to:
  /// **'A new password for this backup file only — never your account passphrase'**
  String get keysSecurityBackupPasswordHint;

  /// backup password field label
  ///
  /// In en, this message translates to:
  /// **'Backup password'**
  String get keysSecurityBackupPassword;

  /// export done
  ///
  /// In en, this message translates to:
  /// **'Copied to clipboard and written to'**
  String get keysSecurityExportDone;

  /// password section
  ///
  /// In en, this message translates to:
  /// **'Change passphrase'**
  String get keysSecurityPasswordTitle;

  /// old passphrase field
  ///
  /// In en, this message translates to:
  /// **'Current passphrase'**
  String get keysSecurityOldPassword;

  /// new passphrase field
  ///
  /// In en, this message translates to:
  /// **'New passphrase'**
  String get keysSecurityNewPassword;

  /// new passphrase again field
  ///
  /// In en, this message translates to:
  /// **'New passphrase, again'**
  String get keysSecurityNewPassword2;

  /// change button
  ///
  /// In en, this message translates to:
  /// **'Change passphrase'**
  String get keysSecurityChangeAction;

  /// changing progress
  ///
  /// In en, this message translates to:
  /// **'Changing…'**
  String get keysSecurityChanging;

  /// mismatch error
  ///
  /// In en, this message translates to:
  /// **'The new passphrases differ'**
  String get keysSecurityPasswordsDiffer;

  /// changed snackbar
  ///
  /// In en, this message translates to:
  /// **'Passphrase changed'**
  String get keysSecurityPasswordChanged;

  /// Header of the settings section that holds display preferences (currently the app language).
  ///
  /// In en, this message translates to:
  /// **'Appearance'**
  String get settingsSectionAppearance;

  /// Settings row subtitle for the reversible hidden-content log (transparency ticket 01).
  ///
  /// In en, this message translates to:
  /// **'Muted authors and blocked tags, with one-tap undo'**
  String get settingsHiddenContentSubtitle;

  /// App bar title and settings row for the local user's hidden-verdict log.
  ///
  /// In en, this message translates to:
  /// **'Hidden content'**
  String get hiddenContentLogTitle;

  /// Explainer at the top of the hidden-content log, preserving the local-evidence counting boundary.
  ///
  /// In en, this message translates to:
  /// **'Your decisions hide this content on this device. Mute counts describe held posts removed from a read; tag counts describe purged or refused posts with tombstones. Neither counts remote posts this device never received.'**
  String get hiddenContentLogIntro;

  /// Section heading for person verdicts in the hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'Muted authors'**
  String get hiddenContentMutedAuthors;

  /// Section heading for tag verdicts in the hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'Blocked tags'**
  String get hiddenContentBlockedTags;

  /// Empty section message in the hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'No authors are muted.'**
  String get hiddenContentNoMutedAuthors;

  /// Empty section message in the hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'No tags are blocked.'**
  String get hiddenContentNoBlockedTags;

  /// Per-author reason and local-storage explanation in the hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'Hidden by your mute. Their held posts stay stored but leave filtered feed reads.'**
  String get hiddenContentMutedAuthorReason;

  /// Per-tag hidden-log evidence and local counting explanation.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{No post tombstones remain.} one{1 post tombstone is kept out by your block.} other{{count} post tombstones are kept out by your block.}}'**
  String hiddenContentBlockedTagReason(int count);

  /// One-tap action on a blocked-tag verdict row.
  ///
  /// In en, this message translates to:
  /// **'Unblock'**
  String get hiddenContentUnblockTag;

  /// Snackbar after an existing unmute or unblock operation fails.
  ///
  /// In en, this message translates to:
  /// **'The verdict could not be changed. Try again.'**
  String get hiddenContentUndoFailed;

  /// Collapsed end-of-feed affordance for standing mute and blocked-tag exclusions.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{1 post hidden} other{{count} posts hidden}}'**
  String hiddenFeedCount(int count);

  /// Expanded feed-hidden summary for held rows removed by mutes.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{Muted authors: 1 held post} other{Muted authors: {count} held posts}}'**
  String hiddenFeedMutedSummary(int count);

  /// Expanded feed-hidden summary row for one blocked tag's tombstones.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: {count, plural, one{1 post tombstone} other{{count} post tombstones}}'**
  String hiddenFeedTagSummary(String tag, int count);

  /// Honesty caption in the expanded feed-hidden summary.
  ///
  /// In en, this message translates to:
  /// **'Local evidence only. Content rejected before storage cannot be counted as a held post.'**
  String get hiddenFeedLocalExplanation;

  /// Link from a feed or blocked-tag tombstone to the reversible hidden-content log.
  ///
  /// In en, this message translates to:
  /// **'Review hidden content'**
  String get hiddenFeedOpenLog;

  /// Title of the language-picker row in the Appearance section of Settings.
  ///
  /// In en, this message translates to:
  /// **'App language'**
  String get settingsLanguageTitle;

  /// Subtitle of the language-picker row. Says what the setting does and, deliberately, what it does not do: users otherwise expect their feed to be translated too. No apostrophes in the source text, because ICU lexing under use-escaping treats a single quote as an escape character and a stray one is a build error.
  ///
  /// In en, this message translates to:
  /// **'Choose which language this app shows its own labels in. Post content is never translated.'**
  String get settingsLanguageSubtitle;

  /// Language option: use the language the device/OS is configured for, falling back to English when that language has no translations here.
  ///
  /// In en, this message translates to:
  /// **'Follow system'**
  String get settingsLanguageSystem;

  /// Language option: always show the app in English. Written in the language it names, so a user who cannot read the current UI language can still find their own.
  ///
  /// In en, this message translates to:
  /// **'English'**
  String get settingsLanguageEnglish;

  /// Language option: always show the app in Czech. Written in Czech on purpose, for the same reason as the English option.
  ///
  /// In en, this message translates to:
  /// **'Čeština'**
  String get settingsLanguageCzech;

  /// Settings tile: understood-languages editor entry point (i18n ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Languages you understand'**
  String get settingsUnderstoodLanguagesTitle;

  /// Settings tile subtitle explaining the filter semantics and the empty-means-all rule.
  ///
  /// In en, this message translates to:
  /// **'The feed hides posts in languages you cannot read. Empty means every language is shown.'**
  String get settingsUnderstoodLanguagesSubtitle;

  /// Generic confirm button label, used on settings forms.
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get commonSave;

  /// Title of the storage-settings sub-screen (cache budgets for cached posts).
  ///
  /// In en, this message translates to:
  /// **'Storage'**
  String get storageTitle;

  /// Explains the storage screen: what the budgets apply to and what eviction never touches.
  ///
  /// In en, this message translates to:
  /// **'How many posts this node keeps cached. Older posts beyond the budget are removed; your own posts and posts you have rated or commented on are always kept.'**
  String get storageIntro;

  /// Label of the numeric field setting the per-followed-author cache budget.
  ///
  /// In en, this message translates to:
  /// **'Notes per followed author'**
  String get storagePerFriendLabel;

  /// Input hint under the per-followed-author budget field.
  ///
  /// In en, this message translates to:
  /// **'Newest posts and comments kept per follow'**
  String get storagePerFriendHint;

  /// Label of the numeric field setting the per-subscribed-tag cache budget.
  ///
  /// In en, this message translates to:
  /// **'Posts per subscribed tag'**
  String get storagePerTagLabel;

  /// Input hint under the per-tag budget field.
  ///
  /// In en, this message translates to:
  /// **'Newest posts kept per tag you follow'**
  String get storagePerTagHint;

  /// Readout of how many posts are cached right now. The bare English form looks like it needs only one/other, but this is the key that pins the CLDR plural machinery: Czech needs one/few/many/other, so the count must be a typed int placeholder and the phrase must stay a single plural rather than being assembled from a string + a number.
  ///
  /// In en, this message translates to:
  /// **'Currently cached: {count, plural, =1{1 post} other{{count} posts}}'**
  String storageCachedPosts(int count);

  /// Snack-bar confirmation after writing new cache budgets.
  ///
  /// In en, this message translates to:
  /// **'Storage budgets saved'**
  String get storageBudgetsSaved;

  /// Snack-bar shown when writing new cache budgets failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to save budgets: {error}'**
  String storageSaveFailed(String error);

  /// Error state of the storage screen when the backend refused or failed to answer the config read.
  ///
  /// In en, this message translates to:
  /// **'Could not load storage settings: {error}'**
  String storageLoadFailed(String error);

  /// Warning banner shown at the top of the app shell when the native engine library failed to load and a mock is running instead; the whole build is degraded.
  ///
  /// In en, this message translates to:
  /// **'MOCK ENGINE: native library failed to load — nothing works in this build'**
  String get mockEngineBanner;

  /// Fatal startup error screen when the engine cannot load this node's identity. {error} is the raw engine error text.
  ///
  /// In en, this message translates to:
  /// **'Error loading identity:\n{error}'**
  String identityLoadError(String error);

  /// Generic retry button label.
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get commonRetry;

  /// Delivery state while an authored post, comment, quote, or boost is being sent.
  ///
  /// In en, this message translates to:
  /// **'Sending…'**
  String get authoredSending;

  /// Delivery state while an authored item is being retried.
  ///
  /// In en, this message translates to:
  /// **'Retrying…'**
  String get authoredRetrying;

  /// Delivery state after the backend confirms publication of an authored item.
  ///
  /// In en, this message translates to:
  /// **'Sent'**
  String get authoredSent;

  /// Delivery state when an authored item remains local but was not published.
  ///
  /// In en, this message translates to:
  /// **'Not sent'**
  String get authoredNotSent;

  /// Honest delivery detail for an authored item whose signed event is saved locally but unpublished.
  ///
  /// In en, this message translates to:
  /// **'Saved on this device, but publication failed.'**
  String get authoredPublicationFailed;

  /// Bottom navigation bar / rail label for the feed destination. Lowercase by design.
  ///
  /// In en, this message translates to:
  /// **'feed'**
  String get navTabFeed;

  /// Bottom navigation bar / rail label for the wiki destination. Lowercase by design.
  ///
  /// In en, this message translates to:
  /// **'wiki'**
  String get navTabWiki;

  /// Bottom navigation bar / rail label for the bazaar destination. Lowercase by design.
  ///
  /// In en, this message translates to:
  /// **'bazaar'**
  String get navTabBazaar;

  /// Bottom navigation bar / rail label for the direct-messages destination. Lowercase by design.
  ///
  /// In en, this message translates to:
  /// **'chat'**
  String get navTabChat;

  /// Bottom navigation bar / rail label for the profile destination. Lowercase by design.
  ///
  /// In en, this message translates to:
  /// **'profile'**
  String get navTabProfile;

  /// Label of the notification-center entry in the menu sheet.
  ///
  /// In en, this message translates to:
  /// **'notifications'**
  String get menuNotifications;

  /// Label of the trust-history entry in the menu sheet.
  ///
  /// In en, this message translates to:
  /// **'trust history'**
  String get menuTrustHistory;

  /// Label of the settings entry in the menu sheet. Lowercase, unlike the settings screen title.
  ///
  /// In en, this message translates to:
  /// **'settings'**
  String get menuSettings;

  /// Label of the node-status entry in the menu sheet.
  ///
  /// In en, this message translates to:
  /// **'node status'**
  String get menuNodeStatus;

  /// Compact-menu destination holding the Node status and Swarm tabs.
  ///
  /// In en, this message translates to:
  /// **'network & diagnostics'**
  String get menuNetworkDiagnostics;

  /// Menu-sheet destination opening the interactive network map (network-pooling ticket 06).
  ///
  /// In en, this message translates to:
  /// **'network map'**
  String get menuNetworkMap;

  /// Screen title of the network map.
  ///
  /// In en, this message translates to:
  /// **'network map'**
  String get relayMapTitle;

  /// Honest scope statement under the map title: local truth, never a global claim.
  ///
  /// In en, this message translates to:
  /// **'what this node knows about the Nostr network'**
  String get relayMapScopeNote;

  /// Empty state of the network map.
  ///
  /// In en, this message translates to:
  /// **'Nothing known yet — relays appear as this node observes or adopts them.'**
  String get relayMapEmpty;

  /// Tooltip of the map screen''s refresh button.
  ///
  /// In en, this message translates to:
  /// **'Refresh map'**
  String get relayMapRefresh;

  /// Error state heading of the network map.
  ///
  /// In en, this message translates to:
  /// **'The map query failed.'**
  String get relayMapError;

  /// Chip clearing the tag filter on the network map.
  ///
  /// In en, this message translates to:
  /// **'all'**
  String get relayMapAllTags;

  /// Semantics label of the graph canvas.
  ///
  /// In en, this message translates to:
  /// **'Network map: {count} relays shown'**
  String relayMapCanvasLabel(int count);

  /// Detail-sheet row label for a relay''s state.
  ///
  /// In en, this message translates to:
  /// **'state'**
  String get relayMapState;

  /// Relay state: connection pooled.
  ///
  /// In en, this message translates to:
  /// **'connected'**
  String get relayMapStateConnected;

  /// Relay state: reachable but no pooled connection.
  ///
  /// In en, this message translates to:
  /// **'alive, not connected'**
  String get relayMapStateAlive;

  /// Relay state: locally detected overload.
  ///
  /// In en, this message translates to:
  /// **'congested'**
  String get relayMapStateCongested;

  /// Relay state: the canary convicted it of losing this node''s content.
  ///
  /// In en, this message translates to:
  /// **'wiped this content'**
  String get relayMapStateWiped;

  /// Relay state: never probed.
  ///
  /// In en, this message translates to:
  /// **'unknown'**
  String get relayMapStateUnknown;

  /// Detail-sheet row label for a relay''s type.
  ///
  /// In en, this message translates to:
  /// **'role'**
  String get relayMapRelayType;

  /// Relay role: where this node reads mentions.
  ///
  /// In en, this message translates to:
  /// **'inbox'**
  String get relayMapTypeInbox;

  /// Relay role: where this node publishes.
  ///
  /// In en, this message translates to:
  /// **'outbox'**
  String get relayMapTypeOutbox;

  /// Relay role: opportunistic / discovery only.
  ///
  /// In en, this message translates to:
  /// **'temporary'**
  String get relayMapTypeTemp;

  /// Detail-sheet row label for a relay''s latency.
  ///
  /// In en, this message translates to:
  /// **'latency'**
  String get relayMapLatency;

  /// Detail-sheet row label for the live subscription count.
  ///
  /// In en, this message translates to:
  /// **'subscriptions'**
  String get relayMapSubCount;

  /// Detail-sheet marker for a pinned relay.
  ///
  /// In en, this message translates to:
  /// **'pinned by you'**
  String get relayMapPinned;

  /// Detail-sheet row label for a relay''s declared NIP-11 subscription cap.
  ///
  /// In en, this message translates to:
  /// **'subscription cap'**
  String get relayMapMaxSubscriptions;

  /// Detail-sheet marker for a relay declaring payment for writes.
  ///
  /// In en, this message translates to:
  /// **'payment required'**
  String get relayMapPaymentRequired;

  /// Detail-sheet marker for a relay declaring authentication for writes.
  ///
  /// In en, this message translates to:
  /// **'auth required'**
  String get relayMapAuthRequired;

  /// Detail-sheet section heading for peer verdict reports.
  ///
  /// In en, this message translates to:
  /// **'peer verdicts'**
  String get relayMapVerdictsTitle;

  /// Scope-honest framing under the peer verdicts heading.
  ///
  /// In en, this message translates to:
  /// **'each verdict is that reporter\'\'s own observation — never a global claim'**
  String get relayMapVerdictScope;

  /// Peer verdict word: relay unreachable for the reporter.
  ///
  /// In en, this message translates to:
  /// **'dead'**
  String get relayMapVerdictDead;

  /// Peer verdict word: relay lost the reporter''s content.
  ///
  /// In en, this message translates to:
  /// **'wiped content'**
  String get relayMapVerdictWipedContent;

  /// Peer verdict word: relay lost the reporter''s identity-kind events.
  ///
  /// In en, this message translates to:
  /// **'wiped identity events'**
  String get relayMapVerdictWipedIdentity;

  /// Detail-sheet row label for NIP-66 monitor consensus topics.
  ///
  /// In en, this message translates to:
  /// **'monitor topics'**
  String get relayMapMonitorTopics;

  /// Title of the Improve sheet (post-improve-flow ticket 03): the one place a post''s wiki escalation lives.
  ///
  /// In en, this message translates to:
  /// **'Improve this post'**
  String get improveSheetTitle;

  /// Section header in the Improve sheet above the articles other people attached to this post. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'The community\'\'s contexts'**
  String get improveCommunitySection;

  /// Empty state of the community-contexts section in the Improve sheet.
  ///
  /// In en, this message translates to:
  /// **'No one has attached context to this post yet.'**
  String get improveCommunityEmpty;

  /// Section header in the Improve sheet above the viewer''s own attachment slot. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Yours'**
  String get improveYoursSection;

  /// Empty state of the viewer''s own slot in the Improve sheet. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'You have not attached an article to this post yet.'**
  String get improveYoursEmpty;

  /// Plain sentence next to the attach affordance in the Improve sheet when the viewer already attached a context: one attachment per person per post, so attaching another replaces it.
  ///
  /// In en, this message translates to:
  /// **'This replaces the article you attached before.'**
  String get improveReplaceSentence;

  /// Input hint of the attach-mine search field in the Improve sheet (scoped to the viewer''s own articles). Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Search your articles'**
  String get improveSearchMineHint;

  /// Empty state after an attach-mine search in the Improve sheet found none of the viewer''s articles. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'None of your articles match.'**
  String get improveNoMine;

  /// Button attaching one of the viewer''s own articles from the Improve sheet''s search results. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Attach'**
  String get improveAttach;

  /// Button on each context row of the Improve sheet that opens the attached article in the wiki editor for active participation (ticket 11: renamed from "Fork" now that agree/disagree alone covers the fit vote).
  ///
  /// In en, this message translates to:
  /// **'Improve'**
  String get improveFork;

  /// Sentence beside a disabled Improve button in the Improve sheet when the pinned revision never reached this node (reference-only attachment).
  ///
  /// In en, this message translates to:
  /// **'This revision is not on your node yet, so it cannot be improved here.'**
  String get improveForkUnavailable;

  /// Button in the Improve sheet opening the wiki editor with a draft seeded from the post (wiki.seedFromPost).
  ///
  /// In en, this message translates to:
  /// **'Write a new article from this post'**
  String get improveNewFromPost;

  /// Snack-bar error when wiki.seedFromPost failed while drafting a new article from the Improve sheet.
  ///
  /// In en, this message translates to:
  /// **'Could not draft from this post: {error}'**
  String improveDraftFailed(String error);

  /// Meta line of a context row in the Improve sheet. {author} is the article author''s short pubkey; {attacher} is the short pubkey of who attached it to this post. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'article by {author}, attached by {attacher}'**
  String improveRowMeta(String author, String attacher);

  /// Title placeholder of a context row in the Improve sheet when the pinned revision never reached this node, so its title is unknown.
  ///
  /// In en, this message translates to:
  /// **'untitled revision'**
  String get improveUnnamedRevision;

  /// Snack-bar confirmation after an article was linked as context. {title} is the wiki article title.
  ///
  /// In en, this message translates to:
  /// **'Linked \"{title}\" as context'**
  String contextLinkedAs(String title);

  /// Snack-bar error when attaching an article as context failed.
  ///
  /// In en, this message translates to:
  /// **'Context not linked: {error}'**
  String contextNotLinked(String error);

  /// Top axis label of the two-axis rating compass grid.
  ///
  /// In en, this message translates to:
  /// **'High quality'**
  String get compassAxisHighQuality;

  /// Bottom axis label of the two-axis rating compass grid.
  ///
  /// In en, this message translates to:
  /// **'Low quality'**
  String get compassAxisLowQuality;

  /// Left axis label of the two-axis rating compass grid.
  ///
  /// In en, this message translates to:
  /// **'Disagree'**
  String get compassAxisDisagree;

  /// Right axis label of the two-axis rating compass grid.
  ///
  /// In en, this message translates to:
  /// **'Agree'**
  String get compassAxisAgree;

  /// Label of the compass toggle button when a rating intent is active.
  ///
  /// In en, this message translates to:
  /// **'Rated'**
  String get compassToggleRated;

  /// Label of the compass toggle button when no rating intent is set.
  ///
  /// In en, this message translates to:
  /// **'Rate this post'**
  String get compassToggleRate;

  /// Header of the two-axis compass rating sheet.
  ///
  /// In en, this message translates to:
  /// **'Rate this content'**
  String get rateThisContent;

  /// Public-rating explanation that distinguishes Quality's trust evidence from the reader's personal Agreement.
  ///
  /// In en, this message translates to:
  /// **'This judgment is public on the network. Quality contributes topic-scoped trust evidence; Agreement remains your stated position.'**
  String get ratingHonesty;

  /// First-open education for the rating compass's horizontal agreement axis.
  ///
  /// In en, this message translates to:
  /// **'Agreement: did they convince you?'**
  String get compassEducationAgreement;

  /// First-open education for the rating compass's vertical quality axis.
  ///
  /// In en, this message translates to:
  /// **'Quality: was it well made?'**
  String get compassEducationQuality;

  /// Concrete first-open example showing why Quality and Agreement are independent.
  ///
  /// In en, this message translates to:
  /// **'A careful argument can be high Quality even when you disagree with it.'**
  String get compassEducationExample;

  /// Dismisses the first-open rating compass education.
  ///
  /// In en, this message translates to:
  /// **'Got it'**
  String get compassEducationDismiss;

  /// Submit button of the compass rating sheet.
  ///
  /// In en, this message translates to:
  /// **'Submit Rating'**
  String get submitRating;

  /// One-second snack-bar confirmation after a compass rating was stored, when no nudge or tag-specific trust update applies.
  ///
  /// In en, this message translates to:
  /// **'Rated'**
  String get ratingConfirmed;

  /// Post-rating causality confirmation. {author} is the rated author and {tags} is a localized display-ready comma-separated list of hashtags returned by rating.rate.
  ///
  /// In en, this message translates to:
  /// **'Updated your trust in {author} under {tags}'**
  String ratingTrustUpdated(String author, String tags);

  /// Private local digest notification title when trusted people repeat the viewer's own contribution.
  ///
  /// In en, this message translates to:
  /// **'Your contribution was adopted'**
  String get notificationsImpactAdopted;

  /// Private impact digest count. Counts only people trusted by the viewer, never a public counter.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{One person you trust made the same contribution} other{{count} people you trust made the same contribution}}'**
  String notificationsImpactAdopters(int count);

  /// Resource-serving digest notification title: what this node shared for others in the last 7 days. Local-only visibility, never a public score.
  ///
  /// In en, this message translates to:
  /// **'Your sharing this week'**
  String get notificationsContributionServed;

  /// Resource-serving digest summary line, both directions, counts only — never bytes, never per-peer names.
  ///
  /// In en, this message translates to:
  /// **'You served {servedPeers} peers ({servedItems}); {servedByPeers} peers served you ({servedByItems})'**
  String notificationsContributionServedLine(
    int servedPeers,
    int servedItems,
    int servedByPeers,
    int servedByItems,
  );

  /// People-in-tag section's honest cold-start line: no candidates were fabricated from thin evidence; widening the read is the actual next step (people-discovery ticket 01).
  ///
  /// In en, this message translates to:
  /// **'No one known here yet — try widening'**
  String get feedTagPeopleEmpty;

  /// Nudge snackbar text when the rating was both low quality and disagreeing.
  ///
  /// In en, this message translates to:
  /// **'Low quality & disagree'**
  String get ratingNudgeLowQualityDisagree;

  /// Nudge snackbar text when the rating was low quality.
  ///
  /// In en, this message translates to:
  /// **'Rated low quality'**
  String get ratingNudgeLowQuality;

  /// Nudge snackbar text when the rating was disagreeing.
  ///
  /// In en, this message translates to:
  /// **'Rated disagree'**
  String get ratingNudgeDisagree;

  /// Button on the low-quality rating nudge; opens wiki escalation.
  ///
  /// In en, this message translates to:
  /// **'Improve'**
  String get ratingNudgeImprove;

  /// Button on the disagree rating nudge; opens the post thread.
  ///
  /// In en, this message translates to:
  /// **'Reply'**
  String get ratingNudgeReply;

  /// Snack-bar error when submitting a compass rating failed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String ratingSubmitFailed(String error);

  /// Friend-split badge line when nobody the reader follows has rated this post: the badge's uncertainty is near-total. Copy reports silence as silence - never frames it as indifference. The key and operation name are retained wire compatibility names; this is follow-based data.
  ///
  /// In en, this message translates to:
  /// **'Nobody you follow has rated this yet'**
  String get friendSplitThin;

  /// Friend-split badge line when followed people who rated this post land overwhelmingly on one side. Says lean, not agree unanimously: the fused opinion can still carry a minority horn.
  ///
  /// In en, this message translates to:
  /// **'People you follow lean one way on this post'**
  String get friendSplitConsensus;

  /// Friend-split badge line when followed people's ratings of this post conflict - both horns of the fused opinion are substantial. Reports the reader's own perception of conflict among named followed authors in the agreements list beside it; never a prediction.
  ///
  /// In en, this message translates to:
  /// **'People you follow disagree on this post'**
  String get friendSplitSplit;

  /// Second line of the friend-split badge, shown only when the reader rated this post and followed people whose co-rating history with the reader is mostly disagreement landed on the reader's side this time. Display flavor only - the disagreement statistic never weighs evidence.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{One person you follow who usually disagrees with you agrees with you here} other{{count} people you follow who usually disagree with you agree with you here}}'**
  String friendSplitDissenterApproves(int count);

  /// Title of the quote/repost bottom sheet.
  ///
  /// In en, this message translates to:
  /// **'Quote Post'**
  String get quoteDialogTitle;

  /// Input hint of the quote commentary field.
  ///
  /// In en, this message translates to:
  /// **'Add your commentary (optional)'**
  String get quoteCommentaryHint;

  /// Field hint in the quote dialog when the quoted post carries no tags of its own: the quote is its own post and every post needs at least one tag.
  ///
  /// In en, this message translates to:
  /// **'Tag this quote (required)'**
  String get quoteTagHint;

  /// Submit-time validation message shown when the quoted post is untagged and the author has not tagged the quote yet.
  ///
  /// In en, this message translates to:
  /// **'Add at least one tag to quote'**
  String get quoteTagMissing;

  /// Button in the quote sheet that reposts without commentary.
  ///
  /// In en, this message translates to:
  /// **'Boost'**
  String get quoteBoost;

  /// Button in the quote sheet that posts the quote with commentary.
  ///
  /// In en, this message translates to:
  /// **'Quote'**
  String get quoteSubmit;

  /// Empty state inside a quote-post source card when the q-targeted event is not available. The quote remains a post.
  ///
  /// In en, this message translates to:
  /// **'Original post is not available on this device.'**
  String get quotedSourceUnavailable;

  /// Button on the quoted-source unavailable card: asks the network for the quoted post and re-reads it.
  ///
  /// In en, this message translates to:
  /// **'Request'**
  String get quotedSourceRequest;

  /// Snack-bar error when a repost or quote failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to repost: {error}'**
  String repostFailed(String error);

  /// Header of a comment thread with its comment count in parentheses. The word does not inflect with the count, so this is a plain placeholder, not a plural.
  ///
  /// In en, this message translates to:
  /// **'Discussion ({count})'**
  String discussionCount(int count);

  /// Empty state of a comment thread.
  ///
  /// In en, this message translates to:
  /// **'No comments yet - start the discussion.'**
  String get discussionEmpty;

  /// Caption above the composer while a reply target is selected.
  ///
  /// In en, this message translates to:
  /// **'Replying to comment'**
  String get replyingToComment;

  /// Input hint of the comment composer.
  ///
  /// In en, this message translates to:
  /// **'Add a comment…'**
  String get commentComposerHint;

  /// Per-comment action that targets the composer at that comment.
  ///
  /// In en, this message translates to:
  /// **'Reply'**
  String get commentReplyAction;

  /// Inline error of the related-posts rail when the lookup failed.
  ///
  /// In en, this message translates to:
  /// **'related lookup failed: {error}'**
  String relatedLookupFailed(String error);

  /// Header above the related-posts rail of posts by followed authors sharing the tags.
  ///
  /// In en, this message translates to:
  /// **'people you follow already posted about this:'**
  String get relatedRailHeader;

  /// WoT accuracy badge label when no rating exists yet; a null score is honestly unrated rather than zero.
  ///
  /// In en, this message translates to:
  /// **'unrated'**
  String get wotScoreUnrated;

  /// Title of the mention-backlinks panel under a post. The count agrees with the noun, so it is a CLDR plural.
  ///
  /// In en, this message translates to:
  /// **'mentioned by {count, plural, =1{1 post} other{{count} posts}}'**
  String mentionedByCount(int count);

  /// Header above the wiki context blocks attached under a post.
  ///
  /// In en, this message translates to:
  /// **'Attached Context:'**
  String get attachedContextTitle;

  /// Archive-mode status bar while a history backfill query is in flight and nothing has arrived yet.
  ///
  /// In en, this message translates to:
  /// **'Querying network...'**
  String get backfillQuerying;

  /// Archive-mode status bar while a backfill query is in flight and items have already arrived. The word does not inflect with the count.
  ///
  /// In en, this message translates to:
  /// **'Querying network... ({count} found)'**
  String backfillQueryingFound(int count);

  /// Archive-mode pill after a backfill query completed with new items. The word does not inflect with the count.
  ///
  /// In en, this message translates to:
  /// **'History found ({count})'**
  String backfillHistoryFound(int count);

  /// Archive-mode pill after a backfill query completed with new items and more are known to exist. The trailing + means at least this many.
  ///
  /// In en, this message translates to:
  /// **'History found ({count}+)'**
  String backfillHistoryFoundMore(int count);

  /// Archive-mode status bar when the backfill query timed out with nothing more available.
  ///
  /// In en, this message translates to:
  /// **'End of available network history'**
  String get backfillEndOfHistory;

  /// Archive-mode status bar after a locally-launched backfill query has been on the wire a while with no push status (the v3 engine emits none yet): the fetch continues, the bar stops spinning.
  ///
  /// In en, this message translates to:
  /// **'Still fetching in the background — new items appear as they arrive'**
  String get backfillStillFetching;

  /// Branded greeting on the startup gate shown while the engine resolves this node's identity. Hyfae is the product name and stays untranslated.
  ///
  /// In en, this message translates to:
  /// **'Welcome to Hyfae'**
  String get welcomeTitle;

  /// Generic cancel button label, used on destructive-action confirmation dialogs.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get commonCancel;

  /// Generic delete action label.
  ///
  /// In en, this message translates to:
  /// **'Delete'**
  String get commonDelete;

  /// Affordance under a long post clamped to its text window: expands the clamped prose to full length.
  ///
  /// In en, this message translates to:
  /// **'show more'**
  String get postShowMore;

  /// Composed feed reason for a followed or in-graph author.
  ///
  /// In en, this message translates to:
  /// **'Near you'**
  String get postLocalityNear;

  /// Composed feed reason for an author outside the viewer's near trust graph.
  ///
  /// In en, this message translates to:
  /// **'Wider network'**
  String get postLocalityWider;

  /// Composed feed reason for an unknown, unrated author in deterministic exploration.
  ///
  /// In en, this message translates to:
  /// **'New to you'**
  String get postLocalityExplore;

  /// Affordance under an expanded long post: re-clamps the prose to its text window.
  ///
  /// In en, this message translates to:
  /// **'show less'**
  String get postShowLess;

  /// Label of the text-selection context-menu button that opens the community-note composer anchored to the selected span.
  ///
  /// In en, this message translates to:
  /// **'add context'**
  String get postAddContextMenuItem;

  /// Tiny caption on a post whose attachment carries a content hash, meaning it can be fetched peer-to-peer.
  ///
  /// In en, this message translates to:
  /// **'P2P addressable'**
  String get postMediaP2pAddressable;

  /// Caption naming the reposter above an ordinary target post.
  ///
  /// In en, this message translates to:
  /// **'↻ {name} boosted'**
  String postBoostedBy(String name);

  /// Caption naming the newest reposter and how many additional reposters shared the target.
  ///
  /// In en, this message translates to:
  /// **'↻ {name} and {count} others boosted'**
  String postBoostedByOthers(String name, int count);

  /// Post-card action button that opens the inline rating compass.
  ///
  /// In en, this message translates to:
  /// **'Rate'**
  String get postActionRate;

  /// Rate action with the number of rater rows this node has seen on the post (its numRaters). Zero or unknown renders the bare postActionRate instead — absence, not a zero. Kept a single plural (never string + number glued in code) so Czech's one/few/many/other forms stay reachable.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{Rate (1 rater)} other{Rate ({count} raters)}}'**
  String postActionRateCount(int count);

  /// Post-card action button that opens the post's thread, with its reply count.
  ///
  /// In en, this message translates to:
  /// **'Thread ({count})'**
  String postActionThread(int count);

  /// Post-card action button that escalates the post into the wiki editor.
  ///
  /// In en, this message translates to:
  /// **'Improve'**
  String get postActionImprove;

  /// Post-card action button that opens the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Tags'**
  String get postActionTags;

  /// Row in the post's overflow menu that opens the moderation (flag) sheet.
  ///
  /// In en, this message translates to:
  /// **'Report'**
  String get postOptionsReport;

  /// Row in the post menu that publishes a public, trust-evaluated tag proposal.
  ///
  /// In en, this message translates to:
  /// **'Suggest a community tag'**
  String get postOptionsSuggestCommunityTag;

  /// Title of the community-tag proposal dialog.
  ///
  /// In en, this message translates to:
  /// **'Suggest a tag'**
  String get communityTagTitle;

  /// Hint in the community-tag name input.
  ///
  /// In en, this message translates to:
  /// **'Tag name'**
  String get communityTagHint;

  /// Button that publishes one community-tag proposal.
  ///
  /// In en, this message translates to:
  /// **'Suggest tag'**
  String get communityTagSubmit;

  /// Snack-bar after the community-tag label was stored locally.
  ///
  /// In en, this message translates to:
  /// **'Community tag suggested'**
  String get communityTagSubmitted;

  /// Snack-bar error shown when publishing a community tag failed.
  ///
  /// In en, this message translates to:
  /// **'Community tag not submitted: {error}'**
  String communityTagFailed(String error);

  /// Provenance shown after tapping a distinct community-tag chip.
  ///
  /// In en, this message translates to:
  /// **'#{tag} added by {name}'**
  String communityTagAddedBy(String tag, String name);

  /// Row in the post's overflow menu that opens the raw event debug screen.
  ///
  /// In en, this message translates to:
  /// **'View raw event'**
  String get postOptionsViewRawEvent;

  /// Title of the confirmation dialog for blocking a tag (long-press fast path on a post's tag chip).
  ///
  /// In en, this message translates to:
  /// **'Block #{tag}?'**
  String blockTagConfirmTitle(String tag);

  /// Body of the block-tag confirmation dialog: what blocking stores, what it deletes, and how to undo.
  ///
  /// In en, this message translates to:
  /// **'Nothing carrying a blocked tag is stored on this device. Held posts with the tag are deleted (your own survive). Unblock anytime from the tag browser - the tag starts empty again.'**
  String get blockTagConfirmBody;

  /// The confirming (destructive) button of the block-tag confirmation dialog.
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get blockTagConfirmAction;

  /// Snack-bar confirmation after a tag was blocked.
  ///
  /// In en, this message translates to:
  /// **'#{tag} blocked'**
  String blockTagBlocked(String tag);

  /// Snack-bar error shown when blocking a tag failed.
  ///
  /// In en, this message translates to:
  /// **'Could not block the tag - try again'**
  String get blockTagFailed;

  /// The reveal row shown where a post's prose is hidden behind an applied spam label: who flagged it. The flagger count is a plural (person/people) and must be a typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'Hidden — flagged as spam by {count, plural, =1{1 person} other{{count} people}} you see'**
  String postHiddenFlaggedAsSpam(int count);

  /// Button on the hidden-post reveal row that lifts the hide effect for this viewer.
  ///
  /// In en, this message translates to:
  /// **'Show anyway'**
  String get postHiddenShowAnyway;

  /// The middle-tier moderation prompt on a post card: the label value someone applied, its flag count, and the question. The flag count is a plural (flag/flags) and must be a typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'Someone flagged this as \"{value}\" ({count, plural, =1{1 flag} other{{count} flags}}). Agree?'**
  String postFlagPrompt(String value, int count);

  /// The moderation prompt row when the tally carries disagreement (moderation ticket 09): same shape as postFlagPrompt plus the deduped disagree-voter count. Both plurals must be typed int placeholders so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'Someone flagged this as \"{value}\" ({count, plural, =1{1 flag} other{{count} flags}}); {disagrees, plural, =1{1 viewer disagrees} other{{disagrees} viewers disagree}}. Your call?'**
  String postFlagPromptDisputed(String value, int count, int disagrees);

  /// The aggregate row that replaces a prompt row once a flagger passes the per-flagger prompt budget (moderation ticket 11): how many further flagged posts await, the flagger's short key, and the pointer to the flag roster's detail view. The count is a typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 more flagged post from {flagger}} other{{count} more flagged posts from {flagger}}} — review in the flag roster'**
  String postFlagPromptBudgetSummary(int count, String flagger);

  /// Button on the moderation prompt row that casts an agreeing vote (applies the label for this viewer).
  ///
  /// In en, this message translates to:
  /// **'Agree'**
  String get postFlagAgree;

  /// Button on the moderation prompt row that casts a disagreeing vote (lowers the flagger's flagging-trust).
  ///
  /// In en, this message translates to:
  /// **'Disagree'**
  String get postFlagDisagree;

  /// Tooltip on an applied moderation badge that opens the reversible verdict controls.
  ///
  /// In en, this message translates to:
  /// **'Review flag'**
  String get postFlagReview;

  /// Aggregate agree/disagree counts shown above a flag's carrier list.
  ///
  /// In en, this message translates to:
  /// **'{agree, plural, =1{1 agree} other{{agree} agree}} · {disagree, plural, =1{1 disagree} other{{disagree} disagree}}'**
  String postFlagReviewCounts(int agree, int disagree);

  /// Explains that the review sheet's disagree verdict is the control over a flagger's feed influence.
  ///
  /// In en, this message translates to:
  /// **'Disagree to lower this person\'\'s flagging trust and stop their flags from affecting your feed.'**
  String get postFlagStopInfluence;

  /// Title of the applied flag review sheet.
  ///
  /// In en, this message translates to:
  /// **'{value} flag'**
  String postFlagReviewTitle(String value);

  /// Explains that disagreement reverses the current verdict without deleting earlier signed votes.
  ///
  /// In en, this message translates to:
  /// **'Signed votes are append-only. Your latest verdict is the one used here.'**
  String get postFlagReviewExplainer;

  /// Effective per-viewer tally after the latest labels refresh. The value is formatted to two decimals.
  ///
  /// In en, this message translates to:
  /// **'Current label tally {tally}'**
  String postFlagReviewTally(String tally);

  /// Snack-bar error when a moderation verdict cannot be persisted.
  ///
  /// In en, this message translates to:
  /// **'Vote not saved: {error}'**
  String postFlagVoteFailed(String error);

  /// Retryable load error inside the applied flag review sheet.
  ///
  /// In en, this message translates to:
  /// **'Flag details not loaded: {error}'**
  String postFlagLoadFailed(String error);

  /// Empty state when an applied label contains only the viewer's own label and has no vote target.
  ///
  /// In en, this message translates to:
  /// **'No flagger verdict is available to change.'**
  String get postFlagNoEligibleCarrier;

  /// Placeholder caption while the media plane resolves an attachment by its content hash.
  ///
  /// In en, this message translates to:
  /// **'resolving…'**
  String get postMediaResolving;

  /// Placeholder caption for an attachment the media plane could not resolve.
  ///
  /// In en, this message translates to:
  /// **'unavailable'**
  String get postMediaUnavailable;

  /// Label above the author's overall WoT trust score in the author trust sheet.
  ///
  /// In en, this message translates to:
  /// **'Overall Trust Score'**
  String get authorTrustOverallScore;

  /// Stand-in shown in place of a trust score when the author has none yet.
  ///
  /// In en, this message translates to:
  /// **'No trust data yet'**
  String get authorTrustNoData;

  /// Button in the author trust sheet that opens the author's profile screen.
  ///
  /// In en, this message translates to:
  /// **'View Profile'**
  String get authorTrustViewProfile;

  /// Button in the author trust sheet that opens the trust-breakdown fan-in map.
  ///
  /// In en, this message translates to:
  /// **'Why this score'**
  String get trustBreakdownWhyEntry;

  /// Title of the trust-breakdown sheet.
  ///
  /// In en, this message translates to:
  /// **'Why this trust score'**
  String get trustBreakdownTitle;

  /// Honest absent state of the trust-breakdown sheet when neither the viewer nor any trusted peer speaks under the tag.
  ///
  /// In en, this message translates to:
  /// **'Nothing to explain under #{tag} yet - you have not rated {author}, and nobody you trust has reported about them.'**
  String trustBreakdownNoEvidence(String tag, String author);

  /// Sentence above the trust-breakdown map when only the viewer's own ratings carry the score.
  ///
  /// In en, this message translates to:
  /// **'Under #{tag}, this score is your own ratings of {author}, nothing else.'**
  String trustBreakdownOwnOnly(String tag, String author);

  /// Sentence above the trust-breakdown map when only discounted peer reports carry the score.
  ///
  /// In en, this message translates to:
  /// **'Under #{tag}, this score is built only from people you trust - you have not rated {author} directly.'**
  String trustBreakdownPeersOnly(String tag, String author);

  /// Sentence above the trust-breakdown map when both sides speak and the pot is thick enough to read as settled. The /5 figure is primary (the card chip's scale); the raw fused cell rides as the parenthetical bridge between the two scales.
  ///
  /// In en, this message translates to:
  /// **'Under #{tag}, your own ratings and reported voices together give {score} / 5 (raw cell: {raw}).'**
  String trustBreakdownBothCertain(String tag, String score, String raw);

  /// Sentence above the trust-breakdown map when both sides speak but the fused uncertainty is still high. Same /5-primary, raw-parenthetical convention as trustBreakdownBothCertain.
  ///
  /// In en, this message translates to:
  /// **'Under #{tag}, your own ratings and reported voices together give {score} / 5 (raw cell: {raw}) - still uncertain, the pot is thin.'**
  String trustBreakdownBothUncertain(String tag, String score, String raw);

  /// Caption on a peer node in the trust-breakdown map: the viewer's trust in that peer and the verdict the peer's reported evidence carries, both on the /5 card-chip scale.
  ///
  /// In en, this message translates to:
  /// **'you trust {trust} - says {verdict}'**
  String trustBreakdownPeerRow(String trust, String verdict);

  /// Caption on a peer node in the trust-breakdown map: how much of the peer's reported evidence mass the viewer's trust projection let into the fused score.
  ///
  /// In en, this message translates to:
  /// **'{share} counted'**
  String trustBreakdownPeerShare(String share);

  /// Explainer caption under the trust-breakdown map: what decides a voice's weight and how to read edge width.
  ///
  /// In en, this message translates to:
  /// **'Your trust in a person decides how much of their view reaches the score. Edge width is weight - a voice you barely trust arrives thin.'**
  String get trustBreakdownHowItWorks;

  /// Load error inside the trust-breakdown sheet, shown with a retry affordance.
  ///
  /// In en, this message translates to:
  /// **'The breakdown could not be loaded.'**
  String get trustBreakdownError;

  /// Word carried next to the score badge on the trust-breakdown map when the fused uncertainty is still high - text, never color alone.
  ///
  /// In en, this message translates to:
  /// **'uncertain'**
  String get trustBreakdownUncertain;

  /// Tooltip of the trust-breakdown sheet's legend button.
  ///
  /// In en, this message translates to:
  /// **'How to read the map'**
  String get trustBreakdownLegendTooltip;

  /// Formula line at the foot of the trust-breakdown legend: the projection rule behind each peer node's 'counted' caption and the /5-vs-raw scale bridge.
  ///
  /// In en, this message translates to:
  /// **'A voice\'s reported evidence R+W is projected by your trust in it; the counted share is what reached the score. Scores print on the card\'s /5 scale, with the raw fused cell underneath.'**
  String get trustBreakdownLegendFormula;

  /// Title of the trust-breakdown map's legend sheet.
  ///
  /// In en, this message translates to:
  /// **'Reading the map'**
  String get trustBreakdownLegendTitle;

  /// Legend row explaining the viewer node of the trust-breakdown map.
  ///
  /// In en, this message translates to:
  /// **'you - your trust starts here and flows right'**
  String get trustBreakdownLegendYouRow;

  /// Legend row explaining the amber you-to-person edge width.
  ///
  /// In en, this message translates to:
  /// **'the weight you give this person - wider means you trust them more'**
  String get trustBreakdownLegendTrustEdgeRow;

  /// Legend row explaining the positive person-to-author edge.
  ///
  /// In en, this message translates to:
  /// **'their supportive report, arriving at the weight you gave it'**
  String get trustBreakdownLegendSupportRow;

  /// Legend row explaining the negative person-to-author edge.
  ///
  /// In en, this message translates to:
  /// **'their negative report, arriving at the weight you gave it'**
  String get trustBreakdownLegendDistrustRow;

  /// Legend row explaining the hairline gray person-to-author edge (near-zero discounted mass).
  ///
  /// In en, this message translates to:
  /// **'a voice your trust nearly muted - it reached you, at almost no weight'**
  String get trustBreakdownLegendMutedRow;

  /// Legend row explaining the direct you-to-author edge.
  ///
  /// In en, this message translates to:
  /// **'your own ratings, reaching the score directly'**
  String get trustBreakdownLegendOwnRow;

  /// Title of the person-variant report sheet (block-and-report ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Report person'**
  String get moderationReportPerson;

  /// Intro of the person-variant report sheet, addressed to the person's nickname: what a person flag is and does not do.
  ///
  /// In en, this message translates to:
  /// **'Flag {nickname} as a person. This publishes a signed label proposal; each reader\'\'s trust and settings decide its presentation. It never deletes content network-wide or notifies the subject.'**
  String moderationFlagPersonIntro(String nickname);

  /// The report entry on another person's profile (block-and-report ticket 02); opens the person-variant report sheet.
  ///
  /// In en, this message translates to:
  /// **'Report'**
  String get profileReportPerson;

  /// Heading over the trusted person-label badge row on a profile (block-and-report ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Trusted reports about this person'**
  String get personFlagsTrustedHeading;

  /// Title of the report (flag) sheet.
  ///
  /// In en, this message translates to:
  /// **'Report post'**
  String get moderationReportPost;

  /// Intro of the report sheet, addressed to the post author's nickname: what a flag is and what it does and does not do. The double single-quote is the ICU escape for a literal apostrophe.
  ///
  /// In en, this message translates to:
  /// **'Flag {nickname}\'\'s post. This publishes a signed label proposal; each reader\'\'s trust and settings decide whether it badges, blurs, hides, or detaches. Nothing is deleted network-wide.'**
  String moderationFlagIntro(String nickname);

  /// Checkbox selecting the post's author as one report target.
  ///
  /// In en, this message translates to:
  /// **'Author'**
  String get moderationTargetAuthor;

  /// Checkbox selecting the post as one report target.
  ///
  /// In en, this message translates to:
  /// **'Post'**
  String get moderationTargetPost;

  /// Checkbox selecting one or more attachments as report targets.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get moderationTargetMedia;

  /// Checkbox label identifying one selectable attachment in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Attachment {index}'**
  String moderationAttachmentLabel(int index);

  /// Validation message when Media is checked but no attachment is selected.
  ///
  /// In en, this message translates to:
  /// **'Choose at least one attachment to report.'**
  String get moderationPickMedia;

  /// Button over a trusted flagged attachment; names the warning and reveals only that attachment when tapped.
  ///
  /// In en, this message translates to:
  /// **'Content warning: {value}. Show attachment'**
  String mediaContentWarning(String value);

  /// Group heading over the warning-severity reasons in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Warnings'**
  String get moderationGroupWarnings;

  /// Group heading over the neutral-note reasons in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Notes'**
  String get moderationGroupNotes;

  /// Group heading over the positive-signal reasons in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Positive'**
  String get moderationGroupPositive;

  /// Report reason chip: the post is spam.
  ///
  /// In en, this message translates to:
  /// **'Spam'**
  String get moderationReasonSpam;

  /// Report reason chip: the post is harassment.
  ///
  /// In en, this message translates to:
  /// **'Harassment'**
  String get moderationReasonHarassment;

  /// Report reason chip: the post is misinformation.
  ///
  /// In en, this message translates to:
  /// **'Misinformation'**
  String get moderationReasonMisinformation;

  /// Report reason chip: the post is illegal content.
  ///
  /// In en, this message translates to:
  /// **'Illegal content'**
  String get moderationReasonIllegal;

  /// Report reason chip: the post does not belong on one of its tags; picking it opens the tag picker.
  ///
  /// In en, this message translates to:
  /// **'Off-topic (picks a tag)'**
  String get moderationReasonOffTopic;

  /// Report reason chip: the post is not safe for work; authors may apply this to their own posts.
  ///
  /// In en, this message translates to:
  /// **'NSFW (self-label allowed)'**
  String get moderationReasonNsfw;

  /// Report reason chip: the content is AI-generated; shared base vocabulary, informational badge by default.
  ///
  /// In en, this message translates to:
  /// **'AI-generated'**
  String get moderationReasonAiGenerated;

  /// Report reason chip: the post lacks a source for its claims.
  ///
  /// In en, this message translates to:
  /// **'Missing source'**
  String get moderationReasonMissingSource;

  /// Report reason chip: the post's content is outdated.
  ///
  /// In en, this message translates to:
  /// **'Outdated'**
  String get moderationReasonOutdated;

  /// Report reason chip: the post needs a violence content warning.
  ///
  /// In en, this message translates to:
  /// **'Violence'**
  String get moderationReasonCwViolence;

  /// Report reason chip: the post needs a gore content warning.
  ///
  /// In en, this message translates to:
  /// **'Gore'**
  String get moderationReasonCwGore;

  /// Report reason chip: the post needs a sexual-content warning.
  ///
  /// In en, this message translates to:
  /// **'Sexual content'**
  String get moderationReasonCwSexual;

  /// Report group for safety and abuse allegations.
  ///
  /// In en, this message translates to:
  /// **'Safety & abuse'**
  String get moderationGroupSafety;

  /// Report group for deception and manipulation allegations.
  ///
  /// In en, this message translates to:
  /// **'Deception & manipulation'**
  String get moderationGroupDeception;

  /// Report reason: hate or discrimination toward a protected group.
  ///
  /// In en, this message translates to:
  /// **'Hate or discrimination'**
  String get moderationReasonHate;

  /// Report reason: a threat or incitement.
  ///
  /// In en, this message translates to:
  /// **'Threat or incitement'**
  String get moderationReasonThreat;

  /// Report reason: non-consensual private identifying information.
  ///
  /// In en, this message translates to:
  /// **'Doxxing / private information'**
  String get moderationReasonDoxxing;

  /// Report reason: a scam or fraud.
  ///
  /// In en, this message translates to:
  /// **'Scam or fraud'**
  String get moderationReasonScam;

  /// Report reason: malware or phishing.
  ///
  /// In en, this message translates to:
  /// **'Malware or phishing'**
  String get moderationReasonMalware;

  /// Report reason: sexual or intimate content shared without consent.
  ///
  /// In en, this message translates to:
  /// **'Non-consensual sexual content'**
  String get moderationReasonNonconsensualSexualContent;

  /// Report reason: child sexual abuse material.
  ///
  /// In en, this message translates to:
  /// **'Child sexual abuse material'**
  String get moderationReasonCsam;

  /// Report reason: deceptively manipulated media.
  ///
  /// In en, this message translates to:
  /// **'Manipulated media'**
  String get moderationReasonManipulatedMedia;

  /// CW category: non-explicit nudity.
  ///
  /// In en, this message translates to:
  /// **'Nudity'**
  String get moderationReasonCwNudity;

  /// CW category: explicit sexual media.
  ///
  /// In en, this message translates to:
  /// **'Explicit sexual media'**
  String get moderationReasonCwPorn;

  /// CW category: sexual violence.
  ///
  /// In en, this message translates to:
  /// **'Sexual violence'**
  String get moderationReasonCwSexualViolence;

  /// CW category: war.
  ///
  /// In en, this message translates to:
  /// **'War'**
  String get moderationReasonCwWar;

  /// CW category: death.
  ///
  /// In en, this message translates to:
  /// **'Death'**
  String get moderationReasonCwDeath;

  /// CW category: animal abuse.
  ///
  /// In en, this message translates to:
  /// **'Animal abuse'**
  String get moderationReasonCwAnimalAbuse;

  /// CW category: self-harm.
  ///
  /// In en, this message translates to:
  /// **'Self-harm'**
  String get moderationReasonCwSelfHarm;

  /// CW category: suicide.
  ///
  /// In en, this message translates to:
  /// **'Suicide'**
  String get moderationReasonCwSuicide;

  /// CW category: eating disorders.
  ///
  /// In en, this message translates to:
  /// **'Eating disorders'**
  String get moderationReasonCwEatingDisorder;

  /// CW category: substance use.
  ///
  /// In en, this message translates to:
  /// **'Substance use'**
  String get moderationReasonCwSubstanceUse;

  /// CW category: flashing or strobing lights.
  ///
  /// In en, this message translates to:
  /// **'Flashing lights'**
  String get moderationReasonCwFlashing;

  /// CW category: entertainment spoilers.
  ///
  /// In en, this message translates to:
  /// **'Spoilers'**
  String get moderationReasonCwSpoilers;

  /// CW category: a bare NIP-36 warning without a qualified category.
  ///
  /// In en, this message translates to:
  /// **'Unspecified sensitive content'**
  String get moderationReasonCwUnspecified;

  /// CW picker group for sexual content and nudity.
  ///
  /// In en, this message translates to:
  /// **'Sexual content & nudity'**
  String get cwGroupSexual;

  /// CW picker group for violence and distress.
  ///
  /// In en, this message translates to:
  /// **'Violence & distress'**
  String get cwGroupViolence;

  /// CW picker group for mental and physical health.
  ///
  /// In en, this message translates to:
  /// **'Mental & physical health'**
  String get cwGroupHealth;

  /// CW picker group for accessibility warnings.
  ///
  /// In en, this message translates to:
  /// **'Accessibility'**
  String get cwGroupAccessibility;

  /// CW picker group for entertainment warnings.
  ///
  /// In en, this message translates to:
  /// **'Entertainment'**
  String get cwGroupEntertainment;

  /// Dropdown adding one standard or custom CW category at a time.
  ///
  /// In en, this message translates to:
  /// **'Choose a warning category to add'**
  String get moderationCwSelectCategory;

  /// CW picker group for custom categories held on this device.
  ///
  /// In en, this message translates to:
  /// **'Seen or custom on this device'**
  String get moderationCwSeenSection;

  /// Settings heading for show, blur, and hide CW actions.
  ///
  /// In en, this message translates to:
  /// **'Content-warning responses'**
  String get settingsCwPolicyTitle;

  /// Explanation of CW actions and local synonyms.
  ///
  /// In en, this message translates to:
  /// **'Choose what each warning does for you. Synonyms share the canonical category\'\'s response and are selected canonically when you compose.'**
  String get settingsCwPolicySubtitle;

  /// Selector for the default action on unconfigured CW categories.
  ///
  /// In en, this message translates to:
  /// **'Default for categories you have not configured'**
  String get settingsCwDefaultLabel;

  /// CW action: show content without a cover.
  ///
  /// In en, this message translates to:
  /// **'Show'**
  String get settingsCwShow;

  /// CW action: blur content behind a reveal.
  ///
  /// In en, this message translates to:
  /// **'Blur'**
  String get settingsCwBlur;

  /// CW action: hide content from ordinary feeds.
  ///
  /// In en, this message translates to:
  /// **'Hide'**
  String get settingsCwHide;

  /// Bulk action applying one response to a CW group.
  ///
  /// In en, this message translates to:
  /// **'Set every category in this group'**
  String get settingsCwSetGroup;

  /// Settings heading for local CW synonyms.
  ///
  /// In en, this message translates to:
  /// **'Warning synonyms'**
  String get settingsCwSynonymsTitle;

  /// Explains local synonym scope and signed-event preservation.
  ///
  /// In en, this message translates to:
  /// **'Local only. For example, map strobe to flashing; signed events are never rewritten.'**
  String get settingsCwSynonymsSubtitle;

  /// Input for the alias in a new CW synonym.
  ///
  /// In en, this message translates to:
  /// **'Alias'**
  String get settingsCwSynonymAliasLabel;

  /// Input for the canonical category in a new CW synonym.
  ///
  /// In en, this message translates to:
  /// **'Canonical category'**
  String get settingsCwSynonymCanonicalLabel;

  /// Button adding a local CW synonym.
  ///
  /// In en, this message translates to:
  /// **'Add warning synonym'**
  String get settingsCwSynonymAdd;

  /// Button removing a local CW synonym.
  ///
  /// In en, this message translates to:
  /// **'Remove warning synonym'**
  String get settingsCwSynonymRemove;

  /// One local CW synonym mapping.
  ///
  /// In en, this message translates to:
  /// **'{alias} → {canonical}'**
  String settingsCwSynonymPair(String alias, String canonical);

  /// Reveal row for a native NIP-36 warning whose selected action is hide.
  ///
  /// In en, this message translates to:
  /// **'Hidden by the author warning: {value}. Review remains available.'**
  String postHiddenAuthorWarning(String value);

  /// Reveal row for a non-spam applied report; reviewing the accusation stays possible.
  ///
  /// In en, this message translates to:
  /// **'Hidden — reported as {value} by {count, plural, =1{1 person} other{{count} people}} you see. Review remains available.'**
  String postHiddenReportedAs(String value, int count);

  /// Button opening an explicit ephemeral review of reported media.
  ///
  /// In en, this message translates to:
  /// **'Review reported media without saving it'**
  String get mediaReviewRequired;

  /// Badge for a NIP-36 warning signed into the post itself.
  ///
  /// In en, this message translates to:
  /// **'Author warning: {category}'**
  String postNativeContentWarning(String category);

  /// Positive report reason chip: the post is well sourced.
  ///
  /// In en, this message translates to:
  /// **'Well sourced'**
  String get moderationReasonWellSourced;

  /// Positive report reason chip: the post is written in good faith.
  ///
  /// In en, this message translates to:
  /// **'Good faith'**
  String get moderationReasonGoodFaith;

  /// Label above the tag picker shown when the off-topic reason is selected.
  ///
  /// In en, this message translates to:
  /// **'Off-topic for which tag?'**
  String get moderationOffTopicForWhichTag;

  /// Heading for the dedicated CW category picker. One flag carries one CW category, chosen here rather than by reusing the prose reason field.
  ///
  /// In en, this message translates to:
  /// **'Content warning category'**
  String get moderationCwSection;

  /// Opens/commits the custom CW category input. Existing categories are selected silently, never duplicated.
  ///
  /// In en, this message translates to:
  /// **'Add custom warning'**
  String get moderationCwAdd;

  /// Input hint for the add-new CW category. Namespaces normalize to cw-<category> with lowercase dasherized input.
  ///
  /// In en, this message translates to:
  /// **'New category (spaces become dashes)'**
  String get moderationCwCustomHint;

  /// Hint of the custom label-value field in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Custom value (optional, open vocabulary)'**
  String get moderationCustomValueHint;

  /// Avatar picker uploaded bytes but no mirror URL came back (no Blossom server configured).
  ///
  /// In en, this message translates to:
  /// **'Upload returned no mirror URL — picture not set'**
  String get profileEditorAvatarUploadNoUrl;

  /// Avatar pick/upload failed; the old avatar stays.
  ///
  /// In en, this message translates to:
  /// **'Avatar upload failed: {error}'**
  String profileEditorAvatarUploadFailed(String error);

  /// Hint of the free-text reason field in the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Reason (optional)'**
  String get moderationReasonHint;

  /// Heading of the tag-block section at the bottom of the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Block a tag'**
  String get moderationBlockTagSection;

  /// Explains what blocking a tag does, under the tag-block section heading.
  ///
  /// In en, this message translates to:
  /// **'Never store anything carrying a blocked tag on this device. Your own posts survive it.'**
  String get moderationBlockTagExplanation;

  /// Submit button of the report sheet.
  ///
  /// In en, this message translates to:
  /// **'Submit report'**
  String get moderationSubmitReport;

  /// Title of the report sheet when opened as the add-content-warning entry: the frame is the warning picker, not a report form.
  ///
  /// In en, this message translates to:
  /// **'Add content warning'**
  String get moderationCwTitle;

  /// Intro line of the add-content-warning sheet: what attaching a warning does, in one sentence.
  ///
  /// In en, this message translates to:
  /// **'Attach a signed warning proposal. Your response settings and each reader\'\'s trust decide whether it badges, blurs, or hides; nothing is deleted network-wide.'**
  String get moderationCwIntro;

  /// Submit button of the add-content-warning sheet.
  ///
  /// In en, this message translates to:
  /// **'Attach warning'**
  String get moderationCwSubmit;

  /// Snack-bar validation error when submitting the off-topic reason without picking a tag.
  ///
  /// In en, this message translates to:
  /// **'Pick which tag the post is off-topic for'**
  String get moderationPickOffTopicTag;

  /// Snack-bar confirmation after a report (flag) was submitted.
  ///
  /// In en, this message translates to:
  /// **'Report submitted'**
  String get moderationReportSubmitted;

  /// Snack-bar error shown when submitting a report failed.
  ///
  /// In en, this message translates to:
  /// **'Report not submitted: {error}'**
  String moderationReportFailed(String error);

  /// Snack-bar validation error when the alias sheet's other-spelling field is empty or equals the seed tag.
  ///
  /// In en, this message translates to:
  /// **'name the OTHER spelling of the same tag'**
  String get tagAliasNameOtherSpelling;

  /// Snack-bar confirmation after an alias declaration was signed and sent.
  ///
  /// In en, this message translates to:
  /// **'alias declared'**
  String get tagAliasDeclared;

  /// Snack-bar error shown when an alias declaration failed.
  ///
  /// In en, this message translates to:
  /// **'declare failed: {error}'**
  String tagAliasDeclareFailed(String error);

  /// Title of the complete alias-management catalogue opened from the tag browser.
  ///
  /// In en, this message translates to:
  /// **'Tag aliases'**
  String get tagAliasAllTitle;

  /// Title of alias management scoped to one tag.
  ///
  /// In en, this message translates to:
  /// **'Aliases for #{tag}'**
  String tagAliasManageTitle(String tag);

  /// Tag-browser entry and inline-suggestion action that opens alias management.
  ///
  /// In en, this message translates to:
  /// **'Manage aliases'**
  String get tagAliasManageEntry;

  /// Plain-language scope and local-versus-public explanation at the top of alias management.
  ///
  /// In en, this message translates to:
  /// **'Accept or dismiss attributable declarations locally. Accepted groups affect feeds, search, related posts, trust, moderation, and tag requests. Public declaration is a separate action.'**
  String get tagAliasSummary;

  /// Section containing eligible, undecided alias pairs.
  ///
  /// In en, this message translates to:
  /// **'Pending suggestions'**
  String get tagAliasPendingHeader;

  /// Section containing pairs hidden until the user explicitly undoes dismissal.
  ///
  /// In en, this message translates to:
  /// **'Dismissed'**
  String get tagAliasDismissedHeader;

  /// Section containing current transitive accepted groups.
  ///
  /// In en, this message translates to:
  /// **'Accepted groups'**
  String get tagAliasGroupsHeader;

  /// Section retaining raw signed declarations and their state.
  ///
  /// In en, this message translates to:
  /// **'Declaration history'**
  String get tagAliasHistoryHeader;

  /// Empty state for a tag with no alias evidence.
  ///
  /// In en, this message translates to:
  /// **'No declarations or accepted groups for this tag yet. You can make a separate public declaration below.'**
  String get tagAliasEmpty;

  /// Retryable alias-overview load error.
  ///
  /// In en, this message translates to:
  /// **'Could not load aliases: {error}'**
  String tagAliasLoadFailed(String error);

  /// Snack-bar error when an accept/dismiss alias-declaration verdict fails to save.
  ///
  /// In en, this message translates to:
  /// **'Verdict not saved: {error}'**
  String aliasVerdictActionFailed(String error);

  /// Error shown when a local alias mutation, trust write, or group control fails.
  ///
  /// In en, this message translates to:
  /// **'Alias action failed: {error}'**
  String tagAliasActionFailed(String error);

  /// Distinct-declarer evidence count for one aggregate pair. Czech uses the same ICU categories in its translation.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} declarer} few{{count} declarers} many{{count} declarers} other{{count} declarers}}'**
  String tagAliasDeclarers(int count);

  /// The one calm inline suggestion in a relevant tag feed; pair includes both # spellings.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{One declaration suggests {pair} name the same topic.} other{{count} declarers suggest {pair} name the same topic.}}'**
  String tagAliasInlineSuggestion(int count, String pair);

  /// Heading of an aggregate suggestion; pair contains the original # spellings.
  ///
  /// In en, this message translates to:
  /// **'Do {pair} name the same topic?'**
  String tagAliasPairQuestion(String pair);

  /// Suggestion ranking and threshold evidence.
  ///
  /// In en, this message translates to:
  /// **'Strongest declarer aliasing expertise: {score}. Declarer scores are never added together.'**
  String tagAliasStrongestScore(String score);

  /// Inline feed action that opens the full preview before acceptance.
  ///
  /// In en, this message translates to:
  /// **'Review alias'**
  String get tagAliasReview;

  /// Accepts only the declaration IDs frozen in this suggestion and confirmed group preview.
  ///
  /// In en, this message translates to:
  /// **'Accept presented declarations'**
  String get tagAliasAccept;

  /// Persistently hides this pair without publishing a rating or declaration.
  ///
  /// In en, this message translates to:
  /// **'Dismiss pair'**
  String get tagAliasDismiss;

  /// Restores a suppressed pair to its current eligible state.
  ///
  /// In en, this message translates to:
  /// **'Undo dismissal'**
  String get tagAliasUndoDismiss;

  /// Honest success feedback after local aggregate acceptance.
  ///
  /// In en, this message translates to:
  /// **'Presented declarations accepted locally. Nothing was published.'**
  String get tagAliasAcceptedFeedback;

  /// Honest success feedback after persistent pair dismissal.
  ///
  /// In en, this message translates to:
  /// **'Pair dismissed locally until you undo it. Nothing was published.'**
  String get tagAliasDismissedFeedback;

  /// Explains why acceptance is disabled while its exact preview has conflicts.
  ///
  /// In en, this message translates to:
  /// **'Resolve every moderation and pin conflict before accepting. Accepting never erases these controls.'**
  String get tagAliasConflictPending;

  /// Heading above explicit unblock and unpin actions.
  ///
  /// In en, this message translates to:
  /// **'Conflicts to resolve'**
  String get tagAliasConflictsHeader;

  /// Explicitly resolves a block conflict for one literal member.
  ///
  /// In en, this message translates to:
  /// **'Unblock #{tag}'**
  String tagAliasUnblockMember(String tag);

  /// Explicitly resolves a pin or subscription conflict for one literal member.
  ///
  /// In en, this message translates to:
  /// **'Unpin #{tag}'**
  String tagAliasUnpinMember(String tag);

  /// Preview label before acceptance.
  ///
  /// In en, this message translates to:
  /// **'Resulting transitive group'**
  String get tagAliasResultingGroup;

  /// Pre-acceptance disclosure of exact expanded want membership; tags is a complete # list.
  ///
  /// In en, this message translates to:
  /// **'Every tag-scoped request for a member will also ask for: {tags}'**
  String tagAliasWantExpansion(String tags);

  /// Consumer effects and signed-spelling guarantee shown before acceptance.
  ///
  /// In en, this message translates to:
  /// **'Feeds, search, related discovery, merged trust evidence, and local moderation use only accepted groups. Existing post spellings stay signed and unchanged.'**
  String get tagAliasAppliedEffects;

  /// Empty accepted-groups section.
  ///
  /// In en, this message translates to:
  /// **'No accepted groups yet.'**
  String get tagAliasNoGroups;

  /// Expandable detail for a compact +N group label.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{Show the member} other{Show all {count} members}}'**
  String tagAliasAllMembers(int count);

  /// Display-label behavior in an accepted group.
  ///
  /// In en, this message translates to:
  /// **'Posts keep their original spellings unless you explicitly choose a local replacement below.'**
  String get tagAliasOriginalSpellings;

  /// Explains optional local display replacement.
  ///
  /// In en, this message translates to:
  /// **'A replacement changes presentation only on this device. It never rewrites signed posts.'**
  String get tagAliasDisplayExplanation;

  /// Explicit local replacement choice for one exact member.
  ///
  /// In en, this message translates to:
  /// **'Display #{tag} everywhere'**
  String tagAliasDisplayChoice(String tag);

  /// Clears local display replacement.
  ///
  /// In en, this message translates to:
  /// **'Use combined labels and original spellings'**
  String get tagAliasResetDisplay;

  /// Success feedback after display replacement or reset.
  ///
  /// In en, this message translates to:
  /// **'Display choice saved locally.'**
  String get tagAliasDisplaySaved;

  /// Success after literal or confirmed group pin, subscription, or moderation settings change.
  ///
  /// In en, this message translates to:
  /// **'Member settings saved on this device.'**
  String get tagAliasControlsSaved;

  /// Separate public-declaration form explanation.
  ///
  /// In en, this message translates to:
  /// **'Declare two spellings publicly. Your own declaration is accepted locally immediately; accepting or dismissing other declarations never publishes expertise.'**
  String get tagAliasDeclareExplainer;

  /// In-progress public declaration state.
  ///
  /// In en, this message translates to:
  /// **'Publishing declaration'**
  String get tagAliasDeclaring;

  /// Successful public declaration and immediate local acceptance feedback.
  ///
  /// In en, this message translates to:
  /// **'Declaration signed and published. It is accepted locally.'**
  String get tagAliasDeclaredPublished;

  /// Honest partial-success declaration feedback.
  ///
  /// In en, this message translates to:
  /// **'Declaration signed and accepted locally, but publication failed. It remains marked unpublished.'**
  String get tagAliasSavedUnpublished;

  /// Declaration local state.
  ///
  /// In en, this message translates to:
  /// **'Accepted locally'**
  String get tagAliasStateAccepted;

  /// Declaration local state.
  ///
  /// In en, this message translates to:
  /// **'Pending local decision'**
  String get tagAliasStatePending;

  /// Declaration local state.
  ///
  /// In en, this message translates to:
  /// **'Dismissed locally'**
  String get tagAliasStateDismissed;

  /// Declaration local state after reversible removal.
  ///
  /// In en, this message translates to:
  /// **'Removed locally; raw declaration retained'**
  String get tagAliasStateRemoved;

  /// Publication provenance.
  ///
  /// In en, this message translates to:
  /// **'Declaration published'**
  String get tagAliasPublicationPublished;

  /// Honest failed-publication provenance.
  ///
  /// In en, this message translates to:
  /// **'Saved locally; declaration publication failed'**
  String get tagAliasPublicationUnpublished;

  /// Foreign declaration provenance.
  ///
  /// In en, this message translates to:
  /// **'Received from signed declaration'**
  String get tagAliasPublicationReceived;

  /// Per-declaration person and UTC creation-date provenance.
  ///
  /// In en, this message translates to:
  /// **'Declared by {person} on {date}'**
  String tagAliasDeclaredBy(String person, String date);

  /// Signed original event ID used for provenance and withdrawal.
  ///
  /// In en, this message translates to:
  /// **'Original event: {eventId}'**
  String tagAliasOriginalEvent(String eventId);

  /// The declaration's effective score used for suggestion eligibility.
  ///
  /// In en, this message translates to:
  /// **'Blended aliasing expertise at the lower endpoint: {score}'**
  String tagAliasAliasingExpertise(String score);

  /// One endpoint's blended aliasing expertise; both endpoints are displayed.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: {score}'**
  String tagAliasEndpointExpertise(String tag, String score);

  /// Reversible local edge removal; publishes nothing.
  ///
  /// In en, this message translates to:
  /// **'Remove this declaration locally'**
  String get tagAliasRemoveLocally;

  /// Restores the declaration's previous local state.
  ///
  /// In en, this message translates to:
  /// **'Undo local removal'**
  String get tagAliasUndoRemoval;

  /// Success feedback after local removal.
  ///
  /// In en, this message translates to:
  /// **'Declaration removed locally. Its signed history remains.'**
  String get tagAliasRemovedLocally;

  /// Success feedback after undoing local removal.
  ///
  /// In en, this message translates to:
  /// **'Local removal undone.'**
  String get tagAliasRestored;

  /// Starts own signed kind-8805 withdrawal; never available as a network veto for foreign declarations.
  ///
  /// In en, this message translates to:
  /// **'Withdraw my declaration'**
  String get tagAliasWithdrawOwn;

  /// Own-withdrawal confirmation; pair contains original # spellings.
  ///
  /// In en, this message translates to:
  /// **'Withdraw {pair}?'**
  String tagAliasWithdrawConfirmTitle(String pair);

  /// Explains signed withdrawal semantics before confirmation.
  ///
  /// In en, this message translates to:
  /// **'This signs a new withdrawal referring to your original declaration event. Raw history is retained. Other declarers are unaffected.'**
  String get tagAliasWithdrawConfirmBody;

  /// Successful own-withdrawal feedback.
  ///
  /// In en, this message translates to:
  /// **'Withdrawal signed and published. Your declaration remains in history.'**
  String get tagAliasWithdrawnPublished;

  /// Honest partial-success withdrawal feedback.
  ///
  /// In en, this message translates to:
  /// **'Withdrawal saved locally, but publication failed. Raw history and the unpublished state remain visible.'**
  String get tagAliasWithdrawalUnpublished;

  /// Declaration withdrawal state.
  ///
  /// In en, this message translates to:
  /// **'Withdrawn by the original declarer'**
  String get tagAliasWithdrawnState;

  /// Original declarer's signed withdrawal person and date provenance.
  ///
  /// In en, this message translates to:
  /// **'Withdrawn by {person} on {date}'**
  String tagAliasWithdrawnByOn(String person, String date);

  /// Withdrawal publication provenance.
  ///
  /// In en, this message translates to:
  /// **'Withdrawal published'**
  String get tagAliasWithdrawalPublished;

  /// Withdrawal publication failure remains visible after restart.
  ///
  /// In en, this message translates to:
  /// **'Withdrawal saved locally; publication failed'**
  String get tagAliasWithdrawalSavedLocally;

  /// Foreign signed withdrawal provenance.
  ///
  /// In en, this message translates to:
  /// **'Signed withdrawal received'**
  String get tagAliasWithdrawalReceived;

  /// Starts confirmed group-level pin and subscription change.
  ///
  /// In en, this message translates to:
  /// **'Pin and subscribe to all members'**
  String get tagAliasPinAll;

  /// Starts confirmed group-level unpin change.
  ///
  /// In en, this message translates to:
  /// **'Unpin all members'**
  String get tagAliasUnpinAll;

  /// Starts confirmed group-level moderation change.
  ///
  /// In en, this message translates to:
  /// **'Block the whole group'**
  String get tagAliasBlockAll;

  /// Starts confirmed group-level unblock change.
  ///
  /// In en, this message translates to:
  /// **'Unblock all members'**
  String get tagAliasUnblockAll;

  /// Confirmed group pin action listing every affected member.
  ///
  /// In en, this message translates to:
  /// **'Pin and subscribe to {tags}?'**
  String tagAliasPinConfirmTitle(String tags);

  /// Group pin confirmation body.
  ///
  /// In en, this message translates to:
  /// **'Each listed literal member will be pinned and subscribed. No other settings change.'**
  String get tagAliasPinConfirmBody;

  /// Confirmed group unpin action listing every affected member.
  ///
  /// In en, this message translates to:
  /// **'Unpin {tags}?'**
  String tagAliasUnpinConfirmTitle(String tags);

  /// Group unpin confirmation body.
  ///
  /// In en, this message translates to:
  /// **'Each listed literal member will be unpinned. Accepted aliases are unchanged, so a later split retains the remaining member settings.'**
  String get tagAliasUnpinConfirmBody;

  /// Confirmed group block action listing every affected member.
  ///
  /// In en, this message translates to:
  /// **'Block {tags}?'**
  String tagAliasBlockConfirmTitle(String tags);

  /// Group block and explicit pin-removal confirmation body.
  ///
  /// In en, this message translates to:
  /// **'Blocking any accepted member blocks the whole group. This blocks each listed member and unpins any pinned members as part of this explicit change.'**
  String get tagAliasBlockConfirmBody;

  /// Confirmed group unblock action listing every affected member.
  ///
  /// In en, this message translates to:
  /// **'Unblock {tags}?'**
  String tagAliasUnblockConfirmTitle(String tags);

  /// Group unblock confirmation body.
  ///
  /// In en, this message translates to:
  /// **'Each listed literal member will be unblocked. Nothing is pinned automatically.'**
  String get tagAliasUnblockConfirmBody;

  /// Accepted-group moderation and member-control explanation.
  ///
  /// In en, this message translates to:
  /// **'A block on any accepted member applies to the whole group. Member settings remain individually editable here and survive later splits.'**
  String get tagAliasModerationApplies;

  /// Input selecting the person whose aggregate and literal trust is inspected.
  ///
  /// In en, this message translates to:
  /// **'Person public key for trust drill-down'**
  String get tagAliasTrustPersonLabel;

  /// Hint for trust drill-down person identity input.
  ///
  /// In en, this message translates to:
  /// **'hex public key'**
  String get tagAliasTrustPersonHint;

  /// Opens aggregate and literal-member trust for a group and entered person.
  ///
  /// In en, this message translates to:
  /// **'Inspect member trust'**
  String get tagAliasTrustAction;

  /// Trust drill-down title with abbreviated person identity.
  ///
  /// In en, this message translates to:
  /// **'Member trust for {person}'**
  String tagAliasTrustTitle(String person);

  /// Read-only backend-merged trust score.
  ///
  /// In en, this message translates to:
  /// **'Merged aggregate read: {score}'**
  String tagAliasAggregateTrust(String score);

  /// Honest absent aggregate state.
  ///
  /// In en, this message translates to:
  /// **'No merged aggregate trust is available for this person.'**
  String get tagAliasAggregateMissing;

  /// Aggregate-versus-literal write contract.
  ///
  /// In en, this message translates to:
  /// **'The aggregate is read-only. Saving a slider writes only its exact literal member tag and never copies a rating across the group.'**
  String get tagAliasAggregateReadOnly;

  /// Literal trust evidence for an exact group member.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: {score}'**
  String tagAliasLiteralTrust(String tag, String score);

  /// Absent literal trust is not misrepresented as zero.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: no literal trust evidence'**
  String tagAliasLiteralMissing(String tag);

  /// Slider accessibility label for a literal-member trust write.
  ///
  /// In en, this message translates to:
  /// **'Set exact trust for #{tag}'**
  String tagAliasSetExactTrust(String tag);

  /// Commits the literal-member slider, never the aggregate.
  ///
  /// In en, this message translates to:
  /// **'Save trust for #{tag}'**
  String tagAliasSaveTrust(String tag);

  /// Progress label for exact literal-member trust write; no public declaration is claimed.
  ///
  /// In en, this message translates to:
  /// **'Saving trust locally'**
  String get tagAliasSavingTrust;

  /// Honest literal trust-write success feedback.
  ///
  /// In en, this message translates to:
  /// **'Trust saved for exact member #{tag}.'**
  String tagAliasTrustSaved(String tag);

  /// Title of the alias sheet: the tag whose spelling group the user is extending.
  ///
  /// In en, this message translates to:
  /// **'other spellings of #{tag}'**
  String tagAliasOtherSpellingsOf(String tag);

  /// Subtitle of the alias sheet: what the declaration does downstream.
  ///
  /// In en, this message translates to:
  /// **'the related-posts rail folds the two spellings together for discovery ranking'**
  String get tagAliasRailExplanation;

  /// Empty state of the alias sheet's list of already-declared aliases.
  ///
  /// In en, this message translates to:
  /// **'no declared aliases yet — be the first to pin one'**
  String get tagAliasNoneYet;

  /// Base tag in the unseeded alias catalogue's declaration form. The existing other-spelling field supplies the second, different alias.
  ///
  /// In en, this message translates to:
  /// **'one existing tag or spelling'**
  String get tagAliasBaseSpellingHint;

  /// Hint of the alias sheet's other-spelling input field.
  ///
  /// In en, this message translates to:
  /// **'another spelling, e.g. dune-herbert'**
  String get tagAliasOtherSpellingHint;

  /// The alias sheet's submit button.
  ///
  /// In en, this message translates to:
  /// **'Declare publicly'**
  String get tagAliasDeclareButton;

  /// Title of the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Suggest Tag Repair'**
  String get tagRepairTitle;

  /// Label above the post's current tag chips in the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Current tags:'**
  String get tagRepairCurrentTags;

  /// Label above the tags selected for repair claims in the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Suggested tags:'**
  String get tagRepairSuggestedTags;

  /// Label above community tag candidates derived from trusted media labels.
  ///
  /// In en, this message translates to:
  /// **'From trusted attachment flags:'**
  String get tagRepairCommunitySuggestions;

  /// Accessibility label for accepting one media-derived community tag candidate.
  ///
  /// In en, this message translates to:
  /// **'Accept community suggestion #{tag}'**
  String tagRepairAcceptCommunitySuggestion(String tag);

  /// Hint of the tag search field in the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Search tags...'**
  String get tagRepairSearchHint;

  /// Button that reveals the tag search field in the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Add tag'**
  String get tagRepairAddTag;

  /// Submit button of the tag-repair sheet.
  ///
  /// In en, this message translates to:
  /// **'Submit Repair'**
  String get tagRepairSubmit;

  /// Snack-bar confirmation after a tag repair was submitted.
  ///
  /// In en, this message translates to:
  /// **'Tag repair submitted'**
  String get tagRepairSubmitted;

  /// Snack-bar error shown when submitting a tag repair failed.
  ///
  /// In en, this message translates to:
  /// **'Tag repair not submitted: {error}'**
  String tagRepairFailed(String error);

  /// Header of the Settings section for connectivity-related sub-screens (relays, sync, P2P swarm).
  ///
  /// In en, this message translates to:
  /// **'Network'**
  String get settingsSectionNetwork;

  /// Title of the Settings row that opens the node/relay status screen.
  ///
  /// In en, this message translates to:
  /// **'Relays & Peers'**
  String get settingsRelaysPeersTitle;

  /// Subtitle of the Relays & Peers row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Manage connected relay peers'**
  String get settingsRelaysPeersSubtitle;

  /// Title of the (placeholder) Settings row for background sync configuration.
  ///
  /// In en, this message translates to:
  /// **'Data Sync'**
  String get settingsDataSyncTitle;

  /// Subtitle of the Data Sync row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Configure background sync intervals'**
  String get settingsDataSyncSubtitle;

  /// Snack-bar shown when the Data Sync row is tapped: the sub-screen does not exist yet.
  ///
  /// In en, this message translates to:
  /// **'Data Sync settings coming soon'**
  String get settingsDataSyncComingSoon;

  /// Subtitle of the retained local cached-media page.
  ///
  /// In en, this message translates to:
  /// **'Store and provide local media'**
  String get settingsP2pSwarmSubtitle;

  /// Header of the Settings section for media and storage sub-screens.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get settingsSectionMedia;

  /// Subtitle of the Cached Media row in Settings.
  ///
  /// In en, this message translates to:
  /// **'What this node stores and serves to peers'**
  String get settingsCachedMediaSubtitle;

  /// Subtitle of the Storage row in Settings (cache budget configuration).
  ///
  /// In en, this message translates to:
  /// **'Cache budgets for notes from followed authors and tags'**
  String get settingsStorageSubtitle;

  /// Header of the Settings section for keys and profile.
  ///
  /// In en, this message translates to:
  /// **'Identity'**
  String get settingsSectionIdentity;

  /// Title of the (placeholder) Settings row for cryptographic key management.
  ///
  /// In en, this message translates to:
  /// **'Keys & Security'**
  String get settingsKeysSecurityTitle;

  /// Subtitle of the Keys & Security row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Manage your cryptographic identity'**
  String get settingsKeysSecuritySubtitle;

  /// Snack-bar shown when the Keys & Security row is tapped: the sub-screen does not exist yet.
  ///
  /// In en, this message translates to:
  /// **'Key management coming soon'**
  String get settingsKeysComingSoon;

  /// Title of the Settings row that opens the profile editor.
  ///
  /// In en, this message translates to:
  /// **'Profile Details'**
  String get settingsProfileDetailsTitle;

  /// Subtitle of the Profile Details row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Update nickname and avatar'**
  String get settingsProfileDetailsSubtitle;

  /// Header of the Settings section for web-of-trust configuration. WoT is the established abbreviation of Web of Trust; keep it or expand per target-language convention.
  ///
  /// In en, this message translates to:
  /// **'Web of Trust (WoT)'**
  String get settingsSectionWot;

  /// Title of the (placeholder) Settings row for web-of-trust thresholds.
  ///
  /// In en, this message translates to:
  /// **'Trust Thresholds'**
  String get settingsTrustThresholdsTitle;

  /// delete button tooltip
  ///
  /// In en, this message translates to:
  /// **'Remove this trust setting'**
  String get trustRemoveSetting;

  /// expand per-tag rows
  ///
  /// In en, this message translates to:
  /// **'Per-tag trust'**
  String get trustedContactsPerTagToggle;

  /// empty search result
  ///
  /// In en, this message translates to:
  /// **'Nothing matches that search.'**
  String get trustSearchNoMatch;

  /// hint of the trust screens search field
  ///
  /// In en, this message translates to:
  /// **'Search by name, npub or tag'**
  String get trustSearchHint;

  /// overall axis row label
  ///
  /// In en, this message translates to:
  /// **'Overall'**
  String get trustAxisOverall;

  /// empty state
  ///
  /// In en, this message translates to:
  /// **'Nobody vouched for yet.'**
  String get trustedContactsEmpty;

  /// empty state
  ///
  /// In en, this message translates to:
  /// **'No trust settings yet. Trust is set from a post card\'\'s tag chips or the trust radar.'**
  String get trustThresholdsEmpty;

  /// Subtitle of the Trust Thresholds row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Filter content by minimum network accuracy'**
  String get settingsTrustThresholdsSubtitle;

  /// Snack-bar shown when the Trust Thresholds row is tapped: the sub-screen does not exist yet.
  ///
  /// In en, this message translates to:
  /// **'Trust threshold settings coming soon'**
  String get settingsTrustThresholdsComingSoon;

  /// Title of the (placeholder) Settings row for managing the direct trust graph.
  ///
  /// In en, this message translates to:
  /// **'Trusted Contacts'**
  String get settingsTrustedContactsTitle;

  /// Subtitle of the Trusted Contacts row in Settings.
  ///
  /// In en, this message translates to:
  /// **'Manage your direct trust graph'**
  String get settingsTrustedContactsSubtitle;

  /// Snack-bar shown when the Trusted Contacts row is tapped: the sub-screen does not exist yet.
  ///
  /// In en, this message translates to:
  /// **'Trusted contacts management coming soon'**
  String get settingsTrustedContactsComingSoon;

  /// Header of the Settings section showing app metadata.
  ///
  /// In en, this message translates to:
  /// **'About'**
  String get settingsSectionAbout;

  /// Title of the row showing the app version. Hyfae is the app's proper name, not translated.
  ///
  /// In en, this message translates to:
  /// **'Hyfae version'**
  String get settingsVersionTitle;

  /// Second line of the About version tile: the jj stamp baked into this binary by the build script (user-testing ticket 09). The stamp value itself is data and renders byte-identically in every locale; only the word Build is translated.
  ///
  /// In en, this message translates to:
  /// **'Build {stamp}'**
  String settingsBuildStamp(String stamp);

  /// Section header for the relay budget settings.
  ///
  /// In en, this message translates to:
  /// **'Relay budget'**
  String get settingsRelayTitle;

  /// Label for the budget posture selector, in plain language: the app's own demand on relays.
  ///
  /// In en, this message translates to:
  /// **'How hard should the app work on relays?'**
  String get settingsRelayProfileLabel;

  /// Default posture option label: no override, the app's design default governs.
  ///
  /// In en, this message translates to:
  /// **'Default (the app manages this)'**
  String get settingsRelayProfileDefault;

  /// Foreground posture option label, plain language.
  ///
  /// In en, this message translates to:
  /// **'Full speed — connect to every relay the plan picks'**
  String get settingsRelayProfileForeground;

  /// Background posture option label, plain language.
  ///
  /// In en, this message translates to:
  /// **'Bare minimum — pinned relays only'**
  String get settingsRelayProfileBackground;

  /// Caption under the posture selector: what the design default is at this moment, read back from the node.
  ///
  /// In en, this message translates to:
  /// **'Default right now: full speed (up to {budget} relays). The app switches to bare minimum on its own when it goes to the background.'**
  String settingsRelayProfileDefaultNote(Object budget);

  /// Caption variant for when the design default currently reads as background.
  ///
  /// In en, this message translates to:
  /// **'Default right now: bare minimum (pinned relays plus up to {budget}). The app switches postures on its own when it goes to the background.'**
  String settingsRelayProfileDefaultNoteBackground(Object budget);

  /// Label for the serve queue capacity field, plain language: the node's demand on itself when serving.
  ///
  /// In en, this message translates to:
  /// **'How many posts can others fetch from me at once?'**
  String get settingsRelayCapacityLabel;

  /// Helper text under the capacity field naming the design default, read back from the node.
  ///
  /// In en, this message translates to:
  /// **'The app’s default is {count}'**
  String settingsRelayCapacityHint(Object count);

  /// Save button label for the relay budget settings.
  ///
  /// In en, this message translates to:
  /// **'Apply'**
  String get settingsRelayApply;

  /// Snackbar after the relay ops apply.
  ///
  /// In en, this message translates to:
  /// **'Relay settings applied'**
  String get settingsRelayCapacitySaved;

  /// Title of the auto topic-signal toggle on the Settings screen.
  ///
  /// In en, this message translates to:
  /// **'Auto relay signals'**
  String get settingsAutoSignalsTitle;

  /// Subtitle of the auto topic-signal toggle: what it publishes and its two gates (daily cadence, own-tags-only).
  ///
  /// In en, this message translates to:
  /// **'Publish your top relays for tags you post in, automatically — at most one refresh a day per tag, and only for tags you have posted under yourself.'**
  String get settingsAutoSignalsSubtitle;

  /// Title of the moderation kill-switch toggle on the Settings screen.
  ///
  /// In en, this message translates to:
  /// **'Label effects'**
  String get settingsLabelEffectsTitle;

  /// Subtitle of the moderation kill-switch toggle: what acting on labels does, and what turning it off leaves.
  ///
  /// In en, this message translates to:
  /// **'Let trusted flags blur, hide, or detach content. Off: badges only'**
  String get settingsLabelEffectsSubtitle;

  /// Title of the cached-media screen (also used as the Settings row title for it).
  ///
  /// In en, this message translates to:
  /// **'Cached Media'**
  String get cachedMediaTitle;

  /// Title of the node/relay status screen.
  ///
  /// In en, this message translates to:
  /// **'Node Status'**
  String get nodeStatusTitle;

  /// Section header over the list of relays this node is connected to.
  ///
  /// In en, this message translates to:
  /// **'Relay reachability'**
  String get nodeStatusConnectedRelays;

  /// Section header over the follow-coverage summary (which relays cover which followed authors).
  ///
  /// In en, this message translates to:
  /// **'Relay Intelligence'**
  String get nodeStatusRelayIntelligence;

  /// Empty state of the connected-relay list.
  ///
  /// In en, this message translates to:
  /// **'No connected relays found natively.'**
  String get nodeStatusNoRelays;

  /// Relay list subtitle for a relay the user explicitly pinned.
  ///
  /// In en, this message translates to:
  /// **'Pinned relay'**
  String get nodeStatusPinnedRelay;

  /// Relay list subtitle for a pinned relay that is currently disabled.
  ///
  /// In en, this message translates to:
  /// **'Pinned - disabled'**
  String get nodeStatusPinnedDisabled;

  /// Relay list subtitle for a relay that came from the built-in bootstrap list.
  ///
  /// In en, this message translates to:
  /// **'Bootstrap fallback relay'**
  String get nodeStatusFallbackRelay;

  /// Relay list subtitle for a bootstrap fallback relay that is currently disabled.
  ///
  /// In en, this message translates to:
  /// **'Bootstrap fallback - disabled'**
  String get nodeStatusFallbackDisabled;

  /// Relay list subtitle for a relay discovered via the network.
  ///
  /// In en, this message translates to:
  /// **'Discovered relay'**
  String get nodeStatusDiscoveredRelay;

  /// Relay list subtitle for a discovered relay that is currently disabled.
  ///
  /// In en, this message translates to:
  /// **'Discovered - disabled'**
  String get nodeStatusDiscoveredDisabled;

  /// Relay row menu item: turn the disabled relay back on.
  ///
  /// In en, this message translates to:
  /// **'Enable'**
  String get nodeStatusEnable;

  /// Relay row menu item: turn the relay off.
  ///
  /// In en, this message translates to:
  /// **'Disable'**
  String get nodeStatusDisable;

  /// Relay row menu item: set the relay to general purpose (read and write).
  ///
  /// In en, this message translates to:
  /// **'General'**
  String get nodeStatusTypeGeneral;

  /// Relay row menu item: set the relay to a read-only inbox relay. The parenthetical says which direction it carries.
  ///
  /// In en, this message translates to:
  /// **'Inbox (read)'**
  String get nodeStatusTypeInbox;

  /// Relay row menu item: set the relay to a write-only outbox relay. The parenthetical says which direction it carries.
  ///
  /// In en, this message translates to:
  /// **'Outbox (write)'**
  String get nodeStatusTypeOutbox;

  /// Relay row menu item: forget the relay entirely.
  ///
  /// In en, this message translates to:
  /// **'Remove'**
  String get nodeStatusRemove;

  /// Action phrase interpolated into nodeStatusMutateFailed when adding a relay failed. Lowercase in English because it sits mid-sentence; Czech uses the infinitive clause the sentence needs.
  ///
  /// In en, this message translates to:
  /// **'add relay'**
  String get nodeStatusActionAddRelay;

  /// Action phrase interpolated into nodeStatusMutateFailed when removing a relay failed.
  ///
  /// In en, this message translates to:
  /// **'remove relay'**
  String get nodeStatusActionRemoveRelay;

  /// Action phrase interpolated into nodeStatusMutateFailed when enabling a relay failed.
  ///
  /// In en, this message translates to:
  /// **'enable relay'**
  String get nodeStatusActionEnableRelay;

  /// Action phrase interpolated into nodeStatusMutateFailed when disabling a relay failed.
  ///
  /// In en, this message translates to:
  /// **'disable relay'**
  String get nodeStatusActionDisableRelay;

  /// Action phrase interpolated into nodeStatusMutateFailed when changing a relay's type failed.
  ///
  /// In en, this message translates to:
  /// **'set relay type'**
  String get nodeStatusActionSetRelayType;

  /// Snack-bar shown when a relay-list mutation (add/remove/enable/disable/set type) was rejected by the backend.
  ///
  /// In en, this message translates to:
  /// **'Could not {action}: {error}'**
  String nodeStatusMutateFailed(String action, String error);

  /// Empty state of the relay-coverage section: nothing is followed yet.
  ///
  /// In en, this message translates to:
  /// **'Follow people to see relay coverage.'**
  String get nodeStatusCoverageEmpty;

  /// Readout of how many followed authors are reachable through the connected relays. The plural hangs off the total count of follows; Czech needs one/few/many/other there, so the noun must stay inside this one ICU message rather than being concatenated outside it.
  ///
  /// In en, this message translates to:
  /// **'Reachable: {reachable}/{total, plural, =1{1 follow} other{{total} follows}} ({percent}%)'**
  String nodeStatusReachableFollows(int reachable, int total, String percent);

  /// Button that re-fetches the relay coverage data.
  ///
  /// In en, this message translates to:
  /// **'Refresh'**
  String get nodeStatusRefresh;

  /// Per-relay line in the coverage list: how many followed authors this relay covers, and how many of those only this relay covers. The plural hangs off the covered count.
  ///
  /// In en, this message translates to:
  /// **'{covered, plural, =1{1 cover} other{{covered} covers}} ({unique} unique)'**
  String nodeStatusRelayCovers(int covered, int unique);

  /// Error state of the relay-coverage section.
  ///
  /// In en, this message translates to:
  /// **'Coverage unavailable: {error}'**
  String nodeStatusCoverageUnavailable(String error);

  /// Button that retries loading the relay coverage data.
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get nodeStatusRetry;

  /// Error state of the connected-relay list when the backend query failed.
  ///
  /// In en, this message translates to:
  /// **'Error: {error}'**
  String nodeStatusLoadError(String error);

  /// Empty state of the retained local-media screen.
  ///
  /// In en, this message translates to:
  /// **'Nothing cached yet. Media stored on this device will show up here.'**
  String get cachedMediaEmpty;

  /// Summary stat label for the total number of cached items (the count itself is the value above the label).
  ///
  /// In en, this message translates to:
  /// **'Items'**
  String get cachedMediaItems;

  /// Summary stat label for how many of the cached items this node itself uploaded.
  ///
  /// In en, this message translates to:
  /// **'Own uploads'**
  String get cachedMediaOwnUploads;

  /// Summary stat label for how many of the cached items came from other peers.
  ///
  /// In en, this message translates to:
  /// **'From peers'**
  String get cachedMediaFromPeers;

  /// Summary stat label for the total cached size (a pre-formatted byte string is the value above the label).
  ///
  /// In en, this message translates to:
  /// **'Total'**
  String get cachedMediaTotal;

  /// Badge on a cached-media row for content this node itself uploaded. All caps in English; keep it visually compact, it is a badge.
  ///
  /// In en, this message translates to:
  /// **'MINE'**
  String get cachedMediaMineBadge;

  /// Badge on a cached-media row for content fetched from another peer. All caps in English; keep it visually compact, it is a badge.
  ///
  /// In en, this message translates to:
  /// **'CACHED'**
  String get cachedMediaBadge;

  /// Continuation button on paged wiki revision history, DAG and merge-request lists.
  ///
  /// In en, this message translates to:
  /// **'Load more'**
  String get wikiLoadMore;

  /// Generic Follow action button (profile FAB, author follow toggle, search result row, bazaar item row).
  ///
  /// In en, this message translates to:
  /// **'Follow'**
  String get commonFollow;

  /// Generic Unfollow action button and tooltip on the profile's follows list.
  ///
  /// In en, this message translates to:
  /// **'Unfollow'**
  String get commonUnfollow;

  /// Snack-bar shown when a follow action failed. Collapses the former follow/unfollow ternary into one message per verb.
  ///
  /// In en, this message translates to:
  /// **'Follow failed: {error}'**
  String commonFollowFailed(String error);

  /// Snack-bar shown when an unfollow action failed.
  ///
  /// In en, this message translates to:
  /// **'Unfollow failed: {error}'**
  String commonUnfollowFailed(String error);

  /// App-bar title of the profile screen. Lowercase in English on purpose; keep the casing style of the original.
  ///
  /// In en, this message translates to:
  /// **'profile'**
  String get profileTitle;

  /// Profile availability card while roster and presence evidence is loading.
  ///
  /// In en, this message translates to:
  /// **'Checking creator availability…'**
  String get creatorAvailabilityLoading;

  /// A family-roster-verified availability device has published presence inside the freshness window. Not an online or delivery guarantee.
  ///
  /// In en, this message translates to:
  /// **'Availability node recently present'**
  String get creatorAvailabilityPresent;

  /// No current roster-verified presence is known; absence of evidence is not proof that the creator is offline.
  ///
  /// In en, this message translates to:
  /// **'Creator availability unknown'**
  String get creatorAvailabilityUnknown;

  /// The creator's availability device advertises the event synchronization protocol.
  ///
  /// In en, this message translates to:
  /// **'Event sync advertised'**
  String get creatorAvailabilityEvents;

  /// The creator's availability device advertises WebRTC media serving. This is a capability, not proof of a completed transfer.
  ///
  /// In en, this message translates to:
  /// **'Media seeding advertised'**
  String get creatorAvailabilityMedia;

  /// Timestamp of this client's own latest successful event or media retrieval from the creator's author key or availability device.
  ///
  /// In en, this message translates to:
  /// **'Last successful retrieval: {date}'**
  String creatorAvailabilityLastSuccess(String date);

  /// Fresh presence exists but this client has not recorded a successful event or media retrieval from the creator.
  ///
  /// In en, this message translates to:
  /// **'No successful retrieval observed on this device'**
  String get creatorAvailabilityNoSuccess;

  /// Honest qualifier beneath creator presence and advertised capabilities.
  ///
  /// In en, this message translates to:
  /// **'Recent presence is not a delivery guarantee.'**
  String get creatorAvailabilityPresenceOnly;

  /// Profile tab: the author's posts.
  ///
  /// In en, this message translates to:
  /// **'Posts'**
  String get profileTabPosts;

  /// Profile section header above the author's boosted posts (the read back of the repost acts).
  ///
  /// In en, this message translates to:
  /// **'Boosts'**
  String get profileBoostsTitle;

  /// Boosts section's load-failure line, deliberately without error detail: the round trip is not actionable, copyable detail lives in diagnostics.
  ///
  /// In en, this message translates to:
  /// **'Could not load boosts.'**
  String get profileBoostsLoadFailed;

  /// Boosts section's in-progress label while the next older page loads.
  ///
  /// In en, this message translates to:
  /// **'Loading older boosts…'**
  String get profileBoostsLoadingOlder;

  /// Profile tab: trust reputation.
  ///
  /// In en, this message translates to:
  /// **'Reputation'**
  String get profileTabReputation;

  /// Profile tab: public relationships and stored activity.
  ///
  /// In en, this message translates to:
  /// **'Activity'**
  String get profileTabActivity;

  /// No description provided for @profileFollowingLabel.
  ///
  /// In en, this message translates to:
  /// **'Following'**
  String get profileFollowingLabel;

  /// No description provided for @profileFollowersLabel.
  ///
  /// In en, this message translates to:
  /// **'Followers'**
  String get profileFollowersLabel;

  /// No description provided for @profileMutualsLabel.
  ///
  /// In en, this message translates to:
  /// **'Mutual'**
  String get profileMutualsLabel;

  /// No description provided for @profileRecentPostsLabel.
  ///
  /// In en, this message translates to:
  /// **'Recent posts'**
  String get profileRecentPostsLabel;

  /// No description provided for @profileRecentRepliesLabel.
  ///
  /// In en, this message translates to:
  /// **'Recent replies'**
  String get profileRecentRepliesLabel;

  /// Scope note for profile activity: local observations, capped recent content, not network-wide totals.
  ///
  /// In en, this message translates to:
  /// **'Public relationships and activity stored on this device. Recent activity shows up to 50 posts and 50 replies.'**
  String get profileActivityScope;

  /// Error shown when the profile activity reads fail.
  ///
  /// In en, this message translates to:
  /// **'Could not load this person\'\'s activity: {error}'**
  String profileActivityLoadFailed(String error);

  /// No description provided for @profileNoFollowers.
  ///
  /// In en, this message translates to:
  /// **'No followers are known on this device.'**
  String get profileNoFollowers;

  /// No description provided for @profileNoReplies.
  ///
  /// In en, this message translates to:
  /// **'No replies from this person are stored on this device.'**
  String get profileNoReplies;

  /// Error state of the profile screen when the follows list could not be loaded.
  ///
  /// In en, this message translates to:
  /// **'Failed to load follows: {error}'**
  String profileFollowsLoadFailed(String error);

  /// Title of the follow-by-npub bottom sheet.
  ///
  /// In en, this message translates to:
  /// **'Extend the Network'**
  String get profileExtendNetworkTitle;

  /// Explanatory body of the follow-by-npub bottom sheet.
  ///
  /// In en, this message translates to:
  /// **'Connect with another node to grow your local Web of Trust. You need their public identifier (npub).'**
  String get profileExtendNetworkBody;

  /// Label of the npub input field in the follow-by-npub sheet.
  ///
  /// In en, this message translates to:
  /// **'Target Node Identifier (npub)'**
  String get profileTargetNodeIdentifier;

  /// Snack-bar when the follow-by-npub sheet runs without a local identity.
  ///
  /// In en, this message translates to:
  /// **'No Local Identity found'**
  String get profileNoLocalIdentity;

  /// Snack-bar when the pasted identifier is neither a hex pubkey nor an npub.
  ///
  /// In en, this message translates to:
  /// **'Not a valid pubkey or npub'**
  String get profileInvalidPubkey;

  /// Snack-bar when the user pastes their own key into the follow sheet.
  ///
  /// In en, this message translates to:
  /// **'That is your own key — following yourself is not a follow'**
  String get profileOwnKeyNotAFollow;

  /// Success snack-bar after a follow was applied and the contact-list publish queued.
  ///
  /// In en, this message translates to:
  /// **'Followed. Contact list broadcast queued.'**
  String get profileFollowedQueued;

  /// Success snack-bar after an unfollow.
  ///
  /// In en, this message translates to:
  /// **'Unfollowed'**
  String get profileUnfollowed;

  /// Button on another user's profile: hide them everywhere on this device.
  ///
  /// In en, this message translates to:
  /// **'Mute'**
  String get profileMute;

  /// Button on a muted user's profile: show them again.
  ///
  /// In en, this message translates to:
  /// **'Unmute'**
  String get profileUnmute;

  /// Title of the confirmation dialog before muting.
  ///
  /// In en, this message translates to:
  /// **'Mute this person?'**
  String get profileMuteConfirmTitle;

  /// Body of the mute confirmation dialog: what a mute does and does not do.
  ///
  /// In en, this message translates to:
  /// **'Their posts, comments and messages stop appearing on this device (older comments can still show inside threads you open). Nothing of theirs is deleted, they are not told, and unmuting brings everything back.'**
  String get profileMuteConfirmBody;

  /// The destructive-affirmative action button of the mute confirmation dialog.
  ///
  /// In en, this message translates to:
  /// **'Mute'**
  String get profileMuteConfirmAction;

  /// Success snack-bar after a mute was applied.
  ///
  /// In en, this message translates to:
  /// **'Muted'**
  String get profileMuted;

  /// Success snack-bar after an unmute.
  ///
  /// In en, this message translates to:
  /// **'Unmuted'**
  String get profileUnmuted;

  /// Error snack-bar when the mute op failed.
  ///
  /// In en, this message translates to:
  /// **'Could not mute: {error}'**
  String profileMuteFailed(Object error);

  /// Snack-bar after copying the profile's public key.
  ///
  /// In en, this message translates to:
  /// **'Public key copied to clipboard'**
  String get profileKeyCopied;

  /// Section header above the local user's follows list on their own profile.
  ///
  /// In en, this message translates to:
  /// **'Follows'**
  String get profileFollowsSection;

  /// Empty state when the local user follows no one.
  ///
  /// In en, this message translates to:
  /// **'No direct connections yet.'**
  String get profileNoConnections;

  /// Title of the own-profile tile that opens the network map screen (network-map-v2): the graph of everyone the node knows and their relays.
  ///
  /// In en, this message translates to:
  /// **'Network map'**
  String get profileNetworkMapEntry;

  /// AppBar title of the network map screen.
  ///
  /// In en, this message translates to:
  /// **'Network map'**
  String get networkMapTitle;

  /// Segment of the network map's view switch that shows the graph canvas.
  ///
  /// In en, this message translates to:
  /// **'Map'**
  String get networkMapViewMap;

  /// Segment of the network map's view switch that shows the people-by-tags expertise matrix.
  ///
  /// In en, this message translates to:
  /// **'Expertise'**
  String get networkMapViewExpertise;

  /// Segment label for the relay-atlas layer of the merged network map
  ///
  /// In en, this message translates to:
  /// **'Relays'**
  String get networkMapViewRelays;

  /// Header of the expertise matrix's first column (the row header each person's name sits under).
  ///
  /// In en, this message translates to:
  /// **'person'**
  String get expertiseMatrixPersonColumn;

  /// Empty state of the expertise matrix: no person carries any per-tag trust, so there is no shape to draw (absence, never zeros).
  ///
  /// In en, this message translates to:
  /// **'No per-tag trust to chart yet - once you trust someone under a tag, the matrix fills in.'**
  String get expertiseMatrixEmpty;

  /// Label of the self node in the network map.
  ///
  /// In en, this message translates to:
  /// **'You'**
  String get networkMapYou;

  /// Honest empty state of the network map: no follows, no trust values, no relay lists. Says what makes the map grow.
  ///
  /// In en, this message translates to:
  /// **'Nobody you know yet.\nFollow people or rate their posts and the map grows from what this node actually holds.'**
  String get networkMapEmpty;

  /// Error state of the network map screen.
  ///
  /// In en, this message translates to:
  /// **'Could not load the network map: {error}'**
  String networkMapLoadFailed(Object error);

  /// Error state of the network map when the engine query timed out - shown instead of the raw exception text.
  ///
  /// In en, this message translates to:
  /// **'The network map took too long to answer. Pull down to retry.'**
  String get networkMapLoadTimedOut;

  /// Subtitle of the own-profile network-map tile: how many people this node knows (follows plus trust targets).
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 person} other{{count} people}}'**
  String networkMapPeopleCount(num count);

  /// Tooltip of the filter icon button in the network map's app bar.
  ///
  /// In en, this message translates to:
  /// **'Filter the map'**
  String get networkMapFilterTooltip;

  /// Title of the network map's filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Filter map'**
  String get networkMapFilterTitle;

  /// Hint for the network map's case-insensitive name/public-key search.
  ///
  /// In en, this message translates to:
  /// **'Search people or public keys'**
  String get networkMapSearchHint;

  /// Section label of the trust slider in the map filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Minimum trust'**
  String get networkMapFilterTrust;

  /// Toggle for whether people without a stated trust pass the trust filter; an absent trust is not a zero trust.
  ///
  /// In en, this message translates to:
  /// **'Show people with no trust set'**
  String get networkMapFilterUntrusted;

  /// Section label of the agreement slider in the map filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Minimum agreement'**
  String get networkMapFilterAgreement;

  /// Toggle for whether people with no agreement rating pass the agreement filter; an absent agreement is not a zero agreement.
  ///
  /// In en, this message translates to:
  /// **'Show people never rated'**
  String get networkMapFilterUnrated;

  /// Section label of the tag chips in the map filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Tags'**
  String get networkMapFilterTags;

  /// Section label of the relationship switches in the map filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Relationship'**
  String get networkMapFilterRelationship;

  /// Switch restricting the map to followed people.
  ///
  /// In en, this message translates to:
  /// **'Only people I follow'**
  String get networkMapFilterFollowed;

  /// Switch restricting the map to followers.
  ///
  /// In en, this message translates to:
  /// **'Only people following me'**
  String get networkMapFilterFollower;

  /// Section label of the inbox/outbox switches in the map filter sheet.
  ///
  /// In en, this message translates to:
  /// **'Relay kinds'**
  String get networkMapFilterRelayKinds;

  /// Switch toggling relays advertised as inbox (NIP-65 read).
  ///
  /// In en, this message translates to:
  /// **'Show inbox relays'**
  String get networkMapFilterInbox;

  /// Switch toggling relays advertised as outbox (NIP-65 write).
  ///
  /// In en, this message translates to:
  /// **'Show outbox relays'**
  String get networkMapFilterOutbox;

  /// Live count under the map filter dials: how many people pass the current filter out of all known.
  ///
  /// In en, this message translates to:
  /// **'Showing {shown, plural, =0{no people} =1{one person} other{{shown} people}} of {total, plural, =1{1 person} other{{total} people}}'**
  String networkMapShowingCount(num shown, num total);

  /// Empty state when people exist but the active filters exclude them all.
  ///
  /// In en, this message translates to:
  /// **'The filters hide everyone.\nLoosen them and the map comes back.'**
  String get networkMapFilteredEmpty;

  /// Fallback display name on the own profile header when no kind-0 name is stored.
  ///
  /// In en, this message translates to:
  /// **'you'**
  String get profileYou;

  /// Subtitle under another user's profile header.
  ///
  /// In en, this message translates to:
  /// **'external node'**
  String get profileExternalNode;

  /// Subtitle under the own profile header.
  ///
  /// In en, this message translates to:
  /// **'local node'**
  String get profileLocalNode;

  /// Section header of the Reputation tab.
  ///
  /// In en, this message translates to:
  /// **'Trust Reputation'**
  String get profileTrustReputation;

  /// Button opening the full rating-history screen from the own profile.
  ///
  /// In en, this message translates to:
  /// **'View My Evaluations'**
  String get profileViewMyEvaluations;

  /// Intro line of the Reputation tab when viewing another user: stresses the viewer-relative frame.
  ///
  /// In en, this message translates to:
  /// **'Your own view: how you have rated this author\'\'s posts, per tag. Never an objective reputation.'**
  String get profileReputationIntroOther;

  /// Intro line of the Reputation tab on the own profile.
  ///
  /// In en, this message translates to:
  /// **'Your trust evaluations across different topics.'**
  String get profileReputationIntroSelf;

  /// Title of the trust-radar card on another user's profile.
  ///
  /// In en, this message translates to:
  /// **'Your trust in this author'**
  String get profileTrustInAuthorTitle;

  /// Subtitle of the trust-radar card on another user's profile.
  ///
  /// In en, this message translates to:
  /// **'How much you trust them per tag, from your own ratings and public peers\'\' shared trust. No objective reputation is shown.'**
  String get profileTrustInAuthorSubtitle;

  /// Title of the trust-radar card on the own profile.
  ///
  /// In en, this message translates to:
  /// **'How public peers trust you'**
  String get profileFriendsTrustTitle;

  /// Subtitle of the trust-radar card on the own profile.
  ///
  /// In en, this message translates to:
  /// **'Averaged from public peers\'\' trust shares admitted by this node, per tag.'**
  String get profileFriendsTrustSubtitle;

  /// Error title on the Reputation tab when rating history failed to load.
  ///
  /// In en, this message translates to:
  /// **'Could not load evaluations'**
  String get profileEvaluationsLoadFailed;

  /// Empty-state title on both the profile Reputation tab and the rating-history screen.
  ///
  /// In en, this message translates to:
  /// **'No evaluations yet'**
  String get profileNoEvaluations;

  /// Empty-state body on the profile Reputation tab.
  ///
  /// In en, this message translates to:
  /// **'Rate posts using the Trust Compass and your history shows up here.'**
  String get profileNoEvaluationsHint;

  /// Fallback when a rating-history row has no excerpt.
  ///
  /// In en, this message translates to:
  /// **'(no content)'**
  String get profileNoContent;

  /// Readout of the active tag filter above the author's posts.
  ///
  /// In en, this message translates to:
  /// **'posts in #{tag}'**
  String profilePostsInTag(String tag);

  /// Tap target that clears the profile's tag filter.
  ///
  /// In en, this message translates to:
  /// **'clear'**
  String get profileClearFilter;

  /// Hint text of the quick-search field above the post list
  ///
  /// In en, this message translates to:
  /// **'Search these posts'**
  String get profilePostsSearchHint;

  /// Empty state of the author's posts under the active tag filter.
  ///
  /// In en, this message translates to:
  /// **'— no posts in #{tag} yet —'**
  String profileNoPostsInTag(String tag);

  /// Empty state of the own profile's posts.
  ///
  /// In en, this message translates to:
  /// **'— no posts yet —'**
  String get profileNoPostsYet;

  /// Empty state of another author's posts on their profile.
  ///
  /// In en, this message translates to:
  /// **'— no posts from this node yet —'**
  String get profileNoPostsFromNode;

  /// Explicit optional Shelf action. Reveals held older pages and requests matching network history without removing the current posts.
  ///
  /// In en, this message translates to:
  /// **'Load older posts'**
  String get networkLoadOlderPosts;

  /// The Shelf request was accepted locally; it does not mean a peer responded.
  ///
  /// In en, this message translates to:
  /// **'Asking for older posts'**
  String get networkAskingOlderPosts;

  /// Readiness signal for newly stored posts matching the explicit Shelf query.
  ///
  /// In en, this message translates to:
  /// **'New matching posts arrived'**
  String get networkShelfArrived;

  /// An explicit network request command failed; previously held content remains visible.
  ///
  /// In en, this message translates to:
  /// **'Network request could not be started. Try again.'**
  String get networkAskFailed;

  /// Retry action after a failed request or a bounded wait with no matching arrival.
  ///
  /// In en, this message translates to:
  /// **'Try again'**
  String get networkAskRetry;

  /// The bounded local content wait ended with no newly stored match; it does not prove remote exhaustion.
  ///
  /// In en, this message translates to:
  /// **'Nothing new arrived from the network yet; try again later'**
  String get networkNoResultYet;

  /// Optional request for later content in the current root thread; preserves the entire held thread.
  ///
  /// In en, this message translates to:
  /// **'Load newer replies'**
  String get networkLoadNewerReplies;

  /// The thread request was accepted locally; it does not mean a peer responded.
  ///
  /// In en, this message translates to:
  /// **'Asking for newer replies'**
  String get networkAskingNewerReplies;

  /// The explicit retry rejoined an outstanding backend query after its visible wait settled; no additional want was issued.
  ///
  /// In en, this message translates to:
  /// **'The earlier network request is still running; no new request was sent'**
  String get networkRepliesStillRunning;

  /// Readiness signal for newly stored replies matching the explicit root-thread query.
  ///
  /// In en, this message translates to:
  /// **'New matching replies arrived'**
  String get networkRepliesArrived;

  /// Tooltip of the chat icon on another user's profile, opening (or starting) a DM thread with them.
  ///
  /// In en, this message translates to:
  /// **'Message'**
  String get profileMessageTooltip;

  /// Error state of the viewer-relative expertise section.
  ///
  /// In en, this message translates to:
  /// **'Could not load your ratings for this author: {error}'**
  String profileRatingsLoadFailed(String error);

  /// Empty-state title of the expertise section.
  ///
  /// In en, this message translates to:
  /// **'You have not rated this author yet'**
  String get profileNotRatedYet;

  /// Empty-state body of the expertise section.
  ///
  /// In en, this message translates to:
  /// **'Expertise here is your own view: rate this author\'\'s posts with the Trust Compass and your per-tag evaluations appear here.'**
  String get profileNotRatedYetHint;

  /// Accessibility label of an expertise-cloud tag chip: the tag, the viewer's mean quality, and how many posts the viewer rated.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: {score} out of 5, {count} rated by you'**
  String profileTagChipSemantics(String tag, String score, int count);

  /// Header above the smaller pile of lower-ranked expertise tags.
  ///
  /// In en, this message translates to:
  /// **'rest tags'**
  String get profileRestOfTags;

  /// Caption under the profile trust radar when it draws only the top-rated tag spokes: the polygon is a readable slice, the cloud carries every tag.
  ///
  /// In en, this message translates to:
  /// **'{shown, plural, =1{1 of {total} tags charted; the cloud below lists all} other{{shown} of {total} tags charted; the cloud below lists all}}'**
  String profileRadarTopTags(int shown, int total);

  /// App-bar title of the profile editor.
  ///
  /// In en, this message translates to:
  /// **'Edit Profile'**
  String get profileEditorTitle;

  /// Label of the nickname field in the profile editor.
  ///
  /// In en, this message translates to:
  /// **'Nickname'**
  String get profileEditorNicknameLabel;

  /// Input hint under the nickname field.
  ///
  /// In en, this message translates to:
  /// **'The name other users see'**
  String get profileEditorNicknameHint;

  /// Label of the avatar-URL field in the profile editor.
  ///
  /// In en, this message translates to:
  /// **'Avatar URL'**
  String get profileEditorAvatarLabel;

  /// Input hint under the avatar-URL field: a literal example URL, part of the copy because the guard pattern would otherwise flag the raw literal. Not user data; safe to translate if a locale ever needs it.
  ///
  /// In en, this message translates to:
  /// **'https://example.com/me.png'**
  String get profileEditorAvatarUrlHint;

  /// Kind-0 public self-description field.
  ///
  /// In en, this message translates to:
  /// **'About'**
  String get profileEditorAboutLabel;

  /// Profile tab showing the author's media posts as a grid.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get profileTabMedia;

  /// Empty state of the author's media grid.
  ///
  /// In en, this message translates to:
  /// **'No media posts held for this author.'**
  String get profileMediaEmpty;

  /// Hint for the public profile about field.
  ///
  /// In en, this message translates to:
  /// **'Your work, places, or what people can ask you about'**
  String get profileEditorAboutHint;

  /// Public artist or project website field.
  ///
  /// In en, this message translates to:
  /// **'Website'**
  String get profileEditorWebsiteLabel;

  /// Hint for the public website field.
  ///
  /// In en, this message translates to:
  /// **'https://your-site.example'**
  String get profileEditorWebsiteHint;

  /// Note under the editor explaining the kind-0 publish.
  ///
  /// In en, this message translates to:
  /// **'Your profile is published as a standard Nostr kind-0 event — any Nostr client will show it.'**
  String get profileEditorKind0Note;

  /// Snack-bar after the profile was written and its kind-0 publish queued.
  ///
  /// In en, this message translates to:
  /// **'Profile saved and published'**
  String get profileEditorSaved;

  /// Error state when reading the current profile into the editor failed.
  ///
  /// In en, this message translates to:
  /// **'Could not load current profile: {error}'**
  String profileEditorLoadFailed(String error);

  /// Error state when writing the profile failed.
  ///
  /// In en, this message translates to:
  /// **'Save failed: {error}'**
  String profileEditorSaveFailed(String error);

  /// App-bar title of the DM conversation list. Lowercase in English on purpose.
  ///
  /// In en, this message translates to:
  /// **'chat'**
  String get dmHomeTitle;

  /// Error state of the DM conversation list.
  ///
  /// In en, this message translates to:
  /// **'Error: {error}'**
  String dmListLoadFailed(String error);

  /// Empty state of the DM conversation list. Line 1 is the state, line 2 the way out.
  ///
  /// In en, this message translates to:
  /// **'No conversations yet.\nStart one from a profile.'**
  String get dmNoConversations;

  /// Empty state of a DM thread with no history yet.
  ///
  /// In en, this message translates to:
  /// **'No messages yet — say hi.'**
  String get dmNoMessages;

  /// Post options entry for all outbound share destinations.
  ///
  /// In en, this message translates to:
  /// **'Send / share…'**
  String get postOptionsShare;

  /// Share destination that opens DM recipient selection.
  ///
  /// In en, this message translates to:
  /// **'Send in a Hyfae message'**
  String get postShareSendDm;

  /// Copy a NIP-19 event link to the clipboard.
  ///
  /// In en, this message translates to:
  /// **'Copy post link'**
  String get postShareCopyLink;

  /// Copy the post author's public key.
  ///
  /// In en, this message translates to:
  /// **'Copy author npub'**
  String get postShareCopyAuthor;

  /// Open the platform share sheet.
  ///
  /// In en, this message translates to:
  /// **'Share to another app'**
  String get postShareSystem;

  /// Honest limitation of external text sharing.
  ///
  /// In en, this message translates to:
  /// **'Text and a Nostr link; media stays in Hyfae unless you save it.'**
  String get postShareTextOnlyNotice;

  /// Confirmation after copying a post link or author key.
  ///
  /// In en, this message translates to:
  /// **'Copied'**
  String get postShareCopied;

  /// Download one numbered media attachment from its published URL.
  ///
  /// In en, this message translates to:
  /// **'Save media {index}'**
  String postShareSaveMedia(int index);

  /// Title of the anonymous shared-event route.
  ///
  /// In en, this message translates to:
  /// **'Shared post'**
  String get sharedPostTitle;

  /// Anonymous read-only explanation beside account actions.
  ///
  /// In en, this message translates to:
  /// **'You are reading public content without an account. Create an account or log in to rate, reply, and message.'**
  String get sharedPostReadOnly;

  /// Leave anonymous reading to create an account.
  ///
  /// In en, this message translates to:
  /// **'Create account'**
  String get sharedPostCreateAccount;

  /// Leave anonymous reading to open an existing account.
  ///
  /// In en, this message translates to:
  /// **'Log in'**
  String get sharedPostLogin;

  /// Honest empty result after resolving a shared event.
  ///
  /// In en, this message translates to:
  /// **'The relays answered, but this post was not found. It may be unavailable rather than deleted.'**
  String get sharedPostNotFound;

  /// Network or parse failure while resolving a shared event.
  ///
  /// In en, this message translates to:
  /// **'Fetching the shared post failed: {error}'**
  String sharedPostFetchFailed(String error);

  /// Default DM body when only a post reference is attached.
  ///
  /// In en, this message translates to:
  /// **'Shared a post'**
  String get dmSharedPost;

  /// Per-attachment input for alternative download sources.
  ///
  /// In en, this message translates to:
  /// **'Direct-file mirrors for media {index} (optional)'**
  String composeMediaMirrorsLabel(int index);

  /// Example of direct-file media mirror URLs.
  ///
  /// In en, this message translates to:
  /// **'https://my.site/art.jpg, https://mirror.example/art.jpg'**
  String get composeMediaMirrorsHint;

  /// Validation error for the media mirror URL input.
  ///
  /// In en, this message translates to:
  /// **'Use at most four valid http(s) direct-file mirror URLs per attachment.'**
  String get composeMediaMirrorsInvalid;

  /// Remove the staged post reference without sending it.
  ///
  /// In en, this message translates to:
  /// **'Remove attached post'**
  String get dmRemoveAttachment;

  /// Preview state for a malformed DM event reference.
  ///
  /// In en, this message translates to:
  /// **'This attached post reference is invalid.'**
  String get dmInvalidReference;

  /// Hint text of the DM composer input.
  ///
  /// In en, this message translates to:
  /// **'Message...'**
  String get dmMessageHint;

  /// Snack-bar when sending a DM failed (no local echo, so nothing looked delivered).
  ///
  /// In en, this message translates to:
  /// **'Message not sent: {error}'**
  String dmSendFailed(String error);

  /// Snack-bar when posting a comment failed (the composer keeps the text, so nothing looked delivered).
  ///
  /// In en, this message translates to:
  /// **'Comment not posted: {error}'**
  String commentPostFailed(String error);

  /// App-bar title of the unified search screen.
  ///
  /// In en, this message translates to:
  /// **'Search'**
  String get searchTitle;

  /// Hint text of the search field.
  ///
  /// In en, this message translates to:
  /// **'People, posts, tags, articles...'**
  String get searchFieldHint;

  /// Search scope chip and results-section heading for people.
  ///
  /// In en, this message translates to:
  /// **'People'**
  String get searchScopePeople;

  /// Search scope chip and results-section heading for post contents.
  ///
  /// In en, this message translates to:
  /// **'Content'**
  String get searchScopePosts;

  /// Search scope chip and results-section heading for tags.
  ///
  /// In en, this message translates to:
  /// **'Tags'**
  String get searchScopeTags;

  /// Search scope chip and results-section heading for wiki articles.
  ///
  /// In en, this message translates to:
  /// **'Articles'**
  String get searchScopeArticles;

  /// Error state of the search screen.
  ///
  /// In en, this message translates to:
  /// **'Search failed: {error}'**
  String searchFailed(String error);

  /// Idle-state hint shown before any query is typed.
  ///
  /// In en, this message translates to:
  /// **'Search people, posts, tags and articles you hold.'**
  String get searchEmptyHint;

  /// Cold-store honesty line when the local query matched nothing.
  ///
  /// In en, this message translates to:
  /// **'Nothing found in your held data.'**
  String get searchNothingFound;

  /// Button broadcasting the name-search wantlist to peers.
  ///
  /// In en, this message translates to:
  /// **'Ask the network'**
  String get searchAskNetwork;

  /// Honest asynchronous status after a network ask. It does not claim that a peer answered or that results were found.
  ///
  /// In en, this message translates to:
  /// **'Request sent to reachable peers. Answers may arrive later; refresh local results to check.'**
  String get searchAskingPeers;

  /// Re-runs the current search locally after a network request, without publishing another want-list.
  ///
  /// In en, this message translates to:
  /// **'Refresh local results'**
  String get searchNetworkRefresh;

  /// One-time confirmation title before an explicit action publishes a want-list.
  ///
  /// In en, this message translates to:
  /// **'Send this public request?'**
  String get networkAskConsentTitle;

  /// Explains the public and partial nature of a want-list before the first explicit network ask.
  ///
  /// In en, this message translates to:
  /// **'Peers can see the request, including its search text, author, tag, or event identifier. Only peers holding a match can answer, and answers are not guaranteed.'**
  String get networkAskConsentBody;

  /// Approves and remembers affirmative consent for explicit network asks.
  ///
  /// In en, this message translates to:
  /// **'Yes'**
  String get networkAskConsentYes;

  /// Cancels the network ask without publishing or storing authorization.
  ///
  /// In en, this message translates to:
  /// **'No'**
  String get networkAskConsentNo;

  /// Tag-result row subtitle: how many held posts carry the tag. Czech needs one/few/many/other, so this must stay one plural message with a typed int count.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 held post} other{{count} held posts}}'**
  String searchHeldPosts(int count);

  /// Article-result row subtitle naming the author (a short key spelling).
  ///
  /// In en, this message translates to:
  /// **'by {author}'**
  String searchArticleBy(String author);

  /// The people-row follow button's state when the found person is already followed.
  ///
  /// In en, this message translates to:
  /// **'Following'**
  String get searchFollowing;

  /// Snack-bar when following someone from the search results failed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String searchFollowFailed(String error);

  /// App-bar title of the bazaar screen.
  ///
  /// In en, this message translates to:
  /// **'Mycelial Bazaar'**
  String get bazaarTitle;

  /// Bazaar tab: offers of skills and resources.
  ///
  /// In en, this message translates to:
  /// **'Available'**
  String get bazaarTabAvailable;

  /// Bazaar tab: requests for skills and resources.
  ///
  /// In en, this message translates to:
  /// **'Needed'**
  String get bazaarTabNeeded;

  /// Error state of the bazaar screen; a newline separates label from detail.
  ///
  /// In en, this message translates to:
  /// **'Failed to load mycelial network: \n{error}'**
  String bazaarLoadFailed(String error);

  /// Snack-bar from the add-resource FAB while the listing tool is not wired.
  ///
  /// In en, this message translates to:
  /// **'Listing tool FFI skeleton not attached yet.'**
  String get bazaarListingToolUnavailable;

  /// Label of the bazaar screen's add-resource FAB.
  ///
  /// In en, this message translates to:
  /// **'Add Resource'**
  String get bazaarAddResource;

  /// Empty state of a bazaar list tab.
  ///
  /// In en, this message translates to:
  /// **'The mycelial network is quiet here.'**
  String get bazaarQuietHere;

  /// Trust readout badge on a bazaar item card. Percent is an integer; the % sign is part of the message so locales can move it.
  ///
  /// In en, this message translates to:
  /// **'{percent}% trust'**
  String bazaarTrustBadge(int percent);

  /// Bazaar item's owner line; the shortened key spelling is passed in, the substring stays in code.
  ///
  /// In en, this message translates to:
  /// **'Owner: {owner}'**
  String bazaarOwner(String owner);

  /// App-bar title of the notification center. Lowercase in English on purpose.
  ///
  /// In en, this message translates to:
  /// **'Notifications'**
  String get notificationsTitle;

  /// Events screen and navigation title.
  ///
  /// In en, this message translates to:
  /// **'Events'**
  String get eventsTitle;

  /// Drawer navigation row for local events.
  ///
  /// In en, this message translates to:
  /// **'Events'**
  String get drawerEvents;

  /// Place filter hint on the events screen.
  ///
  /// In en, this message translates to:
  /// **'City or area, e.g. Prague'**
  String get eventsPlaceHint;

  /// Apply the event place filter.
  ///
  /// In en, this message translates to:
  /// **'Show events in this area'**
  String get eventsApplyPlace;

  /// Empty state for held upcoming events.
  ///
  /// In en, this message translates to:
  /// **'No upcoming events held here yet.'**
  String get eventsEmpty;

  /// Main-feed reason for an event whose organizer is trusted by the viewer's network.
  ///
  /// In en, this message translates to:
  /// **'From your trusted network'**
  String get eventFromNetwork;

  /// Main-feed reason for an event with followed attendees.
  ///
  /// In en, this message translates to:
  /// **'Friends are attending'**
  String get eventFriendsAttending;

  /// Main-feed reason for an event boosted by a followed person.
  ///
  /// In en, this message translates to:
  /// **'Boosted by someone you follow'**
  String get eventFriendBoosted;

  /// Use device location for event proximity filtering.
  ///
  /// In en, this message translates to:
  /// **'Use my location'**
  String get eventsUseMyLocation;

  /// Choose an event filter or alert location on the map.
  ///
  /// In en, this message translates to:
  /// **'Choose on map'**
  String get eventsChooseLocation;

  /// Radius selector for event proximity filtering and alerts.
  ///
  /// In en, this message translates to:
  /// **'Proximity radius'**
  String get eventsRadiusLabel;

  /// Proximity radius in kilometers.
  ///
  /// In en, this message translates to:
  /// **'Within {km} km'**
  String eventsRadiusKm(int km);

  /// Distance between the selected location and an event.
  ///
  /// In en, this message translates to:
  /// **'{distance} away'**
  String eventsDistance(Object distance);

  /// Create a saved notification rule for nearby events.
  ///
  /// In en, this message translates to:
  /// **'Create proximity alert'**
  String get eventsCreateProximityAlert;

  /// Title of the saved event proximity alert list.
  ///
  /// In en, this message translates to:
  /// **'Proximity alerts'**
  String get eventsProximityAlerts;

  /// Empty state for saved event proximity alerts.
  ///
  /// In en, this message translates to:
  /// **'No proximity alerts yet. Create one from an event location filter.'**
  String get eventsNoProximityAlerts;

  /// Optional display name for a proximity alert.
  ///
  /// In en, this message translates to:
  /// **'Alert name (optional)'**
  String get eventsAlertNameLabel;

  /// Validation error when saving an alert without a location.
  ///
  /// In en, this message translates to:
  /// **'Choose a location first.'**
  String get eventsAlertLocationRequired;

  /// Notification title for an event matching a saved proximity alert.
  ///
  /// In en, this message translates to:
  /// **'New event near your alert'**
  String get notificationsEventNearby;

  /// Label after the accepted RSVP count.
  ///
  /// In en, this message translates to:
  /// **'attending'**
  String get eventsAttendingLabel;

  /// Label after the tentative RSVP count.
  ///
  /// In en, this message translates to:
  /// **'tentative'**
  String get eventsTentativeLabel;

  /// Accepted RSVP button.
  ///
  /// In en, this message translates to:
  /// **'Join'**
  String get eventsJoin;

  /// Tentative RSVP button.
  ///
  /// In en, this message translates to:
  /// **'Interested'**
  String get eventsInterested;

  /// Selected accepted RSVP state.
  ///
  /// In en, this message translates to:
  /// **'Joined'**
  String get eventsJoined;

  /// Event details app bar title.
  ///
  /// In en, this message translates to:
  /// **'Event details'**
  String get eventDetailsTitle;

  /// Event creation screen title.
  ///
  /// In en, this message translates to:
  /// **'Create event'**
  String get eventCreateTitle;

  /// Confirmation after publishing an event.
  ///
  /// In en, this message translates to:
  /// **'Event created'**
  String get eventCreated;

  /// Event title input label.
  ///
  /// In en, this message translates to:
  /// **'Title'**
  String get eventTitleLabel;

  /// Event description input label.
  ///
  /// In en, this message translates to:
  /// **'Description'**
  String get eventDescriptionLabel;

  /// Event venue or meeting link input label.
  ///
  /// In en, this message translates to:
  /// **'Venue or meeting link'**
  String get eventLocationLabel;

  /// Event place tag input label.
  ///
  /// In en, this message translates to:
  /// **'City or area tag'**
  String get eventPlaceTagLabel;

  /// Event topic tags input label.
  ///
  /// In en, this message translates to:
  /// **'Topics (comma separated)'**
  String get eventTagsLabel;

  /// Event start time field.
  ///
  /// In en, this message translates to:
  /// **'Starts'**
  String get eventStart;

  /// Event end time field.
  ///
  /// In en, this message translates to:
  /// **'Ends'**
  String get eventEnd;

  /// Clear optional event end time.
  ///
  /// In en, this message translates to:
  /// **'No end time'**
  String get eventClearEnd;

  /// Publish event button.
  ///
  /// In en, this message translates to:
  /// **'Publish event'**
  String get eventPublish;

  /// Validation that title and place tag are required.
  ///
  /// In en, this message translates to:
  /// **'Title and place tag are required'**
  String get eventRequiredFields;

  /// Validation that event end must be after start.
  ///
  /// In en, this message translates to:
  /// **'End must be later than start'**
  String get eventEndBeforeStart;

  /// Opt-in button that reads the device's current position for an event.
  ///
  /// In en, this message translates to:
  /// **'Use current location'**
  String get eventUseGps;

  /// Open the OpenStreetMap event location picker.
  ///
  /// In en, this message translates to:
  /// **'Choose on map'**
  String get eventChooseMap;

  /// Privacy-preserving geohash precision for an event location.
  ///
  /// In en, this message translates to:
  /// **'Approximate area'**
  String get eventApproximate;

  /// Higher geohash precision for an event location.
  ///
  /// In en, this message translates to:
  /// **'Precise venue'**
  String get eventPrecise;

  /// Compact location identifier shown after choosing a place.
  ///
  /// In en, this message translates to:
  /// **'Geohash: {geohash}'**
  String geohashLabel(String geohash);

  /// Event location identifier followed by its selected precision.
  ///
  /// In en, this message translates to:
  /// **'Geohash: {geohash} ({precision})'**
  String eventGeohashPrecision(String geohash, String precision);

  /// Confirm the selected point on the event map.
  ///
  /// In en, this message translates to:
  /// **'Use this location'**
  String get eventConfirmLocation;

  /// GPS failure fallback for event location selection.
  ///
  /// In en, this message translates to:
  /// **'Could not read your location. Choose a point on the map or enter the area manually.'**
  String get eventLocationFailed;

  /// Composer action selecting a calendar event to reference.
  ///
  /// In en, this message translates to:
  /// **'Mention event'**
  String get composeMentionEvent;

  /// Validation that a post place tag is required.
  ///
  /// In en, this message translates to:
  /// **'Enter a city or area for this post'**
  String get composePlaceRequired;

  /// Edit own event screen and action.
  ///
  /// In en, this message translates to:
  /// **'Edit event'**
  String get eventEditTitle;

  /// Publish an event revision.
  ///
  /// In en, this message translates to:
  /// **'Save event'**
  String get eventSave;

  /// Agenda role for events authored by the viewer.
  ///
  /// In en, this message translates to:
  /// **'Organizing'**
  String get eventOrganizing;

  /// Empty personal agenda state.
  ///
  /// In en, this message translates to:
  /// **'No own or joined events yet.'**
  String get agendaEmpty;

  /// Title of the map of geolocated posts.
  ///
  /// In en, this message translates to:
  /// **'Post map'**
  String get postsMapTitle;

  /// Empty state when no held posts carry a geohash.
  ///
  /// In en, this message translates to:
  /// **'No geolocated posts held here yet.'**
  String get postsMapEmpty;

  /// Empty event map state when held events have no geohash.
  ///
  /// In en, this message translates to:
  /// **'No mappable events held here yet.'**
  String get eventsMapEmpty;

  /// Event discovery tab.
  ///
  /// In en, this message translates to:
  /// **'Discover'**
  String get eventsDiscover;

  /// Personal event agenda tab.
  ///
  /// In en, this message translates to:
  /// **'Agenda'**
  String get eventsAgenda;

  /// Month-grid personal calendar tab.
  ///
  /// In en, this message translates to:
  /// **'Calendar'**
  String get eventsCalendar;

  /// Calendar previous-month navigation tooltip.
  ///
  /// In en, this message translates to:
  /// **'Previous month'**
  String get eventsPreviousMonth;

  /// Calendar next-month navigation tooltip.
  ///
  /// In en, this message translates to:
  /// **'Next month'**
  String get eventsNextMonth;

  /// Calendar action returning to the current month and day.
  ///
  /// In en, this message translates to:
  /// **'Today'**
  String get eventsToday;

  /// Event map tab.
  ///
  /// In en, this message translates to:
  /// **'Map'**
  String get eventsMap;

  /// Accepted and tentative attendee section on event details.
  ///
  /// In en, this message translates to:
  /// **'Attendees'**
  String get eventsAttendees;

  /// Empty attendee list state.
  ///
  /// In en, this message translates to:
  /// **'No accepted or tentative attendees yet.'**
  String get eventsNoAttendees;

  /// Delete own event action and confirmation title.
  ///
  /// In en, this message translates to:
  /// **'Delete event'**
  String get eventDeleteTitle;

  /// Confirmation before publishing an event deletion request.
  ///
  /// In en, this message translates to:
  /// **'Delete “{title}”? This cannot be undone on this device.'**
  String eventDeleteConfirm(String title);

  /// Organizer notification for an accepted RSVP.
  ///
  /// In en, this message translates to:
  /// **'Someone joined your event'**
  String get notificationsEventAccepted;

  /// Organizer notification for a tentative RSVP.
  ///
  /// In en, this message translates to:
  /// **'Someone is interested in your event'**
  String get notificationsEventTentative;

  /// Organizer notification for a declined RSVP.
  ///
  /// In en, this message translates to:
  /// **'Someone declined your event'**
  String get notificationsEventDeclined;

  /// Notification center section of held posts with recent comments.
  ///
  /// In en, this message translates to:
  /// **'Active discussions'**
  String get notificationsActiveThreads;

  /// Scope label clarifying that only watched local discussions appear.
  ///
  /// In en, this message translates to:
  /// **'Watched posts with comments in the last 7 days'**
  String get notificationsActiveThreadsScope;

  /// Notification title for a direct reply to the user's nested comment.
  ///
  /// In en, this message translates to:
  /// **'Reply to your comment'**
  String get notificationsReplyToYourComment;

  /// Notification title when another author quotes the user's post.
  ///
  /// In en, this message translates to:
  /// **'Your post was quoted'**
  String get notificationsPostQuoted;

  /// Notification title when another author reposts the user's post.
  ///
  /// In en, this message translates to:
  /// **'Your post was reposted'**
  String get notificationsPostReposted;

  /// Tooltip of the app-bar notification bell.
  ///
  /// In en, this message translates to:
  /// **'notifications'**
  String get notificationsBellTooltip;

  /// Action marking every notification read. Lowercase in English on purpose.
  ///
  /// In en, this message translates to:
  /// **'mark all read'**
  String get notificationsMarkAllRead;

  /// Empty state of the notification history.
  ///
  /// In en, this message translates to:
  /// **'nothing yet — notifications for what your node ingests appear here'**
  String get notificationsEmpty;

  /// Notification row title for a new follower.
  ///
  /// In en, this message translates to:
  /// **'followed you'**
  String get notificationsFollowReceived;

  /// Roster screen title and settings destination for managing other people's flagging influence.
  ///
  /// In en, this message translates to:
  /// **'Flagging influence'**
  String get flaggerRosterTitle;

  /// Settings subtitle explaining the flagging-influence roster.
  ///
  /// In en, this message translates to:
  /// **'Choose whose labels can affect what you see'**
  String get flaggerRosterSubtitle;

  /// Honest empty state when the node has no foreign labels.
  ///
  /// In en, this message translates to:
  /// **'No flags from other people are held on this device.'**
  String get flaggerRosterEmpty;

  /// A flagger's overall trust score, distinct from their flagging standing.
  ///
  /// In en, this message translates to:
  /// **'overall trust {trust}'**
  String flaggerTrustOverall(String trust);

  /// A flagger's trust score on the flag axis.
  ///
  /// In en, this message translates to:
  /// **'flagging standing {trust}'**
  String flaggerTrustFlagging(String trust);

  /// Impact marker for a flagger with at least one currently acting post flag.
  ///
  /// In en, this message translates to:
  /// **'Acting on your view'**
  String get flaggerActingImpact;

  /// Compact notification-section action opening the flagging-influence roster.
  ///
  /// In en, this message translates to:
  /// **'Manage'**
  String get flaggerManage;

  /// Button opening one flagger's detail screen.
  ///
  /// In en, this message translates to:
  /// **'Details'**
  String get flaggerDetails;

  /// App-bar title for one flagger's cast flags and influence controls.
  ///
  /// In en, this message translates to:
  /// **'Flagger details'**
  String get flaggerDetailTitle;

  /// Master switch controlling all of a flagger's influence.
  ///
  /// In en, this message translates to:
  /// **'Flagging influence everywhere'**
  String get flaggerInfluenceEverywhere;

  /// Switch controlling a flagger's influence in one known tag scope.
  ///
  /// In en, this message translates to:
  /// **'Influence in #{tag}'**
  String flaggerInfluenceTag(String tag);

  /// Shown when no existing tag-scoped exclusions can be controlled.
  ///
  /// In en, this message translates to:
  /// **'No tag-scoped exclusions.'**
  String get flaggerNoScopedExclusions;

  /// Expansion title for a flagger's tag-scoped influence controls.
  ///
  /// In en, this message translates to:
  /// **'Tag scopes'**
  String get flaggerTagScopes;

  /// One-line empty state on the flagger detail and profile Moderation tab.
  ///
  /// In en, this message translates to:
  /// **'This person\'\'s flags are not held on this device.'**
  String get flaggerNoFlags;

  /// Honest note when the backend cannot resolve every acting flag state.
  ///
  /// In en, this message translates to:
  /// **'Some acting states could not be determined. This list may be incomplete.'**
  String get flaggerActingIncomplete;

  /// Snack-bar error when an influence exclusion write fails.
  ///
  /// In en, this message translates to:
  /// **'Flagging influence not updated: {error}'**
  String flaggerExclusionFailed(String error);

  /// Target kind label for a post flag.
  ///
  /// In en, this message translates to:
  /// **'Post'**
  String get flaggerKindPost;

  /// Target kind label for a person flag.
  ///
  /// In en, this message translates to:
  /// **'Person'**
  String get flaggerKindPerson;

  /// Target kind label for a media flag.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get flaggerKindMedia;

  /// Viewer vote state agreeing with a flag.
  ///
  /// In en, this message translates to:
  /// **'Your vote: agree'**
  String get flaggerVoteAgree;

  /// Viewer vote state disagreeing with a flag.
  ///
  /// In en, this message translates to:
  /// **'Your vote: disagree'**
  String get flaggerVoteDisagree;

  /// Viewer vote state when no vote is held.
  ///
  /// In en, this message translates to:
  /// **'Your vote: none'**
  String get flaggerVoteNone;

  /// Effect chip for a flag that hides its target.
  ///
  /// In en, this message translates to:
  /// **'Hidden'**
  String get flaggerEffectHide;

  /// Effect chip for a flag that blurs its target.
  ///
  /// In en, this message translates to:
  /// **'Blurred'**
  String get flaggerEffectBlur;

  /// Effect chip for a flag that detaches its target from feeds.
  ///
  /// In en, this message translates to:
  /// **'Detached from feeds'**
  String get flaggerEffectDetach;

  /// Effect chip for a flag that renders a badge.
  ///
  /// In en, this message translates to:
  /// **'Badge only'**
  String get flaggerEffectBadge;

  /// Effect chip for a flag whose labeler is excluded by the local gate.
  ///
  /// In en, this message translates to:
  /// **'Excluded by your settings'**
  String get flaggerEffectExcluded;

  /// Effect chip for a held flag with no current effect.
  ///
  /// In en, this message translates to:
  /// **'No effect'**
  String get flaggerEffectInert;

  /// A flagger's numeric contribution to an acting effect.
  ///
  /// In en, this message translates to:
  /// **'contribution {weight}'**
  String flaggerContributionWeight(String weight);

  /// Profile tab containing the viewed person's viewer-relative flagger detail.
  ///
  /// In en, this message translates to:
  /// **'Moderation'**
  String get profileTabModeration;

  /// Section heading in the notification center for received person flags.
  ///
  /// In en, this message translates to:
  /// **'Flags'**
  String get notificationFlagsSection;

  /// Empty state for the notification-center person-flag inbox.
  ///
  /// In en, this message translates to:
  /// **'No person flags on this device.'**
  String get personFlagInboxEmpty;

  /// Standing-state caption on a person-flag row the viewer currently agrees with.
  ///
  /// In en, this message translates to:
  /// **'your vote: agree'**
  String get personFlagYourVoteAgree;

  /// Standing-state caption on a person-flag row the viewer currently disagrees with.
  ///
  /// In en, this message translates to:
  /// **'your vote: disagree'**
  String get personFlagYourVoteDisagree;

  /// Caption on a person-flag row whose flagger's moderation influence is currently excluded for this viewer (moderation-ux ticket 05); the flag still renders but a vote moves standing, not the acting set.
  ///
  /// In en, this message translates to:
  /// **'their influence is switched off'**
  String get personFlagInboxExcluded;

  /// Tooltip on disabled vote controls for a legacy flag row without its original event id.
  ///
  /// In en, this message translates to:
  /// **'Re-ingest this flag before voting on it.'**
  String get personFlagAnchorMissing;

  /// Snack-bar error when a flag inbox agree/disagree or mute action fails.
  ///
  /// In en, this message translates to:
  /// **'Flag decision not saved: {error}'**
  String personFlagInboxActionFailed(String error);

  /// Inbox section's load-failure line. Deliberately carries no error detail: the failure is an engine round trip, nothing the reader can act on, and the copyable detail lives in diagnostics.
  ///
  /// In en, this message translates to:
  /// **'Could not load the flag inbox.'**
  String get personFlagInboxLoadFailed;

  /// Section header above the notification history list.
  ///
  /// In en, this message translates to:
  /// **'history'**
  String get notificationsHistorySection;

  /// Section header above in-flight wantlist queries.
  ///
  /// In en, this message translates to:
  /// **'fetching'**
  String get notificationsFetchingSection;

  /// Fetching-section row for a tag-range wantlist query.
  ///
  /// In en, this message translates to:
  /// **'fetching posts tagged #{tag} from the network'**
  String notificationsFetchingTagRange(String tag);

  /// Fetching-section row for an author-range wantlist query.
  ///
  /// In en, this message translates to:
  /// **'fetching an author\'\'s history from the network'**
  String get notificationsFetchingAuthorRange;

  /// Fetching-section row for a d-tag wantlist query.
  ///
  /// In en, this message translates to:
  /// **'fetching a wiki article revision from the network'**
  String get notificationsFetchingArticleRevision;

  /// Fetching-section row for a single-event wantlist query.
  ///
  /// In en, this message translates to:
  /// **'fetching a missing event from the network'**
  String get notificationsFetchingEvent;

  /// Fetching-section row for an unrecognized wantlist key.
  ///
  /// In en, this message translates to:
  /// **'querying the network ({queryId})'**
  String notificationsQueryingNetwork(String queryId);

  /// Section header of the relay-connection section, with the connected/total counts.
  ///
  /// In en, this message translates to:
  /// **'network ({connected}/{total} connected)'**
  String notificationsNetworkSection(int connected, int total);

  /// Marker for a disabled relay in the network section.
  ///
  /// In en, this message translates to:
  /// **'off'**
  String get notificationsRelayOff;

  /// Notification row title for a received direct message.
  ///
  /// In en, this message translates to:
  /// **'direct message'**
  String get notificationsDmTitle;

  /// Notification row title for a comment on one of your posts.
  ///
  /// In en, this message translates to:
  /// **'comment on your post'**
  String get notificationsCommentOnYourPost;

  /// Notification row title for a rating on one of your posts.
  ///
  /// In en, this message translates to:
  /// **'rating on your post'**
  String get notificationsRatingOnYourPost;

  /// Preview line of a rating notification: the stored quality (0-1) shown as a whole percent.
  ///
  /// In en, this message translates to:
  /// **'quality {quality}%'**
  String notificationsQuality(int quality);

  /// Notification row title for a mention of one of your posts.
  ///
  /// In en, this message translates to:
  /// **'post mentions yours'**
  String get notificationsPostMentionsYours;

  /// Notification row title for an outgoing p-tag person mention.
  ///
  /// In en, this message translates to:
  /// **'person mentions you'**
  String get notificationsPersonMentionsYou;

  /// Notification row title for a subscription notice (a person/tag/thread this node follows posted something new). The referenced post is already held locally - the row opens it.
  ///
  /// In en, this message translates to:
  /// **'new post from a subscription'**
  String get notificationsSubscriptionPost;

  /// Notification row title for a received wiki merge request (someone proposes merging their fork into your article).
  ///
  /// In en, this message translates to:
  /// **'wiki merge request'**
  String get notificationsWikiMergeRequest;

  /// Notification row title filed by the optimistic rollback path when an engine command failed and carried no target.
  ///
  /// In en, this message translates to:
  /// **'{action} failed'**
  String notificationsActionFailed(String action);

  /// Notification row title filed by the optimistic rollback path when an engine command failed; names the action's target. Two keys instead of one fragmenting ternary so each sentence stays whole.
  ///
  /// In en, this message translates to:
  /// **'{action} failed — {target}'**
  String notificationsActionFailedTarget(String action, String target);

  /// App-bar title of the rating-history screen.
  ///
  /// In en, this message translates to:
  /// **'My Evaluations'**
  String get wotHistoryTitle;

  /// Error title on the rating-history screen.
  ///
  /// In en, this message translates to:
  /// **'Could not load evaluations'**
  String get wotHistoryLoadFailed;

  /// Empty-state body of the rating-history screen.
  ///
  /// In en, this message translates to:
  /// **'Rate posts using the Trust Compass\nto see your evaluation history here.'**
  String get wotHistoryEmptyHint;

  /// Agreement-direction label on a positive rating-history row.
  ///
  /// In en, this message translates to:
  /// **'agree'**
  String get wotHistoryAgree;

  /// Agreement-direction label on a negative rating-history row.
  ///
  /// In en, this message translates to:
  /// **'disagree'**
  String get wotHistoryDisagree;

  /// Agreement-direction label on a near-zero rating-history row.
  ///
  /// In en, this message translates to:
  /// **'neutral'**
  String get wotHistoryNeutral;

  /// Relative timestamp on a rating-history row, day granularity. These are sentences, not compact glyphs, so the full unit word is part of the message; Czech needs one/few/many/other.
  ///
  /// In en, this message translates to:
  /// **'{days, plural, =1{1 day ago} other{{days} days ago}}'**
  String wotHistoryDaysAgo(int days);

  /// Relative timestamp on a rating-history row, hour granularity.
  ///
  /// In en, this message translates to:
  /// **'{hours, plural, =1{1 hour ago} other{{hours} hours ago}}'**
  String wotHistoryHoursAgo(int hours);

  /// Relative timestamp on a rating-history row, minute granularity.
  ///
  /// In en, this message translates to:
  /// **'{minutes, plural, =1{1 minute ago} other{{minutes} minutes ago}}'**
  String wotHistoryMinutesAgo(int minutes);

  /// Relative timestamp on a rating-history row younger than a minute.
  ///
  /// In en, this message translates to:
  /// **'just now'**
  String get wotHistoryJustNow;

  /// Title of the community-note composer when no note exists yet.
  ///
  /// In en, this message translates to:
  /// **'Add a community note'**
  String get communityAddNoteTitle;

  /// Title of the community-note composer when replacing an existing note.
  ///
  /// In en, this message translates to:
  /// **'Update your community note'**
  String get communityUpdateNoteTitle;

  /// Composer's framing line: the one-note-per-person-per-post replaceable semantics, naming the post's author.
  ///
  /// In en, this message translates to:
  /// **'One note per person: this replaces your current note on {author}\'\'s post.'**
  String communityOneNotePerPerson(String author);

  /// Label above the quoted span a note is anchored to.
  ///
  /// In en, this message translates to:
  /// **'anchored to span'**
  String get communityAnchoredToSpan;

  /// Hint text of the community-note composer input.
  ///
  /// In en, this message translates to:
  /// **'What context does this post need?'**
  String get communityNoteHint;

  /// Submit button of the composer when adding a new note.
  ///
  /// In en, this message translates to:
  /// **'Add note'**
  String get communityAddNoteButton;

  /// Submit button of the composer when replacing an existing note.
  ///
  /// In en, this message translates to:
  /// **'Update note'**
  String get communityUpdateNoteButton;

  /// Snack-bar after a community note was created.
  ///
  /// In en, this message translates to:
  /// **'Community note added'**
  String get communityNoteAdded;

  /// Snack-bar after a community note was replaced.
  ///
  /// In en, this message translates to:
  /// **'Community note updated'**
  String get communityNoteUpdated;

  /// Snack-bar when saving a community note failed.
  ///
  /// In en, this message translates to:
  /// **'Note not saved: {error}'**
  String communityNoteSaveFailed(String error);

  /// Header of the community-notes card on a post. The count is not printed (it was not before either); it exists only to drive the plural category.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{community note} other{community notes}}'**
  String communityNoteCount(int count);

  /// Marker on a note whose anchored quote no longer exists in the edited post.
  ///
  /// In en, this message translates to:
  /// **'anchored text no longer in this post'**
  String get communityStaleAnchor;

  /// Error state of the raw-event debug screen when the backend read failed.
  ///
  /// In en, this message translates to:
  /// **'Error: {error}'**
  String debugLoadError(String error);

  /// Tooltip of the search icon in the feed screen's top chrome; opens the unified search screen.
  ///
  /// In en, this message translates to:
  /// **'Search articles'**
  String get feedSearchArticlesTooltip;

  /// Tooltip of the hamburger icon in the feed screen's top chrome; opens the destinations menu sheet.
  ///
  /// In en, this message translates to:
  /// **'Menu'**
  String get feedMenuTooltip;

  /// Tooltip of the feed-filter floating button while no composition filter is active.
  ///
  /// In en, this message translates to:
  /// **'Filter feed'**
  String get feedFilterTooltip;

  /// Tooltip of the feed-filter floating button while a non-neutral composition is active.
  ///
  /// In en, this message translates to:
  /// **'Feed filtered - tap to adjust'**
  String get feedFilteredTooltip;

  /// Tooltip of the compose floating button on the feed screen.
  ///
  /// In en, this message translates to:
  /// **'Compose'**
  String get feedComposeTooltip;

  /// Empty-state message of the All feed slice.
  ///
  /// In en, this message translates to:
  /// **'No posts yet. Tap + to post.'**
  String get feedEmptyAll;

  /// Empty-state message of the Friends feed slice. Two lines; the second tells the user what to do next.
  ///
  /// In en, this message translates to:
  /// **'No posts from follows yet.\nFollow people to see their posts.'**
  String get feedEmptyFriends;

  /// Empty-state message of the Discovery feed slice. Two lines; the second explains the backend sample is still filling.
  ///
  /// In en, this message translates to:
  /// **'Nothing sampled yet.\nThe discovery ring fills as relays stream.'**
  String get feedEmptyDiscovery;

  /// Empty-state message of a tag feed slice. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'No posts in #{tag} yet.\nBe the first to post here.'**
  String feedEmptyTag(String tag);

  /// Title of the confirmation dialog for blocking a pinned tag from the feed rail's long-press. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'Block #{tag}?'**
  String feedBlockTagTitle(String tag);

  /// Body of the block-tag confirmation dialog: what blocking stores, what it deletes, and how to undo.
  ///
  /// In en, this message translates to:
  /// **'Nothing carrying a blocked tag is stored on this device. Held posts with the tag are deleted (your own survive). Unblock anytime from the tag browser - the tag starts empty again.'**
  String get feedBlockTagBody;

  /// Confirm button of the block-tag dialog (styled destructive red).
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get feedBlockTagConfirm;

  /// Snack-bar shown when blocking a tag failed on the backend.
  ///
  /// In en, this message translates to:
  /// **'Could not block the tag - try again'**
  String get feedBlockTagFailed;

  /// Title of the pointer card shown under an empty All feed, linking into the Discovery slice.
  ///
  /// In en, this message translates to:
  /// **'Discover people'**
  String get feedDiscoverPeopleTitle;

  /// Body of the discover-people pointer card.
  ///
  /// In en, this message translates to:
  /// **'Browse posts from the wider network to find people worth following.'**
  String get feedDiscoverPeopleBody;

  /// Label of the Friends chip in the feed's tag rail.
  ///
  /// In en, this message translates to:
  /// **'Friends'**
  String get feedRailFriends;

  /// Label of the Discover chip in the feed's tag rail.
  ///
  /// In en, this message translates to:
  /// **'Discover'**
  String get feedRailDiscover;

  /// No description provided for @feedRailHome.
  ///
  /// In en, this message translates to:
  /// **'Home'**
  String get feedRailHome;

  /// No description provided for @feedRailSubscriptions.
  ///
  /// In en, this message translates to:
  /// **'Subscriptions'**
  String get feedRailSubscriptions;

  /// Overline above the subscribed-tags strip at the top of the Home feed.
  ///
  /// In en, this message translates to:
  /// **'YOUR TAGS'**
  String get feedSubscribedStripTitle;

  /// The strip's tail chip naming how many subscribed tags past the cap are not shown.
  ///
  /// In en, this message translates to:
  /// **'+{count} more'**
  String feedSubscribedStripMore(int count);

  /// The strip's one-line stand-in while no tags are subscribed.
  ///
  /// In en, this message translates to:
  /// **'Subscribe to tags and they surface here, busiest first.'**
  String get feedSubscribedStripEmpty;

  /// No description provided for @feedEmptyAggregate.
  ///
  /// In en, this message translates to:
  /// **'Nothing here yet - posts carrying any of the {name} tags will gather here.'**
  String feedEmptyAggregate(String name);

  /// Title of the tag browser bottom sheet opened from the feed rail. CONTEXT.md names the thing a Tag and bans owned-place words for it, so the title says what the sheet is rather than selling it.
  ///
  /// In en, this message translates to:
  /// **'Browse tags'**
  String get tagBrowserTitle;

  /// Hint text of the tag browser's search field.
  ///
  /// In en, this message translates to:
  /// **'Search tags...'**
  String get tagBrowserSearchHint;

  /// Error text shown in the tag browser when the tag-census query failed.
  ///
  /// In en, this message translates to:
  /// **'Tag discovery failed: {error}'**
  String tagBrowserDiscoveryFailed(String error);

  /// Title of the row that pins the exact free-text query as a new tag. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'Pin #{tag}'**
  String tagBrowserPinTag(String tag);

  /// Subtitle of a tag row in the tag browser: how many held posts carry the tag. One ICU plural, never assembled from a string plus a number, because Czech needs one/few/many/other.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 post} other{{count} posts}}'**
  String tagBrowserPostCount(int count);

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Subscriptions'**
  String get subscriptionsTitle;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Tags you follow'**
  String get subscriptionsTagsHeader;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Aggregates'**
  String get subscriptionsAggregatesHeader;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Nothing pinned yet. Use the + next to the feed to find and pin tags.'**
  String get subscriptionsEmptyHint;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} post} other{{count} posts}}'**
  String subscriptionsPostCount(int count);

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Open'**
  String get subscriptionsOpenTag;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Unpin'**
  String get subscriptionsUnpin;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get subscriptionsBlock;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Tag settings'**
  String get subscriptionsTagSettingsTooltip;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'New aggregate'**
  String get subscriptionsNewAggregate;

  /// Button opening the tag browser from the subscriptions sheet
  ///
  /// In en, this message translates to:
  /// **'Browse tags'**
  String get subscriptionsBrowseTags;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Edit aggregate'**
  String get subscriptionsEditAggregate;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Delete aggregate'**
  String get subscriptionsDeleteAggregate;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Name (e.g. tech)'**
  String get subscriptionsAggregateNameHint;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Add tag…'**
  String get subscriptionsAddTagHint;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Not a valid tag'**
  String get subscriptionsInvalidTag;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get subscriptionsSave;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get subscriptionsCancel;

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Block #{tag}?'**
  String subscriptionsBlockConfirmTitle(Object tag);

  /// Subscriptions sheet (pinned-tags overhaul ticket 11).
  ///
  /// In en, this message translates to:
  /// **'Blocking a tag removes its content from this device and stops it from being stored. This cannot be undone from the feed — only from the tag browser.'**
  String get subscriptionsBlockConfirmBody;

  /// Action on an unpinned tag row in the tag browser: pin/follow the tag.
  ///
  /// In en, this message translates to:
  /// **'Join'**
  String get tagBrowserJoin;

  /// Open a joined tag feed from its activity card.
  ///
  /// In en, this message translates to:
  /// **'Go to'**
  String get tagBrowserGoTo;

  /// Action on a pinned tag row in the tag browser: unpin the tag.
  ///
  /// In en, this message translates to:
  /// **'Leave'**
  String get tagBrowserLeave;

  /// Section header above the blocked-tag rows in the tag browser.
  ///
  /// In en, this message translates to:
  /// **'Blocked'**
  String get tagBrowserBlockedHeader;

  /// Subtitle of a blocked-tag row in the tag browser.
  ///
  /// In en, this message translates to:
  /// **'Blocked - nothing carrying it is stored'**
  String get tagBrowserBlockedSubtitle;

  /// Action on a blocked-tag row in the tag browser: remove the block verdict.
  ///
  /// In en, this message translates to:
  /// **'Unblock'**
  String get tagBrowserUnblock;

  /// Caption under a tag in the tag browser: how many WoT-weighted relay candidates trusted peers signalled for it. One ICU plural.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{routed via 1 trusted signal} other{routed via {count} trusted signals}}'**
  String tagBrowserRoutedViaTrustedSignals(int count);

  /// Per-relay line in the tag browser's candidates list: how many trusted peers signalled that relay for the tag. Rendered after the relay address and a separator, so the message carries only the count and noun. One ICU plural.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 signaler} other{{count} signalers}}'**
  String tagBrowserSignalers(int count);

  /// App bar title of the post detail (thread) screen.
  ///
  /// In en, this message translates to:
  /// **'Thread'**
  String get threadTitle;

  /// Snack-bar confirmation after a reply was published.
  ///
  /// In en, this message translates to:
  /// **'Reply sent'**
  String get threadReplySent;

  /// Snack-bar shown when publishing a reply failed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String threadReplyFailed(String error);

  /// Heading of the rescue dialog shown when a thread's post is a dead reference under a still-blocked tag. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'This post is under the blocked tag #{tag}'**
  String threadBlockedTagTitle(String tag);

  /// Body of the blocked-tag rescue dialog: why the post is missing and the two ways out.
  ///
  /// In en, this message translates to:
  /// **'You blocked #{tag}. The post was never stored. Fetch it for this one look, or unblock the tag and fetch.'**
  String threadBlockedTagBody(String tag);

  /// Button in the blocked-tag rescue dialog: fetch this one post past the standing block verdict.
  ///
  /// In en, this message translates to:
  /// **'Fetch it anyway'**
  String get threadFetchAnyway;

  /// Button in the blocked-tag rescue dialog: remove the block verdict first, then fetch. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'Unblock #{tag} and fetch'**
  String threadUnblockTagAndFetch(String tag);

  /// Header above the list of tag-dispute suggestions under a post.
  ///
  /// In en, this message translates to:
  /// **'Tag Repair Suggestions'**
  String get threadTagRepairTitle;

  /// Button on a pending tag-dispute row: the post's author judges the repair claim correct.
  ///
  /// In en, this message translates to:
  /// **'Valid repair'**
  String get threadDisputeResolveValid;

  /// Button on a pending tag-dispute row: the post's author judges the repair claim wrong (halves the disputer's trust in that tag).
  ///
  /// In en, this message translates to:
  /// **'Wrong repair'**
  String get threadDisputeResolveInvalid;

  /// Explainer above the resolve buttons on the post author's own dispute rows.
  ///
  /// In en, this message translates to:
  /// **'You are the post\'s author: judging a repair claim costs or spares the disputer\'s trust in this tag.'**
  String get threadDisputeResolveHint;

  /// Verb fragment rendered between the disputer's shortened pubkey and the disputed tag chip in a repair row. The leading and trailing spaces are load-bearing (the fragment sits between two widgets); keep them in every translation.
  ///
  /// In en, this message translates to:
  /// **' disputes '**
  String get threadDisputesWord;

  /// Tappable action under a post that opens the tag-repair suggestion sheet.
  ///
  /// In en, this message translates to:
  /// **'Suggest tag repair'**
  String get threadSuggestTagRepair;

  /// Empty-state message of a thread with no replies yet.
  ///
  /// In en, this message translates to:
  /// **'No replies yet. Be the first!'**
  String get threadNoReplies;

  /// Button shown under an empty thread (relays-as-trackers ticket 21): fires Backfill.RequestReplies, the two-phase want-list path, so peers can answer even if this node's relays hold nothing.
  ///
  /// In en, this message translates to:
  /// **'Ask network'**
  String get threadAskNetwork;

  /// Loading state shown after tapping threadAskNetwork, while the on-demand RequestReplies ask is still outstanding (ticket 21).
  ///
  /// In en, this message translates to:
  /// **'Asking the network for replies…'**
  String get threadAskingNetwork;

  /// An explicit positive compass agreement by this commenter with the comment's immediate parent.
  ///
  /// In en, this message translates to:
  /// **'agrees with parent'**
  String get commentAgreementPositive;

  /// An explicit negative compass agreement by this commenter with the comment's immediate parent.
  ///
  /// In en, this message translates to:
  /// **'disagrees with parent'**
  String get commentAgreementNegative;

  /// An explicit zero compass agreement by this commenter. Lack of a known vote is shown as no label instead.
  ///
  /// In en, this message translates to:
  /// **'neutral about parent'**
  String get commentAgreementNeutral;

  /// Arithmetic mean of agreement given by direct replies with a known explicit vote; no label appears when no such votes are known.
  ///
  /// In en, this message translates to:
  /// **'mean reply agreement: {value}'**
  String commentReplyAgreementMean(String value);

  /// Title of the shared sheet used to choose a person for an outgoing p-tag mention.
  ///
  /// In en, this message translates to:
  /// **'Mention someone'**
  String get peoplePickerTitle;

  /// Label of the person-picker search field, accepting display names or pasted npubs.
  ///
  /// In en, this message translates to:
  /// **'name or npub'**
  String get peoplePickerSearchHint;

  /// Heading above people the local viewer follows when no search is entered.
  ///
  /// In en, this message translates to:
  /// **'followed people'**
  String get peoplePickerFollowed;

  /// Heading above local people found by the person's search text.
  ///
  /// In en, this message translates to:
  /// **'search results'**
  String get peoplePickerResults;

  /// Empty state when neither the follow list nor the local people search has a matching person.
  ///
  /// In en, this message translates to:
  /// **'No known people match'**
  String get peoplePickerNoResults;

  /// Error shown when the local people search cannot answer.
  ///
  /// In en, this message translates to:
  /// **'Search failed: {error}'**
  String peoplePickerSearchFailed(String error);

  /// Label above the intent compass in the thread screen's reply bar.
  ///
  /// In en, this message translates to:
  /// **'Rate this post'**
  String get threadRateThisPost;

  /// Indicator shown when the reply is targeted at a nested reply instead of the thread root. The placeholder is the author's nickname.
  ///
  /// In en, this message translates to:
  /// **'Replying to @{name}'**
  String threadReplyingTo(String name);

  /// Hint text of the thread screen's reply input field.
  ///
  /// In en, this message translates to:
  /// **'Post your reply'**
  String get threadReplyHint;

  /// Send button of the thread screen's reply bar.
  ///
  /// In en, this message translates to:
  /// **'Reply'**
  String get threadReplyButton;

  /// App bar title of the compose screen. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'compose'**
  String get composeTitle;

  /// Snack-bar shown when submitting a post with neither text nor media.
  ///
  /// In en, this message translates to:
  /// **'Write something or attach media'**
  String get composeEmptyWarning;

  /// Snack-bar shown when submitting a post with no tag chosen (ADR 0029 makes an untagged create fail engine-side; the composer asks first).
  ///
  /// In en, this message translates to:
  /// **'Add at least one tag - tags are how readers find posts'**
  String get composeTagWarning;

  /// Snack-bar shown when publishing a post failed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String composeFailed(String error);

  /// Hint text of the compose screen's main content field. The doubled apostrophe is ICU escaping under use-escaping; it renders as a single quote.
  ///
  /// In en, this message translates to:
  /// **'What\'\'s growing?'**
  String get composeContentHint;

  /// Attach-media button on the compose screen: pick images from the gallery.
  ///
  /// In en, this message translates to:
  /// **'Gallery'**
  String get composeGalleryButton;

  /// Attach-media button on the compose screen: take a photo.
  ///
  /// In en, this message translates to:
  /// **'Camera'**
  String get composeCameraButton;

  /// Attach-media button on the compose screen: pick a video.
  ///
  /// In en, this message translates to:
  /// **'Video'**
  String get composeVideoButton;

  /// Count of media files attached to the draft, shown beside the attach buttons. One ICU plural.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 attached} other{{count} attached}}'**
  String composeAttachedCount(int count);

  /// Hint text of the compose screen's tag search field.
  ///
  /// In en, this message translates to:
  /// **'Search or create tag...'**
  String get composeTagSearchHint;

  /// Semantics label of the compose screen's suggested-tags chip row, shown under the post input while typing.
  ///
  /// In en, this message translates to:
  /// **'Suggested tags'**
  String get suggestedTagsLabel;

  /// Title of the browser tier's one-time prompt offering the tag-suggestion model download.
  ///
  /// In en, this message translates to:
  /// **'Tag suggestions'**
  String get modelDownloadTitle;

  /// Body of the one-time model download prompt: what is downloaded, how big, and that it is local-only.
  ///
  /// In en, this message translates to:
  /// **'Download a small (~9 MB) language model once to get tag suggestions while writing posts. It stays on this device.'**
  String get modelDownloadBody;

  /// Button: start the model download immediately.
  ///
  /// In en, this message translates to:
  /// **'Download now'**
  String get modelDownloadNow;

  /// Button: decline the model download (the prompt returns on a later visit).
  ///
  /// In en, this message translates to:
  /// **'Not now'**
  String get modelDownloadSkip;

  /// Shown when the model download or ingest failed, with a retry affordance.
  ///
  /// In en, this message translates to:
  /// **'Download failed. Try again?'**
  String get modelDownloadFailed;

  /// Semantics label of one suggested-tag chip; tapping it adds the tag to the draft. The placeholder is the tag name without its leading hash; keep the # out of the message (the chip renders it).
  ///
  /// In en, this message translates to:
  /// **'Add suggested tag {tag}'**
  String suggestedTagAddSemantics(String tag);

  /// Row that adds the typed free-text query as a tag on the draft. The placeholder is the tag name without its leading hash; keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'Add #{tag}'**
  String composeAddTag(String tag);

  /// Collapsed button that opens the compose screen's tag search field.
  ///
  /// In en, this message translates to:
  /// **'Add tags'**
  String get composeAddTagsButton;

  /// Composer action adding a place as a normal topic tag.
  ///
  /// In en, this message translates to:
  /// **'Add place'**
  String get composeAddPlace;

  /// Place name input hint in the composer.
  ///
  /// In en, this message translates to:
  /// **'City, region, or place'**
  String get composePlaceHint;

  /// Label of the mention toggle while a post-id mention is active on the draft.
  ///
  /// In en, this message translates to:
  /// **'Mention set'**
  String get composeMentionSet;

  /// Label of the mention toggle while no mention is set; tapping opens the post-id input.
  ///
  /// In en, this message translates to:
  /// **'Mention a post'**
  String get composeMentionAPost;

  /// Hint text of the compose screen's mention post-id field. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'paste the post ID to mention…'**
  String get composeMentionIdHint;

  /// Label of the intent toggle while an intent compass reading is active on the draft.
  ///
  /// In en, this message translates to:
  /// **'Intent set'**
  String get composeIntentSet;

  /// Label of the intent toggle while no intent is set; tapping opens the compass.
  ///
  /// In en, this message translates to:
  /// **'Add intent'**
  String get composeAddIntent;

  /// Caption under the intent compass explaining its two axes.
  ///
  /// In en, this message translates to:
  /// **'Signal your intent: playful/serious, constructive/destructive'**
  String get composeIntentCaption;

  /// Progress label shown on the submit button while attached media uploads.
  ///
  /// In en, this message translates to:
  /// **'Uploading...'**
  String get composeUploading;

  /// Submit button of the compose screen (the app's publish metaphor).
  ///
  /// In en, this message translates to:
  /// **'Sprout'**
  String get composeSprout;

  /// Snack-bar confirmation after copying the raw event JSON to the clipboard.
  ///
  /// In en, this message translates to:
  /// **'Copied to clipboard'**
  String get debugCopiedToClipboard;

  /// App bar title of the post debug screen.
  ///
  /// In en, this message translates to:
  /// **'Raw Event'**
  String get debugRawEventTitle;

  /// Placeholder rendered in the raw-event code block when the note carries no raw wire form.
  ///
  /// In en, this message translates to:
  /// **'(no raw event stored for this note)'**
  String get debugNoRawEventStored;

  /// Section header above the raw event JSON on the debug screen. Nostr is a proper noun; keep it.
  ///
  /// In en, this message translates to:
  /// **'Nostr Event'**
  String get debugNostrEventSection;

  /// Section header above the debug field rows.
  ///
  /// In en, this message translates to:
  /// **'Debug Info'**
  String get debugInfoSection;

  /// Label of the debug row showing the note's Nostr kind number.
  ///
  /// In en, this message translates to:
  /// **'Kind'**
  String get debugKindLabel;

  /// Label of the debug row showing the author's pubkey.
  ///
  /// In en, this message translates to:
  /// **'Author'**
  String get debugAuthorLabel;

  /// Label of the debug row listing the note's tags.
  ///
  /// In en, this message translates to:
  /// **'Tags'**
  String get debugTagsLabel;

  /// Section header above the per-attachment media debug cards.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get debugMediaSection;

  /// Label of the media debug row showing width x height. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'dimensions'**
  String get debugDimensionsLabel;

  /// Label of the media debug row showing the fallback URL. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'fallback'**
  String get debugFallbackLabel;

  /// Snack-bar confirmation after a media download, naming the saved file path.
  ///
  /// In en, this message translates to:
  /// **'Saved to {path}'**
  String mediaSavedTo(String path);

  /// Snack-bar shown when a media download finished without producing a file.
  ///
  /// In en, this message translates to:
  /// **'Download failed'**
  String get mediaDownloadFailed;

  /// Snack-bar shown when a media download threw.
  ///
  /// In en, this message translates to:
  /// **'Download failed: {error}'**
  String mediaDownloadFailedWithReason(String error);

  /// Snack-bar shown when the image/video picker fails to open or throws before a selection is returned.
  ///
  /// In en, this message translates to:
  /// **'Could not open the file picker: {error}'**
  String mediaPickerFailed(String error);

  /// Title of the feed-filter dial sheet.
  ///
  /// In en, this message translates to:
  /// **'Filter feed'**
  String get filterFeedTitle;

  /// Button in the feed-filter sheet resetting all dials to neutral.
  ///
  /// In en, this message translates to:
  /// **'Reset'**
  String get filterReset;

  /// Label of the quality dial in the feed-filter sheet (soft floor on average quality).
  ///
  /// In en, this message translates to:
  /// **'Quality'**
  String get filterDialQuality;

  /// Label of the agreement dial in the feed-filter sheet (split between more-agreeing and more-disagreeing posts).
  ///
  /// In en, this message translates to:
  /// **'Agreement'**
  String get filterDialAgreement;

  /// Label of the trust dial in the feed-filter sheet (benefit-of-the-doubt share for unrated in-graph authors).
  ///
  /// In en, this message translates to:
  /// **'Trust'**
  String get filterDialTrust;

  /// Label of the recency dial in the feed-filter sheet (window size).
  ///
  /// In en, this message translates to:
  /// **'Recency'**
  String get filterDialRecency;

  /// Header above the saved filter presets. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'presets'**
  String get filterPresetsHeader;

  /// Hint text of the field naming a new filter preset.
  ///
  /// In en, this message translates to:
  /// **'Preset name…'**
  String get filterPresetNameHint;

  /// Button saving the current dial positions as a named preset. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'save'**
  String get filterSavePreset;

  /// Close button of the feed-filter sheet (the dials live-apply, so this only closes it).
  ///
  /// In en, this message translates to:
  /// **'Done'**
  String get filterDone;

  /// Feed filter switch restricting tag feeds to posts with attachments.
  ///
  /// In en, this message translates to:
  /// **'Media posts only'**
  String get filterMediaOnly;

  /// Slider allocating feed exposure between nearby and wider authors.
  ///
  /// In en, this message translates to:
  /// **'Feed reach'**
  String get filterFeedReach;

  /// Feed reach state favoring nearby authors.
  ///
  /// In en, this message translates to:
  /// **'Mostly near you'**
  String get filterReachNear;

  /// Default balanced feed reach state.
  ///
  /// In en, this message translates to:
  /// **'Balanced near and wider'**
  String get filterReachBalanced;

  /// Feed reach state favoring authors outside the near graph.
  ///
  /// In en, this message translates to:
  /// **'Mostly wider network'**
  String get filterReachWider;

  /// Notice that the near exposure lane was sparse and other lanes filled the page.
  ///
  /// In en, this message translates to:
  /// **'Not enough nearby posts; wider results filled this page.'**
  String get feedSparseNear;

  /// Notice that the wider exposure lane was sparse.
  ///
  /// In en, this message translates to:
  /// **'Not enough wider-network posts; nearby results filled this page.'**
  String get feedSparseWider;

  /// Notice that the exploration exposure lane was sparse.
  ///
  /// In en, this message translates to:
  /// **'Few new or uncertain authors were available for this page.'**
  String get feedSparseExplore;

  /// Header of the understood-languages section in the feed-filter sheet: posts in languages not in this list are hidden from the feed.
  ///
  /// In en, this message translates to:
  /// **'Languages you understand'**
  String get filterLanguagesTitle;

  /// Hint text of the field adding a language to the understood list (BCP-47 code, e.g. cs or en).
  ///
  /// In en, this message translates to:
  /// **'Add language code…'**
  String get filterLanguagesAddHint;

  /// Message shown when the language-code field rejects input (junk that matches no BCP-47 shape).
  ///
  /// In en, this message translates to:
  /// **'Not a valid language code'**
  String get filterLanguagesInvalidCode;

  /// Button adding the typed language code to the understood list. Deliberately lowercase in the current design; keep the casing the source uses.
  ///
  /// In en, this message translates to:
  /// **'add'**
  String get filterLanguagesAdd;

  /// Main reading tab on an immutable wiki article.
  ///
  /// In en, this message translates to:
  /// **'Article'**
  String get wikiArticleTab;

  /// Tab listing ordinary comments and replies about the selected immutable revision.
  ///
  /// In en, this message translates to:
  /// **'Debate'**
  String get wikiDebateTab;

  /// Tab for per-line attribution and originating revisions of an article.
  ///
  /// In en, this message translates to:
  /// **'Line authors'**
  String get wikiLineAuthorsTab;

  /// Empty debate shown before the reader has picked a revision.
  ///
  /// In en, this message translates to:
  /// **'Select a revision to read its debate.'**
  String get wikiSelectRevisionForDebate;

  /// Empty line-authors view shown before the reader has picked a revision.
  ///
  /// In en, this message translates to:
  /// **'Select a revision to inspect its line authors.'**
  String get wikiSelectRevisionForBlame;

  /// No description provided for @wikiDebateForRevision.
  ///
  /// In en, this message translates to:
  /// **'Ordinary comments and replies rooted at revision {revisionId}'**
  String wikiDebateForRevision(String revisionId);

  /// Fallback name for a commenter whose identity is not locally available.
  ///
  /// In en, this message translates to:
  /// **'Unknown author'**
  String get wikiUnknownAuthor;

  /// Success message after publishing a debate comment or reply.
  ///
  /// In en, this message translates to:
  /// **'Comment posted'**
  String get wikiCommentPosted;

  /// No description provided for @wikiCommentPostFailed.
  ///
  /// In en, this message translates to:
  /// **'Comment was not posted: {error}'**
  String wikiCommentPostFailed(String error);

  /// No description provided for @wikiDebateLoadFailed.
  ///
  /// In en, this message translates to:
  /// **'Could not load this revision\'\'s debate: {error}'**
  String wikiDebateLoadFailed(String error);

  /// Empty state inviting the first top-level comment on a revision.
  ///
  /// In en, this message translates to:
  /// **'No comments on this revision yet. Start the debate with a top-level comment.'**
  String get wikiDebateEmpty;

  /// No description provided for @wikiReplyingTo.
  ///
  /// In en, this message translates to:
  /// **'Replying to comment {commentId}'**
  String wikiReplyingTo(String commentId);

  /// Button that cancels replying to an existing debate comment.
  ///
  /// In en, this message translates to:
  /// **'Cancel reply'**
  String get wikiCancelReply;

  /// Placeholder for a new top-level debate comment.
  ///
  /// In en, this message translates to:
  /// **'Comment on this immutable revision…'**
  String get wikiDebateComposerHint;

  /// Placeholder for a reply to an existing debate comment.
  ///
  /// In en, this message translates to:
  /// **'Write a reply…'**
  String get wikiReplyComposerHint;

  /// No description provided for @wikiBlameForRevision.
  ///
  /// In en, this message translates to:
  /// **'Content and origin for every line in revision {revisionId}'**
  String wikiBlameForRevision(String revisionId);

  /// No description provided for @wikiBlameLoadFailed.
  ///
  /// In en, this message translates to:
  /// **'Could not load line authors: {error}'**
  String wikiBlameLoadFailed(String error);

  /// Warning that line attribution is incomplete because some source revisions are unavailable.
  ///
  /// In en, this message translates to:
  /// **'Local history is incomplete. Some lines may have an earlier origin that this node cannot resolve, so this is not complete attribution.'**
  String get wikiBlamePartialHistory;

  /// Message explaining that the backend returned no line attribution for this revision.
  ///
  /// In en, this message translates to:
  /// **'The backend returned no line attribution for this revision.'**
  String get wikiBlameEmpty;

  /// Fallback provenance label when the originating revision cannot be deduced locally.
  ///
  /// In en, this message translates to:
  /// **'Origin unknown from the locally available history.'**
  String get wikiBlameUnknownOrigin;

  /// No description provided for @wikiBlameAttribution.
  ///
  /// In en, this message translates to:
  /// **'{author} introduced this line in revision {revisionId}'**
  String wikiBlameAttribution(String author, String revisionId);

  /// Button comparing a line's originating revision with the currently displayed revision.
  ///
  /// In en, this message translates to:
  /// **'Compare with current'**
  String get wikiBlameCompareOrigin;

  /// Notice that the originating revision needed for a comparison is unavailable locally.
  ///
  /// In en, this message translates to:
  /// **'The origin revision is not available locally for comparison.'**
  String get wikiBlameOriginNotHeld;

  /// Label applied to a line when its text originated in the revision currently being viewed.
  ///
  /// In en, this message translates to:
  /// **'This line originated in the displayed revision.'**
  String get wikiBlameCurrentOrigin;

  /// No description provided for @wikiBlameOriginLabel.
  ///
  /// In en, this message translates to:
  /// **'Origin revision {revisionId}'**
  String wikiBlameOriginLabel(String revisionId);

  /// No description provided for @wikiBlameCurrentLabel.
  ///
  /// In en, this message translates to:
  /// **'Displayed revision {revisionId}'**
  String wikiBlameCurrentLabel(String revisionId);

  /// Heading clarifying that an endorsement applies only to the selected immutable revision.
  ///
  /// In en, this message translates to:
  /// **'Approval applies only to this immutable revision'**
  String get wikiExactRevisionApproval;

  /// Technical action endorsing the whole displayed revision, not the entire article lineage.
  ///
  /// In en, this message translates to:
  /// **'Endorse this revision'**
  String get wikiEndorseWholeRevision;

  /// Action opening the existing edit or fork flow to improve this revision.
  ///
  /// In en, this message translates to:
  /// **'Improve'**
  String get wikiImproveRevision;

  /// Loading state while the reader's persisted endorsement is fetched.
  ///
  /// In en, this message translates to:
  /// **'Loading your recorded verdict…'**
  String get wikiOwnVerdictLoading;

  /// No description provided for @wikiOwnVerdictLoadFailed.
  ///
  /// In en, this message translates to:
  /// **'Could not load your recorded verdict: {error}'**
  String wikiOwnVerdictLoadFailed(String error);

  /// Honest state saying that the reader has no recorded verdict and has not taken an endorsement action.
  ///
  /// In en, this message translates to:
  /// **'You have no recorded verdict on this immutable revision. Doing nothing records nothing.'**
  String get wikiOwnVerdictNone;

  /// No description provided for @wikiOwnWholeVerdict.
  ///
  /// In en, this message translates to:
  /// **'Your recorded whole-revision verdict: {verdict}'**
  String wikiOwnWholeVerdict(String verdict);

  /// No description provided for @wikiOwnRangeVerdict.
  ///
  /// In en, this message translates to:
  /// **'Your recorded verdict on lines {startLine}–{endLine}: {verdict}'**
  String wikiOwnRangeVerdict(String verdict, int startLine, int endLine);

  /// Dialog title asking for confirmation of endorsement of the exact selected passage.
  ///
  /// In en, this message translates to:
  /// **'Endorse this exact passage?'**
  String get wikiEndorseSelectedPassage;

  /// No description provided for @wikiEndorseLineScope.
  ///
  /// In en, this message translates to:
  /// **'Inclusive lines {startLine}–{endLine} in the immutable revision below'**
  String wikiEndorseLineScope(int startLine, int endLine);

  /// Confirmation button applying an endorsement to the selected line range.
  ///
  /// In en, this message translates to:
  /// **'Endorse selected lines'**
  String get wikiConfirmPassageEndorsement;

  /// Success message after a passage endorsement is submitted.
  ///
  /// In en, this message translates to:
  /// **'Passage endorsement submitted'**
  String get wikiPassageEndorsed;

  /// Error used when selected text cannot be mapped to valid revision line boundaries, so no endorsement is sent.
  ///
  /// In en, this message translates to:
  /// **'The selected text could not be mapped to lines in this immutable revision. No endorsement was sent.'**
  String get wikiSelectionUnavailable;

  /// Tooltip of the article-screen app-bar button that opens the revision DAG inspector.
  ///
  /// In en, this message translates to:
  /// **'Revision history'**
  String get wikiRevisionHistoryTooltip;

  /// Tooltip of the article-screen app-bar button that opens the article's local link graph.
  ///
  /// In en, this message translates to:
  /// **'Local graph'**
  String get wikiLocalGraphTooltip;

  /// Tooltip of the article-screen app-bar button that saves the article to the reader's library.
  ///
  /// In en, this message translates to:
  /// **'Save to library'**
  String get wikiSaveToLibraryTooltip;

  /// Snack-bar confirmation after saving an article to the library.
  ///
  /// In en, this message translates to:
  /// **'Saved to your library'**
  String get wikiSavedToLibrary;

  /// Snack-bar shown when saving an article to the library failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to save: {error}'**
  String wikiSaveFailed(String error);

  /// Tooltip of the article-screen app-bar button that opens the merge-request inbox for the article.
  ///
  /// In en, this message translates to:
  /// **'Merge requests'**
  String get wikiMergeRequestsTooltip;

  /// Tooltip of the article-screen app-bar button that opens the editor (a fork when the article is someone else's).
  ///
  /// In en, this message translates to:
  /// **'Edit article'**
  String get wikiEditArticleTooltip;

  /// Error state shown when the wiki article, discover list, or library list could not be loaded from the node.
  ///
  /// In en, this message translates to:
  /// **'Failed to load: {error}'**
  String wikiLoadFailed(String error);

  /// Author count in the article header's byline metadata line.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 author} other{{count} authors}}'**
  String wikiAuthorCount(int count);

  /// Revision count in the article header's byline metadata line.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 revision} other{{count} revisions}}'**
  String wikiRevisionCount(int count);

  /// Empty state of the article reader when no revision exists and no load error occurred.
  ///
  /// In en, this message translates to:
  /// **'No revisions yet. Be the first to write this article.'**
  String get wikiNoRevisionsYet;

  /// Empty state of the article reader shown instead when the node was unreachable.
  ///
  /// In en, this message translates to:
  /// **'Try again once the node is reachable.'**
  String get wikiTryAgainReachable;

  /// Label of the chip on the article stats row that opens the alternate-versions sheet (the reader's own current-view choice).
  ///
  /// In en, this message translates to:
  /// **'subjective view'**
  String get wikiSubjectiveView;

  /// Caption under the article stats row when no revision is being rendered.
  ///
  /// In en, this message translates to:
  /// **'no revision selected'**
  String get wikiNoRevisionSelected;

  /// Caption under the article stats row: current endorse/debunk counts for the rendered revision plus its short id.
  ///
  /// In en, this message translates to:
  /// **'endorsed by {endorseCount} · debunked by {debunkCount} · viewing revision {revisionId}'**
  String wikiEndorsedBy(int endorseCount, int debunkCount, String revisionId);

  /// Snack-bar shown when adopting another author's version as the reader's current view failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to switch version: {error}'**
  String wikiSwitchVersionFailed(String error);

  /// Snack-bar confirmation after adopting a version: names whose version is now rendered. The doubled apostrophe is ICU escaping for a literal single quote.
  ///
  /// In en, this message translates to:
  /// **'Now showing {author}\'\'s version'**
  String wikiNowShowingVersion(String author);

  /// Label of the primary side in the diff opened by the alternate-versions sheet's Compare action.
  ///
  /// In en, this message translates to:
  /// **'your current version'**
  String get wikiYourCurrentVersion;

  /// Selection toolbar command to endorse the currently selected passage rather than a whole revision.
  ///
  /// In en, this message translates to:
  /// **'endorse selected lines'**
  String get wikiSelectionMenuEndorse;

  /// Label of the text-selection context-menu button that opens the wiki editor on the selected passage: a fork with a merge proposal for someone else's article, a new revision for the reader's own.
  ///
  /// In en, this message translates to:
  /// **'Improve'**
  String get wikiSelectionMenuSuggestFix;

  /// Label of the endorse verdict button on the article stats row.
  ///
  /// In en, this message translates to:
  /// **'endorse'**
  String get wikiVerdictEndorse;

  /// Readable label for a legacy remote debunk verdict returned by viewerEndorsement; no reader action publishes debunk.
  ///
  /// In en, this message translates to:
  /// **'debunk'**
  String get wikiVerdictDebunk;

  /// Snack-bar confirmation after submitting an endorse verdict on a revision.
  ///
  /// In en, this message translates to:
  /// **'Revision endorsement submitted'**
  String get wikiRevisionEndorsed;

  /// Snack-bar confirmation after submitting a debunk verdict on a revision.
  ///
  /// In en, this message translates to:
  /// **'revision debunk'**
  String get wikiRevisionDebunked;

  /// Snack-bar shown when submitting an endorse/debunk verdict on a revision failed.
  ///
  /// In en, this message translates to:
  /// **'Failed: {error}'**
  String wikiVerdictFailed(String error);

  /// Error state of the d-tag search screen reached from a wikilink.
  ///
  /// In en, this message translates to:
  /// **'Search failed: {error}'**
  String wikiTagSearchFailed(String error);

  /// Empty state of the d-tag search screen: nothing cached locally for the wikilink's d-tag.
  ///
  /// In en, this message translates to:
  /// **'No local article for \"{dTag}\" yet.'**
  String wikiNoLocalArticleForTag(String dTag);

  /// Hint for the tags input field in the wiki editor's tag chips row.
  ///
  /// In en, this message translates to:
  /// **'Add tag'**
  String get wikiTagsHint;

  /// Empty state of the tag feed screen: no held article carries this topic tag.
  ///
  /// In en, this message translates to:
  /// **'No local articles tagged \"{tag}\" yet.'**
  String wikiTagFeedEmpty(String tag);

  /// Error state of the tag feed screen (the wiki.feed op failed).
  ///
  /// In en, this message translates to:
  /// **'Tag feed failed: {error}'**
  String wikiTagFeedFailed(String error);

  /// Byline prefix (with the possibly shortened pubkey) on a d-tag search result row.
  ///
  /// In en, this message translates to:
  /// **'by {name}'**
  String wikiByAuthor(String name);

  /// Title of the wiki article editor screen.
  ///
  /// In en, this message translates to:
  /// **'Edit article'**
  String get wikiEditArticleTitle;

  /// Snack-bar shown when a fork published fine but proposing it back to the original author failed (best-effort step).
  ///
  /// In en, this message translates to:
  /// **'Published, but the merge proposal failed: {error}'**
  String wikiProposalFailed(String error);

  /// Snack-bar shown when publishing an article edit or fork failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to publish: {error}'**
  String wikiPublishFailed(String error);

  /// Snack-bar opened by tapping the pending-versions chip in the editor: how many alternate versions the network holds for this article.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 pending version from your network} other{{count} pending versions from your network}}'**
  String wikiPendingVersionsFromNetwork(int count);

  /// Short count label inside the pending-versions chip in the editor's app bar.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 pending} other{{count} pending}}'**
  String wikiPendingCount(int count);

  /// Hint of the title input in the editor and of the new-article dialog's title field.
  ///
  /// In en, this message translates to:
  /// **'Article title'**
  String get wikiArticleTitleHint;

  /// Contributor count shown next to the title input in the editor (the pending alternate versions' authors).
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 contributor} other{{count} contributors}}'**
  String wikiContributorsCount(int count);

  /// Badge in the editor marking that the article was created from a specific post.
  ///
  /// In en, this message translates to:
  /// **'Bound to post: {postId}'**
  String wikiBoundToPost(String postId);

  /// Nickname shown on the preview of the post a new article was created from.
  ///
  /// In en, this message translates to:
  /// **'Source post'**
  String get wikiSourcePost;

  /// Checkbox in the fork editor: also send a merge request asking the original author to adopt the fork.
  ///
  /// In en, this message translates to:
  /// **'Also propose this as an update to the original author'**
  String get wikiAlsoProposeToAuthor;

  /// Checkbox in the fork editor when the fork came from a post (post-improve-flow ticket 04): attach the published fork as the viewer''s own context on that post. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Attach as my context on the post'**
  String get wikiAttachBackToPost;

  /// Same checkbox as wikiAttachBackToPost, with the replace wording the one-slot rule makes true when the viewer already attached a context to this post. Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Attach as my context on the post (replaces my previous one)'**
  String get wikiAttachBackToPostReplacing;

  /// Snack-bar after a post-bound fork published but the attach-back step failed - a named partial success, never an error implying the publish was lost (wikiProposalFailed''s shape). Note the ICU-escaped apostrophe ('' renders as one quote).
  ///
  /// In en, this message translates to:
  /// **'Published, but attaching it back to the post failed: {error}'**
  String wikiAttachBackFailed(String error);

  /// Label of the editor's Edit toggle chip.
  ///
  /// In en, this message translates to:
  /// **'Edit'**
  String get wikiEditMode;

  /// Label of the editor's Preview toggle chip.
  ///
  /// In en, this message translates to:
  /// **'Preview'**
  String get wikiPreviewMode;

  /// Tooltip of the editor toolbar's heading-level buttons (H1/H2/H3).
  ///
  /// In en, this message translates to:
  /// **'Heading {level}'**
  String wikiToolbarHeading(int level);

  /// Tooltip of the editor toolbar's bold button.
  ///
  /// In en, this message translates to:
  /// **'Bold'**
  String get wikiToolbarBold;

  /// Tooltip of the editor toolbar's italic button.
  ///
  /// In en, this message translates to:
  /// **'Italic'**
  String get wikiToolbarItalic;

  /// Tooltip of the editor toolbar's link button.
  ///
  /// In en, this message translates to:
  /// **'Link'**
  String get wikiToolbarLink;

  /// Tooltip of the editor toolbar's bullet-list button.
  ///
  /// In en, this message translates to:
  /// **'Bullet list'**
  String get wikiToolbarBulletList;

  /// Tooltip of the editor toolbar's blockquote button.
  ///
  /// In en, this message translates to:
  /// **'Blockquote'**
  String get wikiToolbarBlockquote;

  /// Tooltip of the editor toolbar's inline-code button.
  ///
  /// In en, this message translates to:
  /// **'Code'**
  String get wikiToolbarCode;

  /// Placeholder in the editor's preview pane when the markdown body is empty.
  ///
  /// In en, this message translates to:
  /// **'(no content yet)'**
  String get wikiPreviewEmpty;

  /// Hint of the editor's markdown body input; the # refers to markdown heading syntax, which is locale-independent.
  ///
  /// In en, this message translates to:
  /// **'Markdown content…\n\nTip: use # for sections'**
  String get wikiMarkdownHint;

  /// Submit-button label in the fork editor when the also-propose checkbox is on.
  ///
  /// In en, this message translates to:
  /// **'Publish & propose to author'**
  String get wikiPublishAndPropose;

  /// Submit-button label in the fork editor when the also-propose checkbox is off.
  ///
  /// In en, this message translates to:
  /// **'Publish fork'**
  String get wikiPublishFork;

  /// Submit-button label in the editor for a brand-new article.
  ///
  /// In en, this message translates to:
  /// **'Publish article'**
  String get wikiPublishArticle;

  /// Submit-button label in the editor for a plain edit of an existing article.
  ///
  /// In en, this message translates to:
  /// **'Save edit'**
  String get wikiSaveEdit;

  /// Title of the new-article dialog opened from the wiki home screen's + button.
  ///
  /// In en, this message translates to:
  /// **'New article'**
  String get wikiNewArticle;

  /// Confirm-button label of the new-article dialog.
  ///
  /// In en, this message translates to:
  /// **'Create'**
  String get wikiCreate;

  /// Title of the wiki home screen's app bar.
  ///
  /// In en, this message translates to:
  /// **'wiki'**
  String get wikiHomeTitle;

  /// Tab label on the wiki home screen for network-wide article discovery.
  ///
  /// In en, this message translates to:
  /// **'Discover'**
  String get wikiTabDiscover;

  /// Tab label on the wiki home screen for the reader's own articles.
  ///
  /// In en, this message translates to:
  /// **'My Articles'**
  String get wikiTabMyArticles;

  /// Tab label on the wiki home screen for articles explicitly saved to the library.
  ///
  /// In en, this message translates to:
  /// **'Saved'**
  String get wikiTabSaved;

  /// Hint of the discover tab's search bar.
  ///
  /// In en, this message translates to:
  /// **'Search articles'**
  String get wikiSearchArticlesHint;

  /// Empty state of the discover tab when trending returns nothing. The + button glyph is locale-independent.
  ///
  /// In en, this message translates to:
  /// **'No articles yet.\nPublish one with the + button.'**
  String get wikiDiscoverEmpty;

  /// Empty state of the My Articles library tab. The doubled apostrophe is ICU escaping for a literal single quote.
  ///
  /// In en, this message translates to:
  /// **'You haven\'\'t written any articles yet.'**
  String get wikiLibraryEmptyAuthored;

  /// Empty state of the Saved library tab.
  ///
  /// In en, this message translates to:
  /// **'Save an article to build your reading library.'**
  String get wikiLibraryEmptySaved;

  /// No description provided for @wikiRemoveFromLibraryFailed.
  ///
  /// In en, this message translates to:
  /// **'Failed to remove from library: {error}'**
  String wikiRemoveFromLibraryFailed(String error);

  /// Tooltip of the unsave button on a saved-library row.
  ///
  /// In en, this message translates to:
  /// **'Remove from library'**
  String get wikiRemoveFromLibrary;

  /// Label of the WoT accuracy readout on a discover-tab article card.
  ///
  /// In en, this message translates to:
  /// **'network accuracy'**
  String get wikiNetworkAccuracy;

  /// Shown for a score or agreement share that does not exist yet (never a fabricated 0). Used on article cards and in the revision DAG agreement line.
  ///
  /// In en, this message translates to:
  /// **'unrated'**
  String get wikiUnrated;

  /// Title of the revision DAG inspector: how many revisions exist for the article.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 revision for {dTag}} other{{count} revisions for {dTag}}}'**
  String wikiRevisionsFor(int count, String dTag);

  /// Error state of the revision DAG inspector.
  ///
  /// In en, this message translates to:
  /// **'Failed to load the revision graph: {error}'**
  String wikiDagLoadFailed(String error);

  /// Empty state of the revision DAG inspector.
  ///
  /// In en, this message translates to:
  /// **'No revisions yet.'**
  String get wikiNoRevisionsYetShort;

  /// Legend line on the revision DAG inspector explaining node coloring by WoT trust score.
  ///
  /// In en, this message translates to:
  /// **'● trust (green/amber/red)'**
  String get wikiDagLegendTrust;

  /// Legend line on the revision DAG inspector explaining node sizing by net endorsements.
  ///
  /// In en, this message translates to:
  /// **'Node size = net endorsements'**
  String get wikiDagLegendSize;

  /// Legend line on the revision DAG inspector explaining the red ring around high-disagreement revisions.
  ///
  /// In en, this message translates to:
  /// **'◯ red ring = debunked'**
  String get wikiDagLegendDebunked;

  /// Action in the revision DAG node sheet: open a diff against a picked revision.
  ///
  /// In en, this message translates to:
  /// **'Compare with any revision'**
  String get wikiCompareWithAnyRevision;

  /// Action in the revision DAG node sheet and the alternate-versions menu: adopt this version as the reader's current view.
  ///
  /// In en, this message translates to:
  /// **'Use this version'**
  String get wikiUseThisVersion;

  /// Action in the revision DAG node sheet and the alternate-versions menu: open the editor seeded with this revision.
  ///
  /// In en, this message translates to:
  /// **'Fork from here'**
  String get wikiForkFromHere;

  /// Diff-side label for the revision that is the reader's current selection, with its author's nickname.
  ///
  /// In en, this message translates to:
  /// **'{author} (current)'**
  String wikiCurrentLabel(String author);

  /// Agreement line in the revision picker: percent of verdicts that are endorsements, with the verdict count n.
  ///
  /// In en, this message translates to:
  /// **'agreement {percent}% (n {n})'**
  String wikiAgreement(int percent, int n);

  /// Trailing chip on the revision-picker row marking the reader's current selection.
  ///
  /// In en, this message translates to:
  /// **'current'**
  String get wikiCurrentTrailing;

  /// Label under a ghost node in the revision DAG: fetch the not-yet-known revision via the wantlist.
  ///
  /// In en, this message translates to:
  /// **'Fetch'**
  String get wikiFetchGhostNode;

  /// Title of the diff/cherry-pick screen.
  ///
  /// In en, this message translates to:
  /// **'Compare revisions'**
  String get wikiCompareRevisionsTitle;

  /// Count of divergent hunks shown in the diff screen's header.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 diff} other{{count} diffs}}'**
  String wikiDiffCount(int count);

  /// Submit-button label of the diff screen: return the assembled cherry-picked text to the caller.
  ///
  /// In en, this message translates to:
  /// **'Use this resolution'**
  String get wikiUseThisResolution;

  /// Choice chip on a diff hunk: keep the primary side's lines. The label names that side.
  ///
  /// In en, this message translates to:
  /// **'Keep {label}'**
  String wikiDiffKeepLabel(String label);

  /// Choice chip on a diff hunk: take the alternate side's lines. The label names that side.
  ///
  /// In en, this message translates to:
  /// **'Take {label}'**
  String wikiDiffTakeLabel(String label);

  /// Choice chip on a diff hunk: keep both sides' lines in order.
  ///
  /// In en, this message translates to:
  /// **'Keep both'**
  String get wikiDiffKeepBoth;

  /// Title of the per-article local link-graph screen.
  ///
  /// In en, this message translates to:
  /// **'Local graph'**
  String get wikiLocalGraphTitle;

  /// Empty state of the local link graph. The [[...]] is wikilink syntax, locale-independent.
  ///
  /// In en, this message translates to:
  /// **'No links yet - use [[Article Title]] in the body to connect articles.'**
  String get wikiGraphNoLinksYet;

  /// Title of the merge-requests screen.
  ///
  /// In en, this message translates to:
  /// **'Merge requests'**
  String get wikiMergeRequestsTitle;

  /// Tab label for merge requests other authors sent to this reader.
  ///
  /// In en, this message translates to:
  /// **'Incoming'**
  String get wikiMergeTabIncoming;

  /// Tab label for merge requests this reader sent to other authors.
  ///
  /// In en, this message translates to:
  /// **'Outgoing'**
  String get wikiMergeTabOutgoing;

  /// Empty state of the incoming merge-request list.
  ///
  /// In en, this message translates to:
  /// **'No one has proposed an update to this article yet.'**
  String get wikiMergeEmptyIncoming;

  /// Empty state of the outgoing merge-request list. The doubled apostrophe is ICU escaping for a literal single quote.
  ///
  /// In en, this message translates to:
  /// **'You haven\'\'t proposed any updates to this article.'**
  String get wikiMergeEmptyOutgoing;

  /// Card title of an incoming merge request, naming the proposer.
  ///
  /// In en, this message translates to:
  /// **'Proposed by {name}'**
  String wikiProposedBy(String name);

  /// Card title of an outgoing merge request, naming the target author.
  ///
  /// In en, this message translates to:
  /// **'Proposed to {name}'**
  String wikiProposedTo(String name);

  /// Snack-bar shown when accepting/rejecting a merge request failed.
  ///
  /// In en, this message translates to:
  /// **'Failed to respond: {error}'**
  String wikiRespondFailed(String error);

  /// Title of the merge-request detail screen.
  ///
  /// In en, this message translates to:
  /// **'Proposed update'**
  String get wikiProposedUpdateTitle;

  /// Label of the base side in the diff opened from a merge request.
  ///
  /// In en, this message translates to:
  /// **'original'**
  String get wikiMergeDiffOriginal;

  /// Label of the proposed side in the diff opened from a merge request.
  ///
  /// In en, this message translates to:
  /// **'proposed'**
  String get wikiMergeDiffProposed;

  /// Button on the merge-request detail screen opening the base-vs-proposed diff.
  ///
  /// In en, this message translates to:
  /// **'View diff (base vs. proposed)'**
  String get wikiMergeViewDiff;

  /// Reject-button label on the merge-request detail screen.
  ///
  /// In en, this message translates to:
  /// **'Reject'**
  String get wikiMergeReject;

  /// Accept-button label on the merge-request detail screen: record the verdict and publish the proposed content as the target author's own next revision.
  ///
  /// In en, this message translates to:
  /// **'Accept & adopt'**
  String get wikiMergeAcceptAndAdopt;

  /// Header of the backlinks panel on the article screen: how many other articles link here.
  ///
  /// In en, this message translates to:
  /// **'Linked from ({count})'**
  String wikiLinkedFrom(int count);

  /// Title of the alternate-versions sheet (the subjective-view picker).
  ///
  /// In en, this message translates to:
  /// **'Alternate Versions'**
  String get wikiAlternateVersionsTitle;

  /// Intro paragraph of the alternate-versions sheet explaining the multiverse model.
  ///
  /// In en, this message translates to:
  /// **'The network contains multiple subjective views of this article. Use a version to make it your primary, or fork it to write your own take.'**
  String get wikiAlternateVersionsIntro;

  /// Empty state of the alternate-versions sheet.
  ///
  /// In en, this message translates to:
  /// **'No alternate versions found'**
  String get wikiNoAlternateVersions;

  /// Timestamp caption on an alternate-version tile. The date is a pre-formatted d/m/y string.
  ///
  /// In en, this message translates to:
  /// **'Last updated: {date}'**
  String wikiLastUpdated(String date);

  /// Menu item on an alternate-version tile: open a diff against the reader's current version.
  ///
  /// In en, this message translates to:
  /// **'Compare with current'**
  String get wikiCompareWithCurrent;

  /// Left anchor label of the wiki block's 1-5 rating slider.
  ///
  /// In en, this message translates to:
  /// **'1 - Harmful'**
  String get wikiRatingScaleHarmful;

  /// Right anchor label of the wiki block's 1-5 rating slider.
  ///
  /// In en, this message translates to:
  /// **'5 - Excellent'**
  String get wikiRatingScaleExcellent;

  /// Header of the stale-notes card under the article prose: notes whose anchor quote no longer appears in the rendered revision.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{unanchored note (1)} other{unanchored notes ({count})}}'**
  String wikiUnanchoredNotes(int count);

  /// Label for the composer's language chip, followed by the current language name.
  ///
  /// In en, this message translates to:
  /// **'Language'**
  String get composerLanguageLabel;

  /// Composer chip (i18n ticket 10): adds a translation tab to the post being composed.
  ///
  /// In en, this message translates to:
  /// **'add translation'**
  String get composeAddTranslation;

  /// The composer language chip's explicit 'no language declared' state — emits no language tag on the post.
  ///
  /// In en, this message translates to:
  /// **'Not specified'**
  String get composerLanguageUnspecified;

  /// Screen-reader label for the language chip on a post card.
  ///
  /// In en, this message translates to:
  /// **'Written in {language}'**
  String postLanguageSemantics(String language);

  /// Screen-reader label for a post card's language chip when the language was recognized from the post content rather than declared by the author.
  ///
  /// In en, this message translates to:
  /// **'Detected language: {language}'**
  String postLanguageDetectedSemantics(String language);

  /// Tooltip on the post card's language affordance when a post declares none. An absent label is unspecified, never 'English'.
  ///
  /// In en, this message translates to:
  /// **'No language specified'**
  String get postLanguageNotSpecified;

  /// Semantic label on a post card's edition-switcher row, which lists the languages a multilingual post is held in.
  ///
  /// In en, this message translates to:
  /// **'Available languages'**
  String get postSwitchLanguage;

  /// Caption on a post card stating how many language editions a multilingual post has.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 edition} other{{count} editions}}'**
  String postEditionsCount(int count);

  /// Row in the post's overflow menu (own posts only): opens the composer prefilled with the post's text as a starting point for writing another language edition of it.
  ///
  /// In en, this message translates to:
  /// **'Translate this post'**
  String get postOptionsTranslate;

  /// Row in the post's overflow menu (own posts only): opens the composer prefilled with the post's text and language to publish a corrected edition of it.
  ///
  /// In en, this message translates to:
  /// **'Edit'**
  String get postOptionsEdit;

  /// Row in the post's overflow menu (own posts only, post-lifecycle ticket 02): permanently deletes the post — locally and, over the wire, a NIP-09 kind:5 asking relays to forget it.
  ///
  /// In en, this message translates to:
  /// **'Delete'**
  String get postOptionsDelete;

  /// Title of the own-post delete confirmation dialog (post-lifecycle ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Delete this post?'**
  String get postDeleteConfirmTitle;

  /// Body of the own-post delete confirmation dialog (post-lifecycle ticket 02).
  ///
  /// In en, this message translates to:
  /// **'This removes the post and the comments it holds from your device, and asks relays to forget it. This cannot be undone.'**
  String get postDeleteConfirmBody;

  /// The destructive confirm button in the own-post delete dialog (post-lifecycle ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Delete'**
  String get postDeleteConfirmAction;

  /// Snackbar after the own-post delete was applied locally (post-lifecycle ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Post deleted'**
  String get postDeleted;

  /// Snackbar when the own-post delete was rejected by the engine (post-lifecycle ticket 02).
  ///
  /// In en, this message translates to:
  /// **'Could not delete the post'**
  String get postDeleteFailed;

  /// Own-row action in the Improve sheet that detaches the viewer's wiki article from the post, without deleting either one.
  ///
  /// In en, this message translates to:
  /// **'Remove my attachment'**
  String get postDetachContext;

  /// Title of the confirmation dialog before removing only the viewer's wiki-to-post attachment.
  ///
  /// In en, this message translates to:
  /// **'Remove my attachment?'**
  String get postDetachContextConfirmTitle;

  /// Scope and best-effort deletion explanation in the own-attachment removal confirmation.
  ///
  /// In en, this message translates to:
  /// **'This removes only your connection between this post and the article. The post, the article, and other people\'\'s attachments remain. Relays that receive the deletion request may remove their copies too.'**
  String get postDetachContextConfirmBody;

  /// Destructive confirmation action for removing only the viewer's attachment.
  ///
  /// In en, this message translates to:
  /// **'Remove my attachment'**
  String get postDetachContextConfirmAction;

  /// Success feedback after local own-attachment removal and successful deletion-request publication.
  ///
  /// In en, this message translates to:
  /// **'Your attachment was removed and its deletion request was published.'**
  String get postDetachContextPublished;

  /// Honest feedback after local own-attachment removal when publishing the deletion request failed.
  ///
  /// In en, this message translates to:
  /// **'Your attachment was removed on this device, but the deletion request was not published.'**
  String get postDetachContextLocalOnly;

  /// Error feedback when the engine rejects the own-attachment removal command.
  ///
  /// In en, this message translates to:
  /// **'Could not remove your attachment'**
  String get postDetachContextFailed;

  /// Feedback when a stale attachment disappeared or was replaced between display and removal; local deletion affected no stored row.
  ///
  /// In en, this message translates to:
  /// **'No older attachment was removed. The displayed context has been refreshed.'**
  String get postDetachContextNotDetached;

  /// Heading of the [[ autocomplete overlay in the wiki editor: locally-held articles matching the typed label.
  ///
  /// In en, this message translates to:
  /// **'Link to an article'**
  String get wikiAutocompleteHeading;

  /// The [[ autocomplete overlay when the search found no local articles.
  ///
  /// In en, this message translates to:
  /// **'No local articles match — keep typing, or close the brackets for a title link.'**
  String get wikiAutocompleteEmpty;

  /// The chip on a check with a middling tally in this viewer's graph (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'noted'**
  String get checkTierPlain;

  /// The chip on a check this viewer's trust graph does not support (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'low support'**
  String get checkTierHidden;

  /// The question above the agree/disagree buttons on a fact check (fact-checks tickets 06/09).
  ///
  /// In en, this message translates to:
  /// **'Is this a valid check of this post?'**
  String get checkVoteQuestion;

  /// The agree button on a fact check: the check is valid (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Valid'**
  String get checkVoteValid;

  /// The disagree button on a fact check: the check is invalid (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Invalid'**
  String get checkVoteInvalid;

  /// Confirmation shown after the reader voted a fact check valid (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Your verdict was recorded — valid check'**
  String get checkVoteRecordedValid;

  /// Confirmation shown after the reader voted a fact check invalid (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Your verdict was recorded — invalid check'**
  String get checkVoteRecordedInvalid;

  /// The author's feedback line on their own check's detail sheet (subjective-logic ticket 10): supporters whose co-rating history with the author is mostly disagreement backed this check anyway. Shown to the author only; the disagreement habit is display flavor, never a vote weight.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{One person who usually disagrees with you backs this check} other{{count} people who usually disagree with you back this check}}'**
  String checkDissentersApproving(int count);

  /// Snackbar when the check vote was rejected by the engine (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Could not record your verdict: {error}'**
  String checkVoteFailed(String error);

  /// The changed-since-last-read badge on the article reader (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'This article changed since you last read it'**
  String get wikiChangedSinceRead;

  /// The action on the changed-since-last-read badge, opening the diff against the revision last read (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'See changes'**
  String get wikiChangedSinceReadAction;

  /// The diff screen's label for the revision the reader last read (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'what you last read'**
  String get wikiLastReadLabel;

  /// Caption on the article reader when the viewer-trust resolution picked the revision via an endorser the reader trusts (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'current revision by trusted endorsement'**
  String get wikiResolveBasisTrusted;

  /// Caption on the article reader when the resolution fell back to the globally most-endorsed revision (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'current revision by strongest endorsement'**
  String get wikiResolveBasisGlobal;

  /// Caption on the article reader when the resolution fell back to the newest revision, nobody having endorsed anything (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'current revision is the newest'**
  String get wikiResolveBasisNewest;

  /// Caption and comparison entry on the article reader when the trusted sources support different revisions (fact-checks ticket 10).
  ///
  /// In en, this message translates to:
  /// **'Sources you trust disagree between these two revisions'**
  String get wikiResolveBasisContested;

  /// Tooltip of the article reader's mute button, opening the two-switch sheet (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Mute this article'**
  String get wikiMuteTooltip;

  /// Title of the article's mute sheet (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Article settings'**
  String get wikiMuteTitle;

  /// The revision-notification mute switch in the article's mute sheet (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Mute revision notifications'**
  String get wikiMuteRevisions;

  /// The hide-attachments switch in the article's mute sheet (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Hide attachments of this article on posts'**
  String get wikiMuteHideAttachments;

  /// Snackbar when a mute switch write was rejected by the engine (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'Could not save the setting: {error}'**
  String wikiMuteFailed(String error);

  /// The resolutions line in the DAG screen's legend (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'check badge: your current; count below a node: readers honoring it'**
  String get wikiDagLegendResolutions;

  /// The node action sheet's line for how many readers honor the revision (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{honored by 1 reader} other{honored by {count} readers}}'**
  String wikiDagHonoredBy(num count);

  /// The compact count under a DAG node: how many readers honor that revision (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 honors} other{{count} honor}}'**
  String wikiDagHonoredByCount(num count);

  /// Title of a wiki.revised notification row: a foreign revision of an article this reader has stake in (fact-checks ticket 09).
  ///
  /// In en, this message translates to:
  /// **'an article you follow was revised'**
  String get notificationsWikiRevised;

  /// Title of a content.requestReady notification row, profile kind: an on-demand RequestProfile ask (the 'ask network' button on an empty profile) has turned up new posts (relays-as-trackers ticket 21).
  ///
  /// In en, this message translates to:
  /// **'the profile you asked for is ready'**
  String get notificationsProfileReady;

  /// Title of a content.requestReady notification row, replies kind: an on-demand RequestReplies ask (the 'ask network' button on an exhausted thread) has turned up new replies (relays-as-trackers ticket 21).
  ///
  /// In en, this message translates to:
  /// **'new replies are ready'**
  String get notificationsRepliesReady;

  /// Title of a content.requestReady notification for newly held posts matching an explicit author Shelf request.
  ///
  /// In en, this message translates to:
  /// **'new Shelf posts are ready'**
  String get notificationsShelfReady;

  /// Exact query correlation label on a content.requestReady notification row.
  ///
  /// In en, this message translates to:
  /// **'Request {queryId}'**
  String notificationsReadyQuery(String queryId);

  /// Title of a search.wantAnswered notification row: a peer's first Have answered one of the reader's standing search wants (the search-answer notification, 2026-12-09). The query text names the ask the want carried.
  ///
  /// In en, this message translates to:
  /// **'Someone is answering: {query}'**
  String notificationsSearchAnswered(String query);

  /// Title of a search.wantAnswered notification row whose payload carried no query text (a tag-shaped want has no query). The row still carries the answering peer as its preview.
  ///
  /// In en, this message translates to:
  /// **'Someone is answering your search'**
  String get notificationsSearchAnsweredGeneric;

  /// Caption under the post card's inline rating compass. The panel has no submit button - releasing the drag IS the submission - so the panel says so, or the grid reads as a decoration with a dot on it.
  ///
  /// In en, this message translates to:
  /// **'Drag the dot to where this post sits for you, then release to submit.'**
  String get compassDragHint;

  /// Visible person-node label: this device directly follows the person.
  ///
  /// In en, this message translates to:
  /// **'Following'**
  String get networkMapFollowing;

  /// Visible person-node label: this device does not directly follow this rated or trusted person.
  ///
  /// In en, this message translates to:
  /// **'Not followed'**
  String get networkMapNotFollowed;

  /// Visible person-node label naming the direct follow(s) whose stored follow list leads to this second-hop person.
  ///
  /// In en, this message translates to:
  /// **'Via {people}'**
  String networkMapFollowedVia(Object people);

  /// Legend row for an edge that represents a stored person-to-person follow.
  ///
  /// In en, this message translates to:
  /// **'A real direct or second-hop follow'**
  String get networkMapLegendFollowEdgeRow;

  /// Tooltip of the info icon in the network map's app bar, opening the legend sheet.
  ///
  /// In en, this message translates to:
  /// **'What the marks mean'**
  String get networkMapLegendTooltip;

  /// Title of the network map's legend sheet.
  ///
  /// In en, this message translates to:
  /// **'Map legend'**
  String get networkMapLegendTitle;

  /// Legend row next to the accent self node.
  ///
  /// In en, this message translates to:
  /// **'You — this node'**
  String get networkMapLegendYouRow;

  /// Legend row next to a trust-tinted person node.
  ///
  /// In en, this message translates to:
  /// **'A person you hold trust about; the tint deepens with it'**
  String get networkMapLegendTrustedRow;

  /// Legend row next to the outward-arrow badge on a person node.
  ///
  /// In en, this message translates to:
  /// **'You follow them'**
  String get networkMapLegendFollowRow;

  /// Legend row next to the inward-arrow badge on a person node.
  ///
  /// In en, this message translates to:
  /// **'They follow you'**
  String get networkMapLegendFollowerRow;

  /// Legend row next to the amber edge sample, a relay someone advertises as their inbox.
  ///
  /// In en, this message translates to:
  /// **'Inbox relay — they read from it'**
  String get networkMapLegendInboxRow;

  /// Legend row next to the accent-dim edge sample, a relay someone advertises as their outbox.
  ///
  /// In en, this message translates to:
  /// **'Outbox relay — they write to it'**
  String get networkMapLegendOutboxRow;

  /// Legend row next to the ghosted relay sample.
  ///
  /// In en, this message translates to:
  /// **'A relay of yours, switched off'**
  String get networkMapLegendDisabledRow;

  /// Caption under one axis of the trust radar: how many public peers' trust reports back that axis's average. Rendered inside a canvas painter, so it is passed in as text. The key retains its legacy name.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} peer} other{{count} peers}}'**
  String radarAxisFriendCount(int count);

  /// Tooltip of the overflow (kebab) icon on another user's profile, opening the sheet with the rare consequential actions: mute/unmute and report.
  ///
  /// In en, this message translates to:
  /// **'Author actions'**
  String get profileAuthorActionsTooltip;

  /// Legend word beside the solid polygon on the trust radar: the network's fused trust, the same figure the axes print.
  ///
  /// In en, this message translates to:
  /// **'your network'**
  String get radarLegendNetworkTrust;

  /// Legend word beside the dashed quiet polygon on the trust radar: the viewer's own average quality ratings under each tag, the other input the chart shows.
  ///
  /// In en, this message translates to:
  /// **'your ratings'**
  String get radarLegendOwnQuality;

  /// The count printed beside a tag in the expertise cloud: how many of this viewer's own ratings fall under that tag — i.e. the number the chip's size ranks by, now also stated. Kept short enough to sit on a chip; the chip's accessibility label carries the same figure in a full sentence.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{{count} rated} other{{count} rated}}'**
  String profileTagChipCount(int count);

  /// Tooltip on the close icon of the open tag's chip in the feed rail. Names the destination, not an unfollow - the chip is a location, not a subscription.
  ///
  /// In en, this message translates to:
  /// **'Back to Home'**
  String get feedRailLeaveTag;

  /// Overline above the tag name in the app bar while a tag's slice is open. The tag itself renders on the line below, so this names the kind of view, not a specific tag.
  ///
  /// In en, this message translates to:
  /// **'Reading tag'**
  String get feedTagSliceReading;

  /// Heading of an empty tag slice's network-ask card: the local read found nothing, and the card offers the bounded network check.
  ///
  /// In en, this message translates to:
  /// **'No posts under #{tag} yet'**
  String tagAskTitle(String tag);

  /// Progress line for an empty tag's network ask: how many relays the plan can check and the first relay leg it starts from.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{Checking 1 relay via {relay}} other{Checking {count} relays via {relay}}}'**
  String tagAskRelayPlan(int count, String relay);

  /// Button that publishes the tag-range want after consent.
  ///
  /// In en, this message translates to:
  /// **'Ask the network for #{tag}'**
  String tagAskAction(String tag);

  /// State after the tag want was accepted locally; it does not claim any peer answered.
  ///
  /// In en, this message translates to:
  /// **'Ask sent; waiting for peers'**
  String get tagAskSent;

  /// Bounded no-result state after the tag ask settled without an arrival.
  ///
  /// In en, this message translates to:
  /// **'Nothing new arrived from the network yet'**
  String get tagAskNoResult;

  /// Heading of an empty feed slice's live status card: the slice is not dead, it is waiting on relay reads.
  ///
  /// In en, this message translates to:
  /// **'Gathering posts'**
  String get feedGatheringTitle;

  /// Live relay-plan line on an empty feed slice: how many connected relays the read can use.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{Asking 1 relay} other{Asking {count} relays}}'**
  String feedGatheringRelays(int count);

  /// Live relay-plan line before any seed has pooled; it does not claim a read succeeded.
  ///
  /// In en, this message translates to:
  /// **'Connecting to relay seeds…'**
  String get feedGatheringConnecting;

  /// Heading of the discovery slice's people recommendation card.
  ///
  /// In en, this message translates to:
  /// **'People you might follow'**
  String get peopleRecommendTitle;

  /// Reason line for a recommended person: how many people the reader follows also follow this candidate.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 mutual connection} other{{count} mutual connections}}'**
  String peopleRecommendMutuals(int count);

  /// Reason line for a recommended person: the shared tags the candidate is active in.
  ///
  /// In en, this message translates to:
  /// **'posts in {tags}'**
  String peopleRecommendTags(String tags);

  /// Reason line for a recommended person: how many of the viewer's own vouches also vouch this candidate.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 vouch} other{{count} vouches}}'**
  String peopleRecommendVouches(int count);

  /// Trust-context line on a search people row: how many of the viewer's own vouches also vouch this person.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 vouch} other{{count} vouches}}'**
  String personSearchVouches(int count);

  /// Trust-context line on a search people row: how many people from the viewer's network follow this person.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 in your network} other{{count} in your network}}'**
  String personSearchMutuals(int count);

  /// The under-tagged nudge's text: the draft has fewer than two tags, tag suggestions would help discovery.
  ///
  /// In en, this message translates to:
  /// **'Tags help the network find this post.'**
  String get composeSuggestTagsPrompt;

  /// The under-tagged nudge's button: runs the tag suggester against the draft immediately.
  ///
  /// In en, this message translates to:
  /// **'Suggest new tags?'**
  String get composeSuggestTagsAction;

  /// The tag repair sheet's entry point that runs the content-based tag suggester against the post and offers the ranked tags as attachable community candidates.
  ///
  /// In en, this message translates to:
  /// **'Suggest tags from the post'**
  String get tagRepairSuggestFromContent;

  /// Tooltip of the add-tag button at the end of the feed's tag rail; opens the tag browser.
  ///
  /// In en, this message translates to:
  /// **'Add a tag to follow'**
  String get feedAddTagTooltip;

  /// Subscriptions sheet: shown under the Aggregates header when no aggregate exists. The tags section has its own hint; without this one the header stood over an empty stretch and read as a broken section.
  ///
  /// In en, this message translates to:
  /// **'None yet. An aggregate groups several tags so you can follow them together.'**
  String get subscriptionsAggregatesEmptyHint;

  /// Semantics/tooltip of the accent dot on a subscription row. Phrased as change, not as a post count: the held-post census cannot tell new posts from deleted ones, so the dot claims only that something moved.
  ///
  /// In en, this message translates to:
  /// **'Something new here since you last looked'**
  String get subscriptionsNewDot;

  /// Headline of the article reader's error state. The raw engine error renders under it as a secondary caption, and Retry sits under that - the screen must offer a way out, not just name the failure.
  ///
  /// In en, this message translates to:
  /// **'The article could not be loaded.'**
  String get wikiArticleLoadFailed;

  /// Overline of the synthetic activity card interleaved into the feed (feed tailoring): names the card as an active-tag notice, never a post.
  ///
  /// In en, this message translates to:
  /// **'Active tag'**
  String get feedActivityCardOverline;

  /// Count line of the feed's activity card: how many recent posts carrying the tag this device holds. Scoped to the local view on purpose - a node has no global trending truth. ICU plural because Czech needs one/few/many/other.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 recent post in your network} other{{count} recent posts in your network}}'**
  String feedActivityCardCount(int count);

  /// Accessibility label of the feed's activity card: tag, recent held-post count, and what tapping does. The card's Join button announces itself separately.
  ///
  /// In en, this message translates to:
  /// **'#{tag}: {count, plural, =1{1 recent post} other{{count} recent posts}} in your network. Opens the tag.'**
  String feedActivityCardSemanticLabel(String tag, int count);

  /// Title of the first-run interest picker sheet (feed tailoring).
  ///
  /// In en, this message translates to:
  /// **'What do you care about?'**
  String get interestPickerTitle;

  /// Body of the first-run interest picker: selections become pins, one editable subscription list, no second mechanism.
  ///
  /// In en, this message translates to:
  /// **'Pick a few tags to shape your Home feed. You can change them anytime - the list is yours to edit.'**
  String get interestPickerBody;

  /// Dismisses the first-run interest picker without pinning anything.
  ///
  /// In en, this message translates to:
  /// **'Skip'**
  String get interestPickerSkip;

  /// Confirm button of the first-run interest picker; pins every selected tag. Disabled when nothing is selected, so the zero case never renders.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{Follow 1 tag} other{Follow {count} tags}}'**
  String interestPickerSave(int count);

  /// Title of the pointer card in the Home empty state that opens the first-run interest picker.
  ///
  /// In en, this message translates to:
  /// **'Shape your feed'**
  String get feedInterestPickerCardTitle;

  /// Body of the pointer card in the Home empty state that opens the first-run interest picker.
  ///
  /// In en, this message translates to:
  /// **'Pick tags you care about and your Home feed gathers them for you.'**
  String get feedInterestPickerCardBody;

  /// Button of the pointer card in the Home empty state that opens the first-run interest picker.
  ///
  /// In en, this message translates to:
  /// **'Pick interests'**
  String get feedInterestPickerCardAction;

  /// Empty state of the Home slice (feed tailoring): subscribed-tag union with nothing in it yet.
  ///
  /// In en, this message translates to:
  /// **'Nothing here yet. Posts from tags you follow will gather here.'**
  String get feedEmptyHome;

  /// Body of the in-feed subscribe suggestion prompt (feed tailoring): a visited-but-unpinned tag. Keep the # inside the message; the placeholder is the bare tag name.
  ///
  /// In en, this message translates to:
  /// **'You keep coming back to #{tag}. Add it to Home?'**
  String feedTuningSubscribeBody(String tag);

  /// Body of the in-feed show-less prompt (feed tailoring): a tag the user rated low. The copy must be honest about the mechanism - ordering only, never visibility. Keep the # inside the message.
  ///
  /// In en, this message translates to:
  /// **'You have rated several posts tagged #{tag} low. Rank it lower in Home? Nothing gets hidden.'**
  String feedTuningLessBody(String tag);

  /// Affirmative button of the in-feed subscribe suggestion: pins the tag (the one editable subscription list).
  ///
  /// In en, this message translates to:
  /// **'Add to Home'**
  String get feedTuningAddToHome;

  /// Affirmative button of the in-feed show-less prompt: decays the tag's interest weight. Ordering only.
  ///
  /// In en, this message translates to:
  /// **'Show less'**
  String get feedTuningShowLess;

  /// Dismissal button of every in-feed tuning prompt.
  ///
  /// In en, this message translates to:
  /// **'Not now'**
  String get feedTuningNotNow;

  /// Header of the trending (recent-window) section at the top of the tag browser (feed tailoring).
  ///
  /// In en, this message translates to:
  /// **'Active now'**
  String get tagBrowserActiveNowHeader;

  /// Subtitle of the trending section in the tag browser: honestly scopes the counts to the local view, never a global trending claim.
  ///
  /// In en, this message translates to:
  /// **'Recent posts among what this device holds'**
  String get tagBrowserActiveNowSubtitle;

  /// Header of the all-time census section in the tag browser, demoted below the trending section (feed tailoring).
  ///
  /// In en, this message translates to:
  /// **'Most posts'**
  String get tagBrowserMostPostsHeader;

  /// Row in the tag browser that reopens the interest picker sheet; the standing door after first run.
  ///
  /// In en, this message translates to:
  /// **'Pick interests'**
  String get tagBrowserPickInterests;

  /// Title of the blocking screen shown when the engine library loaded but hy_init returned a nonzero status (user-testing ticket 01). The one display-size line on that screen.
  ///
  /// In en, this message translates to:
  /// **'Hyphae could not start'**
  String get engineFailedTitle;

  /// Explanation for the engine boot stage named store: sqlstore.NewStore could not open the database. Says what to change, because the user can.
  ///
  /// In en, this message translates to:
  /// **'The data this node keeps on this device could not be opened. That is usually a storage folder that is full, read-only, or already holding another hyphae window.'**
  String get engineFailedStore;

  /// Explanation for the engine boot stage named identity. The second sentence is a promise the backend keeps: a failed identityFor writes nothing, so this must not imply a lost key.
  ///
  /// In en, this message translates to:
  /// **'hyphae could not read the key it signs as you, and it did not create a new one. Nothing was published, and the key you already have is untouched.'**
  String get engineFailedIdentity;

  /// Explanation for the engine boot stage named engine (v3engine.New refused). Nothing here is for the user to fix, so the screen points at reporting rather than at advice.
  ///
  /// In en, this message translates to:
  /// **'The node did not finish setting itself up. That looks like a bug in this build; the details below are exactly what a report needs.'**
  String get engineFailedEngine;

  /// Fallback when hy_last_error_json named no stage, including a loaded library that predates the symbol. Guessing a cause is not allowed here.
  ///
  /// In en, this message translates to:
  /// **'The engine stopped before it finished starting and gave no reason. In a build straight from a developer this is usually an engine library older than the app; rebuilding it makes room for the real reason here.'**
  String get engineFailedUnknown;

  /// Sits under the explanation on the boot-failure screen. A user weighing a retry against a reinstall needs this said out loud; InitEngine deletes nothing, so it is a promise the code keeps.
  ///
  /// In en, this message translates to:
  /// **'Trying again never deletes your data or your key.'**
  String get engineFailedNonDestructive;

  /// Primary action on the boot-failure screen. It re-runs the whole boot (bootstrapApp), so the label must stay a promise the button keeps.
  ///
  /// In en, this message translates to:
  /// **'Try again'**
  String get engineFailedRetry;

  /// The same button's label while a re-boot is in flight; the button is disabled then, so the label carries the state.
  ///
  /// In en, this message translates to:
  /// **'Starting again'**
  String get engineFailedRetrying;

  /// Secondary action on the boot-failure screen; puts the engine's verbatim message on the clipboard.
  ///
  /// In en, this message translates to:
  /// **'Copy details'**
  String get engineFailedCopy;

  /// Overline on the box holding the engine's untranslated message on the boot-failure screen.
  ///
  /// In en, this message translates to:
  /// **'Technical details'**
  String get engineFailedDetails;

  /// Below the actions on the boot-failure screen, native tiers only (kIsWeb false).
  ///
  /// In en, this message translates to:
  /// **'If it keeps failing, close the app and open it again.'**
  String get engineFailedRestartHint;

  /// The same hint on the browser tier, where a reload is what actually restarts the worker and the wasm module.
  ///
  /// In en, this message translates to:
  /// **'If it keeps failing, reload this page.'**
  String get engineFailedReloadHint;

  /// Title of the account gate's create state, shown when a boot with no credentials was refused with no-account.
  ///
  /// In en, this message translates to:
  /// **'Create your account'**
  String get accountGateCreateTitle;

  /// Body of the create state. It carries the two facts a cold device has to learn before it types anything: the key does not leave this device, and there is no reset. Both are promises the backend keeps (ADR 0037), so the sentence must not be softened afterwards.
  ///
  /// In en, this message translates to:
  /// **'This device has no Hyphae account yet. Your key will live here and nowhere else, and the passphrase below is what locks it. Choose one you will still know next year, because nobody can reset it for you.'**
  String get accountGateCreateBody;

  /// Label of the sealing passphrase field. Deliberately not password: what is being locked is a key on this device, which the surrounding copy says out loud.
  ///
  /// In en, this message translates to:
  /// **'Passphrase'**
  String get accountGatePassphraseLabel;

  /// Second field on the create state, which exists only because a mistyped sealing passphrase leaves the account unreadable.
  ///
  /// In en, this message translates to:
  /// **'Repeat passphrase'**
  String get accountGatePassphraseConfirmLabel;

  /// Helper text under the create state's first field, stating the length rule the engine also enforces (sealedkey.MinPasswordLength). The count is a placeholder so the sentence cannot drift from the constant.
  ///
  /// In en, this message translates to:
  /// **'{min} characters or more. It locks the key on this device; it is not a name, an email, or a passphrase you use anywhere else.'**
  String accountGatePassphraseRule(int min);

  /// Primary action of the create state. It generates the key and boots the node with it, so the label names the account rather than the passphrase.
  ///
  /// In en, this message translates to:
  /// **'Create account'**
  String get accountGateActionCreate;

  /// Link from the create state to the restore form, and the legacy state's action when the browser holds no old key.
  ///
  /// In en, this message translates to:
  /// **'I have a recovery phrase instead'**
  String get accountGateActionHavePhrase;

  /// Link back from the restore form, offered only on a device with no account, where the engine would honour it.
  ///
  /// In en, this message translates to:
  /// **'Create a new account instead'**
  String get accountGateActionCreateInstead;

  /// Link from the create state to the import form. The reader holds the encrypted account key this app's own save offers (a NIP-49 ncryptsec), which has no words in it, so the recovery-phrase link cannot be the only way back in.
  ///
  /// In en, this message translates to:
  /// **'I have an encrypted backup instead'**
  String get accountGateActionHaveBackup;

  /// Title of the import form: a pasted encrypted key becomes this device's account. Not called 'restore', because there are no words involved and the account that arrives has no phrase.
  ///
  /// In en, this message translates to:
  /// **'Open an encrypted backup'**
  String get accountGateImportTitle;

  /// Body of the import form. The last sentence is the consequence of the format, stated at the moment it is still avoidable: a NIP-49 export carries a private key and no seed, so an account adopted this way can never reveal words (identity.reveal refuses) and cannot be rotated (ADR 0042 derives a successor from the seed). Whoever needs those restores by words instead.
  ///
  /// In en, this message translates to:
  /// **'Paste the encrypted account key you saved, with the password you chose for it. That key becomes this device\'\'s account, sealed under a passphrase you choose here. A backup holds the key and none of its words, so after this the device cannot show you a recovery phrase.'**
  String get accountGateImportBody;

  /// Label of the import form's blob field. Named for what the reader was offered at save time, not for the format: they were never shown the word ncryptsec before this field's helper text.
  ///
  /// In en, this message translates to:
  /// **'Encrypted account key'**
  String get accountGateBackupLabel;

  /// Helper text of the import form's blob field: the shape to paste, and the reassurance that the downloaded file holds nothing more than this.
  ///
  /// In en, this message translates to:
  /// **'The text you saved, from ncryptsec1 to the end. The contents of the saved file are the same text.'**
  String get accountGateBackupHelper;

  /// Label of the import form's second field. The same phrase the save screen used for the same secret, so the reader recognises it as the thing they chose once, not as a second passphrase to invent.
  ///
  /// In en, this message translates to:
  /// **'Password for the backup'**
  String get accountGateBackupPasswordLabel;

  /// Helper text under the backup password field. ADR 0040's two secrets have to stay two in the UI as well: conflating them makes every saved backup go silently stale at the next passphrase change.
  ///
  /// In en, this message translates to:
  /// **'The password chosen when the backup was made. It is not the passphrase below, which locks this device and can be changed later.'**
  String get accountGateBackupPasswordRule;

  /// Primary action of the import form. It adopts a key and seals it here, so it names what is opened rather than what is typed.
  ///
  /// In en, this message translates to:
  /// **'Open the backup'**
  String get accountGateActionImport;

  /// Shown when the import form is submitted with an empty or clearly-not-a-backup blob. Checked before the boot because an empty field would be sent as an ordinary unlock, and the screen that follows would ask for a passphrase instead of the key it was never given.
  ///
  /// In en, this message translates to:
  /// **'Paste the encrypted key first. It starts with ncryptsec1.'**
  String get accountGateErrorBackupMissing;

  /// Shown when the import form is submitted with no backup password. NIP-49 permits an empty password and this app does not, so the sentence says what is missing rather than reporting a wrong one, and it arrives before a scrypt derivation is spent finding the same thing out.
  ///
  /// In en, this message translates to:
  /// **'Type the password for the backup. Without it the key cannot be opened.'**
  String get accountGateErrorBackupPasswordMissing;

  /// The engine's wrong-export-password refusal. Deliberately not the unlock screen's wrong-passphrase sentence: two different secrets open two different things, and a reader who is told they mistyped the device passphrase will go back to the wrong box.
  ///
  /// In en, this message translates to:
  /// **'That password does not open the backup. Nothing was changed; try again.'**
  String get accountGateErrorWrongExportPassword;

  /// The engine's corrupt-key refusal when it came from the import form: the pasted backup is malformed, not the key stored on this device. The gate's ordinary corrupt-key sentence talks about a stored key, which would send the reader looking at the wrong thing entirely.
  ///
  /// In en, this message translates to:
  /// **'That backup cannot be read. Check that the whole key is pasted, from ncryptsec1 to the end.'**
  String get accountGateErrorBackupUnreadable;

  /// Title of the unlock state, shown when the key is on this device and sealed.
  ///
  /// In en, this message translates to:
  /// **'Unlock your account'**
  String get accountGateUnlockTitle;

  /// Body of the unlock state. It says why the field is not a formality: nothing on the server side could recover this.
  ///
  /// In en, this message translates to:
  /// **'Your key is on this device, sealed. Type the passphrase that opens it. The app cannot read it back, and nobody can hand you a new one.'**
  String get accountGateUnlockBody;

  /// Primary action of the unlock state.
  ///
  /// In en, this message translates to:
  /// **'Unlock'**
  String get accountGateActionUnlock;

  /// Caption under the unlock action: a wrong passphrase is not locked out by design and has no support path, so the screen has to say what the actual way out is. The recovery half matters: a wrong guess is permanent only for the phraseless.
  ///
  /// In en, this message translates to:
  /// **'If the passphrase is gone, the key is gone. A recovery phrase is the way back, on a device you set up with it.'**
  String get accountGateNoRecovery;

  /// Title of the restore form.
  ///
  /// In en, this message translates to:
  /// **'Restore from a recovery phrase'**
  String get accountGateRestoreTitle;

  /// Body of the restore form. The sealing passphrase and the recovery phrase are two different things and this sentence is where a reader learns the difference.
  ///
  /// In en, this message translates to:
  /// **'Type the words in the order you wrote them, then choose a passphrase to seal the key with on this device.'**
  String get accountGateRestoreBody;

  /// Label of the BIP-39 word field on the restore form.
  ///
  /// In en, this message translates to:
  /// **'Recovery phrase'**
  String get accountGateRecoveryPhraseLabel;

  /// Helper text under the word field. It states the shape without pretending to check it; the engine answers bad-mnemonic if the words are not BIP-39.
  ///
  /// In en, this message translates to:
  /// **'Usually 12 words, sometimes 24, separated by spaces and in the original order.'**
  String get accountGateRecoveryPhraseHelper;

  /// Primary action of the restore form.
  ///
  /// In en, this message translates to:
  /// **'Restore account'**
  String get accountGateActionRestore;

  /// Title of the legacy state, shown when the engine found a plaintext key written before accounts were sealed and refused rather than orphan it.
  ///
  /// In en, this message translates to:
  /// **'This browser holds an older key'**
  String get accountGateLegacyTitle;

  /// Body of the legacy state. It names what was found and says plainly that the old copy is not read, rather than letting the reader believe the account is lost.
  ///
  /// In en, this message translates to:
  /// **'Before accounts were sealed, this app kept the key in the browser in plain text. That copy cannot be used as it is. Restore the account from its recovery phrase and seal it with a passphrase of your own.'**
  String get accountGateLegacyBody;

  /// Legacy state's action when the browser really does still hold a plaintext key: it fills the words into the restore form instead of asking somebody to remember them.
  ///
  /// In en, this message translates to:
  /// **'Use the phrase this browser holds'**
  String get accountGateActionUseStoredKey;

  /// The engine's wrong-passphrase refusal, shown under the field. The second sentence is load bearing: a sealed key makes people fear what a wrong guess might have done, and the answer is nothing.
  ///
  /// In en, this message translates to:
  /// **'That passphrase does not open this key. Nothing was changed; try again.'**
  String get accountGateErrorWrongPassphrase;

  /// Shown for a passphrase under the minimum length, both when the form checks locally and when the engine answers weak-passphrase.
  ///
  /// In en, this message translates to:
  /// **'Use at least {min} characters.'**
  String accountGateErrorWeakPassphrase(int min);

  /// The engine's bad-mnemonic refusal, shown under the word field.
  ///
  /// In en, this message translates to:
  /// **'Those words are not a recovery phrase. Check the spelling and the order.'**
  String get accountGateErrorBadMnemonic;

  /// Shown when a create or a restore was attempted onto a device that already holds an account. It names the action that will work rather than only refusing.
  ///
  /// In en, this message translates to:
  /// **'This device already has an account. Unlock it instead.'**
  String get accountGateErrorAccountExists;

  /// The corrupt-key refusal: the envelope is there and does not parse. The way out is a restore, which is exactly what the sentence offers.
  ///
  /// In en, this message translates to:
  /// **'The key stored here cannot be read. Restoring from your recovery phrase can replace it.'**
  String get accountGateErrorCorruptKey;

  /// The storage refusal. It is the browser tier's most likely failure (private mode, blocked storage) and the reader is the only one who can fix it.
  ///
  /// In en, this message translates to:
  /// **'The browser refused to store the key. Check that this site is allowed to keep data, then try again.'**
  String get accountGateErrorStorage;

  /// Local check on the create state, before any boot is paid for.
  ///
  /// In en, this message translates to:
  /// **'The two passphrases do not match.'**
  String get accountGateErrorPassphrasesDiffer;

  /// The primary action's label while a boot runs. A boot now includes an Argon2id derivation, so the wait is real and the button should say what it is doing.
  ///
  /// In en, this message translates to:
  /// **'Working'**
  String get accountGateWorking;

  /// Tooltip on the field's visibility toggle.
  ///
  /// In en, this message translates to:
  /// **'Show passphrase'**
  String get accountGateShowPassphrase;

  /// Tooltip on the field's visibility toggle while the text is shown.
  ///
  /// In en, this message translates to:
  /// **'Hide passphrase'**
  String get accountGateHidePassphrase;

  /// Title of the account picker''s list, which the locked gate opens on when the device holds at least one account (multi-account ticket 04).
  ///
  /// In en, this message translates to:
  /// **'This device\'\'s accounts'**
  String get accountGatePickerTitle;

  /// Body of the picker list. True with one row and with many: the choice is always which one opens, and the unchosen ones are always still sealed.
  ///
  /// In en, this message translates to:
  /// **'Every account this device holds is listed here. Tap one to open it; the rest stay sealed.'**
  String get accountGatePickerBody;

  /// The custody sentence under a marker slot's picker row (NIP-07). A list titled this device's accounts must never silently claim a key the device does not hold (multi-account ticket 01, decision 4).
  ///
  /// In en, this message translates to:
  /// **'Signed by your browser extension; this device holds no key.'**
  String get accountGatePickerExtensionNote;

  /// The picker list's last row, which opens the create/restore/import forms. The everyday verb is opening an account the device already holds; adding is behind this row (multi-account ticket 01, decision 3).
  ///
  /// In en, this message translates to:
  /// **'Add an account'**
  String get accountGateAddAccount;

  /// The add-account row's subtitle: the three ways an account can arrive, so the row promises nothing the forms behind it cannot do.
  ///
  /// In en, this message translates to:
  /// **'a new key, a recovery phrase, or an encrypted backup'**
  String get accountGateAddAccountHint;

  /// Back link from a slot's passphrase form (and from the add flows) to the account list, when the device holds accounts to choose between.
  ///
  /// In en, this message translates to:
  /// **'All accounts'**
  String get accountGateBackToAccounts;

  /// Title of the create form when reached from the account picker, where the device already holds at least one account. The plain create title claims a cold device, which would be a lie here.
  ///
  /// In en, this message translates to:
  /// **'Add another account'**
  String get accountGateCreateAnotherTitle;

  /// Body of the create form in the picker context: the addition changes nothing for the accounts the device already holds, which is the sentence somebody pausing to check actually needs.
  ///
  /// In en, this message translates to:
  /// **'This account gets its own key, sealed under the passphrase below. The other accounts on this device stay exactly as they are.'**
  String get accountGateCreateAnotherBody;

  /// Fourth way in, on the create form beside the recovery-phrase and backup links (auth-login ticket 03). First person like its two neighbours, and it is the only one of the three that boots rather than opens another form: the key is behind window.nostr, so nothing is typed. Offered only when the browser reports a NIP-07 provider. This is the sentence the owner's report asked for - the extension holds an account, it is not a second login layered over one.
  ///
  /// In en, this message translates to:
  /// **'I sign with my browser extension instead'**
  String get accountGateActionSignWithExtension;

  /// The picker's row for the extension-held account, worded as a peer of "Add an account" because it is one account among the rows (auth-login ticket 01's decision 3 keeps adding at the end of the list). Shown only when a provider is present and no marker slot names that account yet; the note under it is accountGatePickerExtensionNote, the app's one custody sentence for this.
  ///
  /// In en, this message translates to:
  /// **'Add the account in your browser extension'**
  String get accountGateExtensionRow;

  /// Shown where a form error would show, when the extension's key was asked for and the boot opened nothing. Both true shapes fit in it: the reader refused the extension's own connect prompt, or the provider is present but silent. It never claims the extension is absent (the row is not offered then) and never blames the reader, and it is the only sentence this failure can produce - the refusal arrives before the engine exists, so the Go side has no reason for it and no state of the device changed. Without it the tap is invisible, which is the complaint this app already had about log out.
  ///
  /// In en, this message translates to:
  /// **'Your browser extension did not answer, so nothing opened. Allow the connection in the extension and try again.'**
  String get accountGateErrorExtensionRefused;

  /// The picker's row that seeds and opens the one-tap demo account (demo-account ticket 04). Shown only when this tier can seed (the native library exports the symbol) and no demo slot exists yet; once seeded, the demo appears as its own account row and this row is gone. Worded as an offer, not an account name, because that is what it is: an invitation to look around.
  ///
  /// In en, this message translates to:
  /// **'Try the demo'**
  String get accountGateDemoRow;

  /// The demo row's subtitle: what the demo account contains, and the boundary sentence that says it is separate from the reader's own accounts. Both halves matter - the first says what the tap buys, the second is what somebody pausing to check actually wants to know before pressing a verb called demo next to their real accounts.
  ///
  /// In en, this message translates to:
  /// **'A scripted account for looking around: posts with checks, labels, reposts, and a trust-ordered feed. Nothing of yours is touched.'**
  String get accountGateDemoOpenNote;

  /// The demo row's note line while the seed runs, replacing the subtitle for the duration: the seed boots real engines over a scripted cast, which is genuinely seconds of work, and the row is the one thing happening.
  ///
  /// In en, this message translates to:
  /// **'Preparing the demo account. This can take a moment.'**
  String get accountGateDemoSeeding;

  /// Shown where a form error would show, when the seed was asked for and answered with a failure. The second sentence is the boundary from accountGateDemoOpenNote, repeated here because a failed tap next to the reader's own accounts is exactly when the question is asked.
  ///
  /// In en, this message translates to:
  /// **'The demo account could not be prepared. None of your accounts were touched; try again in a moment.'**
  String get accountGateDemoFailed;

  /// Title of the confirm dialog opened by long-pressing the demo slot's row in the picker. The reset deletes the demo's data on this device and seeds a fresh scripted copy.
  ///
  /// In en, this message translates to:
  /// **'Reset the demo account?'**
  String get accountGateDemoResetTitle;

  /// The confirm dialog's body: names what is deleted (only the demo's data) and repeats the boundary sentence, because a confirm that says reset without saying of what is how the wrong thing gets deleted.
  ///
  /// In en, this message translates to:
  /// **'This deletes the demo account\'\'s data on this device and prepares a fresh scripted copy. Your own accounts are not touched.'**
  String get accountGateDemoResetBody;

  /// The confirm dialog's destructive button. Red like every destructive confirm in the app (the doctrine's rule that the trigger and the confirm both wear the harm color).
  ///
  /// In en, this message translates to:
  /// **'Reset'**
  String get accountGateDemoResetAction;

  /// The consent row under a passphrase field (ADR 0044). Unticked always, on every state and every load - ADR 0040's rule that a consent this wide is never pre-ticked and never automatic, in the form the web tier needs. First person like the passphrase fields it belongs to, because the reader is deciding what this browser may do with their secret. Offered only where the tier can keep anything, so it never appears on the native tiers.
  ///
  /// In en, this message translates to:
  /// **'Keep me signed in on this browser'**
  String get accountGateKeepSignedIn;

  /// The cost of the box above it, said in the same breath (ADR 0044). The wrapped passphrase and the key that opens it live in the same browser, so the property bought is convenience against a stranger at this machine, not security - the ADR refuses to call it secure, and a label that only said stay signed in would imply the stronger thing in the one sentence anybody reads. The second sentence is the way back, which is what makes ticking it safe to try: log out revokes the saved sign-ins, so the next load asks.
  ///
  /// In en, this message translates to:
  /// **'Anyone using this browser could then open this account without asking you. Logging out ends that.'**
  String get accountGateKeepSignedInNote;

  /// The one-shot sentence when this load discarded a saved sign-in it could not unwrap (ADR 0044): storage restored from another browser, an eviction that took the key and left the ciphertext, a passphrase the account no longer opens. It is a gate-side sentence rather than a boot reason for the reason auth-login ticket 03 gave for the extension one - no state of the device changed, and AccountReasons mirrors backend/pkg/v3/account. Worded as needing the passphrase rather than asking for it in this box, because the sentence can appear above the account list as well as above a field. The second sentence is the point of the whole message: a passphrase demanded of somebody who never typed one, with no explanation, reads as an account that is gone.
  ///
  /// In en, this message translates to:
  /// **'This browser could not open the sign-in it had saved, so it needs the passphrase again. Nothing about your account has changed.'**
  String get accountGateErrorResumeFailed;

  /// Title of the screen that shows the account's recovery phrase, both for the one-time visit after a create and for the account sheet's row.
  ///
  /// In en, this message translates to:
  /// **'Your recovery phrase'**
  String get recoveryTitle;

  /// Body of the recovery-phrase screen. Both halves are load bearing and both are true of the backend: the words sign, and there is no reset path. It sits above the words, not under them, so the reader meets the sentence before the secret. The sentence about writing them down used to end here and now sits under the paper option it describes (ticket 02), because paper stopped being the only way off this screen and this sentence is not about any of the others.
  ///
  /// In en, this message translates to:
  /// **'These words are your account. Anyone who reads them can post as you, and if you lose them nobody can send them back.'**
  String get recoveryBody;

  /// Heading of the paper option. Plain because it is the option that survives a dead password manager, a lost phone and a forgotten vault password, which is worth a word instead of a euphemism.
  ///
  /// In en, this message translates to:
  /// **'On paper'**
  String get recoveryPaperHeading;

  /// The instruction that used to close recoveryBody, moved to sit with the option it describes rather than above the secret. Unchanged words, new address.
  ///
  /// In en, this message translates to:
  /// **'Write them down somewhere that is not this device.'**
  String get recoveryPaperBody;

  /// Heading over the vault and download options. Says what the artifact is for rather than calling it a secure backup: the app cannot promise the place it is being filed under is secure, and an overclaim here is what a person quotes back at you when it turns out not to be.
  ///
  /// In en, this message translates to:
  /// **'Or keep a copy you can paste back'**
  String get recoveryKeepHeading;

  /// Files the encrypted account key in this device's vault. Names the object, not the destination, because the destination is the sentence underneath it and the two are different on every tier.
  ///
  /// In en, this message translates to:
  /// **'Save the account key'**
  String get recoverySaveKeyAction;

  /// The browser tier's answer to a vault it cannot have: the same encrypted file, arriving through the page's own save path.
  ///
  /// In en, this message translates to:
  /// **'Download the backup file'**
  String get recoveryDownloadKeyAction;

  /// For the tier with neither a vault nor a download: the ciphertext goes on the clipboard and the person puts it wherever they keep secrets. Offered as the last option, and captioned as one.
  ///
  /// In en, this message translates to:
  /// **'Copy the encrypted key'**
  String get recoveryCopyKeyAction;

  /// Title of the prompt that collects the NIP-49 export password. Indefinite article on purpose: this is a password being made here, not the one being typed at every startup.
  ///
  /// In en, this message translates to:
  /// **'A password for this backup'**
  String get recoveryKeyPromptTitle;

  /// The informed-consent sentence ticket 02 makes non-negotiable, in one string: a compromised store of this artifact means somebody posts as you and there is no revocation. It also carries the one thing a person can get wrong at this field, which is typing the startup passphrase they have just been typing; ADR 0040 keeps those two secrets apart because sealing is re-seated by identity.changePassword and a backup sealed under it would rot without announcing itself.
  ///
  /// In en, this message translates to:
  /// **'This is the account key itself, encrypted. Whoever has it and this password can post as you, from anywhere, and nobody can undo it afterwards: not this app, not the people whose trust you carry. Do not use the passphrase you type to open this app. The backup stays valid when that one changes, and a shared password would go quietly stale on you. Hyfae cannot send this password back.'**
  String get recoveryKeyPromptBody;

  /// Label of the export password field. Never 'passphrase', which is this app's word for the startup secret and the one thing this field must not be confused with.
  ///
  /// In en, this message translates to:
  /// **'Password for the backup'**
  String get recoveryKeyPasswordField;

  /// The submit action of both prompts. 'Keep' rather than 'Save' because on the tier with no vault this button ends with the artifact on a clipboard, and the one thing the screen must not do is use the same verb for a thing it filed and a thing it handed over.
  ///
  /// In en, this message translates to:
  /// **'Keep it'**
  String get recoveryPromptAction;

  /// The confirmation field of both prompts. A backup whose password was mistyped is indistinguishable from a lost one, and nothing downstream can check it, so the check happens here or not at all.
  ///
  /// In en, this message translates to:
  /// **'Type it again'**
  String get recoveryPromptRepeatField;

  /// The only outcome this screen may call saved, and it is used only after the write was read back and compared. Says where rather than that it is safe, because the vault is unlocked whenever the session is.
  ///
  /// In en, this message translates to:
  /// **'Kept in this device\'\'s vault.'**
  String get recoveryVaultKept;

  /// The vault said no. The second sentence is the point: a refused write that is not named is how a person ends up believing they hold a backup they do not.
  ///
  /// In en, this message translates to:
  /// **'This device\'\'s vault would not take it. Nothing was saved.'**
  String get recoveryVaultRefused;

  /// The write went in and the confirmation read failed, which is a third state and not a variant of either other one. Rounded toward the pessimistic side deliberately: the cost of a person saving a second copy is one more tap.
  ///
  /// In en, this message translates to:
  /// **'The vault did not confirm that it kept that. Assume nothing was saved.'**
  String get recoveryVaultUnconfirmed;

  /// After a download hand-off. 'should ask' and 'look for it' because the page knows the save was started and nothing about whether it finished; claiming the file is kept would be the same lie the vault read-back exists to prevent.
  ///
  /// In en, this message translates to:
  /// **'Your browser should ask where to put the file. Look for it before you close this screen.'**
  String get recoveryKeyDownloaded;

  /// After a clipboard copy of the ciphertext. The last clause is not fussiness: recoveryClipboardNote has already told this reader that anything which can read the clipboard can see what is on it, and the same now applies to the backup they just put there.
  ///
  /// In en, this message translates to:
  /// **'The encrypted key is on the clipboard. Paste it wherever you keep secrets, then copy something else over it.'**
  String get recoveryKeyCopied;

  /// Generic line for an export the engine refused for a reason this screen has no sentence of its own for. The mapped reasons (a weak password, a key that will not derive) arrive with their own words from the shared account-form table instead.
  ///
  /// In en, this message translates to:
  /// **'The account key could not be made, and nothing was saved.'**
  String get recoveryKeyFailed;

  /// The second prompt, deliberately its own button and not half of the first: a screen offering both secrets in one go is how somebody files the startup passphrase as if it were the backup, and finds out the difference on the day the device does not boot.
  ///
  /// In en, this message translates to:
  /// **'Save the startup passphrase'**
  String get recoverySavePassphraseAction;

  /// Title of the second prompt. Names it by what it does, since 'passphrase' alone now means two different things on this screen.
  ///
  /// In en, this message translates to:
  /// **'The passphrase that opens this app'**
  String get recoveryPassphrasePromptTitle;

  /// Body of the second prompt. Two admissions in it, both true and both load bearing: the artifact is device-scoped (the key it unlocks lives here), and nothing verifies it, because the app holds no copy to check a typed one against. The second is why the field is asked for twice and why the vault read-back is not described as checking the passphrase.
  ///
  /// In en, this message translates to:
  /// **'This one unlocks the key that is already on this device. It is worth nothing on another one, so it is not a backup of your account. Type it exactly as you type it when the app asks for it. Hyfae never keeps it, so it cannot check that this is the right one.'**
  String get recoveryPassphrasePromptBody;

  /// Label of the second prompt's field. Phrased as a description of an act the reader performs, because that is the only way to tell this secret apart from the one above it.
  ///
  /// In en, this message translates to:
  /// **'The passphrase you type at startup'**
  String get recoveryPassphraseField;

  /// Caption that appears once a vault write has refused (no libsecret, a headless session, a keyring that will not take a new item). It is not shown up front, because knowing whether the Secret Service is answering is a fact about a write and not about a render, and a screen that guessed wrong would have withheld the button for nothing. What it must always do is name what is still possible.
  ///
  /// In en, this message translates to:
  /// **'This device has no vault this app can write to. The paper copy is the way left, or paste the encrypted key yourself wherever you keep secrets.'**
  String get recoveryVaultUnavailable;

  /// The browser tier's share of the refused-write rule: a save that never started is reported as never started, with the same 'nothing was saved' half-sentence the vault refusal carries, because that half is the one a person acts on.
  ///
  /// In en, this message translates to:
  /// **'The browser would not start the download. Nothing was saved.'**
  String get recoveryDownloadRefused;

  /// The name the entry carries in the user's OWN keyring UI, where it sits among entries from other programs and is found again in a year. Names the program, what is stored, and which account, so two accounts on one machine are two readable lines rather than a mystery. {account} is the short npub form.
  ///
  /// In en, this message translates to:
  /// **'Hyfae account key {account}'**
  String recoveryVaultKeyLabel(String account);

  /// The second entry's name in the user's keyring UI. 'startup' is load bearing: the two entries a person can file here differ in what losing them costs, and the labels are the only place they are still distinguishable after the screen is closed.
  ///
  /// In en, this message translates to:
  /// **'Hyfae startup passphrase {account}'**
  String recoveryVaultPassphraseLabel(String account);

  /// The browser tier's third way to keep the account key (ADR 0040 amendment): the NIP-49 export is written into a passkey's largeBlob, held by the platform's own credential store - iCloud Keychain, Google Password Manager, Windows Hello. 'a passkey' rather than 'your passkey' because the platform may ask which one to create; the prompt that follows is the platform's, not this app's wording.
  ///
  /// In en, this message translates to:
  /// **'Save the account key to a passkey'**
  String get recoveryPasskeySaveAction;

  /// Confirmation after the authenticator reported the blob written. Two facts, both load-bearing: the platform's own store holds it (so this browser's storage being cleared does not touch it), and it is recoverable wherever the passkey syncs - which is what makes the sentence a recovery promise rather than a save receipt.
  ///
  /// In en, this message translates to:
  /// **'Kept in a passkey. It travels with that passkey\'\'s own backup, and opens on any device the passkey does.'**
  String get recoveryPasskeyKept;

  /// The ceremony was possible and did not land: the reader dismissed the platform's prompt, or the authenticator refused the write. Names what happened rather than blaming, and states the consequence plainly - nothing was kept - because a refusal that reads as a save is the worst sentence this screen can produce.
  ///
  /// In en, this message translates to:
  /// **'The passkey prompt was closed without saving. Nothing was kept.'**
  String get recoveryPasskeyRefused;

  /// The import form's convenience row, offered where the browser can read the passkey vault back: one tap runs the platform's credential prompt and fills the encrypted-key field with the stored ncryptsec. Worded as using a held backup rather than 'restoring from a passkey' because nothing is restored yet - the field is filled, the password and passphrase below still have to be typed, and the boot only follows the submit button.
  ///
  /// In en, this message translates to:
  /// **'Use the backup this browser\'\'s passkey holds'**
  String get accountGateBackupFromPasskey;

  /// Puts the words on the clipboard. Offered because writing 24 words down on a phone is genuinely harder than copying them; the caption underneath is what says why copying is not the same as keeping.
  ///
  /// In en, this message translates to:
  /// **'Copy phrase'**
  String get recoveryCopy;

  /// The acknowledgement the one-time screen waits for (ticket 05: show once, require an explicit save). First person and present perfect because it is the reader's own statement, not the app's.
  ///
  /// In en, this message translates to:
  /// **'I have it saved'**
  String get recoveryConfirm;

  /// Caption under the phrase. The screen offers a copy button, so it also says what a clipboard is; pretending otherwise would be the app talking people out of their own key one tab at a time.
  ///
  /// In en, this message translates to:
  /// **'Copying them for right now is fine. A clipboard is not a place to keep these: the next thing you copy takes their place, and anything that reads the clipboard can see them.'**
  String get recoveryClipboardNote;

  /// Browser-tier warning when IndexedDB refused the new envelope (private mode, blocked storage). It names the consequence the reader can still act on rather than the storage failure, because the engine's report of that failure reaches the log, not them.
  ///
  /// In en, this message translates to:
  /// **'This browser sealed the key and then would not keep it. This account exists only in this tab, so save the words above before you close it, and do not clear this site\'\'s data.'**
  String get recoveryNotPersisted;

  /// Title of the one-time name step after a create. A question, not a command: the account already exists and works, so the tone is asking rather than instructing.
  ///
  /// In en, this message translates to:
  /// **'What should people call you?'**
  String get accountNameTitle;

  /// Body of the name step. Says the three things a person needs before giving a new key a public name: that publishing is public, that it is not permanent, and what people see instead if they skip - a npub, not nothing.
  ///
  /// In en, this message translates to:
  /// **'A name makes you easier to find than a long key. Publishing it is public, changeable later in Settings, and optional: until you set one, people see you as your npub.'**
  String get accountNameBody;

  /// The name step''s primary action. ''Publish'' and not ''save'': the kind-0 profile event leaves this device, and the button is where that is said rather than discovered later.
  ///
  /// In en, this message translates to:
  /// **'Publish name'**
  String get accountNameActionSave;

  /// Leaves the name unset and continues. Offered as a control, not only in prose, because the step is optional and the app must make the skip visible on the button rather than hiding it behind a back gesture.
  ///
  /// In en, this message translates to:
  /// **'Skip for now'**
  String get accountNameActionSkip;

  /// Title of the account screen, and the label of the row that opens it.
  ///
  /// In en, this message translates to:
  /// **'Account'**
  String get accountTitle;

  /// Placeholder while identity.state is in flight. Phrased as what is happening because the wait is an engine round trip, and a spinner with no sentence next it invites a second tap.
  ///
  /// In en, this message translates to:
  /// **'Asking this node about its key'**
  String get accountLoading;

  /// Error state of the account screen. The engine's line is shown beneath it verbatim, so this sentence's only job is saying what the line is a message about.
  ///
  /// In en, this message translates to:
  /// **'This node would not describe its own key.'**
  String get accountStateFailed;

  /// Label above the account's own public key, the one thing on this screen that is meant to be shared.
  ///
  /// In en, this message translates to:
  /// **'Your npub'**
  String get accountNpubLabel;

  /// Custody sentence for a local key. It is the sentence that makes the change-passphrase form below it mean something.
  ///
  /// In en, this message translates to:
  /// **'The key lives on this device, sealed behind your passphrase.'**
  String get accountCustodyLocal;

  /// Custody sentence for the extension identity, which replaces both rows that would fail on it (reveal, change passphrase). Naming what is absent is the point: a screen that simply hides two rows reads as a bug.
  ///
  /// In en, this message translates to:
  /// **'Your browser extension signs for you. This device holds no key, so there is no passphrase here to change and no words here to write down.'**
  String get accountCustodyExtension;

  /// Row that opens the recovery phrase. Shown only when identity.state says revealable, so the row and the op cannot disagree.
  ///
  /// In en, this message translates to:
  /// **'Recovery phrase'**
  String get accountRecoveryRow;

  /// Subtitle of the recovery-phrase row. It says what the words are for rather than calling them a backup, because the sheet is the place a person decides whether to look at a secret.
  ///
  /// In en, this message translates to:
  /// **'Show the words that would rebuild this account somewhere else.'**
  String get accountRecoveryRowBody;

  /// Heading of the re-seal form on the account screen.
  ///
  /// In en, this message translates to:
  /// **'Change passphrase'**
  String get accountChangeTitle;

  /// Explains the two fears the form answers: that a new passphrase means a new identity (it does not, handleChangePassword says so in its own doc), and that a mistyped current one might damage the key (a refusal leaves the old envelope byte for byte).
  ///
  /// In en, this message translates to:
  /// **'This re-seals the key on this device. Your account stays the same, and a wrong current passphrase changes nothing.'**
  String get accountChangeBody;

  /// First field of the re-seal form. Asked for even though the app is already open, because the module verifies it instead of trusting an unlocked process.
  ///
  /// In en, this message translates to:
  /// **'Current passphrase'**
  String get accountChangeCurrentLabel;

  /// Second field of the re-seal form.
  ///
  /// In en, this message translates to:
  /// **'New passphrase'**
  String get accountChangeNewLabel;

  /// Third field, which exists for the same reason it exists at create time: a mistyped new passphrase is an account that will not open tomorrow.
  ///
  /// In en, this message translates to:
  /// **'Repeat new passphrase'**
  String get accountChangeRepeatLabel;

  /// Primary action of the re-seal form. Worded as the action on the fields above rather than repeating the section heading above it.
  ///
  /// In en, this message translates to:
  /// **'Save new passphrase'**
  String get accountChangeAction;

  /// Confirmation after a successful re-seal. Stated as the fact that is now true rather than as thanks, because the browser tier has one more step (storing the envelope) that a bare thank-you would hide.
  ///
  /// In en, this message translates to:
  /// **'The key is sealed with the new passphrase.'**
  String get accountChangeDone;

  /// Fallback for a refusal whose reason this app has no sentence for. Says only that nothing happened, which is all that is known.
  ///
  /// In en, this message translates to:
  /// **'The passphrase was not changed.'**
  String get accountChangeFailed;

  /// Closes the account (hy_shutdown plus a credential-less re-boot). The same label is the confirm dialog's action, so the button and the consequence use one word.
  ///
  /// In en, this message translates to:
  /// **'Log out'**
  String get accountLogOutRow;

  /// Title of the log-out confirm. A question, because the dialog's answer is the reader's decision, not a status.
  ///
  /// In en, this message translates to:
  /// **'Log out of this account?'**
  String get accountLogOutConfirmTitle;

  /// The log-out confirm. Its centre of gravity is what log out does NOT do: a reader weighing a log out against a device they may not get back is weighing whether this deletes the account, and it does not. The closing clause names no passphrase on purpose (auth-login ticket 01): an account held by the browser extension has none, and it reaches this dialog through the same row as one that does.
  ///
  /// In en, this message translates to:
  /// **'The node stops and the app goes back to the unlock screen. Your key stays on this device, sealed. Nothing is deleted, and you unlock it again the same way you do now.'**
  String get accountLogOutConfirmBody;

  /// The log-out action's label while it runs, with the button disabled; a shutdown is a real stop (the worker and the wasm module go with it), not an instant flag.
  ///
  /// In en, this message translates to:
  /// **'Closing the node'**
  String get accountLoggingOut;

  /// Destructive local-account deletion action on the picker and Account screen.
  ///
  /// In en, this message translates to:
  /// **'Delete account'**
  String get accountDeleteRow;

  /// Confirmation title for local-only account deletion.
  ///
  /// In en, this message translates to:
  /// **'Delete account from this device?'**
  String get accountDeleteConfirmTitle;

  /// Destructive confirmation naming exactly what is removed locally and what is not changed on the network or in an extension.
  ///
  /// In en, this message translates to:
  /// **'{account} will be removed from this device. Its sealed key, local database, cached media, and saved sign-in will be deleted. Published events and any key held by a browser extension are not changed. Without a recovery phrase or backup, the account cannot be restored here.'**
  String accountDeleteConfirmBody(String account);

  /// Disabled action label while local account deletion is running.
  ///
  /// In en, this message translates to:
  /// **'Deleting account…'**
  String get accountDeleteWorking;

  /// Retryable storage failure shown when the deletion operation does not complete; it does not claim that partial artifacts are impossible.
  ///
  /// In en, this message translates to:
  /// **'Account deletion did not complete. Check storage access and try again.'**
  String get accountDeleteFailed;

  /// Shown below a thread when moderation hid one or more replies, so an empty or shorter thread is not mistaken for a loading failure.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 reply is hidden by your moderation filters} other{{count} replies are hidden by your moderation filters}}'**
  String threadHiddenReplies(int count);

  /// Row on the account screen naming the pre-ticket-05 plaintext key that is still on the device. Reported until it is gone, which is the reader's call and never this build's.
  ///
  /// In en, this message translates to:
  /// **'This browser still holds an unsealed key'**
  String get accountLegacyRow;

  /// Says who refuses the old key (this version, on purpose) and who may delete it (the owner), with the store named by the engine rather than by a path this app would have to guess. {store} is the location identity.state reports.
  ///
  /// In en, this message translates to:
  /// **'The key in {store} is older than sealed accounts and is still plain text there. This version will not sign with it, and it will not delete it: once you have your recovery phrase saved, removing that entry is yours to do.'**
  String accountLegacyRowBody(String store);

  /// Heading of the dismissible first-run card inside Home; leads with the reader's interests rather than network architecture.
  ///
  /// In en, this message translates to:
  /// **'Start with something you care about'**
  String get firstRunGuideTitle;

  /// Concrete first-run examples of reading, posting, discussion and events, plus the one posting rule a new author needs.
  ///
  /// In en, this message translates to:
  /// **'Follow #movies, #science, #football or #cooking; share notes and photos; discuss posts; or organize a local event. Every post needs at least one tag so other people can find it.'**
  String get firstRunGuideBody;

  /// Short first-run boundary between viewer-local effects, public activity and encrypted circle content.
  ///
  /// In en, this message translates to:
  /// **'Ratings and moderation shape your view, not network-wide verdicts. Public posts, follows, ratings and many flags are visible to others. Members-only circles encrypt group posts.'**
  String get firstRunGuideVisibility;

  /// Opens the standing interest picker from the first-run card or practical guide.
  ///
  /// In en, this message translates to:
  /// **'Choose topics'**
  String get firstRunGuidePickTopics;

  /// Opens the practical guide's public, limited-audience, local and resource-sharing explanation.
  ///
  /// In en, this message translates to:
  /// **'What is shared?'**
  String get firstRunGuideSharingAction;

  /// Dismisses the inline first-run card without blocking access to the app or opening another screen.
  ///
  /// In en, this message translates to:
  /// **'Not now'**
  String get firstRunGuideDismiss;

  /// Title of the practical guide opened from Home or Settings.
  ///
  /// In en, this message translates to:
  /// **'Using Hyfae'**
  String get guideTitle;

  /// One-paragraph product definition before the task-oriented guide sections.
  ///
  /// In en, this message translates to:
  /// **'Hyfae is a Nostr client for topic-based discussion, local events and small-group conversations. Relays carry signed events; your device applies your trust, feed and moderation settings.'**
  String get guideIntro;

  /// Guide section heading for feeds, tags and people.
  ///
  /// In en, this message translates to:
  /// **'Read and discover'**
  String get guideReadTitle;

  /// Explains the main feed surfaces and the difference between tag subscriptions and follows.
  ///
  /// In en, this message translates to:
  /// **'Choose tags to fill Home, browse Discover for people outside your follows, and follow people for the Friends feed. Tags collect posts by subject; a subscription concerns content, while a follow concerns a person.'**
  String get guideReadBody;

  /// Guide section heading for composing and audience selection.
  ///
  /// In en, this message translates to:
  /// **'Post to an audience'**
  String get guidePostTitle;

  /// Explains the composer, required topic tags and the audience selector without claiming every circle is private.
  ///
  /// In en, this message translates to:
  /// **'Use + to write or add photos. Every public post needs at least one tag. Choose Public for everyone, or a writable circle when you want its membership and visibility rules.'**
  String get guidePostBody;

  /// Guide section heading for comments and the two rating axes.
  ///
  /// In en, this message translates to:
  /// **'Discuss and rate'**
  String get guideDiscussTitle;

  /// Separates Quality from Agreement and states their different effects precisely.
  ///
  /// In en, this message translates to:
  /// **'Open a post to comment or quote it. Quality means well-made; Agreement means whether you share the position. A careful argument can be high Quality even when you disagree. Quality contributes topic-scoped trust evidence; Agreement is not turned into a group opinion.'**
  String get guideDiscussBody;

  /// Guide section heading for calendar events and RSVPs.
  ///
  /// In en, this message translates to:
  /// **'Meet and keep an agenda'**
  String get guideEventsTitle;

  /// Names the current event workflows and the location-privacy default.
  ///
  /// In en, this message translates to:
  /// **'Create an event, RSVP, check your Agenda, or save a proximity alert. Approximate-area location is the default; precise venue location is your explicit choice.'**
  String get guideEventsBody;

  /// Guide section heading for local groups, shared circles and direct messages.
  ///
  /// In en, this message translates to:
  /// **'Circles and chat'**
  String get guideGroupsTitle;

  /// Distinguishes private local lenses, shared-circle audiences and the current DM boundary.
  ///
  /// In en, this message translates to:
  /// **'Local groups filter public posts without publishing a roster. Shared circles have membership; members-only circles encrypt posts and media. Chat encrypts message bodies, but metadata remains visible and direct messages are still experimental.'**
  String get guideGroupsBody;

  /// Guide section heading for moderation and local effects.
  ///
  /// In en, this message translates to:
  /// **'Control your own view'**
  String get guideControlTitle;

  /// Explains viewer-local moderation without promising global takedowns.
  ///
  /// In en, this message translates to:
  /// **'Mute or block locally, inspect hidden content, and choose how flags affect your view. Flags and votes are moderation evidence, not network-wide deletion.'**
  String get guideControlBody;

  /// Heading for the guide's audience and resource-sharing boundaries.
  ///
  /// In en, this message translates to:
  /// **'What is shared?'**
  String get guideSharingTitle;

  /// Sharing row for ordinary public signed events.
  ///
  /// In en, this message translates to:
  /// **'Public activity'**
  String get guideSharingPublicTitle;

  /// Lists the principal kinds of public evidence without calling every signal public.
  ///
  /// In en, this message translates to:
  /// **'Ordinary posts and comments, your public profile and follows, public ratings and trust shares, many flags and votes, and public events and RSVPs are signed public activity.'**
  String get guideSharingPublicBody;

  /// Sharing row for members-only circles and direct messages.
  ///
  /// In en, this message translates to:
  /// **'Limited audiences'**
  String get guideSharingLimitedTitle;

  /// States circle history and revocation limits plus the DM metadata boundary.
  ///
  /// In en, this message translates to:
  /// **'Members-only circle content is encrypted for members. Current members can retrieve circle history; content already downloaded cannot be revoked. Direct-message bodies are encrypted for the recipient, but their routing and timing metadata are not hidden.'**
  String get guideSharingLimitedBody;

  /// Sharing row for controls and records that are not public posts.
  ///
  /// In en, this message translates to:
  /// **'Personal and local state'**
  String get guideSharingLocalTitle;

  /// Gives concrete examples of local controls and own-device synchronization.
  ///
  /// In en, this message translates to:
  /// **'Mutes, blocks, hidden-content history, local search, feed and sharing settings, and transfer observations are not public posts. Local group definitions sync only across your own devices.'**
  String get guideSharingLocalBody;

  /// Sharing row distinguishing resource serving from publication.
  ///
  /// In en, this message translates to:
  /// **'Storage and bandwidth'**
  String get guideSharingResourcesTitle;

  /// Explains resource sharing without implying that it changes content visibility.
  ///
  /// In en, this message translates to:
  /// **'Your device may retain and serve cached event or media bytes allowed by Sharing & availability rules. Those rules control storage and bandwidth; they do not change a post\'\'s audience or publish your private settings.'**
  String get guideSharingResourcesBody;

  /// Final transport-metadata and local-storage warning in the practical guide.
  ///
  /// In en, this message translates to:
  /// **'Hyfae is not anonymous: relays, peers, TURN and media hosts can observe network metadata. The content database is not application-layer encrypted; use your device\'\'s protection for cached private history.'**
  String get guidePrivacyNote;

  /// Settings row opening the standing practical guide rather than replaying a blocking tour.
  ///
  /// In en, this message translates to:
  /// **'Guide to Hyfae'**
  String get settingsFirstRunTitle;

  /// Names the practical tasks and privacy boundaries covered by the guide.
  ///
  /// In en, this message translates to:
  /// **'Post, follow topics, rate, join events, and understand what is shared.'**
  String get settingsFirstRunSubtitle;

  /// Settings row (About section) opening the diagnostics screen, per user-testing ticket 07: "nothing fails invisibly" - the ring of failures this install recorded, ready to copy into a report.
  ///
  /// In en, this message translates to:
  /// **'Diagnostics'**
  String get settingsDiagnosticsTitle;

  /// Subtitle of the Diagnostics settings row. States the two facts a privacy-minded reader needs before opening it: failures get recorded at all, and the record stays theirs to copy rather than something the app uploads by itself.
  ///
  /// In en, this message translates to:
  /// **'When something fails, it is written down here - with copy, for a report.'**
  String get settingsDiagnosticsSubtitle;

  /// Settings row (About section) opening the standing-requests screen (relays-as-trackers ticket 14): what this node is currently asking the network for, and what it is chasing on its own.
  ///
  /// In en, this message translates to:
  /// **'Network requests'**
  String get settingsStandingRequestsTitle;

  /// Subtitle of the Network requests settings row.
  ///
  /// In en, this message translates to:
  /// **'What you asked the network for, and what it is still chasing on its own.'**
  String get settingsStandingRequestsSubtitle;

  /// App bar title of the standing-requests screen.
  ///
  /// In en, this message translates to:
  /// **'Network requests'**
  String get standingRequestsTitle;

  /// Intro paragraph explaining the resilience idea behind this screen - that this is the mechanism by which content survives a relay losing it, not just a technical status log.
  ///
  /// In en, this message translates to:
  /// **'This is what this device is still waiting on: content you asked the network for, and gaps the app noticed and is quietly trying to fill on its own. Relays can lose things - this is how you get them back, as long as someone else on the network still has a copy.'**
  String get standingRequestsIntro;

  /// Section header over requests the user themselves triggered (e.g. tapping "Ask network" on an empty profile or thread).
  ///
  /// In en, this message translates to:
  /// **'You asked for this'**
  String get standingRequestsSectionUserCreated;

  /// Section header over automatic/background requests the gap-scanner issued on its own, with no user action.
  ///
  /// In en, this message translates to:
  /// **'The app is chasing this'**
  String get standingRequestsSectionAutomatic;

  /// Empty state shown when both sections have no rows.
  ///
  /// In en, this message translates to:
  /// **'Nothing outstanding right now - everything you have opened is up to date.'**
  String get standingRequestsEmpty;

  /// Label prefix for a row chasing someone's profile posts.
  ///
  /// In en, this message translates to:
  /// **'Profile'**
  String get standingRequestsKindProfile;

  /// Label prefix for a row chasing replies to a specific post.
  ///
  /// In en, this message translates to:
  /// **'Replies'**
  String get standingRequestsKindReplies;

  /// Label prefix for a row chasing one specific missing post/event by id.
  ///
  /// In en, this message translates to:
  /// **'Post'**
  String get standingRequestsKindPost;

  /// Label prefix for an automatic row: an id a peer announced holding that this node still lacks.
  ///
  /// In en, this message translates to:
  /// **'Missing post'**
  String get standingRequestsKindWanted;

  /// Label prefix for an automatic row: a saved/bookmarked wiki article whose revision is still missing locally.
  ///
  /// In en, this message translates to:
  /// **'Saved article'**
  String get standingRequestsKindSavedArticle;

  /// Button on a user-created row that cancels the outstanding on-demand request.
  ///
  /// In en, this message translates to:
  /// **'Stop waiting'**
  String get standingRequestsCancel;

  /// Snackbar confirmation shown after cancelling a request.
  ///
  /// In en, this message translates to:
  /// **'Stopped waiting for this.'**
  String get standingRequestsCancelled;

  /// Tab showing live requests still waiting for content.
  ///
  /// In en, this message translates to:
  /// **'Outstanding'**
  String get standingRequestsOutstandingTab;

  /// Tab showing the bounded history of successfully completed requests.
  ///
  /// In en, this message translates to:
  /// **'History'**
  String get standingRequestsHistoryTab;

  /// History-tab empty state. Only successful completions appear; cancellations and timeouts do not.
  ///
  /// In en, this message translates to:
  /// **'No completed requests yet.'**
  String get standingRequestsHistoryEmpty;

  /// Label before the localized relative request-start timestamp on a completed history row.
  ///
  /// In en, this message translates to:
  /// **'Requested'**
  String get standingRequestsRequested;

  /// Label before the localized relative completion timestamp on a completed history row.
  ///
  /// In en, this message translates to:
  /// **'Satisfied'**
  String get standingRequestsSatisfied;

  /// Section header over the standing search queries the user asked the network for (the ask-network wants still out).
  ///
  /// In en, this message translates to:
  /// **'Search queries'**
  String get standingRequestsSearchQueriesHeader;

  /// Intro paragraph for the search-queries section: why the ask stands, and what cancelling does.
  ///
  /// In en, this message translates to:
  /// **'Searches you asked the whole network for. They stay out for a while so peers that come online later can still answer; cancelling tells the network you no longer want an answer.'**
  String get standingRequestsSearchQueriesIntro;

  /// Per-row responder summary on a standing search query: how many distinct peers have answered so far.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{No answers yet} =1{1 peer answered} other{{count} peers answered}}'**
  String standingRequestsSearchResponders(num count);

  /// Per-row gathered summary: how many matching notes arrived after the ask went out.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{Nothing gathered yet} =1{1 new post} other{{count} new posts}}'**
  String standingRequestsSearchGathered(num count);

  /// Expander label on a standing search query row, revealing the gathered posts.
  ///
  /// In en, this message translates to:
  /// **'What it gathered'**
  String get standingRequestsSearchShowGathered;

  /// Empty state inside an expanded gathered list: the want is out but nothing matching arrived yet.
  ///
  /// In en, this message translates to:
  /// **'No matching posts have arrived yet. The ask is still out - check again later.'**
  String get standingRequestsSearchGatheredEmpty;

  /// App bar title of the diagnostics screen (Settings - Diagnostics).
  ///
  /// In en, this message translates to:
  /// **'Diagnostics'**
  String get diagnosticsTitle;

  /// Intro paragraph at the top of the diagnostics screen. Since ticket 08 the entries may also go to the collector - but only under the switch directly below, so the intro states what the list never contains and points at the decision instead of promising on-device-only.
  ///
  /// In en, this message translates to:
  /// **'When something in this app fails - a request the engine never answered, a warning the engine logged, a screen that failed to draw - it is written down here. This list carries no post text and no messages, and whether it is shared with the developers is yours to decide with the switch below. If you hit a problem, copy these entries into your report: they are the fastest route to a fix.'**
  String get diagnosticsIntro;

  /// Shown below the diagnostics intro when the buffer is empty. Written as good news rather than a missing-data complaint - the check icon beside it reads the same way.
  ///
  /// In en, this message translates to:
  /// **'Nothing has failed in this session yet.'**
  String get diagnosticsEmpty;

  /// Primary button on the diagnostics screen, and the copy button shown by the failed-to-draw surface: copies the whole diagnostics ring to the clipboard as JSON. Copies everything, never the single entry - a tester cannot know which entry matters.
  ///
  /// In en, this message translates to:
  /// **'Copy diagnostics'**
  String get diagnosticsCopyAction;

  /// Snack-bar after the diagnostics copy (or the report flow) ran. Names the clipboard's destination - the reader's own report, because nothing sends the bundle by itself.
  ///
  /// In en, this message translates to:
  /// **'Diagnostics copied - paste them into your report.'**
  String get diagnosticsCopiedReport;

  /// Secondary button on the diagnostics screen: copies the bundle, then opens a mail composer with only the subject pre-filled. No fixed recipient yet - that is the owner's open question in ticket 07, and ticket 08 may replace this step with an in-app send.
  ///
  /// In en, this message translates to:
  /// **'Report a problem'**
  String get diagnosticsReportAction;

  /// Subject pre-filled into the mail composer the diagnostics report button opens. No body field: the bundle rides the clipboard, both for mailto URL-length safety and because the tester picks the address.
  ///
  /// In en, this message translates to:
  /// **'Hyfae problem report'**
  String get diagnosticsReportMailSubject;

  /// Diagnostics entry kind label: the request ran and the engine answered with an error message.
  ///
  /// In en, this message translates to:
  /// **'The engine answered with an error'**
  String get diagnosticsKindOpError;

  /// Diagnostics entry kind label: the request received no response inside its timeout.
  ///
  /// In en, this message translates to:
  /// **'The engine did not answer in time'**
  String get diagnosticsKindOpTimeout;

  /// Diagnostics entry kind label: the engine refused the request before answering (queue full, shutting down, or a send that never reached the engine).
  ///
  /// In en, this message translates to:
  /// **'The engine refused the request'**
  String get diagnosticsKindOpRefused;

  /// Diagnostics entry kind label: a query got an ack with no payload - ticket 35's crash class, usually "the real engine is not loaded".
  ///
  /// In en, this message translates to:
  /// **'The engine answered with no data'**
  String get diagnosticsKindOpNoData;

  /// Diagnostics entry kind label: a warning or error line the engine logged on its own, forwarded by the backend's log sink (ticket 07's Go half).
  ///
  /// In en, this message translates to:
  /// **'Engine warning'**
  String get diagnosticsKindEngineLog;

  /// Diagnostics entry kind label: a widget threw during build/layout/paint, or an async error escaped to the platform dispatcher.
  ///
  /// In en, this message translates to:
  /// **'A screen failed to draw'**
  String get diagnosticsKindRenderError;

  /// Diagnostics entry kind label: the engine never came up; the entry's operation names the failed stage (identity, store, network).
  ///
  /// In en, this message translates to:
  /// **'Startup failed'**
  String get diagnosticsKindBootError;

  /// Standing warning shown on the diagnostics screen while a hyfdebug build has verboseLogging on (relays-as-trackers ticket 08). It has to say three things in order: that the switch is on, that the reason is private content rather than volume, and that the copy button does not carry these lines - because the reader's next act after reading a warning is usually reaching for copy.
  ///
  /// In en, this message translates to:
  /// **'Verbose logging is on. The lines below can contain private content, so do not share this screen. The copied report does not include them.'**
  String get diagnosticsVerboseWarning;

  /// Section header above the verbose engine lines on the diagnostics screen, separating them from the failure list the rest of the screen is about. It names how many lines are rendered rather than saying nothing, because the screen deliberately draws only the newest slice of a buffer that can hold many more - a header that promised the list and showed a window would be the screen lying about what it holds.
  ///
  /// In en, this message translates to:
  /// **'Verbose engine lines (newest {count})'**
  String diagnosticsVerboseTitle(int count);

  /// Title of the app's ErrorWidget replacement (user-testing ticket 07). Shown where a widget threw so the reader sees an honest state instead of the release build's blank area.
  ///
  /// In en, this message translates to:
  /// **'This screen failed to draw'**
  String get errorRenderTitle;

  /// Body of the ErrorWidget replacement: reassurance first (one broken frame is not a crashed app), then where the artifact lives.
  ///
  /// In en, this message translates to:
  /// **'The rest of the app keeps working. The failure was written to Settings - Diagnostics.'**
  String get errorRenderBody;

  /// Switch row on the diagnostics screen. Study builds start enabled; the participant can turn sharing off. The label names exactly who receives the data.
  ///
  /// In en, this message translates to:
  /// **'Share diagnostics with the developers'**
  String get diagnosticsShareTitle;

  /// Caption under the share switch while it is on. The cadence is stated because the switch promises immediate effect in the other direction, and a reader who just flipped it off needs the contrast to believe it.
  ///
  /// In en, this message translates to:
  /// **'On - entries go out in batches about once a minute.'**
  String get diagnosticsShareOnNote;

  /// Caption under the share switch while off. The upload queue is empty; the separate on-device diagnostics buffer remains local.
  ///
  /// In en, this message translates to:
  /// **'Off - no telemetry is sent or queued. The local diagnostics below stay on this device.'**
  String get diagnosticsShareOffNote;

  /// Collector status while sharing is enabled but no batch has succeeded.
  ///
  /// In en, this message translates to:
  /// **'{pending} events are stored on this device; no successful upload yet.'**
  String diagnosticsSharePending(int pending);

  /// Collector status after a successful upload, including the currently pending count.
  ///
  /// In en, this message translates to:
  /// **'Last upload succeeded {time}; {pending} events are stored on this device.'**
  String diagnosticsShareHealthy(String time, int pending);

  /// Collector outage status. Events remain durable locally and the next retry time is shown.
  ///
  /// In en, this message translates to:
  /// **'Collector unavailable. {pending} events are stored on this device; next retry {time}.'**
  String diagnosticsShareRetry(int pending, String time);

  /// Warning when the collector accepted the HTTP batch but rejected individual lines.
  ///
  /// In en, this message translates to:
  /// **'The last accepted batch had {count} rejected lines.'**
  String diagnosticsShareRejected(int count);

  /// Heading of the what-we-collect list under the share switch, per the ticket: the list belongs on the same screen as the switch, in the user's language.
  ///
  /// In en, this message translates to:
  /// **'What sharing includes'**
  String get diagnosticsCollectTitle;

  /// The what-we-collect list in one paragraph. Every clause names a field on the wire, including the named-cohort exception. The closing sentence names the deliberately absent searches, DM text, and private keys.
  ///
  /// In en, this message translates to:
  /// **'Which screens you opened, operation outcomes and latency, page sizes, capped engine error lines, a random per-install identifier, pseudonymous graph structure, and relay health: public relay hostnames (IP literals and Nostr-identity hostnames become categories), connection state, latency, last-response/publish times, and classified error reasons. The named first-cohort view also includes your display name, pubkey, follows, post, comment, repost, and calendar-event text and IDs, repost targets, calendar title/time/location, tags, and relay provenance. Never: searches, DM text, or private keys.'**
  String get diagnosticsWhatWeCollect;

  /// Heading of the field-study survey section on the diagnostics screen. The study is a usability and comprehension evaluation (user-testing-dashboard spec); the heading is an invitation, not a report channel - the report button above stays the way to reach the developers.
  ///
  /// In en, this message translates to:
  /// **'Help the study'**
  String get diagnosticsStudyTitle;

  /// Explainer above the survey link. Names the act (a browser page, a few questions), says what links the answers to the app's data - the random per-install identifier, never the account key - and stays honest that the reader is a study participant.
  ///
  /// In en, this message translates to:
  /// **'You took part in the Hyfae study. Answer a few questions about your experience - it opens in your browser and connects to the telemetry of this install by its random identifier only.'**
  String get diagnosticsStudyIntro;

  /// The survey link's button label. Opens the collector's survey page in the system browser with this install's identifier in the URL.
  ///
  /// In en, this message translates to:
  /// **'Open the survey'**
  String get diagnosticsStudyOpen;

  /// The row on the account sheet that raises the compromise alarm (key-custody ticket 05, ADR 0041). Deliberately plain: the person finding it is panicking, and a euphemism ('security incident') is something you have to already understand the feature to read.
  ///
  /// In en, this message translates to:
  /// **'My account is compromised'**
  String get accountCompromisedRow;

  /// The row's subtitle, read BEFORE the tap. Names the act (a signature, not a setting) and the irreversibility, so the confirm dialog is not the first place either appears.
  ///
  /// In en, this message translates to:
  /// **'Signs a notice that this account\'\'s key was copied. Nothing here takes it back afterwards.'**
  String get accountCompromisedRowBody;

  /// Title of the confirmation ahead of moderation.declareCompromised.
  ///
  /// In en, this message translates to:
  /// **'Say this account was taken over?'**
  String get accountCompromisedConfirmTitle;

  /// The consequence-naming confirmation the ticket asks for, in the order the reader needs it: what is being signed, then the three limits stated as limits (no retraction of delivered content, the key still works, other clients honour none of it), then why retraction is impossible (the attacker holds the same key), then the way out. Copy never promises a network-wide effect: the derivation is per viewer.
  ///
  /// In en, this message translates to:
  /// **'You are signing a notice with this account\'\'s own key, saying the key was copied. Three things it does not do: it does not take back anything already delivered, it does not stop this key from working, and other apps do not read it, so only people running Hyfae will see it. It cannot be un-signed, because whoever holds your key could un-sign it too. What clears it is a new account that the people who know you can recognise.'**
  String get accountCompromisedConfirmBody;

  /// The affirmative in that confirmation. Names the act rather than agreeing ('Yes', 'Confirm'), because the whole point of the dialog is that the person knows they are signing something public and permanent.
  ///
  /// In en, this message translates to:
  /// **'Sign the notice'**
  String get accountCompromisedConfirmAction;

  /// Reported when moderation.declareCompromised answers published: true. Names who will actually see it (this app's users, per-viewer) rather than saying 'everyone has been notified'.
  ///
  /// In en, this message translates to:
  /// **'Signed and handed to your relays. People running Hyfae who trust that key will see the warning.'**
  String get accountCompromisedSent;

  /// The published: false half of the response, which the Go side returns deliberately: the label is stored locally and the publish failed. Saying 'done' here would leave the victim believing an alarm is raised when nothing reached the wire.
  ///
  /// In en, this message translates to:
  /// **'Signed and kept on this device, but no relay took it. Until one does, nobody else can see it. Try again where you have a network.'**
  String get accountCompromisedStoredNotPublished;

  /// Shown on the account sheet once this device holds its own self-signed alarm (moderation.identityStatus compromised: true). The state is derived per viewer, so the wording is 'you have said', not 'this account is': no viewer's reading binds another.
  ///
  /// In en, this message translates to:
  /// **'You have said this account\'\'s key was copied. The account stays readable, and everything it posted is still there. If you moved to a new account, sign that from the row below.'**
  String get accountCompromisedLive;

  /// The row that signs moderation.claimMigration: this key stating it is the continuation of another account. Migration is the only thing that clears an alarm, which is why it lives on the same sheet as the alarm.
  ///
  /// In en, this message translates to:
  /// **'This account continues an older one'**
  String get accountContinueOldRow;

  /// Subtitle of the claim-migration row. 'Public' and 'notice' are load-bearing: it is a kind:1985 label on the wire, not a device setting.
  ///
  /// In en, this message translates to:
  /// **'Signs a public notice that this key belongs to the same person as an older account, so the people who knew that one can find you.'**
  String get accountContinueOldRowBody;

  /// Label of the field that takes the OLD account's npub on the NEW account's sheet.
  ///
  /// In en, this message translates to:
  /// **'The npub of the account this one continues'**
  String get accountContinueOldField;

  /// Label of the button that opens the confirmation ahead of moderation.claimMigration. Says what it does (a signature) rather than 'submit', because the thing being submitted cannot be withdrawn.
  ///
  /// In en, this message translates to:
  /// **'Sign the claim'**
  String get accountContinueOldAction;

  /// Title of the confirmation ahead of moderation.claimMigration.
  ///
  /// In en, this message translates to:
  /// **'Say these two accounts are you?'**
  String get accountContinueOldConfirmTitle;

  /// Confirmation ahead of signing a migration claim. Carries ADR 0041's privacy consequence (the link is permanent and world-readable) and the ticket's rule that recovery restores a network, not an audience: no wording may imply the new account picks up the old one's reach automatically.
  ///
  /// In en, this message translates to:
  /// **'This is a public signature from this account and it cannot be deleted: anyone who ever sees it can read that these two accounts are yours. It does not win back a taken-over account. It says where you went next, and the people who knew you decide whether to follow.'**
  String get accountContinueOldConfirmBody;

  /// Success report for a published migration claim. Scoped to whoever holds the notice, because that is what the derivation actually means.
  ///
  /// In en, this message translates to:
  /// **'Signed. Anyone holding this notice will see your old profile point here.'**
  String get accountContinueOldSent;

  /// The shared failure line for the three signing verbs (the alarm, a migration claim, an attestation). Says the negative explicitly: 'an error occurred' would leave the reader unable to tell whether the notice went out, which is the one fact they need.
  ///
  /// In en, this message translates to:
  /// **'Nothing was signed.'**
  String get accountMigrationFailed;

  /// Local refusal when the claim field does not decode. Points at where a correct npub is read from rather than describing the format.
  ///
  /// In en, this message translates to:
  /// **'That is not an npub. Copy it from the old account\'\'s own profile page.'**
  String get accountBadNpub;

  /// The profile hyfae-node line: names that this pubkey is a hyfae node, per its published capabilities document.
  ///
  /// In en, this message translates to:
  /// **'hyfae node'**
  String get profileHyfaeNode;

  /// The quarantine banner on a flagged profile (key-custody ticket 05). Subject of the verb is 'this account', because the alarm is self-signed: nobody else's opinion about a key sets this.
  ///
  /// In en, this message translates to:
  /// **'This account says its key was copied'**
  String get profileCompromisedTitle;

  /// Banner body on a flagged profile. Names the two things ADR 0041 spends its design on: the flag is derived from signatures this viewer holds (so it is this viewer's reading, not a verdict), and the account stays reachable because the conversation that resolves a compromise travels through exactly that reachability.
  ///
  /// In en, this message translates to:
  /// **'You see this because this device holds a notice signed by that key itself. The profile stays readable on purpose: a blank page cannot tell you the difference between a warning and an outage. Nothing already posted here is taken back, and other apps do not read this notice.'**
  String get profileCompromisedBody;

  /// One-line caption under the banner, explaining the engine's author-level feed drop (FeedAuthorsHidden) as opposed to suppression: hidden from the feed, readable on the profile. Only shown while the effects switch is acting, which is the state where posts really are dropped.
  ///
  /// In en, this message translates to:
  /// **'Its posts are left out of your feed. This page stays open so you can still reach whoever is behind it.'**
  String get profileCompromisedFeedNote;

  /// Header of the successor-side migration card on a profile: this key claims to be the continuation of an older one.
  ///
  /// In en, this message translates to:
  /// **'Says it continues another account'**
  String get profileMigrationFrom;

  /// Header of the old-key-side migration card: someone claims to continue this key, which is what a reader on a compromised profile came to find.
  ///
  /// In en, this message translates to:
  /// **'Says it moved on to another account'**
  String get profileMigrationTo;

  /// The two accounts in one migration, in the order the movement happened. Both are the short display forms, so the reader can compare them with what they have open in another tab.
  ///
  /// In en, this message translates to:
  /// **'From {oldAccount} to {newAccount}'**
  String profileMigrationPair(String oldAccount, String newAccount);

  /// Shown when claimedBySuccessor is false. A migration only a third party published is a rumour about a key, and the UI says which it is holding rather than rendering both as migrations.
  ///
  /// In en, this message translates to:
  /// **'Nothing from the new account was signed for this. It is a claim somebody else published.'**
  String get profileMigrationUnclaimed;

  /// Makes ADR 0041's anti-laundering rule visible. The engine refuses to count an attestation from the old key or from the successor at all, so this text is the whole of what the compromised key's own affirmation amounts to, and it is stated as refusal rather than shown as reassurance.
  ///
  /// In en, this message translates to:
  /// **'The older account has not confirmed this, and nothing it signed would count here anyway: a key cannot vouch for its own successor.'**
  String get profileMigrationOldKeySilent;

  /// Shown on a successor's migration card when the OLD key carries a self-signed alarm: this is a flight from a compromise, not an ordinary key rotation (ADR 0042 says the wire statement is identical, so the only place the difference exists is the reader's own signatures).
  ///
  /// In en, this message translates to:
  /// **'The account it says it continues has reported its key copied.'**
  String get profileMigrationFlight;

  /// Failure report for an attestation, with the engine's line. Says plainly that no signature was filed, so the reader does not believe they vouched when they did not.
  ///
  /// In en, this message translates to:
  /// **'Nothing was signed: {error}'**
  String profileVouchFailed(String error);

  /// The tally, with the denominator the engine computed. Attestations alone is the attack (five hundred signatures cost an attacker minutes), so both numbers render, and the numerator is this viewer's own trust, not a figure somebody else decided. Czech selects on total and keeps the tail inside each branch so the relative clause agrees with the noun it follows.
  ///
  /// In en, this message translates to:
  /// **'You trust {trusted} of the {total, plural, =1{{total} person} other{{total} people}} who signed for it.'**
  String profileMigrationTally(int trusted, int total);

  /// The zero case, which is a sentence and not an empty card: an unattested migration is normal on day one and should not look like a failure.
  ///
  /// In en, this message translates to:
  /// **'Nobody else has signed for it yet.'**
  String get profileMigrationNone;

  /// The attest button on a successor's profile (moderation.attestMigration). First person and plain, because what it signs is a statement by the reader about a person they know.
  ///
  /// In en, this message translates to:
  /// **'I know this person'**
  String get profileVouchAction;

  /// Title of the confirmation ahead of signing an attestation.
  ///
  /// In en, this message translates to:
  /// **'Say you know this account?'**
  String get profileVouchConfirmTitle;

  /// Confirmation ahead of an attestation. ADR 0041's privacy consequence in the reader's own terms (a permanent, world-readable signature linking two accounts of somebody else's), plus the rule that its weight is entirely each reader's trust, so the person is not misled into thinking attesting restores the account for everyone.
  ///
  /// In en, this message translates to:
  /// **'This signs a public notice with your own key, saying you recognise this account as the same person as the older one. It cannot be deleted, and anyone who ever sees it can read it. You are not deciding anything for anyone else: it carries weight only for the people who trust you.'**
  String get profileVouchConfirmBody;

  /// Success report for an attestation. Names both the scope and the attribution, so the reader is not surprised later that their contacts can tell the vouch came from them.
  ///
  /// In en, this message translates to:
  /// **'Signed. Only the people who trust you will count it, and they will see it as your signature.'**
  String get profileVouchSent;

  /// Title of the network section on the diagnostics screen (relays-as-trackers ticket 08): reading, serving and index relays as one card.
  ///
  /// In en, this message translates to:
  /// **'Network'**
  String get diagnosticsNetworkTitle;

  /// The intro paragraph under the network title, in user words. It must carry the ticket's two explanations: what the section is (a state reading) and what it is not (a health score) - the last clause names the why (copy it to a friend is the user's task), not the code's why.
  ///
  /// In en, this message translates to:
  /// **'What this node reads, serves and holds right now. Not a health score - a state reading you can copy to a friend.'**
  String get diagnosticsNetworkIntro;

  /// Third copy button on the diagnostics screen, beside the share-state and failure-ring copies. The verb stays 'copy' across the three because the ticket asks for them as one row: single-action buttons, each producing a JSON block for support.
  ///
  /// In en, this message translates to:
  /// **'Copy network state'**
  String get diagnosticsNetworkCopyAction;

  /// Snack message after the network copy succeeds.
  ///
  /// In en, this message translates to:
  /// **'Network state copied to the clipboard.'**
  String get diagnosticsNetworkCopied;

  /// Sub-panel header inside the network section: the relays this node reads from, plus what is still pending.
  ///
  /// In en, this message translates to:
  /// **'Reading'**
  String get diagnosticsNetworkReading;

  /// The empty reading, said as a true statement rather than an error - a fresh node honestly knows no relays, and the section that reads 'nothing here' would be the screen complaining about the user doing nothing wrong.
  ///
  /// In en, this message translates to:
  /// **'No relays known yet.'**
  String get diagnosticsNetworkNoRelays;

  /// The two pending counters under the relay rows: wanted events waiting for a reply, fetches running now. Both counts show on one line because the reader's question is 'is anything stuck', and the two are one answer.
  ///
  /// In en, this message translates to:
  /// **'Pending: {wanted, plural, =1{1 wanted event} other{{wanted} wanted events}}, {fetching, plural, =1{1 fetch} other{{fetching} fetches}} in flight.'**
  String diagnosticsNetworkPending(int wanted, int fetching);

  /// Sub-panel header inside the network section: what other nodes got from this one (answered wants, declined wants, welcome windows).
  ///
  /// In en, this message translates to:
  /// **'Serving'**
  String get diagnosticsNetworkServing;

  /// The tall serving line under the header. The counts are totals across kinds, and all three earn their plural forms on one line because this is the one sentence that answers 'is anyone asking me for anything'.
  ///
  /// In en, this message translates to:
  /// **'{received, plural, =0{No wants received} =1{1 want received} other{{received} wants received}}, {answered, plural, =0{nothing answered} =1{1 answered} other{{answered} answered}}, {served, plural, =0{nothing served} =1{1 item served} other{{served} items served}}.'**
  String diagnosticsNetworkCounts(int received, int answered, int served);

  /// Header above the per-reason declined counts. It only shows when at least one reason is non-zero - a declined plan is news, and the screen does not keep a permanent empty row for it.
  ///
  /// In en, this message translates to:
  /// **'Declined:'**
  String get diagnosticsNetworkDeclinedHeader;

  /// One declined-reason row. The reason is the backend's decline reason verbatim (answer budget, window exhausted), because that is the field that turns 'it just didn't load' into a sentence - it must not be paraphrased.
  ///
  /// In en, this message translates to:
  /// **'{reason}: {count}'**
  String diagnosticsNetworkDeclinedLine(String reason, int count);

  /// One open welcome window: how much this node has already served to one stranger inside the window, and when a fresh window starts. The pubkey is shown shortened on screen; the copy button carries the full key, so the support case loses nothing.
  ///
  /// In en, this message translates to:
  /// **'{items, plural, =1{1 item} other{{items} items}} to {pk}, window ends {end}'**
  String diagnosticsNetworkWelcomeLine(int items, String pk, String end);

  /// The name-search and tag-search hit rates this node answered for others. Both sides of each proportion show, because a lone hit count hides whether the index is being tried at all.
  ///
  /// In en, this message translates to:
  /// **'Searches answered: {nameHits} of {nameSearches} names, {dTagHits} of {dTagSearches} tags.'**
  String diagnosticsNetworkSearches(
    int nameHits,
    int nameSearches,
    int dTagHits,
    int dTagSearches,
  );

  /// Sub-panel header inside the network section: the relay directory this node holds, what it publishes about itself, and how many authors it holds for the peer plane.
  ///
  /// In en, this message translates to:
  /// **'Index'**
  String get diagnosticsNetworkIndex;

  /// The directory extent in relay rows and furnished lists - the same pair the engine reports, because a directory with zero rows and plenty of holders is a different finding from one with neither.
  ///
  /// In en, this message translates to:
  /// **'{rows, plural, =1{1 relay} other{{rows} relays}} in the directory from {holders, plural, =0{no lists} =1{1 list} other{{holders} lists}}.'**
  String diagnosticsNetworkDirectory(int rows, int holders);

  /// The node's own relay list as currently advertised: how many relays it names and when that edition was published. The 'when' stays the local clock time, matching the rest of the screen's stamps.
  ///
  /// In en, this message translates to:
  /// **'Own list: {relays, plural, =1{1 relay} other{{relays} relays}}, published {when}.'**
  String diagnosticsNetworkOwnList(int relays, String when);

  /// The own-list line before any list has been published - a true statement, the way no-relays-known is one.
  ///
  /// In en, this message translates to:
  /// **'Own list: not published yet.'**
  String get diagnosticsNetworkOwnListNone;

  /// Count of authors whose content this node holds.
  ///
  /// In en, this message translates to:
  /// **'{authors, plural, =0{No authors held} =1{1 author held} other{{authors} authors held}}.'**
  String diagnosticsNetworkHeld(int authors);

  /// The error line when the coordination snapshot fails to load. The error is named, not hidden, and the retry button beside it re-asks - the same contract every state card on this screen signs.
  ///
  /// In en, this message translates to:
  /// **'Network state unavailable: {err}'**
  String diagnosticsNetworkError(String err);

  /// Status word on a relay row: the relay is connected and the pump reports it alive. Praise stays quiet - no checkmark-word like 'good', the ticket's rule is state words, not grades.
  ///
  /// In en, this message translates to:
  /// **'responding'**
  String get diagnosticsNetworkStatusConnected;

  /// Status word on a relay row: the connection is down or the pump has not confirmed it. The broken icon beside it carries the severity; the word carries the state.
  ///
  /// In en, this message translates to:
  /// **'not responding'**
  String get diagnosticsNetworkStatusOffline;

  /// Status word on a relay row the user switched off in settings. It names who did it because a relay the reader forgot switching off reads as a fault otherwise.
  ///
  /// In en, this message translates to:
  /// **'disabled by you'**
  String get diagnosticsNetworkStatusDisabled;

  /// Status word on a relay row where the remote relay has wiped this node's data (ticket 06's forget-me). The phrasing assigns the act to the relay, not the reader, because that is who did it.
  ///
  /// In en, this message translates to:
  /// **'relay forgot you'**
  String get diagnosticsNetworkStatusWiped;

  /// The live-subscription count on a relay row. The engine counts open subscriptions, so the word is 'subscriptions' across every count, never a bare number.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{no subscriptions} =1{1 subscription} other{{count} subscriptions}}'**
  String diagnosticsNetworkSubs(int count);

  /// The last pamy or pump error on a relay row, verbatim from the engine. Content, not panic - the icon at the row's start already carries the red.
  ///
  /// In en, this message translates to:
  /// **'last error: {err}'**
  String diagnosticsNetworkRelayError(String err);

  /// Close the current dialog or result.
  ///
  /// In en, this message translates to:
  /// **'Close'**
  String get commonClose;

  /// Physical storage measurement is unsupported; it is never displayed as zero.
  ///
  /// In en, this message translates to:
  /// **'Not measured on this platform'**
  String get storageMeasurementUnavailable;

  /// Measured subset with the number of unmeasured files.
  ///
  /// In en, this message translates to:
  /// **'{value} (partial; {missing} files cannot be measured)'**
  String storageMeasurementPartial(String value, int missing);

  /// Title of the shared local cache purge preview.
  ///
  /// In en, this message translates to:
  /// **'Preview local cleanup'**
  String get storagePurgePreviewTitle;

  /// Local-only purge semantics and unchanged network controls.
  ///
  /// In en, this message translates to:
  /// **'Removes only eligible local cache in the active account. It does not unfollow, unsubscribe, block, unalias, delete public events, or change relays.'**
  String get storagePurgeLocalOnly;

  /// Opt media cleanup into shared payloads.
  ///
  /// In en, this message translates to:
  /// **'Include shared media'**
  String get storageIncludeSharedMedia;

  /// Shared media protection explanation.
  ///
  /// In en, this message translates to:
  /// **'Shared payloads referenced by more than one object are excluded unless deliberately selected.'**
  String get storageIncludeSharedMediaHint;

  /// Deliberate item-level pinned-media deletion control.
  ///
  /// In en, this message translates to:
  /// **'Delete selected pinned media'**
  String get storageDeletePinnedMedia;

  /// Pinned media protection and targeted exception.
  ///
  /// In en, this message translates to:
  /// **'This targeted action deletes media even though its pin protects it from automatic eviction and broad cleanup.'**
  String get storageDeletePinnedMediaHint;

  /// Async preview loading state.
  ///
  /// In en, this message translates to:
  /// **'Preparing an exact preview…'**
  String get storagePreviewLoading;

  /// Storage read or mutation error.
  ///
  /// In en, this message translates to:
  /// **'Storage action failed: {error}'**
  String storageActionFailed(String error);

  /// Effective public purge scope and database/media/both part.
  ///
  /// In en, this message translates to:
  /// **'Scope: {scope}; selected part: {part}'**
  String storagePurgePart(String scope, String part);

  /// Unique eligible logical objects in preview.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} unique object selected} other{{count} unique objects selected}}'**
  String storageUniqueObjects(int count);

  /// Logical payload bytes rather than physical savings.
  ///
  /// In en, this message translates to:
  /// **'Logical content: {value}'**
  String storageLogicalBytes(String value);

  /// Unique eligible media payloads in preview.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} unique media item selected} other{{count} unique media items selected}}'**
  String storageUniqueMedia(int count);

  /// Logical media payload total.
  ///
  /// In en, this message translates to:
  /// **'Media payload size: {value}'**
  String storageMediaLogicalBytes(String value);

  /// Whole-object multi-tag purge effects.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} object carries multiple tags. Removing it affects every local tag view that contains it.} other{{count} objects carry multiple tags. Removing them affects every local tag view that contains them.}}'**
  String storageMultiTagEffects(int count);

  /// Non-additive shared media effects.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} shared media item ({bytes}). Shared objects are counted once and protected references remain intact.} other{{count} shared media items ({bytes}). Shared objects are counted once and protected references remain intact.}}'**
  String storageSharedEffects(int count, String bytes);

  /// Probabilistic refetch warning, never a guarantee.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} selected item is linked to active interests and is likely to be fetched again. Check subscriptions if you do not want it back.} other{{count} selected items are linked to active interests and are likely to be fetched again. Check subscriptions if you do not want them back.}}'**
  String storageLikelyRefetch(int count);

  /// Link from preview to existing subscription controls.
  ///
  /// In en, this message translates to:
  /// **'Manage tag subscriptions'**
  String get storageManageSubscriptions;

  /// Protected purge exclusions section.
  ///
  /// In en, this message translates to:
  /// **'Protected exclusions'**
  String get storageProtectedExclusions;

  /// One aggregate protected exclusion.
  ///
  /// In en, this message translates to:
  /// **'{kind}: {reason}: {count} excluded'**
  String storageExclusionRow(String kind, String reason, int count);

  /// Honest refetch paths without recovery promises.
  ///
  /// In en, this message translates to:
  /// **'Subscriptions, backfill, or media precache may repopulate eligible data. Rediscovery and recovery of complete old history are not guaranteed.'**
  String get storageRefetchNotGuaranteed;

  /// Purge preview with no eligible unique objects.
  ///
  /// In en, this message translates to:
  /// **'Nothing is eligible under this selection. Protected and shared content remains unchanged.'**
  String get storageNothingEligible;

  /// Purge execution progress.
  ///
  /// In en, this message translates to:
  /// **'Removing local cache…'**
  String get storagePurging;

  /// Destructive local purge confirmation.
  ///
  /// In en, this message translates to:
  /// **'Remove local cache'**
  String get storageConfirmPurge;

  /// Action completed with reported component errors.
  ///
  /// In en, this message translates to:
  /// **'Completed with partial failures'**
  String get storagePartialResult;

  /// Complete local cleanup outcome.
  ///
  /// In en, this message translates to:
  /// **'Local cleanup completed'**
  String get storageCompleteResult;

  /// Actually removed unique logical objects.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} logical object removed} other{{count} logical objects removed}}'**
  String storageLogicalRemoved(int count);

  /// Actually removed unique media payloads.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} unique media item removed} other{{count} unique media items removed}}'**
  String storageMediaRemoved(int count);

  /// Logical bytes removed, not measured disk savings.
  ///
  /// In en, this message translates to:
  /// **'Logical payload removed: {value}'**
  String storageLogicalBytesRemoved(String value);

  /// New reusable SQLite pages rather than physical shrink.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} database page became reusable} other{{count} database pages became reusable}}'**
  String storageReusablePages(int count);

  /// Actual before/after physical usage delta or unavailable state.
  ///
  /// In en, this message translates to:
  /// **'Measured total disk reduction: {value}'**
  String storageActualDiskReduction(String value);

  /// Separation of purge, reusable pages, and compaction.
  ///
  /// In en, this message translates to:
  /// **'Reusable pages are not physical savings. Purge never compacts automatically.'**
  String get storageNoAutomaticCompact;

  /// One sanitized scoped partial operation error.
  ///
  /// In en, this message translates to:
  /// **'{scope} / {code}: {message}'**
  String storagePartialError(String scope, String code, String message);

  /// Retention editor inherit, zero, and preview behavior.
  ///
  /// In en, this message translates to:
  /// **'Leave a field blank to inherit or leave it unlimited. Zero is an explicit limit. New limits are previewed before cleanup.'**
  String get storageLimitsHelp;

  /// Retention numeric input validation.
  ///
  /// In en, this message translates to:
  /// **'Use whole, non-negative numbers.'**
  String get storageInvalidLimit;

  /// Authored-age retention field.
  ///
  /// In en, this message translates to:
  /// **'Maximum authored age (days)'**
  String get storageAgeDays;

  /// Authored timestamp versus LRU explanation.
  ///
  /// In en, this message translates to:
  /// **'Uses signed/authored time, not last access.'**
  String get storageAgeHint;

  /// Unique logical item limit field.
  ///
  /// In en, this message translates to:
  /// **'Maximum unique objects'**
  String get storageUniqueItemLimit;

  /// Unique item counting semantics.
  ///
  /// In en, this message translates to:
  /// **'Multi-tag objects count once per scope.'**
  String get storageCountHint;

  /// Evictable unpinned media byte cap field.
  ///
  /// In en, this message translates to:
  /// **'Evictable media cap (MiB)'**
  String get storageMediaLimitMiB;

  /// Media cap pin protection and accounting.
  ///
  /// In en, this message translates to:
  /// **'Applies to unpinned media only; pinned files are reported separately.'**
  String get storageMediaLimitHint;

  /// Explicit scope removal control.
  ///
  /// In en, this message translates to:
  /// **'Remove this scoped override and inherit defaults'**
  String get storageRemoveOverride;

  /// Least-restrictive explicit scoped retention policy.
  ///
  /// In en, this message translates to:
  /// **'Across explicit person/tag scopes, any admitting explicit scope retains an object. An unspecified scope does not veto another choice.'**
  String get storageLeastRestrictive;

  /// Confirmed retention policy apply progress.
  ///
  /// In en, this message translates to:
  /// **'Applying limits…'**
  String get storageApplying;

  /// Confirm policy and initial cleanup.
  ///
  /// In en, this message translates to:
  /// **'Apply limits and clean up'**
  String get storageApplyLimits;

  /// Prepare non-mutating retention preview.
  ///
  /// In en, this message translates to:
  /// **'Review changes'**
  String get storageReviewChanges;

  /// Current versus proposed policy display.
  ///
  /// In en, this message translates to:
  /// **'Current: {current}\nProposed: {proposed}'**
  String storageCurrentProposed(String current, String proposed);

  /// Unique initial retention cleanup selection.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} unique object selected for initial cleanup} other{{count} unique objects selected for initial cleanup}}'**
  String storageSelectedUnique(int count);

  /// Unique objects over proposed count limit.
  ///
  /// In en, this message translates to:
  /// **'Excess unique objects: {count}'**
  String storageExcessItems(int count);

  /// Current and proposed media cap.
  ///
  /// In en, this message translates to:
  /// **'Evictable media: {current} → {proposed}'**
  String storageMediaCapChange(String current, String proposed);

  /// Unavailable media measurement without zero inference.
  ///
  /// In en, this message translates to:
  /// **'Media usage is not currently measurable; no physical savings are inferred.'**
  String get storageMediaMeasurementUnavailable;

  /// Protected objects excluded from retention cleanup.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} protected item excluded} other{{count} protected items excluded}}'**
  String storageProtectedNotDeleted(int count);

  /// Applicable explicit/default controlling scope.
  ///
  /// In en, this message translates to:
  /// **'Controlling scope: {scope} ({explicit, select, true{explicit} other{default/global}})'**
  String storageControllingScope(String scope, String explicit);

  /// Unspecified scoped retention value.
  ///
  /// In en, this message translates to:
  /// **'inherited'**
  String get storageInherited;

  /// Compact complete retention policy.
  ///
  /// In en, this message translates to:
  /// **'age {days} days, count {count}, media {media}'**
  String storageLimitsSummary(String days, String count, String media);

  /// Completed confirmed retention update.
  ///
  /// In en, this message translates to:
  /// **'Limits applied and initial cleanup finished'**
  String get storageLimitsApplied;

  /// Logical retention media result.
  ///
  /// In en, this message translates to:
  /// **'Media payload removed: {value}'**
  String storageMediaBytesRemoved(String value);

  /// Retention result without unmeasured physical claim.
  ///
  /// In en, this message translates to:
  /// **'These logical removals do not claim measured physical disk savings.'**
  String get storagePhysicalSavingsNotClaimed;

  /// Separate database compaction dialog.
  ///
  /// In en, this message translates to:
  /// **'Compact database'**
  String get storageCompactTitle;

  /// Compaction working-space and navigation warning.
  ///
  /// In en, this message translates to:
  /// **'SQLite may temporarily need about the current database size in additional free space plus journal/WAL overhead. Keep the app open; there is no truthful portable percentage or cancellation claim.'**
  String get storageCompactWarning;

  /// Navigation-safe compaction progress without cancellation claim.
  ///
  /// In en, this message translates to:
  /// **'Compaction is running. Leaving this screen does not mean it was cancelled.'**
  String get storageCompactRunning;

  /// Backend compaction result state.
  ///
  /// In en, this message translates to:
  /// **'Compaction state: {state}'**
  String storageCompactState(String state);

  /// Backend measured or unavailable working-space estimate.
  ///
  /// In en, this message translates to:
  /// **'Reported additional working-space estimate: {value}'**
  String storageWorkingSpace(String value);

  /// Real compaction stage outcome.
  ///
  /// In en, this message translates to:
  /// **'{stage}: {state}'**
  String storageCompactProgress(String stage, String state);

  /// Compaction accounting distinctions.
  ///
  /// In en, this message translates to:
  /// **'Logical bytes, reusable pages, and measured disk reduction are different quantities.'**
  String get storageCompactEqualityWarning;

  /// Explicit compaction start action.
  ///
  /// In en, this message translates to:
  /// **'Start compaction'**
  String get storageCompactStart;

  /// Storage accounting authentication scope.
  ///
  /// In en, this message translates to:
  /// **'Active account only'**
  String get storageActiveAccount;

  /// Physical file inventory heading.
  ///
  /// In en, this message translates to:
  /// **'Measured physical usage'**
  String get storagePhysicalUsage;

  /// Logical unique object inventory heading.
  ///
  /// In en, this message translates to:
  /// **'Unique logical content'**
  String get storageLogicalUsage;

  /// Protected budget exclusion.
  ///
  /// In en, this message translates to:
  /// **'Protected content stays separate from cleanup budgets.'**
  String get storageProtectedUsage;

  /// Refetchable logical inventory.
  ///
  /// In en, this message translates to:
  /// **'Refetchable unique objects'**
  String get storageRefetchableUsage;

  /// Retained media section.
  ///
  /// In en, this message translates to:
  /// **'Retained media'**
  String get storageMediaUsage;

  /// Storage overview accounting explanation.
  ///
  /// In en, this message translates to:
  /// **'Unique active-account usage. Logical payload, reusable database pages, and measured files are shown separately.'**
  String get storageOverviewIntro;

  /// Storage refresh action tooltip.
  ///
  /// In en, this message translates to:
  /// **'Refresh storage inventory'**
  String get storageRefreshTooltip;

  /// Author-attributed storage section.
  ///
  /// In en, this message translates to:
  /// **'People'**
  String get storagePeople;

  /// Exact-tag non-additive storage section.
  ///
  /// In en, this message translates to:
  /// **'Exact tags'**
  String get storageTags;

  /// Storage category section.
  ///
  /// In en, this message translates to:
  /// **'Categories'**
  String get storageCategories;

  /// Non-additive attribution warning.
  ///
  /// In en, this message translates to:
  /// **'Rows overlap and are non-additive. Never sum people, tag, or category rows into physical usage.'**
  String get storageNonAdditive;

  /// Unique objects in an attribution row.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} unique object} other{{count} unique objects}}'**
  String storageObjectsCount(int count);

  /// Protected objects in an attribution row.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} protected} other{{count} protected}}'**
  String storageProtectedCount(int count);

  /// Media items in an attribution row.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} media item} other{{count} media items}}'**
  String storageMediaCount(int count);

  /// Empty person attribution state.
  ///
  /// In en, this message translates to:
  /// **'No authored cached objects to attribute.'**
  String get storageEmptyPeople;

  /// Empty exact-tag attribution state.
  ///
  /// In en, this message translates to:
  /// **'No exact-tag storage to attribute.'**
  String get storageEmptyTags;

  /// Empty category attribution state.
  ///
  /// In en, this message translates to:
  /// **'No cached categories found.'**
  String get storageEmptyCategories;

  /// Global retention editor entry.
  ///
  /// In en, this message translates to:
  /// **'Global media and age defaults'**
  String get storageGlobalLimits;

  /// Default person retention editor entry.
  ///
  /// In en, this message translates to:
  /// **'Default person limits'**
  String get storagePersonDefaultLimits;

  /// Default exact-tag retention editor entry.
  ///
  /// In en, this message translates to:
  /// **'Default exact-tag limits'**
  String get storageTagDefaultLimits;

  /// Storage retention editor section.
  ///
  /// In en, this message translates to:
  /// **'Age, count, and media limits'**
  String get storageLimits;

  /// Open limits preview editor.
  ///
  /// In en, this message translates to:
  /// **'Edit limits'**
  String get storageEditLimits;

  /// Scoped database-only purge entry.
  ///
  /// In en, this message translates to:
  /// **'Clean up database content'**
  String get storagePurgeDatabase;

  /// Scoped or global media-only purge entry.
  ///
  /// In en, this message translates to:
  /// **'Clean up media'**
  String get storagePurgeMedia;

  /// Scoped combined purge entry.
  ///
  /// In en, this message translates to:
  /// **'Clean up database and media'**
  String get storagePurgeBoth;

  /// All refetchable active-account cache purge.
  ///
  /// In en, this message translates to:
  /// **'Clean up all refetchable cache'**
  String get storagePurgeAll;

  /// Direct Cached Media navigation link.
  ///
  /// In en, this message translates to:
  /// **'Open Cached Media'**
  String get storageCachedMediaLink;

  /// Separate compaction entry.
  ///
  /// In en, this message translates to:
  /// **'Compact database separately'**
  String get storageCompactLink;

  /// Author-attributed local data title.
  ///
  /// In en, this message translates to:
  /// **'Local data: {person}'**
  String storagePersonStorageTitle(String person);

  /// Exact-tag storage title; keep the hash before the placeholder.
  ///
  /// In en, this message translates to:
  /// **'Storage for #{tag}'**
  String storageTagStorageTitle(String tag);

  /// Category storage title.
  ///
  /// In en, this message translates to:
  /// **'Storage: {category}'**
  String storageCategoryStorageTitle(String category);

  /// Inherited scope policy state.
  ///
  /// In en, this message translates to:
  /// **'No explicit override. Global/default policy controls this scope.'**
  String get storageScopeInherited;

  /// Explicit scoped policy state.
  ///
  /// In en, this message translates to:
  /// **'An explicit scoped override is set.'**
  String get storageScopeExplicit;

  /// Own protected authored usage on Profile local data.
  ///
  /// In en, this message translates to:
  /// **'Your authored usage is visible but protected from generic cache cleanup.'**
  String get storageOwnProtected;

  /// Profile local-data destination.
  ///
  /// In en, this message translates to:
  /// **'Local data'**
  String get storageProfileLocalData;

  /// Profile local-data entry description.
  ///
  /// In en, this message translates to:
  /// **'Author-attributed usage, person limits, and local cleanup'**
  String get storageProfileLocalDataSubtitle;

  /// No person usage row state.
  ///
  /// In en, this message translates to:
  /// **'No authorship-attributed usage was returned for this person.'**
  String get storageNoPersonUsage;

  /// Person attribution and non-additivity.
  ///
  /// In en, this message translates to:
  /// **'Person totals follow authorship, not whom a record targets. They are non-additive and cannot be allocated from incomplete pages.'**
  String get storageAttributionByAuthorship;

  /// Per-attribution physical measurement unavailable state.
  ///
  /// In en, this message translates to:
  /// **'Per-row physical media measurement unavailable; see the global measured inventory.'**
  String get storagePhysicalAttributionUnavailable;

  /// Real media LRU access timestamp.
  ///
  /// In en, this message translates to:
  /// **'Last media access'**
  String get storageLastAccessed;

  /// Absent real media access timestamp.
  ///
  /// In en, this message translates to:
  /// **'No real access timestamp'**
  String get storageNeverAccessed;

  /// Pinned retention state.
  ///
  /// In en, this message translates to:
  /// **'Pinned: protected from automatic eviction'**
  String get storagePinned;

  /// Unpinned retention state.
  ///
  /// In en, this message translates to:
  /// **'Unpinned: eligible under media policy'**
  String get storageUnpinned;

  /// Honest pin and authorship provenance distinction.
  ///
  /// In en, this message translates to:
  /// **'A pin is a retention flag, not proof of local authorship. Attribution below comes from signed attachment references.'**
  String get storagePinProvenance;

  /// Pinned media total label.
  ///
  /// In en, this message translates to:
  /// **'Pinned media'**
  String get storagePinnedCount;

  /// Unpinned media total label.
  ///
  /// In en, this message translates to:
  /// **'Unpinned media'**
  String get storageUnpinnedCount;

  /// Actual physical media payload measurement.
  ///
  /// In en, this message translates to:
  /// **'Actual unique media payload files'**
  String get storageActualPayloadUsage;

  /// Complete logical media count.
  ///
  /// In en, this message translates to:
  /// **'Unique media items'**
  String get storageUniqueLogicalMedia;

  /// Targeted media-item deletion action.
  ///
  /// In en, this message translates to:
  /// **'Delete this media item'**
  String get storageDeleteMediaItem;

  /// Remove explicit media retention pin.
  ///
  /// In en, this message translates to:
  /// **'Unpin'**
  String get storageUnpinAction;

  /// Set explicit media retention pin.
  ///
  /// In en, this message translates to:
  /// **'Pin'**
  String get storagePinAction;

  /// Completed pin mutation feedback.
  ///
  /// In en, this message translates to:
  /// **'Media retention pin updated.'**
  String get storagePinChanged;

  /// Direct media-limit editor entry from cache.
  ///
  /// In en, this message translates to:
  /// **'Cached media limits'**
  String get storageMediaCacheSettings;

  /// Signed authorship and exact-tag attachment provenance.
  ///
  /// In en, this message translates to:
  /// **'Signed attachment attribution'**
  String get storageAttachmentAttributions;

  /// No authorship evidence without inferring from pin.
  ///
  /// In en, this message translates to:
  /// **'No signed attachment attribution retained.'**
  String get storageNoAttributions;

  /// Exact-tag storage controls in tag and alias surfaces.
  ///
  /// In en, this message translates to:
  /// **'Storage and limits'**
  String get storageExactTagControl;

  /// Ticket 17 exact-tag versus ticket 18 accepted-group distinction.
  ///
  /// In en, this message translates to:
  /// **'Exact tag only. Accepted groups are not included.'**
  String get storageExactTagControlHint;

  /// Entry to combined accepted-alias storage management.
  ///
  /// In en, this message translates to:
  /// **'Accepted group storage'**
  String get storageAcceptedGroupControl;

  /// Accepted-group coverage, exact controls and purge preview hint.
  ///
  /// In en, this message translates to:
  /// **'All currently accepted members, separate exact-tag controls, and shared cleanup previews.'**
  String get storageAcceptedGroupControlHint;

  /// Accepted-group screen title using its display-only label.
  ///
  /// In en, this message translates to:
  /// **'{label} storage'**
  String storageAcceptedGroupTitle(String label);

  /// Expandable exact-tag drilldown inside accepted-group storage.
  ///
  /// In en, this message translates to:
  /// **'Exact members and their own settings'**
  String get storageExactMemberDetails;

  /// Local display labels never change member or group storage identity.
  ///
  /// In en, this message translates to:
  /// **'The display choice changes presentation only. Member settings stay attached to exact tags; group settings use the exact current membership.'**
  String get storageDisplayIdentityOnly;

  /// Explicit literal-tag fallback after accepted-group resolution failure.
  ///
  /// In en, this message translates to:
  /// **'Accepted-group resolution was unavailable for an exact tag. Its literal storage row is shown instead; no alias group was assumed.'**
  String get storageAcceptedGroupFallback;

  /// Accepted-group storage policy read failure.
  ///
  /// In en, this message translates to:
  /// **'Accepted-group policy could not be loaded: {error}'**
  String storageAcceptedGroupPolicyError(String error);

  /// Group policy inherited from predecessor membership without making it an explicit choice.
  ///
  /// In en, this message translates to:
  /// **'Inherited from an exact-membership predecessor. Source settings remain inspectable; edit this group to choose explicitly.'**
  String get storageAcceptedGroupInherited;

  /// Predecessor group policies conflict without selecting a winner.
  ///
  /// In en, this message translates to:
  /// **'Predecessor groups left conflicting limits. No lexical winner was chosen. Exact-tag settings still apply; review the inherited scopes before choosing a group limit.'**
  String get storageAcceptedGroupConflict;

  /// Narrow group purge preview scope.
  ///
  /// In en, this message translates to:
  /// **'Accepted group: {label}. Cleanup covers its exact current members; the label does not change scope.'**
  String storageAcceptedGroupPreviewScope(String label);

  /// Stale membership requires a new current-group preview before cleanup.
  ///
  /// In en, this message translates to:
  /// **'This exact group is no longer current. Cleanup requires a fresh membership preview; its previous settings remain available for review.'**
  String get storageAcceptedGroupStale;

  /// Transient explicit fetch/read retention status.
  ///
  /// In en, this message translates to:
  /// **'Shown temporarily, not kept: over your cache limit. This does not change a block or subscription.'**
  String get storageNotKept;

  /// Post-cleanup refreshed inventory and possible refetch.
  ///
  /// In en, this message translates to:
  /// **'Local inventory refreshed. Ordinary refetch paths may still restore eligible content.'**
  String get storageRefreshAfterResult;

  /// Hidden-log section title (moderation ticket 12): the applied-tier verdicts currently acting on this viewer.
  ///
  /// In en, this message translates to:
  /// **'Hidden by flagged verdicts'**
  String get hiddenContentAppliedTitle;

  /// Empty state for the applied-verdicts section.
  ///
  /// In en, this message translates to:
  /// **'No post is currently hidden by flag verdicts.'**
  String get hiddenContentNoApplied;

  /// One applied-tier log row: the label value, its effect, and the carrier count. The count is a typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'\"{value}\" — hides this post ({count, plural, =1{1 carrier} other{{count} carriers}})'**
  String hiddenContentAppliedRow(String value, int count);

  /// Explanation under an applied-verdict log row. Worded to avoid apostrophes: the arb is ICU-parsed.
  ///
  /// In en, this message translates to:
  /// **'Your trusted flaggers verdict, applied by the tally.'**
  String get hiddenContentAppliedReason;

  /// Applied-verdict row action: opens the verdict details sheet.
  ///
  /// In en, this message translates to:
  /// **'Details'**
  String get hiddenContentDetails;

  /// Verdict details sheet title; {value} is the label value that acts.
  ///
  /// In en, this message translates to:
  /// **'Why \"{value}\" hides this post'**
  String hiddenContentDetailsTitle(Object value);

  /// Details sheet section header above the carrier rows.
  ///
  /// In en, this message translates to:
  /// **'Who carries this verdict'**
  String get hiddenContentDetailsCarriers;

  /// Details sheet empty state when the labels read carries no carrier rows.
  ///
  /// In en, this message translates to:
  /// **'No carrier rows are held right now — the tally stands on votes only.'**
  String get hiddenContentDetailsNoCarriers;

  /// Hidden-log section title (moderation ticket 12): the viewer's own standing show-anyaway overrides.
  ///
  /// In en, this message translates to:
  /// **'Shown anyway'**
  String get hiddenContentSuppressedTitle;

  /// Empty state for the suppressions section.
  ///
  /// In en, this message translates to:
  /// **'No verdict is currently suppressed.'**
  String get hiddenContentNoSuppressions;

  /// One suppression log row: the verdict that no longer acts for this viewer.
  ///
  /// In en, this message translates to:
  /// **'\"{value}\" — not acting for you'**
  String hiddenContentSuppressedRow(String value);

  /// Explanation under a suppression log row.
  ///
  /// In en, this message translates to:
  /// **'Your show-anyaway verdict; the tally itself is untouched.'**
  String get hiddenContentSuppressedReason;

  /// Undo action on a suppression row: the verdict acts again.
  ///
  /// In en, this message translates to:
  /// **'Restore'**
  String get hiddenContentRestoreVerdict;

  /// The end-of-feed summary line counting posts dropped by applied-tier moderation verdicts (moderation ticket 12). The count is a typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'{count} hidden by flagged verdicts'**
  String hiddenFeedVerdictsSummary(int count);

  /// Action on the viewer's own persisted label in the review sheet (moderation ticket 13): signs and publishes the kind:5 retraction naming the original event.
  ///
  /// In en, this message translates to:
  /// **'Retract your flag'**
  String get moderationRetractFlag;

  /// Caption on the viewer's own label row in the review sheet.
  ///
  /// In en, this message translates to:
  /// **'Your own flag - you can retract it.'**
  String get moderationOwnFlagHint;

  /// Settings tile title (moderation ticket 14): the per-value effect preferences.
  ///
  /// In en, this message translates to:
  /// **'What verdicts do'**
  String get settingsEffectPrefsTitle;

  /// Explanation under the per-value preference rows.
  ///
  /// In en, this message translates to:
  /// **'Per value: hide, blur, or nothing. The cw selection still steers warning blurs.'**
  String get settingsEffectPrefsSubtitle;

  /// Preference choice: an applied verdict hides the post.
  ///
  /// In en, this message translates to:
  /// **'Hide'**
  String get settingsEffectPrefsHide;

  /// Preference choice: an applied verdict blurs the post.
  ///
  /// In en, this message translates to:
  /// **'Blur'**
  String get settingsEffectPrefsBlur;

  /// Preference choice: an applied verdict does nothing for this viewer.
  ///
  /// In en, this message translates to:
  /// **'Nothing'**
  String get settingsEffectPrefsNone;

  /// Preference choice: the stock value-to-effect mapping applies.
  ///
  /// In en, this message translates to:
  /// **'Default'**
  String get settingsEffectPrefsDefault;

  /// The held verdict split on one person-flag inbox row (moderation ticket 16): how many voters agreed and how many disagreed. Both are typed int placeholders so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'{agreed, plural, =1{1 agreed} other{{agreed} agreed}} · {disagreed, plural, =1{1 disagreed} other{{disagreed} disagreed}}'**
  String personFlagInboxVoteSplit(int agreed, int disagreed);

  /// Status word on a relay row whose dial failures filled the failover window (relays-as-trackers ticket 08): the relay stopped answering, and the reader is looking at the row to learn why nothing loads.
  ///
  /// In en, this message translates to:
  /// **'unhealthy'**
  String get diagnosticsNetworkStatusDegraded;

  /// Status word on an advertised relay replaced by automatic migration. Its pin remains as a recovery target, but it is outside the advertised set while demoted.
  ///
  /// In en, this message translates to:
  /// **'replaced; retained for recovery'**
  String get diagnosticsNetworkStatusDemoted;

  /// Status word on a relay row the failover connected because the whole plan was unreachable (relays-as-trackers ticket 08). Rendered temporary, never as a pin: only the user's pin is one, and the label is what keeps a fallback from reading as adopted.
  ///
  /// In en, this message translates to:
  /// **'temporary fallback'**
  String get diagnosticsNetworkStatusTemporary;

  /// Section header for the participation readout (relays-as-trackers ticket 08): what this node and its peers give and take, per window. Local-only data; the header stays short because the counters under it carry the detail.
  ///
  /// In en, this message translates to:
  /// **'Participation'**
  String get diagnosticsNetworkParticipation;

  /// The participation section self line: week-window counters, byte volumes, served ratio, classification. The classification suffix carries its own separator (" · seed") or is empty — a hard comma in the template left a dangling ", " whenever the blended verdict was empty.
  ///
  /// In en, this message translates to:
  /// **'You: {served} served ({servedBytes}), {taken} taken ({takenBytes}), ratio {ratio}{classification}'**
  String diagnosticsNetworkParticipationSelf(
    int served,
    String servedBytes,
    int taken,
    String takenBytes,
    String ratio,
    String classification,
  );

  /// One participation peer line: week-window counters, byte volumes, served ratio, classification. The classification suffix carries its own separator (" · seed") or is empty — a hard comma in the template left a dangling ", " whenever the blended verdict was empty.
  ///
  /// In en, this message translates to:
  /// **'{pubkey}: {served} served ({servedBytes}), {taken} taken ({takenBytes}), ratio {ratio}{classification}'**
  String diagnosticsNetworkParticipationPeer(
    String pubkey,
    int served,
    String servedBytes,
    int taken,
    String takenBytes,
    String ratio,
    String classification,
  );

  /// The participation section's empty state: a fresh account has observed no exchange, and the section says so honestly rather than rendering zeros that read as activity.
  ///
  /// In en, this message translates to:
  /// **'No exchanges observed yet.'**
  String get diagnosticsNetworkParticipationEmpty;

  /// A peer giving measurably more than it takes: the exchange ratio crossed the seed line with the evidence to say so.
  ///
  /// In en, this message translates to:
  /// **'seed'**
  String get diagnosticsNetworkClassificationSeed;

  /// A peer giving and taking at comparable rates: between the seed and leech lines.
  ///
  /// In en, this message translates to:
  /// **'balanced'**
  String get diagnosticsNetworkClassificationBalanced;

  /// A peer taking measurably more than it gives: below the leech line with the evidence to say so.
  ///
  /// In en, this message translates to:
  /// **'leech'**
  String get diagnosticsNetworkClassificationLeech;

  /// The options sheet's save-post action.
  ///
  /// In en, this message translates to:
  /// **'Save post'**
  String get postOptionsSave;

  /// The options sheet's remove-from-saved action.
  ///
  /// In en, this message translates to:
  /// **'Remove from saved'**
  String get postOptionsUnsave;

  /// Snack when saving a post fails.
  ///
  /// In en, this message translates to:
  /// **'Saving the post failed'**
  String get postSaveFailed;

  /// Snack when removing a saved post fails.
  ///
  /// In en, this message translates to:
  /// **'Removing the post from saved failed'**
  String get postUnsaveFailed;

  /// Title of a held deletion ask; {author} is the short author key.
  ///
  /// In en, this message translates to:
  /// **'{author} asked to delete a post you pinned'**
  String pinDeletionAskTitle(String author);

  /// Keep-pinned action on a held deletion ask.
  ///
  /// In en, this message translates to:
  /// **'Keep pinned'**
  String get pinDeletionAskKeep;

  /// Button on the pin-deletion-ask notification row: opens the pinned post the ask is about.
  ///
  /// In en, this message translates to:
  /// **'View post'**
  String get pinDeletionAskView;

  /// Delete action on a held deletion ask.
  ///
  /// In en, this message translates to:
  /// **'Delete'**
  String get pinDeletionAskDelete;

  /// Confirmation after keep.
  ///
  /// In en, this message translates to:
  /// **'Kept pinned - the deletion attempt by the author is recorded.'**
  String get pinDeletionAskKept;

  /// Confirmation after delete.
  ///
  /// In en, this message translates to:
  /// **'Deleted - the pin records that the author removed it.'**
  String get pinDeletionAskDeleted;

  /// Snack when recording the answer fails.
  ///
  /// In en, this message translates to:
  /// **'Recording the answer failed; the ask stays pending'**
  String get pinDeletionAskFailed;

  /// The evidence picker sheet's title.
  ///
  /// In en, this message translates to:
  /// **'Select what it concerns'**
  String get evidencePickerTitle;

  /// Selected-items counter; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count} selected'**
  String evidencePickerCount(int count);

  /// Error line when the picker's read fails; {error} is the message.
  ///
  /// In en, this message translates to:
  /// **'Loading the held posts failed: {error}'**
  String evidencePickerLoadFailed(String error);

  /// Empty state when the author has no held content locally.
  ///
  /// In en, this message translates to:
  /// **'Nothing held from this author locally - the flag fires without evidence.'**
  String get evidencePickerEmpty;

  /// Row kind label for a post.
  ///
  /// In en, this message translates to:
  /// **'post'**
  String get evidencePickerKindPost;

  /// Row kind label for a comment.
  ///
  /// In en, this message translates to:
  /// **'comment'**
  String get evidencePickerKindComment;

  /// The picker's confirm button; {count} is the selection size.
  ///
  /// In en, this message translates to:
  /// **'Select ({count})'**
  String evidencePickerDone(int count);

  /// The report sheet's affordance opening the picker.
  ///
  /// In en, this message translates to:
  /// **'Select what it concerns'**
  String get evidencePickerAffordance;

  /// The report sheet's selection summary; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count} items selected as evidence'**
  String evidencePickerSelected(int count);

  /// Validation message when the person-path reason is empty.
  ///
  /// In en, this message translates to:
  /// **'A reason is required when flagging a person'**
  String get moderationReasonRequired;

  /// The drawer identity header's subtitle.
  ///
  /// In en, this message translates to:
  /// **'Your identity on this node'**
  String get drawerProfileSubtitle;

  /// The drawer's saved-posts entry.
  ///
  /// In en, this message translates to:
  /// **'Saved'**
  String get drawerSaved;

  /// The drawer's tags entry.
  ///
  /// In en, this message translates to:
  /// **'Tags'**
  String get drawerTags;

  /// The tags section's count subtitle; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count} tags held'**
  String drawerTagsCount(int count);

  /// The saved screen's title.
  ///
  /// In en, this message translates to:
  /// **'Saved'**
  String get savedScreenTitle;

  /// The saved screen's empty state.
  ///
  /// In en, this message translates to:
  /// **'Nothing saved yet - the bookmark on any post or event keeps it here.'**
  String get savedScreenEmpty;

  /// Error line when the saved read fails; {error} is the message.
  ///
  /// In en, this message translates to:
  /// **'Loading saved posts failed: {error}'**
  String savedScreenLoadFailed(String error);

  /// The tags screen's empty state.
  ///
  /// In en, this message translates to:
  /// **'No tags held yet - posts you read carry the tags this list grows from.'**
  String get tagsScreenEmpty;

  /// A tag row's post count; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 post} other{{count} posts}}'**
  String tagCountPosts(int count);

  /// The identity gate's failed-fetch label beside an npub author name.
  ///
  /// In en, this message translates to:
  /// **'network issue'**
  String get networkIssueLabel;

  /// The subscription home's subscribed section header.
  ///
  /// In en, this message translates to:
  /// **'Subscribed'**
  String get tagsSubscribedSection;

  /// The subscription home's all-held-tags section header.
  ///
  /// In en, this message translates to:
  /// **'All held tags'**
  String get tagsAllSection;

  /// The qualitative new-state line; {when} is the relative last-visit date.
  ///
  /// In en, this message translates to:
  /// **'new posts since {when}'**
  String tagsNewSince(String when);

  /// The provenance-labeled held count; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 held} other{{count} held}}'**
  String tagHeldPosts(int count);

  /// The subscribe toggle's tooltip naming the three effects.
  ///
  /// In en, this message translates to:
  /// **'Subscribe: adds to your subscriptions, shows in Home, asks relays'**
  String get tagsSubscribeTooltip;

  /// The unsubscribe toggle's tooltip.
  ///
  /// In en, this message translates to:
  /// **'Unsubscribe'**
  String get tagsUnsubscribeTooltip;

  /// The snackbar after subscribing, naming the three effects.
  ///
  /// In en, this message translates to:
  /// **'Subscribed: in your subscriptions, shows in Home, relays asked for this tag'**
  String get tagsSubscribedEffects;

  /// The snackbar after unsubscribing.
  ///
  /// In en, this message translates to:
  /// **'Unsubscribed: removed from your subscriptions and Home, relay plan released'**
  String get tagsUnsubscribedEffects;

  /// The snackbar when the subscribe action failed; a failure must not read as delivered.
  ///
  /// In en, this message translates to:
  /// **'Not subscribed - the node did not answer.'**
  String get tagsSubscribeFailed;

  /// The snackbar when the unsubscribe action failed.
  ///
  /// In en, this message translates to:
  /// **'Still subscribed - the node did not answer.'**
  String get tagsUnsubscribeFailed;

  /// The snackbar after removing a notice-only subscription - a tag heard about but never contributing to Home - so the copy does not claim a Home removal that never applied.
  ///
  /// In en, this message translates to:
  /// **'Unsubscribed: the notice subscription for this tag is released.'**
  String get tagsNoticeOnlyUnsubscribed;

  /// The subscription home's watched-threads section header: thread subscriptions listed where the tag subscriptions are, so a watched thread is never visible only on its own surface.
  ///
  /// In en, this message translates to:
  /// **'Watched threads'**
  String get tagsWatchedThreadsSection;

  /// A watched thread's label when the root post is not in the node's own store (or has not resolved yet); opening the thread still asks the network.
  ///
  /// In en, this message translates to:
  /// **'Thread root not held yet'**
  String get tagsThreadRootNotHeld;

  /// The thread subscription affordance's label when not watching, shown where the replies are listed.
  ///
  /// In en, this message translates to:
  /// **'Watch this thread'**
  String get threadWatchAction;

  /// The thread subscription affordance's label while watching; the plan chip beside it carries the notify-only vs fetch-everything state.
  ///
  /// In en, this message translates to:
  /// **'Watching this thread'**
  String get threadWatchingLabel;

  /// The snackbar after watching a thread, honest about the notify-only default: notices arrive, content loads on open.
  ///
  /// In en, this message translates to:
  /// **'Watching: you will hear about new replies; content is fetched when you open them.'**
  String get threadWatchedSnackbar;

  /// The snackbar after unwatching a thread.
  ///
  /// In en, this message translates to:
  /// **'No longer watching; the relay plan for this thread is released.'**
  String get threadUnwatchedSnackbar;

  /// The snackbar when the watch action failed; a failure must not read as delivered.
  ///
  /// In en, this message translates to:
  /// **'Not watching - the node did not answer.'**
  String get threadWatchFailed;

  /// The snackbar when the unwatch action failed.
  ///
  /// In en, this message translates to:
  /// **'Still watching - the node did not answer.'**
  String get threadUnwatchFailed;

  /// The usage-data consent toggle's title.
  ///
  /// In en, this message translates to:
  /// **'Share usage data'**
  String get settingsTelemetryTitle;

  /// The consent toggle's subtitle naming what is collected and what off means.
  ///
  /// In en, this message translates to:
  /// **'Study builds start on: load times, feature usage, diagnostics, pseudonymous graph structure, and relay health. Public relay hosts are shared; IP and identity hostnames become categories. No names, pubkeys, post or DM bodies. Turn off to stop all sending.'**
  String get settingsTelemetrySubtitle;

  /// The report sheet's title.
  ///
  /// In en, this message translates to:
  /// **'Report an issue'**
  String get reportTitle;

  /// Error when no REPORT_URL is configured.
  ///
  /// In en, this message translates to:
  /// **'No report endpoint is configured in this build'**
  String get reportNoEndpoint;

  /// The sent confirmation snack.
  ///
  /// In en, this message translates to:
  /// **'Report sent - thank you'**
  String get reportSent;

  /// The failure snack.
  ///
  /// In en, this message translates to:
  /// **'Sending the report failed - try again'**
  String get reportSendFailed;

  /// Clear-annotation action.
  ///
  /// In en, this message translates to:
  /// **'Clear drawing'**
  String get reportClearDrawing;

  /// The draw hint beside the clear action.
  ///
  /// In en, this message translates to:
  /// **'Draw on the screenshot to point at the problem'**
  String get reportDrawHint;

  /// The description field's hint.
  ///
  /// In en, this message translates to:
  /// **'What happened?'**
  String get reportDescriptionHint;

  /// The pre-send private-content check line.
  ///
  /// In en, this message translates to:
  /// **'Check the screenshot: make sure it carries nothing private before sending.'**
  String get reportPrivacyCheck;

  /// The send button's in-flight label.
  ///
  /// In en, this message translates to:
  /// **'Sending...'**
  String get reportSending;

  /// The send button's label.
  ///
  /// In en, this message translates to:
  /// **'Send report'**
  String get reportSend;

  /// The description-required error.
  ///
  /// In en, this message translates to:
  /// **'Describe what happened first'**
  String get reportDescriptionRequired;

  /// Row in the post's overflow menu opening the block scope sheet (block-and-report ticket 03).
  ///
  /// In en, this message translates to:
  /// **'Block...'**
  String get postOptionsBlock;

  /// Row in the post's overflow menu opening the mute scope sheet.
  ///
  /// In en, this message translates to:
  /// **'Mute...'**
  String get postOptionsMute;

  /// Title of the block scope sheet: which scope the verdict names.
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get blockSheetTitle;

  /// Title of the mute scope sheet.
  ///
  /// In en, this message translates to:
  /// **'Mute'**
  String get muteSheetTitle;

  /// The person scope row: the whole author, store tier.
  ///
  /// In en, this message translates to:
  /// **'Block {name}'**
  String blockPersonScope(String name);

  /// The person scope row: the whole author, reading tier.
  ///
  /// In en, this message translates to:
  /// **'Mute {name}'**
  String mutePersonScope(String name);

  /// The topic scope row: the tag, store tier.
  ///
  /// In en, this message translates to:
  /// **'Block #{tag}'**
  String blockTagScope(String tag);

  /// The topic scope row: the tag, reading tier.
  ///
  /// In en, this message translates to:
  /// **'Mute #{tag}'**
  String muteTagScope(String tag);

  /// The cross scope row: one author under one tag, store tier.
  ///
  /// In en, this message translates to:
  /// **'Block #{tag} from {name}'**
  String blockTagFromScope(String name, String tag);

  /// The cross scope row: one author under one tag, reading tier.
  ///
  /// In en, this message translates to:
  /// **'Mute #{tag} from {name}'**
  String muteTagFromScope(String name, String tag);

  /// Title of the confirm dialog every store-tier verdict runs before it purges.
  ///
  /// In en, this message translates to:
  /// **'Take this block?'**
  String get verdictBlockConfirmTitle;

  /// Body of the block confirm dialog: the tier difference and the undo.
  ///
  /// In en, this message translates to:
  /// **'Blocked content is deleted from this device and never stored again. Mutes only hide; blocks delete. Undo lives on the placeholder card.'**
  String get verdictBlockConfirmBody;

  /// The confirming (destructive) button of the block confirm dialog.
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get verdictBlockConfirmAction;

  /// Snack bar after a block verdict stuck.
  ///
  /// In en, this message translates to:
  /// **'Blocked'**
  String get verdictTakenBlocked;

  /// Snack bar after a mute verdict stuck.
  ///
  /// In en, this message translates to:
  /// **'Muted'**
  String get verdictTakenMuted;

  /// Snack bar when a verdict was refused by the engine.
  ///
  /// In en, this message translates to:
  /// **'That did not take effect'**
  String get verdictFailed;

  /// Title of the placeholder card that replaces a post the reader blocked.
  ///
  /// In en, this message translates to:
  /// **'Post blocked'**
  String get placeholderBlockedTitle;

  /// Title of the placeholder card that replaces a post the reader muted.
  ///
  /// In en, this message translates to:
  /// **'Post muted'**
  String get placeholderMutedTitle;

  /// The placeholder card's undo action: reverses exactly the verdict taken.
  ///
  /// In en, this message translates to:
  /// **'Undo'**
  String get placeholderUndo;

  /// The placeholder card's report action: the ordinary flag flow for the hidden post.
  ///
  /// In en, this message translates to:
  /// **'Report'**
  String get placeholderReport;

  /// The placeholder card's reason line for a person verdict.
  ///
  /// In en, this message translates to:
  /// **'from {name}'**
  String placeholderReasonPerson(String name);

  /// The placeholder card's reason line for a tag verdict.
  ///
  /// In en, this message translates to:
  /// **'tag #{tag}'**
  String placeholderReasonTag(String tag);

  /// The placeholder card's reason line for an author-tag verdict.
  ///
  /// In en, this message translates to:
  /// **'#{tag} from {name}'**
  String placeholderReasonCross(String name, String tag);

  /// Section header of the feed's placeholder list for content hidden by standing verdicts.
  ///
  /// In en, this message translates to:
  /// **'Hidden by your verdicts'**
  String get hiddenByVerdictsTitle;

  /// The report sheet's capture placeholder: this surface is outside the shell boundary the report flow photographs, so the report continues text-only.
  ///
  /// In en, this message translates to:
  /// **'No screenshot available on this surface'**
  String get reportNoCapture;

  /// The feed's anonymous person-flag prompt card: who flagged is deliberately absent — the reader judges the claim, not the claimant.
  ///
  /// In en, this message translates to:
  /// **'Someone flagged {name} as \"{value}\". Agree?'**
  String personFlagFeedPrompt(String name, String value);

  /// The thread composer's compass label when the reader is replying to a COMMENT: the compass rates the reply being composed, not the root post - 'Rate this post' read as targeting the thread root and the reader rated the wrong thing.
  ///
  /// In en, this message translates to:
  /// **'Rate the reply you are writing (it publishes with the reply):'**
  String get threadRateYourReply;

  /// The feed's anonymous alias prompt card: who suggested is deliberately absent — the reader judges the claim against the tags themselves.
  ///
  /// In en, this message translates to:
  /// **'Someone suggested #{a} and #{b} name the same community. Agree?'**
  String feedAliasPrompt(String a, String b);

  /// The network map's first-open hint: the encodings nothing on the canvas names, one sentence, dismissed with Got it and never shown again.
  ///
  /// In en, this message translates to:
  /// **'Trust tints the nodes. Tap a person for their profile; pan and pinch to move. Legend in the menu above.'**
  String get networkMapHint;

  /// The hint bar's dismiss control.
  ///
  /// In en, this message translates to:
  /// **'Got it'**
  String get networkMapHintDismiss;

  /// Menu-sheet destination opening the Network view: relays held, follow coverage, and the forwarding layer (network-view ticket 11). Lowercase, like every menu destination.
  ///
  /// In en, this message translates to:
  /// **'network coverage'**
  String get menuNetworkCoverage;

  /// Title of the Network view screen.
  ///
  /// In en, this message translates to:
  /// **'Network coverage'**
  String get networkCoverageTitle;

  /// Honest-scope sentence at the top of the Network view: local truth only, never a global claim (ui-ux-principles #2).
  ///
  /// In en, this message translates to:
  /// **'What this node holds: the relays it is connected to, who you follow, and who covers your subjects for you right now. Nothing here is a claim about the network at large.'**
  String get networkCoverageScope;

  /// Caption over the painted coverage map.
  ///
  /// In en, this message translates to:
  /// **'who serves what, as this node sees it'**
  String get networkCoverageMapCaption;

  /// Screen-reader description of the painted coverage map canvas, which draws no widgets a finder could read.
  ///
  /// In en, this message translates to:
  /// **'Coverage map: relay hubs along the top, people you follow below left, covered subjects below right. Lines connect people to the relays they advertise, and forwarders to the subjects they cover for you.'**
  String get networkCoverageMapSemantics;

  /// Day-zero state of the coverage map: an empty canvas would read as a broken one, so the emptiness says what would fill it.
  ///
  /// In en, this message translates to:
  /// **'Nothing to map yet: no relays held and nobody followed.'**
  String get networkCoverageMapEmpty;

  /// Caption explaining that the painted map is capped for performance while the full evidence remains below.
  ///
  /// In en, this message translates to:
  /// **'Bounded map summary; {count} more nodes remain in the evidence lists below.'**
  String networkCoverageMapLimited(int count);

  /// Button revealing the next 50 evidence rows.
  ///
  /// In en, this message translates to:
  /// **'Show more ({remaining})'**
  String networkCoverageShowMore(int remaining);

  /// Tooltip of the legend action on the Network view.
  ///
  /// In en, this message translates to:
  /// **'How to read the coverage map'**
  String get networkCoverageLegendTooltip;

  /// Title of the coverage map's legend sheet.
  ///
  /// In en, this message translates to:
  /// **'How to read the coverage map'**
  String get networkCoverageLegendTitle;

  /// Legend row for the relay hub state the node is connected to and whose pump reports it alive.
  ///
  /// In en, this message translates to:
  /// **'responding and serving'**
  String get networkCoverageLegendRelayServing;

  /// Legend row for the relay hub whose dial failures filled the failover window.
  ///
  /// In en, this message translates to:
  /// **'unhealthy: repeated dial failures'**
  String get networkCoverageLegendRelayDegraded;

  /// Legend row for a relay hub the node knows the address of but holds no connection to.
  ///
  /// In en, this message translates to:
  /// **'known, not responding'**
  String get networkCoverageLegendRelayIdle;

  /// Legend row for the hub state naming whose act the off verdict was, so a relay the reader forgot switching off does not read as a fault.
  ///
  /// In en, this message translates to:
  /// **'switched off by you'**
  String get networkCoverageLegendRelayOff;

  /// Legend row for person nodes. Presence is an AGE, never an online boolean.
  ///
  /// In en, this message translates to:
  /// **'a person this node knows; a forwarder shows the age of their latest presence'**
  String get networkCoverageLegendPerson;

  /// Legend row for covered-subject nodes.
  ///
  /// In en, this message translates to:
  /// **'a subject forwarders cover for you: a tag, an author, or a thread'**
  String get networkCoverageLegendSubject;

  /// Legend row for the plain edge. Worded as the advertisement it is: the graph read reports what a person's relay list says, not a delivery guarantee.
  ///
  /// In en, this message translates to:
  /// **'this person advertises this relay'**
  String get networkCoverageLegendEdgeOutbox;

  /// Legend row for the accent forwarding edge, the layer this screen exists to show.
  ///
  /// In en, this message translates to:
  /// **'this forwarder covers this subject for you'**
  String get networkCoverageLegendEdgeForward;

  /// Section title: the standing connections this node holds.
  ///
  /// In en, this message translates to:
  /// **'Relays held'**
  String get networkCoverageRelaysTitle;

  /// Section intro under the relays title; the coverage number comes from rendezvous.coverage.get, not from the UI.
  ///
  /// In en, this message translates to:
  /// **'The standing connections this node holds right now, with how much of your follow list each one carries.'**
  String get networkCoverageRelaysIntro;

  /// Per-relay coverage figure: how many followed authors publish through this relay. Backend-computed; the row omits it when the read did not answer rather than showing a zero.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{covers 1 of your follows} other{covers {count} of your follows}}'**
  String networkCoverageRelayCovers(int count);

  /// Empty state of the relays section, with the way out named.
  ///
  /// In en, this message translates to:
  /// **'No relays held yet. Add one in settings and this node has somewhere to read and publish.'**
  String get networkCoverageRelayEmpty;

  /// Section title: per-author coverage rows.
  ///
  /// In en, this message translates to:
  /// **'Followed authors'**
  String get networkCoverageAuthorsTitle;

  /// Section intro under the authors title.
  ///
  /// In en, this message translates to:
  /// **'Which relays each author you follow advertises.'**
  String get networkCoverageAuthorsIntro;

  /// Per-author row: the hosts the author's relay list names. Advertise is the honest verb; the row never claims delivery.
  ///
  /// In en, this message translates to:
  /// **'advertises {relays}'**
  String networkCoverageAuthorVia(String relays);

  /// Per-author row when the graph holds no relay advertisement for them.
  ///
  /// In en, this message translates to:
  /// **'no relay advertised yet'**
  String get networkCoverageAuthorNoOutbox;

  /// Empty state of the authors section.
  ///
  /// In en, this message translates to:
  /// **'Nobody followed yet. Follow an author and where their posts land shows up here.'**
  String get networkCoverageAuthorsEmpty;

  /// Section title: the forwarding layer's covered set.
  ///
  /// In en, this message translates to:
  /// **'Covered subjects'**
  String get networkCoverageSubjectsTitle;

  /// Section intro stating the covered-set gate's actual conditions, so the list cannot read as a global directory.
  ///
  /// In en, this message translates to:
  /// **'A subject is covered when at least two forwarders this node trusts claim it and their presence is fresh. This list is what your node counted just now, not a network-wide fact.'**
  String get networkCoverageSubjectsIntro;

  /// Count of qualifying claimants on one covered subject.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{no forwarders} =1{1 forwarder} other{{count} forwarders}}'**
  String networkCoverageSubjectForwarders(int count);

  /// Where a claimant's notices for this subject publish - the notice REQ leg's dial targets.
  ///
  /// In en, this message translates to:
  /// **'notices via {relays}'**
  String networkCoverageClaimantRelays(String relays);

  /// Day-zero state of the covered subjects: a real state, not an error.
  ///
  /// In en, this message translates to:
  /// **'No forwarder coverage yet. Subjects appear here once trusted forwarders claim them and their presence is fresh.'**
  String get networkCoverageSubjectsEmpty;

  /// Label of a thread subject rendered from its root event ID, shortened.
  ///
  /// In en, this message translates to:
  /// **'thread {id}'**
  String networkCoverageThreadFallback(String id);

  /// Section title: which relays carry each tag the node watches.
  ///
  /// In en, this message translates to:
  /// **'Tag evidence'**
  String get networkCoverageTagsTitle;

  /// Section intro under the tag evidence title; observed-vs-adopted is the atlas's provenance distinction, rendered verbatim.
  ///
  /// In en, this message translates to:
  /// **'Where this node has seen each tag, and how it learned that: observed on the relay\'\'s own traffic, or adopted from a peer signal.'**
  String get networkCoverageTagsIntro;

  /// Provenance word for a tag this node watched traffic for on that relay.
  ///
  /// In en, this message translates to:
  /// **'observed'**
  String get networkCoverageTagObserved;

  /// Provenance word for a tag a peer signal or monitor report brought in; via names the source.
  ///
  /// In en, this message translates to:
  /// **'adopted via {via}'**
  String networkCoverageTagAdopted(String via);

  /// Empty state of the tag evidence section.
  ///
  /// In en, this message translates to:
  /// **'No tag evidence yet. Tags this node watches fill this in as relays carry them.'**
  String get networkCoverageTagsEmpty;

  /// Section load failure with the raw diagnostic; red stays on the icon, the words stay readable.
  ///
  /// In en, this message translates to:
  /// **'Could not load: {error}'**
  String networkCoverageLoadFailed(String error);

  /// A TimeoutException is a handled state, not prose about an unknown failure; the recovery path is named.
  ///
  /// In en, this message translates to:
  /// **'The read took too long to answer. Pull down to retry.'**
  String get networkCoverageLoadTimedOut;

  /// Row trailing text naming the stated trust score; score is a typed double.
  ///
  /// In en, this message translates to:
  /// **'trust {score}'**
  String trustedContactsScore(double score);

  /// Per-author count of posts carrying this blob in the attributions list; typed int placeholder so Czech one/few/many work.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 post}other{{count} posts}}'**
  String storagePostedCount(int count);

  /// Icon tooltip opening the person profile from a storage people row
  ///
  /// In en, this message translates to:
  /// **'Open profile'**
  String get storageOpenProfile;

  /// Title of the dialog showing the npub as a scannable QR code
  ///
  /// In en, this message translates to:
  /// **'Public key QR'**
  String get profileNpubQrTitle;

  /// Generic copy action label
  ///
  /// In en, this message translates to:
  /// **'Copy'**
  String get commonCopy;

  /// title of the QR scan screen
  ///
  /// In en, this message translates to:
  /// **'Scan a QR code'**
  String get qrScanTitle;

  /// gallery image scan button
  ///
  /// In en, this message translates to:
  /// **'Scan from an image'**
  String get qrScanFromImage;

  /// File-picker type-group label for the gallery QR scan; names the accepted media class on desktop pickers.
  ///
  /// In en, this message translates to:
  /// **'images'**
  String get qrScanImageTypeGroup;

  /// framing hint over the camera
  ///
  /// In en, this message translates to:
  /// **'Hold the other device\'\'s QR in view — it opens the follow right here.'**
  String get qrScanHint;

  /// headline when the camera fails to start (permission declined, insecure context, no camera)
  ///
  /// In en, this message translates to:
  /// **'Camera unavailable'**
  String get qrScanCameraError;

  /// the first line that failed the shape regex; line is a string
  ///
  /// In en, this message translates to:
  /// **'Not a valid URL shape: {line}'**
  String urlShapeInvalid(Object line);

  /// the network_check button tooltip
  ///
  /// In en, this message translates to:
  /// **'Check reachability'**
  String get urlPingTooltip;

  /// ping success with latency; typed int ms
  ///
  /// In en, this message translates to:
  /// **'reachable in {ms} ms'**
  String urlReachable(Object ms);

  /// ping failure with the error text
  ///
  /// In en, this message translates to:
  /// **'unreachable ({error})'**
  String urlUnreachable(Object error);

  /// the browser tier has no socket for turn: lines, so the reachability probe answers unknown rather than a red lie; {error} carries the seam's reason
  ///
  /// In en, this message translates to:
  /// **'not probeable from this browser ({error})'**
  String urlProbeUnavailable(Object error);

  /// The object trend card overline: an object, not a post.
  ///
  /// In en, this message translates to:
  /// **'Being shared in your network'**
  String get feedObjectCardOverline;

  /// Count line of the object trend card: how many recent posts carrying the link or media this device holds. Same local-view scoping as the tag card's count. ICU plural because Czech needs one/few/many/other.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 recent post in your network} other{{count} recent posts in your network}}'**
  String feedObjectCardCount(int count);

  /// The drawer's Objects section: links and media as addressable things.
  ///
  /// In en, this message translates to:
  /// **'Objects'**
  String get drawerObjects;

  /// The Objects screen's empty state.
  ///
  /// In en, this message translates to:
  /// **'No objects held yet - links and images in the posts you read grow this list.'**
  String get objectsScreenEmpty;

  /// The Objects screen's subscribed section header.
  ///
  /// In en, this message translates to:
  /// **'Subscribed'**
  String get objectsSubscribedSection;

  /// The Objects screen's census section header.
  ///
  /// In en, this message translates to:
  /// **'All held objects'**
  String get objectsAllSection;

  /// The Objects screen's blocked-objects section header.
  ///
  /// In en, this message translates to:
  /// **'Blocked'**
  String get objectsBlockedSection;

  /// An object row's held-post count; {count} is the number.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 held post} other{{count} held posts}}'**
  String objectHeldPosts(num count);

  /// The object subscribe toggle's tooltip; no relay ask - no object query exists.
  ///
  /// In en, this message translates to:
  /// **'Subscribe: adds to your subscriptions, shows in Home'**
  String get objectsSubscribeTooltip;

  /// The object unsubscribe toggle's tooltip.
  ///
  /// In en, this message translates to:
  /// **'Unsubscribe'**
  String get objectsUnsubscribeTooltip;

  /// The snackbar after subscribing to an object.
  ///
  /// In en, this message translates to:
  /// **'Subscribed: in your subscriptions, shows in Home'**
  String get objectsSubscribedEffects;

  /// The snackbar after unsubscribing from an object.
  ///
  /// In en, this message translates to:
  /// **'Unsubscribed: removed from your subscriptions and Home'**
  String get objectsUnsubscribedEffects;

  /// The snackbar after blocking an object.
  ///
  /// In en, this message translates to:
  /// **'Blocked: struck from Objects and the trend cards'**
  String get objectBlockedEffects;

  /// The snackbar after unblocking an object.
  ///
  /// In en, this message translates to:
  /// **'Unblocked: counts again'**
  String get objectUnblockedEffects;

  /// The pinned app bar overline naming an open object slice.
  ///
  /// In en, this message translates to:
  /// **'Reading object'**
  String get feedObjectSliceReading;

  /// The chip on cards carrying a link or media object, and the image viewer's action: opens that object's feed slice.
  ///
  /// In en, this message translates to:
  /// **'More in network'**
  String get moreInNetwork;

  /// The object feed slice's empty state; {object} is the object's display name.
  ///
  /// In en, this message translates to:
  /// **'No held posts carry {object} yet - what this node holds, not what the network knows.'**
  String feedEmptyObject(String object);

  /// The Objects screen's media-hash section header.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get mediaObjectsSection;

  /// The Objects screen's link section header.
  ///
  /// In en, this message translates to:
  /// **'Links'**
  String get linkObjectsSection;

  /// Snackbar text when copying text to the platform clipboard failed (an insecure-context WASM build, a denied clipboard permission).
  ///
  /// In en, this message translates to:
  /// **'Copy failed'**
  String get commonCopyFailed;

  /// No description provided for @relayDetailTitle.
  ///
  /// In en, this message translates to:
  /// **'Relay details'**
  String get relayDetailTitle;

  /// No description provided for @relayDetailLoadError.
  ///
  /// In en, this message translates to:
  /// **'Relay details unavailable: {err}'**
  String relayDetailLoadError(String err);

  /// No description provided for @relayDetailNotFound.
  ///
  /// In en, this message translates to:
  /// **'This relay is not in the map right now.'**
  String get relayDetailNotFound;

  /// No description provided for @relayDetailStatus.
  ///
  /// In en, this message translates to:
  /// **'Status'**
  String get relayDetailStatus;

  /// No description provided for @relayDetailBadgePinned.
  ///
  /// In en, this message translates to:
  /// **'pinned'**
  String get relayDetailBadgePinned;

  /// No description provided for @relayDetailPressure.
  ///
  /// In en, this message translates to:
  /// **'Request pressure'**
  String get relayDetailPressure;

  /// No description provided for @relayDetailPressureHealthy.
  ///
  /// In en, this message translates to:
  /// **'no backoff: {rate} requests/s allowed'**
  String relayDetailPressureHealthy(String rate);

  /// No description provided for @relayDetailPressureBacking.
  ///
  /// In en, this message translates to:
  /// **'backing off: {rate} requests/s after {failures} failures'**
  String relayDetailPressureBacking(String rate, int failures);

  /// No description provided for @relayDetailCoverage.
  ///
  /// In en, this message translates to:
  /// **'Coverage'**
  String get relayDetailCoverage;

  /// No description provided for @relayDetailCoverageUnique.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 of them reachable only here} other{{count} of them reachable only here}}'**
  String relayDetailCoverageUnique(num count);

  /// No description provided for @relayDetailFacts.
  ///
  /// In en, this message translates to:
  /// **'Relay facts (NIP-11)'**
  String get relayDetailFacts;

  /// No description provided for @relayDetailFactsMissing.
  ///
  /// In en, this message translates to:
  /// **'not fetched yet - limits unknown is not limits absent'**
  String get relayDetailFactsMissing;

  /// No description provided for @relayDetailMaxLimit.
  ///
  /// In en, this message translates to:
  /// **'largest page returned: {count}'**
  String relayDetailMaxLimit(int count);

  /// No description provided for @relayDetailMaxSubs.
  ///
  /// In en, this message translates to:
  /// **'max subscriptions: {count}'**
  String relayDetailMaxSubs(int count);

  /// No description provided for @relayDetailNips.
  ///
  /// In en, this message translates to:
  /// **'supports NIPs: {list}'**
  String relayDetailNips(String list);

  /// No description provided for @relayDetailAuth.
  ///
  /// In en, this message translates to:
  /// **'auth required'**
  String get relayDetailAuth;

  /// No description provided for @relayDetailPayment.
  ///
  /// In en, this message translates to:
  /// **'payment required'**
  String get relayDetailPayment;

  /// No description provided for @relayDetailTags.
  ///
  /// In en, this message translates to:
  /// **'Tags active on this relay'**
  String get relayDetailTags;

  /// No description provided for @relayDetailTagsEmpty.
  ///
  /// In en, this message translates to:
  /// **'no tags observed on this relay yet'**
  String get relayDetailTagsEmpty;

  /// No description provided for @relayDetailTagObserved.
  ///
  /// In en, this message translates to:
  /// **'observed'**
  String get relayDetailTagObserved;

  /// No description provided for @relayDetailTagAdopted.
  ///
  /// In en, this message translates to:
  /// **'adopted'**
  String get relayDetailTagAdopted;

  /// No description provided for @relayDetailVerdicts.
  ///
  /// In en, this message translates to:
  /// **'Peer verdicts'**
  String get relayDetailVerdicts;

  /// No description provided for @relayDetailVerdictsEmpty.
  ///
  /// In en, this message translates to:
  /// **'no peer reports yet'**
  String get relayDetailVerdictsEmpty;

  /// No description provided for @relayDetailLastSeen.
  ///
  /// In en, this message translates to:
  /// **'last attempt {when}'**
  String relayDetailLastSeen(String when);

  /// No description provided for @relayDetailLastAlive.
  ///
  /// In en, this message translates to:
  /// **'last success {when}'**
  String relayDetailLastAlive(String when);

  /// No description provided for @surfaceGatheringTitle.
  ///
  /// In en, this message translates to:
  /// **'Gathering content for this view'**
  String get surfaceGatheringTitle;

  /// No description provided for @surfaceGatheringHint.
  ///
  /// In en, this message translates to:
  /// **'New posts and replies arrive as the node finds them. It can take a moment - the view keeps loading while you\'\'re here.'**
  String get surfaceGatheringHint;

  /// Data saver settings screen title.
  ///
  /// In en, this message translates to:
  /// **'Data & battery'**
  String get dataSaverTitle;

  /// The screen's opening sentence: the useful-vs-expensive split.
  ///
  /// In en, this message translates to:
  /// **'The node spends this device\'\'s battery and data plan on background work. Choose how much it may use: serving other people from what you already hold is cheap and keeps the network alive; fetching ahead is the expensive part.'**
  String get dataSaverIntro;

  /// Section header for the cellular-data-plan posture.
  ///
  /// In en, this message translates to:
  /// **'On a metered network'**
  String get dataSaverMeteredTitle;

  /// What 'metered' covers.
  ///
  /// In en, this message translates to:
  /// **'Mobile data and hotspots you pay by the byte for.'**
  String get dataSaverMeteredSubtitle;

  /// Posture choice: everything runs.
  ///
  /// In en, this message translates to:
  /// **'Full'**
  String get dataSaverPostureFull;

  /// Posture choice: answer peers, no background fetching.
  ///
  /// In en, this message translates to:
  /// **'Serve only'**
  String get dataSaverPostureServeOnly;

  /// Posture choice: serve only, and slow the background ingest.
  ///
  /// In en, this message translates to:
  /// **'Quiet'**
  String get dataSaverPostureQuiet;

  /// Section header for the battery rule.
  ///
  /// In en, this message translates to:
  /// **'On battery'**
  String get dataSaverBatteryTitle;

  /// How the battery rule behaves.
  ///
  /// In en, this message translates to:
  /// **'When the phone is not charging and the level drops to the threshold, the node steps down. Charging returns it to full.'**
  String get dataSaverBatterySubtitle;

  /// The switch that arms the battery rule.
  ///
  /// In en, this message translates to:
  /// **'Step down on low battery'**
  String get dataSaverBatteryRule;

  /// The slider's current value.
  ///
  /// In en, this message translates to:
  /// **'Threshold: {pct}%'**
  String dataSaverBatteryThreshold(int pct);

  /// Section header for the daily cap.
  ///
  /// In en, this message translates to:
  /// **'Daily data cap'**
  String get dataSaverCapTitle;

  /// What the cap does and how to turn it off.
  ///
  /// In en, this message translates to:
  /// **'Once today\'\'s wire traffic reaches the cap, background fetching pauses until midnight. Leave empty for no cap.'**
  String get dataSaverCapSubtitle;

  /// Empty cap field's placeholder.
  ///
  /// In en, this message translates to:
  /// **'No cap'**
  String get dataSaverCapHint;

  /// Label before the usage figure.
  ///
  /// In en, this message translates to:
  /// **'Today:'**
  String get dataSaverUsageToday;

  /// Usage row's honest empty state.
  ///
  /// In en, this message translates to:
  /// **'No daily cap is set.'**
  String get dataSaverNoCap;

  /// Unified data, storage, relay, and sharing settings title.
  ///
  /// In en, this message translates to:
  /// **'Resource management'**
  String get resourceManagementTitle;

  /// Settings navigation subtitle for resource management.
  ///
  /// In en, this message translates to:
  /// **'Data usage, storage, relay connections, and sharing limits.'**
  String get resourceManagementSubtitle;

  /// Heading for the hourly usage chart.
  ///
  /// In en, this message translates to:
  /// **'Last 24 hours'**
  String get dataSaverUsageLast24;

  /// Exact scope of the usage meter and chart.
  ///
  /// In en, this message translates to:
  /// **'Received and successfully published signed events. Media and relay protocol overhead are not included.'**
  String get dataSaverUsageScope;

  /// Screen-reader summary of the usage chart.
  ///
  /// In en, this message translates to:
  /// **'Hourly event traffic for the last 24 hours, {total}'**
  String dataSaverUsageChartSemantic(String total);

  /// Relay capacity setting title.
  ///
  /// In en, this message translates to:
  /// **'Concurrent relay connections'**
  String get resourceRelayCapacityTitle;

  /// What relay capacity changes and its coverage tradeoff.
  ///
  /// In en, this message translates to:
  /// **'Limits admitted relay leases. Automatic uses the platform default; lowering it can reduce coverage.'**
  String get resourceRelayCapacitySubtitle;

  /// Platform-default relay capacity option.
  ///
  /// In en, this message translates to:
  /// **'Automatic'**
  String get resourceRelayCapacityAutomatic;

  /// Current admitted and allowed relay lease counts.
  ///
  /// In en, this message translates to:
  /// **'{active} active of {limit} allowed'**
  String resourceRelayCapacityCurrent(int active, int limit);

  /// Dynamic relay capacity reduction explanation.
  ///
  /// In en, this message translates to:
  /// **'Reduced after sustained connection pressure.'**
  String get resourceRelayCapacityReduced;

  /// The serve-participation switch's title.
  ///
  /// In en, this message translates to:
  /// **'Serve other people'**
  String get dataSaverServeTitle;

  /// What turning serving off costs the network.
  ///
  /// In en, this message translates to:
  /// **'Answer other people\'\'s content requests from what this device holds. Off stops that entirely - the network loses this node as a source.'**
  String get dataSaverServeSubtitle;

  /// The screen's error state when the engine cannot answer.
  ///
  /// In en, this message translates to:
  /// **'Data-saver settings are not available on this tier.'**
  String get dataSaverUnavailable;

  /// Profile action: publicly vouch for this flagger so their flags always count for you.
  ///
  /// In en, this message translates to:
  /// **'Vouch'**
  String get standingVouchAction;

  /// Profile action: retract your public vouch for this flagger.
  ///
  /// In en, this message translates to:
  /// **'Stop vouching'**
  String get standingStopVouching;

  /// Copy beside the vouch action explaining what vouching does TO THE VIEWER, never to the target.
  ///
  /// In en, this message translates to:
  /// **'Your vouch is published: their flags will always count for you.'**
  String get standingVouchNote;

  /// Profile action: privately exclude this flagger so their labels count for nothing here.
  ///
  /// In en, this message translates to:
  /// **'Exclude'**
  String get standingExcludeAction;

  /// Profile options row: opens the person-scoped block sheet (a verdict about storage, never a role).
  ///
  /// In en, this message translates to:
  /// **'Block'**
  String get standingBlockAction;

  /// Profile options row label when the author is currently person-blocked: lifts the block through the existing unblock op.
  ///
  /// In en, this message translates to:
  /// **'Unblock'**
  String get standingUnblockAction;

  /// Profile action: return an excluded flagger to standard standing.
  ///
  /// In en, this message translates to:
  /// **'Stop excluding'**
  String get standingStopExcluding;

  /// Copy beside the exclude action explaining what excluding does TO THE VIEWER.
  ///
  /// In en, this message translates to:
  /// **'Exclusion is private to this device: their labels count for nothing here.'**
  String get standingExcludeNote;

  /// Real-person badge on the profile screen; both numbers render together or nothing renders.
  ///
  /// In en, this message translates to:
  /// **'Attested by {p} of {m} people you trust'**
  String standingRealPersonBadge(int p, int m);

  /// Tri-state roster role: this viewer publicly vouches for the flagger.
  ///
  /// In en, this message translates to:
  /// **'Vouched'**
  String get standingRoleVouched;

  /// Tri-state roster role: the flagger counts like anyone else.
  ///
  /// In en, this message translates to:
  /// **'Standard'**
  String get standingRoleStandard;

  /// Tri-state roster role: the flagger is privately excluded.
  ///
  /// In en, this message translates to:
  /// **'Excluded'**
  String get standingRoleExcluded;

  /// Settings section: the standing controls (who you vouch for, who you exclude).
  ///
  /// In en, this message translates to:
  /// **'Standing'**
  String get standingSettingsTitle;

  /// Standing roster entry tile — the existing flagger roster screen, reached from the standing group.
  ///
  /// In en, this message translates to:
  /// **'Flagging influence'**
  String get standingSettingsRoster;

  /// Standing roster entry subtitle.
  ///
  /// In en, this message translates to:
  /// **'Vouch for or exclude the labelers you know'**
  String get standingSettingsRosterSubtitle;

  /// Follow-list badge for a followed person the viewer has not vouched for (display only).
  ///
  /// In en, this message translates to:
  /// **'listening'**
  String get settingsFollowListListening;

  /// Follow-list badge for a followed person the viewer has vouched for.
  ///
  /// In en, this message translates to:
  /// **'vouched'**
  String get profileFollowBadgeVouched;

  /// Snack-bar when a vouch or exclusion write failed.
  ///
  /// In en, this message translates to:
  /// **'Standing change failed: {error}'**
  String standingActionFailed(String error);

  /// Copy beside the standing actions when the flagger holds no special role.
  ///
  /// In en, this message translates to:
  /// **'Their flags count like anyone else you follow.'**
  String get standingStandardNote;

  /// Confirmation after a quote publishes successfully.
  ///
  /// In en, this message translates to:
  /// **'Quote posted'**
  String get quotePosted;

  /// Confirmation after a plain boost is stored and signed.
  ///
  /// In en, this message translates to:
  /// **'Boosted'**
  String get boostDone;

  /// Confirmation when a boost was signed and stored but the wire refused delivery; the local row is authoritative and the retry loop owns publication.
  ///
  /// In en, this message translates to:
  /// **'Boosted (offline — will publish when back online)'**
  String get boostQueuedOffline;

  /// Search screen section header: the standing network queries this viewer has outstanding.
  ///
  /// In en, this message translates to:
  /// **'Standing queries'**
  String get searchStandingQueriesTitle;

  /// Sub-header above the standing search wants that do NOT match the text currently typed (the all-wants menu, 2026-12-09): an ask the reader forgot about stays visible instead of hidden behind the live query.
  ///
  /// In en, this message translates to:
  /// **'Other searches still standing'**
  String get searchStandingQueriesOtherTitle;

  /// Settings section title grouping the moderation controls: effects kill-switch, per-value verdict effects, CW blur selection, hidden-content log, flagger roster.
  ///
  /// In en, this message translates to:
  /// **'Moderation & safety'**
  String get settingsSectionModeration;

  /// Title of the dedicated moderation screen gathering the verdict effects, the CW blur selection, standing and the hidden log.
  ///
  /// In en, this message translates to:
  /// **'Moderation'**
  String get moderationPageTitle;

  /// Subtitle of the settings row that opens the moderation screen.
  ///
  /// In en, this message translates to:
  /// **'Verdicts, warnings, standing and the hidden log on one surface'**
  String get moderationPageSubtitle;

  /// Post options row: opens the moderation sheet directly on the content-warning category chooser — attaching a warning as a separate intent from reporting.
  ///
  /// In en, this message translates to:
  /// **'Add content warning'**
  String get postOptionsAddCw;

  /// Flag vocabulary label: a bot account (coordinated-ring shape).
  ///
  /// In en, this message translates to:
  /// **'Bot'**
  String get moderationReasonBot;

  /// Flag vocabulary label: impersonation (catfish/squatting shape).
  ///
  /// In en, this message translates to:
  /// **'Impersonation'**
  String get moderationReasonImpersonation;

  /// Title of the confirm dialog shown when a create, restore, or import is submitted on a device that already lists accounts. The verb minting a fresh account on a full device is the one the session logs show landing by an accidental Enter, so the confirmation is the guard.
  ///
  /// In en, this message translates to:
  /// **'Create another account?'**
  String get accountGateCreateConfirmTitle;

  /// Body of the confirm dialog: states plainly that the device is not empty and that a new account starts empty, so a reader who landed here by accident can step back.
  ///
  /// In en, this message translates to:
  /// **'This device already holds {count, plural, =1{one account} other{{count} accounts}}. A new one starts empty and will appear in the list alongside them.'**
  String accountGateCreateConfirmBody(num count);

  /// Confirm button of the dialog shown before an explicit create lands on a device that already holds accounts.
  ///
  /// In en, this message translates to:
  /// **'Create it'**
  String get accountGateCreateConfirmAction;

  /// Title of the circles screen: the device-local groups and the shared private circles on one surface.
  ///
  /// In en, this message translates to:
  /// **'Circles'**
  String get circlesTitle;

  /// Section header over the device-local groups: membership visible only on this account's own devices.
  ///
  /// In en, this message translates to:
  /// **'Local groups'**
  String get circlesSectionLocal;

  /// Section header over the shared private circles: rosters, epochs and a common encrypted feed.
  ///
  /// In en, this message translates to:
  /// **'Shared circles'**
  String get circlesSectionShared;

  /// Empty state of the local groups list, explaining what a group is.
  ///
  /// In en, this message translates to:
  /// **'No local groups yet. A group is a private address book of keys, kept in step across your devices.'**
  String get circlesLocalEmpty;

  /// Empty state of the shared circles list.
  ///
  /// In en, this message translates to:
  /// **'No shared circles yet. Create one to share encrypted posts with the keys you add.'**
  String get circlesSharedEmpty;

  /// Button opening the local group editor in create mode.
  ///
  /// In en, this message translates to:
  /// **'New local group'**
  String get circlesCreateLocal;

  /// Button opening the shared circle create screen.
  ///
  /// In en, this message translates to:
  /// **'New shared circle'**
  String get circlesCreateShared;

  /// Label of the name field in both the local group editor and the shared circle create form.
  ///
  /// In en, this message translates to:
  /// **'Name'**
  String get circlesNameLabel;

  /// Label for the people selected as members of a local group or shared circle.
  ///
  /// In en, this message translates to:
  /// **'Members'**
  String get circlesMembersLabel;

  /// Button that opens the people search picker for a circle member list.
  ///
  /// In en, this message translates to:
  /// **'Add person'**
  String get circlesAddPerson;

  /// Optional smart-group tag trust criterion.
  ///
  /// In en, this message translates to:
  /// **'Also include people I trust in these tags'**
  String get circlesTrustTagLabel;

  /// Hint for the smart-group trust tag.
  ///
  /// In en, this message translates to:
  /// **'e.g. gardening (optional)'**
  String get circlesTrustTagHint;

  /// Minimum viewer-relative trust required for smart membership.
  ///
  /// In en, this message translates to:
  /// **'Minimum tag trust: {percent}%'**
  String circlesTrustThreshold(int percent);

  /// Smart membership summary on a local group.
  ///
  /// In en, this message translates to:
  /// **'+ people trusted in #{tag} at {percent}% or more'**
  String circlesSmartGroupSummary(Object tag, int percent);

  /// Group author-filter section on tag feeds.
  ///
  /// In en, this message translates to:
  /// **'Restrict this tag to a group'**
  String get circlesGroupFilterLabel;

  /// Choice clearing a tag feed's group filter.
  ///
  /// In en, this message translates to:
  /// **'Everyone in this tag'**
  String get circlesNoGroupFilter;

  /// Number of explicit plus trust-derived members currently used by a group filter.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 effective member} other{{count} effective members}}'**
  String circlesEffectiveMemberCount(int count);

  /// Open a local group from the subscriptions group picker.
  ///
  /// In en, this message translates to:
  /// **'Open group'**
  String get circlesOpenGroup;

  /// Apply a local group as the current tag feed author filter.
  ///
  /// In en, this message translates to:
  /// **'Filter this tag by group'**
  String get circlesFilterByGroup;

  /// Subtitle of a circle or group row: the roster size in keys.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 member} other{{count} members}}'**
  String circlesMemberCount(num count);

  /// Hint inside the member-key editor field.
  ///
  /// In en, this message translates to:
  /// **'One 64-hex pubkey per line'**
  String get circlesMembersHint;

  /// Validation message for a member line that is not a 64-hex key; carries the offending text so the user can find the line.
  ///
  /// In en, this message translates to:
  /// **'Not a 64-hex pubkey: {key}'**
  String circlesInvalidPubkey(Object key);

  /// Validation message for a member key entered twice.
  ///
  /// In en, this message translates to:
  /// **'{key} is already in the list'**
  String circlesDuplicatePubkey(Object key);

  /// Save button of the local group editor.
  ///
  /// In en, this message translates to:
  /// **'Save'**
  String get circlesSave;

  /// Delete button of the local group editor; the write is a sync tombstone, so every device of this account stops listing the group.
  ///
  /// In en, this message translates to:
  /// **'Delete group'**
  String get circlesDelete;

  /// Title of the confirm dialog before a local group delete.
  ///
  /// In en, this message translates to:
  /// **'Delete this group?'**
  String get circlesDeleteConfirmTitle;

  /// Body of the confirm dialog: states the sync consequence and that delivered posts are not recalled.
  ///
  /// In en, this message translates to:
  /// **'The group and its member list are removed on this device and on your other devices. Posts already delivered to members are not recalled.'**
  String get circlesDeleteConfirmBody;

  /// Banner above the groups list when the sync plane holds conflicting records it did not merge; states the count honestly instead of hiding them.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{One conflicting record could not be applied.} other{{count} conflicting records could not be applied.}}'**
  String circlesConflictsWarning(num count);

  /// Tab of the local group detail showing the group members' PUBLIC posts (an author lens); never the private feed.
  ///
  /// In en, this message translates to:
  /// **'From group'**
  String get circlesLensTab;

  /// Empty state of the From group tab.
  ///
  /// In en, this message translates to:
  /// **'No public posts from these members.'**
  String get circlesLensEmpty;

  /// Overview choice showing every circle and local group.
  ///
  /// In en, this message translates to:
  /// **'All circles'**
  String get circlesAll;

  /// Back action from one circle to the overview.
  ///
  /// In en, this message translates to:
  /// **'All circles'**
  String get circlesBackToAll;

  /// Empty circle activity summary.
  ///
  /// In en, this message translates to:
  /// **'No circle activity yet.'**
  String get circlesNoActivity;

  /// Unread post/comment count on a circle activity card.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 new interaction} other{{count} new interactions}}'**
  String circlesUnreadCount(int count);

  /// Comment count on a circle activity card.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =1{1 comment} other{{count} comments}}'**
  String circlesCommentsCount(int count);

  /// Label before the last circle visit timestamp.
  ///
  /// In en, this message translates to:
  /// **'Last visited'**
  String get circlesLastVisited;

  /// Subscription settings section for shared circles.
  ///
  /// In en, this message translates to:
  /// **'Circle subscriptions'**
  String get circlesSubscriptionsSection;

  /// Notification mode selector for a circle.
  ///
  /// In en, this message translates to:
  /// **'Notifications'**
  String get circlesNotifyMode;

  /// Disable circle activity and reply alerts.
  ///
  /// In en, this message translates to:
  /// **'Off'**
  String get circlesNotifyOff;

  /// Show circle activity summaries in Home without per-reply alerts.
  ///
  /// In en, this message translates to:
  /// **'Home digest'**
  String get circlesNotifyDigest;

  /// Notify for replies and mentions in a circle.
  ///
  /// In en, this message translates to:
  /// **'Replies and mentions'**
  String get circlesNotifyReplies;

  /// Audience selector on the unified composer.
  ///
  /// In en, this message translates to:
  /// **'Audience'**
  String get circlesAudience;

  /// Public audience choice on the unified composer.
  ///
  /// In en, this message translates to:
  /// **'Public'**
  String get circlesAudiencePublic;

  /// Persistent consequence text under the composer's Public audience choice.
  ///
  /// In en, this message translates to:
  /// **'Anyone can read this post.'**
  String get circlesAudiencePublicHint;

  /// Persistent consequence text for a members-only circle audience.
  ///
  /// In en, this message translates to:
  /// **'Only members of this circle can read its content.'**
  String get circlesAudiencePrivateHint;

  /// Share a post to another circle.
  ///
  /// In en, this message translates to:
  /// **'Share to circle'**
  String get circlesShareToCircle;

  /// Share a circle post as a new public post.
  ///
  /// In en, this message translates to:
  /// **'Share publicly'**
  String get circlesShareToPublic;

  /// Per-circle policy controlling where posts may be forwarded.
  ///
  /// In en, this message translates to:
  /// **'Outbound sharing'**
  String get circlesOutboundTitle;

  /// Outbound sharing disabled for this circle.
  ///
  /// In en, this message translates to:
  /// **'Not allowed'**
  String get circlesOutboundDisabled;

  /// Allow forwarding only to other circles.
  ///
  /// In en, this message translates to:
  /// **'Other circles'**
  String get circlesOutboundCircles;

  /// Allow forwarding to circles and public feeds.
  ///
  /// In en, this message translates to:
  /// **'Other circles and public feeds'**
  String get circlesOutboundPublic;

  /// Confirmation title before publicly sharing a circle post.
  ///
  /// In en, this message translates to:
  /// **'Make this post public?'**
  String get circlesShareConfirmPublicTitle;

  /// Warning before making circle content public.
  ///
  /// In en, this message translates to:
  /// **'Text and media will be public. Circle name, roster, comments, ratings and encryption metadata are not included.'**
  String get circlesShareConfirmPublicBody;

  /// Error when outbound sharing is disabled by circle policy.
  ///
  /// In en, this message translates to:
  /// **'This circle does not allow outside sharing.'**
  String get circlesShareNoPermission;

  /// Destination selector when forwarding to another circle.
  ///
  /// In en, this message translates to:
  /// **'Destination circle'**
  String get circlesShareDestination;

  /// Confirmation after a post was forwarded.
  ///
  /// In en, this message translates to:
  /// **'Shared'**
  String get circlesShared;

  /// Honest confirmation when a public share was stored but relay publication failed.
  ///
  /// In en, this message translates to:
  /// **'Saved locally; relay publication is still pending.'**
  String get circlesShareOffline;

  /// Notification title for a reply in a circle.
  ///
  /// In en, this message translates to:
  /// **'commented in {circle}'**
  String circlesNotificationComment(Object circle);

  /// Notification title for a mention in a circle.
  ///
  /// In en, this message translates to:
  /// **'mentioned you in {circle}'**
  String circlesNotificationMention(Object circle);

  /// Section header over a shared circle's roster.
  ///
  /// In en, this message translates to:
  /// **'Members'**
  String get circlesMembersTitle;

  /// The circle detail's epochs line: both counters as the backend reports them, since staleness is judged from them.
  ///
  /// In en, this message translates to:
  /// **'Membership epoch {membershipEpoch} · key epoch {keyEpoch}'**
  String circlesEpochsLabel(Object keyEpoch, Object membershipEpoch);

  /// Line in the circle detail when the founder opted the circle's encrypted posts into public relay publication (ciphertext only).
  ///
  /// In en, this message translates to:
  /// **'Public mailbox on'**
  String get circlesPublicMailboxOn;

  /// Line in the circle detail when posts never touch a relay.
  ///
  /// In en, this message translates to:
  /// **'Public mailbox off'**
  String get circlesPublicMailboxOff;

  /// Button opening the add-member field; admins only.
  ///
  /// In en, this message translates to:
  /// **'Add member'**
  String get circlesAddMember;

  /// Per-member remove action; admins only, never offered for the founder.
  ///
  /// In en, this message translates to:
  /// **'Remove'**
  String get circlesRemoveMember;

  /// Confirmation after addMember lands.
  ///
  /// In en, this message translates to:
  /// **'Member added.'**
  String get circlesMemberAdded;

  /// Confirmation after removeMember lands.
  ///
  /// In en, this message translates to:
  /// **'Member removed.'**
  String get circlesMemberRemoved;

  /// Tab of the shared circle detail showing the circle's decrypted feed.
  ///
  /// In en, this message translates to:
  /// **'Posts'**
  String get circlesPostTab;

  /// Empty state of the shared circle feed.
  ///
  /// In en, this message translates to:
  /// **'No posts in this circle yet.'**
  String get circlesFeedEmpty;

  /// Button opening the shared-circle composer.
  ///
  /// In en, this message translates to:
  /// **'Post to circle'**
  String get circlesPostToCircle;

  /// Title of the shared circle create screen.
  ///
  /// In en, this message translates to:
  /// **'New shared circle'**
  String get circlesCreateTitle;

  /// Submit button of the shared circle create screen.
  ///
  /// In en, this message translates to:
  /// **'Create circle'**
  String get circlesCreateAction;

  /// Circle read-visibility selector.
  ///
  /// In en, this message translates to:
  /// **'Who can read'**
  String get circlesVisibilityLabel;

  /// Private circle visibility.
  ///
  /// In en, this message translates to:
  /// **'Members only'**
  String get circlesVisibilityPrivate;

  /// Public circle visibility.
  ///
  /// In en, this message translates to:
  /// **'Everyone (public)'**
  String get circlesVisibilityPublic;

  /// Explains public-circle read and restricted-write access.
  ///
  /// In en, this message translates to:
  /// **'Anyone can read. Only approved members can post and comment.'**
  String get circlesPublicReadHint;

  /// Role granted when an invitation is accepted.
  ///
  /// In en, this message translates to:
  /// **'Role after acceptance'**
  String get circlesInviteRole;

  /// Role that manages readers and writers, not content.
  ///
  /// In en, this message translates to:
  /// **'Membership manager'**
  String get circlesRoleManager;

  /// Role that can post and comment.
  ///
  /// In en, this message translates to:
  /// **'Writer'**
  String get circlesRoleWriter;

  /// Read-only circle role.
  ///
  /// In en, this message translates to:
  /// **'Reader'**
  String get circlesRoleReader;

  /// Heading for circle invitations and join requests.
  ///
  /// In en, this message translates to:
  /// **'Invitations & membership requests'**
  String get circlesMembershipTitle;

  /// Accept an invitation.
  ///
  /// In en, this message translates to:
  /// **'Accept'**
  String get circlesAccept;

  /// Decline an invitation or request.
  ///
  /// In en, this message translates to:
  /// **'Decline'**
  String get circlesDecline;

  /// Approve a membership request.
  ///
  /// In en, this message translates to:
  /// **'Approve'**
  String get circlesApprove;

  /// Action that sends a circle invitation.
  ///
  /// In en, this message translates to:
  /// **'Invite person'**
  String get circlesInviteAction;

  /// Confirmation after sending a circle invitation.
  ///
  /// In en, this message translates to:
  /// **'Invitation sent.'**
  String get circlesInviteSent;

  /// Action requesting write access to a public circle.
  ///
  /// In en, this message translates to:
  /// **'Request to participate'**
  String get circlesRequestMembership;

  /// Confirmation after requesting circle membership.
  ///
  /// In en, this message translates to:
  /// **'Membership request sent.'**
  String get circlesRequestSent;

  /// Read rejection for a private circle nonmember.
  ///
  /// In en, this message translates to:
  /// **'You are not a member of this private circle.'**
  String get circlesNotMember;

  /// Pending membership status.
  ///
  /// In en, this message translates to:
  /// **'pending'**
  String get circlesStatusPending;

  /// Accepted membership status awaiting convergence.
  ///
  /// In en, this message translates to:
  /// **'accepted'**
  String get circlesStatusAccepted;

  /// Declined membership status.
  ///
  /// In en, this message translates to:
  /// **'declined'**
  String get circlesStatusDeclined;

  /// Completed membership status.
  ///
  /// In en, this message translates to:
  /// **'completed'**
  String get circlesStatusCompleted;

  /// Heading for trust-assisted invitation candidates.
  ///
  /// In en, this message translates to:
  /// **'People you trust in these tags'**
  String get circlesTrustSuggestions;

  /// Empty trust-assisted invitation candidate state.
  ///
  /// In en, this message translates to:
  /// **'No candidates meet this threshold.'**
  String get circlesTrustNoSuggestions;

  /// Maximum trust score across selected tags.
  ///
  /// In en, this message translates to:
  /// **'{value}% trust'**
  String circlesTrustPercent(int value);

  /// Checkbox label for the founder's publicMailbox choice.
  ///
  /// In en, this message translates to:
  /// **'Public mailbox'**
  String get circlesPublicMailboxLabel;

  /// Explainer under the publicMailbox checkbox, honest about what publication does and does not expose.
  ///
  /// In en, this message translates to:
  /// **'On: faster recovery of missed encrypted posts, but relays can link the author, circle, timing and ciphertext, so membership may be inferred. Off: no public archive—better privacy, but slower offline catch-up through member delivery.'**
  String get circlesPublicMailboxHint;

  /// Title of the encrypted circle comment composer.
  ///
  /// In en, this message translates to:
  /// **'Comment privately'**
  String get circlesCommentTitle;

  /// Reply action on an encrypted circle post.
  ///
  /// In en, this message translates to:
  /// **'Reply'**
  String get circlesReply;

  /// Plain private repost action on a circle post.
  ///
  /// In en, this message translates to:
  /// **'Boost'**
  String get circlesBoost;

  /// Quote-with-commentary action on a circle post.
  ///
  /// In en, this message translates to:
  /// **'Quote'**
  String get circlesQuote;

  /// Compass rating action and confirmation for a circle post.
  ///
  /// In en, this message translates to:
  /// **'Rate privately'**
  String get circlesRate;

  /// Overline for a private repost.
  ///
  /// In en, this message translates to:
  /// **'Boosted in this circle'**
  String get circlesBoosted;

  /// Overline for a private quote post.
  ///
  /// In en, this message translates to:
  /// **'Quoted in this circle'**
  String get circlesQuoted;

  /// Aggregate private circle rating summary.
  ///
  /// In en, this message translates to:
  /// **'{count} private ratings · quality {quality} · agreement {agreement}'**
  String circlesRatingsSummary(int count, Object quality, Object agreement);

  /// The shared composer's audience line, naming the circle.
  ///
  /// In en, this message translates to:
  /// **'To {name}'**
  String circlesComposeAudienceShared(Object name);

  /// Placeholder on a private attachment while circle.media is fetching and decrypting.
  ///
  /// In en, this message translates to:
  /// **'Decrypting…'**
  String get circlesMediaDecrypting;

  /// Honest failure state of a private attachment: the engine refused or returned no bytes.
  ///
  /// In en, this message translates to:
  /// **'Cannot decrypt this attachment.'**
  String get circlesMediaUnavailable;

  /// Title of the multidevice enrollment, sync, and recovery screen.
  ///
  /// In en, this message translates to:
  /// **'Devices & sync'**
  String get devicesTitle;

  /// Heading explaining replicated social-account enrollment.
  ///
  /// In en, this message translates to:
  /// **'One account on every device'**
  String get devicesSameAccountTitle;

  /// Instructions for enrolling another interactive device with the same social key.
  ///
  /// In en, this message translates to:
  /// **'Restore the same recovery phrase or encrypted backup on each device. Each device seals the social key with its own passphrase and can post offline.'**
  String get devicesSameAccountBody;

  /// Reassurance that offline authoring needs no online remote signer.
  ///
  /// In en, this message translates to:
  /// **'No master device is required for signing.'**
  String get devicesNoRemoteSigner;

  /// Heading for the encrypted family-sync explanation.
  ///
  /// In en, this message translates to:
  /// **'Best-effort synchronization'**
  String get devicesSyncTitle;

  /// Explains which data uses relay sync versus self-encrypted sync and its eventual consistency.
  ///
  /// In en, this message translates to:
  /// **'Public posts sync through relays. Drafts, outbox events, subscriptions, settings, and local groups use self-encrypted envelopes. Delivery is eventual, not instant.'**
  String get devicesSyncBody;

  /// Section label for the current installation identity.
  ///
  /// In en, this message translates to:
  /// **'This device'**
  String get devicesThisDevice;

  /// Heading for interactive devices discovered through account sync records.
  ///
  /// In en, this message translates to:
  /// **'Account devices'**
  String get devicesAccountDevicesTitle;

  /// Explains account-device discovery and the last-seen evidence boundary.
  ///
  /// In en, this message translates to:
  /// **'Devices appear after their first accepted sync record. Last seen is sync activity, not online presence.'**
  String get devicesDiscoveryBody;

  /// Device produced an accepted sync record within the recent window.
  ///
  /// In en, this message translates to:
  /// **'Recent sync'**
  String get devicesRecentSync;

  /// Device has not produced a recent sync record; not an offline claim.
  ///
  /// In en, this message translates to:
  /// **'Stale sync'**
  String get devicesStaleSync;

  /// Device has conflicting sync revisions visible locally.
  ///
  /// In en, this message translates to:
  /// **'Sync conflicts need review'**
  String get devicesSyncAttention;

  /// Known installation without accepted sync records.
  ///
  /// In en, this message translates to:
  /// **'Registered; no sync yet'**
  String get devicesRegistered;

  /// Label before the latest accepted sync record timestamp.
  ///
  /// In en, this message translates to:
  /// **'Last sync:'**
  String get devicesLastSync;

  /// Device has no accepted sync records.
  ///
  /// In en, this message translates to:
  /// **'No sync records yet'**
  String get devicesNoSyncYet;

  /// Latest sync stream and revision for a device.
  ///
  /// In en, this message translates to:
  /// **'{stream} · revision {revision}'**
  String devicesLastRecord(String stream, int revision);

  /// Number of visible sync conflicts for a device.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} conflict} other{{count} conflicts}}'**
  String devicesConflictCount(int count);

  /// Open the canonical-versus-conflicting sync record inspector.
  ///
  /// In en, this message translates to:
  /// **'Review sync conflicts'**
  String get devicesReviewConflicts;

  /// Explains conflict history and the non-destructive review action.
  ///
  /// In en, this message translates to:
  /// **'A conflict is another revision for the same stream and record. It is evidence, not automatically a current failure. Compare the records; marking reviewed only clears the warning on this device.'**
  String get devicesConflictIntro;

  /// Empty sync conflict inspector.
  ///
  /// In en, this message translates to:
  /// **'No sync conflicts.'**
  String get devicesNoConflicts;

  /// Conflict has been marked reviewed locally.
  ///
  /// In en, this message translates to:
  /// **'Reviewed'**
  String get devicesReviewed;

  /// Device and revision label in the conflict inspector.
  ///
  /// In en, this message translates to:
  /// **'{device} · revision {revision}'**
  String devicesConflictRevision(String device, int revision);

  /// Heading above the currently accepted sync record.
  ///
  /// In en, this message translates to:
  /// **'Current canonical record'**
  String get devicesCanonicalRecord;

  /// Heading above the alternate conflicting sync record.
  ///
  /// In en, this message translates to:
  /// **'Conflicting record'**
  String get devicesConflictingRecord;

  /// Clears one conflict warning locally without choosing or deleting content.
  ///
  /// In en, this message translates to:
  /// **'Mark reviewed'**
  String get devicesMarkReviewed;

  /// Conflict has no current canonical comparison record.
  ///
  /// In en, this message translates to:
  /// **'No canonical record is stored.'**
  String get devicesNoCanonical;

  /// Marks a deleted sync record revision.
  ///
  /// In en, this message translates to:
  /// **'Tombstone revision'**
  String get devicesConflictDeleted;

  /// Label above the stable random installation identifier used to merge sync revisions.
  ///
  /// In en, this message translates to:
  /// **'Sync installation ID'**
  String get devicesIdLabel;

  /// Button opening recovery phrase and encrypted-backup transfer tools.
  ///
  /// In en, this message translates to:
  /// **'Open key transfer'**
  String get devicesKeyTransferAction;

  /// Button opening local groups and shared circles.
  ///
  /// In en, this message translates to:
  /// **'Manage circles'**
  String get devicesCirclesAction;

  /// Heading for interactive and availability device recovery instructions.
  ///
  /// In en, this message translates to:
  /// **'Lost or compromised device'**
  String get devicesLossTitle;

  /// Honest recovery consequence for losing an interactive device with the replicated social key.
  ///
  /// In en, this message translates to:
  /// **'An interactive device holds the social key. If it may be compromised, rotate the social account and future circle keys. Roster revocation alone cannot stop its copied key.'**
  String get devicesInteractiveLossBody;

  /// Recovery consequence for a resource-only availability node.
  ///
  /// In en, this message translates to:
  /// **'An availability node has only an independent resource key. Revoking its roster entry blocks future family service without rotating the social account.'**
  String get devicesHeadlessLossBody;

  /// Loading state for the current sync installation ID.
  ///
  /// In en, this message translates to:
  /// **'Loading device information…'**
  String get devicesLoading;

  /// Error state when sync installation information cannot be read.
  ///
  /// In en, this message translates to:
  /// **'Could not load device information.'**
  String get devicesLoadFailed;

  /// Button opening the encrypted-backup QR for enrolling another device.
  ///
  /// In en, this message translates to:
  /// **'Show device QR'**
  String get devicesShowQrAction;

  /// Title of the encrypted-backup QR screen.
  ///
  /// In en, this message translates to:
  /// **'Device enrollment QR'**
  String get deviceQrTitle;

  /// Explains choosing a backup password; the password is not inside the QR.
  ///
  /// In en, this message translates to:
  /// **'Choose a password for the encrypted backup. It never leaves this device in the QR — the other device asks for it separately.'**
  String get deviceQrPasswordBody;

  /// Helper under the backup password field: separate from the sealing passphrase, retyped on the other device.
  ///
  /// In en, this message translates to:
  /// **'Not the passphrase on this device. You will type it again on the other device.'**
  String get deviceQrPasswordHelper;

  /// Button that seals the key and renders the QR.
  ///
  /// In en, this message translates to:
  /// **'Show QR'**
  String get deviceQrShowAction;

  /// Button hiding the QR and returning to the password form.
  ///
  /// In en, this message translates to:
  /// **'Enter a new password'**
  String get deviceQrHideAction;

  /// Heading over the enrollment steps for the other device.
  ///
  /// In en, this message translates to:
  /// **'On the other device'**
  String get deviceQrInstructionsTitle;

  /// Step-by-step instructions for scanning this QR on the other device.
  ///
  /// In en, this message translates to:
  /// **'Install the app, then at the account screen choose Import encrypted backup, tap Scan QR, and point the camera at this code. Enter the backup password and choose a passphrase for that device.'**
  String get deviceQrInstructionsBody;

  /// Warning that the QR holds the encrypted key.
  ///
  /// In en, this message translates to:
  /// **'The QR contains the encrypted account key. Anyone who scans it and knows the password can take over the account — show it only to your own device.'**
  String get deviceQrWarning;

  /// Button opening the camera to scan an encrypted backup QR on the import form.
  ///
  /// In en, this message translates to:
  /// **'Scan QR'**
  String get accountGateScanQrAction;

  /// Error shown when a connected-moderation write fails.
  ///
  /// In en, this message translates to:
  /// **'Action failed: {error}'**
  String connectedActionFailed(Object error);

  /// Settings section for curated lists and custom label responses.
  ///
  /// In en, this message translates to:
  /// **'Connected moderation'**
  String get connectedModerationSettings;

  /// Title of the viewer-relative account evidence surface.
  ///
  /// In en, this message translates to:
  /// **'Network context'**
  String get networkContextTitle;

  /// Subtitle explaining that the account network-context card opens named evidence.
  ///
  /// In en, this message translates to:
  /// **'Inspect the evidence and who supplied it'**
  String get networkContextOpen;

  /// Honest empty account-network state; does not call the account untrusted.
  ///
  /// In en, this message translates to:
  /// **'No trusted connections observed'**
  String get networkContextNone;

  /// Count of trusted accounts following this account; follows mean interest, not endorsement.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} trusted follow} other{{count} trusted follows}}'**
  String networkContextFollows(num count);

  /// Count of trusted accounts vouching for this account's moderation judgment.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} flagging-judgment vouch} other{{count} flagging-judgment vouches}}'**
  String networkContextVouches(num count);

  /// Trusted and observed counts for real-person attestations.
  ///
  /// In en, this message translates to:
  /// **'Real-person attestation: {trusted} trusted / {observed} observed'**
  String networkContextAttestations(Object observed, Object trusted);

  /// Count of direct trusted person reports, separate from curator endorsements.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} direct trusted report} other{{count} direct trusted reports}}'**
  String networkContextReports(num count);

  /// Count of trusted disagreement votes across direct reports.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} disagreement} other{{count} disagreements}}'**
  String networkContextDisagreements(num count);

  /// Count of subscribed curated lists containing this account.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{Included in {count} curated list you follow} other{Included in {count} curated lists you follow}}'**
  String networkContextLists(num count);

  /// Viewer-relative graph distance for one evidence supplier.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, =0{Trusted outside the follow graph} =1{Direct follow} =2{Two follow hops} other{{count} follow hops}}'**
  String networkContextDistance(num count);

  /// Heading for follows, vouches, real-person attestations, and first observation.
  ///
  /// In en, this message translates to:
  /// **'Positive connections'**
  String get networkPositiveConnections;

  /// Local first-observation date, explicitly not an account creation claim.
  ///
  /// In en, this message translates to:
  /// **'First observed on this device: {date}'**
  String networkContextFirstSeen(Object date);

  /// Honest missing local first-observation state.
  ///
  /// In en, this message translates to:
  /// **'First observed on this device: unknown'**
  String get networkContextFirstSeenUnknown;

  /// Heading for direct person reports rather than list endorsements.
  ///
  /// In en, this message translates to:
  /// **'Direct reports'**
  String get networkDirectReports;

  /// Explains the direct-report evidence class.
  ///
  /// In en, this message translates to:
  /// **'Reports and their evidence, independent of list curation'**
  String get networkReportsNotEndorsements;

  /// Empty direct-report state.
  ///
  /// In en, this message translates to:
  /// **'No trusted direct reports observed'**
  String get networkNoTrustedReports;

  /// Trusted vote counts on one direct person report.
  ///
  /// In en, this message translates to:
  /// **'{agree} agree · {disagree} disagree'**
  String networkReportVotes(Object agree, Object disagree);

  /// Heading for curated-list entries, separate from direct reports.
  ///
  /// In en, this message translates to:
  /// **'Curator endorsements'**
  String get networkListEndorsements;

  /// Explains why list citations are not added to direct report counts.
  ///
  /// In en, this message translates to:
  /// **'List inclusion is curation, not another independent report'**
  String get networkEndorsementsSeparate;

  /// Empty curated-list endorsement state.
  ///
  /// In en, this message translates to:
  /// **'No curated-list entries observed'**
  String get networkNoListEndorsements;

  /// The viewer subscribes to this curated list.
  ///
  /// In en, this message translates to:
  /// **'subscribed'**
  String get networkListSubscribed;

  /// The list is held but not subscribed.
  ///
  /// In en, this message translates to:
  /// **'observed'**
  String get networkListObserved;

  /// Heading for viewer-local list overrides.
  ///
  /// In en, this message translates to:
  /// **'Local list rules'**
  String get networkLocalListRules;

  /// Toggle preventing every curated-list hide or collapse effect for this account.
  ///
  /// In en, this message translates to:
  /// **'Exclude this account from list effects'**
  String get networkListException;

  /// Explains that target exceptions suppress effects, not evidence.
  ///
  /// In en, this message translates to:
  /// **'Reports and list entries remain visible as evidence; only their local presentation effects stop.'**
  String get networkListExceptionExplainer;

  /// Title of one canonical account-report thread.
  ///
  /// In en, this message translates to:
  /// **'Report and evidence'**
  String get reportDetailTitle;

  /// Held vote counts in report detail.
  ///
  /// In en, this message translates to:
  /// **'{agree} agree · {disagree} disagree'**
  String reportDetailVotes(Object agree, Object disagree);

  /// Cast an agree vote on a person report.
  ///
  /// In en, this message translates to:
  /// **'Agree'**
  String get reportAgree;

  /// Cast a disagreement vote on a person report.
  ///
  /// In en, this message translates to:
  /// **'Disagree'**
  String get reportDisagree;

  /// Action proposing an existing report to curated lists.
  ///
  /// In en, this message translates to:
  /// **'Propose to list'**
  String get reportProposeToList;

  /// Action adding held posts to the same report evidence thread.
  ///
  /// In en, this message translates to:
  /// **'Add evidence'**
  String get reportAddEvidence;

  /// Action available only to the reported account's own key.
  ///
  /// In en, this message translates to:
  /// **'Respond as reported account'**
  String get reportRespond;

  /// Title of the subject-response composer.
  ///
  /// In en, this message translates to:
  /// **'Public subject response'**
  String get reportResponseTitle;

  /// Input hint for the reported account's public response.
  ///
  /// In en, this message translates to:
  /// **'Explain your response to this report'**
  String get reportResponseHint;

  /// Heading for held evidence posts attached to the report.
  ///
  /// In en, this message translates to:
  /// **'Evidence'**
  String get reportEvidenceTitle;

  /// Empty report-evidence state.
  ///
  /// In en, this message translates to:
  /// **'No held evidence posts are linked to this report.'**
  String get reportEvidenceEmpty;

  /// Heading for public responses by the reported account.
  ///
  /// In en, this message translates to:
  /// **'Subject responses'**
  String get reportResponsesTitle;

  /// Empty subject-response state.
  ///
  /// In en, this message translates to:
  /// **'No subject responses observed.'**
  String get reportResponsesEmpty;

  /// Heading for lists referencing this exact report.
  ///
  /// In en, this message translates to:
  /// **'Curated-list citations'**
  String get reportListCitations;

  /// Empty list-citation state.
  ///
  /// In en, this message translates to:
  /// **'No current curated list references this report.'**
  String get reportListCitationsEmpty;

  /// Heading for add/remove proposals referencing this report.
  ///
  /// In en, this message translates to:
  /// **'List proposals'**
  String get reportListProposals;

  /// Action opening the viewer-local label effect override.
  ///
  /// In en, this message translates to:
  /// **'Change my response'**
  String get labelChangeResponse;

  /// Title of the custom-label meaning and recommendation editor.
  ///
  /// In en, this message translates to:
  /// **'Custom label definition'**
  String get labelDefinitionTitle;

  /// Explains custom-label definitions without a new report type.
  ///
  /// In en, this message translates to:
  /// **'Describe a behavioral claim and recommend a local response. Reporters keep using the ordinary signed label and evidence flow.'**
  String get labelDefinitionExplainer;

  /// Open-vocabulary value stored on signed labels.
  ///
  /// In en, this message translates to:
  /// **'Wire value'**
  String get labelValueLabel;

  /// Example machine-readable value in the custom-label editor.
  ///
  /// In en, this message translates to:
  /// **'vatnik'**
  String get labelValueHint;

  /// Human-readable custom-label name.
  ///
  /// In en, this message translates to:
  /// **'Display name'**
  String get labelDisplayNameLabel;

  /// Custom-label description field.
  ///
  /// In en, this message translates to:
  /// **'Precise meaning'**
  String get labelDescriptionLabel;

  /// Hint encouraging behavioral rather than identity-based moderation definitions.
  ///
  /// In en, this message translates to:
  /// **'Describe observable behavior, not nationality or disagreement'**
  String get labelDescriptionHint;

  /// Field telling reporters what evidence this custom label needs.
  ///
  /// In en, this message translates to:
  /// **'Evidence guidance'**
  String get labelEvidenceGuidanceLabel;

  /// Hint for the custom-label evidence-requirements field.
  ///
  /// In en, this message translates to:
  /// **'What should a reporter demonstrate?'**
  String get labelEvidenceGuidanceHint;

  /// Target types this custom label can describe.
  ///
  /// In en, this message translates to:
  /// **'Valid targets'**
  String get labelTargetsLabel;

  /// Localized custom-label target name.
  ///
  /// In en, this message translates to:
  /// **'{target, select, person{Account} post{Post} media{Media} object{Link object} other{{target}}}'**
  String labelTargetName(String target);

  /// Label author's recommended local presentation effect.
  ///
  /// In en, this message translates to:
  /// **'Recommended response'**
  String get labelRecommendedEffect;

  /// Optional comma-separated tags limiting a label effect.
  ///
  /// In en, this message translates to:
  /// **'Tag scopes'**
  String get labelTagScopesLabel;

  /// Tag-scope input hint.
  ///
  /// In en, this message translates to:
  /// **'politics, news (empty means everywhere)'**
  String get labelTagScopesHint;

  /// Heading for the plain-language custom-effect preview.
  ///
  /// In en, this message translates to:
  /// **'Effect preview'**
  String get labelEffectPreviewTitle;

  /// Safety explanation under the custom-label recommendation editor.
  ///
  /// In en, this message translates to:
  /// **'This is a recommendation, never a command. Other readers keep their own settings, trust thresholds, and overrides. It cannot block storage or purge content.'**
  String get labelRecommendationWarning;

  /// No presentation action beyond a label badge.
  ///
  /// In en, this message translates to:
  /// **'Badge only'**
  String get labelEffectBadge;

  /// Blur matching content until revealed.
  ///
  /// In en, this message translates to:
  /// **'Blur'**
  String get labelEffectBlur;

  /// Collapse matching content behind a reveal control.
  ///
  /// In en, this message translates to:
  /// **'Collapse'**
  String get labelEffectCollapse;

  /// Hide matching content from ordinary feeds without deleting it.
  ///
  /// In en, this message translates to:
  /// **'Hide matching content'**
  String get labelEffectHide;

  /// Hide the reported account's posts from ordinary feeds.
  ///
  /// In en, this message translates to:
  /// **'Hide author\'\'s posts'**
  String get labelEffectHideAuthor;

  /// Remove the author's posts only from selected tag feeds.
  ///
  /// In en, this message translates to:
  /// **'Hide author in selected tags'**
  String get labelEffectHideAuthorTag;

  /// Detach matching content from selected tag feeds.
  ///
  /// In en, this message translates to:
  /// **'Remove from selected tag feeds'**
  String get labelEffectDetach;

  /// Scope text used when no tags limit an effect.
  ///
  /// In en, this message translates to:
  /// **'all feeds'**
  String get labelEffectEverywhere;

  /// Preview for badge-only effect.
  ///
  /// In en, this message translates to:
  /// **'The label renders as evidence only; no content is hidden or blurred.'**
  String get labelPreviewBadge;

  /// Preview for blur effect.
  ///
  /// In en, this message translates to:
  /// **'Matching content is blurred until revealed. Scope: {scope}.'**
  String labelPreviewBlur(Object scope);

  /// Preview for collapse effect.
  ///
  /// In en, this message translates to:
  /// **'Matching rows stay in place behind a reveal control. Scope: {scope}.'**
  String labelPreviewCollapse(Object scope);

  /// Preview for non-destructive hide effect.
  ///
  /// In en, this message translates to:
  /// **'Matching content leaves ordinary feeds but remains directly retrievable and logged. Scope: {scope}.'**
  String labelPreviewHide(Object scope);

  /// Preview for account-level hide effect.
  ///
  /// In en, this message translates to:
  /// **'The reported account\'\'s posts leave ordinary feeds; the profile and report thread remain accessible. Scope: {scope}.'**
  String labelPreviewHideAuthor(Object scope);

  /// Preview for tag-scoped account hiding.
  ///
  /// In en, this message translates to:
  /// **'The reported account\'\'s posts leave only the selected tag feeds: {scope}.'**
  String labelPreviewHideAuthorTag(Object scope);

  /// Preview for tag detachment.
  ///
  /// In en, this message translates to:
  /// **'Matching content leaves only the selected tag feeds: {scope}.'**
  String labelPreviewDetach(Object scope);

  /// Title of the viewer-local response editor for one label.
  ///
  /// In en, this message translates to:
  /// **'My response to {value}'**
  String labelResponseTitle(Object value);

  /// Explains local effect precedence.
  ///
  /// In en, this message translates to:
  /// **'Your override always wins over the label author\'s or curator\'s recommendation. Reports and evidence do not change.'**
  String get labelResponseExplainer;

  /// Action editing your own custom-label definition.
  ///
  /// In en, this message translates to:
  /// **'Edit definition'**
  String get labelEditDefinition;

  /// Viewer-local effect selection field.
  ///
  /// In en, this message translates to:
  /// **'My response'**
  String get labelMyResponse;

  /// Reset a label to its trusted recommended effect.
  ///
  /// In en, this message translates to:
  /// **'Use recommendation'**
  String get labelUseRecommendation;

  /// Explains default trusted-definition resolution.
  ///
  /// In en, this message translates to:
  /// **'A single unambiguous trusted recommendation applies. Unknown or conflicting recommendations stay badge-only.'**
  String get labelResponseDefaultPreview;

  /// Moderation-settings heading for custom definitions and overrides.
  ///
  /// In en, this message translates to:
  /// **'Custom label responses'**
  String get labelResponsesSettingsTitle;

  /// Subtitle for custom-label response settings.
  ///
  /// In en, this message translates to:
  /// **'Review definitions, adopt recommendations, or choose your own reversible effect.'**
  String get labelResponsesSettingsSubtitle;

  /// Empty custom-label settings state.
  ///
  /// In en, this message translates to:
  /// **'No custom label definitions observed yet.'**
  String get labelResponsesEmpty;

  /// Title of the shareable curated-list index.
  ///
  /// In en, this message translates to:
  /// **'Curated moderation lists'**
  String get curatedListsTitle;

  /// Settings navigation subtitle for curated lists.
  ///
  /// In en, this message translates to:
  /// **'Accountable curation over the same public reports and evidence'**
  String get curatedListsSettingsSubtitle;

  /// Empty curated-list index state.
  ///
  /// In en, this message translates to:
  /// **'No curated lists observed'**
  String get curatedListsEmpty;

  /// Explains how to start using curated lists.
  ///
  /// In en, this message translates to:
  /// **'Create a list to review existing account reports. Other people can propose entries, fork it, and choose their own local response.'**
  String get curatedListsEmptyExplainer;

  /// Current curated-list entry count.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} listed report} other{{count} listed reports}}'**
  String curatedListEntriesCount(num count);

  /// Current local policy shown on a list card.
  ///
  /// In en, this message translates to:
  /// **'Local policy: {policy}'**
  String curatedListSubscription(Object policy);

  /// Create-list title and tooltip.
  ///
  /// In en, this message translates to:
  /// **'Create curated list'**
  String get listCreateTitle;

  /// Edit-list title.
  ///
  /// In en, this message translates to:
  /// **'Edit curated list'**
  String get listEditTitle;

  /// Fork-list title.
  ///
  /// In en, this message translates to:
  /// **'Fork curated list'**
  String get listForkTitle;

  /// Curated-list name field.
  ///
  /// In en, this message translates to:
  /// **'List name'**
  String get listNameLabel;

  /// Curated-list scope field.
  ///
  /// In en, this message translates to:
  /// **'Declared scope'**
  String get listScopeLabel;

  /// Curated-list scope input hint.
  ///
  /// In en, this message translates to:
  /// **'For example: documented coordinated spam, not disliked opinions'**
  String get listScopeHint;

  /// Curated-list review-policy field.
  ///
  /// In en, this message translates to:
  /// **'Review policy'**
  String get listPolicyLabel;

  /// Curated-list review-policy input hint.
  ///
  /// In en, this message translates to:
  /// **'What evidence is required for inclusion and removal?'**
  String get listPolicyHint;

  /// Explains list curation and viewer-local enforcement.
  ///
  /// In en, this message translates to:
  /// **'The list is a signed editorial view. Subscribers choose annotation, collapse, hide, or evidence-only locally; nobody gains network-wide removal authority.'**
  String get listLocalAuthorityExplainer;

  /// Title of the curated-list multi-select picker.
  ///
  /// In en, this message translates to:
  /// **'Propose report to lists'**
  String get listPickerTitle;

  /// Empty list-picker state.
  ///
  /// In en, this message translates to:
  /// **'No lists are available yet. Create or fetch a curated list first.'**
  String get listPickerEmpty;

  /// Title of one curated-list detail screen.
  ///
  /// In en, this message translates to:
  /// **'Curated list'**
  String get curatedListDetailTitle;

  /// Link to the upstream list coordinate.
  ///
  /// In en, this message translates to:
  /// **'Forked from'**
  String get curatedListForkedFrom;

  /// Viewer-local list subscription policy field.
  ///
  /// In en, this message translates to:
  /// **'My policy for this list'**
  String get curatedListLocalPolicy;

  /// Explains local precedence over curated lists.
  ///
  /// In en, this message translates to:
  /// **'Personal verdicts and target exceptions override list effects.'**
  String get curatedListLocalPolicyExplainer;

  /// No local subscription to the list.
  ///
  /// In en, this message translates to:
  /// **'Not subscribed'**
  String get listPolicyOff;

  /// List appears as evidence without feed effects.
  ///
  /// In en, this message translates to:
  /// **'Evidence only'**
  String get listPolicyEvidence;

  /// List entries annotate accounts without hiding or collapsing.
  ///
  /// In en, this message translates to:
  /// **'Annotate'**
  String get listPolicyAnnotate;

  /// Collapse listed accounts' posts behind a reveal.
  ///
  /// In en, this message translates to:
  /// **'Collapse'**
  String get listPolicyCollapse;

  /// Hide listed accounts' posts locally without deleting them.
  ///
  /// In en, this message translates to:
  /// **'Hide'**
  String get listPolicyHide;

  /// Action opening the ordinary account-report composer with this list preselected.
  ///
  /// In en, this message translates to:
  /// **'Report and propose account'**
  String get listAddAccount;

  /// Title of the account-key input used by list-driven reporting.
  ///
  /// In en, this message translates to:
  /// **'Account to report'**
  String get listAddAccountTitle;

  /// Account-key input hint.
  ///
  /// In en, this message translates to:
  /// **'Paste npub or hex pubkey'**
  String get listAddAccountHint;

  /// Action forking this list under the viewer's key.
  ///
  /// In en, this message translates to:
  /// **'Fork'**
  String get listForkAction;

  /// Action editing the curator's own list metadata.
  ///
  /// In en, this message translates to:
  /// **'Edit'**
  String get listEditAction;

  /// Empty current-list entry state.
  ///
  /// In en, this message translates to:
  /// **'No accepted entries. Reports can still exist independently and be proposed below.'**
  String get curatedListEntriesEmpty;

  /// Open the original report and evidence thread.
  ///
  /// In en, this message translates to:
  /// **'Open report'**
  String get curatedListOpenReport;

  /// Create a public removal proposal instead of silently deleting an entry.
  ///
  /// In en, this message translates to:
  /// **'Propose removal'**
  String get curatedListProposeRemoval;

  /// Pending list-proposal count.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} pending proposal} other{{count} pending proposals}}'**
  String curatedListPendingProposals(num count);

  /// Empty pending-proposal state.
  ///
  /// In en, this message translates to:
  /// **'No pending proposals.'**
  String get curatedListNoPending;

  /// Curator accepts a list proposal.
  ///
  /// In en, this message translates to:
  /// **'Accept'**
  String get curatedListAccept;

  /// Curator rejects a list proposal without deleting its report.
  ///
  /// In en, this message translates to:
  /// **'Reject'**
  String get curatedListReject;

  /// Heading for decided list proposals.
  ///
  /// In en, this message translates to:
  /// **'Decisions'**
  String get curatedListDecisions;

  /// Proposal accepted state.
  ///
  /// In en, this message translates to:
  /// **'Accepted'**
  String get curatedListAccepted;

  /// Proposal rejected state emphasizing report preservation.
  ///
  /// In en, this message translates to:
  /// **'Rejected; report remains independent'**
  String get curatedListRejected;

  /// Heading for signed list revisions and diffs.
  ///
  /// In en, this message translates to:
  /// **'Revision history'**
  String get curatedListRevisionHistory;

  /// Added and removed entry counts between adjacent revisions.
  ///
  /// In en, this message translates to:
  /// **'+{added} / -{removed} entries'**
  String curatedListRevisionDiff(Object added, Object removed);

  /// Revision diff with no membership changes.
  ///
  /// In en, this message translates to:
  /// **'Metadata-only revision; entry membership is unchanged.'**
  String get curatedListMetadataOnly;

  /// Optional list-proposal affordance in the existing account-report composer.
  ///
  /// In en, this message translates to:
  /// **'Also propose to curated lists'**
  String get moderationProposeLists;

  /// Selected list count in the report composer.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{Propose to {count} list after reporting} other{Propose to {count} lists after reporting}}'**
  String moderationProposeListsSelected(num count);

  /// Explains report publication versus list acceptance.
  ///
  /// In en, this message translates to:
  /// **'The report is public either way. List acceptance is a separate curator decision.'**
  String get moderationProposeListsExplainer;

  /// Honest partial-success error after report publication.
  ///
  /// In en, this message translates to:
  /// **'Report published, but list proposal failed: {error}'**
  String moderationReportProposalFailed(Object error);

  /// Collapsed-post placeholder explaining local reversible presentation.
  ///
  /// In en, this message translates to:
  /// **'Collapsed by your moderation settings. The post is still held and can be revealed.'**
  String get postCollapsedByPolicy;

  /// Clear the current activity filter and show all sections.
  ///
  /// In en, this message translates to:
  /// **'All activity'**
  String get profileActivityAll;

  /// Tooltip on an activity stat card that opens a filtered list.
  ///
  /// In en, this message translates to:
  /// **'Show only {label}'**
  String profileActivityFilterTooltip(Object label);

  /// Empty mutual-connections filter result.
  ///
  /// In en, this message translates to:
  /// **'No mutual connections stored on this device.'**
  String get profileNoMutuals;

  /// Empty recent-posts filter result.
  ///
  /// In en, this message translates to:
  /// **'No recent posts stored on this device.'**
  String get profileNoPosts;

  /// Title of the resource sharing and availability console.
  ///
  /// In en, this message translates to:
  /// **'Sharing & availability'**
  String get sharingTitle;

  /// Subtitle of the simplified sharing settings destination.
  ///
  /// In en, this message translates to:
  /// **'Retention, storage, network budgets, and availability'**
  String get sharingSettingsSubtitle;

  /// Plain-language distinction between resource serving and social publication at the top of Sharing & availability.
  ///
  /// In en, this message translates to:
  /// **'Serve cached events and media to others under your storage and bandwidth rules. This does not change who can read your posts or publish your private settings.'**
  String get sharingOverviewIntro;

  /// Sharing overview tab.
  ///
  /// In en, this message translates to:
  /// **'Overview'**
  String get sharingTabOverview;

  /// Simple retention and storage tab.
  ///
  /// In en, this message translates to:
  /// **'Storage'**
  String get sharingTabStorage;

  /// Simple traffic, bandwidth, and metered-data tab.
  ///
  /// In en, this message translates to:
  /// **'Network'**
  String get sharingTabNetwork;

  /// Heading for common retention controls.
  ///
  /// In en, this message translates to:
  /// **'Retention & storage'**
  String get sharingStorageTitle;

  /// Explains post-age and combined logical-cache controls without claiming a physical app-size cap.
  ///
  /// In en, this message translates to:
  /// **'Choose how long cached posts stay and the combined size of cached event content and evictable media. Your own and protected content is excluded.'**
  String get sharingStorageIntro;

  /// Combined signed-event-content and evictable-media byte limit, excluding protected content and database overhead.
  ///
  /// In en, this message translates to:
  /// **'Total evictable cache limit'**
  String get sharingStorageTotalLimit;

  /// Opens existing person/tag retention override management.
  ///
  /// In en, this message translates to:
  /// **'Per-person and per-tag overrides'**
  String get sharingStorageOverrides;

  /// A retention or media limit is unset.
  ///
  /// In en, this message translates to:
  /// **'No limit'**
  String get sharingNoLimit;

  /// Configured maximum post age in days.
  ///
  /// In en, this message translates to:
  /// **'{count, plural, one{{count} day} other{{count} days}}'**
  String sharingRetentionDays(int count);

  /// Help for the simple per-person or per-tag post-age dialog.
  ///
  /// In en, this message translates to:
  /// **'Keep posts up to this age. For about four months, use 120 days. Blank applies no age limit; existing item limits still apply.'**
  String get sharingStorageAgeHelp;

  /// Input label for the combined event-content and media cache cap.
  ///
  /// In en, this message translates to:
  /// **'Total evictable cache (MiB)'**
  String get sharingStorageTotalField;

  /// Help that precisely states the combined cache cap and its physical-accounting exclusions.
  ///
  /// In en, this message translates to:
  /// **'Combined signed-event content and evictable media in MiB. Blank means unlimited. Own/protected content, indexes, and database overhead are excluded, so this is a logical cache budget rather than a hard physical disk-size cap.'**
  String get sharingStorageTotalHelp;

  /// Heading for the simple upload-rate control.
  ///
  /// In en, this message translates to:
  /// **'Sharing bandwidth'**
  String get sharingBandwidthTitle;

  /// Explains sharing upload bandwidth versus total traffic.
  ///
  /// In en, this message translates to:
  /// **'Blank = unmanaged. Limits uploads to peers; the total daily traffic cap below still applies.'**
  String get sharingUploadRateHint;

  /// Sharing upload-rate field in kibibytes per second.
  ///
  /// In en, this message translates to:
  /// **'Upload limit (KiB/s)'**
  String get sharingUploadRateKb;

  /// Validation for the simple sharing upload-rate field.
  ///
  /// In en, this message translates to:
  /// **'Enter a non-negative whole number, or leave blank.'**
  String get sharingUploadRateInvalid;

  /// Save only the sharing upload-rate change while preserving existing rules.
  ///
  /// In en, this message translates to:
  /// **'Save bandwidth'**
  String get sharingSaveBandwidth;

  /// Reset sharing rules and upload bandwidth to defaults.
  ///
  /// In en, this message translates to:
  /// **'Reset sharing defaults'**
  String get sharingResetDefaults;

  /// Confirmation that precisely scopes the sharing reset.
  ///
  /// In en, this message translates to:
  /// **'Replace sharing rules and upload bandwidth with defaults? Retention, storage, daily traffic, and metered settings are unchanged.'**
  String get sharingResetConfirmation;

  /// Successful sharing defaults reset.
  ///
  /// In en, this message translates to:
  /// **'Sharing defaults restored.'**
  String get sharingResetDone;

  /// Sharing rules tab.
  ///
  /// In en, this message translates to:
  /// **'Rules'**
  String get sharingTabRules;

  /// Shared content tab.
  ///
  /// In en, this message translates to:
  /// **'Content'**
  String get sharingTabContent;

  /// Transfer activity tab.
  ///
  /// In en, this message translates to:
  /// **'Activity'**
  String get sharingTabActivity;

  /// Availability devices tab.
  ///
  /// In en, this message translates to:
  /// **'Devices'**
  String get sharingTabDevices;

  /// Refresh action for sharing screens.
  ///
  /// In en, this message translates to:
  /// **'Refresh sharing status'**
  String get sharingRefresh;

  /// Retry a failed sharing read.
  ///
  /// In en, this message translates to:
  /// **'Retry'**
  String get sharingRetry;

  /// Sharing load failure.
  ///
  /// In en, this message translates to:
  /// **'Sharing data could not be loaded: {error}'**
  String sharingError(String error);

  /// At least one serving plane is active.
  ///
  /// In en, this message translates to:
  /// **'Serving'**
  String get sharingServing;

  /// No serving plane is currently active.
  ///
  /// In en, this message translates to:
  /// **'Serving paused'**
  String get sharingPaused;

  /// Current data-saver posture.
  ///
  /// In en, this message translates to:
  /// **'Device posture: {posture}'**
  String sharingPosture(String posture);

  /// Relay connection counts.
  ///
  /// In en, this message translates to:
  /// **'Relays: {connected} connected / {known} known'**
  String sharingRelayCount(int connected, int known);

  /// Daily bandwidth usage and cap or unknown measurement.
  ///
  /// In en, this message translates to:
  /// **'Usage today: {used} / {cap}'**
  String sharingDailyUsage(String used, String cap);

  /// Active transfers against serve capacity.
  ///
  /// In en, this message translates to:
  /// **'Active transfers: {active} / {capacity}'**
  String sharingQueueUsage(int active, int capacity);

  /// Event serving plane label.
  ///
  /// In en, this message translates to:
  /// **'Events'**
  String get sharingPlaneEvents;

  /// Media serving plane label.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get sharingPlaneMedia;

  /// Synchronization plane label.
  ///
  /// In en, this message translates to:
  /// **'Synchronization'**
  String get sharingPlaneSync;

  /// Public mirror status label.
  ///
  /// In en, this message translates to:
  /// **'Public mirrors'**
  String get sharingPlaneMirror;

  /// All resource planes in the rule editor.
  ///
  /// In en, this message translates to:
  /// **'Events + media'**
  String get sharingPlaneAll;

  /// Mirror outbox counts.
  ///
  /// In en, this message translates to:
  /// **'{pending} pending · {uploaded} uploaded · {failed} failed'**
  String sharingMirrorCounts(int pending, int uploaded, int failed);

  /// Active transfer count.
  ///
  /// In en, this message translates to:
  /// **'{count} active'**
  String sharingActiveCount(int count);

  /// Last successful plane activity time.
  ///
  /// In en, this message translates to:
  /// **'last success {time}'**
  String sharingLastSuccess(String time);

  /// No observed activity timestamp.
  ///
  /// In en, this message translates to:
  /// **'never'**
  String get sharingNever;

  /// Coverage card heading.
  ///
  /// In en, this message translates to:
  /// **'Archive coverage'**
  String get sharingCoverageTitle;

  /// Discovered rather than checkpoint-backed event coverage.
  ///
  /// In en, this message translates to:
  /// **'{count} verified events held (locally discovered archive)'**
  String sharingCoverageDiscovered(int count);

  /// Checkpoint-backed event coverage.
  ///
  /// In en, this message translates to:
  /// **'{held} / {target} checkpoint events held'**
  String sharingCoverageCheckpoint(int held, int target);

  /// Verified media coverage.
  ///
  /// In en, this message translates to:
  /// **'Media: {held} / {referenced} referenced objects verified · {bytes}'**
  String sharingMediaHeld(int held, int referenced, String bytes);

  /// Pinned media count.
  ///
  /// In en, this message translates to:
  /// **'{count} media objects pinned'**
  String sharingMediaPinned(int count);

  /// Serving plane state.
  ///
  /// In en, this message translates to:
  /// **'serving'**
  String get sharingStateServing;

  /// Degraded plane state.
  ///
  /// In en, this message translates to:
  /// **'degraded'**
  String get sharingStateDegraded;

  /// Paused plane state.
  ///
  /// In en, this message translates to:
  /// **'paused'**
  String get sharingStatePaused;

  /// Starting plane state.
  ///
  /// In en, this message translates to:
  /// **'starting'**
  String get sharingStateStarting;

  /// Off plane state.
  ///
  /// In en, this message translates to:
  /// **'off'**
  String get sharingStateOff;

  /// Active plane state.
  ///
  /// In en, this message translates to:
  /// **'active'**
  String get sharingStateActive;

  /// Mirrored state.
  ///
  /// In en, this message translates to:
  /// **'mirrored'**
  String get sharingStateMirrored;

  /// Unknown plane state.
  ///
  /// In en, this message translates to:
  /// **'unknown'**
  String get sharingStateUnknown;

  /// Discovery request class.
  ///
  /// In en, this message translates to:
  /// **'Discovery'**
  String get sharingClassDiscovery;

  /// Event byte request class.
  ///
  /// In en, this message translates to:
  /// **'Event bytes'**
  String get sharingClassEvents;

  /// Media byte request class.
  ///
  /// In en, this message translates to:
  /// **'Media bytes'**
  String get sharingClassMedia;

  /// Explains ordered sharing policy semantics.
  ///
  /// In en, this message translates to:
  /// **'Rules are evaluated top to bottom. The first matching resource and audience wins. Global device and data-saver limits still apply.'**
  String get sharingRulesIntro;

  /// Simple sharing policy mode.
  ///
  /// In en, this message translates to:
  /// **'Simple'**
  String get sharingSimple;

  /// Advanced sharing policy mode.
  ///
  /// In en, this message translates to:
  /// **'Advanced'**
  String get sharingAdvanced;

  /// Sharing policy preset heading.
  ///
  /// In en, this message translates to:
  /// **'Safe starting points'**
  String get sharingPresets;

  /// Personal archive preset.
  ///
  /// In en, this message translates to:
  /// **'Personal archive + family devices'**
  String get sharingPresetPersonal;

  /// Known-peer-only serving preset.
  ///
  /// In en, this message translates to:
  /// **'Known peers only'**
  String get sharingPresetKnown;

  /// Discovery-only preset.
  ///
  /// In en, this message translates to:
  /// **'Discovery only'**
  String get sharingPresetDiscovery;

  /// Master sharing policy switch.
  ///
  /// In en, this message translates to:
  /// **'Enable sharing rules'**
  String get sharingPolicyEnabled;

  /// Global serving limits heading.
  ///
  /// In en, this message translates to:
  /// **'Global serving limits'**
  String get sharingGlobalLimits;

  /// Global concurrent transfer limit.
  ///
  /// In en, this message translates to:
  /// **'Max concurrent transfers'**
  String get sharingMaxConcurrent;

  /// Per-requester concurrent transfer limit.
  ///
  /// In en, this message translates to:
  /// **'Max per requester'**
  String get sharingPerPeerConcurrent;

  /// Global upload-rate limit.
  ///
  /// In en, this message translates to:
  /// **'Upload MiB/s (0 = unmanaged)'**
  String get sharingUploadRate;

  /// Add a sharing rule.
  ///
  /// In en, this message translates to:
  /// **'Add rule'**
  String get sharingAddRule;

  /// Edit a sharing rule.
  ///
  /// In en, this message translates to:
  /// **'Edit rule'**
  String get sharingEditRule;

  /// Delete a sharing rule.
  ///
  /// In en, this message translates to:
  /// **'Delete rule'**
  String get sharingDeleteRule;

  /// Move a sharing rule earlier in evaluation order.
  ///
  /// In en, this message translates to:
  /// **'Move rule up'**
  String get sharingMoveUp;

  /// Move a sharing rule later in evaluation order.
  ///
  /// In en, this message translates to:
  /// **'Move rule down'**
  String get sharingMoveDown;

  /// Save the complete ordered policy.
  ///
  /// In en, this message translates to:
  /// **'Save policy'**
  String get sharingSavePolicy;

  /// Policy save in progress.
  ///
  /// In en, this message translates to:
  /// **'Saving…'**
  String get sharingSaving;

  /// Successful policy save confirmation.
  ///
  /// In en, this message translates to:
  /// **'Sharing policy saved.'**
  String get sharingPolicySaved;

  /// Policy save failure.
  ///
  /// In en, this message translates to:
  /// **'Policy could not be saved: {error}'**
  String sharingPolicySaveFailed(String error);

  /// Empty sharing-rule list.
  ///
  /// In en, this message translates to:
  /// **'No sharing rules. No content bytes will be served until you add one or apply a preset.'**
  String get sharingNoRules;

  /// Open the sharing policy simulator.
  ///
  /// In en, this message translates to:
  /// **'Policy simulator'**
  String get sharingSimulator;

  /// Run a policy simulation.
  ///
  /// In en, this message translates to:
  /// **'Simulate'**
  String get sharingSimulate;

  /// Simulator result heading.
  ///
  /// In en, this message translates to:
  /// **'Effective decision'**
  String get sharingSimulationResult;

  /// Simulator requester identity.
  ///
  /// In en, this message translates to:
  /// **'Requester pubkey'**
  String get sharingRequester;

  /// Simulator request class selector.
  ///
  /// In en, this message translates to:
  /// **'Request class'**
  String get sharingRequestClass;

  /// Simulator resource author.
  ///
  /// In en, this message translates to:
  /// **'Resource author (optional)'**
  String get sharingResourceAuthor;

  /// Simulator resource tag.
  ///
  /// In en, this message translates to:
  /// **'Resource tag (optional)'**
  String get sharingResourceTag;

  /// Simulator object or requested byte size.
  ///
  /// In en, this message translates to:
  /// **'Object / requested bytes (optional)'**
  String get sharingResourceBytes;

  /// Simulator decision reason.
  ///
  /// In en, this message translates to:
  /// **'Reason: {reason}'**
  String sharingDecisionReason(String reason);

  /// Simulator found no matching rule.
  ///
  /// In en, this message translates to:
  /// **'No rule matched; content bytes are denied.'**
  String get sharingNoMatchedRule;

  /// Simulator allowance result.
  ///
  /// In en, this message translates to:
  /// **'Allowance: {items} items, {bytes}'**
  String sharingDecisionAllowance(int items, String bytes);

  /// Simulator discovery decision.
  ///
  /// In en, this message translates to:
  /// **'Discovery allowed: {allowed}'**
  String sharingDiscoverAllowed(bool allowed);

  /// Sharing rule identifier field.
  ///
  /// In en, this message translates to:
  /// **'Rule ID'**
  String get sharingRuleId;

  /// Resource scope selector.
  ///
  /// In en, this message translates to:
  /// **'Resource scope'**
  String get sharingResourceScope;

  /// Resource selector value.
  ///
  /// In en, this message translates to:
  /// **'Resource value'**
  String get sharingResourceValue;

  /// Resource plane selector.
  ///
  /// In en, this message translates to:
  /// **'Resource plane'**
  String get sharingResourcePlane;

  /// Optional resource age bound.
  ///
  /// In en, this message translates to:
  /// **'Maximum age in days (optional)'**
  String get sharingMaxAgeDays;

  /// Optional full-object size bound.
  ///
  /// In en, this message translates to:
  /// **'Maximum object MiB (optional)'**
  String get sharingMaxObjectMb;

  /// Audience selector.
  ///
  /// In en, this message translates to:
  /// **'Audience'**
  String get sharingAudienceKind;

  /// Local-group or shared-circle audience ID.
  ///
  /// In en, this message translates to:
  /// **'Audience ID'**
  String get sharingAudienceValue;

  /// Explicit audience pubkey list.
  ///
  /// In en, this message translates to:
  /// **'Pubkeys, comma-separated'**
  String get sharingAudiencePeople;

  /// Topic used for a trusted audience.
  ///
  /// In en, this message translates to:
  /// **'Trust topic tag'**
  String get sharingTrustedTag;

  /// Topic-trust threshold.
  ///
  /// In en, this message translates to:
  /// **'Minimum trust percent (1–100)'**
  String get sharingTrustThreshold;

  /// Discovery service switch.
  ///
  /// In en, this message translates to:
  /// **'Allow discovery / Have responses'**
  String get sharingDiscover;

  /// Content byte service switch.
  ///
  /// In en, this message translates to:
  /// **'Serve content bytes'**
  String get sharingServe;

  /// Public mirror publication switch.
  ///
  /// In en, this message translates to:
  /// **'Mirror matching public media'**
  String get sharingMirror;

  /// Explains public mirror versus peer audience semantics.
  ///
  /// In en, this message translates to:
  /// **'Public mirrors are not limited by this rule\'\'s audience. Only peer serving uses that audience.'**
  String get sharingMirrorWarning;

  /// Optional retention intent in the rule editor.
  ///
  /// In en, this message translates to:
  /// **'Retain this scope indefinitely'**
  String get sharingKeep;

  /// Optional subscription/acquisition intent.
  ///
  /// In en, this message translates to:
  /// **'Acquire new content in this scope'**
  String get sharingSubscribe;

  /// Partial collection-intent failure.
  ///
  /// In en, this message translates to:
  /// **'Sharing rule was edited, but retention/subscription setup failed: {error}'**
  String sharingCollectionFailed(String error);

  /// Rolling allowance heading.
  ///
  /// In en, this message translates to:
  /// **'Rolling allowance'**
  String get sharingLimits;

  /// Rule item allowance.
  ///
  /// In en, this message translates to:
  /// **'Items per window (optional)'**
  String get sharingLimitItems;

  /// Rule byte allowance in MiB.
  ///
  /// In en, this message translates to:
  /// **'MiB per window (optional)'**
  String get sharingLimitBytesMb;

  /// Rolling allowance window in hours.
  ///
  /// In en, this message translates to:
  /// **'Window hours'**
  String get sharingLimitWindowHours;

  /// Per-requester allowance switch.
  ///
  /// In en, this message translates to:
  /// **'Apply allowance per requester/family'**
  String get sharingPerRequester;

  /// Outer shared-pool item cap.
  ///
  /// In en, this message translates to:
  /// **'Shared-pool items (optional)'**
  String get sharingPoolItems;

  /// Outer shared-pool byte cap.
  ///
  /// In en, this message translates to:
  /// **'Shared-pool MiB (optional)'**
  String get sharingPoolBytesMb;

  /// Outer shared-pool window.
  ///
  /// In en, this message translates to:
  /// **'Shared-pool window hours'**
  String get sharingPoolWindowHours;

  /// Rule editor validation error.
  ///
  /// In en, this message translates to:
  /// **'Check the rule settings: {error}'**
  String sharingInvalidForm(String error);

  /// Cancel an editor without applying.
  ///
  /// In en, this message translates to:
  /// **'Cancel'**
  String get sharingCancel;

  /// Apply a rule edit.
  ///
  /// In en, this message translates to:
  /// **'Apply'**
  String get sharingApply;

  /// Explains shared-content state distinctions.
  ///
  /// In en, this message translates to:
  /// **'Retained, shareable, seeding, actively served, and mirrored are different states. Missing media includes referenced objects whose bytes are absent or corrupt.'**
  String get sharingContentIntro;

  /// Content tag filter.
  ///
  /// In en, this message translates to:
  /// **'Filter by tag (optional)'**
  String get sharingContentTag;

  /// Content state filter.
  ///
  /// In en, this message translates to:
  /// **'Content state'**
  String get sharingFilter;

  /// All content filter.
  ///
  /// In en, this message translates to:
  /// **'All content'**
  String get sharingFilterAll;

  /// Missing or corrupt media filter.
  ///
  /// In en, this message translates to:
  /// **'Missing bytes'**
  String get sharingFilterMissing;

  /// Not-shareable content filter.
  ///
  /// In en, this message translates to:
  /// **'Not shareable'**
  String get sharingFilterNotShareable;

  /// Seeding content filter.
  ///
  /// In en, this message translates to:
  /// **'Seeding'**
  String get sharingFilterSeeding;

  /// Active-transfer content filter.
  ///
  /// In en, this message translates to:
  /// **'Actively serving'**
  String get sharingFilterActive;

  /// Failed mirror filter.
  ///
  /// In en, this message translates to:
  /// **'Mirror failed'**
  String get sharingFilterMirrorFailed;

  /// Protected content filter.
  ///
  /// In en, this message translates to:
  /// **'Protected / specialized'**
  String get sharingFilterProtected;

  /// Apply content filters.
  ///
  /// In en, this message translates to:
  /// **'Apply filters'**
  String get sharingContentApplyFilter;

  /// Empty shared-content result.
  ///
  /// In en, this message translates to:
  /// **'No content matches this view.'**
  String get sharingContentEmpty;

  /// Verified bytes retained.
  ///
  /// In en, this message translates to:
  /// **'retained'**
  String get sharingRetained;

  /// Bytes absent or unverified.
  ///
  /// In en, this message translates to:
  /// **'not retained'**
  String get sharingNotRetained;

  /// At least one audience may receive the resource.
  ///
  /// In en, this message translates to:
  /// **'shareable'**
  String get sharingShareable;

  /// No audience may receive the resource.
  ///
  /// In en, this message translates to:
  /// **'not shareable'**
  String get sharingNotShareable;

  /// Resource is retained, shareable, and its transport is active.
  ///
  /// In en, this message translates to:
  /// **'seeding'**
  String get sharingSeeding;

  /// Protected resource uses specialized delivery.
  ///
  /// In en, this message translates to:
  /// **'protected / specialized'**
  String get sharingProtected;

  /// Media content item label.
  ///
  /// In en, this message translates to:
  /// **'Media'**
  String get sharingMedia;

  /// Event content item label.
  ///
  /// In en, this message translates to:
  /// **'Event'**
  String get sharingEvent;

  /// Bytes served or unknown measurement.
  ///
  /// In en, this message translates to:
  /// **'served {bytes}'**
  String sharingBytesServed(String bytes);

  /// Last served timestamp.
  ///
  /// In en, this message translates to:
  /// **'last served {time}'**
  String sharingLastServed(String time);

  /// Per-object mirror state.
  ///
  /// In en, this message translates to:
  /// **'mirror: {state}'**
  String sharingMirrorState(String state);

  /// Explains activity privacy boundary.
  ///
  /// In en, this message translates to:
  /// **'Local observations only. No requester history or transfer log is published.'**
  String get sharingActivityIntro;

  /// Inbound and outbound activity filter.
  ///
  /// In en, this message translates to:
  /// **'Both directions'**
  String get sharingDirectionAll;

  /// Outbound activity filter.
  ///
  /// In en, this message translates to:
  /// **'Serving others'**
  String get sharingDirectionOut;

  /// Inbound activity filter.
  ///
  /// In en, this message translates to:
  /// **'Fetched from others'**
  String get sharingDirectionIn;

  /// Empty transfer activity.
  ///
  /// In en, this message translates to:
  /// **'No transfer observations yet.'**
  String get sharingActivityEmpty;

  /// Matched rule in an activity row.
  ///
  /// In en, this message translates to:
  /// **'rule: {rule}'**
  String sharingActivityRule(String rule);

  /// Transfer item count.
  ///
  /// In en, this message translates to:
  /// **'{count} items'**
  String sharingActivityItems(int count);

  /// Explains availability device identity and presence.
  ///
  /// In en, this message translates to:
  /// **'Availability devices use independent keys enrolled by your social identity. Presence is evidence, not a service-level guarantee.'**
  String get sharingDevicesIntro;

  /// Open guided family-device enrollment.
  ///
  /// In en, this message translates to:
  /// **'Add availability device'**
  String get sharingAddDevice;

  /// Explains secure daemon-proof/app-roster enrollment split.
  ///
  /// In en, this message translates to:
  /// **'Run the proof command on hyfaed, then paste its JSON here. The first run creates ./hyfaed-data and asks for a new device password. The app signs the roster with your social key; no master recovery phrase is needed.'**
  String get sharingDevicePairingIntro;

  /// Operator-chosen label used in the hyfaed proof command.
  ///
  /// In en, this message translates to:
  /// **'Device label'**
  String get sharingDeviceId;

  /// Heading above the enrollment-proof command.
  ///
  /// In en, this message translates to:
  /// **'1. Run on hyfaed'**
  String get sharingDeviceProofCommand;

  /// Input for the daemon-signed enrollment proof.
  ///
  /// In en, this message translates to:
  /// **'2. Paste device proof JSON'**
  String get sharingDeviceProofPaste;

  /// Sign and publish a roster containing the pasted device proof.
  ///
  /// In en, this message translates to:
  /// **'Sign & enroll'**
  String get sharingEnrollDevice;

  /// Enrollment or revocation failure.
  ///
  /// In en, this message translates to:
  /// **'Device update failed: {error}'**
  String sharingDeviceActionFailed(String error);

  /// Revoke an active family availability device.
  ///
  /// In en, this message translates to:
  /// **'Revoke device'**
  String get sharingRevokeDevice;

  /// Confirms family device revocation and roster handoff.
  ///
  /// In en, this message translates to:
  /// **'Revoke {device}? It will stop serving for this family. Copy the new roster to every remaining node.'**
  String sharingRevokeConfirmation(String device);

  /// Title of signed roster copy handoff after enrollment or revocation.
  ///
  /// In en, this message translates to:
  /// **'Update hyfaed roster'**
  String get sharingRosterHandoff;

  /// Explains how to activate the new signed roster on family daemons.
  ///
  /// In en, this message translates to:
  /// **'The signed roster is published. Replace availability.roster in each hyfaed config with this complete JSON object, then restart the daemon.'**
  String get sharingRosterInstructions;

  /// Copy the complete signed roster for the daemon config.
  ///
  /// In en, this message translates to:
  /// **'Copy roster JSON'**
  String get sharingRosterCopy;

  /// Successful roster clipboard copy.
  ///
  /// In en, this message translates to:
  /// **'Roster JSON copied.'**
  String get sharingRosterCopied;

  /// Failed roster clipboard copy.
  ///
  /// In en, this message translates to:
  /// **'Could not copy roster JSON.'**
  String get sharingRosterCopyFailed;

  /// Empty availability device roster.
  ///
  /// In en, this message translates to:
  /// **'No availability devices enrolled.'**
  String get sharingNoDevices;

  /// Family roster version.
  ///
  /// In en, this message translates to:
  /// **'Roster version: {version}'**
  String sharingRosterVersion(int version);

  /// Revoked availability device.
  ///
  /// In en, this message translates to:
  /// **'revoked'**
  String get sharingDeviceRevoked;

  /// Device protocol support claims.
  ///
  /// In en, this message translates to:
  /// **'Capabilities: {capabilities}'**
  String sharingDeviceCapabilities(String capabilities);

  /// Latest verified device presence.
  ///
  /// In en, this message translates to:
  /// **'Presence: {time}'**
  String sharingDevicePresence(String time);

  /// Latest measured device transfer.
  ///
  /// In en, this message translates to:
  /// **'Last successful transfer: {time}'**
  String sharingDeviceLastSuccess(String time);

  /// Simulator event identifier.
  ///
  /// In en, this message translates to:
  /// **'Event ID (optional)'**
  String get sharingEventId;

  /// Simulator media hash.
  ///
  /// In en, this message translates to:
  /// **'Media SHA-256 (optional)'**
  String get sharingMediaId;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['cs', 'en'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'cs':
      return AppLocalizationsCs();
    case 'en':
      return AppLocalizationsEn();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
