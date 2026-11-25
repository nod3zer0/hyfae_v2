import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/utils/url_check.dart';

void main() {
  group('relay shapes', () {
    test('wss with host and optional path/port', () {
      expect(UrlCheck.relay.hasMatch('wss://relay.example.com'), isTrue);
      expect(
        UrlCheck.relay.hasMatch('wss://relay.example.com:443/nostr'),
        isTrue,
      );
      expect(UrlCheck.relay.hasMatch('ws://192.168.1.10:7777'), isTrue);
    });
    test('wrong scheme or missing host refused', () {
      expect(UrlCheck.relay.hasMatch('https://relay.example.com'), isFalse);
      expect(UrlCheck.relay.hasMatch('wss://'), isFalse);
      expect(UrlCheck.relay.hasMatch('relay.example.com'), isFalse);
    });
  });

  group('blossom shapes', () {
    test('http(s) accepted, ws refused', () {
      expect(UrlCheck.blossom.hasMatch('https://cdn.hzrd149.com'), isTrue);
      expect(UrlCheck.blossom.hasMatch('http://localhost:3000'), isTrue);
      expect(UrlCheck.blossom.hasMatch('wss://cdn.hzrd149.com'), isFalse);
    });
  });

  group('turn shapes', () {
    test('host:port mandatory, transport optional', () {
      expect(UrlCheck.turn.hasMatch('turn:turn.example.com:3478'), isTrue);
      expect(
        UrlCheck.turn.hasMatch('turns:turn.example.com:5349?transport=tcp'),
        isTrue,
      );
      expect(UrlCheck.turn.hasMatch('turn:turn.example.com'), isFalse);
      expect(UrlCheck.turn.hasMatch('turn:turn.example.com:abc'), isFalse);
    });
  });

  test('firstInvalid names the offender', () {
    final String? bad =
        UrlCheck.firstInvalid('turn:a.com:3478\nnot-a-url', UrlCheck.turn);
    expect(bad, 'not-a-url');
    expect(UrlCheck.firstInvalid('turn:a.com:3478', UrlCheck.turn), isNull);
  });

  test('splitLines takes newlines and commas, skips blanks', () {
    expect(
      UrlCheck.splitLines('turn:a.com:3478,\n turn:b.com:3478\n\nc'),
      <String>['turn:a.com:3478', 'turn:b.com:3478', 'c'],
    );
  });

  test('portFor reads explicit ports and scheme defaults', () {
    expect(UrlCheck.portFor('wss://r.com:8080'), 8080);
    expect(UrlCheck.portFor('wss://r.com'), 443);
    expect(UrlCheck.portFor('turn:turn.com'), 3478);
    expect(UrlCheck.portFor('turns:turn.com'), 5349);
    expect(UrlCheck.hostFor('wss://relay.example.com:443/nostr'),
        'relay.example.com');
  });
}
