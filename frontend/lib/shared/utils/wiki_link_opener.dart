import 'package:flutter/foundation.dart'
    show defaultTargetPlatform, TargetPlatform, visibleForTesting;
import 'package:url_launcher/url_launcher.dart';

/// Opens [uri] in the platform's default browser. Shared by the wiki
/// reading surface and any other markdown surface that reports a non-wiki
/// link tap: one policy, one place — a scheme we can't hand to the platform
/// (mailto:, tel:, and friends on builds without the scheme handler) is
/// quietly ignored rather than throwing at the reader.
Future<void> openExternalLink(Uri uri) => launchUrl(uri,
    mode: defaultTargetPlatform == TargetPlatform.android
        ? LaunchMode.externalApplication
        : LaunchMode.platformDefault);

/// The URI schemes the wiki reading surface hands to [openExternalLink] —
/// `http(s)` only. Other schemes stay inert rather than routing arbitrary
/// `file:`/`javascript:`-shaped hrefs to the platform.
@visibleForTesting
const Set<String> kExternalLinkSchemes = <String>{'http', 'https'};

/// True when [href] is an external link the reading surface opens in a
/// browser — the gate every markdown `onTapLink` in the wiki module goes
/// through before calling [openExternalLink].
bool isLaunchableExternalHref(String? href) {
  if (href == null) return false;
  final Uri? uri = Uri.tryParse(href);
  return uri != null &&
      uri.hasScheme &&
      kExternalLinkSchemes.contains(uri.scheme);
}
