package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// a flight seen at the gate, then flying, then low and slow near the destination
func TestFlightLifecycle(t *testing.T) {
	tr := newTracker(nil, nil)
	lis, lhr := &Airport{"Lisbon", "LIS", 38.78, -9.14}, &Airport{"London", "LHR", 51.47, -0.46}
	s := &FlightStatus{State: "waiting", route: &flightRoute{"TAP1350", "TAP", lis, lhr}}
	now := time.Now().UnixMilli()
	if tr.update(s, &FlightPos{38.78, -9.14, 0, 10, 0, now}); s.State != "waiting" {
		t.Fatalf("taxiing: %s", s.State)
	}
	tr.update(s, &FlightPos{42, -7, 35000, 450, 20, now})
	if s.State != "airborne" || len(s.Path) != 2 {
		t.Fatalf("flying: %s %v", s.State, s.Path)
	}
	tr.update(s, nil) // out of coverage over the sea: still flying
	if s.State != "airborne" {
		t.Fatalf("lost mid-way: %s", s.State)
	}
	tr.update(s, &FlightPos{51.46, -0.5, 300, 70, 270, now})
	if s.State != "landed" || s.Landed == 0 {
		t.Fatalf("landing: %s", s.State)
	}
}

func TestCleanEvents(t *testing.T) {
	c := defaultConfig()
	c.Calendar.Events = []CalEvent{{Title: " Birthday ", Date: "2026-12-25", Yearly: true}}
	c.Flights.List = []Flight{{Number: "tp 1350", Date: "2026-12-20"}}
	if err := cleanEvents(c); err != nil || c.Flights.List[0].Number != "TP1350" || c.Calendar.Events[0].ID == "" || c.Calendar.Events[0].Title != "Birthday" {
		t.Fatalf("%v %+v %+v", err, c.Flights.List, c.Calendar.Events)
	}
	for _, bad := range []Flight{{Number: "HELLO", Date: "2026-12-20"}, {Number: "TP1350", Date: "20/12/2026"}} {
		c.Flights.List = []Flight{bad}
		if cleanEvents(c) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	c.Flights.List = nil
	c.Calendar.Events = []CalEvent{{Title: "x", Date: "2026-12-25", Time: "25:00"}}
	if cleanEvents(c) == nil {
		t.Error("accepted 25:00")
	}
}

// AviationStack: only that day's flight counts; local times read in the airport's zone;
// the next lookup comes before departure; soon 30 min before
func TestSchedule(t *testing.T) {
	cph, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Skip("no time zone data")
	}
	dep := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	day := dep.Format("2006-01-02")
	wall := func(x time.Time) string { return x.In(cph).Format("2006-01-02T15:04:05") + "+00:00" }
	status := "scheduled"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("access_key") != "k" || r.URL.Query().Get("flight_iata") != "TP1350" {
			http.Error(w, "no", 401)
			return
		}
		fmt.Fprintf(w, `{"data":[{"flight_date":"1999-01-01","flight":{"iata":"TP1350"},"departure":{"scheduled":"1999-01-01T10:00:00+00:00"}},
			{"flight_date":"%s","flight_status":"%s","flight":{"iata":"TP1350"},
			 "departure":{"timezone":"Europe/Copenhagen","scheduled":"%s","estimated":"%s","delay":15},
			 "arrival":{"timezone":"Europe/Copenhagen","scheduled":"%s","delay":null}}]}`,
			day, status, wall(dep.Add(-15*time.Minute)), wall(dep), wall(dep.Add(3*time.Hour)))
	}))
	defer srv.Close()
	schedURL = srv.URL
	tr := newTracker(nil, nil)
	s := &FlightStatus{Number: "TP1350", Date: day, State: "waiting"}
	if !tr.schedule(s, "k") || s.Sched == nil || !s.Sched.departure().Equal(dep) || s.Sched.DepDelay != 15 || s.Sched.Arr != dep.Add(3*time.Hour).UnixMilli() {
		t.Fatalf("schedule: %+v", s.Sched)
	}
	if want := dep.Add(-90 * time.Minute); !s.next.Equal(want) {
		t.Fatalf("next lookup %v, want %v", s.next, want)
	}
	if departingSoon(s.Sched, dep.Add(-31*time.Minute)) || !departingSoon(s.Sched, dep.Add(-29*time.Minute)) ||
		!departingSoon(s.Sched, dep.Add(time.Hour)) || departingSoon(s.Sched, dep.Add(4*time.Hour)) || departingSoon(nil, dep) {
		t.Fatal("departingSoon window")
	}
	status = "cancelled"
	if tr.schedule(s, "k"); s.State != "cancelled" {
		t.Fatalf("state %s", s.State)
	}
	if s2 := (&FlightStatus{Number: "TP1350", Date: "2000-01-01"}); tr.schedule(s2, "k") || s2.Sched != nil {
		t.Fatal("another day's flight matched")
	}
	if s3 := (&FlightStatus{Number: "TP1350", Date: day}); tr.schedule(s3, "bad") || time.Until(s3.next) > 61*time.Minute {
		t.Fatal("error should retry in an hour")
	}
}

// A codeshare number (TP6453 is TK1759): the operating flight's entry, its plane, and the airports' clocks
// (Istanbul 13:00 is 10:00 UTC); found by schedule alone, it flies after departure and lands when due
func TestScheduleCodeshare(t *testing.T) {
	if _, err := time.LoadLocation("Europe/Istanbul"); err != nil {
		t.Skip("no time zone data")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"flight_date":"2026-12-11","flight_status":"active","flight":{"iata":"TP6453","codeshared":{"flight_iata":"tk1759"}},"aircraft":{"icao24":"4BAACF"},
			 "departure":{"timezone":"Europe/Istanbul","scheduled":"2026-12-11T13:00:00+00:00"},"arrival":{"timezone":"Europe/Lisbon","scheduled":"2026-12-11T15:10:00+00:00"}}]}`)
	}))
	defer srv.Close()
	schedURL = srv.URL
	tr := newTracker(nil, nil)
	s := &FlightStatus{Number: "TP6453", Date: "2026-12-11", State: "waiting"}
	if !tr.schedule(s, "k") {
		t.Fatal("codeshare not matched")
	}
	sc := s.Sched
	if sc.Dep != time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC).UnixMilli() || sc.DepOff != 180 || sc.ArrOff != 0 || sc.Hex != "4baacf" || sc.Op != "TK1759" {
		t.Fatalf("%+v", sc)
	}
	s.route = &flightRoute{"THY1759", "Turkish", &Airport{"Istanbul", "IST", 41.26, 28.74}, &Airport{"Lisbon", "LIS", 38.78, -9.14}}
	dep := time.UnixMilli(sc.Dep)
	if tr.bySchedule(s, dep.Add(10*time.Minute)) || !tr.bySchedule(s, dep.Add(20*time.Minute)) || s.State != "airborne" {
		t.Fatalf("by schedule: %s", s.State)
	}
	if !tr.bySchedule(s, time.UnixMilli(sc.Arr).Add(11*time.Minute)) || s.State != "landed" {
		t.Fatalf("landing by schedule: %s", s.State)
	}
	// found by its transponder: over Greece heading west is this flight; an inbound leg heading east is not
	s.State = "waiting"
	if !tr.onRoute(s, &FlightPos{Lat: 39.5, Lon: 21, Track: 270}, dep) || tr.onRoute(s, &FlightPos{Lat: 39.5, Lon: 21, Track: 90}, dep) ||
		tr.onRoute(s, &FlightPos{Lat: 39.5, Lon: 21, Track: 270}, dep.Add(-time.Hour)) {
		t.Fatal("onRoute")
	}
}

func TestFinished(t *testing.T) {
	arr := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		status string
		after  time.Duration
		want   bool
	}{{"landed", -time.Hour, false}, {"landed", time.Minute, true}, {"scheduled", time.Hour, false}, {"scheduled", 4 * time.Hour, true}} {
		sc := &Schedule{Arr: arr.UnixMilli(), Status: c.status}
		if got := finished(sc, arr.Add(c.after)); got != c.want {
			t.Errorf("%s %v: finished = %v, want %v", c.status, c.after, got, c.want)
		}
	}
	if finished(nil, arr) {
		t.Error("no schedule: finished")
	}
}

func TestStale(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if stale("2026-01-02", nil, day.Add(26*time.Hour)) {
		t.Error("late on its own night: stale")
	}
	if !stale("2026-01-02", nil, day.Add(36*time.Hour)) {
		t.Error("next day with no schedule: not stale")
	}
	if stale("2026-01-02", &Schedule{Arr: day.Add(40 * time.Hour).UnixMilli()}, day.Add(36*time.Hour)) {
		t.Error("still due to arrive: stale")
	}
}
