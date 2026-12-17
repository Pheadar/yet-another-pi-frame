package main

import (
	"testing"
	"time"
)

// the radar's night theme follows the sun (or the night schedule), never the brightness
func TestDarkNow(t *testing.T) {
	c := *defaultConfig()
	c.Weather.Lat, c.Weather.Lon = 38.72, -9.14 // Lisbon
	c.Schedule.SunFollow = false
	noon := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	night := time.Date(2026, 6, 21, 23, 30, 0, 0, time.UTC)
	if darkNow(c, noon) {
		t.Error("dark at noon")
	}
	if !darkNow(c, night) {
		t.Error("not dark at 23:30")
	}
	c.Weather.Lat, c.Weather.Lon = 0, 0 // no place: the night schedule decides
	c.Schedule.NightEnabled, c.Schedule.NightOff, c.Schedule.NightOn, c.Schedule.NightDays = true, "23:00", "07:00", nil
	if darkNow(c, noon) || !darkNow(c, night) {
		t.Error("night schedule not followed")
	}
}
