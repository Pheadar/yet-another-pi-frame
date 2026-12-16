package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Faint terrain contours behind the radar: AWS Terrarium elevation tiles -> marching squares -> simplified lines.

type terLevel struct {
	M     int         `json:"m"`
	Coast bool        `json:"coast,omitempty"`
	Lines [][]float64 `json:"lines"` // each line: lat,lon,lat,lon,...
}

type terOut struct {
	Ready  bool       `json:"ready"`
	Key    string     `json:"key"`
	Levels []terLevel `json:"levels"`
}

type gpt struct{ X, Y float64 }

// marchingSquares: the polylines where the grid (w*h, row-major) crosses level. Closed loops repeat their first point.
func marchingSquares(g []float32, w, h int, level float64) [][]gpt {
	lv := float32(level)
	above := func(x, y int) bool { return g[y*w+x] >= lv }
	// an edge point is identified by (x,y,dir): dir 0 = between (x,y) and (x+1,y), 1 = between (x,y) and (x,y+1)
	type ek struct{ x, y, d int }
	pos := func(e ek) gpt {
		x0, y0, x1, y1 := e.x, e.y, e.x, e.y
		if e.d == 0 {
			x1++
		} else {
			y1++
		}
		a, b := float64(g[y0*w+x0]), float64(g[y1*w+x1])
		t := 0.5
		if b != a {
			t = (level - a) / (b - a)
		}
		return gpt{float64(x0) + t*float64(x1-x0), float64(y0) + t*float64(y1-y0)}
	}
	adj := map[ek][]ek{}
	link := func(a, b ek) { adj[a] = append(adj[a], b); adj[b] = append(adj[b], a) }
	for y := 0; y+1 < h; y++ {
		for x := 0; x+1 < w; x++ {
			tl, tr, br, bl := above(x, y), above(x+1, y), above(x+1, y+1), above(x, y+1)
			n := 0
			for _, b := range []bool{tl, tr, br, bl} {
				if b {
					n++
				}
			}
			if n == 0 || n == 4 {
				continue
			}
			top, right, bottom, left := ek{x, y, 0}, ek{x + 1, y, 1}, ek{x, y + 1, 0}, ek{x, y, 1}
			switch {
			case tl == tr && tr == br: // only bl differs
				link(left, bottom)
			case tr == br && br == bl: // only tl
				link(left, top)
			case br == bl && bl == tl: // only tr
				link(top, right)
			case bl == tl && tl == tr: // only br
				link(right, bottom)
			case tl == tr: // top vs bottom
				link(left, right)
			case tr == br: // left vs right
				link(top, bottom)
			default: // saddle: the centre value decides which corners join
				c := (g[y*w+x] + g[y*w+x+1] + g[(y+1)*w+x+1] + g[(y+1)*w+x]) / 4
				if (c >= lv) == tl {
					link(left, bottom)
					link(top, right)
				} else {
					link(left, top)
					link(right, bottom)
				}
			}
		}
	}
	used := map[ek]bool{}
	var out [][]gpt
	walk := func(start ek) []gpt {
		line := []gpt{pos(start)}
		used[start] = true
		prev, cur := start, start
		for {
			var next ek
			found := false
			for _, n := range adj[cur] {
				if n != prev && !used[n] {
					next, found = n, true
					break
				}
			}
			if !found {
				// a closed loop returns to the start
				for _, n := range adj[cur] {
					if n == start && n != prev {
						line = append(line, pos(start))
					}
				}
				return line
			}
			used[next] = true
			line = append(line, pos(next))
			prev, cur = cur, next
		}
	}
	// open lines first (they begin at an edge point with one neighbour), then the loops
	keys := make([]ek, 0, len(adj))
	for k := range adj {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.y != b.y {
			return a.y < b.y
		}
		if a.x != b.x {
			return a.x < b.x
		}
		return a.d < b.d
	})
	for _, k := range keys {
		if !used[k] && len(adj[k]) == 1 {
			out = append(out, walk(k))
		}
	}
	for _, k := range keys {
		if !used[k] {
			out = append(out, walk(k))
		}
	}
	return out
}

// simplifyLine: Douglas-Peucker with tolerance tol (same units as the points)
func simplifyLine(p []gpt, tol float64) []gpt {
	if len(p) < 3 {
		return p
	}
	keep := make([]bool, len(p))
	keep[0], keep[len(p)-1] = true, true
	type seg struct{ a, b int }
	st := []seg{{0, len(p) - 1}}
	for len(st) > 0 {
		s := st[len(st)-1]
		st = st[:len(st)-1]
		best, bi := -1.0, -1
		for i := s.a + 1; i < s.b; i++ {
			if d := segDist(p[i], p[s.a], p[s.b]); d > best {
				best, bi = d, i
			}
		}
		if bi >= 0 && best > tol {
			keep[bi] = true
			st = append(st, seg{s.a, bi}, seg{bi, s.b})
		}
	}
	out := make([]gpt, 0, len(p))
	for i, k := range keep {
		if k {
			out = append(out, p[i])
		}
	}
	return out
}

func segDist(p, a, b gpt) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l := dx*dx + dy*dy
	if l == 0 {
		return math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l))
	return math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy))
}

// terInterval: a round contour spacing giving about 6-10 levels over the range
func terInterval(maxElev float64) int {
	for _, iv := range []int{5, 10, 20, 25, 50, 100, 200, 250, 500, 1000, 2000} {
		if maxElev/float64(iv) <= 9 {
			return iv
		}
	}
	return 2000
}

func tileXY(lat, lon float64, z int) (float64, float64) {
	n := math.Exp2(float64(z))
	x := (lon + 180) / 360 * n
	s := math.Sin(lat * math.Pi / 180)
	y := (0.5 - math.Log((1+s)/(1-s))/(4*math.Pi)) * n
	return x, y
}

func tileLatLon(x, y float64, z int) (float64, float64) {
	n := math.Exp2(float64(z))
	lon := x/n*360 - 180
	lat := math.Atan(math.Sinh(math.Pi*(1-2*y/n))) * 180 / math.Pi
	return lat, lon
}

// terrainBuild: download the tiles around the centre and turn them into contour lines
func terrainBuild(lat, lon, radiusKm float64, fetch func(z, x, y int) (image.Image, error)) ([]terLevel, error) {
	dLat := radiusKm / 111.19
	dLon := radiusKm / (111.19 * math.Max(0.1, math.Cos(lat*math.Pi/180)))
	z := 0
	for zz := 1; zz <= 12; zz++ {
		x0, y1 := tileXY(lat-dLat, lon-dLon, zz)
		x1, y0 := tileXY(lat+dLat, lon+dLon, zz)
		nx, ny := int(math.Floor(x1))-int(math.Floor(x0))+1, int(math.Floor(y1))-int(math.Floor(y0))+1
		if nx*ny > 16 {
			break
		}
		z = zz
	}
	fx0, fy1 := tileXY(lat-dLat, lon-dLon, z)
	fx1, fy0 := tileXY(lat+dLat, lon+dLon, z)
	tx0, tx1, ty0, ty1 := int(math.Floor(fx0)), int(math.Floor(fx1)), int(math.Floor(fy0)), int(math.Floor(fy1))
	W, H := (tx1-tx0+1)*256, (ty1-ty0+1)*256
	elev := make([]float32, W*H)
	for ty := ty0; ty <= ty1; ty++ {
		for tx := tx0; tx <= tx1; tx++ {
			img, err := fetch(z, tx, ty)
			if err != nil {
				return nil, err
			}
			b := img.Bounds()
			for py := 0; py < 256; py++ {
				for px := 0; px < 256; px++ {
					r, g, bl, _ := img.At(b.Min.X+px, b.Min.Y+py).RGBA()
					elev[((ty-ty0)*256+py)*W+(tx-tx0)*256+px] = float32(float64(r>>8)*256 + float64(g>>8) + float64(bl>>8)/256 - 32768)
				}
			}
		}
	}
	// the area wanted, in mosaic pixels; downsampled so the grid stays about 400 cells across
	ax0, ax1 := int((fx0-float64(tx0))*256), int(math.Ceil((fx1-float64(tx0))*256))
	ay0, ay1 := int((fy0-float64(ty0))*256), int(math.Ceil((fy1-float64(ty0))*256))
	ax0, ay0 = max(ax0, 0), max(ay0, 0)
	ax1, ay1 = min(ax1, W-1), min(ay1, H-1)
	step := max(1, (ax1-ax0)/400)
	gw, gh := (ax1-ax0)/step+1, (ay1-ay0)/step+1
	if gw < 3 || gh < 3 {
		return nil, fmt.Errorf("area too small")
	}
	grid := make([]float32, gw*gh)
	maxE := 0.0
	for j := 0; j < gh; j++ {
		for i := 0; i < gw; i++ {
			v := elev[(ay0+j*step)*W+ax0+i*step]
			grid[j*gw+i] = v
			maxE = math.Max(maxE, float64(v))
		}
	}
	toLL := func(p gpt) (float64, float64) {
		return tileLatLon(float64(tx0)+(float64(ax0)+p.X*float64(step))/256, float64(ty0)+(float64(ay0)+p.Y*float64(step))/256, z)
	}
	build := func(level float64, m int, coast bool) terLevel {
		tl := terLevel{M: m, Coast: coast, Lines: [][]float64{}}
		for _, ln := range marchingSquares(grid, gw, gh, level) {
			ln = simplifyLine(ln, 0.7)
			if len(ln) < 2 {
				continue
			}
			flat := make([]float64, 0, len(ln)*2)
			for _, p := range ln {
				la, lo := toLL(p)
				flat = append(flat, math.Round(la*1e4)/1e4, math.Round(lo*1e4)/1e4)
			}
			tl.Lines = append(tl.Lines, flat)
		}
		return tl
	}
	var out []terLevel
	if c := build(0.5, 0, true); len(c.Lines) > 0 {
		out = append(out, c)
	}
	iv := terInterval(maxE)
	for m := iv; float64(m) <= maxE && len(out) < 14; m += iv {
		if l := build(float64(m), m, false); len(l.Lines) > 0 {
			out = append(out, l)
		}
	}
	return out, nil
}

func radarTile(z, x, y int) (image.Image, error) {
	rq, _ := http.NewRequest("GET", fmt.Sprintf("https://s3.amazonaws.com/elevation-tiles-prod/terrarium/%d/%d/%d.png", z, x, y), nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version)
	resp, err := httpc.Do(rq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		return nil, fmt.Errorf("bad tile")
	}
	return img, nil
}

// terrain: the contours for this centre and radius, from the cache file or built in the background; empty (not ready) until then
func (r *Radar) terrain() terOut {
	lat, lon, rad := r.centre()
	key := fmt.Sprintf("%.3f-%.3f-%.0f", lat, lon, rad)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.syncCentre(lat, lon, rad)
	if r.terKey == key && (r.terOK.Ready || r.terBusy || time.Since(r.terTried) < 10*time.Minute) {
		return r.terOK
	}
	if r.terBusy {
		return terOut{Key: key, Levels: []terLevel{}}
	}
	r.terKey, r.terOK, r.terBusy, r.terTried = key, terOut{Key: key, Levels: []terLevel{}}, true, time.Now()
	go func() {
		p := filepath.Join(r.data, "radar", "terrain-"+key+".json")
		var res terOut
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &res) == nil && res.Key == key {
			res.Ready = true
		} else if lv, err := terrainBuild(lat, lon, rad, radarTile); err != nil {
			log.Printf("radar: terrain: %v", err)
			res = terOut{Key: key, Levels: []terLevel{}} // not ready: tried again in 10 minutes
		} else {
			res = terOut{Ready: true, Key: key, Levels: lv}
			if b, err := json.Marshal(res); err == nil {
				os.MkdirAll(filepath.Dir(p), 0o755)
				os.WriteFile(p, b, 0o644)
			}
		}
		r.mu.Lock()
		if r.terKey == key {
			r.terOK = res
		}
		r.terBusy = false
		r.mu.Unlock()
	}()
	return r.terOK
}
