/// The reachability probe's tier seam: the probe answers "is anything
/// answering there", and the two tiers own different primitives for
/// asking it. Native dials a TCP socket (url_check_io.dart); the browser
/// has no socket — its `Socket.connect` throws "Unsupported operation:
/// Socket constructor" on every call, which painted every probe
/// unreachable regardless of the server — so it asks with a fetch
/// (url_check_web.dart). The answer type is shared with url_check.dart.
library;

export 'url_check_io.dart' if (dart.library.js_interop) 'url_check_web.dart';
