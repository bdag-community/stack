package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"bdag.community/bdagrig/internal/config"
)

var publicPoolAddress = regexp.MustCompile(`^0x[0-9A-Fa-f]{40}$`)

// Under sudo the launcher can stage a release in a root-only directory.
// Wallet creation and verification must both run as the owner used by
// Compose. Never take ownership of an existing key or its directory.
func walletCredential() (*syscall.Credential, error) {
	if os.Geteuid() != 0 || (os.Getenv("SUDO_UID") == "" && os.Getenv("SUDO_GID") == "") {
		return nil, nil
	}
	uid, uerr := strconv.ParseUint(os.Getenv("SUDO_UID"), 10, 32)
	gid, gerr := strconv.ParseUint(os.Getenv("SUDO_GID"), 10, 32)
	if uerr != nil || gerr != nil || uid == 1<<32-1 || gid == 1<<32-1 {
		return nil, fmt.Errorf("invalid pool service owner")
	}
	if uid == 0 {
		return nil, nil
	}
	return &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}, nil
}

func ensureWalletDirectory(ctx context.Context, dir string, fresh bool, cred *syscall.Credential) error {
	if _, err := os.Lstat(dir); fresh && errors.Is(err, os.ErrNotExist) {
		if cred == nil {
			err = os.Mkdir(dir, 0700)
		} else {
			// Drop privileges before creating anything in an operator-owned
			// tree. A concurrent replacement cannot redirect a root chown.
			cmd := exec.CommandContext(ctx, "/usr/bin/mkdir", "-m", "0700", "--", dir)
			cmd.Dir, cmd.Env = "/", []string{}
			cmd.SysProcAttr = &syscall.SysProcAttr{Credential: cred}
			err = cmd.Run()
		}
		if err != nil {
			return fmt.Errorf("prepare private directory as pool service owner: %w", err)
		}
	}
	if err := checkPrivateWalletDirectory(dir); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	uid := uint32(os.Geteuid())
	if cred != nil {
		uid = cred.Uid
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.IsDir() || fi.Mode().Perm() != 0700 || st.Uid != uid {
		return fmt.Errorf("pool directory must be private and owned by the pool service user")
	}
	return nil
}

func offlineWalletHelper(ctx context.Context, cred *syscall.Credential, binary string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	if cred != nil {
		// Pass the verified executable, not access to its parent tree.
		f, err := os.OpenFile(binary, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
			return nil, fmt.Errorf("invalid wallet helper")
		}
		cmd.Dir, cmd.Path = "/", "/proc/self/fd/3"
		cmd.ExtraFiles = []*os.File{f}
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: cred}
	}
	if len(args) == 1 && args[0] == "--wallet-address" {
		return cmd.Output()
	}
	return nil, cmd.Run()
}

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
	// Include the durable file and directory syncs on a busy host. A
	// timeout can occur after publication, so never recreate on failure.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cred, err := walletCredential()
	if err != nil {
		return err
	}
	for _, d := range []string{dir, paths.runtime} {
		if err := ensureWalletDirectory(ctx, d, paths.fresh, cred); err != nil {
			return err
		}
	}
	helper := filepath.Join(target, "bin", "pool-wallet-init")
	if create {
		// A checksum-verified offline helper creates the inactive wallet.
		// No helper output or private material is passed to runtime logging.
		if _, err := offlineWalletHelper(ctx, cred, helper, []string{}, "--env", path); err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("wallet creation timed out, check the existing wallet before retrying: %w", ctx.Err())
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return fmt.Errorf("cannot start the offline wallet helper: %w", err)
			}
			return fmt.Errorf("default pool wallet creation failed; existing private files were not replaced")
		}
	}
	// The published v0.1.3 init command does not support --address-only.
	// Its payer has a dedicated offline public-address mode that exits before run.
	out, err := offlineWalletHelper(ctx, cred, filepath.Join(target, "bin", "pool-payer"), []string{"POOL_WALLET_ENV_FILE=" + path}, "--wallet-address")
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
