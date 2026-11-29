#!/usr/bin/env bash
# Builds helical for windows/linux/darwin x amd64/arm64 into dist/ and writes dist/SHA256SUMS.
# Usage: ./build.sh [-v VERSION] [-s]   (-s = skip tests)
set -euo pipefail
cd "$(dirname "$0")"
V=dev; SKIP=0
while getopts "v:s" o; do
  case $o in v) case $OPTARG in -*) echo "-v needs a version, e.g. -v 0.3.0 -s" >&2; exit 2 ;; esac; V=$OPTARG ;; s) SKIP=1 ;; *) echo "usage: $0 [-v version] [-s]" >&2; exit 2 ;; esac
done

# Environment variables are only set per command below, so nothing needs restoring.
export CGO_ENABLED=0
go vet ./...
[ "$SKIP" = 1 ] || go test ./...

rm -rf dist; mkdir -p dist
for os in windows linux darwin; do
  for arch in amd64 arm64; do
    out="dist/helical-$os-$arch"; [ "$os" = windows ] && out="$out.exe"
    echo "== $os/$arch"
    GOOS=$os GOARCH=$arch go vet ./...
    GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$V" -o "$out" .
  done
done

# macOS: wrap each darwin binary in an .app bundle so a double-click needs no Terminal.
for arch in amd64 arm64; do
  if ! command -v zip >/dev/null; then echo "zip not found: skipping macOS .app bundles" >&2; break; fi
  stage="dist/.app-$arch"; app="$stage/Helical Browser Desktop.app"
  mkdir -p "$app/Contents/MacOS"
  cp "dist/helical-darwin-$arch" "$app/Contents/MacOS/helical"
  chmod +x "$app/Contents/MacOS/helical"
  cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Helical Browser Desktop</string>
<key>CFBundleDisplayName</key><string>Helical Browser Desktop</string>
<key>CFBundleIdentifier</key><string>ca.cstevens.helical-browser-desktop</string>
<key>CFBundleExecutable</key><string>helical</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$V</string>
<key>LSMinimumSystemVersion</key><string>11.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
  (cd "$stage" && zip -qr "../helical-macos-$arch-app.zip" "Helical Browser Desktop.app")
  rm -rf "$stage"
done

cd dist
if command -v sha256sum >/dev/null; then sha256sum helical-* > SHA256SUMS; else shasum -a 256 helical-* > SHA256SUMS; fi
cat SHA256SUMS
