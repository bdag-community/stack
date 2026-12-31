package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func newDownCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "down",
		Short: "Stop the active release's containers without destroying them",
		Long: `down runs 'docker compose --profile "*" stop', not 'docker compose down': it stops
containers but leaves them (and their Docker logs) in place, matching the
stack repo's own operational guidance against 'docker compose down' (which
removes containers and their logs). Use 'bdagrig up' to start again.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			l := layout.New()
			current, err := state.CurrentRelease(l)
			if err != nil {
				return fmt.Errorf("no active release: %w", err)
			}
			composeFile := filepath.Join(current.Path, "docker-compose.yml")
			stop := exec.Command("docker", "compose", "-f", composeFile, "--profile", "*", "stop")
			stop.Dir = current.Path
			stop.Env = composeEnv(current.Path)
			stop.Stdout = os.Stdout
			stop.Stderr = os.Stderr
			return stop.Run()
		},
	}
}
