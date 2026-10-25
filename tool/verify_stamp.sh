#!/bin/sh
# usage: tool/verify_stamp.sh STAMP ARTIFACT [ARTIFACT...]
#
# The staleness check (user-testing ticket 09): every compiled artifact
# handed to a tester must CONTAIN the BUILD_STAMP it was supposedly built
# with. A stamp the app prints is only trustworthy if it was baked into
# that very file - which is a byte-level question, so this is a byte-level
# check: unzip/locate the engine's snapshot payload inside each artifact
# and grep it for the stamp string.
#
# ARTIFACT is a .apk, a Linux bundle DIRECTORY, or a .wasm file. Exits 1
# naming every artifact that failed, 0 only when all passed.
set -u

if [ $# -lt 2 ]; then
    echo "usage: $0 STAMP ARTIFACT [ARTIFACT...]" >&2
    exit 2
fi
STAMP=$1
shift

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

FAILED=''
for artifact in "$@"; do
    payload=''
    case "$artifact" in
        *.apk)
            # Flutter's Dart code (where AppStamp lives) is the libapp.so
            # snapshot inside the APK. grep -a over the packed zip would
            # miss it: deflate does not keep string literals literal.
            mkdir -p "$TMP/apk"
            if ! unzip -o -q -j "$artifact" 'lib/*/libapp.so' -d "$TMP/apk"; then
                FAILED="$FAILED $artifact(no libapp.so inside)"
                continue
            fi
            payload="$TMP/apk/libapp.so"
            ;;
        *.wasm)
            # The web tier's Dart snapshot IS the .wasm (dart2wasm
            # output); the engine's hyfae.wasm carries no Dart consts and
            # is not passed here.
            payload="$artifact"
            ;;
        *)
            # Linux bundle directory: the snapshot sits at
            # bundle/lib/<something>/libapp.so (name varies by Flutter
            # version, so search for it).
            payload=$(find "$artifact" -name 'libapp.so' -o -name 'app.so' 2>/dev/null | head -1)
            if [ -z "$payload" ]; then
                FAILED="$FAILED $artifact(no app snapshot inside)"
                continue
            fi
            ;;
    esac
    if grep -a -q -- "$STAMP" "$payload"; then
        echo "stamp ok:   $artifact"
    else
        FAILED="$FAILED $artifact(stamp $STAMP not found)"
    fi
done

if [ -n "$FAILED" ]; then
    echo "STAMP VERIFY FAILED:$FAILED" >&2
    exit 1
fi
echo "all artifacts carry stamp $STAMP"
