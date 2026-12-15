package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"bdag.community/bdagrig/internal/config"
)

var publicPoolAddress = regexp.MustCompile(`^0x[0-9A-Fa-f]{40}$`)

func prepareDefaultPoolWallet(target string, c *config.Config, paths poolPaths, skipVerify bool) error {
	if skipVerify {
		return fmt.Errorf("default pool wallet requires a verified release")
	}
	for _, name := range []string{"pool-payer", "pool-wallet-init", "pool-schema-init"} {
		f, err := os.Lstat(filepath.Join(target, "bin", name))
		if err != nil || !f.Mode().IsRegular() || f.Mode().Perm()&0111 == 0 {
			return fmt.Errorf("missing executable pool component %s", name)
		}
	}
	path := paths.wallet
	dir := filepath.Dir(path)
	info, err := os.Lstat(path)
	create := errors.Is(err, os.ErrNotExist)
	if !create && (err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) {
		return fmt.Errorf("pool requires a private regular wallet file")
	}
	configured := append(paths.addresses, c.MiningAddress, c.CoinbaseAddress)
	public, err := optionalFile(filepath.Join(paths.runtime, "wallet-address"))
	if err != nil {
		return err
	}
	if create {
		if !paths.fresh || public != nil {
			return fmt.Errorf("existing pool wallet missing, refusing replacement")
		}
		for _, v := range configured {
			if v != "" {
				return fmt.Errorf("configured address requires its existing wallet")
			}
		}
	}
	if paths.fresh {
		for _, d := range []string{dir, paths.runtime} {
			if err := os.Mkdir(d, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return fmt.Errorf("prepare private pool directory: %w", err)
			}
			if err := checkPrivateWalletDirectory(d); err != nil {
				return err
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	helper := filepath.Join(target, "bin", "pool-wallet-init")
	if create {
		// A checksum-verified offline helper creates the inactive wallet.
		// No helper output or private material is passed to runtime logging.
		if err := exec.CommandContext(ctx, helper, "--env", path).Run(); err != nil {
			return fmt.Errorf("default pool wallet creation failed; existing private files were not replaced")
		}
	}
	// The published v0.1.3 init command does not support --address-only.
	// Its payer has a dedicated offline public-address mode that exits before run.
	cmd := exec.CommandContext(ctx, filepath.Join(target, "bin", "pool-payer"), "--wallet-address")
	cmd.Env = []string{"POOL_WALLET_ENV_FILE=" + path}
	out, err := cmd.Output()
	address := strings.TrimSpace(string(out))
	if err != nil || !publicPoolAddress.MatchString(address) || strings.EqualFold(address, "0x0000000000000000000000000000000000000000") {
		return fmt.Errorf("cannot verify default pool wallet public address")
	}

	if public != nil && strings.TrimSpace(string(public)) != address {
		return fmt.Errorf("stored public address differs from verified pool wallet")
	}
	for _, v := range configured {
		if v != "" && !strings.EqualFold(v, address) {
			return fmt.Errorf("configured address differs from verified pool wallet")
		}
	}
	if c.MiningAddress == "" {
		c.MiningAddress = address
	}
	if c.CoinbaseAddress == "" {
		c.CoinbaseAddress = address
	}
	return nil
}

func checkPrivateWalletDirectory(dir string) error {
	fi, err := os.Lstat(dir)
	resolved, resolveErr := filepath.EvalSymlinks(dir)
	if err != nil || resolveErr != nil || resolved != dir || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("pool wallet directory is not private")
	}
	return nil
}
