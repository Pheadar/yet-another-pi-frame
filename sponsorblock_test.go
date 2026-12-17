package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNormalizeCode(t *testing.T) {
	for in, want := range map[string]string{"123 456 789 012": "123456789012", "123-456-789-012": "123456789012", " 123456789012 ": "123456789012"} {
		if got, err := normalizeCode(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "12345678901", "1234567890123", "12345678901a", "abcdefghijkl"} {
		if _, err := normalizeCode(in); err == nil || err.Error() != "badcode" {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestCleanSponsor(t *testing.T) {
	old := SponsorConf{Devices: []SponsorDevice{{ScreenID: "a", Name: "TV", Offset: 0}}}
	nc := cleanSponsor(SponsorConf{Categories: []string{"sponsor", "bogus", "sponsor", "hook"},
		Devices: []SponsorDevice{{ScreenID: "a", Offset: 99999}, {ScreenID: "new", Name: "x"}}}, old)
	if !slices.Equal(nc.Categories, []string{"sponsor", "hook"}) {
		t.Errorf("categories %v", nc.Categories)
	}
	if len(nc.Devices) != 1 || nc.Devices[0].ScreenID != "a" || nc.Devices[0].Name != "TV" || nc.Devices[0].Offset != 5000 {
		t.Errorf("devices %+v", nc.Devices)
	}
}

func TestSponsorFile(t *testing.T) {
	c := defaultSponsor()
	c.Devices = []SponsorDevice{{ScreenID: "abc", Name: "Living room", Offset: 100}}
	var m map[string]any
	if err := json.Unmarshal(sponsorFile(c), &m); err != nil {
		t.Fatal(err)
	}
	d := m["devices"].([]any)[0].(map[string]any)
	if d["screen_id"] != "abc" || d["name"] != "Living room" || d["offset"] != float64(100) {
		t.Errorf("device %v", d)
	}
	if m["skip_count_tracking"] != true || m["minimum_skip_length"] != float64(1) || m["apikey"] != "" || m["use_proxy"] != false ||
		m["join_name"] != "Yet Another Pi Frame" || len(m["skip_categories"].([]any)) != 5 || m["mute_ads"] != true {
		t.Errorf("file %v", m)
	}
}

func TestSponsorPairAndSync(t *testing.T) {
	var code string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		code = r.PostForm.Get("pairing_code")
		if code == "000000000000" {
			http.Error(w, "no", 404)
			return
		}
		w.Write([]byte(`{"screen":{"screenId":"scr1","name":"Living room TV"}}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	os.WriteFile(bin, nil, 0755)
	cs := &ConfigStore{path: filepath.Join(dir, "config.json"), c: defaultConfig()}
	var calls [][]string
	s := &Sponsor{cfg: cs, hub: newHub(), base: srv.URL, bin: bin, dir: filepath.Join(dir, "sb"), pi: func() bool { return true },
		run: func(a ...string) error { calls = append(calls, a); return nil }}
	if _, err := s.Pair("12345"); err == nil || err.Error() != "badcode" {
		t.Errorf("short code: %v", err)
	}
	if _, err := s.Pair("000-000-000-000"); err == nil || err.Error() != "nopair" {
		t.Errorf("refused: %v", err)
	}
	d, err := s.Pair("123 456 789 012")
	if err != nil || d.ScreenID != "scr1" || d.Name != "Living room TV" || code != "123456789012" {
		t.Fatalf("%+v %v %q", d, err, code)
	}
	if err := s.Add("123456789012"); err != nil {
		t.Fatal(err)
	}
	s.Add("123456789012") // the same TV again
	if n := len(cs.Get().Sponsor.Devices); n != 1 {
		t.Fatalf("%d devices", n)
	}
	c := cs.Get().Sponsor
	s.Sync(c) // disabled: stops
	if got := calls[len(calls)-1]; got[0] != "stop" {
		t.Errorf("disabled: %v", got)
	}
	c.Enabled = true
	s.Sync(c)
	if got := calls[len(calls)-1]; got[0] != "restart" {
		t.Errorf("enabled: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "sb", "config.json")); err != nil {
		t.Error(err)
	}
	s.Remove("scr1")
	if len(cs.Get().Sponsor.Devices) != 0 {
		t.Error("not removed")
	}
	s.pi = func() bool { return false } // off the Pi: nothing happens
	n := len(calls)
	s.Sync(c)
	if len(calls) != n || s.Available() {
		t.Error("acted off the Pi")
	}
}
