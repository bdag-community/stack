package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func TestR14FreshPoolRPCAuthIsMatchedAndUnique(t *testing.T) {
	fake := func() (string, string) {
		t.Helper()
		home := t.TempDir()
		t.Setenv("BDAGRIG_HOME", home)
		l := layout.New()
		d := l.ReleaseDir("v0.2.0-lab")
		if e := os.MkdirAll(d, 0700); e != nil {
			t.Fatal(e)
		}
		data := "datadir=/var/lib/bdagStack/node\nrpcuser=placeholder\nrpcpass=placeholder\n"
		if e := os.WriteFile(filepath.Join(d, "node.conf.example"), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		c := config.Config{Version: "v0.2.0-lab", Dataset: state.GenesisDataset, DeployKind: "pool"}
		p, e := planRelease(l, d, c)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.prepareSettings(filepath.Join(d, ".env"), c); e != nil {
			t.Fatal(e)
		}
		n, e := state.ReadEnvFile(filepath.Join(d, "node.conf"))
		if e != nil {
			t.Fatal(e)
		}
		x, e := state.ReadEnvFile(filepath.Join(d, ".env"))
		if e != nil {
			t.Fatal(e)
		}
		if n["rpcuser"] == "placeholder" || n["rpcpass"] == "placeholder" || len(n["rpcpass"]) < 32 || n["rpcuser"] != x["NODE_RPC_USER"] || n["rpcpass"] != x["NODE_RPC_PASS"] {
			t.Fatal("fresh pool lacks a non-placeholder matched RPC credential pair")
		}
		for _, f := range []string{"node.conf", ".env"} {
			s, e := os.Stat(filepath.Join(d, f))
			if e != nil {
				t.Fatal(e)
			}
			if s.Mode().Perm()&0077 != 0 {
				t.Fatal("fresh credential file is not private")
			}
		}
		if strings.Contains(n["rpcuser"], " ") {
			t.Fatal("invalid generated user")
		}
		return n["rpcuser"], n["rpcpass"]
	}
	_, a := fake()
	_, b := fake()
	if a == b {
		t.Fatal("fresh deployments must not share a generated password")
	}
}

func TestR14FreshPoolRPCInterruptedApplyReusesGeneratedPair(t *testing.T) {
	for _, k := range []string{"NODE_RPC_URL", "NODE_RPC_USER", "NODE_RPC_PASS"} {
		t.Setenv(k, "")
	}
	var first releasePlan
	first.nodeConf = []byte("rpcuser=placeholder\nrpcpass=placeholder\n")
	if err := first.bootstrapFreshPoolRPC(map[string]string{}, true); err != nil {
		t.Fatal(err)
	}
	retry := releasePlan{nodeConf: append([]byte(nil), first.nodeConf...)}
	if err := retry.bootstrapFreshPoolRPC(map[string]string{}, false); err != nil {
		t.Fatal(err)
	}
	if string(first.settings) != string(retry.settings) || string(first.nodeConf) != string(retry.nodeConf) {
		t.Fatal("retry did not preserve the generated credentials")
	}
}

func TestR14FreshPoolRPCKeepsExplicitSettings(t *testing.T) {
	for _, k := range []string{"NODE_RPC_URL", "NODE_RPC_USER", "NODE_RPC_PASS"} {
		t.Setenv(k, "")
	}
	node := []byte("rpcuser=operator\nrpcpass=operator-owned\n")
	settings := []byte("NODE_RPC_URL=http://explicit-node.invalid/\n")
	p := releasePlan{nodeConf: node, settings: settings}
	if err := p.bootstrapFreshPoolRPC(map[string]string{"NODE_RPC_URL": "http://explicit-node.invalid/"}, false); err != nil {
		t.Fatal(err)
	}
	if string(p.nodeConf) != string(node) || string(p.settings) != string(settings) {
		t.Fatal("explicit operator config was altered")
	}
	p = releasePlan{nodeConf: node}
	if err := p.bootstrapFreshPoolRPC(map[string]string{}, false); err != nil {
		t.Fatal(err)
	}
	if len(p.settings) != 0 || string(p.nodeConf) != string(node) {
		t.Fatal("unmarked operator settings were altered or copied")
	}
}
