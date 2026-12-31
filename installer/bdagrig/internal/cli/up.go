package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func newUpCmd() *cobra.Command {
	var skipVerify bool
	cmd := &cobra.Command{
		Use:   "up",
		Short: "Apply the current config: cut over to its version/dataset and bring the stack up",
		Long: `up reads $BDAGRIG_HOME/config.env (set via 'bdagrig config'), verifies the
selected version's checksums, points the release's node-data at the
selected dataset, renders mining/archive settings into that release's
.env, runs 'docker compose up -d' and records the active release on success.

Safe to re-run any time — it re-verifies and re-applies rather than
assuming the last run already took effect.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return applyConfig(layout.New(), skipVerify)
		},
	}
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "skip checksums.txt verification before cutover")
	return cmd
}

func newRollbackCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rollback",
		Short: "Point config at the previously applied release and apply it",
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			prev, err := state.PreviousRelease(l)
			if err != nil {
				return err
			}
			c, err := config.Load(l)
			if err != nil {
				return err
			}
			c.Version = prev.Version
			fmt.Printf("rolling back to %s\n", prev.Version)
			if err := applySelection(l, c, false); err != nil {
				return err
			}
			return config.Save(l, c)
		},
	}
}

func applyConfig(l layout.Layout, skipVerify bool) error {
	c, err := config.Load(l)
	if err != nil {
		return err
	}
	return applySelection(l, c, skipVerify)
}

func applySelection(l layout.Layout, c config.Config, skipVerify bool) error {
	if c.Version == ordinaryRelease && skipVerify {
		return fmt.Errorf("--skip-verify is unavailable for %s", ordinaryRelease)
	}
	if c.Version == "" || c.Dataset == "" {
		return fmt.Errorf("version and dataset must be set first — run `bdagrig config`")
	}
	switch c.DeployKind {
	case "", "pool", "node":
		if c.DeployKind == "" {
			c.DeployKind = "pool"
		}
	default:
		return fmt.Errorf("invalid deployment.kind %q (expected pool or node)", c.DeployKind)
	}

	targetDir := l.ReleaseDir(c.Version)
	if info, err := os.Stat(targetDir); err != nil || !info.IsDir() {
		return fmt.Errorf("release %s is not staged under %s (run `bdagrig release fetch` first)", c.Version, l.ReleasesDir())
	}
	if c.Dataset != state.GenesisDataset {
		datasetDir := l.DatasetDir(c.Dataset)
		if info, err := os.Stat(datasetDir); err != nil || !info.IsDir() {
			return fmt.Errorf("dataset %s not found under %s (run `bdagrig dataset fetch` first)", c.Dataset, l.DatasetsDir())
		}
	}

	if !skipVerify {
		if err := verifyChecksums(targetDir); err != nil {
			return fmt.Errorf("checksum verification failed, refusing to cut over: %w", err)
		}
	}

	plan, err := planRelease(l, targetDir, c)
	if err != nil {
		return err
	}
	if c.DeployKind == "pool" {
		if err := prepareDefaultPoolWallet(targetDir, &c, plan.pool, skipVerify); err != nil {
			return err
		}
	}
	current, err := stageLink(l.CurrentLink(), targetDir)
	if err != nil {
		return err
	}
	defer current.cancel()
	var previous preparedLink
	if plan.previous != "" {
		previous, err = stageLink(filepath.Join(targetDir, state.PreviousLink), plan.previous)
		if err != nil {
			return err
		}
		defer previous.cancel()
	}
	nodeDataLink := filepath.Join(targetDir, "node-data")
	if c.Dataset == state.GenesisDataset {
		if err := plan.bindGenesis(nodeDataLink); err != nil {
			return fmt.Errorf("preparing genesis node-data: %w", err)
		}
	} else {
		if err := backupRealNodeData(nodeDataLink); err != nil {
			return fmt.Errorf("preserving existing node-data before switching to dataset %s: %w", c.Dataset, err)
		}
		datasetDir := l.DatasetDir(c.Dataset)
		rel, err := filepath.Rel(targetDir, datasetDir)
		if err != nil {
			return err
		}
		if err := swapSymlink(nodeDataLink, rel); err != nil {
			return fmt.Errorf("pointing node-data at dataset %s: %w", c.Dataset, err)
		}
	}

	envPath := filepath.Join(targetDir, ".env")
	if err := plan.prepareSettings(envPath, c); err != nil {
		return fmt.Errorf("rendering config into %s/.env: %w", targetDir, err)
	}
	// Node-only deployments have no local pool database.
	if c.DeployKind == "node" {
		if err := config.EnsurePresentEmpty(envPath, []string{"POSTGRES_PASSWORD"}); err != nil {
			return fmt.Errorf("rendering config into %s/.env: %w", targetDir, err)
		}
	}

	composeFile := filepath.Join(targetDir, "docker-compose.yml")
	args := []string{"compose", "-f", composeFile}
	extraEnv := composeEnv(targetDir)
	extraEnv = append(extraEnv, fmt.Sprintf("PUID=%d", runtimeUID()), fmt.Sprintf("PGID=%d", runtimeGID()))
	if c.DeployKind == "node" {
		// pool/pool-db/miner-route/minerops are profiles: ["pool"] in the
		// compose file, so a bare "up -d" without service names already
		// excludes them. dashboard is profile-less (node deployments want
		// it too), and DASHBOARD_BINARY picks the lighter node-only build
		// of that same service instead of the full pool dashboard.
		args = append(args, "up", "-d", "--build", "node", "dashboard")
		extraEnv = append(extraEnv, "DASHBOARD_BINARY=node-dashboard")
	} else {
		// pool/pool-db/miner-route/minerops only start if their profile is
		// active; node and dashboard are profile-less and always included.
		// DASHBOARD_BINARY is explicit (matching the compose default) so a
		// prior node deployment's cached dashboard image, built with
		// node-dashboard baked in, can't silently carry over - --build
		// forces Compose to recheck build args instead of reusing whatever
		// image already happens to be tagged for this service.
		args = append(args, "--profile", "pool", "up", "-d", "--build")
		extraEnv = append(extraEnv, "DASHBOARD_BINARY=dashboard")
	}
	up := exec.Command("docker", args...)
	up.Dir = targetDir
	up.Env = extraEnv
	up.Stdout = os.Stdout
	up.Stderr = os.Stderr
	if err := up.Run(); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	if plan.previous != "" {
		if err := previous.commit(); err != nil {
			return fmt.Errorf("Compose started the selected release but previous release link failed, inspect before retrying: %w", err)
		}
	}
	if err := current.commit(); err != nil {
		return fmt.Errorf("Compose started the selected release but current link failed, inspect before retrying: %w", err)
	}
	fmt.Printf("current -> %s (dataset: %s)\n", targetDir, c.Dataset)

	return nil
}

// backupRealNodeData moves node-data out of the way if it's currently a
// real directory (genesis mode) rather than a symlink into datasets/, so
// swapSymlink's rename onto it can succeed - rename() can't replace a
// non-empty real directory with a symlink. Genesis-synced chain data can
// represent a long sync and real disk space, so it's preserved by
// renaming aside (timestamped) rather than deleted; the operator can
// remove it later once they're sure they don't need it.
func backupRealNodeData(link string) error {
	info, err := os.Lstat(link)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	backup := fmt.Sprintf("%s.genesis-backup-%s", link, time.Now().UTC().Format("20060102T150405Z"))
	if err := os.Rename(link, backup); err != nil {
		return err
	}
	fmt.Printf("preserved existing genesis node-data at %s\n", backup)
	return nil
}

// runtimeUID and runtimeGID identify who should own bind-mounted data the
// node container writes. Under sudo, os.Getuid() returns 0 (root) - SUDO_UID
// records the actual invoking user, and using that instead is what makes
// `sudo bdagrig up` still produce host-owned-by-you data instead of quietly
// reintroducing the same root-owned-data problem this is meant to fix.
func runtimeUID() int {
	if v, err := strconv.Atoi(os.Getenv("SUDO_UID")); os.Geteuid() == 0 && err == nil {
		return v
	}
	return os.Getuid()
}

func runtimeGID() int {
	if v, err := strconv.Atoi(os.Getenv("SUDO_GID")); os.Geteuid() == 0 && err == nil {
		return v
	}
	return os.Getgid()
}

// Let the selected deployment's .env control managed settings on both
// startup and watch. Shell variables otherwise take priority in Compose.
func composeEnv(dir string) []string {
	managed := map[string]bool{"PUID": true, "PGID": true, "DASHBOARD_BINARY": true, "COMPOSE_FILE": true, "COMPOSE_PROFILES": true, "COMPOSE_ENV_FILES": true, "BDAG_NETWORK": true, "NODE_ARGS_APPEND": true, "POOL_RUNTIME_ADMIN_ENABLED": true, "BDAG_NODE_MINING_ARGS": true, "POOL_PAYER_REPLICAS": true, "POOL_WALLET_DIR": true, "POOL_REWARD_RUNTIME_DIR": true, "PWD": true, "MINING_ADDRESS": true, "NODE_DATA_DIR": true, "BDAG_STACK_HOST_ROOT": true, "COMPOSE_PROJECT_NAME": true}
	managed["POOL_WALLET_PUBLIC_REQUIRED"] = true
	for _, key := range config.StackEnvKeys {
		managed[key] = true
	}
	env := []string{"PWD=" + dir}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !managed[key] {
			env = append(env, pair)
		}
	}
	return env
}
