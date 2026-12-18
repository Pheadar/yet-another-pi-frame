# Changelog

Each release's section is also its notes on GitHub (`deploy/release.sh` copies it).

## Unreleased

### Install only what you want
- The installer asks which extras to add, or takes `--only-slideshow`, `--features …` or `--without …`. Remote access (Tailscale), the YouTube sponsor skipper and the Wi-Fi setup hotspot are installed only when chosen; left out, they install nothing and run nothing.
- `sudo frame-features` changes the choice later; updates keep it. Frames installed before keep everything.
- Weather, flights and radar can be switched off in Settings › System › Extras: they leave the screen, the menu and the settings, and do no background work.
- `deploy/measure.sh` shows the memory, CPU and wake-ups each service uses while the frame is idle.
- Your own additions can go in `/etc/frame/local.sh`, run after every install and update.

## v1.3.2

- Windows, macOS, Linux and Docker: Wi-Fi, SSH, Tailscale, time zone and power are left to the computer, and weather, flights and the radar no longer show as offline.
- Setup starts from the browser's time zone; free disk space is shown on Windows and macOS.
- Portuguese weather: "Chuviscos" instead of "Chuvisco".
- Every change is now tested on Linux, Windows, macOS and Docker before it reaches a release.

## v1.3.1

- Wi-Fi setup: phones' "sign in to network" page now opens through a small NetworkManager hook instead of a firewall rule that piled up copies on every update.

## v1.3.0

### Radar
- A new radar page shows live aircraft around a place you choose. It also draws faint terrain lines, the coastline and nearby airports. Open it from the home menu or a swipe; it is off by default.
- Tap an aircraft for its details: type, an outline of the real aircraft, altitude, speed, registration, operator and route. A route that doesn't fit where the plane is gets left out.
- Tap an airport for its runways, frequencies and how many aircraft are near it now.
- Five colour themes, including a tactical CRT look. A night theme switches on after sunset (or during the night schedule when no place is set).
- If the aircraft feeds are busy or down, the frame backs off and says so instead of showing an empty sky.

### Home menu
- Choose which buttons the home menu shows, and in what order.

### YouTube
- A new YouTube tab can skip sponsor segments and ads on TVs you link to the frame. On the TV, open YouTube, then Settings, then Link with TV code, and type the 12-digit code in the settings. It uses [iSponsorBlockTV](https://github.com/dmunozv04/iSponsorBlockTV), installed by the setup on the Pi only.
- Choose which kinds of segment to skip, and whether to mute or skip ads and play the next video automatically.

### Weather
- A small raindrop beside the temperature fills up with the chance of rain.

### Settings
- Simple by default: an Advanced settings switch at the top right shows the rest (overlay looks, access, extra screens, restoring a backup, erasing everything).
- The tabs are grouped under headings: Slideshow, Pages, Extras and Frame. Radar and YouTube sit under Extras.

### Wi-Fi
- A working connection always counts as online, and the frame waits a little before opening its setup hotspot.
- If the home Wi-Fi drops, the frame tries it again every few minutes; you can also choose to stay offline. Pages that need the internet are greyed out, and a corner button reconnects.
- The setup hotspot opens sooner (under a minute and a half offline) and gives clearer hints for opening its page on a phone; phones' HTTPS checks are refused at once so they look for the setup page.
- The setup screen closes with ✕, and goes away by itself as soon as the frame is back online.
- Wi-Fi status and the settings' online/offline state answer at once (they waited up to 10 s before).

### Updates
- The screen reloads when the web files change, not only when the version number does.

## v1.2.1

### Flights
- The landing estimate no longer runs hours late early in a long flight: while a jet is still climbing it uses the timetable, or a cruise speed, instead of the slow climb speed, and it allows for the descent.
- The plane on the map is bigger and stands out, and an airport label moves aside when the plane is next to it, so a plane just after take-off is no longer hidden.

## v1.2.0

### Screen
- "Turn screen off" and the night schedule now turn the screen fully dark. Monitors with DDC/CI use their own power-off, so the monitor's power button wakes them; monitors that ignore it lose the signal instead.
- Woken at night, the screen stays on for the time you choose, and each touch adds more.
- A tap on the dark screen only wakes it; it no longer presses what is under the finger.

### Flights
- Times are now the airports' own local times. A flight already in the air no longer shows "will depart at" a time hours earlier.
- Times are shown in the frame's time, or marked as the airport's when its timezone differs.
- A codeshare number (a flight sold by one airline and flown by another) finds the flight that actually operates.
- When the usual lookup misses the plane, its transponder code finds it.
- Without a live position, a flight follows its timetable: in the air after departure, landed when due, with an estimated position on the map.

### Settings
- Bigger text and buttons on the frame's own screen.
- "Add photos" on the frame itself explains how to send photos from a phone, with a QR code.
- Settings appear only when their switch is on.
- Common values are buttons, with "Other…" for anything else. Time per photo can be set in seconds, minutes or hours.
- Number fields have big − / + buttons instead of tiny arrows.
- The clock has its own tab.
- Rarely needed settings are folded under "Advanced".
- The timezone list shows the likely zones first, plus a search for the rest.
- The browser's back button now moves between tabs. On phones the tabs fold into one menu.
- A warning appears when two overlays share a corner.
- The phone's screen controls have labels under their icons.
- The two off buttons are now "Turn screen off" and "Turn everything off".
- Long help texts show their first sentence, with "More" for the rest.
- A new password is asked for twice.
- "Sign out" is hidden on the frame itself.
- The sign-in page shows the frame's name.
- The list of saved Wi-Fi networks is no longer shown.

## v1.1.0

- The weather overlay and forecast page show the wind: an arrow pointing where it blows, and its speed.
- New settings: wind on or off, and its unit (m/s, km/h, mph or kn).

## v1.0.0

- First release.
