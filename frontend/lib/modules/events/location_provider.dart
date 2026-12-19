import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:latlong2/latlong.dart';

const _geohashAlphabet = '0123456789bcdefghjkmnpqrstuvwxyz';

/// Encodes coordinates using the standard NIP-52 geohash alphabet.
String encodeGeohash(double latitude, double longitude, int precision) {
  if (precision < 1 || precision > 12) {
    throw ArgumentError.value(precision, 'precision', 'must be 1..12');
  }
  var latMin = -90.0, latMax = 90.0;
  var lonMin = -180.0, lonMax = 180.0;
  var even = true;
  final output = StringBuffer();
  while (output.length < precision) {
    var value = 0;
    for (var bit = 0; bit < 5; bit++) {
      if (even) {
        final mid = (lonMin + lonMax) / 2;
        if (longitude >= mid) {
          value |= 1 << (4 - bit);
          lonMin = mid;
        } else {
          lonMax = mid;
        }
      } else {
        final mid = (latMin + latMax) / 2;
        if (latitude >= mid) {
          value |= 1 << (4 - bit);
          latMin = mid;
        } else {
          latMax = mid;
        }
      }
      even = !even;
    }
    output.write(_geohashAlphabet[value]);
  }
  return output.toString();
}

LatLng decodeGeohash(String geohash) {
  var latMin = -90.0, latMax = 90.0;
  var lonMin = -180.0, lonMax = 180.0;
  var even = true;
  for (final symbol in geohash.toLowerCase().split('')) {
    final value = _geohashAlphabet.indexOf(symbol);
    if (value < 0) throw ArgumentError.value(geohash, 'geohash', 'invalid');
    for (var bit = 0; bit < 5; bit++) {
      final set = value & (1 << (4 - bit)) != 0;
      if (even) {
        final mid = (lonMin + lonMax) / 2;
        if (set) {
          lonMin = mid;
        } else {
          lonMax = mid;
        }
      } else {
        final mid = (latMin + latMax) / 2;
        if (set) {
          latMin = mid;
        } else {
          latMax = mid;
        }
      }
      even = !even;
    }
  }
  return LatLng((latMin + latMax) / 2, (lonMin + lonMax) / 2);
}

/// Overridable in tests so no platform location channel is needed.
final currentLocationProvider = Provider<Future<LatLng> Function()>((ref) {
  return () async {
    if (!await Geolocator.isLocationServiceEnabled()) {
      throw StateError('Location services are disabled');
    }
    var permission = await Geolocator.checkPermission();
    if (permission == LocationPermission.denied) {
      permission = await Geolocator.requestPermission();
    }
    if (permission == LocationPermission.denied ||
        permission == LocationPermission.deniedForever) {
      throw StateError('Location permission was not granted');
    }
    final position = await Geolocator.getCurrentPosition(
      locationSettings: const LocationSettings(
        accuracy: LocationAccuracy.medium,
        timeLimit: Duration(seconds: 10),
      ),
    );
    return LatLng(position.latitude, position.longitude);
  };
});
