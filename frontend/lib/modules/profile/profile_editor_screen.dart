import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../src/core/identity/identity_provider.dart';
import 'profile_service.dart';

/// The profile editor (kind-0-profiles ticket 03): nickname and avatar
/// URL for self, written through `profile.set` (local commit + async
/// kind-0 publish on the backend). Replaces the "Profile editor
/// coming soon" snackbar the settings screen answered with.
class ProfileEditorScreen extends ConsumerStatefulWidget {
  const ProfileEditorScreen({super.key});

  @override
  ConsumerState<ProfileEditorScreen> createState() =>
      _ProfileEditorScreenState();
}

class _ProfileEditorScreenState extends ConsumerState<ProfileEditorScreen> {
  late final TextEditingController _nameController;
  late final TextEditingController _avatarController;
  bool _loading = true;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _nameController = TextEditingController();
    _avatarController = TextEditingController();
    _loadCurrent();
  }

  @override
  void dispose() {
    _nameController.dispose();
    _avatarController.dispose();
    super.dispose();
  }

  Future<void> _loadCurrent() async {
    try {
      final identity = await ref.read(identityProvider.future);
      final profile = await ProfileService.get(
        engine: ref.read(engineProvider),
        pubkey: identity['pubkey'] as String,
      );
      if (!mounted) {
        return;
      }
      _nameController.text = profile.name;
      _avatarController.text = profile.avatarUrl;
    } catch (e) {
      if (mounted) {
        setState(() => _error = 'Could not load current profile: $e');
      }
    } finally {
      if (mounted) {
        setState(() => _loading = false);
      }
    }
  }

  Future<void> _save() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await ProfileService.set(
        engine: ref.read(engineProvider),
        name: _nameController.text.trim(),
        avatarUrl: _avatarController.text.trim(),
      );
      if (!mounted) {
        return;
      }
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Profile saved and published')),
      );
      Navigator.of(context).pop();
    } catch (e) {
      if (mounted) {
        setState(() => _error = 'Save failed: $e');
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Edit Profile')),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.all(16),
              children: <Widget>[
                Center(
                  child: AvatarWidget(
                    url: _avatarController.text.trim().isEmpty
                        ? null
                        : _avatarController.text.trim(),
                    radius: 40,
                    // The editor's live preview initials: what the user
                    // typed, or the fallback initial while empty.
                    initials: _nameController.text.trim().isEmpty
                        ? '?'
                        : _nameController.text.trim().substring(0, 1).toUpperCase(),
                  ),
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: _nameController,
                  decoration: const InputDecoration(
                    labelText: 'Nickname',
                    hintText: 'The name other users see',
                    border: OutlineInputBorder(),
                  ),
                  onChanged: (_) => setState(() {}),
                ),
                const SizedBox(height: 16),
                TextField(
                  controller: _avatarController,
                  decoration: const InputDecoration(
                    labelText: 'Avatar URL',
                    hintText: 'https://example.com/me.png',
                    border: OutlineInputBorder(),
                  ),
                  onChanged: (_) => setState(() {}),
                ),
                const SizedBox(height: 8),
                Text(
                  'Your profile is published as a standard Nostr kind-0 '
                  'event — any Nostr client will show it.',
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                if (_error != null) ...<Widget>[
                  const SizedBox(height: 16),
                  Text(
                    _error!,
                    style: TextStyle(color: Theme.of(context).colorScheme.error),
                  ),
                ],
                const SizedBox(height: 24),
                FilledButton(
                  onPressed: _saving ? null : _save,
                  child: _saving
                      ? const SizedBox(
                          height: 20,
                          width: 20,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Text('Save'),
                ),
              ],
            ),
    );
  }
}

/// Self's stored profile as a [Profile] — the own-profile screen's
/// header and any other reader of "who am I, as displayed".
/// Null-shaped when nothing was ever set.
Future<Profile?> ownProfile(Ref ref) async {
  final identity = await ref.read(identityProvider.future);
  final profile = await ProfileService.get(
    engine: ref.read(engineProvider),
    pubkey: identity['pubkey'] as String,
  );
  if (profile.name.isEmpty && profile.avatarUrl.isEmpty) {
    return null;
  }
  return Profile(
    pubkey: identity['pubkey'] as String,
    nickname: profile.name.isEmpty ? null : profile.name,
    avatarUrl: profile.avatarUrl.isEmpty ? null : profile.avatarUrl,
  );
}
