import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/related_posts_rail.dart';
import '../../shared/providers/media_provider.dart';
import '../../shared/providers/topic_provider.dart';
import 'model_download_provider.dart';
import 'post_language_provider.dart';
import 'suggest_tags_provider.dart';
import 'twitter_feed_provider.dart';
import 'widgets/tag_alias_sheet.dart';

class TwitterComposeScreen extends ConsumerStatefulWidget {
  const TwitterComposeScreen({super.key, this.translateOf});

  /// The post being translated (i18n ticket 06, scope 6): set when the
  /// composer was opened through "Translate this post" on one of the
  /// viewer's own posts. Prefills the content with the source text
  /// (the author is translating, not starting over), pins the new
  /// post's translateOf to the source's id, and defaults the language
  /// chip to a DIFFERENT language than the source's — an edition in
  /// the same language as its original is noise on the wire.
  final Post? translateOf;

  @override
  ConsumerState<TwitterComposeScreen> createState() =>
      _TwitterComposeScreenState();
}

class _TwitterComposeScreenState extends ConsumerState<TwitterComposeScreen> {
  final TextEditingController _contentController = TextEditingController();
  final TextEditingController _tagSearchController = TextEditingController();
  final TextEditingController _mentionController = TextEditingController();
  bool _posting = false;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;
  final List<String> _selectedTags = [];
  bool _showTagSearch = false;
  bool _showMention = false;

  final List<XFile> _selectedMedia = [];
  final ImagePicker _picker = ImagePicker();

  @override
  void dispose() {
    _contentController.dispose();
    _tagSearchController.dispose();
    _mentionController.dispose();
    super.dispose();
  }

  @override
  void initState() {
    super.initState();
    // "Translate this" prefill (scope 6): the source text as the
    // starting draft, and the language chip defaulted to the other
    // language we ship — the source's own language would create an
    // edition that says nothing new.
    final Post? source = widget.translateOf;
    if (source != null) {
      _contentController.text = source.content;
      _selectedTags.addAll(source.tags);
      final String? sourceLang =
          (source.lang == null || source.lang!.isEmpty) ? null : source.lang;
      final String next = switch (sourceLang) {
        'cs' => 'en',
        _ => 'cs',
      };
      // Session-only, not select(): select persists the choice as the
      // author's new default, and a translation session must not
      // silently change the default for every later post.
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          ref.read(postLanguageProvider.notifier).selectForSession(next);
        }
      });
    }
    // The browser tier's one-time prompt check rides the first compose
    // open (native stays idle — delivery is the app bundle there).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        unawaited(
            ref.read(modelDownloadProvider.notifier).checkOffer());
      }
    });
  }

  void _addTag(String tag) {
    final normalized = tag.trim().toLowerCase();
    if (normalized.isNotEmpty && !_selectedTags.contains(normalized)) {
      setState(() {
        _selectedTags.add(normalized);
        _tagSearchController.clear();
        _showTagSearch = false;
      });
    }
  }

  void _removeTag(String tag) {
    setState(() => _selectedTags.remove(tag));
  }

  /// The draft changed: re-ask for suggestions against the newest
  /// content. Debounced inside the provider (one ask per settled
  /// draft), so every keystroke can call this freely.
  void _onDraftChanged() {
    unawaited(
      ref.read(tagSuggestProvider.notifier).suggest(
            _contentController.text,
            List<String>.of(_selectedTags),
          ),
    );
  }

  /// A suggested tag was tapped: add it to the draft and tell the
  /// provider, so it vanishes from the row now and from any answer
  /// still in flight (the op's exclusion rode the older tag list).
  void _acceptSuggestion(String tag) {
    _addTag(tag);
    ref.read(tagSuggestProvider.notifier).accepted(tag);
    _onDraftChanged();
  }

  /// The one-time model download prompt (spec decision 4's honesty
  /// rule): what is being downloaded, how big, that it stays local —
  /// then download / not-now. The failed state offers a retry.
  Widget _buildModelPrompt(
      AppLocalizations l10n, ModelDownloadPhase phase) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: phase == ModelDownloadPhase.failed
              ? HyfaeColors.red
              : HyfaeColors.borderActive,
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.modelDownloadTitle,
            style: const TextStyle(
              color: HyfaeColors.text,
              fontSize: 13,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            phase == ModelDownloadPhase.failed
                ? l10n.modelDownloadFailed
                : l10n.modelDownloadBody,
            style: const TextStyle(
              color: HyfaeColors.textMuted,
              fontSize: 11,
              height: 1.4,
            ),
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              if (phase == ModelDownloadPhase.downloading)
                const SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              else ...[
                TextButton(
                  onPressed: () =>
                      ref.read(modelDownloadProvider.notifier).download(),
                  child: Text(l10n.modelDownloadNow),
                ),
                TextButton(
                  onPressed: () => ref.read(modelDownloadProvider.notifier).skip(),
                  child: Text(l10n.modelDownloadSkip),
                ),
              ],
            ],
          ),
        ],
      ),
    );
  }

  /// The composer's language chip (i18n ticket 03): tap cycles
  /// cs -> en -> unspecified -> cs. The set is what we ship strings
  /// for (plus the honest unspecified), so the chip never asserts a
  /// language the app cannot itself render — a wider palette comes
  /// with a picker when a real need names one.
  Widget _buildLanguageChip(AppLocalizations l10n) {
    // The choice is provider state, not local: it persists across
    // posts, so the last choice is the next default.
    final String? lang = ref.watch(postLanguageProvider);
    final String label = switch (lang) {
      'cs' => 'CS',
      'en' => 'EN',
      _ => l10n.composerLanguageUnspecified,
    };
    return Tooltip(
      message: l10n.composerLanguageLabel,
      child: InkWell(
        onTap: () {
          final String? next = switch (lang) {
            'cs' => 'en',
            'en' => null,
            _ => 'cs',
          };
          ref.read(postLanguageProvider.notifier).select(next);
        },
        borderRadius: BorderRadius.circular(8),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
          decoration: BoxDecoration(
            color: lang == null ? HyfaeColors.card : HyfaeColors.accentDim,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: lang == null ? HyfaeColors.border : HyfaeColors.accent,
              width: 0.5,
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.translate,
                size: 14,
                color: lang == null ? HyfaeColors.textMuted : HyfaeColors.accent,
              ),
              const SizedBox(width: 4),
              Text(
                label,
                style: TextStyle(
                  fontSize: 11,
                  color: lang == null ? HyfaeColors.textMuted : HyfaeColors.accent,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _pickImages() async {
    final images = await _picker.pickMultiImage(
      maxWidth: 2048,
      maxHeight: 2048,
      imageQuality: 85,
    );
    if (images.isNotEmpty) {
      setState(() => _selectedMedia.addAll(images));
    }
  }

  Future<void> _takePhoto() async {
    final photo = await _picker.pickImage(
      source: ImageSource.camera,
      maxWidth: 2048,
      maxHeight: 2048,
      imageQuality: 85,
    );
    if (photo != null) {
      setState(() => _selectedMedia.add(photo));
    }
  }

  Future<void> _pickVideo() async {
    final video = await _picker.pickVideo(source: ImageSource.gallery);
    if (video != null) {
      setState(() => _selectedMedia.add(video));
    }
  }

  static const _videoExtensions = <String>{
    '.mp4', '.mov', '.webm', '.mkv', '.avi', '.m4v',
  };

  bool _isVideoFile(XFile file) {
    final path = file.path.toLowerCase();
    return _videoExtensions.any(path.endsWith);
  }

  void _removeMedia(int index) {
    setState(() => _selectedMedia.removeAt(index));
  }

  /// Stores each attached file through the media plane (media.put: the
  /// content-addressed store, pinned as an own upload) and returns the
  /// attachment identities post.create folds into NIP-92 imeta tags.
  /// A failed upload stops the post — posting the caption without the
  /// media the user attached is the silent-loss bug this replaced.
  Future<List<MediaAttachment>> _uploadMedia() async {
    if (_selectedMedia.isEmpty) return const [];

    final plane = ref.read(mediaPlaneProvider);
    final List<MediaAttachment> attachments = <MediaAttachment>[];
    for (final XFile file in _selectedMedia) {
      final MediaAttachment attachment = await plane.put(
        file.path,
        mimeType: file.mimeType,
      );
      attachments.add(attachment);
    }
    return attachments;
  }

  Future<void> _submitPost() async {
    // Captured before the awaits below: the snack-bars show after them,
    // and the context would be stale by then (lint).
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String text = _contentController.text.trim();
    if (text.isEmpty && _selectedMedia.isEmpty) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(l10n.composeEmptyWarning)),
      );
      return;
    }

    setState(() => _posting = true);

    try {
      final media = await _uploadMedia();

      final String mentionsPostId =
          _showMention ? _mentionController.text.trim() : '';

      await ref.read(twitterFeedProvider.notifier).createPost(
        content: text,
        tags: _selectedTags.isNotEmpty ? _selectedTags : null,
        media: media.isNotEmpty ? media : null,
        mentionsPostId: mentionsPostId.isEmpty ? null : mentionsPostId,
        // The translated post (i18n ticket 04): the e-tag link that
        // makes this an edition rather than an ordinary post. The
        // backend's resolveEdition rejects a target this node does not
        // hold — and the source is one of the viewer's own posts, so
        // it is held by construction.
        translateOf: widget.translateOf?.id,
        // The declared language (i18n ticket 03): the chip's state,
        // null emitting no NIP-32 tag at all — the honest unspecified.
        lang: ref.read(postLanguageProvider),
      );

      // Tags used in a real post feed the local suggestion list.
      for (final tag in _selectedTags) {
        await ref.read(tagSuggestionsProvider.notifier).recordUsed(tag);
      }

      if (mounted) {
        Navigator.of(context).pop();
      }
    } catch (e) {
      if (mounted) {
        setState(() => _posting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(l10n.composeFailed('$e')), backgroundColor: HyfaeColors.red),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Local suggestions from recently used tags — flat tags need no
    // gatekeeper (ticket 29); any free-text tag is legitimate.
    final recentTags = ref.watch(tagSuggestionsProvider);
    // KNN suggestions for the current draft (tag-suggestion ticket 02):
    // corpus-similarity-ranked, unlike recentTags' recency ranking.
    final suggestions = ref.watch(tagSuggestProvider);
    // The browser tier's model-download phase (idle on native).
    final downloadPhase = ref.watch(modelDownloadProvider);
    final query = _tagSearchController.text.toLowerCase();
    final filtered = query.isEmpty
        ? recentTags
        : recentTags.where((t) => t.contains(query)).toList();

    return Scaffold(
      appBar: AppBar(title: Text(l10n.composeTitle)),
      body: Padding(
        padding: const EdgeInsets.all(16.0),
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              // The browser tier's one-time model prompt (tag-suggestion
              // ticket 02, spec decision 4): offered when the artifact
              // is absent and not skipped. Native tiers stay idle and
              // never see this.
              if (downloadPhase == ModelDownloadPhase.offering ||
                  downloadPhase == ModelDownloadPhase.downloading ||
                  downloadPhase == ModelDownloadPhase.failed) ...[
                _buildModelPrompt(l10n, downloadPhase),
                const SizedBox(height: 10),
              ],
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: HyfaeColors.borderActive,
                    width: 0.5,
                  ),
                ),
                child: TextField(
                  controller: _contentController,
                  onChanged: (_) => _onDraftChanged(),
                  maxLines: 6,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                    height: 1.5,
                  ),
                  decoration: InputDecoration(
                    hintText: l10n.composeContentHint,
                    border: InputBorder.none,
                    enabledBorder: InputBorder.none,
                    focusedBorder: InputBorder.none,
                    filled: false,
                    contentPadding: EdgeInsets.zero,
                  ),
                ),
              ),

              // Suggested tags (tag-suggestion ticket 02): the KNN
              // ranker's answer to the current draft, tappable to
              // add. Empty renders as nothing at all — the op's
              // every-absence-is-empty contract, not a broken box.
              if (suggestions.isNotEmpty) ...[
                const SizedBox(height: 6),
                Semantics(
                  label: l10n.suggestedTagsLabel,
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 4,
                    children: suggestions.map((tag) {
                      return Semantics(
                        label: l10n.suggestedTagAddSemantics(tag),
                        button: true,
                        child: GestureDetector(
                          onTap: () => _acceptSuggestion(tag),
                          child: Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 8,
                              vertical: 3,
                            ),
                            decoration: BoxDecoration(
                              color: HyfaeColors.card,
                              borderRadius: BorderRadius.circular(10),
                              border: Border.all(
                                color: HyfaeColors.accent.withValues(alpha: 0.4),
                              ),
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Icon(
                                  Icons.add,
                                  size: 12,
                                  color: HyfaeColors.accent,
                                ),
                                const SizedBox(width: 2),
                                Text(
                                  '#$tag',
                                  style: const TextStyle(
                                    color: HyfaeColors.accent,
                                    fontSize: 11,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      );
                    }).toList(),
                  ),
                ),
              ],

              // Media preview strip
              if (_selectedMedia.isNotEmpty) ...[
                const SizedBox(height: 8),
                SizedBox(
                  height: 80,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    itemCount: _selectedMedia.length,
                    separatorBuilder: (_, __) => const SizedBox(width: 6),
                    itemBuilder: (ctx, i) => Stack(
                      children: [
                        ClipRRect(
                          borderRadius: BorderRadius.circular(8),
                          child: _isVideoFile(_selectedMedia[i])
                              ? Container(
                                  width: 80,
                                  height: 80,
                                  color: HyfaeColors.card,
                                  alignment: Alignment.center,
                                  child: const Icon(
                                    Icons.videocam_outlined,
                                    color: HyfaeColors.textMuted,
                                  ),
                                )
                              : Image.file(
                                  File(_selectedMedia[i].path),
                                  width: 80,
                                  height: 80,
                                  fit: BoxFit.cover,
                                ),
                        ),
                        Positioned(
                          top: 2,
                          right: 2,
                          child: GestureDetector(
                            onTap: () => _removeMedia(i),
                            child: Container(
                              padding: const EdgeInsets.all(2),
                              decoration: const BoxDecoration(
                                color: Colors.black54,
                                shape: BoxShape.circle,
                              ),
                              child: const Icon(Icons.close, size: 14, color: Colors.white),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],

              // Media attach buttons
              const SizedBox(height: 8),
              Row(
                children: [
                  InkWell(
                    onTap: _pickImages,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.image_outlined, size: 14, color: HyfaeColors.textMuted),
                          const SizedBox(width: 4),
                          Text(l10n.composeGalleryButton, style: const TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _takePhoto,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.camera_alt_outlined, size: 14, color: HyfaeColors.textMuted),
                          const SizedBox(width: 4),
                          Text(l10n.composeCameraButton, style: const TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _pickVideo,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.videocam_outlined, size: 14, color: HyfaeColors.textMuted),
                          const SizedBox(width: 4),
                          Text(l10n.composeVideoButton, style: const TextStyle(fontSize: 11, color: HyfaeColors.textMuted)),
                        ],
                      ),
                    ),
                  ),
                  if (_selectedMedia.isNotEmpty) ...[
                    const SizedBox(width: 8),
                    Text(
                      l10n.composeAttachedCount(_selectedMedia.length),
                      style: const TextStyle(fontSize: 11, color: HyfaeColors.accent),
                    ),
                  ],
                  // The language chip (i18n ticket 03, spec decision
                  // 3): manual, defaulted to the UI language,
                  // overridable, remembered per author. Tapping
                  // cycles through the languages we ship plus the
                  // explicit unspecified state — a small enough set
                  // that a picker dialog is ceremony, and the chip
                  // label always names the state it will emit.
                  const SizedBox(width: 6),
                  _buildLanguageChip(l10n),
                ],
              ),

              const SizedBox(height: 12),

              // Selected tags as chips
              if (_selectedTags.isNotEmpty) ...[
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: _selectedTags.map((tag) {
                    return GestureDetector(
                      // Long-press → declare an alias for this tag
                      // spelling (shelf-mentions stories 9-11). Plain tap
                      // stays the delete-icon's domain, so the gesture is
                      // additive.
                      onLongPress: () {
                        TagAliasSheet.show(context, seedTag: tag);
                      },
                      child: Chip(
                        label: Text(
                          '#$tag',
                          style: const TextStyle(
                            color: HyfaeColors.accent,
                            fontSize: 11,
                          ),
                        ),
                        deleteIcon: const Icon(Icons.close, size: 14),
                        deleteIconColor: HyfaeColors.textMuted,
                        onDeleted: () => _removeTag(tag),
                        backgroundColor: HyfaeColors.accentDim,
                        side: BorderSide(
                          color: HyfaeColors.accent.withValues(alpha: 0.3),
                        ),
                        visualDensity: VisualDensity.compact,
                      ),
                    );
                  }).toList(),
                ),
                const SizedBox(height: 8),
              ],

              // Tag search / add
              if (_showTagSearch) ...[
                TextField(
                  controller: _tagSearchController,
                  autofocus: true,
                  onChanged: (_) => setState(() {}),
                  onSubmitted: (value) {
                    if (value.trim().isNotEmpty) {
                      final normalized = value.trim().toLowerCase();
                      _addTag(normalized);
                    }
                  },
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 12,
                  ),
                  decoration: InputDecoration(
                    hintText: l10n.composeTagSearchHint,
                    hintStyle: TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 12,
                    ),
                    prefixIcon: const Icon(Icons.tag, size: 16, color: HyfaeColors.textMuted),
                    suffixIcon: IconButton(
                      icon: const Icon(Icons.close, size: 16),
                      onPressed: () => setState(() {
                        _showTagSearch = false;
                        _tagSearchController.clear();
                      }),
                    ),
                    isDense: true,
                    contentPadding: const EdgeInsets.symmetric(vertical: 8, horizontal: 12),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.border),
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.border),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: BorderSide(color: HyfaeColors.accent),
                    ),
                  ),
                ),
                if (filtered.isNotEmpty || query.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Container(
                    constraints: const BoxConstraints(maxHeight: 150),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Material(
                      color: Colors.transparent,
                      child: ListView(
                        shrinkWrap: true,
                        padding: EdgeInsets.zero,
                        children: [
                          ...filtered
                              .where((t) => !_selectedTags.contains(t))
                              .take(8)
                              .map((tag) => ListTile(
                                    dense: true,
                                    visualDensity: VisualDensity.compact,
                                    title: Text(
                                      '#$tag',
                                      style: const TextStyle(
                                        color: HyfaeColors.text,
                                        fontSize: 12,
                                      ),
                                    ),
                                    onTap: () => _addTag(tag),
                                  )),
                          // Free-text tags are always legitimate — this row
                          // just adds the typed tag to the post; it lands in
                          // the local suggestions when the post succeeds.
                          if (query.isNotEmpty &&
                              !_selectedTags.contains(query))
                            ListTile(
                              dense: true,
                              visualDensity: VisualDensity.compact,
                              leading: const Icon(Icons.add, size: 14, color: HyfaeColors.accent),
                              title: Text(
                                l10n.composeAddTag(query),
                                style: const TextStyle(
                                  color: HyfaeColors.accent,
                                  fontSize: 12,
                                ),
                              ),
                              onTap: () => _addTag(query),
                            ),
                        ],
                      ),
                    ),
                  ),
                ],
                const SizedBox(height: 8),
              ] else
                InkWell(
                  onTap: () => setState(() => _showTagSearch = true),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const Icon(Icons.tag, size: 14, color: HyfaeColors.textMuted),
                        const SizedBox(width: 6),
                        Text(
                          l10n.composeAddTagsButton,
                          style: const TextStyle(
                            fontSize: 11,
                            color: HyfaeColors.textMuted,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),

              const SizedBox(height: 12),

              // The tag-driven related rail — live while composing (story 4).
              // The backend already has the tag feed's candidates local; this
              // widget only renders what `post.related` answers with.
              RelatedPostsRail(tags: _selectedTags),

              const SizedBox(height: 12),

              // Mention a single post (v1): a post-id input the user pastes
              // from the mention-picker. The backend resolves it before
              // signing — an unknown/self-mention is a hard request error.
              InkWell(
                onTap: () => setState(() => _showMention = !_showMention),
                borderRadius: BorderRadius.circular(8),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 12, vertical: 8,
                  ),
                  decoration: BoxDecoration(
                    color: _showMention ? HyfaeColors.accentDim : HyfaeColors.card,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: _showMention ? HyfaeColors.accent : HyfaeColors.border,
                      width: 0.5,
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.link_outlined,
                        size: 16,
                        color: _showMention
                            ? HyfaeColors.accent
                            : HyfaeColors.textMuted,
                      ),
                      const SizedBox(width: 6),
                      Text(
                        _showMention
                            ? l10n.composeMentionSet
                            : l10n.composeMentionAPost,
                        style: TextStyle(
                          fontSize: 11,
                          color: _showMention
                              ? HyfaeColors.accent
                              : HyfaeColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              if (_showMention)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: TextField(
                    controller: _mentionController,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 12,
                    ),
                    decoration: InputDecoration(
                      hintText: l10n.composeMentionIdHint,
                      hintStyle: TextStyle(
                        color: HyfaeColors.textMuted,
                        fontSize: 12,
                      ),
                      isDense: true,
                      contentPadding: const EdgeInsets.symmetric(
                        vertical: 8, horizontal: 12,
                      ),
                      border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(8),
                        borderSide: BorderSide(color: HyfaeColors.border),
                      ),
                      enabledBorder: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(8),
                        borderSide: BorderSide(color: HyfaeColors.border),
                      ),
                      focusedBorder: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(8),
                        borderSide: BorderSide(color: HyfaeColors.accent),
                      ),
                    ),
                  ),
                ),

              const SizedBox(height: 12),

              // Intent toggle
              InkWell(
                onTap: () => setState(() => _showIntent = !_showIntent),
                borderRadius: BorderRadius.circular(8),
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                  decoration: BoxDecoration(
                    color: _showIntent ? HyfaeColors.accentDim : HyfaeColors.card,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: _showIntent ? HyfaeColors.accent : HyfaeColors.border,
                      width: 0.5,
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        _showIntent ? Icons.compass_calibration : Icons.compass_calibration_outlined,
                        size: 16,
                        color: _showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                      ),
                      const SizedBox(width: 6),
                      Text(
                        _showIntent
                            ? l10n.composeIntentSet
                            : l10n.composeAddIntent,
                        style: TextStyle(
                          fontSize: 11,
                          color: _showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),

              // Compass grid
              if (_showIntent) ...[
                const SizedBox(height: 12),
                CompassGrid(
                  x: _intentX,
                  y: _intentY,
                  size: 200,
                  onPositionChanged: (x, y) => setState(() {
                    _intentX = x;
                    _intentY = y;
                  }),
                ),
                const SizedBox(height: 4),
                Text(
                  l10n.composeIntentCaption,
                  style: TextStyle(
                    fontSize: 9,
                    color: HyfaeColors.textMuted,
                  ),
                ),
              ],

              const SizedBox(height: 16),
              Align(
                alignment: Alignment.centerRight,
                child: GestureDetector(
                  onTap: _posting ? null : _submitPost,
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 5,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.accentDim,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: HyfaeColors.accent,
                        width: 0.5,
                      ),
                    ),
                    child: _posting
                        ? Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              const SizedBox(
                                width: 14,
                                height: 14,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                  color: HyfaeColors.accent,
                                ),
                              ),
                              if (_selectedMedia.isNotEmpty) ...[
                                const SizedBox(width: 6),
                                Text(
                                  l10n.composeUploading,
                                  style: TextStyle(
                                    color: HyfaeColors.accent,
                                    fontSize: 11,
                                  ),
                                ),
                              ],
                            ],
                          )
                        : Text(
                            l10n.composeSprout,
                            style: const TextStyle(
                              color: HyfaeColors.accent,
                              fontSize: 11,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
