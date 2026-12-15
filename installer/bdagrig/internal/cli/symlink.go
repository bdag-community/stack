package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

// swapSymlink points `link` at `target` atomically: create a new symlink
// next to the old one, then rename it over the old one. os.Rename is
// atomic on the same filesystem, so there is no window where `link` is
// missing or half-written.
func swapSymlink(link, target string) error {
	pending, err := stageLink(link, target)
	if err != nil {
		return err
	}
	defer pending.cancel()
	return pending.commit()
}

type preparedLink struct{ path, link string }

func stageLink(link, target string) (preparedLink, error) {
	if info, err := os.Lstat(link); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return preparedLink{}, fmt.Errorf("refusing to replace a non-link at %s", link)
		}
	} else if !os.IsNotExist(err) {
		return preparedLink{}, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(link), ".bdagrig-link-*")
	if err != nil {
		return preparedLink{}, err
	}
	path := filepath.Join(dir, "next")
	if err := os.Symlink(target, path); err != nil {
		os.Remove(dir)
		return preparedLink{}, err
	}
	return preparedLink{path, link}, nil
}

func (p preparedLink) cancel() {
	os.Remove(p.path)
	os.Remove(filepath.Dir(p.path))
}
func (p preparedLink) commit() error { return os.Rename(p.path, p.link) }
