import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/group_storage_provider.dart';
import '../../shared/models/storage_models.dart';
import '../../shared/providers/retention_provider.dart';
import '../../shared/providers/storage_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'storage_actions.dart';
import 'storage_settings_screen.dart';
import 'storage_subscriptions.dart';

/// Person/exact-tag policy and cleanup, or a backend-owned cache category.
class StorageScopeScreen extends ConsumerStatefulWidget {
  const StorageScopeScreen._({
    super.key,
    this.pubkey,
    this.tag,
    this.category,
    this.groupKey,
    this.members,
    this.displayTag,
    this.showOwnProtection = false,
  });

  const StorageScopeScreen.person(
    String pubkey, {
    Key? key,
    bool showOwnProtection = false,
  }) : this._(key: key, pubkey: pubkey, showOwnProtection: showOwnProtection);
  const StorageScopeScreen.tag(String tag, {Key? key})
    : this._(key: key, tag: tag);
  const StorageScopeScreen.group(
    String groupKey,
    List<String> members, {
    Key? key,
    String? displayTag,
  }) : this._(
         key: key,
         groupKey: groupKey,
         members: members,
         displayTag: displayTag,
       );
  const StorageScopeScreen.category(String category, {Key? key})
    : this._(key: key, category: category);

  final String? pubkey;
  final String? tag;
  final String? category;
  final String? groupKey;
  final List<String>? members;
  final String? displayTag;
  final bool showOwnProtection;

  @override
  ConsumerState<StorageScopeScreen> createState() => _StorageScopeScreenState();
}

class _StorageScopeScreenState extends ConsumerState<StorageScopeScreen> {
  PurgeResult? _result;

  String? get _person => widget.pubkey;
  String? get _tag => widget.tag;
  String? get _scope => _person != null
      ? 'person:$_person'
      : widget.groupKey != null
      ? 'group:${widget.groupKey}'
      : _tag != null
      ? 'exact-tag:$_tag'
      : null;

  Future<void> _purge(String part) async {
    if (widget.groupKey != null &&
        (widget.members == null || widget.members!.isEmpty)) {
      return;
    }
    final result = await showStoragePurgeDialog(
      context,
      request: PurgeRequest(
        scope: _person != null
            ? 'person'
            : widget.groupKey != null
            ? 'accepted-group'
            : 'exact-tag',
        pubkey: _person,
        tag: widget.groupKey != null ? widget.members!.first : _tag,
        groupKey: widget.groupKey,
        displayTag: widget.displayTag,
        part: part,
      ),
      allowSharedMedia: widget.groupKey != null,
      onManageSubscriptions: () => showStorageSubscriptions(context),
    );
    if (result != null && mounted) setState(() => _result = result);
  }

  Future<void> _purgeCategory() async {
    final result = await showStoragePurgeDialog(
      context,
      request: PurgeRequest(scope: widget.category!),
      onManageSubscriptions: () => showStorageSubscriptions(context),
    );
    if (result != null && mounted) setState(() => _result = result);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final config = ref.watch(retentionProvider);
    final scope = _scope;
    final groupPolicyAsync = widget.groupKey == null
        ? null
        : ref.watch(acceptedGroupPolicyProvider(widget.groupKey!));
    final groupPolicy = groupPolicyAsync?.value;
    final usageAsync = _person != null
        ? ref.watch(personStorageProvider(_person!))
        : widget.groupKey != null
        ? ref.watch(acceptedGroupStorageProvider(widget.groupKey!))
        : _tag != null
        ? ref.watch(tagStorageProvider(_tag!))
        : null;
    final current = scope == null
        ? null
        : groupPolicy?.limits ?? config.value?.scopes[scope];
    final defaults = _person != null
        ? config.value?.personDefaults
        : config.value?.tagDefaults;
    final title = _person != null
        ? l10n.storagePersonStorageTitle(_short(_person!))
        : widget.groupKey != null
        ? l10n.storageAcceptedGroupTitle(
            widget.displayTag?.isNotEmpty == true
                ? widget.displayTag!
                : widget.members!.map((tag) => '#$tag').join(' + '),
          )
        : _tag != null
        ? l10n.storageTagStorageTitle(_tag!)
        : l10n.storageCategoryStorageTitle(widget.category ?? '');
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: ListView(
        padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
        children: <Widget>[
          StorageSection(
            title: l10n.storageProfileLocalData,
            subtitle: widget.category == null
                ? l10n.storageAttributionByAuthorship
                : l10n.storageNonAdditive,
            children: <Widget>[
              if (widget.showOwnProtection)
                Padding(
                  padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
                  child: _Notice(
                    icon: Icons.verified_user_outlined,
                    text: l10n.storageOwnProtected,
                  ),
                ),
              if (widget.category != null)
                Text(widget.category!, style: HyfaeText.title)
              else if (usageAsync != null)
                usageAsync.when(
                  loading: () =>
                      StorageLoading(label: l10n.storagePreviewLoading),
                  error: (error, _) => StorageErrorPanel(
                    message: l10n.storageActionFailed(error.toString()),
                    onRetry: () => _person != null
                        ? ref.invalidate(personStorageProvider(_person!))
                        : widget.groupKey != null
                        ? ref.invalidate(
                            acceptedGroupStorageProvider(widget.groupKey!),
                          )
                        : _tag == null
                        ? null
                        : ref.invalidate(tagStorageProvider(_tag!)),
                  ),
                  data: (usage) {
                    if (usage is PersonUsage) {
                      return _UsageSummary(person: usage);
                    }
                    if (usage is TagUsage) {
                      return Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: <Widget>[
                          if (usage.usedExactFallback)
                            Padding(
                              padding: const EdgeInsets.only(
                                bottom: HyfaeTokens.space2,
                              ),
                              child: _Notice(
                                icon: Icons.info_outline,
                                text: l10n.storageAcceptedGroupFallback,
                              ),
                            ),
                          _UsageSummary(tag: usage),
                        ],
                      );
                    }
                    return const _UsageSummary();
                  },
                ),
            ],
          ),
          if (widget.groupKey != null)
            StorageSection(
              title: l10n.storageExactMemberDetails,
              subtitle: l10n.storageDisplayIdentityOnly,
              children: <Widget>[
                for (final member
                    in groupPolicy?.memberScopes ??
                        widget.members!.map(
                          (tag) => GroupMemberScope(
                            tag: tag,
                            scope: 'exact-tag:$tag',
                            configured:
                                ref
                                    .watch(retentionProvider)
                                    .value
                                    ?.scopes['exact-tag:$tag'] !=
                                null,
                            limits:
                                config.value?.scopes['exact-tag:$tag'] ??
                                const RetentionLimits(),
                          ),
                        ))
                  Card(
                    child: ListTile(
                      title: Text('#${member.tag}'),
                      subtitle: Text(
                        member.configured
                            ? l10n.storageScopeExplicit
                            : l10n.storageScopeInherited,
                      ),
                      trailing: const Icon(Icons.chevron_right),
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => StorageScopeScreen.tag(member.tag),
                        ),
                      ),
                    ),
                  ),
              ],
            ),
          if (groupPolicyAsync != null)
            groupPolicyAsync.when(
              loading: () => const LinearProgressIndicator(minHeight: 2),
              error: (error, _) => Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                child: StorageErrorPanel(
                  message: l10n.storageAcceptedGroupPolicyError(error.toString()),
                  onRetry: () => widget.groupKey == null
                      ? null
                      : ref.invalidate(acceptedGroupPolicyProvider(widget.groupKey!)),
                ),
              ),
              data: (policy) => _GroupPolicyDetails(
                policy: policy,
                limitsText: _limits,
              ),
            ),
          if (scope != null)
            StorageSection(
              title: l10n.storageLimits,
              subtitle: groupPolicy?.inherited == true
                  ? l10n.storageAcceptedGroupInherited
                  : current == null
                  ? l10n.storageScopeInherited
                  : l10n.storageScopeExplicit,
              children: <Widget>[
                Text(_limits(current ?? defaults, l10n), style: HyfaeText.body),
                const SizedBox(height: HyfaeTokens.space2),
                Text(l10n.storageLeastRestrictive, style: HyfaeText.bodySmall),
                const SizedBox(height: HyfaeTokens.space3),
                Align(
                  alignment: Alignment.centerLeft,
                  child: OutlinedButton.icon(
                    onPressed: () async {
                      await showRetentionLimitsDialog(
                        context,
                        scope: scope,
                        current: current,
                        title: l10n.storageEditLimits,
                        onManageSubscriptions: () =>
                            showStorageSubscriptions(context),
                      );
                      invalidateStorage(ref);
                      if (widget.groupKey != null) {
                        ref.invalidate(
                          acceptedGroupPolicyProvider(widget.groupKey!),
                        );
                      }
                    },
                    icon: const Icon(Icons.tune, size: 18),
                    label: Text(l10n.storageEditLimits),
                  ),
                ),
              ],
            ),
          if (_result != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space4,
                HyfaeTokens.space3,
                HyfaeTokens.space4,
                0,
              ),
              child: PurgeResultPanel(result: _result!),
            ),
          StorageSection(
            title: l10n.storagePurgePreviewTitle,
            subtitle: l10n.storagePurgeLocalOnly,
            children: <Widget>[
              if (widget.category != null)
                _ActionRow(
                  icon: Icons.delete_sweep_outlined,
                  label: l10n.storagePurgeDatabase,
                  onTap: _purgeCategory,
                )
              else ...<Widget>[
                _ActionRow(
                  icon: Icons.storage_outlined,
                  label: l10n.storagePurgeDatabase,
                  onTap: () => _purge('database'),
                ),
                _ActionRow(
                  icon: Icons.perm_media_outlined,
                  label: l10n.storagePurgeMedia,
                  onTap: () => _purge('media'),
                ),
                _ActionRow(
                  icon: Icons.delete_outline,
                  label: l10n.storagePurgeBoth,
                  onTap: () => _purge('both'),
                ),
              ],
            ],
          ),
        ],
      ),
    );
  }

  String _limits(RetentionLimits? limits, AppLocalizations l10n) {
    if (limits == null) return l10n.storageInherited;
    return l10n.storageLimitsSummary(
      limits.maxAuthoredAgeSeconds == null
          ? l10n.storageInherited
          : '${limits.maxAuthoredAgeSeconds! ~/ 86400}',
      limits.maxUniqueItems?.toString() ?? l10n.storageInherited,
      limits.maxEvictableMediaBytes == null
          ? l10n.storageInherited
          : formatStorageBytes(limits.maxEvictableMediaBytes!, l10n.localeName),
    );
  }

  static String _short(String value) => value.length > 16
      ? '${value.substring(0, 8)}…${value.substring(value.length - 6)}'
      : value;
}

class _GroupPolicyDetails extends StatelessWidget {
  const _GroupPolicyDetails({required this.policy, required this.limitsText});

  final GroupPolicy? policy;
  final String Function(RetentionLimits?, AppLocalizations) limitsText;

  @override
  Widget build(BuildContext context) {
    final policy = this.policy;
    if (policy == null) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (policy.inherited)
            _Notice(
              icon: Icons.account_tree_outlined,
              text: l10n.storageAcceptedGroupInherited,
            ),
          if (!policy.current)
            _Notice(
              icon: Icons.history_outlined,
              text: l10n.storageAcceptedGroupStale,
            ),
          if (policy.hasConflict) ...<Widget>[
            _Notice(
              icon: Icons.warning_amber_outlined,
              text: l10n.storageAcceptedGroupConflict,
            ),
            for (final source in policy.sourcePolicies)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                child: Text(
                  '${source.scope}: ${limitsText(source.limits, l10n)}',
                  style: HyfaeText.bodySmall,
                ),
              ),
          ],
        ],
      ),
    );
  }
}

class _UsageSummary extends StatelessWidget {
  const _UsageSummary({this.person, this.tag});
  final PersonUsage? person;
  final TagUsage? tag;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final Object? row = person ?? tag;
    if (row == null) {
      return Text(l10n.storageNoPersonUsage, style: HyfaeText.body);
    }
    final usage = person?.usage ?? tag!.usage;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(usageText(usage, l10n), style: HyfaeText.body),
            Text(
              l10n.storageLogicalBytes(
                formatStorageBytes(usage.logicalContentBytes, l10n.localeName),
              ),
            ),
            Text(
              l10n.storageMediaLogicalBytes(
                formatStorageBytes(usage.mediaLogicalBytes, l10n.localeName),
              ),
            ),
            if (usage.mediaPhysicalBytes.bytes == null)
              Text(
                l10n.storagePhysicalAttributionUnavailable,
                style: HyfaeText.bodySmall,
              )
            else
              Text(
                measurementText(
                  usage.mediaPhysicalBytes,
                  l10n,
                  l10n.localeName,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _ActionRow extends StatelessWidget {
  const _ActionRow({
    required this.icon,
    required this.label,
    required this.onTap,
  });
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => Card(
    child: ListTile(
      leading: Icon(icon, color: HyfaeTokens.red),
      title: Text(label),
      trailing: const Icon(Icons.chevron_right),
      onTap: onTap,
    ),
  );
}

class _Notice extends StatelessWidget {
  const _Notice({required this.icon, required this.text});
  final IconData icon;
  final String text;
  @override
  Widget build(BuildContext context) => Row(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: <Widget>[
      Icon(icon, size: 18, color: HyfaeTokens.accent),
      const SizedBox(width: HyfaeTokens.space2),
      Expanded(child: Text(text, style: HyfaeText.bodySmall)),
    ],
  );
}
