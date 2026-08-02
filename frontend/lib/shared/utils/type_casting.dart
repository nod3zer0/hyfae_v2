/// Type casting utilities for safely converting JSON values
class TypeCasting {
  /// Safely converts a value to int with fallback
  static int asInt(Object? value, {int fallback = 0}) {
    if (value is int) return value;
    if (value is double) return value.toInt();

    final str = value?.toString();
    return int.tryParse(str ?? '') ?? fallback;
  }

  /// Safely converts a value to int or null
  static int? asIntOrNull(Object? value) {
    if (value == null) return null;
    if (value is int) return value;
    if (value is double) return value.toInt();
    return int.tryParse(value.toString());
  }

  /// Safely converts a value to double with fallback
  static double asDouble(Object? value, {double fallback = 0.0}) {
    if (value is double) return value;
    if (value is int) return value.toDouble();

    final str = value?.toString();
    return double.tryParse(str ?? '') ?? fallback;
  }

  /// Safely converts a value to `List<String>`
  static List<String> asStringList(Object? value) {
    if (value is List) {
      return value.map((e) => e.toString()).toList();
    }
    return [];
  }
}
