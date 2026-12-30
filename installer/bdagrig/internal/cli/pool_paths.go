package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bdag.community/bdagrig/internal/layout"
)

type poolPaths struct {
	wallet, runtime string
	fresh           bool
	addresses       []string
}

func pathPresent(path string) (bool, error) {
	_, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// The published stack resolves both bind mounts relative to the active
// release. Once installed their identities must survive changing releases.
func (p *releasePlan) bindPool(l layout.Layout, src string, fresh bool, env map[string]string) error {
	paths := poolPaths{fresh: fresh}
	wallet, runtime := filepath.Join(src, "pool-wallet"), filepath.Join(src, "pool-runtime")
	if fresh {
		wallet, runtime = filepath.Join(l.Home, "wallet"), filepath.Join(l.Home, "pool-runtime")
	}
	for _, s := range []struct {
		key   string
		value *string
	}{
		{"POOL_WALLET_DIR", &wallet}, {"POOL_REWARD_RUNTIME_DIR", &runtime},
	} {
		value := env[s.key]
		if override := os.Getenv(s.key); override != "" && override != value {
			if !fresh {
				return fmt.Errorf("%s conflicts with active pool", s.key)
			}
			value = override
		}
		if value == "" {
			value = *s.value
		}
		if !filepath.IsAbs(value) {
			value = filepath.Join(src, value)
		}
		value = filepath.Clean(value)
		if strings.ContainsAny(value, "$'\"# \t\r\n:") {
			return fmt.Errorf("ambiguous %s", s.key)
		}
		*s.value = value
		env[s.key] = value
		var err error
		p.settings, err = recordSetting(p.settings, s.key, value)
		if err != nil {
			return err
		}
	}
	if wallet == runtime || strings.HasPrefix(wallet, runtime+"/") || strings.HasPrefix(runtime, wallet+"/") {
		return fmt.Errorf("pool wallet and reward directories must be separate")
	}
	for _, dir := range []string{wallet, runtime} {
		found, err := pathPresent(dir)
		if err != nil {
			return err
		}
		if !found && fresh {
			continue
		}
		if err := checkPrivateWalletDirectory(dir); err != nil {
			return fmt.Errorf("pool requires existing private wallet and reward directories: %w", err)
		}
	}
	// Never silently rotate the separately named wallet used by earlier
	// private rehearsals. The published payer expects exactly .env.
	for _, candidate := range []string{filepath.Join(l.Home, "wallet", "pool-payer.env"), filepath.Join(wallet, "pool-payer.env")} {
		if found, err := pathPresent(candidate); err != nil || found {
			return fmt.Errorf("nonstandard pool wallet requires explicit reconciliation")
		}
	}
	paths.wallet = filepath.Join(wallet, ".env")
	paths.runtime = runtime
	for _, key := range []string{"MINING_POOL_ADDRESS", "POOL_COINBASE_ADDRESS", "MINING_ADDRESS"} {
		paths.addresses = append(paths.addresses, env[key], os.Getenv(key))
	}
	if env["POOL_PRIVATE_KEY"] != "" || os.Getenv("POOL_PRIVATE_KEY") != "" {
		return fmt.Errorf("external wallet settings require reconciliation before pool startup")
	}
	p.pool = paths
	return nil
}
