package main

import (
	"testing"
	"time"
)

func TestSunLevel(t *testing.T) {
	lat, lon := 38.72, -9.14 // Lisbon
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	if e := sunElevation(at("2026-06-21T12:30:00Z"), lat, lon); e < 70 || e > 76 { // solar noon, summer: 90-38.9+23.4
		t.Errorf("summer noon elevation %.1f", e)
	}
	if e := sunElevation(at("2026-12-21T12:30:00Z"), lat, lon); e < 25 || e > 30 { // winter noon: 90-38.9-23.4
		t.Errorf("winter noon elevation %.1f", e)
	}
	if e := sunElevation(at("2026-12-21T00:30:00Z"), lat, lon); e > -60 {
		t.Errorf("midnight elevation %.1f", e)
	}
	if l := sunLevel(-30, 30, 90); l != 30 {
		t.Errorf("night %d", l)
	}
	if l := sunLevel(40, 30, 90); l != 90 {
		t.Errorf("day %d", l)
	}
	if l := sunLevel(7, 30, 90); l <= 30 || l >= 90 || l%5 != 0 {
		t.Errorf("dusk %d", l)
	}
	c := *defaultConfig()
	c.Weather.Lat, c.Weather.Lon = lat, lon
	c.Schedule.SunFollow, c.Schedule.SunMax, c.Schedule.SunMin = true, 80, 20
	if l := levelNow(c, at("2026-12-21T12:30:00Z")); l != 80 {
		t.Errorf("levelNow noon %d", l)
	}
	if l := levelNow(c, at("2026-12-21T22:00:00Z")); l != 20 {
		t.Errorf("levelNow night %d", l)
	}
}
