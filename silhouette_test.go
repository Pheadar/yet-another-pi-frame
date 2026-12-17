package main

import (
	"errors"
	"strings"
	"testing"
)

const silSample = `<?xml version="1.0"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 18.5 18.5">
  <script>alert(1)</script>
  <g inkscape:label="Reference Artwork" style="display:none"><image xlink:href="data:image/png;base64,AAAA" width="3" height="3"/><path d="M 1,1 L 2,2"/></g>
  <g inkscape:label="Outline" id="layer2" transform="translate(1,2)">
    <path style="fill:#fff;stroke:#000" d="M 9,0 L 10,5 L 8,5 Z" onclick="x()"/>
    <path style="fill:none" d="M 0,0 L 1,1"/>
    <g style="display:none"><path d="M 5,5 L 6,6"/></g>
    <circle cx="4" cy="4" r="1" fill="red"/>
  </g>
</svg>`

func TestSilhouetteSanitise(t *testing.T) {
	out := string(silSanitize([]byte(silSample)))
	for _, bad := range []string{"image", "script", "onclick", "xlink", "style", "inkscape", "M 1,1", "M 5,5", "M 0,0", "alert"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q survived: %s", bad, out)
		}
	}
	for _, want := range []string{`viewBox="0 0 18.5 18.5"`, `<g transform="translate(1,2)">`, `d="M 9,0 L 10,5 L 8,5 Z"`, `<circle cx="4" cy="4" r="1"/>`, `fill="currentColor"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q: %s", want, out)
		}
	}
	if silSanitize([]byte(`<svg><g style="display:none"><path d="M 1,1"/></g></svg>`)) != nil || silSanitize([]byte("junk")) != nil {
		t.Error("nothing visible should give nil")
	}
	if silSanitize([]byte(`<svg><path d="M 1,1 <script>"/></svg>`)) != nil {
		t.Error("hostile attribute kept")
	}
}

func fakeSil(files map[string]string, hits *[]string) func(string) ([]byte, int, error) {
	return func(rel string) ([]byte, int, error) {
		if hits != nil {
			*hits = append(*hits, rel)
		}
		if rel == "net" {
			return nil, 0, errors.New("offline")
		}
		if b, ok := files[rel]; ok {
			return []byte(b), 200, nil
		}
		return nil, 404, nil
	}
}

const silArt = `<svg viewBox="0 0 10 10"><path d="M 1,1 L 2,2 L 3,1 Z"/></svg>`

func TestSilhouetteAliasAndGeneric(t *testing.T) {
	files := map[string]string{
		"airframes/A321.json":            `{"aliasOf":"A20N"}`,
		"airframes/A20N.json":            `{"aliasOf":null,"art":{"frames":[{"src":"silhouettes/A20N.svg"}]}}`,
		"silhouettes/A20N.svg":           silArt,
		"airframes/L1.json":              `{"aliasOf":"L2"}`,
		"airframes/L2.json":              `{"aliasOf":"L3"}`,
		"airframes/L3.json":              `{"aliasOf":"L4"}`,
		"airframes/L4.json":              `{"aliasOf":"A20N"}`,
		"generics/medium2.json":          `{"aliasOf":"B738"}`,
		"airframes/B738.json":            `{"aliasOf":null,"art":{"frames":[{"src":"silhouettes/B738.svg"}]}}`,
		"silhouettes/B738.svg":           silArt,
		"generics/lighter_than_air.json": `{"aliasOf":null,"art":{"frames":[{"src":"silhouettes/Zeppelin_NT-1.svg"}]}}`,
		"silhouettes/Zeppelin_NT-1.svg":  silArt,
	}
	s := &silStore{dir: t.TempDir(), get: fakeSil(files, nil), fly: map[string]*silCall{}}
	if b, err := s.resolve("A321", ""); err != nil || len(b) == 0 {
		t.Fatalf("alias: %v", err)
	}
	if _, err := s.resolve("L1", ""); !errors.Is(err, errSilNone) { // 4 hops is one too many
		t.Fatalf("hops: %v", err)
	}
	if _, err := s.resolve("ZZZZ", "A3"); err != nil { // unknown type: the medium2 generic, aliased to the 737
		t.Fatalf("generic: %v", err)
	}
	if _, err := s.resolve("", "B2"); err != nil { // a generic with its own art
		t.Fatalf("own art: %v", err)
	}
	if _, err := s.resolve("ZZZZ", "A9"); !errors.Is(err, errSilNone) {
		t.Fatalf("unknown category: %v", err)
	}
	for c, g := range map[string]string{"A1": "light", "A5": "heavy", "A7": "rotorcraft", "B1": "glider_sailplane", "B6": "unmanned_aerial_vehicle", "C2": "surface_service_vehicle"} {
		if silGenericFor(c) != g {
			t.Errorf("%s -> %s", c, silGenericFor(c))
		}
	}
}

func TestSilhouetteCache(t *testing.T) {
	var hits []string
	files := map[string]string{
		"airframes/A20N.json": `{"aliasOf":null,"art":{"frames":[{"src":"silhouettes/A20N.svg"}]}}`, "silhouettes/A20N.svg": silArt,
	}
	s := &silStore{dir: t.TempDir(), get: fakeSil(files, &hits), fly: map[string]*silCall{}}
	for i := 0; i < 2; i++ {
		if _, err := s.Get("A20N", "A3"); err != nil {
			t.Fatal(err)
		}
	}
	if len(hits) != 2 {
		t.Fatalf("second call should hit the cache: %v", hits)
	}
	hits = nil
	for i := 0; i < 2; i++ { // no art: remembered
		if _, err := s.Get("QQQQ", ""); !errors.Is(err, errSilNone) {
			t.Fatal(err)
		}
	}
	if len(hits) != 1 {
		t.Fatalf("negative result not cached: %v", hits)
	}
	s.get = func(string) ([]byte, int, error) { return nil, 0, errors.New("offline") } // the network failing is not cached
	if _, err := s.Get("MMMM", ""); err == nil || errors.Is(err, errSilNone) {
		t.Fatalf("offline: %v", err)
	}
	s.get = fakeSil(files, nil)
	files["airframes/MMMM.json"] = `{"aliasOf":"A20N"}`
	if _, err := s.Get("MMMM", ""); err != nil {
		t.Fatalf("retry after offline: %v", err)
	}
}
