import 'dart:math' as math;

import 'dart:io' show File;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../models/post.dart';
import '../providers/media_provider.dart';
import '../theme/app_theme.dart';
import '../../src/core/ffi/media_bytes_seam.dart' show ResolvedMedia;

class AvatarWidget extends StatelessWidget {
  const AvatarWidget({
    super.key,
    this.url,
    this.radius = 14.0,
    this.name,
    this.avatarSha256,
    this.avatarCid,
    this.authorPubkey,
  });

  final String? url;
  final double radius;
  // The avatar's P2P identity (identity-presentation ticket 03's
  // parity fix): when url is empty and sha256 is set, the bytes
  // resolve through the media plane — the same ladder post
  // attachments ride.
  final String? avatarSha256;
  final String? avatarCid;

  /// The pubkey of the person this avatar stands for — the media
  /// plane's strongest holder hint when the bytes resolve P2P (a cold
  /// capability view still has one candidate to ask).
  final String? authorPubkey;

  /// Whom this avatar stands for. The fallback mark is derived from it HERE,
  /// and nowhere else.
  ///
  /// The parameter used to be `initials:` — a pre-formatted string every call
  /// site composed for itself, so eight call sites invented eight rules and the
  /// same person wore a different face on every screen:
  ///
  /// - post card, post preview: the first two CHARACTERS of the nickname
  ///   (`?? 'AN'`), so "Marta Vosahlova" became "MA" — a truncation, not
  ///   initials, and "MA" for Marta, Marie and Marek alike;
  /// - profile editor, wiki version list: the first character, uppercased;
  /// - profile header: no widget at all — a hand-rolled `Container` with a
  ///   72px box, a 2px accent ring and a person icon, i.e. the only avatar in
  ///   the app drawn at the hero weight;
  /// - DM list: `_shortPubkey(peer)` — a fragment of a public key inside a
  ///   circle, in a list whose title row is the whole key in monospace;
  /// - search results: the literal `'U'`, printed beside a tile titled with the
  ///   person's actual name;
  /// - wiki article header: the ENTIRE nickname, into a circle 40px across.
  ///
  /// Those last two are the shape of the bug: a parameter that takes a finished
  /// string cannot tell a caller who wants an initial from one who wants a name
  /// or a key, so it accepted all three. The glyph and the label beside it are
  /// one fact about one person; composing them separately is what made the
  /// follow row print "A  Local node keeper" (fixed by hand at that call site,
  /// which is the fix this parameter makes unrepresentable).
  ///
  /// THE RULE, so it can be argued with: the name's first character, uppercased,
  /// never smaller than the type scale's own floor. No name at all renders the
  /// person glyph — the profile header's existing mark for "no identity here" —
  /// and never a `?`, a `U` or a key fragment, all three of which are a
  /// placeholder dressed as content.
  ///
  /// **A public key is not a name.** Several of these rows fall back to
  /// `npub.shortPubkey(...)` in their TEXT line, which is the honest thing for a
  /// text line to do when it has to identify someone by key. Passing that string
  /// here instead would put "N" in the circle — the letter is technically the
  /// first character of what is printed, and it is still a key fragment wearing
  /// an initial's clothes, which is how the DM list started. Those rows show the
  /// glyph and the key side by side: the key identifies, the glyph says "no name
  /// here", and neither pretends to be the other.
  ///
  /// One character where the feed had two, because of the size, not the style:
  /// the two most common avatars are radius 11 (post preview) and radius 14
  /// (post card), where `radius * 0.7` drew the mark at 7.7px and 9.8px — under
  /// the app's own 11px floor, on its most repeated element. At that diameter a
  /// second character buys a collision the reader cannot resolve from the
  /// circle (the full name is always printed beside it) while the first
  /// character at the floor is at least legible. `test/avatar_fallback_mark_test.dart`
  /// measures the floor at every radius the app uses.
  final String? name;

  /// The hero ring. A 1px 45%-alpha hairline is right in a dense list, where a
  /// ring of solid accent on every row would turn a feed into a field of green
  /// circles; at hero size the same hairline reads as a rendering artefact, so
  /// the two largest avatars (profile header, editor preview) take the profile
  /// header's own ring: 2px, full accent.
  bool get _isHero => radius >= 28;

  /// The face where there is no picture: the name's first character, or the
  /// person glyph when there is no name either. This is also what an
  /// UNREACHABLE url settles on (multi-account ticket 04: the locked account
  /// picker renders cached avatar URLs over plain HTTP, and "the image did
  /// not load" must read as a person without a picture, not as a blank
  /// circle or a retry storm).
  Widget _fallback(String? mark) => Center(
    child: mark == null
        ? Icon(
            Icons.person,
            // The profile header's own ratio: a 72px mark carried a
            // 36px glyph.
            size: radius,
            color: HyfaeColors.accent,
          )
        : Text(
            mark,
            style: TextStyle(
              color: HyfaeColors.accent,
              fontSize: math.max(radius * 0.7, HyfaeText.label.fontSize!),
              fontWeight: FontWeight.w500,
            ),
          ),
  );

  /// The widest decoded raster this avatar needs: widget pixels times the
  /// device pixel ratio, rounded up so a 1.75x screen never undersamples.
  static int _decodeWidth(BuildContext context, double radius) =>
      (radius * 2 * MediaQuery.devicePixelRatioOf(context)).ceil();

  @override
  Widget build(BuildContext context) {
    final String trimmed = (name ?? '').trim();
    // `runes`, not `substring(0, 1)`: a name beginning with a character outside
    // the BMP (an emoji is the realistic case) would otherwise take half a
    // surrogate pair and draw a replacement box.
    final String? mark = trimmed.isEmpty
        ? null
        : String.fromCharCodes(trimmed.runes.take(1)).toUpperCase();

    return Container(
      width: radius * 2,
      height: radius * 2,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: HyfaeColors.spore,
        border: Border.all(
          color: _isHero ? HyfaeColors.accent : HyfaeColors.borderActive,
          width: _isHero ? 2 : 1,
        ),
      ),
      child: (url == null || url!.isEmpty) &&
              ((avatarSha256 ?? '').isNotEmpty || (avatarCid ?? '').isNotEmpty)
          ? ClipOval(
              child: _ResolvedAvatar(
                sha256: avatarSha256 ?? '',
                cid: avatarCid,
                url: url,
                radius: radius,
                fallback: _fallback(mark),
                authorPubkey: authorPubkey,
              ),
            )
          : url == null
          ? _fallback(mark)
          : ClipOval(
              // The picture is a child, not a DecorationImage, because the
              // decoration variant has no error hook: an unreachable URL
              // would paint nothing where a person stands. errorBuilder draws
              // the same fallback the unset case does.
              //
              // webHtmlElementStrategy.fallback: most avatar hosts send no
              // Access-Control-Allow-Origin, so the byte fetch's
              // XMLHttpRequest dies in preflight with a CORS error even
              // where the URL itself serves fine (an <img> tag needs no
              // such header). The strategy keeps bytes-first for hosts
              // that do send it, and on a CORS (or any fetch) failure
              // re-resolves through an <img> element — a platform view
              // under the wasm renderer — so a working picture still
              // shows instead of the fallback mark.
              child: Image.network(
                url!,
                width: radius * 2,
                height: radius * 2,
                fit: BoxFit.cover,
                webHtmlElementStrategy: WebHtmlElementStrategy.fallback,
                // Feed rows are small circles; decoding the source image at
                // full resolution only spends memory on pixels never painted.
                cacheWidth: _decodeWidth(context, radius),
                errorBuilder: (_, _, _) => _fallback(mark),
              ),
            ),
    );
  }
}

/// The P2P-resolved avatar body (identity-presentation ticket 03):
/// the media plane's ladder answers with a local file (native) or
/// verified bytes (browser) — Image.file / Image.memory by tier —
/// and the unreachable case settles on the same fallback the unset
/// case does, never a blank circle.
class _ResolvedAvatar extends ConsumerWidget {
  const _ResolvedAvatar({
    required this.sha256,
    this.cid,
    this.url,
    required this.radius,
    required this.fallback,
    this.authorPubkey,
  });

  final String sha256;
  final String? cid;
  final String? url;
  final double radius;
  final Widget fallback;
  final String? authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return FutureBuilder<ResolvedMedia?>(
      future: ref
          .read(mediaPlaneProvider)
          .resolveRenderable(
            MediaAttachment(sha256: sha256, cid: cid, url: url),
            // The avatar's owner is the strongest P2P holder hint: a
            // cold capability view still has one candidate to ask.
            author: authorPubkey,
          ),
      builder: (BuildContext context, AsyncSnapshot<ResolvedMedia?> snap) {
        final ResolvedMedia? media = snap.data;
        if (media == null) {
          return fallback;
        }
        if (media.bytes != null) {
          return Image.memory(
            media.bytes!,
            width: radius * 2,
            height: radius * 2,
            fit: BoxFit.cover,
            cacheWidth: AvatarWidget._decodeWidth(context, radius),
            errorBuilder: (_, _, _) => fallback,
          );
        }
        if (media.path != null) {
          return Image.file(
            File(media.path!),
            width: radius * 2,
            height: radius * 2,
            fit: BoxFit.cover,
            cacheWidth: AvatarWidget._decodeWidth(context, radius),
            errorBuilder: (_, _, _) => fallback,
          );
        }
        return fallback;
      },
    );
  }
}
