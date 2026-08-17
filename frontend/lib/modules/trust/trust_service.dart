import '../../shared/engine/engine_helper.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// Service for trust evaluation operations
///
/// Consolidates trust evaluation logic used across multiple widgets
class TrustService {
  /// Evaluates trust for a subject across multiple tags
  ///
  /// Sends trust evaluations to the backend for each tag in the list
  /// with the specified weight and optional note
  static Future<void> evaluateTrust({
    required HyfaeEngine engine,
    required String subjectPub,
    required List<String> tags,
    required double weight,
    double? agreement,
    String source = 'compass',
    String? note,
  }) async {
    for (final tag in tags) {
      await EngineHelper.sendCommand(
        engine: engine,
        module: 'network',
        operation: 'trust.evaluate',
        payload: {
          'subjectPub': subjectPub,
          'tag': tag,
          'weight': weight,
          if (agreement != null) 'agreement': agreement,
          'source': source,
          if (note != null && note.isNotEmpty) 'note': note,
        },
      );
    }
  }
}
