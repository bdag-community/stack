// Package cli wires up bdagrig's subcommands. Every command reads its
// answers from layout.Layout + internal/state at call time — see
// internal/state's package doc for why there is no cached state file.
package cli

import (
	"github.com/spf13/cobra"
)

// NewRoot builds the bdagrig root command.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "bdagrig",
		Short: "Fetch, configure, and run a BlockDAG stack deployment",
	Long: `bdagrig is a control CLI for a BlockDAG stack deployment (node, pool,
dashboard).

  bdagrig release fetch     fetch a release from ` + stackReleaseRepo() + `
  bdagrig dataset fetch     fetch a chain-data snapshot
  bdagrig config            select version/dataset/deployment/mining/archive settings
  bdagrig up / down         apply the config / stop the stack
  bdagrig status            active vs. actually-running, config vs. actual mount
  bdagrig rollback          point config at the previous release and apply it

It manages release cutover and dataset selection by reading disk state
directly — the current release symlink, the current dataset symlink, and
Docker's own view of what's running — so its answers can't drift from
what's actually deployed. Only config.env (operator intent: which
version/dataset/deployment/mining settings to run) is a real file; everything else is
inferred at call time.

Home directory defaults to /opt/bdagrig; override with BDAGRIG_HOME.
Stack release repo defaults to ` + defaultStackReleaseRepo + `; override with ` + stackReleaseRepoEnv + `.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(
		newConfigCmd(),
		newVersionCmd(),
		newDatasetCmd(),
		newUpCmd(),
		newDownCmd(),
		newRollbackCmd(),
		newWatchCmd(),
		newStatusCmd(),
	)
	return root
}
