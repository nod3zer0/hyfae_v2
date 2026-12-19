import 'package:flutter/foundation.dart';

import 'nostr_event_link.dart';

/// Parses the canonical `https://host/p/<nevent>` and native `hyfae://p/<nevent>`
/// forms. Unknown paths and malformed pointers are ordinary app opens.
NostrEventLink? sharedEventFromUri(Uri uri) {
  if (uri.scheme == 'nostr') {
    return decodeNevent(uri.path);
  }
  if (uri.scheme == 'hyfae') {
    if (uri.host == 'p' && uri.pathSegments.length == 1) {
      return decodeNevent(uri.pathSegments.single);
    }
    if (uri.pathSegments.length == 2 && uri.pathSegments.first == 'p') {
      return decodeNevent(uri.pathSegments[1]);
    }
    return null;
  }
  if (uri.scheme != 'https' && uri.scheme != 'http') return null;
  for (var i = 0; i + 1 < uri.pathSegments.length; i++) {
    if (uri.pathSegments[i] == 'p') {
      return decodeNevent(Uri.decodeComponent(uri.pathSegments[i + 1]));
    }
  }
  return null;
}

NostrEventLink? initialWebSharedEvent() {
  if (!kIsWeb) return null;
  return sharedEventFromUri(Uri.base);
}

/// Public HTTPS form for external shares. A deployment sets HYFAE_CLIENT_URL;
/// an actual web deployment uses its own origin. Without either, callers keep
/// the portable nostr: URI rather than inventing a host.
String? publicEventLocation(String eventLink) {
  const configured = String.fromEnvironment('HYFAE_CLIENT_URL');
  if (configured.isNotEmpty) {
    final base = Uri.tryParse(configured);
    if (base != null && base.scheme == 'https' && base.host.isNotEmpty) {
      return '${configured.replaceAll(RegExp(r'/+$'), '')}/p/$eventLink';
    }
  }
  if (kIsWeb) {
    return '${Uri.base.origin}/p/$eventLink';
  }
  return null;
}
