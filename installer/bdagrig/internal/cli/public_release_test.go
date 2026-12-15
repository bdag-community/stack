package cli

import (
	"bdag.community/bdagrig/internal/layout"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Drive the usual fetch with no gh, profile or login. The transport fixture
// supplies only inert data, which must never pass authentication or stage.
func TestPublicOrdinaryNoAccount(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("HOME", root)
			t.Setenv("BDAGRIG_HOME", root)
			t.Setenv(stackReleaseRepoEnv, "")
			t.Setenv("BDAG_RELEASE_VERSION", ordinaryRelease)
			t.Setenv("BDAG_RELEASE_SEQUENCE", "1")
			t.Setenv("BDAG_RELEASE_KEY_SHA256", strings.Repeat("1", 64))
			t.Setenv("PATH", root)
			t.Setenv("GH_TOKEN", "")
			t.Setenv("GITHUB_TOKEN", "")
			stub := "#!/bin/sh\n[ \"$1\" = --disable ] || exit 2\nfor arg; do last=$arg; done\nprintf '%s\\n' \"$last\" >> \"$HOME/requests\"\nprintf 'fixture'\n"
			if err := os.WriteFile(filepath.Join(root, "curl"), []byte(stub), 0700); err != nil {
				t.Fatal(err)
			}
			l := layout.New()
			err := fetchFromGitHub(l, ordinaryRelease, "", arch, false)
			if err == nil || !strings.Contains(err.Error(), "refusing to stage unauthenticated release") {
				t.Fatalf("unexpected boundary %v", err)
			}
			requests, err := os.ReadFile(filepath.Join(root, "requests"))
			if err != nil {
				t.Fatal(err)
			}
			name := ordinaryPrefix + arch + ".zip"
			want := []string{name, name + ".sha256", "release-key.pem", "release-auth-manifest.json", "release-auth-manifest.json.sig", "bootstrap.sh"}
			base := "https://github.com/bdag-community/bdag-stack-releases/releases/download/stack-v0.2.0/"
			if string(requests) != base+strings.Join(want, "\n"+base)+"\n" {
				t.Fatalf("unexpected asset set %s", requests)
			}
			if _, err = os.Lstat(l.ReleaseDir(ordinaryRelease)); !os.IsNotExist(err) {
				t.Fatal("unexpected release stage")
			}
		})
	}
}
