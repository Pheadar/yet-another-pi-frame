package main

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"net/http"
	"sync"
	"time"
)

// Live view of the real screen for the settings page: a screenshot of the
// cage output (grim, wlr-screencopy) at most every 1.5 s, only while someone
// is watching, so it costs nothing otherwise.

type mirror struct {
	mu   sync.Mutex
	at   time.Time
	shot []byte
}

func (m *mirror) get() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.at) < 1500*time.Millisecond {
		return m.shot
	}
	m.at, m.shot = time.Now(), nil
	raw, err := wlCmd("grim", "-s", "0.5", "-l", "1", "-").Output()
	if err != nil {
		return nil // screen off or no display
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 75})
	m.shot = buf.Bytes()
	return m.shot
}

func (a *App) screenShot(w http.ResponseWriter, r *http.Request) {
	b := a.mirror.get()
	if b == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}
