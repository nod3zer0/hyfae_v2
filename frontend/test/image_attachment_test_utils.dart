import 'dart:typed_data';

import 'package:image_picker/image_picker.dart';

final Uint8List testPngBytes = Uint8List.fromList(<int>[
  137,
  80,
  78,
  71,
  13,
  10,
  26,
  10,
  0,
  0,
  0,
  13,
  73,
  72,
  68,
  82,
  0,
  0,
  0,
  1,
  0,
  0,
  0,
  1,
  8,
  6,
  0,
  0,
  0,
  31,
  21,
  196,
  137,
  0,
  0,
  0,
  13,
  73,
  68,
  65,
  84,
  120,
  156,
  99,
  250,
  81,
  0,
  0,
  0,
  8,
  0,
  1,
  232,
  100,
  152,
  97,
  0,
  0,
  0,
  0,
  73,
  69,
  78,
  68,
  174,
  66,
  96,
  130,
]);

XFile testPickedPng() =>
    XFile.fromData(testPngBytes, name: 'picked.png', mimeType: 'image/png');

class FakeImagePicker extends ImagePicker {
  FakeImagePicker(this.files);

  final List<XFile> files;

  @override
  Future<List<XFile>> pickMultiImage({
    double? maxWidth,
    double? maxHeight,
    int? imageQuality,
    int? limit,
    bool requestFullMetadata = true,
  }) async => files;
}
