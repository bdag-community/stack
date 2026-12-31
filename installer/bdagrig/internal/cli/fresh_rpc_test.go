package cli

import (
	"bytes"
	"testing"
)

func TestSeparateLocalRPC(t *testing.T) {
	for _, k := range []string{"NODE_RPC_URL", "NODE_RPC_USER", "NODE_RPC_PASS"} {
		t.Setenv(k, "")
	}
	var first []byte
	for range 2 {
		p := releasePlan{nodeConf: []byte("rpcuser=sample\nrpcpass=sample\n")}
		if err := p.bootstrapFreshPoolRPC(nil, true); err != nil {
			t.Fatal(err)
		}
		u, v, e := firstInstallRPCPair(p.nodeConf)
		if e != nil || !freshRPCUser.MatchString(u) || !freshRPCPassword.MatchString(v) || !bytes.Contains(p.settings, []byte(v)) || !bytes.Contains(p.settings, []byte(u)) || bytes.Equal(first, p.nodeConf) {
			t.Fatal("missing or repeated local credentials")
		}
		first = p.nodeConf
		q := releasePlan{nodeConf: p.nodeConf}
		if err := q.bootstrapFreshPoolRPC(nil, false); err != nil || !bytes.Equal(p.settings, q.settings) {
			t.Fatal("restart did not preserve local credentials")
		}
	}
}
