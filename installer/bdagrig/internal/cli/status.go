package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

// nodeDataMountDest is where the stack repo's docker-compose.yml mounts the
// node's data directory inside the container (see the `node` service's
// `${NODE_DATA_DIR:-./node-data}:/var/lib/bdagStack/node` volume line).
// Hardcoded here rather than parsed from the compose file: if the stack
// repo ever changes this path, status's mount cross-check should fail loud
// (wrong/empty source) rather than silently trust a moved value.
const nodeDataMountDest = "/var/lib/bdagStack/node"

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the active vs. actually-running release and dataset",
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()

			current, err := state.CurrentRelease(l)
			if err != nil {
				return fmt.Errorf("no active release: %w", err)
			}
			fmt.Printf("active release: %s\n", current.Version)
			if channel := current.Metadata["BDAG_RELEASE_CHANNEL"]; channel != "" {
				fmt.Printf("  channel: %s\n", channel)
			}
			if tag := current.Metadata["BDAG_STACK_RELEASE_TAG"]; tag != "" {
				fmt.Printf("  tag: %s\n", tag)
			}

			dataset, err := state.CurrentDataset(l)
			if err != nil {
				fmt.Printf("active dataset: (none — %v)\n", err)
			} else {
				fmt.Printf("active dataset: %s\n", dataset)
			}

			if cfg, err := config.Load(l); err == nil && (cfg.Version != "" || cfg.Dataset != "") {
				if cfg.Version != current.Version || cfg.Dataset != dataset {
					fmt.Printf("\nconfig differs from active state — run `bdagrig up` to apply:\n")
					fmt.Printf("  config version: %s\n", orDash(cfg.Version))
					fmt.Printf("  config dataset: %s\n", orDash(cfg.Dataset))
				}
			}

			composeFile := filepath.Join(current.Path, "docker-compose.yml")
			containers, err := state.RunningContainers(composeFile)
			if err != nil {
				fmt.Printf("\ncould not query docker: %v\n", err)
				return nil
			}
			if len(containers) == 0 {
				fmt.Println("\nno containers running for this release")
				return nil
			}

			fmt.Println("\nrunning containers:")
			for _, c := range containers {
				fmt.Printf("  %-24s %-10s image=%-40s health=%s\n", c.Name, c.State, c.Image, orDash(c.Health))
				if c.Service != "node" {
					continue
				}
				mounted, err := state.MountSource(c.Name, nodeDataMountDest)
				if err != nil || mounted == "" {
					continue
				}
				// docker inspect echoes back the literal bind-mount path
				// (which may itself be the node-data symlink, not its
				// target) rather than resolving it, so resolve here before
				// comparing against the dataset name.
				if resolved, err := filepath.EvalSymlinks(mounted); err == nil {
					mounted = resolved
				}
				switch {
				case dataset == "":
					// couldn't resolve an active dataset at all; nothing to compare
				case dataset == state.GenesisDataset:
					// An upgrade can link directly to the original genesis store.
					nodeDataDir, err := filepath.EvalSymlinks(filepath.Join(current.Path, "node-data"))
					if err != nil || mounted != nodeDataDir {
						fmt.Printf("    ! mismatch: container has %s bind-mounted, but genesis mode expects the release's own node-data directory\n", mounted)
						fmt.Printf("    ! run `bdagrig up` again, or recreate the container, to pick up the change\n")
					}
				default:
					if mountedDataset := filepath.Base(mounted); mountedDataset != dataset {
						fmt.Printf("    ! mismatch: container has %s bind-mounted, but the active dataset is %s\n", mountedDataset, dataset)
						fmt.Printf("    ! run `bdagrig up` again, or recreate the container, to pick up the change\n")
					}
				}
			}
			return nil
		},
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
