package main

import (
	"crypto/rand"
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
}

func nmcli(args ...string) (string, error) {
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

func online() bool {
	out, err := nmcli("-t", "-f", "TYPE,STATE", "device")
	if err != nil {
		return false
	}
	for _, l := range strings.Split(out, "\n") {
		f := splitTerse(l)
		if len(f) == 2 && (f[0] == "wifi" || f[0] == "ethernet") && f[1] == "connected" {
			return true
		}
	}
	return false
}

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
	w.mu.Lock()
	defer w.mu.Unlock()
	st := map[string]any{"hotspot": w.hotspot, "ssid": "", "error": w.lastError, "busy": w.busy, "online": online()}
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
	if w.hotspot {
		esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, ":", `\:`, `"`, `\"`)
		st["hotspot_ssid"] = w.hsSSID
		st["hotspot_qr"] = "WIFI:T:WPA;S:" + esc.Replace(w.hsSSID) + ";P:" + w.hsPass + ";;"
		st["hotspot_pass"] = w.hsPass
	}
	return st
}

func (w *WiFi) HotspotActive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hotspot
}

func (w *WiFi) startHotspot() error {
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
		args := []string{"device", "wifi", "connect", ssid, "ifname", wifiIface}
		if pass != "" {
			args = append(args, "password", pass)
		}
		out, err := nmcli(args...)
		w.mu.Lock()
		w.busy = false
		if err != nil {
			w.lastError = "wifi_failed:" + ssid
			log.Printf("wifi: connect %q failed: %s", ssid, out)
			nmcli("connection", "delete", ssid)
		}
		w.mu.Unlock()
		if err != nil && wasHotspot {
			w.startHotspot()
		} else if err == nil {
			w.onConnected()
		}
		w.hub.Broadcast("wifi", w.Status())
	}()
}

func (w *WiFi) onConnected() {
	c := w.cfg.Get()
	if !c.State.Greeted && c.System.PasswordHash != "" { // during first-run setup the greeting comes at the end
		w.cfg.Update(func(c *Config) { c.State.Greeted = true })
		w.hub.Broadcast("greeting", map[string]string{"text": c.Greeting})
	}
}

// Watch: at boot (and every few minutes) open the hotspot when offline.
func (w *WiFi) Watch() {
	if _, err := exec.LookPath("nmcli"); err != nil {
		log.Print("wifi: nmcli not found, Wi-Fi management disabled")
		return
	}
	time.Sleep(45 * time.Second) // give saved networks time to connect
	for {
		w.mu.Lock()
		idle := !w.hotspot && !w.busy
		w.mu.Unlock()
		if idle {
			if online() {
				w.onConnected()
			} else {
				log.Print("wifi: offline, starting hotspot")
				if err := w.startHotspot(); err != nil {
					log.Printf("wifi: hotspot: %v", err)
				}
			}
		}
		time.Sleep(3 * time.Minute)
	}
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
