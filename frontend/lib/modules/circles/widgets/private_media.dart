import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../circle_providers.dart';
import '../circle_models.dart';
import '../circle_service.dart';
import 'private_video.dart';

/// One private attachment, rendered from bytes the backend decrypts.
///
/// The read goes through `circle.media` for both shapes a post's
/// descriptors take: a shared circle's ciphertext blob (decrypted
/// under the circle's epoch key) and a local post's
/// `local:<groupId>` routing (decrypted under the descriptor's own
/// per-media key). Only an authorized member gets bytes back.
///
/// Deliberately NOT the ordinary media plane: media.put/media.get
/// carry public content. A private descriptor's address points at a
/// ciphertext blob that only the circle op can open, so resolving it
/// through the public ladder would be a fetch that answers at best
/// with ciphertext. This widget never renders whatever comes back as
/// an image without the engine's own decryption behind it, and a
/// sha256/authorization failure reads as exactly that.
class CirclePrivateMedia extends ConsumerWidget {
  const CirclePrivateMedia({
    super.key,
    required this.circleId,
    required this.descriptor,
    this.width,
    this.height,
    this.fit = BoxFit.cover,
  });

  /// The circleId the media routes by: the shared circle's id, or
  /// `local:<groupId>` for a local post's attachment.
  final String circleId;
  final CircleMediaDescriptor descriptor;
  final double? width;
  final double? height;
  final BoxFit fit;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (descriptor.sha256.isEmpty && descriptor.cid.isEmpty) {
      return _placeholder(context, resolving: false);
    }
    final AsyncValue<Uint8ListBytes> media = ref.watch(
      circleMediaProvider((
        circleId: circleId,
        cid: descriptor.cid,
        sha256: descriptor.sha256,
      )),
    );
    // Riverpod 3 can hand the first load's failure back as an
    // AsyncLoading state that carries the error; the honest branch is
    // the error one either way, so it is checked before `when`.
    if (media.hasError) {
      return _failure(context, media.error!);
    }
    return media.when(
      loading: () => _placeholder(context, resolving: true),
      error: (Object error, _) => _failure(context, error),
      data: (Uint8ListBytes bytes) {
        if (bytes.bytes.isEmpty) {
          return _failure(context, Exception('empty media payload'));
        }
        if (descriptor.mimeType.startsWith('video/')) {
          return CirclePrivateVideo(
            bytes: bytes.bytes,
            mimeType: descriptor.mimeType,
            width: width,
            height: height,
          );
        }
        return Image.memory(
          bytes.bytes,
          fit: fit,
          width: width,
          height: height,
          // An undecodable payload is a rendering failure, not
          // content: the honest error arm, never a broken-image glyph
          // pretending the bytes were a picture.
          errorBuilder: (BuildContext context, Object error, _) =>
              _failure(context, error),
        );
      },
    );
  }

  Widget _failure(BuildContext context, Object error) {
    return _placeholder(context, resolving: false, error: error);
  }

  Widget _placeholder(
    BuildContext context, {
    required bool resolving,
    Object? error,
  }) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      width: width,
      height: height ?? 160,
      color: HyfaeTokens.surfaceHigh,
      alignment: Alignment.center,
      padding: const EdgeInsets.all(HyfaeTokens.space3),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            resolving ? Icons.downloading : Icons.lock_outline,
            color: HyfaeTokens.textTertiary,
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Semantics(
            liveRegion: true,
            child: Text(
              resolving
                  ? l10n.circlesMediaDecrypting
                  : l10n.circlesMediaUnavailable,
              textAlign: TextAlign.center,
              style: HyfaeText.caption,
            ),
          ),
          if (!resolving && error != null) ...[
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              '$error',
              textAlign: TextAlign.center,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.caption,
            ),
          ],
        ],
      ),
    );
  }
}
