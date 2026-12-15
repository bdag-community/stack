package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
)

const ordinaryRelease = "stack-v0.2.0"
const ordinaryPrefix = "pool-stack-docker-" + ordinaryRelease + "-linux-"

type ordinaryTrust struct {
	Fingerprint string
	Sequence    int64
}

type ordinaryAsset struct {
	SHA  string `json:"sha256"`
	Size int64  `json:"size_bytes"`
}
type ordinaryManifest struct {
	Schema      string `json:"schema"`
	Fingerprint string `json:"release_key_sha256"`
	Release     struct {
		Version  string `json:"version"`
		Sequence int64  `json:"sequence"`
	} `json:"release"`
	Assets map[string]ordinaryAsset `json:"assets"`
}

var ordinaryDigest = regexp.MustCompile("^[0-9a-f]{64}$")

func ordinaryTrustRecord(arch string, skip bool) (ordinaryTrust, error) {
	var t ordinaryTrust
	if skip {
		return t, fmt.Errorf("--skip-verify is unavailable for %s", ordinaryRelease)
	}
	if arch != "amd64" && arch != "arm64" {
		return t, fmt.Errorf("unsupported Ordinary-Sync architecture")
	}
	if os.Getenv("BDAG_RELEASE_VERSION") != ordinaryRelease {
		return t, fmt.Errorf("BDAG_RELEASE_VERSION must match %s", ordinaryRelease)
	}
	t.Fingerprint = os.Getenv("BDAG_RELEASE_KEY_SHA256")
	if !ordinaryDigest.MatchString(t.Fingerprint) {
		return t, fmt.Errorf("BDAG_RELEASE_KEY_SHA256 must come from the operator trust record")
	}
	seq := os.Getenv("BDAG_RELEASE_SEQUENCE")
	n, err := strconv.ParseInt(seq, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != seq {
		return t, fmt.Errorf("BDAG_RELEASE_SEQUENCE must be the approved positive release sequence")
	}
	t.Sequence = n
	return t, nil
}

func ordinaryFile(path string) (ordinaryAsset, error) {
	var rec ordinaryAsset
	info, err := os.Lstat(path)
	if err != nil {
		return rec, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 {
		return rec, fmt.Errorf("expected a nonempty release file %s", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return rec, err
	}
	defer f.Close()
	rec.Size = info.Size()
	rec.SHA, err = sha256Hex(f)
	return rec, err
}

// Only called on the manifest whose detached signature has already been checked.
func matchOrdinaryManifest(data []byte, t ordinaryTrust, arch string, folder string) error {
	var m ordinaryManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("read signed manifest: %w", err)
	}
	if m.Schema != "bdag.release-auth-manifest.v1" || m.Release.Version != ordinaryRelease || m.Release.Sequence != t.Sequence || m.Fingerprint != t.Fingerprint {
		return fmt.Errorf("signed release identity mismatch")
	}
	if len(m.Assets) != 3 {
		return fmt.Errorf("invalid asset count")
	}
	for _, name := range []string{"bootstrap.sh", ordinaryPrefix + "amd64.zip", ordinaryPrefix + "arm64.zip"} {
		rec, ok := m.Assets[name]
		if !ok || rec.Size <= 0 || !ordinaryDigest.MatchString(rec.SHA) {
			return fmt.Errorf("invalid release asset record %s", name)
		}
		if name != "bootstrap.sh" && name != ordinaryPrefix+arch+".zip" {
			continue
		}
		actual, err := ordinaryFile(filepath.Join(folder, name))
		if err != nil {
			return err
		}
		if rec != actual {
			return fmt.Errorf("signed file mismatch for %s", name)
		}
	}
	return nil
}

// Use the publisher's DER public-key fingerprint and OpenSSL raw-message verification.
func authenticateOrdinary(folder, arch string, t ordinaryTrust) error {
	path := func(s string) string { return filepath.Join(folder, s) }
	key, manifest, sig := path("release-key.pem"), path("release-auth-manifest.json"), path("release-auth-manifest.json.sig")
	for _, f := range []string{key, manifest, sig} {
		if _, err := ordinaryFile(f); err != nil {
			return err
		}
	}
	der, err := exec.Command("openssl", "pkey", "-pubin", "-in", key, "-outform", "DER").Output()
	if err != nil || len(der) == 0 {
		return fmt.Errorf("cannot read the release public key with OpenSSL")
	}
	hash := sha256.Sum256(der)
	if hex.EncodeToString(hash[:]) != t.Fingerprint {
		return fmt.Errorf("release public key does not match operator trust record")
	}
	if err := exec.Command("openssl", "pkeyutl", "-verify", "-rawin", "-pubin", "-inkey", key, "-in", manifest, "-sigfile", sig).Run(); err != nil {
		return fmt.Errorf("release manifest signature did not verify: %w", err)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	if err := matchOrdinaryManifest(data, t, arch, folder); err != nil {
		return err
	}
	if local := os.Getenv("BDAGRIG_BOOTSTRAP_FILE"); local != "" {
		running, err := ordinaryFile(local)
		if err != nil {
			return err
		}
		verified, err := ordinaryFile(path("bootstrap.sh"))
		if err != nil {
			return err
		}
		if running != verified {
			return fmt.Errorf("local bootstrap differs from the authenticated release")
		}
	}
	return nil
}

// Compare release-owned files only. Runtime state and operator settings are retained.
func matchOrdinaryStage(fresh, installed string) error {
	return filepath.WalkDir(fresh, func(name string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(fresh, name)
		if err != nil {
			return err
		}
		target := filepath.Join(installed, relative)
		info, err := os.Lstat(target)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if !info.IsDir() {
				return fmt.Errorf("expected directory %s", relative)
			}
			return nil
		}
		want, err := d.Info()
		if err != nil {
			return err
		}
		if !want.Mode().IsRegular() || !info.Mode().IsRegular() || want.Size() != info.Size() || (want.Mode()&0111 != 0) != (info.Mode()&0111 != 0) {
			return fmt.Errorf("staged file metadata differs for %s", relative)
		}
		if want.Size() == 0 {
			return nil
		}
		left, err := ordinaryFile(name)
		if err != nil {
			return err
		}
		right, err := ordinaryFile(target)
		if err != nil {
			return err
		}
		if left != right {
			return fmt.Errorf("staged file differs for %s", relative)
		}
		return nil
	})
}
