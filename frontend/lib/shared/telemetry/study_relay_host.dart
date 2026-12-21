/// Returns the relay identity the study may store without also persisting a
/// literal IP address or a Nostr public key embedded in a hostname. Ordinary
/// public DNS names remain useful for relay-specific diagnosis; sensitive
/// forms become closed categories while the salted relay alias stays stable.
String studyRelayHost(String url) {
  final Uri? parsed = Uri.tryParse(url);
  var host = parsed?.host.isNotEmpty == true ? parsed!.host : url;
  host = host.trim().toLowerCase();
  if (host.startsWith('npub1')) return 'nostr-identity-host';
  if (host.length > 255) host = host.substring(0, 255);

  final String bare = host.startsWith('[') && host.endsWith(']')
      ? host.substring(1, host.length - 1)
      : host;
  if (bare == 'localhost' || bare == '127.0.0.1' || bare == '::1') {
    return 'localhost';
  }
  final RegExpMatch? ipv4 = RegExp(
    r'^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$',
  ).firstMatch(bare);
  if (ipv4 != null) {
    final List<int> parts = <int>[
      for (var i = 1; i <= 4; i++) int.parse(ipv4.group(i)!),
    ];
    if (parts.every((int part) => part <= 255)) {
      final bool private =
          parts[0] == 10 ||
          (parts[0] == 192 && parts[1] == 168) ||
          (parts[0] == 172 && parts[1] >= 16 && parts[1] <= 31) ||
          (parts[0] == 169 && parts[1] == 254);
      return private ? 'private-ip' : 'ip-literal';
    }
  }
  if (bare.contains(':')) return 'ip-literal';
  return host;
}
