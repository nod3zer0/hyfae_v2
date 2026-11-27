import 'package:flutter/services.dart';

/// Native copy: a straight Clipboard.setData. Failures are surfaced as
/// false rather than thrown past fire-and-forget call sites.
Future<bool> copyText(String text) async {
  try {
    await Clipboard.setData(ClipboardData(text: text));
    return true;
  } catch (_) {
    return false;
  }
}
