package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestR14DownStopsAllProfilesOfCurrentProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX Docker argv recorder")
	}
	home := t.TempDir()
	rel := filepath.Join(home, "releases", "v0.2.0")
	if err := os.MkdirAll(rel, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, filepath.Join(home, "current")); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(home, "record")
	docker := filepath.Join(home, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$@\" >\"$DOWN_TRACE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOWN_TRACE", trace)
	t.Setenv("BDAGRIG_HOME", home)
	if err := newDownCmd().Execute(); err != nil {
		t.Fatal(err)
	}
	got, e := os.ReadFile(trace)
	if e != nil {
		t.Fatal(e)
	}
	want := strings.Join([]string{rel, "compose", "-f", filepath.Join(rel, "docker-compose.yml"), "--profile", "*", "stop", ""}, "\n")
	if string(got) != want {
		t.Fatalf("stop scope does not include every profile in the active project:\n%s", got)
	}
}
