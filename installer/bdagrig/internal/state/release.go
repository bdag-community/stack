// Package state infers what bdagrig is managing by reading disk (symlinks,
// directory listings, the release-payload.env/version.txt files the stack
// release pipeline writes) and by querying Docker directly for
// what is actually running. It intentionally holds no state of its own:
// every answer here is recomputed from the filesystem or Docker each call,
// so it cannot drift out of sync with reality the way a cached state file
// could.
package state

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bdag.community/bdagrig/internal/layout"
)

// Release describes a downloaded release directory.
type Release struct {
	Version string
	Path    string
	// Metadata is the parsed contents of release-payload.env, if present.
	Metadata map[string]string
}

// CurrentRelease resolves the layout's current symlink. It returns an error
// wrapping os.ErrNotExist if no release is active yet.
func CurrentRelease(l layout.Layout) (Release, error) {
	target, err := os.Readlink(l.CurrentLink())
	if err != nil {
		return Release{}, fmt.Errorf("resolving current release: %w", err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(l.Home, target)
	}
	version := filepath.Base(target)
	meta, err := ReadEnvFile(filepath.Join(target, "release-payload.env"))
	if err != nil {
		meta = map[string]string{}
	}
	return Release{Version: version, Path: target, Metadata: meta}, nil
}

// ListReleases enumerates downloaded releases by modification time for display.
func ListReleases(l layout.Layout) ([]Release, error) {
	entries, err := os.ReadDir(l.ReleasesDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	type withTime struct {
		release Release
		modTime int64
	}
	var releases []withTime
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(l.ReleasesDir(), e.Name())
		meta, _ := ReadEnvFile(filepath.Join(path, "release-payload.env"))
		releases = append(releases, withTime{
			release: Release{Version: e.Name(), Path: path, Metadata: meta},
			modTime: info.ModTime().UnixNano(),
		})
	}
	sort.Slice(releases, func(i, j int) bool { return releases[i].modTime < releases[j].modTime })

	out := make([]Release, len(releases))
	for i, r := range releases {
		out[i] = r.release
	}
	return out, nil
}

const PreviousLink = ".bdagrig-previous"

// PreviousRelease follows the last applied version, never the mtime of an
// arbitrary staged payload. Older installs need one explicit version choice.
func PreviousRelease(l layout.Layout) (Release, error) {
	current, err := CurrentRelease(l)
	if err != nil {
		return Release{}, err
	}
	target, err := os.Readlink(filepath.Join(current.Path, PreviousLink))
	if err != nil {
		return Release{}, fmt.Errorf("no recorded previous release, select a verified version explicitly: %w", err)
	}
	if target == current.Path || filepath.Dir(target) != l.ReleasesDir() {
		return Release{}, fmt.Errorf("invalid previous release link")
	}
	return Release{Version: filepath.Base(target), Path: target}, nil
}

// ReadEnvFile parses a KEY=value file in the shape the stack release
// pipeline writes (release-payload.env). Exported so other packages (e.g.
// the download command, reading a not-yet-staged payload) can reuse the
// same parsing without duplicating it.
func ReadEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := map[string]string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return out, scanner.Err()
}
