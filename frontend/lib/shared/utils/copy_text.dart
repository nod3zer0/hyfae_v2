import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:web/web.dart' as web;

/// Copy text to the platform clipboard with a boolean answer the caller can
/// surface. [Clipboard.setData] on web resolves through the async Clipboard
/// API, which is unavailable outside a secure context (a LAN-served WASM
/// build) and in frames without write permission — and the failure is a
/// rejected Future the fire-and-forget call sites never see, which is the
/// "copy silently does nothing" report on the WASM build. The fallback is
/// the hidden-textarea + execCommand path, deprecated but the only thing
/// that works in insecure contexts.
Future<bool> copyText(String text) async {
  if (kIsWeb) {
    try {
      await Clipboard.setData(ClipboardData(text: text));
      return true;
    } catch (_) {
      return _execCommandCopy(text);
    }
  }
  try {
    await Clipboard.setData(ClipboardData(text: text));
    return true;
  } catch (_) {
    return false;
  }
}

// The hidden-textarea fallback: select the text and ask the document to
// copy the selection. Requires a user gesture to be in flight — call sites
// run inside onTap handlers, so it is.
bool _execCommandCopy(String text) {
  try {
    final web.HTMLTextAreaElement area =
        web.document.createElement('textarea') as web.HTMLTextAreaElement
          ..value = text
          ..style.position = 'fixed'
          ..style.opacity = '0';
    web.document.body!.append(area);
    area.focus();
    area.select();
    final bool ok = web.document.execCommand('copy');
    area.remove();
    return ok;
  } catch (_) {
    return false;
  }
}
