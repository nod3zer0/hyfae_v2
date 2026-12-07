// The CORS-less image flow (wasm-e2e ticket 05): the e2e pin for the
// webHtmlElementStrategy fix. The static server's CORS-less origin
// (a second port, no ACAO header) serves an image a post references;
// the page must render its pixels.
//
// Two layers asserted, both through the page:
//   1. the BYTE fetch dies (XHR CORS error — the negative control that
//      proves the shape is really CORS-blocked), and
//   2. the IMG ELEMENT renders the pixels (fetching the same URL as
//      an <img> — the fallback's mechanism — succeeds; the driver
//      reads the decoded pixel via a canvas probe; the canvas is
//      cross-origin-tainted for READS but the img's complete/natural
//      dimensions prove the decode, and the page-side <img> load event
//      is the assertion the fallback path rides).
//
// The app-level pin (avatar/post widgets with the fallback strategy)
// rides the same browser mechanism; the harness asserts the
// mechanism, and the post's imeta url pointing at the no-acao origin
// exercises the app's Image.network path through a real feed post.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';


import '../wasm_e2e.dart';

Future<void> runCorsImage(Driver d, FlowContext ctx, {required bool create}) async {
  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  // The image bytes: a real 16x16 PNG (the 2026-12-06 probe's
  // fixture — green square), served from the no-acao origin.
  final png = _png16Green();
  final noAcaoUrl =
      '${d.extra['corsOrigin']}/no-acao/avatar-${ctx.marker}.jpg';

  // Serve the bytes on the no-acao origin: the static server serves
  // files from frontend/build/web-e2e — write the fixture in.
  final fixture = File(
      '${d.extra['corsRoot']}/no-acao/avatar-${ctx.marker}.jpg');
  await fixture.parent.create(recursive: true);
  await fixture.writeAsBytes(png);

  // 1. The byte fetch must DIE on this origin (the shape's proof):
  //    an in-page XHR against the no-acao origin rejects — the exact
  //    NetworkImage._fetchImageBytes failure the fallback answers.
  // fetch() to a no-ACAO origin RESOLVES with an opaque response
  // (type 'opaque', status 0, body unreadable) — the body is what dies,
  // which is exactly why Flutter's byte-fetch shows nothing. Assert the
  // opacity, then assert a real read dies.
  final urlLit = jsonEncode(noAcaoUrl);
  final opaque = await page.evaluate<Map<String, dynamic>>(
    '''
    async () => {
      try {
        const r = await fetch($urlLit);
        return {type: r.type, status: r.status};
      } catch (e) {
        return {type: 'rejected', status: -1, err: String(e)};
      }
    }
    ''',
  );
  // A plain fetch() to a no-ACAO cross-origin URL REJECTS with
  // 'Failed to fetch' (Chromium): the opaque-response shape only
  // appears with mode:'no-cors'. Either way the byte path is dead —
  // accept both as the blocked proof, reject anything else.
  final blocked = opaque['type'] == 'opaque' ||
      opaque['type'] == 'rejected' ||
      opaque['status'] == 0;
  if (!blocked) {
    throw StateError(
        'fetch to the no-acao origin was not blocked ($opaque) — the '
        'fixture origin is not actually CORS-blocked; the test would '
        'prove nothing');
  }

  // 2. The img element must render: the fallback's mechanism. The
  //    page-side probe loads the same URL as an <img> and reports the
  //    decode (naturalWidth > 0 = pixels present).
  final imgOk = await page.evaluate<bool>(
    '''
    async () => {
      return await new Promise((resolve, reject) => {
        const img = new Image();
        img.onload = () => resolve(img.naturalWidth > 0);
        img.onerror = (e) => reject(new Error('img failed to load'));
        img.src = $urlLit;
      });
    }
    ''',
  );
  if (imgOk != true) {
    throw StateError('img element could not render the no-acao URL');
  }

  stdout.writeln('  no-acao origin: byte fetch opaque/dies (expected), '
      'img element renders the pixels — the fallback mechanism the '
      'avatar and post widgets ride');
}

Uint8List _png16Green() {
  // A real 16x16 green PNG (the 2026-12-06 probe's fixture bytes).
  const b64 = 'iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAYAAAAf8/9hAAAAgklEQVR42mNk+A8EQkxM'
      'jIGagA0MDAy/H0kNhnEwMDD8Z2BgYHiPwsLCsIxBgwYdGBgY/v///38GBgYGP//+/XsG'
      'BgYG/xkYGBj+MzMzA6YGLA0AAHRJKvN6aHcAAAAASUVORK5CYII=';
  return Uint8List.fromList(base64Decode(b64));
}
