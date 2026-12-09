#!/usr/bin/env bash
# Builds one Linux bundle with x86_64 and ARM64 executables.
# Usage: scripts/build-linux.sh VERSION VERSION_CODE OUT_DIR
set -euo pipefail

version=${1:?usage: build-linux.sh VERSION VERSION_CODE OUT_DIR}
version_code=${2:?usage: build-linux.sh VERSION VERSION_CODE OUT_DIR}
out=${3:?usage: build-linux.sh VERSION VERSION_CODE OUT_DIR}
mkdir -p "$out"
out=$(realpath "$out")
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

mkdir -p "$stage/linux/amd64" "$stage/linux/arm64"
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$version -X main.versionCode=$version_code" \
    -o "$stage/linux/$arch/renet" ./cmd/renet
done
cp LICENSE THIRD-PARTY-NOTICES.md README.md "$stage/"
cp scripts/linux-install.sh "$stage/install.sh"
chmod 755 "$stage/install.sh"
tar -czf "$out/renet-linux-universal.tar.gz" -C "$stage" linux LICENSE THIRD-PARTY-NOTICES.md README.md install.sh
ls -lh "$out/renet-linux-universal.tar.gz"
