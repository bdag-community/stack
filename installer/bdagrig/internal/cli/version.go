package cli

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

// defaultStackReleaseRepo is the public distribution repository for stack
// release payloads. The private stack repository builds the payloads, then
// publishes them here so operators can fetch releases without private
// source access. Override with BDAGRIG_STACK_RELEASE_REPO (e.g. to point
// at a fork or a staging repo while testing).
const defaultStackReleaseRepo = "bdag-community/bdag-stack-releases"

const stackReleaseRepoEnv = "BDAGRIG_STACK_RELEASE_REPO"

func stackReleaseRepo() string {
	if v := os.Getenv(stackReleaseRepoEnv); v != "" {
		return v
	}
	return defaultStackReleaseRepo
}

// ghExecErr wraps an error from a gh invocation run via Output(), folding in
// stderr when available so failures aren't reduced to a bare "exit status 1".
func ghExecErr(action string, err error) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
		return fmt.Errorf("%s: %s", action, strings.TrimSpace(string(exitErr.Stderr)))
	}
	return fmt.Errorf("%s: %w", action, err)
}

func newVersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release",
		Short: "Fetch and list downloaded stack releases",
	}
	cmd.AddCommand(newOrdinaryInstallCmd(), newVersionFetchCmd(), newVersionListCmd(), newVersionCheckCmd())
	return cmd
}

func newVersionFetchCmd() *cobra.Command {
	var tag, channel, arch string
	var skipVerify bool
	cmd := &cobra.Command{
		Use:   "fetch",
		Short: "Download the latest (or a specific) release from " + stackReleaseRepo(),
		Long: `With no flags, fetches the newest stack release published on ` + stackReleaseRepo() + `
including prereleases. Use --channel stable to select stable releases
or --tag to pin an exact release.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			if arch == "" {
				arch = defaultArch()
			}
			return fetchFromGitHub(l, tag, channel, arch, skipVerify)
		},
	}
	cmd.Flags().StringVar(&tag, "tag", "", "exact release tag to fetch (default: newest)")
	cmd.Flags().StringVar(&channel, "channel", "", "stable (non-prerelease only) or rc; default: any")
	cmd.Flags().StringVar(&arch, "arch", "", "amd64 or arm64 (default: this host's arch)")
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "skip checksum verification for legacy releases only")
	return cmd
}

func newVersionCheckCmd() *cobra.Command {
	var autoYes bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check whether the latest stable release is downloaded, and offer to fetch it",
		Long: `check compares the active version against the newest non-prerelease
release on ` + stackReleaseRepo() + `. It only ever tracks the stable channel: if
the active version is itself a release candidate, check skips entirely
rather than nagging an RC deployment to jump to stable.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVersionCheck(layout.New(), autoYes)
		},
	}
	cmd.Flags().BoolVarP(&autoYes, "yes", "y", false, "fetch automatically without prompting")
	return cmd
}

func runVersionCheck(l layout.Layout, autoYes bool) error {
	current, currErr := state.CurrentRelease(l)
	if currErr == nil && isReleaseCandidate(current) {
		fmt.Printf("active version %s is a release candidate; version check only tracks the stable channel — skipping\n", current.Version)
		return nil
	}

	latest, err := resolveLatestTag("stable")
	if err != nil {
		return err
	}

	if currErr == nil && current.Version == latest {
		fmt.Printf("already on the latest stable version (%s)\n", latest)
		return nil
	}
	if _, err := os.Stat(l.ReleaseDir(latest)); err == nil {
		fmt.Printf("%s is already downloaded\n", latest)
		return nil
	}

	fmt.Printf("a newer stable version is available: %s", latest)
	if currErr == nil {
		fmt.Printf(" (currently on %s)", current.Version)
	}
	fmt.Println()

	if !autoYes {
		reader := bufio.NewReader(os.Stdin)
		if !promptYesNo(reader, "Fetch it now", false) {
			return nil
		}
	}

	return fetchFromGitHub(l, latest, "stable", defaultArch(), false)
}

func isReleaseCandidate(r state.Release) bool {
	if strings.EqualFold(r.Metadata["BDAG_RELEASE_CHANNEL"], "rc") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Version), "-rc")
}

func newVersionListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List downloaded (staged) versions",
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			releases, err := state.ListReleases(l)
			if err != nil {
				return err
			}
			active, _ := state.CurrentRelease(l)
			if len(releases) == 0 {
				fmt.Printf("no versions downloaded yet; run `bdagrig release fetch`\n")
				return nil
			}
			for _, r := range releases {
				marker := " "
				if r.Version == active.Version {
					marker = "*"
				}
				fmt.Printf("%s %s\n", marker, r.Version)
			}
			return nil
		},
	}
}

func defaultArch() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	default:
		return "amd64"
	}
}

// stagePayload moves a scratch directory bdagrig already owns (extracted
// from a GitHub download) into releases/<version>.
func stagePayload(l layout.Layout, version, src string) error {
	if err := l.EnsureHome(); err != nil {
		return err
	}
	dest := l.ReleaseDir(version)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("release %s is already staged at %s", version, dest)
	}
	if err := os.Rename(src, dest); err != nil {
		return fmt.Errorf("moving payload into %s: %w", dest, err)
	}
	fmt.Printf("downloaded %s -> %s\n", version, dest)
	fmt.Printf("run `bdagrig config` (or `bdagrig config set version %s`) then `bdagrig up`\n", version)
	return nil
}

// --- GitHub release fetch ---

type ghRelease struct {
	TagName      string    `json:"tagName"`
	IsPrerelease bool      `json:"isPrerelease"`
	PublishedAt  time.Time `json:"publishedAt"`
}

type ghReleaseAssets struct {
	Assets []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func fetchFromGitHub(l layout.Layout, tag, channel, arch string, skipVerify bool) error {
	if tag == "" {
		resolved, err := resolveLatestTag(channel)
		if err != nil {
			return err
		}
		tag = resolved
	}

	var trust ordinaryTrust
	if tag == ordinaryRelease {
		var err error
		trust, err = ordinaryTrustRecord(arch, skipVerify)
		if err != nil {
			return err
		}
	} else if _, err := os.Stat(l.ReleaseDir(tag)); err == nil {
		fmt.Printf("%s already fetched\n", tag)
		return nil
	}
	fmt.Printf("downloading %s\n", tag)

	public := tag == ordinaryRelease && stackReleaseRepo() == defaultStackReleaseRepo
	zipName := ordinaryPrefix + arch + ".zip"
	shaName := zipName + ".sha256"
	if !public {
		var err error
		zipName, shaName, err = findReleaseAsset(tag, arch)
		if err != nil {
			return err
		}
	}

	// Stage the scratch download inside ReleasesDir rather than the system
	// temp dir: stagePayload later os.Rename()s the extracted payload into
	// ReleaseDir(tag), and rename() fails with "invalid cross-device link"
	// if the source and destination aren't on the same filesystem (common
	// when BDAGRIG_HOME lives outside of /tmp's mount, e.g. a plain ./bdagrig).
	if err := l.EnsureHome(); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(l.ReleasesDir(), "bdagrig-fetch-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	names := []string{zipName, shaName}
	if tag == ordinaryRelease {
		if zipName != ordinaryPrefix+arch+".zip" || shaName != zipName+".sha256" {
			return fmt.Errorf("unexpected Ordinary-Sync asset name")
		}
		names = append(names, "release-key.pem", "release-auth-manifest.json", "release-auth-manifest.json.sig", "bootstrap.sh")
	}
	if public {
		for _, name := range names {
			if err := fetchPublicAsset(tmpDir, name); err != nil {
				return err
			}
		}
	} else {
		args := []string{"release", "download", tag, "--repo", stackReleaseRepo(), "--dir", tmpDir}
		for _, name := range names {
			args = append(args, "--pattern", name)
		}
		dl := exec.Command("gh", args...)
		dl.Stdout = os.Stdout
		dl.Stderr = os.Stderr
		if err := dl.Run(); err != nil {
			return fmt.Errorf("gh release download: %w", err)
		}
	}

	if tag == ordinaryRelease {
		if err := authenticateOrdinary(tmpDir, arch, trust); err != nil {
			return fmt.Errorf("refusing to stage unauthenticated release: %w", err)
		}
	}
	zipPath := filepath.Join(tmpDir, zipName)
	if !skipVerify {
		if err := verifyDownloadedZip(zipPath, filepath.Join(tmpDir, shaName)); err != nil {
			return fmt.Errorf("checksum verification failed, refusing to stage: %w", err)
		}
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := unzip(zipPath, extractDir); err != nil {
		return fmt.Errorf("extracting %s: %w", zipName, err)
	}
	payloadRoot, err := flattenSingleRootDir(extractDir)
	if err != nil {
		return fmt.Errorf("inspecting extracted payload: %w", err)
	}

	if tag == ordinaryRelease {
		if filepath.Base(payloadRoot) != ordinaryPrefix+arch {
			return fmt.Errorf("archive root does not match release target")
		}
		dir := l.ReleaseDir(tag)
		if _, err := os.Lstat(dir); err == nil {
			if err := matchOrdinaryStage(payloadRoot, dir); err != nil {
				return fmt.Errorf("already staged release failed comparison: %w", err)
			}
			fmt.Printf("%s already fetched and reverified\n", tag)
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return stagePayload(l, tag, payloadRoot)
}

// flattenSingleRootDir handles the common release-archive shape where
// everything is nested one level down inside a single named directory
// (e.g. stack's own release zips extract into
// pool-stack-docker-<tag>-linux-<arch>/). If dir contains exactly one
// entry and it's a directory, that's the real payload root; otherwise dir
// itself already is.
func flattenSingleRootDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) == 1 && entries[0].IsDir() {
		return filepath.Join(dir, entries[0].Name()), nil
	}
	return dir, nil
}

func resolveLatestTag(channel string) (string, error) {
	out, err := exec.Command("gh", "release", "list", "--repo", stackReleaseRepo(),
		"--json", "tagName,isPrerelease,publishedAt", "--limit", "100").Output()
	if err != nil {
		return "", ghExecErr("gh release list", err)
	}
	var releases []ghRelease
	if err := json.Unmarshal(out, &releases); err != nil {
		return "", fmt.Errorf("parsing gh release list output: %w", err)
	}
	sort.Slice(releases, func(i, j int) bool { return releases[i].PublishedAt.After(releases[j].PublishedAt) })

	for _, r := range releases {
		if !isStackReleaseTag(r.TagName) {
			continue
		}
		switch channel {
		case "stable":
			if !r.IsPrerelease {
				return r.TagName, nil
			}
		case "rc":
			if r.IsPrerelease {
				return r.TagName, nil
			}
		default:
			return r.TagName, nil
		}
	}
	return "", fmt.Errorf("no stack release found for channel %q on %s", channel, stackReleaseRepo())
}

func isStackReleaseTag(tag string) bool {
	return strings.HasPrefix(tag, "stack-")
}

func findReleaseAsset(tag, arch string) (zipName, shaName string, err error) {
	out, err := exec.Command("gh", "release", "view", tag, "--repo", stackReleaseRepo(), "--json", "assets").Output()
	if err != nil {
		return "", "", ghExecErr(fmt.Sprintf("gh release view %s", tag), err)
	}
	var parsed ghReleaseAssets
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", "", fmt.Errorf("parsing gh release view output: %w", err)
	}
	suffix := fmt.Sprintf("-linux-%s.zip", arch)
	for _, a := range parsed.Assets {
		if strings.HasSuffix(a.Name, suffix) {
			return a.Name, a.Name + ".sha256", nil
		}
	}
	return "", "", fmt.Errorf("no release asset ending in %q found on %s for tag %s", suffix, stackReleaseRepo(), tag)
}

// verifyDownloadedZip checks a downloaded archive against its .sha256
// sidecar, in the same "<hash>  <filename>" format checksums.txt uses.
func verifyDownloadedZip(zipPath, shaPath string) error {
	shaBytes, err := os.ReadFile(shaPath)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(shaBytes))
	if len(fields) == 0 {
		return fmt.Errorf("%s is empty", shaPath)
	}
	want := fields[0]

	f, err := os.Open(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	got, err := sha256Hex(f)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s: checksum mismatch (want %s, got %s)", zipPath, want, got)
	}
	return nil
}

func unzip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		path := filepath.Join(destDir, f.Name)
		if !strings.HasPrefix(path, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("zip entry %q escapes destination directory", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, f.Mode()); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := extractZipFile(f, path); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(f *zip.File, destPath string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}

// fetchPublicAsset downloads a fixed public release asset without a GitHub
// account or API. The caller still authenticates the manifest before use.
func fetchPublicAsset(dir, name string) error {
	const base = "https://github.com/" + defaultStackReleaseRepo + "/releases/download/" + ordinaryRelease + "/"
	out, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	cmd := exec.Command("curl", "--disable", "--fail", "--silent", "--show-error", "--location", "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "30", "--max-time", "1800", base+name)
	cmd.Stdout, cmd.Stderr = out, os.Stderr
	err = cmd.Run()
	closeErr := out.Close()
	if err != nil {
		return fmt.Errorf("download public asset %s: %w", name, err)
	}
	return closeErr
}
