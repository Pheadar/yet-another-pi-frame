package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseInstalled(t *testing.T) {
	all := Installed{true, true, true}
	for _, c := range []struct {
		in   string
		want Installed
	}{
		{"# comment\nFEATURES=\"remote youtube wifisetup\"\n", all},
		{"FEATURES=\"\"\n", Installed{}},
		{"FEATURES=\"youtube\"\n", Installed{YouTube: true}},
		{"FEATURES=\"wifisetup,remote\"\n", Installed{Remote: true, WiFiSetup: true}},
		{"FEATURES=\"radar bogus\"\n", Installed{}},
		{"garbage", all},
	} {
		if got := parseInstalled(c.in); got != c.want {
			t.Errorf("%q: got %+v, want %+v", c.in, got, c.want)
		}
	}
	if got := loadInstalled(filepath.Join(t.TempDir(), "none")); got != all {
		t.Errorf("no file: got %+v, want everything", got)
	}
}

func TestSetFeatures(t *testing.T) {
	f := Features{true, true, true}
	if err := setFeatures(&f, "radar=0, weather=0"); err != nil || f != (Features{Radar: false, Flights: true, Weather: false}) {
		t.Fatalf("got %+v, %v", f, err)
	}
	for _, bad := range []string{"radar", "radar=2", "music=1"} {
		if err := setFeatures(&f, bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

// frames set up before the choice keep every extra on
func TestOldConfigKeepsFeatures(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "config.json"), []byte(`{"system":{"language":"en"}}`), 0600)
	cs, err := loadConfig(d)
	if err != nil {
		t.Fatal(err)
	}
	if f := cs.Get().Features; f != (Features{true, true, true}) {
		t.Errorf("got %+v", f)
	}
	if cs.Get().Installed != nil || cs.Get().Public().Installed == nil {
		t.Error("installed must be in what the pages get only")
	}
}

func TestNoHotspotWhenNotInstalled(t *testing.T) {
	if a := decideWifi(wifiSnap{offlineFor: time.Hour, noHotspot: true}); a != actNone {
		t.Errorf("got %v, want no hotspot", a)
	}
	w := &WiFi{noHotspot: true}
	if w.startHotspot() == nil {
		t.Error("startHotspot must refuse")
	}
}
