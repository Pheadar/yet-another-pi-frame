package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Display handles night schedule and brightness.
// Screen power: wlopm (Wayland output power, via the cage compositor).
// Brightness: DDC/CI via ddcutil when the monitor supports it, else the
// screen page dims itself (software).
type Display struct {
	mu        sync.Mutex
	cfg       *ConfigStore
	hub       *Hub
	on        bool
	level     int
	soft      int // software brightness the screen applies (100 = none)
	ddc       bool
	ddcTried  bool
	wakeUntil time.Time
	manualOff bool
}

func newDisplay(cfg *ConfigStore, hub *Hub) *Display {
	return &Display{cfg: cfg, hub: hub, on: true, level: -1, soft: 100} // level -1: the first tick sets the monitor's brightness
}

func parseHM(s string) int {
	var h, m int
	fmt.Sscanf(s, "%d:%d", &h, &m)
	return h*60 + m
}

// nightNow: true if the screen should be off at time t.
func nightNow(c Config, t time.Time) bool {
	s := c.Schedule
	if !s.NightEnabled {
		return false
	}
	off, on, now := parseHM(s.NightOff), parseHM(s.NightOn), t.Hour()*60+t.Minute()
	in := false
	day := t
	if off < on {
		in = now >= off && now < on
	} else {
		in = now >= off || now < on
		if now < on {
			day = t.AddDate(0, 0, -1) // night started yesterday
		}
	}
	if !in || len(s.NightDays) == 0 {
		return in
	}
	for _, d := range s.NightDays {
		if d == int(day.Weekday()) {
			return true
		}
	}
	return false
}

// levelNow: brightness from the last schedule point at or before t.
func levelNow(c Config, t time.Time) int {
	if s := c.Schedule; s.SunFollow && (c.Weather.Lat != 0 || c.Weather.Lon != 0) {
		return sunLevel(sunElevation(t, c.Weather.Lat, c.Weather.Lon), s.SunMin, s.SunMax)
	}
	pts := c.Schedule.Brightness
	if len(pts) == 0 {
		return 100
	}
	now := t.Hour()*60 + t.Minute()
	best, bestT := -1, -1
	latest, latestT := 100, -1
	for _, p := range pts {
		m := parseHM(p.Time)
		if m <= now && m > bestT {
			best, bestT = p.Level, m
		}
		if m > latestT {
			latest, latestT = p.Level, m
		}
	}
	if best < 0 {
		best = latest // before first point: carry over from yesterday's last
	}
	return max(5, min(100, best))
}

func (d *Display) Touch() {
	d.mu.Lock()
	c := d.cfg.Get()
	if !d.on && c.Schedule.TouchWakeMin > 0 {
		d.wakeUntil = time.Now().Add(time.Duration(c.Schedule.TouchWakeMin) * time.Minute)
	}
	d.mu.Unlock()
	d.Tick()
}

func (d *Display) SetManualOff(off bool) {
	d.mu.Lock()
	d.manualOff = off
	d.wakeUntil = time.Time{}
	d.mu.Unlock()
	d.Tick()
}

func (d *Display) Tick() {
	c := d.cfg.Get()
	now := time.Now()
	d.mu.Lock()
	wantOn := !(nightNow(c, now) || d.manualOff) || now.Before(d.wakeUntil)
	level := levelNow(c, now)
	if !d.ddcTried && c.Schedule.Method != "software" {
		d.ddcTried = true
		d.ddc = exec.Command("ddcutil", "getvcp", "10").Run() == nil
		log.Printf("display: DDC/CI brightness available=%v", d.ddc)
	}
	useHW := d.ddc && c.Schedule.Method != "software"
	changed := wantOn != d.on || level != d.level
	if wantOn != d.on {
		setPower(wantOn)
	}
	if useHW && level != d.level {
		go exec.Command("ddcutil", "--noverify", "setvcp", "10", strconv.Itoa(level)).Run()
	}
	if level != d.level {
		log.Printf("display: brightness %d%% (%s)", level, map[bool]string{true: "DDC/CI", false: "software"}[useHW])
	}
	d.on, d.level = wantOn, level
	d.soft = 100
	if !useHW {
		d.soft = level
	}
	d.mu.Unlock()
	if changed {
		d.hub.Broadcast("display", d.State())
	}
}

func (d *Display) State() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return map[string]any{"on": d.on, "level": d.level, "soft": d.soft, "hardware": d.ddc}
}

// screenDisplay: what a screen shows for the display. An independent screen follows its own
// schedule (software only: it dims and blanks itself); the others follow the frame's screen.
func (a *App) screenDisplay(ps *PairedScreen) map[string]any {
	if ps == nil || !ps.Independent {
		return a.disp.State()
	}
	c, now := a.cfg.Get().ForScreen(ps), time.Now()
	l := levelNow(c, now)
	return map[string]any{"on": !nightNow(c, now), "level": l, "soft": l, "hardware": false, "own": true}
}

func wlCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY="+envOr("FRAME_WAYLAND_DISPLAY", "wayland-0"))
	return cmd
}

// setPower uses wlr-output-power-management (wlopm) when the compositor has
// it; cage does not, so it falls back to disabling the outputs (wlr-randr).
// Measured on the Acer PM161Q T: with no HDMI signal it goes to standby by itself (backlight off) while
// its touchscreen keeps working and its EDID stays readable: the lowest-power off that still wakes by touch.
// Its DDC/CI power mode (VCP D6) turns it off harder: touch drops off USB and on waking it reports no EDID
// (the Pi falls back to 1024x768, stretched), so the frame never uses it.
func setPower(on bool) {
	arg := "--off"
	if on {
		arg = "--on"
	}
	out, err := wlCmd("wlopm", arg, "*").CombinedOutput()
	if err == nil {
		return
	}
	list, lerr := wlCmd("wlr-randr").Output()
	if lerr != nil {
		log.Printf("display: wlopm %s: %v %s; wlr-randr: %v", arg, err, strings.TrimSpace(string(out)), lerr)
		return
	}
	for name := range outputModes(string(list)) {
		if !on {
			rememberMode(name)
		}
		if o, err := wlCmd("wlr-randr", "--output", name, arg).CombinedOutput(); err != nil {
			log.Printf("display: wlr-randr %s %s: %v %s", name, arg, err, strings.TrimSpace(string(o)))
		}
	}
	if on {
		time.Sleep(2 * time.Second)
		fixModes()
	}
}

// goodMode: each output's mode while the monitor described itself (EDID), e.g. "1920x1080@60"
var goodMode sync.Map

// outputModes: wlr-randr's outputs and their current mode ("1920x1080@60", "" if off)
func outputModes(list string) map[string]string {
	out, name := map[string]string{}, ""
	for _, line := range strings.Split(list, "\n") {
		if line == "" {
			continue
		}
		if line[0] != ' ' {
			name = strings.Fields(line)[0]
			out[name] = ""
			continue
		}
		if f := strings.Fields(line); name != "" && strings.Contains(line, "current") && len(f) >= 4 && f[1] == "px," {
			hz, _ := strconv.ParseFloat(f[2], 64)
			out[name] = fmt.Sprintf("%s@%d", f[0], int(hz+0.5))
		}
	}
	return out
}

// rememberMode keeps an output's current mode if the kernel has the monitor's EDID (so the mode is the real one)
func rememberMode(name string) {
	if !hasEDID(name) {
		return
	}
	list, err := wlCmd("wlr-randr").Output()
	if err != nil {
		return
	}
	if m := outputModes(string(list))[name]; m != "" {
		goodMode.Store(name, m)
	}
}

func hasEDID(name string) bool {
	paths, _ := filepath.Glob("/sys/class/drm/card*-" + name + "/edid")
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil && len(b) >= 128 {
			return true
		}
	}
	return false
}

// fixModes: a monitor that woke without telling its EDID gets a fallback mode (stretched picture);
// put back the mode it had
func fixModes() {
	list, err := wlCmd("wlr-randr").Output()
	if err != nil {
		return
	}
	for name, cur := range outputModes(string(list)) {
		v, ok := goodMode.Load(name)
		if !ok || cur == "" || cur == v.(string) {
			continue
		}
		o, err := wlCmd("wlr-randr", "--output", name, "--custom-mode", v.(string)+"Hz").CombinedOutput()
		log.Printf("display: %s woke at %s, set back to %s: %v %s", name, cur, v, err, strings.TrimSpace(string(o)))
	}
}

func (d *Display) Run() {
	time.Sleep(5 * time.Second) // the compositor is up
	if list, err := wlCmd("wlr-randr").Output(); err == nil {
		for name := range outputModes(string(list)) {
			rememberMode(name)
		}
	}
	for {
		d.Tick()
		time.Sleep(20 * time.Second)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// sunLevel: night level until the sun is 6° below the horizon (civil dusk), rising smoothly to the day
// level when it is 20° up; in steps of 5 % so the monitor is not set every few seconds
func sunLevel(elev float64, lo, hi int) int {
	if hi <= 0 {
		hi = 100
	}
	hi = max(5, min(100, hi))
	if lo <= 0 {
		lo = 30
	}
	lo = max(5, min(hi, lo))
	f := max(0, min(1, (elev+6)/26))
	f = f * f * (3 - 2*f)
	l := float64(lo) + float64(hi-lo)*f
	return max(lo, min(hi, int(math.Round(l/5))*5))
}

// sunElevation: the sun's height above the horizon in degrees at lat/lon (NOAA's approximation, within a degree)
func sunElevation(t time.Time, lat, lon float64) float64 {
	t = t.UTC()
	hour := float64(t.Hour()) + float64(t.Minute())/60 + float64(t.Second())/3600
	g := 2 * math.Pi / 365 * (float64(t.YearDay()) - 1 + (hour-12)/24)
	decl := 0.006918 - 0.399912*math.Cos(g) + 0.070257*math.Sin(g) - 0.006758*math.Cos(2*g) +
		0.000907*math.Sin(2*g) - 0.002697*math.Cos(3*g) + 0.00148*math.Sin(3*g)
	eqt := 229.18 * (0.000075 + 0.001868*math.Cos(g) - 0.032077*math.Sin(g) - 0.014615*math.Cos(2*g) - 0.040849*math.Sin(2*g))
	ha := ((hour*60+eqt+4*lon)/4 - 180) * math.Pi / 180 // hour angle from true solar time
	la := lat * math.Pi / 180
	cosz := math.Sin(la)*math.Sin(decl) + math.Cos(la)*math.Cos(decl)*math.Cos(ha)
	return 90 - math.Acos(max(-1, min(1, cosz)))*180/math.Pi
}
