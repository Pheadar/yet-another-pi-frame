package main

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

// Installed: the optional parts setup.sh put on this machine (see deploy/setup.sh and frame-features).
// They need packages or services, so they are chosen at install time, not in the settings.
type Installed struct {
	Remote    bool `json:"remote"`    // Tailscale remote access
	YouTube   bool `json:"youtube"`   // iSponsorBlockTV
	WiFiSetup bool `json:"wifisetup"` // the setup hotspot when no network answers
}

// Features: the screen extras that need nothing installed; switched in the settings.
// Off: hidden everywhere and no background work.
type Features struct {
	Radar   bool `json:"radar"`
	Flights bool `json:"flights"`
	Weather bool `json:"weather"`
}

var featuresFile = "/etc/frame/features"

// installed: read once at start (frame-features restarts the frame after a change)
var installed = loadInstalled(featuresFile)

var featuresLine = regexp.MustCompile(`(?m)^FEATURES="([a-z ,]*)"\s*$`)

// loadInstalled: no file (other systems, frames set up before there was a choice) = everything
func loadInstalled(path string) Installed {
	b, err := os.ReadFile(path)
	if err != nil {
		return Installed{true, true, true}
	}
	return parseInstalled(string(b))
}

func parseInstalled(s string) Installed {
	var in Installed
	m := featuresLine.FindStringSubmatch(s)
	if m == nil {
		return Installed{true, true, true} // unreadable: rather show too much than hide what is there
	}
	for _, w := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ' ' || r == ',' }) {
		switch w {
		case "remote":
			in.Remote = true
		case "youtube":
			in.YouTube = true
		case "wifisetup":
			in.WiFiSetup = true
		}
	}
	return in
}

// setFeatures: "radar=0,flights=1" from the installer (-set-features)
func setFeatures(f *Features, spec string) error {
	for _, kv := range strings.Split(spec, ",") {
		if kv = strings.TrimSpace(kv); kv == "" {
			continue
		}
		k, v, ok := strings.Cut(kv, "=")
		if !ok || (v != "0" && v != "1") {
			return errors.New("bad feature: " + kv)
		}
		on := v == "1"
		switch k {
		case "radar":
			f.Radar = on
		case "flights":
			f.Flights = on
		case "weather":
			f.Weather = on
		default:
			return errors.New("unknown feature: " + k)
		}
	}
	return nil
}
