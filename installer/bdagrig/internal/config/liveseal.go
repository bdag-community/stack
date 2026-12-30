package config

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	keySealDir      = "BDAG_LIVESEAL_HOST_DIR"
	keySealID       = "BDAG_LIVESEAL_REPOSITORY_ID"
	keySealInterval = "BDAG_LIVESEAL_EVERY"
	keySealTarget   = "BDAG_LIVESEAL_DESTINATION"
	keySealReclaim  = "BDAG_LIVESEAL_RECLAIM_OBSOLETE"
)

func (c *Config) readSeal(meta map[string]string) error {
	dir, id, interval := meta[keySealDir], meta[keySealID], meta[keySealInterval]
	if dir == "" && id == "" && meta[keySealTarget] == "" {
		return nil
	}
	duration, err := time.ParseDuration(interval)
	if err != nil || duration < time.Minute || duration%time.Minute != 0 {
		return errors.New("LiveSeal needs a positive interval in whole minutes")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || dir == "/" || real != dir || !regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`).MatchString(dir) || !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(id) {
		return errors.New("LiveSeal requires the installed absolute backup path and repository identity")
	}
	marker := filepath.Join(dir, ".liveseal-repository-id")
	st, err := os.Lstat(marker)
	if err != nil || !st.Mode().IsRegular() || st.Size() != 32 {
		return errors.New("LiveSeal repository identity is unavailable")
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != id {
		return errors.New("LiveSeal repository identity changed")
	}
	c.seal = map[string]string{keySealDir: dir, keySealID: id, keySealInterval: interval, keySealTarget: "/var/lib/bdag-liveseal", keySealReclaim: "1"}
	return nil
}
