package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var freshRPCUser = regexp.MustCompile(`^bdagrpc_[0-9a-f]{16}$`)
var freshRPCPassword = regexp.MustCompile(`^[0-9a-f]{64}$`)

// bootstrapFreshPoolRPC provisions local credentials on the default fresh
// install. An explicit endpoint or credentials are operator configuration,
// not values for the installer to replace.
func (p *releasePlan) bootstrapFreshPoolRPC(env map[string]string, fromPackagedTemplate bool) error {
	for _, key := range []string{"NODE_RPC_URL", "NODE_RPC_USER", "NODE_RPC_PASS"} {
		if env[key] != "" || os.Getenv(key) != "" {
			return nil
		}
	}
	user, password := "", ""
	if fromPackagedTemplate {
		var entropy [40]byte
		if _, err := rand.Read(entropy[:]); err != nil {
			return fmt.Errorf("generating local RPC credentials: %w", err)
		}
		user = "bdagrpc_" + hex.EncodeToString(entropy[:8])
		password = hex.EncodeToString(entropy[8:])
		var err error
		p.nodeConf, err = recordSetting(p.nodeConf, "rpcuser", user)
		if err != nil {
			return err
		}
		p.nodeConf, err = recordSetting(p.nodeConf, "rpcpass", password)
		if err != nil {
			return err
		}
	} else {
		// A failed first start can leave node.conf written but not .env.
		// Recover only a pair in the generated format, not operator values.
		var err error
		user, password, err = firstInstallRPCPair(p.nodeConf)
		if err != nil {
			return err
		}
		if !freshRPCUser.MatchString(user) || !freshRPCPassword.MatchString(password) {
			return nil
		}
	}
	var err error
	p.settings, err = recordSetting(p.settings, "NODE_RPC_USER", user)
	if err != nil {
		return err
	}
	p.settings, err = recordSetting(p.settings, "NODE_RPC_PASS", password)
	return err
}

func firstInstallRPCPair(data []byte) (string, string, error) {
	seen := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || (key != "rpcuser" && key != "rpcpass") {
			continue
		}
		if _, exists := seen[key]; exists {
			return "", "", fmt.Errorf("duplicate node RPC setting %s", key)
		}
		seen[key] = strings.TrimSpace(value)
	}
	return seen["rpcuser"], seen["rpcpass"], nil
}
