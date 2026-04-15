import 'package:flutter/material.dart';

import '../models/context_note.dart';
import '../theme/app_theme.dart';
import 'avatar_widget.dart';

/// Displays community-sourced WoT context below a feed post.
///
/// Drop this into [TwitterPostCard] (or any post widget) by passing a
/// non-null [AggregatedContext] object:
///
/// ```dart
/// if (post.aggregatedContext != null)
///   AggregatedContextBox(
///     context: post.aggregatedContext!,
///     onHelpful: () { /* TODO: POST /wot/context/:noteId/helpful */ },
///   ),
/// ```
///
/// Backend hook:
///   - Fetch context via `GET /wot/context/:postId`
///   - Report "Helpful" via `POST /wot/context/:noteId/helpful`
class AggregatedContextBox extends StatefulWidget {
  const AggregatedContextBox({
    super.key,
    required this.aggregatedContext,
    this.onHelpful,
  });

  final AggregatedContext aggregatedContext;

  /// Called when the user taps "Helpful" on the top note.
  /// Backend hook: send `POST /wot/context/<topNote.authorId>/helpful`
  final VoidCallback? onHelpful;

  @override
  State<AggregatedContextBox> createState() => _AggregatedContextBoxState();
}

class _AggregatedContextBoxState extends State<AggregatedContextBox> {
  bool _expanded = false;
  bool _markedHelpful = false;

  @override
  Widget build(BuildContext context) {
    final AggregatedContext ctx = widget.aggregatedContext;
    final ContextNote? topNote = ctx.topNote;
    final List<ContextNote> extras = ctx.extraNotes;

    // Pick a warning colour based on the dominant label.
    final Color accentColor = _labelColor(ctx.dominantLabel);

    return ClipRRect(
      borderRadius: BorderRadius.circular(8),
      child: Container(
        margin: const EdgeInsets.only(top: 8),
        decoration: BoxDecoration(
          color: HyfaeColors.spore,
          border: Border(
            left: BorderSide(color: accentColor, width: 3),
            top: const BorderSide(color: HyfaeColors.border, width: 0.5),
            right: const BorderSide(color: HyfaeColors.border, width: 0.5),
            bottom: const BorderSide(color: HyfaeColors.border, width: 0.5),
          ),
        ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          // ── Header ──────────────────────────────────────────────────────
          Padding(
            padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
            child: Row(
              children: <Widget>[
                Icon(Icons.warning_amber_rounded, size: 12, color: accentColor),
                const SizedBox(width: 5),
                Expanded(
                  child: Text(
                    '${ctx.count} user${ctx.count == 1 ? '' : 's'} in your network '
                    'rated this as ${ctx.dominantLabel}',
                    style: TextStyle(
                      color: accentColor,
                      fontSize: 10,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ),
          ),

          if (topNote != null) ...<Widget>[
            const Divider(height: 1, thickness: 0.5, color: HyfaeColors.border),

            // ── Top Note ─────────────────────────────────────────────────
            Padding(
              padding: const EdgeInsets.fromLTRB(10, 8, 10, 0),
              child: _NoteRow(note: topNote),
            ),

            // ── Helpful button ───────────────────────────────────────────
            Padding(
              padding: const EdgeInsets.fromLTRB(10, 4, 10, 8),
              child: GestureDetector(
                onTap: _markedHelpful
                    ? null
                    : () {
                        setState(() => _markedHelpful = true);
                        widget.onHelpful?.call();
                      },
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Icon(
                      _markedHelpful
                          ? Icons.thumb_up
                          : Icons.thumb_up_alt_outlined,
                      size: 11,
                      color: _markedHelpful
                          ? HyfaeColors.accent
                          : HyfaeColors.textMuted,
                    ),
                    const SizedBox(width: 4),
                    Text(
                      _markedHelpful ? 'Helpful – thanks' : 'Helpful',
                      style: TextStyle(
                        fontSize: 10,
                        color: _markedHelpful
                            ? HyfaeColors.accent
                            : HyfaeColors.textMuted,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],

          // ── Expandable extra notes ────────────────────────────────────
          if (extras.isNotEmpty) ...<Widget>[
            const Divider(height: 1, thickness: 0.5, color: HyfaeColors.border),
            GestureDetector(
              onTap: () => setState(() => _expanded = !_expanded),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                child: Row(
                  children: <Widget>[
                    Text(
                      _expanded
                          ? 'Hide notes'
                          : 'Show ${extras.length} more note${extras.length == 1 ? '' : 's'}',
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 10,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                    const SizedBox(width: 3),
                    Icon(
                      _expanded
                          ? Icons.expand_less
                          : Icons.expand_more,
                      size: 12,
                      color: HyfaeColors.accent,
                    ),
                  ],
                ),
              ),
            ),
            AnimatedCrossFade(
              duration: const Duration(milliseconds: 200),
              crossFadeState: _expanded
                  ? CrossFadeState.showFirst
                  : CrossFadeState.showSecond,
              firstChild: Column(
                children: extras
                    .map(
                      (ContextNote note) => Padding(
                        padding: const EdgeInsets.fromLTRB(10, 4, 10, 6),
                        child: _NoteRow(note: note),
                      ),
                    )
                    .toList(growable: false),
              ),
              secondChild: const SizedBox.shrink(),
            ),
          ],
        ],
      ),
    ));
  }

  /// Maps a dominant label to a colour accent.
  Color _labelColor(String label) {
    final String l = label.toLowerCase();
    if (l.contains('destructive') ||
        l.contains('spam') ||
        l.contains('misinf')) {
      return HyfaeColors.red;
    }
    if (l.contains('mislead') || l.contains('unverif')) {
      return HyfaeColors.amber;
    }
    return HyfaeColors.textDim;
  }
}

/// Single compact note row (avatar + author name + text).
class _NoteRow extends StatelessWidget {
  const _NoteRow({required this.note});

  final ContextNote note;

  @override
  Widget build(BuildContext context) {
    final String initials = note.authorName.isNotEmpty
        ? note.authorName.substring(0, 1).toUpperCase()
        : '?';

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        AvatarWidget(
          url: note.authorAvatarUrl,
          radius: 10,
          initials: initials,
        ),
        const SizedBox(width: 6),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(
                note.authorName,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 10,
                  fontWeight: FontWeight.w500,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                note.text,
                style: const TextStyle(
                  color: HyfaeColors.text,
                  fontSize: 11,
                  height: 1.4,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
