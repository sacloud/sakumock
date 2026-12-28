package databasesuitemysql

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// maxListedOperations is the most operations one list returns.
const maxListedOperations = 100

// MemoryStore is the in-memory Store implementation.
type MemoryStore struct {
	mu         sync.RWMutex
	services   map[string]*Service
	operations map[string]*Operation
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		services:   make(map[string]*Service),
		operations: make(map[string]*Operation),
	}
}

// now returns the current time at the millisecond precision the API reports.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// newID returns a UUID v7, the form of every resource ID of this API.
func newID() string { return uuid.Must(uuid.NewV7()).String() }

// ListDBVersions returns the MySQL versions of the catalog.
func (s *MemoryStore) ListDBVersions() []string { return slices.Clone(dbVersions) }

// ListInstanceTypes returns the instance types of the catalog.
func (s *MemoryStore) ListInstanceTypes() []InstanceType { return slices.Clone(instanceTypes) }

// ListServices returns every DB service, newest first.
func (s *MemoryStore) ListServices() []Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Service, 0, len(s.services))
	for _, svc := range s.services {
		result = append(result, *svc)
	}
	slices.SortFunc(result, func(a, b Service) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return result
}

func (s *MemoryStore) serviceLocked(id string) (*Service, error) {
	svc, ok := s.services[id]
	if !ok {
		return nil, errServiceNotFound
	}
	return svc, nil
}

// GetService returns the DB service with the given ID.
func (s *MemoryStore) GetService(id string) (Service, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	svc, err := s.serviceLocked(id)
	if err != nil {
		return Service{}, err
	}
	return *svc, nil
}

// recordLocked adds a completed operation of the given type on a service.
func (s *MemoryStore) recordLocked(serviceID, typ string) Operation {
	t := now()
	op := &Operation{ID: newID(), ServiceID: serviceID, Type: typ, State: OperationSucceeded, CreatedAt: t, StartedAt: t, EndedAt: t}
	s.operations[op.ID] = op
	return *op
}

// CreateService creates a running DB service and its provision operation.
func (s *MemoryStore) CreateService(p ServiceParams) (Service, Operation, error) {
	if !slices.Contains(dbVersions, p.Version) {
		return Service{}, Operation{}, errInvalidInput
	}
	if it, ok := findInstanceType(p.InstanceType); !ok || it.Status != InstanceTypeAvailable {
		return Service{}, Operation{}, errInvalidInput
	}
	svc := &Service{
		ID:           newID(),
		Name:         p.Name,
		Version:      p.Version,
		InstanceType: p.InstanceType,
		Topology:     TopologySingle,
		Port:         mysqlPort,
		State:        StateRunning,
		Maintenance:  p.Maintenance,
		CreatedAt:    now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.services[svc.ID] = svc
	return *svc, s.recordLocked(svc.ID, OperationProvision), nil
}

// UpdateConfig changes the settings of a running DB service.
func (s *MemoryStore) UpdateConfig(id string, c ConfigChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	svc, err := s.serviceLocked(id)
	if err != nil {
		return err
	}
	if svc.State != StateRunning {
		return errConflict
	}
	if c.Name != nil {
		svc.Name = *c.Name
	}
	if c.DeletionProtection != nil {
		svc.DeletionProtection = *c.DeletionProtection
	}
	if c.MaintenanceDay != nil {
		svc.Maintenance.DayOfWeek = *c.MaintenanceDay
	}
	if c.MaintenanceStart != nil {
		svc.Maintenance.StartTime = *c.MaintenanceStart
	}
	return nil
}

// transitionLocked moves a service that is in one of the from states to the
// to state (kept as it is when to is empty) and records the operation.
func (s *MemoryStore) transitionLocked(id, typ, to string, from ...string) (Operation, error) {
	svc, err := s.serviceLocked(id)
	if err != nil {
		return Operation{}, err
	}
	if !slices.Contains(from, svc.State) {
		return Operation{}, errConflict
	}
	if to != "" {
		svc.State = to
	}
	return s.recordLocked(id, typ), nil
}

// ChangePassword records a password change of a running DB service.
func (s *MemoryStore) ChangePassword(id string) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transitionLocked(id, OperationChangePassword, "", StateRunning)
}

// StartService starts a stopped DB service.
func (s *MemoryStore) StartService(id string) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transitionLocked(id, OperationStart, StateRunning, StateStopped)
}

// StopService stops a running DB service.
func (s *MemoryStore) StopService(id string) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transitionLocked(id, OperationStop, StateStopped, StateRunning)
}

// DeleteService removes a stopped or failed DB service that is not protected
// from deletion. Its earlier operations go with it; the delete operation
// stays readable.
func (s *MemoryStore) DeleteService(id string) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	svc, err := s.serviceLocked(id)
	if err != nil {
		return Operation{}, err
	}
	if svc.DeletionProtection {
		return Operation{}, errConflict
	}
	op, err := s.transitionLocked(id, OperationDelete, "", StateStopped, StateFailed)
	if err != nil {
		return Operation{}, err
	}
	delete(s.services, id)
	for opID, o := range s.operations {
		if o.ServiceID == id && opID != op.ID {
			delete(s.operations, opID)
		}
	}
	return op, nil
}

// ListOperations returns the operations of a DB service, newest first, at most
// maxListedOperations.
func (s *MemoryStore) ListOperations(serviceID string) ([]Operation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.serviceLocked(serviceID); err != nil {
		return nil, err
	}
	result := []Operation{}
	for _, op := range s.operations {
		if op.ServiceID == serviceID {
			result = append(result, *op)
		}
	}
	slices.SortFunc(result, func(a, b Operation) int {
		if c := b.StartedAt.Compare(a.StartedAt); c != 0 {
			return c
		}
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	if len(result) > maxListedOperations {
		result = result[:maxListedOperations]
	}
	return result, nil
}

// GetOperation returns the operation with the given ID.
func (s *MemoryStore) GetOperation(id string) (Operation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	op, ok := s.operations[id]
	if !ok {
		return Operation{}, errOperationNotFound
	}
	return *op, nil
}

// Close releases the store; the in-memory store holds nothing to release.
func (s *MemoryStore) Close() error { return nil }
