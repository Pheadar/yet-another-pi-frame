package main

import (
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRadarTrailAndExpiry(t *testing.T) {
	m := map[string]*radarAc{}
	t0 := time.Now()
	obs := func(lat float64) []radarObs {
		return []radarObs{{Hex: "abc123", Call: "TAP1", Lat: lat, Lon: -9, Alt: 30000, GS: 400, Track: 90}}
	}
	for i := 0; i < 14; i++ { // a poll every 30 s for 6.5 min
		radarMerge(m, obs(38+float64(i)/100), t0.Add(time.Duration(i)*30*time.Second))
	}
	a := m["abc123"]
	if a == nil || len(a.Trail) != 13 { // only the point 6.5 min old is cut: 30 s..390 s stay
		t.Fatalf("trail: %+v", a)
	}
	// seen again 59 s later: still there; 61 s without a sighting: gone
	radarMerge(m, nil, t0.Add(390*time.Second+59*time.Second))
	if m["abc123"] == nil {
		t.Fatal("dropped too early")
	}
	radarMerge(m, nil, t0.Add(390*time.Second+61*time.Second))
	if m["abc123"] != nil {
		t.Fatal("not dropped")
	}
}

func TestRadarAirportFilter(t *testing.T) {
	csv := `id,ident,type,name,latitude_deg,longitude_deg,elevation_ft,iso_country,municipality,iata_code
1,LPPT,large_airport,Lisbon,38.7813,-9.1359,374,PT,Lisbon,LIS
2,LPCS,medium_airport,Cascais,38.7242,-9.3553,,PT,Cascais,
3,LPXX,small_airport,Tiny field,38.80,-9.20,10,PT,X,
4,LEMD,large_airport,Madrid,40.4719,-3.5626,1998,ES,Madrid,MAD
`
	aps := radarAirports(strings.NewReader(csv), 38.72, -9.14, 50)
	if len(aps) != 2 || aps[0].ICAO != "LPPT" || !aps[0].Big || aps[1].Big {
		t.Fatalf("airports: %+v", aps)
	}
	if a := aps[0]; a.IATA != "LIS" || a.City != "Lisbon" || a.Country != "PT" || !a.HasElev || a.ElevFt != 374 || aps[1].HasElev || aps[1].IATA != "" {
		t.Fatalf("details: %+v %+v", aps[0], aps[1])
	}
	rw := "airport_ident,length_ft,surface,closed,le_ident,le_latitude_deg,le_longitude_deg,he_ident,he_latitude_deg,he_longitude_deg\n" +
		"LPPT,12467,ASP,0,03,38.77,-9.13,21,38.80,-9.12\n" +
		"LPPT,5000,GRS,1,10,38.77,-9.13,28,38.80,-9.12\n" +
		"LEMD,10000,ASP,0,18,40,-3,36,40.1,-3\n"
	radarRunways(strings.NewReader(rw), aps)
	if len(aps[0].Rwy) != 2 || len(aps[1].Rwy) != 0 {
		t.Fatalf("runways: %+v", aps)
	}
	if r := aps[0].Rwys; len(r) != 1 || r[0].Id != "03/21" || r[0].LenFt != 12467 || r[0].Surface != "asphalt" {
		t.Fatalf("runway details (closed ones left out): %+v", aps[0].Rwys)
	}
	fq := "id,airport_ref,airport_ident,type,description,frequency_mhz\n" +
		"1,1,LPPT,TWR,Lisbon Tower,118.1\n2,1,LPPT,TWR,again,118.1\n3,1,LPPT,ATIS,ATIS,122.8\n4,1,LPPT,CTAF,x,123\n5,1,LEMD,TWR,x,118\n6,2,LPCS,APP,Lisboa,119.1\n"
	radarFreqs(strings.NewReader(fq), aps)
	if f := aps[0].Freqs; len(f) != 2 || f[0].Type != "TWR" || f[0].MHz != "118.1" || f[1].Type != "ATIS" {
		t.Fatalf("freqs: %+v", aps[0].Freqs)
	}
	if f := aps[1].Freqs; len(f) != 1 || f[0].Type != "APP" {
		t.Fatalf("freqs: %+v", aps[1].Freqs)
	}
	if radarAirports(strings.NewReader("garbage"), 0, 0, 10) != nil {
		t.Fatal("bad csv")
	}
}

func TestRadarSurface(t *testing.T) {
	for in, want := range map[string]string{"ASP": "asphalt", "Asphalt": "asphalt", "CON": "concrete", "GRS": "grass", "grass": "grass", "GVL": "gravel", "Gravel": "gravel", "WATER": "", "": ""} {
		if got := radarSurface(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestRadarBackoff(t *testing.T) {
	st := func(code int, ra time.Duration) error { return &radarStatusErr{Code: code, RetryAfter: ra} }
	if d := radarBackoff(st(500, 0), 0); d != 0 {
		t.Fatalf("500: %v", d)
	}
	if d := radarBackoff(st(429, 90*time.Second), 0); d != 90*time.Second {
		t.Fatalf("Retry-After: %v", d)
	}
	if d := radarBackoff(&radarBadBody{io.EOF}, 0); d != 30*time.Second {
		t.Fatalf("empty body: %v", d)
	}
	f := radarFeed{name: "x"}
	now := time.Unix(1000, 0)
	var got []time.Duration
	for i := 0; i < 6; i++ {
		got = append(got, f.fail(st(429, 0), now))
	}
	want := []time.Duration{60 * time.Second, 120 * time.Second, 240 * time.Second, 480 * time.Second, 600 * time.Second, 600 * time.Second}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("schedule %v, want %v", got, want)
		}
	}
	if !f.until.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("until %v", f.until)
	}
	f.good()
	if d := f.fail(st(503, 0), now); d != 60*time.Second {
		t.Fatalf("after success: %v", d)
	}
	if d := radarBackoff(errors.New("timeout"), 0); d != 0 {
		t.Fatalf("network error: %v", d)
	}
	if d := radarRetryAfter("120", now); d != 2*time.Minute {
		t.Fatalf("seconds: %v", d)
	}
	if d := radarRetryAfter(now.Add(time.Minute).UTC().Format(http.TimeFormat), now); d < 59*time.Second || d > 61*time.Second {
		t.Fatalf("date: %v", d)
	}
}

func TestCleanMenu(t *testing.T) {
	got := cleanMenu([]string{"radar", "x", "pause", "radar"})
	if len(got) != 2 || got[0] != "radar" || got[1] != "pause" {
		t.Fatalf("%v", got)
	}
	for _, id := range defaultConfig().Slideshow.Menu {
		if id == "radar" {
			t.Fatal("radar in default menu")
		}
	}
}

func TestMarchingSquaresCone(t *testing.T) {
	const n = 41
	g := make([]float32, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			g[y*n+x] = float32(20 - math.Hypot(float64(x-20), float64(y-20))) // a peak of 20 at the middle
		}
	}
	lines := marchingSquares(g, n, n, 10) // the circle of radius 10
	if len(lines) != 1 {
		t.Fatalf("want one loop, got %d", len(lines))
	}
	l := lines[0]
	if l[0] != l[len(l)-1] {
		t.Fatal("loop not closed")
	}
	for _, p := range l {
		if d := math.Hypot(p.X-20, p.Y-20); math.Abs(d-10) > 0.3 {
			t.Fatalf("point off the circle: %v (r=%.2f)", p, d)
		}
	}
	if len(marchingSquares(g, n, n, 50)) != 0 {
		t.Fatal("level above the peak should give nothing")
	}
	s := simplifyLine(l, 0.3)
	if len(s) >= len(l) || len(s) < 8 {
		t.Fatalf("simplify %d -> %d", len(l), len(s))
	}
}

func TestSimplifyLine(t *testing.T) {
	p := []gpt{{0, 0}, {1, 0.01}, {2, -0.01}, {3, 0}, {3, 5}}
	s := simplifyLine(p, 0.1)
	if len(s) != 3 || s[1] != (gpt{3, 0}) {
		t.Fatalf("got %v", s)
	}
	if terInterval(30) > 5 || terInterval(2000) != 250 || terInterval(5) != 5 {
		t.Fatalf("interval %d %d", terInterval(2000), terInterval(30))
	}
}

func TestRadarCentreFallback(t *testing.T) {
	var c Config
	c.Weather.Lat, c.Weather.Lon = 38.7, -9.1
	c.Radar.RadiusKm = 300
	if la, lo, r := radarCentre(c); la != 38.7 || lo != -9.1 || r != 250 {
		t.Fatalf("fallback: %v %v %v", la, lo, r)
	}
	c.Radar.Lat, c.Radar.Lon = 41.1, -8.6
	if la, lo, _ := radarCentre(c); la != 41.1 || lo != -8.6 {
		t.Fatalf("own place: %v %v", la, lo)
	}
}

func TestRadarMergeKeepsExtra(t *testing.T) {
	m := map[string]*radarAc{}
	radarMerge(m, []radarObs{{Hex: "a1", Lat: 1, Lon: 1, Extra: Extra{Type: "B738", VR: -500, HasVR: true}}}, time.Now())
	if a := m["a1"]; a.Type != "B738" || !a.HasVR || a.VR != -500 {
		t.Fatalf("%+v", a.Extra)
	}
	if (&Radar{}).Info("a1", "bad call!").Known {
		t.Fatal("bad callsign should not be looked up")
	}
}

func TestRadarCentreChangeClears(t *testing.T) {
	r := &Radar{ac: map[string]*radarAc{"abc": {Hex: "abc"}}, got: true, apKey: "x", apList: []radarAirport{{ICAO: "LPPT"}}}
	r.syncCentre(38.7, -9.1, 50)
	if len(r.ac) != 0 || r.got || r.apList != nil {
		t.Fatalf("first centre should reset: %+v", r)
	}
	r.ac["abc"], r.got = &radarAc{Hex: "abc"}, true
	r.syncCentre(38.7, -9.1, 50)
	if len(r.ac) != 1 || !r.got {
		t.Fatal("same centre must keep the tracks")
	}
	r.syncCentre(44.4, 26.1, 50)
	if len(r.ac) != 0 || r.got {
		t.Fatal("new centre must clear the tracks")
	}
}

func TestRoutePlausible(t *testing.T) {
	bll := &Airport{Name: "Billund", Lat: 55.74, Lon: 9.15}
	cph := &Airport{Name: "Copenhagen", Lat: 55.62, Lon: 12.66}
	lis := &Airport{Name: "Lisbon", Lat: 38.77, Lon: -9.13}
	if routePlausible(bll, cph, 38.7, -9.1) { // over Lisbon: not Billund to Copenhagen
		t.Error("a short Danish hop accepted over Portugal")
	}
	if !routePlausible(lis, cph, 44.0, -1.5) { // Bay of Biscay: on the way
		t.Error("an on-route plane rejected")
	}
	if !routePlausible(nil, cph, 0, 0) {
		t.Error("no airport to check should pass")
	}
}
