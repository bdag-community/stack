// Package config persists the operator's intent for bdagrig up: which
// downloaded version and dataset to run, and the mining/archive settings
// to render into that release's environment. Unlike internal/state, this
// is genuinely input, not something inferable from disk elsewhere — so it
// gets a real file, written in the same KEY=value shape the stack repo's
// own release-payload.env/.env.example already use.
package config

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

// Env var names match the stack repo's own .env.example exactly, so
// rendering config into a release's .env is a direct pass-through with no
// name translation to get wrong.
const (
	keyMiningEnabled  = "BDAG_ENABLE_NODE_MINING"
	keyMiningAddress  = "MINING_POOL_ADDRESS"
	keyLANInterface   = "BDAG_ASIC_LAN_INTERFACE"
	keyCoinbaseAddr   = "POOL_COINBASE_ADDRESS"
	keyArchive        = "BDAG_NODE_ARCHIVAL"
	keyDeployKind     = "BDAGRIG_DEPLOY_KIND"
	keyBdagrigVersion = "BDAGRIG_VERSION"
	keyBdagrigDataset = "BDAGRIG_DATASET"
)

// StackEnvKeys is the set of keys that get rendered into a release's .env
// file at `up` time. BDAGRIG_VERSION/BDAGRIG_DATASET are bdagrig's own
// selection state, not stack-facing, so they're excluded.
var StackEnvKeys = []string{keyMiningEnabled, keyMiningAddress, keyLANInterface, keyCoinbaseAddr, keyArchive, keySealDir, keySealID, keySealInterval, keySealTarget, keySealReclaim}

// Config is the operator's selected version/dataset/mining/archive intent.
type Config struct {
	seal                                map[string]string
	DeployKind                          string
	Version                             string
	Dataset                             string
	clearAddress, clearLAN, clearPayout bool
	miningMode                          string // Unset inherits the release. Explicit values are "0", "1", or "auto".
	MiningAddress                       string
	LANInterface                        string
	CoinbaseAddress                     string // optional pool payout override; blank falls back to MiningAddress
	Archive                             bool
}

func path(l layout.Layout) string {
	return filepath.Join(l.Home, "config.env")
}

// Load reads config.env, returning a zero-value Config (not an error) if it
// doesn't exist yet — an unconfigured host is a valid state to observe, not
// a failure.
func Load(l layout.Layout) (Config, error) {
	meta, err := state.ReadEnvFile(path(l))
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, err
	}
	c := Config{
		DeployKind:      meta[keyDeployKind],
		Version:         meta[keyBdagrigVersion],
		Dataset:         meta[keyBdagrigDataset],
		MiningAddress:   meta[keyMiningAddress],
		LANInterface:    meta[keyLANInterface],
		CoinbaseAddress: meta[keyCoinbaseAddr],
		Archive:         meta[keyArchive] == "1",
	}
	for k, flag := range map[string]*bool{keyMiningAddress: &c.clearAddress, keyLANInterface: &c.clearLAN, keyCoinbaseAddr: &c.clearPayout} {
		value, ok := meta[k]
		*flag = ok && value == ""
	}
	if err := c.readSeal(meta); err != nil {
		return Config{}, err
	}
	if err := c.Set("mining.enabled", meta[keyMiningEnabled]); err != nil {
		return Config{}, err
	}
	return c, nil
}

// Save writes config.env atomically-enough for a single-operator CLI
// (write to a temp file, rename over the original).
func Save(l layout.Layout, c Config) error {
	if err := l.EnsureHome(); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s=%s\n", keyDeployKind, c.DeployKind)
	fmt.Fprintf(&b, "%s=%s\n", keyBdagrigVersion, c.Version)
	fmt.Fprintf(&b, "%s=%s\n", keyBdagrigDataset, c.Dataset)
	values := c.StackEnv()
	for _, k := range StackEnvKeys {
		if value, ok := values[k]; ok {
			fmt.Fprintf(&b, "%s=%s\n", k, value)
		}
	}

	tmp := path(l) + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path(l))
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// StackEnv renders the stack-facing subset of Config as KEY=value lines,
// for upserting into a release's .env file.
func (c Config) StackEnv() map[string]string {
	values := map[string]string{
		keyMiningAddress: c.MiningAddress,
		keyLANInterface:  c.LANInterface,
		keyCoinbaseAddr:  c.CoinbaseAddress,
		keyArchive:       boolStr(c.Archive),
	}
	for k, clear := range map[string]bool{keyMiningAddress: c.clearAddress, keyLANInterface: c.clearLAN, keyCoinbaseAddr: c.clearPayout} {
		if values[k] == "" && !clear {
			delete(values, k)
		}
	}
	// Omission leaves a release-local choice intact. Fresh releases use
	// Compose's own payout-aware auto mode, older releases default to off.
	if c.miningMode != "" {
		values[keyMiningEnabled] = c.miningMode
	}
	for k, v := range c.seal {
		values[k] = v
	}
	return values
}

// MiningMode retains the CLI's true/false spelling for explicit boolean choices.
func (c Config) MiningMode() string {
	if c.miningMode == "" || c.miningMode == "auto" {
		return "auto"
	}
	return strconv.FormatBool(c.miningMode == "1")
}

// knownKeys maps the short, agent-friendly names used by `config set`/`get`
// to accessors on Config. Kept as a switch rather than reflection so an
// unknown key is a compile-time-checked list, not a magic string match.
var KnownKeys = []string{
	"deployment.kind", "version", "dataset", "mining.enabled", "mining.address",
	"mining.lan-interface", "mining.payout-address", "archive",
}

// Get returns the string form of a known key's value.
func (c Config) Get(key string) (string, error) {
	switch key {
	case "deployment.kind":
		return c.DeployKind, nil
	case "version":
		return c.Version, nil
	case "dataset":
		return c.Dataset, nil
	case "mining.enabled":
		return c.MiningMode(), nil
	case "mining.address":
		return c.MiningAddress, nil
	case "mining.lan-interface":
		return c.LANInterface, nil
	case "mining.payout-address":
		return c.CoinbaseAddress, nil
	case "archive":
		return strconv.FormatBool(c.Archive), nil
	default:
		return "", fmt.Errorf("unknown config key %q (known: %s)", key, strings.Join(KnownKeys, ", "))
	}
}

// Set applies a string value to a known key, parsing bools leniently
// (true/false/1/0/yes/no) since this is the path agents/scripts use.
func (c *Config) Set(key, value string) error {
	switch key {
	case "deployment.kind":
		if value != "pool" && value != "node" && value != "" {
			return fmt.Errorf("invalid deployment.kind %q (expected pool or node)", value)
		}
		c.DeployKind = value
	case "version":
		c.Version = value
	case "dataset":
		c.Dataset = value
	case "mining.enabled":
		mode := strings.ToLower(strings.TrimSpace(value))
		if mode == "" || mode == "auto" {
			c.miningMode = mode
			return nil
		}
		b, err := parseBool(value)
		if err != nil {
			return fmt.Errorf("invalid mining.enabled value %q (expected auto, true or false)", value)
		}
		c.miningMode = boolStr(b)
	case "mining.address":
		c.MiningAddress = value
		c.clearAddress = value == ""
	case "mining.lan-interface":
		c.LANInterface = value
		c.clearLAN = value == ""
	case "mining.payout-address":
		c.CoinbaseAddress = value
		c.clearPayout = value == ""
	case "archive":
		b, err := parseBool(value)
		if err != nil {
			return err
		}
		c.Archive = b
	default:
		return fmt.Errorf("unknown config key %q (known: %s)", key, strings.Join(KnownKeys, ", "))
	}
	return nil
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "y", "on":
		return true, nil
	case "0", "false", "no", "n", "off", "":
		return false, nil
	default:
		return false, fmt.Errorf("cannot parse %q as a boolean (use true/false)", s)
	}
}

// DefaultLANInterface picks the first non-loopback interface that's up and
// has an IPv4 address, as a starting suggestion for the config wizard. It's
// only ever a default — BDAG_ASIC_LAN_INTERFACE is always overridable.
func DefaultLANInterface() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if ok && ipNet.IP.To4() != nil {
				return iface.Name, nil
			}
		}
	}
	return "", fmt.Errorf("no non-loopback IPv4 interface found")
}

// UpsertEnvFile merges values into an existing (or new) .env file:
// existing lines for known keys are replaced in place, unknown lines are
// left untouched, and keys not already present are appended. This is what
// lets `bdagrig up` set mining/archive vars without clobbering everything
// else install-time tooling may have already written into a release's
// .env.
func UpsertEnvFile(path string, values map[string]string) error {
	remaining := make(map[string]string, len(values))
	for k, v := range values {
		remaining[k] = v
	}

	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(b)))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if key, _, ok := strings.Cut(trimmed, "="); ok {
				if v, present := values[strings.TrimSpace(key)]; present {
					lines = append(lines, fmt.Sprintf("%s=%s", strings.TrimSpace(key), v))
					delete(remaining, strings.TrimSpace(key))
					continue
				}
			}
			lines = append(lines, line)
		}
		if err := scanner.Err(); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	for _, k := range StackEnvKeys {
		if v, present := remaining[k]; present {
			lines = append(lines, fmt.Sprintf("%s=%s", k, v))
		}
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// EnsurePresentEmpty appends `key=` for any of keys that are entirely
// absent from the .env file at path, leaving any key that's already
// present (even set to empty) untouched. Unlike UpsertEnvFile, this never
// overwrites an existing value - it's for stack-owned vars bdagrig has no
// intent of its own for (e.g. POSTGRES_PASSWORD), where the only goal is
// silencing Compose's "variable is not set" warning, which fires on
// absence rather than emptiness, without ever clobbering a real value
// install-time tooling or an operator already set.
func EnsurePresentEmpty(path string, keys []string) error {
	present := make(map[string]bool, len(keys))
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(b)))
		for scanner.Scan() {
			line := scanner.Text()
			lines = append(lines, line)
			if key, _, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				present[strings.TrimSpace(key)] = true
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	changed := false
	for _, k := range keys {
		if !present[k] {
			lines = append(lines, fmt.Sprintf("%s=", k))
			changed = true
		}
	}
	if !changed {
		return nil
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
