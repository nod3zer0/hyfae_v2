import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/providers/media_labels_provider.dart';
import '../../../shared/providers/topic_provider.dart';
import '../../../shared/widgets/tag_chip.dart';
import '../../../shared/engine/engine_helper.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../shared/engine_provider.dart';

class TagRepairSheet extends ConsumerStatefulWidget {
  const TagRepairSheet({
    super.key,
    required this.postId,
    required this.currentTags,
    this.postContent = '',
  });

  final String postId;
  final List<String> currentTags;
  /// The post's own content, the input the content-based suggester
  /// ranks against (ADR 0029's under-tagged repair). Empty on callers
  /// that have no body — the suggest entry point then stays hidden.
  final String postContent;

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required List<String> currentTags,
    String postContent = '',
  }) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (_) => TagRepairSheet(
        postId: postId,
        currentTags: currentTags,
        postContent: postContent,
      ),
    );
  }

  @override
  ConsumerState<TagRepairSheet> createState() => _TagRepairSheetState();
}

class _TagRepairSheetState extends ConsumerState<TagRepairSheet> {
  final TextEditingController _searchController = TextEditingController();
  final List<String> _suggestedTags = [];
  bool _submitting = false;
  bool _showSearch = false;
  // The content-based suggester's answer (ADR 0029's under-tagged
  // repair): fetched once on the explicit ask, never a standing
  // provider — the sheet is transient and its subject is one post.
  List<String> _rankedSuggestions = const <String>[];
  bool _suggesting = false;

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  /// Runs post.suggestTags against the post's own content and offers
  /// the ranked tags as attachable community candidates. Every
  /// absence is empty, never an error — the same contract the
  /// composer's suggest flow renders as nothing.
  Future<void> _suggestFromContent() async {
    if (_suggesting) return;
    setState(() => _suggesting = true);
    try {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postSuggestTags,
        payload: <String, Object?>{
          'content': widget.postContent,
          'tags': widget.currentTags,
          'limit': 6,
        },
      );
      final rows = payload['suggestions'];
      if (!mounted) return;
      setState(() {
        _rankedSuggestions = (rows is List)
            ? rows
                  .whereType<Map>()
                  .map((row) => row['tag'])
                  .whereType<String>()
                  .where((tag) => tag.isNotEmpty)
                  .toList(growable: false)
            : const <String>[];
      });
    } catch (_) {
      // The op's every-absence-is-empty contract; silence, not a
      // surfaced error.
      if (mounted) setState(() => _rankedSuggestions = const <String>[]);
    } finally {
      if (mounted) setState(() => _suggesting = false);
    }
  }

  void _addTag(String tag) {
    final normalized = tag.trim().toLowerCase();
    if (normalized.isNotEmpty && !_suggestedTags.contains(normalized)) {
      setState(() {
        _suggestedTags.add(normalized);
        _searchController.clear();
        _showSearch = false;
      });
    }
  }

  void _acceptCommunityTag(String tag) {
    if (_suggestedTags.contains(tag)) return;
    setState(() {
      _suggestedTags.add(tag);
    });
  }

  void _removeTag(String tag) {
    setState(() {
      _suggestedTags.remove(tag);
    });
  }

  Future<void> _submit() async {
    if (_suggestedTags.isEmpty) return;
    final AppLocalizations l10n = AppLocalizations.of(context);
    setState(() => _submitting = true);
    try {
      // A new tag attaches through the community-tag write path
      // (moderation.tagPost → annotation:tag/<name>): the ordinary
      // per-viewer trust evaluation decides when it applies, the same
      // rule every community candidate follows. A carried tag's
      // removal is a dispute — what rating.dispute's must-carry
      // trust-penalty guard enforces. No new wire kind on either leg.
      final Set<String> current = widget.currentTags
          .map((String tag) => tag.trim().toLowerCase())
          .toSet();
      for (final tag in _suggestedTags) {
        final newSuggestion = !current.contains(tag);
        await ref.read(engineProvider).command(
          module: newSuggestion
              ? BackendEndpoints.moderationModule
              : BackendEndpoints.ratingModule,
          operation: newSuggestion
              ? BackendEndpoints.moderationTagPost
              : BackendEndpoints.ratingDispute,
          payload: newSuggestion
              ? <String, Object?>{'postId': widget.postId, 'tag': tag}
              : <String, Object?>{'postId': widget.postId, 'tag': tag},
        );
      }
      // Repaired tags also feed the local suggestion list.
      for (final tag in _suggestedTags) {
        await ref.read(tagSuggestionsProvider.notifier).recordUsed(tag);
      }
      if (mounted) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(l10n.tagRepairSubmitted)));
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(l10n.tagRepairFailed(e.toString())),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // Local suggestions from recently used tags — tags are flat and global
    // with no registry to consult (ticket 29).
    final recentTags = ref.watch(tagSuggestionsProvider);
    final query = _searchController.text.toLowerCase();
    final filtered = query.isEmpty
        ? recentTags
        : recentTags.where((t) => t.contains(query)).toList();
    final communitySuggestions =
        ref.watch(mediaTagSuggestionsProvider(widget.postId)).asData?.value ??
        const <MediaTagSuggestionView>[];
    final current = widget.currentTags
        .map((tag) => tag.trim().toLowerCase())
        .toSet();
    final visibleCommunitySuggestions = communitySuggestions
        .where(
          (suggestion) =>
              !current.contains(suggestion.tag) &&
              !_suggestedTags.contains(suggestion.tag),
        )
        .toList(growable: false);
    final keyboardHeight = MediaQuery.of(context).viewInsets.bottom;

    return Container(
      decoration: const BoxDecoration(
        color: HyfaeColors.bg,
        borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
      ),
      padding: EdgeInsets.only(
        bottom: keyboardHeight + 20,
        top: 20,
        left: 20,
        right: 20,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Text(
                l10n.tagRepairTitle,
                style: const TextStyle(
                  color: HyfaeColors.text,
                  fontSize: 16,
                  fontWeight: FontWeight.bold,
                ),
              ),
              const Spacer(),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close, color: HyfaeColors.textMuted),
              ),
            ],
          ),
          const SizedBox(height: 8),

          // Current tags
          if (widget.currentTags.isNotEmpty) ...[
            Text(
              l10n.tagRepairCurrentTags,
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 11,
              ),
            ),
            const SizedBox(height: 4),
            Wrap(
              spacing: 4,
              runSpacing: 4,
              children: widget.currentTags
                  .map((tag) => TagChip(tag: tag))
                  .toList(),
            ),
            const SizedBox(height: 12),
          ],

          if (visibleCommunitySuggestions.isNotEmpty) ...[
            Text(
              l10n.tagRepairCommunitySuggestions,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
            ),
            const SizedBox(height: 4),
            Wrap(
              spacing: 6,
              runSpacing: 4,
              children: visibleCommunitySuggestions.map((suggestion) {
                return Semantics(
                  button: true,
                  label: l10n.tagRepairAcceptCommunitySuggestion(
                    suggestion.tag,
                  ),
                  child: ActionChip(
                    label: Text('#${suggestion.tag}'),
                    avatar: const Icon(Icons.add, size: 14),
                    onPressed: () => _acceptCommunityTag(suggestion.tag),
                    backgroundColor: HyfaeColors.accentDim,
                    side: BorderSide(
                      color: HyfaeColors.accent.withValues(alpha: 0.3),
                    ),
                    visualDensity: VisualDensity.compact,
                  ),
                );
              }).toList(),
            ),
            const SizedBox(height: 12),
          ],

          // The content-based suggester's answer (ADR 0029's
          // under-tagged repair): an explicit ask per sheet — the
          // ranked tags attach as community candidates like any other.
          if (widget.postContent.trim().isNotEmpty &&
              visibleCommunitySuggestions.isEmpty) ...[
            TextButton.icon(
              onPressed: _suggesting ? null : _suggestFromContent,
              icon: _suggesting
                  ? const SizedBox(
                      width: 12,
                      height: 12,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.auto_awesome, size: 14),
              label: Text(
                l10n.tagRepairSuggestFromContent,
                style: const TextStyle(fontSize: 11),
              ),
            ),
            if (_rankedSuggestions.isNotEmpty) ...[
              const SizedBox(height: 4),
              Wrap(
                spacing: 6,
                runSpacing: 4,
                children: _rankedSuggestions
                    .where(
                      (tag) =>
                          !current.contains(tag) &&
                          !_suggestedTags.contains(tag),
                    )
                    .map((tag) {
                      return Semantics(
                        button: true,
                        label: l10n.tagRepairAcceptCommunitySuggestion(tag),
                        child: ActionChip(
                          label: Text('#$tag'),
                          avatar: const Icon(Icons.add, size: 14),
                          onPressed: () => _acceptCommunityTag(tag),
                          backgroundColor: HyfaeColors.accentDim,
                          side: BorderSide(
                            color: HyfaeColors.accent.withValues(alpha: 0.3),
                          ),
                          visualDensity: VisualDensity.compact,
                        ),
                      );
                    })
                    .toList(),
              ),
            ],
            const SizedBox(height: 8),
          ],

          // Suggested tags
          Text(
            l10n.tagRepairSuggestedTags,
            style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
          ),
          const SizedBox(height: 4),
          if (_suggestedTags.isNotEmpty)
            Wrap(
              spacing: 6,
              runSpacing: 4,
              children: _suggestedTags.map((tag) {
                return Chip(
                  label: Text(
                    '#$tag',
                    // The chip's own backgroundColor is accentDim below:
                    // the selected-chip pairing (2.17:1 as shipped,
                    // theme_contrast_test.dart).
                    style: const TextStyle(
                      color: HyfaeTokens.chipLabelSelected,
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
                );
              }).toList(),
            ),
          const SizedBox(height: 8),

          // Tag search
          if (_showSearch) ...[
            TextField(
              controller: _searchController,
              autofocus: true,
              onChanged: (_) => setState(() {}),
              onSubmitted: (value) {
                if (value.trim().isNotEmpty) {
                  _addTag(value);
                }
              },
              style: const TextStyle(color: HyfaeColors.text, fontSize: 12),
              decoration: InputDecoration(
                hintText: l10n.tagRepairSearchHint,
                hintStyle: TextStyle(
                  color: HyfaeColors.textMuted,
                  fontSize: 12,
                ),
                prefixIcon: const Icon(
                  Icons.tag,
                  size: 16,
                  color: HyfaeColors.textMuted,
                ),
                isDense: true,
                contentPadding: const EdgeInsets.symmetric(
                  vertical: 8,
                  horizontal: 12,
                ),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                ),
              ),
            ),
            if (filtered.isNotEmpty)
              Material(
                color: Colors.transparent,
                child: Container(
                  constraints: const BoxConstraints(maxHeight: 120),
                  child: ListView(
                    shrinkWrap: true,
                    padding: EdgeInsets.zero,
                    children: filtered
                        .where((t) => !_suggestedTags.contains(t))
                        .take(6)
                        .map(
                          (tag) => ListTile(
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
                          ),
                        )
                        .toList(),
                  ),
                ),
              ),
          ] else
            TextButton.icon(
              onPressed: () => setState(() => _showSearch = true),
              icon: const Icon(Icons.add, size: 14),
              label: Text(
                l10n.tagRepairAddTag,
                style: const TextStyle(fontSize: 11),
              ),
            ),

          const SizedBox(height: 16),

          // Submit
          SizedBox(
            width: double.infinity,
            child: FilledButton.icon(
              onPressed: _suggestedTags.isEmpty || _submitting ? null : _submit,
              icon: _submitting
                  ? const SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: HyfaeColors.accent,
                      ),
                    )
                  : const Icon(Icons.send, size: 16),
              label: Text(l10n.tagRepairSubmit),
            ),
          ),
        ],
      ),
    );
  }
}
