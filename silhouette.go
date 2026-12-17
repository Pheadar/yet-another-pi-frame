package main

// Aircraft outlines for the radar detail panel. The art is Plane Watch's pw-silhouettes (CC BY-NC-SA 4.0); it is NOT part of
// this repository: each outline is downloaded the first time it is needed, rebuilt into a minimal SVG (geometry only) and cached
// under <data>/radar/silhouettes/.

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const silBase = "https://raw.githubusercontent.com/plane-watch/pw-silhouettes/main/"

var (
	silTypeRe  = regexp.MustCompile(`^[A-Z0-9]{2,4}$`)
	silCatRe   = regexp.MustCompile(`^[A-C][0-9]$`)
	silNameRe  = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)
	silSrcRe   = regexp.MustCompile(`^silhouettes/[A-Za-z0-9_.\-]{1,80}\.svg$`)
	silValRe   = regexp.MustCompile(`^[0-9A-Za-z\s,.\-+()]*$`)
	errSilNone = errors.New("no silhouette")
)

// ADS-B emitter category (letter = type code 4/3/2, digit = category) to the Plane Watch generic file.
var silGenerics = map[string]string{
	"A1": "light", "A2": "medium1", "A3": "medium2", "A4": "high_vortex", "A5": "heavy", "A6": "high_performance", "A7": "rotorcraft",
	"B1": "glider_sailplane", "B2": "lighter_than_air", "B3": "parachutist_skydiver", "B4": "ultralight_hangglider_paraglider",
	"B6": "unmanned_aerial_vehicle", "B7": "space_or_transatmospheric",
	"C1": "surface_emergency_vehicle", "C2": "surface_service_vehicle",
}

type silDef struct {
	AliasOf *string `json:"aliasOf"`
	Art     struct {
		Frames []struct {
			Src string `json:"src"`
		} `json:"frames"`
	} `json:"art"`
}

type silCall struct {
	done chan struct{}
	svg  []byte
	err  error
}

type silStore struct {
	dir string
	get func(rel string) ([]byte, int, error) // body, HTTP status, network error
	mu  sync.Mutex
	fly map[string]*silCall
}

func newSilStore(data string) *silStore {
	return &silStore{dir: filepath.Join(data, "radar", "silhouettes"), get: silFetch, fly: map[string]*silCall{}}
}

func silFetch(rel string) ([]byte, int, error) {
	rq, _ := http.NewRequest("GET", silBase+rel, nil)
	rq.Header.Set("User-Agent", "yet-another-pi-frame/"+version)
	resp, err := httpc.Do(rq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil, resp.StatusCode, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return b, 200, err
}

func silGenericFor(cat string) string { return silGenerics[cat] }

// defSrc: the art file a definition points to, following aliasOf up to 3 hops. errSilNone = it has none (or a 404).
func (s *silStore) defSrc(kind, name string, hops int) (string, error) {
	if !silNameRe.MatchString(name) {
		return "", errSilNone
	}
	b, code, err := s.get(kind + "/" + name + ".json")
	if err != nil {
		return "", err
	}
	if code == 404 {
		return "", errSilNone
	}
	if code != 200 {
		return "", fmt.Errorf("HTTP %d", code)
	}
	var d silDef
	if json.Unmarshal(b, &d) != nil {
		return "", errSilNone
	}
	if d.AliasOf != nil && *d.AliasOf != "" {
		if hops <= 0 {
			return "", errSilNone
		}
		return s.defSrc("airframes", *d.AliasOf, hops-1)
	}
	if len(d.Art.Frames) == 0 || !silSrcRe.MatchString(d.Art.Frames[0].Src) {
		return "", errSilNone
	}
	return d.Art.Frames[0].Src, nil
}

func (s *silStore) resolve(t, c string) ([]byte, error) {
	src, err := "", errSilNone
	if t != "" {
		src, err = s.defSrc("airframes", t, 3)
	}
	if errors.Is(err, errSilNone) {
		if g := silGenericFor(c); g != "" {
			src, err = s.defSrc("generics", g, 3)
		}
	}
	if err != nil {
		return nil, err
	}
	b, code, err := s.get(src)
	if err != nil {
		return nil, err
	}
	if code == 404 {
		return nil, errSilNone
	}
	if code != 200 {
		return nil, fmt.Errorf("HTTP %d", code)
	}
	out := silSanitize(b)
	if out == nil {
		return nil, errSilNone
	}
	return out, nil
}

// Get: the cached or freshly downloaded outline; errSilNone = known to have none; any other error is transient (not cached).
func (s *silStore) Get(t, c string) ([]byte, error) {
	key := t + "-" + c
	if b, err := os.ReadFile(filepath.Join(s.dir, key+".svg")); err == nil && len(b) > 0 {
		return b, nil
	}
	if st, err := os.Stat(filepath.Join(s.dir, key+".none")); err == nil && time.Since(st.ModTime()) < 7*24*time.Hour {
		return nil, errSilNone
	}
	s.mu.Lock()
	if cl := s.fly[key]; cl != nil {
		s.mu.Unlock()
		<-cl.done
		return cl.svg, cl.err
	}
	cl := &silCall{done: make(chan struct{})}
	s.fly[key] = cl
	s.mu.Unlock()
	cl.svg, cl.err = s.resolve(t, c)
	if cl.err == nil || errors.Is(cl.err, errSilNone) {
		ext, body := ".svg", cl.svg
		if cl.err != nil {
			ext, body = ".none", []byte{}
		}
		if os.MkdirAll(s.dir, 0o755) == nil {
			p := filepath.Join(s.dir, key+ext)
			if os.WriteFile(p+".part", body, 0o644) == nil {
				os.Rename(p+".part", p)
			}
		}
	}
	s.mu.Lock()
	delete(s.fly, key)
	s.mu.Unlock()
	close(cl.done)
	return cl.svg, cl.err
}

func (s *silStore) serve(w http.ResponseWriter, r *http.Request) {
	t, c := r.URL.Query().Get("t"), r.URL.Query().Get("c")
	if (t == "" && c == "") || (t != "" && !silTypeRe.MatchString(t)) || (c != "" && !silCatRe.MatchString(c)) {
		http.Error(w, "bad request", 400)
		return
	}
	b, err := s.Get(t, c)
	if err != nil {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "public, max-age=2592000")
	w.Write(b)
}

// ---- sanitiser: rebuild the SVG from its plain geometry ------------------------------------------------

type silEl struct {
	hidden, open bool
}

func silAttr(se xml.StartElement, name string) (string, bool) {
	for _, a := range se.Attr {
		if a.Name.Local == name && (a.Name.Space == "" || name == "label") {
			return a.Value, true
		}
	}
	return "", false
}

func silHides(se xml.StartElement) bool {
	if v, ok := silAttr(se, "display"); ok && strings.EqualFold(strings.TrimSpace(v), "none") {
		return true
	}
	if v, ok := silAttr(se, "style"); ok {
		if m := regexp.MustCompile(`(?i)(^|;)\s*display\s*:\s*none`).MatchString(v); m {
			return true
		}
	}
	if v, ok := silAttr(se, "label"); ok && strings.Contains(strings.ToLower(v), "reference") {
		return true
	}
	return false
}

func silNoFill(se xml.StartElement) bool {
	if v, ok := silAttr(se, "fill"); ok && strings.EqualFold(strings.TrimSpace(v), "none") {
		return true
	}
	if v, ok := silAttr(se, "style"); ok {
		return regexp.MustCompile(`(?i)(^|;)\s*fill\s*:\s*none`).MatchString(v)
	}
	return false
}

var silShapeAttrs = map[string][]string{
	"path": {"d"}, "polygon": {"points"}, "rect": {"x", "y", "width", "height", "rx", "ry"},
	"circle": {"cx", "cy", "r"}, "ellipse": {"cx", "cy", "rx", "ry"},
}

// silSanitize: the minimal SVG for the visible shapes of an Inkscape sprite, or nil when there is nothing to draw.
func silSanitize(in []byte) []byte {
	dec := xml.NewDecoder(bytes.NewReader(in))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	var out bytes.Buffer
	var st []silEl
	viewBox, shapes := "", 0
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch e := tok.(type) {
		case xml.StartElement:
			parentHidden := len(st) > 0 && st[len(st)-1].hidden
			el := silEl{hidden: parentHidden}
			name := strings.ToLower(e.Name.Local)
			switch {
			case len(st) == 0:
				if name != "svg" {
					return nil
				}
				if v, ok := silAttr(e, "viewBox"); ok && silValRe.MatchString(v) && len(strings.Fields(strings.ReplaceAll(v, ",", " "))) == 4 {
					viewBox = v
				} else {
					viewBox = "0 0 70 70"
				}
			case el.hidden:
			case name == "g":
				if silHides(e) {
					el.hidden = true
					break
				}
				if v, ok := silAttr(e, "transform"); ok && silValRe.MatchString(v) && strings.TrimSpace(v) != "" {
					out.WriteString(`<g transform="` + v + `">`)
					el.open = true
				}
			case silShapeAttrs[name] != nil:
				el.hidden = true // shapes have no children we keep
				if silHides(e) || silNoFill(e) {
					break
				}
				var b strings.Builder
				ok := true
				for _, an := range silShapeAttrs[name] {
					if v, has := silAttr(e, an); has {
						if !silValRe.MatchString(v) {
							ok = false
						}
						b.WriteString(` ` + an + `="` + v + `"`)
					}
				}
				if v, has := silAttr(e, "transform"); has {
					if !silValRe.MatchString(v) {
						ok = false
					}
					b.WriteString(` transform="` + v + `"`)
				}
				if ok && b.Len() > 0 {
					out.WriteString("<" + name + b.String() + "/>")
					shapes++
				}
			default:
				el.hidden = true // defs, images, namedview, text, scripts and anything foreign: dropped with their content
			}
			st = append(st, el)
		case xml.EndElement:
			if len(st) == 0 {
				return nil
			}
			if st[len(st)-1].open {
				out.WriteString("</g>")
			}
			st = st[:len(st)-1]
		}
	}
	if shapes == 0 || out.Len() > 2<<20 {
		return nil
	}
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="70" height="70" viewBox="` + viewBox + `" fill="currentColor">` + out.String() + `</svg>`)
}
