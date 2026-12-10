#!/bin/sh
# Install or remove reNet on Linux and macOS.
#   curl -fsSL https://raw.githubusercontent.com/syrrnight/renet/main/install.sh | sh
set -eu

REPO=https://github.com/syrrnight/renet
say() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
die() { printf 'reNet: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }
fetch() {
  if have curl; then curl -fsSL "$1" -o "$2"
  elif have wget; then wget -qO "$2" "$1"
  else die "install curl or wget first"; fi
}

if [ "$(id -u)" -eq 0 ]; then SUDO=
elif have sudo; then SUDO=sudo
elif have doas; then SUDO=doas
else die "run as root or install sudo/doas"; fi

case ${1:-} in
  uninstall|--uninstall)
    say "Stopping reNet"
    if have renet; then
      renet quit >/dev/null 2>&1 || true
      $SUDO renet off >/dev/null 2>&1 || true
      renet autostart off >/dev/null 2>&1 || true
    fi
    if [ "$(uname -s)" = Darwin ]; then
      for exe in /opt/renet/bin/renet /usr/local/bin/renet; do
        [ -x "$exe" ] && { $SUDO "$exe" uninstall || true; break; }
      done
    else
      if have dpkg-query && dpkg-query -W -f='${Status}' renet 2>/dev/null | grep -q 'install ok installed'; then
        $SUDO apt-get remove -y renet
      elif have rpm && rpm -q renet >/dev/null 2>&1; then
        if have dnf; then $SUDO dnf remove -y renet; else $SUDO yum remove -y renet; fi
      elif have apk && apk info -e renet >/dev/null 2>&1; then
        $SUDO apk del renet
      elif have pacman && pacman -Q renet >/dev/null 2>&1; then
        $SUDO pacman -R --noconfirm renet
      fi
      $SUDO rm -f /usr/local/bin/renet
      rm -rf "${XDG_CACHE_HOME:-$HOME/.cache}/renet"
    fi
    say "reNet removed"
    exit 0
    ;;
  "") ;;
  *) die "usage: install.sh [uninstall]" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

case $(uname -s) in
  Darwin)
    case $(uname -m) in
      x86_64) pkg=renet-macos-intel.pkg ;;
      arm64) pkg=renet-macos-apple-silicon.pkg ;;
      *) die "unsupported Mac CPU: $(uname -m)" ;;
    esac
    say "Downloading the macOS installer"
    fetch "$REPO/releases/latest/download/$pkg" "$tmp/$pkg"
    $SUDO installer -pkg "$tmp/$pkg" -target /
    $SUDO /opt/renet/bin/renet install
    exe=/opt/renet/bin/renet
    ;;
  Linux)
    say "Downloading the universal Linux bundle"
    fetch "$REPO/releases/latest/download/renet-linux-universal.tar.gz" "$tmp/renet.tar.gz"
    tar -xzf "$tmp/renet.tar.gz" -C "$tmp"
    sh "$tmp/install.sh"
    exe=/usr/local/bin/renet
    ;;
  *) die "reNet installers are available for Linux, macOS and Windows" ;;
esac

say "Installed $($exe version)"
if [ "${RENET_NO_START:-}" = 1 ]; then
  say "Start it with: renet tray"
elif [ "$(uname -s)" = Darwin ] || { [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] && [ "$(id -u)" != 0 ]; }; then
  nohup "$exe" tray >/dev/null 2>&1 &
  say "Started reNet. Find its icon in the menu bar or tray."
else
  say "Start it with: renet tray"
fi
