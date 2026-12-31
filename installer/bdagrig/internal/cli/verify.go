package cli

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// verifyChecksums re-hashes the binaries listed in a release's
// checksums.txt. The file's recorded paths are absolute paths from the
// machine that built the release (e.g.
// /build/stack/bin/blockdag-node), so this
// matches on basename against releaseDir/bin/<name> rather than the
// recorded path.
func verifyChecksums(releaseDir string) error {
	path := filepath.Join(releaseDir, "checksums.txt")
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return fmt.Errorf("malformed checksum manifest")
		}
		name := filepath.Base(fields[1])
		if seen[name] {
			return fmt.Errorf("duplicate checksum for %s", name)
		}
		seen[name] = true
		wantHash, recordedPath := fields[0], fields[1]
		binPath := filepath.Join(releaseDir, "bin", filepath.Base(recordedPath))
		gotHash, err := sha256File(binPath)
		if err != nil {
			return fmt.Errorf("%s: %w", binPath, err)
		}
		if gotHash != wantHash {
			return fmt.Errorf("%s: checksum mismatch (want %s, got %s)", binPath, wantHash, gotHash)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !seen["blockdag-node"] {
		return fmt.Errorf("no blockdag-node checksum")
	}
	entries, err := os.ReadDir(filepath.Join(releaseDir, "bin"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !seen[entry.Name()] {
			return fmt.Errorf("unverified bin entry %s", entry.Name())
		}
	}
	return nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sha256Hex hashes an already-open reader, for verifying downloaded
// archives before they're ever extracted to disk.
func sha256Hex(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
