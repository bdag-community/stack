package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Select version/dataset/deployment/mining/archive settings for `bdagrig up`",
		Long: `Run with no subcommand for an interactive wizard. For scripted/agent use,
prefer 'bdagrig config set <key> <value>' — see 'config set --help' for the
list of known keys.

Selections are written to $BDAGRIG_HOME/config.env but don't take effect
against the running stack until you run 'bdagrig up'.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigWizard(layout.New())
		},
	}
	cmd.AddCommand(newConfigShowCmd(), newConfigSetCmd(), newConfigGetCmd())
	return cmd
}

func newConfigShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the current configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := config.Load(layout.New())
			if err != nil {
				return err
			}
			fmt.Printf("version:               %s\n", orEmpty(c.Version))
			fmt.Printf("dataset:               %s\n", orEmpty(c.Dataset))
			fmt.Printf("deployment.kind:       %s\n", orEmpty(c.DeployKind))
			fmt.Printf("mining.enabled:        %s\n", c.MiningMode())
			fmt.Printf("mining.address:        %s\n", orEmpty(c.MiningAddress))
			fmt.Printf("mining.lan-interface:  %s\n", orEmpty(c.LANInterface))
			fmt.Printf("mining.payout-address: %s\n", orEmpty(c.CoinbaseAddress))
			fmt.Printf("archive:               %v\n", c.Archive)
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a single config value non-interactively (for scripts/agents)",
		Long:  "Known keys: " + strings.Join(config.KnownKeys, ", ") + "\nmining.enabled accepts auto, true or false.",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			c, err := config.Load(l)
			if err != nil {
				return err
			}
			if err := c.Set(args[0], args[1]); err != nil {
				return err
			}
			return config.Save(l, c)
		},
	}
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print a single config value (for scripts/agents)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := config.Load(layout.New())
			if err != nil {
				return err
			}
			v, err := c.Get(args[0])
			if err != nil {
				return err
			}
			fmt.Println(v)
			return nil
		},
	}
}

func runConfigWizard(l layout.Layout) error {
	return configureFromInput(l, bufio.NewReader(os.Stdin))
}

func configureFromInput(l layout.Layout, reader *bufio.Reader) error {
	c, err := config.Load(l)
	if err != nil {
		return err
	}

	versions, err := state.ListReleases(l)
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		return fmt.Errorf("no versions downloaded yet — run `bdagrig release fetch` first")
	}
	names := make([]string, len(versions))
	for i, v := range versions {
		names[i] = v.Version
	}
	c.Version, err = promptChoice(reader, "Version", names, defaultOrLast(c.Version, names))
	if err != nil {
		return err
	}

	datasets, err := state.ListDatasets(l)
	if err != nil {
		return err
	}
	const linkLocalOption = "link an existing local path (no copy)"
	datasetOptions := append([]string{state.GenesisDataset}, datasets...)
	if c.Dataset == "" {
		c.Dataset = state.GenesisDataset
	} else if !slices.Contains(datasetOptions, c.Dataset) {
		return fmt.Errorf("configured dataset %q is unavailable. Restore it or explicitly select a dataset with bdagrig config set dataset", c.Dataset)
	}
	options := append(datasetOptions, linkLocalOption)
	choice, err := promptChoice(reader, "Dataset", options, c.Dataset)
	if err != nil {
		return err
	}
	if choice == linkLocalOption {
		path := promptString(reader, "Local dataset path", "")
		name := promptString(reader, "Dataset name", filepath.Base(strings.TrimRight(path, "/")))
		if name == state.GenesisDataset {
			return fmt.Errorf("%q is reserved for ordinary sync", name)
		}
		if err := addLocalDataset(l, name, path); err != nil {
			return err
		}
		c.Dataset = name
	} else {
		c.Dataset = choice
	}

	c.DeployKind, err = promptChoice(reader, "Deployment kind", []string{"pool", "node"}, c.DeployKind)
	if err != nil {
		return err
	}
	if c.DeployKind == "pool" {
		fmt.Printf("Enable mining? (auto, yes or no) [%s]: ", c.MiningMode())
		line, _ := reader.ReadString('\n')
		if value := strings.TrimSpace(line); value != "" {
			if err := c.Set("mining.enabled", value); err != nil {
				return err
			}
		}
	}

	if c.DeployKind == "pool" && c.MiningMode() != "false" {
		c.MiningAddress = promptString(reader, "Mining address (receives block rewards)", c.MiningAddress)

		lanDefault := c.LANInterface
		if lanDefault == "" {
			if detected, err := config.DefaultLANInterface(); err == nil {
				lanDefault = detected
			}
		}
		c.LANInterface = promptString(reader, "LAN interface for ASIC miners to reach", lanDefault)

		usePayout := promptYesNo(reader, "Use a separate pool payout address (leave off to pay out to the mining address above)", c.CoinbaseAddress != "")
		if usePayout {
			c.CoinbaseAddress = promptString(reader, "Payout address", c.CoinbaseAddress)
		} else {
			if err := c.Set("mining.payout-address", ""); err != nil {
				return err
			}
		}
	}

	c.Archive = promptYesNo(reader, "Run in archive mode", c.Archive)

	if err := config.Save(l, c); err != nil {
		return err
	}
	fmt.Println("\nsaved. run `bdagrig up` to apply.")
	return nil
}

func defaultOrLast(current string, options []string) string {
	for _, o := range options {
		if o == current {
			return current
		}
	}
	return options[len(options)-1]
}

func promptString(r *bufio.Reader, label, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", label, def)
	} else {
		fmt.Printf("%s: ", label)
	}
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func promptYesNo(r *bufio.Reader, label string, def bool) bool {
	hint := "y/N"
	if def {
		hint = "Y/n"
	}
	fmt.Printf("%s? [%s]: ", label, hint)
	line, _ := r.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	if line == "" {
		return def
	}
	return line == "y" || line == "yes"
}

func promptChoice(r *bufio.Reader, label string, options []string, def string) (string, error) {
	fmt.Printf("%s:\n", label)
	defaultIdx := 0
	for i, o := range options {
		marker := " "
		if o == def {
			marker = "*"
			defaultIdx = i
		}
		fmt.Printf("  %s %d) %s\n", marker, i+1, o)
	}
	fmt.Printf("choose [%d]: ", defaultIdx+1)
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return options[defaultIdx], nil
	}
	if idx, err := strconv.Atoi(line); err == nil && idx >= 1 && idx <= len(options) {
		return options[idx-1], nil
	}
	// treat non-numeric input as a direct name match
	if slices.Contains(options, line) {
		return line, nil
	}
	return "", fmt.Errorf("unknown %s selection %q", label, line)
}

func orEmpty(s string) string {
	if s == "" {
		return "(unset)"
	}
	return s
}
