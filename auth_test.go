package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestPasswordHash(t *testing.T) {
	h := hashPassword("correct horse")
	if !checkPassword(h, "correct horse") {
		t.Fatal("right password rejected")
	}
	if checkPassword(h, "correct hors") || checkPassword("", "x") || checkPassword("argon2id$!!$!!", "x") {
		t.Fatal("wrong password or bad hash accepted")
	}
	if hashPassword("same") == hashPassword("same") {
		t.Fatal("salt not random")
	}
}

func TestLockout(t *testing.T) {
	a := newAuth(nil)
	ip := netip.MustParseAddr("192.168.1.20")
	for i := 0; i < 4; i++ {
		a.fail(ip)
	}
	if a.blocked(ip) {
		t.Fatal("blocked after 4 failures")
	}
	a.fail(ip)
	if !a.blocked(ip) {
		t.Fatal("not blocked after 5 failures")
	}
	if a.blocked(netip.MustParseAddr("192.168.1.21")) {
		t.Fatal("another address blocked too")
	}
	// rotating addresses still hits the shared limit
	for i := 0; i < 30; i++ {
		a.fail(netip.AddrFrom16([16]byte{0xfd, 15: byte(i)}))
	}
	if !a.blockedAfter(anyAddr, 30) {
		t.Fatal("no limit across addresses")
	}
}

func TestScreenMay(t *testing.T) {
	cases := []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/api/screen/state", true},
		{"GET", "/photo/abc", true},
		{"GET", "/api/events", true},
		{"POST", "/api/screen/next", true},
		{"POST", "/api/screen/greeting", false}, // shows the greeting on the main screen
		{"GET", "/api/config", false},
		{"POST", "/api/config", false},
		{"GET", "/api/wifi", false},
		{"POST", "/api/password", false},
		{"POST", "/api/system/reboot", false},
		{"DELETE", "/api/photos/abc", false},
		{"GET", "/api/backup", false},
	}
	for _, c := range cases {
		if got := screenMay(httptest.NewRequest(c.method, c.path, nil)); got != c.ok {
			t.Errorf("%s %s: got %v, want %v", c.method, c.path, got, c.ok)
		}
	}
}

func TestLocalOnly(t *testing.T) {
	h := localOnly(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for addr, want := range map[string]int{"127.0.0.1:5000": 204, "[::1]:5000": 204, "192.168.1.5:5000": 403, "100.100.1.1:5000": 403} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != want {
			t.Errorf("%s: got %d, want %d", addr, w.Code, want)
		}
	}
}
