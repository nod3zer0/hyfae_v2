import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/tag_selection_field.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'circle_service.dart';

/// The circle composer, in one of two shapes:
///
/// - [CircleComposerScreen.circle] posts to a shared circle: text,
///   tags, images. Each image crosses `circle.putMedia` (the backend
///   encrypts under the epoch key before storing) and the returned
///   descriptors ride `circle.post` — never the ordinary media.put,
///   which would stage the plaintext on a public op.
/// - [CircleComposerScreen.local] publishes through
///   `circle.publishLocal` with raw bytes only: the backend encrypts
///   each attachment under its own per-media key. Recipients come from
///   the selected local group; the composer shows the count, the
///   payload names nobody, so no recipient learns the full list.
class CircleComposerScreen extends ConsumerStatefulWidget {
  const CircleComposerScreen.circle({
    super.key,
    required this.circleId,
    required this.circleName,
    this.pickerOverride,
  }) : recipients = const [],
       _local = false;

  const CircleComposerScreen.local({
    super.key,
    required String groupId,
    required String groupName,
    required this.recipients,
    this.pickerOverride,
  }) : circleId = groupId,
       circleName = groupName,
       _local = true;

  final String circleId;
  final String circleName;
  final List<String> recipients;
  final bool _local;

  /// Test seam: injects the picker so a widget test can drive the
  /// gallery flow without platform channels (compose_screen's
  /// pickerOverride pattern).
  final ImagePicker? pickerOverride;

  @override
  ConsumerState<CircleComposerScreen> createState() =>
      _CircleComposerScreenState();
}

class _CircleComposerScreenState extends ConsumerState<CircleComposerScreen> {
  final _content = TextEditingController();
  final _tags = <String>[];
  late final ImagePicker _picker = widget.pickerOverride ?? ImagePicker();
  final List<XFile> _media = [];
  final Map<String, Uint8List> _pickedBytes = {};
  bool _sending = false;
  String? _error;

  /// The web tier's picker answers blob: URLs whose bytes live only in
  /// the browser's blob store; the bytes come out once here, and the
  /// preview and the upload both consume this cache. Mirrors
  /// compose_screen's tier split.
  static bool readBytesOnPick = kIsWeb;

  @override
  void dispose() {
    _content.dispose();
    super.dispose();
  }

  bool get _hasContent => _content.text.trim().isNotEmpty;

  Future<void> _pickImages() async {
    try {
      final images = await _picker.pickMultiImage(
        maxWidth: 2048,
        maxHeight: 2048,
        imageQuality: 85,
      );
      for (final XFile file in images) {
        if (readBytesOnPick) _pickedBytes[file.path] = await file.readAsBytes();
        _media.add(file);
      }
      if (images.isNotEmpty && mounted) setState(() {});
    } catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    }
  }

  void _removeMedia(int index) {
    setState(() {
      _pickedBytes.remove(_media[index].path);
      _media.removeAt(index);
    });
  }

  Future<void> _submit() async {
    final l10n = AppLocalizations.of(context);
    if (!_hasContent) {
      setState(() => _error = l10n.circlesComposeContentLabel);
      return;
    }
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final CircleService service = ref.read(circleServiceProvider);
      if (widget._local) {
        final List<LocalMediaInput> inputs = [];
        for (final XFile file in _media) {
          final Uint8List? cached = _pickedBytes[file.path];
          inputs.add(
            LocalMediaInput(
              bytes: cached ?? await file.readAsBytes(),
              name: file.name,
              mimeType: file.mimeType ?? 'application/octet-stream',
            ),
          );
        }
        await service.publishLocal(
          groupId: widget.circleId,
          groupName: widget.circleName,
          recipients: widget.recipients,
          content: _content.text.trim(),
          tags: List<String>.of(_tags),
          media: inputs,
        );
      } else {
        final List<CircleMediaDescriptor> descriptors = [];
        for (final XFile file in _media) {
          final Uint8List? cached = _pickedBytes[file.path];
          final Uint8List bytes = cached ?? await file.readAsBytes();
          try {
            descriptors.add(
              await service.putMedia(
                circleId: widget.circleId,
                bytes: Uint8ListBytes(bytes),
                mimeType: file.mimeType ?? 'application/octet-stream',
                name: file.name,
              ),
            );
          } catch (error) {
            throw Exception(l10n.circlesComposeUploadFailed('$error'));
          }
        }
        await service.post(
          circleId: widget.circleId,
          content: _content.text.trim(),
          tags: List<String>.of(_tags),
          media: descriptors,
        );
      }
      if (mounted) Navigator.of(context).pop(true);
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.circlesComposeTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: [
          Text(
            widget._local
                ? l10n.circlesComposeAudienceLocal(widget.circleName)
                : l10n.circlesComposeAudienceShared(widget.circleName),
            style: HyfaeText.heading,
          ),
          if (widget._local) ...[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              l10n.circlesComposeRecipientCount(widget.recipients.length),
              style: HyfaeText.caption,
            ),
          ],
          const SizedBox(height: HyfaeTokens.space3),
          TextField(
            controller: _content,
            minLines: 4,
            maxLines: 10,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(
              labelText: l10n.circlesComposeContentLabel,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space3),
          TagSelectionField(
            selectedTags: _tags,
            onChanged: (tags) => setState(() {
              _tags
                ..clear()
                ..addAll(tags);
            }),
            addButtonLabel: l10n.circlesComposeAddTags,
            searchHint: l10n.circlesComposeAddTags,
          ),
          const SizedBox(height: HyfaeTokens.space3),
          OutlinedButton.icon(
            onPressed: _sending ? null : _pickImages,
            icon: const Icon(Icons.image_outlined),
            label: Text(l10n.circlesComposeAddImages),
          ),
          if (_media.isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
            SizedBox(
              height: 80,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: _media.length,
                separatorBuilder: (_, _) =>
                    const SizedBox(width: HyfaeTokens.space2),
                itemBuilder: (context, index) {
                  final XFile file = _media[index];
                  final Uint8List? bytes = _pickedBytes[file.path];
                  return Stack(
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(
                          HyfaeTokens.radiusSm,
                        ),
                        // The bytes arm renders the same bytes the
                        // upload sends; Image.file asserts on a tier
                        // with no files (the web tier's blob: URL
                        // names a browser blob, not a path).
                        child: bytes != null
                            ? Image.memory(
                                bytes,
                                width: 80,
                                height: 80,
                                fit: BoxFit.cover,
                              )
                            : Image.file(
                                File(file.path),
                                width: 80,
                                height: 80,
                                fit: BoxFit.cover,
                              ),
                      ),
                      Positioned(
                        top: 0,
                        right: 0,
                        child: IconButton(
                          visualDensity: VisualDensity.compact,
                          tooltip: l10n.circlesComposeRemoveImage,
                          onPressed: _sending
                              ? null
                              : () => _removeMedia(index),
                          icon: const Icon(Icons.close, size: 16),
                        ),
                      ),
                    ],
                  );
                },
              ),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space3),
          if (_error != null) ...[
            CopyableErrorText(_error!),
            const SizedBox(height: HyfaeTokens.space3),
          ],
          FilledButton.icon(
            onPressed: _sending || !_hasContent ? null : _submit,
            icon: _sending
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.lock_outline),
            label: Text(l10n.circlesComposePublish),
          ),
        ],
      ),
    );
  }
}
