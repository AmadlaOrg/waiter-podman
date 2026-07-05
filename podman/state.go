package podman

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// StateManager defines the interface for managing container state persistence.
type StateManager interface {
	LoadAll() ([]ContainerState, error)
	Get(name string) (*ContainerState, error)
	Add(state ContainerState) error
	UpdateState(name string, state string) error
	Remove(name string) error
}

// ContainerState represents the current state of a managed container.
type ContainerState struct {
	Name      string `json:"name"`
	Image     string `json:"image"`
	Port      int    `json:"port"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
}

// stateManager implements StateManager using a JSON file.
type stateManager struct {
	statePath string
	mu        sync.Mutex
}

// NewStateManager creates a new state manager with the default state file path.
func NewStateManager() StateManager {
	return &stateManager{
		statePath: defaultStatePath(),
	}
}

// NewStateManagerWithPath creates a new state manager with a custom state file path.
func NewStateManagerWithPath(path string) StateManager {
	return &stateManager{
		statePath: path,
	}
}

// defaultStatePath returns the default path to the state file.
func defaultStatePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "waiter", "podman", "containers.json")
}

// LoadAll reads all container states from the state file.
func (s *stateManager) LoadAll() ([]ContainerState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.load()
}

// Get retrieves a single container state by name.
func (s *stateManager) Get(name string) (*ContainerState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return nil, err
	}

	for i := range states {
		if states[i].Name == name {
			return &states[i], nil
		}
	}

	return nil, fmt.Errorf("container %q not found in state", name)
}

// Add appends a new container state entry.
func (s *stateManager) Add(state ContainerState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	// Check for duplicate
	for _, existing := range states {
		if existing.Name == state.Name {
			return fmt.Errorf("container %q already exists in state", state.Name)
		}
	}

	states = append(states, state)
	return s.save(states)
}

// UpdateState updates the state field of a container.
func (s *stateManager) UpdateState(name string, newState string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	found := false
	for i := range states {
		if states[i].Name == name {
			states[i].State = newState
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("container %q not found in state", name)
	}

	return s.save(states)
}

// Remove deletes a container state entry by name.
func (s *stateManager) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	filtered := make([]ContainerState, 0, len(states))
	found := false
	for _, state := range states {
		if state.Name == name {
			found = true
			continue
		}
		filtered = append(filtered, state)
	}

	if !found {
		return fmt.Errorf("container %q not found in state", name)
	}

	return s.save(filtered)
}

// load reads the state file. Returns an empty slice if the file doesn't exist.
func (s *stateManager) load() ([]ContainerState, error) {
	data, err := os.ReadFile(s.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []ContainerState{}, nil
		}
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	if len(data) == 0 {
		return []ContainerState{}, nil
	}

	var states []ContainerState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, fmt.Errorf("failed to parse state file: %w", err)
	}

	return states, nil
}

// save writes the state to the state file.
func (s *stateManager) save(states []ContainerState) error {
	dir := filepath.Dir(s.statePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create state directory: %w", err)
	}

	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	if err := os.WriteFile(s.statePath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	return nil
}
