package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// iSponsorBlockTV (a separate program, installed by deploy/setup.sh) skips sponsors and ads on TVs that
// YouTube can be linked to. The frame only keeps its settings and starts or stops it; the TVs are linked
// here with the code YouTube shows on the TV ("Link with TV code").

const (
	sponsorBin  = "/opt/isponsorblocktv/bin/iSponsorBlockTV"
	sponsorUnit = "frame-sponsorblock.service"
	sponsorDir  = "/data/sponsorblock"
)

// sponsorCategories: the SponsorBlock segment types a TV can skip
var sponsorCategories = []string{"sponsor", "selfpromo", "intro", "outro", "music_offtopic", "interaction", "exclusive_access", "preview", "filler", "hook"}

type SponsorDevice struct {
	ScreenID string `json:"screen_id"`
	Name     string `json:"name"`
	Offset   int    `json:"offset"` // ms, for TVs that are late or early
}

type SponsorConf struct {
	Enabled    bool            `json:"enabled"`
	Devices    []SponsorDevice `json:"devices"`
	Categories []string        `json:"categories"`
	MuteAds    bool            `json:"mute_ads"`
	SkipAds    bool            `json:"skip_ads"`
	AutoPlay   bool            `json:"auto_play"`
}

func defaultSponsor() SponsorConf {
	return SponsorConf{Devices: []SponsorDevice{}, Categories: []string{"sponsor", "selfpromo", "interaction", "intro", "outro"},
		MuteAds: true, SkipAds: true, AutoPlay: true}
}

// cleanSponsor validates what the settings sent; devices only come and go through pairing (old), but their offset may change
func cleanSponsor(nc, old SponsorConf) SponsorConf {
	cats := []string{}
	for _, c := range nc.Categories {
		if slices.Contains(sponsorCategories, c) && !slices.Contains(cats, c) {
			cats = append(cats, c)
		}
	}
	nc.Categories = cats
	devs := make([]SponsorDevice, len(old.Devices))
	for i, d := range old.Devices {
		for _, n := range nc.Devices {
			if n.ScreenID == d.ScreenID {
				d.Offset = min(max(n.Offset, -5000), 5000)
			}
		}
		devs[i] = d
	}
	nc.Devices = devs
	return nc
}

var nonDigits = regexp.MustCompile(`[\s-]`)

// normalizeCode: "123 456 789 012" or "123-456-789-012" -> 12 digits, or an error code
func normalizeCode(s string) (string, error) {
	s = nonDigits.ReplaceAllString(s, "")
	if len(s) != 12 {
		return "", errors.New("badcode")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", errors.New("badcode")
		}
	}
	return s, nil
}

type Sponsor struct {
	cfg  *ConfigStore
	hub  *Hub
	base string                     // the YouTube address (replaced in tests)
	bin  string                     // iSponsorBlockTV program
	dir  string                     // its data folder
	run  func(args ...string) error // systemctl
	pi   func() bool
}

func newSponsor(cfg *ConfigStore, hub *Hub) *Sponsor {
	return &Sponsor{cfg: cfg, hub: hub, base: "https://www.youtube.com", bin: sponsorBin, dir: sponsorDir, pi: onPi,
		run: func(args ...string) error { return exec.Command("systemctl", args...).Run() }}
}

// Available: on the Pi, with iSponsorBlockTV installed; elsewhere everything here quietly does nothing
func (s *Sponsor) Available() bool {
	if !s.pi() {
		return false
	}
	_, err := os.Stat(s.bin)
	return err == nil
}

func (s *Sponsor) Running() bool {
	return s.Available() && s.run("is-active", "--quiet", sponsorUnit) == nil
}

func (s *Sponsor) Status() map[string]any {
	devs := s.cfg.Get().Sponsor.Devices
	if devs == nil {
		devs = []SponsorDevice{}
	}
	return map[string]any{"available": s.Available(), "running": s.Running(), "devices": devs}
}

// sponsorFile: iSponsorBlockTV's own settings file
func sponsorFile(c SponsorConf) []byte {
	devs := c.Devices
	if devs == nil {
		devs = []SponsorDevice{}
	}
	cats := c.Categories
	if cats == nil {
		cats = []string{}
	}
	b, _ := json.MarshalIndent(map[string]any{
		"devices": devs, "apikey": "", "skip_categories": cats, "channel_whitelist": []any{},
		"skip_count_tracking": true, "mute_ads": c.MuteAds, "skip_ads": c.SkipAds, "minimum_skip_length": 1,
		"auto_play": c.AutoPlay, "join_name": "Yet Another Pi Frame", "use_proxy": false,
	}, "", "  ")
	return b
}

// Sync writes the program's settings and starts, restarts or stops it to match
func (s *Sponsor) Sync(c SponsorConf) {
	if !s.Available() {
		return
	}
	if err := os.MkdirAll(s.dir, 0770); err == nil {
		p := filepath.Join(s.dir, "config.json")
		if writeDurable(p, sponsorFile(c), 0660) == nil {
			os.Chmod(p, 0660) // the service user shares the frame's group
		}
	}
	if c.Enabled && len(c.Devices) > 0 {
		s.run("restart", sponsorUnit)
	} else {
		s.run("stop", sponsorUnit)
	}
}

// Pair links a TV with the code from YouTube's "Link with TV code"
func (s *Sponsor) Pair(code string) (SponsorDevice, error) {
	code, err := normalizeCode(code)
	if err != nil {
		return SponsorDevice{}, err
	}
	cl := &http.Client{Timeout: 10 * time.Second}
	r, err := cl.PostForm(s.base+"/api/lounge/pairing/get_screen", url.Values{"pairing_code": {code}})
	if err != nil {
		return SponsorDevice{}, errors.New("nopair")
	}
	defer r.Body.Close()
	var out struct {
		Screen struct {
			ScreenID string `json:"screenId"`
			Name     string `json:"name"`
		} `json:"screen"`
	}
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&out) != nil || out.Screen.ScreenID == "" {
		return SponsorDevice{}, errors.New("nopair")
	}
	name := strings.TrimSpace(out.Screen.Name)
	if name == "" {
		name = "TV"
	}
	return SponsorDevice{ScreenID: out.Screen.ScreenID, Name: name[:min(len(name), 60)]}, nil
}

// Add pairs and stores a TV (the same TV twice is stored once)
func (s *Sponsor) Add(code string) error {
	d, err := s.Pair(code)
	if err != nil {
		return err
	}
	return s.change(func(c *SponsorConf) {
		for i, x := range c.Devices {
			if x.ScreenID == d.ScreenID {
				c.Devices[i].Name = d.Name
				return
			}
		}
		c.Devices = append(c.Devices, d)
	})
}

func (s *Sponsor) Remove(id string) error {
	return s.change(func(c *SponsorConf) {
		c.Devices = slices.DeleteFunc(slices.Clone(c.Devices), func(d SponsorDevice) bool { return d.ScreenID == id })
	})
}

func (s *Sponsor) change(fn func(c *SponsorConf)) error {
	var nc SponsorConf
	err := s.cfg.Update(func(c *Config) {
		c.Sponsor.Devices = slices.Clone(c.Sponsor.Devices)
		fn(&c.Sponsor)
		nc = c.Sponsor
	})
	if err == nil {
		s.hub.Broadcast("config", s.cfg.Get().Public())
		s.Sync(nc)
	}
	return err
}
