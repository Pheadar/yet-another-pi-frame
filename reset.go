package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Factory reset: photos, settings and backups go; the web password stays, so
// nobody else can claim the frame before it is set up again. Wi-Fi and remote
// access are kept, or the frame would drop off the network. Needs the password
// again (even on the touchscreen) and a typed confirmation. The root helper
// (frame-reset.path) then clears the browser data and reboots.

// the phrase to type, in the frame's language (the page shows it)
var resetPhrases = map[string]string{"en": "ERASE EVERYTHING", "pt": "APAGAR TUDO", "ro": "ȘTERGE TOT"}

func resetPhrase(lang string) string {
	if p, ok := resetPhrases[lang]; ok {
		return p
	}
	return resetPhrases["en"]
}

func (l *Library) Reset() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.RemoveAll(l.dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(l.dir, "thumbs"), 0750); err != nil {
		return err
	}
	l.photos = map[string]*Photo{}
	return l.saveLocked()
}

func (a *App) factoryReset(w http.ResponseWriter, r *http.Request) {
	var b struct{ Password, Confirm string }
	json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
	old := a.cfg.Get()
	if b.Confirm != resetPhrase(old.System.Language) {
		http.Error(w, "reset_phrase", 400)
		return
	}
	if !a.auth.verify(r, b.Password) {
		http.Error(w, "wrong_password", 403)
		return
	}
	log.Printf("factory reset requested from %s", remoteAddr(r))
	if err := a.lib.Reset(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	os.RemoveAll(a.backupDir())
	// kept: the password, the language and who may reach the settings
	if err := a.cfg.Update(func(c *Config) {
		*c = *defaultConfig()
		c.System.PasswordHash, c.System.Language, c.Access = old.System.PasswordHash, old.System.Language, old.Access
	}); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	a.auth.logoutAll()
	a.hub.Broadcast("reset", nil)
	w.WriteHeader(202)
	go func() {
		time.Sleep(3 * time.Second) // let the screen clear its storage first
		if err := writeDurable(filepath.Join(a.data, ".reset-requested"), []byte(time.Now().Format(time.RFC3339)), 0600); err != nil {
			log.Printf("reset: %v", err)
		}
	}()
}
