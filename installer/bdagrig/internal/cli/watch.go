package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"bdag.community/bdagrig/internal/layout"
	"bdag.community/bdagrig/internal/state"
)

func newWatchCmd() *cobra.Command {
	var interval time.Duration
	var once bool
	var skipSelfHeal bool
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Keep the active release up, running chain-state self-heal if the payload ships it",
		Long: `watch is the "always up" loop. On each tick it:

  1. re-runs 'docker compose up -d' against the active release — idempotent
     (a no-op when everything's already running), and how a crashed or
     removed container gets recreated without waiting for a human.
  2. if the release payload includes ops/chain-state-self-heal.sh, invokes
     it with --from-systemd.

Both steps reuse the stack repo's own tooling rather than reimplementing
chain-state repair logic here. chain-state-self-heal.sh has its own gate
(BDAG_CHAIN_STATE_SELF_HEAL_ENABLED, default on) and cooldown
(BDAG_CHAIN_STATE_SELF_HEAL_COOLDOWN_SECONDS, default 6h), and any actual
mutation it makes (stopping services, quarantining data, restoring from a
snapshot) still requires ops/automation_control.py to explicitly allow it
— watch only triggers the check, it isn't the authorization boundary.

Run this under a process supervisor (systemd with Restart=always, etc.)
rather than expecting bdagrig to daemonize itself — watch owns the
health-check/repair logic, not process supervision.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatch(layout.New(), interval, once, skipSelfHeal)
		},
	}
	cmd.Flags().DurationVar(&interval, "interval", 60*time.Second, "how often to reconcile")
	cmd.Flags().BoolVar(&once, "once", false, "run a single tick and exit (for testing, or driving from an external timer instead of looping internally)")
	cmd.Flags().BoolVar(&skipSelfHeal, "skip-self-heal", false, "don't invoke ops/chain-state-self-heal.sh even if the release ships it")
	return cmd
}

func runWatch(l layout.Layout, interval time.Duration, once, skipSelfHeal bool) error {
	for {
		watchTick(l, skipSelfHeal)
		if once {
			return nil
		}
		time.Sleep(interval)
	}
}

func watchTick(l layout.Layout, skipSelfHeal bool) {
	ts := time.Now().Format(time.RFC3339)

	current, err := state.CurrentRelease(l)
	if err != nil {
		fmt.Printf("[%s] no active release: %v\n", ts, err)
		return
	}

	composeFile := filepath.Join(current.Path, "docker-compose.yml")
	up := exec.Command("docker", "compose", "-f", composeFile, "up", "-d")
	up.Dir = current.Path
	up.Env = append(composeEnv(current.Path), "PUID="+strconv.Itoa(runtimeUID()), "PGID="+strconv.Itoa(runtimeGID()))
	if out, err := up.CombinedOutput(); err != nil {
		fmt.Printf("[%s] docker compose up failed: %v\n%s\n", ts, err, out)
	} else {
		fmt.Printf("[%s] %s: up\n", ts, current.Version)
	}

	if skipSelfHeal {
		return
	}
	selfHeal := filepath.Join(current.Path, "ops", "chain-state-self-heal.sh")
	if info, err := os.Stat(selfHeal); err != nil || info.IsDir() {
		return // this release's payload doesn't ship self-heal tooling
	}
	heal := exec.Command(selfHeal, "--from-systemd")
	heal.Dir = current.Path
	heal.Env = append(os.Environ(), "BDAG_PROJECT_ROOT="+current.Path)
	if out, err := heal.CombinedOutput(); err != nil {
		fmt.Printf("[%s] chain-state-self-heal: %v\n%s\n", ts, err, out)
	}
}
