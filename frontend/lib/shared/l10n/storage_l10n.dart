import 'package:intl/intl.dart';

import '../../l10n/generated/app_localizations.dart';

/// Storage copy lives in ARB as the catalog of record. These extension members
/// keep this change source-compatible before the normal gen-l10n pass; a
/// generated instance member with the same name automatically takes precedence.
extension StorageL10n on AppLocalizations {
  bool get _storageCzech => localeName.toLowerCase().startsWith('cs');
  String _s(String en, String cs) => _storageCzech ? cs : en;

  String get commonClose => _s('Close', 'Zavřít');
  String get storageMeasurementUnavailable =>
      _s('Not measured on this platform', 'Na této platformě není změřeno');
  String storageMeasurementPartial(String value, int missing) => _storageCzech
      ? '$value (částečně; $missing souborů nelze změřit)'
      : '$value (partial; $missing files cannot be measured)';
  String get storagePurgePreviewTitle =>
      _s('Preview local cleanup', 'Náhled místního vyčištění');
  String get storagePurgeLocalOnly => _s(
    'Removes only eligible local cache in the active account. It does not unfollow, unsubscribe, block, unalias, delete public events, or change relays.',
    'Odstraní jen způsobilou místní mezipaměť aktivního účtu. Nezruší sledování ani odběry, neblokuje, neoddělí štítky, nemaže veřejné události a nemění relé.',
  );
  String get storageIncludeSharedMedia =>
      _s('Include shared media', 'Zahrnout sdílená média');
  String get storageIncludeSharedMediaHint => _s(
    'Shared payloads referenced by more than one object are excluded unless deliberately selected.',
    'Sdílená data odkazovaná více než jedním objektem zůstanou vyjmuta, dokud je výslovně nevyberete.',
  );
  String get storageDeletePinnedMedia =>
      _s('Delete selected pinned media', 'Smazat vybraná připnutá média');
  String get storageDeletePinnedMediaHint => _s(
    'This targeted action deletes media even though its pin protects it from automatic eviction and broad cleanup.',
    'Tato cílená akce smaže média i přesto, že je připnutí chrání před automatickým vyřazením a hromadným čištěním.',
  );
  String get storagePreviewLoading =>
      _s('Preparing an exact preview…', 'Připravuje se přesný náhled…');
  String storageActionFailed(String error) =>
      _s('Storage action failed: $error', 'Akce úložiště selhala: $error');
  String storagePurgePart(String scope, String part) => _s(
    'Scope: $scope; selected part: $part',
    'Rozsah: $scope; vybraná část: $part',
  );
  String storageUniqueObjects(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: 'Vybrán $count jedinečný objekt',
          few: 'Vybrány $count jedinečné objekty',
          many: 'Vybráno $count jedinečných objektů',
          other: 'Vybráno $count jedinečných objektů',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count unique object selected',
          other: '$count unique objects selected',
          locale: 'en',
        );
  String storageLogicalBytes(String value) =>
      _s('Logical content: $value', 'Logický obsah: $value');
  String storageUniqueMedia(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: 'Vybrána $count mediální položka',
          few: 'Vybrány $count mediální položky',
          many: 'Vybráno $count mediálních položek',
          other: 'Vybráno $count mediálních položek',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count unique media item selected',
          other: '$count unique media items selected',
          locale: 'en',
        );
  String storageMediaLogicalBytes(String value) =>
      _s('Media payload size: $value', 'Velikost mediálních dat: $value');
  String storageMultiTagEffects(int count) => _storageCzech
      ? Intl.plural(
          count,
          one:
              '$count objekt má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytuje.',
          few:
              '$count objekty mají více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
          many:
              '$count objektů má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
          other:
              '$count objektů má více štítků. Odstranění ovlivní všechna místní zobrazení štítků, ve kterých se vyskytují.',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one:
              '$count object carries multiple tags. Removing it affects every local tag view that contains it.',
          other:
              '$count objects carry multiple tags. Removing them affects every local tag view that contains them.',
          locale: 'en',
        );
  String storageSharedEffects(int count, String bytes) => _storageCzech
      ? Intl.plural(
          count,
          one:
              '$count sdílená mediální položka ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
          few:
              '$count sdílené mediální položky ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
          many:
              '$count sdílených mediálních položek ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
          other:
              '$count sdílených mediálních položek ($bytes). Sdílené objekty se počítají jednou a chráněné odkazy zůstávají zachovány.',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one:
              '$count shared media item ($bytes). Shared objects are counted once and protected references remain intact.',
          other:
              '$count shared media items ($bytes). Shared objects are counted once and protected references remain intact.',
          locale: 'en',
        );
  String storageLikelyRefetch(int count) => _storageCzech
      ? Intl.plural(
          count,
          one:
              '$count vybraná položka souvisí s aktivními zájmy a pravděpodobně se znovu stáhne. Pokud ji nechcete zpět, zkontrolujte odběry.',
          few:
              '$count vybrané položky souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
          many:
              '$count vybraných položek souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
          other:
              '$count vybraných položek souvisí s aktivními zájmy a pravděpodobně se znovu stáhnou. Pokud je nechcete zpět, zkontrolujte odběry.',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one:
              '$count selected item is linked to active interests and is likely to be fetched again. Check subscriptions if you do not want it back.',
          other:
              '$count selected items are linked to active interests and are likely to be fetched again. Check subscriptions if you do not want them back.',
          locale: 'en',
        );
  String get storageManageSubscriptions =>
      _s('Manage tag subscriptions', 'Spravovat odběry štítků');
  String get storageProtectedExclusions =>
      _s('Protected exclusions', 'Chráněná vyjmutí');
  String storageExclusionRow(String kind, String reason, int count) =>
      _s('$kind: $reason: $count excluded', '$kind: $reason: vyjmuto $count');
  String get storageRefetchNotGuaranteed => _s(
    'Subscriptions, backfill, or media precache may repopulate eligible data. Rediscovery and recovery of complete old history are not guaranteed.',
    'Odběry, doplňování historie nebo přednačítání médií mohou způsobilá data znovu stáhnout. Opětovné objevení ani úplná stará historie nejsou zaručeny.',
  );
  String get storageNothingEligible => _s(
    'Nothing is eligible under this selection. Protected and shared content remains unchanged.',
    'V tomto výběru nic nelze odstranit. Chráněný a sdílený obsah zůstane beze změny.',
  );
  String get storagePurging =>
      _s('Removing local cache…', 'Odstraňuje se místní mezipaměť…');
  String get storageConfirmPurge =>
      _s('Remove local cache', 'Odstranit místní mezipaměť');
  String get storagePartialResult =>
      _s('Completed with partial failures', 'Dokončeno s částečnými chybami');
  String get storageCompleteResult =>
      _s('Local cleanup completed', 'Místní vyčištění dokončeno');
  String storageLogicalRemoved(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: 'Odstraněn $count logický objekt',
          few: 'Odstraněny $count logické objekty',
          many: 'Odstraněno $count logických objektů',
          other: 'Odstraněno $count logických objektů',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count logical object removed',
          other: '$count logical objects removed',
          locale: 'en',
        );
  String storageMediaRemoved(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: 'Odstraněna $count jedinečná mediální položka',
          few: 'Odstraněny $count jedinečné mediální položky',
          many: 'Odstraněno $count jedinečných mediálních položek',
          other: 'Odstraněno $count jedinečných mediálních položek',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count unique media item removed',
          other: '$count unique media items removed',
          locale: 'en',
        );
  String storageLogicalBytesRemoved(String value) =>
      _s('Logical payload removed: $value', 'Odstraněno logických dat: $value');
  String storageReusablePages(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: '$count stránka databáze je znovu použitelná',
          few: '$count stránky databáze jsou znovu použitelné',
          many: '$count stránek databáze je znovu použitelných',
          other: '$count stránek databáze je znovu použitelných',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count database page became reusable',
          other: '$count database pages became reusable',
          locale: 'en',
        );
  String storageActualDiskReduction(String value) => _s(
    'Measured total disk reduction: $value',
    'Změřené celkové uvolnění disku: $value',
  );
  String get storageNoAutomaticCompact => _s(
    'Reusable pages are not physical savings. Purge never compacts automatically.',
    'Znovupoužitelné stránky nejsou fyzická úspora. Čištění nikdy automaticky neprovádí kompakci.',
  );
  String storagePartialError(String scope, String code, String message) =>
      _s('$scope / $code: $message', '$scope / $code: $message');
  String get storageLimitsHelp => _s(
    'Leave a field blank to inherit or leave it unlimited. Zero is an explicit limit. New limits are previewed before cleanup.',
    'Prázdné pole znamená dědění nebo bez omezení. Nula je výslovný limit. Před vyčištěním se zobrazí náhled nových limitů.',
  );
  String get storageInvalidLimit =>
      _s('Use whole, non-negative numbers.', 'Zadejte celá nezáporná čísla.');
  String get storageAgeDays =>
      _s('Maximum authored age (days)', 'Maximální stáří podle autora (dny)');
  String get storageAgeHint => _s(
    'Uses signed/authored time, not last access.',
    'Používá podepsaný čas vytvoření, ne poslední přístup.',
  );
  String get storageUniqueItemLimit =>
      _s('Maximum unique objects', 'Maximum jedinečných objektů');
  String get storageCountHint => _s(
    'Multi-tag objects count once per scope.',
    'Objekty s více štítky se v rozsahu počítají jednou.',
  );
  String get storageMediaLimitMiB =>
      _s('Evictable media cap (MiB)', 'Limit vyřaditelných médií (MiB)');
  String get storageMediaLimitHint => _s(
    'Applies to unpinned media only; pinned files are reported separately.',
    'Platí jen pro nepřipnutá média; připnuté soubory jsou uvedeny zvlášť.',
  );
  String get storageRemoveOverride => _s(
    'Remove this scoped override and inherit defaults',
    'Odebrat přepsání rozsahu a dědit výchozí nastavení',
  );
  String get storageLeastRestrictive => _s(
    'Across explicit person/tag scopes, any admitting explicit scope retains an object. An unspecified scope does not veto another choice.',
    'Mezi výslovnými rozsahy osob a štítků objekt zachová každý výslovný rozsah, který jej připustí. Nespecifikovaný rozsah jinou volbu nepřebíjí.',
  );
  String get storageApplying => _s('Applying limits…', 'Používají se limity…');
  String get storageApplyLimits =>
      _s('Apply limits and clean up', 'Použít limity a vyčistit');
  String get storageReviewChanges => _s('Review changes', 'Zkontrolovat změny');
  String storageCurrentProposed(String current, String proposed) => _s(
    'Current: $current\nProposed: $proposed',
    'Aktuální: $current\nNavrhované: $proposed',
  );
  String storageSelectedUnique(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: 'Pro úvodní čištění je vybrán $count jedinečný objekt',
          few: 'Pro úvodní čištění jsou vybrány $count jedinečné objekty',
          many: 'Pro úvodní čištění je vybráno $count jedinečných objektů',
          other: 'Pro úvodní čištění je vybráno $count jedinečných objektů',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count unique object selected for initial cleanup',
          other: '$count unique objects selected for initial cleanup',
          locale: 'en',
        );
  String storageExcessItems(int count) => _s(
    'Excess unique objects: $count',
    'Jedinečné objekty nad limit: $count',
  );
  String storageMediaCapChange(String current, String proposed) => _s(
    'Evictable media: $current → $proposed',
    'Vyřaditelná média: $current → $proposed',
  );
  String get storageMediaMeasurementUnavailable => _s(
    'Media usage is not currently measurable; no physical savings are inferred.',
    'Využití médií nyní nelze změřit; fyzická úspora se neodvozuje.',
  );
  String storageProtectedNotDeleted(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: '$count chráněná položka vyjmuta',
          few: '$count chráněné položky vyjmuty',
          many: '$count chráněných položek vyjmuto',
          other: '$count chráněných položek vyjmuto',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count protected item excluded',
          other: '$count protected items excluded',
          locale: 'en',
        );
  String storageControllingScope(String scope, String explicit) => _s(
    'Controlling scope: $scope (${explicit == 'true' ? 'explicit' : 'default/global'})',
    'Řídící rozsah: $scope (${explicit == 'true' ? 'výslovný' : 'výchozí/globální'})',
  );
  String get storageInherited => _s('inherited', 'zděděno');
  String storageLimitsSummary(String days, String count, String media) => _s(
    'age $days days, count $count, media $media',
    'stáří $days dnů, počet $count, média $media',
  );
  String get storageLimitsApplied => _s(
    'Limits applied and initial cleanup finished',
    'Limity použity a úvodní vyčištění dokončeno',
  );
  String storageMediaBytesRemoved(String value) =>
      _s('Media payload removed: $value', 'Odstraněna mediální data: $value');
  String get storagePhysicalSavingsNotClaimed => _s(
    'These logical removals do not claim measured physical disk savings.',
    'Tato logická odstranění neprohlašují změřenou fyzickou úsporu disku.',
  );
  String get storageCompactTitle => _s('Compact database', 'Kompakce databáze');
  String get storageCompactWarning => _s(
    'SQLite may temporarily need about the current database size in additional free space plus journal/WAL overhead. Keep the app open; there is no truthful portable percentage or cancellation claim.',
    'SQLite může dočasně potřebovat přibližně velikost aktuální databáze volného místa navíc plus deník/WAL. Nechte aplikaci otevřenou; přenositelné procento průběhu ani zrušení nelze poctivě tvrdit.',
  );
  String get storageCompactRunning => _s(
    'Compaction is running. Leaving this screen does not mean it was cancelled.',
    'Probíhá kompakce. Opuštění obrazovky neznamená její zrušení.',
  );
  String storageCompactState(String state) =>
      _s('Compaction state: $state', 'Stav kompakce: $state');
  String storageWorkingSpace(String value) => _s(
    'Reported additional working-space estimate: $value',
    'Odhad dodatečného pracovního prostoru: $value',
  );
  String storageCompactProgress(String stage, String state) =>
      _s('$stage: $state', '$stage: $state');
  String get storageCompactEqualityWarning => _s(
    'Logical bytes, reusable pages, and measured disk reduction are different quantities.',
    'Logické bajty, znovupoužitelné stránky a změřené uvolnění disku jsou různé veličiny.',
  );
  String get storageCompactStart => _s('Start compaction', 'Spustit kompakci');

  String get storageActiveAccount =>
      _s('Active account only', 'Pouze aktivní účet');
  String get storagePhysicalUsage =>
      _s('Measured physical usage', 'Změřené fyzické využití');
  String get storageLogicalUsage =>
      _s('Unique logical content', 'Jedinečný logický obsah');
  String get storageProtectedUsage => _s(
    'Protected content stays separate from cleanup budgets.',
    'Chráněný obsah zůstává oddělený od limitů čištění.',
  );
  String get storageRefetchableUsage =>
      _s('Refetchable unique objects', 'Znovu získatelné jedinečné objekty');
  String get storageMediaUsage => _s('Retained media', 'Uchovaná média');
  String get storageOverviewIntro => _s(
    'Unique active-account usage. Logical payload, reusable database pages, and measured files are shown separately.',
    'Jedinečné využití aktivního účtu. Logická data, znovupoužitelné stránky databáze a změřené soubory jsou odděleny.',
  );
  String get storageRefreshTooltip =>
      _s('Refresh storage inventory', 'Obnovit inventář úložiště');
  String get storagePeople => _s('People', 'Osoby');
  String get storageTags => _s('Exact tags', 'Přesné štítky');
  String get storageCategories => _s('Categories', 'Kategorie');
  String get storageNonAdditive => _s(
    'Rows overlap and are non-additive. Never sum people, tag, or category rows into physical usage.',
    'Řádky se překrývají a nelze je sčítat. Nikdy nesečítejte osoby, štítky ani kategorie do fyzického využití.',
  );
  String storageObjectsCount(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: '$count jedinečný objekt',
          few: '$count jedinečné objekty',
          many: '$count jedinečných objektů',
          other: '$count jedinečných objektů',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count unique object',
          other: '$count unique objects',
          locale: 'en',
        );
  String storageProtectedCount(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: '$count chráněný',
          few: '$count chráněné',
          many: '$count chráněných',
          other: '$count chráněných',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count protected',
          other: '$count protected',
          locale: 'en',
        );
  String storageMediaCount(int count) => _storageCzech
      ? Intl.plural(
          count,
          one: '$count mediální položka',
          few: '$count mediální položky',
          many: '$count mediálních položek',
          other: '$count mediálních položek',
          locale: 'cs',
        )
      : Intl.plural(
          count,
          one: '$count media item',
          other: '$count media items',
          locale: 'en',
        );
  String get storageEmptyPeople => _s(
    'No authored cached objects to attribute.',
    'Žádné objekty v mezipaměti k přiřazení autorům.',
  );
  String get storageEmptyTags => _s(
    'No exact-tag storage to attribute.',
    'Žádné úložiště k přiřazení přesným štítkům.',
  );
  String get storageEmptyCategories => _s(
    'No cached categories found.',
    'Nebyly nalezeny žádné kategorie v mezipaměti.',
  );
  String get storageGlobalLimits => _s(
    'Global media and age defaults',
    'Globální výchozí limity médií a stáří',
  );
  String get storagePersonDefaultLimits =>
      _s('Default person limits', 'Výchozí limity osob');
  String get storageTagDefaultLimits =>
      _s('Default exact-tag limits', 'Výchozí limity přesných štítků');
  String get storageLimits =>
      _s('Age, count, and media limits', 'Limity stáří, počtu a médií');
  String get storageEditLimits => _s('Edit limits', 'Upravit limity');
  String get storagePurgeDatabase =>
      _s('Clean up database content', 'Vyčistit obsah databáze');
  String get storagePurgeMedia => _s('Clean up media', 'Vyčistit média');
  String get storagePurgeBoth =>
      _s('Clean up database and media', 'Vyčistit databázi a média');
  String get storagePurgeAll => _s(
    'Clean up all refetchable cache',
    'Vyčistit všechnu znovu získatelnou mezipaměť',
  );
  String get storageCachedMediaLink =>
      _s('Open Cached Media', 'Otevřít Média v mezipaměti');
  String get storageCompactLink =>
      _s('Compact database separately', 'Kompakce databáze zvlášť');
  String storagePersonStorageTitle(String person) =>
      _s('Local data: $person', 'Místní data: $person');
  String storageTagStorageTitle(String tag) =>
      _s('Storage for #$tag', 'Úložiště pro #$tag');
  String storageCategoryStorageTitle(String category) =>
      _s('Storage: $category', 'Úložiště: $category');
  String get storageScopeInherited => _s(
    'No explicit override. Global/default policy controls this scope.',
    'Bez výslovného přepsání. Tento rozsah řídí globální/výchozí pravidla.',
  );
  String get storageScopeExplicit => _s(
    'An explicit scoped override is set.',
    'Je nastaveno výslovné přepsání rozsahu.',
  );
  String get storageOwnProtected => _s(
    'Your authored usage is visible but protected from generic cache cleanup.',
    'Využití vašich vlastních objektů je vidět, ale obecné čištění mezipaměti jej chrání.',
  );
  String get storageProfileLocalData => _s('Local data', 'Místní data');
  String get storageProfileLocalDataSubtitle => _s(
    'Author-attributed usage, person limits, and local cleanup',
    'Využití podle autora, limity osoby a místní čištění',
  );
  String get storageNoPersonUsage => _s(
    'No authorship-attributed usage was returned for this person.',
    'Pro tuto osobu nebylo vráceno žádné využití podle autorství.',
  );
  String get storageAttributionByAuthorship => _s(
    'Person totals follow authorship, not whom a record targets. They are non-additive and cannot be allocated from incomplete pages.',
    'Součty osob vycházejí z autorství, nikoli z cíle záznamu. Nelze je sčítat ani odvozovat z neúplných stránek.',
  );
  String get storagePhysicalAttributionUnavailable => _s(
    'Per-row physical media measurement unavailable; see the global measured inventory.',
    'Fyzické měření médií po řádcích není k dispozici; viz globální měřený inventář.',
  );
  String get storageLastAccessed =>
      _s('Last media access', 'Poslední přístup k médiím');
  String get storageNeverAccessed => _s(
    'No real access timestamp',
    'Čas skutečného přístupu není k dispozici',
  );
  String get storagePinned => _s(
    'Pinned: protected from automatic eviction',
    'Připnuto: chráněno před automatickým vyřazením',
  );
  String get storageUnpinned => _s(
    'Unpinned: eligible under media policy',
    'Nepřipnuto: způsobilé podle pravidel médií',
  );
  String get storagePinProvenance => _s(
    'A pin is a retention flag, not proof of local authorship. Attribution below comes from signed attachment references.',
    'Připnutí je příznak uchování, ne důkaz místního autorství. Přiřazení níže vychází z podepsaných odkazů na přílohy.',
  );
  String get storagePinnedCount => _s('Pinned media', 'Připnutá média');
  String get storageUnpinnedCount => _s('Unpinned media', 'Nepřipnutá média');
  String get storageActualPayloadUsage => _s(
    'Actual unique media payload files',
    'Skutečné jedinečné soubory médií',
  );
  String get storageUniqueLogicalMedia =>
      _s('Unique media items', 'Jedinečné mediální položky');
  String get storageDeleteMediaItem =>
      _s('Delete this media item', 'Smazat tuto mediální položku');
  String get storageUnpinAction => _s('Unpin', 'Odepnout');
  String get storagePinAction => _s('Pin', 'Připnout');
  String get storagePinChanged =>
      _s('Media retention pin updated.', 'Příznak připnutí média byl změněn.');
  String get storageMediaCacheSettings =>
      _s('Cached media limits', 'Limity médií v mezipaměti');
  String get storageAttachmentAttributions =>
      _s('Signed attachment attribution', 'Přiřazení podepsaných příloh');
  String get storageNoAttributions => _s(
    'No signed attachment attribution retained.',
    'Není uchováno žádné přiřazení podepsaných příloh.',
  );
  String get storageExactTagControl =>
      _s('Storage and limits', 'Úložiště a limity');
  String get storageExactTagControlHint => _s(
    'Exact tag only. Accepted groups are not included.',
    'Pouze přesný štítek. Přijaté skupiny nejsou zahrnuty.',
  );
  String get storageNotKept => _s(
    'Shown temporarily, not kept: over your cache limit. This does not change a block or subscription.',
    'Zobrazeno dočasně, neuloženo: nad limitem mezipaměti. Blokování ani odběr se tím nemění.',
  );
  String get storageRefreshAfterResult => _s(
    'Local inventory refreshed. Ordinary refetch paths may still restore eligible content.',
    'Místní inventář byl obnoven. Běžné cesty stahování mohou způsobilý obsah znovu získat.',
  );
}
