import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/utils/nostr_event_link.dart';

const eventId =
    '0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20';
const author =
    '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';
const golden =
    'nevent1qqsqzqsrqszsvpcgpy9qkrqdpc83qygjzv2p29shrqv35xcur50p7gqpzdmhxue69uhhyetvv9ujuetcv9khqmr9qy28wumn8ghj7cnpvd4h2upwv4uxzmtsd3jsygpm7rrrljungc6q0tuh5hj7ue863q73qlheu4vywtzwhx42a7j9n5gnlhps';

void main() {
  test('nevent encoding matches go-nostr and round trips its hints', () {
    final encoded = encodeNevent(
      eventId,
      author: author,
      relays: const ['wss://relay.example', 'wss://backup.example'],
    );
    expect(encoded, golden);
    final decoded = decodeNevent(encoded!);
    expect(decoded?.id, eventId);
    expect(decoded?.author, author);
    expect(decoded?.relays, ['wss://relay.example', 'wss://backup.example']);
    expect(decodeNevent('nostr:$encoded')?.id, eventId);
  });

  test('invalid ids, authors, checksums and pointer kinds are rejected', () {
    expect(encodeNevent('01'), isNull);
    expect(encodeNevent(eventId, author: 'bad'), isNull);
    expect(decodeNevent('${golden}q'), isNull);
    expect(
      decodeNevent(
        'npub180cvv07tjdrrgpa0j7j7tmnyl2yr6yr7l8j4s3evf6u64th6gkwsyjh6w6',
      ),
      isNull,
    );
  });

  test('unsafe relay hints are omitted rather than becoming destinations', () {
    final encoded = encodeNevent(
      eventId,
      relays: const [
        'https://not-a-relay.example',
        'ws://user:pass@relay.example',
        'wss://valid.example',
      ],
    );
    expect(decodeNevent(encoded!)?.relays, ['wss://valid.example']);
  });
}
