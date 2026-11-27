import 'package:flutter/services.dart';
import 'package:web/web.dart' as web;

/// Web copy: the async Clipboard API first, the hidden-textarea +
/// execCommand fallback when it is unavailable (an insecure context — a
/// LAN-served WASM build — or a frame without write permission). The
/// fallback requires a user gesture to be in flight; call sites run
/// inside onTap handlers, so it is.
Future<bool> copyText(String text) async {
  try {
    await Clipboard.setData(ClipboardData(text: text));
    return true;
  } catch (_) {
    return _execCommandCopy(text);
  }
}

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
