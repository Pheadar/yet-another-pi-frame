package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// First-run setup and who may reach the frame.
//
// Until a password is set, nothing but the touchscreen can change anything.
// Setup from another device needs the code shown on the screen, so nobody
// else on the network can claim the frame first.

type setupState struct {
	mu   sync.Mutex
	code string
}

func newCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}

func (a *App) setupCode() string {
	a.setup.mu.Lock()
	defer a.setup.mu.Unlock()
	if a.setup.code == "" {
		a.setup.code = newCode()
	}
	return a.setup.code
}

func (a *App) setupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		c := a.cfg.Get()
		writeJSON(w, map[string]any{"needed": c.System.PasswordHash == "", "language": c.System.Language, "name": c.Name, "local": isLocal(r)})
	})
	m.HandleFunc("GET /api/setup/code", localOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"code": a.setupCode()})
	}))
	m.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Frame") != "1" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		var b struct{ Password, Code, Language, Name string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
		if a.cfg.Get().System.PasswordHash != "" {
			http.Error(w, "already_setup", http.StatusConflict)
			return
		}
		if !isLocal(r) {
			ip := remoteAddr(r)
			// per address, and all together (addresses are cheap on IPv6): 5 wrong codes per 15 minutes
			if a.auth.blocked(ip) || a.auth.blocked(anyAddr) || subtle.ConstantTimeCompare([]byte(b.Code), []byte(a.setupCode())) != 1 {
				a.auth.fail(ip)
				time.Sleep(time.Second)
				http.Error(w, "wrong_code", http.StatusForbidden)
				return
			}
		}
		if len(b.Password) < 8 {
			http.Error(w, "password_short", 400)
			return
		}
		if _, ok := defaultNames[b.Language]; !ok {
			b.Language = "en"
		}
		hash, done := hashPassword(b.Password), false
		err := a.cfg.Update(func(c *Config) {
			if c.System.PasswordHash != "" {
				return // someone else was faster
			}
			c.System.PasswordHash, c.System.Language, c.State.Greeted, done = hash, b.Language, true, true
			if n := strings.TrimSpace(b.Name); n != "" && len(n) <= 32 {
				c.Name = n
			}
		})
		if err != nil || !done {
			http.Error(w, "already_setup", http.StatusConflict)
			return
		}
		a.setup.mu.Lock()
		a.setup.code = ""
		a.setup.mu.Unlock()
		log.Printf("setup done from %s", remoteAddr(r))
		if !isLocal(r) {
			a.auth.newSession(w)
		}
		c := a.cfg.Get()
		a.hub.Broadcast("config", c.Public())
		a.hub.Broadcast("setup", nil)
		w.WriteHeader(204)
	})
	// the touchscreen ends the setup and shows the greeting
	m.HandleFunc("POST /api/setup/finish", localOnly(func(w http.ResponseWriter, r *http.Request) {
		a.greetMu.Lock()
		a.greet = true
		a.greetMu.Unlock()
		w.WriteHeader(204)
	}))
}

// ---- access: LAN on/off, Tailscale, SSH, time zone ----

func (a *App) accessRoutes(m *http.ServeMux) {
	req := a.auth.require
	m.HandleFunc("GET /api/access", req(func(w http.ResponseWriter, r *http.Request) {
		via := "lan"
		if isLocal(r) {
			via = "screen"
		} else if tailscaleNet4.Contains(remoteAddr(r)) || tailscaleNet6.Contains(remoteAddr(r)) {
			via = "tailscale"
		}
		// off the Pi, SSH, Tailscale and the clock belong to the computer it runs on: shown, never touched
		writeJSON(w, map[string]any{"via": via, "lan": a.cfg.Get().Access.LAN, "ssh": sshState(),
			"tailscale": tailscaleStatus(), "timezone": systemTimeZone(), "appliance": onPi()})
	}))
	// other screens: add (returns the secret link once), rename, remove
	m.HandleFunc("POST /api/screens", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Name string }
		json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b)
		tok := make([]byte, 32)
		rand.Read(tok)
		t := base64.RawURLEncoding.EncodeToString(tok)
		id := base64.RawURLEncoding.EncodeToString(tok[:6])
		name := strings.TrimSpace(b.Name)
		if len(name) > 40 {
			name = name[:40]
		}
		var err error
		err = a.cfg.Update(func(c *Config) {
			if len(c.Screens) >= 20 {
				err = os.ErrInvalid
				return
			}
			c.Screens = append(c.Screens, PairedScreen{ID: id, Name: name, Hash: tokenHash(t), Added: time.Now().Format("2006-01-02")})
		})
		if err != nil {
			http.Error(w, "bad_request", 400)
			return
		}
		a.hub.Broadcast("config", a.cfg.Get().Public())
		host := r.Host
		if isLocal(r) { // made on the frame's own screen: give the address other devices can use
			if ip := lanIP(); ip != "" {
				host = ip
				if _, port, err := net.SplitHostPort(r.Host); err == nil && port != "80" {
					host = net.JoinHostPort(ip, port)
				}
			}
		}
		writeJSON(w, map[string]string{"id": id, "url": "http://" + host + "/screen?key=" + t})
	}))
	m.HandleFunc("POST /api/screens/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Independent bool }
		json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b)
		id := r.PathValue("id")
		a.result(w, a.cfg.Update(func(c *Config) {
			for i := range c.Screens {
				if c.Screens[i].ID == id {
					c.Screens[i].Independent = b.Independent
					if b.Independent && c.Screens[i].Look == nil {
						c.Screens[i].Look = c.Look() // starts from the frame's own photos and overlays
					}
				}
			}
		}))
		a.hub.Broadcast("config", a.cfg.Get().Public())
		a.hub.Broadcast("screens", nil) // the screen reloads in its new mode
	}))
	// an independent screen's own settings: photos, look, weather place, night schedule, language
	m.HandleFunc("POST /api/screens/{id}/look", req(func(w http.ResponseWriter, r *http.Request) {
		var l ScreenLook
		if json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&l) != nil {
			http.Error(w, "bad_config", 400)
			return
		}
		l.Slideshow.IntervalSec = max(3, l.Slideshow.IntervalSec)
		if l.Slideshow.Albums == nil {
			l.Slideshow.Albums = []string{}
		}
		l.Weather.ExtraSize = min(max(l.Weather.ExtraSize, 0.4), 2.5)
		l.Weather.Extra = l.Weather.Extra[:min(len(l.Weather.Extra), 2)]
		id, found := r.PathValue("id"), false
		err := a.cfg.Update(func(c *Config) {
			for i := range c.Screens {
				if c.Screens[i].ID == id {
					c.Screens[i].Look, found = &l, true
				}
			}
		})
		if err == nil && !found {
			http.NotFound(w, r)
			return
		}
		if err == nil {
			a.hub.Broadcast("config", a.cfg.Get().Public()) // other screens fetch their settings again
		}
		a.result(w, err)
	}))
	m.HandleFunc("DELETE /api/screens/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		a.result(w, a.cfg.Update(func(c *Config) {
			keep := []PairedScreen{}
			for _, s := range c.Screens {
				if s.ID != id {
					keep = append(keep, s)
				}
			}
			c.Screens = keep
		}))
		a.hub.Broadcast("screens", nil) // a removed screen notices and stops
	}))
	m.HandleFunc("POST /api/access/ssh", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ On bool }
		json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b)
		v := "off"
		if b.On {
			v = "on"
		}
		// a root helper (frame-access.path) applies it and removes the file; the app itself can't touch SSH
		a.result(w, writeDurable(filepath.Join(a.data, ".ssh-request"), []byte(v+"\n"), 0640))
	}))
	m.HandleFunc("POST /api/access/tailscale/{action}", req(func(w http.ResponseWriter, r *http.Request) {
		a.result(w, tailscaleAction(r.PathValue("action")))
	}))
	m.HandleFunc("POST /api/access/timezone", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ TimeZone string }
		json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b)
		a.result(w, setTimeZone(b.TimeZone))
		go a.disp.Tick()
	}))
}

// lanIP: the frame's address on the home network (not loopback, not Tailscale)
func lanIP() string {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || strings.HasPrefix(i.Name, "tailscale") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, ad := range addrs {
			if n, ok := ad.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				return n.IP.String()
			}
		}
	}
	return ""
}

func sshState() string {
	if !onPi() {
		return "unavailable"
	}
	out, _ := exec.Command("systemctl", "is-active", "ssh.service").Output()
	switch strings.TrimSpace(string(out)) {
	case "active":
		return "on"
	case "inactive", "failed":
		return "off"
	}
	return "unavailable"
}

// ---- Tailscale (the app is its "operator", set by the installer) ----

var tsMu sync.Mutex
var tsLogin context.CancelFunc

func tailscaleStatus() map[string]any {
	if !onPi() {
		return map[string]any{"state": "missing"}
	}
	out, err := exec.Command("tailscale", "status", "--json", "--peers=false").Output()
	if err != nil && len(out) == 0 {
		if _, lerr := exec.LookPath("tailscale"); lerr != nil {
			return map[string]any{"state": "missing"}
		}
		return map[string]any{"state": "error"}
	}
	var s struct {
		BackendState string
		AuthURL      string
		Self         struct {
			DNSName      string
			TailscaleIPs []string
		}
	}
	json.Unmarshal(out, &s)
	st := map[string]any{"state": s.BackendState, "name": strings.TrimSuffix(s.Self.DNSName, "."), "ips": s.Self.TailscaleIPs}
	if strings.HasPrefix(s.AuthURL, "https://") {
		st["auth_url"] = s.AuthURL
	}
	return st
}

func tailscaleAction(action string) error {
	if !onPi() {
		return errors.ErrUnsupported
	}
	tsMu.Lock()
	defer tsMu.Unlock()
	switch action {
	case "connect":
		if tailscaleStatus()["state"] == "Stopped" {
			return exec.Command("tailscale", "up").Run()
		}
		// login waits until it is approved in the browser: keep it running in the background
		if tsLogin != nil {
			tsLogin()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		tsLogin = cancel
		go func() { exec.CommandContext(ctx, "tailscale", "login").Run(); cancel() }()
		time.Sleep(2 * time.Second) // the login link appears in the status
		return nil
	case "disconnect":
		if tsLogin != nil {
			tsLogin()
			tsLogin = nil
		}
		return exec.Command("tailscale", "logout").Run()
	}
	return os.ErrInvalid
}

// ---- time zone (polkit lets the app set it) ----

var tzRe = regexp.MustCompile(`^[A-Za-z_]+(/[A-Za-z0-9_+-]+){0,2}$|^UTC$`)

func systemTimeZone() string {
	if !onPi() {
		if z := time.Local.String(); z != "Local" { // Go names the computer's own zone only when it was set here or in TZ
			return z
		}
		return "" // the page then takes the browser's
	}
	if out, err := exec.Command("timedatectl", "show", "-p", "Timezone", "--value").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return time.Local.String()
}

func setTimeZone(tz string) error {
	if !tzRe.MatchString(tz) {
		return os.ErrInvalid
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return err
	}
	// off the Pi only this program follows it: the computer's own clock is its owner's
	if onPi() {
		if err := exec.Command("timedatectl", "set-timezone", tz).Run(); err != nil {
			return err
		}
	}
	time.Local = loc // the night schedule follows at once
	return nil
}
