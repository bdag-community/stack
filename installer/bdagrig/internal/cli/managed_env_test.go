package cli

import (
	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedComposeSettings(t *testing.T) {
	keys := []string{"PUID", "PGID", "BDAG_NETWORK", "NODE_ARGS_APPEND", "COMPOSE_ENV_FILES", "COMPOSE_FILE", "COMPOSE_PROFILES", "POOL_PAYER_REPLICAS", "POOL_RUNTIME_ADMIN_ENABLED", "DASHBOARD_BINARY", "POOL_WALLET_PUBLIC_REQUIRED"}
	for _, k := range keys {
		t.Setenv(k, "do-not-inherit")
	}
	got := composeEnv("/test/current")
	var matched bool
	for _, pair := range got {
		if pair == "PWD=/test/current" {
			matched = true
		}
		if strings.HasSuffix(pair, "=do-not-inherit") {
			t.Errorf("inherited %s", strings.SplitN(pair, "=", 2)[0])
		}
	}
	if !matched {
		t.Error("missing selected directory")
	}
}

func TestPoolPublicAddressPolicy(t *testing.T) {
	for _, k := range []string{"POOL_WALLET_DIR", "POOL_REWARD_RUNTIME_DIR", "NODE_RPC_URL", "NODE_RPC_USER", "NODE_RPC_PASS", "COMPOSE_PROJECT_NAME", "BDAG_STACK_HOST_ROOT", "NODE_DATA_DIR"} {
		t.Setenv(k, "")
	}
	for _, tc := range []struct{ kind, want, prior string }{{"pool", "1", "0"}, {"node", "0", "1"}} {
		t.Run(tc.kind, func(t *testing.T) {
			l := layout.Layout{Home: t.TempDir()}
			dir := filepath.Join(l.ReleasesDir(), "fresh")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			const key = "POOL_WALLET_PUBLIC_REQUIRED="
			for n, v := range map[string]string{"node.conf.example": "rpcuser=sample\nrpcpass=sample\n", ".env": key + tc.prior + "\n"} {
				if err := os.WriteFile(filepath.Join(dir, n), []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			p, err := planRelease(l, dir, config.Config{DeployKind: tc.kind})
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(p.settings, []byte(key)) != 1 || !bytes.Contains(p.settings, []byte(key+tc.want+"\n")) {
				t.Fatal("wallet policy did not follow deployment kind")
			}
		})
	}
}
