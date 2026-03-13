import 'dart:ffi';
import 'dart:io';

class HyfaeLibraryLoader {
  const HyfaeLibraryLoader();

  DynamicLibrary load() {
    if (Platform.isAndroid || Platform.isLinux) {
      return DynamicLibrary.open('libhyfae.so');
    }
    if (Platform.isMacOS) {
      return DynamicLibrary.open('libhyfae.dylib');
    }
    if (Platform.isWindows) {
      return DynamicLibrary.open('hyfae.dll');
    }
    if (Platform.isIOS) {
      return DynamicLibrary.process();
    }
    throw UnsupportedError('Unsupported platform for Hyfae FFI loading.');
  }
}
