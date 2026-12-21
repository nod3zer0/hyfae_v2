import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/telemetry/network_health_telemetry.dart';
import 'package:frontend/shared/telemetry/study_relay_host.dart';

void main() {
  test('relay hosts keep public DNS but redact IP and Nostr identity forms', () {
    expect(studyRelayHost('wss://relay.example/path'), 'relay.example');
    expect(studyRelayHost('ws://127.0.0.1:7777'), 'localhost');
    expect(studyRelayHost('ws://192.168.0.14:4869'), 'private-ip');
    expect(studyRelayHost('ws://10.2.3.4'), 'private-ip');
    expect(studyRelayHost('wss://8.8.8.8'), 'ip-literal');
    expect(studyRelayHost('ws://[::1]:8080'), 'localhost');
    expect(studyRelayHost('ws://[2001:db8::1]'), 'ip-literal');
    expect(
      studyRelayHost(
        'ws://npub1qd7k9sdwxhpu69vkgaw6g3p3k98xwfzpzvzn5uvg0r72j5vjcz7skfjz4r.fips',
      ),
      'nostr-identity-host',
    );
  });

  test('network errors become bounded reason codes', () {
    expect(studyNetworkErrorKind('msg: read-only: queries only'), 'read_only');
    expect(
      studyNetworkErrorKind(
        'failed to WebSocket dial: context deadline exceeded',
      ),
      'timeout',
    );
    expect(studyNetworkErrorKind('lookup relay.example: no such host'), 'dns');
    expect(
      studyNetworkErrorKind('use of closed network connection'),
      'connection_lost',
    );
    expect(studyNetworkErrorKind('429 too many requests'), 'rate_limited');
    expect(
      studyNetworkErrorKind('something private with a pubkey'),
      'network_error',
    );
    expect(studyNetworkErrorKind(null), '');
  });
}
