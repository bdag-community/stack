package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

// Resolve the active installation before touching a new release. A staged
// release has no claim on a running node's chain or its Compose volumes.
type releasePlan struct {
	pool     poolPaths
	previous string
	store    string
	settings []byte
	nodeConf []byte
}

func optionalFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file at %s", path)
	}
	return os.ReadFile(path)
}

func existingDir(path string) (string, error) {
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("expected directory at %s", path)
	}
	return dir, nil
}

// Mirror Compose's directory-based project name for legacy installs. A
// previously configured name always takes precedence over this fallback.
func projectName(dir string) string {
	name := strings.ToLower(filepath.Base(dir))
	return strings.TrimLeft(regexp.MustCompile("[^a-z0-9_-]").ReplaceAllString(name, ""), "_-")
}

func planRelease(l layout.Layout, target string, c config.Config) (releasePlan, error) {
	var plan releasePlan
	if filepath.Dir(target) != l.ReleasesDir() {
		return plan, fmt.Errorf("invalid staged version")
	}
	src := target
	active, err := state.CurrentRelease(l)
	fresh := errors.Is(err, os.ErrNotExist)
	if err != nil && !fresh {
		return plan, err
	}
	if !fresh {
		src = active.Path
		if filepath.Dir(src) != l.ReleasesDir() {
			return plan, fmt.Errorf("unrecognized current release")
		}
		if _, err := existingDir(src); err != nil {
			return plan, err
		}
		if src != target {
			plan.previous = src
		}
	}
	for _, dir := range []string{src, target} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return plan, fmt.Errorf("invalid release directory %s", dir)
		}
	}
	envPath := filepath.Join(src, ".env")
	plan.settings, err = optionalFile(envPath)
	if err != nil {
		return plan, err
	}
	env, err := state.ReadEnvFile(envPath)
	if err != nil && !os.IsNotExist(err) {
		return plan, err
	}
	if env == nil {
		env = map[string]string{}
	}
	// Journal shares immediately. A new pool must opt into spending from
	// the new wallet. Preserve existing installations and explicit decisions.
	if fresh && c.DeployKind == "pool" && env["POOL_PAYER_REPLICAS"] == "" {
		plan.settings, err = recordSetting(plan.settings, "POOL_PAYER_REPLICAS", "0")
		if err != nil {
			return plan, err
		}
	}
	if fresh && c.DeployKind == "pool" && env["POSTGRES_PASSWORD"] == "" && env["PG_URL"] == "" && os.Getenv("PG_URL") == "" && os.Getenv("POSTGRES_PASSWORD") == "" {
		// Never rotate an existing database's credentials during an upgrade.
		var random [32]byte
		if _, err := rand.Read(random[:]); err != nil {
			return plan, err
		}
		plan.settings, err = recordSetting(plan.settings, "POSTGRES_PASSWORD", hex.EncodeToString(random[:]))
		if err != nil {
			return plan, err
		}
	}
	// A transient override must never move an existing service to a different
	// bind or volume. Keep these choices recorded for watch, down and rollback.
	for _, key := range []string{"COMPOSE_PROJECT_NAME", "NODE_DATA_DIR", "BDAG_STACK_HOST_ROOT"} {
		value := env[key]
		if override := os.Getenv(key); override != "" && override != value {
			if !fresh {
				return plan, fmt.Errorf("%s conflicts with the recorded deployment", key)
			}
			value = override
		}
		if strings.ContainsAny(value, "$'\"# \t\r\n") {
			return plan, fmt.Errorf("ambiguous %s in deployment", key)
		}
		switch key {
		case "COMPOSE_PROJECT_NAME":
			if value == "" {
				value = projectName(src)
			}
			if value == "" {
				return plan, fmt.Errorf("cannot determine Compose project")
			}
		case "BDAG_STACK_HOST_ROOT":
			if value == "" {
				value = src
			}
			if !filepath.IsAbs(value) {
				value = filepath.Join(src, value)
			}
		case "NODE_DATA_DIR":
			if value == "" || filepath.Clean(value) == "node-data" {
				continue
			}
			if c.Dataset != state.GenesisDataset {
				return plan, fmt.Errorf("custom node path conflicts with named dataset")
			}
			if !filepath.IsAbs(value) {
				value = filepath.Join(src, value)
			}
			value, err = existingDir(value)
			if err != nil {
				return plan, err
			}
			plan.store = value
		}
		if strings.ContainsAny(value, "$'\"# \t\r\n") {
			return plan, fmt.Errorf("cannot persist ambiguous %s", key)
		}
		if value != env[key] {
			env[key] = value
			plan.settings, err = recordSetting(plan.settings, key, value)
			if err != nil {
				return plan, err
			}
		}
	}
	if c.Dataset == state.GenesisDataset && !fresh && plan.store == "" {
		dataset, err := state.CurrentDataset(l)
		if err != nil {
			return plan, err
		}
		if dataset != state.GenesisDataset {
			return plan, fmt.Errorf("active dataset %q needs an explicit migration before genesis", dataset)
		}
		plan.store, err = existingDir(filepath.Join(src, "node-data"))
		if err != nil {
			return plan, err
		}
	}
	plan.nodeConf, err = optionalFile(filepath.Join(src, "node.conf"))
	if err != nil {
		return plan, err
	}
	fromPackagedTemplate := plan.nodeConf == nil
	if plan.nodeConf == nil {
		if !fresh {
			return plan, fmt.Errorf("missing active node.conf")
		}
		plan.nodeConf, err = optionalFile(filepath.Join(target, "node.conf.example"))
		if err != nil {
			return plan, err
		}
	}
	if len(plan.nodeConf) == 0 {
		return plan, fmt.Errorf("missing node configuration")
	}

	if fresh && (c.DeployKind == "pool" || c.DeployKind == "node") {
		if err := plan.bootstrapFreshPoolRPC(env, fromPackagedTemplate); err != nil {
			return plan, err
		}
	}
	// Compose also supports node-only installations, where pool-wallet
	// is absent. A pool must not start a node without its reward socket.
	required := "0"
	if c.DeployKind == "pool" {
		if err := plan.bindPool(l, src, fresh, env); err != nil {
			return plan, err
		}
		required = "1"
	}
	env["POOL_WALLET_PUBLIC_REQUIRED"] = required
	plan.settings, err = recordSetting(plan.settings, "POOL_WALLET_PUBLIC_REQUIRED", required)
	if err != nil {
		return plan, err
	}
	if plan.previous != "" {
		for _, name := range []string{"node.conf", ".env"} {
			old, err := optionalFile(filepath.Join(target, name))
			if err != nil {
				return plan, err
			}
			// A different, operator-edited staged config needs reconciliation.
			if old == nil {
				continue
			}
			if name == "node.conf" && !bytes.Equal(old, plan.nodeConf) {
				return plan, fmt.Errorf("conflicting staged node.conf")
			}
			if name == ".env" && !bytes.Equal(old, plan.settings) {
				dst, err := state.ReadEnvFile(filepath.Join(target, name))
				if err != nil {
					return plan, err
				}
				for k, v := range dst {
					if (k == "NODE_DATA_DIR" || k == "BDAG_STACK_HOST_ROOT" || k == "POOL_WALLET_DIR" || k == "POOL_REWARD_RUNTIME_DIR") && v != "" && !filepath.IsAbs(v) && v != env[k] {
						v = filepath.Join(target, v)
					}
					if v != env[k] {
						return plan, fmt.Errorf("conflicting staged setting %s", k)
					}
				}
			}
		}
	}
	return plan, nil
}

func recordSetting(data []byte, key, value string) ([]byte, error) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	found := false
	for i, line := range lines {
		name, _, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		if found {
			return nil, fmt.Errorf("duplicate setting %s", key)
		}
		lines[i] = key + "=" + value
		found = true
	}
	if !found {
		lines = append(lines, key+"="+value)
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func (p releasePlan) bindGenesis(link string) error {
	info, err := os.Lstat(link)
	if os.IsNotExist(err) {
		if p.store == "" {
			return os.Mkdir(link, 0755)
		}
		return os.Symlink(p.store, link)
	}
	if err != nil {
		return err
	}
	if p.store == "" {
		if !info.IsDir() {
			return fmt.Errorf("unrecognized genesis destination %s", link)
		}
		entries, err := os.ReadDir(link)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("no current release for existing store at %s", link)
		}
		return nil
	}
	dst, err := existingDir(link)
	if err != nil {
		return err
	}
	if dst != p.store {
		return fmt.Errorf("staged node-data differs from active store")
	}
	return nil
}

func (p releasePlan) prepareSettings(path string, c config.Config) error {
	dir := filepath.Dir(path)
	node := filepath.Join(dir, "node.conf")
	if _, err := os.Lstat(node); os.IsNotExist(err) {
		if err := writeConfig(node, p.nodeConf); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".env-prepare-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(p.settings); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	values := c.StackEnv()
	if err := config.UpsertEnvFile(name, values); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func writeConfig(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
