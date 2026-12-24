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
	on        bool // the picture is showing (off: black page, or no signal)
	signal    bool // HDMI is sending a picture
	level     int  // the monitor's DDC/CI brightness last set
	soft      int  // software brightness the screen applies (100 = none)
	ddc       bool
	ddcTried  bool
	asleep    bool // the monitor was put in its own "off" (DDC/CI power mode): the picture still comes, it shows nothing
	noSleep   bool // the monitor ignores DDC/CI power mode: off means no signal
	sleptAt   time.Time
	wakeUntil time.Time
	manualOff bool
	wasNight  bool // the schedule had the screen off at the last tick
	dark      bool // it is night (see darkNow): the radar's night theme
	pi        bool // the monitor is the frame's own (DDC/CI, HDMI power); elsewhere the screen page dims and blanks itself
}

func newDisplay(cfg *ConfigStore, hub *Hub) *Display {
	return &Display{cfg: cfg, hub: hub, on: true, signal: true, level: -1, soft: 100, pi: onPi()} // level -1: the first tick sets the monitor's brightness
}

func parseHM(s string) int {
	var h, m int
	fmt.Sscanf(s, "%d:%d", &h, &m)
	return h*60 + m
}

// darkNow: it is night outside: the sun is down at the weather place, or, with no place, the
// night schedule is on. Brightness plays no part (a dim daytime setting is not night).
func darkNow(c Config, t time.Time) bool {
	if c.Weather.Lat != 0 || c.Weather.Lon != 0 {
		return sunElevation(t, c.Weather.Lat, c.Weather.Lon) < -0.833
	}
	return nightNow(c, t)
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

// Touch: a finger on the screen (it only reaches the frame while the screen shows). It undoes "Turn off
// screen"; woken at night, each touch keeps it on a while longer.
func (d *Display) Touch() {
	d.mu.Lock()
	if d.manualOff {
		d.manualOff = false
	} else if !d.wakeUntil.IsZero() || !d.on {
		d.wakeUntil = time.Now().Add(wakeFor(d.cfg.Get()))
	}
	d.mu.Unlock()
	d.Tick()
}

// woken: someone turned the monitor back on with its own power button while the frame had it off
func (d *Display) woken() {
	d.mu.Lock()
	if d.manualOff {
		d.manualOff = false
	} else {
		d.wakeUntil = time.Now().Add(wakeFor(d.cfg.Get()))
	}
	d.asleep = false
	d.mu.Unlock()
	log.Printf("display: woken by its power button")
	go func() { time.Sleep(3 * time.Second); fixModes() }()
	d.Tick()
}

// wakeFor: how long a screen woken at night stays on
func wakeFor(c Config) time.Duration {
	m := c.Schedule.TouchWakeMin
	if m <= 0 {
		m = 5
	}
	return time.Duration(m) * time.Minute
}

func (d *Display) SetManualOff(off bool) {
	d.mu.Lock()
	d.manualOff = off
	d.wakeUntil = time.Time{}
	if c := d.cfg.Get(); !off && nightNow(c, time.Now()) {
		d.wakeUntil = time.Now().Add(wakeFor(c)) // "Screen on" at night: on for a while
	}
	d.mu.Unlock()
	d.Tick()
}

// Tick sets the screen for now. "Off" is really off: with DDC/CI the monitor is put in its own off state
// (the picture keeps coming, so its power button wakes it, and Run notices); without, the signal stops.
// Either way its touchscreen goes too (this monitor drops it off USB while dark), so a touch cannot wake it.
func (d *Display) Tick() {
	c := d.cfg.Get()
	now := time.Now()
	d.mu.Lock()
	if !d.wakeUntil.IsZero() && !now.Before(d.wakeUntil) {
		d.wakeUntil = time.Time{}
	}
	night := nightNow(c, now)
	if d.wasNight && !night {
		d.manualOff = false // the "On at" time also undoes "Turn off screen"
	}
	d.wasNight = night
	wantOn := !(night || d.manualOff) || now.Before(d.wakeUntil)
	level := levelNow(c, now)
	if !d.ddcTried && c.Schedule.Method != "software" && d.pi {
		d.ddcTried = true
		d.ddc = exec.Command("ddcutil", "getvcp", "10").Run() == nil
		log.Printf("display: DDC/CI brightness available=%v", d.ddc)
	}
	useHW := d.ddc && c.Schedule.Method != "software"
	sleep := useHW && !d.noSleep       // off = the monitor's own off, picture kept
	signal := wantOn || sleep || !d.pi // off the Pi the black page is the "off"
	hw := d.level
	if wantOn {
		hw = level
	}
	dark := darkNow(c, now)
	changed := wantOn != d.on || hw != d.level || dark != d.dark
	d.dark = dark
	goSleep, goWake := sleep && !wantOn && !d.asleep, d.asleep && wantOn
	if goSleep || goWake {
		d.asleep, d.sleptAt = goSleep, now
	}
	if wantOn != d.on {
		log.Printf("display: on=%v", wantOn)
	}
	if hw != d.level {
		log.Printf("display: brightness %d%% (%s)", level, map[bool]string{true: "DDC/CI", false: "software"}[useHW])
	}
	oldSignal := d.signal
	d.on, d.signal, d.level = wantOn, signal, hw
	d.soft = 100
	if !useHW {
		d.soft = level
	}
	d.mu.Unlock()
	if signal != oldSignal {
		setPower(signal)
		log.Printf("display: signal %v", signal)
	}
	if goWake {
		ddcPower(true)
		go func() { time.Sleep(3 * time.Second); fixModes() }() // it may come back without describing itself
	}
	if useHW && wantOn && changed {
		exec.Command("ddcutil", "--noverify", "setvcp", "10", strconv.Itoa(hw)).Run()
	}
	if goSleep {
		ddcPower(false)
		time.Sleep(3 * time.Second)
		if on, ok := ddcIsOn(); ok && on { // it ignores the power mode: stop the signal instead
			log.Printf("display: the monitor ignores DDC/CI power off; turning the signal off instead")
			d.mu.Lock()
			d.noSleep, d.asleep, d.signal = true, false, false
			d.mu.Unlock()
			setPower(false)
		}
	}
	if changed {
		d.hub.Broadcast("display", d.State())
	}
}

// ddcPower: the monitor's DDC/CI power mode (VCP D6): 1 on, 5 off
func ddcPower(on bool) {
	v := "5"
	if on {
		v = "1"
	}
	if out, err := exec.Command("ddcutil", "--noverify", "setvcp", "d6", v).CombinedOutput(); err != nil {
		log.Printf("display: ddcutil setvcp d6 %s: %v %s", v, err, strings.TrimSpace(string(out)))
	}
}

// ddcIsOn reads the monitor's power mode (ok false: no answer)
func ddcIsOn() (on, ok bool) {
	out, err := exec.Command("ddcutil", "--terse", "getvcp", "d6").Output()
	if err != nil {
		return false, false
	}
	f := strings.Fields(string(out)) // "VCP D6 SNC x01"
	if len(f) < 4 {
		return false, false
	}
	return f[len(f)-1] == "x01", true
}

func (d *Display) State() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return map[string]any{"on": d.on, "level": d.level, "soft": d.soft, "hardware": d.ddc, "dark": d.dark}
}

// screenDisplay: what a screen shows for the display. An independent screen follows its own
// schedule (software only: it dims and blanks itself); the others follow the frame's screen.
func (a *App) screenDisplay(ps *PairedScreen) map[string]any {
	if ps == nil || !ps.Independent {
		return a.disp.State()
	}
	c, now := a.cfg.Get().ForScreen(ps), time.Now()
	l := levelNow(c, now)
	return map[string]any{"on": !nightNow(c, now), "level": l, "soft": l, "hardware": false, "own": true, "dark": darkNow(c, now)}
}

func wlCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "WAYLAND_DISPLAY="+envOr("FRAME_WAYLAND_DISPLAY", "wayland-0"))
	return cmd
}

// setPower uses wlr-output-power-management (wlopm) when the compositor has
// it; cage does not, so it falls back to disabling the outputs (wlr-randr).
// Measured on the Acer PM161Q T: with no HDMI signal it goes to standby by itself (backlight off), and
// about 15 s later its touchscreen drops off USB until the signal is back (so Tick keeps the signal while a
// touch must wake it). Its DDC/CI power mode (VCP D6): 4 (standby) is ignored; 5 (off) works, the touchscreen
// drops the same way, and once it woke without its EDID (1024x768, stretched): fixModes puts the mode back.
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
	if !d.pi {
		for {
			d.Tick() // the schedule; no monitor to watch
			time.Sleep(21 * time.Second)
		}
	}
	if list, err := wlCmd("wlr-randr").Output(); err == nil {
		for name := range outputModes(string(list)) {
			rememberMode(name)
		}
	}
	for i := 0; ; i++ {
		if i%7 == 0 {
			d.Tick()
		}
		time.Sleep(3 * time.Second)
		// asleep: watch for its power button (the monitor reports itself on again)
		d.mu.Lock()
		asleep := d.asleep && time.Since(d.sleptAt) > 10*time.Second // it may take a moment to go off
		d.mu.Unlock()
		if asleep {
			if on, ok := ddcIsOn(); ok && on {
				d.woken()
			}
		}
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
