package podman

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempStatePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "containers.json")
}

func TestStateManager_LoadAll_EmptyFile(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStateManager_Add_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ContainerState{
		Name:      "test-container",
		Image:     "nginx:latest",
		Port:      8080,
		State:     "running",
		CreatedAt: "2026-03-20T00:00:00Z",
	}

	err := sm.Add(state)
	require.NoError(t, err)

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 1)
	assert.Equal(t, "test-container", states[0].Name)
	assert.Equal(t, "running", states[0].State)
	assert.Equal(t, "nginx:latest", states[0].Image)
	assert.Equal(t, 8080, states[0].Port)
}

func TestStateManager_Add_Duplicate(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ContainerState{
		Name:      "test-container",
		Image:     "nginx:latest",
		Port:      8080,
		State:     "running",
		CreatedAt: "2026-03-20T00:00:00Z",
	}

	err := sm.Add(state)
	require.NoError(t, err)

	err = sm.Add(state)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestStateManager_Get_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ContainerState{
		Name:      "test-container",
		Image:     "nginx:latest",
		Port:      8080,
		State:     "running",
		CreatedAt: "2026-03-20T00:00:00Z",
	}

	err := sm.Add(state)
	require.NoError(t, err)

	got, err := sm.Get("test-container")
	require.NoError(t, err)
	assert.Equal(t, "test-container", got.Name)
	assert.Equal(t, "nginx:latest", got.Image)
	assert.Equal(t, 8080, got.Port)
}

func TestStateManager_Get_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	_, err := sm.Get("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_UpdateState_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ContainerState{
		Name:      "test-container",
		Image:     "nginx:latest",
		Port:      8080,
		State:     "running",
		CreatedAt: "2026-03-20T00:00:00Z",
	}

	err := sm.Add(state)
	require.NoError(t, err)

	err = sm.UpdateState("test-container", "stopped")
	require.NoError(t, err)

	got, err := sm.Get("test-container")
	require.NoError(t, err)
	assert.Equal(t, "stopped", got.State)
}

func TestStateManager_UpdateState_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	err := sm.UpdateState("nonexistent", "running")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_Remove_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ContainerState{
		Name:      "test-container",
		Image:     "nginx:latest",
		Port:      8080,
		State:     "running",
		CreatedAt: "2026-03-20T00:00:00Z",
	}

	err := sm.Add(state)
	require.NoError(t, err)

	err = sm.Remove("test-container")
	require.NoError(t, err)

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStateManager_Remove_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	err := sm.Remove("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_MultipleContainers(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	containers := []ContainerState{
		{Name: "app1", Image: "nginx:latest", Port: 8080, State: "running", CreatedAt: "2026-03-20T00:00:00Z"},
		{Name: "app2", Image: "redis:latest", Port: 6379, State: "stopped", CreatedAt: "2026-03-20T01:00:00Z"},
		{Name: "app3", Image: "postgres:16", Port: 5432, State: "running", CreatedAt: "2026-03-20T02:00:00Z"},
	}

	for _, c := range containers {
		err := sm.Add(c)
		require.NoError(t, err)
	}

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 3)

	// Remove middle one
	err = sm.Remove("app2")
	require.NoError(t, err)

	states, err = sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 2)
	assert.Equal(t, "app1", states[0].Name)
	assert.Equal(t, "app3", states[1].Name)
}

func TestStateManager_LoadCorruptFile(t *testing.T) {
	path := tempStatePath(t)
	dir := filepath.Dir(path)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o644))

	sm := NewStateManagerWithPath(path)
	_, err := sm.LoadAll()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse state file")
}

func TestStateManager_LoadEmptyJSON(t *testing.T) {
	path := tempStatePath(t)
	dir := filepath.Dir(path)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(path, []byte(""), 0o644))

	sm := NewStateManagerWithPath(path)
	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}
