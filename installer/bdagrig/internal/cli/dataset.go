package cli

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func newDatasetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dataset",
		Short: "Fetch and list chain-data snapshots",
	}
	cmd.AddCommand(newDatasetFetchCmd(), newDatasetListCmd(), newDatasetAddCmd())
	return cmd
}

func newDatasetAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <name> <path>",
		Short: "Register an existing local directory as a dataset by symlinking to it (no copy)",
		Long: `add points a dataset name at chain-data you already have on disk, instead
of fetching an archive. bdagrig only ever symlinks to <path> — nothing is
copied or moved, so this works regardless of the source directory's size
or ownership (e.g. root-owned data from a Docker bind mount).`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return addLocalDataset(layout.New(), args[0], args[1])
		},
	}
}

func addLocalDataset(l layout.Layout, name, path string) error {
	if err := l.EnsureHome(); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("%s: %w", abs, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", abs)
	}
	dest := l.DatasetDir(name)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("dataset %s already exists at %s", name, dest)
	}
	if err := os.Symlink(abs, dest); err != nil {
		return fmt.Errorf("linking dataset %s -> %s: %w", name, abs, err)
	}
	fmt.Printf("linked dataset %s -> %s (no copy)\n", name, abs)
	return nil
}

func newDatasetFetchCmd() *cobra.Command {
	var name, sha256sum string
	cmd := &cobra.Command{
		Use:   "fetch --url <url>",
		Short: "Download and unpack a chain-data snapshot (.zip or .tar.gz)",
		RunE: func(cmd *cobra.Command, args []string) error {
			url, _ := cmd.Flags().GetString("url")
			if url == "" {
				return fmt.Errorf("--url is required")
			}
			l := layout.New()
			if name == "" {
				name = datasetNameFromURL(url)
			}
			destDir := l.DatasetDir(name)
			if _, err := os.Stat(destDir); err == nil {
				fmt.Printf("dataset %s already fetched\n", name)
				return nil
			}
			fmt.Printf("downloading dataset %s\n", name)
			return fetchDataset(l, name, url, sha256sum)
		},
	}
	cmd.Flags().String("url", "", "URL of the dataset archive (.zip or .tar.gz/.tgz)")
	cmd.Flags().StringVar(&name, "name", "", "name to store the dataset under (default: derived from the URL)")
	cmd.Flags().StringVar(&sha256sum, "sha256", "", "expected sha256 of the downloaded archive (optional but recommended)")
	cmd.MarkFlagRequired("url")
	return cmd
}

func newDatasetListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List downloaded datasets and which one is active",
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			names, err := state.ListDatasets(l)
			if err != nil {
				return err
			}
			active, _ := state.CurrentDataset(l)
			if len(names) == 0 {
				fmt.Printf("no datasets downloaded yet; run `bdagrig dataset fetch --url <url>`\n")
				return nil
			}
			for _, name := range names {
				marker := " "
				if name == active {
					marker = "*"
				}
				fmt.Printf("%s %s\n", marker, name)
			}
			return nil
		},
	}
}

func datasetNameFromURL(url string) string {
	base := filepath.Base(url)
	for _, ext := range []string{".tar.gz", ".tgz", ".zip"} {
		if strings.HasSuffix(base, ext) {
			return strings.TrimSuffix(base, ext)
		}
	}
	return base
}

func fetchDataset(l layout.Layout, name, url, expectedSHA256 string) error {
	if err := l.EnsureHome(); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "bdagrig-dataset-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, filepath.Base(url))
	if err := downloadFile(url, archivePath); err != nil {
		return fmt.Errorf("downloading %s: %w", url, err)
	}

	if expectedSHA256 != "" {
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		got, err := sha256Hex(f)
		f.Close()
		if err != nil {
			return err
		}
		if got != expectedSHA256 {
			return fmt.Errorf("checksum mismatch for %s (want %s, got %s)", url, expectedSHA256, got)
		}
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	switch {
	case strings.HasSuffix(archivePath, ".zip"):
		if err := unzip(archivePath, extractDir); err != nil {
			return fmt.Errorf("extracting %s: %w", archivePath, err)
		}
	case strings.HasSuffix(archivePath, ".tar.gz"), strings.HasSuffix(archivePath, ".tgz"):
		if err := untargz(archivePath, extractDir); err != nil {
			return fmt.Errorf("extracting %s: %w", archivePath, err)
		}
	default:
		return fmt.Errorf("unsupported archive format for %s (expected .zip, .tar.gz, or .tgz)", archivePath)
	}

	// Unlike release archives (see flattenSingleRootDir), a dataset archive's
	// top-level directory is plausibly meaningful chain-data structure (e.g.
	// a "mainnet" network directory node-data expects to find), not build
	// wrapper cruft — so extracted contents are staged as-is, unflattened.
	dest := l.DatasetDir(name)
	if err := os.Rename(extractDir, dest); err != nil {
		return fmt.Errorf("moving dataset into %s: %w", dest, err)
	}
	fmt.Printf("downloaded dataset %s -> %s\n", name, dest)
	return nil
}

func downloadFile(url, destPath string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, resp.Body)
	return err
}

func untargz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		path := filepath.Join(destDir, hdr.Name)
		if !strings.HasPrefix(path, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("tar entry %q escapes destination directory", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		}
	}
}
