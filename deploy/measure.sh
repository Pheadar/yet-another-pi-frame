#!/bin/bash
# the frame: what each part costs while the frame sits idle. Run on the frame:
#   sudo ./deploy/measure.sh [seconds]        (default 300; leave the screen on the slideshow)
# Per service: memory now, CPU time used and context switches (wake-ups) during the window,
# plus the disk the optional parts take. Compare before and after `frame-features` or a settings change.
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "Run it with sudo."; exit 1; }
SECS=${1:-300}
UNITS="frame frame-screen tailscaled frame-sponsorblock NetworkManager fail2ban avahi-daemon"
pidof_unit() { systemctl show -p MainPID --value "$1.service" 2>/dev/null; }
switches() { local p=$1; [ "$p" -gt 0 ] 2>/dev/null || { echo 0; return; }
  awk '/ctxt_switches/ {s += $2} END {print s+0}' "/proc/$p/status" 2>/dev/null || echo 0; }
declare -A cpu0 sw0
for u in $UNITS; do
  cpu0[$u]=$(systemctl show -p CPUUsageNSec --value "$u.service" 2>/dev/null || echo 0)
  sw0[$u]=$(switches "$(pidof_unit "$u")")
done
read -r _ idle0 < <(awk '/^cpu / {print $1, $5}' /proc/stat); tot0=$(awk '/^cpu / {s=0; for (i=2; i<=NF; i++) s+=$i; print s}' /proc/stat)
echo "Measuring for $SECS s..."
sleep "$SECS"
read -r _ idle1 < <(awk '/^cpu / {print $1, $5}' /proc/stat); tot1=$(awk '/^cpu / {s=0; for (i=2; i<=NF; i++) s+=$i; print s}' /proc/stat)
printf '\n%-20s %10s %10s %14s\n' service "RAM MB" "CPU %" "wake-ups/min"
for u in $UNITS; do
  st=$(systemctl show -p ActiveState --value "$u.service" 2>/dev/null || echo missing)
  if [ "$st" != active ]; then printf '%-20s %10s\n' "$u" "($st)"; continue; fi
  mem=$(systemctl show -p MemoryCurrent --value "$u.service")
  c1=$(systemctl show -p CPUUsageNSec --value "$u.service")
  s1=$(switches "$(pidof_unit "$u")")
  awk -v u="$u" -v m="$mem" -v c0="${cpu0[$u]}" -v c1="$c1" -v s0="${sw0[$u]}" -v s1="$s1" -v t="$SECS" \
    'BEGIN { mb = (m ~ /^[0-9]+$/) ? sprintf("%.1f", m / 1048576) : "?"; cpu = (c0 ~ /^[0-9]+$/ && c1 ~ /^[0-9]+$/) ? sprintf("%.2f", (c1 - c0) / (t * 1e7)) : "?";
            printf "%-20s %10s %10s %14.0f\n", u, mb, cpu, (s1 - s0) * 60 / t }'
done
awk -v i0="$idle0" -v i1="$idle1" -v t0="$tot0" -v t1="$tot1" 'BEGIN { printf "\nWhole system: %.1f %% idle\n", 100 * (i1 - i0) / (t1 - t0) }'
awk '/MemAvailable/ {printf "Memory available: %.0f MB\n", $2 / 1024}' /proc/meminfo
echo "Load: $(cut -d' ' -f1-3 /proc/loadavg)"
echo
echo "Disk taken by the optional parts:"
[ -d /opt/isponsorblocktv ] && echo "  youtube (iSponsorBlockTV): $(du -sh /opt/isponsorblocktv | cut -f1)" || echo "  youtube: not installed"
if dpkg-query -W -f='${Installed-Size}' tailscale >/dev/null 2>&1; then
  echo "  remote (Tailscale): $(( $(dpkg-query -W -f='${Installed-Size}' tailscale) / 1024 )) MB"
else echo "  remote: not installed"; fi
echo "Chosen: $(sed -n 's/^FEATURES=//p' /etc/frame/features 2>/dev/null || echo 'everything (no /etc/frame/features)')"
