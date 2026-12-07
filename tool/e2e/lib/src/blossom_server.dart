// A minimal BUD-02 Blossom server for the e2e harness (wasm-e2e ticket
// 03's avatar-reload flow): PUT /upload/<sha256> stores the bytes, GET
// /<sha256> serves them — the exact contract blossomUpload and the
// HTTP fetch source exercise. NIP-98 auth is NOT verified (the
// harness's server is the trust root; asserting the auth header's
// presence is enough for the flow's purpose). Runs on 127.0.0.1 with a
// per-run temp store.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

class BlossomServer {
  BlossomServer._(this.port, this._server, this._storeDir);

  final int port;
  final HttpServer _server;
  final String _storeDir;

  /// The origin the engine's `blossomServer` setting takes.
  String get origin => 'http://127.0.0.1:$port';

  static Future<BlossomServer> start() async {
    final storeDir =
        '${Directory.systemTemp.createTempSync('hyfae-e2e-blossom-').path}';
    Directory(storeDir).createSync(recursive: true);
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final blossom = BlossomServer._(server.port, server, storeDir);
    server.listen(blossom._serve);
    return blossom;
  }

  Future<void> _serve(HttpRequest request) async {
    try {
      final path = request.uri.path;
      // CORS preflight (the NIP-98 Authorization header makes the PUT
      // non-simple): answer OPTIONS before anything else, or the
      // browser blocks the real request with a fetch TypeError.
      if (request.method == 'OPTIONS') {
        request.response.statusCode = HttpStatus.noContent;
        request.response.headers.set('Access-Control-Allow-Origin', '*');
        request.response.headers
            .set('Access-Control-Allow-Methods', 'GET, PUT, OPTIONS');
        request.response.headers.set(
            'Access-Control-Allow-Headers', 'Authorization, Content-Type');
        request.response.headers
            .set('Access-Control-Max-Age', '600');
        await request.response.close();
        return;
      }
      // The ACTUAL response carries the header too — a preflight pass
      // with a bare response is still a blocked fetch.
      request.response.headers.set('Access-Control-Allow-Origin', '*');
      if (request.method == 'PUT' && path.startsWith('/upload/')) {
        final sha = path.substring('/upload/'.length);
        if (sha.length != 64) {
          request.response.statusCode = HttpStatus.badRequest;
          await request.response.close();
          return;
        }
        final bytes = await _readBody(request);
        await File('$_storeDir/$sha').writeAsBytes(bytes);
        request.response.statusCode = HttpStatus.created;
        // BUD-02's descriptor: the read path is the server root + hash.
        request.response.headers.set('Content-Type', 'application/json');
        request.response.write(jsonEncode({'url': '$origin/$sha', 'sha256': sha}));
        await request.response.close();
        return;
      }
      if (request.method == 'GET' || request.method == 'HEAD') {
        final sha = path.substring(1);
        final file = File('$_storeDir/$sha');
        if (sha.isEmpty || !await file.exists()) {
          request.response.statusCode = HttpStatus.notFound;
          await request.response.close();
          return;
        }
        request.response.headers.set('Content-Type', 'application/octet-stream');
        // CORS: a live Blossom serves reads to any origin (that is the
        // whole point of the mirror); the byte-fetch path NEEDS the
        // header or the XHR dies before the plane's verify gate.
        request.response.headers.set('Access-Control-Allow-Origin', '*');
        await request.response.addStream(file.openRead());
        await request.response.close();
        return;
      }
      request.response.statusCode = HttpStatus.notFound;
      await request.response.close();
    } on Object catch (e) {
      stderr.writeln('blossom[${request.uri}]: $e');
      request.response.statusCode = HttpStatus.internalServerError;
      await request.response.close();
    }
  }

  Future<Uint8List> _readBody(HttpRequest request) async {
    final builder = BytesBuilder();
    await for (final chunk in request) {
      builder.add(chunk);
    }
    return builder.takeBytes();
  }

  Future<void> stop() async {
    await _server.close(force: true);
    Directory(_storeDir).deleteSync(recursive: true);
  }
}
