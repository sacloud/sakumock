package simpleai

import (
	"fmt"
	"net/http"
	"time"
)

// Plan is a selectable plan. Plans are seeded static content (see plans): the
// control plane cannot create or change them.
type Plan struct {
	ID           string
	Name         string
	CreditLimits []CreditLimit
}

// CreditLimit is the credit budget the listed inference categories share
// within one time window.
type CreditLimit struct {
	Categories    []string
	WindowSeconds int
	// Credits is the budget per window; -1 means unlimited.
	Credits int
}

// Workspace groups API keys under one plan. The json tags are its form in the
// state file (--state-dir), not in API responses.
type Workspace struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	PlanID        string    `json:"plan_id"`
	PlanAppliedAt time.Time `json:"plan_applied_at"`
	CreatedAt     time.Time `json:"created_at"`
	// Default marks the workspace every project starts with, which cannot be
	// deleted.
	Default bool `json:"default,omitempty"`
}

// APIKey is an inference API key issued in a workspace. Its secret is returned
// once at creation and never stored. The json tags are its form in the state
// file (--state-dir), not in API responses.
type APIKey struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Tags        []string  `json:"tags"`
	CreatedAt   time.Time `json:"created_at"`
}

// storeError is a store failure carrying the HTTP status it maps to.
type storeError struct {
	status int
	msg    string
}

func (e *storeError) Error() string { return e.msg }

func errNotFound(format string, args ...any) error {
	return &storeError{status: http.StatusNotFound, msg: fmt.Sprintf(format, args...)}
}

func errBadRequest(format string, args ...any) error {
	return &storeError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, args...)}
}

func errConflict(format string, args ...any) error {
	return &storeError{status: http.StatusConflict, msg: fmt.Sprintf(format, args...)}
}

// Store is the storage backend for workspaces and API keys.
type Store interface {
	// ListPlans returns the seeded plans.
	ListPlans() []Plan
	// GetPlan returns the plan with the given ID, or a not-found error.
	GetPlan(id string) (Plan, error)

	// ListWorkspaces returns every workspace, oldest first.
	ListWorkspaces() []Workspace
	GetWorkspace(id string) (Workspace, error)
	// CreateWorkspace creates a workspace with the given plan applied; an
	// unknown plan is a bad-request error.
	CreateWorkspace(name, planID string) (Workspace, error)
	RenameWorkspace(id, name string) (Workspace, error)
	// SetWorkspacePlan applies another plan to the workspace.
	SetWorkspacePlan(id, planID string) (Workspace, error)
	// DeleteWorkspace removes the workspace. The default workspace and a
	// workspace that still has API keys are refused with a conflict error.
	DeleteWorkspace(id string) error

	// ListAPIKeys returns the API keys of a workspace, oldest first.
	ListAPIKeys(workspaceID string) ([]APIKey, error)
	GetAPIKey(id string) (APIKey, error)
	CreateAPIKey(workspaceID, name string, tags []string) (APIKey, error)
	// UpdateAPIKey replaces the key's name and its whole tag list.
	UpdateAPIKey(id, name string, tags []string) (APIKey, error)
	DeleteAPIKey(id string) error

	Close() error
}
