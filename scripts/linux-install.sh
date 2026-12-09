#!/usr/bin/env sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
case $(uname -m) in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "reNet Linux bundle supports x86_64 and ARM64; this machine is $(uname -m)." >&2; exit 1 ;;
esac

if [ "$(id -u)" -eq 0 ]; then
  sudo_cmd=
elif command -v sudo >/dev/null 2>&1; then
  sudo_cmd=sudo
elif command -v doas >/dev/null 2>&1; then
  sudo_cmd=doas
else
  echo "Install sudo or doas, or run this script as root." >&2
  exit 1
fi

bin="$root/linux/$arch/renet"
[ -x "$bin" ] || { echo "Missing reNet executable for $arch." >&2; exit 1; }
$sudo_cmd install -D -m 755 "$bin" /usr/local/bin/renet
if command -v setcap >/dev/null 2>&1; then
  $sudo_cmd setcap cap_net_admin,cap_net_raw+ep /usr/local/bin/renet
else
  echo "Install libcap to allow the tray to merge connections without sudo." >&2
fi
echo "Installed $(/usr/local/bin/renet version) to /usr/local/bin/renet."
echo "Start it with: renet tray"
