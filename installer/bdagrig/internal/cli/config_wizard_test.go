package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func TestR09WizardDefaults(t *testing.T) {
	const payout = "0x1111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name, dataset, kind, mode, answer string
		blocked                           bool
	}{
		{"fresh-with-staged-data", "", "node", "", "", false},
		{"named-data-kept", "saved", "node", "true", "", false},
		{"missing-data", "missing", "node", "", "", true},
		{"mistyped-selection", "saved", "node", "", "2missing", true},
		{"pool-implicit", "genesis", "pool", "", "", false},
		{"pool-explicit-auto", "genesis", "pool", "auto", "", false},
		{"pool-opt-out-no-address", "genesis", "pool", "false", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := layout.Layout{Home: t.TempDir()}
			for _, dir := range []string{l.ReleaseDir("next"), l.DatasetDir("saved"), l.DatasetDir("zz-newest")} {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			var c config.Config
			if tc.dataset != "" {
				c = config.Config{Version: "old", Dataset: tc.dataset, DeployKind: tc.kind, LANInterface: "fixture0"}
				if tc.mode != "false" {
					c.CoinbaseAddress = payout
				}
				if tc.mode != "" {
					if err := c.Set("mining.enabled", tc.mode); err != nil {
						t.Fatal(err)
					}
				}
				if err := config.Save(l, c); err != nil {
					t.Fatal(err)
				}
			}
			input := bufio.NewReader(strings.NewReader("\n" + tc.answer + "\n" + tc.kind + "\n\n\n\n\n\n\n"))
			err := configureFromInput(l, input)
			if (err != nil) != tc.blocked {
				t.Fatalf("wizard error %v, expected refusal %v", err, tc.blocked)
			}
			got, err := config.Load(l)
			if err != nil {
				t.Fatal(err)
			}
			if tc.blocked {
				if got != c {
					t.Fatal("unavailable dataset changed the saved configuration")
				}
				return
			}
			want := tc.dataset
			if want == "" {
				want = state.GenesisDataset
			}
			if got.Dataset != want || got.Version != "next" || got.DeployKind != tc.kind {
				t.Fatalf("wizard chose %q %q %q", got.Version, got.Dataset, got.DeployKind)
			}
			if got.CoinbaseAddress != c.CoinbaseAddress || got.MiningAddress != c.MiningAddress ||
				got.StackEnv()["BDAG_ENABLE_NODE_MINING"] != c.StackEnv()["BDAG_ENABLE_NODE_MINING"] {
				t.Fatal("wizard rewrote mining intent or payout")
			}
			if _, err := os.Stat(filepath.Join(l.Home, "current")); !os.IsNotExist(err) {
				t.Fatal("configuration must not apply a release")
			}
		})
	}
}
