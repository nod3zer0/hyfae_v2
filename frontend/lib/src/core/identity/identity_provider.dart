import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../shared/engine/engine_helper.dart';
import '../../../../shared/engine_provider.dart';
import '../contracts/backend_endpoints.dart';

/// The running node's own public identity: what [identity.whoami] reports.
/// `build()` never resolves to null.
///
/// It used to be the only identity read in the app, and its old comment claimed
/// the app therefore had nothing to generate, restore or log out of. Ticket 05
/// retired that: the key is now sealed at rest, so creating, restoring and
/// closing an account are all real states of this app, and what THIS provider
/// honestly reports narrowed to "which identity is running" - which it can only
/// answer when an account is open at all. [accountStateProvider] is the sibling
/// that answers what kind of key it runs on, and neither one is asked about a
/// locked device, because a locked device has no engine to answer ([AccountGate]
/// reads the failed boot instead; see ADR 0037).
final identityProvider =
    AsyncNotifierProvider<IdentityNotifier, Map<String, dynamic>>(
      IdentityNotifier.new,
    );

class IdentityNotifier extends AsyncNotifier<Map<String, dynamic>> {
  @override
  Future<Map<String, dynamic>> build() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.identityModule,
          operation: BackendEndpoints.identityWhoami,
          payload: const <String, Object?>{'_priority': 'interactive'},
          // Boot-window congestion: the read re-issues idempotently.
          retries: 2,
        );
    // Null-safe reads with a legible error: this provider gates the
    // whole app shell, so a shape-drifted response (or a mock engine
    // answering with an ack) must surface as a named problem, not the
    // raw "Null is not a subtype of type String" (ticket 35).
    final pubkey = payload['pubkey'];
    final npub = payload['npub'];
    if (pubkey is! String || npub is! String) {
      throw Exception(
        'identity.whoami returned an unexpected shape '
        '(pubkey: $pubkey, npub: $npub) — is the real engine loaded?',
      );
    }
    return {
      'pubkey': pubkey,
      'nostrNpub': npub,
      'anonymous': payload['anonymous'] == true,
    };
  }
}

/// What kind of key the running node signs with, and what can be done about it
/// (user-testing ticket 05).
///
/// Separate from [identityProvider] rather than folded into it because the two
/// answers drive different widgets: whoami gates the whole shell and must stay
/// cheap, while this one reads the custody handle and decides which rows the
/// account sheet shows. It is also the difference in failure: whoami answering
/// badly means nothing works, while this one failing means the account sheet
/// cannot say whether there is a phrase to reveal.
final accountStateProvider =
    AsyncNotifierProvider<AccountStateNotifier, AccountState>(
      AccountStateNotifier.new,
    );

class AccountStateNotifier extends AsyncNotifier<AccountState> {
  @override
  Future<AccountState> build() async {
    final Map<String, Object?> payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.identityModule,
          operation: BackendEndpoints.identityState,
          // Boot-window congestion: the read re-issues idempotently.
          retries: 2,
        );
    final Object? pubkey = payload['pubkey'];
    final Object? npub = payload['npub'];
    final Object? custody = payload['custody'];
    if (pubkey is! String || npub is! String || custody is! String) {
      // Named rather than a cast failure from deep in a row builder: the sheet
      // has to be able to say it does not know, and a mock engine answering an
      // unstubbed op with an ack lands here.
      throw Exception(
        'identity.state returned an unexpected shape '
        '(pubkey: $pubkey, npub: $npub, custody: $custody)',
      );
    }
    return AccountState(
      pubkey: pubkey,
      npub: npub,
      custody: custody,
      // Absent means false: the row disappears rather than offering a reveal
      // that would fail. The Go side sets it from the same predicate the op
      // uses, so the two cannot drift.
      revealable: payload['revealable'] == true,
      legacyPlaintext: payload['legacyPlaintext'] as String? ?? '',
    );
  }
}

/// The decoded `identity.StateResponse`. Field-for-field on purpose: the shape
/// the sheet needs is the shape the module already decided to say, and a Dart
/// class that rounded `custody` down to a bool would be a second place to be
/// wrong about it.
class AccountState {
  const AccountState({
    required this.pubkey,
    required this.npub,
    required this.custody,
    required this.revealable,
    required this.legacyPlaintext,
  });

  final String pubkey;
  final String npub;

  /// "local" (this device holds a sealed key) or "extension" (window.nostr
  /// signs, and this device holds no key at all).
  final String custody;

  /// Whether `identity.reveal` would answer: the account sheet's cue to show the
  /// recovery-phrase row.
  final bool revealable;

  /// The unsealed key this version refuses to read, named by the store it lives
  /// in, when one is still on this device. Non-empty is a row the sheet keeps
  /// showing: deleting that key is the owner's call, never this build's.
  final String legacyPlaintext;

  bool get isExtension => custody == 'extension';
}
