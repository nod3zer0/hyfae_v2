import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/utils/npub.dart';

/// kind-0-profiles ticket 03: the display fallback for an author with
/// no ingested metadata is the bech32 npub spelling of their pubkey,
/// encoded locally (no dependency). The vector is go-nostr's own
/// output for the same key — the two encoders must agree byte for
/// byte, or a name copied out of this app would not resolve in any
/// standard Nostr client.
void main() {
  test('encodeNpub matches the reference vector', () {
    // nip19.EncodePublicKey of this hex (go-nostr v0.52.3):
    const String hex =
        '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';
    expect(
      encodeNpub(hex),
      'npub180cvv07tjdrrgpa0j7j7tmnyl2yr6yr7l8j4s3evf6u64th6gkwsyjh6w6',
    );
  });

  test('encodeNpub rejects non-32-byte hex', () {
    expect(encodeNpub('nothex'), isNull);
    expect(encodeNpub(''), isNull);
    expect(encodeNpub('3bf0'), isNull);
  });

  test('shortPubkey keeps the head and tail of the npub', () {
    const String hex =
        '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';
    expect(shortPubkey(hex), 'npub180c…h6w6');
  });

  test('shortPubkey degrades to the hex for a malformed key', () {
    // An author pubkey that is not valid hex still renders something
    // short, never a null crash or a 64-char blob: the raw string's
    // own head and tail.
    expect(shortPubkey('malformed-but-short'), 'malforme…hort');
    expect(shortPubkey('short'), 'short'); // short enough as-is
  });
}
