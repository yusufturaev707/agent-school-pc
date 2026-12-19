#!/bin/sh
# macOS .pkg yig'ish, imzolash va notarizatsiya (CI'da macOS runner'da).
#
#   VERSION=1.2.0 ARCH=arm64 \
#   DEV_ID_APP="Developer ID Application: ..." DEV_ID_INSTALLER="Developer ID Installer: ..." \
#   NOTARY_PROFILE=school-agent ./installer/macos/build-pkg.sh
set -eu

: "${VERSION:?}" "${ARCH:=arm64}"
DIST="dist/darwin-$ARCH"
ROOT=$(mktemp -d)

# --- payload ---
install -d "$ROOT/Library/SchoolAgent/versions/$VERSION" "$ROOT/Library/LaunchDaemons" "$ROOT/Library/LaunchAgents"
install -m 0755 "$DIST/guardian" "$ROOT/Library/SchoolAgent/guardian"
install -m 0755 "$DIST/agent" "$ROOT/Library/SchoolAgent/versions/$VERSION/agent"
install -m 0644 installer/macos/uz.schoolagent.guardian.plist installer/macos/uz.schoolagent.collector.plist \
    "$ROOT/Library/LaunchDaemons/"
install -m 0644 installer/macos/uz.schoolagent.helper.plist "$ROOT/Library/LaunchAgents/"

# --- binary'larni imzolash (hardened runtime + timestamp — notarizatsiya talabi) ---
if [ -n "${DEV_ID_APP:-}" ]; then
    for bin in "$ROOT/Library/SchoolAgent/guardian" "$ROOT/Library/SchoolAgent/versions/$VERSION/agent"; do
        codesign --force --options runtime --timestamp --sign "$DEV_ID_APP" "$bin"
    done
fi

# --- paket ---
UNSIGNED="dist/SchoolAgent-$VERSION-$ARCH-unsigned.pkg"
OUT="dist/SchoolAgent-$VERSION-$ARCH.pkg"
pkgbuild --root "$ROOT" --scripts installer/macos/scripts \
         --identifier uz.schoolagent.pkg --version "$VERSION" --install-location / "$UNSIGNED"

if [ -n "${DEV_ID_INSTALLER:-}" ]; then
    productsign --sign "$DEV_ID_INSTALLER" "$UNSIGNED" "$OUT"
    rm "$UNSIGNED"
    if [ -n "${NOTARY_PROFILE:-}" ]; then
        xcrun notarytool submit "$OUT" --keychain-profile "$NOTARY_PROFILE" --wait
        xcrun stapler staple "$OUT"
    fi
else
    mv "$UNSIGNED" "$OUT"
fi
rm -rf "$ROOT"
echo "Tayyor: $OUT"
