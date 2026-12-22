import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/data_refresh_button.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../shared/widgets/tag_selection_field.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/compose_screen.dart';
import 'circle_activity_provider.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'shared_circle_feed_view.dart';
import 'widgets/circle_membership_panel.dart';
import 'widgets/member_picker_field.dart';
import 'widgets/trusted_people_suggestions.dart';

/// One circle's access rules, roster, invitations, requests, and conversation.
/// Managers change who may read and write, never which posts may exist.
class CircleDetailScreen extends ConsumerStatefulWidget {
  const CircleDetailScreen({super.key, required this.circleId});

  final String circleId;

  @override
  ConsumerState<CircleDetailScreen> createState() => _CircleDetailScreenState();
}

class _CircleDetailScreenState extends ConsumerState<CircleDetailScreen> {
  final _newMembers = PersonMentionsController();
  String _inviteRole = 'writer';
  final List<String> _trustTags = [];
  double _minimumTrust = 0.5;
  bool _addingMember = false;
  bool _mutating = false;
  String? _actionError;

  @override
  void dispose() {
    _newMembers.dispose();
    super.dispose();
  }

  String get _self =>
      ref.read(identityProvider).value?['pubkey'] as String? ?? '';

  String _roleLabel(AppLocalizations l10n, String role) => switch (role) {
    'manager' => l10n.circlesRoleManager,
    'reader' => l10n.circlesRoleReader,
    _ => l10n.circlesRoleWriter,
  };

  Future<void> _run(Future<void> Function() action) async {
    setState(() {
      _mutating = true;
      _actionError = null;
    });
    try {
      await action();
      ref.invalidate(circlesProvider);
      ref.invalidate(membershipStateProvider);
      ref.invalidate(circleActivityBaseProvider);
    } catch (error) {
      if (mounted) setState(() => _actionError = error.toString());
    } finally {
      if (mounted) setState(() => _mutating = false);
    }
  }

  Future<void> _invite(CircleInfo circle) async {
    if (_newMembers.pubkeys.isEmpty) return;
    final key = _newMembers.pubkeys.single;
    await _run(() async {
      await ref
          .read(circleServiceProvider)
          .invite(circleId: circle.circleId, pubkey: key, role: _inviteRole);
      if (mounted) {
        setState(() {
          _addingMember = false;
          _newMembers.clear();
        });
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context).circlesInviteSent),
          ),
        );
      }
    });
  }

  Future<void> _setRole(CircleInfo circle, CircleMember member, String role) {
    return _run(
      () => ref
          .read(circleServiceProvider)
          .setRole(
            circleId: circle.circleId,
            pubkey: member.pubkey,
            role: role,
          ),
    );
  }

  Future<void> _removeMember(CircleInfo circle, CircleMember member) {
    return _run(() async {
      await ref
          .read(circleServiceProvider)
          .removeMember(circleId: circle.circleId, pubkey: member.pubkey);
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context).circlesMemberRemoved),
          ),
        );
      }
    });
  }

  Future<void> _setOutboundSharing(CircleInfo circle, String mode) {
    return _run(
      () => ref
          .read(circleServiceProvider)
          .setOutboundSharing(circleId: circle.circleId, outboundSharing: mode),
    );
  }

  Future<void> _requestMembership(CircleInfo circle) {
    return _run(() async {
      await ref
          .read(circleServiceProvider)
          .requestMembership(circleId: circle.circleId, role: 'writer');
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context).circlesRequestSent),
          ),
        );
      }
    });
  }

  Future<void> _refresh() {
    return Future.wait<void>(<Future<void>>[
      ref.read(circlesProvider.notifier).refresh(),
      ref.read(membershipStateProvider.notifier).refresh(),
      ref.read(circleFeedProvider(widget.circleId).notifier).refresh(),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final circles = ref.watch(circlesProvider);
    return circles.when(
      skipError: circles.hasValue,
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (error, _) => Scaffold(
        appBar: AppBar(),
        body: Center(child: CopyableErrorText(error.toString())),
      ),
      data: (data) {
        final circle = data
            .where((candidate) => candidate.circleId == widget.circleId)
            .firstOrNull;
        if (circle == null) {
          return Scaffold(
            appBar: AppBar(),
            body: Center(child: Text(l10n.circlesSharedEmpty)),
          );
        }
        final self = _self;
        final isMember = circle.hasMember(self);
        final manager = circle.canManageFor(self);
        final canWrite = circle.canWriteFor(self);
        final membership = ref.watch(membershipStateProvider).value;
        final hasPendingRequest =
            membership?.requests.any(
              (request) =>
                  request.circleId == circle.circleId &&
                  request.requester == self &&
                  request.status == 'pending',
            ) ??
            false;
        return Scaffold(
          appBar: AppBar(
            title: Text(circle.name),
            actions: [DataRefreshButton(onRefresh: _refresh)],
          ),
          floatingActionButton: canWrite
              ? FloatingActionButton.extended(
                  onPressed: () async {
                    await Navigator.of(context).push<void>(
                      MaterialPageRoute(
                        builder: (_) => ComposeScreen(
                          initialCircleId: circle.circleId,
                          initialCircleName: circle.name,
                        ),
                      ),
                    );
                    if (mounted) {
                      ref.invalidate(circleFeedProvider(widget.circleId));
                    }
                  },
                  icon: Icon(
                    circle.isPublic ? Icons.public : Icons.lock_outline,
                  ),
                  label: Text(l10n.circlesPostToCircle),
                )
              : null,
          body: RefreshIndicator(
            onRefresh: _refresh,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.only(bottom: HyfaeTokens.space6),
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space3,
                    HyfaeTokens.space4,
                    0,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        circle.isPublic
                            ? l10n.circlesVisibilityPublic
                            : l10n.circlesVisibilityPrivate,
                        style: HyfaeText.label,
                      ),
                      const SizedBox(height: HyfaeTokens.space1),
                      Text(
                        l10n.circlesEpochsLabel(
                          circle.keyEpoch,
                          circle.membershipEpoch,
                        ),
                        style: HyfaeText.caption,
                      ),
                      if (circle.isPublic) ...[
                        const SizedBox(height: HyfaeTokens.space2),
                        Text(
                          l10n.circlesPublicReadHint,
                          style: HyfaeText.caption,
                        ),
                      ] else ...[
                        const SizedBox(height: HyfaeTokens.space1),
                        Text(
                          circle.publicMailbox
                              ? l10n.circlesPublicMailboxOn
                              : l10n.circlesPublicMailboxOff,
                          style: HyfaeText.caption,
                        ),
                        const SizedBox(height: HyfaeTokens.space1),
                        Text(
                          l10n.circlesPublicMailboxHint,
                          style: HyfaeText.caption,
                        ),
                        const SizedBox(height: HyfaeTokens.space2),
                        if (manager)
                          DropdownButtonFormField<String>(
                            initialValue: circle.outboundSharing,
                            decoration: InputDecoration(
                              labelText: l10n.circlesOutboundTitle,
                            ),
                            items: [
                              DropdownMenuItem(
                                value: 'disabled',
                                child: Text(l10n.circlesOutboundDisabled),
                              ),
                              DropdownMenuItem(
                                value: 'circles',
                                child: Text(l10n.circlesOutboundCircles),
                              ),
                              DropdownMenuItem(
                                value: 'public',
                                child: Text(l10n.circlesOutboundPublic),
                              ),
                            ],
                            onChanged: _mutating
                                ? null
                                : (mode) {
                                    if (mode != null) {
                                      _setOutboundSharing(circle, mode);
                                    }
                                  },
                          )
                        else
                          Text(
                            '${l10n.circlesOutboundTitle}: ${circle.outboundSharing}',
                            style: HyfaeText.caption,
                          ),
                      ],
                      if (circle.isPublic && !isMember && !hasPendingRequest)
                        Padding(
                          padding: const EdgeInsets.only(
                            top: HyfaeTokens.space3,
                          ),
                          child: FilledButton.icon(
                            onPressed: _mutating
                                ? null
                                : () => _requestMembership(circle),
                            icon: const Icon(Icons.person_add_alt_outlined),
                            label: Text(l10n.circlesRequestMembership),
                          ),
                        ),
                    ],
                  ),
                ),
                CircleMembershipPanel(circleId: circle.circleId),
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space3,
                    HyfaeTokens.space4,
                    HyfaeTokens.space1,
                  ),
                  child: Text(
                    l10n.circlesMembersTitle,
                    style: HyfaeText.heading,
                  ),
                ),
                for (final member in circle.members)
                  ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: HyfaeTokens.space4,
                    ),
                    leading: const AvatarWidget(radius: 14),
                    title: Text(
                      npub.shortPubkey(member.pubkey),
                      style: const TextStyle(
                        fontFamily: 'monospace',
                        fontSize: 13,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    subtitle: Text(
                      _roleLabel(l10n, member.role),
                      style: HyfaeText.caption,
                    ),
                    trailing: manager && member.pubkey != circle.founder
                        ? Wrap(
                            spacing: HyfaeTokens.space1,
                            crossAxisAlignment: WrapCrossAlignment.center,
                            children: [
                              SizedBox(
                                width: 112,
                                child: DropdownButton<String>(
                                  isExpanded: true,
                                  value: member.role,
                                  items: [
                                    DropdownMenuItem(
                                      value: 'reader',
                                      child: Text(l10n.circlesRoleReader),
                                    ),
                                    DropdownMenuItem(
                                      value: 'writer',
                                      child: Text(l10n.circlesRoleWriter),
                                    ),
                                    DropdownMenuItem(
                                      value: 'manager',
                                      child: Text(l10n.circlesRoleManager),
                                    ),
                                  ],
                                  onChanged: _mutating
                                      ? null
                                      : (role) {
                                          if (role != null) {
                                            _setRole(circle, member, role);
                                          }
                                        },
                                ),
                              ),
                              IconButton(
                                tooltip: l10n.circlesRemoveMember,
                                onPressed: _mutating
                                    ? null
                                    : () => _removeMember(circle, member),
                                icon: const Icon(Icons.person_remove_outlined),
                              ),
                            ],
                          )
                        : null,
                  ),
                if (manager)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      HyfaeTokens.space4,
                      HyfaeTokens.space2,
                      HyfaeTokens.space4,
                      0,
                    ),
                    child: _addingMember
                        ? Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              MemberPickerField(
                                controller: _newMembers,
                                maxMembers: 1,
                                onChanged: () => setState(() {}),
                              ),
                              const SizedBox(height: HyfaeTokens.space2),
                              TagSelectionField(
                                selectedTags: _trustTags,
                                onChanged: (tags) => setState(() {
                                  _trustTags
                                    ..clear()
                                    ..addAll(tags);
                                }),
                                addButtonLabel: l10n.composeAddTagsButton,
                                searchHint: l10n.composeTagSearchHint,
                              ),
                              if (_trustTags.isNotEmpty) ...[
                                Text(
                                  l10n.circlesTrustThreshold(
                                    (_minimumTrust * 100).round(),
                                  ),
                                  style: HyfaeText.bodySmall,
                                ),
                                Slider(
                                  value: _minimumTrust,
                                  min: 0.05,
                                  max: 1,
                                  divisions: 19,
                                  onChanged: (value) =>
                                      setState(() => _minimumTrust = value),
                                ),
                                TrustedPeopleSuggestions(
                                  tags: _trustTags,
                                  minimumTrust: _minimumTrust,
                                  selectedPubkeys: _newMembers.pubkeys.toSet(),
                                  onSelected: (person) {
                                    if (_newMembers.pubkeys.isEmpty) {
                                      setState(() => _newMembers.add(person));
                                    }
                                  },
                                ),
                              ],
                              const SizedBox(height: HyfaeTokens.space2),
                              DropdownButtonFormField<String>(
                                initialValue: _inviteRole,
                                decoration: InputDecoration(
                                  labelText: l10n.circlesInviteRole,
                                ),
                                items: [
                                  DropdownMenuItem(
                                    value: 'reader',
                                    child: Text(l10n.circlesRoleReader),
                                  ),
                                  DropdownMenuItem(
                                    value: 'writer',
                                    child: Text(l10n.circlesRoleWriter),
                                  ),
                                  DropdownMenuItem(
                                    value: 'manager',
                                    child: Text(l10n.circlesRoleManager),
                                  ),
                                ],
                                onChanged: (role) {
                                  if (role != null) {
                                    setState(() => _inviteRole = role);
                                  }
                                },
                              ),
                              const SizedBox(height: HyfaeTokens.space2),
                              FilledButton.icon(
                                onPressed:
                                    _mutating || _newMembers.pubkeys.isEmpty
                                    ? null
                                    : () => _invite(circle),
                                icon: const Icon(Icons.send_outlined),
                                label: Text(l10n.circlesInviteAction),
                              ),
                            ],
                          )
                        : OutlinedButton.icon(
                            onPressed: () =>
                                setState(() => _addingMember = true),
                            icon: const Icon(Icons.person_add_alt_outlined),
                            label: Text(l10n.circlesInviteAction),
                          ),
                  ),
                if (_actionError != null)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      HyfaeTokens.space4,
                      HyfaeTokens.space2,
                      HyfaeTokens.space4,
                      0,
                    ),
                    child: CopyableErrorText(_actionError!),
                  ),
                const SizedBox(height: HyfaeTokens.space4),
                if (circle.isPublic || isMember)
                  SharedCircleFeedView(circle: circle)
                else
                  Padding(
                    padding: const EdgeInsets.all(HyfaeTokens.space4),
                    child: Text(l10n.circlesNotMember, style: HyfaeText.body),
                  ),
              ],
            ),
          ),
        );
      },
    );
  }
}
