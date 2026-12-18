import 'npub.dart';

class NostrEventLink {
  const NostrEventLink({required this.id, this.author, this.relays = const []});

  final String id;
  final String? author;
  final List<String> relays;

  String encode() => encodeNevent(id, author: author, relays: relays)!;
}

String? encodeNevent(
  String eventId, {
  String? author,
  List<String> relays = const [],
}) {
  final List<int>? id = _hex32(eventId);
  if (id == null) return null;
  final List<int> tlv = <int>[0, 32, ...id];
  var relayCount = 0;
  for (final String candidate in relays) {
    if (relayCount == 4) break;
    final String relay = candidate.trim();
    final Uri? uri = Uri.tryParse(relay);
    if (uri == null ||
        (uri.scheme != 'wss' && uri.scheme != 'ws') ||
        uri.host.isEmpty ||
        uri.userInfo.isNotEmpty) {
      continue;
    }
    final List<int> bytes = relay.codeUnits;
    if (bytes.length > 255) continue;
    tlv.addAll(<int>[1, bytes.length, ...bytes]);
    relayCount++;
  }
  if (author != null && author.isNotEmpty) {
    final List<int>? pubkey = _hex32(author);
    if (pubkey == null) return null;
    tlv.addAll(<int>[2, 32, ...pubkey]);
  }
  return encodeBech32Data('nevent', tlv);
}

/// Decodes an event pointer and discards malformed relay hints rather than
/// allowing a share link to turn into an arbitrary network destination.
NostrEventLink? decodeNevent(String input) {
  final String value = input.startsWith('nostr:') ? input.substring(6) : input;
  final List<int>? bytes = decodeBech32Data('nevent', value);
  if (bytes == null) return null;
  String? id;
  String? author;
  final List<String> relays = <String>[];
  var offset = 0;
  while (offset < bytes.length) {
    if (offset + 2 > bytes.length) return null;
    final int type = bytes[offset];
    final int length = bytes[offset + 1];
    offset += 2;
    if (length == 0 || offset + length > bytes.length) return null;
    final List<int> value = bytes.sublist(offset, offset + length);
    offset += length;
    switch (type) {
      case 0:
        if (length != 32 || id != null) return null;
        id = _hex(value);
      case 1:
        final String relay = String.fromCharCodes(value);
        final Uri? uri = Uri.tryParse(relay);
        if (uri != null &&
            (uri.scheme == 'wss' || uri.scheme == 'ws') &&
            uri.host.isNotEmpty &&
            uri.userInfo.isEmpty &&
            relays.length < 4) {
          relays.add(relay);
        }
      case 2:
        if (length != 32) return null;
        author = _hex(value);
      default:
        // NIP-19 reserves other TLV types; unknown entries are not pointers
        // this app acts on, but they do not invalidate the event ID.
        break;
    }
  }
  return id == null
      ? null
      : NostrEventLink(id: id, author: author, relays: relays);
}

List<int>? _hex32(String value) {
  if (value.length != 64) return null;
  final List<int> out = <int>[];
  for (var i = 0; i < value.length; i += 2) {
    final int? byte = int.tryParse(value.substring(i, i + 2), radix: 16);
    if (byte == null) return null;
    out.add(byte);
  }
  return out;
}

String _hex(List<int> bytes) =>
    bytes.map((int b) => b.toRadixString(16).padLeft(2, '0')).join();
