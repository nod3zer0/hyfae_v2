import 'dart:convert';

/// What a demo seed run answered: the account it created, or the sentence
/// for why it did not. The pubkey is the boot selector on success; the error
/// is the engine's own prose (a developer's string, logged rather than
/// shown - the reader gets the gate's localized sentence). Lives beside
/// [AccountSlot] because both tiers' seam bodies parse the same wire answer
/// into it, and neither may import the seam that selects them.
class DemoSeedOutcome {
  const DemoSeedOutcome.ok({required this.pubkey}) : error = null;

  const DemoSeedOutcome.failed(this.error) : pubkey = null;

  /// The demo account's full hex pubkey, on success.
  final String? pubkey;

  /// The engine's error prose, on failure.
  final String? error;
}

/// One account this device holds, as the locked account picker may know it
/// (multi-account tickets 02-04).
///
/// The shape is the Go sidecar's public half, spelled the same on both tiers:
/// the native listing is `hy_slots_json` over the slot directories and the
/// browser listing is the bridge's IndexedDB records, and the ticket-01
/// decision pins what a row may carry - everything here is publishable, so the
/// record deliberately has no envelope field. A row that could show a secret
/// is one drifted cache merge away from showing it.
class AccountSlot {
  const AccountSlot({
    required this.pubkey,
    required this.mode,
    this.pubkey8 = '',
    this.displayName,
    this.avatarUrl,
  });

  /// The full hex pubkey: the selector a boot request carries when this row is
  /// tapped, and the one fact a record must never be wrong about.
  final String pubkey;

  /// `"local"` (this device holds the sealed key), `"demo"` (the one-tap
  /// seeded showcase account: local custody under a public passphrase), or
  /// `"extension"` (a marker slot: a browser extension signs, and this device
  /// holds nothing). Anything else is treated as local, the custody the
  /// envelope check can enforce.
  final String mode;

  /// The record's eight-char slot key, when the tier supplied one (both do).
  /// The picker derives it from [pubkey] when absent, so a record is still
  /// addressable by the first eight chars either way.
  final String pubkey8;

  /// The cached public name, written only while unlocked from the account's
  /// own published profile (ticket 01 decision 1). Null when never published
  /// or never cached - the row then falls back to the truncated npub.
  final String? displayName;

  /// The cached public avatar URL, same provenance as [displayName]. The
  /// picker renders it lazily over plain HTTP: a locked device has no node,
  /// but it has the network the image already lives on.
  final String? avatarUrl;

  bool get isExtension => mode == 'extension';

  /// The seeded demo account. Detected on the mode literal the engine wrote,
  /// never on the display name: a display name is a published profile field
  /// any account can claim, and "reset the demo" offered on a stranger's
  /// row because they called themselves Demo would delete the wrong slot.
  bool get isDemo => mode == 'demo';

  String get pubkey8OrDerived =>
      pubkey8.isNotEmpty ? pubkey8 : pubkey.substring(0, 8);

  /// One record from the wire shape (`{"pubkey": ..., "mode": ...}`). A
  /// record without a pubkey names nothing, so parsing it is a caller
  /// responsibility - see [accountSlotsFromJson], which drops it.
  factory AccountSlot.fromWire(Map<String, Object?> json) => AccountSlot(
    pubkey: (json['pubkey'] as String?) ?? '',
    pubkey8: (json['pubkey8'] as String?) ?? '',
    mode: (json['mode'] as String?) ?? 'local',
    displayName: _blankToNull(json['displayName'] as String?),
    avatarUrl: _blankToNull(json['avatarUrl'] as String?),
  );

  static String? _blankToNull(String? v) =>
      v == null || v.trim().isEmpty ? null : v;
}

/// Parses the native `hy_slots_json` answer (`{"slots": [...]}`, or
/// `{"error": "..."}` when the store would not read). Both parse failures and
/// the error answer mean "no list": the picker degrades to today's bare gate
/// rather than crashing on the one read it cannot re-ask while locked.
List<AccountSlot> accountSlotsFromJson(String json) {
  try {
    final Object? decoded = jsonDecode(json);
    if (decoded is! Map) return const <AccountSlot>[];
    final Object? slots = (decoded as Map<String, Object?>)['slots'];
    if (slots is! List) return const <AccountSlot>[];
    return slots
        .whereType<Map>()
        .map((Map e) => AccountSlot.fromWire(e.cast<String, Object?>()))
        .where((AccountSlot s) => s.pubkey.isNotEmpty)
        .toList(growable: false);
  } on Object {
    return const <AccountSlot>[];
  }
}
