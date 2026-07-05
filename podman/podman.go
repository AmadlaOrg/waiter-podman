package podman

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ExecCommand is a variable for exec.Command to allow mocking in tests.
var ExecCommand = exec.Command

// ContainerConfig holds the configuration for deploying a container.
type ContainerConfig struct {
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	HostPort      int               `json:"host_port"`
	ContainerPort int               `json:"container_port"`
	Environment   map[string]string `json:"environment"`
	Volumes       []VolumeMount     `json:"volumes"`
	Healthcheck   *HealthcheckConfig `json:"healthcheck"`
	Memory        string            `json:"memory"`
	CPUs          string            `json:"cpus"`
}

// VolumeMount defines a bind mount between host and container.
type VolumeMount struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// HealthcheckConfig defines a container health check.
type HealthcheckConfig struct {
	Cmd      string `json:"cmd"`
	Interval string `json:"interval"`
	Timeout  string `json:"timeout"`
	Retries  int    `json:"retries"`
}

// DeployResult holds the result of a container deployment.
type DeployResult struct {
	Container string `json:"container"`
	Image     string `json:"image"`
	Port      int    `json:"port"`
}

// StatusResult holds the status of a container.
type StatusResult struct {
	Container string `json:"container"`
	State     string `json:"state"`
	Health    string `json:"health"`
	Image     string `json:"image"`
	Port      int    `json:"port"`
}

// Manager defines the interface for managing Podman containers.
type Manager interface {
	Deploy(config *ContainerConfig) (*DeployResult, error)
	Stop(name string) error
	Start(name string) error
	Status(name string) (*StatusResult, error)
}

// manager implements Manager using podman commands.
type manager struct {
	stateManager StateManager
}

// New creates a new podman manager.
func New() Manager {
	return &manager{
		stateManager: NewStateManager(),
	}
}

// NewWithState creates a new podman manager with a custom state manager (for testing).
func NewWithState(sm StateManager) Manager {
	return &manager{
		stateManager: sm,
	}
}

// Deploy creates and starts a container based on the provided configuration.
func (m *manager) Deploy(config *ContainerConfig) (*DeployResult, error) {
	if config.Image == "" {
		return nil, fmt.Errorf("container image is required")
	}
	if config.Name == "" {
		return nil, fmt.Errorf("container name is required")
	}

	args := []string{"run", "-d", "--name", config.Name}

	// Port mapping
	if config.HostPort > 0 && config.ContainerPort > 0 {
		args = append(args, "-p", fmt.Sprintf("%d:%d", config.HostPort, config.ContainerPort))
	}

	// Environment variables
	for k, v := range config.Environment {
		args = append(args, "-e", fmt.Sprintf("%s=%s", k, v))
	}

	// Volume mounts
	for _, vol := range config.Volumes {
		args = append(args, "-v", fmt.Sprintf("%s:%s", vol.Source, vol.Target))
	}

	// Resource limits
	if config.Memory != "" {
		args = append(args, "--memory", config.Memory)
	}
	if config.CPUs != "" {
		args = append(args, "--cpus", config.CPUs)
	}

	// Healthcheck
	if config.Healthcheck != nil {
		if config.Healthcheck.Cmd != "" {
			args = append(args, "--health-cmd", config.Healthcheck.Cmd)
		}
		if config.Healthcheck.Interval != "" {
			args = append(args, "--health-interval", config.Healthcheck.Interval)
		}
		if config.Healthcheck.Timeout != "" {
			args = append(args, "--health-timeout", config.Healthcheck.Timeout)
		}
		if config.Healthcheck.Retries > 0 {
			args = append(args, "--health-retries", fmt.Sprintf("%d", config.Healthcheck.Retries))
		}
	}

	// Image (must be last)
	args = append(args, config.Image)

	cmd := ExecCommand("podman", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("podman run failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	// Parse container ID from stdout
	containerID := strings.TrimSpace(string(output))

	// Save state
	state := ContainerState{
		Name:      config.Name,
		Image:     config.Image,
		Port:      config.HostPort,
		State:     "running",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := m.stateManager.Add(state); err != nil {
		return nil, fmt.Errorf("container created (%s) but failed to save state: %w", containerID, err)
	}

	return &DeployResult{
		Container: config.Name,
		Image:     config.Image,
		Port:      config.HostPort,
	}, nil
}

// Stop stops a running container.
func (m *manager) Stop(name string) error {
	cmd := ExecCommand("podman", "stop", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("podman stop failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	if err := m.stateManager.UpdateState(name, "stopped"); err != nil {
		return fmt.Errorf("container stopped but failed to update state: %w", err)
	}

	return nil
}

// Start starts a stopped container.
func (m *manager) Start(name string) error {
	cmd := ExecCommand("podman", "start", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("podman start failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	if err := m.stateManager.UpdateState(name, "running"); err != nil {
		return fmt.Errorf("container started but failed to update state: %w", err)
	}

	return nil
}

// Status returns the current status of a container.
func (m *manager) Status(name string) (*StatusResult, error) {
	// Get container state
	cmd := ExecCommand("podman", "inspect", "--format", "{{.State.Status}}", name)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("podman inspect failed for %q: %w", name, err)
	}
	state := strings.TrimSpace(string(output))

	// Get health status (ignore error if no healthcheck configured)
	health := ""
	cmd = ExecCommand("podman", "inspect", "--format", "{{.State.Health.Status}}", name)
	if healthOutput, err := cmd.Output(); err == nil {
		h := strings.TrimSpace(string(healthOutput))
		if h != "" && h != "<no value>" {
			health = h
		}
	}

	result := &StatusResult{
		Container: name,
		State:     state,
		Health:    health,
	}

	// Enrich with stored state info
	if stored, err := m.stateManager.Get(name); err == nil {
		result.Image = stored.Image
		result.Port = stored.Port
	}

	// Update stored state
	_ = m.stateManager.UpdateState(name, state)

	return result, nil
}

// OutputJSON writes a value as indented JSON to stdout.
func OutputJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
