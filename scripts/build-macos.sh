#!/usr/bin/env bash
# Builds one architecture-specific installer package. Run on a native macOS runner.
# Usage: scripts/build-macos.sh VERSION VERSION_CODE amd64|arm64 OUT_DIR
set -euo pipefail

version=${1:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
version_code=${2:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
arch=${3:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
out=${4:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
case "$arch" in
  amd64) suffix=intel ;;
  arm64) suffix=apple-silicon ;;
  *) echo "unsupported macOS architecture: $arch" >&2; exit 2 ;;
esac
mkdir -p "$out"
out=$(realpath "$out")
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/root/opt/renet/bin" "$stage/scripts"

CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" go build -trimpath \
  -ldflags "-s -w -X main.version=$version -X main.versionCode=$version_code" \
  -o "$stage/root/opt/renet/bin/renet" ./cmd/renet
cp LICENSE THIRD-PARTY-NOTICES.md "$stage/root/opt/renet/"
cp scripts/macos-pkg-postinstall "$stage/scripts/postinstall"
chmod 755 "$stage/scripts/postinstall"
pkgbuild --root "$stage/root" --scripts "$stage/scripts" \
  --identifier io.github.syrrnight.renet --version "$version" \
  --install-location / "$out/renet-macos-$suffix.pkg"
ls -lh "$out/renet-macos-$suffix.pkg"
