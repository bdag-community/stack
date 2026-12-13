package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func TestR09MiningIntentRoundTrip(t *testing.T) {
	const payout = "0x1111111111111111111111111111111111111111"
	for _, tc := range []struct{ input, cli, wire string }{
		{"", "auto", ""}, {"auto", "auto", "auto"}, {"AUTO", "auto", "auto"},
		{"0", "false", "0"}, {"false", "false", "0"}, {"off", "false", "0"},
		{"1", "true", "1"}, {"true", "true", "1"}, {"yes", "true", "1"},
	} {
		t.Run("input="+tc.input, func(t *testing.T) {
			l := layout.Layout{Home: t.TempDir()}
			body := "BDAGRIG_VERSION=old\nMINING_POOL_ADDRESS=" + payout + "\n"
			if tc.input != "" {
				body += "BDAG_ENABLE_NODE_MINING=" + tc.input + "\n"
			}
			if err := os.WriteFile(path(l), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(l)
			if err != nil {
				t.Fatal(err)
			}
			// A version-only change must never manufacture an opt-in or opt-out.
			c.Version = "new"
			if err := Save(l, c); err != nil {
				t.Fatal(err)
			}
			c, err = Load(l)
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.Get("mining.enabled")
			if err != nil || got != tc.cli {
				t.Fatalf("CLI mode %q, error %v", got, err)
			}
			for _, previous := range []string{"", "0", "1", "auto"} {
				file := filepath.Join(l.Home, "release.env")
				contents := "OTHER=keep\n"
				if previous != "" {
					contents += "BDAG_ENABLE_NODE_MINING=" + previous + "\n"
				}
				if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
				if err := UpsertEnvFile(file, c.StackEnv()); err != nil {
					t.Fatal(err)
				}
				env, err := state.ReadEnvFile(file)
				if err != nil {
					t.Fatal(err)
				}
				want := tc.wire
				if want == "" {
					want = previous
				}
				mode, present := env[keyMiningEnabled]
				if mode != want || present != (want != "") || env[keyMiningAddress] != payout || env["OTHER"] != "keep" {
					t.Fatalf("prior %q: mode=%q present=%v, want %q and unchanged payout", previous, mode, present, want)
				}
			}
		})
	}
}

func TestR09MiningSetAndInvalidInput(t *testing.T) {
	var c Config
	for _, tc := range []struct{ value, want string }{{"no", "0"}, {"auto", "auto"}, {"on", "1"}} {
		if err := c.Set("mining.enabled", tc.value); err != nil {
			t.Fatal(err)
		}
		if got := c.StackEnv()[keyMiningEnabled]; got != tc.want {
			t.Fatalf("mode %q rendered %q", tc.value, got)
		}
	}
	if err := c.Set("mining.enabled", "sometimes"); err == nil || c.MiningMode() != "true" {
		t.Fatal("invalid mode changed intent")
	}
	l := layout.Layout{Home: t.TempDir()}
	if err := os.WriteFile(path(l), []byte("BDAG_ENABLE_NODE_MINING=invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(l); err == nil || !strings.Contains(err.Error(), "mining.enabled") {
		t.Fatal("invalid saved mode not reported")
	}
}
