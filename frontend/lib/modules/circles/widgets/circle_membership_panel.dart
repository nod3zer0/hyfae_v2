import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/copyable_error_text.dart';
import '../../../src/core/identity/identity_provider.dart';
import '../circle_activity_provider.dart';
import '../circle_models.dart';
import '../circle_providers.dart';

/// Membership-only invitations and requests. No content moderation lives here:
/// managers decide who may read and write, never which posts may exist.
class CircleMembershipPanel extends ConsumerStatefulWidget {
  const CircleMembershipPanel({
    super.key,
    this.circleId,
    this.pendingOnly = false,
  });

  final String? circleId;
  final bool pendingOnly;

  @override
  ConsumerState<CircleMembershipPanel> createState() =>
      _CircleMembershipPanelState();
}

class _CircleMembershipPanelState extends ConsumerState<CircleMembershipPanel> {
  bool _busy = false;
  String? _error;

  Future<void> _run(Future<void> Function() action) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await action();
      ref.invalidate(membershipStateProvider);
      ref.invalidate(circlesProvider);
      ref.invalidate(circleActivityBaseProvider);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _role(AppLocalizations l10n, String role) => switch (role) {
    'manager' => l10n.circlesRoleManager,
    'reader' => l10n.circlesRoleReader,
    _ => l10n.circlesRoleWriter,
  };

  String _status(AppLocalizations l10n, String status) => switch (status) {
    'accepted' => l10n.circlesStatusAccepted,
    'declined' => l10n.circlesStatusDeclined,
    'completed' => l10n.circlesStatusCompleted,
    _ => l10n.circlesStatusPending,
  };

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final self = ref.watch(identityProvider).value?['pubkey'] as String? ?? '';
    final circles = ref.watch(circlesProvider).value ?? const <CircleInfo>[];
    final state = ref.watch(membershipStateProvider);
    return state.when(
      skipError: state.hasValue,
      loading: () => const Padding(
        padding: EdgeInsets.all(HyfaeTokens.space3),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (error, _) => CopyableErrorText(error.toString()),
      data: (membership) {
        final invitations = membership.invitations
            .where((invitation) {
              if (widget.circleId != null &&
                  invitation.circleId != widget.circleId) {
                return false;
              }
              return !widget.pendingOnly || invitation.status == 'pending';
            })
            .toList(growable: false);
        final requests = membership.requests
            .where((request) {
              if (widget.circleId != null &&
                  request.circleId != widget.circleId) {
                return false;
              }
              return !widget.pendingOnly || request.status == 'pending';
            })
            .toList(growable: false);
        if (invitations.isEmpty && requests.isEmpty && _error == null) {
          return const SizedBox.shrink();
        }
        return Material(
          type: MaterialType.transparency,
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(l10n.circlesMembershipTitle, style: HyfaeText.heading),
                for (final invitation in invitations)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: Icon(
                      invitation.visibility == 'public'
                          ? Icons.public
                          : Icons.lock_outline,
                    ),
                    title: Text(invitation.circleName),
                    subtitle: Text(
                      '${_role(l10n, invitation.role)} · ${_status(l10n, invitation.status)}',
                    ),
                    trailing:
                        invitation.invitee == self &&
                            invitation.status == 'pending'
                        ? Wrap(
                            spacing: HyfaeTokens.space1,
                            children: [
                              TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _run(() async {
                                        await ref
                                            .read(circleServiceProvider)
                                            .respondInvitation(
                                              inviteId: invitation.inviteId,
                                              accept: false,
                                            );
                                      }),
                                child: Text(l10n.circlesDecline),
                              ),
                              FilledButton(
                                onPressed: _busy
                                    ? null
                                    : () => _run(() async {
                                        await ref
                                            .read(circleServiceProvider)
                                            .respondInvitation(
                                              inviteId: invitation.inviteId,
                                              accept: true,
                                            );
                                      }),
                                child: Text(l10n.circlesAccept),
                              ),
                            ],
                          )
                        : null,
                  ),
                for (final request in requests)
                  Builder(
                    builder: (context) {
                      final circle = circles
                          .where((row) => row.circleId == request.circleId)
                          .firstOrNull;
                      final canReview = circle?.canManageFor(self) ?? false;
                      return ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: const Icon(Icons.person_add_alt_outlined),
                        title: Text(
                          '${request.circleName} · ${npub.shortPubkey(request.requester)}',
                        ),
                        subtitle: Text(
                          '${_role(l10n, request.role)} · ${_status(l10n, request.status)}'
                          '${request.message.isEmpty ? '' : ' · ${request.message}'}',
                        ),
                        trailing: canReview && request.status == 'pending'
                            ? Wrap(
                                spacing: HyfaeTokens.space1,
                                children: [
                                  TextButton(
                                    onPressed: _busy
                                        ? null
                                        : () => _run(() async {
                                            await ref
                                                .read(circleServiceProvider)
                                                .reviewMembershipRequest(
                                                  requestId: request.requestId,
                                                  accept: false,
                                                );
                                          }),
                                    child: Text(l10n.circlesDecline),
                                  ),
                                  FilledButton(
                                    onPressed: _busy
                                        ? null
                                        : () => _run(() async {
                                            await ref
                                                .read(circleServiceProvider)
                                                .reviewMembershipRequest(
                                                  requestId: request.requestId,
                                                  accept: true,
                                                  role: request.role,
                                                );
                                          }),
                                    child: Text(l10n.circlesApprove),
                                  ),
                                ],
                              )
                            : null,
                      );
                    },
                  ),
                if (_error != null) CopyableErrorText(_error!),
              ],
            ),
          ),
        );
      },
    );
  }
}
