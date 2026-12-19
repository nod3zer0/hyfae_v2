import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/nostr_event_link.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'post_screen.dart';
import 'widgets/post_card.dart';

class SharedPostScreen extends ConsumerStatefulWidget {
  const SharedPostScreen({
    super.key,
    required this.target,
    required this.onCreateAccount,
    required this.onLogin,
  });

  final NostrEventLink target;
  final VoidCallback onCreateAccount;
  final VoidCallback onLogin;

  @override
  ConsumerState<SharedPostScreen> createState() => _SharedPostScreenState();
}

class _SharedPostScreenState extends ConsumerState<SharedPostScreen> {
  late Future<Post?> _load = _resolve();

  Future<Post?> _resolve() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.postModule,
          operation: BackendEndpoints.postFetchById,
          payload: {
            'id': widget.target.id,
            if (widget.target.relays.isNotEmpty) 'relays': widget.target.relays,
            '_priority': 'interactive',
          },
          retries: 0,
          timeout: const Duration(seconds: 30),
        );
    if (payload['found'] != true || payload['note'] is! Map) return null;
    return PostSerializer.fromJson({
      'note': (payload['note'] as Map).cast<String, Object?>(),
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      appBar: AppBar(
        backgroundColor: HyfaeTokens.bg,
        title: Text(l10n.sharedPostTitle, style: HyfaeText.title),
      ),
      body: Column(
        children: [
          Material(
            color: HyfaeTokens.surface,
            child: Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(l10n.sharedPostReadOnly, style: HyfaeText.bodySmall),
                  const SizedBox(height: HyfaeTokens.space2),
                  Wrap(
                    spacing: HyfaeTokens.space2,
                    children: [
                      FilledButton(
                        onPressed: widget.onCreateAccount,
                        child: Text(l10n.sharedPostCreateAccount),
                      ),
                      OutlinedButton(
                        onPressed: widget.onLogin,
                        child: Text(l10n.sharedPostLogin),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          Expanded(
            child: FutureBuilder<Post?>(
              future: _load,
              builder: (context, snapshot) {
                if (snapshot.connectionState != ConnectionState.done) {
                  return const Center(child: CircularProgressIndicator());
                }
                if (snapshot.hasError) {
                  return _SharedPostError(
                    message: l10n.sharedPostFetchFailed('${snapshot.error}'),
                    onRetry: () => setState(() => _load = _resolve()),
                  );
                }
                final post = snapshot.data;
                if (post == null) {
                  return _SharedPostError(
                    message: l10n.sharedPostNotFound,
                    onRetry: () => setState(() => _load = _resolve()),
                  );
                }
                return ListView(
                  children: [
                    PostCard(
                      post: post,
                      onOpen: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => PostScreen(postId: post.id),
                        ),
                      ),
                    ),
                  ],
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _SharedPostError extends StatelessWidget {
  const _SharedPostError({required this.message, required this.onRetry});
  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(message, style: HyfaeText.body, textAlign: TextAlign.center),
            const SizedBox(height: HyfaeTokens.space3),
            OutlinedButton(
              onPressed: onRetry,
              child: Text(AppLocalizations.of(context).commonRetry),
            ),
          ],
        ),
      ),
    );
  }
}
