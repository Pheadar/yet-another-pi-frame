#!/bin/bash
# the frame: turns a Raspberry Pi (4 or newer, Raspberry Pi OS Lite 64-bit) into a photo frame.
#   curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash
# Downloads the latest signed release, checks its signatures, installs it and restarts.
# Other devices (Windows, macOS, Linux PCs, Docker): see INSTALL.md.
# The rest (language, Wi-Fi, password, place, remote access) is set up on the screen.
# The photo slideshow is always there; it asks which extras you want. Or say it after `bash -s --`:
#   --only-slideshow           no extras
#   --features LIST            only these extras, e.g. --features youtube,radar,weather
#   --without LIST             all extras but these, e.g. --without remote
# Extras: remote (Tailscale), youtube (sponsor skipper), wifisetup (setup hotspot),
#         radar, flights, weather. Change them later: sudo frame-features / the settings.
set -euo pipefail
REPO=Pheadar/yet-another-pi-frame
SIGNERS='release@yet-another-pi-frame namespaces="yet-another-pi-frame" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOn/HXqkEgE7Z+kiJB3R6RFlRDQMEUx1m37Y7KjzscIU'
say() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
[ "$(id -u)" = 0 ] || { echo "Run it with sudo."; exit 1; }
[ "$(uname -m)" = aarch64 ] || { echo "Needs the 64-bit Raspberry Pi OS (Lite)."; exit 1; }
EXTRAS="remote youtube wifisetup radar flights weather"
PKG_EXTRAS="remote youtube wifisetup"
declare -A ABOUT=([remote]="Remote access through Tailscale (settings from anywhere)" [youtube]="YouTube sponsor skipper for TVs at home"
  [wifisetup]="Wi-Fi setup hotspot when no network answers" [radar]="Radar page with live aircraft nearby"
  [flights]="Follow family flights on a map" [weather]="Weather on the screen and its forecast page")
has() { case " $1 " in *" $2 "*) return 0 ;; esac; return 1; }
list() { local o= w; for w in $(printf '%s' "$1" | tr ',' ' '); do
  [ "$w" = none ] && continue; has "$EXTRAS" "$w" || { echo "Unknown extra: $w (extras: $EXTRAS)" >&2; exit 1; }; o="$o $w"; done; echo "$o"; }
WANT=; CHOSEN=
while [ $# -gt 0 ]; do
  case $1 in
    --only-slideshow) WANT=; CHOSEN=1 ;;
    --features) WANT=$(list "${2:-}"); CHOSEN=1; shift ;;
    --features=*) WANT=$(list "${1#*=}"); CHOSEN=1 ;;
    --without|--without=*) if [ "$1" = --without ]; then L=$(list "${2:-}"); shift; else L=$(list "${1#*=}"); fi
      WANT=; for w in $EXTRAS; do has "$L" "$w" || WANT="$WANT $w"; done; CHOSEN=1 ;;
    *) echo "Unknown option: $1"; exit 1 ;;
  esac
  shift
done
# no choice given: ask on the terminal (stdin is this script, piped from curl); no terminal: everything
if [ -z "$CHOSEN" ]; then
  WANT=$EXTRAS
  if (exec </dev/tty) 2>/dev/null; then
    read -r -p "Install every extra (${EXTRAS// /, })? [Y/n] " a </dev/tty
    if [[ ${a:-y} != [Yy]* ]]; then
      WANT=
      for w in $EXTRAS; do read -r -p "  ${ABOUT[$w]}? [y/N] " a </dev/tty; [[ ${a:-n} == [Yy]* ]] && WANT="$WANT $w"; done
    fi
  fi
fi
FRAME_FEATURES=; FRAME_APPS=
for w in $EXTRAS; do
  if has "$PKG_EXTRAS" "$w"; then has "$WANT" "$w" && FRAME_FEATURES="$FRAME_FEATURES $w"
  else FRAME_APPS="$FRAME_APPS,$w=$(has "$WANT" "$w" && echo 1 || echo 0)"; fi
done
export FRAME_FEATURES=${FRAME_FEATURES# } FRAME_APPS=${FRAME_APPS#,}
WANT=${WANT# }; echo "Extras: ${WANT:-none (slideshow only)}"

command -v ssh-keygen >/dev/null || { apt-get update -qq; apt-get install -y -qq openssh-client; }

say "Finding the latest release"
TAG=$(curl -fsSI -o /dev/null -w '%{redirect_url}' "https://github.com/$REPO/releases/latest" | sed 's|.*/tag/||')
[[ $TAG =~ ^v[0-9]+(\.[0-9]+){1,2}$ ]] || { echo "Could not find a release on GitHub."; exit 1; }
echo "$TAG"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
U="https://github.com/$REPO/releases/download/$TAG"
curl -fsSL -o "$T/frame.tar.gz" "$U/yet-another-pi-frame-arm64.tar.gz"
curl -fsSL -o "$T/frame.tar.gz.sig" "$U/yet-another-pi-frame-arm64.tar.gz.sig"
curl -fsSL -o "$T/frame.tar.gz.mldsa" "$U/yet-another-pi-frame-arm64.tar.gz.mldsa"

say "Checking the signature"
printf '%s\n' "$SIGNERS" > "$T/signers"
ssh-keygen -Y verify -f "$T/signers" -I release@yet-another-pi-frame -n yet-another-pi-frame -s "$T/frame.tar.gz.sig" < "$T/frame.tar.gz"
mkdir "$T/x"; tar -xzf "$T/frame.tar.gz" -C "$T/x"
"$T/x/build/frame" -verify-release "$T/frame.tar.gz"

bash "$T/x/deploy/setup.sh"

say "Done. Restarting: the setup appears on the screen."
sleep 3
systemctl reboot
