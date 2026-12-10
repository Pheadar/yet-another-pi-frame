package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Settings backups: one snapshot every 30 days in <data>/backup (last 12 kept), plus
// download/restore from the settings page. Photos themselves are not copied.

type Backup struct {
	Version int     `json:"version"`
	Created string  `json:"created"`
	Config  Config  `json:"config"`
	Photos  []Photo `json:"photos"` // albums, hidden flags, dates
}

var backupRe = regexp.MustCompile(`^settings-\d{4}-\d{2}-\d{2}\.json$`)

func (a *App) snapshot() Backup {
	c := a.cfg.Get()
	c = c.Public() // the password and the screens' links never leave the device
	return Backup{Version: 1, Created: time.Now().Format(time.RFC3339), Config: c, Photos: a.lib.List()}
}

func (a *App) backupDir() string { return filepath.Join(a.data, "backup") }

func (a *App) backupLoop() {
	for {
		dir := a.backupDir()
		name := filepath.Join(dir, "settings-"+time.Now().Format("2006-01-02")+".json")
		due := true // every 30 days
		if list := a.backups(); len(list) > 0 {
			if t, err := time.Parse("2006-01-02", list[0][9:19]); err == nil && time.Since(t) < 30*24*time.Hour {
				due = false
			}
		}
		if due {
			os.MkdirAll(dir, 0700)
			b, _ := json.MarshalIndent(a.snapshot(), "", " ")
			if err := writeDurable(name, b, 0600); err != nil {
				log.Printf("backup: %v", err)
			}
			list := a.backups()
			for _, old := range list[min(len(list), 12):] {
				os.Remove(filepath.Join(dir, old))
			}
		}
		time.Sleep(time.Hour)
	}
}

// backups lists snapshot file names, newest first.
func (a *App) backups() []string {
	ents, _ := os.ReadDir(a.backupDir())
	var list []string
	for _, e := range ents {
		if backupRe.MatchString(e.Name()) {
			list = append(list, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(list)))
	return list
}

func (a *App) restore(b Backup) error {
	if b.Version != 1 {
		return os.ErrInvalid
	}
	nc := b.Config
	if nc.Slideshow.Albums == nil {
		nc.Slideshow.Albums = []string{}
	}
	if err := a.lib.RestoreMeta(b.Photos); err != nil {
		return err
	}
	a.hub.Broadcast("photos", nil)
	return a.applyConfig(nc)
}

func (a *App) backupRoutes(m *http.ServeMux) {
	req := a.auth.require
	m.HandleFunc("GET /api/backup", req(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="frame-settings-`+time.Now().Format("2006-01-02")+`.json"`)
		writeJSON(w, a.snapshot())
	}))
	m.HandleFunc("GET /api/backups", req(func(w http.ResponseWriter, r *http.Request) {
		dates := []string{}
		for _, n := range a.backups() {
			dates = append(dates, strings.TrimSuffix(strings.TrimPrefix(n, "settings-"), ".json"))
		}
		writeJSON(w, dates)
	}))
	// body: a downloaded backup file, or {"date":"YYYY-MM-DD"} for an on-device one
	m.HandleFunc("POST /api/backup/restore", req(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		var pick struct{ Date string }
		if err == nil && json.Unmarshal(raw, &pick) == nil && pick.Date != "" {
			name := "settings-" + pick.Date + ".json"
			if !backupRe.MatchString(name) {
				http.Error(w, "bad_backup", 400)
				return
			}
			raw, err = os.ReadFile(filepath.Join(a.backupDir(), name))
		}
		// fields an older backup lacks keep their current values
		b := Backup{Config: a.cfg.Get()}
		b.Config.Slideshow.Albums, b.Config.Schedule.Brightness, b.Config.Schedule.NightDays, b.Config.Weather.Extra = nil, nil, nil, nil
		if err != nil || json.Unmarshal(raw, &b) != nil || b.Version != 1 {
			http.Error(w, "bad_backup", 400)
			return
		}
		a.result(w, a.restore(b))
	}))
}
