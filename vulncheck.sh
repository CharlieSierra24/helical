#!/usr/bin/env bash
# Looks for known vulnerabilities (Go's official govulncheck) in both programs and in the finished binaries.
#   ./vulncheck.sh            source of both modules for Linux and Windows, then any binaries in dist/ and native/dist/
#   ./vulncheck.sh -q         source only (before building)
# Needs network access to vuln.go.dev. Install once:  go install golang.org/x/vuln/cmd/govulncheck@latest
# What it covers: the Go toolchain's standard library (the biggest part of Helical), and Ebitengine / x/image for the native build.
# A finding fails the run. Fix by updating Go itself (the toolchain that builds the binaries) or the dependency, then rebuild.
set -euo pipefail
cd "$(dirname "$0")"
Q=0; [ "${1:-}" = "-q" ] && Q=1
GV=$(command -v govulncheck || true)
[ -n "$GV" ] || { p="$(go env GOPATH)/bin/govulncheck"; [ -x "$p" ] && GV=$p; }
if [ -z "$GV" ]; then
  echo "govulncheck is not installed: go install golang.org/x/vuln/cmd/govulncheck@latest" >&2
  exit 3
fi
echo "toolchain: $(go version)"
fail=0
run() { echo "== $*"; "$@" || fail=1; }
for os in linux windows; do
  (cd . && GOOS=$os CGO_ENABLED=0 run "$GV" ./...)
done
# the native build needs cgo on Linux; check it as it is built there, and for Windows
(cd native && run "$GV" ./... && GOOS=windows CGO_ENABLED=0 run "$GV" ./...)
if [ "$Q" = 0 ]; then
  for b in dist/helical-linux-amd64 dist/helical-windows-amd64.exe native/dist/helical-native-linux-amd64 native/dist/helical-native-windows-amd64.exe; do
    [ -f "$b" ] && run "$GV" -mode=binary "$b"
  done
fi
if [ "$fail" != 0 ]; then echo "VULNERABILITIES FOUND: see above" >&2; exit 1; fi
echo "vulncheck: clean"
