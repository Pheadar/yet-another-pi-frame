# Installing Yet Another Pi Frame

Yet Another Pi Frame is a small server (`frame`) plus a web page that shows the slideshow. On a Raspberry Pi the installer sets up everything around it: a kiosk browser on the screen, Wi-Fi, a firewall, screen power and updates. On other devices you run the server and open the screen in a browser.

| Device | What you get |
|---|---|
| [Raspberry Pi 4/5 + screen](#raspberry-pi-recommended) | The full appliance: kiosk, touch, Wi-Fi setup, screen schedule, firewall, self-updates |
| [Windows, macOS, Linux PC](#windows-macos-linux) | The server, with the screen in your browser |
| [Docker](#docker) | The server, for a home server or NAS |
| [Phones and tablets](#phones-and-tablets) | An app on the home screen, as a screen or remote for a frame running elsewhere |

## Raspberry Pi (recommended)

You need a Raspberry Pi 4 or newer, a microSD card and an HDMI screen. A touchscreen is best; a mouse also works.

1. Flash **Raspberry Pi OS Lite (64-bit)** with Raspberry Pi Imager and start the Pi with the screen plugged in.
2. On the Pi (keyboard or SSH), run:
   ```sh
   curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash
   ```
   It downloads the latest release, checks its signatures, asks which extras you want (Enter = all of them), installs and restarts.
3. The screen says **Hello** and walks you through language, Wi-Fi (only if offline), a password, your place (for weather and time zone) and who can reach the settings. You can do this from a phone too: the screen shows the address and a one-time code.

With the YouTube extra, the setup also installs iSponsorBlockTV in `/opt/isponsorblocktv` (off until you turn on "Skip sponsors on YouTube" in the YouTube tab and link a TV there). The TVs and the frame must be on the same network.

### Choosing the extras

The photo slideshow, clock, calendar, settings and updates are always there. Everything else is an extra:

| Extra | What it adds | Installs |
|---|---|---|
| `remote` | Settings from anywhere, through [Tailscale](https://tailscale.com) | Tailscale and its always-on service |
| `youtube` | Skips sponsors and ads on TVs at home | iSponsorBlockTV (Python, about 100 MB), started only when used |
| `wifisetup` | A setup hotspot when no Wi-Fi answers, to choose a network from a phone | Hotspot and firewall rules |
| `weather`, `flights`, `radar` | Screen pages and overlays | Nothing: switched in Settings › System › Extras |

To choose without being asked, put the options after `bash -s --`:

```sh
curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash -s -- --only-slideshow
curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash -s -- --features youtube,weather
curl -fsSL https://raw.githubusercontent.com/Pheadar/yet-another-pi-frame/main/install.sh | sudo bash -s -- --without remote
```

The choice is kept in `/etc/frame/features`, so the nightly updates keep it. To change it later, run `sudo frame-features` on the frame (or `sudo frame-features add youtube`, `sudo frame-features remove remote`): it installs the current signed release again with the new choice and removes what was left out. A frame installed before there was a choice keeps everything. To see what each part costs on your frame, run `sudo ./deploy/measure.sh` from a release folder.

Your own additions (an extra SSH key, a tool you like) can go in `/etc/frame/local.sh`: the setup runs it after every install and update, if it belongs to root and only root can write it.

Everything else (photos, overlays, night schedule, Wi-Fi, access, backups) is in the settings, on the screen or from any phone or PC at home.

## Windows, macOS, Linux

1. Download the file for your system from the [latest release](https://github.com/Pheadar/yet-another-pi-frame/releases/latest):
   - Windows: `yet-another-pi-frame-windows-amd64.exe` (or `-arm64.exe`)
   - macOS: `yet-another-pi-frame-darwin-arm64` (Apple silicon) or `-amd64` (Intel)
   - Linux: `yet-another-pi-frame-linux-amd64` (or `-arm64`)
2. Run it, and it opens the screen in your browser:
   ```sh
   ./yet-another-pi-frame-linux-amd64 -open
   ```
   On macOS, first run `chmod +x yet-another-pi-frame-darwin-arm64`; the binary isn't notarized by Apple, so allow it under System Settings › Privacy & Security (or run `xattr -d com.apple.quarantine yet-another-pi-frame-darwin-arm64`). On Windows, SmartScreen may warn that the file is unsigned by Microsoft; the release signatures are the check that matters.
3. Press F11 (or your browser's full screen) for a frame-like view. Settings are at `http://localhost:8080/admin`.

Useful options (`-help` lists them all):

| Option | Default | |
|---|---|---|
| `-data DIR` | your user config folder, `yet-another-pi-frame` | photos and settings |
| `-addr :8080` | `:8080` | where it listens |
| `-https :8443` | off | also serve HTTPS with a self-signed certificate |
| `-open` | off | open the screen in the default browser |

Wi-Fi, SSH, Tailscale, restart and shut down, the time zone and the monitor's own power and brightness belong to your computer: the frame leaves them alone and hides those settings (the night schedule still dims and blanks the page). Anyone using this computer can open the settings at `localhost` without the password, as on the Pi's own touchscreen. To start it with your computer, add it to your login items (macOS), Startup folder (Windows) or a systemd user service (Linux).

## Docker

```sh
docker run -d --name yet-another-pi-frame --restart unless-stopped \
  -p 8080:8080 -v frame-data:/data \
  -e TZ=Europe/Amsterdam \
  ghcr.io/pheadar/yet-another-pi-frame:latest
```

Open `http://<server>:8080/admin` and set it up with the one-time code from `docker logs yet-another-pi-frame`, then open `http://<server>:8080/screen` on the device that should show the photos (or pair it from the settings). The image runs as an unprivileged user and keeps everything in the `/data` volume. Images are built for `amd64` and `arm64`.

## Phones and tablets

The frame's pages can be installed as an app from the browser:

- **Android (Chrome):** open the frame's address, then menu › *Install app* / *Add to home screen*.
- **iPhone / iPad (Safari):** open the address, then Share › *Add to Home Screen*.

Open `/admin` to use it as a remote and settings app, or a paired screen link to turn an old tablet into a second frame. The phone shows a frame running on a Pi, PC or server; it does not host the photos itself (iOS doesn't allow background servers).

Browsers offer the full install only over HTTPS. At home over plain HTTP you still get a home-screen shortcut. For real HTTPS from anywhere, use [Tailscale](https://tailscale.com) with `tailscale serve`.

## Checking a download

Releases are signed, and the Pi checks every install and update for you. To check a desktop download by hand, run `frame -verify-release FILE` with a frame you already trust, keeping the `.mldsa` file next to it; the keys are in [`deploy/`](deploy).

## Updating and removing

- **Pi:** updates itself every night. A factory reset is in Settings › System.
- **Desktop:** download the new file and replace the old one. Your data stays in the data folder.
- **Docker:** `docker pull ghcr.io/pheadar/yet-another-pi-frame:latest`, then recreate the container.

Versions follow [semantic versioning](https://semver.org): `v1.1.0` adds features, `v1.0.1` fixes bugs, `v2.0.0` would be a big rewrite.
