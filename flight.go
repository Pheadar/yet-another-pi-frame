package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Flights: a flight number and the day it leaves. Its route (airports) comes
// from adsbdb.com; on that day its position comes from the ADS-B volunteer
// networks (adsb.lol, adsb.fi): free, no keys. A flight's schedule is not
// known, so it shows up when the plane is seen in the air and ends when it
// lands near the destination (or is lost there).
// With an AviationStack key, the scheduled and estimated times (and delays or a
// cancellation) are looked up a few times on the day: the map then shows up
// 30 minutes before departure, with a countdown.

var (
	flightRe = regexp.MustCompile(`^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$`)
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timeRe   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// cleanEvents checks the calendar's events and the flights from the settings.
func cleanEvents(c *Config) error {
	k := &c.Calendar
	k.Count = min(max(k.Count, 1), 6)
	k.Days = min(max(k.Days, 1), 400)
	if k.Events == nil {
		k.Events = []CalEvent{}
	}
	if len(k.Events) > 200 {
		return errors.New("bad_event")
	}
	for i := range k.Events {
		e := &k.Events[i]
		e.Title = strings.TrimSpace(e.Title)
		if _, err := time.Parse("2006-01-02", e.Date); err != nil || e.Title == "" || len([]rune(e.Title)) > 60 || (e.Time != "" && !timeRe.MatchString(e.Time)) {
			return errors.New("bad_event")
		}
		if e.ID == "" || len(e.ID) > 24 {
			e.ID = newID()
		}
	}
	f := &c.Flights
	if f.List == nil {
		f.List = []Flight{}
	}
	if len(f.List) > 20 {
		return errors.New("bad_flight")
	}
	for i := range f.List {
		x := &f.List[i]
		x.Number = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(x.Number), " ", ""))
		x.Note = strings.TrimSpace(x.Note)
		if _, err := time.Parse("2006-01-02", x.Date); err != nil || !flightRe.MatchString(x.Number) || len([]rune(x.Note)) > 40 {
			return errors.New("bad_flight")
		}
		if x.ID == "" || len(x.ID) > 24 {
			x.ID = newID()
		}
	}
	return nil
}

type Airport struct {
	Name string  `json:"name"` // the city
	IATA string  `json:"iata"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

type FlightPos struct {
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	Alt   int     `json:"alt"`   // feet
	Speed float64 `json:"speed"` // knots over the ground
	Track float64 `json:"track"` // degrees
	At    int64   `json:"at"`    // unix ms
}

type FlightStatus struct {
	ID       string       `json:"id"`
	Number   string       `json:"number"`
	Date     string       `json:"date"`
	Note     string       `json:"note"`
	Callsign string       `json:"callsign"`
	Airline  string       `json:"airline"`
	State    string       `json:"state"` // later, waiting (its day, not seen flying), soon (departs within 30 min), airborne, landed, done, cancelled, unknown (route not found)
	Sched    *Schedule    `json:"sched"` // from AviationStack, when there is a key
	From     *Airport     `json:"from"`
	To       *Airport     `json:"to"`
	Pos      *FlightPos   `json:"pos"`
	Path     [][2]float64 `json:"path"` // where it has been, lat/lon
	Landed   int64        `json:"landed"`
	route    *flightRoute // nil until found
	routeTry time.Time
	lost     time.Time // when it was last seen, while airborne
	calls    int       // schedule lookups made (a few per flight)
	next     time.Time // the next schedule lookup
}

// Schedule: times as unix ms (0 = not known), delays in minutes
type Schedule struct {
	Dep      int64  `json:"dep"`
	DepEst   int64  `json:"dep_est"`
	DepAct   int64  `json:"dep_act"`
	Arr      int64  `json:"arr"`
	ArrEst   int64  `json:"arr_est"`
	DepDelay int    `json:"dep_delay"`
	ArrDelay int    `json:"arr_delay"`
	Status   string `json:"status"` // scheduled, active, landed, cancelled
	Checked  int64  `json:"checked"`
}

// departure: the best known time
func (s *Schedule) departure() time.Time {
	for _, t := range []int64{s.DepAct, s.DepEst, s.Dep} {
		if t > 0 {
			return time.UnixMilli(t)
		}
	}
	return time.Time{}
}

type flightRoute struct {
	callsign, airline string
	from, to          *Airport
}

type Tracker struct {
	mu   sync.Mutex
	cfg  *ConfigStore
	hub  *Hub
	st   map[string]*FlightStatus // by flight ID
	poke chan struct{}
}

func newTracker(cfg *ConfigStore, hub *Hub) *Tracker {
	return &Tracker{cfg: cfg, hub: hub, st: map[string]*FlightStatus{}, poke: make(chan struct{}, 1)}
}

// Poke: the settings changed, look again now.
func (t *Tracker) Poke() {
	select {
	case t.poke <- struct{}{}:
	default:
	}
}

func (t *Tracker) Run() {
	for {
		busy := t.check()
		wait := 5 * time.Minute
		if busy {
			wait = 30 * time.Second
		}
		select {
		case <-time.After(wait):
		case <-t.poke:
		}
	}
}

// Status: every configured flight, as last seen.
func (t *Tracker) Status() []FlightStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []FlightStatus{}
	for _, f := range t.cfg.Get().Flights.List {
		if s := t.st[f.ID]; s != nil {
			c := *s
			c.Path = append([][2]float64{}, s.Path...)
			out = append(out, c)
		}
	}
	return out
}

// the window a flight is followed in: from 3 h before its day to the end of the next day
// (a late flight lands after midnight, a long one a day later)
func flightWindow(date string, now time.Time) (bool, bool) {
	d, err := time.ParseInLocation("2006-01-02", date, now.Location())
	if err != nil {
		return false, false
	}
	start, end := d.Add(-3*time.Hour), d.AddDate(0, 0, 2)
	return !now.Before(start) && now.Before(end), now.Before(start)
}

// check updates every flight; true while one is on its day (poll often)
func (t *Tracker) check() bool {
	now := time.Now()
	t.dropOld(now)
	list := t.cfg.Get().Flights.List
	busy, changed := false, false
	t.mu.Lock()
	keep := map[string]bool{}
	for _, f := range list {
		keep[f.ID] = true
		s := t.st[f.ID]
		if s == nil || s.Number != f.Number || s.Date != f.Date {
			s = &FlightStatus{ID: f.ID, Number: f.Number, Date: f.Date, State: "later", Path: [][2]float64{}}
			t.st[f.ID] = s
			changed = true
		}
		s.Note = f.Note
	}
	for id := range t.st {
		if !keep[id] {
			delete(t.st, id)
			changed = true
		}
	}
	todo := []*FlightStatus{}
	for _, s := range t.st {
		todo = append(todo, s)
	}
	t.mu.Unlock()

	for _, s := range todo {
		in, before := flightWindow(s.Date, now)
		t.mu.Lock()
		needRoute := s.route == nil && time.Since(s.routeTry) > 10*time.Minute && (in || before)
		if needRoute {
			s.routeTry = time.Now()
		}
		t.mu.Unlock()
		if needRoute { // known ahead, so the settings can show where it goes
			if r, err := lookupRoute(s.Number); err == nil {
				t.mu.Lock()
				s.route, s.Callsign, s.Airline, s.From, s.To = r, r.callsign, r.airline, r.from, r.to
				t.mu.Unlock()
				changed = true
			} else if errors.Is(err, errUnknownFlight) {
				t.mu.Lock()
				s.State = "unknown"
				t.mu.Unlock()
				changed = true
			}
		}
		if key := t.cfg.Get().Flights.APIKey; key != "" && in {
			t.mu.Lock()
			// from midnight on its day, every 3 h until listed; a few lookups at most
			day, _ := time.ParseInLocation("2006-01-02", s.Date, time.Local)
			ask := s.calls < maxLookups && !now.Before(day) && !now.Before(s.next) && (s.State == "later" || s.State == "waiting" || s.State == "soon" || s.State == "unknown")
			if ask {
				s.calls++
			}
			t.mu.Unlock()
			if ask && t.schedule(s, key) {
				changed = true
			}
		}
		t.mu.Lock()
		if s.State == "waiting" && departingSoon(s.Sched, now) {
			s.State = "soon"
			changed = true
		}
		state, route := s.State, s.route
		t.mu.Unlock()
		switch {
		case state == "cancelled":
			continue
		case before:
			continue
		case !in:
			if state != "done" && state != "unknown" {
				t.mu.Lock()
				s.State = "done"
				t.mu.Unlock()
				changed = true
			}
			continue
		case state == "done":
			continue
		case state == "landed":
			t.mu.Lock()
			if time.Since(time.UnixMilli(s.Landed)) > 15*time.Minute {
				s.State = "done"
				changed = true
			}
			t.mu.Unlock()
			continue
		}
		if route == nil {
			continue
		}
		busy = true
		if state == "later" || state == "unknown" {
			t.mu.Lock()
			s.State = "waiting"
			t.mu.Unlock()
			changed = true
		}
		p, err := livePosition(route.callsign)
		if err != nil {
			continue // offline: try again
		}
		if t.update(s, p) {
			changed = true
		}
	}
	if changed {
		t.hub.Broadcast("flight", t.Status())
	}
	return busy
}

// dropOld forgets flights that left more than 3 days ago
func (t *Tracker) dropOld(now time.Time) {
	cut := now.AddDate(0, 0, -3).Format("2006-01-02")
	old := false
	for _, f := range t.cfg.Get().Flights.List {
		old = old || f.Date < cut
	}
	if !old {
		return
	}
	var nc Config
	t.cfg.Update(func(c *Config) {
		keep := []Flight{}
		for _, f := range c.Flights.List {
			if f.Date >= cut {
				keep = append(keep, f)
			}
		}
		c.Flights.List = keep
		nc = *c
	})
	t.hub.Broadcast("config", nc.Public())
}

// update moves a flight along with a new sighting (nil: not seen); true if it changed
func (t *Tracker) update(s *FlightStatus, p *FlightPos) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	to := s.route.to
	near := func(q *FlightPos, km float64) bool { return q != nil && distKm(q.Lat, q.Lon, to.Lat, to.Lon) < km }
	if p == nil {
		if s.State != "airborne" {
			return false
		}
		if s.lost.IsZero() {
			s.lost = time.Now()
		}
		gone := time.Since(s.lost)
		// lost near the destination: it landed (low planes drop out of coverage); lost for hours elsewhere: give up
		if near(s.Pos, 80) && gone > 5*time.Minute || gone > 4*time.Hour {
			s.State, s.Landed = "landed", time.Now().UnixMilli()
			return true
		}
		return false
	}
	s.lost = time.Time{}
	ground := p.Alt <= 0
	switch s.State {
	case "waiting", "soon":
		if ground || p.Speed < 60 {
			return false // still at the gate or taxiing
		}
		s.State = "airborne"
		s.Path = [][2]float64{{s.route.from.Lat, s.route.from.Lon}}
	case "airborne":
		if near(p, 40) && (ground || p.Alt < 1500 && p.Speed < 90) {
			s.State, s.Landed, s.Pos = "landed", time.Now().UnixMilli(), p
			s.Path = append(s.Path, [2]float64{p.Lat, p.Lon}, [2]float64{to.Lat, to.Lon})
			return true
		}
	default:
		return false
	}
	s.Pos = p
	if l := s.Path[len(s.Path)-1]; distKm(l[0], l[1], p.Lat, p.Lon) > 3 && len(s.Path) < 3000 {
		s.Path = append(s.Path, [2]float64{p.Lat, p.Lon})
	}
	return true
}

// departingSoon: within 30 minutes of its departure (up to 3 hours late)
func departingSoon(sc *Schedule, now time.Time) bool {
	if sc == nil {
		return false
	}
	d := sc.departure()
	return !d.IsZero() && d.Sub(now) < 30*time.Minute && now.Sub(d) < 3*time.Hour
}

var schedURL = "https://api.aviationstack.com/v1/flights"

const maxLookups = 6 // per flight: the free plan has 100 a month

// schedule asks AviationStack for the flight's times on its day; true if they changed.
// The next lookup: in 3 h if not listed yet, else 90 and 25 min before departure.
func (t *Tracker) schedule(s *FlightStatus, key string) bool {
	type end struct {
		Timezone  string `json:"timezone"`
		Scheduled string `json:"scheduled"`
		Estimated string `json:"estimated"`
		Actual    string `json:"actual"`
		Delay     int    `json:"delay"`
	}
	var out struct {
		Data []struct {
			Date   string `json:"flight_date"`
			Status string `json:"flight_status"` // scheduled, active, landed, cancelled, incident, diverted
			Dep    end    `json:"departure"`
			Arr    end    `json:"arrival"`
			Flight struct {
				IATA string `json:"iata"`
			} `json:"flight"`
		} `json:"data"`
	}
	err := getJSON(schedURL+"?access_key="+url.QueryEscape(key)+"&flight_iata="+url.QueryEscape(s.Number), &out)
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	s.next = now.Add(3 * time.Hour)
	if err != nil {
		s.next = now.Add(time.Hour)
		return false
	}
	// times are the airport's own clock (marked +00:00 whatever the zone): read them in its time zone
	ms := func(e end, v string) int64 {
		if len(v) < 19 {
			return 0
		}
		loc, err := time.LoadLocation(e.Timezone)
		if err != nil || e.Timezone == "" {
			loc = time.UTC
		}
		at, err := time.ParseInLocation("2006-01-02T15:04:05", v[:19], loc)
		if err != nil {
			return 0
		}
		return at.UnixMilli()
	}
	for _, f := range out.Data {
		if f.Flight.IATA != s.Number || f.Date != s.Date {
			continue // another day's
		}
		s.Sched = &Schedule{ms(f.Dep, f.Dep.Scheduled), ms(f.Dep, f.Dep.Estimated), ms(f.Dep, f.Dep.Actual),
			ms(f.Arr, f.Arr.Scheduled), ms(f.Arr, f.Arr.Estimated), f.Dep.Delay, f.Arr.Delay, f.Status, now.UnixMilli()}
		if f.Status == "cancelled" {
			s.State = "cancelled"
		}
		switch d := s.Sched.departure(); {
		case d.Sub(now) > 100*time.Minute:
			s.next = d.Add(-90 * time.Minute)
		case d.Sub(now) > 30*time.Minute:
			s.next = d.Add(-25 * time.Minute)
		default:
			s.next = now.Add(24 * time.Hour) // the live position takes over
		}
		return true
	}
	return false
}

func distKm(lat1, lon1, lat2, lon2 float64) float64 {
	r := math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*r/2), 2) + math.Cos(lat1*r)*math.Cos(lat2*r)*math.Pow(math.Sin((lon2-lon1)*r/2), 2)
	return 6371 * 2 * math.Asin(math.Sqrt(a))
}

var errUnknownFlight = errors.New("unknown flight")

// getJSON: GET a JSON API (weather, places, flights)
func getJSON(u string, v any) error {
	rq, _ := http.NewRequest("GET", u, nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version)
	r, err := httpc.Do(rq)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v)
}

func lookupRoute(number string) (*flightRoute, error) {
	var out struct {
		Response json.RawMessage `json:"response"`
	}
	if err := getJSON("https://api.adsbdb.com/v0/callsign/"+number, &out); err != nil {
		if strings.Contains(err.Error(), "404") {
			return nil, errUnknownFlight
		}
		return nil, err
	}
	var fr struct {
		FlightRoute struct {
			Callsign string `json:"callsign_icao"`
			Airline  struct {
				Name string `json:"name"`
			} `json:"airline"`
			Origin, Destination struct {
				City string  `json:"municipality"`
				Name string  `json:"name"`
				IATA string  `json:"iata_code"`
				Lat  float64 `json:"latitude"`
				Lon  float64 `json:"longitude"`
			}
		} `json:"flightroute"`
	}
	if json.Unmarshal(out.Response, &fr) != nil || fr.FlightRoute.Callsign == "" { // "unknown callsign"
		return nil, errUnknownFlight
	}
	f := fr.FlightRoute
	ap := func(c, n, i string, la, lo float64) *Airport {
		if c == "" {
			c = n
		}
		return &Airport{c, i, la, lo}
	}
	return &flightRoute{f.Callsign, f.Airline.Name,
		ap(f.Origin.City, f.Origin.Name, f.Origin.IATA, f.Origin.Lat, f.Origin.Lon),
		ap(f.Destination.City, f.Destination.Name, f.Destination.IATA, f.Destination.Lat, f.Destination.Lon)}, nil
}

// livePosition: where the plane with this callsign is now; nil if not seen
func livePosition(callsign string) (*FlightPos, error) {
	var err error
	for _, base := range []string{"https://api.adsb.lol/v2/callsign/", "https://opendata.adsb.fi/api/v2/callsign/"} {
		var out struct {
			Ac []struct {
				Flight  string          `json:"flight"`
				Lat     *float64        `json:"lat"`
				Lon     *float64        `json:"lon"`
				Alt     json.RawMessage `json:"alt_baro"` // feet, or "ground"
				GS      float64         `json:"gs"`
				Track   float64         `json:"track"`
				SeenPos float64         `json:"seen_pos"`
			} `json:"ac"`
			Now int64 `json:"now"`
		}
		if err = getJSON(base+callsign, &out); err != nil {
			continue
		}
		var best *FlightPos
		for _, a := range out.Ac {
			if strings.TrimSpace(a.Flight) != callsign || a.Lat == nil || a.Lon == nil || a.SeenPos > 120 {
				continue
			}
			alt, _ := strconv.Atoi(string(a.Alt)) // "ground" → 0
			at := out.Now - int64(a.SeenPos*1000)
			if best == nil || at > best.At {
				best = &FlightPos{*a.Lat, *a.Lon, alt, a.GS, a.Track, at}
			}
		}
		return best, nil
	}
	return nil, err
}

// ---------- map tiles (OpenStreetMap), kept on disk: a flight needs a few dozen ----------
func (a *App) tile(w http.ResponseWriter, r *http.Request) {
	_, ok := map[string]bool{"osm": true}[r.PathValue("style")]
	z, e1 := strconv.Atoi(r.PathValue("z"))
	x, e2 := strconv.Atoi(r.PathValue("x"))
	y, e3 := strconv.Atoi(strings.TrimSuffix(r.PathValue("y"), ".png"))
	if !ok || e1 != nil || e2 != nil || e3 != nil || z < 0 || z > 12 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		http.NotFound(w, r)
		return
	}
	file := filepath.Join(a.data, "tiles", fmt.Sprintf("%d-%d-%d.png", z, x, y))
	w.Header().Set("Cache-Control", "max-age=2592000")
	if b, err := os.ReadFile(file); err == nil {
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
		return
	}
	u := fmt.Sprintf("https://tile.openstreetmap.org/%d/%d/%d.png", z, x, y)
	rq, _ := http.NewRequest("GET", u, nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version+" (photo frame; tiles cached)")
	resp, err := httpc.Do(rq)
	if err != nil {
		http.Error(w, "offline", 502)
		return
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != 200 {
		http.Error(w, "offline", 502)
		return
	}
	if os.MkdirAll(filepath.Dir(file), 0750) == nil {
		os.WriteFile(file, b, 0640)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(b)
}

// pruneTiles: the map cache is small (a few MB per flight); start again past ~8000 tiles
func pruneTiles(data string) {
	dir := filepath.Join(data, "tiles")
	n := 0
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			n++
		}
		return nil
	})
	if n > 8000 {
		os.RemoveAll(dir)
	}
}
