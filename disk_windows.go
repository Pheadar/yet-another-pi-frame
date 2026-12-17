package main

import "golang.org/x/sys/windows"

func diskUsage(path string) (total, free uint64) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil || windows.GetDiskFreeSpaceEx(p, &free, &total, nil) != nil {
		return 0, 0
	}
	return total, free
}
