package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/netip"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Wi-Fi via NetworkManager (nmcli). If the frame has no connection at boot,
// it opens a hotspot and the screen shows a Wi-Fi QR code; the phone joins
// and a captive page lets the user pick the home network.

const (
	hotspotCon = "frame-hotspot"
	wifiIface  = "wlan0"
)

var hotspotNet = netip.MustParsePrefix("10.42.0.0/24") // NetworkManager "shared" default

type Network struct {
	SSID   string `json:"ssid"`
	Signal int    `json:"signal"`
	Secure bool   `json:"secure"`
	Active bool   `json:"active"`
}

type WiFi struct {
	mu        sync.Mutex
	hub       *Hub
	cfg       *ConfigStore
	hotspot   bool
	hsSSID    string
	hsPass    string
	scanCache []Network
	lastError string
	busy      bool
	stayOff   bool // the user chose to stay offline: no hotspot, no reconnect attempts until Reconnect
	noHotspot bool // the setup hotspot was not installed (frame-features): offline stays offline
}

// wifiManaged: the frame runs the Wi-Fi only on the Pi. On a PC the network is its owner's:
// never scanned, joined or turned into a hotspot, and taken as online.
var wifiManaged = sync.OnceValue(func() bool {
	_, err := exec.LookPath("nmcli")
	return onPi() && err == nil
})

func nmcli(args ...string) (string, error) {
	if !wifiManaged() {
		return "", errors.ErrUnsupported
	}
	out, err := exec.Command("nmcli", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// splitTerse splits nmcli -t output honouring "\:" escapes.
func splitTerse(line string) []string {
	var f []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) {
			cur.WriteByte(line[i+1])
			i++
		} else if line[i] == ':' {
			f = append(f, cur.String())
			cur.Reset()
		} else {
			cur.WriteByte(line[i])
		}
	}
	return append(f, cur.String())
}

// onlineFrom reads `nmcli -t -f DEVICE,TYPE,STATE,CONNECTION device` output. A Wi-Fi or
// wired device counts when its state starts with "connected" ("connected", "connected
// (site only)", "connected (externally)") and it is not the setup hotspot.
func onlineFrom(out string) bool {
	for _, l := range strings.Split(out, "\n") {
		f := splitTerse(l)
		if len(f) < 4 {
			continue
		}
		if (f[1] == "wifi" || f[1] == "ethernet") && strings.HasPrefix(f[2], "connected") && f[3] != hotspotCon {
			return true
		}
	}
	return false
}

// online: a working connection. Falls back to NetworkManager's own connectivity check
// ("full" only: a hotspot or a LAN without internet must not count as online).
func online() bool {
	if out, err := nmcli("-t", "-f", "DEVICE,TYPE,STATE,CONNECTION", "device"); err == nil && onlineFrom(out) {
		return true
	}
	c, err := nmcli("-t", "networking", "connectivity")
	return err == nil && c == "full"
}

// hotspotClients counts phones on the setup hotspot (iw station dump). If iw is missing
// it reports 1, so the hotspot is never taken down blindly.
func hotspotClients() int {
	out, err := exec.Command("iw", "dev", wifiIface, "station", "dump").Output()
	if err != nil {
		return 1
	}
	return strings.Count(string(out), "Station ")
}

// wpsAvailable: the router's WPS button can be used only when wpa_supplicant's control
// interface answers to this user (Pi OS with NetworkManager's wpa_supplicant backend).
// Checked once: wpa_cli waits 10 s for an answer that never comes when the service's
// private /tmp hides its reply socket, and the status is asked for often.
var wpsAvailable = sync.OnceValue(func() bool {
	if _, err := exec.LookPath("wpa_cli"); err != nil || !wifiManaged() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "wpa_cli", "-i", wifiIface, "ping").Output()
	return err == nil && strings.Contains(string(out), "PONG")
})

func (w *WiFi) Scan() []Network {
	w.mu.Lock()
	hs := w.hotspot
	w.mu.Unlock()
	if hs { // can't scan while in AP mode; use the list from before
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.scanCache
	}
	out, err := nmcli("-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "device", "wifi", "list", "--rescan", "yes")
	if err != nil {
		return nil
	}
	seen := map[string]*Network{}
	for _, l := range strings.Split(out, "\n") {
		f := splitTerse(l)
		if len(f) < 4 || f[1] == "" {
			continue
		}
		sig, _ := strconv.Atoi(f[2])
		n := seen[f[1]]
		if n == nil || sig > n.Signal {
			seen[f[1]] = &Network{SSID: f[1], Signal: sig, Secure: f[3] != "" && f[3] != "--", Active: f[0] == "*"}
		}
	}
	var list []Network
	for _, n := range seen {
		list = append(list, *n)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Signal > list[j].Signal })
	w.mu.Lock()
	w.scanCache = list
	w.mu.Unlock()
	return list
}

func (w *WiFi) Status() map[string]any {
	if !wifiManaged() {
		return map[string]any{"managed": false, "online": true, "hotspot": false, "ssid": "", "error": "", "busy": false,
			"stay_offline": false, "wps": false, "saved": []string{}, "setup": false}
	}
	// the lock covers only the fields: nmcli calls must never hold up the captive portal
	w.mu.Lock()
	st := map[string]any{"managed": true, "hotspot": w.hotspot, "ssid": "", "error": w.lastError, "busy": w.busy, "stay_offline": w.stayOff, "setup": !w.noHotspot}
	hotspot, hsSSID, hsPass := w.hotspot, w.hsSSID, w.hsPass
	w.mu.Unlock()
	st["online"], st["wps"] = online(), wpsAvailable()
	if out, err := nmcli("-t", "-f", "ACTIVE,SSID,SIGNAL,FREQ,RATE", "device", "wifi", "list", "--rescan", "no"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if f := splitTerse(l); len(f) == 5 && f[0] == "yes" {
				sig, _ := strconv.Atoi(f[2])
				st["ssid"], st["signal"], st["freq"], st["rate"] = f[1], sig, f[3], f[4]
			}
		}
	}
	if out, err := nmcli("-t", "-g", "IP4.ADDRESS", "device", "show", wifiIface); err == nil {
		st["ip"] = strings.SplitN(strings.TrimSpace(out), "/", 2)[0]
	}
	saved := []string{}
	if out, err := nmcli("-t", "-f", "NAME,TYPE", "connection", "show"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if f := splitTerse(l); len(f) == 2 && f[1] == "802-11-wireless" && f[0] != hotspotCon {
				saved = append(saved, f[0])
			}
		}
	}
	st["saved"] = saved
	if hotspot {
		esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, ":", `\:`, `"`, `\"`)
		st["hotspot_ssid"] = hsSSID
		st["hotspot_qr"] = "WIFI:T:WPA;S:" + esc.Replace(hsSSID) + ";P:" + hsPass + ";;"
		st["hotspot_pass"] = hsPass
	}
	return st
}

// hotspotUp: NetworkManager still has the setup hotspot active. On an nmcli error it
// answers true, so the state is never dropped blindly.
func hotspotUp() bool {
	out, err := nmcli("-t", "-f", "NAME", "connection", "show", "--active")
	if err != nil {
		return true
	}
	for _, l := range strings.Split(out, "\n") {
		if l == hotspotCon {
			return true
		}
	}
	return false
}

func (w *WiFi) HotspotActive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hotspot
}

func (w *WiFi) startHotspot() error {
	if w.noHotspot {
		return errors.New("setup hotspot not installed")
	}
	w.Scan()
	pass, ssid := randomPass(), w.cfg.Get().DisplayName()
	_, err := nmcli("device", "wifi", "hotspot", "ifname", wifiIface, "con-name", hotspotCon, "ssid", ssid, "password", pass)
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.hotspot, w.hsPass, w.hsSSID = true, pass, ssid
	w.mu.Unlock()
	w.hub.Broadcast("wifi", w.Status())
	return nil
}

func (w *WiFi) stopHotspot() {
	nmcli("connection", "down", hotspotCon)
	nmcli("connection", "delete", hotspotCon)
	w.mu.Lock()
	w.hotspot = false
	w.mu.Unlock()
}

// Connect joins a network; on failure during onboarding the hotspot comes back.
func (w *WiFi) Connect(ssid, pass string) {
	w.mu.Lock()
	if w.busy {
		w.mu.Unlock()
		return
	}
	w.busy, w.lastError = true, ""
	wasHotspot := w.hotspot
	w.mu.Unlock()
	w.hub.Broadcast("wifi", w.Status())
	go func() {
		if wasHotspot {
			w.stopHotspot()
			time.Sleep(3 * time.Second)
			nmcli("device", "wifi", "rescan")
			time.Sleep(4 * time.Second)
		}
		out, err, created := joinNetwork(ssid, pass)
		w.mu.Lock()
		w.busy = false
		if err != nil {
			w.lastError = "wifi_failed:" + ssid
			log.Printf("wifi: connect %q failed: %s", ssid, out)
			if created { // a saved network the user already had is never deleted
				nmcli("connection", "delete", ssid)
			}
		}
		w.mu.Unlock()
		if err != nil && wasHotspot {
			w.startHotspot()
		} else if err == nil {
			w.mu.Lock()
			w.stayOff = false
			w.mu.Unlock()
			w.onConnected()
		}
		w.hub.Broadcast("wifi", w.Status())
	}()
}

// savedFor finds a saved Wi-Fi connection for this network name.
func savedFor(ssid string) string {
	out, err := nmcli("-t", "-f", "NAME,TYPE", "connection", "show")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(out, "\n") {
		f := splitTerse(l)
		if len(f) != 2 || f[1] != "802-11-wireless" || f[0] == hotspotCon {
			continue
		}
		if s, err := nmcli("-t", "-g", "802-11-wireless.ssid", "connection", "show", f[0]); err == nil && s == ssid {
			return f[0]
		}
	}
	return ""
}

// joinNetwork connects to ssid. A saved connection for it gets the new password and is
// brought up (nmcli's "device wifi connect" fails on an existing profile); otherwise a new
// one is made. Right after the hotspot the network may not be in the scan yet (5 GHz radar
// channels scan slowly), so it tries a few times. created: a new profile was made.
func joinNetwork(ssid, pass string) (out string, err error, created bool) {
	for try := 0; try < 3; try++ {
		if try > 0 {
			nmcli("device", "wifi", "rescan")
			time.Sleep(8 * time.Second)
		}
		if name := savedFor(ssid); name != "" {
			if pass != "" {
				nmcli("connection", "modify", name, "wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.psk", pass)
			}
			out, err = nmcli("-w", "40", "connection", "up", name, "ifname", wifiIface)
		} else {
			args := []string{"-w", "40", "device", "wifi", "connect", ssid, "ifname", wifiIface}
			if pass != "" {
				args = append(args, "password", pass)
			}
			out, err = nmcli(args...)
			created = created || savedFor(ssid) != ""
		}
		if err == nil {
			return out, nil, created
		}
		log.Printf("wifi: join %q, try %d: %s", ssid, try+1, out)
	}
	return out, err, created
}

func (w *WiFi) onConnected() {
	c := w.cfg.Get()
	if !c.State.Greeted && c.System.PasswordHash != "" { // during first-run setup the greeting comes at the end
		w.cfg.Update(func(c *Config) { c.State.Greeted = true })
		w.hub.Broadcast("greeting", map[string]string{"text": c.Greeting})
	}
}

const (
	offlineGrace = 45 * time.Second // offline this long (continuously) before the setup hotspot opens
	offlineEvery = 20 * time.Second // checks while offline
	onlineEvery  = 30 * time.Second // checks while online (two quick nmcli calls)
	hotspotEvery = 15 * time.Second // checks while the hotspot is up
	homeRetry    = 5 * time.Minute  // how often the hotspot tries the saved home network again
)

// wifiSnap is what the Watch loop knows at one check.
type wifiSnap struct {
	hotspot, busy, stayOff, online bool
	noHotspot                      bool          // the setup hotspot is not installed
	offlineFor                     time.Duration // continuous time offline, 0 when online
}

type wifiAct int

const (
	actNone wifiAct = iota
	actOnline
	actStartHotspot
)

// decideWifi is the Watch loop's rule: nothing while busy, on the hotspot, or staying
// offline on purpose; online when a connection works; the hotspot only after the grace.
func decideWifi(s wifiSnap) wifiAct {
	switch {
	case s.busy, s.hotspot, s.stayOff:
		return actNone
	case s.online:
		return actOnline
	case s.offlineFor >= offlineGrace && !s.noHotspot:
		return actStartHotspot
	}
	return actNone
}

// retryDue: while the hotspot is up, leave it to try the home network again only when the
// interval has passed and no phone is using the hotspot.
func retryDue(since time.Duration, clients int) bool {
	return since >= homeRetry && clients == 0
}

// Watch: when offline for a while (the network may just be restarting), open the setup
// hotspot. While it is up, try the saved home network again now and then.
func (w *WiFi) Watch() {
	if !wifiManaged() {
		if onPi() {
			log.Print("wifi: nmcli not found, Wi-Fi management disabled")
		}
		return
	}
	time.Sleep(45 * time.Second) // give saved networks time to connect
	var offlineSince, hotspotSince time.Time
	wasOnline := true
	for {
		w.mu.Lock()
		snap := wifiSnap{hotspot: w.hotspot, busy: w.busy, stayOff: w.stayOff, noHotspot: w.noHotspot}
		w.mu.Unlock()
		wait := onlineEvery
		if snap.hotspot && !snap.busy && !hotspotUp() { // taken down outside the app (or failed): forget it
			log.Print("wifi: hotspot is gone")
			w.mu.Lock()
			w.hotspot = false
			w.mu.Unlock()
			snap.hotspot, hotspotSince = false, time.Time{}
			w.hub.Broadcast("wifi", w.Status())
		}
		switch {
		case snap.hotspot:
			wait = hotspotEvery
			if hotspotSince.IsZero() {
				hotspotSince = time.Now()
			}
			if retryDue(time.Since(hotspotSince), hotspotClients()) {
				hotspotSince = time.Now()
				w.retryHome()
			}
		case snap.busy:
			wait = offlineEvery
		case snap.stayOff:
			offlineSince, hotspotSince = time.Time{}, time.Time{}
			if online() { // a network came back on its own: staying offline no longer applies
				w.mu.Lock()
				w.stayOff, w.lastError = false, ""
				w.mu.Unlock()
				wasOnline = true
				w.hub.Broadcast("wifi", w.Status())
			}
		default:
			snap.online = online()
			if snap.online != wasOnline { // tell the screen and settings at once
				wasOnline = snap.online
				w.hub.Broadcast("wifi", w.Status())
			}
			if snap.online {
				offlineSince = time.Time{}
			} else {
				wait = offlineEvery
				if offlineSince.IsZero() {
					offlineSince = time.Now()
				}
				snap.offlineFor = time.Since(offlineSince)
			}
			switch decideWifi(snap) {
			case actOnline:
				w.onConnected()
			case actStartHotspot:
				log.Print("wifi: offline for a while, starting hotspot")
				offlineSince, hotspotSince = time.Time{}, time.Now()
				if err := w.startHotspot(); err != nil {
					log.Printf("wifi: hotspot: %v", err)
				}
			}
		}
		time.Sleep(wait)
	}
}

// joinHome brings wlan0 up on the best saved network and reports whether that worked.
func (w *WiFi) joinHome() bool {
	w.mu.Lock()
	if w.busy {
		w.mu.Unlock()
		return false
	}
	w.busy = true
	w.mu.Unlock()
	w.hub.Broadcast("wifi", w.Status()) // the screen shows "Connecting…"
	if w.HotspotActive() {
		w.stopHotspot()
		time.Sleep(2 * time.Second)
	}
	nmcli("-w", "25", "device", "connect", wifiIface)
	ok := online()
	w.mu.Lock()
	w.busy = false
	w.mu.Unlock()
	return ok
}

// retryHome: from the hotspot, try the saved home network; back to the hotspot if that fails.
func (w *WiFi) retryHome() {
	if w.joinHome() {
		log.Print("wifi: home network is back")
		w.onConnected()
	} else {
		w.startHotspot()
	}
	w.hub.Broadcast("wifi", w.Status())
}

// StayOffline: no hotspot and no reconnect attempts until Reconnect (or a Wi-Fi network is
// joined from the settings). Photos keep showing.
func (w *WiFi) StayOffline() {
	w.mu.Lock()
	w.stayOff = true
	w.mu.Unlock()
	if w.HotspotActive() {
		w.stopHotspot()
	}
	w.hub.Broadcast("wifi", w.Status())
}

// Reconnect ("Connect Wi-Fi"): one try at the saved networks; if none answers, the setup
// hotspot opens so a phone can choose a network.
func (w *WiFi) Reconnect() {
	w.mu.Lock()
	if w.busy {
		w.mu.Unlock()
		return
	}
	w.stayOff, w.lastError = false, ""
	w.mu.Unlock()
	go func() {
		if w.joinHome() {
			w.onConnected()
		} else if err := w.startHotspot(); err != nil {
			log.Printf("wifi: hotspot: %v", err)
			w.mu.Lock()
			w.lastError = "wifi_offline"
			w.mu.Unlock()
		}
		w.hub.Broadcast("wifi", w.Status())
	}()
}

// WPS starts the router's push-button pairing (wpa_supplicant). It joins the home network
// without a password; if no connection comes, the setup hotspot returns.
func (w *WiFi) WPS() {
	w.mu.Lock()
	if w.busy || !wpsAvailable() {
		w.mu.Unlock()
		return
	}
	w.busy, w.lastError = true, ""
	wasHotspot := w.hotspot
	w.mu.Unlock()
	w.hub.Broadcast("wifi", w.Status())
	go func() {
		if wasHotspot {
			w.stopHotspot()
			time.Sleep(3 * time.Second)
		}
		out, err := exec.Command("wpa_cli", "-i", wifiIface, "wps_pbc").CombinedOutput()
		ok := err == nil && strings.Contains(string(out), "OK")
		for i := 0; ok && i < 24 && !online(); i++ { // up to two minutes for the join
			time.Sleep(5 * time.Second)
		}
		ok = ok && online()
		w.mu.Lock()
		w.busy = false
		if !ok {
			w.lastError = "wps_failed"
		}
		w.mu.Unlock()
		if ok {
			w.onConnected()
		} else if wasHotspot {
			w.startHotspot()
		}
		w.hub.Broadcast("wifi", w.Status())
	}()
}

func randomPass() string {
	const chars = "abcdefghjkmnpqrstuvwxyz23456789" // no look-alikes
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}
