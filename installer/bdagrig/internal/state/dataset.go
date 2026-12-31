package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"bdag.community/bdagrig/internal/layout"
)

// GenesisDataset is the sentinel dataset value meaning "no snapshot — let
// the node sync its own chain data from genesis and keep it across releases."
const GenesisDataset = "genesis"

// CurrentDataset resolves the node-data symlink inside the current release
// to find which named dataset it's wired up to. This is the "configured"
// answer; cross-check against RunningMount to see what's actually bind
// mounted into the live container, since a container started before a
// dataset swap won't pick up the new symlink until it's recreated.
func CurrentDataset(l layout.Layout) (string, error) {
	link := l.CurrentNodeDataLink()
	info, err := os.Lstat(link)
	if err != nil {
		return "", fmt.Errorf("resolving current dataset: %w", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return GenesisDataset, nil
	}
	target, err := os.Readlink(link)
	if err != nil {
		return "", fmt.Errorf("resolving current dataset: %w", err)
	}
	if !filepath.IsAbs(target) {
		dir, err := filepath.EvalSymlinks(filepath.Dir(link))
		if err != nil {
			return "", err
		}
		target = filepath.Join(dir, target)
	}
	if filepath.Dir(target) == l.DatasetsDir() {
		return filepath.Base(target), nil
	}
	if filepath.Base(target) == "node-data" && filepath.Dir(filepath.Dir(target)) == l.ReleasesDir() {
		if info, err := os.Lstat(target); err == nil && info.IsDir() {
			return GenesisDataset, nil
		}
	}
	if env, err := ReadEnvFile(filepath.Join(l.CurrentLink(), ".env")); err == nil && filepath.IsAbs(env["NODE_DATA_DIR"]) && target == env["NODE_DATA_DIR"] {
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			return GenesisDataset, nil
		}
	}
	return "", fmt.Errorf("unrecognized node-data link at %s", link)
}

// ListDatasets enumerates the named chain-data snapshots available under
// the datasets directory.
func ListDatasets(l layout.Layout) ([]string, error) {
	entries, err := os.ReadDir(l.DatasetsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
			continue
		}
		// A symlinked dataset (see `dataset add`) reports IsDir() false here
		// since ReadDir doesn't follow symlinks - re-check with Stat, which
		// does, before deciding it's not a dataset.
		if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(l.DatasetsDir(), e.Name())); err == nil && info.IsDir() {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)
	return names, nil
}
