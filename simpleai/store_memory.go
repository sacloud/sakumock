package simpleai

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemoryStore is the in-memory Store implementation.
type MemoryStore struct {
	mu         sync.RWMutex
	workspaces map[string]*Workspace
	apiKeys    map[string]*APIKey
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns a MemoryStore holding only the default workspace.
func NewMemoryStore() *MemoryStore {
	s := &MemoryStore{
		workspaces: make(map[string]*Workspace),
		apiKeys:    make(map[string]*APIKey),
	}
	w := newWorkspace(defaultWorkspaceName, defaultPlanID)
	w.Default = true
	s.workspaces[w.ID] = w
	return s
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

func newWorkspace(name, planID string) *Workspace {
	t := now()
	return &Workspace{ID: uuid.NewString(), Name: name, PlanID: planID, PlanAppliedAt: t, CreatedAt: t}
}

func findPlan(id string) (Plan, bool) {
	for _, p := range plans {
		if p.ID == id {
			return p, true
		}
	}
	return Plan{}, false
}

// ListPlans returns the seeded plans.
func (s *MemoryStore) ListPlans() []Plan { return slices.Clone(plans) }

// GetPlan returns the plan with the given ID.
func (s *MemoryStore) GetPlan(id string) (Plan, error) {
	p, ok := findPlan(id)
	if !ok {
		return Plan{}, errNotFound("plan %s not found", id)
	}
	return p, nil
}

// ListWorkspaces returns every workspace, oldest first.
func (s *MemoryStore) ListWorkspaces() []Workspace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Workspace, 0, len(s.workspaces))
	for _, w := range s.workspaces {
		result = append(result, *w)
	}
	slices.SortFunc(result, func(a, b Workspace) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		// The default workspace exists before any other.
		if a.Default != b.Default {
			if a.Default {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return result
}

func (s *MemoryStore) workspaceLocked(id string) (*Workspace, error) {
	w, ok := s.workspaces[id]
	if !ok {
		return nil, errNotFound("workspace %s not found", id)
	}
	return w, nil
}

// GetWorkspace returns the workspace with the given ID.
func (s *MemoryStore) GetWorkspace(id string) (Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, err := s.workspaceLocked(id)
	if err != nil {
		return Workspace{}, err
	}
	return *w, nil
}

// CreateWorkspace creates a workspace with the given plan applied.
func (s *MemoryStore) CreateWorkspace(name, planID string) (Workspace, error) {
	if _, ok := findPlan(planID); !ok {
		return Workspace{}, errBadRequest("plan %s not found", planID)
	}
	w := newWorkspace(name, planID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaces[w.ID] = w
	return *w, nil
}

// RenameWorkspace changes the workspace's name.
func (s *MemoryStore) RenameWorkspace(id, name string) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workspaceLocked(id)
	if err != nil {
		return Workspace{}, err
	}
	w.Name = name
	return *w, nil
}

// SetWorkspacePlan applies another plan to the workspace.
func (s *MemoryStore) SetWorkspacePlan(id, planID string) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workspaceLocked(id)
	if err != nil {
		return Workspace{}, err
	}
	if _, ok := findPlan(planID); !ok {
		return Workspace{}, errBadRequest("plan %s not found", planID)
	}
	w.PlanID = planID
	w.PlanAppliedAt = now()
	return *w, nil
}

// DeleteWorkspace removes the workspace unless it is the default one or still
// has API keys.
func (s *MemoryStore) DeleteWorkspace(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.workspaceLocked(id)
	if err != nil {
		return err
	}
	if w.Default {
		return errConflict("the default workspace cannot be deleted")
	}
	for _, k := range s.apiKeys {
		if k.WorkspaceID == id {
			return errConflict("workspace %s still has API keys", id)
		}
	}
	delete(s.workspaces, id)
	return nil
}

// ListAPIKeys returns the API keys of a workspace, oldest first.
func (s *MemoryStore) ListAPIKeys(workspaceID string) ([]APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.workspaceLocked(workspaceID); err != nil {
		return nil, err
	}
	result := []APIKey{}
	for _, k := range s.apiKeys {
		if k.WorkspaceID == workspaceID {
			result = append(result, copyAPIKey(k))
		}
	}
	slices.SortFunc(result, func(a, b APIKey) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return result, nil
}

func copyAPIKey(k *APIKey) APIKey {
	c := *k
	c.Tags = slices.Clone(k.Tags)
	return c
}

func (s *MemoryStore) apiKeyLocked(id string) (*APIKey, error) {
	k, ok := s.apiKeys[id]
	if !ok {
		return nil, errNotFound("API key %s not found", id)
	}
	return k, nil
}

// GetAPIKey returns the API key with the given ID.
func (s *MemoryStore) GetAPIKey(id string) (APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	k, err := s.apiKeyLocked(id)
	if err != nil {
		return APIKey{}, err
	}
	return copyAPIKey(k), nil
}

// CreateAPIKey issues an API key in the workspace.
func (s *MemoryStore) CreateAPIKey(workspaceID, name string, tags []string) (APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.workspaceLocked(workspaceID); err != nil {
		return APIKey{}, err
	}
	k := &APIKey{ID: uuid.NewString(), WorkspaceID: workspaceID, Name: name, Tags: nonNil(tags), CreatedAt: now()}
	s.apiKeys[k.ID] = k
	return copyAPIKey(k), nil
}

// UpdateAPIKey replaces the key's name and its whole tag list.
func (s *MemoryStore) UpdateAPIKey(id, name string, tags []string) (APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.apiKeyLocked(id)
	if err != nil {
		return APIKey{}, err
	}
	k.Name = name
	k.Tags = nonNil(tags)
	return copyAPIKey(k), nil
}

// DeleteAPIKey removes the API key.
func (s *MemoryStore) DeleteAPIKey(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.apiKeyLocked(id); err != nil {
		return err
	}
	delete(s.apiKeys, id)
	return nil
}

// nonNil returns a copy of tags that marshals as [] rather than null.
func nonNil(tags []string) []string {
	return append([]string{}, tags...)
}

// Close releases the store; the in-memory store holds nothing to release.
func (s *MemoryStore) Close() error { return nil }
