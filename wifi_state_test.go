package main

import (
	"testing"
	"time"
)

func TestDecideWifi(t *testing.T) {
	grace := offlineGrace
	cases := []struct {
		name string
		s    wifiSnap
		want wifiAct
	}{
		{"online", wifiSnap{online: true}, actOnline},
		{"offline, inside the grace: wait", wifiSnap{offlineFor: grace - time.Second}, actNone},
		{"offline past the grace: hotspot", wifiSnap{offlineFor: grace}, actStartHotspot},
		{"hotspot already up: nothing here", wifiSnap{hotspot: true, offlineFor: time.Hour}, actNone},
		{"busy: nothing", wifiSnap{busy: true, offlineFor: time.Hour}, actNone},
		{"staying offline on purpose: no hotspot even after hours", wifiSnap{stayOff: true, offlineFor: time.Hour}, actNone},
		{"staying offline and online anyway: still no action", wifiSnap{stayOff: true, online: true}, actNone},
	}
	for _, c := range cases {
		if got := decideWifi(c.s); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRetryDue(t *testing.T) {
	cases := []struct {
		since   time.Duration
		clients int
		want    bool
	}{
		{homeRetry, 0, true},
		{homeRetry - time.Second, 0, false},
		{homeRetry, 1, false}, // a phone is on the hotspot: leave it up
		{time.Hour, 2, false},
	}
	for _, c := range cases {
		if got := retryDue(c.since, c.clients); got != c.want {
			t.Errorf("retryDue(%v, %d) = %v, want %v", c.since, c.clients, got, c.want)
		}
	}
}
