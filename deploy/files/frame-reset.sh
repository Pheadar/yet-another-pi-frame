#!/bin/sh
# Factory reset, second half (root). The frame app has already wiped /data
# (photos, settings, backups; the web password is kept) and asked for this by
# creating /data/.reset-requested. Here: what the app may not touch, then reboot.
set -u
rm -f /data/.reset-requested
systemctl stop frame-screen.service
# browser storage and caches
rm -rf /home/frame/.local/share/wpe /home/frame/.cache/wpe /home/frame/.cache/mesa_shader_cache
logger -t frame-reset "factory reset done, rebooting"
systemctl reboot
