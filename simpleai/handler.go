package simpleai

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/sacloud/sakumock/core"
)

// JSON types matching the Simple AI OpenAPI spec.

type creditLimitJSON struct {
	Categories    []string `json:"categories"`
	WindowSeconds int      `json:"window_seconds"`
	Credits       int      `json:"credits"`
}

type planJSON struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	CreditLimits []creditLimitJSON `json:"credit_limits"`
}

type listPlansResponse struct {
	Plans []planJSON `json:"plans"`
}

type planResponse struct {
	Plan planJSON `json:"plan"`
}

type appliedPlanJSON struct {
	ID        string `json:"id"`
	AppliedAt string `json:"applied_at"`
}

type workspaceJSON struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Plan      appliedPlanJSON `json:"plan"`
	CreatedAt string          `json:"created_at"`
}

type listWorkspacesResponse struct {
	Workspaces []workspaceJSON `json:"workspaces"`
}

type workspaceResponse struct {
	Workspace workspaceJSON `json:"workspace"`
}

type createWorkspaceRequest struct {
	PlanID string `json:"plan_id"`
	Name   string `json:"name"`
}

type updateWorkspaceRequest struct {
	Name string `json:"name"`
}

type updateWorkspacePlanRequest struct {
	PlanID string `json:"plan_id"`
}

type apiKeyJSON struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspace_id"`
	Name        string   `json:"name"`
	CreatedAt   string   `json:"created_at"`
	Tags        []string `json:"tags"`
}

// createdAPIKeyJSON is an API key with its secret, returned only at creation.
type createdAPIKeyJSON struct {
	apiKeyJSON
	Secret string `json:"secret"`
}

type listAPIKeysResponse struct {
	APIKeys []apiKeyJSON `json:"api_keys"`
}

type apiKeyResponse struct {
	APIKey apiKeyJSON `json:"api_key"`
}

type createdAPIKeyResponse struct {
	APIKey createdAPIKeyJSON `json:"api_key"`
}

// apiKeyRequest is the body of both API key creation and update.
type apiKeyRequest struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

// secretPrefix starts every API key secret, as the spec requires.
const secretPrefix = "sakura_simpleai_"

func newSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return secretPrefix + base64.StdEncoding.EncodeToString(b)
}

func planOf(p Plan) planJSON {
	limits := make([]creditLimitJSON, 0, len(p.CreditLimits))
	for _, l := range p.CreditLimits {
		limits = append(limits, creditLimitJSON{Categories: l.Categories, WindowSeconds: l.WindowSeconds, Credits: l.Credits})
	}
	return planJSON{ID: p.ID, Name: p.Name, CreditLimits: limits}
}

func workspaceOf(w Workspace) workspaceJSON {
	return workspaceJSON{
		ID:        w.ID,
		Name:      w.Name,
		Plan:      appliedPlanJSON{ID: w.PlanID, AppliedAt: core.FormatRFC3339(w.PlanAppliedAt)},
		CreatedAt: core.FormatRFC3339(w.CreatedAt),
	}
}

func apiKeyOf(k APIKey) apiKeyJSON {
	return apiKeyJSON{ID: k.ID, WorkspaceID: k.WorkspaceID, Name: k.Name, CreatedAt: core.FormatRFC3339(k.CreatedAt), Tags: k.Tags}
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

func (s *Server) handleListPlans(w http.ResponseWriter, _ *http.Request) {
	resp := listPlansResponse{Plans: []planJSON{}}
	for _, p := range s.store.ListPlans() {
		resp.Plans = append(resp.Plans, planOf(p))
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetPlan(r.PathValue("plan_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, planResponse{Plan: planOf(p)})
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, _ *http.Request) {
	resp := listWorkspacesResponse{Workspaces: []workspaceJSON{}}
	for _, ws := range s.store.ListWorkspaces() {
		resp.Workspaces = append(resp.Workspaces, workspaceOf(ws))
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req createWorkspaceRequest
	if !readJSON(w, r, &req) {
		return
	}
	ws, err := s.store.CreateWorkspace(req.Name, req.PlanID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, workspaceResponse{Workspace: workspaceOf(ws)})
}

func (s *Server) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := s.store.GetWorkspace(r.PathValue("workspace_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, workspaceResponse{Workspace: workspaceOf(ws)})
}

func (s *Server) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req updateWorkspaceRequest
	if !readJSON(w, r, &req) {
		return
	}
	ws, err := s.store.RenameWorkspace(r.PathValue("workspace_id"), req.Name)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, workspaceResponse{Workspace: workspaceOf(ws)})
}

func (s *Server) handleUpdateWorkspacePlan(w http.ResponseWriter, r *http.Request) {
	var req updateWorkspacePlanRequest
	if !readJSON(w, r, &req) {
		return
	}
	ws, err := s.store.SetWorkspacePlan(r.PathValue("workspace_id"), req.PlanID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, workspaceResponse{Workspace: workspaceOf(ws)})
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteWorkspace(r.PathValue("workspace_id")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.store.ListAPIKeys(r.PathValue("workspace_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	resp := listAPIKeysResponse{APIKeys: []apiKeyJSON{}}
	for _, k := range keys {
		resp.APIKeys = append(resp.APIKeys, apiKeyOf(k))
	}
	core.WriteJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req apiKeyRequest
	if !readJSON(w, r, &req) {
		return
	}
	k, err := s.store.CreateAPIKey(r.PathValue("workspace_id"), req.Name, req.Tags)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, createdAPIKeyResponse{
		APIKey: createdAPIKeyJSON{apiKeyJSON: apiKeyOf(k), Secret: newSecret()},
	})
}

func (s *Server) handleGetAPIKey(w http.ResponseWriter, r *http.Request) {
	k, err := s.store.GetAPIKey(r.PathValue("api_key_id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, apiKeyResponse{APIKey: apiKeyOf(k)})
}

func (s *Server) handleUpdateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req apiKeyRequest
	if !readJSON(w, r, &req) {
		return
	}
	k, err := s.store.UpdateAPIKey(r.PathValue("api_key_id"), req.Name, req.Tags)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, apiKeyResponse{APIKey: apiKeyOf(k)})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteAPIKey(r.PathValue("api_key_id")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

// writeError answers in the spec's ErrorResponse shape, the standard SAKURA
// Cloud error envelope.
func writeError(w http.ResponseWriter, status int, msg string) {
	core.WriteStandardError(w, status, "", msg)
}
