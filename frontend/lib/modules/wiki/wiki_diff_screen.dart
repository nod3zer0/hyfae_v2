import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/wiki_diff.dart';

enum _HunkChoice { mine, theirs, both }

/// Line-level diff + cherry-pick between two article revisions. Every divergent hunk
/// (added/removed/changed) gets an explicit "keep mine / take theirs / keep both"
/// choice, defaulting to "theirs" - i.e. the resolved text starts as if the
/// alternate/proposed version were fully adopted, and the reader dials individual
/// hunks back to their own wording. "Use this resolution" returns the assembled text
/// via [Navigator.pop] so callers can feed it into [WikiEditScreen] as a starting draft;
/// callers that only want to look (e.g. the DAG's "Compare" action) can simply not push
/// for a result.
class WikiDiffScreen extends StatefulWidget {
  const WikiDiffScreen({
    super.key,
    required this.primaryLabel,
    required this.primaryContent,
    required this.alternateLabel,
    required this.alternateContent,
  });

  final String primaryLabel;
  final String primaryContent;
  final String alternateLabel;
  final String alternateContent;

  @override
  State<WikiDiffScreen> createState() => _WikiDiffScreenState();
}

class _WikiDiffScreenState extends State<WikiDiffScreen> {
  late final List<WikiDiffHunk> _hunks;
  late final List<_HunkChoice> _choices;

  @override
  void initState() {
    super.initState();
    _hunks = computeWikiDiffHunks(widget.primaryContent, widget.alternateContent);
    _choices = _hunks.map((WikiDiffHunk h) => _HunkChoice.theirs).toList(growable: false);
  }

  String _resolvedText() {
    final List<String> lines = <String>[];
    for (int i = 0; i < _hunks.length; i++) {
      final WikiDiffHunk hunk = _hunks[i];
      if (hunk.kind == WikiDiffHunkKind.same) {
        lines.addAll(hunk.mineLines);
        continue;
      }
      switch (_choices[i]) {
        case _HunkChoice.mine:
          lines.addAll(hunk.mineLines);
        case _HunkChoice.theirs:
          lines.addAll(hunk.theirsLines);
        case _HunkChoice.both:
          lines.addAll(hunk.mineLines);
          lines.addAll(hunk.theirsLines);
      }
    }
    return lines.join('\n');
  }

  int get _divergentCount =>
      _hunks.where((WikiDiffHunk h) => h.kind != WikiDiffHunkKind.same).length;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.wikiCompareRevisionsTitle)),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
            child: Row(
              children: <Widget>[
                _Legend(color: HyfaeColors.red, label: widget.primaryLabel),
                const SizedBox(width: 16),
                _Legend(color: HyfaeColors.accent, label: widget.alternateLabel),
                const Spacer(),
                Text(
                  l10n.wikiDiffCount(_divergentCount),
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView.builder(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              itemCount: _hunks.length,
              itemBuilder: (BuildContext context, int index) {
                final WikiDiffHunk hunk = _hunks[index];
                if (hunk.kind == WikiDiffHunkKind.same) {
                  return _SameHunk(lines: hunk.mineLines);
                }
                return _DivergentHunk(
                  hunk: hunk,
                  choice: _choices[index],
                  primaryLabel: widget.primaryLabel,
                  alternateLabel: widget.alternateLabel,
                  onChoice: (_HunkChoice c) => setState(() => _choices[index] = c),
                );
              },
            ),
          ),
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Align(
                alignment: Alignment.centerRight,
                child: FilledButton.icon(
                  onPressed: () => Navigator.of(context).pop(_resolvedText()),
                  icon: const Icon(Icons.check),
                  label: Text(AppLocalizations.of(context).wikiUseThisResolution),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SameHunk extends StatelessWidget {
  const _SameHunk({required this.lines});

  final List<String> lines;

  @override
  Widget build(BuildContext context) {
    if (lines.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Text(
        lines.join('\n'),
        style: const TextStyle(color: HyfaeColors.textDim, fontSize: 13, height: 1.5),
      ),
    );
  }
}

class _DivergentHunk extends StatelessWidget {
  const _DivergentHunk({
    required this.hunk,
    required this.choice,
    required this.primaryLabel,
    required this.alternateLabel,
    required this.onChoice,
  });

  final WikiDiffHunk hunk;
  final _HunkChoice choice;
  final String primaryLabel;
  final String alternateLabel;
  final ValueChanged<_HunkChoice> onChoice;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      margin: const EdgeInsets.symmetric(vertical: 4),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          if (hunk.mineLines.isNotEmpty)
            Text(
              hunk.mineLines.join('\n'),
              style: TextStyle(
                color: HyfaeColors.red,
                fontSize: 13,
                height: 1.5,
                decoration: choice == _HunkChoice.mine || choice == _HunkChoice.both
                    ? TextDecoration.none
                    : TextDecoration.lineThrough,
              ),
            ),
          if (hunk.mineLines.isNotEmpty && hunk.theirsLines.isNotEmpty) const SizedBox(height: 6),
          if (hunk.theirsLines.isNotEmpty)
            Text(
              hunk.theirsLines.join('\n'),
              style: TextStyle(
                color: HyfaeColors.accent,
                fontSize: 13,
                height: 1.5,
                backgroundColor:
                    choice == _HunkChoice.theirs || choice == _HunkChoice.both
                        ? HyfaeColors.accentGlow
                        : null,
              ),
            ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            children: <Widget>[
              if (hunk.mineLines.isNotEmpty)
                _ChoiceChip(
                  label: l10n.wikiDiffKeepLabel(primaryLabel),
                  selected: choice == _HunkChoice.mine,
                  onTap: () => onChoice(_HunkChoice.mine),
                ),
              if (hunk.theirsLines.isNotEmpty)
                _ChoiceChip(
                  label: l10n.wikiDiffTakeLabel(alternateLabel),
                  selected: choice == _HunkChoice.theirs,
                  onTap: () => onChoice(_HunkChoice.theirs),
                ),
              if (hunk.mineLines.isNotEmpty && hunk.theirsLines.isNotEmpty)
                _ChoiceChip(
                  label: l10n.wikiDiffKeepBoth,
                  selected: choice == _HunkChoice.both,
                  onTap: () => onChoice(_HunkChoice.both),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _ChoiceChip extends StatelessWidget {
  const _ChoiceChip({required this.label, required this.selected, required this.onTap});

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return ChoiceChip(
      label: Text(label, style: const TextStyle(fontSize: 11)),
      selected: selected,
      onSelected: (_) => onTap(),
      selectedColor: HyfaeColors.accentGlow,
      backgroundColor: HyfaeColors.spore,
      side: BorderSide(color: selected ? HyfaeColors.accentDim : HyfaeColors.border, width: 0.5),
    );
  }
}

class _Legend extends StatelessWidget {
  const _Legend({required this.color, required this.label});

  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Container(width: 10, height: 10, decoration: BoxDecoration(color: color, shape: BoxShape.circle)),
        const SizedBox(width: 6),
        Text(label, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 10)),
      ],
    );
  }
}
