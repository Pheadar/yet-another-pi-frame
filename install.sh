#!/bin/bash
# the frame: turns a Raspberry Pi (4 or newer, Raspberry Pi OS Lite 64-bit) into a photo frame.
#   curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash
# Downloads the latest signed release, checks its signatures, installs it and restarts.
# Other devices (Windows, macOS, Linux PCs, Docker): see INSTALL.md.
# The rest (language, Wi-Fi, password, place, remote access) is set up on the screen.
set -euo pipefail
REPO=Pheadar/yet-another-pi-frame
SIGNERS='release@yet-another-pi-frame namespaces="yet-another-pi-frame" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOn/HXqkEgE7Z+kiJB3R6RFlRDQMEUx1m37Y7KjzscIU'
say() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
[ "$(id -u)" = 0 ] || { echo "Run it with sudo."; exit 1; }
[ "$(uname -m)" = aarch64 ] || { echo "Needs the 64-bit Raspberry Pi OS (Lite)."; exit 1; }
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
