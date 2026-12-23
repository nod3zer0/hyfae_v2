import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart'
    show Uint8List, kIsWeb, visibleForTesting;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/post.dart';
import '../../shared/models/local_event.dart';
import '../events/event_picker_screen.dart';
import 'place_selection_screen.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/media_sources.dart';
import '../../shared/widgets/compass_grid.dart';
import '../../shared/widgets/person_mentions_bar.dart';
import '../../shared/widgets/tag_selection_field.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/authored_delivery_provider.dart';
import '../../shared/providers/media_provider.dart';
import '../../shared/providers/topic_provider.dart';
import '../../shared/services/sync_service.dart';
import '../trust/rating_service.dart';
import 'model_download_provider.dart';
import 'edition_display.dart';
import 'post_language_provider.dart';
import 'suggest_tags_provider.dart';
import 'widgets/content_warning_picker.dart';
import '../circles/circle_models.dart';
import '../circles/circle_providers.dart';
import '../circles/circle_service.dart';
import '../circles/circle_activity_provider.dart';
import '../../src/core/identity/identity_provider.dart';

Future<void> _publishPublicPostChain({
  required AuthoredDeliveryController authored,
  required List<({String content, String? lang})> versions,
  required String? initialTranslateOf,
  required List<String> tags,
  required List<MediaAttachment> media,
  required List<String> contentWarnings,
  required String mentionsPostId,
  required List<String> mentionPubkeys,
  required String? geohash,
  required String? eventId,
  required String? eventCoordinate,
  required String? quoteId,
}) async {
  String? previousId = initialTranslateOf;
  var first = true;
  for (final version in versions) {
    final action = await authored.publishPost(
      content: version.content,
      tags: tags,
      media: first ? media : const <MediaAttachment>[],
      contentWarnings: contentWarnings,
      mentionsPostId: mentionsPostId.isEmpty ? null : mentionsPostId,
      mentionPubkeys: mentionPubkeys,
      translateOf: previousId,
      geohash: geohash,
      eventId: eventId,
      eventCoordinate: eventCoordinate,
      quoteId: quoteId,
      lang: version.lang,
    );
    final id = action.post?.id;
    // A failed command without a persisted signed note stops the edition
    // chain. An unpublished-but-saved note has a real ID and remains a valid
    // translation target, so later editions can still be created.
    if (id == null || id.startsWith('local-')) return;
    previousId = id;
    first = false;
  }
}

class ComposeScreen extends ConsumerStatefulWidget {
  const ComposeScreen({
    super.key,
    this.translateOf,
    this.editOf,
    this.initialCircleId,
    this.initialCircleName,
    this.circleParentPost,
    this.circleBoostPost,
    @visibleForTesting this.pickerOverride,
  });

  /// The media tier split (picked bytes on the web, a path everywhere
  /// else), injectable for the same reason MediaPlane.readMedia is:
  /// kIsWeb compiles to false on the VM flutter_test runs on, so the
  /// web arm of the picker flow would otherwise have no automated
  /// coverage at all (live-app-fixes ticket 08).
  @visibleForTesting
  static bool composeOnWeb = kIsWeb;

  /// Replaces the image_picker instance in tests — the picker's
  /// platform channel has no widget-test driver, so the pick flow is
  /// steered by a fake answering fixed XFiles.
  @visibleForTesting
  final ImagePicker? pickerOverride;

  /// The post being translated (i18n ticket 06, scope 6): set when the
  /// composer was opened through "Translate this post" on one of the
  /// viewer's own posts. Prefills the content with the source text
  /// (the author is translating, not starting over), pins the new
  /// post's translateOf to the source's id, and defaults the language
  /// chip to a DIFFERENT language than the source's — an edition in
  /// the same language as its original is noise on the wire.
  final Post? translateOf;

  /// The post being edited (post-lifecycle ticket 01): set when the
  /// composer was opened through "Edit" on one of the viewer's own
  /// posts. Same prefill as [translateOf] (text, tags, translateOf
  /// pinned) except the language chip keeps the source's OWN
  /// language — an edit is the one sanctioned same-language edition,
  /// the corrected text the reader should see (the group's display
  /// pick prefers the newest member per language rung).
  final Post? editOf;

  /// Preselected shared-circle audience; null means ordinary public posting.
  final String? initialCircleId;
  final String? initialCircleName;

  /// Encrypted-circle reply/boost targets. Their presence pins the audience
  /// to the source circle and selects circle.comment or circle.boost.
  final CirclePost? circleParentPost;
  final CirclePost? circleBoostPost;

  @override
  ConsumerState<ComposeScreen> createState() => _ComposeScreenState();
}

/// One language version of a multi-language post (i18n ticket 10):
/// its own text controller and its own declared language. The first
/// tab is the original; every added tab is a translation published
/// with translateOf pointing at the previous tab's published note, so
/// the backend's resolveEdition links them into one group on ingest.
class _ComposeTab {
  _ComposeTab(this.controller, this.lang);

  final TextEditingController controller;
  String? lang;
}

class _ComposeScreenState extends ConsumerState<ComposeScreen> {
  /// The language versions of this post (i18n ticket 10): index 0 is
  /// the original, every later tab a translation. The single-tab
  /// composer is the one-element list — the original shape, untouched:
  /// tags, media, mentions and the intent compass stay shared across
  /// tabs (tags are language-neutral metadata, media belongs to the
  /// thought, not the spelling).
  final List<_ComposeTab> _tabs = <_ComposeTab>[];
  int _activeTab = 0;
  final TextEditingController _mentionController = TextEditingController();
  final PersonMentionsController _personMentions = PersonMentionsController();
  final FocusNode _composerFocusNode = FocusNode();
  bool _posting = false;
  String? _circleId;
  String? _circleName;
  bool get _isCircleAudience => _circleId != null;
  bool get _draftSyncEnabled => !_isCircleAudience;
  // The "suggest new tags?" nudge (ADR 0029's every-post-needs-a-tag
  // rule): true once the user asked, until a suggestion batch is in —
  // then the chips row itself is the answer and the banner hides.
  bool _askedForSuggestions = false;
  bool _showIntent = false;
  double _intentX = 0.0;
  double _intentY = 0.0;
  final List<String> _selectedTags = [];
  final Set<String> _contentWarnings = <String>{};
  String? _placeGeohash;
  LocalEvent? _mentionedEvent;
  bool _showMention = false;
  Timer? _draftSyncTimer;
  String _draftFingerprint = '';
  late final String _initialDraftId =
      'draft-${DateTime.now().microsecondsSinceEpoch}';
  late String _draftId = _initialDraftId;
  bool _restoreDraftDone = false;
  late final _engine = ref.read(engineProvider);

  final List<XFile> _selectedMedia = [];
  final List<TextEditingController> _mediaMirrorControllers = [];
  late final ImagePicker _picker = widget.pickerOverride ?? ImagePicker();

  /// The picked bytes on the browser tier, keyed by each picker's
  /// blob: URL — see [_addMedia]. Populated only under kIsWeb; the
  /// upload's web arm reads through this map.
  final Map<String, Uint8List> _pickedBytes = {};

  /// The shared text field for the original tab — the composer's
  /// original single controller, kept as an alias so the prefill in
  /// initState keeps working unchanged.
  TextEditingController get _contentController => _tabs.first.controller;

  @override
  void dispose() {
    _draftSyncTimer?.cancel();
    unawaited(_syncDraft());
    for (final _ComposeTab tab in _tabs) {
      tab.controller.dispose();
    }
    _mentionController.dispose();
    for (final controller in _mediaMirrorControllers) {
      controller.dispose();
    }
    _personMentions.dispose();
    _composerFocusNode.dispose();
    super.dispose();
  }

  @override
  void setState(VoidCallback fn) {
    super.setState(fn);
    _scheduleDraftSync();
  }

  Map<String, Object?> _draftPayload() {
    return <String, Object?>{
      'tabs': <Object?>[
        for (final tab in _tabs)
          <String, Object?>{'content': tab.controller.text, 'lang': tab.lang},
      ],
      'tags': List<String>.of(_selectedTags),
      if (_contentWarnings.isNotEmpty)
        'contentWarnings': _contentWarnings.toList(growable: false)..sort(),
      if (_showMention && _mentionController.text.trim().isNotEmpty)
        'mentionsPostId': _mentionController.text.trim(),
      if (_placeGeohash != null) 'g': _placeGeohash,
      if (_mentionedEvent != null) 'eventId': _mentionedEvent!.id,
      if ((widget.translateOf?.quoteId ?? widget.editOf?.quoteId) != null)
        'quoteId': widget.translateOf?.quoteId ?? widget.editOf?.quoteId,
    };
  }

  void _scheduleDraftSync() {
    if (!_restoreDraftDone || !_draftSyncEnabled) return;
    _draftSyncTimer?.cancel();
    _draftSyncTimer = Timer(const Duration(milliseconds: 700), _syncDraft);
  }

  Future<void> _syncDraft() async {
    if (!_restoreDraftDone || !_draftSyncEnabled) return;
    final payload = _draftPayload();
    final fingerprint = jsonEncode(payload);
    if (fingerprint == _draftFingerprint) return;
    _draftFingerprint = fingerprint;
    final empty = _tabs.every((tab) => tab.controller.text.trim().isEmpty);
    try {
      await SyncService.upsert(
        _engine,
        stream: 'drafts',
        recordId: _draftId,
        payload: payload,
        deleted: empty,
      );
    } catch (error) {
      debugPrint('draft sync failed: $error');
    }
  }

  Future<void> _discardDraft() async {
    if (!_draftSyncEnabled) return;
    _draftFingerprint = '';
    try {
      await SyncService.upsert(
        _engine,
        stream: 'drafts',
        recordId: _draftId,
        payload: const {},
        deleted: true,
      );
    } catch (error) {
      debugPrint('draft discard sync failed: $error');
    }
  }

  Future<void> _restoreDraft() async {
    try {
      final records = await SyncService.list(_engine, 'drafts');
      if (records.isEmpty) {
        _restoreDraftDone = true;
        return;
      }
      records.sort(
        (a, b) => (a['revision'] as num).compareTo(b['revision'] as num),
      );
      final record = records.lastWhere((record) => record['deleted'] != true);
      final payload = (record['payload'] as Map).cast<String, Object?>();
      final tabs = (payload['tabs'] as List? ?? const [])
          .whereType<Map>()
          .toList();
      if (tabs.isNotEmpty) {
        for (final tab in _tabs) {
          tab.controller.dispose();
        }
        _tabs.clear();
        for (final raw in tabs) {
          _tabs.add(
            _ComposeTab(
              TextEditingController(text: raw['content']?.toString() ?? ''),
              raw['lang']?.toString(),
            ),
          );
        }
      }
      _selectedTags
        ..clear()
        ..addAll((payload['tags'] as List? ?? const []).whereType<String>());
      _contentWarnings
        ..clear()
        ..addAll(
          (payload['contentWarnings'] as List? ?? const []).whereType<String>(),
        );
      _draftId = record['recordId'].toString();
      _draftFingerprint = jsonEncode(_draftPayload());
      if (mounted) setState(() {});
    } catch (error) {
      debugPrint('draft restore failed: $error');
    } finally {
      _restoreDraftDone = true;
    }
  }

  @override
  void initState() {
    super.initState();
    _circleId = widget.initialCircleId;
    _circleName = widget.initialCircleName;
    // The first tab always exists: it is the original. Its language is
    // the provider's current choice (the chip's remembered default),
    // except in the "translate this" prefill where the whole composer
    // IS a translation tab of the source post, and in the "edit"
    // prefill where it keeps the source's own language.
    final Post? source = widget.translateOf ?? widget.editOf;
    if (source != null) {
      final bool editing = widget.editOf != null;
      // "Translate this" prefill (scope 6): the source text as the
      // starting draft, and the language chip defaulted to the other
      // language we ship — the source's own language would create an
      // edition that says nothing new. The "Edit" prefill (post-
      // lifecycle ticket 01) keeps the source's own language instead:
      // an edit is the one sanctioned same-language edition, and its
      // language must match the text the author is about to correct.
      _tabs.add(_ComposeTab(TextEditingController(text: source.content), null));
      _selectedTags.addAll(source.tags);
      _contentWarnings.addAll(source.contentWarnings);
      final String? sourceLang = isLangUnspecified(source) ? null : source.lang;
      final String? next = editing
          ? sourceLang
          : translatePrefillLanguage(sourceLang);
      // The tab's language is set synchronously here (build has not
      // run yet, so no rebuild is needed): the tab records what THIS
      // post will declare.
      _tabs.first.lang = next;
      // Session-only, not select(): select persists the choice as the
      // author's new default, and a translation session must not
      // silently change the default for every later post.
      if (!editing && next != null) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) {
            ref.read(postLanguageProvider.notifier).selectForSession(next);
          }
        });
      }
    } else {
      _tabs.add(_ComposeTab(TextEditingController(), null));
      // The chip's persisted default names the original's language.
      _tabs.first.lang = ref.read(postLanguageProvider);
    }
    // The browser tier's one-time prompt check rides the first compose
    // open (native stays idle — delivery is the app bundle there).
    if (source == null) {
      if (_isCircleAudience) {
        _restoreDraftDone = true;
      } else {
        unawaited(_restoreDraft());
      }
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        unawaited(ref.read(modelDownloadProvider.notifier).checkOffer());
      }
    });
  }

  void _addTag(String tag) {
    final normalized = tag.trim().toLowerCase();
    if (normalized.isNotEmpty && !_selectedTags.contains(normalized)) {
      setState(() => _selectedTags.add(normalized));
    }
  }

  Future<void> _addPlace() async {
    final selection = await Navigator.of(context).push<PostPlaceSelection>(
      MaterialPageRoute(builder: (_) => const PlaceSelectionScreen()),
    );
    if (selection != null && mounted) {
      setState(() => _placeGeohash = selection.geohash);
      _addTag(selection.placeTag);
    }
  }

  Future<void> _mentionEvent() async {
    final event = await Navigator.of(context).push<LocalEvent>(
      MaterialPageRoute(builder: (_) => const EventPickerScreen()),
    );
    if (event != null && mounted) {
      setState(() => _mentionedEvent = event);
    }
  }

  /// Adds a translation tab (i18n ticket 10), defaulted to the OTHER
  /// shipped language than the active tab's: the same rule the
  /// translate-prefill follows — an edition in the same language as
  /// its original says nothing new. Switches to the new tab: the
  /// author just asked to write it.
  void _addTranslationTab() {
    setState(() {
      _tabs.add(
        _ComposeTab(
          TextEditingController(),
          translatePrefillLanguage(_tabs[_activeTab].lang),
        ),
      );
      _activeTab = _tabs.length - 1;
    });
  }

  /// Removes an abandoned translation tab. The original (index 0) and
  /// the last remaining tab cannot be removed — a composer with no
  /// text field is not a composer; the active tab must be switched
  /// away first (its own x is null while selected), so the author
  /// never deletes the draft they are looking at.
  void _removeTab(int index) {
    if (index == 0 || _tabs.length <= 1 || index == _activeTab) return;
    setState(() {
      _tabs[index].controller.dispose();
      _tabs.removeAt(index);
      if (_activeTab >= _tabs.length) {
        _activeTab = _tabs.length - 1;
      } else if (_activeTab > index) {
        _activeTab--;
      }
    });
  }

  /// A tab chip's language label: the same shorthand the language
  /// chip itself uses.
  String _langChipLabel(String? lang, AppLocalizations l10n) {
    return switch (lang) {
      'cs' => 'CS',
      'en' => 'EN',
      _ => l10n.composerLanguageUnspecified,
    };
  }

  /// The draft changed: re-ask for suggestions against the newest
  /// content. Debounced inside the provider (one ask per settled
  /// draft), so every keystroke can call this freely.
  void _onDraftChanged() {
    // The version row's visibility rides the first character of the
    // original (an empty original has nothing to translate), so the
    // draft change is also a layout change for the row.
    setState(() {});
    unawaited(
      ref
          .read(tagSuggestProvider.notifier)
          .suggest(_contentController.text, List<String>.of(_selectedTags)),
    );
  }

  /// The nudge's button (ADR 0029's under-tagged nudge): the user
  /// explicitly asked, so the debounce is bypassed — the ask rides the
  /// wire immediately, the same call the settled draft would make.
  Future<void> _askForSuggestions() async {
    setState(() => _askedForSuggestions = true);
    await ref
        .read(tagSuggestProvider.notifier)
        .suggest(_contentController.text, List<String>.of(_selectedTags));
    if (mounted) setState(() {});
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
  Widget _buildModelPrompt(AppLocalizations l10n, ModelDownloadPhase phase) {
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
                  onPressed: () =>
                      ref.read(modelDownloadProvider.notifier).skip(),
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
    // posts, so the last choice is the next default. The active tab's
    // language follows the chip (i18n ticket 10): the chip names what
    // the version being edited will declare.
    final String? lang = _tabs.isEmpty
        ? ref.watch(postLanguageProvider)
        : _tabs[_activeTab].lang;
    final String label = switch (lang) {
      'cs' => 'CS',
      'en' => 'EN',
      _ => l10n.composerLanguageUnspecified,
    };
    return Tooltip(
      message: l10n.composerLanguageLabel,
      child: InkWell(
        onTap: () {
          // The provider keeps the persisted default AND the chip
          // label; the tab records the declaration for this version.
          final String? next = nextComposerLanguage(lang);
          ref.read(postLanguageProvider.notifier).select(next);
          setState(() => _tabs[_activeTab].lang = next);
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
                // The selected chip's fill is accentDim, and accent text on
                // that fill measures 2.17:1 (theme_contrast_test.dart
                // measures the pair). The accent BORDER keeps saying
                // "selected"; the label stops being the same color as the
                // thing it sits on.
                color: lang == null
                    ? HyfaeColors.textMuted
                    : HyfaeTokens.chipLabelSelected,
              ),
              const SizedBox(width: 4),
              Text(
                label,
                style: TextStyle(
                  fontSize: 11,
                  color: lang == null
                      ? HyfaeColors.textMuted
                      : HyfaeTokens.chipLabelSelected,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _pickImages() async {
    try {
      final images = await _picker.pickMultiImage(
        maxWidth: 2048,
        maxHeight: 2048,
        imageQuality: 85,
      );
      if (images.isNotEmpty) {
        await _addMedia(images);
      }
    } catch (e) {
      if (!mounted) return;
      _showMediaPickerError(e);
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
      await _addMedia([photo]);
    }
  }

  Future<void> _pickVideo() async {
    try {
      final video = await _picker.pickVideo(source: ImageSource.gallery);
      if (video != null) {
        await _addMedia([video]);
      }
    } catch (e) {
      if (!mounted) return;
      _showMediaPickerError(e);
    }
  }

  void _showMediaPickerError(Object error) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          AppLocalizations.of(context).mediaPickerFailed('$error'),
          style: const TextStyle(color: HyfaeColors.red),
        ),
      ),
    );
  }

  /// Adds picked files to the strip. On the browser tier the picker's
  /// path is a blob: URL, which neither Image.file nor the engine's
  /// blobfile js twin can open (live-app-fixes ticket 08) — the bytes
  /// come out of the browser's blob store once, through readAsBytes,
  /// and the upload and the preview both consume this cache so the
  /// crossing happens exactly once per file. On tiers with a
  /// filesystem nothing is cached: the path keeps naming the bytes.
  Future<void> _addMedia(Iterable<XFile> files) async {
    for (final XFile file in files) {
      if (ComposeScreen.composeOnWeb) {
        _pickedBytes[file.path] = await file.readAsBytes();
      }
      _selectedMedia.add(file);
      _mediaMirrorControllers.add(TextEditingController());
    }
    setState(() {});
  }

  static const _videoExtensions = <String>{
    '.mp4',
    '.mov',
    '.webm',
    '.mkv',
    '.avi',
    '.m4v',
  };

  bool _isVideoFile(XFile file) {
    final path = file.path.toLowerCase();
    return _videoExtensions.any(path.endsWith);
  }

  void _removeMedia(int index) {
    setState(() {
      _pickedBytes.remove(_selectedMedia[index].path);
      _selectedMedia.removeAt(index);
      _mediaMirrorControllers.removeAt(index).dispose();
    });
  }

  /// Stores each attached file through the media plane (media.put: the
  /// content-addressed store, pinned as an own upload) and returns the
  /// attachment identities post.create folds into NIP-92 imeta tags.
  /// A failed upload stops the post — posting the caption without the
  /// media the user attached is the silent-loss bug this replaced.
  Future<List<MediaAttachment>> _uploadMedia() async {
    if (_selectedMedia.isEmpty) return const [];

    final plane = ref.read(mediaPlaneProvider);
    final mirrors = _mediaMirrorControllers
        .map((controller) => parseMediaFallbackInput(controller.text))
        .toList(growable: false);
    final List<MediaAttachment> attachments = <MediaAttachment>[];
    for (var index = 0; index < _selectedMedia.length; index++) {
      final XFile file = _selectedMedia[index];
      // The tier split from _addMedia, inverted: bytes on the web (the
      // only door out of the blob store), a path everywhere else. The
      // map entry is the pick-time read; it exists for every web pick
      // by _addMedia's construction.
      final MediaAttachment attachment = ComposeScreen.composeOnWeb
          ? await plane.putBytes(
              _pickedBytes[file.path]!,
              mimeType: file.mimeType,
            )
          : await plane.put(file.path, mimeType: file.mimeType);
      attachments.add(attachment.copyWith(fallbackUrls: mirrors[index]));
    }
    return attachments;
  }

  /// Whether there is anything to send: text in a tab, or media. The
  /// submit button's disabled state and [_submitPost]'s tab filter have
  /// to agree — otherwise the button is live onto a tap that only
  /// explains itself (the empty warning snack-bar is a race guard, not
  /// the way an empty composer should answer a tap).
  bool get _hasContent =>
      _selectedMedia.isNotEmpty ||
      _tabs.any((_ComposeTab tab) => tab.controller.text.trim().isNotEmpty);

  Future<void> _submitCirclePost(List<_ComposeTab> posting) async {
    final service = ref.read(circleServiceProvider);
    final descriptors = <CircleMediaDescriptor>[];
    for (final file in _selectedMedia) {
      final bytes = ComposeScreen.composeOnWeb
          ? _pickedBytes[file.path]!
          : await file.readAsBytes();
      descriptors.add(
        await service.putMedia(
          circleId: _circleId!,
          bytes: Uint8ListBytes(bytes),
          mimeType: file.mimeType ?? 'application/octet-stream',
          name: file.name,
        ),
      );
    }
    final original = posting.first;
    final translations = [
      for (final tab in posting.skip(1))
        CircleTranslation(
          lang: tab.lang ?? '',
          content: tab.controller.text.trim(),
        ),
    ];
    if (widget.circleParentPost != null) {
      await service.comment(
        circleId: _circleId!,
        parentId: widget.circleParentPost!.id,
        content: original.controller.text.trim(),
        tags: List<String>.of(_selectedTags),
        media: descriptors,
        lang: original.lang ?? '',
        translations: translations,
        mentionPubkeys: _personMentions.pubkeys,
        geohash: _placeGeohash ?? '',
        eventCoordinate: _mentionedEvent?.coordinate ?? '',
      );
    } else if (widget.circleBoostPost != null) {
      await service.boost(
        circleId: _circleId!,
        postId: widget.circleBoostPost!.id,
        content: original.controller.text.trim(),
        tags: List<String>.of(_selectedTags),
        media: descriptors,
        lang: original.lang ?? '',
        translations: translations,
        mentionPubkeys: _personMentions.pubkeys,
        geohash: _placeGeohash ?? '',
        eventCoordinate: _mentionedEvent?.coordinate ?? '',
      );
    } else {
      await service.post(
        circleId: _circleId!,
        content: original.controller.text.trim(),
        tags: List<String>.of(_selectedTags),
        media: descriptors,
        lang: original.lang ?? '',
        translations: translations,
        mentionPubkeys: _personMentions.pubkeys,
        geohash: _placeGeohash ?? '',
        eventCoordinate: _mentionedEvent?.coordinate ?? '',
      );
    }
    ref.invalidate(circleFeedProvider(_circleId!));
    ref.invalidate(circleActivityBaseProvider);
  }

  Future<void> _submitPost() async {
    // Captured before the awaits below: the snack-bars show after them,
    // and the context would be stale by then (lint).
    final AppLocalizations l10n = AppLocalizations.of(context);
    // A tab with neither text nor media contributes nothing: tabs are
    // skipped, not fatal — an author who added a translation tab and
    // left it empty meant "no translation after all". The media is the
    // composer's shared picker, so the old per-tab emptiness test
    // admitted a text-empty tab whenever ANY media was selected, and the
    // loop's own guard (empty text AND empty media) could not catch it —
    // an empty post duplicating all media went out. The rule now: a tab
    // participates when it has words; when NO tab has words, the first
    // tab publishes the bare image post; the media attaches to the
    // first published tab only, never re-attached to each edition.
    final bool anyText = _tabs.any(
      (_ComposeTab tab) => tab.controller.text.trim().isNotEmpty,
    );
    final List<_ComposeTab> posting = <_ComposeTab>[
      for (final _ComposeTab tab in _tabs)
        if (tab.controller.text.trim().isNotEmpty ||
            (!anyText && identical(tab, _tabs.first)))
          tab,
    ];
    if (posting.isEmpty) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.composeEmptyWarning)));
      return;
    }
    // ADR 0029: an untagged create fails engine-side ("post: at least
    // one tag is required"), so the composer asks before the wire
    // does. The submit stays live rather than darkening on a filled
    // draft: a dead button after the author has written the thought
    // explains nothing, while the snack-bar names the one thing
    // missing - the same answer-in-words the empty-draft case uses.
    if (_selectedTags.isEmpty) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(l10n.composeTagWarning)));
      return;
    }

    setState(() => _posting = true);

    try {
      final String mentionsPostId = _showMention
          ? _mentionController.text.trim()
          : '';
      if (_isCircleAudience) {
        if (!anyText) {
          if (mounted) {
            setState(() => _posting = false);
            ScaffoldMessenger.of(
              context,
            ).showSnackBar(SnackBar(content: Text(l10n.composeEmptyWarning)));
          }
          return;
        }
        await _submitCirclePost(posting);
      } else {
        final media = await _uploadMedia();
        final versions = <({String content, String? lang})>[
          for (final tab in posting)
            (content: tab.controller.text.trim(), lang: tab.lang),
        ];
        final warnings = _contentWarnings.toList(growable: false)..sort();
        // The draft enters the shared authored store synchronously. The
        // composer no longer waits for relay publication before closing;
        // delivery status and retry live with the post itself.
        unawaited(
          _publishPublicPostChain(
            authored: ref.read(authoredDeliveryProvider.notifier),
            versions: versions,
            initialTranslateOf: widget.translateOf?.id ?? widget.editOf?.id,
            tags: List<String>.of(_selectedTags),
            media: media,
            contentWarnings: warnings,
            mentionsPostId: mentionsPostId,
            mentionPubkeys: List<String>.of(_personMentions.pubkeys),
            geohash: _placeGeohash,
            eventId: _mentionedEvent?.id,
            eventCoordinate: _mentionedEvent?.coordinate,
            quoteId: widget.translateOf?.quoteId ?? widget.editOf?.quoteId,
          ),
        );
      }

      // Tags used in a real post feed the local suggestion list.
      // Best-effort, the same rule RatingService.rate rides below: the
      // post is already published — a SharedPreferences failure inside
      // the try used to surface as "post failed" after every tab HAD
      // published, inviting the double-post re-tap.
      try {
        for (final tag in _selectedTags) {
          await ref.read(tagSuggestionsProvider.notifier).recordUsed(tag);
        }
      } catch (e) {
        debugPrint('tag suggestion bookkeeping failed: $e');
      }

      // A mention with the compass set is also an evaluation of the
      // mentioned post — the thread screen's reply rule, applied to the
      // composer's own target (the mentioned post is what the compass
      // can rate here). Best-effort after the create: the post is
      // published either way, and a failed rating is not worth losing
      // the compose over.
      if (_showIntent && mentionsPostId.isNotEmpty) {
        try {
          await RatingService.rate(
            engine: ref.read(engineProvider),
            postId: mentionsPostId,
            agreement: _intentX.clamp(-1.0, 1.0),
            quality: ((_intentY + 1) / 2).clamp(0.0, 1.0),
          );
        } catch (e) {
          debugPrint('mention rating after compose failed: $e');
        }
      }

      if (mounted) {
        await _discardDraft();
        if (mounted) Navigator.of(context).pop();
      }
    } on MediaMirrorInputException {
      if (mounted) {
        setState(() => _posting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.composeMediaMirrorsInvalid),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        setState(() => _posting = false);
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.composeFailed('$e')),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // KNN suggestions for the current draft (tag-suggestion ticket 02):
    // corpus-similarity-ranked, unlike recentTags' recency ranking.
    final suggestions = ref.watch(tagSuggestProvider);
    // The browser tier's model-download phase (idle on native).
    final downloadPhase = ref.watch(modelDownloadProvider);
    final self = ref.watch(identityProvider).value?['pubkey'] as String? ?? '';
    final List<CircleInfo> availableCircles =
        ref.watch(circlesProvider).value ?? const <CircleInfo>[];
    final writableCircles = availableCircles
        .where((circle) => circle.canWriteFor(self))
        .toList(growable: false);
    final CircleInfo? selectedCircle = availableCircles
        .where((circle) => circle.circleId == _circleId)
        .firstOrNull;
    final String audienceHint = !_isCircleAudience
        ? l10n.circlesAudiencePublicHint
        : selectedCircle?.isPublic == true
        ? l10n.circlesPublicReadHint
        : l10n.circlesAudiencePrivateHint;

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
              if (widget.translateOf == null &&
                  widget.editOf == null &&
                  widget.circleParentPost == null &&
                  widget.circleBoostPost == null) ...[
                DropdownButtonFormField<String>(
                  initialValue: _circleId ?? '',
                  decoration: InputDecoration(
                    labelText: l10n.circlesAudience,
                    helperText: audienceHint,
                    helperMaxLines: 3,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    DropdownMenuItem(
                      value: '',
                      child: Text(l10n.circlesAudiencePublic),
                    ),
                    for (final circle in writableCircles)
                      DropdownMenuItem(
                        value: circle.circleId,
                        child: Text(circle.name),
                      ),
                    if (_circleId != null &&
                        !writableCircles.any(
                          (circle) => circle.circleId == _circleId,
                        ))
                      DropdownMenuItem(
                        value: _circleId,
                        child: Text(_circleName ?? _circleId!),
                      ),
                  ],
                  onChanged: (value) => setState(() {
                    final circles = writableCircles;
                    _circleId = value == null || value.isEmpty ? null : value;
                    _circleName = _circleId == null
                        ? null
                        : circles
                                  .where(
                                    (circle) => circle.circleId == _circleId,
                                  )
                                  .firstOrNull
                                  ?.name ??
                              _circleName;
                  }),
                ),
                const SizedBox(height: 12),
              ] else if (widget.circleParentPost != null ||
                  widget.circleBoostPost != null) ...[
                Text(
                  l10n.circlesComposeAudienceShared(_circleName ?? ''),
                  style: HyfaeText.body,
                ),
                const SizedBox(height: HyfaeTokens.space1),
                Text(audienceHint, style: HyfaeText.bodySmall),
                const SizedBox(height: 12),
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
                  controller: _tabs[_activeTab].controller,
                  focusNode: _composerFocusNode,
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

              PersonMentionsBar(
                controller: _personMentions,
                textController: _tabs[_activeTab].controller,
                focusNode: _composerFocusNode,
              ),

              // The language-version row (i18n ticket 10): once the
              // original has text (an empty original has nothing to
              // translate), the "add translation" chip appears; once
              // there is more than one version, one chip per version
              // joins it — the original first, each translation after
              // it. Selecting a chip switches the text field above to
              // that version's draft; a non-active chip's x removes a
              // version the author abandoned (never the one being
              // edited, never the original).
              if (_contentController.text.trim().isNotEmpty) ...[
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: <Widget>[
                    // Per-version chips only exist to switch between
                    // versions; with one version there is nothing to
                    // switch (and its language is the chip below the
                    // row already names).
                    for (int i = 0; i < _tabs.length && _tabs.length > 1; i++)
                      InputChip(
                        // Every chip names its version's language —
                        // the original included: it has a language
                        // too, and "original" is a role, not a name
                        // (the user's own report: a version list
                        // reads better as a list of languages).
                        label: Text(
                          _langChipLabel(_tabs[i].lang, l10n),
                          style: const TextStyle(
                            color: HyfaeColors.accent,
                            fontSize: 11,
                          ),
                        ),
                        selected: i == _activeTab,
                        onSelected: (_) => setState(() => _activeTab = i),
                        onDeleted: _tabs.length > 1 && i != _activeTab
                            ? () => _removeTab(i)
                            : null,
                        backgroundColor: HyfaeColors.card,
                        side: BorderSide(
                          color: i == _activeTab
                              ? HyfaeColors.accent
                              : HyfaeColors.border,
                          width: 0.5,
                        ),
                        visualDensity: VisualDensity.compact,
                      ),
                    // The add-translation chip: creates a new tab
                    // defaulted to the OTHER shipped language than
                    // the active tab's — the same rule the
                    // translate-prefill follows, an edition in the
                    // same language as its original is noise.
                    ActionChip(
                      label: Text(
                        l10n.composeAddTranslation,
                        style: const TextStyle(
                          color: HyfaeColors.accent,
                          fontSize: 11,
                        ),
                      ),
                      onPressed: _addTranslationTab,
                      backgroundColor: HyfaeColors.card,
                      side: const BorderSide(
                        color: HyfaeColors.border,
                        width: 0.5,
                      ),
                      visualDensity: VisualDensity.compact,
                    ),
                  ],
                ),
              ],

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
                                color: HyfaeColors.accent.withValues(
                                  alpha: 0.4,
                                ),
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

              // Public kind-1 posts carry NIP-36 author warnings. Circle
              // posts use their encrypted event format instead of this tag.
              if (!_isCircleAudience) ...[
                const SizedBox(height: HyfaeTokens.space2),
                ContentWarningPicker(
                  selected: _contentWarnings,
                  onSelected: (category) =>
                      setState(() => _contentWarnings.add(category)),
                  onDeselected: (category) =>
                      setState(() => _contentWarnings.remove(category)),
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
                              // The web arm renders the same bytes the
                              // upload will send — Image.file asserts on
                              // a platform with no files (the blob: URL
                              // names a blob in the browser, not a path).
                              : ComposeScreen.composeOnWeb
                              ? Image.memory(
                                  _pickedBytes[_selectedMedia[i].path]!,
                                  width: 80,
                                  height: 80,
                                  fit: BoxFit.cover,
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
                              child: const Icon(
                                Icons.close,
                                size: 14,
                                color: Colors.white,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (!_isCircleAudience)
                  for (var i = 0; i < _selectedMedia.length; i++)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: TextField(
                        controller: _mediaMirrorControllers[i],
                        keyboardType: TextInputType.url,
                        minLines: 1,
                        maxLines: 2,
                        decoration: InputDecoration(
                          labelText: l10n.composeMediaMirrorsLabel(i + 1),
                          hintText: l10n.composeMediaMirrorsHint,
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
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 6,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(
                          color: HyfaeColors.border,
                          width: 0.5,
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(
                            Icons.image_outlined,
                            size: 14,
                            color: HyfaeColors.textMuted,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            l10n.composeGalleryButton,
                            style: const TextStyle(
                              fontSize: 11,
                              color: HyfaeColors.textMuted,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _takePhoto,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 6,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(
                          color: HyfaeColors.border,
                          width: 0.5,
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(
                            Icons.camera_alt_outlined,
                            size: 14,
                            color: HyfaeColors.textMuted,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            l10n.composeCameraButton,
                            style: const TextStyle(
                              fontSize: 11,
                              color: HyfaeColors.textMuted,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  InkWell(
                    onTap: _pickVideo,
                    borderRadius: BorderRadius.circular(8),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 6,
                      ),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(
                          color: HyfaeColors.border,
                          width: 0.5,
                        ),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(
                            Icons.videocam_outlined,
                            size: 14,
                            color: HyfaeColors.textMuted,
                          ),
                          const SizedBox(width: 4),
                          Text(
                            l10n.composeVideoButton,
                            style: const TextStyle(
                              fontSize: 11,
                              color: HyfaeColors.textMuted,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  if (_selectedMedia.isNotEmpty) ...[
                    const SizedBox(width: 8),
                    Text(
                      l10n.composeAttachedCount(_selectedMedia.length),
                      style: const TextStyle(
                        fontSize: 11,
                        color: HyfaeColors.accent,
                      ),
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
              // The under-tagged nudge (ADR 0029): a non-empty draft
              // with fewer than two tags gets one line asking whether
              // the network's suggester should take a pass. Hidden
              // once two tags are aboard or suggestions are showing —
              // the chips row is then the answer, not the ask.
              if (_contentController.text.trim().isNotEmpty &&
                  _selectedTags.length < 2 &&
                  suggestions.isEmpty &&
                  !_askedForSuggestions) ...[
                Container(
                  margin: const EdgeInsets.only(top: 8),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 12,
                    vertical: 6,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.card,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: HyfaeColors.border, width: 0.5),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        l10n.composeSuggestTagsPrompt,
                        style: const TextStyle(
                          fontSize: 11,
                          color: HyfaeColors.textMuted,
                        ),
                      ),
                      const SizedBox(width: 6),
                      GestureDetector(
                        onTap: _askForSuggestions,
                        child: Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 3,
                          ),
                          decoration: BoxDecoration(
                            color: HyfaeColors.accentDim,
                            borderRadius: BorderRadius.circular(10),
                            border: Border.all(
                              color: HyfaeColors.accent.withValues(alpha: 0.4),
                            ),
                          ),
                          child: Text(
                            l10n.composeSuggestTagsAction,
                            style: const TextStyle(
                              fontSize: 11,
                              color: HyfaeColors.accent,
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ],

              Wrap(
                spacing: 4,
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
                  label: Text(l10n.geohashLabel(_placeGeohash!)),
                  onDeleted: () => setState(() => _placeGeohash = null),
                ),
              if (_mentionedEvent != null)
                InputChip(
                  avatar: const Icon(Icons.event_available, size: 16),
                  label: Text(_mentionedEvent!.title),
                  onDeleted: () => setState(() => _mentionedEvent = null),
                ),

              TagSelectionField(
                key: const ValueKey('compose-tag-selector'),
                selectedTags: _selectedTags,
                onChanged: (tags) => setState(() {
                  _selectedTags
                    ..clear()
                    ..addAll(tags);
                }),
                addButtonLabel: l10n.composeAddTagsButton,
                searchHint: l10n.composeTagSearchHint,
                allowAliases: true,
              ),

              const SizedBox(height: 12),

              // Mention a single post (v1): a post-id input the user pastes
              // from the mention-picker. The backend resolves it before
              // signing — an unknown/self-mention is a hard request error.
              InkWell(
                onTap: () => setState(() => _showMention = !_showMention),
                borderRadius: BorderRadius.circular(8),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 12,
                    vertical: 8,
                  ),
                  decoration: BoxDecoration(
                    color: _showMention
                        ? HyfaeColors.accentDim
                        : HyfaeColors.card,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: _showMention
                          ? HyfaeColors.accent
                          : HyfaeColors.border,
                      width: 0.5,
                    ),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.link_outlined,
                        size: 16,
                        // Selected-chip label tier (accentDim fill; see the
                        // language chip above for the measured pair).
                        color: _showMention
                            ? HyfaeTokens.chipLabelSelected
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
                              ? HyfaeTokens.chipLabelSelected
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
                        vertical: 8,
                        horizontal: 12,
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

              // Intent toggle. Only with a mention set: the composer's
              // compass is an evaluation of the MENTIONED post (the
              // thread screen's rule — "replying with the compass set
              // is also an evaluation of the post being replied to" —
              // the mention is the composer's reply-target analog), so
              // without one there is nothing for it to rate and the
              // control would be inert.
              if (_showMention) ...[
                const SizedBox(height: 12),
                InkWell(
                  onTap: () => setState(() => _showIntent = !_showIntent),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 12,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: _showIntent
                          ? HyfaeColors.accentDim
                          : HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: _showIntent
                            ? HyfaeColors.accent
                            : HyfaeColors.border,
                        width: 0.5,
                      ),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          _showIntent
                              ? Icons.compass_calibration
                              : Icons.compass_calibration_outlined,
                          size: 16,
                          // Selected-chip label tier (accentDim fill).
                          color: _showIntent
                              ? HyfaeTokens.chipLabelSelected
                              : HyfaeColors.textMuted,
                        ),
                        const SizedBox(width: 6),
                        Text(
                          _showIntent
                              ? l10n.composeIntentSet
                              : l10n.composeAddIntent,
                          style: TextStyle(
                            fontSize: 11,
                            color: _showIntent
                                ? HyfaeTokens.chipLabelSelected
                                : HyfaeColors.textMuted,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],

              // Compass grid (see the toggle above: only meaningful
              // when a mention names the post being evaluated).
              if (_showMention && _showIntent) ...[
                const SizedBox(height: 12),
                CompassGrid(
                  x: _intentX,
                  y: _intentY,
                  size: 200,
                  axisLabels: CompassAxisLabels(
                    highQuality: l10n.compassAxisHighQuality,
                    lowQuality: l10n.compassAxisLowQuality,
                    disagree: l10n.compassAxisDisagree,
                    agree: l10n.compassAxisAgree,
                  ),
                  onPositionChanged: (x, y) => setState(() {
                    _intentX = x;
                    _intentY = y;
                  }),
                ),
                const SizedBox(height: 4),
                Text(
                  l10n.composeIntentCaption,
                  style: TextStyle(fontSize: 9, color: HyfaeColors.textMuted),
                ),
              ],

              const SizedBox(height: 16),
              Align(
                alignment: Alignment.centerRight,
                child: GestureDetector(
                  // The empty composer's submit is disabled, not merely
                  // chatty: an always-live primary button on an empty
                  // draft invites a tap whose only answer is a
                  // snack-bar. Typing rebuilds the screen (the content
                  // field's onChanged), so this flips as the draft fills.
                  onTap: (_posting || !_hasContent) ? null : _submitPost,
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 5,
                    ),
                    decoration: BoxDecoration(
                      color: _hasContent
                          ? HyfaeColors.accentDim
                          : HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: _hasContent
                            ? HyfaeColors.accent
                            : HyfaeColors.border,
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
                            // The screen's primary action, and until now the
                            // only state of it any artifact showed was the
                            // disabled one (the harness shoots the empty
                            // composer) - so its ENABLED pairing, accent on
                            // accentDim at 2.17:1, was never measured and
                            // never looked at.
                            l10n.composeSprout,
                            style: TextStyle(
                              color: _hasContent
                                  ? HyfaeTokens.chipLabelSelected
                                  : HyfaeColors.textMuted,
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
