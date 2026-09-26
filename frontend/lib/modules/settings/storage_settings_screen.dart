import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/providers/retention_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The Storage section of Settings (implicit-endorsement ticket 04):
/// RetroShare-style cache budgets — how many posts to keep per
/// followed friend and per subscribed tag, with a cached-post count
/// readout. Eviction itself runs in the backend (startup + scope
/// changes); this screen only reads and writes the budget knobs.
class StorageSettingsScreen extends ConsumerStatefulWidget {
  const StorageSettingsScreen({super.key});

  @override
  ConsumerState<StorageSettingsScreen> createState() =>
      _StorageSettingsScreenState();
}

class _StorageSettingsScreenState
    extends ConsumerState<StorageSettingsScreen> {
  late final TextEditingController _perFriend;
  late final TextEditingController _perTag;

  @override
  void initState() {
    super.initState();
    _perFriend = TextEditingController();
    _perTag = TextEditingController();
  }

  @override
  void dispose() {
    _perFriend.dispose();
    _perTag.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final int perFriend = int.tryParse(_perFriend.text.trim()) ?? 0;
    final int perTag = int.tryParse(_perTag.text.trim()) ?? 0;
    // Zero or negative values fall back to the backend's defaults
    // (100/200) — withDefaults() treats them as unset.
    try {
      await ref.read(retentionProvider.notifier).setDefaults(
            perFriend: perFriend,
            perTag: perTag,
          );
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Storage budgets saved')),
        );
      }
    } on Exception catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('Failed to save budgets: $e')),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AsyncValue<RetentionConfig> config = ref.watch(retentionProvider);

    return Scaffold(
      appBar: AppBar(title: const Text('Storage')),
      body: config.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (Object e, StackTrace _) => Center(
          child: Text('Could not load storage settings: $e'),
        ),
        data: (RetentionConfig cfg) {
          if (_perFriend.text.isEmpty) {
            _perFriend.text = cfg.perFriend.toString();
          }
          if (_perTag.text.isEmpty) {
            _perTag.text = cfg.perTag.toString();
          }
          return ListView(
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  'How many posts this node keeps cached. Older posts beyond '
                  'the budget are removed; your own posts and posts you have '
                  'rated or commented on are always kept.',
                  style: const TextStyle(color: HyfaeColors.textDim),
                ),
              ),
              _BudgetField(
                controller: _perFriend,
                label: 'Notes per followed author',
                hint: 'Newest posts and comments kept per follow',
              ),
              _BudgetField(
                controller: _perTag,
                label: 'Posts per subscribed tag',
                hint: 'Newest posts kept per tag you follow',
              ),
              Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  'Currently cached: ${cfg.storedPosts} posts',
                  style: const TextStyle(color: HyfaeColors.textDim),
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: FilledButton(
                  onPressed: _save,
                  child: const Text('Save'),
                ),
              ),
              const SizedBox(height: 32),
            ],
          );
        },
      ),
    );
  }
}

class _BudgetField extends StatelessWidget {
  const _BudgetField({
    required this.controller,
    required this.label,
    required this.hint,
  });

  final TextEditingController controller;
  final String label;
  final String hint;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
      child: TextField(
        controller: controller,
        keyboardType: TextInputType.number,
        decoration: InputDecoration(
          labelText: label,
          hintText: hint,
          border: const OutlineInputBorder(),
        ),
      ),
    );
  }
}
