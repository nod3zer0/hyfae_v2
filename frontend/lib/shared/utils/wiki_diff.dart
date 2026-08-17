import 'package:diff_match_patch/diff_match_patch.dart' as dmp;

/// What a [WikiDiffHunk] represents relative to "mine" (the base/current text) vs.
/// "theirs" (the alternate/proposed text).
enum WikiDiffHunkKind {
  /// Identical in both texts - no choice to make.
  same,

  /// Present in mine, absent in theirs (theirs deleted it).
  removed,

  /// Absent in mine, present in theirs (theirs added it).
  added,

  /// Present in both, but different - a real two-way choice.
  changed,
}

class WikiDiffHunk {
  const WikiDiffHunk({
    required this.kind,
    this.mineLines = const <String>[],
    this.theirsLines = const <String>[],
  });

  final WikiDiffHunkKind kind;
  final List<String> mineLines;
  final List<String> theirsLines;
}

/// Computes a line-level diff between [mineText] and [theirsText], grouped into hunks a
/// "keep mine / take theirs / keep both" UI can act on. Uses diff_match_patch's
/// char-level [dmp.diff] under the hood via the classic line-to-char encoding trick
/// (each unique line becomes one synthetic character) so the diff itself operates on
/// whole lines rather than fragmenting into meaningless word/char-level pieces, and
/// stays fast on long articles (the char-level algorithm's cost depends on input
/// length, not article length, once each line is one character).
List<WikiDiffHunk> computeWikiDiffHunks(String mineText, String theirsText) {
  final List<String> lineArray = <String>[''];
  final Map<String, int> lineHash = <String, int>{};

  String encode(String text) {
    final StringBuffer buffer = StringBuffer();
    for (final String token in _lineTokens(text)) {
      final int index = lineHash.putIfAbsent(token, () {
        lineArray.add(token);
        return lineArray.length - 1;
      });
      buffer.writeCharCode(index);
    }
    return buffer.toString();
  }

  final String encodedMine = encode(mineText);
  final String encodedTheirs = encode(theirsText);

  final List<dmp.Diff> diffs = dmp.diff(encodedMine, encodedTheirs, checklines: false);
  dmp.cleanupSemantic(diffs);

  String decode(String encoded) => encoded.runes.map((int c) => lineArray[c]).join();

  final List<WikiDiffHunk> hunks = <WikiDiffHunk>[];
  int i = 0;
  while (i < diffs.length) {
    final dmp.Diff d = diffs[i];

    if (d.operation == dmp.DIFF_EQUAL) {
      final List<String> lines = _splitLines(decode(d.text));
      hunks.add(WikiDiffHunk(kind: WikiDiffHunkKind.same, mineLines: lines, theirsLines: lines));
      i++;
      continue;
    }

    // A delete immediately followed by an insert (or vice versa, cleanupSemantic
    // doesn't guarantee ordering) is one "changed" hunk with a real two-way choice,
    // not two unrelated removed/added hunks.
    String? mine;
    String? theirs;
    if (d.operation == dmp.DIFF_DELETE) {
      mine = decode(d.text);
    } else {
      theirs = decode(d.text);
    }

    int next = i + 1;
    if (next < diffs.length && diffs[next].operation != dmp.DIFF_EQUAL && diffs[next].operation != d.operation) {
      if (diffs[next].operation == dmp.DIFF_DELETE) {
        mine = decode(diffs[next].text);
      } else {
        theirs = decode(diffs[next].text);
      }
      next++;
    }

    final WikiDiffHunkKind kind = mine != null && theirs != null
        ? WikiDiffHunkKind.changed
        : mine != null
            ? WikiDiffHunkKind.removed
            : WikiDiffHunkKind.added;
    hunks.add(WikiDiffHunk(
      kind: kind,
      mineLines: mine != null ? _splitLines(mine) : const <String>[],
      theirsLines: theirs != null ? _splitLines(theirs) : const <String>[],
    ));
    i = next;
  }

  return hunks;
}

/// Splits [text] into lines the way [_lineTokens] expects to reassemble it: a trailing
/// '\n' produces no trailing empty-string artifact, but genuine blank lines elsewhere
/// are preserved.
List<String> _splitLines(String text) {
  if (text.isEmpty) return const <String>[];
  final List<String> lines = text.split('\n');
  if (lines.isNotEmpty && lines.last.isEmpty) {
    lines.removeLast();
  }
  return lines;
}

/// Tokenizes [text] into per-line strings with the trailing '\n' still attached (except
/// possibly the last, if [text] doesn't end in a newline) - concatenating the tokens
/// back together exactly reconstructs [text]. This is what lets each token become one
/// synthetic character for the line-mode diff without losing whitespace fidelity.
List<String> _lineTokens(String text) {
  if (text.isEmpty) return const <String>[];
  final List<String> parts = text.split('\n');
  final List<String> tokens = <String>[];
  for (int i = 0; i < parts.length; i++) {
    final bool isLast = i == parts.length - 1;
    if (isLast) {
      if (parts[i].isNotEmpty) tokens.add(parts[i]);
    } else {
      tokens.add('${parts[i]}\n');
    }
  }
  return tokens;
}
