package cli

import (
	"fmt"
	"os"
	"runtime"

	"bdag.community/bdagrig/internal/config"
	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
	"github.com/spf13/cobra"
)

// Keep the existing selection for upgrades. Only a new deployment defaults to
// the full pool profile and ordinary synchronization from genesis.
func ordinarySelection(l layout.Layout) (config.Config, error) {
	c, err := config.Load(l)
	if err != nil {
		return c, err
	}
	if c.Dataset == "" {
		if _, err := os.Lstat(l.CurrentLink()); err == nil || !os.IsNotExist(err) {
			return c, fmt.Errorf("existing deployment requires its configured dataset")
		}
		if c.Version != "" && c.Version != ordinaryRelease {
			return c, fmt.Errorf("previous deployment requires its configured dataset")
		}
		c.Dataset = state.GenesisDataset
	}
	if c.DeployKind == "" {
		c.DeployKind = "pool"
	}
	c.Version = ordinaryRelease
	return c, nil
}

func newOrdinaryInstallCmd() *cobra.Command {
	var tag string
	cmd := &cobra.Command{
		Use: "install --tag " + ordinaryRelease, Args: cobra.NoArgs,
		Short: "Authenticate the pinned Community release and apply it with the existing operator settings",
		RunE: func(cmd *cobra.Command, args []string) error {
			if tag != ordinaryRelease {
				return fmt.Errorf("explicit --tag %s required", ordinaryRelease)
			}
			if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
				return fmt.Errorf("unsupported release platform")
			}
			if stackReleaseRepo() != defaultStackReleaseRepo {
				return fmt.Errorf("Community install requires %s", defaultStackReleaseRepo)
			}
			l := layout.New()
			c, err := ordinarySelection(l)
			if err != nil {
				return err
			}
			if err := fetchFromGitHub(l, tag, "", runtime.GOARCH, false); err != nil {
				return err
			}
			if err := applySelection(l, c, false); err != nil {
				return err
			}
			if err := config.Save(l, c); err != nil {
				return fmt.Errorf("services started, failed to save selection; check running state before retrying: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tag, "tag", "", "exact Ordinary-Sync release tag")
	return cmd
}
