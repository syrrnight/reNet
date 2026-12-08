#!/bin/sh
# Installs renet on macOS or Linux, the easiest way the machine allows:
#
#   curl -fsSL https://raw.githubusercontent.com/syrrnight/reNet/main/install.sh | sh
#
# Linux: the system's package manager (apt, dnf, yum, zypper, apk, pacman) from reNet's signed
# repositories, so it updates with everything else; otherwise the release tarball.
# macOS: the release tarball.
# Then it starts the tray. RENET_METHOD=tarball skips package managers, RENET_NO_START=1
# leaves the tray off. Running it again updates an installed renet.
#
# Uninstall, however it was installed:
#
#   curl -fsSL https://raw.githubusercontent.com/syrrnight/reNet/main/install.sh | sh -s -- uninstall
set -eu

REPO=https://github.com/syrrnight/reNet
BASE=https://syrrnight.github.io/reNet

say() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
die() { printf 'reNet install: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }
fetch() { # fetch URL: the body on stdout
    if have curl; then curl -fsSL "$1"; elif have wget; then wget -qO- "$1"; else die "needs curl or wget"; fi
}

if [ "$(id -u)" = 0 ]; then SUDO=
elif have sudo; then SUDO=sudo
elif have doas; then SUDO=doas
else die "run it as root, or install sudo"; fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# ---- the release tarball, for any CPU renet is built for
tarball() {
    if [ "$(uname -s)" = Darwin ]; then
        name=macos-universal
    else
        case $(uname -m) in
            i?86) name=linux-i686 ;;
            armv8l) name=linux-armv7l ;;
            *) name=linux-$(uname -m) ;;
        esac
    fi
    say "Downloading reNet ($name)"
    fetch "$REPO/releases/latest/download/renet-$name.tar.gz" | tar -xz -C "$tmp" renet ||
        die "no download for $name; see $REPO/releases"
    if [ "$(uname -s)" = Darwin ]; then
        $SUDO "$tmp/renet" install   # copies it to /usr/local/bin, lets the tray start without a password
    else
        $SUDO install -D -m 755 "$tmp/renet" /usr/local/bin/renet
        if have setcap; then
            $SUDO setcap cap_net_admin,cap_net_raw+ep /usr/local/bin/renet
        else
            say "setcap not found: install libcap, then run: sudo setcap cap_net_admin,cap_net_raw+ep /usr/local/bin/renet"
        fi
    fi
}

# ---- the system package manager, from the signed repositories
apt_install() {
    say "Installing with apt"
    fetch "$BASE/apt/key.gpg" > "$tmp/key.gpg"
    $SUDO install -D -m 644 "$tmp/key.gpg" /usr/share/keyrings/renet.gpg
    echo "deb [signed-by=/usr/share/keyrings/renet.gpg] $BASE/apt stable main" | $SUDO tee /etc/apt/sources.list.d/renet.list >/dev/null
    $SUDO apt-get update -qq
    $SUDO env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq renet
}
rpm_install() { # rpm_install dnf|yum
    say "Installing with $1"
    fetch "$BASE/rpm/renet.repo" > "$tmp/renet.repo"
    $SUDO install -m 644 "$tmp/renet.repo" /etc/yum.repos.d/renet.repo
    $SUDO "$1" clean expire-cache >/dev/null   # a cached package list would hide a new release
    $SUDO "$1" install -y renet
    $SUDO "$1" upgrade -y renet            # install leaves an installed one as it is
}
zypper_install() {
    say "Installing with zypper"
    $SUDO zypper --non-interactive lr renet >/dev/null 2>&1 || $SUDO zypper --non-interactive addrepo "$BASE/rpm/renet.repo"
    $SUDO zypper --non-interactive --gpg-auto-import-keys refresh renet
    $SUDO zypper --non-interactive install renet
}
apk_install() {
    say "Installing with apk"
    fetch "$BASE/apk/renet.rsa.pub" > "$tmp/renet.rsa.pub"
    $SUDO install -m 644 "$tmp/renet.rsa.pub" /etc/apk/keys/renet.rsa.pub
    grep -qx "$BASE/apk" /etc/apk/repositories || echo "$BASE/apk" | $SUDO tee -a /etc/apk/repositories >/dev/null
    $SUDO apk add --update-cache --upgrade renet   # also updates an installed one
}
pacman_install() {
    say "Installing with pacman"
    # a fresh system may have no local pacman key yet, which signing ours needs
    $SUDO pacman-key --list-secret-keys 2>/dev/null | grep -q '^sec' || $SUDO pacman-key --init
    fetch "$BASE/apt/key.asc" > "$tmp/key.asc"
    key_fpr=$(gpg --show-keys --with-colons "$tmp/key.asc" | awk -F: '$1 == "fpr" {print $10; exit}')
    [ -n "$key_fpr" ] || die "could not read the repository signing key"
    if ! $SUDO pacman-key --list-keys "$key_fpr" >/dev/null 2>&1; then
        $SUDO pacman-key --add "$tmp/key.asc"
        $SUDO pacman-key --lsign-key "$key_fpr"
    fi
    $SUDO mkdir -p /usr/share/renet
    printf '%s\n' "$key_fpr" | $SUDO tee /usr/share/renet/pacman-key-fingerprint >/dev/null
    grep -q '^\[renet\]' /etc/pacman.conf ||
        printf '\n[renet]\nSigLevel = Required\nServer = %s/arch/$arch\n' "$BASE" | $SUDO tee -a /etc/pacman.conf >/dev/null
    $SUDO pacman -Sy --needed --noconfirm renet
}

# ---- uninstall: stop it, then remove it the way it was installed, with the repository it came from
uninstall() {
    say "Stopping reNet"
    if have renet; then
        renet quit >/dev/null 2>&1 || true           # the tray
        $SUDO renet off >/dev/null 2>&1 || true      # system-wide mode started from a terminal
        renet autostart off >/dev/null 2>&1 || true  # start at sign-in
        sleep 2
    fi
    if [ "$(uname -s)" = Darwin ]; then
        for exe in /opt/renet/bin/renet /usr/local/bin/renet; do
            [ -x "$exe" ] && { $SUDO "$exe" uninstall || true; break; }   # the root-owned copy and the sudoers rule
        done
        $SUDO rm -rf /var/run/renet "/Library/Application Support/renet" "$HOME/Library/Logs/renet.log"
    else
        if have dpkg && dpkg -s renet >/dev/null 2>&1; then
            say "Removing with apt"
            $SUDO env DEBIAN_FRONTEND=noninteractive apt-get remove -y -qq renet
            $SUDO rm -f /etc/apt/sources.list.d/renet.list /usr/share/keyrings/renet.gpg
        elif have rpm && rpm -q renet >/dev/null 2>&1; then
            if have zypper; then
                say "Removing with zypper"
                $SUDO zypper --non-interactive remove renet
                $SUDO zypper --non-interactive removerepo renet >/dev/null 2>&1 || true
            else
                pm=dnf; have dnf || pm=yum
                say "Removing with $pm"
                $SUDO "$pm" remove -y renet
                $SUDO rm -f /etc/yum.repos.d/renet.repo
            fi
        elif have apk && apk info -e renet >/dev/null 2>&1; then
            say "Removing with apk"
            $SUDO apk del renet
            $SUDO sed -i "\#^$BASE/apk\$#d" /etc/apk/repositories
            $SUDO rm -f /etc/apk/keys/renet.rsa.pub
        elif have pacman && pacman -Q renet >/dev/null 2>&1; then
            say "Removing with pacman"
            $SUDO pacman -R --noconfirm renet
            $SUDO sed -i '/^\[renet\]$/,/^Server = .*renet/d' /etc/pacman.conf
            if [ -f /usr/share/renet/pacman-key-fingerprint ]; then
                key_fpr=$(cat /usr/share/renet/pacman-key-fingerprint)
                [ -z "$key_fpr" ] || $SUDO pacman-key --delete "$key_fpr" >/dev/null 2>&1 || true
                $SUDO rm -rf /usr/share/renet
            fi
        fi
        $SUDO rm -f /usr/local/bin/renet   # the tarball
        rm -rf "${XDG_CACHE_HOME:-$HOME/.cache}/renet"
    fi
    hash -r 2>/dev/null || true
    have renet && die "a renet is still at $(command -v renet); remove it by hand"
    say "reNet is uninstalled. Your network settings are back to normal."
}

case ${1:-} in
    uninstall|--uninstall) uninstall; exit 0 ;;
    '') ;;
    *) die "unknown option $1 (use: uninstall)" ;;
esac

# ---- pick the way
method=${RENET_METHOD:-auto}
if [ "$(uname -s)" = Darwin ]; then
    # a running tray holds the old binary: stop it before replacing it
    pgrep -qf 'renet tray' && { renet quit 2>/dev/null || true; sleep 2; }
    $SUDO mkdir -p /usr/local/bin   # where `renet install` puts its root-owned copy
    tarball
elif [ "$(uname -s)" = Linux ]; then
    if [ -f /etc/NIXOS ]; then
        die "on NixOS use the module instead: $REPO#nixos"
    elif [ "$method" != auto ]; then tarball
    elif have apt-get && have dpkg && case $(dpkg --print-architecture) in amd64|arm64|armhf|i386|loong64|ppc64el|riscv64|s390x) true ;; *) false ;; esac; then apt_install
    elif have dnf; then rpm_install dnf
    elif have yum; then rpm_install yum
    elif have zypper; then zypper_install
    elif have apk; then apk_install
    elif have pacman; then pacman_install
    else tarball; fi
else
    die "this script is for macOS and Linux; on Windows run in PowerShell: irm https://raw.githubusercontent.com/syrrnight/reNet/main/install.ps1 | iex"
fi

have renet || PATH=$PATH:/usr/local/bin
say "Installed reNet ($(renet version))"

# ---- start the tray: on a Mac, or on a Linux desktop session that isn't root's
# a tray that is still running has the old version: it is stopped only once the new one is in place,
# and only where it can be started again
running=
have pgrep && pgrep -f 'renet tray' >/dev/null && running=1
if [ "${RENET_NO_START:-}" = 1 ]; then
    say "Start it with: renet tray${running:+ (quit the running one first)}"
elif [ "$(uname -s)" = Darwin ] || { [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] && [ "$(id -u)" != 0 ]; }; then
    [ -n "$running" ] && { renet quit >/dev/null 2>&1 || true; sleep 2; }
    nohup renet tray >/dev/null 2>&1 &
    say "Started: look for the reNet icon in the menu bar or tray. To start it at sign-in: renet autostart on"
else
    say "Start it with: renet tray (from your desktop session), or renet run (any terminal, as root)"
    [ -n "$running" ] && say "The running reNet is still the old version: quit it and start it again"
fi
