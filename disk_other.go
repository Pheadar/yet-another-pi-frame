//go:build !linux

package main

// Development stub (Windows/macOS).
func diskUsage(path string) (total, free uint64) { return 64 << 30, 40 << 30 }
