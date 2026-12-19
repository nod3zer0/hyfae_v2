import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/feed/widgets/post_card.dart';
import '../models/post.dart';
import '../providers/media_provider.dart';
import '../theme/app_theme.dart';

/// Images selected for an event or comment. Existing attachments survive an
/// edit without re-upload; new picks cross the media plane once and cache their
/// content-addressed identity for retries after a failed parent command.
class ImageAttachmentsController extends ChangeNotifier {
  ImageAttachmentsController({
    ImagePicker? picker,
    List<MediaAttachment> initial = const [],
    bool? bytesMode,
  }) : _picker = picker ?? ImagePicker(),
       _existing = List<MediaAttachment>.of(initial),
       _bytesMode = bytesMode ?? kIsWeb;

  final ImagePicker _picker;
  final bool _bytesMode;
  final List<MediaAttachment> _existing;
  final List<XFile> _picked = [];
  final Map<String, Uint8List> _bytes = {};
  final Map<String, MediaAttachment> _uploaded = {};

  bool get bytesMode => _bytesMode;
  int get length => _existing.length + _picked.length;
  bool get hasContent => length > 0;

  Future<void> pickImages() async {
    final images = await _picker.pickMultiImage(
      maxWidth: 2048,
      maxHeight: 2048,
      imageQuality: 85,
    );
    for (final file in images) {
      if (_bytesMode) _bytes[file.path] = await file.readAsBytes();
      _picked.add(file);
    }
    if (images.isNotEmpty) notifyListeners();
  }

  MediaAttachment existingAt(int index) => _existing[index];
  XFile pickedAt(int index) => _picked[index - _existing.length];
  Uint8List bytesFor(XFile file) => _bytes[file.path]!;

  void remove(int index) {
    if (index < _existing.length) {
      _existing.removeAt(index);
    } else {
      final pickedIndex = index - _existing.length;
      final file = _picked.removeAt(pickedIndex);
      _bytes.remove(file.path);
      _uploaded.remove(file.path);
    }
    notifyListeners();
  }

  Future<List<MediaAttachment>> upload(MediaPlane plane) async {
    final attachments = <MediaAttachment>[..._existing];
    for (final file in _picked) {
      final cached = _uploaded[file.path];
      if (cached != null) {
        attachments.add(cached);
        continue;
      }
      final attachment = _bytesMode
          ? await plane.putBytes(bytesFor(file), mimeType: file.mimeType)
          : await plane.put(file.path, mimeType: file.mimeType);
      _uploaded[file.path] = attachment;
      attachments.add(attachment);
    }
    return attachments;
  }

  void clear() {
    _existing.clear();
    _picked.clear();
    _bytes.clear();
    _uploaded.clear();
    notifyListeners();
  }
}

/// Gallery button plus removable thumbnails. Upload deliberately stays in the
/// parent submit path so a failed media.put prevents an incomplete post.
class ImageAttachmentField extends StatelessWidget {
  const ImageAttachmentField({
    super.key,
    required this.controller,
    this.enabled = true,
  });

  final ImageAttachmentsController controller;
  final bool enabled;

  Future<void> _pick(BuildContext context) async {
    try {
      await controller.pickImages();
    } catch (error) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            AppLocalizations.of(context).mediaPickerFailed('$error'),
          ),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (controller.hasContent) ...[
            SizedBox(
              height: 80,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: controller.length,
                separatorBuilder: (_, _) => const SizedBox(width: 6),
                itemBuilder: (context, index) {
                  final isExisting = index < controller._existing.length;
                  final child = isExisting
                      ? PlaneResolvedMedia(
                          media: controller.existingAt(index),
                          width: 80,
                          height: 80,
                        )
                      : controller.bytesMode
                      ? Image.memory(
                          controller.bytesFor(controller.pickedAt(index)),
                          width: 80,
                          height: 80,
                          fit: BoxFit.cover,
                        )
                      : Image.file(
                          File(controller.pickedAt(index).path),
                          width: 80,
                          height: 80,
                          fit: BoxFit.cover,
                        );
                  return Stack(
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(
                          HyfaeTokens.radiusSm,
                        ),
                        child: child,
                      ),
                      Positioned(
                        top: 0,
                        right: 0,
                        child: IconButton(
                          visualDensity: VisualDensity.compact,
                          tooltip: l10n.dmRemoveAttachment,
                          onPressed: enabled
                              ? () => controller.remove(index)
                              : null,
                          icon: const Icon(Icons.close, size: 16),
                        ),
                      ),
                    ],
                  );
                },
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
          ],
          OutlinedButton.icon(
            onPressed: enabled ? () => _pick(context) : null,
            icon: const Icon(Icons.image_outlined),
            label: Text(l10n.composeGalleryButton),
          ),
        ],
      ),
    );
  }
}
