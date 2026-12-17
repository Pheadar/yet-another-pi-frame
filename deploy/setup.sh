#!/bin/bash
# the frame — installs or updates everything on Raspberry Pi OS Lite 64-bit (Trixie).
# Normally run by install.sh (first install) or frame-update (daily, signed releases).
# By hand, from a release or the project folder:  sudo ./deploy/setup.sh   (then reboot)
# Re-running is safe (idempotent). Nothing is asked: language, Wi-Fi, password, place and
# remote access are set up on the screen. Optional environment variables:
#   FRAME_FEATURES      optional parts to install, e.g. "remote youtube wifisetup" ("" = slideshow only);
#                       kept in /etc/frame/features, so updates keep the choice (no file = all of them)
#   FRAME_APPS          first install: switch screen extras off, e.g. "radar=0,flights=0,weather=0"
#   FRAME_UPDATE=1      update mode (no system upgrade; hostname, Tailscale and firewall left as they are)
#   TS_AUTHKEY          Tailscale auth key, to join a tailnet now (else: from the settings)
#   FRAME_HOST          hostname on the network and Tailscale (first install; default "yet-another-pi-frame")
#   FRAME_PASSWORD      settings password (else chosen in the first-run setup)
#   FRAME_SSH_HARDEN=1  key-only SSH (automatic when deploy/keys/*.pub exist)
#   LAN_NETS            local ranges allowed through the firewall (default: all private ranges)
set -euo pipefail
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "run as root"; exit 1; }
UPDATE=${FRAME_UPDATE:-}
FRAME_HOST=${FRAME_HOST:-yet-another-pi-frame}
LAN_NETS=${LAN_NETS:-"10.0.0.0/8 172.16.0.0/12 192.168.0.0/16"}
VERSION=$(cat ../VERSION 2>/dev/null || echo dev)
say() { echo -e "\n\033[1;36m== $*\033[0m"; }

# optional parts: remote (Tailscale), youtube (iSponsorBlockTV), wifisetup (setup hotspot)
ALL_FEATURES="remote youtube wifisetup"
FEAT_FILE=/etc/frame/features
known() { local o= w; for w in $(printf '%s' "$1" | tr ',' ' '); do
  case " $ALL_FEATURES " in *" $w "*) o="$o $w" ;; *) echo "!! unknown feature: $w" >&2 ;; esac; done; echo ${o# }; }
if [ -n "${FRAME_FEATURES+x}" ]; then FEATURES=$(known "$FRAME_FEATURES")
elif [ -f $FEAT_FILE ]; then FEATURES=$(known "$(sed -n 's/^FEATURES="\([a-z ,]*\)"$/\1/p' $FEAT_FILE)")
else FEATURES=$ALL_FEATURES; fi
has() { case " $FEATURES " in *" $1 "*) return 0 ;; esac; return 1; }
install -d /etc/frame
printf '# optional parts of the frame (change with: sudo frame-features)\nFEATURES="%s"\n' "$FEATURES" > $FEAT_FILE
chmod 644 $FEAT_FILE

say "Packages (optional parts: ${FEATURES:-none, slideshow only})"
export DEBIAN_FRONTEND=noninteractive
# wait (up to 30 min) instead of failing when automatic updates are running
echo 'DPkg::Lock::Timeout "1800";' > /etc/apt/apt.conf.d/90frame-lock
apt-get update
[ -n "$UPDATE" ] || apt-get -y full-upgrade
apt-get -y install --no-install-recommends \
  cage cog wlopm wlr-randr grim ddcutil i2c-tools iw network-manager avahi-daemon \
  fonts-dejavu-core fonts-noto-color-emoji fonts-ibm-plex \
  unattended-upgrades apt-listchanges ufw fail2ban curl ca-certificates openssh-client
has youtube && apt-get -y install --no-install-recommends python3-venv
# not needed on a frame
systemctl disable --now triggerhappy.service 2>/dev/null || true

say "Users"
id frame &>/dev/null || useradd -m -s /usr/sbin/nologin -c "the frame" frame
for g in video render input i2c netdev; do getent group $g >/dev/null && usermod -aG $g frame; done
loginctl enable-linger frame
FRAME_UID=$(id -u frame)
# owner's keys for the login user that Raspberry Pi Imager created
if [ -f keys/owner.pub ] && [ -n "${SUDO_USER:-}" ]; then
  H=$(getent passwd "$SUDO_USER" | cut -d: -f6)
  install -d -m700 -o "$SUDO_USER" -g "$SUDO_USER" "$H/.ssh"
  touch "$H/.ssh/authorized_keys"
  grep -qxFf keys/owner.pub "$H/.ssh/authorized_keys" || cat keys/owner.pub >> "$H/.ssh/authorized_keys"
  chown "$SUDO_USER:" "$H/.ssh/authorized_keys"; chmod 600 "$H/.ssh/authorized_keys"
fi

say "the frame app"
install -d -m750 -o frame -g frame /data /data/games /data/games/roms /data/games/bios
install -m755 ../build/frame /usr/local/bin/frame
if [ -n "${FRAME_PASSWORD:-}" ]; then
  printf '%s\n' "$FRAME_PASSWORD" | sudo -u frame /usr/local/bin/frame -data /data -set-password
fi
# self-update: the release key, the installed version and the daily timer
install -d /usr/local/share/frame
install -m644 release-signers /usr/local/share/frame/release-signers
echo "$VERSION" > /usr/local/share/frame/version
install -m755 files/frame-update /usr/local/sbin/frame-update
install -m755 files/frame-features /usr/local/sbin/frame-features
if [ -z "$UPDATE" ] && [ -n "${FRAME_APPS:-}" ]; then
  sudo -u frame /usr/local/bin/frame -data /data -set-features "$FRAME_APPS"
fi
install -m644 files/frame-update.service files/frame-update.timer /etc/systemd/system/
# SSH on/off from the settings (the app only asks; this root helper does it)
install -m755 files/frame-access.sh /usr/local/sbin/frame-access
install -m644 files/frame-access.service files/frame-access.path /etc/systemd/system/

if has youtube; then
say "YouTube sponsor skipper (iSponsorBlockTV, started from the settings)"
id sponsorblock &>/dev/null || useradd -r -M -s /usr/sbin/nologin -G frame -c "iSponsorBlockTV" sponsorblock
install -d -m770 -o frame -g frame /data/sponsorblock
[ -d /opt/isponsorblocktv ] || python3 -m venv /opt/isponsorblocktv
/opt/isponsorblocktv/bin/pip install --quiet --upgrade pip isponsorblocktv || echo "!! iSponsorBlockTV could not be installed (no network?): the YouTube settings stay unavailable"
install -m644 files/frame-sponsorblock.service /etc/systemd/system/frame-sponsorblock.service
else
  say "YouTube sponsor skipper: not chosen (removed if it was there)"
  systemctl disable --now frame-sponsorblock.service 2>/dev/null || true
  rm -f /etc/systemd/system/frame-sponsorblock.service
  rm -rf /opt/isponsorblocktv
  id sponsorblock &>/dev/null && userdel sponsorblock 2>/dev/null || true
fi

say "Factory reset helper"
install -m755 files/frame-reset.sh /usr/local/sbin/frame-reset
install -m644 files/frame-reset.service files/frame-reset.path /etc/systemd/system/

say "Services"
sed "s/__UID__/$FRAME_UID/g" files/frame.service > /etc/systemd/system/frame.service
install -m644 files/frame-screen.service /etc/systemd/system/frame-screen.service
install -m644 files/frame-polkit.rules /etc/polkit-1/rules.d/50-frame.rules
install -d /etc/NetworkManager/dnsmasq-shared.d
if has wifisetup; then
  install -m644 files/captive.conf /etc/NetworkManager/dnsmasq-shared.d/frame-captive.conf
  install -m755 files/frame-captive-address /etc/NetworkManager/dispatcher.d/90-frame-captive-address
else
  rm -f /etc/NetworkManager/dnsmasq-shared.d/frame-captive.conf /etc/NetworkManager/dispatcher.d/90-frame-captive-address
fi
# invisible mouse cursor for cage (touch only; the pages hide it too)
B=/usr/share/icons/frame-blank/cursors; install -d $B
printf 'Xcur\x10\0\0\0\0\0\1\0\1\0\0\0\2\0\xfd\xff\1\0\0\0\x1c\0\0\0\x24\0\0\0\2\0\xfd\xff\1\0\0\0\1\0\0\0\1\0\0\0\1\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0' > $B/default
for c in left_ptr arrow top_left_arrow text xterm pointer hand1 hand2 grab grabbing move all-scroll wait watch progress crosshair not-allowed col-resize row-resize ew-resize ns-resize; do ln -sf default $B/$c; done
# cog loads the "default" theme itself (libwayland-cursor ignores XCURSOR_THEME)
install -d -o frame -g frame /home/frame/.icons; ln -sfn /usr/share/icons/frame-blank /home/frame/.icons/default
printf '[Icon Theme]
Name=frame-blank
' > /usr/share/icons/frame-blank/index.theme
# no Bluetooth: forget pairings, then switch the radio off for good
if systemctl is-active -q bluetooth.service; then
  for m in $(timeout 10 bluetoothctl devices | awk '$1 == "Device" {print $2}'); do timeout 10 bluetoothctl remove "$m" >/dev/null || true; done
fi
systemctl disable --now bluetooth.service hciuart.service 2>/dev/null || true
rfkill block bluetooth 2>/dev/null || true
grep -q '^dtoverlay=disable-bt$' /boot/firmware/config.txt || echo 'dtoverlay=disable-bt' >> /boot/firmware/config.txt
echo i2c-dev > /etc/modules-load.d/frame-i2c.conf   # DDC/CI brightness over HDMI
systemctl disable getty@tty1.service 2>/dev/null || true
systemctl daemon-reload
systemctl enable frame.service frame-screen.service frame-update.timer frame-reset.path frame-access.path NetworkManager.service avahi-daemon.service
systemctl start frame-update.timer frame-access.path 2>/dev/null || true
# SSH stays as it is now (on or off), but "on" must also survive a reboot
systemctl is-active -q ssh.service && systemctl enable ssh.service 2>/dev/null || true
# quiet boot, no console cursor/blanking
CMD=/boot/firmware/cmdline.txt
for o in quiet loglevel=3 logo.nologo consoleblank=0 vt.global_cursor_default=0; do grep -qw "$o" $CMD || sed -i "1 s/\$/ $o/" $CMD; done
grep -q '^disable_splash=1' /boot/firmware/config.txt || echo 'disable_splash=1' >> /boot/firmware/config.txt

say "Power cuts: repair the disk at boot, auto-reboot if frozen, finish interrupted updates"
for o in fsck.repair=yes; do grep -qw "$o" $CMD || sed -i "1 s/\$/ $o/" $CMD; done
install -d /etc/systemd/system.conf.d
printf '[Manager]\nRuntimeWatchdogSec=15\nRebootWatchdogSec=2min\n' > /etc/systemd/system.conf.d/frame-watchdog.conf
grep -q 'commit=' /etc/fstab || sed -i -E '/\s\/\s+ext4/ s/(defaults[^ \t]*)/\1,commit=30/' /etc/fstab   # fewer flushes, ext4 journal keeps it consistent

say "Low power: CPU scales down when idle, LEDs off, Wi-Fi power saving"
printf 'w /sys/devices/system/cpu/cpufreq/policy0/scaling_governor - - - - ondemand\nw /sys/devices/system/cpu/cpufreq/ondemand/up_threshold - - - - 80\n' > /etc/tmpfiles.d/frame-cpu.conf
CFG=/boot/firmware/config.txt
for l in 'arm_freq=1200' 'dtparam=act_led_trigger=none' 'dtparam=act_led_activelow=off' 'dtparam=pwr_led_trigger=none' 'dtparam=pwr_led_activelow=off' 'dtparam=eth_led0=4' 'dtparam=eth_led1=4' 'camera_auto_detect=0' 'display_auto_detect=0'; do
  k=${l%=*}   # key up to the last '=' (dtparam=act_led_trigger), so dtparam lines don't overwrite each other
  grep -q "^$k=" $CFG && sed -i "s/^$k=.*/$l/" $CFG || echo "$l" >> $CFG
done
# no sound on the frame: the audio hardware and the per-user sound servers stay off
for l in 'dtparam=audio=off'; do grep -q "^${l%=*}=" $CFG && sed -i "s/^${l%=*}=.*/$l/" $CFG || echo "$l" >> $CFG; done
sed -i 's/^dtoverlay=vc4-kms-v3d$/dtoverlay=vc4-kms-v3d,noaudio/' $CFG
systemctl --global mask pipewire.socket pipewire-pulse.socket pipewire.service pipewire-pulse.service wireplumber.service filter-chain.service mpris-proxy.service >/dev/null 2>&1 || true
for u in $(loginctl list-users --no-legend | awk '{print $2}'); do
  systemctl --user -M "$u@" stop pipewire.socket pipewire-pulse.socket pipewire.service pipewire-pulse.service wireplumber.service filter-chain.service mpris-proxy.service 2>/dev/null || true
done
# daily jobs the frame has no use for (manual pages index; ext4 scrub needs LVM)
systemctl disable --now man-db.timer e2scrub_all.timer 2>/dev/null || true
install -d /etc/NetworkManager/conf.d
printf '[connection]\nwifi.powersave=3\n' > /etc/NetworkManager/conf.d/frame-powersave.conf

say "SD card care: logs in RAM"
install -d /etc/systemd/journald.conf.d
printf '[Journal]\nStorage=volatile\nRuntimeMaxUse=40M\n' > /etc/systemd/journald.conf.d/frame.conf

say "Automatic updates (security + regular, reboot at 04:00 only when needed)"
install -m644 files/52frame-unattended /etc/apt/apt.conf.d/52frame-unattended
printf 'APT::Periodic::Update-Package-Lists "1";\nAPT::Periodic::Unattended-Upgrade "1";\nAPT::Periodic::AutocleanInterval "7";\n' > /etc/apt/apt.conf.d/20auto-upgrades
systemctl enable --now unattended-upgrades.service

say "SSH + fail2ban"
# key-only SSH when keys came with this setup (or when asked); otherwise SSH stays as it was
# (on/off in the settings; the firewall only lets the home network and Tailscale reach it)
if ls keys/*.pub &>/dev/null || [ -n "${FRAME_SSH_HARDEN:-}" ]; then
  install -m644 files/sshd-frame.conf /etc/ssh/sshd_config.d/05-frame.conf
  if ls /home/*/.ssh/authorized_keys &>/dev/null; then systemctl reload ssh 2>/dev/null || true; else echo "!! no SSH keys installed yet: password login is off, add a key first"; fi
fi
install -m644 files/jail.local /etc/fail2ban/jail.d/frame.local
systemctl enable --now fail2ban

if [ -z "$UPDATE" ] && [ "$(hostname)" = raspberrypi ]; then hostnamectl set-hostname "$FRAME_HOST"; fi
if has remote; then
  say "Remote access (Tailscale)"
  if ! command -v tailscale >/dev/null; then
    curl -fsSL https://tailscale.com/install.sh | sh
  fi
  systemctl enable --now tailscaled
  tailscale set --operator=frame   # so the settings page may connect and disconnect it
  if [ -z "$UPDATE" ] && [ -n "${TS_AUTHKEY:-}" ]; then
    tailscale up --authkey "$TS_AUTHKEY" --hostname "$(hostname)" --advertise-tags=tag:frame || tailscale up --authkey "$TS_AUTHKEY" --hostname "$(hostname)"
  fi
elif command -v tailscale >/dev/null; then
  say "Remote access: not chosen (removing Tailscale)"
  # never cut the branch we sit on: someone logged in through Tailscale right now keeps it
  if ss -Htn state established '( sport = :22 )' 2>/dev/null | awk '{print $NF}' | grep -qE '^(100\.|\[?fd7a:115c:a1e0:)'; then
    echo "!! an SSH session comes through Tailscale: it stays installed for now; run again from the home network"
  else
    systemctl disable --now tailscaled 2>/dev/null || true
    apt-get -y purge tailscale || true
    rm -f /etc/apt/sources.list.d/tailscale.list /usr/share/keyrings/tailscale-archive-keyring.gpg
  fi
fi

say "Firewall: web UI + SSH only from the LAN and Tailscale"
[ -n "$UPDATE" ] || ufw --force reset >/dev/null
ufw default deny incoming; ufw default allow outgoing
for n in $LAN_NETS; do
  ufw allow from "$n" to any port 80 proto tcp comment 'the frame web UI'
  ufw allow from "$n" to any port 22 proto tcp comment 'SSH'
  ufw allow from "$n" to any port 5353 proto udp comment 'mDNS'
done
# a rule for an optional part: added when chosen, taken away when not (the comment comes first)
opt() { local f=$1 c=$2; shift 2; if has "$f"; then ufw "$@" comment "$c"; else ufw delete "$@" >/dev/null 2>&1 || true; fi; }
opt remote 'Tailscale' allow in on tailscale0
opt wifisetup 'setup hotspot page' allow in on wlan0 from 10.42.0.0/24 to any port 80 proto tcp
opt wifisetup 'setup hotspot DHCP' allow in on wlan0 to any port 67 proto udp
opt wifisetup 'setup hotspot DNS' allow in on wlan0 to any port 53
# phones' HTTPS "is there internet?" check must fail at once, not time out, so they look at the HTTP one
opt wifisetup 'setup hotspot: no HTTPS' reject in on wlan0 from 10.42.0.0/24 to any port 443 proto tcp
# v1.3.0 sent 192.0.2.1 to the frame with a NAT rule that piled up on every reload; the
# NetworkManager dispatcher (files/frame-captive-address) does it now
sed -i '/^# frame: setup hotspot captive address$/,/^COMMIT$/d' /etc/ufw/before.rules
while iptables -t nat -D PREROUTING -s 10.42.0.0/24 -d 192.0.2.1/32 -i wlan0 -p tcp -j DNAT --to-destination 10.42.0.1 2>/dev/null; do :; done
ufw --force enable

# your own additions, kept across updates: /etc/frame/local.sh (root's, writable by root only)
L=/etc/frame/local.sh
if [ -f $L ]; then
  if [ "$(stat -c %u $L)" = 0 ] && [ -z "$(find $L -perm /022)" ]; then
    say "Local additions ($L)"; bash $L || echo "!! $L failed"
  else
    echo "!! $L ignored: it must belong to root and be writable by root only"
  fi
fi

# write everything to the card now: a power cut soon after an update must not leave an empty binary
sync

say "the frame $VERSION installed."
[ -n "$UPDATE" ] || echo "Restart to begin:  sudo reboot"
