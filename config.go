package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Overlay struct {
	Enabled  bool    `json:"enabled"`
	Position string  `json:"position"` // top-left, top-right, bottom-left, bottom-right
	Size     float64 `json:"size"`     // scale factor, 1 = normal
	Opacity  float64 `json:"opacity"`  // 0..1
}

// the settings an independent screen has of its own (see ScreenLook)
type SlideshowConf struct {
	IntervalSec  int      `json:"interval_sec"`
	Transition   string   `json:"transition"` // fade or none
	TransitionMs int      `json:"transition_ms"`
	Order        string   `json:"order"` // shuffle, date, name
	Albums       []string `json:"albums"`
	Background   string   `json:"background"` // blur, black
	Fit          string   `json:"fit"`        // contain, cover
	ShowDate     bool     `json:"show_date"`
	DatePos      string   `json:"date_pos"`      // bottom, top
	PairPortrait bool     `json:"pair_portrait"` // two portrait photos side by side now and then (landscape screens)
	PairChance   int      `json:"pair_chance"`   // %, how often a portrait photo gets a partner
	SwipeUp      string   `json:"swipe_up"`      // page a swipe up opens: weather, calendar, radar or none
	SwipeDown    string   `json:"swipe_down"`
	Menu         []string `json:"menu"` // the home menu's buttons, in order (see menuIDs)
}

// menuIDs: the buttons the home menu can hold; the default leaves the radar out
var menuIDs = []string{"pause", "hide", "off", "settings", "weather", "calendar", "flight", "radar"}

// RadarConf: the radar page (live aircraft around the weather place)
type RadarConf struct {
	RadiusKm  int     `json:"radius_km"` // 10..250
	Units     string  `json:"units"`     // aviation (ft, kt), metric (m, km/h)
	Place     string  `json:"place"`     // its own place; empty (and no lat/lon) = the weather place
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Theme     string  `json:"theme"`      // phosphor, amber, atc, tactical, night
	NightAuto bool    `json:"night_auto"` // use the night theme at night (sun down at the weather place, or the night schedule)
}

type OverlaysConf struct {
	Color   string `json:"color"`    // white, black
	Style   string `json:"style"`    // shadow, outline, box, none
	Shift   bool   `json:"shift"`    // pixel shift against burn-in
	Swap    bool   `json:"swap"`     // mirror left/right now and then (burn-in)
	SwapMin int    `json:"swap_min"` // minutes, random interval lower bound
	SwapMax int    `json:"swap_max"` // minutes, upper bound
}

type ClockConf struct {
	Overlay
	ShowDate   bool   `json:"show_date"`
	Hour12     bool   `json:"hour12"`
	DateStyle  string `json:"date_style"` // long, short, numeric
	Weekday    bool   `json:"weekday"`
	Year       bool   `json:"year"`
	Capitalize bool   `json:"capitalize"`
	TimeZone   string `json:"timezone"` // IANA name; "" = the frame's own
}

// WeatherLook: how the weather overlay looks
type WeatherLook struct {
	Overlay
	MinMax    bool    `json:"minmax"`
	Rain      bool    `json:"rain"`
	Wind      bool    `json:"wind"`
	Icons     string  `json:"icons"` // color, white, black, none
	ShowText  bool    `json:"show_text"`
	ShowPlace bool    `json:"show_place"`
	ExtraSize float64 `json:"extra_size"` // the other places' size, relative to the main place
}

type WeatherConf struct {
	WeatherLook
	Place    string  `json:"place"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Units    string  `json:"units"`     // celsius, fahrenheit
	WindUnit string  `json:"wind_unit"` // ms, kmh, mph, kn
	Extra    []Spot  `json:"extra"`     // up to 2 more places, shown smaller
}

// CalEvent: an event added in the settings (birthdays, visits, holidays…)
type CalEvent struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Date   string `json:"date"`   // YYYY-MM-DD
	Time   string `json:"time"`   // HH:MM; "" = all day
	Yearly bool   `json:"yearly"` // comes back every year
}

// CalendarConf: the badge with the next events and how long until each
type CalendarConf struct {
	Overlay
	Count   int        `json:"count"`   // how many of the next events
	Days    int        `json:"days"`    // only events this many days ahead
	Flights bool       `json:"flights"` // flights in the badge too (always in the calendar page)
	Events  []CalEvent `json:"events"`
}

// Flight: a flight to follow on its day (a visit), e.g. TP1350 on 2026-12-20
type Flight struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Date   string `json:"date"` // the day it leaves, YYYY-MM-DD
	Note   string `json:"note"` // who is on it
}

type FlightsConf struct {
	AutoShow bool     `json:"auto_show"` // the map takes the screen while it flies
	List     []Flight `json:"list"`
	APIKey   string   `json:"api_key"` // optional AviationStack key: departure times and delays
	KeySet   bool     `json:"key_set"` // a key is stored (the settings never get it back)
}

type ScheduleConf struct {
	NightEnabled bool              `json:"night_enabled"`
	NightOff     string            `json:"night_off"`
	NightOn      string            `json:"night_on"`
	NightDays    []int             `json:"night_days"` // 0=Sunday; empty = every day
	TouchWakeMin int               `json:"touch_wake_min"`
	Brightness   []BrightnessPoint `json:"brightness"`
	Method       string            `json:"method"`     // auto, hardware, software
	SunFollow    bool              `json:"sun_follow"` // brightness follows the sun at the weather place (instead of Brightness)
	SunMax       int               `json:"sun_max"`    // % at full day
	SunMin       int               `json:"sun_min"`    // % at night
}

// ScreenLook: an independent screen's own settings (it picks its albums from the shared photos);
// Wi-Fi, access and the rest are the frame's
type ScreenLook struct {
	Slideshow SlideshowConf `json:"slideshow"`
	Overlays  OverlaysConf  `json:"overlays"`
	Clock     ClockConf     `json:"clock"`
	Weather   WeatherConf   `json:"weather"`
	Schedule  ScheduleConf  `json:"schedule"` // its own night and brightness (dimmed in the page)
	Language  string        `json:"language"`
	Theme     string        `json:"theme"`
}

func (c Config) Look() *ScreenLook {
	l := &ScreenLook{Slideshow: c.Slideshow, Overlays: c.Overlays, Clock: c.Clock, Weather: c.Weather, Schedule: c.Schedule,
		Language: c.System.Language, Theme: c.System.Theme}
	l.Slideshow.Albums = append([]string{}, c.Slideshow.Albums...)
	l.Weather.Extra = append([]Spot{}, c.Weather.Extra...)
	l.Schedule.NightDays = append([]int{}, c.Schedule.NightDays...)
	l.Schedule.Brightness = append([]BrightnessPoint{}, c.Schedule.Brightness...)
	return l
}

// ForScreen: the settings a paired screen shows. Copies show the frame's
// settings; an independent screen has its own look.
func (c Config) ForScreen(ps *PairedScreen) Config {
	if ps == nil {
		return c
	}
	if !ps.Independent {
		return c
	}
	if l := ps.Look; l != nil {
		c.Slideshow, c.Overlays, c.Clock, c.Weather, c.Schedule = l.Slideshow, l.Overlays, l.Clock, l.Weather, l.Schedule
		c.Slideshow.Albums = append([]string{}, l.Slideshow.Albums...)
		c.Weather.Extra = append([]Spot{}, l.Weather.Extra...)
		if _, ok := defaultNames[l.Language]; ok {
			c.System.Language = l.Language
		}
		if l.Theme != "" {
			c.System.Theme = l.Theme
		}
	}
	return c
}

type BrightnessPoint struct {
	Time  string `json:"time"`  // "HH:MM"
	Level int    `json:"level"` // 5..100
}

type Config struct {
	Slideshow SlideshowConf `json:"slideshow"`
	Overlays  OverlaysConf  `json:"overlays"`
	Clock     ClockConf     `json:"clock"`
	Weather   WeatherConf   `json:"weather"`
	Schedule  ScheduleConf  `json:"schedule"`
	Calendar  CalendarConf  `json:"calendar"`
	Flights   FlightsConf   `json:"flights"`
	Radar     RadarConf     `json:"radar"`
	Sponsor   SponsorConf   `json:"sponsor"` // skip sponsors on TVs linked to YouTube (iSponsorBlockTV)
	Features  Features      `json:"features"`
	Installed *Installed    `json:"installed,omitempty"` // only in what the pages get (Public), never stored
	System    struct {
		PasswordHash string `json:"password_hash"`
		Language     string `json:"language"` // en, pt, ro
		Theme        string `json:"theme"`    // auto, light, dark (settings pages; the screen is dark unless light)
	} `json:"system"`
	Name    string         `json:"name"`    // the frame's name (setup Wi-Fi); "" = "the frame" in the chosen language
	Screens []PairedScreen `json:"screens"` // other screens showing this frame (tablets, TVs…)
	Access  struct {
		LAN bool `json:"lan"` // settings reachable from the local network (Tailscale and the screen always)
	} `json:"access"`
	Greeting    string `json:"greeting"`      // shown after setup; "" = "Hello" in the chosen language
	GreetOnBoot bool   `json:"greet_on_boot"` // ...and every time the Pi starts (e.g. after a power cut)
	State       struct {
		Greeted bool   `json:"greeted"`
		Mode    string `json:"mode"` // slideshow, weather, games (future)
	} `json:"state"`
}

func defaultConfig() *Config {
	c := &Config{}
	s := &c.Slideshow
	s.IntervalSec, s.Transition, s.TransitionMs, s.Order = 20, "fade", 1500, "shuffle"
	s.Albums, s.Background, s.Fit, s.ShowDate, s.DatePos = []string{}, "blur", "contain", true, "bottom"
	s.PairPortrait, s.PairChance = true, 50
	s.SwipeUp, s.SwipeDown = "weather", "calendar"
	s.Menu = []string{"pause", "hide", "off", "settings", "weather", "calendar", "flight"}
	c.Radar.RadiusKm, c.Radar.Units, c.Radar.Theme, c.Radar.NightAuto = 50, "aviation", "phosphor", true
	c.Sponsor = defaultSponsor()
	c.Features = Features{Radar: true, Flights: true, Weather: true}
	c.Overlays.Color, c.Overlays.Style, c.Overlays.Shift = "white", "shadow", true
	c.Overlays.Swap, c.Overlays.SwapMin, c.Overlays.SwapMax = true, 30, 60
	c.Clock.Overlay = Overlay{true, "bottom-left", 1, 0.9}
	c.Clock.ShowDate, c.Clock.DateStyle, c.Clock.Weekday, c.Clock.Capitalize = true, "long", true, true
	c.Weather.Overlay = Overlay{true, "bottom-right", 1, 0.9}
	c.Weather.Units, c.Weather.MinMax, c.Weather.ExtraSize = "celsius", true, 0.8
	c.Weather.Rain, c.Weather.Icons, c.Weather.ShowText, c.Weather.ShowPlace = true, "color", true, true
	c.Weather.Wind, c.Weather.WindUnit = true, "ms"
	c.Weather.Extra = []Spot{}
	c.Calendar.Overlay = Overlay{true, "top-left", 1, 0.9}
	c.Calendar.Count, c.Calendar.Days, c.Calendar.Flights, c.Calendar.Events = 3, 30, true, []CalEvent{}
	c.Flights.AutoShow, c.Flights.List = true, []Flight{}
	sc := &c.Schedule
	sc.NightEnabled, sc.NightOff, sc.NightOn, sc.NightDays, sc.TouchWakeMin = true, "23:30", "07:30", []int{}, 5
	sc.Brightness = []BrightnessPoint{{"07:30", 70}, {"10:00", 100}, {"20:00", 60}}
	sc.Method, sc.SunMax, sc.SunMin = "auto", 100, 30
	c.System.Language, c.System.Theme, c.Access.LAN = "en", "auto", true
	c.GreetOnBoot = true
	c.State.Mode = "slideshow"
	return c
}

type ConfigStore struct {
	mu   sync.RWMutex
	path string
	c    *Config
}

func loadConfig(dir string) (*ConfigStore, error) {
	cs := &ConfigStore{path: filepath.Join(dir, "config.json"), c: defaultConfig()}
	b, err := os.ReadFile(cs.path)
	if err == nil {
		if err := json.Unmarshal(b, cs.c); err != nil {
			return nil, err
		}
		// set up before there were languages: those frames were Portuguese
		if !bytes.Contains(b, []byte(`"language"`)) {
			cs.c.System.Language = "pt"
		}
		if cs.c.State.Mode == "music" { // music mode was removed
			cs.c.State.Mode = "slideshow"
		}
		if cs.c.Slideshow.Transition != "none" { // the slow zoom (kenburns) was removed: it kept the Pi busy
			cs.c.Slideshow.Transition = "fade"
		}
		if len(cs.c.Weather.Extra) > 2 { // the limit was 3 before
			cs.c.Weather.Extra = cs.c.Weather.Extra[:2]
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return cs, nil
}

func (cs *ConfigStore) Get() Config {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return *cs.c
}

// Update applies fn under lock and persists atomically.
func (cs *ConfigStore) Update(fn func(c *Config)) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	fn(cs.c)
	b, _ := json.MarshalIndent(cs.c, "", "  ")
	return writeDurable(cs.path, b, 0600)
}

// writeDurable writes to a temp file, fsyncs it, renames it over the target
// and fsyncs the directory, so a power cut leaves either the old or the new
// file, never a broken one.
func writeDurable(path string, b []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

// localized defaults
var defaultNames = map[string]string{"en": "Yet Another Pi Frame", "pt": "Yet Another Pi Frame", "ro": "Yet Another Pi Frame"}

func (c Config) DisplayName() string {
	if c.Name != "" {
		return c.Name
	}
	if n, ok := defaultNames[c.System.Language]; ok {
		return n
	}
	return defaultNames["en"]
}

// Public returns the config without secrets.
// PairedScreen is another device allowed to show the screen page; it holds a
// secret link (only its hash is kept).
type PairedScreen struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Hash  string `json:"hash,omitempty"`
	Added string `json:"added"`
	// Independent: its own slideshow; otherwise (the default) it shows what the main screen shows
	Independent bool        `json:"independent"`
	Look        *ScreenLook `json:"look,omitempty"` // an independent screen's own photos and overlays
}

func (c Config) Public() Config {
	c.System.PasswordHash = ""
	c.Flights.KeySet, c.Flights.APIKey = c.Flights.APIKey != "", ""
	ps := make([]PairedScreen, len(c.Screens))
	for i, s := range c.Screens {
		s.Hash = ""
		ps[i] = s
	}
	c.Screens = ps
	in := installed
	c.Installed = &in
	return c
}
