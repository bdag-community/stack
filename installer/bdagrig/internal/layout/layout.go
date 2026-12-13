// Package layout resolves the on-disk directory structure bdagrig operates
// over. Every path here is the single source of truth for its piece of
// state (symlink targets, directory listings) — bdagrig never keeps a
// separate database describing what it thinks is downloaded or active.
package layout

import (
	"os"
	"path/filepath"
)

const defaultHome = "/opt/bdagrig"

// Layout resolves paths under a bdagrig home directory.
type Layout struct {
	Home string
}

// New resolves the layout from BDAGRIG_HOME, falling back to defaultHome.
// Home is always made absolute: it gets embedded (via -f, via bind-mount
// paths written into a release's .env) into subprocess invocations that
// run with their own working directory set to somewhere under Home, so a
// relative BDAGRIG_HOME would get re-resolved against the wrong cwd and
// silently double up.
func New() Layout {
	home := os.Getenv("BDAGRIG_HOME")
	if home == "" {
		home = defaultHome
	}
	if abs, err := filepath.Abs(home); err == nil {
		home = abs
	}
	return Layout{Home: home}
}

// ReleasesDir holds one directory per downloaded release payload.
func (l Layout) ReleasesDir() string {
	return filepath.Join(l.Home, "releases")
}

// ReleaseDir is the download location for a specific version.
func (l Layout) ReleaseDir(version string) string {
	return filepath.Join(l.ReleasesDir(), version)
}

// CurrentLink is the symlink pointing at the active release directory.
// Its target is the sole record of "what version is active" — resolve
// it with os.Readlink rather than tracking the version elsewhere.
func (l Layout) CurrentLink() string {
	return filepath.Join(l.Home, "current")
}

// DatasetsDir holds one directory per named chain-data snapshot.
func (l Layout) DatasetsDir() string {
	return filepath.Join(l.Home, "datasets")
}

// DatasetDir is the storage location for a specific named dataset.
func (l Layout) DatasetDir(name string) string {
	return filepath.Join(l.DatasetsDir(), name)
}

// CurrentNodeDataLink is the symlink inside the active release that points
// at the dataset currently wired up for it. It lives inside the release
// directory (not the bdagrig home) so that docker compose, invoked with
// the release directory as its working directory, resolves the existing
// "./node-data" volume mount through the symlink with no compose file
// changes required.
func (l Layout) CurrentNodeDataLink() string {
	return filepath.Join(l.CurrentLink(), "node-data")
}

// EnsureHome creates the directories bdagrig expects to exist.
func (l Layout) EnsureHome() error {
	for _, dir := range []string{l.Home, l.ReleasesDir(), l.DatasetsDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}
