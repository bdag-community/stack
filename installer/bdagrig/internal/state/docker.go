package state

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Container is the subset of `docker compose ps --format json` fields
// bdagrig cares about.
type Container struct {
	Name    string `json:"Name"`
	Service string `json:"Service"`
	Image   string `json:"Image"`
	State   string `json:"State"`
	Health  string `json:"Health"`
}

// RunningContainers asks Docker directly what's running for the given
// compose file, rather than trusting any record of what was last deployed.
// `docker compose ps` emits one JSON object per line, not a JSON array.
func RunningContainers(composeFile string) ([]Container, error) {
	cmd := exec.Command("docker", "compose", "-f", composeFile, "ps", "--format", "json")
	cmd.Dir = filepath.Dir(composeFile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker compose ps: %w: %s", err, stderr.String())
	}

	var containers []Container
	scanner := bufio.NewScanner(strings.NewReader(stdout.String()))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var c Container
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("parsing docker compose ps output: %w", err)
		}
		containers = append(containers, c)
	}
	return containers, nil
}

// MountSource returns the actual host path Docker has bind-mounted at
// destPath inside the named container. Compare this against the dataset
// symlink target to detect a container still running against a dataset
// that CurrentDataset says is no longer active.
func MountSource(containerName, destPath string) (string, error) {
	cmd := exec.Command("docker", "inspect", containerName,
		"--format", `{{range .Mounts}}{{if eq .Destination "`+destPath+`"}}{{.Source}}{{end}}{{end}}`)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker inspect %s: %w: %s", containerName, err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}
