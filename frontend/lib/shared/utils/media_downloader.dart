import 'dart:io';

import 'package:http/http.dart' as http;
import 'package:path_provider/path_provider.dart';

/// Downloads a media URL to disk. On desktop (Linux/Windows/macOS) this
/// lands in the user's actual Downloads folder; path_provider has no such
/// concept on Android/iOS (scoped storage), so those fall back to the app's
/// own documents directory — still on-disk and inspectable via a file
/// manager, just not indexed in the system gallery/Downloads app.
///
/// Returns the saved file's full path, or null on failure.
Future<String?> downloadMediaToDisk(String url, String suggestedFileName) async {
  final response = await http.get(Uri.parse(url));
  if (response.statusCode != 200) return null;

  final dir = await getDownloadsDirectory() ?? await getApplicationDocumentsDirectory();
  final path = '${dir.path}/$suggestedFileName';
  final file = File(path);
  await file.writeAsBytes(response.bodyBytes);
  return path;
}

/// Best-effort filename for a media attachment: sha256 prefix (falls back to
/// a timestamp if unknown) plus an extension derived from its mime type.
String suggestedMediaFileName({String? sha256, String? mimeType}) {
  final base = (sha256 != null && sha256.isNotEmpty)
      ? sha256.substring(0, sha256.length > 12 ? 12 : sha256.length)
      : 'hyfae_media_${DateTime.now().millisecondsSinceEpoch}';
  final ext = _extensionForMimeType(mimeType);
  return '$base$ext';
}

String _extensionForMimeType(String? mimeType) {
  switch (mimeType) {
    case 'image/jpeg':
      return '.jpg';
    case 'image/png':
      return '.png';
    case 'image/gif':
      return '.gif';
    case 'image/webp':
      return '.webp';
    case 'video/mp4':
      return '.mp4';
    case 'video/webm':
      return '.webm';
    case 'video/quicktime':
      return '.mov';
    default:
      return '';
  }
}
