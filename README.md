# Yet Another Pi Frame

[![ci](https://github.com/Pheadar/yet-another-pi-frame/actions/workflows/ci.yml/badge.svg)](https://github.com/Pheadar/yet-another-pi-frame/actions/workflows/ci.yml)
[![license: MIT](https://img.shields.io/badge/license-MIT-black.svg)](LICENSE)

I had a Raspberry Pi 4 sitting in a drawer and wanted a small, low-power photo frame that runs entirely at home: no cloud account, no subscription, no app store. While I was at it, it also became the place to glance at the weather and what's coming up on the calendar.

It was built for a **Raspberry Pi 4 with a touchscreen attached**, and that is where it shines: one command installs it, and the rest is set up on the screen. It also runs on Windows, macOS, Linux PCs and Docker, and phones can add it to their home screen as an app. See [INSTALL.md](INSTALL.md).

![Weather page on the frame](docs/img/weather.png)

| First run, on the screen | Settings, on a PC | Settings, on a phone |
|---|---|---|
| ![Setup](docs/img/setup.png) | ![Settings](docs/img/settings.png) | ![Phone](docs/img/phone.png) |

## What it does

- **Slideshow** with albums, shuffle and a gentle fade; portrait photos are sometimes paired side by side.
- **Clock and weather** overlays, plus a forecast page with 24-hour and 7-day charts (Open-Meteo, no key).
- **Calendar** of birthdays, visits and holidays, with a countdown badge.
- **Flights:** add a flight number and the screen follows the plane on a map until it lands.
- **Radar:** live aircraft around a place you choose, with airports, terrain and several colour themes.
- **YouTube on TVs (Pi only):** skips sponsor segments and ads on TVs you link to the frame, using [iSponsorBlockTV](https://github.com/dmunozv04/iSponsorBlockTV); pair a TV from the settings with its "Link with TV code".
- **Several screens:** any old tablet or TV browser can become a mirrored or independent second frame.
- **Works offline too:** if the Wi-Fi is gone it keeps showing photos, and you can choose to stay offline until you tap reconnect.
- **Night schedule:** screen off at night, or brightness that follows sunset and sunrise.
- **Touch first**, with an on-screen keyboard; English, Portuguese (Portugal) and Romanian; light and true-black dark.
- **Looks after itself:** signed daily updates, OS security updates, settings snapshots, recovery from power cuts.
- **Only what you want:** the installer asks which extras to add (remote access, YouTube, Wi-Fi setup hotspot, weather, flights, radar); a slideshow-only frame installs and runs none of them. See [INSTALL.md](INSTALL.md#choosing-the-extras).

## Principles

- **Local-first.** Photos, settings and calendar live on the device. The only outside calls are the weather, the optional flight data, and checking for updates.
- **Security-first.** Reachable only at home and over Tailscale, with signed updates. See [SECURITY.md](SECURITY.md).
- **Light.** One Go binary of about 9 MB with the web UI embedded, plain JavaScript, no frameworks. The Pi sits about 99% idle between photos.

## How it was built

Yet Another Pi Frame is a hobby project that I designed and directed, with most of the code written alongside an AI coding agent (Claude Code). I owned the product decisions, the security model and the reviews; the agent did much of the typing. A few habits kept that honest:

- short, single-purpose sessions, each ending in a tested commit;
- project rules in [CLAUDE.md](CLAUDE.md) that the agent follows (translations, signing, access);
- tests for the parts that must not break: auth, config validation, translations, signatures, encryption;
- testing on the real Pi and touchscreen, not just in a browser.

## More

- [INSTALL.md](INSTALL.md): Raspberry Pi, Windows, macOS, Linux, Docker, phones
- [SECURITY.md](SECURITY.md): what it protects against, and its limits
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md): architecture, layout, building, releasing

## Third-party data

The radar page's aircraft outlines are [Plane Watch's silhouettes](https://github.com/plane-watch/pw-silhouettes) (CC BY-NC-SA 4.0). They are not part of this repository or its binary and not covered by its MIT licence: each frame downloads one on first use and caches it under `<data>/radar/silhouettes/`.

The radar's "Tactical CRT" theme uses the font [Share Tech Mono](https://fonts.google.com/specimen/Share+Tech+Mono) (Carrois Type Design, SIL Open Font License 1.1), bundled in `web/fonts/` with its `OFL.txt`. The OFL allows bundling and redistributing the font with software, provided the licence text travels with it and the font is not sold on its own.

## License

[MIT](LICENSE)
