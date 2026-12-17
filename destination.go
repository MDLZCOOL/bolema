package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type volume struct {
	Root  string  `json:"root"`
	Name  string  `json:"name"`
	Free  float64 `json:"free"`
	Total float64 `json:"total"`
}
type location struct {
	Path     string `json:"path"`
	Mount    string `json:"mount"`
	Identity string `json:"identity,omitempty"`
}

func volumeFor(path string, vs []volume) string {
	root := ""
	for _, v := range vs {
		rel, e := filepath.Rel(v.Root, path)
		if e == nil && (rel == "." || filepath.IsLocal(rel)) && len(v.Root) > len(root) {
			root = v.Root
		}
	}
	return root
}
func (m *monitor) target(l location) location {
	if l.Path == "" {
		l.Path = m.dir

	}
	return l
}
func (l location) online() bool {
	if l.Identity == "" {
		return true
	}
	return volumeFor(l.Path, listVolumes(false)) == l.Mount && filesystemID(l.Path) == l.Identity && filesystemID(l.Mount) == l.Identity
}
func prepareLocation(path, root string, reserve int) (location, error) {
	var l location
	path = filepath.FromSlash(strings.TrimSpace(path))
	if filepath.Separator == '\\' {
		// Windows reports drive roots in uppercase. Match that form before comparing disk IDs.
		if drive := filepath.VolumeName(path); len(drive) == 2 && drive[1] == ':' {
			path = strings.ToUpper(drive) + strings.TrimRight(path[2:], "\\\\")
		}
		root = strings.ToUpper(filepath.FromSlash(root))
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || root == "" || path == root || volumeFor(path, volumes()) != root {
		return l, errors.New("请填写所选存储盘下的绝对目录路径")
	}
	id := filesystemID(root)
	if id == "" {
		return l, errors.New("存储盘不可用")
	}
	for p := path; ; p = filepath.Dir(p) {
		if f, e := os.Lstat(p); e == nil && (!f.IsDir() || f.Mode()&os.ModeSymlink != 0) {
			return l, errors.New("路径包含文件或符号链接，请使用真实目录")
		}
		if p == root || p == filepath.Dir(p) {
			break
		}
	}
	if free, _ := disk(root); free <= float64(reserve) {
		return l, errors.New("该盘可用空间不足，请检查预留空间")
	}
	if os.MkdirAll(path, 0700) != nil || filesystemID(path) != id {
		return l, errors.New("无法创建目录，请检查挂载状态和权限")
	}
	f, e := os.CreateTemp(path, ".bolema-check-")
	if e != nil {
		return l, errors.New("目录不可写，请检查服务账号权限")
	}
	_, e = f.WriteString("ok")
	closed := f.Close()
	if os.Remove(f.Name()) != nil || closed != nil || e != nil {
		return l, errors.New("目录写入或删除测试失败")
	}
	return location{path, root, id}, nil
}
