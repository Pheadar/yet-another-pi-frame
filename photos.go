package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Photos are stored resized (max 2560x1440, JPEG) to save space and keep the
// Pi's decoder fast; a tiny copy is used as the blurred background.
const maxW, maxH = 2560, 1440

type Photo struct {
	ID     string    `json:"id"`
	Album  string    `json:"album"`
	Name   string    `json:"name"`
	Taken  time.Time `json:"taken"`
	Added  time.Time `json:"added"`
	Hidden bool      `json:"hidden"`
	Source string    `json:"source"` // upload, google
	W      int       `json:"w"`
	H      int       `json:"h"`
	Bytes  int64     `json:"bytes"`
}

type Library struct {
	mu     sync.RWMutex
	dir    string // <data>/photos
	index  string
	photos map[string]*Photo
}

var albumRe = regexp.MustCompile(`^[\p{L}\p{N} _.\-]{1,40}$`)

func validAlbum(a string) bool { return albumRe.MatchString(a) && a != "." && a != ".." }

func openLibrary(data string) (*Library, error) {
	l := &Library{dir: filepath.Join(data, "photos"), index: filepath.Join(data, "photos.json"), photos: map[string]*Photo{}}
	if err := os.MkdirAll(filepath.Join(l.dir, "thumbs"), 0750); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(l.index); err == nil {
		var list []*Photo
		if json.Unmarshal(b, &list) == nil {
			for _, p := range list {
				l.photos[p.ID] = p
			}
		}
	}
	return l, nil
}

func (l *Library) saveLocked() error {
	list := make([]*Photo, 0, len(l.photos))
	for _, p := range l.photos {
		list = append(list, p)
	}
	b, _ := json.Marshal(list)
	return writeDurable(l.index, b, 0640)
}

func (l *Library) path(id string) string  { return filepath.Join(l.dir, id+".jpg") }
func (l *Library) thumb(id string) string { return filepath.Join(l.dir, "thumbs", id+".jpg") }

// Add decodes, orients, resizes and stores an image.
func (l *Library) Add(raw []byte, name, album, source string) (*Photo, error) {
	if !validAlbum(album) {
		return nil, errors.New("bad_album")
	}
	sum := sha1.Sum(raw)
	id := hex.EncodeToString(sum[:10])
	l.mu.RLock()
	existing := l.photos[id]
	l.mu.RUnlock()
	if existing != nil {
		return existing, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("unsupported_format")
	}
	orient, taken := readExif(raw)
	img = applyOrientation(img, orient)
	full := scaleTo(img, maxW, maxH)
	if err := writeJPEG(l.path(id), full, 88); err != nil {
		return nil, err
	}
	if err := writeJPEG(l.thumb(id), scaleTo(img, 320, 320), 75); err != nil {
		return nil, err
	}
	st, _ := os.Stat(l.path(id))
	p := &Photo{ID: id, Album: album, Name: name, Taken: taken, Added: time.Now(), Source: source,
		W: full.Bounds().Dx(), H: full.Bounds().Dy()}
	if st != nil {
		p.Bytes = st.Size()
	}
	l.mu.Lock()
	l.photos[id] = p
	err = l.saveLocked()
	l.mu.Unlock()
	return p, err
}

func scaleTo(src image.Image, mw, mh int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= mw && h <= mh {
		return src
	}
	r := min(float64(mw)/float64(w), float64(mh)/float64(h))
	nw, nh := max(1, int(float64(w)*r)), max(1, int(float64(h)*r))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func writeJPEG(path string, img image.Image, q int) error {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		return err
	}
	return writeDurable(path, buf.Bytes(), 0640)
}

func (l *Library) Delete(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.photos[id]; !ok {
		return errors.New("not_found")
	}
	delete(l.photos, id)
	os.Remove(l.path(id))
	os.Remove(l.thumb(id))
	return l.saveLocked()
}

func (l *Library) Update(id string, fn func(p *Photo)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.photos[id]
	if !ok {
		return errors.New("not_found")
	}
	fn(p)
	return l.saveLocked()
}

// RestoreMeta applies albums/names/hidden flags from a backup to photos that still exist.
func (l *Library) RestoreMeta(list []Photo) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range list {
		if p, ok := l.photos[b.ID]; ok && (b.Album == "" || validAlbum(b.Album)) {
			p.Album, p.Name, p.Hidden = b.Album, b.Name, b.Hidden
		}
	}
	return l.saveLocked()
}

func (l *Library) RenameAlbum(from, to string) error {
	if !validAlbum(to) {
		return errors.New("bad_name")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.photos {
		if p.Album == from {
			p.Album = to
		}
	}
	return l.saveLocked()
}

func (l *Library) List() []Photo {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Photo, 0, len(l.photos))
	for _, p := range l.photos {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].when().After(out[j].when()) })
	return out
}

type AlbumInfo struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

func (l *Library) Albums() []AlbumInfo {
	m := map[string]*AlbumInfo{}
	for _, p := range l.List() {
		a := m[p.Album]
		if a == nil {
			a = &AlbumInfo{Name: p.Album}
			m[p.Album] = a
		}
		a.Count++
		a.Bytes += p.Bytes
	}
	out := []AlbumInfo{}
	for _, a := range m {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Playlist returns visible photos for the screen given the slideshow config.
func (l *Library) Playlist(c Config) []Photo {
	sel := map[string]bool{}
	for _, a := range c.Slideshow.Albums {
		sel[a] = true
	}
	var out []Photo
	for _, p := range l.List() {
		if p.Hidden || (len(sel) > 0 && !sel[p.Album]) {
			continue
		}
		out = append(out, p)
	}
	if c.Slideshow.Order == "name" {
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	} else if c.Slideshow.Order == "date" {
		sort.Slice(out, func(i, j int) bool { return out[i].when().Before(out[j].when()) })
	}
	return out // shuffle is done on the screen
}

// when: date taken if known (EXIF), else when it was added.
func (p Photo) when() time.Time {
	if p.Taken.IsZero() {
		return p.Added
	}
	return p.Taken
}
