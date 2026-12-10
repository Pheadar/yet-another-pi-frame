#!/bin/sh
# SSH on/off, asked for from the frame's settings (the app writes /data/.ssh-request; it may not touch SSH itself).
set -u
R=/data/.ssh-request
W=$(head -c 8 "$R" 2>/dev/null | tr -dc a-z)
rm -f "$R"
case "$W" in
  on)  systemctl enable --now ssh.service ;;
  off) systemctl disable --now ssh.service ;;
esac
logger -t frame-access "ssh $W"
