package podman

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeExecCommand creates a mock exec.Command that calls TestHelperProcess.
func fakeExecCommand(exitCode int, stdout string) func(string, ...string) *exec.Cmd {
	return func(command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", command}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
			fmt.Sprintf("GO_HELPER_EXIT_CODE=%d", exitCode),
			fmt.Sprintf("GO_HELPER_STDOUT=%s", stdout),
		)
		return cmd
	}
}

// TestHelperProcess is a helper function used by fakeExecCommand.
// It's not a real test — it's invoked as a subprocess.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	exitCode := 0
	if code := os.Getenv("GO_HELPER_EXIT_CODE"); code != "" {
		fmt.Sscanf(code, "%d", &exitCode)
	}

	stdout := os.Getenv("GO_HELPER_STDOUT")
	if stdout != "" {
		fmt.Fprint(os.Stdout, stdout)
	}

	os.Exit(exitCode)
}

func TestManager_Deploy_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()

	ExecCommand = fakeExecCommand(0, "abc123def456\n")

	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	config := &ContainerConfig{
		Name:          "test-app",
		Image:         "nginx:latest",
		HostPort:      8080,
		ContainerPort: 80,
		Environment:   map[string]string{"APP_ENV": "production"},
		Volumes: []VolumeMount{
			{Source: "/data/html", Target: "/usr/share/nginx/html"},
		},
		Healthcheck: &HealthcheckConfig{
			Cmd:      "curl -f http://localhost/ || exit 1",
			Interval: "30s",
			Timeout:  "10s",
			Retries:  3,
		},
		Memory: "512m",
		CPUs:   "1.0",
	}

	result, err := mgr.Deploy(config)
	require.NoError(t, err)
	assert.Equal(t, "test-app", result.Container)
	assert.Equal(t, "nginx:latest", result.Image)
	assert.Equal(t, 8080, result.Port)

	// Verify state was saved
	state, err := sm.Get("test-app")
	require.NoError(t, err)
	assert.Equal(t, "running", state.State)
	assert.Equal(t, "nginx:latest", state.Image)
	assert.NotEmpty(t, state.CreatedAt)
}

func TestManager_Deploy_MissingImage(t *testing.T) {
	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	config := &ContainerConfig{
		Name: "test-app",
		// No image
	}

	_, err := mgr.Deploy(config)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "container image is required")
}

func TestManager_Deploy_MissingName(t *testing.T) {
	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	config := &ContainerConfig{
		Image: "nginx:latest",
		// No name
	}

	_, err := mgr.Deploy(config)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "container name is required")
}

func TestManager_Stop_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()

	ExecCommand = fakeExecCommand(0, "test-app\n")

	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	// Pre-populate state
	err := sm.Add(ContainerState{Name: "test-app", Image: "nginx:latest", Port: 8080, State: "running", CreatedAt: "2026-03-20T00:00:00Z"})
	require.NoError(t, err)

	mgr := NewWithState(sm)

	err = mgr.Stop("test-app")
	require.NoError(t, err)

	// Verify state updated
	got, err := sm.Get("test-app")
	require.NoError(t, err)
	assert.Equal(t, "stopped", got.State)
}

func TestManager_Start_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()

	ExecCommand = fakeExecCommand(0, "test-app\n")

	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	// Pre-populate state
	err := sm.Add(ContainerState{Name: "test-app", Image: "nginx:latest", Port: 8080, State: "stopped", CreatedAt: "2026-03-20T00:00:00Z"})
	require.NoError(t, err)

	mgr := NewWithState(sm)

	err = mgr.Start("test-app")
	require.NoError(t, err)

	// Verify state updated
	got, err := sm.Get("test-app")
	require.NoError(t, err)
	assert.Equal(t, "running", got.State)
}

func TestManager_Status_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()

	ExecCommand = fakeExecCommand(0, "running\n")

	statePath := tempStatePath(t)
	sm := NewStateManagerWithPath(statePath)
	err := sm.Add(ContainerState{Name: "test-app", Image: "nginx:latest", Port: 8080, State: "running", CreatedAt: "2026-03-20T00:00:00Z"})
	require.NoError(t, err)

	mgr := NewWithState(sm)

	result, err := mgr.Status("test-app")
	require.NoError(t, err)
	assert.Equal(t, "test-app", result.Container)
	assert.Equal(t, "running", result.State)
	assert.Equal(t, "nginx:latest", result.Image)
	assert.Equal(t, 8080, result.Port)
}
