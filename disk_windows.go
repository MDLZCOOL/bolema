package main

import (
	"golang.org/x/sys/windows"
	"path/filepath"
)

func disk(dir string) (float64, float64) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0
	}
	var avail, total, free uint64
	if windows.GetDiskFreeSpaceEx(p, &avail, &total, &free) != nil {
		return 0, 0
	}
	return float64(avail) / 1e9, float64(total) / 1e9
}
func filesystemID(path string) string {
	if _, total := disk(path); total > 0 {
		return filepath.VolumeName(path)
	}
	return ""
}
func volumes() []volume {
	var list []volume
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + ":\\"
		free, total := disk(root)
		if total > 0 {
			list = append(list, volume{root, string(c) + ":", free, total})
		}
	}
	return list
}

func listVolumes(_ bool) []volume { return volumes() }
