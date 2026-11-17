import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/providers/flagger_roster_provider.dart';
import '../../shared/theme/hyfae_tokens.dart';
import '../../shared/utils/npub.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/relative_timestamp.dart';
import '../twitter/twitter_post_screen.dart';

typedef FlaggerProfileBuilder = Widget Function(String pubkey);

class FlaggerIdentity extends ConsumerWidget {
  const FlaggerIdentity({super.key, required this.labeler});

  final String labeler;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AuthorProfile profile = ref.watch(avatarAwareAuthorProvider(labeler));
    final String fallback = shortPubkey(labeler);
    final String? name = profile.name?.trim().isNotEmpty == true
        ? profile.name!.trim()
        : null;
    return Row(
      children: <Widget>[
        AvatarWidget(
          radius: 18,
          name: name,
          url: profile.avatarUrl,
          avatarCid: profile.avatarCid,
          avatarSha256: profile.avatarSha256,
        ),
        const SizedBox(width: HyfaeTokens.space3),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(
                name ?? fallback,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.heading,
              ),
              if (name != null)
                Text(
                  fallback,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: HyfaeText.bodySmall,
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class FlaggerTrustSummary extends StatelessWidget {
  const FlaggerTrustSummary({
    super.key,
    required this.overallTrust,
    required this.flagTrust,
    this.acting = false,
  });

  final double overallTrust;
  final double flagTrust;
  final bool acting;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          l10n.flaggerTrustOverall(overallTrust.toStringAsFixed(2)),
          style: HyfaeText.bodySmall,
        ),
        Text(
          l10n.flaggerTrustFlagging(flagTrust.toStringAsFixed(2)),
          style: HyfaeText.bodySmall,
        ),
        if (acting)
          Padding(
            padding: const EdgeInsets.only(top: HyfaeTokens.space1),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                const Icon(
                  Icons.visibility_outlined,
                  size: 16,
                  color: HyfaeTokens.accent,
                ),
                const SizedBox(width: HyfaeTokens.space1),
                Flexible(
                  child: Text(
                    l10n.flaggerActingImpact,
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class FlaggerInfluenceSwitch extends ConsumerStatefulWidget {
  const FlaggerInfluenceSwitch({
    super.key,
    required this.labeler,
    required this.tag,
    required this.excluded,
    required this.title,
    required this.switchKey,
    this.compact = false,
    this.shadowed = false,
  });

  final String labeler;
  final String tag;
  final bool excluded;
  final String title;
  final Key switchKey;
  final bool compact;
  final bool shadowed;

  @override
  ConsumerState<FlaggerInfluenceSwitch> createState() =>
      _FlaggerInfluenceSwitchState();
}

class _FlaggerInfluenceSwitchState
    extends ConsumerState<FlaggerInfluenceSwitch> {
  bool _pending = false;

  Future<void> _set(bool influenceEnabled) async {
    if (_pending || widget.shadowed) return;
    setState(() => _pending = true);
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(flaggerRosterProvider.notifier)
          .setExclusion(widget.labeler, widget.tag, !influenceEnabled);
    } catch (error) {
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(
          content: CopyableErrorText(
            l10n.flaggerExclusionFailed(error.toString()),
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _pending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final bool value = !widget.excluded && !widget.shadowed;
    final Switch control = Switch(
      key: widget.switchKey,
      value: value,
      onChanged: _pending || widget.shadowed ? null : _set,
    );
    if (widget.compact) {
      // The compact master switch carries no visible label at the row's
      // end; the title is its meaning, so it must survive hover and
      // long-press too, not only the semantics tree (the subscriptions
      // dot's own lesson: a meaning carried by no visible affordance
      // is a tell).
      return Tooltip(
        message: widget.title,
        child: Semantics(label: widget.title, child: control),
      );
    }
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
      child: Row(
        children: <Widget>[
          Expanded(child: Text(widget.title, style: HyfaeText.body)),
          if (_pending)
            const Padding(
              padding: EdgeInsets.only(right: HyfaeTokens.space2),
              child: SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            ),
          Semantics(label: widget.title, child: control),
        ],
      ),
    );
  }
}

class FlaggerExclusionScopes extends StatelessWidget {
  const FlaggerExclusionScopes({
    super.key,
    required this.labeler,
    required this.excludedTags,
    this.includeMaster = true,
    this.showEmpty = true,
  });

  final String labeler;
  final List<String> excludedTags;
  final bool includeMaster;
  final bool showEmpty;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool globallyExcluded = excludedTags.contains('');
    final List<String> tags = excludedTags
        .where((tag) => tag.isNotEmpty)
        .toList(growable: false);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        if (includeMaster)
          FlaggerInfluenceSwitch(
            labeler: labeler,
            tag: '',
            excluded: globallyExcluded,
            title: l10n.flaggerInfluenceEverywhere,
            switchKey: ValueKey<String>('flagger-master-$labeler'),
          ),
        for (final String tag in tags)
          FlaggerInfluenceSwitch(
            labeler: labeler,
            tag: tag,
            excluded: true,
            shadowed: globallyExcluded,
            title: l10n.flaggerInfluenceTag(tag),
            switchKey: ValueKey<String>('flagger-scope-$labeler-$tag'),
          ),
        if (showEmpty && tags.isEmpty)
          Text(l10n.flaggerNoScopedExclusions, style: HyfaeText.bodySmall),
      ],
    );
  }
}

class FlaggerDetailBody extends ConsumerWidget {
  const FlaggerDetailBody({
    super.key,
    required this.labeler,
    required this.profileBuilder,
  });

  final String labeler;
  final FlaggerProfileBuilder profileBuilder;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<FlaggerDetailView> detail = ref.watch(
      flaggerDetailProvider(labeler),
    );
    final AppLocalizations l10n = AppLocalizations.of(context);
    return detail.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, stackTrace) => RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(flaggerDetailProvider(labeler));
          await ref.read(flaggerDetailProvider(labeler).future);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(error.toString(), style: HyfaeText.body),
            TextButton(
              onPressed: () => ref.invalidate(flaggerDetailProvider(labeler)),
              child: Text(l10n.commonRetry),
            ),
          ],
        ),
      ),
      data: (value) => RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(flaggerDetailProvider(labeler));
          await ref.read(flaggerDetailProvider(labeler).future);
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            FlaggerIdentity(labeler: labeler),
            const SizedBox(height: HyfaeTokens.space4),
            FlaggerTrustSummary(
              overallTrust: value.overallTrust,
              flagTrust: value.flagTrust,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            FlaggerExclusionScopes(
              labeler: labeler,
              excludedTags: value.excludedTags,
            ),
            if (value.actingIncomplete)
              Padding(
                padding: const EdgeInsets.symmetric(
                  vertical: HyfaeTokens.space3,
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const Icon(
                      Icons.info_outline,
                      size: 18,
                      color: HyfaeTokens.amber,
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                    Expanded(
                      child: Text(
                        l10n.flaggerActingIncomplete,
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            const SizedBox(height: HyfaeTokens.space3),
            if (value.flags.isEmpty)
              Text(l10n.flaggerNoFlags, style: HyfaeText.bodySmall)
            else
              for (final FlaggerFlag flag in value.flags)
                _FlaggerFlagRow(flag: flag, profileBuilder: profileBuilder),
          ],
        ),
      ),
    );
  }
}

class _FlaggerFlagRow extends StatelessWidget {
  const _FlaggerFlagRow({required this.flag, required this.profileBuilder});

  final FlaggerFlag flag;
  final FlaggerProfileBuilder profileBuilder;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String kindLabel = switch (flag.kind) {
      'post' => l10n.flaggerKindPost,
      'person' => l10n.flaggerKindPerson,
      _ => l10n.flaggerKindMedia,
    };
    final IconData kindIcon = switch (flag.kind) {
      'post' => Icons.article_outlined,
      'person' => Icons.person_outline,
      _ => Icons.image_outlined,
    };
    final String target = flag.kind == 'person'
        ? shortPubkey(flag.targetId)
        : flag.targetId;
    final String verdict = flag.namespace.isEmpty
        ? flag.value
        : '${flag.namespace} · ${flag.value}';
    final VoidCallback? onTap = switch (flag.kind) {
      'post' when flag.targetId.isNotEmpty => () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => TwitterPostScreen(postId: flag.targetId),
        ),
      ),
      'person' when flag.targetId.isNotEmpty =>
        () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => profileBuilder(flag.targetId),
          ),
        ),
      _ => null,
    };
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Icon(kindIcon, size: 18, color: HyfaeTokens.textSecondary),
                  const SizedBox(width: HyfaeTokens.space2),
                  Expanded(
                    child: Text(
                      '$kindLabel · $target',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: HyfaeText.heading,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(verdict, style: HyfaeText.body),
              if (flag.reason.isNotEmpty) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space1),
                Text(
                  flag.reason,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: HyfaeText.bodySmall.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
              const SizedBox(height: HyfaeTokens.space2),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  if (flag.createdAt > 0)
                    RelativeTimestamp(
                      when: DateTime.fromMillisecondsSinceEpoch(
                        flag.createdAt * 1000,
                      ),
                      style: HyfaeText.caption,
                    ),
                  Text(
                    _voteLabel(flag.viewerVote, l10n),
                    style: HyfaeText.caption,
                  ),
                  _EffectChip(flag: flag),
                  if (flag.acting && flag.weight > 0)
                    Text(
                      l10n.flaggerContributionWeight(
                        flag.weight.toStringAsFixed(2),
                      ),
                      style: HyfaeText.caption,
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String _voteLabel(bool? vote, AppLocalizations l10n) {
  return switch (vote) {
    true => l10n.flaggerVoteAgree,
    false => l10n.flaggerVoteDisagree,
    null => l10n.flaggerVoteNone,
  };
}

class _EffectChip extends StatelessWidget {
  const _EffectChip({required this.flag});

  final FlaggerFlag flag;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String label = switch (flag.effect) {
      'hide' => l10n.flaggerEffectHide,
      'blur' => l10n.flaggerEffectBlur,
      'detach' => l10n.flaggerEffectDetach,
      'badge' => l10n.flaggerEffectBadge,
      'excluded' => l10n.flaggerEffectExcluded,
      _ => l10n.flaggerEffectInert,
    };
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: HyfaeTokens.space1,
      ),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHighest,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Text(label, style: HyfaeText.caption),
    );
  }
}
