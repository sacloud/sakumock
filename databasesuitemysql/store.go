package databasesuitemysql

import (
	"net/http"
	"time"
)

// Instance type statuses of the catalog.
const (
	InstanceTypeAvailable  = "available"
	InstanceTypeDeprecated = "deprecated"
)

// InstanceType is an entry of the instance type catalog.
type InstanceType struct {
	Name     string
	CPU      int
	MemoryGB int
	DiskGB   int
	// Status is InstanceTypeAvailable or InstanceTypeDeprecated; only an
	// available type can be chosen at creation.
	Status string
}

// DB service states.
const (
	StateRunning = "running"
	StateStopped = "stopped"
	StateFailed  = "failed"
)

// TopologySingle is the only topology a DB service can be created with.
const TopologySingle = "single"

// mysqlPort is the TCP port every DB service reports.
const mysqlPort = 3306

// Service is a MySQL DB service. The DB user and its password are accepted at
// creation but not kept: no response returns them and the mock runs no
// database. The json tags are its form in the state file (--state-dir), not
// in API responses.
type Service struct {
	// ID is the UUID v7 that ends the service's SRN.
	ID                 string      `json:"id"`
	Name               string      `json:"name"`
	Version            string      `json:"version"`
	InstanceType       string      `json:"instance_type"`
	Topology           string      `json:"topology"`
	Port               int         `json:"port"`
	State              string      `json:"state"`
	BackupEnabled      bool        `json:"backup_enabled"`
	Maintenance        Maintenance `json:"maintenance"`
	MonitoringSuite    bool        `json:"monitoring_suite_enabled"`
	DeletionProtection bool        `json:"deletion_protection"`
	CreatedAt          time.Time   `json:"created_at"`
}

// Maintenance is the planned maintenance window of a DB service.
type Maintenance struct {
	// DayOfWeek is one of mon, tue, wed, thu, fri, sat, sun.
	DayOfWeek string `json:"day_of_week"`
	// StartTime is a JST time of day in HH:MM form, on the hour or half hour.
	StartTime string `json:"start_time"`
}

// ServiceParams are the settings a DB service is created with.
type ServiceParams struct {
	Name         string
	Version      string
	InstanceType string
	Maintenance  Maintenance
}

// ConfigChange is a partial update of a DB service's settings: a nil field
// keeps the current value.
type ConfigChange struct {
	Name               *string
	DeletionProtection *bool
	MaintenanceDay     *string
	MaintenanceStart   *string
}

// Operation types.
const (
	OperationProvision      = "provision"
	OperationStart          = "start"
	OperationStop           = "stop"
	OperationDelete         = "delete"
	OperationChangePassword = "change_password"
)

// OperationSucceeded is the state every operation of the mock ends in.
const OperationSucceeded = "succeeded"

// Operation is the record of an asynchronous request on a DB service. The mock
// completes every operation while accepting it, so one is never seen pending.
// The json tags are its form in the state file (--state-dir), not in API
// responses.
type Operation struct {
	// ID is the UUID v7 that ends the operation's SRN.
	ID        string    `json:"id"`
	ServiceID string    `json:"service_id"`
	Type      string    `json:"type"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
}

// storeError is a store failure carrying the HTTP status it maps to.
type storeError struct {
	status int
	msg    string
}

func (e *storeError) Error() string { return e.msg }

// The messages are the ones the published spec shows for each case.
var (
	errServiceNotFound   = &storeError{status: http.StatusNotFound, msg: "db service not found"}
	errOperationNotFound = &storeError{status: http.StatusNotFound, msg: "operation not found"}
	errInvalidInput      = &storeError{status: http.StatusBadRequest, msg: "invalid db service input"}
	errConflict          = &storeError{status: http.StatusConflict, msg: "db service operation conflicts with its current state or constraints"}
)

// Store is the storage backend for DB services and their operations.
type Store interface {
	// ListDBVersions returns the MySQL versions of the catalog.
	ListDBVersions() []string
	// ListInstanceTypes returns the instance types of the catalog.
	ListInstanceTypes() []InstanceType

	// ListServices returns every DB service, newest first.
	ListServices() []Service
	GetService(id string) (Service, error)
	// CreateService creates a running DB service and its provision
	// operation. A version or instance type that is not available in the
	// catalog is a bad-request error.
	CreateService(p ServiceParams) (Service, Operation, error)
	// UpdateConfig changes the settings of a running DB service; any other
	// state is a conflict error.
	UpdateConfig(id string, c ConfigChange) error
	// ChangePassword records a password change of a running DB service; any
	// other state is a conflict error.
	ChangePassword(id string) (Operation, error)
	// StartService starts a stopped DB service; any other state is a
	// conflict error.
	StartService(id string) (Operation, error)
	// StopService stops a running DB service; any other state is a conflict
	// error.
	StopService(id string) (Operation, error)
	// DeleteService removes a stopped or failed DB service together with its
	// operations, keeping only the delete operation it returns. Deletion
	// protection or any other state is a conflict error.
	DeleteService(id string) (Operation, error)

	// ListOperations returns the operations of a DB service, newest first, at
	// most 100.
	ListOperations(serviceID string) ([]Operation, error)
	GetOperation(id string) (Operation, error)

	Close() error
}
