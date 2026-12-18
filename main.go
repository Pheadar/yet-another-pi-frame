package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

var version = "dev"

//go:embed web
var webFS embed.FS

type App struct {
	cfg     *ConfigStore
	lib     *Library
	auth    *Auth
	hub     *Hub
	disp    *Display
	wifi    *WiFi
	weather WeatherCache
	flights *Tracker
	radar   *Radar
	sponsor *Sponsor
	data    string
	started time.Time
	greetMu sync.Mutex
	mirror  mirror
	setup   setupState
	greet   bool // show the greeting once, to the first screen after boot
	syncMu  sync.Mutex
	sync    json.RawMessage // what the main screen shows now, for the copies (paired screens)
}

func main() {
	data := flag.String("data", defaultData(), "data directory (photos, config)")
	addr := flag.String("addr", defaultAddr(), "listen address")
	httpsAddr := flag.String("https", "", "also serve HTTPS (self-signed, TLS 1.3, post-quantum key exchange) on this address, e.g. :8443")
	open := flag.Bool("open", false, "open the screen in the default browser (desktops)")
	setPw := flag.Bool("set-password", false, "read a new web UI password from stdin and exit")
	setFeat := flag.String("set-features", "", "switch screen extras on or off and exit, e.g. radar=0,flights=0,weather=1")
	showVer := flag.Bool("version", false, "print the version and exit")
	verify := flag.String("verify-release", "", "check FILE against FILE.mldsa with the built-in release key and exit")
	relKey := flag.String("release-key", "", "maintainers: make a new ML-DSA release key at this path and print the public key")
	relSign := flag.String("release-sign", "", "maintainers: sign FILE with the key in $FRAME_MLDSA_KEY (writes FILE.mldsa)")
	flag.Parse()

	switch {
	case *showVer:
		fmt.Println(version)
		return
	case *verify != "":
		if err := verifyRelease(*verify, *verify+".mldsa"); err != nil {
			log.Fatal(err)
		}
		fmt.Println("ML-DSA signature OK")
		return
	case *relKey != "":
		if err := releaseTool(true, *relKey, ""); err != nil {
			log.Fatal(err)
		}
		return
	case *relSign != "":
		if err := releaseTool(false, os.Getenv("FRAME_MLDSA_KEY"), *relSign); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := os.MkdirAll(*data, 0750); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("XDG_CACHE_HOME") == "" { // ddcutil keeps a cache; the home folder is read-only under systemd
		os.Setenv("XDG_CACHE_HOME", filepath.Join(*data, ".cache"))
	}
	cfg, err := loadConfig(*data)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *setPw {
		var pw string
		fmt.Fscanln(os.Stdin, &pw)
		if len(pw) < 8 {
			log.Fatal("password must have at least 8 characters")
		}
		cfg.Update(func(c *Config) { c.System.PasswordHash = hashPassword(pw) })
		fmt.Println("password set")
		return
	}
	if *setFeat != "" {
		f := cfg.Get().Features
		if err := setFeatures(&f, *setFeat); err != nil {
			log.Fatal(err)
		}
		if err := cfg.Update(func(c *Config) { c.Features = f }); err != nil {
			log.Fatal(err)
		}
		fmt.Println("features set")
		return
	}
	lib, err := openLibrary(*data)
	if err != nil {
		log.Fatalf("photos: %v", err)
	}
	hub := newHub()
	a := &App{cfg: cfg, lib: lib, auth: newAuth(cfg), hub: hub, data: *data, started: time.Now()}
	a.disp = newDisplay(cfg, hub)
	a.wifi = &WiFi{hub: hub, cfg: cfg, noHotspot: !installed.WiFiSetup}
	// just booted (power came back)? greet whoever is in front of the screen
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		var up float64
		fmt.Sscan(string(b), &up)
		a.greet = up < 600 && cfg.Get().GreetOnBoot && cfg.Get().State.Greeted
	}
	a.flights = newTracker(cfg, hub)
	a.radar = newRadar(cfg, *data)
	a.sponsor = newSponsor(cfg, hub)
	if installed.YouTube {
		go a.sponsor.Sync(cfg.Get().Sponsor)
	}
	pruneTiles(*data)
	go a.disp.Run()
	go a.flights.Run()
	go a.backupLoop()
	go a.wifi.Watch()

	srv := &http.Server{Addr: *addr, Handler: a.allowedSource(a.routes()), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Yet Another Pi Frame %s listening on %s (data %s)", version, *addr, *data)
	if cfg.Get().System.PasswordHash == "" && !onPi() {
		// no screen of its own (Docker, a server): the setup code goes to the log, readable only on this machine
		log.Printf("first run: open /admin and enter the setup code %s", a.setupCode())
	}
	if *httpsAddr != "" {
		tc, err := tlsConfig(*data)
		if err != nil {
			log.Fatalf("tls: %v", err)
		}
		ts := &http.Server{Addr: *httpsAddr, Handler: srv.Handler, TLSConfig: tc, ReadHeaderTimeout: 10 * time.Second}
		go func() { log.Fatal(ts.ListenAndServeTLS("", "")) }()
		log.Printf("HTTPS on %s", *httpsAddr)
	}
	if *open {
		port := (*addr)[strings.LastIndex(*addr, ":")+1:]
		go func() { time.Sleep(time.Second); openBrowser("http://localhost:" + port + "/") }()
	}
	log.Fatal(srv.ListenAndServe())
}

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	// pages name their files with a hash of the web files, so the browser keeps the parsed files and never asks again;
	// the settings pages get their theme before the first paint (no white flash)
	stamp := webStamp(static)
	link := regexp.MustCompile(`(/static/[\w.-]+\.(?:js|css))"`)
	page := func(name string) http.HandlerFunc {
		b, _ := fs.ReadFile(static, name)
		html := link.ReplaceAllString(string(b), `$1?v=`+stamp+`"`)
		return func(w http.ResponseWriter, r *http.Request) {
			out := html
			if name != "screen.html" {
				th := a.cfg.Get().ForScreen(a.auth.pairedScreen(r)).System.Theme
				if th != "light" && th != "dark" {
					th = "auto"
				}
				out = strings.Replace(out, "<html ", `<html data-theme="`+th+`" `, 1)
			}
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, out)
		}
	}
	files := http.StripPrefix("/static/", http.FileServerFS(static))
	m.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == stamp {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache") // embedded files have no mtime; always revalidate
		}
		files.ServeHTTP(w, r)
	})
	// IBM Plex, installed on the frame by the installer (fonts-ibm-plex), for phones and PCs too
	fonts := map[string]string{"sans.woff": "IBMPlexSans-Regular.woff", "sans-light.woff": "IBMPlexSans-Light.woff",
		"sans-medium.woff": "IBMPlexSans-Medium.woff", "mono.woff": "IBMPlexMono-Regular.woff"}
	m.HandleFunc("GET /fonts/{name}", func(w http.ResponseWriter, r *http.Request) {
		if n := r.PathValue("name"); n == "sharetechmono.ttf" { // bundled (SIL OFL), used by the radar's tactical theme
			w.Header().Set("Cache-Control", "public, max-age=2592000")
			w.Header().Set("Content-Type", "font/ttf")
			b, _ := fs.ReadFile(static, "fonts/"+n)
			w.Write(b)
			return
		}
		f, ok := fonts[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=2592000")
		w.Header().Set("Content-Type", "font/woff")
		http.ServeFile(w, r, filepath.Join("/usr/share/fonts-ibm-plex/woff", f))
	})
	m.HandleFunc("GET /screen", func(w http.ResponseWriter, r *http.Request) {
		if k := r.URL.Query().Get("key"); k != "" && !isLocal(r) { // a newly paired screen: keep the key in a cookie
			if !a.auth.screenToken(k) {
				time.Sleep(time.Second)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "frame_screen", Value: k, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 400 * 24 * 3600})
			http.Redirect(w, r, "/screen", http.StatusFound)
			return
		}
		if !isLocal(r) && !a.auth.isScreen(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		page("screen.html")(w, r)
	})
	m.HandleFunc("GET /admin", page("admin.html"))
	m.HandleFunc("GET /wifi", page("wifi.html"))
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if isLocal(r) {
			http.Redirect(w, r, "/screen", http.StatusFound)
		} else if a.wifi.HotspotActive() && hotspotNet.Contains(remoteAddr(r)) {
			http.Redirect(w, r, "/wifi", http.StatusFound)
		} else {
			http.Redirect(w, r, "/admin", http.StatusFound)
		}
	})

	req := a.auth.require
	// session
	m.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"logged": a.auth.loggedIn(r), "local": isLocal(r),
			"has_password": a.cfg.Get().System.PasswordHash != ""})
	})
	m.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Password string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
		if !a.auth.login(w, r, b.Password) {
			time.Sleep(time.Second)
			http.Error(w, "wrong_password", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "frame_session", Path: "/", MaxAge: -1})
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/password", req(a.setPassword))

	// live events + screen
	m.HandleFunc("GET /api/events", req(a.hub.Serve))
	m.HandleFunc("GET /api/screen/state", req(func(w http.ResponseWriter, r *http.Request) {
		ps := a.auth.pairedScreen(r)
		c := a.cfg.Get().ForScreen(ps)
		greet := false
		if isLocal(r) {
			a.greetMu.Lock()
			greet, a.greet = a.greet, false
			a.greetMu.Unlock()
		}
		wifi := a.wifi.Status()
		if !isLocal(r) { // the setup hotspot's password is for the frame's own screen only
			delete(wifi, "hotspot_pass")
			delete(wifi, "hotspot_qr")
		}
		mirror := ps != nil && !ps.Independent
		a.syncMu.Lock()
		cur := a.sync
		a.syncMu.Unlock()
		writeJSON(w, map[string]any{"config": c.Public(), "playlist": a.lib.Playlist(c), "greet": greet, "remote": !isLocal(r),
			"mirror": mirror, "independent": ps != nil && ps.Independent, "sync": cur, "version": version, "assets": assetsVersion(), "configured": c.System.PasswordHash != "", "display": a.screenDisplay(ps), "wifi": wifi})
	}))
	// the main screen says what it shows (photo, mode, paused); the copies follow
	m.HandleFunc("POST /api/screen/sync", localOnly(func(w http.ResponseWriter, r *http.Request) {
		var s struct {
			Photo  string `json:"photo"`
			Mode   string `json:"mode"`
			Paused bool   `json:"paused"`
			Dir    int    `json:"dir"`
			Pair   string `json:"pair"` // a second portrait photo beside the first
			N      int64  `json:"n"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&s) != nil {
			http.Error(w, "bad_request", 400)
			return
		}
		b, _ := json.Marshal(s)
		a.syncMu.Lock()
		a.sync = b
		a.syncMu.Unlock()
		a.hub.Broadcast("sync", s)
		w.WriteHeader(204)
	}))
	m.HandleFunc("POST /api/screen/show/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		a.hub.Broadcast("command", "show:"+r.PathValue("id"))
		w.WriteHeader(204)
	}))
	m.HandleFunc("POST /api/screen/{cmd}", req(func(w http.ResponseWriter, r *http.Request) {
		cmd := r.PathValue("cmd")
		switch cmd {
		case "next", "prev", "swipe-next", "swipe-prev", "pause", "play", "slideshow", "settings", "weather", "flight", "calendar", "radar", "flight-demo":
			a.hub.Broadcast("command", cmd)
		case "touch":
			a.disp.Touch()
		case "off", "on":
			a.disp.SetManualOff(cmd == "off")
		case "greeting":
			a.hub.Broadcast("greeting", map[string]string{"text": a.cfg.Get().Greeting})
		default:
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(204)
	}))

	// photos
	m.HandleFunc("GET /photo/{id}", req(a.servePhoto(false)))
	m.HandleFunc("GET /thumb/{id}", req(a.servePhoto(true)))
	m.HandleFunc("GET /api/photos", req(func(w http.ResponseWriter, r *http.Request) {
		total, free := diskUsage(a.data)
		writeJSON(w, map[string]any{"photos": a.lib.List(), "albums": a.lib.Albums(),
			"disk": map[string]uint64{"total": total, "free": free}})
	}))
	m.HandleFunc("POST /api/photos", req(a.upload))
	m.HandleFunc("DELETE /api/photos/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		a.result(w, a.lib.Delete(r.PathValue("id")))
	}))
	m.HandleFunc("POST /api/photos/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Hidden *bool   `json:"hidden"`
			Album  *string `json:"album"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
		if b.Album != nil && !validAlbum(*b.Album) {
			http.Error(w, "bad_album", 400)
			return
		}
		a.result(w, a.lib.Update(r.PathValue("id"), func(p *Photo) {
			if b.Hidden != nil {
				p.Hidden = *b.Hidden
			}
			if b.Album != nil {
				p.Album = *b.Album
			}
		}))
	}))
	m.HandleFunc("POST /api/albums/rename", req(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ From, To string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
		err := a.lib.RenameAlbum(b.From, b.To)
		if err == nil {
			a.cfg.Update(func(c *Config) {
				for i, x := range c.Slideshow.Albums {
					if x == b.From {
						c.Slideshow.Albums[i] = b.To
					}
				}
			})
		}
		a.result(w, err)
	}))

	// config
	m.HandleFunc("GET /api/config", req(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.cfg.Get().Public()) }))
	m.HandleFunc("POST /api/config", req(a.saveConfig))
	m.HandleFunc("GET /api/places", req(func(w http.ResponseWriter, r *http.Request) {
		p, err := searchPlaces(r.URL.Query().Get("q"), a.cfg.Get().System.Language)
		if err != nil {
			http.Error(w, "offline", 502)
			return
		}
		writeJSON(w, p)
	}))
	// a screen extra switched off: its endpoints answer 404 and start nothing
	feature := func(on func(Features) bool, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !on(a.cfg.Get().Features) {
				http.Error(w, "off", 404)
				return
			}
			h(w, r)
		}
	}
	radarOn := func(f Features) bool { return f.Radar }
	weatherOn := func(f Features) bool { return f.Weather }
	// all places (main first) for the weather page; one forecast each
	m.HandleFunc("GET /api/weather/forecast", req(feature(weatherOn, func(w http.ResponseWriter, r *http.Request) {
		c := a.cfg.Get().ForScreen(a.auth.pairedScreen(r))
		if c.Weather.Place == "" && c.Weather.Lat == 0 && c.Weather.Lon == 0 {
			http.Error(w, "no_place", 404)
			return
		}
		spots := append([]Spot{{c.Weather.Place, c.Weather.Lat, c.Weather.Lon}}, c.Weather.Extra[:min(len(c.Weather.Extra), 2)]...)
		out := make([]*Forecast, len(spots))
		var wg sync.WaitGroup
		for i, s := range spots {
			wg.Add(1)
			go func() { defer wg.Done(); out[i], _ = getForecast(s, c.Weather.Units) }()
		}
		wg.Wait()
		list := []*Forecast{}
		for _, f := range out {
			if f != nil {
				list = append(list, f)
			}
		}
		if len(list) == 0 {
			http.Error(w, "no_weather", 502)
			return
		}
		writeJSON(w, list)
	})))
	// an independent screen keeps its own night schedule: its state, from its settings (it wakes and sleeps itself)
	m.HandleFunc("GET /api/screen/display", req(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.screenDisplay(a.auth.pairedScreen(r)))
	}))
	m.HandleFunc("GET /api/sponsor", req(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.sponsor.Status()) }))
	m.HandleFunc("POST /api/sponsor/pair", req(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"code"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in) != nil {
			http.Error(w, "bad_config", 400)
			return
		}
		if err := a.sponsor.Add(in.Code); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.WriteHeader(204)
	}))
	m.HandleFunc("DELETE /api/sponsor/device/{id}", req(func(w http.ResponseWriter, r *http.Request) {
		if err := a.sponsor.Remove(r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.WriteHeader(204)
	}))
	m.HandleFunc("GET /api/flights", req(feature(func(f Features) bool { return f.Flights }, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.flights.Status()) })))
	m.HandleFunc("GET /api/radar/terrain", req(feature(radarOn, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.radar.terrain()) })))
	m.HandleFunc("GET /api/radar/info", req(feature(radarOn, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.radar.Info(r.URL.Query().Get("hex"), r.URL.Query().Get("cs")))
	})))
	m.HandleFunc("GET /api/radar/airport", req(feature(radarOn, func(w http.ResponseWriter, r *http.Request) {
		o, ok := a.radar.AirportInfo(r.URL.Query().Get("icao"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, o)
	})))
	m.HandleFunc("GET /api/radar/silhouette", req(feature(radarOn, a.radar.sil.serve)))
	m.HandleFunc("GET /api/radar", req(feature(radarOn, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.radar.Status()) })))
	m.HandleFunc("GET /tiles/{style}/{z}/{x}/{y}", req(a.tile))
	m.HandleFunc("GET /api/weather", req(feature(weatherOn, func(w http.ResponseWriter, r *http.Request) {
		wt, err := a.weather.Get(a.cfg.Get().ForScreen(a.auth.pairedScreen(r)))
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, wt)
	})))

	// wi-fi: logged in, or a phone on the setup hotspot
	wifiAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if a.wifi.HotspotActive() && hotspotNet.Contains(remoteAddr(r)) {
				h(w, r)
				return
			}
			req(h)(w, r)
		}
	}
	m.HandleFunc("GET /api/wifi", wifiAuth(func(w http.ResponseWriter, r *http.Request) {
		st := a.wifi.Status()
		if !isLocal(r) {
			delete(st, "hotspot_pass")
			delete(st, "hotspot_qr")
		}
		writeJSON(w, st)
	}))
	m.HandleFunc("GET /api/wifi/scan", wifiAuth(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.wifi.Scan()) }))
	m.HandleFunc("POST /api/wifi/connect", wifiAuth(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ SSID, Password string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
		if b.SSID == "" {
			http.Error(w, "pick_network", 400)
			return
		}
		a.wifi.Connect(b.SSID, b.Password)
		w.WriteHeader(202)
	}))
	m.HandleFunc("POST /api/wifi/stay-offline", localOnly(func(w http.ResponseWriter, r *http.Request) {
		a.wifi.StayOffline()
		w.WriteHeader(202)
	}))
	m.HandleFunc("POST /api/wifi/reconnect", localOnly(func(w http.ResponseWriter, r *http.Request) {
		a.wifi.Reconnect()
		w.WriteHeader(202)
	}))
	m.HandleFunc("POST /api/wifi/wps", wifiAuth(func(w http.ResponseWriter, r *http.Request) {
		if !wpsAvailable() {
			http.Error(w, "not_available", 404)
			return
		}
		a.wifi.WPS()
		w.WriteHeader(202)
	}))

	a.setupRoutes(m)
	a.accessRoutes(m)
	a.backupRoutes(m)
	m.HandleFunc("GET /api/screen/shot", req(a.screenShot))

	// system
	m.HandleFunc("GET /api/system", req(a.systemInfo))
	m.HandleFunc("POST /api/system/reset", req(a.factoryReset))
	m.HandleFunc("POST /api/system/{action}", req(func(w http.ResponseWriter, r *http.Request) {
		act := r.PathValue("action")
		if act != "reboot" && act != "poweroff" || !onPi() { // never the computer it merely runs on
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(202)
		go func() { time.Sleep(time.Second); exec.Command("systemctl", act).Run() }()
	}))
	m.HandleFunc("GET /api/qr", req(func(w http.ResponseWriter, r *http.Request) {
		png, err := qrcode.Encode(r.URL.Query().Get("text"), qrcode.Medium, 512)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	// the hotspot QR (contains the hotspot password): screen only
	m.HandleFunc("GET /api/wifi/qr", localOnly(func(w http.ResponseWriter, r *http.Request) {
		st := a.wifi.Status()
		s, _ := st["hotspot_qr"].(string)
		png, _ := qrcode.Encode(s, qrcode.Medium, 512)
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))

	// captive portal: during setup, any unknown host goes to the Wi-Fi page
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// (also http://10.42.0.1 itself: a phone on the hotspot only ever needs the Wi-Fi page)
		if a.wifi.HotspotActive() && hotspotNet.Contains(remoteAddr(r)) {
			// any other host (the probes), and the frame's own address bare, go to the Wi-Fi page;
			// the page's own files (fonts, scripts, api) load normally
			if h, _, err := net.SplitHostPort(r.Host); err == nil {
				r.Host = h
			}
			if r.Host != "10.42.0.1" || r.URL.Path == "/" {
				// phones' "is there internet?" probes (generate_204, hotspot-detect.html, ncsi.txt…)
				// get a redirect, which is what makes them open the sign-in page
				log.Printf("wifi: setup phone %s asked %s%s, sent to the Wi-Fi page", remoteAddr(r), r.Host, r.URL.Path)
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "http://10.42.0.1/wifi", http.StatusFound)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN") // only the screen may frame its own settings
		m.ServeHTTP(w, r)
	})
}

func (a *App) servePhoto(thumb bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if strings.ContainsAny(id, `/\.`) {
			http.NotFound(w, r)
			return
		}
		p := a.lib.path(id)
		if thumb {
			p = a.lib.thumb(id)
		}
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		http.ServeFile(w, r, p)
	}
}

func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<30)
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "bad_request", 400)
		return
	}
	album := map[string]string{"pt": "Fotografias", "ro": "Fotografii"}[a.cfg.Get().System.Language]
	if album == "" {
		album = "Photos"
	}
	added, errs := []string{}, []string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, "upload_interrupted", 400)
			return
		}
		if part.FormName() == "album" {
			b, _ := io.ReadAll(io.LimitReader(part, 100))
			album = strings.TrimSpace(string(b))
			continue
		}
		if part.FileName() == "" {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(part, 80<<20))
		if err == nil {
			var p *Photo
			if p, err = a.lib.Add(raw, filepath.Base(part.FileName()), album, "upload"); err == nil {
				added = append(added, p.ID)
			}
		}
		if err != nil {
			errs = append(errs, part.FileName()+": "+err.Error())
		}
	}
	a.hub.Broadcast("photos", nil)
	writeJSON(w, map[string]any{"added": added, "errors": errs})
}

func (a *App) saveConfig(w http.ResponseWriter, r *http.Request) {
	old := a.cfg.Get()
	nc := old
	// fresh slices so decoding doesn't alias the stored config
	nc.Slideshow.Albums, nc.Schedule.Brightness, nc.Schedule.NightDays, nc.Weather.Extra = nil, nil, nil, nil
	nc.Calendar.Events, nc.Flights.List = nil, nil
	nc.Sponsor.Devices, nc.Sponsor.Categories = nil, nil
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&nc); err != nil {
		http.Error(w, "bad_config", 400)
		return
	}
	a.result(w, a.applyConfig(nc))
}

// applyConfig stores nc, keeping the password and internal state.
func (a *App) applyConfig(nc Config) error {
	old := a.cfg.Get()
	nc.System.PasswordHash = old.System.PasswordHash
	nc.State, nc.Screens = old.State, old.Screens // screens change only through /api/screens
	nc.Installed = nil                            // not a setting: what setup.sh installed
	nc.Slideshow.IntervalSec = max(3, nc.Slideshow.IntervalSec)
	if nc.Slideshow.Albums == nil {
		nc.Slideshow.Albums = []string{}
	}
	if nc.Weather.Extra == nil {
		nc.Weather.Extra = []Spot{}
	}
	nc.Weather.Extra = nc.Weather.Extra[:min(len(nc.Weather.Extra), 2)]
	if nc.Schedule.Brightness == nil {
		nc.Schedule.Brightness = []BrightnessPoint{}
	}
	if nc.Schedule.NightDays == nil {
		nc.Schedule.NightDays = []int{}
	}
	if _, ok := defaultNames[nc.System.Language]; !ok {
		nc.System.Language = old.System.Language
	}
	nc.Name = strings.TrimSpace(nc.Name)
	if len(nc.Name) > 32 {
		return errors.New("bad_name")
	}
	nc.Weather.ExtraSize = min(max(nc.Weather.ExtraSize, 0.4), 2.5)
	nc.Slideshow.PairChance = min(max(nc.Slideshow.PairChance, 0), 100)
	if nc.Slideshow.Transition != "none" {
		nc.Slideshow.Transition = "fade"
	}
	for _, p := range []*string{&nc.Slideshow.SwipeUp, &nc.Slideshow.SwipeDown} {
		if *p != "weather" && *p != "calendar" && *p != "radar" {
			*p = "none"
		}
	}
	nc.Slideshow.Menu = cleanMenu(nc.Slideshow.Menu)
	nc.Sponsor = cleanSponsor(nc.Sponsor, old.Sponsor)
	nc.Radar.RadiusKm = min(max(nc.Radar.RadiusKm, 10), 250)
	nc.Radar.Place = strings.TrimSpace(nc.Radar.Place)
	if nc.Radar.Lat < -90 || nc.Radar.Lat > 90 || nc.Radar.Lon < -180 || nc.Radar.Lon > 180 {
		nc.Radar.Place, nc.Radar.Lat, nc.Radar.Lon = "", 0, 0
	}
	if !slices.Contains([]string{"phosphor", "amber", "atc", "tactical", "night"}, nc.Radar.Theme) {
		nc.Radar.Theme = "phosphor"
	}
	if nc.Radar.Units != "metric" {
		nc.Radar.Units = "aviation"
	}
	// the key is never sent back: empty with key_set keeps the stored one; key_set off removes it
	nc.Flights.APIKey = strings.TrimSpace(nc.Flights.APIKey)
	if nc.Flights.APIKey == "" && nc.Flights.KeySet {
		nc.Flights.APIKey = old.Flights.APIKey
	}
	if len(nc.Flights.APIKey) > 100 {
		return errors.New("bad_flight")
	}
	nc.Flights.KeySet = nc.Flights.APIKey != ""
	if err := cleanEvents(&nc); err != nil {
		return err
	}
	err := a.cfg.Update(func(c *Config) { *c = nc })
	if err == nil {
		a.hub.Broadcast("config", nc.Public())
		go a.disp.Tick()
		go a.flights.Poke()
		if !reflect.DeepEqual(nc.Sponsor, old.Sponsor) {
			go a.sponsor.Sync(nc.Sponsor)
		}
	}
	return err
}

func (a *App) setPassword(w http.ResponseWriter, r *http.Request) {
	var b struct{ Current, New string }
	json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
	hash := a.cfg.Get().System.PasswordHash
	// the touchscreen may reset it without the old one (physical access)
	if !isLocal(r) && hash != "" && !checkPassword(hash, b.Current) {
		http.Error(w, "wrong_current_password", 403)
		return
	}
	if len(b.New) < 8 {
		http.Error(w, "password_short", 400)
		return
	}
	a.cfg.Update(func(c *Config) { c.System.PasswordHash = hashPassword(b.New) })
	a.auth.logoutAll()
	w.WriteHeader(204)
}

func (a *App) systemInfo(w http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	info := map[string]any{"version": version, "hostname": host, "uptime": int(time.Since(a.started).Seconds()), "appliance": onPi()}
	if b, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		var t int
		fmt.Sscan(string(b), &t)
		info["temp_c"] = float64(t) / 1000
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		var up float64
		fmt.Sscan(string(b), &up)
		info["uptime"] = int(up)
	}
	var ips []string
	urls := []string{"http://" + host + ".local"}
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, ad := range addrs {
			if ipn, ok := ad.(*net.IPNet); ok && ipn.IP.To4() != nil {
				ips = append(ips, i.Name+" "+ipn.IP.String())
				if i.Name != "tailscale0" {
					urls = append(urls, "http://"+ipn.IP.String())
				}
			}
		}
	}
	info["ips"], info["urls"] = ips, urls
	total, free := diskUsage(a.data)
	info["disk"] = map[string]uint64{"total": total, "free": free}
	writeJSON(w, info)
}

func (a *App) result(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	a.hub.Broadcast("photos", nil)
	w.WriteHeader(204)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// ---- Server-Sent Events hub ----

type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func newHub() *Hub { return &Hub{subs: map[chan []byte]struct{}{}} }

func (h *Hub) Broadcast(event string, data any) {
	b, _ := json.Marshal(data)
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
	h.mu.Lock()
	for c := range h.subs {
		select {
		case c <- msg:
		default: // slow client; drop
		}
	}
	h.mu.Unlock()
}

func (h *Hub) Serve(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := make(chan []byte, 16)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.subs, c); h.mu.Unlock() }()
	fmt.Fprint(w, ": hi\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-c:
			w.Write(m)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// webStamp is a short hash of every web file: it changes whenever any of them does
func webStamp(static fs.FS) string {
	h := sha256.New()
	fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(static, p)
			io.WriteString(h, p)
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
}

// cleanMenu: known buttons only, each once, in the given order
func cleanMenu(in []string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, id := range in {
		if !seen[id] && slices.Contains(menuIDs, id) {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
