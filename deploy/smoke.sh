#!/usr/bin/env bash
# smoke test of a built frame binary off the Pi: first-run setup, admin login, photo upload,
# settings, system info; then checks the log for anything beyond the expected start-up lines.
#   deploy/smoke.sh ./frame [port]
#   deploy/smoke.sh docker:IMAGE [port]    (the container sees the host as another machine on the LAN)
set -euo pipefail
bin=$1 port=${2:-18080}
img=${bin#docker:}
# loopback is the frame's own touchscreen and needs no login; a browser elsewhere on the LAN does
lan=127.0.0.1
addrs() { hostname -I || true; ipconfig || true; ifconfig || true; } 2>/dev/null # Linux, Windows, macOS
[ "$img" != "$bin" ] || lan=$(addrs | grep -oE '\b(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))(\.[0-9]+){2,3}' | grep -E '^[0-9]+(\.[0-9]+){3}$' | head -1 || true)
[ -n "$lan" ] || { echo "no private IPv4 address to test from"; exit 1; }
local=http://127.0.0.1:$port url=http://$lan:$port
dir=$(mktemp -d)
jar=$dir/cookies log=$dir/frame.log
if [ "$img" != "$bin" ]; then
  name=frame-smoke-$port
  docker run -d --rm --name "$name" -p "127.0.0.1:$port:8080" "$img" >/dev/null
  trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$dir"' EXIT
  getlog() { docker logs "$name" >"$log" 2>&1 || true; }
else
  "$bin" -data "$dir/data" -addr ":$port" >"$log" 2>&1 &
  pid=$!
  trap 'kill $pid 2>/dev/null || true; wait $pid 2>/dev/null || true; rm -rf "$dir"' EXIT
  getlog() { :; }
fi
fail() { echo "FAIL: $*"; getlog; echo "--- log"; cat "$log"; exit 1; }
for _ in $(seq 50); do curl -sf -o /dev/null "$url/api/setup" && break; sleep 0.2; done
getlog

c() { curl -s -b "$jar" -c "$jar" -H 'X-Frame: 1' "$@"; }
code() { c -o /dev/null -w '%{http_code}' "$@"; }
want() { local w=$1; shift; local got; got=$(code "$@"); [ "$got" = "$w" ] || fail "$* -> $got, want $w"; }

# the screen, from loopback (in Docker nothing is loopback: screens pair instead)
if [ "$img" = "$bin" ]; then
  want 200 "$local/screen"
  want 200 "$local/api/screen/state"
fi
# the admin pages, from the LAN: first-run setup with the code from the log
want 200 "$url/admin"
want 200 "$url/static/i18n.js"
want 403 "$url/screen"
c "$url/api/setup" | grep -q '"needed":true' || fail "setup not needed on a fresh data folder"
setup=$(grep -o 'setup code [0-9]\{6\}' "$log" | grep -o '[0-9]*$')
[ -n "$setup" ] || fail "no setup code in the log"
want 401 "$url/api/config"
want 403 -X POST -d '{"password":"smoke-test-pw","code":"000000"}' "$url/api/setup"
want 204 -X POST -d "{\"password\":\"smoke-test-pw\",\"code\":\"$setup\",\"language\":\"pt\",\"name\":\"Smoke\"}" "$url/api/setup"
want 204 -X POST "$url/api/logout"
rm -f "$jar"
want 401 "$url/api/config"
want 401 -X POST -d '{"password":"wrong-password"}' "$url/api/login"
want 204 -X POST -d '{"password":"smoke-test-pw"}' "$url/api/login"
want 200 "$url/api/config"

# photos
printf '%s' '/9j/2wCEABALDA4MChAODQ4SERATGCgaGBYWGDEjJR0oOjM9PDkzODdASFxOQERXRTc4UG1RV19iZ2hnPk1xeXBkeFxlZ2MBERISGBUYLxoaL2NCOEJjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY//AABEIADAAQAMBIgACEQEDEQH/xAGiAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGBwgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSITFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJChYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29/j5+gEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoLEQACAQIEBAMEBwUEBAABAncAAQIDEQQFITEGEkFRB2FxEyIygQgUQpGhscEJIzNS8BVictEKFiQ04SXxFxgZGiYnKCkqNTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqCg4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2dri4+Tl5ufo6ery8/T19vf4+fr/2gAMAwEAAhEDEQA/AONWOpVjqdY6lWOvUczKnUIFjqRY6nWOpVjrJzO+nUIFjqVY6nWOpVjrJzO+nUIFjqVY6nWOpFjrJzO+nUMpY6kWOp1jqVY6tzPgqdQgWOpVjqdY6lWOsnM76dQgWOpFjqdY6lWOsXM76dQgWOpVjqdY6lWOsnM9CnUMlY6lWOp1jqVY6tzPgqdQgWOpFjqdY6lWOsnM76dQgWOpVjqdY6lWOsnM76dQgWOpVjqZY6lWOsnM76dQ/9k=' | base64 -d >"$dir/test.jpg"
(cd "$dir" && c -F album=Smoke -F "file=@test.jpg;type=image/jpeg" "$url/api/photos" >up.json) # relative: Git Bash leaves paths inside -F alone
grep -q '"added":\["' "$dir/up.json" || fail "upload: $(cat "$dir/up.json")"
id=$(c "$url/api/photos" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)
[ -n "$id" ] || fail "uploaded photo not listed"
want 200 "$url/photo/$id"
want 200 "$url/thumb/$id"
c "$url/api/screen/state" | grep -q "$id" || fail "photo not in the playlist"

# settings
want 204 -X POST -d '{"slideshow":{"interval_sec":17}}' "$url/api/config"
c "$url/api/config" | grep -q '"interval_sec":17' || fail "setting not saved"
for p in /api/system /api/wifi /api/access /api/screen/display /api/sponsor /api/me; do want 200 "$url$p"; done

# off the Pi it never touches the computer's own SSH, Tailscale or power
c "$url/api/wifi" | grep -q '"managed":false' || fail "off the Pi, Wi-Fi should be the computer's own"
c "$url/api/wifi" | grep -q '"online":true' || fail "off the Pi, the frame should count as online"
c "$url/api/access" | grep -q '"appliance":false' || fail "off the Pi, /api/access should say appliance false"
want 404 -X POST "$url/api/system/reboot"
want 400 -X POST "$url/api/access/tailscale/disconnect"

# hidden, delete
want 204 -X POST -d '{"hidden":true}' "$url/api/photos/$id"
want 204 -X DELETE "$url/api/photos/$id"
want 204 -X POST "$url/api/logout"

sleep 2 # let the background loops run once
getlog
# the log may hold only the start-up lines; anything else is spam or a fault
extra=$(grep -v -E 'listening on|setup code|setup done from|display: brightness' "$log" || true)
[ -z "$extra" ] || fail "unexpected log lines:
$extra"
echo "smoke ok: $bin"
