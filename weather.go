package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Open-Meteo: free, no API key.
var httpc = &http.Client{Timeout: 20 * time.Second}

type Weather struct {
	Temp    float64    `json:"temp"`
	Code    int        `json:"code"`
	IsDay   bool       `json:"is_day"`
	Max     float64    `json:"max"`
	Min     float64    `json:"min"`
	Rain    int        `json:"rain"`     // precipitation probability max, %
	Wind    float64    `json:"wind"`     // m/s
	WindDir int        `json:"wind_dir"` // degrees the wind comes from
	Units   string     `json:"units"`
	Place   string     `json:"place"`
	Updated int64      `json:"updated"`
	Extra   []*Weather `json:"extra,omitempty"`
}

type Spot struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

type cached struct {
	w  *Weather
	at time.Time
}

type WeatherCache struct {
	mu sync.Mutex
	m  map[string]cached
}

// Get returns the main place's weather, with the extra places in Extra.
func (wc *WeatherCache) Get(c Config) (*Weather, error) {
	if c.Weather.Place == "" && c.Weather.Lat == 0 && c.Weather.Lon == 0 {
		return nil, errors.New("no_place")
	}
	main, err := wc.get(Spot{c.Weather.Place, c.Weather.Lat, c.Weather.Lon}, c.Weather.Units)
	if err != nil {
		return nil, err
	}
	out := *main
	out.Extra = []*Weather{}
	for _, s := range c.Weather.Extra[:min(len(c.Weather.Extra), 2)] {
		if w, err := wc.get(s, c.Weather.Units); err == nil {
			out.Extra = append(out.Extra, w)
		}
	}
	return &out, nil
}

func (wc *WeatherCache) get(s Spot, units string) (*Weather, error) {
	key := fmt.Sprintf("%.3f,%.3f,%s", s.Lat, s.Lon, units)
	wc.mu.Lock()
	defer wc.mu.Unlock()
	if wc.m == nil {
		wc.m = map[string]cached{}
	}
	old, ok := wc.m[key]
	if ok && time.Since(old.at) < 15*time.Minute {
		w := *old.w
		w.Place = s.Name
		return &w, nil
	}
	q := url.Values{}
	q.Set("latitude", fmt.Sprint(s.Lat))
	q.Set("longitude", fmt.Sprint(s.Lon))
	q.Set("current", "temperature_2m,weather_code,is_day,wind_speed_10m,wind_direction_10m")
	q.Set("wind_speed_unit", "ms")
	q.Set("daily", "temperature_2m_max,temperature_2m_min,precipitation_probability_max")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "1")
	if units == "fahrenheit" {
		q.Set("temperature_unit", "fahrenheit")
	}
	var r struct {
		Current struct {
			T    float64 `json:"temperature_2m"`
			Code int     `json:"weather_code"`
			Day  int     `json:"is_day"`
			Wind float64 `json:"wind_speed_10m"`
			Dir  int     `json:"wind_direction_10m"`
		} `json:"current"`
		Daily struct {
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []int     `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := getJSON("https://api.open-meteo.com/v1/forecast?"+q.Encode(), &r); err != nil {
		if ok {
			w := *old.w // stale is better than nothing
			w.Place = s.Name
			return &w, nil
		}
		return nil, err
	}
	w := &Weather{Temp: r.Current.T, Code: r.Current.Code, IsDay: r.Current.Day == 1,
		Wind: r.Current.Wind, WindDir: r.Current.Dir, Units: units, Place: s.Name, Updated: time.Now().Unix()}
	if len(r.Daily.Max) > 0 {
		w.Max, w.Min = r.Daily.Max[0], r.Daily.Min[0]
	}
	if len(r.Daily.Rain) > 0 {
		w.Rain = r.Daily.Rain[0]
	}
	if len(wc.m) > 20 { // places removed from the settings
		clear(wc.m)
	}
	wc.m[key] = cached{w, time.Now()}
	return w, nil
}

type Place struct {
	Name    string  `json:"name"`
	Admin   string  `json:"admin1"`
	Country string  `json:"country"`
	Lat     float64 `json:"latitude"`
	Lon     float64 `json:"longitude"`
	TZ      string  `json:"timezone"`
}

func searchPlaces(name, lang string) ([]Place, error) {
	var r struct {
		Results []Place `json:"results"`
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?count=8&language=" + url.QueryEscape(lang) + "&name=" + url.QueryEscape(name)
	err := getJSON(u, &r)
	return r.Results, err
}

// ---------- forecast page: next 24 h hourly + 7 days ----------

type Hour struct {
	Time  string  `json:"time"` // local, 2006-01-02T15:04
	Temp  float64 `json:"temp"`
	Code  int     `json:"code"`
	IsDay bool    `json:"is_day"`
	Rain  int     `json:"rain"`
}

type Day struct {
	Date    string  `json:"date"`
	Code    int     `json:"code"`
	Max     float64 `json:"max"`
	Min     float64 `json:"min"`
	Rain    int     `json:"rain"`
	Wind    float64 `json:"wind"` // m/s
	Sunrise string  `json:"sunrise"`
	Sunset  string  `json:"sunset"`
}

type Forecast struct {
	Place    string  `json:"place"`
	Units    string  `json:"units"`
	Temp     float64 `json:"temp"`
	Feels    float64 `json:"feels"`
	Humidity int     `json:"humidity"`
	Wind     float64 `json:"wind"`     // m/s
	WindDir  int     `json:"wind_dir"` // degrees the wind comes from
	Code     int     `json:"code"`
	IsDay    bool    `json:"is_day"`
	Hours    []Hour  `json:"hours"`
	Days     []Day   `json:"days"`
}

var fcCache = struct {
	sync.Mutex
	m map[string]cachedFc
}{m: map[string]cachedFc{}}

type cachedFc struct {
	f  *Forecast
	at time.Time
}

func getForecast(s Spot, units string) (*Forecast, error) {
	key := fmt.Sprintf("%.3f,%.3f,%s", s.Lat, s.Lon, units)
	fcCache.Lock()
	defer fcCache.Unlock()
	if c, ok := fcCache.m[key]; ok && time.Since(c.at) < 30*time.Minute {
		f := *c.f
		f.Place = s.Name
		return &f, nil
	}
	q := url.Values{}
	q.Set("latitude", fmt.Sprint(s.Lat))
	q.Set("longitude", fmt.Sprint(s.Lon))
	q.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,wind_direction_10m,weather_code,is_day")
	q.Set("wind_speed_unit", "ms")
	q.Set("hourly", "temperature_2m,weather_code,precipitation_probability,is_day")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,wind_speed_10m_max,sunrise,sunset")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "7")
	q.Set("forecast_hours", "24")
	if units == "fahrenheit" {
		q.Set("temperature_unit", "fahrenheit")
	}
	var r struct {
		Current struct {
			T     float64 `json:"temperature_2m"`
			Feels float64 `json:"apparent_temperature"`
			Hum   int     `json:"relative_humidity_2m"`
			Wind  float64 `json:"wind_speed_10m"`
			Dir   int     `json:"wind_direction_10m"`
			Code  int     `json:"weather_code"`
			Day   int     `json:"is_day"`
		} `json:"current"`
		Hourly struct {
			Time []string  `json:"time"`
			T    []float64 `json:"temperature_2m"`
			Code []int     `json:"weather_code"`
			Rain []*int    `json:"precipitation_probability"`
			Day  []int     `json:"is_day"`
		} `json:"hourly"`
		Daily struct {
			Time    []string  `json:"time"`
			Code    []int     `json:"weather_code"`
			Max     []float64 `json:"temperature_2m_max"`
			Min     []float64 `json:"temperature_2m_min"`
			Rain    []*int    `json:"precipitation_probability_max"`
			Wind    []float64 `json:"wind_speed_10m_max"`
			Sunrise []string  `json:"sunrise"`
			Sunset  []string  `json:"sunset"`
		} `json:"daily"`
	}
	if err := getJSON("https://api.open-meteo.com/v1/forecast?"+q.Encode(), &r); err != nil {
		if c, ok := fcCache.m[key]; ok {
			return c.f, nil
		}
		log.Printf("weather: forecast: %v", err)
		return nil, err
	}
	at := func(p []*int, i int) int {
		if i < len(p) && p[i] != nil {
			return *p[i]
		}
		return 0
	}
	f := &Forecast{Place: s.Name, Units: units, Temp: r.Current.T, Feels: r.Current.Feels, Humidity: r.Current.Hum,
		Wind: r.Current.Wind, WindDir: r.Current.Dir, Code: r.Current.Code, IsDay: r.Current.Day == 1, Hours: []Hour{}, Days: []Day{}}
	h := r.Hourly
	for i := 0; i < len(h.Time) && i < len(h.T) && i < len(h.Code) && i < len(h.Day); i++ {
		f.Hours = append(f.Hours, Hour{h.Time[i], h.T[i], h.Code[i], h.Day[i] == 1, at(h.Rain, i)})
	}
	d := r.Daily
	for i := 0; i < len(d.Time) && i < len(d.Code) && i < len(d.Max) && i < len(d.Min) && i < len(d.Wind) && i < len(d.Sunrise) && i < len(d.Sunset); i++ {
		f.Days = append(f.Days, Day{d.Time[i], d.Code[i], d.Max[i], d.Min[i], at(d.Rain, i), d.Wind[i], d.Sunrise[i], d.Sunset[i]})
	}
	if len(fcCache.m) > 20 {
		clear(fcCache.m)
	}
	fcCache.m[key] = cachedFc{f, time.Now()}
	return f, nil
}
