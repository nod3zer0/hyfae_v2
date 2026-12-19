import 'dart:typed_data' show Uint8List;

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/providers/media_provider.dart';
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
  late final TextEditingController _aboutController;
  late final TextEditingController _websiteController;
  // The avatar's P2P identity (ticket 03's parity fix): cid/sha256
  // always, the Blossom mirror URL only when a server took the
  // upload. The URL controller stays only as profile.set's channel.
  String? _avatarCid;
  String? _avatarSha256;
  bool _loading = true;
  bool _saving = false;
  bool _uploadingAvatar = false;
  String? _error;
  late final ImagePicker _picker = ImagePicker();

  @override
  void initState() {
    super.initState();
    _nameController = TextEditingController();
    _avatarController = TextEditingController();
    _aboutController = TextEditingController();
    _websiteController = TextEditingController();
    _loadCurrent();
  }

  @override
  void dispose() {
    _nameController.dispose();
    _avatarController.dispose();
    _aboutController.dispose();
    _websiteController.dispose();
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
      _nameController.text = profile.nickname ?? '';
      _avatarController.text = profile.avatarUrl ?? '';
      _aboutController.text = profile.about ?? '';
      _websiteController.text = profile.website ?? '';
      _avatarCid = profile.avatarCid;
      _avatarSha256 = profile.avatarSha256;
    } catch (e) {
      if (mounted) {
        // l10n is read here, NOT before the awaits: this method runs
        // from initState, and an inherited lookup (AppLocalizations.of)
        // before initState completes throws the
        // dependOnInheritedWidget assertion — the editor crashed on
        // open until this moved behind the mounted guard.
        final AppLocalizations l10n = AppLocalizations.of(context);
        setState(() => _error = l10n.profileEditorLoadFailed(e.toString()));
      }
    } finally {
      if (mounted) {
        setState(() => _loading = false);
      }
    }
  }

  /// Picks one image for the avatar and uploads it through the media
  /// plane (identity-presentation ticket 03): the same tier split the
  /// composer uses — bytes on the browser (the picker's blob: path is
  /// unreadable otherwise), a path on native. The returned mirror URL
  /// fills the avatar field; a failed upload leaves the old value and
  /// says so — the editor never saves a picture that is not held.
  Future<void> _pickAvatar() async {
    if (_uploadingAvatar) return;
    final XFile? photo = await _picker.pickImage(
      source: ImageSource.gallery,
      maxWidth: 1024,
      maxHeight: 1024,
      imageQuality: 85,
    );
    if (photo == null) return;
    setState(() => _uploadingAvatar = true);
    try {
      final plane = ref.read(mediaPlaneProvider);
      final attachment = kIsWeb
          ? await plane.putBytes(
              Uint8List.fromList(await photo.readAsBytes()),
              mimeType: photo.mimeType,
            )
          : await plane.put(photo.path, mimeType: photo.mimeType);
      if (!mounted) return;
      // The same way posts ride (the owner's rule): the identity is
      // the attachment — cid/sha256 always, the Blossom mirror URL
      // only when a server took the upload. A missing URL is not a
      // failure: the avatar is P2P-resolvable and the kind-0 carries
      // the extensions.
      setState(() {
        _avatarController.text = attachment.url ?? '';
        _avatarCid = attachment.cid;
        _avatarSha256 = attachment.sha256;
      });
    } on Exception catch (err) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              AppLocalizations.of(
                context,
              ).profileEditorAvatarUploadFailed(err.toString()),
            ),
          ),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _uploadingAvatar = false);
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
        about: _aboutController.text.trim(),
        website: _websiteController.text.trim(),
        avatarCid: _avatarCid,
        avatarSha256: _avatarSha256,
      );
      if (!mounted) {
        return;
      }
      // Same rule as _loadCurrent: the l10n read sits behind the
      // mounted guard, never before the awaits.
      final AppLocalizations l10n = AppLocalizations.of(context);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.profileEditorSaved)));
      Navigator.of(context).pop();
    } catch (e) {
      if (mounted) {
        final AppLocalizations l10n = AppLocalizations.of(context);
        setState(() => _error = l10n.profileEditorSaveFailed(e.toString()));
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.profileEditorTitle)),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.all(16),
              children: <Widget>[
                Center(
                  // The avatar picker (identity-presentation ticket 03):
                  // tap the ring (or the badge) to pick one image — it
                  // uploads through the media plane (the composer's own
                  // tier split) and the returned mirror URL becomes the
                  // avatar value save writes into the kind-0.
                  child: Stack(
                    children: <Widget>[
                      AvatarWidget(
                        url: _avatarController.text.trim().isEmpty
                            ? null
                            : _avatarController.text.trim(),
                        avatarSha256: _avatarSha256,
                        avatarCid: _avatarCid,
                        radius: 40,
                        // The editor's live preview: what the user typed, or
                        // — while the box is empty — the same "no identity
                        // here" glyph the profile screen shows an identity
                        // that has no name, so the preview and the screen it
                        // previews agree. It used to draw a literal `?` in
                        // the circle: a punctuation mark standing where the
                        // answer will go. Radius 40 is the hero ring, which
                        // is also what the header now draws — the preview
                        // was previously a thinner ring than its own
                        // subject.
                        name: _nameController.text.trim(),
                      ),
                      Positioned(
                        right: 0,
                        bottom: 0,
                        child: _uploadingAvatar
                            ? const SizedBox(
                                width: 28,
                                height: 28,
                                child: Padding(
                                  padding: EdgeInsets.all(4),
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                ),
                              )
                            : IconButton.filledTonal(
                                iconSize: 18,
                                constraints: const BoxConstraints(),
                                padding: const EdgeInsets.all(6),
                                onPressed: _pickAvatar,
                                icon: const Icon(Icons.photo_camera),
                              ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: _nameController,
                  decoration: InputDecoration(
                    labelText: l10n.profileEditorNicknameLabel,
                    hintText: l10n.profileEditorNicknameHint,
                    border: const OutlineInputBorder(),
                  ),
                  onChanged: (_) => setState(() {}),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: _aboutController,
                  minLines: 3,
                  maxLines: 6,
                  decoration: InputDecoration(
                    labelText: l10n.profileEditorAboutLabel,
                    hintText: l10n.profileEditorAboutHint,
                    border: const OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: _websiteController,
                  keyboardType: TextInputType.url,
                  decoration: InputDecoration(
                    labelText: l10n.profileEditorWebsiteLabel,
                    hintText: l10n.profileEditorWebsiteHint,
                    border: const OutlineInputBorder(),
                  ),
                ),
                // The avatar URL field is deliberately gone (the
                // owner: confusing) — the camera badge on the ring is
                // the one door, and it carries the full attachment
                // identity (P2P + the Blossom mirror when configured).
                const SizedBox(height: 8),
                Text(
                  l10n.profileEditorKind0Note,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                if (_error != null) ...<Widget>[
                  const SizedBox(height: 16),
                  Text(
                    _error!,
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.error,
                    ),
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
                      : Text(l10n.commonSave),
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
  final String name = profile.nickname ?? '';
  final String url = profile.avatarUrl ?? '';
  if (name.isEmpty && url.isEmpty && (profile.avatarSha256 ?? '').isEmpty) {
    return null;
  }
  return Profile(
    pubkey: identity['pubkey'] as String,
    nickname: name.isEmpty ? null : name,
    avatarUrl: url.isEmpty ? null : url,
    about: profile.about,
    website: profile.website,
    avatarCid: profile.avatarCid,
    avatarSha256: profile.avatarSha256,
  );
}
