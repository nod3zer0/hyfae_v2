import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

// This is initialized in main.dart
final Provider<HyfaeEngine> engineProvider = Provider<HyfaeEngine>((ref) {
  throw UnimplementedError('engineProvider must be overridden');
});
