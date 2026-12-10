package main

import (
	"encoding/json"
	"testing"
)

// the settings file keeps its shape: weather overlay fields sit directly under "weather"
func TestConfigJSONShape(t *testing.T) {
	b, _ := json.Marshal(defaultConfig())
	var m map[string]map[string]any
	json.Unmarshal(b, &m)
	for _, k := range []string{"enabled", "position", "minmax", "icons", "extra_size", "place", "units", "extra"} {
		if _, ok := m["weather"][k]; !ok {
			t.Errorf("weather.%s missing", k)
		}
	}
	c := defaultConfig()
	if err := json.Unmarshal([]byte(`{"weather":{"minmax":false,"position":"top-left","place":"X"}}`), c); err != nil {
		t.Fatal(err)
	}
	if c.Weather.MinMax || c.Weather.Position != "top-left" || c.Weather.Place != "X" {
		t.Fatalf("weather not read back: %+v", c.Weather)
	}
}

func TestForScreen(t *testing.T) {
	c := *defaultConfig()
	c.Slideshow.Albums = []string{"Family"}
	c.Weather.Place = "Lisbon"

	copyScreen := &PairedScreen{ID: "a"}
	if got := c.ForScreen(copyScreen); got.Weather.Place != "Lisbon" {
		t.Fatal("a copy shows the frame's photos and overlays, as they are")
	}

	look := c.Look()
	look.Slideshow.Albums = []string{"Holidays"}
	look.Clock.Position = "top-right"
	look.Weather.Position = "top-left"
	ind := &PairedScreen{ID: "b", Independent: true, Look: look}
	got := c.ForScreen(ind)
	if got.Slideshow.Albums[0] != "Holidays" || got.Clock.Position != "top-right" || got.Weather.Position != "top-left" {
		t.Fatal("own photos and overlays not applied")
	}
	look.Weather.Place, look.Schedule.NightOff, look.Language = "Bucharest", "21:00", "ro"
	got = c.ForScreen(ind)
	if got.Weather.Place != "Bucharest" || got.Schedule.NightOff != "21:00" || got.System.Language != "ro" {
		t.Fatal("own place, night and language not applied")
	}
	if got.Name != c.Name || got.Access.LAN != c.Access.LAN {
		t.Fatal("the rest must stay the frame's")
	}
	if c.Slideshow.Albums[0] != "Family" {
		t.Fatal("the frame's own settings changed")
	}
}
