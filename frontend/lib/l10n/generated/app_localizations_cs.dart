// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Czech (`cs`).
class AppLocalizationsCs extends AppLocalizations {
  AppLocalizationsCs([String locale = 'cs']) : super(locale);

  @override
  String get settingsTitle => 'Nastavení';

  @override
  String get mediaTransportTitle => 'Přenos médií';

  @override
  String get mediaTransportBlossomTitle => 'Blossom mirror';

  @override
  String get mediaTransportBlossomHint =>
      'Adresa Blossom serveru pro zrcadlení příloh, nebo „off“ pro čisté P2P; prázdné použije vestavěný výchozí server (cdn.hzrd149.com)';

  @override
  String get mediaTransportBlossomOff =>
      'Zrcadlo je vypnuté — přílohy publikují pouze P2P.';

  @override
  String get mediaTransportTurnTitle => 'TURN relé';

  @override
  String get mediaTransportTurnHint =>
      'Adresy TURN, oddělené čárkou; prázdné použije vestavěné výchozí (open relay metered.ca)';

  @override
  String get mediaTransportTurnUser => 'Uživatelské jméno TURN';

  @override
  String get mediaTransportTurnPass => 'Heslo TURN';

  @override
  String get mediaTransportTurnPassReveal => 'Zobrazit nebo skrýt heslo TURN';

  @override
  String get mediaTransportSave => 'Uložit';

  @override
  String get mediaTransportSaving => 'Ukládám…';

  @override
  String get mediaTransportSaved =>
      'Uloženo. TURN se projeví při dalším spuštění.';

  @override
  String get mediaTransportTurnNextBoot =>
      'TURN se projeví při dalším spuštění aplikace.';

  @override
  String get uploadOutboxTitle => 'Nahrávání';

  @override
  String get uploadOutboxEmpty =>
      'Právě se nic nenahrává. Přílohy se nahrávají na pozadí; tento seznam sleduje zrcadlené kopie.';

  @override
  String get uploadOutboxStatePending => 'Nahrává se…';

  @override
  String get uploadOutboxStateUploaded => 'Zrcadleno';

  @override
  String get uploadOutboxStateFailed => 'Selhalo';

  @override
  String get uploadOutboxStateCanceled => 'Zrušeno';

  @override
  String get uploadOutboxRetry => 'Zkusit znovu';

  @override
  String get uploadOutboxCancel => 'Zrušit nahrávání';

  @override
  String get settingsMediaTransportTitle => 'Přenos médií';

  @override
  String get settingsMediaTransportSubtitle =>
      'Blossom zrcadlo a TURN relé pro přílohy';

  @override
  String get keysSecurityRevealTitle => 'Obnovovací fráze';

  @override
  String get keysSecurityRevealAction => 'Zobrazit obnovovací frázi';

  @override
  String get keysSecurityRevealWarn =>
      'Kdo má těchto 24 slov, ovládá účet. Zobrazte jen tam, kde nikdo nekouká.';

  @override
  String get keysSecurityRevealConsentTitle => 'Zobrazit obnovovací frázi';

  @override
  String get keysSecurityRevealConsentBody =>
      'Kdo uvidí tato slova, může za vás psát a převzít účet. Revokace neexistuje. Fráze JE účet.';

  @override
  String get keysSecurityRevealConsentConfirm => 'Jsem sám, zobrazit';

  @override
  String get keysSecurityExportTitle => 'Šifrovaná záloha';

  @override
  String get keysSecurityExportAction =>
      'Exportovat šifrovanou zálohu (NIP-49)';

  @override
  String get keysSecurityExportWarn =>
      'Exportuje šifrovaný klíč; obnova frází je upřednostňovaná';

  @override
  String get keysSecurityBackupPasswordHint =>
      'Nové heslo jen pro tuto zálohu - nikdy vaše přístupová fráze';

  @override
  String get keysSecurityBackupPassword => 'Heslo zálohy';

  @override
  String get keysSecurityExportDone => 'Zkopírováno do schránky a zapsáno do';

  @override
  String get keysSecurityPasswordTitle => 'Změnit přístupovou frázi';

  @override
  String get keysSecurityOldPassword => 'Současná fráze';

  @override
  String get keysSecurityNewPassword => 'Nová fráze';

  @override
  String get keysSecurityNewPassword2 => 'Nová fráze, znovu';

  @override
  String get keysSecurityChangeAction => 'Změnit frázi';

  @override
  String get keysSecurityChanging => 'Měním…';

  @override
  String get keysSecurityPasswordsDiffer => 'Nové fráze se neshodují';

  @override
  String get keysSecurityPasswordChanged => 'Fráze změněna';

  @override
  String get settingsSectionAppearance => 'Vzhled';

  @override
  String get settingsHiddenContentSubtitle =>
      'Skrytí autoři a zablokované štítky s možností vrátit rozhodnutí';

  @override
  String get hiddenContentLogTitle => 'Skrytý obsah';

  @override
  String get hiddenContentLogIntro =>
      'Tento obsah skrývají vaše rozhodnutí v tomto zařízení. Počet skrytí autorů popisuje uložené příspěvky odebrané při čtení; počty u štítků popisují odstraněné nebo odmítnuté příspěvky s dokladovou známkou. Nikdy nepočítají vzdálené příspěvky, které zařízení neobdrželo.';

  @override
  String get hiddenContentMutedAuthors => 'Skrytí autoři';

  @override
  String get hiddenContentBlockedTags => 'Zablokované štítky';

  @override
  String get hiddenContentNoMutedAuthors => 'Žádní autoři nejsou skrytí.';

  @override
  String get hiddenContentNoBlockedTags => 'Žádné štítky nejsou zablokované.';

  @override
  String get hiddenContentMutedAuthorReason =>
      'Skryto vaším nastavením. Uložené příspěvky zůstávají v zařízení, ale mizí z filtrováných feedů.';

  @override
  String hiddenContentBlockedTagReason(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Vaše blokování drží stranou $count dokladových známek příspěvků.',
      many: 'Vaše blokování drží stranou $count dokladových známek příspěvků.',
      few: 'Vaše blokování drží stranou $count dokladové známky příspěvků.',
      one: 'Vaše blokování drží stranou 1 dokladovou známku příspěvku.',
      zero: 'Nezůstaly žádné dokladové známky příspěvků.',
    );
    return '$_temp0';
  }

  @override
  String get hiddenContentUnblockTag => 'Odblokovat';

  @override
  String get hiddenContentUndoFailed =>
      'Rozhodnutí se nepodařilo změnit. Zkuste to znovu.';

  @override
  String hiddenFeedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků skryto',
      many: '$count příspěvků skryto',
      few: '$count příspěvky skryty',
      one: '1 příspěvek skryt',
    );
    return '$_temp0';
  }

  @override
  String hiddenFeedMutedSummary(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Skrytí autoři: $count uložených příspěvků',
      many: 'Skrytí autoři: $count uložených příspěvků',
      few: 'Skrytí autoři: $count uložené příspěvky',
      one: 'Skrytí autoři: 1 uložený příspěvek',
    );
    return '$_temp0';
  }

  @override
  String hiddenFeedTagSummary(String tag, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count dokladových známek příspěvků',
      many: '$count dokladových známek příspěvků',
      few: '$count dokladové známky příspěvků',
      one: '1 dokladová známka příspěvku',
    );
    return '#$tag: $_temp0';
  }

  @override
  String get hiddenFeedLocalExplanation =>
      'Pouze místní doklady. Obsah odmítnutý před uložením nelze počítat jako uložený příspěvek.';

  @override
  String get hiddenFeedOpenLog => 'Zkontrolovat skrytý obsah';

  @override
  String get settingsLanguageTitle => 'Jazyk aplikace';

  @override
  String get settingsLanguageSubtitle =>
      'Zvolte jazyk, ve kterém se zobrazují popisky této aplikace. Obsah příspěvků se nikdy nepřekládá.';

  @override
  String get settingsLanguageSystem => 'Podle systému';

  @override
  String get settingsLanguageEnglish => 'English';

  @override
  String get settingsLanguageCzech => 'Čeština';

  @override
  String get settingsUnderstoodLanguagesTitle => 'Jazyky, kterým rozumíte';

  @override
  String get settingsUnderstoodLanguagesSubtitle =>
      'Feed skryje příspěvky v jazycích, kterým nerozumíte. Prázdné znamená zobrazit vše.';

  @override
  String get commonSave => 'Uložit';

  @override
  String get storageTitle => 'Úložiště';

  @override
  String get storageIntro =>
      'Kolik příspěvků tento uzel uchovává v mezipaměti. Starší příspěvky nad stanovený limit se odstraní; vaše vlastní příspěvky a příspěvky s vaším hodnocením nebo komentářem se mažou vždy.';

  @override
  String get storagePerFriendLabel => 'Poznámky na sledovaný profil';

  @override
  String get storagePerFriendHint =>
      'Nejnovější poznámky a komentáře uchovávané pro každý profil';

  @override
  String get storagePerTagLabel => 'Příspěvky na odebíraný štítek';

  @override
  String get storagePerTagHint =>
      'Nejnovější příspěvky uchovávané pro každý sledovaný štítek';

  @override
  String storageCachedPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      many: '$count příspěvku',
      few: '$count příspěvky',
      one: '$count příspěvek',
    );
    return 'Právě uloženo: $_temp0';
  }

  @override
  String get storageBudgetsSaved => 'Limity úložiště uloženy';

  @override
  String storageSaveFailed(String error) {
    return 'Nepodařilo se uložit limity: $error';
  }

  @override
  String storageLoadFailed(String error) {
    return 'Nastavení úložiště se nepodařilo načíst: $error';
  }

  @override
  String get mockEngineBanner =>
      'MOCK ENGINE: nativní knihovna se nepodařila načíst — v tomto buildu nic nefunguje';

  @override
  String identityLoadError(String error) {
    return 'Chyba při načítání identity:\n$error';
  }

  @override
  String get commonRetry => 'Zkusit znovu';

  @override
  String get authoredSending => 'Odesílání…';

  @override
  String get authoredRetrying => 'Opakování…';

  @override
  String get authoredSent => 'Odesláno';

  @override
  String get authoredNotSent => 'Neodesláno';

  @override
  String get authoredPublicationFailed =>
      'Uloženo v tomto zařízení, ale odeslání se nezdařilo.';

  @override
  String get navTabFeed => 'příspěvky';

  @override
  String get navTabWiki => 'wiki';

  @override
  String get navTabBazaar => 'tržiště';

  @override
  String get navTabChat => 'chat';

  @override
  String get navTabProfile => 'profil';

  @override
  String get menuNotifications => 'oznámení';

  @override
  String get menuTrustHistory => 'historie důvěry';

  @override
  String get menuSettings => 'nastavení';

  @override
  String get menuNodeStatus => 'stav uzlu';

  @override
  String get menuNetworkDiagnostics => 'síť a diagnostika';

  @override
  String get menuNetworkMap => 'mapa sítě';

  @override
  String get relayMapTitle => 'mapa sítě';

  @override
  String get relayMapScopeNote => 'co tento uzel ví o síti Nostr';

  @override
  String get relayMapEmpty =>
      'Zatím nic není známo — relé se objevují, jak je tento uzel pozoruje nebo přejímá.';

  @override
  String get relayMapRefresh => 'Obnovit mapu';

  @override
  String get relayMapError => 'Dotaz na mapu selhal.';

  @override
  String get relayMapAllTags => 'vše';

  @override
  String relayMapCanvasLabel(int count) {
    return 'Mapa sítě: zobrazeno $count relé';
  }

  @override
  String get relayMapState => 'stav';

  @override
  String get relayMapStateConnected => 'připojeno';

  @override
  String get relayMapStateAlive => 'dostupné, nepřipojeno';

  @override
  String get relayMapStateCongested => 'přetížené';

  @override
  String get relayMapStateWiped => 'ztratilo tento obsah';

  @override
  String get relayMapStateUnknown => 'neznámý';

  @override
  String get relayMapRelayType => 'role';

  @override
  String get relayMapTypeInbox => 'inbox';

  @override
  String get relayMapTypeOutbox => 'outbox';

  @override
  String get relayMapTypeTemp => 'dočasné';

  @override
  String get relayMapLatency => 'odezva';

  @override
  String get relayMapSubCount => 'odběry';

  @override
  String get relayMapPinned => 'váš pin';

  @override
  String get relayMapMaxSubscriptions => 'limit odběrů';

  @override
  String get relayMapPaymentRequired => 'vyžaduje platbu';

  @override
  String get relayMapAuthRequired => 'vyžaduje přihlášení';

  @override
  String get relayMapVerdictsTitle => 'verdikty vrstevníků';

  @override
  String get relayMapVerdictScope =>
      'každý verdikt je vlastní pozorování hlásitele — nikdy globální tvrzení';

  @override
  String get relayMapVerdictDead => 'mrtvé';

  @override
  String get relayMapVerdictWipedContent => 'ztratilo obsah';

  @override
  String get relayMapVerdictWipedIdentity => 'ztratilo události identity';

  @override
  String get relayMapMonitorTopics => 'témata podle monitorů';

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
    return 'Článek „$title“ byl připojen jako kontext';
  }

  @override
  String contextNotLinked(String error) {
    return 'Kontext se nepodařilo připojit: $error';
  }

  @override
  String get compassAxisHighQuality => 'Vysoká kvalita';

  @override
  String get compassAxisLowQuality => 'Nízká kvalita';

  @override
  String get compassAxisDisagree => 'Nesouhlas';

  @override
  String get compassAxisAgree => 'Souhlas';

  @override
  String get compassToggleRated => 'Ohodnoceno';

  @override
  String get compassToggleRate => 'Ohodnotit příspěvek';

  @override
  String get rateThisContent => 'Ohodnotit tento obsah';

  @override
  String get ratingHonesty =>
      'Toto hodnocení je veřejné v síti. Kvalita přidává důkazy důvěry v daném tématu; Souhlas zůstává tvým vlastním stanoviskem.';

  @override
  String get compassEducationAgreement => 'Souhlas: přesvědčili vás?';

  @override
  String get compassEducationQuality => 'Kvalita: byl dobře zpracovaný?';

  @override
  String get compassEducationExample =>
      'Pečlivý argument může mít vysokou Kvalitu, i když s ním nesouhlasíš.';

  @override
  String get compassEducationDismiss => 'Rozumím';

  @override
  String get submitRating => 'Odeslat hodnocení';

  @override
  String get ratingConfirmed => 'Ohodnoceno';

  @override
  String ratingTrustUpdated(String author, String tags) {
    return 'Aktualizována tvoje důvěra v $author u $tags';
  }

  @override
  String get notificationsImpactAdopted => 'Tvůj příspěvek se ujal';

  @override
  String notificationsImpactAdopters(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count lidí, kterým důvěřuješ, se připojilo',
      many: '$count lidí, kterým důvěřuješ, se připojilo',
      few: '$count lidé, kterým důvěřuješ, se připojili',
      one: 'Jeden člověk, kterému důvěřuješ, se připojil',
    );
    return '$_temp0';
  }

  @override
  String get notificationsContributionServed => 'Tvé sdílení tento týden';

  @override
  String notificationsContributionServedLine(
    int servedPeers,
    int servedItems,
    int servedByPeers,
    int servedByItems,
  ) {
    return 'Pomohl jsi $servedPeers lidem ($servedItems); $servedByPeers z nich pomohlo tobě ($servedByItems)';
  }

  @override
  String get feedTagPeopleEmpty =>
      'Zatím tady nikoho neznáme — zkus rozšířit čtení';

  @override
  String get ratingNudgeLowQualityDisagree => 'Nízká kvalita a nesouhlas';

  @override
  String get ratingNudgeLowQuality => 'Ohodnoceno jako nízká kvalita';

  @override
  String get ratingNudgeDisagree => 'Ohodnoceno nesouhlasem';

  @override
  String get ratingNudgeImprove => 'Vylepšit';

  @override
  String get ratingNudgeReply => 'Odpovědět';

  @override
  String ratingSubmitFailed(String error) {
    return 'Selhalo: $error';
  }

  @override
  String get friendSplitThin =>
      'Zatím to nikdo z lidí, které sleduješ, neohodnotil';

  @override
  String get friendSplitConsensus =>
      'Lidé, které sleduješ, se u tohoto příspěvku přiklánějí na jednu stranu';

  @override
  String get friendSplitSplit =>
      'Lidé, které sleduješ, se u tohoto příspěvku neshodnou';

  @override
  String friendSplitDissenterApproves(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count lidí, které sleduješ a kteří se s tebou obvykle neshodnou, se tu s tebou shoduje',
      many:
          '$count lidí, které sleduješ a kteří se s tebou obvykle neshodnou, se tu s tebou shoduje',
      few:
          '$count lidé, které sleduješ a kteří se s tebou obvykle neshodnou, se tu s tebou shodují',
      one:
          'Jeden člověk, kterého sleduješ a který se s tebou obvykle neshodne, se tu s tebou shoduje',
    );
    return '$_temp0';
  }

  @override
  String get quoteDialogTitle => 'Citovat příspěvek';

  @override
  String get quoteCommentaryHint => 'Přidej vlastní komentář (volitelné)';

  @override
  String get quoteTagHint => 'Označte tento citát štítkem (vyžadováno)';

  @override
  String get quoteTagMissing => 'Přidejte alespoň jeden štítek pro citování';

  @override
  String get quoteBoost => 'Přeposlat';

  @override
  String get quoteSubmit => 'Citovat';

  @override
  String get quotedSourceUnavailable =>
      'Původní příspěvek na tomto zařízení není dostupný.';

  @override
  String get quotedSourceRequest => 'Vyžádat';

  @override
  String repostFailed(String error) {
    return 'Přeposlání se nezdařilo: $error';
  }

  @override
  String discussionCount(int count) {
    return 'Diskuse ($count)';
  }

  @override
  String get discussionEmpty => 'Zatím žádné komentáře — začni diskusi.';

  @override
  String get replyingToComment => 'Odpověď na komentář';

  @override
  String get commentComposerHint => 'Přidat komentář…';

  @override
  String get commentReplyAction => 'Odpovědět';

  @override
  String relatedLookupFailed(String error) {
    return 'vyhledání souvisejících se nezdařilo: $error';
  }

  @override
  String get relatedRailHeader => 'lidé, které sleduješ, o tom už psali:';

  @override
  String get wotScoreUnrated => 'neohodnoceno';

  @override
  String mentionedByCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvcích',
      many: '$count příspěvku',
      few: '$count příspěvcích',
      one: '$count příspěvku',
    );
    return 'zmíněno v $_temp0';
  }

  @override
  String get attachedContextTitle => 'Připojený kontext:';

  @override
  String get backfillQuerying => 'Dotazuji síť...';

  @override
  String backfillQueryingFound(int count) {
    return 'Dotazuji síť... (nalezeno: $count)';
  }

  @override
  String backfillHistoryFound(int count) {
    return 'Nalezena historie ($count)';
  }

  @override
  String backfillHistoryFoundMore(int count) {
    return 'Nalezena historie ($count+)';
  }

  @override
  String get backfillEndOfHistory => 'Konec dostupné historie sítě';

  @override
  String get backfillStillFetching =>
      'Načítání stále běží na pozadí — nové položky se objeví, jakmile dorazí';

  @override
  String get welcomeTitle => 'Vítej v Hyfae';

  @override
  String get commonCancel => 'Zrušit';

  @override
  String get commonDelete => 'Smazat';

  @override
  String get postShowMore => 'zobrazit více';

  @override
  String get postLocalityNear => 'Z vašeho okolí';

  @override
  String get postLocalityWider => 'Širší síť';

  @override
  String get postLocalityExplore => 'Nové pro vás';

  @override
  String get postShowLess => 'zobrazit méně';

  @override
  String get postAddContextMenuItem => 'přidat kontext';

  @override
  String get postMediaP2pAddressable => 'adresovatelné přes P2P';

  @override
  String postBoostedBy(String name) {
    return '↻ Boost od $name';
  }

  @override
  String postBoostedByOthers(String name, int count) {
    return '↻ Boost od $name a dalších ($count)';
  }

  @override
  String get postActionRate => 'Ohodnotit';

  @override
  String postActionRateCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Ohodnotit ($count hodnotících)',
      many: 'Ohodnotit ($count hodnotících)',
      few: 'Ohodnotit ($count hodnotící)',
      one: 'Ohodnotit (1 hodnotící)',
    );
    return '$_temp0';
  }

  @override
  String postActionThread(int count) {
    return 'Vlákno ($count)';
  }

  @override
  String get postActionImprove => 'Vylepšit';

  @override
  String get postActionTags => 'Štítky';

  @override
  String get postOptionsReport => 'Nahlásit';

  @override
  String get postOptionsSuggestCommunityTag => 'Navrhnout komunitní štítek';

  @override
  String get communityTagTitle => 'Navrhnout štítek';

  @override
  String get communityTagHint => 'Název štítku';

  @override
  String get communityTagSubmit => 'Navrhnout štítek';

  @override
  String get communityTagSubmitted => 'Komunitní štítek byl navržen';

  @override
  String communityTagFailed(String error) {
    return 'Štítek se nepodařilo odeslat: $error';
  }

  @override
  String communityTagAddedBy(String tag, String name) {
    return 'Přispěvatel štítku #$tag: $name';
  }

  @override
  String get postOptionsViewRawEvent => 'Zobrazit surovou událost';

  @override
  String blockTagConfirmTitle(String tag) {
    return 'Zablokovat #$tag?';
  }

  @override
  String get blockTagConfirmBody =>
      'Nic se zablokovaným štítkem se na tomto zařízení neukládá. Zadržené příspěvky s tímto štítkem se smažou (tvoje vlastní zůstanou). Štítek můžeš kdykoli odblokovat v prohlížeči štítků — začne zase prázdný.';

  @override
  String get blockTagConfirmAction => 'Zablokovat';

  @override
  String blockTagBlocked(String tag) {
    return '#$tag zablokován';
  }

  @override
  String get blockTagFailed =>
      'Štítek se nepodařilo zablokovat — zkus to znovu';

  @override
  String postHiddenFlaggedAsSpam(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count lidmi z tvé sítě',
      many: '$count člověkem z tvé sítě',
      few: '$count lidmi z tvé sítě',
      one: '$count člověkem z tvé sítě',
    );
    return 'Skryto — jako spam označeno $_temp0';
  }

  @override
  String get postHiddenShowAnyway => 'Přesto zobrazit';

  @override
  String postFlagPrompt(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count označení',
      many: '$count označení',
      few: '$count označení',
      one: '$count označení',
    );
    return 'Někdo toto označil jako „$value“ ($_temp0). Souhlasíš?';
  }

  @override
  String postFlagPromptDisputed(String value, int count, int disagrees) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count označení',
      many: '$count označení',
      few: '$count označení',
      one: '$count označení',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagrees,
      locale: localeName,
      other: '$disagrees nesouhlasí',
      many: '$disagrees nesouhlasí',
      few: '$disagrees nesouhlasí',
      one: '$disagrees nesouhlasí',
    );
    return 'Někdo toto označil jako „$value“ ($_temp0); $_temp1. Je to na tobě.';
  }

  @override
  String postFlagPromptBudgetSummary(int count, String flagger) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count dalších označených příspěvků od $flagger',
      many: '$count dalšího označeného příspěvku od $flagger',
      few: '$count další označené příspěvky od $flagger',
      one: '$count další označený příspěvek od $flagger',
    );
    return '$_temp0 — posuď v přehledu vlivu';
  }

  @override
  String get postFlagAgree => 'Souhlasím';

  @override
  String get postFlagDisagree => 'Nesouhlasím';

  @override
  String get postFlagReview => 'Zkontrolovat označení';

  @override
  String postFlagReviewCounts(int agree, int disagree) {
    String _temp0 = intl.Intl.pluralLogic(
      agree,
      locale: localeName,
      other: '$agree souhlasů',
      many: '$agree souhlasů',
      few: '$agree souhlasy',
      one: '1 souhlas',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagree,
      locale: localeName,
      other: '$disagree nesouhlasů',
      many: '$disagree nesouhlasů',
      few: '$disagree nesouhlasy',
      one: '1 nesouhlas',
    );
    return '$_temp0 · $_temp1';
  }

  @override
  String get postFlagStopInfluence =>
      'Nesouhlas sníží důvěru v označovatele a zastaví vliv jeho označení na tvůj feed.';

  @override
  String postFlagReviewTitle(String value) {
    return 'Označení „$value“';
  }

  @override
  String get postFlagReviewExplainer =>
      'Podepsané hlasy se pouze přidávají. Používá se tvůj poslední verdikt.';

  @override
  String postFlagReviewTally(String tally) {
    return 'Aktuální souhrn označení $tally';
  }

  @override
  String postFlagVoteFailed(String error) {
    return 'Hlas nebyl uložen: $error';
  }

  @override
  String postFlagLoadFailed(String error) {
    return 'Podrobnosti označení nebyly načteny: $error';
  }

  @override
  String get postFlagNoEligibleCarrier =>
      'Není dostupný žádný verdikt označovatele, který by šlo změnit.';

  @override
  String get postMediaResolving => 'načítám…';

  @override
  String get postMediaUnavailable => 'nedostupné';

  @override
  String get authorTrustOverallScore => 'Celkové skóre důvěry';

  @override
  String get authorTrustNoData => 'Zatím žádná data o důvěře';

  @override
  String get authorTrustViewProfile => 'Zobrazit profil';

  @override
  String get trustBreakdownWhyEntry => 'Proč tohle skóre';

  @override
  String get trustBreakdownTitle => 'Proč tohle skóre důvěry';

  @override
  String trustBreakdownNoEvidence(String tag, String author) {
    return 'Pod tagem #$tag zatím není co vysvětlovat - $author jste nehodnotili a nikdo, komu věříte, o něm nic nehlásil.';
  }

  @override
  String trustBreakdownOwnOnly(String tag, String author) {
    return 'Pod tagem #$tag nese toto skóre pouze vaše vlastní hodnocení uživatele $author, nic víc.';
  }

  @override
  String trustBreakdownPeersOnly(String tag, String author) {
    return 'Pod tagem #$tag vychází toto skóre pouze od lidí, kterým věříte - $author jste sami nehodnotili.';
  }

  @override
  String trustBreakdownBothCertain(String tag, String score, String raw) {
    return 'Pod tagem #$tag dává vaše vlastní hodnocení spolu s hlášenými hlasy dohromady $score / 5 (surová buňka: $raw).';
  }

  @override
  String trustBreakdownBothUncertain(String tag, String score, String raw) {
    return 'Pod tagem #$tag dává vaše vlastní hodnocení spolu s hlášenými hlasy dohromady $score / 5 (surová buňka: $raw) - stále nejisté, důkazů je málo.';
  }

  @override
  String trustBreakdownPeerRow(String trust, String verdict) {
    return 'věříte $trust - hlásí $verdict';
  }

  @override
  String trustBreakdownPeerShare(String share) {
    return 'započítáno $share';
  }

  @override
  String get trustBreakdownHowItWorks =>
      'Vaše důvěra k osobě určuje, kolik z jejího názoru se projeví ve skóre. Šířka hrany znamená váhu - hlas, kterému věříte méně, přijde tenčí.';

  @override
  String get trustBreakdownError => 'Rozklad se nepodařilo načíst.';

  @override
  String get trustBreakdownUncertain => 'nejisté';

  @override
  String get trustBreakdownLegendTooltip => 'Jak číst mapu';

  @override
  String get trustBreakdownLegendFormula =>
      'Hlášený důkaz R+W každého hlasu se projektuje vaší důvěrou k němu; započtený podíl je ta část, která dosáhla skóre. Skóre se tiskne na škále /5 jako v kartě, pod níž je surová sloučená buňka.';

  @override
  String get trustBreakdownLegendTitle => 'Jak číst mapu';

  @override
  String get trustBreakdownLegendYouRow =>
      'vy - odsud proudí vaše důvěra doprava';

  @override
  String get trustBreakdownLegendTrustEdgeRow =>
      'váha, kterou dáváte této osobě - širší hrana znamená vyšší důvěru';

  @override
  String get trustBreakdownLegendSupportRow =>
      'podpůrné hlášení, dorazilo ve váze, kterou jste mu přiřadili';

  @override
  String get trustBreakdownLegendDistrustRow =>
      'negativní hlášení, dorazilo ve váze, kterou jste mu přiřadili';

  @override
  String get trustBreakdownLegendMutedRow =>
      'hlas, který vaše důvěra téměř umlčela - dorazil, ale skoro bez váhy';

  @override
  String get trustBreakdownLegendOwnRow =>
      'vaše vlastní hodnocení, dorazí do skóre přímo';

  @override
  String get moderationReportPerson => 'Nahlásit osobu';

  @override
  String moderationFlagPersonIntro(String nickname) {
    return 'Označ $nickname jako osobu. Zveřejní se podepsaný návrh popisku; důvěra a nastavení každého čtenáře rozhodnou o zobrazení. Nikomu se nic nemaže a označený se to nedozví.';
  }

  @override
  String get profileReportPerson => 'Nahlásit';

  @override
  String get personFlagsTrustedHeading => 'Důvěryhodná hlášení o této osobě';

  @override
  String get moderationReportPost => 'Nahlásit příspěvek';

  @override
  String moderationFlagIntro(String nickname) {
    return 'Označ příspěvek od $nickname. Zveřejní se podepsaný návrh popisku; důvěra a nastavení každého čtenáře rozhodnou, zda se zobrazí, rozmaže, skryje nebo odpojí. Nikomu se nic nemaže.';
  }

  @override
  String get moderationTargetAuthor => 'Autor';

  @override
  String get moderationTargetPost => 'Příspěvek';

  @override
  String get moderationTargetMedia => 'Média';

  @override
  String moderationAttachmentLabel(int index) {
    return 'Příloha $index';
  }

  @override
  String get moderationPickMedia =>
      'Vyber alespoň jednu přílohu, kterou chceš nahlásit.';

  @override
  String mediaContentWarning(String value) {
    return 'Upozornění na obsah: $value. Zobrazit přílohu';
  }

  @override
  String get moderationGroupWarnings => 'Varování';

  @override
  String get moderationGroupNotes => 'Poznámky';

  @override
  String get moderationGroupPositive => 'Pozitivní';

  @override
  String get moderationReasonSpam => 'Spam';

  @override
  String get moderationReasonHarassment => 'Obtěžování';

  @override
  String get moderationReasonMisinformation => 'Dezinformace';

  @override
  String get moderationReasonIllegal => 'Nezákonný obsah';

  @override
  String get moderationReasonOffTopic => 'Mimo téma (vybere štítek)';

  @override
  String get moderationReasonNsfw => 'NSFW (lze i vlastní označení)';

  @override
  String get moderationReasonAiGenerated => 'Generováno AI';

  @override
  String get moderationReasonMissingSource => 'Chybí zdroj';

  @override
  String get moderationReasonOutdated => 'Zastaralé';

  @override
  String get moderationReasonCwViolence => 'Násilí';

  @override
  String get moderationReasonCwGore => 'Krvavé scény';

  @override
  String get moderationReasonCwSexual => 'Sexuální obsah';

  @override
  String get moderationGroupSafety => 'Bezpečnost a zneužití';

  @override
  String get moderationGroupDeception => 'Podvody a manipulace';

  @override
  String get moderationReasonHate => 'Nenávist nebo diskriminace';

  @override
  String get moderationReasonThreat => 'Hrozba nebo podněcování';

  @override
  String get moderationReasonDoxxing => 'Doxxing / soukromé údaje';

  @override
  String get moderationReasonScam => 'Podvod';

  @override
  String get moderationReasonMalware => 'Malware nebo phishing';

  @override
  String get moderationReasonNonconsensualSexualContent =>
      'Sexuální obsah bez souhlasu';

  @override
  String get moderationReasonCsam => 'Materiál sexuálního zneužívání dětí';

  @override
  String get moderationReasonManipulatedMedia => 'Manipulovaná média';

  @override
  String get moderationReasonCwNudity => 'Nahota';

  @override
  String get moderationReasonCwPorn => 'Explicitní sexuální média';

  @override
  String get moderationReasonCwSexualViolence => 'Sexuální násilí';

  @override
  String get moderationReasonCwWar => 'Válka';

  @override
  String get moderationReasonCwDeath => 'Smrt';

  @override
  String get moderationReasonCwAnimalAbuse => 'Týrání zvířat';

  @override
  String get moderationReasonCwSelfHarm => 'Sebepoškozování';

  @override
  String get moderationReasonCwSuicide => 'Sebevražda';

  @override
  String get moderationReasonCwEatingDisorder => 'Poruchy příjmu potravy';

  @override
  String get moderationReasonCwSubstanceUse => 'Užívání návykových látek';

  @override
  String get moderationReasonCwFlashing => 'Blikající světla';

  @override
  String get moderationReasonCwSpoilers => 'Spoilery';

  @override
  String get moderationReasonCwUnspecified => 'Neurčený citlivý obsah';

  @override
  String get cwGroupSexual => 'Sexuální obsah a nahota';

  @override
  String get cwGroupViolence => 'Násilí a tíživé obsahy';

  @override
  String get cwGroupHealth => 'Duševní a tělesné zdraví';

  @override
  String get cwGroupAccessibility => 'Přístupnost';

  @override
  String get cwGroupEntertainment => 'Zábava';

  @override
  String get moderationCwSelectCategory => 'Vyber kategorii varování k přidání';

  @override
  String get moderationCwSeenSection => 'Viděné nebo vlastní na tomto zařízení';

  @override
  String get settingsCwPolicyTitle => 'Reakce na varování o obsahu';

  @override
  String get settingsCwPolicySubtitle =>
      'Vyber, co má každé varování dělat u tebe. Synonyma sdílejí reakci kanonické kategorie a při psaní se vybírá kanonický tvar.';

  @override
  String get settingsCwDefaultLabel =>
      'Výchozí reakce pro nenastavené kategorie';

  @override
  String get settingsCwShow => 'Zobrazit';

  @override
  String get settingsCwBlur => 'Rozmazat';

  @override
  String get settingsCwHide => 'Skrýt';

  @override
  String get settingsCwSetGroup => 'Nastavit všechny kategorie ve skupině';

  @override
  String get settingsCwSynonymsTitle => 'Synonyma varování';

  @override
  String get settingsCwSynonymsSubtitle =>
      'Pouze místní. Například strobe → flashing; podepsané události se nikdy nepřepisují.';

  @override
  String get settingsCwSynonymAliasLabel => 'Alias';

  @override
  String get settingsCwSynonymCanonicalLabel => 'Kanonická kategorie';

  @override
  String get settingsCwSynonymAdd => 'Přidat synonymum varování';

  @override
  String get settingsCwSynonymRemove => 'Odebrat synonymum varování';

  @override
  String settingsCwSynonymPair(String alias, String canonical) {
    return '$alias → $canonical';
  }

  @override
  String postHiddenAuthorWarning(String value) {
    return 'Skryto podle varování autora: $value. Kontrola zůstává dostupná.';
  }

  @override
  String postHiddenReportedAs(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count osob',
      few: '$count osoby',
      one: '$count osoba',
    );
    return 'Skryto — $_temp0 z tvého okolí to označila jako $value. Kontrola zůstává dostupná.';
  }

  @override
  String get mediaReviewRequired => 'Zkontrolovat nahlášená média bez uložení';

  @override
  String postNativeContentWarning(String category) {
    return 'Varování autora: $category';
  }

  @override
  String get moderationReasonWellSourced => 'Dobře podložené';

  @override
  String get moderationReasonGoodFaith => 'Dobrá víra';

  @override
  String get moderationOffTopicForWhichTag =>
      'Pro který štítek je to mimo téma?';

  @override
  String get moderationCwSection => 'Kategorie varování o obsahu';

  @override
  String get moderationCwAdd => 'Přidat vlastní varování';

  @override
  String get moderationCwCustomHint =>
      'Nová kategorie (mezery se změní na pomlčky)';

  @override
  String get moderationCustomValueHint =>
      'Vlastní hodnota (volitelné, otevřený slovník)';

  @override
  String get profileEditorAvatarUploadNoUrl =>
      'Nahrávání nevrátilo URL zrcadla — obrázek nenastaven';

  @override
  String profileEditorAvatarUploadFailed(String error) {
    return 'Nahrání avataru selhalo: $error';
  }

  @override
  String get moderationReasonHint => 'Důvod (volitelné)';

  @override
  String get moderationBlockTagSection => 'Zablokovat štítek';

  @override
  String get moderationBlockTagExplanation =>
      'Nic se zablokovaným štítkem se na tomto zařízení nikdy neuloží. Tvoje vlastní příspěvky zůstanou.';

  @override
  String get moderationSubmitReport => 'Odeslat hlášení';

  @override
  String get moderationCwTitle => 'Přidat varování o obsahu';

  @override
  String get moderationCwIntro =>
      'Připojí podepsaný návrh varování. Tvoje nastavení a důvěra každého čtenáře rozhodnou, zda se zobrazí, rozmaže nebo skryje; nikomu se nic nemaže.';

  @override
  String get moderationCwSubmit => 'Připojit varování';

  @override
  String get moderationPickOffTopicTag =>
      'Vyber, ke kterému štítku je příspěvek mimo téma';

  @override
  String get moderationReportSubmitted => 'Hlášení odesláno';

  @override
  String moderationReportFailed(String error) {
    return 'Hlášení nebylo odesláno: $error';
  }

  @override
  String get tagAliasNameOtherSpelling =>
      'zadej JINOU pravopisnou podobu téhož štítku';

  @override
  String get tagAliasDeclared => 'alias deklarován';

  @override
  String tagAliasDeclareFailed(String error) {
    return 'deklarace selhala: $error';
  }

  @override
  String get tagAliasAllTitle => 'Aliasy štítků';

  @override
  String tagAliasManageTitle(String tag) {
    return 'Aliasy pro #$tag';
  }

  @override
  String get tagAliasManageEntry => 'Spravovat aliasy';

  @override
  String get tagAliasSummary =>
      'Přijímej nebo odmítej deklarace s uvedeným autorem pouze místně. Přijaté skupiny ovlivní kanály, hledání, související příspěvky, důvěru, moderaci a požadavky na štítky. Veřejná deklarace je samostatná akce.';

  @override
  String get tagAliasPendingHeader => 'Nevyřízené návrhy';

  @override
  String get tagAliasDismissedHeader => 'Odmítnuté';

  @override
  String get tagAliasGroupsHeader => 'Přijaté skupiny';

  @override
  String get tagAliasHistoryHeader => 'Historie deklarací';

  @override
  String get tagAliasEmpty =>
      'Pro tento štítek zatím nejsou žádné deklarace ani přijaté skupiny. Níže můžeš vytvořit samostatnou veřejnou deklaraci.';

  @override
  String tagAliasLoadFailed(String error) {
    return 'Aliasy se nepodařilo načíst: $error';
  }

  @override
  String aliasVerdictActionFailed(String error) {
    return 'Rozhodnutí se neuložilo: $error';
  }

  @override
  String tagAliasActionFailed(String error) {
    return 'Akce s aliasem selhala: $error';
  }

  @override
  String tagAliasDeclarers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count deklarantů',
      many: '$count deklaranta',
      few: '$count deklaranti',
      one: '$count deklarant',
    );
    return '$_temp0';
  }

  @override
  String tagAliasInlineSuggestion(int count, String pair) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count deklarantů navrhuje, že $pair označují stejné téma.',
      many: '$count deklaranta navrhuje, že $pair označují stejné téma.',
      few: '$count deklaranti navrhují, že $pair označují stejné téma.',
      one: 'Jedna deklarace navrhuje, že $pair označují stejné téma.',
    );
    return '$_temp0';
  }

  @override
  String tagAliasPairQuestion(String pair) {
    return 'Označují $pair stejné téma?';
  }

  @override
  String tagAliasStrongestScore(String score) {
    return 'Nejvyšší odbornost deklaranta v aliasování: $score. Skóre deklarantů se nikdy nesčítá.';
  }

  @override
  String get tagAliasReview => 'Zkontrolovat alias';

  @override
  String get tagAliasAccept => 'Přijmout zobrazené deklarace';

  @override
  String get tagAliasDismiss => 'Odmítnout dvojici';

  @override
  String get tagAliasUndoDismiss => 'Vrátit odmítnutí';

  @override
  String get tagAliasAcceptedFeedback =>
      'Zobrazené deklarace byly přijaty místně. Nic nebylo publikováno.';

  @override
  String get tagAliasDismissedFeedback =>
      'Dvojice je místně odmítnuta, dokud to nevrátíš. Nic nebylo publikováno.';

  @override
  String get tagAliasConflictPending =>
      'Před přijetím vyřeš všechny konflikty moderace a připnutí. Přijetí tyto kontroly nikdy nemaze.';

  @override
  String get tagAliasConflictsHeader => 'Konflikty k vyřešení';

  @override
  String tagAliasUnblockMember(String tag) {
    return 'Odblokovat #$tag';
  }

  @override
  String tagAliasUnpinMember(String tag) {
    return 'Odepnout #$tag';
  }

  @override
  String get tagAliasResultingGroup => 'Výsledná tranzitivní skupina';

  @override
  String tagAliasWantExpansion(String tags) {
    return 'Každý požadovaný rozsah štítků pro některého člena zahrne také: $tags';
  }

  @override
  String get tagAliasAppliedEffects =>
      'Kanály, hledání, související objevování, sloučené důkazy důvěry a místní moderace používají pouze přijaté skupiny. Původní pravopisy příspěvků zůstávají podepsané a nezměněné.';

  @override
  String get tagAliasNoGroups => 'Zatím nejsou žádné přijaté skupiny.';

  @override
  String tagAliasAllMembers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Zobrazit všech $count členů',
      many: 'Zobrazit všech $count členů',
      few: 'Zobrazit všechny $count členy',
      one: 'Zobrazit člena',
    );
    return '$_temp0';
  }

  @override
  String get tagAliasOriginalSpellings =>
      'Příspěvky zachovají původní pravopisy, pokud níže výslovně nezvolíš místní nahrazení.';

  @override
  String get tagAliasDisplayExplanation =>
      'Nahrazení mění zobrazení pouze na tomto zařízení. Nikdy nepřepisuje podepsané příspěvky.';

  @override
  String tagAliasDisplayChoice(String tag) {
    return 'Všude zobrazovat #$tag';
  }

  @override
  String get tagAliasResetDisplay =>
      'Použít spojené popisky a původní pravopisy';

  @override
  String get tagAliasDisplaySaved => 'Volba zobrazení byla uložena místně.';

  @override
  String get tagAliasControlsSaved =>
      'Nastavení členů bylo uloženo na tomto zařízení.';

  @override
  String get tagAliasDeclareExplainer =>
      'Veřejně deklaruj dva pravopisy. Vlastní deklarace se ihned přijme místně; přijetí nebo odmítnutí cizích deklarací nikdy nepublikuje odbornost.';

  @override
  String get tagAliasDeclaring => 'Deklarace se publikuje';

  @override
  String get tagAliasDeclaredPublished =>
      'Deklarace byla podepsána a publikována. Místně je přijata.';

  @override
  String get tagAliasSavedUnpublished =>
      'Deklarace byla podepsána a místně přijata, ale publikace selhala. Zůstane označena jako nepublikovaná.';

  @override
  String get tagAliasStateAccepted => 'Přijato místně';

  @override
  String get tagAliasStatePending => 'Čeká na místní rozhodnutí';

  @override
  String get tagAliasStateDismissed => 'Odmítnuto místně';

  @override
  String get tagAliasStateRemoved =>
      'Odebráno místně; původní deklarace je zachována';

  @override
  String get tagAliasPublicationPublished => 'Deklarace publikována';

  @override
  String get tagAliasPublicationUnpublished =>
      'Uloženo místně; publikace deklarace selhala';

  @override
  String get tagAliasPublicationReceived => 'Přijato z podepsané deklarace';

  @override
  String tagAliasDeclaredBy(String person, String date) {
    return 'Deklaroval $person dne $date';
  }

  @override
  String tagAliasOriginalEvent(String eventId) {
    return 'Původní událost: $eventId';
  }

  @override
  String tagAliasAliasingExpertise(String score) {
    return 'Kombinovaná odbornost v aliasování na slabším konci: $score';
  }

  @override
  String tagAliasEndpointExpertise(String tag, String score) {
    return '#$tag: $score';
  }

  @override
  String get tagAliasRemoveLocally => 'Odebrat tuto deklaraci místně';

  @override
  String get tagAliasUndoRemoval => 'Vrátit místní odebrání';

  @override
  String get tagAliasRemovedLocally =>
      'Deklarace byla odebrána místně. Její podepsaná historie zůstává.';

  @override
  String get tagAliasRestored => 'Místní odebrání bylo vráceno.';

  @override
  String get tagAliasWithdrawOwn => 'Stáhnout mou deklaraci';

  @override
  String tagAliasWithdrawConfirmTitle(String pair) {
    return 'Stáhnout $pair?';
  }

  @override
  String get tagAliasWithdrawConfirmBody =>
      'Tím podepíšeš nové stažení odkazující na událost původní deklarace. Původní historie zůstane zachována. Ostatní deklaranti nejsou ovlivněni.';

  @override
  String get tagAliasWithdrawnPublished =>
      'Stažení bylo podepsáno a publikováno. Tvoje deklarace zůstává v historii.';

  @override
  String get tagAliasWithdrawalUnpublished =>
      'Stažení bylo uloženo místně, ale publikace selhala. Historie a nepublikovaný stav zůstávají viditelné.';

  @override
  String get tagAliasWithdrawnState => 'Staženo původním deklarantem';

  @override
  String tagAliasWithdrawnByOn(String person, String date) {
    return 'Stáhl $person dne $date';
  }

  @override
  String get tagAliasWithdrawalPublished => 'Stažení publikováno';

  @override
  String get tagAliasWithdrawalSavedLocally =>
      'Stažení uloženo místně; publikace selhala';

  @override
  String get tagAliasWithdrawalReceived => 'Podepsané stažení přijato';

  @override
  String get tagAliasPinAll => 'Připnout a odebírat všechny členy';

  @override
  String get tagAliasUnpinAll => 'Odepnout všechny členy';

  @override
  String get tagAliasBlockAll => 'Zablokovat celou skupinu';

  @override
  String get tagAliasUnblockAll => 'Odblokovat všechny členy';

  @override
  String tagAliasPinConfirmTitle(String tags) {
    return 'Připnout a odebírat $tags?';
  }

  @override
  String get tagAliasPinConfirmBody =>
      'Každý uvedený doslovný člen bude připnut a odebírán. Jiná nastavení se nezmění.';

  @override
  String tagAliasUnpinConfirmTitle(String tags) {
    return 'Odepnout $tags?';
  }

  @override
  String get tagAliasUnpinConfirmBody =>
      'Každý uvedený doslovný člen bude odepnut. Přijaté aliasy se nezmění, takže pozdější rozdělení zachová zbývající nastavení členů.';

  @override
  String tagAliasBlockConfirmTitle(String tags) {
    return 'Zablokovat $tags?';
  }

  @override
  String get tagAliasBlockConfirmBody =>
      'Blokace libovolného přijatého člena blokuje celou skupinu. V rámci této výslovné změny zablokuje každého uvedeného člena a odepne připnuté členy.';

  @override
  String tagAliasUnblockConfirmTitle(String tags) {
    return 'Odblokovat $tags?';
  }

  @override
  String get tagAliasUnblockConfirmBody =>
      'Každý uvedený doslovný člen bude odblokován. Nic se automaticky nepřipne.';

  @override
  String get tagAliasModerationApplies =>
      'Blokace libovolného přijatého člena platí pro celou skupinu. Nastavení jednotlivých členů lze upravit zde samostatně a zůstane zachováno po pozdějším rozdělení.';

  @override
  String get tagAliasTrustPersonLabel => 'Veřejný klíč osoby pro rozbor důvěry';

  @override
  String get tagAliasTrustPersonHint => 'hexadecimální veřejný klíč';

  @override
  String get tagAliasTrustAction => 'Prozkoumat důvěru členů';

  @override
  String tagAliasTrustTitle(String person) {
    return 'Důvěra členů pro $person';
  }

  @override
  String tagAliasAggregateTrust(String score) {
    return 'Sloučené agregátní čtení: $score';
  }

  @override
  String get tagAliasAggregateMissing =>
      'Pro tuto osobu není dostupná sloučená agregátní důvěra.';

  @override
  String get tagAliasAggregateReadOnly =>
      'Agregát je pouze ke čtení. Uložení posuvníku zapíše pouze přesný doslovný štítek člena a nikdy nekopíruje hodnocení do celé skupiny.';

  @override
  String tagAliasLiteralTrust(String tag, String score) {
    return '#$tag: $score';
  }

  @override
  String tagAliasLiteralMissing(String tag) {
    return '#$tag: žádný doslovný důkaz důvěry';
  }

  @override
  String tagAliasSetExactTrust(String tag) {
    return 'Nastavit přesnou důvěru pro #$tag';
  }

  @override
  String tagAliasSaveTrust(String tag) {
    return 'Uložit důvěru pro #$tag';
  }

  @override
  String get tagAliasSavingTrust => 'Ukládám důvěru místně';

  @override
  String tagAliasTrustSaved(String tag) {
    return 'Důvěra byla uložena pro přesného člena #$tag.';
  }

  @override
  String tagAliasOtherSpellingsOf(String tag) {
    return 'jiné pravopisy #$tag';
  }

  @override
  String get tagAliasRailExplanation =>
      'panel souvisejících příspěvků spojuje obě pravopisné podoby dohromady pro lepší objevitelnost';

  @override
  String get tagAliasNoneYet =>
      'zatím žádné deklarované aliasy — buď první, kdo nějaký připne';

  @override
  String get tagAliasBaseSpellingHint =>
      'jeden existující štítek nebo pravopis';

  @override
  String get tagAliasOtherSpellingHint =>
      'jiná pravopisná podoba, např. dune-herbert';

  @override
  String get tagAliasDeclareButton => 'Deklarovat veřejně';

  @override
  String get tagRepairTitle => 'Navrhnout opravu štítků';

  @override
  String get tagRepairCurrentTags => 'Současné štítky:';

  @override
  String get tagRepairSuggestedTags => 'Navržené štítky:';

  @override
  String get tagRepairCommunitySuggestions =>
      'Z důvěryhodných označení příloh:';

  @override
  String tagRepairAcceptCommunitySuggestion(String tag) {
    return 'Přijmout komunitní návrh #$tag';
  }

  @override
  String get tagRepairSearchHint => 'Hledat štítky...';

  @override
  String get tagRepairAddTag => 'Přidat štítek';

  @override
  String get tagRepairSubmit => 'Odeslat opravu';

  @override
  String get tagRepairSubmitted => 'Oprava štítků odeslána';

  @override
  String tagRepairFailed(String error) {
    return 'Oprava štítků nebyla odeslána: $error';
  }

  @override
  String get settingsSectionNetwork => 'Síť';

  @override
  String get settingsRelaysPeersTitle => 'Relaye a peery';

  @override
  String get settingsRelaysPeersSubtitle => 'Správa připojených relay peerů';

  @override
  String get settingsDataSyncTitle => 'Synchronizace dat';

  @override
  String get settingsDataSyncSubtitle =>
      'Nastavení intervalů synchronizace na pozadí';

  @override
  String get settingsDataSyncComingSoon =>
      'Nastavení synchronizace dat bude brzy';

  @override
  String get settingsP2pSwarmSubtitle => 'Uložení a poskytování místních médií';

  @override
  String get settingsSectionMedia => 'Média';

  @override
  String get settingsCachedMediaSubtitle =>
      'Co tento uzel ukládá a poskytuje peerům';

  @override
  String get settingsStorageSubtitle =>
      'Limity mezipaměti pro poznámky sledovaných autorů a štítků';

  @override
  String get settingsSectionIdentity => 'Identita';

  @override
  String get settingsKeysSecurityTitle => 'Klíče a zabezpečení';

  @override
  String get settingsKeysSecuritySubtitle => 'Správa kryptografické identity';

  @override
  String get settingsKeysComingSoon => 'Správa klíčů bude brzy';

  @override
  String get settingsProfileDetailsTitle => 'Detaily profilu';

  @override
  String get settingsProfileDetailsSubtitle => 'Změna přezdívky a avatara';

  @override
  String get settingsSectionWot => 'Web of Trust (WoT)';

  @override
  String get settingsTrustThresholdsTitle => 'Prahové hodnoty důvěry';

  @override
  String get trustRemoveSetting => 'Odebrat toto nastavení důvěry';

  @override
  String get trustedContactsPerTagToggle => 'Důvěra po značkách';

  @override
  String get trustSearchNoMatch => 'Ničemu to neodpovídá.';

  @override
  String get trustSearchHint => 'Hledat podle jména, npub nebo značky';

  @override
  String get trustAxisOverall => 'Celková';

  @override
  String get trustedContactsEmpty => 'Zatím nikdo nedoporučen.';

  @override
  String get trustThresholdsEmpty =>
      'Zatím žádná nastavení důvěry. Důvěra se nastavuje z čipů značek na příspěvcích nebo z radaru důvěry.';

  @override
  String get settingsTrustThresholdsSubtitle =>
      'Filtrování obsahu podle minimální přesnosti sítě';

  @override
  String get settingsTrustThresholdsComingSoon =>
      'Nastavení prahových hodnot důvěry bude brzy';

  @override
  String get settingsTrustedContactsTitle => 'Důvěryhodné kontakty';

  @override
  String get settingsTrustedContactsSubtitle => 'Správa grafu přímé důvěry';

  @override
  String get settingsTrustedContactsComingSoon =>
      'Správa důvěryhodných kontaktů bude brzy';

  @override
  String get settingsSectionAbout => 'O aplikaci';

  @override
  String get settingsVersionTitle => 'Verze aplikace Hyfae';

  @override
  String settingsBuildStamp(String stamp) {
    return 'Sestavení $stamp';
  }

  @override
  String get settingsRelayTitle => 'Relay rozpočet';

  @override
  String get settingsRelayProfileLabel =>
      'Jak moc má aplikace zatěžovat relays?';

  @override
  String get settingsRelayProfileDefault => 'Výchozí (aplikace to řídí sama)';

  @override
  String get settingsRelayProfileForeground =>
      'Plná rychlost — připojit se ke každému relayu, který plán vybere';

  @override
  String get settingsRelayProfileBackground =>
      'Barevné minimum — jen pinované relays';

  @override
  String settingsRelayProfileDefaultNote(Object budget) {
    return 'Výchozí je teď: plná rychlost (nejvýše $budget relayů). Aplikace sama přepne na barevné minimum, když přejde na pozadí.';
  }

  @override
  String settingsRelayProfileDefaultNoteBackground(Object budget) {
    return 'Výchozí je teď: barevné minimum (pinované relays plus nejvýše $budget). Aplikace přepazuje postupy sama, když přejde na pozadí.';
  }

  @override
  String get settingsRelayCapacityLabel =>
      'Kolik příspěvků mohu najednou nabídnout ostatním?';

  @override
  String settingsRelayCapacityHint(Object count) {
    return 'Výchozí hodnota aplikace je $count';
  }

  @override
  String get settingsRelayApply => 'Použít';

  @override
  String get settingsRelayCapacitySaved => 'Nastavení relayů aplikováno';

  @override
  String get settingsAutoSignalsTitle => 'Automatické relay signály';

  @override
  String get settingsAutoSignalsSubtitle =>
      'Zveřejňujte své top relays pro tagy, do kterých přispíváte, automaticky — nejvýše jedno obnovení denně na tag, a jen pro tagy, do kterých jste sami přispěli.';

  @override
  String get settingsLabelEffectsTitle => 'Vliv označení';

  @override
  String get settingsLabelEffectsSubtitle =>
      'Důvěryhodná označení mohou obsah rozmazat, skrýt nebo odpojit. Vypnuto: jen odznaky';

  @override
  String get cachedMediaTitle => 'Média v mezipaměti';

  @override
  String get nodeStatusTitle => 'Stav uzlu';

  @override
  String get nodeStatusConnectedRelays => 'Dostupnost relayů';

  @override
  String get nodeStatusRelayIntelligence => 'Přehled o relayích';

  @override
  String get nodeStatusNoRelays =>
      'Nativně nebyly nalezeny žádné připojené relaye.';

  @override
  String get nodeStatusPinnedRelay => 'Připnutý relay';

  @override
  String get nodeStatusPinnedDisabled => 'Připnutý - vypnuto';

  @override
  String get nodeStatusFallbackRelay => 'Záložní bootstrap relay';

  @override
  String get nodeStatusFallbackDisabled => 'Záložní bootstrap - vypnuto';

  @override
  String get nodeStatusDiscoveredRelay => 'Objevený relay';

  @override
  String get nodeStatusDiscoveredDisabled => 'Objevený - vypnuto';

  @override
  String get nodeStatusEnable => 'Zapnout';

  @override
  String get nodeStatusDisable => 'Vypnout';

  @override
  String get nodeStatusTypeGeneral => 'Obecný';

  @override
  String get nodeStatusTypeInbox => 'Příchozí (čtení)';

  @override
  String get nodeStatusTypeOutbox => 'Odchozí (zápis)';

  @override
  String get nodeStatusRemove => 'Odebrat';

  @override
  String get nodeStatusActionAddRelay => 'přidat relay';

  @override
  String get nodeStatusActionRemoveRelay => 'odebrat relay';

  @override
  String get nodeStatusActionEnableRelay => 'zapnout relay';

  @override
  String get nodeStatusActionDisableRelay => 'vypnout relay';

  @override
  String get nodeStatusActionSetRelayType => 'nastavit typ relaye';

  @override
  String nodeStatusMutateFailed(String action, String error) {
    return 'Nepodařilo se $action: $error';
  }

  @override
  String get nodeStatusCoverageEmpty =>
      'Pokrytí relayí uvidíš, až budeš někoho sledovat.';

  @override
  String nodeStatusReachableFollows(int reachable, int total, String percent) {
    String _temp0 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total sledovaných',
      many: '$total sledovaného',
      few: '$total sledovaní',
      one: '$total sledovaný',
    );
    return 'Dosažitelné: $reachable/$_temp0 ($percent%)';
  }

  @override
  String get nodeStatusRefresh => 'Obnovit';

  @override
  String nodeStatusRelayCovers(int covered, int unique) {
    String _temp0 = intl.Intl.pluralLogic(
      covered,
      locale: localeName,
      other: '$covered sledovaných',
      many: '$covered sledovaného',
      few: '$covered sledovaní',
      one: '$covered sledovaný',
    );
    return '$_temp0 ($unique unikátních)';
  }

  @override
  String nodeStatusCoverageUnavailable(String error) {
    return 'Pokrytí není dostupné: $error';
  }

  @override
  String get nodeStatusRetry => 'Zkusit znovu';

  @override
  String nodeStatusLoadError(String error) {
    return 'Chyba: $error';
  }

  @override
  String get cachedMediaEmpty =>
      'Zatím nic v mezipaměti. Média uložená na tomto zařízení se objeví tady.';

  @override
  String get cachedMediaItems => 'Položky';

  @override
  String get cachedMediaOwnUploads => 'Vlastní nahrávky';

  @override
  String get cachedMediaFromPeers => 'Od peerů';

  @override
  String get cachedMediaTotal => 'Celkem';

  @override
  String get cachedMediaMineBadge => 'MOJE';

  @override
  String get cachedMediaBadge => 'ULOŽENO';

  @override
  String get wikiLoadMore => 'Načíst další';

  @override
  String get commonFollow => 'Sledovat';

  @override
  String get commonUnfollow => 'Přestat sledovat';

  @override
  String commonFollowFailed(String error) {
    return 'Sledování se nezdařilo: $error';
  }

  @override
  String commonUnfollowFailed(String error) {
    return 'Nepodařilo se přestat sledovat: $error';
  }

  @override
  String get profileTitle => 'profil';

  @override
  String get creatorAvailabilityLoading => 'Kontrola dostupnosti autora…';

  @override
  String get creatorAvailabilityPresent =>
      'Dostupnostní uzel byl nedávno přítomen';

  @override
  String get creatorAvailabilityUnknown => 'Dostupnost autora není známa';

  @override
  String get creatorAvailabilityEvents => 'Synchronizace událostí deklarována';

  @override
  String get creatorAvailabilityMedia => 'Seedování médií deklarováno';

  @override
  String creatorAvailabilityLastSuccess(String date) {
    return 'Poslední úspěšné získání: $date';
  }

  @override
  String get creatorAvailabilityNoSuccess =>
      'Na tomto zařízení nebylo zaznamenáno úspěšné získání';

  @override
  String get creatorAvailabilityPresenceOnly =>
      'Nedávná přítomnost není zárukou doručení.';

  @override
  String get profileTabPosts => 'Příspěvky';

  @override
  String get profileBoostsTitle => 'Boosty';

  @override
  String get profileBoostsLoadFailed => 'Boosty se nepodařilo načíst.';

  @override
  String get profileBoostsLoadingOlder => 'Načítání starších boostů…';

  @override
  String get profileTabReputation => 'Reputace';

  @override
  String get profileTabActivity => 'Aktivita';

  @override
  String get profileFollowingLabel => 'Sleduje';

  @override
  String get profileFollowersLabel => 'Sledující';

  @override
  String get profileMutualsLabel => 'Vzájemné';

  @override
  String get profileRecentPostsLabel => 'Nedávné příspěvky';

  @override
  String get profileRecentRepliesLabel => 'Nedávné odpovědi';

  @override
  String get profileActivityScope =>
      'Veřejné vztahy a aktivita uložené na tomto zařízení. Nedávná aktivita zobrazuje nejvýše 50 příspěvků a 50 odpovědí.';

  @override
  String profileActivityLoadFailed(String error) {
    return 'Aktivitu této osoby se nepodařilo načíst: $error';
  }

  @override
  String get profileNoFollowers =>
      'Na tomto zařízení nejsou známí žádní sledující.';

  @override
  String get profileNoReplies =>
      'Odpovědi této osoby nejsou na tomto zařízení uložené.';

  @override
  String profileFollowsLoadFailed(String error) {
    return 'Nepodařilo se načíst sledované: $error';
  }

  @override
  String get profileExtendNetworkTitle => 'Rozšířit síť';

  @override
  String get profileExtendNetworkBody =>
      'Spoj se s jiným uzlem a rozšiř svůj lokální Web of Trust. Potřebuješ jeho veřejný identifikátor (npub).';

  @override
  String get profileTargetNodeIdentifier =>
      'Identifikátor cílového uzlu (npub)';

  @override
  String get profileNoLocalIdentity => 'Nenalezena žádná lokální identita';

  @override
  String get profileInvalidPubkey => 'Není to platný pubkey ani npub';

  @override
  String get profileOwnKeyNotAFollow =>
      'Tohle je tvůj vlastní klíč — sledovat sebe samého není sledování';

  @override
  String get profileFollowedQueued =>
      'Sledováno. Publikování kontaktního seznamu je zařazeno do fronty.';

  @override
  String get profileUnfollowed => 'Sledování zrušeno';

  @override
  String get profileMute => 'Ztlumit';

  @override
  String get profileUnmute => 'Zrušit ztlumení';

  @override
  String get profileMuteConfirmTitle => 'Ztlumit tuto osobu?';

  @override
  String get profileMuteConfirmBody =>
      'Jejich příspěvky, komentáře a zprávy na tomto zařízení přestanou být zobrazovány (starší komentáře se mohou stále zobrazit ve vláknech, která otevřete). Nic z jejich obsahu není smazáno, nejsou informováni a zrušením ztlumení se vše vrátí.';

  @override
  String get profileMuteConfirmAction => 'Ztlumit';

  @override
  String get profileMuted => 'Ztlumeno';

  @override
  String get profileUnmuted => 'Ztlumení zrušeno';

  @override
  String profileMuteFailed(Object error) {
    return 'Ztlumení se nezdařilo: $error';
  }

  @override
  String get profileKeyCopied => 'Veřejný klíč zkopírován do schránky';

  @override
  String get profileFollowsSection => 'Sledovaní';

  @override
  String get profileNoConnections => 'Zatím žádná přímá spojení.';

  @override
  String get profileNetworkMapEntry => 'Mapa sítě';

  @override
  String get networkMapTitle => 'Mapa sítě';

  @override
  String get networkMapViewMap => 'Mapa';

  @override
  String get networkMapViewExpertise => 'Odbornost';

  @override
  String get networkMapViewRelays => 'Relé';

  @override
  String get expertiseMatrixPersonColumn => 'osoba';

  @override
  String get expertiseMatrixEmpty =>
      'Zatím tu není žádná důvěra po tazích - jakmile někomu pod tagem důvěru udělíte, matice se vyplní.';

  @override
  String get networkMapYou => 'Vy';

  @override
  String get networkMapEmpty =>
      'Zatím nikoho, koho znáte.\nZačněte sledovat lidi nebo hodnotit jejich příspěvky a mapa poroste z toho, co tento uzel skutečně drží.';

  @override
  String networkMapLoadFailed(Object error) {
    return 'Mapu sítě se nepodařilo načíst: $error';
  }

  @override
  String get networkMapLoadTimedOut =>
      'Mapa sítě neodpověděla včas. Zkuste to znovu potažením dolů.';

  @override
  String networkMapPeopleCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count lidí',
      many: '$count lidí',
      few: '$count lidé',
      one: '1 člověk',
      zero: 'nikdo',
    );
    return '$_temp0';
  }

  @override
  String get networkMapFilterTooltip => 'Filtrovat mapu';

  @override
  String get networkMapFilterTitle => 'Filtr mapy';

  @override
  String get networkMapSearchHint => 'Hledat osoby nebo veřejné klíče';

  @override
  String get networkMapFilterTrust => 'Minimální důvěra';

  @override
  String get networkMapFilterUntrusted => 'Zobrazit lidi bez udané důvěry';

  @override
  String get networkMapFilterAgreement => 'Minimální souhlas';

  @override
  String get networkMapFilterUnrated =>
      'Zobrazit lidi, které jsi nikdy neohodnotil';

  @override
  String get networkMapFilterTags => 'Štítky';

  @override
  String get networkMapFilterRelationship => 'Vztah';

  @override
  String get networkMapFilterFollowed => 'Jen lidé, které sleduji';

  @override
  String get networkMapFilterFollower => 'Jen lidé, kteří mě sledují';

  @override
  String get networkMapFilterRelayKinds => 'Druhy relay';

  @override
  String get networkMapFilterInbox => 'Zobrazit inbox relaye';

  @override
  String get networkMapFilterOutbox => 'Zobrazit outbox relaye';

  @override
  String networkMapShowingCount(num shown, num total) {
    String _temp0 = intl.Intl.pluralLogic(
      shown,
      locale: localeName,
      other: '$shown člověka',
      many: '$shown lidí',
      few: '$shown lidé',
      one: 'jeden člověk',
      zero: 'nikdo',
    );
    String _temp1 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total člověka',
      many: '$total lidí',
      few: '$total lidí',
      one: '1 člověka',
    );
    return 'Zobrazeno $_temp0 z $_temp1';
  }

  @override
  String get networkMapFilteredEmpty =>
      'Filtry skryjí úplně každého.\nUvolni je a mapa se vrátí.';

  @override
  String get profileYou => 'ty';

  @override
  String get profileExternalNode => 'externí uzel';

  @override
  String get profileLocalNode => 'lokální uzel';

  @override
  String get profileTrustReputation => 'Reputace důvěry';

  @override
  String get profileViewMyEvaluations => 'Zobrazit moje ohodnocení';

  @override
  String get profileReputationIntroOther =>
      'Tvůj vlastní pohled: jak jsi ohodnotil příspěvky tohoto autora, podle štítků. Není to žádná objektivní reputace.';

  @override
  String get profileReputationIntroSelf =>
      'Tvoje ohodnocení důvěry napříč různými tématy.';

  @override
  String get profileTrustInAuthorTitle => 'Tvoje důvěra v tohoto autora';

  @override
  String get profileTrustInAuthorSubtitle =>
      'Jak moc jim důvěřuješ v jednotlivých štítcích, podle tvých vlastních hodnocení a veřejně sdílené důvěry ostatních uzlů. Žádná objektivní reputace se nezobrazuje.';

  @override
  String get profileFriendsTrustTitle => 'Jak ti důvěřují ostatní uzly';

  @override
  String get profileFriendsTrustSubtitle =>
      'Průměr z veřejných sdílení důvěry ostatních uzlů, která tento uzel přijal, podle štítků.';

  @override
  String get profileEvaluationsLoadFailed => 'Ohodnocení se nepodařilo načíst';

  @override
  String get profileNoEvaluations => 'Zatím žádná ohodnocení';

  @override
  String get profileNoEvaluationsHint =>
      'Ohodnoť příspěvky pomocí Trust Compass a tvoje historie ohodnocení se tady objeví.';

  @override
  String get profileNoContent => '(bez obsahu)';

  @override
  String profilePostsInTag(String tag) {
    return 'příspěvky se štítkem #$tag';
  }

  @override
  String get profileClearFilter => 'zrušit';

  @override
  String get profilePostsSearchHint => 'Hledat v těchto příspěvcích';

  @override
  String profileNoPostsInTag(String tag) {
    return '— zatím žádné příspěvky se štítkem #$tag —';
  }

  @override
  String get profileNoPostsYet => '— zatím žádné příspěvky —';

  @override
  String get profileNoPostsFromNode =>
      '— od tohoto uzlu zatím žádné příspěvky —';

  @override
  String get networkLoadOlderPosts => 'Načíst starší příspěvky';

  @override
  String get networkAskingOlderPosts => 'Získávání starších příspěvků';

  @override
  String get networkShelfArrived => 'Nové odpovídající příspěvky dorazily';

  @override
  String get networkAskFailed =>
      'Požadavek do sítě se nepodařilo spustit. Zkuste to znovu.';

  @override
  String get networkAskRetry => 'Zkusit znovu';

  @override
  String get networkNoResultYet =>
      'Ze sítě zatím nedorazilo nic nového; zkuste to později';

  @override
  String get networkLoadNewerReplies => 'Načíst novější odpovědi';

  @override
  String get networkAskingNewerReplies => 'Získávání novějších odpovědí';

  @override
  String get networkRepliesStillRunning =>
      'Předchozí požadavek do sítě stále běží; nebyl odeslán žádný nový požadavek';

  @override
  String get networkRepliesArrived => 'Nové odpovídající reakce dorazily';

  @override
  String get profileMessageTooltip => 'Napsat zprávu';

  @override
  String profileRatingsLoadFailed(String error) {
    return 'Tvoje hodnocení tohoto autora se nepodařilo načíst: $error';
  }

  @override
  String get profileNotRatedYet => 'Tohoto autora jsi zatím neohodnotil';

  @override
  String get profileNotRatedYetHint =>
      'Tady jde o tvůj vlastní pohled: ohodnoť příspěvky autora pomocí Trust Compass a tvoje ohodnocení podle štítků se tady objeví.';

  @override
  String profileTagChipSemantics(String tag, String score, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      many: '$count příspěvku',
      few: '$count příspěvky',
      one: '$count příspěvek',
    );
    return '#$tag: $score z 5, ohodnotil jsi $_temp0';
  }

  @override
  String get profileRestOfTags => 'ostatní štítky';

  @override
  String profileRadarTopTags(int shown, int total) {
    String _temp0 = intl.Intl.pluralLogic(
      shown,
      locale: localeName,
      other: '$shown z $total štítků v grafu; oblak níže vypisuje všechny',
      many: '$shown z $total štítků v grafu; oblak níže vypisuje všechny',
      few: '$shown z $total štítků v grafu; oblak níže vypisuje všechny',
      one: '1 z $total štítků v grafu; oblak níže vypisuje všechny',
    );
    return '$_temp0';
  }

  @override
  String get profileEditorTitle => 'Upravit profil';

  @override
  String get profileEditorNicknameLabel => 'Přezdívka';

  @override
  String get profileEditorNicknameHint =>
      'Jméno, které uvidí ostatní uživatelé';

  @override
  String get profileEditorAvatarLabel => 'URL avatara';

  @override
  String get profileEditorAvatarUrlHint => 'https://example.com/me.png';

  @override
  String get profileEditorAboutLabel => 'O sobě';

  @override
  String get profileTabMedia => 'Média';

  @override
  String get profileMediaEmpty =>
      'Od tohoto autora nemáme uložené žádné mediální příspěvky.';

  @override
  String get profileEditorAboutHint =>
      'Tvá tvorba, místa nebo témata, na která se lidé můžou ptát';

  @override
  String get profileEditorWebsiteLabel => 'Web';

  @override
  String get profileEditorWebsiteHint => 'https://tvujweb.example';

  @override
  String get profileEditorKind0Note =>
      'Tvůj profil se publikuje jako standardní Nostr událost kind-0 — zobrazí ho jakýkoli Nostr klient.';

  @override
  String get profileEditorSaved => 'Profil uložen a publikován';

  @override
  String profileEditorLoadFailed(String error) {
    return 'Současný profil se nepodařilo načíst: $error';
  }

  @override
  String profileEditorSaveFailed(String error) {
    return 'Uložení se nezdařilo: $error';
  }

  @override
  String get dmHomeTitle => 'chat';

  @override
  String dmListLoadFailed(String error) {
    return 'Chyba: $error';
  }

  @override
  String get dmNoConversations =>
      'Zatím žádné konverzace.\nZačni ji z profilu.';

  @override
  String get dmNoMessages => 'Zatím žádné zprávy — řekni ahoj.';

  @override
  String get postOptionsShare => 'Poslat / sdílet…';

  @override
  String get postShareSendDm => 'Poslat ve zprávě Hyfae';

  @override
  String get postShareCopyLink => 'Kopírovat odkaz na příspěvek';

  @override
  String get postShareCopyAuthor => 'Kopírovat npub autora';

  @override
  String get postShareSystem => 'Sdílet do jiné aplikace';

  @override
  String get postShareTextOnlyNotice =>
      'Text a Nostr odkaz; média zůstanou v Hyfae, dokud si je neuložíš.';

  @override
  String get postShareCopied => 'Zkopírováno';

  @override
  String postShareSaveMedia(int index) {
    return 'Uložit médium $index';
  }

  @override
  String get sharedPostTitle => 'Sdílený příspěvek';

  @override
  String get sharedPostReadOnly =>
      'Čteš veřejný obsah bez účtu. Pro hodnocení, odpovědi a zprávy si vytvoř účet nebo se přihlas.';

  @override
  String get sharedPostCreateAccount => 'Vytvořit účet';

  @override
  String get sharedPostLogin => 'Přihlásit se';

  @override
  String get sharedPostNotFound =>
      'Relé odpověděly, ale příspěvek nebyl nalezen. Může být nedostupný, nemusí být smazaný.';

  @override
  String sharedPostFetchFailed(String error) {
    return 'Načtení sdíleného příspěvku selhalo: $error';
  }

  @override
  String get dmSharedPost => 'Sdílený příspěvek';

  @override
  String composeMediaMirrorsLabel(int index) {
    return 'Přímé zrcadlové adresy pro médium $index (volitelné)';
  }

  @override
  String get composeMediaMirrorsHint =>
      'https://mujweb.cz/obrazek.jpg, https://mirror.example/obrazek.jpg';

  @override
  String get composeMediaMirrorsInvalid =>
      'U každého média zadej nejvýše čtyři platné http(s) adresy přímých souborů.';

  @override
  String get dmRemoveAttachment => 'Odebrat přiložený příspěvek';

  @override
  String get dmInvalidReference => 'Odkaz na přiložený příspěvek je neplatný.';

  @override
  String get dmMessageHint => 'Zpráva...';

  @override
  String dmSendFailed(String error) {
    return 'Zpráva nebyla odeslána: $error';
  }

  @override
  String commentPostFailed(String error) {
    return 'Komentář nebyl odeslán: $error';
  }

  @override
  String get searchTitle => 'Hledání';

  @override
  String get searchFieldHint => 'Lidé, příspěvky, štítky, články...';

  @override
  String get searchScopePeople => 'Lidé';

  @override
  String get searchScopePosts => 'Obsah';

  @override
  String get searchScopeTags => 'Štítky';

  @override
  String get searchScopeArticles => 'Články';

  @override
  String searchFailed(String error) {
    return 'Hledání selhalo: $error';
  }

  @override
  String get searchEmptyHint =>
      'Hledej lidi, příspěvky, štítky a články, které máš uložené.';

  @override
  String get searchNothingFound => 'Ve tvých uložených datech nic nenalezeno.';

  @override
  String get searchAskNetwork => 'Zeptat se sítě';

  @override
  String get searchAskingPeers =>
      'Požadavek byl odeslán dostupným peerům. Odpovědi mohou dorazit později; lokální výsledky můžeš obnovit.';

  @override
  String get searchNetworkRefresh => 'Obnovit lokální výsledky';

  @override
  String get networkAskConsentTitle => 'Odeslat tenhle veřejný požadavek?';

  @override
  String get networkAskConsentBody =>
      'Peeri uvidí požadavek včetně hledaného textu, autora, štítku nebo identifikátoru události. Odpovědět mohou jen peeri, kteří mají shodu, a odpověď není zaručená.';

  @override
  String get networkAskConsentYes => 'Ano';

  @override
  String get networkAskConsentNo => 'Ne';

  @override
  String searchHeldPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count zadržených příspěvků',
      many: '$count zadrženého příspěvku',
      few: '$count zadržené příspěvky',
      one: '$count zadržený příspěvek',
    );
    return '$_temp0';
  }

  @override
  String searchArticleBy(String author) {
    return 'od $author';
  }

  @override
  String get searchFollowing => 'Sleduješ';

  @override
  String searchFollowFailed(String error) {
    return 'Selhalo: $error';
  }

  @override
  String get bazaarTitle => 'Myceliové tržiště';

  @override
  String get bazaarTabAvailable => 'Nabízí se';

  @override
  String get bazaarTabNeeded => 'Hledá se';

  @override
  String bazaarLoadFailed(String error) {
    return 'Myceliová síť se nepodařila načíst: \n$error';
  }

  @override
  String get bazaarListingToolUnavailable =>
      'Nástroj nabídek (FFI skeleton) zatím není připojen.';

  @override
  String get bazaarAddResource => 'Přidat zdroj';

  @override
  String get bazaarQuietHere => 'Myceliová síť je tu tichá.';

  @override
  String bazaarTrustBadge(int percent) {
    return '$percent% důvěry';
  }

  @override
  String bazaarOwner(String owner) {
    return 'Vlastník: $owner';
  }

  @override
  String get notificationsTitle => 'Oznámení';

  @override
  String get eventsTitle => 'Události';

  @override
  String get drawerEvents => 'Události';

  @override
  String get eventsPlaceHint => 'Město nebo oblast, např. Praha';

  @override
  String get eventsApplyPlace => 'Zobrazit události v oblasti';

  @override
  String get eventsEmpty => 'Zatím tu nejsou žádné nadcházející události.';

  @override
  String get eventFromNetwork => 'Z vaší důvěryhodné sítě';

  @override
  String get eventFriendsAttending => 'Přátelé se zúčastní';

  @override
  String get eventFriendBoosted => 'Posíleno někým, koho sledujete';

  @override
  String get eventsUseMyLocation => 'Použít mou polohu';

  @override
  String get eventsChooseLocation => 'Vybrat na mapě';

  @override
  String get eventsRadiusLabel => 'Poloměr okolí';

  @override
  String eventsRadiusKm(int km) {
    return 'Do $km km';
  }

  @override
  String eventsDistance(Object distance) {
    return 'Vzdálenost $distance';
  }

  @override
  String get eventsCreateProximityAlert => 'Vytvořit upozornění na okolí';

  @override
  String get eventsProximityAlerts => 'Upozornění na okolí';

  @override
  String get eventsNoProximityAlerts =>
      'Zatím nemáte upozornění na okolí. Vytvořte ho z filtru polohy událostí.';

  @override
  String get eventsAlertNameLabel => 'Název upozornění (volitelný)';

  @override
  String get eventsAlertLocationRequired => 'Nejprve vyberte polohu.';

  @override
  String get notificationsEventNearby =>
      'Nová událost poblíž vašeho upozornění';

  @override
  String get eventsAttendingLabel => 'potvrzeno';

  @override
  String get eventsTentativeLabel => 'zvažuje';

  @override
  String get eventsJoin => 'Připojit se';

  @override
  String get eventsInterested => 'Mám zájem';

  @override
  String get eventsJoined => 'Jdu';

  @override
  String get eventDetailsTitle => 'Detail události';

  @override
  String get eventCreateTitle => 'Nová událost';

  @override
  String get eventCreated => 'Událost vytvořena';

  @override
  String get eventTitleLabel => 'Název';

  @override
  String get eventDescriptionLabel => 'Popis';

  @override
  String get eventLocationLabel => 'Místo konání nebo odkaz';

  @override
  String get eventPlaceTagLabel => 'Město nebo oblast (štítek)';

  @override
  String get eventTagsLabel => 'Témata (oddělená čárkami)';

  @override
  String get eventStart => 'Začátek';

  @override
  String get eventEnd => 'Konec';

  @override
  String get eventClearEnd => 'Bez konce';

  @override
  String get eventPublish => 'Publikovat událost';

  @override
  String get eventRequiredFields => 'Název a oblast jsou povinné';

  @override
  String get eventEndBeforeStart => 'Konec musí být později než začátek';

  @override
  String get eventUseGps => 'Použít aktuální polohu';

  @override
  String get eventChooseMap => 'Vybrat na mapě';

  @override
  String get eventApproximate => 'Přibližná oblast';

  @override
  String get eventPrecise => 'Přesné místo';

  @override
  String geohashLabel(String geohash) {
    return 'Geohash: $geohash';
  }

  @override
  String eventGeohashPrecision(String geohash, String precision) {
    return 'Geohash: $geohash ($precision)';
  }

  @override
  String get eventConfirmLocation => 'Použít tuto polohu';

  @override
  String get eventLocationFailed =>
      'Polohu se nepodařilo zjistit. Vyberte bod na mapě nebo zadejte oblast ručně.';

  @override
  String get composeMentionEvent => 'Zmínit událost';

  @override
  String get composePlaceRequired => 'Zadejte město nebo oblast příspěvku';

  @override
  String get eventEditTitle => 'Upravit událost';

  @override
  String get eventSave => 'Uložit událost';

  @override
  String get eventOrganizing => 'Organizuji';

  @override
  String get agendaEmpty => 'Zatím nemáte vlastní ani zúčastněné události.';

  @override
  String get postsMapTitle => 'Mapa příspěvků';

  @override
  String get postsMapEmpty =>
      'Zatím zde nejsou žádné příspěvky s polohou na mapě.';

  @override
  String get eventsMapEmpty =>
      'Zatím zde nejsou žádné události s polohou na mapě.';

  @override
  String get eventsDiscover => 'Objevovat';

  @override
  String get eventsAgenda => 'Agenda';

  @override
  String get eventsCalendar => 'Kalendář';

  @override
  String get eventsPreviousMonth => 'Předchozí měsíc';

  @override
  String get eventsNextMonth => 'Další měsíc';

  @override
  String get eventsToday => 'Dnes';

  @override
  String get eventsMap => 'Mapa';

  @override
  String get eventsAttendees => 'Účastníci';

  @override
  String get eventsNoAttendees =>
      'Zatím nemáte žádné potvrzené ani zvažované účastníky.';

  @override
  String get eventDeleteTitle => 'Smazat událost';

  @override
  String eventDeleteConfirm(String title) {
    return 'Smazat „$title“? Na tomto zařízení to nejde vrátit zpět.';
  }

  @override
  String get notificationsEventAccepted => 'Někdo se připojil k vaší události';

  @override
  String get notificationsEventTentative => 'Někdo má zájem o vaši událost';

  @override
  String get notificationsEventDeclined =>
      'Někdo zrušil účast na vaší události';

  @override
  String get notificationsActiveThreads => 'Aktivní diskuze';

  @override
  String get notificationsActiveThreadsScope =>
      'Sledované příspěvky s komentáři za posledních 7 dní';

  @override
  String get notificationsReplyToYourComment => 'Odpověď na váš komentář';

  @override
  String get notificationsPostQuoted => 'Váš příspěvek byl citován';

  @override
  String get notificationsPostReposted => 'Váš příspěvek byl sdílen';

  @override
  String get notificationsBellTooltip => 'oznámení';

  @override
  String get notificationsMarkAllRead => 'označit vše jako přečtené';

  @override
  String get notificationsEmpty =>
      'zatím nic — oznámení o tom, co tvůj uzel přijímá, se objeví tady';

  @override
  String get notificationsFollowReceived => 'tě začal sledovat';

  @override
  String get flaggerRosterTitle => 'Vliv hlášení';

  @override
  String get flaggerRosterSubtitle =>
      'Vyber, čí štítky mohou ovlivnit to, co vidíš';

  @override
  String get flaggerRosterEmpty =>
      'Na tomto zařízení nejsou žádná hlášení od jiných lidí.';

  @override
  String flaggerTrustOverall(String trust) {
    return 'celková důvěra $trust';
  }

  @override
  String flaggerTrustFlagging(String trust) {
    return 'důvěryhodnost hlášení $trust';
  }

  @override
  String get flaggerActingImpact => 'Ovlivňuje tvé zobrazení';

  @override
  String get flaggerManage => 'Spravovat';

  @override
  String get flaggerDetails => 'Podrobnosti';

  @override
  String get flaggerDetailTitle => 'Podrobnosti o zdroji hlášení';

  @override
  String get flaggerInfluenceEverywhere => 'Vliv hlášení všude';

  @override
  String flaggerInfluenceTag(String tag) {
    return 'Vliv ve štítku #$tag';
  }

  @override
  String get flaggerNoScopedExclusions =>
      'Žádná vyloučení pro jednotlivé štítky.';

  @override
  String get flaggerTagScopes => 'Rozsahy štítků';

  @override
  String get flaggerNoFlags =>
      'Hlášení této osoby nejsou na tomto zařízení uložená.';

  @override
  String get flaggerActingIncomplete =>
      'Některé účinky hlášení se nepodařilo určit. Seznam nemusí být úplný.';

  @override
  String flaggerExclusionFailed(String error) {
    return 'Vliv hlášení se neaktualizoval: $error';
  }

  @override
  String get flaggerKindPost => 'Příspěvek';

  @override
  String get flaggerKindPerson => 'Osoba';

  @override
  String get flaggerKindMedia => 'Médium';

  @override
  String get flaggerVoteAgree => 'Tvůj hlas: souhlas';

  @override
  String get flaggerVoteDisagree => 'Tvůj hlas: nesouhlas';

  @override
  String get flaggerVoteNone => 'Tvůj hlas: žádný';

  @override
  String get flaggerEffectHide => 'Skryto';

  @override
  String get flaggerEffectBlur => 'Rozmazáno';

  @override
  String get flaggerEffectDetach => 'Odebráno z kanálů';

  @override
  String get flaggerEffectBadge => 'Pouze označení';

  @override
  String get flaggerEffectExcluded => 'Vyloučeno tvým nastavením';

  @override
  String get flaggerEffectInert => 'Bez účinku';

  @override
  String flaggerContributionWeight(String weight) {
    return 'příspěvek $weight';
  }

  @override
  String get profileTabModeration => 'Moderování';

  @override
  String get notificationFlagsSection => 'Hlášení';

  @override
  String get personFlagInboxEmpty => 'Na tomto zařízení nejsou hlášení osob.';

  @override
  String get personFlagYourVoteAgree => 'tvůj hlas: souhlas';

  @override
  String get personFlagYourVoteDisagree => 'tvůj hlas: nesouhlas';

  @override
  String get personFlagInboxExcluded => 'jeho vliv je vypnutý';

  @override
  String get personFlagAnchorMissing =>
      'Před hlasováním znovu načti toto hlášení.';

  @override
  String personFlagInboxActionFailed(String error) {
    return 'Rozhodnutí o hlášení se neuložilo: $error';
  }

  @override
  String get personFlagInboxLoadFailed =>
      'Příchozí hlášení se nepodařilo načíst.';

  @override
  String get notificationsHistorySection => 'historie';

  @override
  String get notificationsFetchingSection => 'načítání';

  @override
  String notificationsFetchingTagRange(String tag) {
    return 'načítám příspěvky se štítkem #$tag ze sítě';
  }

  @override
  String get notificationsFetchingAuthorRange =>
      'načítám historii autora ze sítě';

  @override
  String get notificationsFetchingArticleRevision =>
      'načítám revizi článku wiki ze sítě';

  @override
  String get notificationsFetchingEvent => 'načítám chybějící událost ze sítě';

  @override
  String notificationsQueryingNetwork(String queryId) {
    return 'dotazuji síť ($queryId)';
  }

  @override
  String notificationsNetworkSection(int connected, int total) {
    return 'síť ($connected/$total připojeno)';
  }

  @override
  String get notificationsRelayOff => 'vypnuto';

  @override
  String get notificationsDmTitle => 'přímá zpráva';

  @override
  String get notificationsCommentOnYourPost => 'komentář k tvému příspěvku';

  @override
  String get notificationsRatingOnYourPost => 'ohodnocení tvého příspěvku';

  @override
  String notificationsQuality(int quality) {
    return 'kvalita $quality %';
  }

  @override
  String get notificationsPostMentionsYours => 'příspěvek zmiňuje tvůj';

  @override
  String get notificationsPersonMentionsYou => 'zmínili tě';

  @override
  String get notificationsSubscriptionPost => 'nový příspěvek z odběru';

  @override
  String get notificationsWikiMergeRequest => 'wiki žádost o sloučení';

  @override
  String notificationsActionFailed(String action) {
    return '$action selhalo';
  }

  @override
  String notificationsActionFailedTarget(String action, String target) {
    return '$action selhalo — $target';
  }

  @override
  String get wotHistoryTitle => 'Moje ohodnocení';

  @override
  String get wotHistoryLoadFailed => 'Ohodnocení se nepodařilo načíst';

  @override
  String get wotHistoryEmptyHint =>
      'Ohodnoť příspěvky pomocí Trust Compass\na tvoji historii ohodnocení uvidíš tady.';

  @override
  String get wotHistoryAgree => 'souhlas';

  @override
  String get wotHistoryDisagree => 'nesouhlas';

  @override
  String get wotHistoryNeutral => 'neutrální';

  @override
  String wotHistoryDaysAgo(int days) {
    String _temp0 = intl.Intl.pluralLogic(
      days,
      locale: localeName,
      other: 'před $days dny',
      many: 'před $days dny',
      few: 'před $days dny',
      one: 'před $days dnem',
    );
    return '$_temp0';
  }

  @override
  String wotHistoryHoursAgo(int hours) {
    String _temp0 = intl.Intl.pluralLogic(
      hours,
      locale: localeName,
      other: 'před $hours hodinami',
      many: 'před $hours hodinami',
      few: 'před $hours hodinami',
      one: 'před $hours hodinou',
    );
    return '$_temp0';
  }

  @override
  String wotHistoryMinutesAgo(int minutes) {
    String _temp0 = intl.Intl.pluralLogic(
      minutes,
      locale: localeName,
      other: 'před $minutes minutami',
      many: 'před $minutes minutami',
      few: 'před $minutes minutami',
      one: 'před $minutes minutou',
    );
    return '$_temp0';
  }

  @override
  String get wotHistoryJustNow => 'právě teď';

  @override
  String get communityAddNoteTitle => 'Přidat poznámku komunity';

  @override
  String get communityUpdateNoteTitle => 'Aktualizovat svou poznámku komunity';

  @override
  String communityOneNotePerPerson(String author) {
    return 'Jedna poznámka na osobu: tohle nahradí tvou současnou poznámku u příspěvku od $author.';
  }

  @override
  String get communityAnchoredToSpan => 'ukotveno k úryvku';

  @override
  String get communityNoteHint => 'Jaký kontext tento příspěvek potřebuje?';

  @override
  String get communityAddNoteButton => 'Přidat poznámku';

  @override
  String get communityUpdateNoteButton => 'Aktualizovat poznámku';

  @override
  String get communityNoteAdded => 'Poznámka komunity přidána';

  @override
  String get communityNoteUpdated => 'Poznámka komunity aktualizována';

  @override
  String communityNoteSaveFailed(String error) {
    return 'Poznámka nebyla uložena: $error';
  }

  @override
  String communityNoteCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'poznámek komunity',
      many: 'poznámky komunity',
      few: 'poznámky komunity',
      one: 'poznámka komunity',
    );
    return '$_temp0';
  }

  @override
  String get communityStaleAnchor => 'ukotvený text už v příspěvku není';

  @override
  String debugLoadError(String error) {
    return 'Chyba: $error';
  }

  @override
  String get feedSearchArticlesTooltip => 'Hledat články';

  @override
  String get feedMenuTooltip => 'Menu';

  @override
  String get feedFilterTooltip => 'Filtrovat příspěvky';

  @override
  String get feedFilteredTooltip => 'Příspěvky filtrovány — klepni pro úpravu';

  @override
  String get feedComposeTooltip => 'Napsat';

  @override
  String get feedEmptyAll => 'Zatím žádné příspěvky. Klepni na + a napiš něco.';

  @override
  String get feedEmptyFriends =>
      'Zatím žádné příspěvky od sledovaných.\nZačni někoho sledovat a uvidíš jeho příspěvky.';

  @override
  String get feedEmptyDiscovery =>
      'Zatím nic nenačteno.\nObjevovací kruh se plní, jak budou relaye streamovat.';

  @override
  String feedEmptyTag(String tag) {
    return 'Zatím žádné příspěvky s #$tag.\nBuď první, kdo tady napíše.';
  }

  @override
  String feedBlockTagTitle(String tag) {
    return 'Zablokovat #$tag?';
  }

  @override
  String get feedBlockTagBody =>
      'Nic se zablokovaným štítkem se na tomto zařízení neukládá. Zadržené příspěvky s tímto štítkem se smažou (tvoje vlastní zůstanou). Štítek můžeš kdykoli odblokovat v prohlížeči štítků — začne zase prázdný.';

  @override
  String get feedBlockTagConfirm => 'Zablokovat';

  @override
  String get feedBlockTagFailed =>
      'Štítek se nepodařilo zablokovat — zkus to znovu';

  @override
  String get feedDiscoverPeopleTitle => 'Objevuj lidi';

  @override
  String get feedDiscoverPeopleBody =>
      'Procházej příspěvky ze širší sítě a najdi lidi, které stojí za to sledovat.';

  @override
  String get feedRailFriends => 'Přátelé';

  @override
  String get feedRailDiscover => 'Objevovat';

  @override
  String get feedRailHome => 'Domů';

  @override
  String get feedRailSubscriptions => 'Odběry';

  @override
  String get feedSubscribedStripTitle => 'VAŠE ŠTÍTKY';

  @override
  String feedSubscribedStripMore(int count) {
    return '+$count další';
  }

  @override
  String get feedSubscribedStripEmpty =>
      'Odebírejte štítky a objeví se zde, nejživější jako první.';

  @override
  String feedEmptyAggregate(String name) {
    return 'Zatím nic - příspěvky se štítky agregace $name se tu shromáždí.';
  }

  @override
  String get tagBrowserTitle => 'Procházet štítky';

  @override
  String get tagBrowserSearchHint => 'Hledat štítky...';

  @override
  String tagBrowserDiscoveryFailed(String error) {
    return 'Objevování štítků selhalo: $error';
  }

  @override
  String tagBrowserPinTag(String tag) {
    return 'Připnout #$tag';
  }

  @override
  String tagBrowserPostCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      many: '$count příspěvku',
      few: '$count příspěvky',
      one: '$count příspěvek',
    );
    return '$_temp0';
  }

  @override
  String get subscriptionsTitle => 'Odběry';

  @override
  String get subscriptionsTagsHeader => 'Sledované štítky';

  @override
  String get subscriptionsAggregatesHeader => 'Agregace';

  @override
  String get subscriptionsEmptyHint =>
      'Není nic připnuto. Použijte + u feedu k nalezení a připnutí štítků.';

  @override
  String subscriptionsPostCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      few: '$count příspěvky',
      one: '$count příspěvek',
    );
    return '$_temp0';
  }

  @override
  String get subscriptionsOpenTag => 'Otevřít';

  @override
  String get subscriptionsUnpin => 'Odepnout';

  @override
  String get subscriptionsBlock => 'Blokovat';

  @override
  String get subscriptionsTagSettingsTooltip => 'Nastavení štítku';

  @override
  String get subscriptionsNewAggregate => 'Nová agregace';

  @override
  String get subscriptionsBrowseTags => 'Procházet značky';

  @override
  String get subscriptionsEditAggregate => 'Upravit agregaci';

  @override
  String get subscriptionsDeleteAggregate => 'Smazat agregaci';

  @override
  String get subscriptionsAggregateNameHint => 'Název (např. tech)';

  @override
  String get subscriptionsAddTagHint => 'Přidat štítek…';

  @override
  String get subscriptionsInvalidTag => 'Neplatný štítek';

  @override
  String get subscriptionsSave => 'Uložit';

  @override
  String get subscriptionsCancel => 'Zrušit';

  @override
  String subscriptionsBlockConfirmTitle(Object tag) {
    return 'Blokovat #$tag?';
  }

  @override
  String get subscriptionsBlockConfirmBody =>
      'Blokování štítku odstraní jeho obsah z tohoto zařízení a zastaví jeho ukládání.';

  @override
  String get tagBrowserJoin => 'Připojit se';

  @override
  String get tagBrowserGoTo => 'Přejít na';

  @override
  String get tagBrowserLeave => 'Opustit';

  @override
  String get tagBrowserBlockedHeader => 'Zablokované';

  @override
  String get tagBrowserBlockedSubtitle =>
      'Zablokováno — nic s tímto štítkem se neukládá';

  @override
  String get tagBrowserUnblock => 'Odblokovat';

  @override
  String tagBrowserRoutedViaTrustedSignals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'směrováno přes $count důvěryhodných signálů',
      many: 'směrováno přes $count důvěryhodného signálu',
      few: 'směrováno přes $count důvěryhodné signály',
      one: 'směrováno přes $count důvěryhodný signál',
    );
    return '$_temp0';
  }

  @override
  String tagBrowserSignalers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count signalizujících',
      many: '$count signalizujícího',
      few: '$count signalizující',
      one: '$count signalizující',
    );
    return '$_temp0';
  }

  @override
  String get threadTitle => 'Vlákno';

  @override
  String get threadReplySent => 'Odpověď odeslána';

  @override
  String threadReplyFailed(String error) {
    return 'Selhalo: $error';
  }

  @override
  String threadBlockedTagTitle(String tag) {
    return 'Tento příspěvek je pod zablokovaným štítkem #$tag';
  }

  @override
  String threadBlockedTagBody(String tag) {
    return 'Zablokoval jsi #$tag. Příspěvek se nikdy neuložil. Stáhni ho jen pro toto zobrazení, nebo štítek odblokuj a stáhni.';
  }

  @override
  String get threadFetchAnyway => 'Přesto stáhnout';

  @override
  String threadUnblockTagAndFetch(String tag) {
    return 'Odblokovat #$tag a stáhnout';
  }

  @override
  String get threadTagRepairTitle => 'Návrhy oprav štítků';

  @override
  String get threadDisputeResolveValid => 'Správná oprava';

  @override
  String get threadDisputeResolveInvalid => 'Špatná oprava';

  @override
  String get threadDisputeResolveHint =>
      'Jste autor příspěvku: posouzení opravy ovlivní důvěru navrhovatele v tento tag.';

  @override
  String get threadDisputesWord => ' zpochybňuje ';

  @override
  String get threadSuggestTagRepair => 'Navrhnout opravu štítků';

  @override
  String get threadNoReplies => 'Zatím žádné odpovědi. Buď první!';

  @override
  String get threadAskNetwork => 'Zeptat se sítě';

  @override
  String get threadAskingNetwork => 'Ptám se sítě na odpovědi…';

  @override
  String get commentAgreementPositive => 'shoda s rodičovským příspěvkem';

  @override
  String get commentAgreementNegative => 'nesouhlas s rodičovským příspěvkem';

  @override
  String get commentAgreementNeutral =>
      'neutrální postoj k rodičovskému příspěvku';

  @override
  String commentReplyAgreementMean(String value) {
    return 'průměrná shoda odpovědí: $value';
  }

  @override
  String get peoplePickerTitle => 'Zmínit osobu';

  @override
  String get peoplePickerSearchHint => 'jméno nebo npub';

  @override
  String get peoplePickerFollowed => 'sledované osoby';

  @override
  String get peoplePickerResults => 'výsledky hledání';

  @override
  String get peoplePickerNoResults => 'Žádná známá osoba neodpovídá.';

  @override
  String peoplePickerSearchFailed(String error) {
    return 'Hledání lidí se nezdařilo: $error';
  }

  @override
  String get threadRateThisPost => 'Ohodnotit tento příspěvek';

  @override
  String threadReplyingTo(String name) {
    return 'Odpovídáš @$name';
  }

  @override
  String get threadReplyHint => 'Napiš svou odpověď';

  @override
  String get threadReplyButton => 'Odpovědět';

  @override
  String get composeTitle => 'napsat';

  @override
  String get composeEmptyWarning => 'Napiš něco nebo přilož médium';

  @override
  String get composeTagWarning =>
      'Přidej alespoň jeden štítek - podle štítků tě čtenáři najdou';

  @override
  String composeFailed(String error) {
    return 'Selhalo: $error';
  }

  @override
  String get composeContentHint => 'Co ti roste?';

  @override
  String get composeGalleryButton => 'Galerie';

  @override
  String get composeCameraButton => 'Fotoaparát';

  @override
  String get composeVideoButton => 'Video';

  @override
  String composeAttachedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count připojených souborů',
      many: '$count připojeného souboru',
      few: '$count připojené soubory',
      one: '$count připojený soubor',
    );
    return '$_temp0';
  }

  @override
  String get composeTagSearchHint => 'Hledat nebo vytvořit štítek...';

  @override
  String get suggestedTagsLabel => 'Navrhované štítky';

  @override
  String get modelDownloadTitle => 'Navrhování štítků';

  @override
  String get modelDownloadBody =>
      'Stáhni si jednou malý jazykový model (~9 MB) a při psaní příspěvků dostávej návrhy štítků. Zůstane na tomto zařízení.';

  @override
  String get modelDownloadNow => 'Stáhnout teď';

  @override
  String get modelDownloadSkip => 'Teď ne';

  @override
  String get modelDownloadFailed => 'Stažení se nezdařilo. Zkusit znovu?';

  @override
  String suggestedTagAddSemantics(String tag) {
    return 'Přidat navrhovaný štítek $tag';
  }

  @override
  String composeAddTag(String tag) {
    return 'Přidat #$tag';
  }

  @override
  String get composeAddTagsButton => 'Přidat štítky';

  @override
  String get composeAddPlace => 'Přidat místo';

  @override
  String get composePlaceHint => 'Město, kraj nebo místo';

  @override
  String get composeMentionSet => 'Zmínka nastavena';

  @override
  String get composeMentionAPost => 'Zmínit příspěvek';

  @override
  String get composeMentionIdHint => 'vlož ID příspěvku pro zmínku…';

  @override
  String get composeIntentSet => 'Záměr nastaven';

  @override
  String get composeAddIntent => 'Přidat záměr';

  @override
  String get composeIntentCaption =>
      'Ukaž svůj záměr: hravé/vážné, konstruktivní/destruktivní';

  @override
  String get composeUploading => 'Nahrávám...';

  @override
  String get composeSprout => 'Vyklíčit';

  @override
  String get debugCopiedToClipboard => 'Zkopírováno do schránky';

  @override
  String get debugRawEventTitle => 'Surová událost';

  @override
  String get debugNoRawEventStored =>
      '(pro tuto poznámku není uložena žádná surová událost)';

  @override
  String get debugNostrEventSection => 'Událost Nostr';

  @override
  String get debugInfoSection => 'Ladící údaje';

  @override
  String get debugKindLabel => 'Kind';

  @override
  String get debugAuthorLabel => 'Autor';

  @override
  String get debugTagsLabel => 'Štítky';

  @override
  String get debugMediaSection => 'Média';

  @override
  String get debugDimensionsLabel => 'rozměry';

  @override
  String get debugFallbackLabel => 'záložní';

  @override
  String mediaSavedTo(String path) {
    return 'Uloženo do $path';
  }

  @override
  String get mediaDownloadFailed => 'Stažení selhalo';

  @override
  String mediaDownloadFailedWithReason(String error) {
    return 'Stažení selhalo: $error';
  }

  @override
  String mediaPickerFailed(String error) {
    return 'Výběr souborů se nepodařilo otevřít: $error';
  }

  @override
  String get filterFeedTitle => 'Filtrovat příspěvky';

  @override
  String get filterReset => 'Resetovat';

  @override
  String get filterDialQuality => 'Kvalita';

  @override
  String get filterDialAgreement => 'Souhlas';

  @override
  String get filterDialTrust => 'Důvěra';

  @override
  String get filterDialRecency => 'Aktuálnost';

  @override
  String get filterPresetsHeader => 'presety';

  @override
  String get filterPresetNameHint => 'Název presetu…';

  @override
  String get filterSavePreset => 'uložit';

  @override
  String get filterDone => 'Hotovo';

  @override
  String get filterMediaOnly => 'Pouze příspěvky s médii';

  @override
  String get filterFeedReach => 'Dosah feedu';

  @override
  String get filterReachNear => 'Hlavně z vašeho okolí';

  @override
  String get filterReachBalanced => 'Vyváženě okolí i širší síť';

  @override
  String get filterReachWider => 'Hlavně širší síť';

  @override
  String get feedSparseNear =>
      'Příspěvků z vašeho okolí bylo málo; stránku doplnily širší výsledky.';

  @override
  String get feedSparseWider =>
      'Příspěvků ze širší sítě bylo málo; stránku doplnily výsledky z vašeho okolí.';

  @override
  String get feedSparseExplore =>
      'Pro tuto stránku bylo málo nových nebo nejistých autorů.';

  @override
  String get filterLanguagesTitle => 'Jazyky, kterým rozumíte';

  @override
  String get filterLanguagesAddHint => 'Přidat kód jazyka…';

  @override
  String get filterLanguagesInvalidCode => 'Neplatný kód jazyka';

  @override
  String get filterLanguagesAdd => 'přidat';

  @override
  String get wikiArticleTab => 'Článek';

  @override
  String get wikiDebateTab => 'Debata';

  @override
  String get wikiLineAuthorsTab => 'Autoři řádků';

  @override
  String get wikiSelectRevisionForDebate =>
      'Vyber revizi, jejíž debatu chceš číst.';

  @override
  String get wikiSelectRevisionForBlame =>
      'Vyber revizi, u které chceš zkontrolovat autory řádků.';

  @override
  String wikiDebateForRevision(String revisionId) {
    return 'Běžné komentáře a odpovědi navázané na revizi $revisionId';
  }

  @override
  String get wikiUnknownAuthor => 'Neznámý autor';

  @override
  String get wikiCommentPosted => 'Komentář byl odeslán';

  @override
  String wikiCommentPostFailed(String error) {
    return 'Komentář nebyl odeslán: $error';
  }

  @override
  String wikiDebateLoadFailed(String error) {
    return 'Debatu k této revizi se nepodařilo načíst: $error';
  }

  @override
  String get wikiDebateEmpty =>
      'K této revizi zatím nejsou žádné komentáře. Začni debatu komentářem nejvyšší úrovně.';

  @override
  String wikiReplyingTo(String commentId) {
    return 'Odpověď na komentář $commentId';
  }

  @override
  String get wikiCancelReply => 'Zrušit odpověď';

  @override
  String get wikiDebateComposerHint => 'Okomentuj tuto neměnnou revizi…';

  @override
  String get wikiReplyComposerHint => 'Napiš odpověď…';

  @override
  String wikiBlameForRevision(String revisionId) {
    return 'Obsah a původ každého řádku v revizi $revisionId';
  }

  @override
  String wikiBlameLoadFailed(String error) {
    return 'Autory řádků se nepodařilo načíst: $error';
  }

  @override
  String get wikiBlamePartialHistory =>
      'Místní historie je neúplná. Některé řádky mohou mít starší původ, který tento uzel nedokáže určit, takže přiřazení autorů není úplné.';

  @override
  String get wikiBlameEmpty =>
      'Backend pro tuto revizi nevrátil žádné přiřazení řádků.';

  @override
  String get wikiBlameUnknownOrigin =>
      'Původ nelze určit z místně dostupné historie.';

  @override
  String wikiBlameAttribution(String author, String revisionId) {
    return 'Tento řádek přidal(a) $author v revizi $revisionId';
  }

  @override
  String get wikiBlameCompareOrigin => 'Porovnat s aktuální';

  @override
  String get wikiBlameOriginNotHeld =>
      'Původní revize není místně dostupná pro porovnání.';

  @override
  String get wikiBlameCurrentOrigin =>
      'Tento řádek vznikl ve zobrazené revizi.';

  @override
  String wikiBlameOriginLabel(String revisionId) {
    return 'Původní revize $revisionId';
  }

  @override
  String wikiBlameCurrentLabel(String revisionId) {
    return 'Zobrazená revize $revisionId';
  }

  @override
  String get wikiExactRevisionApproval =>
      'Podpora se vztahuje pouze k této neměnné revizi';

  @override
  String get wikiEndorseWholeRevision => 'Podpořit tuto revizi';

  @override
  String get wikiImproveRevision => 'Vylepšit';

  @override
  String get wikiOwnVerdictLoading => 'Načítání tvého zaznamenaného verdiktu…';

  @override
  String wikiOwnVerdictLoadFailed(String error) {
    return 'Tvůj zaznamenaný verdikt se nepodařilo načíst: $error';
  }

  @override
  String get wikiOwnVerdictNone =>
      'K této neměnné revizi nemáš zaznamenaný žádný verdikt. Pokud neprovedeš žádnou akci, nic se nezaznamená.';

  @override
  String wikiOwnWholeVerdict(String verdict) {
    return 'Tvůj verdikt k celé revizi: $verdict';
  }

  @override
  String wikiOwnRangeVerdict(String verdict, int startLine, int endLine) {
    return 'Tvůj verdikt k řádkům $startLine–$endLine: $verdict';
  }

  @override
  String get wikiEndorseSelectedPassage => 'Podpořit přesně tento úryvek?';

  @override
  String wikiEndorseLineScope(int startLine, int endLine) {
    return 'Včetně řádků $startLine–$endLine v níže uvedené neměnné revizi';
  }

  @override
  String get wikiConfirmPassageEndorsement => 'Podpořit vybrané řádky';

  @override
  String get wikiPassageEndorsed => 'Podpora úryvku byla odeslána';

  @override
  String get wikiSelectionUnavailable =>
      'Vybraný text se nepodařilo přiřadit k řádkům v této neměnné revizi. Podpora nebyla odeslána.';

  @override
  String get wikiRevisionHistoryTooltip => 'Historie revizí';

  @override
  String get wikiLocalGraphTooltip => 'Lokální graf';

  @override
  String get wikiSaveToLibraryTooltip => 'Uložit do knihovny';

  @override
  String get wikiSavedToLibrary => 'Uloženo do tvé knihovny';

  @override
  String wikiSaveFailed(String error) {
    return 'Uložení selhalo: $error';
  }

  @override
  String get wikiMergeRequestsTooltip => 'Požadavky na sloučení';

  @override
  String get wikiEditArticleTooltip => 'Upravit článek';

  @override
  String wikiLoadFailed(String error) {
    return 'Načtení selhalo: $error';
  }

  @override
  String wikiAuthorCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count autorů',
      many: '$count autora',
      few: '$count autoři',
      one: '$count autor',
    );
    return '$_temp0';
  }

  @override
  String wikiRevisionCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count revizí',
      many: '$count revize',
      few: '$count revize',
      one: '$count revize',
    );
    return '$_temp0';
  }

  @override
  String get wikiNoRevisionsYet =>
      'Zatím žádné revize. Buď první, kdo tento článek napíše.';

  @override
  String get wikiTryAgainReachable => 'Zkus to znovu, až bude uzel dostupný.';

  @override
  String get wikiSubjectiveView => 'subjektivní pohled';

  @override
  String get wikiNoRevisionSelected => 'není vybrána revize';

  @override
  String wikiEndorsedBy(int endorseCount, int debunkCount, String revisionId) {
    return 'podpořeno $endorseCount · vyvráceno $debunkCount · zobrazuje se revize $revisionId';
  }

  @override
  String wikiSwitchVersionFailed(String error) {
    return 'Přepnutí verze selhalo: $error';
  }

  @override
  String wikiNowShowingVersion(String author) {
    return 'Nyní se zobrazuje verze od $author';
  }

  @override
  String get wikiYourCurrentVersion => 'tvoje aktuální verze';

  @override
  String get wikiSelectionMenuEndorse => 'podpořit vybrané řádky';

  @override
  String get wikiSelectionMenuSuggestFix => 'Vylepšit';

  @override
  String get wikiVerdictEndorse => 'podpořit';

  @override
  String get wikiVerdictDebunk => 'vyvrátit';

  @override
  String get wikiRevisionEndorsed => 'Podpora revize byla odeslána';

  @override
  String get wikiRevisionDebunked => 'revize vyvrácena';

  @override
  String wikiVerdictFailed(String error) {
    return 'Selhalo: $error';
  }

  @override
  String wikiTagSearchFailed(String error) {
    return 'Hledání selhalo: $error';
  }

  @override
  String wikiNoLocalArticleForTag(String dTag) {
    return 'Pro „$dTag“ zatím nemáš žádný lokální článek.';
  }

  @override
  String get wikiTagsHint => 'Přidat štítek';

  @override
  String wikiTagFeedEmpty(String tag) {
    return 'Žádné místní články se štítkem \"$tag\".';
  }

  @override
  String wikiTagFeedFailed(String error) {
    return 'Kanál štítků selhal: $error';
  }

  @override
  String wikiByAuthor(String name) {
    return 'od $name';
  }

  @override
  String get wikiEditArticleTitle => 'Upravit článek';

  @override
  String wikiProposalFailed(String error) {
    return 'Publikováno, ale návrh na sloučení selhal: $error';
  }

  @override
  String wikiPublishFailed(String error) {
    return 'Publikování selhalo: $error';
  }

  @override
  String wikiPendingVersionsFromNetwork(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count čekajících verzí z tvé sítě',
      many: '$count čekajících verzí z tvé sítě',
      few: '$count čekající verze z tvé sítě',
      one: '$count čekající verze z tvé sítě',
    );
    return '$_temp0';
  }

  @override
  String wikiPendingCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count čekajících',
      many: '$count čekajících',
      few: '$count čekající',
      one: '$count čekající',
    );
    return '$_temp0';
  }

  @override
  String get wikiArticleTitleHint => 'Název článku';

  @override
  String wikiContributorsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count přispěvatelů',
      many: '$count přispěvatele',
      few: '$count přispěvatelé',
      one: '$count přispěvatel',
    );
    return '$_temp0';
  }

  @override
  String wikiBoundToPost(String postId) {
    return 'Vázáno na příspěvek: $postId';
  }

  @override
  String get wikiSourcePost => 'Zdrojový příspěvek';

  @override
  String get wikiAlsoProposeToAuthor =>
      'Zároveň navrhnout jako aktualizaci původnímu autorovi';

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
  String get wikiEditMode => 'Úpravy';

  @override
  String get wikiPreviewMode => 'Náhled';

  @override
  String wikiToolbarHeading(int level) {
    return 'Nadpis $level';
  }

  @override
  String get wikiToolbarBold => 'Tučně';

  @override
  String get wikiToolbarItalic => 'Kurzíva';

  @override
  String get wikiToolbarLink => 'Odkaz';

  @override
  String get wikiToolbarBulletList => 'Odrážky';

  @override
  String get wikiToolbarBlockquote => 'Citace';

  @override
  String get wikiToolbarCode => 'Kód';

  @override
  String get wikiPreviewEmpty => '(zatím žádný obsah)';

  @override
  String get wikiMarkdownHint =>
      'Obsah v Markdownu…\n\nTip: použij # pro sekce';

  @override
  String get wikiPublishAndPropose => 'Publikovat a navrhnout autorovi';

  @override
  String get wikiPublishFork => 'Publikovat fork';

  @override
  String get wikiPublishArticle => 'Publikovat článek';

  @override
  String get wikiSaveEdit => 'Uložit úpravu';

  @override
  String get wikiNewArticle => 'Nový článek';

  @override
  String get wikiCreate => 'Vytvořit';

  @override
  String get wikiHomeTitle => 'wiki';

  @override
  String get wikiTabDiscover => 'Objevovat';

  @override
  String get wikiTabMyArticles => 'Moje články';

  @override
  String get wikiTabSaved => 'Uložené';

  @override
  String get wikiSearchArticlesHint => 'Hledat články';

  @override
  String get wikiDiscoverEmpty =>
      'Zatím žádné články.\nPublikuj nějaký tlačítkem +.';

  @override
  String get wikiLibraryEmptyAuthored => 'Zatím jsi nenapsal žádné články.';

  @override
  String get wikiLibraryEmptySaved =>
      'Ulož si článek a vybuduj si čtenářskou knihovnu.';

  @override
  String wikiRemoveFromLibraryFailed(String error) {
    return 'Odebrání z knihovny se nezdařilo: $error';
  }

  @override
  String get wikiRemoveFromLibrary => 'Odebrat z knihovny';

  @override
  String get wikiNetworkAccuracy => 'přesnost sítě';

  @override
  String get wikiUnrated => 'neohodnoceno';

  @override
  String wikiRevisionsFor(int count, String dTag) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count revizí pro $dTag',
      many: '$count revizí pro $dTag',
      few: '$count revize pro $dTag',
      one: '$count revize pro $dTag',
    );
    return '$_temp0';
  }

  @override
  String wikiDagLoadFailed(String error) {
    return 'Graf revizí se nepodařilo načíst: $error';
  }

  @override
  String get wikiNoRevisionsYetShort => 'Zatím žádné revize.';

  @override
  String get wikiDagLegendTrust => '● důvěra (zelená/jantarová/červená)';

  @override
  String get wikiDagLegendSize => 'Velikost uzlu = čistý počet podpor';

  @override
  String get wikiDagLegendDebunked => '◯ červený kruh = vyvráceno';

  @override
  String get wikiCompareWithAnyRevision => 'Porovnat s libovolnou revizí';

  @override
  String get wikiUseThisVersion => 'Použít tuto verzi';

  @override
  String get wikiForkFromHere => 'Forkovat odsud';

  @override
  String wikiCurrentLabel(String author) {
    return '$author (aktuální)';
  }

  @override
  String wikiAgreement(int percent, int n) {
    return 'souhlas $percent% (n $n)';
  }

  @override
  String get wikiCurrentTrailing => 'aktuální';

  @override
  String get wikiFetchGhostNode => 'Stáhnout';

  @override
  String get wikiCompareRevisionsTitle => 'Porovnat revize';

  @override
  String wikiDiffCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count rozdílů',
      many: '$count rozdílů',
      few: '$count rozdíly',
      one: '$count rozdíl',
    );
    return '$_temp0';
  }

  @override
  String get wikiUseThisResolution => 'Použít toto řešení';

  @override
  String wikiDiffKeepLabel(String label) {
    return 'Ponechat $label';
  }

  @override
  String wikiDiffTakeLabel(String label) {
    return 'Přijmout $label';
  }

  @override
  String get wikiDiffKeepBoth => 'Ponechat obojí';

  @override
  String get wikiLocalGraphTitle => 'Lokální graf';

  @override
  String get wikiGraphNoLinksYet =>
      'Zatím žádné odkazy — použij v textu [[Název článku]], aby se články propojily.';

  @override
  String get wikiMergeRequestsTitle => 'Požadavky na sloučení';

  @override
  String get wikiMergeTabIncoming => 'Příchozí';

  @override
  String get wikiMergeTabOutgoing => 'Odchozí';

  @override
  String get wikiMergeEmptyIncoming =>
      'Nikdo zatím tomuto článku nenavrhl aktualizaci.';

  @override
  String get wikiMergeEmptyOutgoing =>
      'Tomuto článku jsi zatím žádnou aktualizaci nenavrhl.';

  @override
  String wikiProposedBy(String name) {
    return 'Navrhl $name';
  }

  @override
  String wikiProposedTo(String name) {
    return 'Navrženo pro $name';
  }

  @override
  String wikiRespondFailed(String error) {
    return 'Odpověď selhala: $error';
  }

  @override
  String get wikiProposedUpdateTitle => 'Navržená aktualizace';

  @override
  String get wikiMergeDiffOriginal => 'původní';

  @override
  String get wikiMergeDiffProposed => 'navržené';

  @override
  String get wikiMergeViewDiff => 'Zobrazit rozdíly (původní vs. navržené)';

  @override
  String get wikiMergeReject => 'Zamítnout';

  @override
  String get wikiMergeAcceptAndAdopt => 'Přijmout a převzít';

  @override
  String wikiLinkedFrom(int count) {
    return 'Odkazuje sem ($count)';
  }

  @override
  String get wikiAlternateVersionsTitle => 'Alternativní verze';

  @override
  String get wikiAlternateVersionsIntro =>
      'Síť obsahuje více subjektivních pohledů na tento článek. Použij verzi jako svou hlavní, nebo z ní forkni a napiš vlastní.';

  @override
  String get wikiNoAlternateVersions => 'Nenalezeny žádné alternativní verze';

  @override
  String wikiLastUpdated(String date) {
    return 'Naposledy aktualizováno: $date';
  }

  @override
  String get wikiCompareWithCurrent => 'Porovnat s aktuální';

  @override
  String get wikiRatingScaleHarmful => '1 — škodlivé';

  @override
  String get wikiRatingScaleExcellent => '5 — vynikající';

  @override
  String wikiUnanchoredNotes(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'neukotvených poznámek ($count)',
      many: 'neukotvených poznámek ($count)',
      few: 'neukotvené poznámky ($count)',
      one: 'neukotvená poznámka ($count)',
    );
    return '$_temp0';
  }

  @override
  String get composerLanguageLabel => 'Jazyk';

  @override
  String get composeAddTranslation => 'přidat překlad';

  @override
  String get composerLanguageUnspecified => 'Neurčeno';

  @override
  String postLanguageSemantics(String language) {
    return 'Napsáno v jazyce $language';
  }

  @override
  String postLanguageDetectedSemantics(String language) {
    return 'Rozpoznaný jazyk: $language';
  }

  @override
  String get postLanguageNotSpecified => 'Jazyk není určen';

  @override
  String get postSwitchLanguage => 'Dostupné jazyky';

  @override
  String postEditionsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count verzí',
      few: '$count verze',
      one: '1 verze',
    );
    return '$_temp0';
  }

  @override
  String get postOptionsTranslate => 'Přeložit tento příspěvek';

  @override
  String get postOptionsEdit => 'Upravit';

  @override
  String get postOptionsDelete => 'Smazat';

  @override
  String get postDeleteConfirmTitle => 'Smazat tento příspěvek?';

  @override
  String get postDeleteConfirmBody =>
      'Tímto ze svého zařízení odstraníš příspěvek i komentáře pod ním a relay požádáš, aby na něj zapomněly. Tuto akci nelze vrátit.';

  @override
  String get postDeleteConfirmAction => 'Smazat';

  @override
  String get postDeleted => 'Příspěvek smazán';

  @override
  String get postDeleteFailed => 'Příspěvek se nepodařilo smazat';

  @override
  String get postDetachContext => 'Odebrat mé připojení';

  @override
  String get postDetachContextConfirmTitle => 'Odebrat mé připojení?';

  @override
  String get postDetachContextConfirmBody =>
      'Tímto odeberete jen vaše propojení tohoto příspěvku s článkem. Příspěvek, článek i připojení ostatních zůstanou zachována. Relay, které obdrží žádost o smazání, mohou odebrat také své kopie.';

  @override
  String get postDetachContextConfirmAction => 'Odebrat mé připojení';

  @override
  String get postDetachContextPublished =>
      'Vaše připojení bylo odebráno a žádost o jeho smazání byla publikována.';

  @override
  String get postDetachContextLocalOnly =>
      'Vaše připojení bylo odebráno z tohoto zařízení, ale žádost o jeho smazání se nepodařilo publikovat.';

  @override
  String get postDetachContextFailed => 'Vaše připojení se nepodařilo odebrat';

  @override
  String get postDetachContextNotDetached =>
      'Žádné dřívější připojení nebylo odebráno. Zobrazený kontext byl obnoven.';

  @override
  String get wikiAutocompleteHeading => 'Odkaz na článek';

  @override
  String get wikiAutocompleteEmpty =>
      'Žádné lokální články neodpovídají — pokračujte v psaní, nebo uzavřete závorky pro odkaz podle názvu.';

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
      other:
          '$count lidí, kteří se s tebou obvykle neshodnou, tuto kontrolu podporuje',
      many:
          '$count lidí, kteří se s tebou obvykle neshodnou, tuto kontrolu podporuje',
      few:
          '$count lidé, kteří se s tebou obvykle neshodnou, tuto kontrolu podporují',
      one:
          'Jeden člověk, který se s tebou obvykle neshodne, tuto kontrolu podporuje',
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
      'Zdroje, kterým důvěřujete, se neshodují mezi těmito dvěma revizemi';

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
  String get notificationsProfileReady => 'požadovaný profil je připravený';

  @override
  String get notificationsRepliesReady => 'nové odpovědi jsou připravené';

  @override
  String get notificationsShelfReady =>
      'nové příspěvky na Shelf jsou připravené';

  @override
  String notificationsReadyQuery(String queryId) {
    return 'Požadavek $queryId';
  }

  @override
  String notificationsSearchAnswered(String query) {
    return 'Někdo odpovídá: $query';
  }

  @override
  String get notificationsSearchAnsweredGeneric =>
      'Někdo odpovídá na váš dotaz';

  @override
  String get compassDragHint =>
      'Přetáhněte bod tam, kde tenhle příspěvek pro vás je, a pusťte jej.';

  @override
  String get networkMapFollowing => 'Sleduješ';

  @override
  String get networkMapNotFollowed => 'Nesleduješ';

  @override
  String networkMapFollowedVia(Object people) {
    return 'Přes $people';
  }

  @override
  String get networkMapLegendFollowEdgeRow =>
      'Skutečné přímé sledování nebo sledování přes jednu osobu';

  @override
  String get networkMapLegendTooltip => 'Co značky znamenají';

  @override
  String get networkMapLegendTitle => 'Legenda mapy';

  @override
  String get networkMapLegendYouRow => 'Ty — tento uzel';

  @override
  String get networkMapLegendTrustedRow =>
      'Osoba, o které držíš hodnocení důvěry; odstín sílí s důvěrou';

  @override
  String get networkMapLegendFollowRow => 'Sleduješ ji';

  @override
  String get networkMapLegendFollowerRow => 'Sleduje tebe';

  @override
  String get networkMapLegendInboxRow => 'Inbox relay — odtud čte';

  @override
  String get networkMapLegendOutboxRow => 'Outbox relay — sem píše';

  @override
  String get networkMapLegendDisabledRow => 'Tvůj relay, vypnutý';

  @override
  String radarAxisFriendCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count uzlů',
      many: '$count uzlu',
      few: '$count uzly',
      one: '$count uzel',
    );
    return '$_temp0';
  }

  @override
  String get profileAuthorActionsTooltip => 'Akce autora';

  @override
  String get radarLegendNetworkTrust => 'vaše síť';

  @override
  String get radarLegendOwnQuality => 'vaše hodnocení';

  @override
  String profileTagChipCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count hodnocení',
      many: '$count hodnocení',
      few: '$count hodnocení',
      one: '$count hodnocení',
    );
    return '$_temp0';
  }

  @override
  String get feedRailLeaveTag => 'Zpět na Domů';

  @override
  String get feedTagSliceReading => 'Čtete štítek';

  @override
  String tagAskTitle(String tag) {
    return 'Zatím nic pod #$tag';
  }

  @override
  String tagAskRelayPlan(int count, String relay) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Kontroluji $count relé přes $relay',
      many: 'Kontroluji $count relé přes $relay',
      few: 'Kontroluji $count relé přes $relay',
      one: 'Kontroluji 1 relay přes $relay',
    );
    return '$_temp0';
  }

  @override
  String tagAskAction(String tag) {
    return 'Zeptat se sítě na #$tag';
  }

  @override
  String get tagAskSent => 'Dotaz odeslán; čekám na peery';

  @override
  String get tagAskNoResult => 'Ze sítě zatím nic nedorazilo';

  @override
  String get feedGatheringTitle => 'Shromažďuji příspěvky';

  @override
  String feedGatheringRelays(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Ptám se $count relé',
      many: 'Ptám se $count relé',
      few: 'Ptám se $count relé',
      one: 'Ptám se 1 relayu',
    );
    return '$_temp0';
  }

  @override
  String get feedGatheringConnecting => 'Připojuji se k počátečním relé…';

  @override
  String get peopleRecommendTitle => 'Lidé, které můžeš sledovat';

  @override
  String peopleRecommendMutuals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count společných spojení',
      many: '$count společných spojení',
      few: '$count společná spojení',
      one: '1 společné spojení',
    );
    return '$_temp0';
  }

  @override
  String peopleRecommendTags(String tags) {
    return 'příspěvky v $tags';
  }

  @override
  String peopleRecommendVouches(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count zaručených doporučením',
      many: '$count zaručených doporučením',
      few: '$count zaručení doporučením',
      one: '1 zaručený doporučením',
    );
    return '$_temp0';
  }

  @override
  String personSearchVouches(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count zaručených doporučením',
      many: '$count zaručených doporučením',
      few: '$count zaručení doporučením',
      one: '1 zaručený doporučením',
    );
    return '$_temp0';
  }

  @override
  String personSearchMutuals(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count z vaší sítě',
      many: '$count z vaší sítě',
      few: '$count z vaší sítě',
      one: '1 z vaší sítě',
    );
    return '$_temp0';
  }

  @override
  String get composeSuggestTagsPrompt =>
      'Štítky pomáhají síti tento příspěvek najít.';

  @override
  String get composeSuggestTagsAction => 'Navrhnout nové štítky?';

  @override
  String get tagRepairSuggestFromContent => 'Navrhnout štítky z příspěvku';

  @override
  String get feedAddTagTooltip => 'Přidat štítek ke sledování';

  @override
  String get subscriptionsAggregatesEmptyHint =>
      'Zatím žádné. Agregace seskupí několik štítků, abyste je mohli sledovat spolu.';

  @override
  String get subscriptionsNewDot =>
      'Od vaší poslední návštěvy se tady něco změnilo';

  @override
  String get wikiArticleLoadFailed => 'Článek se nepodařilo načíst.';

  @override
  String get feedActivityCardOverline => 'Aktivní štítek';

  @override
  String feedActivityCardCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nedávných příspěvků ve tvé síti',
      many: '$count nedávného příspěvku ve tvé síti',
      few: '$count nedávné příspěvky ve tvé síti',
      one: '$count nedávný příspěvek ve tvé síti',
    );
    return '$_temp0';
  }

  @override
  String feedActivityCardSemanticLabel(String tag, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nedávných příspěvků',
      many: '$count nedávného příspěvku',
      few: '$count nedávné příspěvky',
      one: '$count nedávný příspěvek',
    );
    return '#$tag: $_temp0 ve tvé síti. Otevře štítek.';
  }

  @override
  String get interestPickerTitle => 'Co tě zajímá?';

  @override
  String get interestPickerBody =>
      'Vyber si pár štítků a tvůj Domov se podle nich utvoří. Kdykoli je změníš - ten seznam je jen tvůj.';

  @override
  String get interestPickerSkip => 'Přeskočit';

  @override
  String interestPickerSave(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Sledovat $count štítků',
      many: 'Sledovat $count štítku',
      few: 'Sledovat $count štítky',
      one: 'Sledovat 1 štítek',
    );
    return '$_temp0';
  }

  @override
  String get feedInterestPickerCardTitle => 'Utvoř si svůj feed';

  @override
  String get feedInterestPickerCardBody =>
      'Vyber si štítky, které tě zajímají, a Domov ti je bude shromažďovat.';

  @override
  String get feedInterestPickerCardAction => 'Vybrat zájmy';

  @override
  String get feedEmptyHome =>
      'Tady zatím nic není. Příspěvky se štítky, které sleduješ, se tady shromáždí.';

  @override
  String feedTuningSubscribeBody(String tag) {
    return 'K #$tag se pořád vracíš. Přidat ho do Domova?';
  }

  @override
  String feedTuningLessBody(String tag) {
    return 'Několik příspěvků se štítkem #$tag jsi ohodnotil nízko. Řadit ho v Domově níž? Nic se neskrývá.';
  }

  @override
  String get feedTuningAddToHome => 'Přidat do Domova';

  @override
  String get feedTuningShowLess => 'Zobrazit méně';

  @override
  String get feedTuningNotNow => 'Teď ne';

  @override
  String get tagBrowserActiveNowHeader => 'Aktivní teď';

  @override
  String get tagBrowserActiveNowSubtitle =>
      'Nedávné příspěvky z toho, co toto zařízení drží';

  @override
  String get tagBrowserMostPostsHeader => 'Nejvíce příspěvků';

  @override
  String get tagBrowserPickInterests => 'Vybrat zájmy';

  @override
  String get engineFailedTitle => 'Hyphae se nepodařilo spustit';

  @override
  String get engineFailedStore =>
      'Data uzlu na tomto zařízení se nepodařilo otevřít. Většinou je to plné úložiště, složka jen pro čtení, nebo už otevřené druhé okno hyphae.';

  @override
  String get engineFailedIdentity =>
      'hyphae nedokázalo přečíst klíč, pod kterým za tebe podepisuje, a nový nevytvořilo. Nic se nezveřejnilo a ten tvůj zůstal nedotčený.';

  @override
  String get engineFailedEngine =>
      'Uzel nedokončil své nastavení. Vypadá to na chybu v tomhle sestavení; detaily níž přesně potřebuje hlášení chyby.';

  @override
  String get engineFailedUnknown =>
      'Engine se zastavil dřív, než dokončil start, a nic nepopsal. U sestavení přímo od vývojáře bývá příčinou starší knihovna enginu - po jejím znovu sestavení sem dopíše skutečnou příčinu.';

  @override
  String get engineFailedNonDestructive =>
      'Opakování nic nemaže - ani tvoje data, ani klíč.';

  @override
  String get engineFailedRetry => 'Zkusit znovu';

  @override
  String get engineFailedRetrying => 'Spouštím znovu';

  @override
  String get engineFailedCopy => 'Kopírovat detaily';

  @override
  String get engineFailedDetails => 'Technické detaily';

  @override
  String get engineFailedRestartHint =>
      'Když to přetrvává, aplikaci zavři a znovu otevři.';

  @override
  String get engineFailedReloadHint =>
      'Když to přetrvává, načti tuto stránku znovu.';

  @override
  String get accountGateCreateTitle => 'Vytvořit účet';

  @override
  String get accountGateCreateBody =>
      'Tohle zařízení ještě nemá účet Hyphae. Tvůj klíč bude jen tady a nikde jinde, a zamkne ho heslová fráze níže. Zvol takovou, kterou si budeš pamatovat i za rok, protože nikdo jinou za tebe nenastaví.';

  @override
  String get accountGatePassphraseLabel => 'Heslová fráze';

  @override
  String get accountGatePassphraseConfirmLabel => 'Heslová fráze znovu';

  @override
  String accountGatePassphraseRule(int min) {
    return 'Nejméně $min znaků. Zamyká klíč v tomhle zařízení; není to jméno, e-mail ani fráze, kterou používáš někde jinde.';
  }

  @override
  String get accountGateActionCreate => 'Vytvořit účet';

  @override
  String get accountGateActionHavePhrase => 'Místo toho zadám záchrannou frázi';

  @override
  String get accountGateActionCreateInstead => 'Místo toho vytvořit nový účet';

  @override
  String get accountGateActionHaveBackup =>
      'Místo toho použiju šifrovanou zálohu';

  @override
  String get accountGateImportTitle => 'Otevřít šifrovanou zálohu';

  @override
  String get accountGateImportBody =>
      'Vlož šifrovaný klíč účtu, který máš uložený, a heslo k němu. Ten klíč se stane účtem tohohle zařízení a zamkne se heslovou frází, kterou zvolíš tady. Záloha obsahuje klíč, ne jeho slova, takže ti tohle zařízení už nikdy neukáže záchrannou frázi.';

  @override
  String get accountGateBackupLabel => 'Šifrovaný klíč účtu';

  @override
  String get accountGateBackupHelper =>
      'Ten text, který máš uložený, od ncryptsec1 až na konec. Uložený soubor obsahuje přesně tenhle text.';

  @override
  String get accountGateBackupPasswordLabel => 'Heslo k záloze';

  @override
  String get accountGateBackupPasswordRule =>
      'Heslo, které bylo zvolené při vytvoření zálohy. Není to heslová fráze níže, ta zamyká tohle zařízení a dá se později změnit.';

  @override
  String get accountGateActionImport => 'Otevřít zálohu';

  @override
  String get accountGateErrorBackupMissing =>
      'Nejdřív vlož šifrovaný klíč. Začíná na ncryptsec1.';

  @override
  String get accountGateErrorBackupPasswordMissing =>
      'Zadej heslo k záloze. Bez něj se klíč nedá otevřít.';

  @override
  String get accountGateErrorWrongExportPassword =>
      'Tohle heslo zálohu neotevře. Nic se nezměnilo, zkus to znovu.';

  @override
  String get accountGateErrorBackupUnreadable =>
      'Zálohu nejde přečíst. Zkontroluj, že je vložená celá, od ncryptsec1 až na konec.';

  @override
  String get accountGateUnlockTitle => 'Odemknout účet';

  @override
  String get accountGateUnlockBody =>
      'Tvůj klíč je zamčený v tomhle zařízení. Zadej heslovou frázi, která ho otevře. Aplikace ji neumí přečíst zpátky a nikdo ti nedá novou.';

  @override
  String get accountGateActionUnlock => 'Odemknout';

  @override
  String get accountGateNoRecovery =>
      'Když na heslovou frázi zapomeneš, klíč je pryč. Záchranná fráze je cesta zpět, a jen na zařízení, které s ní bylo nastavené.';

  @override
  String get accountGateRestoreTitle => 'Obnovit ze záchranné fráze';

  @override
  String get accountGateRestoreBody =>
      'Napiš slova přesně v tom pořadí, v jakém jsou zapsaná, a zvol heslovou frázi, kterou se klíč v tomhle zařízení zamkne.';

  @override
  String get accountGateRecoveryPhraseLabel => 'Záchranná fráze';

  @override
  String get accountGateRecoveryPhraseHelper =>
      'Obvykle 12 slov, někdy 24, oddělených mezerami a v původním pořadí.';

  @override
  String get accountGateActionRestore => 'Obnovit účet';

  @override
  String get accountGateLegacyTitle => 'Tenhle prohlížeč má starší klíč';

  @override
  String get accountGateLegacyBody =>
      'Dřív, než se účty začaly zamykat, uložila tahle aplikace klíč v prohlížeči jako prostý text. Tenhle se tak použít nedá. Obnov účet ze záchranné fráze a zamkni ho vlastní heslovou frází.';

  @override
  String get accountGateActionUseStoredKey =>
      'Použít frázi, kterou má tenhle prohlížeč';

  @override
  String get accountGateErrorWrongPassphrase =>
      'Tahle heslová fráze ten klíč neotevře. Nic se nezměnilo, zkus to znovu.';

  @override
  String accountGateErrorWeakPassphrase(int min) {
    return 'Použij aspoň $min znaků.';
  }

  @override
  String get accountGateErrorBadMnemonic =>
      'Tohle nejsou slova záchranné fráze. Zkontroluj pravopis a pořadí.';

  @override
  String get accountGateErrorAccountExists =>
      'Tohle zařízení už účet má. Odemkni ho.';

  @override
  String get accountGateErrorCorruptKey =>
      'Klíč uložený tady nejde přečíst. Nahradit ho může obnovení ze záchranné fráze.';

  @override
  String get accountGateErrorStorage =>
      'Prohlížeč odmítl klíč uložit. Zkontroluj, že tomuhle webu dovoluješ ukládat data, a zkus to znovu.';

  @override
  String get accountGateErrorPassphrasesDiffer => 'Heslové fráze se neshodují.';

  @override
  String get accountGateWorking => 'Pracuji';

  @override
  String get accountGateShowPassphrase => 'Zobrazit heslovou frázi';

  @override
  String get accountGateHidePassphrase => 'Skrýt heslovou frázi';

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
  String get accountGateDemoRow => 'Vyzkoušet demo';

  @override
  String get accountGateDemoOpenNote =>
      'Skriptovaný účet na obeznámení s aplikací: příspěvky s prověrkami, štítky, přeposlané příspěvky a feed řazený podle důvěry. Na tvých účtech se nic nezmění.';

  @override
  String get accountGateDemoSeeding =>
      'Připravuji demo účet. Může to chvíli trvat.';

  @override
  String get accountGateDemoFailed =>
      'Demo účet se nepodařilo připravit. Na tvých účtech se nic nezměnilo; za chvíli to zkus znovu.';

  @override
  String get accountGateDemoResetTitle => 'Obnovit demo účet?';

  @override
  String get accountGateDemoResetBody =>
      'Smaže data demo účtu na tomhle zařízení a připraví čerstvou skriptovanou kopii. Na tvých vlastních účtech se nic nezmění.';

  @override
  String get accountGateDemoResetAction => 'Obnovit';

  @override
  String get accountGateKeepSignedIn => 'Keep me signed in on this browser';

  @override
  String get accountGateKeepSignedInNote =>
      'Anyone using this browser could then open this account without asking you. Logging out ends that.';

  @override
  String get accountGateErrorResumeFailed =>
      'This browser could not open the sign-in it had saved, so it needs the passphrase again. Nothing about your account has changed.';

  @override
  String get recoveryTitle => 'Tvoje záchranná fráze';

  @override
  String get recoveryBody =>
      'Ta slova jsou celý tvůj účet. Kdo je přečte, může za tebe psát, a jestli je ztratíš, nikdo ti je zpátky nedostane.';

  @override
  String get recoveryPaperHeading => 'Na papír';

  @override
  String get recoveryPaperBody => 'Zapiš si je někam, kde tohle zařízení není.';

  @override
  String get recoveryKeepHeading => 'Nebo schovat kopii, kterou můžeš vrátit';

  @override
  String get recoverySaveKeyAction => 'Uložit klíč účtu';

  @override
  String get recoveryDownloadKeyAction => 'Stáhnout soubor zálohy';

  @override
  String get recoveryCopyKeyAction => 'Kopírovat šifrovaný klíč';

  @override
  String get recoveryKeyPromptTitle => 'Heslo pro tuhle zálohu';

  @override
  String get recoveryKeyPromptBody =>
      'Tohle je rovnou klíč tvého účtu, jen šifrovaný. Kdo má tenhle klíč a tohle heslo, může za tebe psát odkudkoli, a nikdo to pak nedokáže zrušit: ani tahle aplikace, ani lidé, jejichž důvěru máš. Nepoužívej heslo, kterým otevíráš tuhle aplikaci. Záloha zůstane platná i potom, co ho změníš, kdežto sdílené heslo by přestalo platit bez varování. Hyfae ti tohle heslo už nedokáže poslat zpátky.';

  @override
  String get recoveryKeyPasswordField => 'Heslo pro tuhle zálohu';

  @override
  String get recoveryPromptAction => 'Schovat';

  @override
  String get recoveryPromptRepeatField => 'Napiš ho znovu';

  @override
  String get recoveryVaultKept => 'Uloženo v trezoru tohohle zařízení.';

  @override
  String get recoveryVaultRefused =>
      'Trezor tohohle zařízení to odmítl uložit. Nic se neuložilo.';

  @override
  String get recoveryVaultUnconfirmed =>
      'Trezor nepotvrdil, že to má. Počítej radši s tím, že se nic neuložilo.';

  @override
  String get recoveryKeyDownloaded =>
      'Prohlížeč by se měl zeptat, kam soubor uložit. Než zavřeš tuhle obrazovku, podívej se, jestli tam je.';

  @override
  String get recoveryKeyCopied =>
      'Šifrovaný klíč je ve schránce. Vlož ho tam, kde schováváš tajné věci, a pak přes něj zkopíruj něco jiného.';

  @override
  String get recoveryKeyFailed =>
      'Ten šifrovaný klíč se nepodařilo vytvořit a nic se neuložilo.';

  @override
  String get recoverySavePassphraseAction =>
      'Uložit heslovou frázi k odomknutí';

  @override
  String get recoveryPassphrasePromptTitle =>
      'Heslová fráze, kterou odemykáš tuhle aplikaci';

  @override
  String get recoveryPassphrasePromptBody =>
      'Tohle je fráze, která odomkne klíč, co už je na tomhle zařízení. Na jiném zařízení k ničemu není, takže to není záchrana účtu. Napiš ji přesně tak, jak ji napíšeš, když se tě aplikace zeptá. Hyfae ji nikde nedrží, takže nedokáže zkontrolovat, jestli je správně.';

  @override
  String get recoveryPassphraseField => 'Fráze, kterou při spuštění napíšeš';

  @override
  String get recoveryVaultUnavailable =>
      'Tohle zařízení nemá trezor, do kterého by tahle aplikace mohla psát. Zůstává papír, nebo si šifrovaný klíč vlož sám tam, kde schováváš tajné věci.';

  @override
  String get recoveryDownloadRefused =>
      'Prohlížeč nechtěl stahování spustit. Nic se neuložilo.';

  @override
  String recoveryVaultKeyLabel(String account) {
    return 'Hyfae klíč účtu $account';
  }

  @override
  String recoveryVaultPassphraseLabel(String account) {
    return 'Hyfae otevírací heslová fráze $account';
  }

  @override
  String get recoveryPasskeySaveAction => 'Uložit klíč účtu do passkey';

  @override
  String get recoveryPasskeyKept =>
      'Uloženo v passkey. Cestuje se zálohou téhle passkey a otevře se na každém zařízení, kde passkey otevřeš.';

  @override
  String get recoveryPasskeyRefused =>
      'Výzva passkey se zavřela bez uložení. Nic nebylo uloženo.';

  @override
  String get accountGateBackupFromPasskey =>
      'Použít zálohu, kterou drží passkey tohohle prohlížeče';

  @override
  String get recoveryCopy => 'Zkopírovat frázi';

  @override
  String get recoveryConfirm => 'Mám ji uloženou';

  @override
  String get recoveryClipboardNote =>
      'Teď si je zkopírovat můžeš. Schránka ale není místo, kde je nechat: příští věc, kterou zkopíruješ, je nahradí, a cokoliv schránku čte, je uvidí.';

  @override
  String get recoveryNotPersisted =>
      'Tenhle prohlížeč klíč zamkl, ale odmítl si ho nechat. Účet existuje jen v tomhle panelu, takže si slova nahoře ulož, než panel zavřeš, a nemaž data tohohle webu.';

  @override
  String get accountNameTitle => 'Pod jakým jménem tě lidé poznají?';

  @override
  String get accountNameBody =>
      'S jménem tě najdou snáze než podle dlouhého klíče. Je veřejné, později jde změnit v Nastavení a je dobrovolné: dokud žádné nenastavíš, lidé uvidí tvůj npub.';

  @override
  String get accountNameActionSave => 'Zveřejnit jméno';

  @override
  String get accountNameActionSkip => 'Prozatím přeskočit';

  @override
  String get accountTitle => 'Účet';

  @override
  String get accountLoading => 'Ptám se tohohle uzlu na jeho klíč';

  @override
  String get accountStateFailed =>
      'Tenhle uzel nechce popsat svůj vlastní klíč.';

  @override
  String get accountNpubLabel => 'Tvůj npub';

  @override
  String get accountCustodyLocal =>
      'Klíč je na tomhle zařízení, zamčený za tvou heslovou frází.';

  @override
  String get accountCustodyExtension =>
      'Za tebe podepisuje rozšíření prohlížeče. Tenhle prohlížeč nedrží žádný klíč, takže tu není heslová fráze k změně ani slova k zapsání.';

  @override
  String get accountRecoveryRow => 'Záchranná fráze';

  @override
  String get accountRecoveryRowBody =>
      'Ukaž slova, která by tenhle účet obnovila jinde.';

  @override
  String get accountChangeTitle => 'Změnit heslovou frázi';

  @override
  String get accountChangeBody =>
      'Znovu zamkne klíč na tomhle zařízení. Účet zůstane stejný, a špatná současná fráze nic nezmění.';

  @override
  String get accountChangeCurrentLabel => 'Současná heslová fráze';

  @override
  String get accountChangeNewLabel => 'Nová heslová fráze';

  @override
  String get accountChangeRepeatLabel => 'Nová heslová fráze znovu';

  @override
  String get accountChangeAction => 'Uložit novou heslovou frázi';

  @override
  String get accountChangeDone => 'Klíč je zamčený novou heslovou frází.';

  @override
  String get accountChangeFailed => 'Heslovou frázi se nepodařilo změnit.';

  @override
  String get accountLogOutRow => 'Odhlásit se';

  @override
  String get accountLogOutConfirmTitle => 'Odhlásit se z tohohle účtu?';

  @override
  String get accountLogOutConfirmBody =>
      'Uzel se zastaví a aplikace se vrátí na obrazovku odemčení. Klíč zůstane na tomhle zařízení zamčený, nic se nemaže a odemkneš ho stejně jako teď.';

  @override
  String get accountLoggingOut => 'Zavírám uzel';

  @override
  String get accountDeleteRow => 'Smazat účet';

  @override
  String get accountDeleteConfirmTitle => 'Smazat účet z tohohle zařízení?';

  @override
  String accountDeleteConfirmBody(String account) {
    return '$account se z tohohle zařízení odebere. Jeho uzamčený klíč, místní databáze, média v mezipaměti a uložené přihlášení se smažou. Zveřejněné události a klíč v rozšíření prohlížeče se nezmění. Bez záchranné fráze nebo zálohy tu účet nepůjde obnovit.';
  }

  @override
  String get accountDeleteWorking => 'Mažu účet…';

  @override
  String get accountDeleteFailed =>
      'Mazání účtu se nedokončilo. Zkontroluj přístup k úložišti a zkus to znovu.';

  @override
  String threadHiddenReplies(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count odpovědí je skryto vašimi filtry moderace',
      many: '$count odpovědí je skryto vašimi filtry moderace',
      few: '$count odpovědi jsou skryté vašimi filtry moderace',
      one: '1 odpověď je skrytá vašimi filtry moderace',
    );
    return '$_temp0';
  }

  @override
  String get accountLegacyRow => 'Prohlížeč pořád drží nezamčený klíč';

  @override
  String accountLegacyRowBody(String store) {
    return 'Klíč v $store je starší než zamčené účty a pořád tam leží jako prostý text. Tahle verze za něj podepisovat nebude a nemaže ho: až budeš mít záchrannou frázi uloženou, smažeš ho jen ty.';
  }

  @override
  String get firstRunGuideTitle => 'Začni tím, co tě zajímá';

  @override
  String get firstRunGuideBody =>
      'Sleduj #movies, #science, #football nebo #cooking, sdílej poznámky a fotky, diskutuj u postů nebo zorganizuj místní akci. Každý post potřebuje aspoň jeden štítek, aby ho ostatní našli.';

  @override
  String get firstRunGuideVisibility =>
      'Hodnocení a moderace mění tvoje zobrazení, ne verdikt pro celou síť. Veřejné posty, sledování, hodnocení a mnohá označení vidí ostatní. Kroužky jen pro členy šifrují skupinové posty.';

  @override
  String get firstRunGuidePickTopics => 'Vybrat témata';

  @override
  String get firstRunGuideSharingAction => 'Co se sdílí?';

  @override
  String get firstRunGuideDismiss => 'Teď ne';

  @override
  String get guideTitle => 'Jak používat Hyfae';

  @override
  String get guideIntro =>
      'Hyfae je Nostr klient pro diskuse podle témat, místní akce a konverzace v malých skupinách. Relaye přenášejí podepsané události; tvoje zařízení použije tvoje nastavení důvěry, feedu a moderace.';

  @override
  String get guideReadTitle => 'Čti a objevuj';

  @override
  String get guideReadBody =>
      'Výběrem štítků naplníš Domov, v Objevování najdeš lidi mimo svá sledování a sledováním lidí naplníš feed Přátelé. Štítky sdružují posty podle tématu; odběr se týká obsahu a sledování konkrétní osoby.';

  @override
  String get guidePostTitle => 'Publikuj pro vybrané publikum';

  @override
  String get guidePostBody =>
      'Přes + napíšeš post nebo přidáš fotky. Každý veřejný post potřebuje aspoň jeden štítek. Zvol Veřejně pro všechny, nebo kroužek, ve kterém můžeš psát, pro jeho pravidla členství a viditelnosti.';

  @override
  String get guideDiscussTitle => 'Diskutuj a hodnoť';

  @override
  String get guideDiscussBody =>
      'Otevřením postu můžeš komentovat nebo citovat. Kvalita říká, jak dobře je příspěvek zpracovaný; Souhlas, zda sdílíš jeho stanovisko. Pečlivý argument může mít vysokou Kvalitu, i když nesouhlasíš. Kvalita přidává důkazy důvěry v daném tématu; Souhlas se nemění v názor skupiny.';

  @override
  String get guideEventsTitle => 'Potkávejte se a plánuj';

  @override
  String get guideEventsBody =>
      'Vytvoř akci, potvrď účast, otevři svoji Agendu nebo si nastav upozornění na akce v okolí. Ve výchozím stavu sdílíš jen přibližnou oblast; přesné místo je tvoje výslovná volba.';

  @override
  String get guideGroupsTitle => 'Kroužky a chat';

  @override
  String get guideGroupsBody =>
      'Místní skupiny filtrují veřejné posty bez zveřejnění seznamu členů. Sdílené kroužky mají členství; kroužky jen pro členy šifrují posty a média. Chat šifruje text zpráv, ale metadata zůstávají viditelná a soukromé zprávy jsou pořád experimentální.';

  @override
  String get guideControlTitle => 'Nastav si vlastní zobrazení';

  @override
  String get guideControlBody =>
      'Ztlum nebo zablokuj obsah jen u sebe, prohlédni si skrytý obsah a zvol, jak se označení projeví ve tvém zobrazení. Označení a hlasy jsou důkazy pro moderaci, ne smazání obsahu v celé síti.';

  @override
  String get guideSharingTitle => 'Co se sdílí?';

  @override
  String get guideSharingPublicTitle => 'Veřejná aktivita';

  @override
  String get guideSharingPublicBody =>
      'Běžné posty a komentáře, veřejný profil a sledování, veřejná hodnocení a sdílení důvěry, mnohá označení a hlasy a také veřejné akce a odpovědi na ně jsou podepsaná veřejná aktivita.';

  @override
  String get guideSharingLimitedTitle => 'Omezené publikum';

  @override
  String get guideSharingLimitedBody =>
      'Obsah kroužků jen pro členy je šifrovaný pro jejich členy. Aktuální členové si mohou vyžádat historii kroužku; už stažený obsah nejde odvolat. Texty soukromých zpráv jsou šifrované pro příjemce, ale informace o směrování a čase odeslání skryté nejsou.';

  @override
  String get guideSharingLocalTitle => 'Osobní a místní stav';

  @override
  String get guideSharingLocalBody =>
      'Ztlumení, blokace, historie skrytého obsahu, místní hledání, nastavení feedu a sdílení a záznamy přenosů nejsou veřejné posty. Definice místních skupin se synchronizují jen mezi tvými zařízeními.';

  @override
  String get guideSharingResourcesTitle => 'Úložiště a přenos dat';

  @override
  String get guideSharingResourcesBody =>
      'Toto zařízení může podle pravidel Sdílení a dostupnost uchovávat a poskytovat bajty událostí nebo médií z mezipaměti. Tato pravidla řídí úložiště a přenos dat; nemění publikum postu ani nezveřejňují tvoje soukromé nastavení.';

  @override
  String get guidePrivacyNote =>
      'Hyfae není anonymní: relaye, partneři, služby TURN a hostitelé médií mohou pozorovat metadata sítě. Databáze obsahu není šifrovaná na úrovni aplikace; uloženou soukromou historii chraň zabezpečením zařízení.';

  @override
  String get settingsFirstRunTitle => 'Průvodce Hyfae';

  @override
  String get settingsFirstRunSubtitle =>
      'Posty, sledování témat, hodnocení, akce a přehled toho, co se sdílí.';

  @override
  String get settingsDiagnosticsTitle => 'Diagnostika';

  @override
  String get settingsDiagnosticsSubtitle =>
      'Když se něco pokazí, zapíše se to sem - připravené ke zkopírování do hlášení.';

  @override
  String get settingsStandingRequestsTitle => 'Síťové požadavky';

  @override
  String get settingsStandingRequestsSubtitle =>
      'Co od sítě chceš doplnit, a co si aplikace dohledává sama.';

  @override
  String get standingRequestsTitle => 'Síťové požadavky';

  @override
  String get standingRequestsIntro =>
      'Tady je vidět, na co toto zařízení ještě čeká: obsah, o který žádáš síť, a mezery, kterých si aplikace všimla a potichu se je snaží sama doplnit. Relaye umí o obsah přijít - takhle se k němu dostaneš zpátky, pokud ho má pořád někdo jiný v síti.';

  @override
  String get standingRequestsSectionUserCreated => 'O tohle žádáš';

  @override
  String get standingRequestsSectionAutomatic =>
      'Tohle aplikace dohledává sama';

  @override
  String get standingRequestsEmpty =>
      'Momentálně nic nečeká - všechno, co máš otevřené, je aktuální.';

  @override
  String get standingRequestsKindProfile => 'Profil';

  @override
  String get standingRequestsKindReplies => 'Odpovědi';

  @override
  String get standingRequestsKindPost => 'Příspěvek';

  @override
  String get standingRequestsKindWanted => 'Chybějící příspěvek';

  @override
  String get standingRequestsKindSavedArticle => 'Uložený článek';

  @override
  String get standingRequestsCancel => 'Přestat čekat';

  @override
  String get standingRequestsCancelled => 'Čekání na tohle bylo zrušeno.';

  @override
  String get standingRequestsOutstandingTab => 'Nedokončené';

  @override
  String get standingRequestsHistoryTab => 'Historie';

  @override
  String get standingRequestsHistoryEmpty =>
      'Zatím tu nejsou žádné dokončené požadavky.';

  @override
  String get standingRequestsRequested => 'Požadováno';

  @override
  String get standingRequestsSatisfied => 'Doplněno';

  @override
  String get standingRequestsSearchQueriesHeader => 'Vyhledávání';

  @override
  String get standingRequestsSearchQueriesIntro =>
      'Hledání, o které jsi požádal(a) celou síť. Chvíli zůstávají aktivní, aby je mohli zodpovědět i vrstevníci, kteří se připojí později; zrušení sítí říká, že odpověď už nechceš.';

  @override
  String standingRequestsSearchResponders(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count vrstevníků odpovědělo',
      few: '$count vrstevníci odpověděli',
      one: '1 vrstevník odpověděl',
      zero: 'Zatím žádné odpovědi',
    );
    return '$_temp0';
  }

  @override
  String standingRequestsSearchGathered(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nových příspěvků',
      few: '$count nové příspěvky',
      one: '1 nový příspěvek',
      zero: 'Zatím nic nesebráno',
    );
    return '$_temp0';
  }

  @override
  String get standingRequestsSearchShowGathered => 'Co se sebralo';

  @override
  String get standingRequestsSearchGatheredEmpty =>
      'Zatím nedorazil žádný odpovídající příspěvek. Dotaz je pořád aktivní - zkus to později.';

  @override
  String get diagnosticsTitle => 'Diagnostika';

  @override
  String get diagnosticsIntro =>
      'Když se v aplikaci něco pokazí - dotaz, na který engine neodpověděl, varování, které zapsal, obrazovka, kterou se nepodařilo vykreslit - zapíše se to sem. Tenhle seznam nenese text příspěvků ani zpráv a jestli se sdílí s vývojáři, rozhoduješ přepínačem dole. Když narazíš na problém, zkopíruj tyhle záznamy do hlášení: je to nejrychlejší cesta k opravě.';

  @override
  String get diagnosticsEmpty => 'V této relaci se zatím nic nepokazilo.';

  @override
  String get diagnosticsCopyAction => 'Zkopírovat diagnostiku';

  @override
  String get diagnosticsCopiedReport =>
      'Diagnostika zkopírována - vlož ji do hlášení.';

  @override
  String get diagnosticsReportAction => 'Nahlásit problém';

  @override
  String get diagnosticsReportMailSubject => 'Hyfae - hlášení problému';

  @override
  String get diagnosticsKindOpError => 'Engine odpověděl chybou';

  @override
  String get diagnosticsKindOpTimeout => 'Engine neodpověděl včas';

  @override
  String get diagnosticsKindOpRefused => 'Engine požadavek odmítl';

  @override
  String get diagnosticsKindOpNoData => 'Engine odpověděl bez dat';

  @override
  String get diagnosticsKindEngineLog => 'Varování enginu';

  @override
  String get diagnosticsKindRenderError => 'Obrazovku se nepodařilo vykreslit';

  @override
  String get diagnosticsKindBootError => 'Spuštění selhalo';

  @override
  String get diagnosticsVerboseWarning =>
      'Podrobné logování je zapnuté. Řádky níž můžou obsahovat soukromý obsah, tuhle obrazovku proto nesdílejte. Zkopírované hlášení je neobsahuje.';

  @override
  String diagnosticsVerboseTitle(int count) {
    return 'Podrobné řádky enginu (posledních $count)';
  }

  @override
  String get errorRenderTitle => 'Tuhle obrazovku se nepodařilo vykreslit';

  @override
  String get errorRenderBody =>
      'Zbytek aplikace běží dál. Chyba je zapsaná v Nastavení - Diagnostika.';

  @override
  String get diagnosticsShareTitle => 'Sdílet diagnostiku s vývojáři';

  @override
  String get diagnosticsShareOnNote =>
      'Zapnuto - záznamy jdou vývojářům zhruba každou minutu.';

  @override
  String get diagnosticsShareOffNote =>
      'Vypnuto - telemetrie se neodesílá ani neukládá k odeslání. Místní diagnostika níž zůstává jen v tomto zařízení.';

  @override
  String diagnosticsSharePending(int pending) {
    return 'Na zařízení je uloženo $pending záznamů; zatím se nic nepodařilo nahrát.';
  }

  @override
  String diagnosticsShareHealthy(String time, int pending) {
    return 'Poslední nahrání proběhlo $time; na zařízení je $pending záznamů.';
  }

  @override
  String diagnosticsShareRetry(int pending, String time) {
    return 'Kolektor je nedostupný. Na zařízení zůstává $pending záznamů; další pokus $time.';
  }

  @override
  String diagnosticsShareRejected(int count) {
    return 'V poslední přijaté dávce kolektor odmítl $count řádků.';
  }

  @override
  String get diagnosticsCollectTitle => 'Co sdílení obsahuje';

  @override
  String get diagnosticsWhatWeCollect =>
      'Otevřené obrazovky, výsledky a latence operací, velikosti stránek, omezené chybové řádky enginu, náhodné ID instalace, pseudonymizovanou strukturu grafu a stav relé: veřejné DNS názvy (IP adresy a Nostr identity se ukládají jen jako kategorie), stav připojení, latence, časy poslední odpovědi či publikace a klasifikované důvody chyb. Pohled pojmenované první kohorty obsahuje také zobrazované jméno, veřejný klíč, sledované účty, text a ID příspěvků, komentářů, repostů a kalendářních událostí, cíle repostů, název, čas a místo události, štítky a původ na relé. Nikdy: hledané výrazy, texty soukromých zpráv nebo soukromé klíče.';

  @override
  String get diagnosticsStudyTitle => 'Pomoz studii';

  @override
  String get diagnosticsStudyIntro =>
      'Zúčastnil(a) ses studie Hyfae. Odpověz na pár otázek o své zkušenosti - otevře se v prohlížeči a s telemetrií téhle instalace ji spojuje jen náhodné ID instalace.';

  @override
  String get diagnosticsStudyOpen => 'Otevřít dotazník';

  @override
  String get accountCompromisedRow => 'Mému účtu unikl klíč';

  @override
  String get accountCompromisedRowBody =>
      'Podepíše oznámení, že klíč tohohle účtu unikl. Potom už ho nevezmeš zpátky.';

  @override
  String get accountCompromisedConfirmTitle => 'Podepsat, že ti unikl klíč?';

  @override
  String get accountCompromisedConfirmBody =>
      'Podepisuješ oznámení vlastním klíčem tohohle účtu: ten klíč byl zkopírován. Tři věci to nedělá: nebere zpátky nic, co už bylo doručeno, nezastaví tenhle klíč fungovat a jiný aplikace to nečtou, takže to uvidí jen lidi, kteří mají Hyfae. Odvolat to nejde, protože kdo má tvůj klíč, může to odvolat taky. Vyřeší to nový účet, který lidi co tě znají poznají.';

  @override
  String get accountCompromisedConfirmAction => 'Podepsat oznámení';

  @override
  String get accountCompromisedSent =>
      'Podepsáno a předáno tvým relayům. Lidé s Hyfae, kteří tomuhle klíči věří, uvidí varování.';

  @override
  String get accountCompromisedStoredNotPublished =>
      'Podepsáno a uloženo na tomhle zařízení, ale žádný relay to nevzal. Než to vezme, nikdo jiný to neuvidí. Zkus to znovu, až budeš mít síť.';

  @override
  String get accountCompromisedLive =>
      'Už jsi řekl, že klíč tohohle účtu unikl. Účet zůstává čitelný a všechno, cos na něm napsal, pořád je. Pokud jdeš na nový účet, podepiš to níž na týhle stránce.';

  @override
  String get accountContinueOldRow => 'Tohle je pokračování dřívějšího účtu';

  @override
  String get accountContinueOldRowBody =>
      'Podepíše veřejné oznámení, že tenhle klíč patří týmuž člověku jako dřívější účet, aby tě lidi co ho znali našli.';

  @override
  String get accountContinueOldField => 'Npub účtu, který tohle pokračuje';

  @override
  String get accountContinueOldAction => 'Podepsat oznámení';

  @override
  String get accountContinueOldConfirmTitle =>
      'Říct, že tyhle dva účty jsi ty?';

  @override
  String get accountContinueOldConfirmBody =>
      'Je to veřejnej podpis tohohle účtu a nejde smazat: kdokoli ho uvidí, přečte si, že ty dva účty jsou tvoje. Nepomůže to zpátky získat účet, co ti unikl. Říká to jen kam jsi šel a lidi co tě znají se sami rozhodnou jestli půjdou za tebou.';

  @override
  String get accountContinueOldSent =>
      'Podepsáno. Kdokoli tenhle text má, uvidí tvůj dřívější účet ukazovat sem.';

  @override
  String get accountMigrationFailed => 'Nic se nepodepsalo.';

  @override
  String get accountBadNpub =>
      'Tohle není npub. Zkopíruj ho z profilu toho dřívějšího účtu.';

  @override
  String get profileHyfaeNode => 'hyfae uzel';

  @override
  String get profileCompromisedTitle => 'Tenhle účet říká, že mu unikl klíč';

  @override
  String get profileCompromisedBody =>
      'Vidíš to proto, že tahle aplikace má oznámení podepsaný tím klíčem samotným. Profil zůstává záměrně čitelný: prázdná stránka ti nepozná, jestli je to varování nebo výpadek. Nic co tu bylo napsaný se nebere zpátky a jiný aplikace tohle nečtou.';

  @override
  String get profileCompromisedFeedNote =>
      'Jeho příspěvky ve tvým feedu nejsou. Tenhle profil zůstává otevřený, abys za tím člověkem pořád mohl napsat.';

  @override
  String get profileMigrationFrom => 'Říká, že je pokračováním jiného účtu';

  @override
  String get profileMigrationTo => 'Říká, že přešel na jiný účet';

  @override
  String profileMigrationPair(String oldAccount, String newAccount) {
    return 'Z $oldAccount na $newAccount';
  }

  @override
  String get profileMigrationUnclaimed =>
      'Nový účet k tomu nic nepodepsal. Je to tvrzení který vydal někdo jiný.';

  @override
  String get profileMigrationOldKeySilent =>
      'Dřívější účet to nepotvrdil a jeho podpis by tu stejně nic neznamenal: klíč nemůže ručit za svého vlastního nástupce.';

  @override
  String get profileMigrationFlight =>
      'Účet jehož pokračováním má být, nahlásil, že mu unikl klíč.';

  @override
  String profileVouchFailed(String error) {
    return 'Nic se nepodepsalo: $error';
  }

  @override
  String profileMigrationTally(int trusted, int total) {
    String _temp0 = intl.Intl.pluralLogic(
      total,
      locale: localeName,
      other: '$total lidí, kteří to potvrdili',
      many: '$total lidí, kteří to potvrdili',
      few: '$total lidí, kteří to potvrdili',
      one: '$total člověka, který to potvrdil',
    );
    return 'Důvěřuješ $trusted z $_temp0.';
  }

  @override
  String get profileMigrationNone => 'Zatím k tomu nikdo další nic nepodepsal.';

  @override
  String get profileVouchAction => 'Znám tenhle účet';

  @override
  String get profileVouchConfirmTitle => 'Říct, že tenhle účet znáš?';

  @override
  String get profileVouchConfirmBody =>
      'Podepisuješ veřejný oznámení vlastním klíčem: poznáváš tenhle účet jako týhož člověka jako ten dřívější. Nejde to smazat a uvidí to kdokoli se na to podívá. Nerozhoduješ za nikoho jiného - váží to jen pro lidi kteří věří tobě.';

  @override
  String get profileVouchSent =>
      'Podepsáno. Započítají to jen lidi kteří věří tobě a uvidí v tom tvůj podpis.';

  @override
  String get diagnosticsNetworkTitle => 'Síť';

  @override
  String get diagnosticsNetworkIntro =>
      'Co tenhle uzel právě čte, servíruje a drží. Ne známka zdraví - stavový přehled, který můžeš zkopírovat kamarádovi.';

  @override
  String get diagnosticsNetworkCopyAction => 'Zkopírovat stav sítě';

  @override
  String get diagnosticsNetworkCopied =>
      'Stav sítě je zkopírovaný do schránky.';

  @override
  String get diagnosticsNetworkReading => 'Čtení';

  @override
  String get diagnosticsNetworkNoRelays => 'Zatím nejsou známé žádné relaye.';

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
  String get diagnosticsNetworkServing => 'Servírování';

  @override
  String diagnosticsNetworkCounts(int received, int answered, int served) {
    String _temp0 = intl.Intl.pluralLogic(
      received,
      locale: localeName,
      other: '$received požadavků dorazilo',
      many: '$received požadavků dorazilo',
      few: '$received požadavky dorazily',
      one: '1 požadavek dorazil',
      zero: 'Žádné požadavky',
    );
    String _temp1 = intl.Intl.pluralLogic(
      answered,
      locale: localeName,
      other: '$answered zodpovězeno',
      many: '$answered zodpovězeno',
      few: '$answered zodpovězeny',
      one: '1 zodpovězen',
      zero: 'nic zodpovězeno',
    );
    String _temp2 = intl.Intl.pluralLogic(
      served,
      locale: localeName,
      other: '$served obsahů servírováno',
      many: '$served obsahů servírováno',
      few: '$served obsahy servírovány',
      one: '1 obsah servírován',
      zero: 'nic servírováno',
    );
    return '$_temp0, $_temp1, $_temp2.';
  }

  @override
  String get diagnosticsNetworkDeclinedHeader => 'Zamítnuto:';

  @override
  String diagnosticsNetworkDeclinedLine(String reason, int count) {
    return '$reason: $count';
  }

  @override
  String diagnosticsNetworkWelcomeLine(int items, String pk, String end) {
    String _temp0 = intl.Intl.pluralLogic(
      items,
      locale: localeName,
      other: '$items obsahů',
      many: '$items obsahů',
      few: '$items obsahy',
      one: '1 obsah',
    );
    return '$_temp0 pro $pk, okno končí $end';
  }

  @override
  String diagnosticsNetworkSearches(
    int nameHits,
    int nameSearches,
    int dTagHits,
    int dTagSearches,
  ) {
    return 'Vyhledávání zodpovězená: $nameHits z $nameSearches jmen, $dTagHits z $dTagSearches značek.';
  }

  @override
  String get diagnosticsNetworkIndex => 'Index';

  @override
  String diagnosticsNetworkDirectory(int rows, int holders) {
    String _temp0 = intl.Intl.pluralLogic(
      rows,
      locale: localeName,
      other: '$rows relayů',
      many: '$rows relayů',
      few: '$rows relaye',
      one: '1 relay',
    );
    String _temp1 = intl.Intl.pluralLogic(
      holders,
      locale: localeName,
      other: '$holders seznamů',
      many: '$holders seznamů',
      few: '$holders seznamů',
      one: '1 seznamu',
      zero: 'žádných seznamů',
    );
    return '$_temp0 v adresáři z $_temp1.';
  }

  @override
  String diagnosticsNetworkOwnList(int relays, String when) {
    String _temp0 = intl.Intl.pluralLogic(
      relays,
      locale: localeName,
      other: '$relays relayů',
      many: '$relays relayů',
      few: '$relays relaye',
      one: '1 relay',
    );
    return 'Vlastní seznam: $_temp0, publikovaný $when.';
  }

  @override
  String get diagnosticsNetworkOwnListNone =>
      'Vlastní seznam: zatím nepublikovaný.';

  @override
  String diagnosticsNetworkHeld(int authors) {
    String _temp0 = intl.Intl.pluralLogic(
      authors,
      locale: localeName,
      other: 'Držím $authors autorů',
      many: 'Držím $authors autorů',
      few: 'Držím $authors autory',
      one: 'Držím $authors autora',
      zero: 'Nedržím žádného autora',
    );
    return '$_temp0.';
  }

  @override
  String diagnosticsNetworkError(String err) {
    return 'Stav sítě nedostupný: $err';
  }

  @override
  String get diagnosticsNetworkStatusConnected => 'odpovídá';

  @override
  String get diagnosticsNetworkStatusOffline => 'neodpovídá';

  @override
  String get diagnosticsNetworkStatusDisabled => 'vypnuto vámi';

  @override
  String get diagnosticsNetworkStatusWiped => 'relay na tebe zapomněl';

  @override
  String diagnosticsNetworkSubs(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count odběrů',
      many: '$count odběrů',
      few: '$count odběry',
      one: '1 odběr',
      zero: 'žádný odběr',
    );
    return '$_temp0';
  }

  @override
  String diagnosticsNetworkRelayError(String err) {
    return 'poslední chyba: $err';
  }

  @override
  String get commonClose => 'Zavřít';

  @override
  String get storageMeasurementUnavailable => 'Na této platformě není změřeno';

  @override
  String storageMeasurementPartial(String value, int missing) {
    return '$value (částečně; $missing souborů nelze změřit)';
  }

  @override
  String get storagePurgePreviewTitle => 'Náhled místního vyčištění';

  @override
  String get storagePurgeLocalOnly =>
      'Odstraní jen způsobilou místní mezipaměť aktivního účtu. Nezruší sledování ani odběry, neblokuje, neoddělí štítky, nemaže veřejné události a nemění relé.';

  @override
  String get storageIncludeSharedMedia => 'Zahrnout sdílená média';

  @override
  String get storageIncludeSharedMediaHint =>
      'Sdílená data odkazovaná více než jedním objektem zůstanou vyjmuta, dokud je výslovně nevyberete.';

  @override
  String get storageDeletePinnedMedia => 'Smazat vybraná připnutá média';

  @override
  String get storageDeletePinnedMediaHint =>
      'Tato cílená akce smaže média i přesto, že je připnutí chrání před automatickým vyřazením a hromadným čištěním.';

  @override
  String get storagePreviewLoading => 'Připravuje se přesný náhled…';

  @override
  String storageActionFailed(String error) {
    return 'Akce úložiště selhala: $error';
  }

  @override
  String storagePurgePart(String scope, String part) {
    return 'Rozsah: $scope; vybraná část: $part';
  }

  @override
  String storageUniqueObjects(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Vybráno $count jedinečných objektů',
      many: 'Vybráno $count jedinečných objektů',
      few: 'Vybrány $count jedinečné objekty',
      one: 'Vybrán $count jedinečný objekt',
    );
    return '$_temp0';
  }

  @override
  String storageLogicalBytes(String value) {
    return 'Logický obsah: $value';
  }

  @override
  String storageUniqueMedia(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Vybráno $count mediálních položek',
      many: 'Vybráno $count mediálních položek',
      few: 'Vybrány $count mediální položky',
      one: 'Vybrána $count mediální položka',
    );
    return '$_temp0';
  }

  @override
  String storageMediaLogicalBytes(String value) {
    return 'Velikost mediálních dat: $value';
  }

  @override
  String storageMultiTagEffects(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count objektů má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
      many:
          '$count objektů má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
      few:
          '$count objekty mají více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
      one:
          '$count objekt má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytuje.',
    );
    return '$_temp0';
  }

  @override
  String storageSharedEffects(int count, String bytes) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count sdílených mediálních položek ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
      many:
          '$count sdílených mediálních položek ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
      few:
          '$count sdílené mediální položky ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
      one:
          '$count sdílená mediální položka ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
    );
    return '$_temp0';
  }

  @override
  String storageLikelyRefetch(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other:
          '$count vybraných položek souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
      many:
          '$count vybraných položek souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
      few:
          '$count vybrané položky souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
      one:
          '$count vybraná položka souvisí s aktivními zájmy a pravděpodobně se znovu stáhne. Pokud ji nechcete zpět, zkontrolujte odběry.',
    );
    return '$_temp0';
  }

  @override
  String get storageManageSubscriptions => 'Spravovat odběry štítků';

  @override
  String get storageProtectedExclusions => 'Chráněná vyjmutí';

  @override
  String storageExclusionRow(String kind, String reason, int count) {
    return '$kind: $reason: vyjmuto $count';
  }

  @override
  String get storageRefetchNotGuaranteed =>
      'Odběry, doplňování historie nebo přednačítání médií mohou způsobilá data znovu stáhnout. Opětovné objevení ani úplná stará historie nejsou zaručeny.';

  @override
  String get storageNothingEligible =>
      'V tomto výběru nic nelze odstranit. Chráněný a sdílený obsah zůstane beze změny.';

  @override
  String get storagePurging => 'Odstraňuje se místní mezipaměť…';

  @override
  String get storageConfirmPurge => 'Odstranit místní mezipaměť';

  @override
  String get storagePartialResult => 'Dokončeno s částečnými chybami';

  @override
  String get storageCompleteResult => 'Místní vyčištění dokončeno';

  @override
  String storageLogicalRemoved(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Odstraněno $count logických objektů',
      many: 'Odstraněno $count logických objektů',
      few: 'Odstraněny $count logické objekty',
      one: 'Odstraněn $count logický objekt',
    );
    return '$_temp0';
  }

  @override
  String storageMediaRemoved(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Odstraněno $count jedinečných mediálních položek',
      many: 'Odstraněno $count jedinečných mediálních položek',
      few: 'Odstraněny $count jedinečné mediální položky',
      one: 'Odstraněna $count jedinečná mediální položka',
    );
    return '$_temp0';
  }

  @override
  String storageLogicalBytesRemoved(String value) {
    return 'Odstraněno logických dat: $value';
  }

  @override
  String storageReusablePages(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count stránek databáze je znovu použitelných',
      many: '$count stránek databáze je znovu použitelných',
      few: '$count stránky databáze jsou znovu použitelné',
      one: '$count stránka databáze je znovu použitelná',
    );
    return '$_temp0';
  }

  @override
  String storageActualDiskReduction(String value) {
    return 'Změřené celkové uvolnění disku: $value';
  }

  @override
  String get storageNoAutomaticCompact =>
      'Znovupoužitelné stránky nejsou fyzická úspora. Čištění nikdy automaticky neprovádí kompakci.';

  @override
  String storagePartialError(String scope, String code, String message) {
    return '$scope / $code: $message';
  }

  @override
  String get storageLimitsHelp =>
      'Prázdné pole znamená dědění nebo bez omezení. Nula je výslovný limit. Před vyčištěním se zobrazí náhled nových limitů.';

  @override
  String get storageInvalidLimit => 'Zadejte celá nezáporná čísla.';

  @override
  String get storageAgeDays => 'Maximální stáří podle autora (dny)';

  @override
  String get storageAgeHint =>
      'Používá podepsaný čas vytvoření, ne poslední přístup.';

  @override
  String get storageUniqueItemLimit => 'Maximum jedinečných objektů';

  @override
  String get storageCountHint =>
      'Objekty s více štítky se v rozsahu počítají jednou.';

  @override
  String get storageMediaLimitMiB => 'Limit vyřaditelných médií (MiB)';

  @override
  String get storageMediaLimitHint =>
      'Platí jen pro nepřipnutá média; připnuté soubory jsou uvedeny zvlášť.';

  @override
  String get storageRemoveOverride =>
      'Odebrat přepsání rozsahu a dědit výchozí nastavení';

  @override
  String get storageLeastRestrictive =>
      'Mezi výslovnými rozsahy osob a štítků objekt zachová každý výslovný rozsah, který jej připustí. Nespecifikovaný rozsah jinou volbu nepřebíjí.';

  @override
  String get storageApplying => 'Používají se limity…';

  @override
  String get storageApplyLimits => 'Použít limity a vyčistit';

  @override
  String get storageReviewChanges => 'Zkontrolovat změny';

  @override
  String storageCurrentProposed(String current, String proposed) {
    return 'Aktuální: $current\nNavrhované: $proposed';
  }

  @override
  String storageSelectedUnique(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Pro úvodní čištění je vybráno $count jedinečných objektů',
      many: 'Pro úvodní čištění je vybráno $count jedinečných objektů',
      few: 'Pro úvodní čištění jsou vybrány $count jedinečné objekty',
      one: 'Pro úvodní čištění je vybrán $count jedinečný objekt',
    );
    return '$_temp0';
  }

  @override
  String storageExcessItems(int count) {
    return 'Jedinečné objekty nad limit: $count';
  }

  @override
  String storageMediaCapChange(String current, String proposed) {
    return 'Vyřaditelná média: $current → $proposed';
  }

  @override
  String get storageMediaMeasurementUnavailable =>
      'Využití médií nyní nelze změřit; fyzická úspora se neodvozuje.';

  @override
  String storageProtectedNotDeleted(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count chráněných položek vyjmuto',
      many: '$count chráněných položek vyjmuto',
      few: '$count chráněné položky vyjmuty',
      one: '$count chráněná položka vyjmuta',
    );
    return '$_temp0';
  }

  @override
  String storageControllingScope(String scope, String explicit) {
    String _temp0 = intl.Intl.selectLogic(explicit, {
      'true': 'výslovný',
      'other': 'výchozí/globální',
    });
    return 'Řídící rozsah: $scope ($_temp0)';
  }

  @override
  String get storageInherited => 'zděděno';

  @override
  String storageLimitsSummary(String days, String count, String media) {
    return 'stáří $days dnů, počet $count, média $media';
  }

  @override
  String get storageLimitsApplied =>
      'Limity použity a úvodní vyčištění dokončeno';

  @override
  String storageMediaBytesRemoved(String value) {
    return 'Odstraněna mediální data: $value';
  }

  @override
  String get storagePhysicalSavingsNotClaimed =>
      'Tato logická odstranění neprohlašují změřenou fyzickou úsporu disku.';

  @override
  String get storageCompactTitle => 'Kompakce databáze';

  @override
  String get storageCompactWarning =>
      'SQLite může dočasně potřebovat přibližně velikost aktuální databáze volného místa navíc plus deník/WAL. Nechte aplikaci otevřenou; přenositelné procento průběhu ani zrušení nelze poctivě tvrdit.';

  @override
  String get storageCompactRunning =>
      'Probíhá kompakce. Opuštění obrazovky neznamená její zrušení.';

  @override
  String storageCompactState(String state) {
    return 'Stav kompakce: $state';
  }

  @override
  String storageWorkingSpace(String value) {
    return 'Odhad dodatečného pracovního prostoru: $value';
  }

  @override
  String storageCompactProgress(String stage, String state) {
    return '$stage: $state';
  }

  @override
  String get storageCompactEqualityWarning =>
      'Logické bajty, znovupoužitelné stránky a změřené uvolnění disku jsou různé veličiny.';

  @override
  String get storageCompactStart => 'Spustit kompakci';

  @override
  String get storageActiveAccount => 'Pouze aktivní účet';

  @override
  String get storagePhysicalUsage => 'Změřené fyzické využití';

  @override
  String get storageLogicalUsage => 'Jedinečný logický obsah';

  @override
  String get storageProtectedUsage =>
      'Chráněný obsah zůstává oddělený od limitů čištění.';

  @override
  String get storageRefetchableUsage => 'Znovu získatelné jedinečné objekty';

  @override
  String get storageMediaUsage => 'Uchovaná média';

  @override
  String get storageOverviewIntro =>
      'Jedinečné využití aktivního účtu. Logická data, znovupoužitelné stránky databáze a změřené soubory jsou odděleny.';

  @override
  String get storageRefreshTooltip => 'Obnovit inventář úložiště';

  @override
  String get storagePeople => 'Osoby';

  @override
  String get storageTags => 'Přesné štítky';

  @override
  String get storageCategories => 'Kategorie';

  @override
  String get storageNonAdditive =>
      'Řádky se překrývají a nelze je sčítat. Nikdy nesečítejte osoby, štítky ani kategorie do fyzického využití.';

  @override
  String storageObjectsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count jedinečných objektů',
      many: '$count jedinečných objektů',
      few: '$count jedinečné objekty',
      one: '$count jedinečný objekt',
    );
    return '$_temp0';
  }

  @override
  String storageProtectedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count chráněných',
      many: '$count chráněných',
      few: '$count chráněné',
      one: '$count chráněný',
    );
    return '$_temp0';
  }

  @override
  String storageMediaCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count mediálních položek',
      many: '$count mediálních položek',
      few: '$count mediální položky',
      one: '$count mediální položka',
    );
    return '$_temp0';
  }

  @override
  String get storageEmptyPeople =>
      'Žádné objekty v mezipaměti k přiřazení autorům.';

  @override
  String get storageEmptyTags => 'Žádné úložiště k přiřazení přesným štítkům.';

  @override
  String get storageEmptyCategories =>
      'Nebyly nalezeny žádné kategorie v mezipaměti.';

  @override
  String get storageGlobalLimits => 'Globální výchozí limity médií a stáří';

  @override
  String get storagePersonDefaultLimits => 'Výchozí limity osob';

  @override
  String get storageTagDefaultLimits => 'Výchozí limity přesných štítků';

  @override
  String get storageLimits => 'Limity stáří, počtu a médií';

  @override
  String get storageEditLimits => 'Upravit limity';

  @override
  String get storagePurgeDatabase => 'Vyčistit obsah databáze';

  @override
  String get storagePurgeMedia => 'Vyčistit média';

  @override
  String get storagePurgeBoth => 'Vyčistit databázi a média';

  @override
  String get storagePurgeAll => 'Vyčistit všechnu znovu získatelnou mezipaměť';

  @override
  String get storageCachedMediaLink => 'Otevřít Média v mezipaměti';

  @override
  String get storageCompactLink => 'Kompakce databáze zvlášť';

  @override
  String storagePersonStorageTitle(String person) {
    return 'Místní data: $person';
  }

  @override
  String storageTagStorageTitle(String tag) {
    return 'Úložiště pro #$tag';
  }

  @override
  String storageCategoryStorageTitle(String category) {
    return 'Úložiště: $category';
  }

  @override
  String get storageScopeInherited =>
      'Bez výslovného přepsání. Tento rozsah řídí globální/výchozí pravidla.';

  @override
  String get storageScopeExplicit => 'Je nastaveno výslovné přepsání rozsahu.';

  @override
  String get storageOwnProtected =>
      'Využití vašich vlastních objektů je vidět, ale obecné čištění mezipaměti jej chrání.';

  @override
  String get storageProfileLocalData => 'Místní data';

  @override
  String get storageProfileLocalDataSubtitle =>
      'Využití podle autora, limity osoby a místní čištění';

  @override
  String get storageNoPersonUsage =>
      'Pro tuto osobu nebylo vráceno žádné využití podle autorství.';

  @override
  String get storageAttributionByAuthorship =>
      'Součty osob vycházejí z autorství, nikoli z cíle záznamu. Nelze je sčítat ani odvozovat z neúplných stránek.';

  @override
  String get storagePhysicalAttributionUnavailable =>
      'Fyzické měření médií po řádcích není k dispozici; viz globální měřený inventář.';

  @override
  String get storageLastAccessed => 'Poslední přístup k médiím';

  @override
  String get storageNeverAccessed => 'Čas skutečného přístupu není k dispozici';

  @override
  String get storagePinned => 'Připnuto: chráněno před automatickým vyřazením';

  @override
  String get storageUnpinned => 'Nepřipnuto: způsobilé podle pravidel médií';

  @override
  String get storagePinProvenance =>
      'Připnutí je příznak uchování, ne důkaz místního autorství. Přiřazení níže vychází z podepsaných odkazů na přílohy.';

  @override
  String get storagePinnedCount => 'Připnutá média';

  @override
  String get storageUnpinnedCount => 'Nepřipnutá média';

  @override
  String get storageActualPayloadUsage => 'Skutečné jedinečné soubory médií';

  @override
  String get storageUniqueLogicalMedia => 'Jedinečné mediální položky';

  @override
  String get storageDeleteMediaItem => 'Smazat tuto mediální položku';

  @override
  String get storageUnpinAction => 'Odepnout';

  @override
  String get storagePinAction => 'Připnout';

  @override
  String get storagePinChanged => 'Příznak připnutí média byl změněn.';

  @override
  String get storageMediaCacheSettings => 'Limity médií v mezipaměti';

  @override
  String get storageAttachmentAttributions => 'Přiřazení podepsaných příloh';

  @override
  String get storageNoAttributions =>
      'Není uchováno žádné přiřazení podepsaných příloh.';

  @override
  String get storageExactTagControl => 'Úložiště a limity';

  @override
  String get storageExactTagControlHint =>
      'Pouze přesný štítek. Přijaté skupiny nejsou zahrnuty.';

  @override
  String get storageAcceptedGroupControl => 'Úložiště přijaté skupiny';

  @override
  String get storageAcceptedGroupControlHint =>
      'Všichni aktuálně přijatí členové, samostatná nastavení přesných štítků a náhledy sdíleného úklidu.';

  @override
  String storageAcceptedGroupTitle(String label) {
    return 'Úložiště skupiny $label';
  }

  @override
  String get storageExactMemberDetails =>
      'Přesní členové a jejich vlastní nastavení';

  @override
  String get storageDisplayIdentityOnly =>
      'Volba zobrazení mění pouze popisek. Nastavení členů zůstává u přesných štítků; nastavení skupiny používá její přesné aktuální členství.';

  @override
  String get storageAcceptedGroupFallback =>
      'Překlad přijaté skupiny nebyl pro přesný štítek dostupný. Zobrazuje se jeho doslovný řádek úložiště; skupina se nepředpokládá.';

  @override
  String storageAcceptedGroupPolicyError(String error) {
    return 'Nastavení přijaté skupiny se nepodařilo načíst: $error';
  }

  @override
  String get storageAcceptedGroupInherited =>
      'Zděděno od předchůdce s přesným členstvím. Zdrojová nastavení zůstávají viditelná; úpravou skupiny zvolíte vlastní nastavení.';

  @override
  String get storageAcceptedGroupConflict =>
      'Předchozí skupiny mají neslučitelné limity. Lexikografický vítěz nebyl zvolen. Nastavení přesných štítků platí nadále; před zvolením limitu skupiny zkontrolujte zděděné rozsahy.';

  @override
  String storageAcceptedGroupPreviewScope(String label) {
    return 'Přijatá skupina: $label. Úklid zahrnuje její přesné aktuální členy; popisek rozsah nemění.';
  }

  @override
  String get storageAcceptedGroupStale =>
      'Tato přesná skupina už není aktuální. Úklid vyžaduje nový náhled členství; předchozí nastavení zůstává dostupné ke kontrole.';

  @override
  String get storageNotKept =>
      'Zobrazeno dočasně, neuloženo: nad limitem mezipaměti. Blokování ani odběr se tím nemění.';

  @override
  String get storageRefreshAfterResult =>
      'Místní inventář byl obnoven. Běžné cesty stahování mohou způsobilý obsah znovu získat.';

  @override
  String get hiddenContentAppliedTitle => 'Skryto označením';

  @override
  String get hiddenContentNoApplied =>
      'Žádný příspěvek není aktuálně skryt označením.';

  @override
  String hiddenContentAppliedRow(String value, int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count označovatelů',
      many: '$count označovatele',
      few: '$count označovatelé',
      one: '$count označovatel',
    );
    return '„$value“ — skrývá tento příspěvek ($_temp0)';
  }

  @override
  String get hiddenContentAppliedReason =>
      'Verdikt tvých důvěryhodných označovatelů, aplikovaný součtem.';

  @override
  String get hiddenContentDetails => 'Podrobnosti';

  @override
  String hiddenContentDetailsTitle(Object value) {
    return 'Proč „$value“ skrývá tento příspěvek';
  }

  @override
  String get hiddenContentDetailsCarriers => 'Kdo nese toto rozhodnutí';

  @override
  String get hiddenContentDetailsNoCarriers =>
      'Právě teď se nedrží žádné řádky nosičů — výsledek stojí jen na hlasech.';

  @override
  String get hiddenContentSuppressedTitle => 'Přesto zobrazeno';

  @override
  String get hiddenContentNoSuppressions =>
      'Žádný verdikt není aktuálně potlačen.';

  @override
  String hiddenContentSuppressedRow(String value) {
    return '„$value“ — pro tebe neplatí';
  }

  @override
  String get hiddenContentSuppressedReason =>
      'Tvé „přesto zobrazit“ — součet zůstává nedotčen.';

  @override
  String get hiddenContentRestoreVerdict => 'Obnovit';

  @override
  String hiddenFeedVerdictsSummary(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count skryto označením',
      many: '$count skryto označením',
      few: '$count skryto označením',
      one: '$count skryto označením',
    );
    return '$_temp0';
  }

  @override
  String get moderationRetractFlag => 'Odvolat své označení';

  @override
  String get moderationOwnFlagHint => 'Tvůj vlastní štítek - můžeš ho odvolat.';

  @override
  String get settingsEffectPrefsTitle => 'Co dělají verdikty';

  @override
  String get settingsEffectPrefsSubtitle =>
      'Podle hodnoty: skrýt, rozmazat, nebo nic. Výběr varování dál řídí jejich rozmazání.';

  @override
  String get settingsEffectPrefsHide => 'Skrýt';

  @override
  String get settingsEffectPrefsBlur => 'Rozmazat';

  @override
  String get settingsEffectPrefsNone => 'Nic';

  @override
  String get settingsEffectPrefsDefault => 'Výchozí';

  @override
  String personFlagInboxVoteSplit(int agreed, int disagreed) {
    String _temp0 = intl.Intl.pluralLogic(
      agreed,
      locale: localeName,
      other: '$agreed souhlasilo',
      many: '$agreed souhlasilo',
      few: '$agreed souhlasili',
      one: '$agreed souhlasil',
    );
    String _temp1 = intl.Intl.pluralLogic(
      disagreed,
      locale: localeName,
      other: '$disagreed nesouhlasilo',
      many: '$disagreed nesouhlasilo',
      few: '$disagreed nesouhlasili',
      one: '$disagreed nesouhlasil',
    );
    return '$_temp0 · $_temp1';
  }

  @override
  String get diagnosticsNetworkStatusDegraded => 'nefunkční';

  @override
  String get diagnosticsNetworkStatusDemoted =>
      'nahrazeno; ponecháno pro obnovu';

  @override
  String get diagnosticsNetworkStatusTemporary => 'dočasný fallback';

  @override
  String get diagnosticsNetworkParticipation => 'Účast';

  @override
  String diagnosticsNetworkParticipationSelf(
    int served,
    String servedBytes,
    int taken,
    String takenBytes,
    String ratio,
    String classification,
  ) {
    return 'Ty: $served naservírováno ($servedBytes), $taken staženo ($takenBytes), poměr $ratio$classification';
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
    return '$pubkey: $served naservírováno ($servedBytes), $taken staženo ($takenBytes), poměr $ratio$classification';
  }

  @override
  String get diagnosticsNetworkParticipationEmpty =>
      'Zatím nebyly pozorovány žádné výměny.';

  @override
  String get diagnosticsNetworkClassificationSeed => 'seed';

  @override
  String get diagnosticsNetworkClassificationBalanced => 'vyrovnaný';

  @override
  String get diagnosticsNetworkClassificationLeech => 'leech';

  @override
  String get postOptionsSave => 'Uložit příspěvek';

  @override
  String get postOptionsUnsave => 'Odebrat z uložených';

  @override
  String get postSaveFailed => 'Uložení příspěvku se nepodařilo';

  @override
  String get postUnsaveFailed => 'Odebrání příspěvku z uložených se nepodařilo';

  @override
  String pinDeletionAskTitle(String author) {
    return '$author žádá o smazání uloženého příspěvku';
  }

  @override
  String get pinDeletionAskKeep => 'Ponechat uložené';

  @override
  String get pinDeletionAskView => 'Zobrazit příspěvek';

  @override
  String get pinDeletionAskDelete => 'Smazat';

  @override
  String get pinDeletionAskKept =>
      'Ponecháno - pokus autora o smazání je zaznamenán.';

  @override
  String get pinDeletionAskDeleted =>
      'Smazáno - štítek zaznamenává autorovo smazání.';

  @override
  String get pinDeletionAskFailed =>
      'Zaznamenání odpovědi se nepodařilo; dotaz zůstává otevřený';

  @override
  String get evidencePickerTitle => 'Vyberte, čeho se tíká';

  @override
  String evidencePickerCount(int count) {
    return 'vybráno: $count';
  }

  @override
  String evidencePickerLoadFailed(String error) {
    return 'Načtení uložených příspěvků se nepodařilo: $error';
  }

  @override
  String get evidencePickerEmpty =>
      'Od tohoto autora zde nic není - hlášení bude bez důkazů.';

  @override
  String get evidencePickerKindPost => 'příspěvek';

  @override
  String get evidencePickerKindComment => 'komentář';

  @override
  String evidencePickerDone(int count) {
    return 'Vybrat ($count)';
  }

  @override
  String get evidencePickerAffordance => 'Vyberte, čeho se tíká';

  @override
  String evidencePickerSelected(int count) {
    return 'počet vybraných důkazů: $count';
  }

  @override
  String get moderationReasonRequired => 'U osoby je nutné uvést důvod';

  @override
  String get drawerProfileSubtitle => 'Vaše identita na tomto uzlu';

  @override
  String get drawerSaved => 'Uložené';

  @override
  String get drawerTags => 'Štítky';

  @override
  String drawerTagsCount(int count) {
    return 'držených štítků: $count';
  }

  @override
  String get savedScreenTitle => 'Uložené';

  @override
  String get savedScreenEmpty =>
      'Zatím nic uloženo - záložka u příspěvku nebo události ho zde udrží.';

  @override
  String savedScreenLoadFailed(String error) {
    return 'Načtení uložených se nepodařilo: $error';
  }

  @override
  String get tagsScreenEmpty =>
      'Zatím žádné štítky - příspěvky, které čtete, jich sem nesou.';

  @override
  String tagCountPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      few: '$count příspěvky',
      one: '1 příspěvek',
    );
    return '$_temp0';
  }

  @override
  String get networkIssueLabel => 'problém se sítí';

  @override
  String get tagsSubscribedSection => 'Odebírané';

  @override
  String get tagsAllSection => 'Všechny držené štítky';

  @override
  String tagsNewSince(String when) {
    return 'nové příspěvky od $when';
  }

  @override
  String tagHeldPosts(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count držených',
      few: '$count držené',
      one: '1 držený',
    );
    return '$_temp0';
  }

  @override
  String get tagsSubscribeTooltip =>
      'Odebírat: přidá do odběrů, zobrazí v Domů, dotáže relé';

  @override
  String get tagsUnsubscribeTooltip => 'Zrušit odběr';

  @override
  String get tagsSubscribedEffects =>
      'Odebíráno: v odběrech, zobrazuje se v Domů, relé dotázány';

  @override
  String get tagsUnsubscribedEffects =>
      'Zrušeno: odebráno z odběrů a Domova, plán relé uvolněn';

  @override
  String get tagsSubscribeFailed => 'Neodebráno - uzel neodpověděl.';

  @override
  String get tagsUnsubscribeFailed => 'Stále odebíráno - uzel neodpověděl.';

  @override
  String get tagsNoticeOnlyUnsubscribed =>
      'Zrušeno: odběr oznámení tohoto štítku byl uvolněn.';

  @override
  String get tagsWatchedThreadsSection => 'Sledovaná vlákna';

  @override
  String get tagsThreadRootNotHeld => 'Kořen vlákna zatím není držen';

  @override
  String get threadWatchAction => 'Sledovat toto vlákno';

  @override
  String get threadWatchingLabel => 'Sledujete toto vlákno';

  @override
  String get threadWatchedSnackbar =>
      'Sledováno: o nových odpovědích se dozvíte; obsah se stáhne, až je otevřete.';

  @override
  String get threadUnwatchedSnackbar =>
      'Už nesledováno; plán relé pro toto vlákno byl uvolněn.';

  @override
  String get threadWatchFailed => 'Nesledováno - uzel neodpověděl.';

  @override
  String get threadUnwatchFailed => 'Stále sledováno - uzel neodpověděl.';

  @override
  String get settingsTelemetryTitle => 'Sdílet data o používání';

  @override
  String get settingsTelemetrySubtitle =>
      'Ve studijních sestaveních zapnuto: časy načítání, používání funkcí, diagnostika, pseudonymizovaná struktura grafu a stav relé. Veřejné DNS názvy se sdílí; IP adresy a Nostr identity se ukládají jako kategorie. Žádná jména, veřejné klíče ani obsah příspěvků či zpráv. Vypnutím zastavíš veškeré odesílání.';

  @override
  String get reportTitle => 'Nahlásit problém';

  @override
  String get reportNoEndpoint =>
      'V tomto buildu není nastaven adresa pro hlášení';

  @override
  String get reportSent => 'Hlášení odesláno - děkujeme';

  @override
  String get reportSendFailed =>
      'Odeslání hlášení se nepodařilo - zkuste to znovu';

  @override
  String get reportClearDrawing => 'Smazat kresbu';

  @override
  String get reportDrawHint => 'Nakreslete na snímek, čím označíte problém';

  @override
  String get reportDescriptionHint => 'Co se stalo?';

  @override
  String get reportPrivacyCheck =>
      'Zkontrolujte snímek: před odesláním se ujistěte, že neobsahuje nic soukromého.';

  @override
  String get reportSending => 'Odesílá se...';

  @override
  String get reportSend => 'Odeslat hlášení';

  @override
  String get reportDescriptionRequired => 'Nejdřív popište, co se stalo';

  @override
  String get postOptionsBlock => 'Blokovat…';

  @override
  String get postOptionsMute => 'Ztlumit…';

  @override
  String get blockSheetTitle => 'Blokovat';

  @override
  String get muteSheetTitle => 'Ztlumit';

  @override
  String blockPersonScope(String name) {
    return 'Zablokovat $name';
  }

  @override
  String mutePersonScope(String name) {
    return 'Ztlumit $name';
  }

  @override
  String blockTagScope(String tag) {
    return 'Zablokovat #$tag';
  }

  @override
  String muteTagScope(String tag) {
    return 'Ztlumit #$tag';
  }

  @override
  String blockTagFromScope(String name, String tag) {
    return 'Zablokovat #$tag od $name';
  }

  @override
  String muteTagFromScope(String name, String tag) {
    return 'Ztlumit #$tag od $name';
  }

  @override
  String get verdictBlockConfirmTitle => 'Vzít blokace?';

  @override
  String get verdictBlockConfirmBody =>
      'Blokovaný obsah se na tomto zařízení smaže a už se neukládá. Ztlumení jen skrývá; blokace maže. Z této karty příspěvku to můžeš vzít zpět.';

  @override
  String get verdictBlockConfirmAction => 'Blokovat';

  @override
  String get verdictTakenBlocked => 'Zablokováno';

  @override
  String get verdictTakenMuted => 'Ztlumeno';

  @override
  String get verdictFailed => 'To se nepovedlo';

  @override
  String get placeholderBlockedTitle => 'Příspěvek zablokován';

  @override
  String get placeholderMutedTitle => 'Příspěvek ztlumen';

  @override
  String get placeholderUndo => 'Zpět';

  @override
  String get placeholderReport => 'Nahlásit';

  @override
  String placeholderReasonPerson(String name) {
    return 'od $name';
  }

  @override
  String placeholderReasonTag(String tag) {
    return 'štítek #$tag';
  }

  @override
  String placeholderReasonCross(String name, String tag) {
    return '#$tag od $name';
  }

  @override
  String get hiddenByVerdictsTitle => 'Skryto tvými verdikty';

  @override
  String get reportNoCapture =>
      'Na této ploše není snímek obrazovky k dispozici';

  @override
  String personFlagFeedPrompt(String name, String value) {
    return 'Někdo označil $name jako \"$value\". Souhlasíš?';
  }

  @override
  String get threadRateYourReply =>
      'Ohodnoť odpověď, kterou právě píšeš (publikuje se s odpovědí):';

  @override
  String feedAliasPrompt(String a, String b) {
    return 'Někdo navrhl, že #$a a #$b pojmenovávají stejnou komunitu. Souhlasíš?';
  }

  @override
  String get networkMapHint =>
      'Důvěra barví uzly. Klepni na osobu pro její profil; posouvej a přibliž gesty. Legenda v menu výše.';

  @override
  String get networkMapHintDismiss => 'Rozumím';

  @override
  String get menuNetworkCoverage => 'pokrytí sítě';

  @override
  String get networkCoverageTitle => 'Pokrytí sítě';

  @override
  String get networkCoverageScope =>
      'Co tento uzel drží: relaye, ke kterým je připojen, koho sleduješ a kdo ti právě teď pokrývá tvoje subjekty. Nic z toho není tvrzení o celé síti.';

  @override
  String get networkCoverageMapCaption =>
      'kdo co obsluhuje, jak to vidí tento uzel';

  @override
  String get networkCoverageMapSemantics =>
      'Mapa pokrytí: huby relayů nahoře, sledované osoby vlevo dole, pokryté subjekty vpravo dole. Linky spojují osoby s relayi, které inzerují, a forwardery se subjekty, které ti pokrývají.';

  @override
  String get networkCoverageMapEmpty =>
      'Zatím není co mapovat: žádné držené relaye a nikdo sledovaný.';

  @override
  String networkCoverageMapLimited(int count) {
    return 'Omezený náhled mapy; dalších $count uzlů je v seznamech níže.';
  }

  @override
  String networkCoverageShowMore(int remaining) {
    return 'Zobrazit další ($remaining)';
  }

  @override
  String get networkCoverageLegendTooltip => 'Jak číst mapu pokrytí';

  @override
  String get networkCoverageLegendTitle => 'Jak číst mapu pokrytí';

  @override
  String get networkCoverageLegendRelayServing => 'odpovídá a obsluhuje';

  @override
  String get networkCoverageLegendRelayDegraded =>
      'nefunkční: opakované neúspěšné pokusy o připojení';

  @override
  String get networkCoverageLegendRelayIdle => 'známý, neodpovídá';

  @override
  String get networkCoverageLegendRelayOff => 'vypnuto vámi';

  @override
  String get networkCoverageLegendPerson =>
      'osoba, kterou tento uzel zná; forwarder ukazuje stáří své poslední přítomnosti';

  @override
  String get networkCoverageLegendSubject =>
      'subjekt, který ti forwardeři pokrývají: štítek, autor nebo vlákno';

  @override
  String get networkCoverageLegendEdgeOutbox =>
      'tato osoba inzeruje tento relay';

  @override
  String get networkCoverageLegendEdgeForward =>
      'tento forwarder pokrývá tento subjekt';

  @override
  String get networkCoverageRelaysTitle => 'Držené relaye';

  @override
  String get networkCoverageRelaysIntro =>
      'Stálá připojení, která tento uzel drží právě teď, a kolik tvého seznamu sledovaných každé nese.';

  @override
  String networkCoverageRelayCovers(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'pokrývá $count z tvých sledovaných',
      many: 'pokrývá $count z tvých sledovaných',
      few: 'pokrývá $count z tvých sledovaných',
      one: 'pokrývá 1 z tvých sledovaných',
    );
    return '$_temp0';
  }

  @override
  String get networkCoverageRelayEmpty =>
      'Zatím žádné držené relaye. Přidej jeden v nastavení a tento uzel bude mít kde číst i publikovat.';

  @override
  String get networkCoverageAuthorsTitle => 'Sledovaní autoři';

  @override
  String get networkCoverageAuthorsIntro =>
      'Které relaye inzeruje každý autor, kterého sleduješ.';

  @override
  String networkCoverageAuthorVia(String relays) {
    return 'inzeruje $relays';
  }

  @override
  String get networkCoverageAuthorNoOutbox => 'zatím žádný inzerovaný relay';

  @override
  String get networkCoverageAuthorsEmpty =>
      'Zatím nikdo sledovaný. Sleduj autora a zde se ukáže, kam jeho příspěvky dopadají.';

  @override
  String get networkCoverageSubjectsTitle => 'Pokryté subjekty';

  @override
  String get networkCoverageSubjectsIntro =>
      'Subjekt je pokrytý, když ho nejméně dva forwardeři, kterým tento uzel věří, hlásí a jejich přítomnost je čerstvá. Tento seznam je to, co tvůj uzel právě spočítal, ne fakt o celé síti.';

  @override
  String networkCoverageSubjectForwarders(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count forwarderů',
      many: '$count forwarderů',
      few: '$count forwardery',
      one: '1 forwarder',
      zero: 'žádní forwardeři',
    );
    return '$_temp0';
  }

  @override
  String networkCoverageClaimantRelays(String relays) {
    return 'oznámení přes $relays';
  }

  @override
  String get networkCoverageSubjectsEmpty =>
      'Zatím žádné pokrytí. Subjekty se zde objeví, jakmile je důvěryhodní forwardeři nahlásí a jejich přítomnost je čerstvá.';

  @override
  String networkCoverageThreadFallback(String id) {
    return 'vlákno $id';
  }

  @override
  String get networkCoverageTagsTitle => 'Štítky na relayích';

  @override
  String get networkCoverageTagsIntro =>
      'Kde tento uzel viděl každý štítek a jak se to dozvěděl: pozorováním na relayi nebo převzatím od peer signálu.';

  @override
  String get networkCoverageTagObserved => 'pozorováno';

  @override
  String networkCoverageTagAdopted(String via) {
    return 'převzato přes $via';
  }

  @override
  String get networkCoverageTagsEmpty =>
      'Zatím žádné pozorování štítků. Sledované štítky se doplní, jak je relaye nesou.';

  @override
  String networkCoverageLoadFailed(String error) {
    return 'Nepodařilo se načíst: $error';
  }

  @override
  String get networkCoverageLoadTimedOut =>
      'Odpověď trvala příliš dlouho. Potáhni dolů a zkus to znovu.';

  @override
  String trustedContactsScore(double score) {
    return 'důvěra $score';
  }

  @override
  String storagePostedCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count příspěvků',
      many: '$count příspěvků',
      few: '$count příspěvky',
      one: '1 příspěvek',
    );
    return '$_temp0';
  }

  @override
  String get storageOpenProfile => 'Otevřít profil';

  @override
  String get profileNpubQrTitle => 'QR veřejného klíče';

  @override
  String get commonCopy => 'Kopírovat';

  @override
  String get qrScanTitle => 'Naskenovat QR kód';

  @override
  String get qrScanFromImage => 'Naskenovat z obrázku';

  @override
  String get qrScanImageTypeGroup => 'Obrázky';

  @override
  String get qrScanHint =>
      'Držte QR druhého zařízení v záběru — follow se otevře hned tady.';

  @override
  String get qrScanCameraError => 'Kamera není dostupná';

  @override
  String urlShapeInvalid(Object line) {
    return 'Neplatný tvar URL: $line';
  }

  @override
  String get urlPingTooltip => 'Ověřit dostupnost';

  @override
  String urlReachable(Object ms) {
    return 'dostupné za $ms ms';
  }

  @override
  String urlUnreachable(Object error) {
    return 'nedostupné ($error)';
  }

  @override
  String urlProbeUnavailable(Object error) {
    return 'z tohoto prohlížeče neověřitelné ($error)';
  }

  @override
  String get feedObjectCardOverline => 'Sdílí se ve vaší síti';

  @override
  String feedObjectCardCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nedávných příspěvků ve tvé síti',
      many: '$count nedávného příspěvku ve tvé síti',
      few: '$count nedávné příspěvky ve tvé síti',
      one: '$count nedávný příspěvek ve tvé síti',
    );
    return '$_temp0';
  }

  @override
  String get drawerObjects => 'Objekty';

  @override
  String get objectsScreenEmpty =>
      'Zatím žádné objekty - odkazy a obrázky z příspěvků, které čtete, tento seznam rostou.';

  @override
  String get objectsSubscribedSection => 'Odebírané';

  @override
  String get objectsAllSection => 'Všechny držené objekty';

  @override
  String get objectsBlockedSection => 'Blokované';

  @override
  String objectHeldPosts(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count držených příspěvků',
      one: '1 držený příspěvek',
    );
    return '$_temp0';
  }

  @override
  String get objectsSubscribeTooltip =>
      'Odebírat: přidá do odběrů, zobrazí v Domově';

  @override
  String get objectsUnsubscribeTooltip => 'Zrušit odběr';

  @override
  String get objectsSubscribedEffects =>
      'Odebíráno: v odběrech, zobrazuje se v Domově';

  @override
  String get objectsUnsubscribedEffects =>
      'Zrušeno: odebráno z odběrů a Domova';

  @override
  String get objectBlockedEffects =>
      'Blokovaný: odebráno z Objektů a karet trendů';

  @override
  String get objectUnblockedEffects => 'Odblokováno: počítá se znovu';

  @override
  String get feedObjectSliceReading => 'Čtu objekt';

  @override
  String get moreInNetwork => 'Více v síti';

  @override
  String feedEmptyObject(String object) {
    return 'Zatím žádné držené příspěvky s $object - toto uzlu drží, ne to, co ví síť.';
  }

  @override
  String get mediaObjectsSection => 'Média';

  @override
  String get linkObjectsSection => 'Odkazy';

  @override
  String get commonCopyFailed => 'Kopírování se nezdařilo';

  @override
  String get relayDetailTitle => 'Detail relé';

  @override
  String relayDetailLoadError(String err) {
    return 'Detail relé není dostupný: $err';
  }

  @override
  String get relayDetailNotFound => 'Toto relé právě není na mapě.';

  @override
  String get relayDetailStatus => 'Stav';

  @override
  String get relayDetailBadgePinned => 'připnuté';

  @override
  String get relayDetailPressure => 'Tlak na požadavky';

  @override
  String relayDetailPressureHealthy(String rate) {
    return 'bez omezování: povoleno $rate požadavků/s';
  }

  @override
  String relayDetailPressureBacking(String rate, int failures) {
    return 'odepírání: $rate požadavků/s po $failures selháních';
  }

  @override
  String get relayDetailCoverage => 'Pokrytí';

  @override
  String relayDetailCoverageUnique(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count z nich dosažitelných jen tudy',
      one: '1 z nich dosažitelný jen tudy',
    );
    return '$_temp0';
  }

  @override
  String get relayDetailFacts => 'Fakta o relé (NIP-11)';

  @override
  String get relayDetailFactsMissing =>
      'ještě nenačteno - neznámé limity nejsou žádné limity';

  @override
  String relayDetailMaxLimit(int count) {
    return 'největší vracená stránka: $count';
  }

  @override
  String relayDetailMaxSubs(int count) {
    return 'max. odběry: $count';
  }

  @override
  String relayDetailNips(String list) {
    return 'podporované NIPy: $list';
  }

  @override
  String get relayDetailAuth => 'vyžaduje ověření';

  @override
  String get relayDetailPayment => 'vyžaduje platbu';

  @override
  String get relayDetailTags => 'Tagy aktivní na tomto relé';

  @override
  String get relayDetailTagsEmpty =>
      'na tomto relé zatím nejsou pozorované tagy';

  @override
  String get relayDetailTagObserved => 'pozorované';

  @override
  String get relayDetailTagAdopted => 'převzaté';

  @override
  String get relayDetailVerdicts => 'Hodnocení od peerů';

  @override
  String get relayDetailVerdictsEmpty => 'zatím žádná hlášení od peerů';

  @override
  String relayDetailLastSeen(String when) {
    return 'poslední pokus $when';
  }

  @override
  String relayDetailLastAlive(String when) {
    return 'poslední úspěch $when';
  }

  @override
  String get surfaceGatheringTitle => 'Shromazduji kontext vlakna';

  @override
  String get surfaceGatheringHint =>
      'Odpovedi a hodnoceni prichazi, jak je uzel najde. Muze to chvili travet - vlakno se nacita, dokud jste zde.';

  @override
  String get dataSaverTitle => 'Data a baterie';

  @override
  String get dataSaverIntro =>
      'Uzel spotřebovává baterii a datový tarif tohoto zařízení na práci na pozadí. Zvolte, kolik smí využít: obsluhovat ostatní z toho, co už zařízení drží, je levné a udržuje síť živou; načítat předem je ta drahá část.';

  @override
  String get dataSaverMeteredTitle => 'Na měřené síti';

  @override
  String get dataSaverMeteredSubtitle =>
      'Mobilní data a hotspoty, za které platí za každý bajt.';

  @override
  String get dataSaverPostureFull => 'Plná';

  @override
  String get dataSaverPostureServeOnly => 'Jen obsluha';

  @override
  String get dataSaverPostureQuiet => 'Tichá';

  @override
  String get dataSaverBatteryTitle => 'Na baterii';

  @override
  String get dataSaverBatterySubtitle =>
      'Když telefon není na nabíječce a úroveň klesne k prahu, uzel sesadí. Nabíjení ho vrátí na plno.';

  @override
  String get dataSaverBatteryRule => 'Na nízké baterii sesadit';

  @override
  String dataSaverBatteryThreshold(int pct) {
    return 'Práh: $pct%';
  }

  @override
  String get dataSaverCapTitle => 'Denní strop dat';

  @override
  String get dataSaverCapSubtitle =>
      'Jakmile dnešní síťový provoz dosáhne stropu, načítání na pozadí se pozastaví do půlnoci. Prázdné znamená bez stropu.';

  @override
  String get dataSaverCapHint => 'Bez stropu';

  @override
  String get dataSaverUsageToday => 'Dnes:';

  @override
  String get dataSaverNoCap => 'Denní strop není nastaven.';

  @override
  String get resourceManagementTitle => 'Správa zdrojů';

  @override
  String get resourceManagementSubtitle =>
      'Spotřeba dat, úložiště, připojení k relayím a limity sdílení.';

  @override
  String get dataSaverUsageLast24 => 'Posledních 24 hodin';

  @override
  String get dataSaverUsageScope =>
      'Přijaté a úspěšně publikované podepsané události. Média a režie relay protokolu nejsou zahrnuty.';

  @override
  String dataSaverUsageChartSemantic(String total) {
    return 'Hodinový objem událostí za posledních 24 hodin: $total';
  }

  @override
  String get resourceRelayCapacityTitle => 'Současná připojení k relayím';

  @override
  String get resourceRelayCapacitySubtitle =>
      'Omezí povolená relay připojení. Automaticky použije výchozí hodnotu platformy; snížení může omezit pokrytí.';

  @override
  String get resourceRelayCapacityAutomatic => 'Automaticky';

  @override
  String resourceRelayCapacityCurrent(int active, int limit) {
    return '$active aktivních z $limit povolených';
  }

  @override
  String get resourceRelayCapacityReduced =>
      'Sníženo po dlouhodobém zatížení připojení.';

  @override
  String get dataSaverServeTitle => 'Obsluhovat ostatní';

  @override
  String get dataSaverServeSubtitle =>
      'Odpovídej na žádosti ostatních o obsah z toho, co toto zařízení drží. Vypnutí to zastaví úplně - síť přijde o tento uzel jako zdroj.';

  @override
  String get dataSaverUnavailable =>
      'Nastavení šetření dat nejsou na této úrovni dostupná.';

  @override
  String get standingVouchAction => 'Zaručuji';

  @override
  String get standingStopVouching => 'Přestat zaručovat';

  @override
  String get standingVouchNote =>
      'Zaručení se zveřejňuje: jejich příznaky u vás vždy budou platit.';

  @override
  String get standingExcludeAction => 'Vyloučit';

  @override
  String get standingBlockAction => 'Blokovat';

  @override
  String get standingUnblockAction => 'Odblokovat';

  @override
  String get standingStopExcluding => 'Přestat vylučovat';

  @override
  String get standingExcludeNote =>
      'Vyloučení je soukromé pro toto zařízení: jejich štítky u vás neznamenají nic.';

  @override
  String standingRealPersonBadge(int p, int m) {
    return 'Potvrzeno $p z $m lidí, kterým věříte';
  }

  @override
  String get standingRoleVouched => 'Zaručený';

  @override
  String get standingRoleStandard => 'Běžný';

  @override
  String get standingRoleExcluded => 'Vyloučený';

  @override
  String get standingSettingsTitle => 'Postavení';

  @override
  String get standingSettingsRoster => 'Vliv na příznaky';

  @override
  String get standingSettingsRosterSubtitle =>
      'Zaručujte se za vylučujte hlásovatele, které znáte';

  @override
  String get settingsFollowListListening => 'naslouchám';

  @override
  String get profileFollowBadgeVouched => 'zaručený';

  @override
  String standingActionFailed(String error) {
    return 'Změna postavení selhala: $error';
  }

  @override
  String get standingStandardNote =>
      'Jeho příznaky se počítají jako příznaky každého jiného.';

  @override
  String get quotePosted => 'Citát zveřejněn';

  @override
  String get boostDone => 'Boostováno';

  @override
  String get boostQueuedOffline =>
      'Boostováno (offline — zveřejní se po připojení)';

  @override
  String get searchStandingQueriesTitle => 'Běžící dotazy';

  @override
  String get searchStandingQueriesOtherTitle => 'Další běžící dotazy';

  @override
  String get settingsSectionModeration => 'Moderace a bezpečnost';

  @override
  String get moderationPageTitle => 'Moderace';

  @override
  String get moderationPageSubtitle =>
      'Rozsudky, varování, postavení a skrytý protokol na jednom místě';

  @override
  String get postOptionsAddCw => 'Přidat varování obsahu';

  @override
  String get moderationReasonBot => 'Bot';

  @override
  String get moderationReasonImpersonation => 'Zosobnění';

  @override
  String get accountGateCreateConfirmTitle => 'Vytvořit další účet?';

  @override
  String accountGateCreateConfirmBody(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count účtů',
      one: 'jeden účet',
    );
    return 'Toto zařízení už má $_temp0. Nový začne prázdný a objeví se v seznamu vedle nich.';
  }

  @override
  String get accountGateCreateConfirmAction => 'Vytvořit';

  @override
  String get circlesTitle => 'Kroužky';

  @override
  String get circlesSectionLocal => 'Místní skupiny';

  @override
  String get circlesSectionShared => 'Sdílené kroužky';

  @override
  String get circlesLocalEmpty =>
      'Zatím žádné místní skupiny. Skupina je soukromý seznam klíčů, synchronizovaný mezi vašimi zařízeními.';

  @override
  String get circlesSharedEmpty =>
      'Zatím žádné sdílené kroužky. Vytvořte jeden a sdílejte šifrované příspěvky s klíči, které přidáte.';

  @override
  String get circlesCreateLocal => 'Nová místní skupina';

  @override
  String get circlesCreateShared => 'Nový sdílený kroužek';

  @override
  String get circlesNameLabel => 'Název';

  @override
  String get circlesMembersLabel => 'Členové';

  @override
  String get circlesAddPerson => 'Přidat osobu';

  @override
  String get circlesTrustTagLabel =>
      'Zahrnout také lidi, kterým věřím v těchto štítcích';

  @override
  String get circlesTrustTagHint => 'např. zahradničení (volitelné)';

  @override
  String circlesTrustThreshold(int percent) {
    return 'Minimální důvěra ve štítku: $percent %';
  }

  @override
  String circlesSmartGroupSummary(Object tag, int percent) {
    return '+ lidé s důvěrou ve štítku #$tag alespoň $percent %';
  }

  @override
  String get circlesGroupFilterLabel => 'Omezit tento štítek na skupinu';

  @override
  String get circlesNoGroupFilter => 'Všichni v tomto štítku';

  @override
  String circlesEffectiveMemberCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count efektivních členů',
      few: '$count efektivní členové',
      one: '1 efektivní člen',
    );
    return '$_temp0';
  }

  @override
  String get circlesOpenGroup => 'Otevřít skupinu';

  @override
  String get circlesFilterByGroup => 'Filtrovat štítek podle skupiny';

  @override
  String circlesMemberCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count členů',
      few: '$count členové',
      one: '1 člen',
    );
    return '$_temp0';
  }

  @override
  String get circlesMembersHint => 'Jeden 64znakový hex klíč na řádek';

  @override
  String circlesInvalidPubkey(Object key) {
    return 'Není 64znakový hex klíč: $key';
  }

  @override
  String circlesDuplicatePubkey(Object key) {
    return '$key už je v seznamu';
  }

  @override
  String get circlesSave => 'Uložit';

  @override
  String get circlesDelete => 'Smazat skupinu';

  @override
  String get circlesDeleteConfirmTitle => 'Smazat tuto skupinu?';

  @override
  String get circlesDeleteConfirmBody =>
      'Skupina a její seznam členů se smažou na tomto zařízení i na ostatních vašich zařízeních. Už doručené příspěvky se nenavracejí.';

  @override
  String circlesConflictsWarning(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count konfliktních záznamů se nepodařilo použít.',
      one: 'Jeden konfliktní záznam se nepodařilo použít.',
    );
    return '$_temp0';
  }

  @override
  String get circlesLensTab => 'Ze skupiny';

  @override
  String get circlesLensEmpty => 'Žádné veřejné příspěvky od těchto členů.';

  @override
  String get circlesAll => 'Všechny kroužky';

  @override
  String get circlesBackToAll => 'Všechny kroužky';

  @override
  String get circlesNoActivity => 'Zatím žádná aktivita v kroužcích.';

  @override
  String circlesUnreadCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nových interakcí',
      few: '$count nové interakce',
      one: '1 nová interakce',
    );
    return '$_temp0';
  }

  @override
  String circlesCommentsCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count komentářů',
      few: '$count komentáře',
      one: '1 komentář',
    );
    return '$_temp0';
  }

  @override
  String get circlesLastVisited => 'Naposledy navštíveno';

  @override
  String get circlesSubscriptionsSection => 'Odběry kroužků';

  @override
  String get circlesNotifyMode => 'Upozornění';

  @override
  String get circlesNotifyOff => 'Vypnuto';

  @override
  String get circlesNotifyDigest => 'Přehled v hlavním feedu';

  @override
  String get circlesNotifyReplies => 'Odpovědi a zmínky';

  @override
  String get circlesAudience => 'Publikum';

  @override
  String get circlesAudiencePublic => 'Veřejně';

  @override
  String get circlesAudiencePublicHint => 'Tento post může číst kdokoli.';

  @override
  String get circlesAudiencePrivateHint =>
      'Obsah tohoto kroužku mohou číst jen jeho členové.';

  @override
  String get circlesShareToCircle => 'Sdílet do kroužku';

  @override
  String get circlesShareToPublic => 'Sdílet veřejně';

  @override
  String get circlesOutboundTitle => 'Sdílení ven';

  @override
  String get circlesOutboundDisabled => 'Nepovoleno';

  @override
  String get circlesOutboundCircles => 'Do jiných kroužků';

  @override
  String get circlesOutboundPublic => 'Do jiných kroužků a veřejně';

  @override
  String get circlesShareConfirmPublicTitle => 'Zveřejnit tento příspěvek?';

  @override
  String get circlesShareConfirmPublicBody =>
      'Text a média budou veřejná. Název kroužku, členové, komentáře, hodnocení a šifrovací metadata nebudou zahrnuty.';

  @override
  String get circlesShareNoPermission =>
      'Tento kroužek nepovoluje sdílení ven.';

  @override
  String get circlesShareDestination => 'Cílový kroužek';

  @override
  String get circlesShared => 'Sdíleno';

  @override
  String get circlesShareOffline =>
      'Uloženo lokálně; publikace na relay zatím čeká.';

  @override
  String circlesNotificationComment(Object circle) {
    return 'komentoval/a v kroužku $circle';
  }

  @override
  String circlesNotificationMention(Object circle) {
    return 'zmínil/a vás v kroužku $circle';
  }

  @override
  String get circlesMembersTitle => 'Členové';

  @override
  String circlesEpochsLabel(Object keyEpoch, Object membershipEpoch) {
    return 'Epocha členství $membershipEpoch · epocha klíče $keyEpoch';
  }

  @override
  String get circlesPublicMailboxOn => 'Veřejná schránka zapnutá';

  @override
  String get circlesPublicMailboxOff => 'Veřejná schránka vypnutá';

  @override
  String get circlesAddMember => 'Přidat člena';

  @override
  String get circlesRemoveMember => 'Odebrat';

  @override
  String get circlesMemberAdded => 'Člen přidán.';

  @override
  String get circlesMemberRemoved => 'Člen odebrán.';

  @override
  String get circlesPostTab => 'Příspěvky';

  @override
  String get circlesFeedEmpty => 'V tomto kroužku zatím žádné příspěvky.';

  @override
  String get circlesPostToCircle => 'Přispět do kroužku';

  @override
  String get circlesCreateTitle => 'Nový sdílený kroužek';

  @override
  String get circlesCreateAction => 'Vytvořit kroužek';

  @override
  String get circlesVisibilityLabel => 'Kdo může číst';

  @override
  String get circlesVisibilityPrivate => 'Pouze členové';

  @override
  String get circlesVisibilityPublic => 'Kdokoli (veřejně)';

  @override
  String get circlesPublicReadHint =>
      'Kdokoli může číst. Psát a komentovat mohou pouze schválení členové.';

  @override
  String get circlesInviteRole => 'Role po přijetí';

  @override
  String get circlesRoleManager => 'Správce členství';

  @override
  String get circlesRoleWriter => 'Přispěvatel';

  @override
  String get circlesRoleReader => 'Čtenář';

  @override
  String get circlesMembershipTitle => 'Pozvánky a žádosti o členství';

  @override
  String get circlesAccept => 'Přijmout';

  @override
  String get circlesDecline => 'Odmítnout';

  @override
  String get circlesApprove => 'Schválit';

  @override
  String get circlesInviteAction => 'Pozvat osobu';

  @override
  String get circlesInviteSent => 'Pozvánka odeslána.';

  @override
  String get circlesRequestMembership => 'Požádat o účast';

  @override
  String get circlesRequestSent => 'Žádost o členství odeslána.';

  @override
  String get circlesNotMember => 'Nejste členem tohoto soukromého kroužku.';

  @override
  String get circlesStatusPending => 'čeká';

  @override
  String get circlesStatusAccepted => 'přijato';

  @override
  String get circlesStatusDeclined => 'odmítnuto';

  @override
  String get circlesStatusCompleted => 'dokončeno';

  @override
  String get circlesTrustSuggestions =>
      'Lidé, kterým v těchto štítcích důvěřujete';

  @override
  String get circlesTrustNoSuggestions =>
      'Žádní kandidáti nesplňují tuto prahovou hodnotu.';

  @override
  String circlesTrustPercent(int value) {
    return '$value % důvěry';
  }

  @override
  String get circlesPublicMailboxLabel => 'Veřejná schránka';

  @override
  String get circlesPublicMailboxHint =>
      'Zapnuto: rychlejší obnovení zmeškaných šifrovaných příspěvků, ale relaye vidí autora, kroužek, čas a šifrový text, takže členství může být odhaleno. Vypnuto: žádný veřejný archiv — lepší soukromí, ale pomalejší dohledávání přes doručení členům.';

  @override
  String get circlesCommentTitle => 'Soukromý komentář';

  @override
  String get circlesReply => 'Odpovědět';

  @override
  String get circlesBoost => 'Posílit';

  @override
  String get circlesQuote => 'Citovat';

  @override
  String get circlesRate => 'Soukromě hodnotit';

  @override
  String get circlesBoosted => 'Posíleno v tomto kroužku';

  @override
  String get circlesQuoted => 'Citováno v tomto kroužku';

  @override
  String circlesRatingsSummary(int count, Object quality, Object agreement) {
    return '$count soukromých hodnocení · kvalita $quality · shoda $agreement';
  }

  @override
  String circlesComposeAudienceShared(Object name) {
    return 'Do kroužku $name';
  }

  @override
  String get circlesMediaDecrypting => 'Dešifruje se…';

  @override
  String get circlesMediaUnavailable => 'Tuto přílohu nelze dešifrovat.';

  @override
  String get devicesTitle => 'Zařízení a synchronizace';

  @override
  String get devicesSameAccountTitle => 'Jeden účet na všech zařízeních';

  @override
  String get devicesSameAccountBody =>
      'Na každém zařízení obnovte stejnou záchrannou frázi nebo šifrovanou zálohu. Každé zařízení si sociální klíč uzamkne vlastní přístupovou frází a může publikovat offline.';

  @override
  String get devicesNoRemoteSigner =>
      'K podepisování není potřeba hlavní zařízení.';

  @override
  String get devicesSyncTitle => 'Synchronizace s nejlepším úsilím';

  @override
  String get devicesSyncBody =>
      'Veřejné příspěvky se synchronizují přes relé. Koncepty, odchozí události, odběry, nastavení a místní skupiny používají obálky šifrované pro vlastní účet. Doručení je postupné, ne okamžité.';

  @override
  String get devicesThisDevice => 'Toto zařízení';

  @override
  String get devicesAccountDevicesTitle => 'Zařízení účtu';

  @override
  String get devicesDiscoveryBody =>
      'Zařízení se objeví po prvním přijatém synchronizačním záznamu. Poslední záznam je aktivita synchronizace, ne důkaz přítomnosti online.';

  @override
  String get devicesRecentSync => 'Nedávná synchronizace';

  @override
  String get devicesStaleSync => 'Zastaralá synchronizace';

  @override
  String get devicesSyncAttention =>
      'Konflikty synchronizace vyžadují kontrolu';

  @override
  String get devicesRegistered => 'Registrováno; zatím bez synchronizace';

  @override
  String get devicesLastSync => 'Poslední synchronizace:';

  @override
  String get devicesNoSyncYet => 'Zatím žádné synchronizační záznamy';

  @override
  String devicesLastRecord(String stream, int revision) {
    return '$stream · revize $revision';
  }

  @override
  String devicesConflictCount(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count konfliktů',
      many: '$count konfliktů',
      few: '$count konflikty',
      one: '$count konflikt',
    );
    return '$_temp0';
  }

  @override
  String get devicesReviewConflicts => 'Zkontrolovat konflikty synchronizace';

  @override
  String get devicesConflictIntro =>
      'Konflikt je jiná revize stejného proudu a záznamu. Je to důkaz, ne automaticky aktuální chyba. Porovnejte záznamy; označení jako zkontrolované pouze skryje varování na tomto zařízení.';

  @override
  String get devicesNoConflicts => 'Žádné konflikty synchronizace.';

  @override
  String get devicesReviewed => 'Zkontrolováno';

  @override
  String devicesConflictRevision(String device, int revision) {
    return '$device · revize $revision';
  }

  @override
  String get devicesCanonicalRecord => 'Aktuální kanonický záznam';

  @override
  String get devicesConflictingRecord => 'Konfliktní záznam';

  @override
  String get devicesMarkReviewed => 'Označit jako zkontrolované';

  @override
  String get devicesNoCanonical => 'Kanonický záznam není uložen.';

  @override
  String get devicesConflictDeleted => 'Revize náhrobku';

  @override
  String get devicesIdLabel => 'ID synchronizační instalace';

  @override
  String get devicesKeyTransferAction => 'Otevřít přenos klíče';

  @override
  String get devicesCirclesAction => 'Spravovat kroužky';

  @override
  String get devicesLossTitle => 'Ztracené nebo kompromitované zařízení';

  @override
  String get devicesInteractiveLossBody =>
      'Interaktivní zařízení obsahuje sociální klíč. Pokud mohlo být kompromitováno, otočte sociální účet a budoucí klíče kroužků. Samotné odebrání z rosteru jeho zkopírovaný klíč nezastaví.';

  @override
  String get devicesHeadlessLossBody =>
      'Dostupnostní uzel má jen nezávislý klíč pro zdroje. Odebrání jeho záznamu z rosteru zablokuje budoucí služby rodině bez otáčení sociálního účtu.';

  @override
  String get devicesLoading => 'Načítání informací o zařízení…';

  @override
  String get devicesLoadFailed => 'Informace o zařízení se nepodařilo načíst.';

  @override
  String get devicesShowQrAction => 'Zobrazit QR zařízení';

  @override
  String get deviceQrTitle => 'QR pro přidání zařízení';

  @override
  String get deviceQrPasswordBody =>
      'Zvolte heslo pro šifrovanou zálohu. V QR nikdy neodejde — druhé zařízení o něj nabídne samo.';

  @override
  String get deviceQrPasswordHelper =>
      'Není to heslová fráze tohoto zařízení. Na druhém zařízení ji zadáte znovu.';

  @override
  String get deviceQrShowAction => 'Zobrazit QR';

  @override
  String get deviceQrHideAction => 'Zadat nové heslo';

  @override
  String get deviceQrInstructionsTitle => 'Na druhém zařízení';

  @override
  String get deviceQrInstructionsBody =>
      'Nainstalujte aplikaci, pak na obrazovce účtu zvolte Importovat šifrovanou zálohu, klepněte na Naskenovat QR a namiřte kameru na tento kód. Zadejte heslo k záloze a zvolte heslovou frázi pro toto zařízení.';

  @override
  String get deviceQrWarning =>
      'QR obsahuje šifrovaný klíč účtu. Kdo ho naskenuje a zná heslo, může účet převzít — zobrazujte ho jen vlastnímu zařízení.';

  @override
  String get accountGateScanQrAction => 'Naskenovat QR';

  @override
  String connectedActionFailed(Object error) {
    return 'Akce selhala: $error';
  }

  @override
  String get connectedModerationSettings => 'Propojená moderace';

  @override
  String get networkContextTitle => 'Kontext sítě';

  @override
  String get networkContextOpen => 'Prozkoumat důkazy a jejich původce';

  @override
  String get networkContextNone =>
      'Nebyla pozorována žádná důvěryhodná spojení';

  @override
  String networkContextFollows(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count důvěryhodných sledování',
      many: '$count důvěryhodného sledování',
      few: '$count důvěryhodná sledování',
      one: '$count důvěryhodné sledování',
    );
    return '$_temp0';
  }

  @override
  String networkContextVouches(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count potvrzení důvěry v moderování',
      many: '$count potvrzení důvěry v moderování',
      few: '$count potvrzení důvěry v moderování',
      one: '$count potvrzení důvěry v moderování',
    );
    return '$_temp0';
  }

  @override
  String networkContextAttestations(Object observed, Object trusted) {
    return 'Potvrzení skutečné osoby: $trusted důvěryhodná / $observed pozorovaná';
  }

  @override
  String networkContextReports(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count přímých důvěryhodných hlášení',
      many: '$count přímého důvěryhodného hlášení',
      few: '$count přímá důvěryhodná hlášení',
      one: '$count přímé důvěryhodné hlášení',
    );
    return '$_temp0';
  }

  @override
  String networkContextDisagreements(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count nesouhlasů',
      many: '$count nesouhlasu',
      few: '$count nesouhlasy',
      one: '$count nesouhlas',
    );
    return '$_temp0';
  }

  @override
  String networkContextLists(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Účet je v $count sledovaných seznamech',
      many: 'Účet je ve $count sledovaném seznamu',
      few: 'Účet je ve $count sledovaných seznamech',
      one: 'Účet je v $count sledovaném seznamu',
    );
    return '$_temp0';
  }

  @override
  String networkContextDistance(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count kroků sledování',
      two: 'Dva kroky sledování',
      one: 'Přímé sledování',
      zero: 'Důvěryhodné mimo graf sledování',
    );
    return '$_temp0';
  }

  @override
  String get networkPositiveConnections => 'Kladná spojení';

  @override
  String networkContextFirstSeen(Object date) {
    return 'První pozorování na tomto zařízení: $date';
  }

  @override
  String get networkContextFirstSeenUnknown =>
      'První pozorování na tomto zařízení: neznámé';

  @override
  String get networkDirectReports => 'Přímá hlášení';

  @override
  String get networkReportsNotEndorsements =>
      'Hlášení a jejich důkazy, nezávisle na kurátorovaných seznamech';

  @override
  String get networkNoTrustedReports =>
      'Nebyla pozorována žádná důvěryhodná přímá hlášení';

  @override
  String networkReportVotes(Object agree, Object disagree) {
    return '$agree souhlasí · $disagree nesouhlasí';
  }

  @override
  String get networkListEndorsements => 'Doporučení kurátorů';

  @override
  String get networkEndorsementsSeparate =>
      'Zápis v seznamu je kurátorství, nikoli další nezávislé hlášení';

  @override
  String get networkNoListEndorsements =>
      'Nebyly pozorovány žádné zápisy v kurátorovaných seznamech';

  @override
  String get networkListSubscribed => 'sledovaný seznam';

  @override
  String get networkListObserved => 'pozorovaný seznam';

  @override
  String get networkLocalListRules => 'Místní pravidla seznamů';

  @override
  String get networkListException => 'Vyloučit tento účet z účinků seznamů';

  @override
  String get networkListExceptionExplainer =>
      'Hlášení a zápisy zůstávají viditelné jako důkazy; zastaví se jen jejich místní účinky na zobrazení.';

  @override
  String get reportDetailTitle => 'Hlášení a důkazy';

  @override
  String reportDetailVotes(Object agree, Object disagree) {
    return '$agree souhlasí · $disagree nesouhlasí';
  }

  @override
  String get reportAgree => 'Souhlasím';

  @override
  String get reportDisagree => 'Nesouhlasím';

  @override
  String get reportProposeToList => 'Navrhnout do seznamu';

  @override
  String get reportAddEvidence => 'Přidat důkaz';

  @override
  String get reportRespond => 'Odpovědět jako hlášený účet';

  @override
  String get reportResponseTitle => 'Veřejná odpověď hlášeného účtu';

  @override
  String get reportResponseHint => 'Vysvětlete svoji odpověď na toto hlášení';

  @override
  String get reportEvidenceTitle => 'Důkazy';

  @override
  String get reportEvidenceEmpty =>
      'S tímto hlášením nejsou spojeny žádné uložené důkazní příspěvky.';

  @override
  String get reportResponsesTitle => 'Odpovědi hlášeného účtu';

  @override
  String get reportResponsesEmpty =>
      'Nebyly pozorovány žádné odpovědi hlášeného účtu.';

  @override
  String get reportListCitations => 'Odkazy z kurátorovaných seznamů';

  @override
  String get reportListCitationsEmpty =>
      'Žádný aktuální kurátorovaný seznam na toto hlášení neodkazuje.';

  @override
  String get reportListProposals => 'Návrhy do seznamů';

  @override
  String get labelChangeResponse => 'Změnit mou reakci';

  @override
  String get labelDefinitionTitle => 'Definice vlastního označení';

  @override
  String get labelDefinitionExplainer =>
      'Popište chování a doporučte místní reakci. Hlášení nadále používají obvyklé podepsané označení a důkazy.';

  @override
  String get labelValueLabel => 'Hodnota v protokolu';

  @override
  String get labelValueHint => 'vatnik';

  @override
  String get labelDisplayNameLabel => 'Zobrazený název';

  @override
  String get labelDescriptionLabel => 'Přesný význam';

  @override
  String get labelDescriptionHint =>
      'Popište pozorovatelné chování, ne národnost nebo nesouhlas';

  @override
  String get labelEvidenceGuidanceLabel => 'Pokyny pro důkazy';

  @override
  String get labelEvidenceGuidanceHint => 'Co má hlásitel prokázat?';

  @override
  String get labelTargetsLabel => 'Platné cíle';

  @override
  String labelTargetName(String target) {
    String _temp0 = intl.Intl.selectLogic(target, {
      'person': 'Účet',
      'post': 'Příspěvek',
      'media': 'Médium',
      'object': 'Odkazovaný objekt',
      'other': '$target',
    });
    return '$_temp0';
  }

  @override
  String get labelRecommendedEffect => 'Doporučená reakce';

  @override
  String get labelTagScopesLabel => 'Rozsah štítků';

  @override
  String get labelTagScopesHint => 'politika, zprávy (prázdné znamená všude)';

  @override
  String get labelEffectPreviewTitle => 'Náhled účinku';

  @override
  String get labelRecommendationWarning =>
      'Toto je doporučení, nikoli příkaz. Čtenáři si ponechávají vlastní nastavení, prahy důvěry a přepsání. Označení nemůže blokovat úložiště ani mazat obsah.';

  @override
  String get labelEffectBadge => 'Pouze odznak';

  @override
  String get labelEffectBlur => 'Rozmazat';

  @override
  String get labelEffectCollapse => 'Sbalit';

  @override
  String get labelEffectHide => 'Skrýt odpovídající obsah';

  @override
  String get labelEffectHideAuthor => 'Skrýt příspěvky autora';

  @override
  String get labelEffectHideAuthorTag => 'Skrýt autora ve vybraných štítcích';

  @override
  String get labelEffectDetach => 'Odebrat z vybraných kanálů štítků';

  @override
  String get labelEffectEverywhere => 'všechny kanály';

  @override
  String get labelPreviewBadge =>
      'Označení se zobrazí pouze jako důkaz; nic se neskryje ani nerozmaže.';

  @override
  String labelPreviewBlur(Object scope) {
    return 'Odpovídající obsah se rozmaže až do odhalení. Rozsah: $scope.';
  }

  @override
  String labelPreviewCollapse(Object scope) {
    return 'Odpovídající řádky zůstanou na místě za ovladačem odhalení. Rozsah: $scope.';
  }

  @override
  String labelPreviewHide(Object scope) {
    return 'Odpovídající obsah zmizí z běžných kanálů, ale zůstane přímo dostupný a zaznamenaný. Rozsah: $scope.';
  }

  @override
  String labelPreviewHideAuthor(Object scope) {
    return 'Příspěvky hlášeného účtu zmizí z běžných kanálů; profil a vlákno hlášení zůstanou dostupné. Rozsah: $scope.';
  }

  @override
  String labelPreviewHideAuthorTag(Object scope) {
    return 'Příspěvky hlášeného účtu zmizí pouze z vybraných kanálů štítků: $scope.';
  }

  @override
  String labelPreviewDetach(Object scope) {
    return 'Odpovídající obsah zmizí pouze z vybraných kanálů štítků: $scope.';
  }

  @override
  String labelResponseTitle(Object value) {
    return 'Moje reakce na $value';
  }

  @override
  String get labelResponseExplainer =>
      'Vaše přepsání má vždy přednost před doporučením autora označení nebo kurátora. Hlášení a důkazy se nemění.';

  @override
  String get labelEditDefinition => 'Upravit definici';

  @override
  String get labelMyResponse => 'Moje reakce';

  @override
  String get labelUseRecommendation => 'Použít doporučení';

  @override
  String get labelResponseDefaultPreview =>
      'Použije se jedno jednoznačné důvěryhodné doporučení. Neznámá nebo konfliktní doporučení zůstanou pouze odznakem.';

  @override
  String get labelResponsesSettingsTitle => 'Reakce na vlastní označení';

  @override
  String get labelResponsesSettingsSubtitle =>
      'Prohlédněte si definice, přijměte doporučení nebo zvolte vlastní vratný účinek.';

  @override
  String get labelResponsesEmpty =>
      'Zatím nebyla pozorována žádná vlastní označení.';

  @override
  String get curatedListsTitle => 'Kurátorované seznamy moderace';

  @override
  String get curatedListsSettingsSubtitle =>
      'Odpovědné kurátorství nad stejnými veřejnými hlášeními a důkazy';

  @override
  String get curatedListsEmpty =>
      'Nebyly pozorovány žádné kurátorované seznamy';

  @override
  String get curatedListsEmptyExplainer =>
      'Vytvořte seznam pro posuzování hlášení účtů. Ostatní mohou navrhovat zápisy, vytvořit odvětvění a zvolit vlastní místní reakci.';

  @override
  String curatedListEntriesCount(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count hlášení v seznamu',
      many: '$count hlášení v seznamu',
      few: '$count hlášení v seznamu',
      one: '$count hlášení v seznamu',
    );
    return '$_temp0';
  }

  @override
  String curatedListSubscription(Object policy) {
    return 'Místní pravidlo: $policy';
  }

  @override
  String get listCreateTitle => 'Vytvořit kurátorovaný seznam';

  @override
  String get listEditTitle => 'Upravit kurátorovaný seznam';

  @override
  String get listForkTitle => 'Odvětvit kurátorovaný seznam';

  @override
  String get listNameLabel => 'Název seznamu';

  @override
  String get listScopeLabel => 'Deklarovaný rozsah';

  @override
  String get listScopeHint =>
      'Například: doložená koordinovaná spamová kampaň, ne neoblíbené názory';

  @override
  String get listPolicyLabel => 'Pravidla posuzování';

  @override
  String get listPolicyHint =>
      'Jaké důkazy jsou vyžadovány pro zařazení a odebrání?';

  @override
  String get listLocalAuthorityExplainer =>
      'Seznam je podepsaný redakční pohled. Odběratelé si místně volí poznámku, sbalení, skrytí nebo pouze důkazy; nikdo nezískává právo mazat obsah v celé síti.';

  @override
  String get listPickerTitle => 'Navrhnout hlášení do seznamů';

  @override
  String get listPickerEmpty =>
      'Zatím nejsou dostupné žádné seznamy. Nejprve vytvořte nebo načtěte kurátorovaný seznam.';

  @override
  String get curatedListDetailTitle => 'Kurátorovaný seznam';

  @override
  String get curatedListForkedFrom => 'Odvětvěno od';

  @override
  String get curatedListLocalPolicy => 'Moje pravidlo pro tento seznam';

  @override
  String get curatedListLocalPolicyExplainer =>
      'Osobní rozhodnutí a výjimky účtů mají přednost před účinky seznamů.';

  @override
  String get listPolicyOff => 'Nesledováno';

  @override
  String get listPolicyEvidence => 'Pouze důkazy';

  @override
  String get listPolicyAnnotate => 'Poznámka';

  @override
  String get listPolicyCollapse => 'Sbalit';

  @override
  String get listPolicyHide => 'Skrýt';

  @override
  String get listAddAccount => 'Nahlásit a navrhnout účet';

  @override
  String get listAddAccountTitle => 'Účet k nahlášení';

  @override
  String get listAddAccountHint => 'Vložte npub nebo hex veřejný klíč';

  @override
  String get listForkAction => 'Odvětvit';

  @override
  String get listEditAction => 'Upravit';

  @override
  String get curatedListEntriesEmpty =>
      'Žádné přijaté zápisy. Hlášení mohou nadále existovat samostatně a lze je navrhnout níže.';

  @override
  String get curatedListOpenReport => 'Otevřít hlášení';

  @override
  String get curatedListProposeRemoval => 'Navrhnout odebrání';

  @override
  String curatedListPendingProposals(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count čekajících návrhů',
      many: '$count čekajícího návrhu',
      few: '$count čekající návrhy',
      one: '$count čekající návrh',
    );
    return '$_temp0';
  }

  @override
  String get curatedListNoPending => 'Žádné čekající návrhy.';

  @override
  String get curatedListAccept => 'Přijmout';

  @override
  String get curatedListReject => 'Odmítnout';

  @override
  String get curatedListDecisions => 'Rozhodnutí';

  @override
  String get curatedListAccepted => 'Přijato';

  @override
  String get curatedListRejected => 'Odmítnuto; hlášení zůstává nezávislé';

  @override
  String get curatedListRevisionHistory => 'Historie revizí';

  @override
  String curatedListRevisionDiff(Object added, Object removed) {
    return '+$added / -$removed zápisů';
  }

  @override
  String get curatedListMetadataOnly =>
      'Revize pouze metadat; členství zápisů se nezměnilo.';

  @override
  String get moderationProposeLists =>
      'Také navrhnout do kurátorovaných seznamů';

  @override
  String moderationProposeListsSelected(num count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: 'Po nahlášení navrhnout do $count seznamů',
      many: 'Po nahlášení navrhnout do $count seznamu',
      few: 'Po nahlášení navrhnout do $count seznamů',
      one: 'Po nahlášení navrhnout do $count seznamu',
    );
    return '$_temp0';
  }

  @override
  String get moderationProposeListsExplainer =>
      'Hlášení je veřejné v každém případě. Přijetí do seznamu je samostatné rozhodnutí kurátora.';

  @override
  String moderationReportProposalFailed(Object error) {
    return 'Hlášení bylo publikováno, ale návrh do seznamu selhal: $error';
  }

  @override
  String get postCollapsedByPolicy =>
      'Sbaleno vaším nastavením moderace. Příspěvek je stále uložen a lze jej odhalit.';

  @override
  String get profileActivityAll => 'Všechna aktivita';

  @override
  String profileActivityFilterTooltip(Object label) {
    return 'Zobrazit pouze $label';
  }

  @override
  String get profileNoMutuals =>
      'Na tomto zařízení nejsou uložena žádná vzájemná spojení.';

  @override
  String get profileNoPosts =>
      'Na tomto zařízení nejsou uloženy žádné novější příspěvky.';

  @override
  String get sharingTitle => 'Sdílení a dostupnost';

  @override
  String get sharingSettingsSubtitle =>
      'Retence, úložiště, síťové limity a dostupnost';

  @override
  String get sharingOverviewIntro =>
      'Poskytujte ostatním události a média z mezipaměti podle svých pravidel pro úložiště a přenos dat. Tím se nemění, kdo může číst vaše posty, ani se nezveřejňuje vaše soukromé nastavení.';

  @override
  String get sharingTabOverview => 'Přehled';

  @override
  String get sharingTabStorage => 'Úložiště';

  @override
  String get sharingTabNetwork => 'Síť';

  @override
  String get sharingStorageTitle => 'Retence a úložiště';

  @override
  String get sharingStorageIntro =>
      'Nastavte stáří příspěvků v mezipaměti a společnou velikost obsahu událostí a odstranitelných médií. Vlastní a chráněný obsah se neodstraňuje.';

  @override
  String get sharingStorageTotalLimit =>
      'Celkový limit odstranitelné mezipaměti';

  @override
  String get sharingStorageOverrides => 'Výjimky pro osoby a značky';

  @override
  String get sharingNoLimit => 'Bez limitu';

  @override
  String sharingRetentionDays(int count) {
    String _temp0 = intl.Intl.pluralLogic(
      count,
      locale: localeName,
      other: '$count dnů',
      many: '$count dnů',
      few: '$count dny',
      one: '$count den',
    );
    return '$_temp0';
  }

  @override
  String get sharingStorageAgeHelp =>
      'Uchovávat příspěvky pouze do tohoto stáří. Pro přibližně čtyři měsíce zadejte 120 dnů. Prázdné pole znamená bez věkového limitu; početní limity platí dál.';

  @override
  String get sharingStorageTotalField =>
      'Celková odstranitelná mezipaměť (MiB)';

  @override
  String get sharingStorageTotalHelp =>
      'Společná velikost obsahu podepsaných událostí a odstranitelných médií v MiB. Prázdné znamená bez limitu. Vlastní a chráněný obsah, indexy a režie databáze se nepočítají; jde o logický rozpočet mezipaměti, nikoli pevný limit fyzického místa na disku.';

  @override
  String get sharingBandwidthTitle => 'Šířka pásma sdílení';

  @override
  String get sharingUploadRateHint =>
      'Prázdné = automaticky. Omezuje odesílání partnerům; níže stále platí celkový denní limit provozu.';

  @override
  String get sharingUploadRateKb => 'Limit odesílání (KiB/s)';

  @override
  String get sharingUploadRateInvalid =>
      'Zadejte nezáporné celé číslo nebo pole ponechte prázdné.';

  @override
  String get sharingSaveBandwidth => 'Uložit rychlost';

  @override
  String get sharingResetDefaults => 'Obnovit výchozí sdílení';

  @override
  String get sharingResetConfirmation =>
      'Nahradit pravidla sdílení a rychlost odesílání výchozími hodnotami? Retence, úložiště, denní provoz a nastavení měřených sítí zůstanou beze změny.';

  @override
  String get sharingResetDone => 'Výchozí nastavení sdílení bylo obnoveno.';

  @override
  String get sharingTabRules => 'Pravidla';

  @override
  String get sharingTabContent => 'Obsah';

  @override
  String get sharingTabActivity => 'Aktivita';

  @override
  String get sharingTabDevices => 'Zařízení';

  @override
  String get sharingRefresh => 'Obnovit stav sdílení';

  @override
  String get sharingRetry => 'Zkusit znovu';

  @override
  String sharingError(String error) {
    return 'Data sdílení se nepodařilo načíst: $error';
  }

  @override
  String get sharingServing => 'Poskytování aktivní';

  @override
  String get sharingPaused => 'Poskytování pozastaveno';

  @override
  String sharingPosture(String posture) {
    return 'Režim zařízení: $posture';
  }

  @override
  String sharingRelayCount(int connected, int known) {
    return 'Relé: $connected připojená / $known známá';
  }

  @override
  String sharingDailyUsage(String used, String cap) {
    return 'Dnešní spotřeba: $used / $cap';
  }

  @override
  String sharingQueueUsage(int active, int capacity) {
    return 'Aktivní přenosy: $active / $capacity';
  }

  @override
  String get sharingPlaneEvents => 'Události';

  @override
  String get sharingPlaneMedia => 'Média';

  @override
  String get sharingPlaneSync => 'Synchronizace';

  @override
  String get sharingPlaneMirror => 'Veřejná zrcadla';

  @override
  String get sharingPlaneAll => 'Události + média';

  @override
  String sharingMirrorCounts(int pending, int uploaded, int failed) {
    return '$pending čeká · $uploaded nahráno · $failed selhalo';
  }

  @override
  String sharingActiveCount(int count) {
    return '$count aktivních';
  }

  @override
  String sharingLastSuccess(String time) {
    return 'poslední úspěch $time';
  }

  @override
  String get sharingNever => 'nikdy';

  @override
  String get sharingCoverageTitle => 'Pokrytí archivu';

  @override
  String sharingCoverageDiscovered(int count) {
    return '$count ověřených událostí (lokálně objevený archiv)';
  }

  @override
  String sharingCoverageCheckpoint(int held, int target) {
    return '$held / $target událostí z kontrolního bodu';
  }

  @override
  String sharingMediaHeld(int held, int referenced, String bytes) {
    return 'Média: $held / $referenced ověřených objektů · $bytes';
  }

  @override
  String sharingMediaPinned(int count) {
    return '$count připnutých mediálních objektů';
  }

  @override
  String get sharingStateServing => 'poskytuje se';

  @override
  String get sharingStateDegraded => 'omezeno';

  @override
  String get sharingStatePaused => 'pozastaveno';

  @override
  String get sharingStateStarting => 'spouští se';

  @override
  String get sharingStateOff => 'vypnuto';

  @override
  String get sharingStateActive => 'aktivní';

  @override
  String get sharingStateMirrored => 'zrcadleno';

  @override
  String get sharingStateUnknown => 'neznámý';

  @override
  String get sharingClassDiscovery => 'Objevování';

  @override
  String get sharingClassEvents => 'Bajty událostí';

  @override
  String get sharingClassMedia => 'Bajty médií';

  @override
  String get sharingRulesIntro =>
      'Pravidla se vyhodnocují shora dolů. Vyhraje první shoda zdroje a publika. Limity zařízení a úspory dat platí vždy.';

  @override
  String get sharingSimple => 'Jednoduché';

  @override
  String get sharingAdvanced => 'Pokročilé';

  @override
  String get sharingPresets => 'Bezpečné výchozí volby';

  @override
  String get sharingPresetPersonal => 'Osobní archiv + rodinná zařízení';

  @override
  String get sharingPresetKnown => 'Pouze známí partneři';

  @override
  String get sharingPresetDiscovery => 'Pouze objevování';

  @override
  String get sharingPolicyEnabled => 'Povolit pravidla sdílení';

  @override
  String get sharingGlobalLimits => 'Globální limity poskytování';

  @override
  String get sharingMaxConcurrent => 'Maximum souběžných přenosů';

  @override
  String get sharingPerPeerConcurrent => 'Maximum na žadatele';

  @override
  String get sharingUploadRate => 'Odesílání MiB/s (0 = automaticky)';

  @override
  String get sharingAddRule => 'Přidat pravidlo';

  @override
  String get sharingEditRule => 'Upravit pravidlo';

  @override
  String get sharingDeleteRule => 'Smazat pravidlo';

  @override
  String get sharingMoveUp => 'Přesunout pravidlo výš';

  @override
  String get sharingMoveDown => 'Přesunout pravidlo níž';

  @override
  String get sharingSavePolicy => 'Uložit pravidla';

  @override
  String get sharingSaving => 'Ukládání…';

  @override
  String get sharingPolicySaved => 'Pravidla sdílení byla uložena.';

  @override
  String sharingPolicySaveFailed(String error) {
    return 'Pravidla se nepodařilo uložit: $error';
  }

  @override
  String get sharingNoRules =>
      'Žádná pravidla. Dokud nepřidáte pravidlo nebo předvolbu, nebudou poskytovány žádné bajty obsahu.';

  @override
  String get sharingSimulator => 'Simulátor pravidel';

  @override
  String get sharingSimulate => 'Simulovat';

  @override
  String get sharingSimulationResult => 'Výsledné rozhodnutí';

  @override
  String get sharingRequester => 'Pubkey žadatele';

  @override
  String get sharingRequestClass => 'Třída požadavku';

  @override
  String get sharingResourceAuthor => 'Autor zdroje (volitelné)';

  @override
  String get sharingResourceTag => 'Značka zdroje (volitelné)';

  @override
  String get sharingResourceBytes => 'Bajty objektu / požadavku (volitelné)';

  @override
  String sharingDecisionReason(String reason) {
    return 'Důvod: $reason';
  }

  @override
  String get sharingNoMatchedRule =>
      'Žádné pravidlo neodpovídá; bajty obsahu jsou odepřeny.';

  @override
  String sharingDecisionAllowance(int items, String bytes) {
    return 'Příděl: $items položek, $bytes';
  }

  @override
  String sharingDiscoverAllowed(bool allowed) {
    return 'Objevování povoleno: $allowed';
  }

  @override
  String get sharingRuleId => 'ID pravidla';

  @override
  String get sharingResourceScope => 'Rozsah zdroje';

  @override
  String get sharingResourceValue => 'Hodnota zdroje';

  @override
  String get sharingResourcePlane => 'Vrstva zdroje';

  @override
  String get sharingMaxAgeDays => 'Maximální stáří ve dnech (volitelné)';

  @override
  String get sharingMaxObjectMb => 'Maximální velikost objektu MiB (volitelné)';

  @override
  String get sharingAudienceKind => 'Publikum';

  @override
  String get sharingAudienceValue => 'ID publika';

  @override
  String get sharingAudiencePeople => 'Pubkeye oddělené čárkami';

  @override
  String get sharingTrustedTag => 'Značka důvěryhodného tématu';

  @override
  String get sharingTrustThreshold => 'Minimální důvěra v procentech (1–100)';

  @override
  String get sharingDiscover => 'Povolit objevování / odpovědi Have';

  @override
  String get sharingServe => 'Poskytovat bajty obsahu';

  @override
  String get sharingMirror => 'Zrcadlit odpovídající veřejná média';

  @override
  String get sharingMirrorWarning =>
      'Veřejné zrcadlo není omezeno publikem pravidla. Publikum platí pouze pro přímé poskytování partnerům.';

  @override
  String get sharingKeep => 'Uchovat tento rozsah neomezeně';

  @override
  String get sharingSubscribe => 'Stahovat nový obsah v tomto rozsahu';

  @override
  String sharingCollectionFailed(String error) {
    return 'Pravidlo bylo upraveno, ale nastavení retence/odběru selhalo: $error';
  }

  @override
  String get sharingLimits => 'Příděl v časovém okně';

  @override
  String get sharingLimitItems => 'Položek za okno (volitelné)';

  @override
  String get sharingLimitBytesMb => 'MiB za okno (volitelné)';

  @override
  String get sharingLimitWindowHours => 'Délka okna v hodinách';

  @override
  String get sharingPerRequester => 'Příděl pro každého žadatele/rodinu';

  @override
  String get sharingPoolItems => 'Položky sdíleného fondu (volitelné)';

  @override
  String get sharingPoolBytesMb => 'MiB sdíleného fondu (volitelné)';

  @override
  String get sharingPoolWindowHours => 'Okno sdíleného fondu v hodinách';

  @override
  String sharingInvalidForm(String error) {
    return 'Zkontrolujte nastavení pravidla: $error';
  }

  @override
  String get sharingCancel => 'Zrušit';

  @override
  String get sharingApply => 'Použít';

  @override
  String get sharingContentIntro =>
      'Uloženo, sdíleno, seedováno, aktivně poskytováno a zrcadleno jsou různé stavy. Chybějící média zahrnují reference bez bajtů nebo s poškozenými bajty.';

  @override
  String get sharingContentTag => 'Filtrovat podle značky (volitelné)';

  @override
  String get sharingFilter => 'Stav obsahu';

  @override
  String get sharingFilterAll => 'Všechny obsah';

  @override
  String get sharingFilterMissing => 'Chybějící bajty';

  @override
  String get sharingFilterNotShareable => 'Nesdíleno';

  @override
  String get sharingFilterSeeding => 'Seedováno';

  @override
  String get sharingFilterActive => 'Aktivně poskytováno';

  @override
  String get sharingFilterMirrorFailed => 'Zrcadlení selhalo';

  @override
  String get sharingFilterProtected => 'Chráněno / speciální';

  @override
  String get sharingContentApplyFilter => 'Použít filtry';

  @override
  String get sharingContentEmpty => 'Žádný obsah neodpovídá tomuto zobrazení.';

  @override
  String get sharingRetained => 'uloženo';

  @override
  String get sharingNotRetained => 'neuloženo';

  @override
  String get sharingShareable => 'sdíleno';

  @override
  String get sharingNotShareable => 'nesdíleno';

  @override
  String get sharingSeeding => 'seedováno';

  @override
  String get sharingProtected => 'chráněno / speciální';

  @override
  String get sharingMedia => 'Médium';

  @override
  String get sharingEvent => 'Událost';

  @override
  String sharingBytesServed(String bytes) {
    return 'poskytnuto $bytes';
  }

  @override
  String sharingLastServed(String time) {
    return 'naposledy poskytnuto $time';
  }

  @override
  String sharingMirrorState(String state) {
    return 'zrcadlo: $state';
  }

  @override
  String get sharingActivityIntro =>
      'Pouze lokální pozorování. Historie žadatelů ani přenosy se nepublikují.';

  @override
  String get sharingDirectionAll => 'Oba směry';

  @override
  String get sharingDirectionOut => 'Poskytnuto ostatním';

  @override
  String get sharingDirectionIn => 'Staženo od ostatních';

  @override
  String get sharingActivityEmpty => 'Zatím žádné pozorované přenosy.';

  @override
  String sharingActivityRule(String rule) {
    return 'pravidlo: $rule';
  }

  @override
  String sharingActivityItems(int count) {
    return '$count položek';
  }

  @override
  String get sharingDevicesIntro =>
      'Dostupnostní zařízení používají nezávislé klíče zapsané vaší sociální identitou. Přítomnost je důkaz, nikoli záruka služby.';

  @override
  String get sharingAddDevice => 'Přidat dostupnostní zařízení';

  @override
  String get sharingDevicePairingIntro =>
      'Spusťte na hyfaed příkaz pro důkaz a vložte sem jeho JSON. První spuštění vytvoří ./hyfaed-data a zeptá se na nové heslo zařízení. Aplikace podepíše seznam zařízení sociálním klíčem; hlavní obnovovací fráze není potřeba.';

  @override
  String get sharingDeviceId => 'Název zařízení';

  @override
  String get sharingDeviceProofCommand => '1. Spusťte na hyfaed';

  @override
  String get sharingDeviceProofPaste => '2. Vložte JSON důkazu zařízení';

  @override
  String get sharingEnrollDevice => 'Podepsat a zaregistrovat';

  @override
  String sharingDeviceActionFailed(String error) {
    return 'Aktualizace zařízení se nezdařila: $error';
  }

  @override
  String get sharingRevokeDevice => 'Odvolat zařízení';

  @override
  String sharingRevokeConfirmation(String device) {
    return 'Odvolat zařízení $device? Přestane poskytovat služby pro tuto rodinu. Zkopírujte nový seznam na všechny zbývající uzly.';
  }

  @override
  String get sharingRosterHandoff => 'Aktualizovat seznam na hyfaed';

  @override
  String get sharingRosterInstructions =>
      'Podepsaný seznam je publikován. V konfiguraci každého hyfaed nahraďte availability.roster tímto kompletním JSON objektem a restartujte démona.';

  @override
  String get sharingRosterCopy => 'Kopírovat JSON seznamu';

  @override
  String get sharingRosterCopied => 'JSON seznamu zkopírován.';

  @override
  String get sharingRosterCopyFailed =>
      'JSON seznamu se nepodařilo zkopírovat.';

  @override
  String get sharingNoDevices => 'Žádná dostupnostní zařízení nejsou zapsaná.';

  @override
  String sharingRosterVersion(int version) {
    return 'Verze seznamu: $version';
  }

  @override
  String get sharingDeviceRevoked => 'odvoláno';

  @override
  String sharingDeviceCapabilities(String capabilities) {
    return 'Schopnosti: $capabilities';
  }

  @override
  String sharingDevicePresence(String time) {
    return 'Přítomnost: $time';
  }

  @override
  String sharingDeviceLastSuccess(String time) {
    return 'Poslední úspěšný přenos: $time';
  }

  @override
  String get sharingEventId => 'ID události (volitelné)';

  @override
  String get sharingMediaId => 'SHA-256 média (volitelné)';
}
