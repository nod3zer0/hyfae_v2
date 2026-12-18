/// NIP-19 bech32 encoding, the tiny subset this app needs: turning a
/// 32-byte hex pubkey into its `npub1...` spelling for display.
///
/// Dependency-free on purpose (the kind-0-profiles ticket): one
/// function, the same algorithm btcutil/bech32 runs (BIP-173,
/// constant 1). Decoding is NOT implemented — the backend already
/// accepts hex, and nothing here consumes an npub back.
library;

const String _charset = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l';

// The bech32 BCH checksum's generator polynomial, BIP-173.
const List<int> _gen = <int>[
  0x3b6a57b2,
  0x26508e6d,
  0x1ea119fa,
  0x3d4233dd,
  0x2a1462b3,
];

int _bech32Polymod(List<int> values) {
  int chk = 1;
  for (final int v in values) {
    final int b = chk >> 25;
    chk = ((chk & 0x1ffffff) << 5) ^ v;
    for (int i = 0; i < 5; i++) {
      if ((b >> i) & 1 == 1) {
        chk ^= _gen[i];
      }
    }
  }
  return chk;
}

List<int> _hrpExpand(String hrp) {
  final List<int> out = <int>[];
  for (final int c in hrp.codeUnits) {
    out.add(c >> 5);
  }
  out.add(0); // the separator between high and low bits
  for (final int c in hrp.codeUnits) {
    out.add(c & 31);
  }
  return out;
}

/// Converts 5-bit groups to 8-bit bytes, padding per bech32 (BIP-173).
List<int> _convertBits(List<int> data, int fromBits, int toBits, bool pad) {
  int acc = 0;
  int bits = 0;
  final int maxv = (1 << toBits) - 1;
  final List<int> ret = <int>[];
  for (final int value in data) {
    if (value < 0 || (value >> fromBits) != 0) {
      throw const FormatException('invalid value in bit conversion');
    }
    acc = (acc << fromBits) | value;
    bits += fromBits;
    while (bits >= toBits) {
      bits -= toBits;
      ret.add((acc >> bits) & maxv);
    }
  }
  if (pad && bits > 0) {
    ret.add((acc << (toBits - bits)) & maxv);
  } else if (bits >= fromBits || ((acc << (toBits - bits)) & maxv) != 0) {
    throw const FormatException('invalid padding in bit conversion');
  }
  return ret;
}

/// Encodes raw bytes under a NIP-19 human-readable prefix.
String encodeBech32Data(String hrp, List<int> bytes) {
  final List<int> data = _convertBits(bytes, 8, 5, true);
  final int polymod =
      _bech32Polymod(<int>[..._hrpExpand(hrp), ...data, 0, 0, 0, 0, 0, 0]) ^ 1;
  final String checksum = <int>[
    (polymod >> 25) & 31,
    (polymod >> 20) & 31,
    (polymod >> 15) & 31,
    (polymod >> 10) & 31,
    (polymod >> 5) & 31,
    polymod & 31,
  ].map((int v) => _charset[v]).join();
  return '${hrp}1${data.map((int v) => _charset[v]).join()}$checksum';
}

/// Decodes and checksum-verifies a NIP-19 value under [hrp].
List<int>? decodeBech32Data(String hrp, String value) {
  final String prefix = '${hrp}1';
  if (!value.startsWith(prefix)) return null;
  final List<int> data = <int>[];
  for (final String c in value.substring(prefix.length).split('')) {
    final int v = _charset.indexOf(c);
    if (v < 0) return null;
    data.add(v);
  }
  if (data.length < 7 ||
      _bech32Polymod(<int>[..._hrpExpand(hrp), ...data]) != 1) {
    return null;
  }
  try {
    return _convertBits(data.sublist(0, data.length - 6), 5, 8, false);
  } on FormatException {
    return null;
  }
}

/// Encodes [pubkeyHex] (64 hex chars) as `npub1...`. Returns null for
/// anything that isn't a valid 32-byte hex string — a malformed key is
/// the caller's display problem, not this encoder's.
String? encodeNpub(String pubkeyHex) {
  if (pubkeyHex.length != 64) {
    return null;
  }
  final List<int> bytes = <int>[];
  for (int i = 0; i < 64; i += 2) {
    final int? b = int.tryParse(pubkeyHex.substring(i, i + 2), radix: 16);
    if (b == null) {
      return null;
    }
    bytes.add(b);
  }
  final List<int> data = _convertBits(bytes, 8, 5, true);
  final int polymod =
      _bech32Polymod(<int>[..._hrpExpand('npub'), ...data, 0, 0, 0, 0, 0, 0]) ^
      1;
  final String checksum = <int>[
    (polymod >> 25) & 31,
    (polymod >> 20) & 31,
    (polymod >> 15) & 31,
    (polymod >> 10) & 31,
    (polymod >> 5) & 31,
    polymod & 31,
  ].map((int v) => _charset[v]).join();
  return 'npub1${data.map((int v) => _charset[v]).join()}$checksum';
}

/// Short display form of a pubkey: `npub1abc…wxyz` — the full npub's
/// first 8 and last 4 characters with an ellipsis. For a pubkey that
/// won't encode (wrong length, non-hex), the hex's own head/tail so
/// the UI never renders a 64-char blob.
String shortPubkey(String pubkeyHex) {
  final String? npub = encodeNpub(pubkeyHex);
  final String s = npub ?? pubkeyHex;
  if (s.length <= 12) {
    return s;
  }
  return '${s.substring(0, 8)}…${s.substring(s.length - 4)}';
}

/// Decodes an `npub1...` back to its 64-char hex pubkey. Returns null
/// for anything malformed — the follow modal now needs this (the
/// optimistic set keys on hex while the user pastes an npub), and the
/// backend's own normalizePubkey accepting both spellings is not
/// reachable from Dart.
String? decodeNpub(String npub) {
  if (npub.length < 10 || !npub.startsWith('npub1')) {
    return null;
  }
  final String body = npub.substring(5);
  final List<int> data = <int>[];
  for (final String c in body.split('')) {
    final int v = _charset.indexOf(c);
    if (v < 0) {
      return null;
    }
    data.add(v);
  }
  if (data.length < 7) {
    return null;
  }
  // Verify the checksum before trusting the payload: polymod over
  // hrp+data(including the last 6 checksum chars) must be 1.
  final int chk = _bech32Polymod(<int>[..._hrpExpand('npub'), ...data]);
  if (chk != 1) {
    return null;
  }
  final List<int> payload = data.sublist(0, data.length - 6);
  try {
    final List<int> bytes = _convertBits(payload, 5, 8, false);
    if (bytes.length != 32) {
      return null;
    }
    return bytes.map((int b) => b.toRadixString(16).padLeft(2, '0')).join();
  } on FormatException {
    return null;
  }
}

/// Normalizes either pubkey spelling (hex or npub1) to hex. Returns
/// null when neither parses — the caller decides whether that is a
/// request error or a display fallback.
String? normalizePubkey(String input) {
  // NIP-21 spells the URI as nostr:npub1... — a scanned QR carries the
  // URI form, a pasted key either. Strip the scheme before decoding.
  String trimmed = input.trim();
  while (trimmed.toLowerCase().startsWith('nostr:')) {
    trimmed = trimmed.substring(6);
  }
  if (trimmed.length == 64 && RegExp(r'^[0-9a-fA-F]{64}$').hasMatch(trimmed)) {
    return trimmed.toLowerCase();
  }
  return decodeNpub(trimmed);
}
