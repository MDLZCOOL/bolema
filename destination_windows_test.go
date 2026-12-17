package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsRecordingPaths(t *testing.T) {
	dir := t.TempDir()
	root := volumeFor(dir, volumes())
	if root == "" {
		t.Fatal("missing drive")
	}
	want := filepath.Join(dir, "录像", "test")
	slash := filepath.ToSlash(want)
	for _, input := range []string{want, slash, filepath.Dir(want) + "/test", strings.ToLower(slash[:1]) + slash[1:] + "/"} {
		loc, err := prepareLocation(input, root, 0)
		if err != nil || !strings.EqualFold(loc.Path, want) || !loc.online() {
			t.Fatalf("%q: %+v %v", input, loc, err)
		}
	}
	for _, input := range []string{filepath.ToSlash(root), "relative/test", slash + "/../other", slash + "/./other"} {
		if _, err := prepareLocation(input, root, 0); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
