// Offline regression for bdagrig f52bfbe and the Stack f13aada node bind.
// The Docker stand-in records the launch inputs only. No container is started.
package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func TestR09GenesisStore(t *testing.T) {
	const old, next = "stack-v0.1.0", "stack-v0.2.0"
	for _, scenario := range []string{"same-version", "upgrade", "stale-target", "dangling-target",
		"missing-release", "missing-active-store", "bad-checksum", "rollback", "legacy-env", "custom-path",
		"launch-error", "rollback-error", "omitted-checksums", "missing-line", "staged-other", "pool-default", "override", "blocked-link", "clear-payout"} {
		t.Run(scenario, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			home := t.TempDir()
			t.Setenv("BDAGRIG_HOME", home)
			t.Setenv("HOME", home)
			t.Setenv("PATH", home) // docker resolves exclusively to the stub below
			for _, k := range []string{"COMPOSE_PROJECT_NAME", "BDAG_STACK_HOST_ROOT", "POSTGRES_PASSWORD", "NODE_DATA_DIR", "COMPOSE_FILE", "PG_URL"} {
				t.Setenv(k, "")
				must(os.Unsetenv(k))
			}
			t.Setenv("SIMULATE_FAILURE", "0")
			must(os.Unsetenv("NODE_DATA_DIR"))
			t.Setenv("BDAG_ENABLE_NODE_MINING", "1")
			t.Chdir(home)
			l := layout.New()
			must(l.EnsureHome())
			write := func(name, data string) {
				t.Helper()
				must(os.MkdirAll(filepath.Dir(name), 0755))
				must(os.WriteFile(name, []byte(data), 0600))
			}
			trace := filepath.Join(home, "docker-call")
			stub := filepath.Join(home, "docker")
			write(stub, "#!/bin/sh\nset -eu\n[ -z \"${BDAG_ENABLE_NODE_MINING-}\" ] || exit 77\n[ \"$SIMULATE_FAILURE\" = 0 ] || exit 2\n"+
				"[ \"$1\" = compose ] && [ \"$2\" = -f ] && [ \"$3\" = \"$PWD/docker-compose.yml\" ] || exit 90\n"+
				"printf '%s\\n%s\\n' \"$PWD\" \"${NODE_DATA_DIR-}\" > \"$BDAGRIG_HOME/docker-call\"\n")
			must(os.Chmod(stub, 0700))
			stage := func(v string) {
				t.Helper()
				dir, err := os.MkdirTemp(l.ReleasesDir(), "staged-")
				must(err)
				var sums strings.Builder
				for _, name := range strings.Fields("blockdag-node nodeworker mining-pool poolworker dashboard-api dashboard node-dashboard pool-schema-init") {
					body := "synthetic inert " + v + " " + name + "\n"
					write(filepath.Join(dir, "bin", name), body)
					must(os.Chmod(filepath.Join(dir, "bin", name), 0700))
					fmt.Fprintf(&sums, "%x  bin/%s\n", sha256.Sum256([]byte(body)), name)
				}
				// This store fixture uses inert process doubles. The wallet helper
				// is verified just like any other packaged executable.
				walletStub := "#!/bin/sh\nset -eu\nif [ \"$#\" -eq 2 ]; then umask 077; : > \"$2\"; exit; fi\nprintf '%s\\n' 0x00000000000000000000000000000000000000a1\n"
				walletPath := filepath.Join(dir, "bin", "pool-wallet-init")
				write(walletPath, walletStub)
				must(os.Chmod(walletPath, 0700))
				fmt.Fprintf(&sums, "%x  bin/pool-wallet-init\n", sha256.Sum256([]byte(walletStub)))
				payerStub := "#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = --wallet-address ] && [ -f \"$POOL_WALLET_ENV_FILE\" ] || exit 2\necho 0x00000000000000000000000000000000000000a1\n"
				payerPath := filepath.Join(dir, "bin", "pool-payer")
				write(payerPath, payerStub)
				must(os.Chmod(payerPath, 0700))
				fmt.Fprintf(&sums, "%x  bin/pool-payer\n", sha256.Sum256([]byte(payerStub)))
				write(filepath.Join(dir, "checksums.txt"), sums.String())
				write(filepath.Join(dir, "release-payload.env"), "BDAG_RELEASE_VERSION="+v+"\nBDAG_STACK_RELEASE_TAG="+v+"\n")
				write(filepath.Join(dir, "node.conf.example"), "datadir=/var/lib/bdagStack/node\n")
				write(filepath.Join(dir, "docker-compose.yml"), "services:\n  node:\n    volumes:\n      - ${NODE_DATA_DIR:-./node-data}:/var/lib/bdagStack/node\n")
				must(stagePayload(l, v, dir))
				must(verifyChecksums(l.ReleaseDir(v)))
			}
			apply := func(v string) error {
				t.Helper()
				kind := "node"
				if scenario == "pool-default" {
					kind = "pool"
				}
				must(config.Save(l, config.Config{Version: v, Dataset: state.GenesisDataset, DeployKind: kind}))
				return applyConfig(l, false)
			}
			// Model just the reviewed Compose expression for simple unquoted
			// paths. Resolve relative paths from the actual launch directory.
			bind := func(v string) string {
				t.Helper()
				raw, err := os.ReadFile(trace)
				must(err)
				must(os.Remove(trace))
				fields := strings.Split(string(raw), "\n")
				if len(fields) != 3 || fields[0] != l.ReleaseDir(v) {
					t.Fatalf("unexpected compose directory for %s", v)
				}
				env, err := state.ReadEnvFile(filepath.Join(fields[0], ".env"))
				must(err)
				data := fields[1]
				if data == "" {
					data = env["NODE_DATA_DIR"]
				}
				if data == "" {
					data = "./node-data"
				}
				if !filepath.IsAbs(data) {
					data = filepath.Join(fields[0], data)
				}
				actual, err := filepath.EvalSymlinks(data)
				must(err)
				if !strings.HasPrefix(actual, home+string(os.PathSeparator)) {
					t.Fatal("bind outside test workspace")
				}
				current, err := state.CurrentRelease(l)
				must(err)
				if current.Version != v {
					t.Fatalf("current=%s, launched=%s", current.Version, v)
				}
				dataset, err := state.CurrentDataset(l)
				must(err)
				if dataset != state.GenesisDataset {
					t.Errorf("genesis reported as %q", dataset)
				}
				return actual
			}
			stage(old)
			oldRoot := l.ReleaseDir(old)
			if scenario == "custom-path" {
				must(os.MkdirAll(filepath.Join(oldRoot, "custom"), 0700))
				write(filepath.Join(oldRoot, ".env"), "NODE_DATA_DIR=./custom\n")
			}
			must(apply(old))
			original := bind(old)
			conf, err := os.ReadFile(filepath.Join(oldRoot, "node.conf"))
			must(err)
			if !strings.Contains(string(conf), "datadir=") {
				t.Fatal("node configuration was not prepared")
			}
			oldEnv := filepath.Join(oldRoot, ".env")
			if scenario == "legacy-env" {
				write(oldEnv, "CUSTOM_SETTING=keep\nBDAG_ENABLE_NODE_MINING=0\nPOOL_COINBASE_ADDRESS=keep-payout\n")
				write(filepath.Join(oldRoot, "node.conf"), "custom=true\n")
			}
			expected := map[string]os.FileInfo{}
			for _, name := range []string{"mainnet/BdagChain/CURRENT", "mainnet/bdageth/chaindata/CURRENT",
				"mainnet/network.key", "mainnet/peerstore/marker", "mainnet/keystore/marker", "mainnet/metaData"} {
				write(filepath.Join(original, name), "synthetic "+name)
				info, err := os.Stat(filepath.Join(original, name))
				must(err)
				expected[name] = info
			}
			dirInfo, err := os.Stat(original)
			must(err)
			same := func(actual string) {
				t.Helper()
				got, err := os.Stat(actual)
				must(err)
				if !os.SameFile(got, dirInfo) {
					t.Fatalf("genesis store bypassed: wanted %s, Compose selected %s", original, actual)
				}
				for name, info := range expected {
					now, err := os.Stat(filepath.Join(actual, name))
					must(err)
					b, err := os.ReadFile(filepath.Join(actual, name))
					must(err)
					if !os.SameFile(info, now) || string(b) != "synthetic "+name {
						t.Fatal("changed store object", name)
					}
				}
			}
			if scenario == "same-version" {
				must(apply(old))
				same(bind(old))
				return
			}
			if scenario != "missing-release" {
				stage(next)
			}
			target := filepath.Join(l.ReleaseDir(next), "node-data")
			foreign := filepath.Join(target, "mainnet", "BdagChain", "CURRENT")
			switch scenario {
			case "stale-target":
				write(foreign, "stale")
				write(filepath.Join(target, "mainnet", "bdageth", "chaindata", "CURRENT"), "stale")
			case "dangling-target":
				must(os.Symlink("missing-dir", target))
			case "missing-active-store":
				must(os.Rename(original, original+".held"))
			case "blocked-link":
				must(os.Mkdir(filepath.Join(l.ReleaseDir(next), state.PreviousLink), 0700))
			case "clear-payout":
				write(oldEnv, "POOL_COINBASE_ADDRESS=previous-payout\n")
				currentConfig, err := config.Load(l)
				must(err)
				must(currentConfig.Set("mining.payout-address", ""))
				must(config.Save(l, currentConfig))
				must(applyConfig(l, false))
				same(bind(old))
				newSettings, err := state.ReadEnvFile(oldEnv)
				must(err)
				if newSettings["POOL_COINBASE_ADDRESS"] != "" {
					t.Fatal("explicitly cleared payout is still active")
				}
				return
			case "omitted-checksums":
				must(os.Remove(filepath.Join(l.ReleaseDir(next), "checksums.txt")))
			case "missing-line":
				path := filepath.Join(l.ReleaseDir(next), "checksums.txt")
				b, err := os.ReadFile(path)
				must(err)
				_, rest, _ := strings.Cut(string(b), "\n")
				write(path, rest)
			case "launch-error":
				t.Setenv("SIMULATE_FAILURE", "1")
			case "override":
				t.Setenv("COMPOSE_PROJECT_NAME", "other")
			case "bad-checksum":
				write(filepath.Join(l.ReleaseDir(next), "bin", "blockdag-node"), "damaged")
			}
			err = apply(next)
			if scenario == "blocked-link" || scenario == "omitted-checksums" || scenario == "missing-line" || scenario == "launch-error" ||
				scenario == "override" || scenario == "bad-checksum" || scenario == "missing-release" || scenario == "missing-active-store" ||
				scenario == "stale-target" || scenario == "dangling-target" {
				if err == nil {
					t.Error("expected cutover to be held")
				}
				if _, err := os.Stat(trace); !os.IsNotExist(err) {
					t.Error("Docker invoked or call status indeterminate")
				}
				cur, err := state.CurrentRelease(l)
				must(err)
				if cur.Version != old {
					t.Errorf("current moved to %s", cur.Version)
				}
				if scenario == "missing-active-store" {
					same(original + ".held")
				} else {
					same(original)
				}
				if scenario == "stale-target" {
					raw, err := os.ReadFile(foreign)
					must(err)
					if string(raw) != "stale" {
						t.Error("foreign store changed")
					}
				}
				if scenario == "launch-error" {
					t.Setenv("SIMULATE_FAILURE", "0")
					must(apply(next))
					same(bind(next))
				}
				if scenario == "dangling-target" {
					link, err := os.Readlink(target)
					if err != nil || link != "missing-dir" {
						t.Error("dangling target silently replaced")
					}
				}
				return
			}
			must(err)
			upgraded := bind(next)
			if scenario == "legacy-env" || scenario == "pool-default" {
				latest, err := state.ReadEnvFile(filepath.Join(l.ReleaseDir(next), ".env"))
				must(err)
				if latest["COMPOSE_PROJECT_NAME"] != "stack-v010" || latest["BDAG_STACK_HOST_ROOT"] != oldRoot {
					t.Fatal("lost volumes or runtime root")
				}
				if scenario == "pool-default" {
					before, err := state.ReadEnvFile(oldEnv)
					must(err)
					if before["POSTGRES_PASSWORD"] == "" || before["POSTGRES_PASSWORD"] != latest["POSTGRES_PASSWORD"] {
						t.Fatal("pool database setting unavailable or changed")
					}
				} else {
					cfg, err := os.ReadFile(filepath.Join(l.ReleaseDir(next), "node.conf"))
					must(err)
					if string(cfg) != "custom=true\n" || latest["CUSTOM_SETTING"] != "keep" || latest["BDAG_ENABLE_NODE_MINING"] != "0" || latest["POOL_COINBASE_ADDRESS"] != "keep-payout" {
						t.Fatal("lost operator settings")
					}
				}
			}
			if scenario == "upgrade" {
				same(upgraded)
				return
			}
			// Model post-upgrade progress in the directory actually selected.
			marker := "mainnet/BdagChain/advanced"
			write(filepath.Join(upgraded, marker), "synthetic "+marker)
			expected[marker], err = os.Stat(filepath.Join(upgraded, marker))
			must(err)
			// Make an unapplied payload appear newer than the actual previous version.
			for i, v := range []string{old, next} {
				stamp := time.Unix(1700000000+int64(i), 0)
				must(os.Chtimes(l.ReleaseDir(v), stamp, stamp))
			}
			if scenario == "staged-other" {
				stage("stack-v0.1.5")
				stamp := time.Unix(1700000000, 500000000)
				must(os.Chtimes(l.ReleaseDir("stack-v0.1.5"), stamp, stamp))
			}
			rollback := newRollbackCmd()
			rollback.SetArgs([]string{})
			if scenario == "rollback-error" {
				t.Setenv("SIMULATE_FAILURE", "1")
				if err := rollback.Execute(); err == nil {
					t.Fatal("failed rollback reported success")
				}
				after, err := state.CurrentRelease(l)
				must(err)
				saved, err := config.Load(l)
				must(err)
				if after.Version != next || saved.Version != next {
					t.Fatal("failed rollback changed version")
				}
				same(upgraded)
				return
			}
			must(rollback.Execute())
			same(bind(old))
		})
	}
}
