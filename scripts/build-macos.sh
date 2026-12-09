#!/usr/bin/env bash
# Builds one architecture-specific installer package. Run on a native macOS runner.
# Usage: scripts/build-macos.sh VERSION VERSION_CODE amd64|arm64 OUT_DIR
set -euo pipefail

version=${1:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
version_code=${2:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
arch=${3:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
out=${4:?usage: build-macos.sh VERSION VERSION_CODE ARCH OUT_DIR}
case "$arch" in
  amd64) suffix=intel; expected_arch=x86_64 ;;
  arm64) suffix=apple-silicon; expected_arch=arm64 ;;
  *) echo "unsupported macOS architecture: $arch" >&2; exit 2 ;;
esac
mkdir -p "$out"
out=$(realpath "$out")
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/root/opt/renet/bin" "$stage/scripts"

if [ "$arch" = arm64 ] && [ "$(uname -m)" = x86_64 ]; then
  sdk=$(xcrun --sdk macosx --show-sdk-path)
  cc="$(xcrun --sdk macosx --find clang) -arch arm64 -isysroot $sdk"
  target_cgo_flags="-isysroot $sdk -arch arm64"
  CGO_ENABLED=1 CC="$cc" CGO_CFLAGS="$target_cgo_flags" CGO_LDFLAGS="$target_cgo_flags" \
    GOOS=darwin GOARCH="$arch" go build -trimpath \
      -ldflags "-s -w -X main.version=$version -X main.versionCode=$version_code" \
      -o "$stage/root/opt/renet/bin/renet" ./cmd/renet
else
  CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$version -X main.versionCode=$version_code" \
    -o "$stage/root/opt/renet/bin/renet" ./cmd/renet
fi
actual_arch=$(lipo -archs "$stage/root/opt/renet/bin/renet")
if [ "$actual_arch" != "$expected_arch" ]; then
  echo "built $actual_arch executable; expected $expected_arch" >&2
  exit 1
fi
cp LICENSE THIRD-PARTY-NOTICES.md "$stage/root/opt/renet/"
cp scripts/macos-pkg-postinstall "$stage/scripts/postinstall"
chmod 755 "$stage/scripts/postinstall"
pkgbuild --root "$stage/root" --scripts "$stage/scripts" \
  --identifier io.github.syrrnight.renet --version "$version" \
  --install-location / "$out/renet-macos-$suffix.pkg"
ls -lh "$out/renet-macos-$suffix.pkg"
