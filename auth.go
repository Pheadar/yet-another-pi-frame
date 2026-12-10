package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// ---- network filter: the screen and Tailscale always; the local network if allowed ----

var (
	tailscaleNet4 = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleNet6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
	lanNets       = func() []netip.Prefix {
		var p []netip.Prefix
		for _, s := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "fe80::/10", "fc00::/7"} {
			p = append(p, netip.MustParsePrefix(s))
		}
		return p
	}()
)

func remoteAddr(r *http.Request) netip.Addr {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	a, _ := netip.ParseAddr(host)
	return a.Unmap()
}

func isLocal(r *http.Request) bool { return remoteAddr(r).IsLoopback() }

func (a *App) sourceAllowed(ip netip.Addr) bool {
	if ip.IsLoopback() || tailscaleNet4.Contains(ip) || tailscaleNet6.Contains(ip) {
		return true
	}
	if hotspotNet.Contains(ip) && a.wifi.HotspotActive() {
		return true // a phone setting up Wi-Fi
	}
	if !a.cfg.Get().Access.LAN {
		return false
	}
	for _, p := range lanNets {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func (a *App) allowedSource(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.sourceAllowed(remoteAddr(r)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---- password hashing (argon2id) ----

func hashPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	h := argon2.IDKey([]byte(pw), salt, 2, 64*1024, 2, 32)
	return fmt.Sprintf("argon2id$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(h))
}

func checkPassword(stored, pw string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[1])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, 2, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ---- sessions + login rate limit ----

type Auth struct {
	mu       sync.Mutex
	sessions map[string]time.Time
	fails    map[netip.Addr][]time.Time
	cfg      *ConfigStore
}

const sessionTTL = 30 * 24 * time.Hour

func newAuth(cfg *ConfigStore) *Auth {
	return &Auth{sessions: map[string]time.Time{}, fails: map[netip.Addr][]time.Time{}, cfg: cfg}
}

func (a *Auth) loggedIn(r *http.Request) bool {
	if isLocal(r) {
		return true // the touchscreen itself
	}
	c, err := r.Cookie("frame_session")
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[c.Value]
	if !ok || time.Now().After(exp) {
		delete(a.sessions, c.Value)
		return false
	}
	return true
}

// ---- paired screens: a secret link, then a cookie; only what the screen page needs ----

func tokenHash(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }

func (a *Auth) screenToken(t string) bool { return a.screenByToken(t) != nil }

// screenByToken: the paired screen this secret belongs to, or nil
func (a *Auth) screenByToken(t string) *PairedScreen {
	if len(t) < 32 {
		return nil
	}
	h := tokenHash(t)
	for _, s := range a.cfg.Get().Screens {
		if subtle.ConstantTimeCompare([]byte(h), []byte(s.Hash)) == 1 {
			return &s
		}
	}
	return nil
}

// pairedScreen: the paired screen making this request, or nil
func (a *Auth) pairedScreen(r *http.Request) *PairedScreen {
	c, err := r.Cookie("frame_screen")
	if err != nil {
		return nil
	}
	return a.screenByToken(c.Value)
}

func (a *Auth) isScreen(r *http.Request) bool { return a.pairedScreen(r) != nil }

func screenMay(r *http.Request) bool {
	p := r.URL.Path
	if r.Method == http.MethodGet {
		switch p {
		case "/api/screen/state", "/api/screen/display", "/api/events", "/api/weather", "/api/weather/forecast":
			return true
		}
		return strings.HasPrefix(p, "/photo/") || strings.HasPrefix(p, "/thumb/")
	}
	return r.Method == http.MethodPost && strings.HasPrefix(p, "/api/screen/") && p != "/api/screen/greeting"
}

// anyAddr counts failures from all addresses together (IPv6 addresses are cheap to rotate)
var anyAddr = netip.Addr{}

// screenAllowed: a paired screen asking for something a screen needs (photos and overlays).
// Copies control the main screen; an independent one only reads.
func (a *Auth) screenAllowed(r *http.Request) bool {
	if !screenMay(r) {
		return false
	}
	ps := a.pairedScreen(r)
	return ps != nil && !(ps.Independent && r.Method != http.MethodGet)
}

func (a *Auth) blocked(ip netip.Addr) bool { return a.blockedAfter(ip, 5) }

func (a *Auth) blockedAfter(ip netip.Addr, n int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	var recent []time.Time
	for _, t := range a.fails[ip] {
		if time.Since(t) < 15*time.Minute {
			recent = append(recent, t)
		}
	}
	a.fails[ip] = recent
	return len(recent) >= n
}

// verify checks the password; failures count toward the same lockout as logins.
func (a *Auth) verify(r *http.Request, pw string) bool {
	ip := remoteAddr(r)
	if a.blocked(ip) || a.blockedAfter(anyAddr, 30) {
		return false
	}
	hash := a.cfg.Get().System.PasswordHash
	if hash == "" || !checkPassword(hash, pw) {
		a.fail(ip)
		return false
	}
	return true
}

func (a *Auth) fail(ip netip.Addr) {
	a.mu.Lock()
	a.fails[ip] = append(a.fails[ip], time.Now())
	if ip != anyAddr {
		a.fails[anyAddr] = append(a.fails[anyAddr], time.Now())
	}
	a.mu.Unlock()
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request, pw string) bool {
	if !a.verify(r, pw) {
		return false
	}
	a.newSession(w)
	return true
}

func (a *Auth) newSession(w http.ResponseWriter) {
	b := make([]byte, 32)
	rand.Read(b)
	tok := base64.RawURLEncoding.EncodeToString(b)
	a.mu.Lock()
	a.sessions[tok] = time.Now().Add(sessionTTL)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "frame_session", Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds())})
}

func (a *Auth) logoutAll() {
	a.mu.Lock()
	a.sessions = map[string]time.Time{}
	a.mu.Unlock()
}

// require wraps API handlers: must be logged in; mutating requests need the
// custom header (forces a CORS preflight, so other sites can't forge requests).
func (a *Auth) require(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get("X-Frame") != "1" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		if !a.loggedIn(r) && !a.screenAllowed(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

// localOnly: endpoints only the touchscreen (loopback) may use.
func localOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
