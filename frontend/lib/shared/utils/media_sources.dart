class MediaMirrorInputException implements Exception {
  const MediaMirrorInputException();
}

/// Parses the composer's comma/whitespace-separated direct-file mirror URLs.
/// The backend enforces the same bound and all network safety gates; this
/// gives the author an actionable error before an upload starts.
List<String> parseMediaFallbackInput(String input) {
  final urls = <String>[];
  final seen = <String>{};
  for (final raw in input.trim().split(RegExp(r'[\s,]+'))) {
    final candidate = raw.trim();
    if (candidate.isEmpty || seen.contains(candidate)) continue;
    final uri = Uri.tryParse(candidate);
    if (candidate.length > 2048 ||
        uri == null ||
        (uri.scheme != 'https' && uri.scheme != 'http') ||
        uri.host.isEmpty ||
        uri.userInfo.isNotEmpty) {
      throw const MediaMirrorInputException();
    }
    if (urls.length == 4) {
      throw const MediaMirrorInputException();
    }
    seen.add(candidate);
    urls.add(candidate);
  }
  return urls;
}
