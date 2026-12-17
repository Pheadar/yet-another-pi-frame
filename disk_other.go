//go:build !linux && !darwin && !windows

package main

// unknown here: the page shows no free space
func diskUsage(path string) (total, free uint64) { return 0, 0 }
