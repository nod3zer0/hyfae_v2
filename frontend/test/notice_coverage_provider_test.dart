// The notice-coverage provider (network-view ticket 11): the payload
// parser and the read contract over the mock engine. The pins are the
// honesty rules the screen renders by, tested, not argued: a covered
// subject renders its claimants with NAMES (pubkey fallback via
// shortPubkey, never raw hex), an empty answer is a valid day-zero readout
// and not an error, and a failed read propagates as the error state the
// screen's error branch speaks.
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/notice_coverage_provider.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

const String _alice =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String _bob =
    '11c8b3a6f42e5d0a9b7c3e1f5d8a204c6e9b7a3f1d5c8e0b2a4f6d8c0e1a3b57';

Map<String, Object?> _claimant({
  String pubkey = _alice,
  String name = 'Marta Vosahlova',
  List<String> relayIds = const <String>['wss://hyfae-relay.example/'],
  int presenceAgeSeconds = 120,
}) => <String, Object?>{
  'pubkey': pubkey,
  'name': name,
  'relayIds': relayIds,
  'presenceAgeSeconds': presenceAgeSeconds,
};

Map<String, Object?> _entry(
  String type,
  String id, {
  String? name,
  List<Object?> claimants = const <Object?>[],
}) => <String, Object?>{
  'subjectType': type,
  'subjectId': id,
  if (name != null) 'subjectName': name,
  'claimants': claimants,
};

ProviderContainer _container(MockHyfaeEngine engine) => ProviderContainer(
  overrides: <Override>[engineProvider.overrideWithValue(engine)],
);

void main() {
  test('entries parse into typed state, wire order preserved', () {
    final NoticeCoverage coverage = NoticeCoverage.parse(<String, Object?>{
      'entries': <Object?>[
        _entry(
          'author',
          _alice,
          name: 'Marta Vosahlova',
          claimants: <Object?>[_claimant()],
        ),
        _entry(
          'tag',
          'mycology',
          claimants: <Object?>[
            _claimant(
              pubkey: _bob,
              name: '',
              relayIds: <String>['wss://a.example', 'not-a-url-key'],
            ),
          ],
        ),
        _entry(
          'thread',
          'abc123def4567890',
          claimants: <Object?>[
            _claimant(pubkey: _bob, name: 'Bo', presenceAgeSeconds: 0),
          ],
        ),
      ],
    });
    expect(coverage.entries, hasLength(3));
    expect(
      coverage.entries.map((NoticeCoverageEntry e) => e.subjectType),
      <String>['author', 'tag', 'thread'],
    );
    // Author subject renders the stored name.
    expect(coverage.entries[0].label, 'Marta Vosahlova');
    // Tag subject renders the tag spelling with its #.
    expect(coverage.entries[1].label, '#mycology');
    // Claimant names never fall back to raw hex: the shortPubkey form.
    final NoticeClaimant nameless = coverage.entries[1].claimants.single;
    expect(nameless.name, isEmpty);
    expect(nameless.label, npub.shortPubkey(_bob));
    expect(nameless.label.contains('…'), isTrue);
    // Relay identities that spell URLs render as hosts; identity keys
    // render shortened, still recognizable — never a 64-hex blob.
    expect(NoticeClaimant.shortForm('wss://a.example'), 'a.example');
    // 13 chars: shortened head + ellipsis, the same rule a person key
    // gets.
    expect(NoticeClaimant.shortForm('not-a-url-key'), 'not-a-ur…');
    // A zero presence age is a real reading (fresh now), and it parses.
    expect(coverage.entries[2].claimants.single.presenceAgeSeconds, 0);
  });

  test('a subject with no stored name falls back to its shortened key', () {
    final NoticeCoverage coverage = NoticeCoverage.parse(<String, Object?>{
      'entries': <Object?>[_entry('author', _alice)],
    });
    expect(coverage.entries.single.label, npub.shortPubkey(_alice));
    // Thread subjects fall back through the shortened-key path; the
    // "thread" word is the screen's localized prefix.
    final NoticeCoverage thread = NoticeCoverage.parse(<String, Object?>{
      'entries': <Object?>[_entry('thread', 'abc123def4567890')],
    });
    expect(thread.entries.single.label, 'abc123de…');
  });

  test('empty entries is a valid day-zero answer', () {
    final NoticeCoverage coverage = NoticeCoverage.parse(<String, Object?>{
      'entries': <Object?>[],
    });
    expect(coverage.isEmpty, isTrue);
  });

  test('rows missing an id or claimant pubkey are skipped, not crashers', () {
    final NoticeCoverage coverage = NoticeCoverage.parse(<String, Object?>{
      'entries': <Object?>[
        <String, Object?>{'subjectType': 'tag', 'claimants': <Object?>[]},
        _entry(
          'tag',
          'mycology',
          claimants: <Object?>[
            <String, Object?>{'name': 'no pubkey here'},
            _claimant(),
          ],
        ),
      ],
    });
    expect(coverage.entries, hasLength(1));
    expect(coverage.entries.single.claimants, hasLength(1));
  });

  test('the provider reads rendezvous.noticeCoverage and parses it', () async {
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rendezvous.noticeCoverage': <String, Object?>{
          'entries': <Object?>[
            _entry('tag', 'mycology', claimants: <Object?>[_claimant()]),
          ],
        },
      },
    );
    final ProviderContainer container = _container(engine);
    addTearDown(container.dispose);
    final NoticeCoverage coverage = await container.read(
      noticeCoverageProvider.future,
    );
    expect(coverage.entries.single.label, '#mycology');
    expect(coverage.entries.single.claimants.single.label, 'Marta Vosahlova');
    expect(coverage.entries.single.claimants.single.relayIds, <String>[
      'wss://hyfae-relay.example/',
    ]);
  });

  test('a failed read propagates as the error state', () async {
    final MockHyfaeEngine engine = MockHyfaeEngine(
      failures: <String, Map<String, Object?>>{
        'rendezvous.noticeCoverage': <String, Object?>{
          'message': 'no network view',
        },
      },
    );
    final ProviderContainer container = _container(engine);
    addTearDown(container.dispose);
    await expectLater(
      container.read(noticeCoverageProvider.future),
      throwsException,
    );
  });
}
