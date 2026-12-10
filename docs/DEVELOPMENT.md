# Development

## How it works

```
 HDMI screen ── cage (Wayland kiosk) ── cog (WPE WebKit) ──► http://127.0.0.1/screen
                                                                     │
 phone / PC ── home network or Tailscale ──► ufw ──► frame (Go, :80) ┤ embedded web UI, JSON API, SSE
                                                                     │
                     /data: photos, thumbnails, config.json, backups ┘
```

- **One Go binary.** It uses the standard library plus `x/crypto` (argon2id), `x/image` and a QR encoder, and serves the screen page, the settings UI and the API, with all web files embedded.
- **Live updates:** changes reach every screen and settings page at once over server-sent events.
- **No front-end framework:** plain JavaScript and CSS custom properties for the themes. Every string goes through `web/i18n.js`, and a test checks that all three languages have every key.
- **Low power:** the screen page wakes once a minute for the clock, animations stop while the screen is off, and on the Pi the CPU is capped at 1.2 GHz.
- **SD card care:** atomic, fsynced writes; logs in RAM; a disk check at boot; an interrupted update is finished on the next run.
- **Off the Pi:** `platform.go` picks the data folder and port, and Pi-only parts (Wi-Fi, brightness, live view) switch themselves off when their tools are missing.

## Layout

| Path | What |
|---|---|
| `main.go`, `platform.go` | Flags, routes, screen and photo endpoints; per-OS defaults, HTTPS |
| `auth.go`, `access.go` | Network filter, sessions, first-run setup, Tailscale, SSH, time zone |
| `photos.go`, `exif.go` | Photo library, thumbnails, EXIF |
| `weather.go`, `flight.go` | Open-Meteo forecast; flight tracking and map tile cache |
| `wifi.go`, `display.go`, `mirror.go` | NetworkManager, screen power and brightness, live view |
| `backup.go`, `reset.go` | Settings snapshots, factory reset |
| `release.go` | ML-DSA release signing and checking |
| `web/` | Screen page, settings UI, translations, on-screen keyboard, PWA manifest |
| `deploy/setup.sh`, `deploy/files/` | Turns Pi OS Lite into the frame: packages, users, services, firewall, hardening |
| `install.sh`, `deploy/release.sh` | One-line installer; release builder and signer |
| `Dockerfile` | Container image |

## Run it locally

```sh
go test ./...
go run . -data ./data-dev -addr 127.0.0.1:8080 -open
```

`http://127.0.0.1:8080/` is the screen (loopback counts as the touchscreen); `/admin` is the settings. Web files are embedded, so restart after editing `web/`.

## Deploy a test build to a Pi

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o build/frame .
scp -r build deploy user@yet-another-pi-frame.local:frame/
ssh user@yet-another-pi-frame.local 'cd frame && sudo ./deploy/setup.sh && sudo reboot'
```

Optional for `setup.sh`:

- `deploy/keys/owner.pub`: your SSH keys (key-only SSH for your user).
- `TS_AUTHKEY=tskey-...`: join a tailnet during setup.

## Releasing

Versions are `vMAJOR.MINOR.PATCH`. On the machine that holds the release keys:

```sh
deploy/release.sh v1.1.0 --publish
```

It builds the Pi package and the desktop binaries, signs each with Ed25519 and ML-DSA, checks both signatures and writes `SHA256SUMS`. Pushing the tag also builds the Docker image.

The keys live outside the repo: `~/.ssh/yet-another-pi-frame-release` (Ed25519, `ssh-keygen -t ed25519`) and `~/.ssh/yet-another-pi-frame-release.mldsa` (make one with `frame -release-key PATH`, then put the printed public key in `deploy/release-signers-mldsa`).
