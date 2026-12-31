//go:build linux

package cli

import (
	"bdag.community/bdagrig/internal/config"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Run the opt-in root case in a private network namespace against the
// SHA-checked offline helpers. No Docker, RPC, persistent wallet or real funds.
func TestPoolWalletElevated(t *testing.T) {
	if os.Getenv("RC1_TEST_OFFLINE_BIN") == "" {
		t.Skip("requires isolated offline helper fixture")
	}
	if os.Geteuid() != 0 {
		t.Fatal("requires private elevated test")
	}
	// Verify this process's own namespace even with a host /sys mount.
	routes, e := os.ReadFile("/proc/net/route")
	if e != nil || len(bytes.Split(bytes.TrimSpace(routes), []byte("\n"))) > 1 {
		t.Fatal("network not isolated")
	}
	t.Setenv("SUDO_UID", "1000")
	t.Setenv("SUDO_GID", "1000")
	dir, err := os.MkdirTemp("/tmp", "rc1-private-owner-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.Chmod(dir, 0711))
	target := filepath.Join(dir, "root-only")
	must(os.MkdirAll(filepath.Join(target, "bin"), 0700))
	for _, name := range []string{"pool-payer", "pool-wallet-init", "pool-schema-init"} {
		raw, e := os.ReadFile(filepath.Join(os.Getenv("RC1_TEST_OFFLINE_BIN"), name))
		must(e)
		dst := filepath.Join(target, "bin", name)
		must(os.WriteFile(dst, raw, 0755))
		must(os.Chmod(dst, 0755))
	}
	newHome := func(name string) poolPaths {
		base := filepath.Join(dir, name)
		must(os.Mkdir(base, 0700))
		must(os.Chown(base, 1000, 1000))
		return poolPaths{fresh: true, wallet: filepath.Join(base, "wallet", ".env"), runtime: filepath.Join(base, "pool-runtime")}
	}
	owner := func(name string, uid uint32, mode os.FileMode) {
		t.Helper()
		f, e := os.Lstat(name)
		must(e)
		u := f.Sys().(*syscall.Stat_t).Uid
		if u != uid || f.Mode().Perm() != mode {
			t.Fatalf("owner/mode mismatch for %s: uid=%d mode=%o want=%d/%o", filepath.Base(name), u, f.Mode().Perm(), uid, mode)
		}
	}
	p := newHome("installer")
	var c config.Config
	must(prepareDefaultPoolWallet(target, &c, p, false))
	owner(filepath.Dir(p.wallet), 1000, 0700)
	owner(p.runtime, 1000, 0700)
	owner(p.wallet, 1000, 0600)
	if !publicPoolAddress.MatchString(c.CoinbaseAddress) || c.MiningAddress != c.CoinbaseAddress {
		t.Fatal("incorrect payee")
	}
	fingerprint := func() [32]byte { data, e := os.ReadFile(p.wallet); must(e); return sha256.Sum256(data) }
	initial := fingerprint()
	pub := filepath.Join(p.runtime, "wallet-address")
	must(os.WriteFile(pub, []byte(c.MiningAddress+"\n"), 0600))
	must(os.Chown(pub, 1000, 1000))
	p.fresh = false
	var next config.Config
	must(prepareDefaultPoolWallet(target, &next, p, false))
	if next.MiningAddress != c.MiningAddress || initial != fingerprint() {
		t.Fatal("wallet changed during revalidation")
	}
	next.CoinbaseAddress = fmt.Sprintf("0x%040x", 99)
	if prepareDefaultPoolWallet(target, &next, p, false) == nil || initial != fingerprint() {
		t.Fatal("payee mismatch accepted")
	}
	// Existing root-owned files must never be reassigned to an installer.
	bad := newHome("wrong-owner")
	must(os.Mkdir(filepath.Dir(bad.wallet), 0700))
	must(os.WriteFile(bad.wallet, []byte("private control"), 0600))
	if prepareDefaultPoolWallet(target, &config.Config{}, bad, false) == nil {
		t.Fatal("accepted foreign owner")
	}
	owner(bad.wallet, 0, 0600)
	bad = newHome("wrong-link")
	must(os.Symlink(filepath.Dir(p.wallet), filepath.Dir(bad.wallet)))
	if prepareDefaultPoolWallet(target, &config.Config{}, bad, false) == nil || initial != fingerprint() {
		t.Fatal("accepted link")
	}
}
