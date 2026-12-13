package cli

import (
	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestOrdinaryTrustInputs(t *testing.T) {
	t.Setenv("BDAG_RELEASE_VERSION", ordinaryRelease)
	t.Setenv("BDAG_RELEASE_SEQUENCE", "41")
	t.Setenv("BDAG_RELEASE_KEY_SHA256", strings.Repeat("1", 64))
	if _, err := ordinaryTrustRecord("amd64", false); err != nil {
		t.Fatal(err)
	}
	if _, err := ordinaryTrustRecord("arm64", false); err != nil {
		t.Fatal(err)
	}
	if _, err := ordinaryTrustRecord("amd64", true); err == nil {
		t.Fatal("accepted skip")
	}
	if _, err := ordinaryTrustRecord("unsupported", false); err == nil {
		t.Fatal("target")
	}
	for _, v := range []string{"0", "-1", "01", "", "not-a-number"} {
		t.Setenv("BDAG_RELEASE_SEQUENCE", v)
		if _, err := ordinaryTrustRecord("amd64", false); err == nil {
			t.Fatal(v)
		}
	}
}

func TestOrdinarySelection(t *testing.T) {
	l := layout.Layout{Home: t.TempDir()}
	c, err := ordinarySelection(l)
	if err != nil || c.Dataset != "genesis" || c.DeployKind != "pool" || c.Version != ordinaryRelease {
		t.Fatalf("fresh selection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(l.Home, "config.env")); !os.IsNotExist(err) {
		t.Fatal("unexpected early config write")
	}
	if err := os.Symlink(filepath.Join(l.Home, "old"), l.CurrentLink()); err != nil {
		t.Fatal(err)
	}
	if _, err := ordinarySelection(l); err == nil {
		t.Fatal("missing deployment dataset")
	}
	prior := config.Config{Version: "stack-v0.1.3", Dataset: "operator-store", DeployKind: "pool", Archive: true, MiningAddress: "sample", CoinbaseAddress: "retained", LANInterface: "lab0"}
	if err := prior.Set("mining.enabled", "false"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(l, prior); err != nil {
		t.Fatal(err)
	}
	original, err := config.Load(l)
	if err != nil {
		t.Fatal(err)
	}
	desired := original
	desired.Version = ordinaryRelease
	c, err = ordinarySelection(l)
	if err != nil || !reflect.DeepEqual(c, desired) {
		t.Fatal("settings drift", err)
	}
	after, err := config.Load(l)
	if err != nil || !reflect.DeepEqual(after, original) {
		t.Fatal("config changed before apply")
	}
}

func TestOrdinaryStageComparison(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		if err := os.WriteFile(filepath.Join(dir, "owned"), []byte("same"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(b, ".env"), []byte("operator"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := matchOrdinaryStage(a, b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "owned"), []byte("diff"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := matchOrdinaryStage(a, b); err == nil {
		t.Fatal("different stage accepted")
	}
	if err := os.Remove(filepath.Join(b, "owned")); err != nil {
		t.Fatal(err)
	}
	if err := matchOrdinaryStage(a, b); err == nil {
		t.Fatal("missing stage file accepted")
	}
}

func TestOrdinaryManifestRecords(t *testing.T) {
	dir := t.TempDir()
	trust := ordinaryTrust{strings.Repeat("2", 64), 41}
	m := ordinaryManifest{Schema: "bdag.release-auth-manifest.v1", Fingerprint: trust.Fingerprint, Assets: map[string]ordinaryAsset{}}
	m.Release.Version = ordinaryRelease
	m.Release.Sequence = trust.Sequence
	for _, f := range []string{"bootstrap.sh", ordinaryPrefix + "amd64.zip", ordinaryPrefix + "arm64.zip"} {
		p := filepath.Join(dir, f)
		if err := os.WriteFile(p, []byte("record-only "+f), 0600); err != nil {
			t.Fatal(err)
		}
		rec, err := ordinaryFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m.Assets[f] = rec
	}
	check := func(ok bool) {
		t.Helper()
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range []string{"amd64", "arm64"} {
			err := matchOrdinaryManifest(b, trust, a, dir)
			if (err == nil) != ok {
				t.Fatalf("manifest result %s %v", a, err)
			}
		}
	}
	check(true)
	m.Release.Sequence++
	check(false)
	m.Release.Sequence--
	m.Release.Version = "old"
	check(false)
	m.Release.Version = ordinaryRelease
	m.Fingerprint = strings.Repeat("3", 64)
	check(false)
	m.Fingerprint = trust.Fingerprint
	m.Assets["wrong"] = m.Assets["bootstrap.sh"]
	check(false)
	delete(m.Assets, "wrong")
	if err := os.WriteFile(filepath.Join(dir, "bootstrap.sh"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	check(false)
	delete(m.Assets, "bootstrap.sh")
	check(false)
}
func TestOrdinaryInstallRequiresTag(t *testing.T) {
	c := newOrdinaryInstallCmd()
	c.SetArgs([]string{"--tag", "other"})
	c.SilenceUsage = true
	c.SilenceErrors = true
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "explicit --tag") {
		t.Fatal("wrong version", err)
	}
}
func TestOrdinaryApplyRequiresChecksums(t *testing.T) {
	err := applySelection(layout.Layout{Home: t.TempDir()}, config.Config{Version: ordinaryRelease, Dataset: "genesis"}, true)
	if err == nil || !strings.Contains(err.Error(), "skip-verify") {
		t.Fatal("checksum gate", err)
	}
}
