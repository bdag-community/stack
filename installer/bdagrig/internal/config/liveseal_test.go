package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealSettingsOnRestart(t *testing.T) {
	d := t.TempDir()
	c := Config{}
	if err := c.readSeal(map[string]string{}); err != nil || c.StackEnv()[keySealTarget] != "" {
		t.Fatal("unexpected default")
	}
	id := strings.Repeat("a", 32)
	meta := map[string]string{keySealDir: d, keySealID: id, keySealInterval: "15m"}
	if c.readSeal(meta) == nil {
		t.Fatal("no backup drive")
	}
	if err := os.WriteFile(filepath.Join(d, ".liveseal-repository-id"), []byte(id), 0600); err != nil {
		t.Fatal(err)
	}
	for _, interval := range []string{"15m", "1h", "7m"} {
		meta[keySealInterval] = interval
		if c.readSeal(meta) != nil || c.StackEnv()[keySealInterval] != interval || c.StackEnv()[keySealTarget] != "/var/lib/bdag-liveseal" {
			t.Fatal(interval)
		}
	}
	for _, interval := range []string{"0", "-1m", "59s", "61s", "1m\nX=1"} {
		meta[keySealInterval] = interval
		if c.readSeal(meta) == nil {
			t.Fatal(interval)
		}
	}
	meta[keySealInterval] = "15m"
	meta[keySealID] = strings.Repeat("b", 32)
	if c.readSeal(meta) == nil {
		t.Fatal("substituted directory")
	}
}
