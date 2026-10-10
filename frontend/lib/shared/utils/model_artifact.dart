import 'dart:io';

import 'package:flutter/services.dart';

/// The served model artifact's filename — the same constant the
/// backend's suggestHost uses inside DataDir (backend/cmd/hyfae_ffi/
/// suggesthost.go's artifactName).
const String kModelArtifactName = 'static-embedding.hyfm';

/// Ensures the tag-suggestion model artifact sits in [dataDirPath].
///
/// Desktop delivery (tag-suggestion ticket 02): the artifact ships as
/// a Flutter asset (built by `make model-frontend` in backend/, which
/// copies the converter's output into the app bundle) and is copied
/// once into the app's documents dir, which is the DataDir the FFI
/// engine inits with — the Go side's `newSuggestHost` finds it there
/// on the next boot and suggestions go live.
///
/// Idempotent and cheap: an existing file is left untouched (no
/// version churn), so this runs on every initialize without a
/// per-boot copy. Web builds never call this (`kIsWeb` guarded at the
/// call site — rootBundle works there but the browser's DataDir is
/// nominal and delivery rides the storeModel op instead).
Future<void> ensureModelArtifact(String dataDirPath) async {
  final File target = File(
    '$dataDirPath${Platform.pathSeparator}$kModelArtifactName',
  );
  if (await target.exists()) return;
  try {
    final ByteData data =
        await rootBundle.load('assets/models/$kModelArtifactName');
    await target.parent.create(recursive: true);
    await target.writeAsBytes(
      data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes),
      flush: true,
    );
  } catch (_) {
    // Asset missing (fresh clone without `make model-frontend`) or an
    // unwritable dir: the feature stays off — the Go side's contract
    // turns a missing artifact into empty suggestions, never an error
    // the app must surface. (rootBundle.load throws an Error, not an
    // Exception, for a missing asset — hence the bare catch.)
  }
}
