package simpleai

import (
	"encoding/json"
	"fmt"
)

// storeSnapshot is the store's form in the state file (--state-dir). Plans are
// not part of it: the code stays their single source.
type storeSnapshot struct {
	Workspaces map[string]*Workspace `json:"workspaces"`
	APIKeys    map[string]*APIKey    `json:"api_keys"`
}

// Snapshot returns every workspace and API key as JSON, for core.StateFile.
func (s *MemoryStore) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(storeSnapshot{Workspaces: s.workspaces, APIKeys: s.apiKeys}, "", "  ")
}

// Restore replaces the store's workspaces and API keys with a snapshot,
// including the default workspace created at startup: the restored one keeps
// its ID.
func (s *MemoryStore) Restore(data []byte) error {
	var snap storeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	if snap.APIKeys == nil {
		snap.APIKeys = make(map[string]*APIKey)
	}
	defaults := 0
	for id, w := range snap.Workspaces {
		if w == nil || w.ID != id {
			return fmt.Errorf("workspace %q: record is missing or has a different ID", id)
		}
		if _, ok := findPlan(w.PlanID); !ok {
			return fmt.Errorf("workspace %q: plan %q does not exist", id, w.PlanID)
		}
		if w.Default {
			defaults++
		}
	}
	if defaults != 1 {
		return fmt.Errorf("found %d default workspaces, want exactly 1", defaults)
	}
	for id, k := range snap.APIKeys {
		if k == nil || k.ID != id {
			return fmt.Errorf("API key %q: record is missing or has a different ID", id)
		}
		if _, ok := snap.Workspaces[k.WorkspaceID]; !ok {
			return fmt.Errorf("API key %q: workspace %q does not exist", id, k.WorkspaceID)
		}
		k.Tags = nonNil(k.Tags)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaces = snap.Workspaces
	s.apiKeys = snap.APIKeys
	return nil
}
