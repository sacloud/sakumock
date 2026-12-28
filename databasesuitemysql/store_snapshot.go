package databasesuitemysql

import (
	"encoding/json"
	"fmt"
	"slices"
)

// storeSnapshot is the store's form in the state file (--state-dir). The
// catalog is not part of it: the code stays its single source.
type storeSnapshot struct {
	Services   map[string]*Service   `json:"services"`
	Operations map[string]*Operation `json:"operations"`
}

// Snapshot returns every DB service and operation as JSON, for core.StateFile.
func (s *MemoryStore) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(storeSnapshot{Services: s.services, Operations: s.operations}, "", "  ")
}

// Restore replaces the store's DB services and operations with a snapshot. A
// snapshot whose records carry another ID than their key, a service in a state
// the mock never leaves one in, or an operation of a service that is gone
// (other than the delete operation that removed it) is rejected as a whole.
func (s *MemoryStore) Restore(data []byte) error {
	var snap storeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	if snap.Services == nil {
		snap.Services = make(map[string]*Service)
	}
	if snap.Operations == nil {
		snap.Operations = make(map[string]*Operation)
	}
	for id, svc := range snap.Services {
		if svc == nil || svc.ID != id {
			return fmt.Errorf("db service %q: record is missing or has a different ID", id)
		}
		if !slices.Contains([]string{StateRunning, StateStopped, StateFailed}, svc.State) {
			return fmt.Errorf("db service %q: unexpected state %q", id, svc.State)
		}
	}
	for id, op := range snap.Operations {
		if op == nil || op.ID != id {
			return fmt.Errorf("operation %q: record is missing or has a different ID", id)
		}
		if _, ok := snap.Services[op.ServiceID]; !ok && op.Type != OperationDelete {
			return fmt.Errorf("operation %q: db service %q does not exist", id, op.ServiceID)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.services = snap.Services
	s.operations = snap.Operations
	return nil
}
