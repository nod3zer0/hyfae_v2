#!/bin/sh
# Writes the Android App Links association for the key that actually signed an
# APK. Never edit the fingerprint by hand: it is the APK signing certificate's
# public SHA-256, not a password or private key.
set -eu

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <signed.apk> <output-dir>" >&2
  exit 2
fi
apk=$1
out=$2

if [ -n "${APKSIGNER:-}" ]; then
  signer=$APKSIGNER
elif command -v apksigner >/dev/null 2>&1; then
  signer=$(command -v apksigner)
else
  sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}
  signer=$(find "$sdk/build-tools" -name apksigner -type f 2>/dev/null | sort -V | tail -1)
fi
if [ -z "${signer:-}" ] || [ ! -x "$signer" ]; then
  echo "apksigner not found; set APKSIGNER or install Android build-tools" >&2
  exit 1
fi

fingerprint=$("$signer" verify --print-certs "$apk" 2>/dev/null | awk -F'SHA-256 digest: ' '/SHA-256 digest:/{print $2; exit}')
hex=$(printf '%s' "$fingerprint" | tr -d ':' | tr 'A-F' 'a-f')
if ! printf '%s' "$hex" | grep -Eq '^[0-9a-f]{64}$'; then
  echo "could not read an APK SHA-256 certificate fingerprint" >&2
  exit 1
fi
fingerprint=$(printf '%s' "$hex" | sed 's/\(..\)/\1:/g; s/:$//' | tr 'a-f' 'A-F')

mkdir -p "$out/.well-known"
jq -n --arg sha "$fingerprint" '[{
  relation: ["delegate_permission/common.handle_all_urls"],
  target: {
    namespace: "android_app",
    package_name: "app.hyfae",
    sha256_cert_fingerprints: [$sha]
  }
}]' > "$out/.well-known/assetlinks.json"
