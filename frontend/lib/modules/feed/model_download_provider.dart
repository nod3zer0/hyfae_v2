
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'model_delivery_seam.dart';

/// The browser tier's one-time model download (tag-suggestion ticket
/// 02, spec decision 4): an opt-in ~9MB fetch of the embedding
/// artifact, persisted to OPFS by the worker glue and handed to the
/// engine through suggesthost.storeModel. Honesty rule: the prompt is
/// offered once (download now / on Wi-Fi / skip); the skip choice
/// persists, and suggestions simply stay off until the model lands.
///
/// Every platform touchpoint is an injectable function (the
/// model_delivery_seam defaults) so the state machine is testable
/// without a browser.
enum ModelDownloadPhase {
  /// No check has run yet (or the platform is not the browser tier —
  /// the provider stays here on native, where delivery rides the app
  /// bundle instead).
  idle,

  /// Model absent, prompt not yet decided.
  offering,

  /// The user skipped; the prompt stays down.
  skipped,

  /// Fetch in flight.
  downloading,

  /// The artifact is present (downloaded this session or already in
  /// OPFS from a previous one).
  present,

  /// The download or ingest failed; the prompt can be re-offered.
  failed,
}

class ModelDownloadController extends Notifier<ModelDownloadPhase> {
  static const String _promptKey = 'suggest_model_prompt';

  /// The tier gate: injectable so tests can stand in for "this is the
  /// browser build". Defaults to kIsWeb — on native the artifact
  /// arrives via the app bundle and no prompt exists.
  @visibleForTesting
  static bool Function() isBrowser = () => kIsWeb;

  /// Whether the worker's OPFS copy of the artifact exists.
  @visibleForTesting
  static Future<bool> Function() modelStatusProbe = probeModelStatus;

  /// The artifact fetch.
  @visibleForTesting
  static Future<Uint8List?> Function() fetchArtifact = fetchModelArtifact;

  /// OPFS write + storeModel op, through the worker bridge.
  @visibleForTesting
  static Future<void> Function(Uint8List bytes) deliverBytes = deliverModelBytes;

  @override
  ModelDownloadPhase build() {
    return ModelDownloadPhase.idle;
  }

  /// Checks whether the prompt should be offered, called when the
  /// compose screen first opens. Native tiers stay idle — their
  /// delivery is the app-bundle asset, not a download.
  Future<void> checkOffer() async {
    if (state != ModelDownloadPhase.idle || !isBrowser()) return;
    try {
      final bool present = await modelStatusProbe();
      if (present) {
        state = ModelDownloadPhase.present;
        return;
      }
    } catch (_) {
      return; // bridge trouble: never prompt on a broken seam.
    }
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    if (prefs.getString(_promptKey) == 'skip') {
      state = ModelDownloadPhase.skipped;
      return;
    }
    state = ModelDownloadPhase.offering;
  }

  Future<void> skip() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setString(_promptKey, 'skip');
    state = ModelDownloadPhase.skipped;
  }

  /// The download-now choice. The on-Wi-Fi choice (spec decision 4)
  /// records the intent without a background downloader — the app has
  /// none — so it degrades to leaving the prompt up for the next
  /// visit (the spec's Wi-Fi awareness, minus machinery this app
  /// deliberately does not have).
  Future<void> download() async {
    if (state != ModelDownloadPhase.offering &&
        state != ModelDownloadPhase.failed) {
      return;
    }
    state = ModelDownloadPhase.downloading;
    try {
      final Uint8List? bytes = await fetchArtifact();
      if (bytes == null || bytes.isEmpty) {
        state = ModelDownloadPhase.failed;
        return;
      }
      await deliverBytes(bytes);
      state = ModelDownloadPhase.present;
    } catch (_) {
      state = ModelDownloadPhase.failed;
    }
  }

  /// Re-offers after a failure or a skip the user wants to undo.
  void reoffer() {
    state = ModelDownloadPhase.offering;
  }
}

/// The provider the compose screen watches to decide whether to show
/// the one-time prompt.
final modelDownloadProvider =
    NotifierProvider<ModelDownloadController, ModelDownloadPhase>(
  ModelDownloadController.new,
);
