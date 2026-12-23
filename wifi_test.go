package main

import "testing"

func TestOnlineFrom(t *testing.T) {
	cases := []struct {
		name, out string
		want      bool
	}{
		{"wifi connected", "wlan0:wifi:connected:Home\np2p-dev-wlan0:wifi-p2p:disconnected:--\nlo:loopback:unmanaged:--", true},
		{"connected externally", "wlan0:wifi:connected (externally):Home", true},
		{"connected site only", "eth0:ethernet:connected (site only):Wired", true},
		{"only the hotspot", "wlan0:wifi:connected:frame-hotspot", false},
		{"disconnected", "wlan0:wifi:disconnected:--\neth0:ethernet:unavailable:--", false},
		{"unmanaged wifi", "wlan0:wifi:unmanaged:--", false},
		{"escaped colon in name", "wlan0:wifi:connected:My\\:Net", true},
		{"empty", "", false},
		{"short lines ignored", "wlan0:wifi", false},
	}
	for _, c := range cases {
		if got := onlineFrom(c.out); got != c.want {
			t.Errorf("%s: onlineFrom = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTrimNewlinesKeepsSpaces(t *testing.T) {
	if got := trimNewlines(" Home \r\n"); got != " Home " {
		t.Errorf("trimNewlines = %q", got)
	}
}
