package databasesuitemysql

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sacloud/sakumock/core"
)

// srnRegion is the location code of every SRN of this API: the region of the
// is1a zone the service is offered in.
const srnRegion = "is1"

// SRN resource types of this API.
const (
	srnDatabaseService = "sakura.database-suite.mysql.database-service"
	srnOperation       = "sakura.database-suite.mysql.operation"
)

func formatSRN(resource, id string) string {
	return core.FormatSRN(srnRegion, resource, id)
}

// jst is the zone the API reports its timestamps in.
var jst = time.FixedZone("JST", 9*60*60)

// formatTime renders t as the API does: RFC 3339 in JST with milliseconds.
func formatTime(t time.Time) string {
	return t.In(jst).Format("2006-01-02T15:04:05.000Z07:00")
}

// JSON types matching the Database Suite MySQL OpenAPI spec.

type dbVersionJSON struct {
	Version string `json:"version"`
}

type dbVersionCatalogEntryJSON struct {
	Versions []dbVersionJSON `json:"versions"`
}

type dbVersionCatalogResponse struct {
	Catalog []dbVersionCatalogEntryJSON `json:"catalog"`
}

type instanceTypeJSON struct {
	InstanceType string `json:"instance_type"`
	CPU          int    `json:"cpu"`
	MemoryGB     int    `json:"memory_gb"`
	DiskGB       int    `json:"disk_gb"`
	Status       string `json:"status"`
}

type instanceTypeCatalogResponse struct {
	Items []instanceTypeJSON `json:"items"`
}

type enabledJSON struct {
	Enabled bool `json:"enabled"`
}

type maintenanceJSON struct {
	DayOfWeek string `json:"day_of_week"`
	StartTime string `json:"start_time"`
}

type dbServiceDatabaseJSON struct {
	Version      string `json:"version"`
	InstanceType string `json:"instance_type"`
	Topology     string `json:"topology"`
	Port         int    `json:"port"`
}

type dbServiceJSON struct {
	ServiceSRN         string                `json:"service_srn"`
	Name               string                `json:"name"`
	DB                 dbServiceDatabaseJSON `json:"db"`
	State              string                `json:"state"`
	Backup             enabledJSON           `json:"backup"`
	Maintenance        maintenanceJSON       `json:"maintenance"`
	MonitoringSuite    enabledJSON           `json:"monitoring_suite"`
	DeletionProtection bool                  `json:"deletion_protection"`
	CreatedAt          string                `json:"created_at"`
}

type dbServiceListResponse struct {
	Items []dbServiceJSON `json:"items"`
}

type provisionDatabaseJSON struct {
	EngineVersion string `json:"engine_version"`
	InstanceType  string `json:"instance_type"`
	Topology      string `json:"topology"`
	User          string `json:"user"`
	Password      string `json:"password"`
}

// provisionRequest is the body of a DB service creation. backup and
// monitoring_suite can only be disabled, which is what a service starts with,
// so they carry nothing to read.
type provisionRequest struct {
	Name        string                `json:"name"`
	DB          provisionDatabaseJSON `json:"db"`
	Maintenance maintenanceJSON       `json:"maintenance"`
}

type provisionResponse struct {
	ServiceSRN   string `json:"service_srn"`
	OperationSRN string `json:"operation_srn"`
}

type maintenanceUpdateJSON struct {
	DayOfWeek *string `json:"day_of_week"`
	StartTime *string `json:"start_time"`
}

// configChangeRequest is the body of a partial settings update: an omitted
// field keeps the current value. backup and monitoring_suite can only be
// disabled, which they already are, so they carry nothing to read.
type configChangeRequest struct {
	Name               *string                `json:"name"`
	DeletionProtection *bool                  `json:"deletion_protection"`
	Maintenance        *maintenanceUpdateJSON `json:"maintenance"`
}

// asyncAcceptResponse answers an accepted asynchronous request. A settings
// update creates no operation and answers with an empty operation_srn.
type asyncAcceptResponse struct {
	OperationSRN string `json:"operation_srn"`
}

type operationErrorJSON struct {
	ErrorID    string `json:"error_id"`
	ResourceID string `json:"resource_id,omitempty"`
	Message    string `json:"message"`
}

// operationJSON reports error, started_at and ended_at as null when unset, as
// the spec does.
type operationJSON struct {
	OperationSRN string              `json:"operation_srn"`
	Operation    string              `json:"operation"`
	State        string              `json:"state"`
	Error        *operationErrorJSON `json:"error"`
	StartedAt    *string             `json:"started_at"`
	EndedAt      *string             `json:"ended_at"`
}

type operationListResponse struct {
	Items []operationJSON `json:"items"`
}

// emptyListResponse is the list of per-service notifications or of
// announcements. The mock has nothing that raises either, so the list is
// always empty.
type emptyListResponse struct {
	Items []struct{} `json:"items"`
}

type passwordChangeRequest struct {
	Password string `json:"password"`
}

// httpErrorJSON is the spec's HTTPError.
type httpErrorJSON struct {
	Serial    string `json:"serial"`
	ErrorCode string `json:"error_code"`
	ErrorMsg  string `json:"error_msg"`
}

func dbServiceOf(svc Service) dbServiceJSON {
	return dbServiceJSON{
		ServiceSRN: formatSRN(srnDatabaseService, svc.ID),
		Name:       svc.Name,
		DB: dbServiceDatabaseJSON{
			Version:      svc.Version,
			InstanceType: svc.InstanceType,
			Topology:     svc.Topology,
			Port:         svc.Port,
		},
		State:              svc.State,
		Backup:             enabledJSON{Enabled: svc.BackupEnabled},
		Maintenance:        maintenanceJSON{DayOfWeek: svc.Maintenance.DayOfWeek, StartTime: svc.Maintenance.StartTime},
		MonitoringSuite:    enabledJSON{Enabled: svc.MonitoringSuite},
		DeletionProtection: svc.DeletionProtection,
		CreatedAt:          formatTime(svc.CreatedAt),
	}
}

func operationOf(op Operation) operationJSON {
	j := operationJSON{OperationSRN: formatSRN(srnOperation, op.ID), Operation: op.Type, State: op.State}
	if !op.StartedAt.IsZero() {
		j.StartedAt = new(formatTime(op.StartedAt))
	}
	if !op.EndedAt.IsZero() {
		j.EndedAt = new(formatTime(op.EndedAt))
	}
	return j
}

func acceptedOf(op Operation) asyncAcceptResponse {
	return asyncAcceptResponse{OperationSRN: formatSRN(srnOperation, op.ID)}
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	for _, r := range s.routeTable() {
		mux.HandleFunc(r.Method+" "+r.Path, r.Handler)
	}
	return mux
}

// ServeHTTP dispatches the request to the matching route and logs the result.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	core.APILatency(r, s.latency)
	rw := core.NewResponseRecorder(w)
	s.mux.ServeHTTP(rw, r)
	s.state.SaveAfter(r)
	s.logger.Info("request", core.RequestLogArgs(r, rw)...)
}

func (s *Server) handleListDBVersions(w http.ResponseWriter, _ *http.Request) {
	versions := []dbVersionJSON{}
	for _, v := range s.store.ListDBVersions() {
		versions = append(versions, dbVersionJSON{Version: v})
	}
	core.WriteJSON(w, http.StatusOK, dbVersionCatalogResponse{
		Catalog: []dbVersionCatalogEntryJSON{{Versions: versions}},
	})
}

func (s *Server) handleListInstanceTypes(w http.ResponseWriter, _ *http.Request) {
	resp := instanceTypeCatalogResponse{Items: []instanceTypeJSON{}}
	for _, it := range s.store.ListInstanceTypes() {
		resp.Items = append(resp.Items, instanceTypeJSON{
			InstanceType: it.Name, CPU: it.CPU, MemoryGB: it.MemoryGB, DiskGB: it.DiskGB, Status: it.Status,
		})
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListServices(w http.ResponseWriter, _ *http.Request) {
	resp := dbServiceListResponse{Items: []dbServiceJSON{}}
	for _, svc := range s.store.ListServices() {
		resp.Items = append(resp.Items, dbServiceOf(svc))
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateService(w http.ResponseWriter, r *http.Request) {
	var req provisionRequest
	if !readJSON(w, r, &req) {
		return
	}
	svc, op, err := s.store.CreateService(ServiceParams{
		Name:         req.Name,
		Version:      req.DB.EngineVersion,
		InstanceType: req.DB.InstanceType,
		Maintenance:  Maintenance{DayOfWeek: req.Maintenance.DayOfWeek, StartTime: req.Maintenance.StartTime},
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusAccepted, provisionResponse{
		ServiceSRN:   formatSRN(srnDatabaseService, svc.ID),
		OperationSRN: formatSRN(srnOperation, op.ID),
	})
}

func (s *Server) handleGetService(w http.ResponseWriter, r *http.Request) {
	svc, err := s.store.GetService(r.PathValue("resource_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, dbServiceOf(svc))
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req configChangeRequest
	if !readJSON(w, r, &req) {
		return
	}
	change := ConfigChange{Name: req.Name, DeletionProtection: req.DeletionProtection}
	if req.Maintenance != nil {
		change.MaintenanceDay = req.Maintenance.DayOfWeek
		change.MaintenanceStart = req.Maintenance.StartTime
	}
	if err := s.store.UpdateConfig(r.PathValue("resource_id"), change); err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusAccepted, asyncAcceptResponse{})
}

// accept answers an asynchronous request with the operation it created.
func accept(w http.ResponseWriter, op Operation, err error) {
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusAccepted, acceptedOf(op))
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	// The validator has checked the new password; the mock does not keep it.
	var req passwordChangeRequest
	if !readJSON(w, r, &req) {
		return
	}
	op, err := s.store.ChangePassword(r.PathValue("resource_id"))
	accept(w, op, err)
}

func (s *Server) handleStartService(w http.ResponseWriter, r *http.Request) {
	op, err := s.store.StartService(r.PathValue("resource_id"))
	accept(w, op, err)
}

func (s *Server) handleStopService(w http.ResponseWriter, r *http.Request) {
	op, err := s.store.StopService(r.PathValue("resource_id"))
	accept(w, op, err)
}

func (s *Server) handleDeleteService(w http.ResponseWriter, r *http.Request) {
	op, err := s.store.DeleteService(r.PathValue("resource_id"))
	accept(w, op, err)
}

func (s *Server) handleListOperations(w http.ResponseWriter, r *http.Request) {
	ops, err := s.store.ListOperations(r.PathValue("resource_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	resp := operationListResponse{Items: []operationJSON{}}
	for _, op := range ops {
		resp.Items = append(resp.Items, operationOf(op))
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetOperation(w http.ResponseWriter, r *http.Request) {
	op, err := s.store.GetOperation(r.PathValue("resource_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, operationOf(op))
}

// handleListNotifications answers with no notifications: the mock has nothing
// that raises one.
func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	if !validLimit(w, r) {
		return
	}
	if _, err := s.store.GetService(r.PathValue("resource_id")); err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, emptyListResponse{Items: []struct{}{}})
}

// handleListAnnouncements answers with no announcements.
func (s *Server) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	if !validLimit(w, r) {
		return
	}
	core.WriteJSON(w, http.StatusOK, emptyListResponse{Items: []struct{}{}})
}

// validLimit checks the optional limit query parameter (1 to 1000), answering
// 400 when it is out of range or not a number.
func validLimit(w http.ResponseWriter, r *http.Request) bool {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return true
	}
	if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 1000 {
		writeError(w, http.StatusBadRequest, http.StatusText(http.StatusBadRequest))
		return false
	}
	return true
}

// readJSON decodes the request body into v, answering 400 when it is empty or
// malformed.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := core.ReadJSON(r, v); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func writeStoreError(w http.ResponseWriter, err error) {
	if se, ok := errors.AsType[*storeError](err); ok {
		writeError(w, se.status, se.msg)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

// writeError answers in the spec's HTTPError shape. error_code is the status
// text in snake case ("not_found", "bad_request", ...), which yields the
// spec's codes for every status it lists.
func writeError(w http.ResponseWriter, status int, msg string) {
	core.WriteJSON(w, status, httpErrorJSON{
		Serial:    newSerial(),
		ErrorCode: strings.ReplaceAll(strings.ToLower(http.StatusText(status)), " ", "_"),
		ErrorMsg:  msg,
	})
}

// newSerial returns a request identifier shaped like the real API's: 32
// hexadecimal characters.
func newSerial() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
