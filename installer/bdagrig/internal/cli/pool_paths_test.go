package cli

import (
	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only inert files, public placeholders and process recorders. No private material.
func TestPoolContinuity(t *testing.T) {
	const old, next = "stack-v0.1.3", "stack-v0.2.0"
	const address = "0x00000000000000000000000000000000000000a1"
	for _, tc := range strings.Fields("default relative absolute missing-wallet missing-runtime wrong-public conflicting-config override ambiguous overlapping staged-other missing-payer missing-schema missing-init") {
		t.Run(tc, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			home := t.TempDir()
			for _, k := range strings.Fields("HOME BDAGRIG_HOME PATH") {
				t.Setenv(k, home)
			}
			for _, k := range strings.Fields("BDAG_STACK_HOST_ROOT COMPOSE_PROJECT_NAME COMPOSE_FILE NODE_DATA_DIR POOL_WALLET_DIR POOL_WALLET_FILE_NAME POOL_REWARD_RUNTIME_DIR POOL_COINBASE_ADDRESS MINING_POOL_ADDRESS MINING_ADDRESS POOL_PRIVATE_KEY") {
				t.Setenv(k, "")
				must(os.Unsetenv(k))
			}
			t.Chdir(home)
			l := layout.New()
			must(l.EnsureHome())
			write := func(f, s string) {
				t.Helper()
				must(os.MkdirAll(filepath.Dir(f), 0700))
				must(os.WriteFile(f, []byte(s), 0600))
			}
			trace := filepath.Join(home, "launched")
			write(filepath.Join(home, "docker"), "#!/bin/sh\n[ \"$1\" = compose ] || exit 1\n: > \"$BDAGRIG_HOME/launched\"\n")
			must(os.Chmod(filepath.Join(home, "docker"), 0700))
			root := l.ReleaseDir(old)
			for _, v := range []string{old, next} {
				dir := l.ReleaseDir(v)
				var sums strings.Builder
				for _, name := range strings.Fields("blockdag-node nodeworker mining-pool poolworker dashboard-api dashboard node-dashboard pool-wallet-init pool-payer pool-schema-init") {
					if v == next && ((tc == "missing-payer" && name == "pool-payer") || (tc == "missing-schema" && name == "pool-schema-init") || (tc == "missing-init" && name == "pool-wallet-init")) {
						continue
					}
					body := "#!/bin/sh\nexit 1\n"
					if name == "pool-wallet-init" {
						body = "#!/bin/sh\n: > \"$BDAGRIG_HOME/creation-attempt\"\nexit 1\n"
					}
					if name == "pool-payer" {
						body = "#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = --wallet-address ] && [ -f \"$POOL_WALLET_ENV_FILE\" ] || exit 2\nprintf '%s\\n' \"$POOL_WALLET_ENV_FILE\" > '" + home + "/checked'\necho " + address + "\n"
					}
					p := filepath.Join(dir, "bin", name)
					write(p, body)
					must(os.Chmod(p, 0700))
					fmt.Fprintf(&sums, "%x  bin/%s\n", sha256.Sum256([]byte(body)), name)
				}
				write(filepath.Join(dir, "checksums.txt"), sums.String())
				write(filepath.Join(dir, "docker-compose.yml"), "services: {}\n")
				write(filepath.Join(dir, "release-payload.env"), "BDAG_RELEASE_VERSION="+v+"\nBDAG_STACK_RELEASE_TAG="+v+"\n")
			}
			write(filepath.Join(root, "node.conf"), "custom=true\n")
			write(filepath.Join(root, "node-data", "history"), "inert")
			must(os.Symlink(root, l.CurrentLink()))
			wallet, runtime := filepath.Join(root, "pool-wallet"), filepath.Join(root, "pool-runtime")
			settings := "KEEP_ME=yes\n"
			if tc == "relative" {
				wallet = filepath.Join(root, "funds")
				runtime = filepath.Join(root, "journal")
				settings += "POOL_WALLET_DIR=./funds\nPOOL_REWARD_RUNTIME_DIR=./journal\n"
			}
			if tc == "absolute" {
				wallet = filepath.Join(home, "funds")
				runtime = filepath.Join(home, "journal")
				settings += "POOL_WALLET_DIR=" + wallet + "\nPOOL_REWARD_RUNTIME_DIR=" + runtime + "\n"
			}
			if tc == "overlapping" {
				runtime = wallet
				settings += "POOL_REWARD_RUNTIME_DIR=./pool-wallet\n"
			}
			if tc == "override" {
				t.Setenv("POOL_WALLET_DIR", home)
			}
			if tc == "ambiguous" {
				write(filepath.Join(home, "wallet", "pool-payer.env"), "")
			}
			if tc == "staged-other" {
				write(filepath.Join(l.ReleaseDir(next), ".env"), "POOL_WALLET_DIR=./elsewhere\n")
			}
			if tc == "conflicting-config" {
				settings += "POOL_COINBASE_ADDRESS=0x00000000000000000000000000000000000000b2\n"
			}
			write(filepath.Join(root, ".env"), settings)
			private := filepath.Join(wallet, ".env")
			public := filepath.Join(runtime, "wallet-address")
			if tc != "missing-wallet" {
				write(private, "")
			}
			if tc != "missing-runtime" {
				value := address
				if tc == "wrong-public" {
					value = "different"
				}
				write(public, value+"\n")
			}
			before, _ := os.Stat(private)
			valid := tc == "default" || tc == "relative" || tc == "absolute"
			for _, v := range []string{next, next, old, next} {
				err := applySelection(l, config.Config{Version: v, Dataset: state.GenesisDataset, DeployKind: "pool"}, false)
				if _, attempt := os.Stat(filepath.Join(home, "creation-attempt")); !os.IsNotExist(attempt) {
					t.Fatal("called creation helper on upgrade")
				}
				if !valid {
					if err == nil {
						t.Fatal("unexpected acceptance")
					}
					if _, e := os.Stat(trace); !os.IsNotExist(e) {
						t.Fatal("changed services")
					}
					cur, e := state.CurrentRelease(l)
					must(e)
					if cur.Version != old {
						t.Fatal("changed release")
					}
					return
				}
				must(err)
				must(os.Remove(trace))
				env, e := state.ReadEnvFile(filepath.Join(l.ReleaseDir(v), ".env"))
				must(e)
				if env["POOL_WALLET_DIR"] != wallet || env["POOL_REWARD_RUNTIME_DIR"] != runtime || env["KEEP_ME"] != "yes" {
					t.Fatal("wallet or reward location lost at " + v)
				}
				used, e := os.ReadFile(filepath.Join(home, "checked"))
				must(e)
				must(os.Remove(filepath.Join(home, "checked")))
				if strings.TrimSpace(string(used)) != private {
					t.Fatal("wrong wallet selected")
				}
				after, e := os.Stat(private)
				must(e)
				if !os.SameFile(before, after) {
					t.Fatal("wallet replaced")
				}
			}
		})
	}
}
