package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func disk(dir string) (float64, float64) {
	var s syscall.Statfs_t
	if syscall.Statfs(dir, &s) != nil {
		return 0, 0
	}
	return float64(s.Bavail) * float64(s.Bsize) / 1e9, float64(s.Blocks) * float64(s.Bsize) / 1e9
}
func filesystemID(path string) string {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return ""
	}
	return fmt.Sprint(s.Type, s.Fsid)
}
func volumes() []volume { return listVolumes(true) }
func listVolumes(capacity bool) []volume {
	raw, _ := os.ReadFile("/proc/self/mountinfo")
	list := []volume{}
	for _, line := range strings.Split(string(raw), "\n") {
		a, b, ok := strings.Cut(line, " - ")
		if !ok {
			continue
		}
		f, g := strings.Fields(a), strings.Fields(b)
		if len(f) < 6 || len(g) < 2 || !strings.HasPrefix(f[5], "rw") {
			continue
		}
		root := strings.NewReplacer("\\040", " ", "\\134", "\\").Replace(f[4])
		if root != "/" && (!strings.HasPrefix(g[1], "/dev/") && g[0] != "nfs" && g[0] != "nfs4" && g[0] != "cifs" && g[0] != "fuse.sshfs" || strings.HasPrefix(root, "/boot") || strings.HasPrefix(root, "/etc/")) {
			continue
		}
		if !capacity {
			list = append(list, volume{Root: root})
			continue
		}
		free, total := disk(root)
		if total == 0 {
			continue
		}
		name := filepath.Base(g[1])
		if root == "/" {
			name = "系统盘 · " + name
		}
		list = append(list, volume{root, name, free, total})
	}
	return list
}
