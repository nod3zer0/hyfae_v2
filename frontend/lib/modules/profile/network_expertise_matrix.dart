import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import 'network_graph_provider.dart';

/// Who IS trusted, under which tag - second column body of a matrix
/// cell. The trust tier colors reuse the TagChip/WotScoreBadge bands
/// (>= 4 accent, >= 3 amber, else red on the /5 scale): a number's
/// color must mean the same thing everywhere the app prints one.
Color _tierColor(double trust) => trust * 5 >= 4
    ? HyfaeColors.accent
    : trust * 5 >= 3
    ? HyfaeColors.amber
    : HyfaeColors.red;

/// The network expertise matrix (ticket 09 finding 7): every known
/// person down the rows, every tag ANY of them is trusted under across
/// the columns, one cell per (person, tag) pairing this node itself
/// stated - the rendezvous.graph `trustTags`, self-vectored by
/// definition, never the peers' propagated blend (the same honesty the
/// network map's trust tint carries).
///
/// An absent pairing renders NOTHING - an empty cell, never a zero:
/// the map's absent-vs-zero rule, which is exactly what makes the
/// matrix informative as a shape. Where the network HAS stated
/// something, the cell prints the /5 figure the card chips read, in
/// the tier colors they wear, beside the dot the color a11y rule
/// demands alongside any color-only encoding.
class NetworkExpertiseMatrix extends StatelessWidget {
  const NetworkExpertiseMatrix({super.key, required this.people});

  /// The graph view's people, already sliced by the map's filter sheet.
  final List<NetworkGraphPerson> people;

  static const double _nameWidth = 148;
  static const double _cellWidth = 60;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);

    // Columns: the union of tags anyone is trusted under, tag text
    // sorted - they are user words, so locale collation is the only
    // stable order a tag axis has.
    final Set<String> tagSet = <String>{};
    for (final NetworkGraphPerson p in people) {
      tagSet.addAll(p.trustTags.keys);
    }
    final List<String> tags = tagSet.toList()..sort();

    // Rows: only people with at least one stated tag (a row of empty
    // cells is absence squared), the closest ones first: accepted
    // friends, then follows, then everyone else - alphabetical inside
    // a tie. The friend word matches the map's friend badge's meaning.
    final List<NetworkGraphPerson> rows =
        people.where((NetworkGraphPerson p) => p.trustTags.isNotEmpty).toList()
          ..sort((NetworkGraphPerson a, NetworkGraphPerson b) {
            int rank(NetworkGraphPerson p) => p.friend == 'accepted'
                ? 0
                : p.followed
                ? 1
                : 2;
            final int r = rank(a).compareTo(rank(b));
            return r != 0 ? r : a.label.compareTo(b.label);
          });

    if (tags.isEmpty || rows.isEmpty) {
      // The honest empty: a scrollable (pull-to-refresh's rule), an
      // icon wearing the decoration tier, and the sentence in content
      // tier - the map's own empty branch's tier rule, repeated.
      return ListView(
        children: <Widget>[
          const SizedBox(height: 120),
          const Icon(Icons.grid_on, color: HyfaeColors.textMuted, size: 36),
          const SizedBox(height: 12),
          Center(
            child: Text(
              l10n.expertiseMatrixEmpty,
              style: HyfaeText.bodySmall,
              textAlign: TextAlign.center,
            ),
          ),
        ],
      );
    }

    return SingleChildScrollView(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space4),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            _headerRow(l10n, tags),
            for (int i = 0; i < rows.length; i++) ...<Widget>[
              // Hairline separators, whole-width Containers - the
              // one-sided-border rule (the design guard counts
              // BorderSide()s that face one direction).
              Container(height: 0.5, color: HyfaeColors.border),
              _personRow(rows[i], tags),
            ],
          ],
        ),
      ),
    );
  }

  Widget _headerRow(AppLocalizations l10n, List<String> tags) {
    return Row(
      children: <Widget>[
        SizedBox(
          width: _nameWidth,
          child: Text(
            l10n.expertiseMatrixPersonColumn,
            style: HyfaeText.caption,
          ),
        ),
        for (final String tag in tags)
          SizedBox(
            width: _cellWidth,
            // Tags are user words and cannot wrap without elision of
            // the reader's vocabulary, so the column gets a fixed width
            // and the word an ellipsis - the horizontal scroll carries
            // the overflow, never a clipped glyph.
            child: Text(
              '#$tag',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.accent),
            ),
          ),
      ],
    );
  }

  Widget _personRow(NetworkGraphPerson p, List<String> tags) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        children: <Widget>[
          SizedBox(
            width: _nameWidth,
            child: Row(
              children: <Widget>[
                AvatarWidget(radius: 13, name: p.label),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    p.label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: HyfaeText.label.copyWith(
                      color: HyfaeColors.text,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ),
          ),
          for (final String tag in tags)
            SizedBox(width: _cellWidth, child: _cell(p.trustTags[tag])),
        ],
      ),
    );
  }

  /// One cell: dot + figure for a stated tag, whitespace for an absent
  /// one (absence renders nothing - the map's rule and the matrix's
  /// whole information shape).
  Widget _cell(double? trust) {
    if (trust == null) return const SizedBox.shrink();
    final Color color = _tierColor(trust);
    return Row(
      children: <Widget>[
        Container(
          width: 8,
          height: 8,
          decoration: BoxDecoration(color: color, shape: BoxShape.circle),
        ),
        const SizedBox(width: HyfaeTokens.space1),
        Text(
          (trust * 5).toStringAsFixed(1),
          style: HyfaeText.caption.copyWith(
            color: HyfaeColors.text,
            fontWeight: FontWeight.w600,
          ),
        ),
      ],
    );
  }
}
