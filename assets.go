package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"sync"
)

// assetsVersion fingerprints the embedded web files. The screen compares it with the one
// it loaded with and reloads when they differ, so a deploy with the same release number
// still shows the new pages (the kiosk keeps the old JavaScript in memory otherwise).
var (
	assetsOnce sync.Once
	assetsHash string
)

func assetsVersion() string {
	assetsOnce.Do(func() {
		h := sha256.New()
		fs.WalkDir(webFS, "web", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			b, err := webFS.ReadFile(p)
			if err != nil {
				return nil
			}
			h.Write([]byte(p))
			h.Write([]byte{0})
			h.Write(b)
			return nil
		})
		assetsHash = hex.EncodeToString(h.Sum(nil))[:16]
	})
	return assetsHash
}
