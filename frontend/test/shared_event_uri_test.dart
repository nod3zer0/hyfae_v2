import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/utils/shared_event_uri.dart';

const encoded =
    'nevent1qqsqzqsrqszsvpcgpy9qkrqdpc83qygjzv2p29shrqv35xcur50p7gqpzdmhxue69uhhyetvv9ujuetcv9khqmr9qy28wumn8ghj7cnpvd4h2upwv4uxzmtsd3jsygpm7rrrljungc6q0tuh5hj7ue863q73qlheu4vywtzwhx42a7j9n5gnlhps';

void main() {
  test('https, custom-scheme, and nostr URIs resolve the same event', () {
    final uris = [
      Uri.parse('https://client.example/p/$encoded'),
      Uri.parse('hyfae://p/$encoded'),
      Uri.parse('nostr:$encoded'),
    ];
    for (final uri in uris) {
      expect(
        sharedEventFromUri(uri)?.id,
        '0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20',
        reason: '$uri',
      );
    }
  });

  test(
    'public share links use a configured host or stay portable nostr URIs',
    () {
      const configured = String.fromEnvironment('HYFAE_CLIENT_URL');
      final location = publicEventLocation(encoded);
      if (configured.isEmpty) {
        expect(location, isNull);
      } else {
        expect(
          location,
          '${configured.replaceAll(RegExp(r'/+$'), '')}/p/$encoded',
        );
      }
    },
  );

  test(
    'unrelated routes and malformed event pointers are ordinary app opens',
    () {
      expect(
        sharedEventFromUri(Uri.parse('https://client.example/settings')),
        isNull,
      );
      expect(
        sharedEventFromUri(Uri.parse('https://client.example/p/not-bech32')),
        isNull,
      );
      expect(sharedEventFromUri(Uri.parse('hyfae://other/$encoded')), isNull);
    },
  );
}
