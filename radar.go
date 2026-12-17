package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The radar page: live aircraft around the frame's place, drawn on a plain radar screen.
// The frame asks the public ADS-B networks only while a screen shows the page (a lease the page renews).

const (
	radarLease  = 30 * time.Second // the page asks every few seconds; no ask for this long = nobody looks
	radarPoll   = 5 * time.Second
	radarTrail  = 6 * time.Minute  // how much of the path is kept (the page shows the last 2 minutes, a tapped aircraft all of it)
	radarExpire = 60 * time.Second // an aircraft not seen for this long is dropped
)

type radarPt struct {
	T        int64 // unix ms
	Lat, Lon float64
}

type radarAc struct {
	Hex, Call string
	Lat, Lon  float64
	Alt       int // feet; 0 on the ground
	Ground    bool
	GS, Track float64 // knots, degrees
	Seen      time.Time
	Trail     []radarPt
	Extra
}

// Extra: what the ADS-B feed also says about an aircraft (shown in the detail panel)
type Extra struct {
	Type, Desc, Reg, Op, Squawk, Cat string
	Geo                              int // geometric altitude, feet (0 = unknown)
	VR                               int // vertical rate, ft/min
	HasGeo, HasVR                    bool
}

type radarObs struct {
	Hex, Call string
	Lat, Lon  float64
	Alt       int
	Ground    bool
	GS, Track float64
	Extra
}

// radarMerge: take one poll's sightings into the tracked aircraft, then forget the old ones
func radarMerge(m map[string]*radarAc, obs []radarObs, now time.Time) {
	for _, o := range obs {
		a := m[o.Hex]
		if a == nil {
			a = &radarAc{Hex: o.Hex}
			m[o.Hex] = a
		}
		a.Call, a.Lat, a.Lon, a.Alt, a.Ground, a.GS, a.Track, a.Seen, a.Extra = o.Call, o.Lat, o.Lon, o.Alt, o.Ground, o.GS, o.Track, now, o.Extra
		a.Trail = append(a.Trail, radarPt{now.UnixMilli(), o.Lat, o.Lon})
	}
	cut := now.Add(-radarTrail).UnixMilli()
	for h, a := range m {
		if now.Sub(a.Seen) > radarExpire {
			delete(m, h)
			continue
		}
		i := 0
		for i < len(a.Trail) && a.Trail[i].T < cut {
			i++
		}
		a.Trail = a.Trail[i:]
	}
}

type radarAirport struct {
	ICAO string       `json:"icao"`
	Name string       `json:"name"`
	Lat  float64      `json:"lat"`
	Lon  float64      `json:"lon"`
	Big  bool         `json:"big"`
	Rwy  [][4]float64 `json:"rwy"` // lat1, lon1, lat2, lon2

	// the details below are not in the page's poll: /api/radar/airport sends them for the one tapped
	IATA, City, Country string
	ElevFt              int
	HasElev             bool
	Rwys                []radarRwy
	Freqs               []radarFreq
}

type radarRwy struct {
	Id      string `json:"id"` // "03/21"
	LenFt   int    `json:"len_ft"`
	Surface string `json:"surface,omitempty"` // asphalt, concrete, grass or gravel; empty = other or unknown
}

type radarFreq struct {
	Type string `json:"type"` // TWR, GND, ATIS or APP
	MHz  string `json:"mhz"`
}

// radarSurface: OurAirports surface codes and words, reduced to the few the page names
func radarSurface(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "":
		return ""
	case strings.HasPrefix(s, "asp") || strings.HasPrefix(s, "bit") || strings.HasPrefix(s, "tar"):
		return "asphalt"
	case strings.HasPrefix(s, "con"):
		return "concrete"
	case strings.HasPrefix(s, "gravel") || strings.HasPrefix(s, "gvl") || strings.HasPrefix(s, "grv"):
		return "gravel"
	case strings.HasPrefix(s, "grass") || strings.HasPrefix(s, "grs") || strings.HasPrefix(s, "turf"):
		return "grass"
	}
	return ""
}

func csvCols(h []string) map[string]int {
	m := map[string]int{}
	for i, c := range h {
		m[strings.TrimSpace(c)] = i
	}
	return m
}

// radarAirports: large and medium airports within radius of the centre (OurAirports airports.csv)
func radarAirports(r io.Reader, lat, lon, radiusKm float64) []radarAirport {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	h, err := cr.Read()
	if err != nil {
		return nil
	}
	c := csvCols(h)
	need := []string{"ident", "type", "name", "latitude_deg", "longitude_deg"}
	for _, n := range need {
		if _, ok := c[n]; !ok {
			return nil
		}
	}
	var out []radarAirport
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) <= c["longitude_deg"] {
			continue
		}
		t := row[c["type"]]
		if t != "large_airport" && t != "medium_airport" {
			continue
		}
		la, e1 := strconv.ParseFloat(row[c["latitude_deg"]], 64)
		lo, e2 := strconv.ParseFloat(row[c["longitude_deg"]], 64)
		if e1 != nil || e2 != nil || distKm(lat, lon, la, lo) > radiusKm {
			continue
		}
		ap := radarAirport{ICAO: row[c["ident"]], Name: row[c["name"]], Lat: la, Lon: lo, Big: t == "large_airport"}
		col := func(n string) string {
			if i, ok := c[n]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		ap.IATA, ap.City, ap.Country = col("iata_code"), col("municipality"), col("iso_country")
		if e, err := strconv.ParseFloat(col("elevation_ft"), 64); err == nil {
			ap.ElevFt, ap.HasElev = int(math.Round(e)), true
		}
		out = append(out, ap)
	}
	return out
}

// radarRunways: attach the runways (OurAirports runways.csv) to the airports found
func radarRunways(r io.Reader, aps []radarAirport) {
	idx := map[string]int{}
	for i, a := range aps {
		idx[a.ICAO] = i
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	h, err := cr.Read()
	if err != nil {
		return
	}
	c := csvCols(h)
	for _, n := range []string{"airport_ident", "le_latitude_deg", "le_longitude_deg", "he_latitude_deg", "he_longitude_deg"} {
		if _, ok := c[n]; !ok {
			return
		}
	}
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) <= c["he_longitude_deg"] {
			continue
		}
		i, ok := idx[row[c["airport_ident"]]]
		if !ok {
			continue
		}
		col := func(n string) string {
			if j, ok := c[n]; ok && j < len(row) {
				return strings.TrimSpace(row[j])
			}
			return ""
		}
		if col("closed") != "1" {
			id := strings.Trim(col("le_ident")+"/"+col("he_ident"), "/")
			ln, _ := strconv.Atoi(col("length_ft"))
			if id != "" || ln > 0 {
				aps[i].Rwys = append(aps[i].Rwys, radarRwy{Id: id, LenFt: ln, Surface: radarSurface(col("surface"))})
			}
		}
		var v [4]float64
		bad := false
		for k, n := range []string{"le_latitude_deg", "le_longitude_deg", "he_latitude_deg", "he_longitude_deg"} {
			f, err := strconv.ParseFloat(row[c[n]], 64)
			if err != nil {
				bad = true
			}
			v[k] = f
		}
		if !bad {
			aps[i].Rwy = append(aps[i].Rwy, v)
		}
	}
}

// radarFreqs: the tower, ground, ATIS and approach frequencies (OurAirports airport-frequencies file) of the airports found
func radarFreqs(r io.Reader, aps []radarAirport) {
	idx := map[string]int{}
	for i, a := range aps {
		idx[a.ICAO] = i
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	h, err := cr.Read()
	if err != nil {
		return
	}
	c := csvCols(h)
	for _, n := range []string{"airport_ident", "type", "frequency_mhz"} {
		if _, ok := c[n]; !ok {
			return
		}
	}
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) <= c["frequency_mhz"] || len(row) <= c["type"] || len(row) <= c["airport_ident"] {
			continue
		}
		i, ok := idx[row[c["airport_ident"]]]
		if !ok {
			continue
		}
		t, f := strings.ToUpper(strings.TrimSpace(row[c["type"]])), strings.TrimSpace(row[c["frequency_mhz"]])
		if f == "" || (t != "TWR" && t != "GND" && t != "ATIS" && t != "APP") {
			continue
		}
		dup := false
		for _, q := range aps[i].Freqs {
			dup = dup || (q.Type == t && q.MHz == f)
		}
		if !dup {
			aps[i].Freqs = append(aps[i].Freqs, radarFreq{Type: t, MHz: f})
		}
	}
}

type Radar struct {
	cfg  *ConfigStore
	data string
	sil  *silStore

	mu      sync.Mutex
	ac      map[string]*radarAc
	lease   time.Time
	polling bool
	failed  bool   // the last poll got no answer from any network
	got     bool   // at least one poll answered for the current centre
	cenKey  string // centre and radius everything below was gathered for
	apWant  string // the airports key last asked for

	apKey  string // centre and radius the airports were filtered for
	apList []radarAirport
	apBusy bool

	feeds [2]radarFeed // adsb.lol, adsb.fi (touched by the polling loop only)

	terKey   string // centre and radius the terrain is for
	terOK    terOut
	terBusy  bool
	terTried time.Time
}

func newRadar(cfg *ConfigStore, data string) *Radar {
	return &Radar{cfg: cfg, data: data, sil: newSilStore(data), ac: map[string]*radarAc{}, feeds: [2]radarFeed{{name: "adsb.lol"}, {name: "adsb.fi"}}}
}

func (r *Radar) centre() (lat, lon, radius float64) { return radarCentre(r.cfg.Get()) }

func radarKey(lat, lon, rad float64) string { return fmt.Sprintf("%.4f,%.4f,%.0f", lat, lon, rad) }

// syncCentre: when the centre or radius changed, forget at once every aircraft, trail, airport and contour of the old one (r.mu held)
func (r *Radar) syncCentre(lat, lon, rad float64) {
	key := radarKey(lat, lon, rad)
	if key == r.cenKey {
		return
	}
	r.cenKey = key
	r.ac = map[string]*radarAc{}
	r.got, r.failed = false, false
	r.apKey, r.apList = "", nil
	r.terKey, r.terOK, r.terTried = "", terOut{}, time.Time{}
}

// radarCentre: the radar's own place, or the weather place when it has none
func radarCentre(c Config) (lat, lon, radius float64) {
	radius = float64(c.Radar.RadiusKm)
	if radius < 10 {
		radius = 50
	}
	lat, lon = c.Radar.Lat, c.Radar.Lon
	if lat == 0 && lon == 0 {
		lat, lon = c.Weather.Lat, c.Weather.Lon
	}
	return lat, lon, math.Min(radius, 250)
}

// ---- back-off per network ------------------------------------------------------------------------

const (
	radarBackMin   = 60 * time.Second // first wait after a 429 or 503 without Retry-After
	radarBackMax   = 10 * time.Minute
	radarBackEmpty = 30 * time.Second // an empty or invalid answer (adsb.fi does that when it throttles)
	radarBackCap   = time.Hour        // no Retry-After is honoured beyond this
)

// radarStatusErr: a non-200 answer, with the Retry-After it carried
type radarStatusErr struct {
	Code       int
	RetryAfter time.Duration
}

func (e *radarStatusErr) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// radarBadBody: a 200 whose body was empty or not the JSON expected
type radarBadBody struct{ err error }

func (e *radarBadBody) Error() string { return "bad answer: " + e.err.Error() }

// radarBackoff: how long to leave a network alone after this error; prev is the wait it last got (0 = none). 0 = no back-off for it.
func radarBackoff(err error, prev time.Duration) time.Duration {
	var se *radarStatusErr
	var bb *radarBadBody
	switch {
	case errors.As(err, &se):
		if se.Code != 429 && se.Code != 503 {
			return 0
		}
		if se.RetryAfter > 0 {
			return min(se.RetryAfter, radarBackCap)
		}
		if prev <= 0 {
			return radarBackMin
		}
		return min(prev*2, radarBackMax)
	case errors.As(err, &bb):
		return radarBackEmpty
	}
	return 0
}

// radarRetryAfter: the Retry-After header, seconds or an HTTP date
func radarRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// radarFeed: one network and its back-off state
type radarFeed struct {
	name  string
	until time.Time
	wait  time.Duration // the last back-off, doubled on a repeat; reset by a good answer
}

var errRadarBackedOff = errors.New("every network is backing off")

// fail: note an error; returns the back-off just set (0 = none)
func (f *radarFeed) fail(err error, now time.Time) time.Duration {
	d := radarBackoff(err, f.wait)
	if d > 0 {
		f.until = now.Add(d)
		if errors.As(err, new(*radarStatusErr)) {
			f.wait = d // the doubling follows the status errors only
		}
	}
	return d
}

func (f *radarFeed) good() { f.until, f.wait = time.Time{}, 0 }

func radarGetJSON(u string, v any) error {
	rq, _ := http.NewRequest("GET", u, nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version)
	resp, err := httpc.Do(rq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return &radarStatusErr{Code: resp.StatusCode, RetryAfter: radarRetryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v); err != nil {
		return &radarBadBody{err}
	}
	return nil
}

// pollOnce: ask the networks in turn for the aircraft within the radius; a network that throttles is left alone for a while
func (r *Radar) pollOnce(lat, lon, rad float64) ([]radarObs, error) {
	nm := int(math.Ceil(rad / 1.852))
	urls := []string{
		fmt.Sprintf("https://api.adsb.lol/v2/point/%.4f/%.4f/%d", lat, lon, nm),
		fmt.Sprintf("https://opendata.adsb.fi/api/v2/lat/%.4f/lon/%.4f/dist/%d", lat, lon, nm),
	}
	err := errRadarBackedOff
	for i, u := range urls {
		f := &r.feeds[i]
		if time.Now().Before(f.until) {
			continue
		}
		var out struct {
			Ac []struct {
				Hex     string          `json:"hex"`
				Flight  string          `json:"flight"`
				Lat     *float64        `json:"lat"`
				Lon     *float64        `json:"lon"`
				Alt     json.RawMessage `json:"alt_baro"`
				GS      float64         `json:"gs"`
				Track   float64         `json:"track"`
				SeenPos float64         `json:"seen_pos"`
				Geo     *float64        `json:"alt_geom"`
				BaroVR  *float64        `json:"baro_rate"`
				GeomVR  *float64        `json:"geom_rate"`
				Squawk  string          `json:"squawk"`
				T       string          `json:"t"`
				Desc    string          `json:"desc"`
				Reg     string          `json:"r"`
				OwnOp   string          `json:"ownOp"`
				Cat     string          `json:"category"`
			} `json:"ac"`
			Aircraft json.RawMessage `json:"aircraft"` // adsb.fi names the list "aircraft"
		}
		if err = radarGetJSON(u, &out); err != nil {
			if d := f.fail(err, time.Now()); d > 0 {
				log.Printf("radar: %s: %v, leaving it alone for %s", f.name, err, d.Round(time.Second))
			}
			continue
		}
		if len(out.Ac) == 0 && len(out.Aircraft) > 0 {
			if err = json.Unmarshal(out.Aircraft, &out.Ac); err != nil {
				continue
			}
		}
		f.good()
		var obs []radarObs
		for _, a := range out.Ac {
			if a.Lat == nil || a.Lon == nil || a.SeenPos > 60 || a.Hex == "" || distKm(lat, lon, *a.Lat, *a.Lon) > rad {
				continue
			}
			o := radarObs{Hex: strings.ToLower(a.Hex), Call: strings.TrimSpace(a.Flight), Lat: *a.Lat, Lon: *a.Lon, GS: a.GS, Track: a.Track}
			o.Type, o.Desc, o.Reg, o.Op, o.Squawk, o.Cat = a.T, a.Desc, a.Reg, a.OwnOp, a.Squawk, a.Cat
			if a.Geo != nil {
				o.Geo, o.HasGeo = int(*a.Geo), true
			}
			if v := a.BaroVR; v != nil {
				o.VR, o.HasVR = int(*v), true
			} else if v := a.GeomVR; v != nil {
				o.VR, o.HasVR = int(*v), true
			}
			if string(a.Alt) == `"ground"` {
				o.Ground = true
			} else {
				o.Alt, _ = strconv.Atoi(string(a.Alt))
			}
			obs = append(obs, o)
		}
		return obs, nil
	}
	return nil, err
}

func (r *Radar) loop() {
	log.Printf("radar: polling started")
	for {
		r.mu.Lock()
		if time.Now().After(r.lease) {
			r.polling = false
			r.mu.Unlock()
			log.Printf("radar: polling stopped (nobody looking)")
			return
		}
		r.mu.Unlock()
		lat, lon, rad := r.centre()
		obs, err := r.pollOnce(lat, lon, rad)
		r.mu.Lock()
		r.syncCentre(r.centre())
		if r.cenKey != radarKey(lat, lon, rad) {
			r.mu.Unlock() // the place changed while asking: that answer is for the old one
			continue
		}
		r.failed = err != nil
		if err == nil {
			r.got = true
			radarMerge(r.ac, obs, time.Now())
		}
		r.mu.Unlock()
		time.Sleep(radarPoll)
	}
}

// airports: from the OurAirports files (downloaded once into data/radar); none if that fails
func (r *Radar) airports(lat, lon, rad float64) []radarAirport {
	key := fmt.Sprintf("%.3f,%.3f,%.0f", lat, lon, rad)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.apWant = key
	if r.apKey == key {
		return r.apList
	}
	if r.apBusy {
		return nil // still loading (maybe for the previous place): none, never the old ones
	}
	r.apBusy = true
	go func() {
		list := r.loadAirports(lat, lon, rad)
		r.mu.Lock()
		if r.apWant == key {
			r.apKey, r.apList = key, list
		}
		r.apBusy = false
		r.mu.Unlock()
	}()
	return nil
}

func (r *Radar) loadAirports(lat, lon, rad float64) []radarAirport {
	dir := filepath.Join(r.data, "radar")
	os.MkdirAll(dir, 0o755)
	get := func(name string) string {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
		if err := radarFetch("https://davidmegginson.github.io/ourairports-data/"+name, p); err != nil {
			log.Printf("radar: %s: %v", name, err)
			return ""
		}
		return p
	}
	ap := get("airports.csv")
	if ap == "" {
		return nil
	}
	f, err := os.Open(ap)
	if err != nil {
		return nil
	}
	list := radarAirports(f, lat, lon, rad)
	f.Close()
	if rw := get("runways.csv"); rw != "" && len(list) > 0 {
		if f, err := os.Open(rw); err == nil {
			radarRunways(f, list)
			f.Close()
		}
	}
	if fq := get("airport-frequencies.csv"); fq != "" && len(list) > 0 {
		if f, err := os.Open(fq); err == nil {
			radarFreqs(f, list)
			f.Close()
		}
	}
	return list
}

func radarFetch(u, to string) error {
	rq, _ := http.NewRequest("GET", u, nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version)
	resp, err := httpc.Do(rq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := to + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 40<<20))
	f.Close()
	if err != nil || n == 0 {
		os.Remove(tmp)
		return fmt.Errorf("download failed")
	}
	return os.Rename(tmp, to)
}

type radarOut struct {
	Lat       float64        `json:"lat"`
	Lon       float64        `json:"lon"`
	RadiusKm  float64        `json:"radius_km"`
	Units     string         `json:"units"`
	Theme     string         `json:"theme"`
	NightAuto bool           `json:"night_auto"`
	OK        bool           `json:"ok"`      // false: no network answered (yet)
	Loading   bool           `json:"loading"` // no answer yet for this centre
	Now       int64          `json:"now"`
	Airports  []radarAirport `json:"airports"`
	Aircraft  []radarAcOut   `json:"aircraft"`
}

type radarAcOut struct {
	ID     string       `json:"id"`
	Call   string       `json:"call"`
	Lat    float64      `json:"lat"`
	Lon    float64      `json:"lon"`
	Alt    int          `json:"alt"`
	Ground bool         `json:"ground"`
	GS     float64      `json:"gs"`
	Track  float64      `json:"trk"`
	Age    float64      `json:"age"` // seconds since last seen
	Trail  [][2]float64 `json:"trail"`
	Type   string       `json:"type,omitempty"`
	Desc   string       `json:"desc,omitempty"`
	Reg    string       `json:"reg,omitempty"`
	Op     string       `json:"op,omitempty"`
	Sqk    string       `json:"sqk,omitempty"`
	Cat    string       `json:"cat,omitempty"`
	Geo    *int         `json:"geo,omitempty"`
	VR     *int         `json:"vr,omitempty"`
}

// Status: renews the lease (starting the polling if needed) and returns what is known
func (r *Radar) Status() radarOut {
	lat, lon, rad := r.centre()
	units := r.cfg.Get().Radar.Units
	if units != "metric" {
		units = "aviation"
	}
	now := time.Now()
	r.mu.Lock()
	r.syncCentre(lat, lon, rad)
	r.mu.Unlock()
	aps := r.airports(lat, lon, rad)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lease = now.Add(radarLease)
	if !r.polling {
		r.polling = true
		go r.loop()
	}
	out := radarOut{Lat: lat, Lon: lon, RadiusKm: rad, Units: units, Theme: r.cfg.Get().Radar.Theme, NightAuto: r.cfg.Get().Radar.NightAuto, OK: r.got && !r.failed, Loading: !r.got && !r.failed, Now: now.UnixMilli(), Airports: aps, Aircraft: []radarAcOut{}}
	if out.Airports == nil {
		out.Airports = []radarAirport{}
	}
	for _, a := range r.ac {
		o := radarAcOut{ID: a.Hex, Call: a.Call, Lat: a.Lat, Lon: a.Lon, Alt: a.Alt, Ground: a.Ground, GS: a.GS, Track: a.Track,
			Age: now.Sub(a.Seen).Seconds(), Trail: [][2]float64{},
			Type: a.Type, Desc: a.Desc, Reg: a.Reg, Op: a.Op, Sqk: a.Squawk, Cat: a.Cat}
		if a.HasGeo {
			g := a.Geo
			o.Geo = &g
		}
		if a.HasVR {
			v := a.VR
			o.VR = &v
		}
		for _, p := range a.Trail {
			o.Trail = append(o.Trail, [2]float64{p.Lat, p.Lon})
		}
		out.Aircraft = append(out.Aircraft, o)
	}
	return out
}

type radarApInfo struct {
	IATA    string      `json:"iata,omitempty"`
	City    string      `json:"city,omitempty"`
	Country string      `json:"country,omitempty"`
	ElevFt  *int        `json:"elev_ft,omitempty"`
	Rwys    []radarRwy  `json:"rwys"`
	Freqs   []radarFreq `json:"freqs"`
	Traffic int         `json:"traffic"` // aircraft within 10 km and under 1000 m
}

// AirportInfo: the details of one airport of the current list, with the traffic around it now
func (r *Radar) AirportInfo(icao string) (radarApInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.apList {
		if a.ICAO != icao {
			continue
		}
		o := radarApInfo{IATA: a.IATA, City: a.City, Country: a.Country, Rwys: a.Rwys, Freqs: a.Freqs}
		if a.HasElev {
			e := a.ElevFt
			o.ElevFt = &e
		}
		if o.Rwys == nil {
			o.Rwys = []radarRwy{}
		}
		if o.Freqs == nil {
			o.Freqs = []radarFreq{}
		}
		now := time.Now()
		for _, p := range r.ac {
			if now.Sub(p.Seen) <= radarExpire && (p.Ground || float64(p.Alt)*0.3048 < 1000) && distKm(a.Lat, a.Lon, p.Lat, p.Lon) <= 10 {
				o.Traffic++
			}
		}
		return o, true
	}
	return radarApInfo{}, false
}

// the operator and route of one aircraft, looked up (adsbdb) only when someone taps it; kept 30 minutes
type radarInfo struct {
	Known    bool   `json:"known"`
	Operator string `json:"operator"`
	From     string `json:"from"`
	To       string `json:"to"`
	at       time.Time
}

var (
	radarInfoMu    sync.Mutex
	radarInfoCache = map[string]radarInfo{}
	radarCallRe    = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)
)

// routePlausible: the plane is roughly on the way from one end to the other (detour at most 25% plus 150 km)
func routePlausible(from, to *Airport, lat, lon float64) bool {
	if from == nil || to == nil || (from.Lat == 0 && from.Lon == 0) || (to.Lat == 0 && to.Lon == 0) {
		return true // nothing to check against
	}
	direct := distKm(from.Lat, from.Lon, to.Lat, to.Lon)
	via := distKm(from.Lat, from.Lon, lat, lon) + distKm(lat, lon, to.Lat, to.Lon)
	return via <= direct*1.25+150
}

var (
	airlineMu    sync.Mutex
	airlineCache = map[string]string{}
)

// airlineName: the operator from the callsign's three-letter airline prefix (THY3KC: Turkish Airlines); "" if unknown
func airlineName(call string) string {
	if len(call) < 4 || !isLetters(call[:3]) {
		return ""
	}
	p := call[:3]
	airlineMu.Lock()
	n, ok := airlineCache[p]
	airlineMu.Unlock()
	if ok {
		return n
	}
	var out struct {
		Response json.RawMessage `json:"response"`
	}
	if err := getJSON("https://api.adsbdb.com/v0/airline/"+p, &out); err != nil && !strings.Contains(err.Error(), "404") {
		return "" // a network failure: try again next time
	}
	var list []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(out.Response, &list) == nil && len(list) > 0 {
		n = list[0].Name
	}
	airlineMu.Lock()
	airlineCache[p] = n
	airlineMu.Unlock()
	return n
}

func isLetters(s string) bool {
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

func radarAirportName(a *Airport) string {
	if a == nil {
		return ""
	}
	if a.IATA != "" {
		return strings.TrimSpace(a.Name + " (" + a.IATA + ")")
	}
	return a.Name
}

func (r *Radar) Info(hex, call string) radarInfo {
	call = strings.ToUpper(strings.TrimSpace(call))
	if !radarCallRe.MatchString(call) {
		return radarInfo{}
	}
	key := strings.ToLower(hex) + "|" + call
	radarInfoMu.Lock()
	if v, ok := radarInfoCache[key]; ok && time.Since(v.at) < 30*time.Minute {
		radarInfoMu.Unlock()
		return v
	}
	radarInfoMu.Unlock()
	v := radarInfo{at: time.Now()}
	if fr, err := lookupRoute(call); err == nil && fr != nil {
		v.Known, v.Operator = true, fr.airline
		r.mu.Lock()
		a := r.ac[strings.ToLower(hex)]
		var lat, lon float64
		if a != nil {
			lat, lon = a.Lat, a.Lon
		}
		r.mu.Unlock()
		if a == nil || routePlausible(fr.from, fr.to, lat, lon) { // flight numbers get reused: a route far off the plane is someone else's
			v.From, v.To = radarAirportName(fr.from), radarAirportName(fr.to)
		}
	} else if err != nil && err != errUnknownFlight {
		return radarInfo{} // a network failure is not cached
	}
	if v.Operator == "" {
		v.Operator = airlineName(call)
	}
	radarInfoMu.Lock()
	if len(radarInfoCache) > 500 {
		radarInfoCache = map[string]radarInfo{}
	}
	radarInfoCache[key] = v
	radarInfoMu.Unlock()
	return v
}
