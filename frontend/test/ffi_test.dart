import 'dart:convert';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'dart:ffi';
import 'dart:io';

void main() {
  test('Test Identity Generation via FFI', () async {
    // Load libhyfae.so directly from the linux build path
    final dylib = DynamicLibrary.open('${Directory.current.path}/linux/libhyfae.so');
    final bindings = HyfaeBindings(dylib);
    final engine = FfiHyfaeEngine(bindings: bindings);
    
    await engine.initialize();
    
    // Listen to all events and print them
    engine.events.listen((event) {
      print('RCV: ${event.type} | ${event.module}.${event.operation} | payload: ${event.payload}');
    });
    
    final req = const EngineRequest(
        module: 'identity',
        operation: 'generate',
        requestId: 123,
        type: EngineOperationType.command,
        payload: {},
    );
    
    print('Sending request...');
    final status = await engine.send(req);
    print('Send status: $status');
    
    await Future.delayed(const Duration(seconds: 2));
    await engine.shutdown();
  });
}
