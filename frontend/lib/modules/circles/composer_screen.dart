import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../shared/widgets/tag_selection_field.dart';
import '../events/event_picker_screen.dart';
import '../events/location_picker_screen.dart';
import '../feed/post_language_provider.dart';
import 'circle_models.dart';
import 'circle_providers.dart';
import 'circle_service.dart';

/// Rich encrypted composer for a shared circle or a local recipient group.
/// Every attachment is uploaded through the circle media path, never the
/// public media.put path. Metadata and translations live in ciphertext.
class CircleComposerScreen extends ConsumerStatefulWidget {
  const CircleComposerScreen.circle({
    super.key,
    required this.circleId,
    required this.circleName,
    this.parentPost,
    this.boostPost,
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
       parentPost = null,
       boostPost = null,
       _local = true;

  final String circleId;
  final String circleName;
  final List<String> recipients;
  final CirclePost? parentPost;
  final CirclePost? boostPost;
  final bool _local;
  final ImagePicker? pickerOverride;

  @override
  ConsumerState<CircleComposerScreen> createState() =>
      _CircleComposerScreenState();
}

class _TranslationDraft {
  _TranslationDraft(this.lang);

  final String lang;
  final TextEditingController controller = TextEditingController();
}

class _CircleComposerScreenState extends ConsumerState<CircleComposerScreen> {
  final _content = TextEditingController();
  final _tags = <String>[];
  final _mentions = PersonMentionsController();
  final _translations = <_TranslationDraft>[];
  late final ImagePicker _picker = widget.pickerOverride ?? ImagePicker();
  final List<XFile> _media = [];
  final Map<String, Uint8List> _pickedBytes = {};
  String? _language;
  String? _placeGeohash;
  LocalEvent? _mentionedEvent;
  bool _sending = false;
  String? _error;

  static bool readBytesOnPick = kIsWeb;

  @override
  void initState() {
    super.initState();
    _language = ref.read(postLanguageProvider);
  }

  @override
  void dispose() {
    _content.dispose();
    _mentions.dispose();
    for (final translation in _translations) {
      translation.controller.dispose();
    }
    super.dispose();
  }

  bool get _hasContent => _content.text.trim().isNotEmpty;

  List<CircleTranslation> get _translationPayload => [
    for (final translation in _translations)
      if (translation.controller.text.trim().isNotEmpty)
        CircleTranslation(
          lang: translation.lang,
          content: translation.controller.text.trim(),
        ),
  ];

  Future<void> _cache(XFile file) async {
    if (readBytesOnPick) _pickedBytes[file.path] = await file.readAsBytes();
  }

  Future<void> _pickImages() async {
    try {
      final images = await _picker.pickMultiImage(
        maxWidth: 2048,
        maxHeight: 2048,
        imageQuality: 85,
      );
      for (final file in images) {
        await _cache(file);
        _media.add(file);
      }
      if (images.isNotEmpty && mounted) setState(() {});
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    }
  }

  Future<void> _takePhoto() async {
    try {
      final file = await _picker.pickImage(
        source: ImageSource.camera,
        maxWidth: 2048,
        maxHeight: 2048,
        imageQuality: 85,
      );
      if (file == null) return;
      await _cache(file);
      if (mounted) setState(() => _media.add(file));
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    }
  }

  Future<void> _pickVideo() async {
    try {
      final file = await _picker.pickVideo(source: ImageSource.gallery);
      if (file == null) return;
      await _cache(file);
      if (mounted) setState(() => _media.add(file));
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    }
  }

  void _removeMedia(int index) {
    setState(() {
      _pickedBytes.remove(_media[index].path);
      _media.removeAt(index);
    });
  }

  bool _isVideo(XFile file) {
    final mime = file.mimeType ?? '';
    return mime.startsWith('video/') ||
        RegExp(
          r'\.(mp4|mov|webm|mkv)$',
          caseSensitive: false,
        ).hasMatch(file.name);
  }

  String _mimeType(XFile file) {
    if (file.mimeType != null && file.mimeType!.isNotEmpty) {
      return file.mimeType!;
    }
    if (_isVideo(file)) return 'video/mp4';
    final ext = file.name.split('.').last.toLowerCase();
    return switch (ext) {
      'png' => 'image/png',
      'webp' => 'image/webp',
      'gif' => 'image/gif',
      _ => 'image/jpeg',
    };
  }

  Future<void> _addPlace() async {
    final selection = await Navigator.of(context).push<EventLocationSelection>(
      MaterialPageRoute(builder: (_) => const LocationPickerScreen()),
    );
    if (selection != null && mounted) {
      setState(() => _placeGeohash = selection.geohash);
    }
  }

  Future<void> _mentionEvent() async {
    final event = await Navigator.of(context).push<LocalEvent>(
      MaterialPageRoute(builder: (_) => const EventPickerScreen()),
    );
    if (event != null && mounted) setState(() => _mentionedEvent = event);
  }

  void _addTranslation() {
    final used = <String?>{
      _language,
      for (final translation in _translations) translation.lang,
    };
    final lang = kComposerLanguages.firstWhere(
      (lang) => lang != null && !used.contains(lang),
      orElse: () => null,
    );
    if (lang == null) return;
    setState(() => _translations.add(_TranslationDraft(lang)));
  }

  Future<List<CircleMediaDescriptor>> _uploadSharedMedia(
    CircleService service,
    AppLocalizations l10n,
  ) async {
    final descriptors = <CircleMediaDescriptor>[];
    for (final file in _media) {
      final bytes = _pickedBytes[file.path] ?? await file.readAsBytes();
      try {
        descriptors.add(
          await service.putMedia(
            circleId: widget.circleId,
            bytes: Uint8ListBytes(bytes),
            mimeType: _mimeType(file),
            name: file.name,
          ),
        );
      } catch (error) {
        throw Exception(l10n.circlesComposeUploadFailed('$error'));
      }
    }
    return descriptors;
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
      final service = ref.read(circleServiceProvider);
      final lang = _language ?? '';
      final translations = _translationPayload;
      if (widget._local) {
        final inputs = <LocalMediaInput>[];
        for (final file in _media) {
          inputs.add(
            LocalMediaInput(
              bytes: _pickedBytes[file.path] ?? await file.readAsBytes(),
              name: file.name,
              mimeType: _mimeType(file),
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
          lang: lang,
          translations: translations,
          mentionPubkeys: _mentions.pubkeys,
          geohash: _placeGeohash ?? '',
          eventCoordinate: _mentionedEvent?.coordinate ?? '',
        );
      } else {
        final descriptors = await _uploadSharedMedia(service, l10n);
        if (widget.parentPost != null) {
          await service.comment(
            circleId: widget.circleId,
            parentId: widget.parentPost!.id,
            content: _content.text.trim(),
            tags: List<String>.of(_tags),
            media: descriptors,
            lang: lang,
            translations: translations,
            mentionPubkeys: _mentions.pubkeys,
            geohash: _placeGeohash ?? '',
            eventCoordinate: _mentionedEvent?.coordinate ?? '',
          );
        } else if (widget.boostPost != null) {
          await service.boost(
            circleId: widget.circleId,
            postId: widget.boostPost!.id,
            content: _content.text.trim(),
            tags: List<String>.of(_tags),
            media: descriptors,
            lang: lang,
            translations: translations,
            mentionPubkeys: _mentions.pubkeys,
            geohash: _placeGeohash ?? '',
            eventCoordinate: _mentionedEvent?.coordinate ?? '',
          );
        } else {
          await service.post(
            circleId: widget.circleId,
            content: _content.text.trim(),
            tags: List<String>.of(_tags),
            media: descriptors,
            lang: lang,
            translations: translations,
            mentionPubkeys: _mentions.pubkeys,
            geohash: _placeGeohash ?? '',
            eventCoordinate: _mentionedEvent?.coordinate ?? '',
          );
        }
      }
      ref.read(postLanguageProvider.notifier).select(_language);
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
    final title = widget.parentPost != null
        ? l10n.circlesCommentTitle
        : widget.boostPost != null
        ? l10n.circlesQuoteTitle
        : l10n.circlesComposeTitle;
    return Scaffold(
      appBar: AppBar(title: Text(title)),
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
          if (widget.parentPost != null || widget.boostPost != null) ...[
            const SizedBox(height: HyfaeTokens.space3),
            Container(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              color: HyfaeTokens.surfaceHigh,
              child: Text(
                (widget.parentPost ?? widget.boostPost)!.body,
                maxLines: 4,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.bodySmall,
              ),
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
          const SizedBox(height: HyfaeTokens.space2),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: [
              ActionChip(
                avatar: const Icon(Icons.translate, size: 16),
                label: Text(
                  _language?.toUpperCase() ?? l10n.composerLanguageUnspecified,
                ),
                onPressed: () =>
                    setState(() => _language = nextComposerLanguage(_language)),
              ),
              ActionChip(
                avatar: const Icon(Icons.add, size: 16),
                label: Text(l10n.composeAddTranslation),
                onPressed: _addTranslation,
              ),
            ],
          ),
          for (var i = 0; i < _translations.length; i++) ...[
            const SizedBox(height: HyfaeTokens.space3),
            TextField(
              controller: _translations[i].controller,
              minLines: 3,
              maxLines: 8,
              decoration: InputDecoration(
                labelText:
                    '${l10n.composeAddTranslation} (${_translations[i].lang})',
                suffixIcon: IconButton(
                  icon: const Icon(Icons.close),
                  onPressed: () => setState(() {
                    _translations.removeAt(i).controller.dispose();
                  }),
                ),
              ),
            ),
          ],
          const SizedBox(height: HyfaeTokens.space3),
          PersonMentionsBar(controller: _mentions, textController: _content),
          Wrap(
            children: [
              TextButton.icon(
                onPressed: _addPlace,
                icon: const Icon(Icons.place_outlined, size: 16),
                label: Text(l10n.composeAddPlace),
              ),
              TextButton.icon(
                onPressed: _mentionEvent,
                icon: const Icon(Icons.event_available, size: 16),
                label: Text(l10n.composeMentionEvent),
              ),
            ],
          ),
          if (_placeGeohash != null)
            InputChip(
              label: Text('Geohash: $_placeGeohash'),
              onDeleted: () => setState(() => _placeGeohash = null),
            ),
          if (_mentionedEvent != null)
            InputChip(
              avatar: const Icon(Icons.event_available, size: 16),
              label: Text(_mentionedEvent!.title),
              onDeleted: () => setState(() => _mentionedEvent = null),
            ),
          TagSelectionField(
            selectedTags: _tags,
            onChanged: (tags) => setState(() {
              _tags
                ..clear()
                ..addAll(tags);
            }),
            addButtonLabel: l10n.circlesComposeAddTags,
            searchHint: l10n.circlesComposeAddTags,
            allowAliases: true,
          ),
          const SizedBox(height: HyfaeTokens.space3),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space1,
            children: [
              OutlinedButton.icon(
                onPressed: _sending ? null : _pickImages,
                icon: const Icon(Icons.image_outlined),
                label: Text(l10n.composeGalleryButton),
              ),
              OutlinedButton.icon(
                onPressed: _sending ? null : _takePhoto,
                icon: const Icon(Icons.camera_alt_outlined),
                label: Text(l10n.composeCameraButton),
              ),
              OutlinedButton.icon(
                onPressed: _sending ? null : _pickVideo,
                icon: const Icon(Icons.videocam_outlined),
                label: Text(l10n.composeVideoButton),
              ),
            ],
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
                  final file = _media[index];
                  final bytes = _pickedBytes[file.path];
                  return Stack(
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(
                          HyfaeTokens.radiusSm,
                        ),
                        child: _isVideo(file)
                            ? Container(
                                width: 80,
                                height: 80,
                                color: HyfaeTokens.surfaceHigh,
                                child: const Icon(Icons.videocam_outlined),
                              )
                            : bytes != null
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
