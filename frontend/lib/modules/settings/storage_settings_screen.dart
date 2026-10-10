import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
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
    // Captured before the await: ScaffoldMessenger.of(context) after an
    // un-awaited-failure would be reading a possibly-unmounted context, and
    // the strings have to come from the same frame either way.
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Zero or negative values fall back to the backend's defaults
    // (100/200) — withDefaults() treats them as unset.
    try {
      await ref.read(retentionProvider.notifier).setDefaults(
            perFriend: perFriend,
            perTag: perTag,
          );
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.storageBudgetsSaved)),
        );
      }
    } on Exception catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.storageSaveFailed('$e'))),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AsyncValue<RetentionConfig> config = ref.watch(retentionProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Scaffold(
      appBar: AppBar(title: Text(l10n.storageTitle)),
      body: config.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (Object e, StackTrace _) => Center(
          child: Text(l10n.storageLoadFailed('$e')),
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
                  l10n.storageIntro,
                  style: const TextStyle(color: HyfaeColors.textDim),
                ),
              ),
              _BudgetField(
                controller: _perFriend,
                label: l10n.storagePerFriendLabel,
                hint: l10n.storagePerFriendHint,
              ),
              _BudgetField(
                controller: _perTag,
                label: l10n.storagePerTagLabel,
                hint: l10n.storagePerTagHint,
              ),
              Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  // One plural phrase, not "prefix + number + noun": Czech
                  // picks one/few/many/other off the number itself, so the
                  // noun has to live inside the same ICU message.
                  l10n.storageCachedPosts(cfg.storedPosts),
                  style: const TextStyle(color: HyfaeColors.textDim),
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: FilledButton(
                  onPressed: _save,
                  child: Text(l10n.commonSave),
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
