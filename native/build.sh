#!/usr/bin/env bash
# Builds the native (no browser) version into native/dist/.
#
#   ./build.sh [-v VERSION] [-s]     (-s = skip tests)
#
# Linux and macOS builds need cgo, so they are built on their own OS (or in CI, see ci/native-build.yml).
# Windows (amd64 + arm64) cross-compiles from anywhere without cgo.
set -euo pipefail
cd "$(dirname "$0")"
V=dev; SKIP=0
while getopts "v:s" o; do
  case $o in v) case $OPTARG in -*) echo "-v needs a version, e.g. -v 0.3.0 -s" >&2; exit 2 ;; esac; V=$OPTARG ;; s) SKIP=1 ;; *) echo "usage: $0 [-v version] [-s]" >&2; exit 2 ;; esac
done
GOFLAGS_EXTRA="${GOFLAGS:-}"

[ -n "$GOFLAGS_EXTRA" ] || go mod tidy || echo "note: go mod tidy failed (offline?); continuing with what is cached" >&2
go vet ./...
if [ "$SKIP" = 0 ]; then
  # Ebitengine initialises the windowing system when the package loads, so tests need a display.
  if [ "$(uname -s)" = Linux ] && [ -z "${DISPLAY:-}" ]; then
    if command -v xvfb-run >/dev/null; then xvfb-run -a go test -count=1 ./...
    else echo "no DISPLAY and no xvfb-run: skipping tests (install xvfb)" >&2; fi
  else go test -count=1 ./...; fi
fi

rm -rf dist; mkdir -p dist
LDF="-s -w -X main.version=$V"

# Windows: no cgo, GUI subsystem (no console window)
for arch in amd64 arm64; do
  echo "== windows/$arch"
  CGO_ENABLED=0 GOOS=windows GOARCH=$arch go vet ./...
  CGO_ENABLED=0 GOOS=windows GOARCH=$arch go build -trimpath -ldflags "$LDF -H=windowsgui" -o "dist/helical-native-windows-$arch.exe" .
done

# The OS we are running on (cgo)
case "$(uname -s)" in
  Linux)
    arch=$(go env GOARCH); echo "== linux/$arch (cgo)"
    CGO_ENABLED=1 go build -trimpath -ldflags "$LDF" -o "dist/helical-native-linux-$arch" . ;;
  Darwin)
    for arch in arm64 amd64; do
      echo "== darwin/$arch (cgo)"
      CGO_ENABLED=1 GOARCH=$arch CC="clang -arch $([ $arch = amd64 ] && echo x86_64 || echo arm64)" \
        go build -trimpath -ldflags "$LDF" -o "dist/helical-native-darwin-$arch" .
      app="dist/.app-$arch/Helical Browser Desktop.app"
      mkdir -p "$app/Contents/MacOS"
      cp "dist/helical-native-darwin-$arch" "$app/Contents/MacOS/helical-native"
      cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Helical Browser Desktop</string>
<key>CFBundleDisplayName</key><string>Helical Browser Desktop</string>
<key>CFBundleIdentifier</key><string>ca.cstevens.helical-browser-desktop-native</string>
<key>CFBundleExecutable</key><string>helical-native</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$V</string>
<key>LSMinimumSystemVersion</key><string>11.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
      (cd "dist/.app-$arch" && zip -qr "../helical-native-macos-$arch-app.zip" "Helical Browser Desktop.app")
      rm -rf "dist/.app-$arch"
    done ;;
  *) echo "note: build the Linux/macOS binaries on their own OS (cgo); see ci/native-build.yml" >&2 ;;
esac

cd dist
if command -v sha256sum >/dev/null; then sha256sum helical-native-* > SHA256SUMS; else shasum -a 256 helical-native-* > SHA256SUMS; fi
cat SHA256SUMS
